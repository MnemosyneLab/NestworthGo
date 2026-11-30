package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/testledger"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/infrastructure/backup"
	"github.com/waltwang/nestworth-go/internal/wailsapi/native"
)

// Exercise the actual Settings > Data > Create Backup control, replacing only
// the native picker completion and refresh drain. A worker must settle even
// when no subsequent frame consumes its buffered result (window shutdown).
func TestSettingsBackupPickerAndRefreshDrainSettleWithoutFrame(t *testing.T) {
	paths := prepareOnboardingProfile(t)
	if err := testledger.Seed(t.Context(), paths.DatabasePath(), paths.SettingsPath()); err != nil {
		t.Fatal(err)
	}
	service, _ := reopenOnboardingProfile(t, paths)
	service.SetBackup(backup.NewRuntime())
	service.SetLiveDatabasePath(paths.DatabasePath())
	recovery := application.NewRecovery(paths.DatabasePath(), backup.NewRuntime(), service)
	defer recovery.Shutdown()
	h, p := generalSettingsHarness(t)
	gateEntered, gateRelease := make(chan struct{}, 1), make(chan struct{})
	releaseGate := sync.OnceFunc(func() { close(gateRelease) })
	defer releaseGate()
	p.backup = newSettingsBackup(service, recovery, nil, func() {}, nil, backupRefreshGate(func() {
		gateEntered <- struct{}{}
		<-gateRelease
	}))
	archive := filepath.Join(t.TempDir(), "Synthetic"+backup.FileExt)
	await := func(signal <-chan struct{}, description string) {
		t.Helper()
		select {
		case <-signal:
		case <-time.After(5 * time.Second):
			t.Fatalf("timed out waiting for %s", description)
		}
	}
	assertNoArchive := func() {
		t.Helper()
		if _, err := os.Stat(archive); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("archive must not exist before picker and refresh drain settle: %v", err)
		}
	}
	assertNoRefresh := func() {
		t.Helper()
		select {
		case <-gateEntered:
			t.Fatal("refresh cancelled before a destination was accepted")
		default:
		}
	}
	h.click("Data", false)
	p.backup.wait()
	h.frame()
	for _, attempt := range []struct {
		name    string
		answer  desktopDialogResult
		err     error
		problem i18n.MessageID
	}{
		{name: "cancel", answer: desktopDialogResult{path: archive}, problem: i18n.NoMessage},
		{name: "picker error", err: errNativeDialogUnavailable, problem: i18n.BackupFailed},
		{name: "retry", answer: desktopDialogResult{path: archive, accepted: true}, problem: i18n.NoMessage},
	} {
		t.Run(attempt.name, func(t *testing.T) {
			promptEntered, promptRelease := make(chan struct{}), make(chan struct{})
			releasePrompt := sync.OnceFunc(func() { close(promptRelease) })
			defer releasePrompt()
			p.backup.dialogs = func(language i18n.Language) native.Dialogs {
				return &nativeDialogs{language: func() i18n.Language { return language }, prompt: func(desktopDialogRequest) (desktopDialogResult, error) {
					close(promptEntered)
					<-promptRelease
					return attempt.answer, attempt.err
				}}
			}
			h.click(i18n.English.Text(i18n.BackupCreateAction), false)
			await(promptEntered, "native picker")
			if !p.backup.busy() {
				t.Fatal("pending picker did not mark Settings Data busy")
			}
			assertNoRefresh()
			assertNoArchive()
			// This is the same unconditional worker wait used on window exit.
			settled := make(chan struct{})
			go func() { p.backup.wait(); close(settled) }()
			releasePrompt()
			if attempt.answer.accepted {
				await(gateEntered, "refresh drain")
				assertNoArchive()
				select {
				case <-settled:
					t.Fatal("backup settled while refresh drain was still blocked")
				default:
				}
				releaseGate()
			}
			// No frame/update is allowed to consume the result until after it
			// settles. This catches an unbuffered handoff or UI-owned completion.
			await(settled, "backup worker without frame polling")
			if !attempt.answer.accepted {
				assertNoRefresh()
				assertNoArchive()
			}
			h.frame()
			if p.backup.busy() || p.backup.problem != attempt.problem {
				t.Fatalf("picker completion did not restore usable Data settings: busy %v, problem %v", p.backup.busy(), p.backup.problem)
			}
			if attempt.answer.accepted {
				if p.backup.completed != backupCreate {
					t.Fatal("retry did not report successful backup")
				}
				if pkg, err := backup.ReadPackage(archive); err != nil || len(pkg.Database) == 0 {
					t.Fatalf("retry did not produce a verified archive: %v", err)
				}
				p.backup.wait()
			} else if p.backup.completed != 0 {
				t.Fatal("cancelled/failed picker reported a completed backup")
			}
		})
		if t.Failed() {
			return
		}
	}
}
