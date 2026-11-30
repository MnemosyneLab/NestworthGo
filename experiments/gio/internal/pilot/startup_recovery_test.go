package pilot

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/infrastructure/backup"
	"github.com/waltwang/nestworth-go/internal/infrastructure/sqlite"
	"github.com/waltwang/nestworth-go/internal/testfixture"
	"github.com/waltwang/nestworth-go/internal/testutil"
)

func TestStartupMigratesSupportedSchemasWithRecoveryCopies(t *testing.T) {
	ctx := t.Context()
	for _, schema := range []int{21, 22} {
		t.Run(fmt.Sprint(schema), func(t *testing.T) {
			_, paths := testPaths(t)
			if err := seedTestLedger(ctx, paths); err != nil {
				t.Fatal(err)
			}
			db, err := sqlite.Open(paths.database)
			if err != nil {
				t.Fatal(err)
			}
			original, err := testfixture.NewService(testfixture.Repository(db)).CurrentDatabasePreview(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if schema == 21 {
				testutil.Schema21(t, db.SQL)
			} else {
				if _, err := db.SQL.Exec("DROP TABLE investment_review_rule_priorities; PRAGMA user_version=22"); err != nil {
					t.Fatal(err)
				}
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			session, blocked, fatal := OpenStartup(ctx, paths)
			if blocked != nil || fatal != nil {
				t.Fatalf("supported startup failed: %v %v", blocked, fatal)
			}
			defer session.Close()
			var version int
			if err := session.DB.SQL.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != sqlite.CurrentSchemaVersion {
				t.Fatalf("migration schema %d %v", version, err)
			}
			post, err := testfixture.NewService(testfixture.Repository(session.DB)).CurrentDatabasePreview(ctx)
			if err != nil || post != original {
				t.Fatalf("migration altered financial records: %+v vs %+v %v", post, original, err)
			}
			recoveries, err := filepath.Glob(filepath.Join(paths.data, fmt.Sprintf(".nestworth-v%d-recovery-*", schema), fmt.Sprintf("original-v%d.sqlite", schema)))
			if err != nil || len(recoveries) != 1 {
				t.Fatalf("missing preserved original: %q %v", recoveries, err)
			}
			read, err := sqlite.OpenReadOnlyForVerify(recoveries[0])
			if err != nil {
				t.Fatal(err)
			}
			defer read.Close()
			if err := read.SQL.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != schema {
				t.Fatalf("original schema changed: %d %v", version, err)
			}
		})
	}
}

func TestBlockedStartupHoldsInstanceLockUntilVerifiedRestoreAndQuit(t *testing.T) {
	ctx := t.Context()
	_, source := testPaths(t)
	if err := seedTestLedger(ctx, source); err != nil {
		t.Fatal(err)
	}
	seed, err := OpenSession(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	app := testfixture.NewService(testfixture.Repository(seed.DB))
	app.SetBackup(backup.NewRuntime())
	app.SetLiveDatabasePath(source.database)
	original, err := app.CurrentDatabasePreview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "sample"+backup.FileExt)
	if _, err := app.CreateBackup(ctx, archive, nil); err != nil {
		t.Fatal(err)
	}
	if err := seed.Close(); err != nil {
		t.Fatal(err)
	}

	_, dest := testPaths(t)
	if err := os.MkdirAll(dest.data, 0o700); err != nil {
		t.Fatal(err)
	}
	broken := []byte("Invalid synthetic database")
	if err := os.WriteFile(dest.database, broken, 0o600); err != nil {
		t.Fatal(err)
	}
	blocked, problem, fatal := OpenStartup(ctx, dest)
	if fatal != nil || problem == nil || blocked == nil || blocked.DB != nil {
		t.Fatalf("unexpected blocked startup: %v %v %v", blocked, problem, fatal)
	}
	defer blocked.Close()
	if competing, _, fatal := OpenStartup(ctx, dest); competing != nil || !errors.Is(fatal, backup.ErrAlreadyRunning) {
		t.Fatalf("second process acquired blocked profile: %v %v", competing, fatal)
	}
	recovery := application.NewRecovery(dest.database, backup.NewRuntime(), nil)
	defer recovery.Shutdown()
	if _, err := recovery.InspectBackup(ctx, dest.database); err == nil {
		t.Fatal("bad archive accepted")
	}
	rejected, err := os.ReadFile(dest.database)
	if err != nil || !bytes.Equal(rejected, broken) {
		t.Fatalf("invalid archive modified database: %v", err)
	}
	preview, err := recovery.InspectBackup(ctx, archive)
	if err != nil || preview.HasOpenSession || preview.BackupHousehold != original.HouseholdName || preview.BackupActivities != original.Activities {
		t.Fatalf("blocked restore preview mismatch: %+v %v", preview, err)
	}
	recovery.DiscardPreview(preview.Token)
	if _, err := recovery.ConfirmRestore(ctx, application.RestoreConfirmInput{Token: preview.Token, Confirmation: "RESTORE", Acknowledged: true}); err == nil {
		t.Fatal("cancelled token replayed")
	}
	afterCancel, err := os.ReadFile(dest.database)
	if err != nil || !bytes.Equal(afterCancel, broken) {
		t.Fatalf("cancel changed database: %v", err)
	}

	preview, err = recovery.InspectBackup(ctx, archive)
	if err != nil {
		t.Fatal(err)
	}
	result, err := recovery.ConfirmRestore(ctx, application.RestoreConfirmInput{Token: preview.Token, Confirmation: "RESTORE", Acknowledged: true})
	if err != nil || !result.RestartRequired {
		t.Fatalf("restore failed: %+v %v", result, err)
	}
	if competing, _, fatal := OpenStartup(ctx, dest); competing != nil || !errors.Is(fatal, backup.ErrAlreadyRunning) {
		t.Fatalf("restore released lock before owner quit: %v %v", competing, fatal)
	}
	if err := blocked.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenSession(ctx, dest)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, err := testfixture.NewService(testfixture.Repository(reopened.DB)).CurrentDatabasePreview(ctx)
	if err != nil || got != original {
		t.Fatalf("reopened restored household differs: %+v vs %+v %v", got, original, err)
	}
	if _, err := os.Stat(backup.JournalPath(dest.database)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("restore journal not finalized: %v", err)
	}
}
