package desktop

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/pilot"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/testledger"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/infrastructure/backup"
	"github.com/waltwang/nestworth-go/internal/infrastructure/sqlite"
	"github.com/waltwang/nestworth-go/internal/settings"
	"github.com/waltwang/nestworth-go/internal/testfixture"
	"github.com/waltwang/nestworth-go/internal/wailsapi/native"
)

type backupTestDialogs struct {
	save, open string
	replace    bool
}

func (d backupTestDialogs) SaveFile(string, string, string, string) (string, error) {
	return d.save, nil
}
func (d backupTestDialogs) OpenFile(string, string, string) (string, error) { return d.open, nil }
func (d backupTestDialogs) ConfirmReplace(string) (bool, error)             { return d.replace, nil }

func TestSettingsLocalBackupExportAndRestoreRoundTrip(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	t.Setenv("NESTWORTH_DATABASE_PATH", filepath.Join(root, "nestworth.db"))
	t.Setenv("NESTWORTH_SETTINGS_PATH", filepath.Join(root, "settings.json"))
	paths, err := pilot.PathsFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if err := testledger.Seed(ctx, paths.DatabasePath(), paths.SettingsPath()); err != nil {
		t.Fatal(err)
	}
	session, err := pilot.OpenSession(ctx, paths)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	service := testfixture.NewService(testfixture.Repository(session.DB))
	testfixture.SetClock(service, func() time.Time { return testledger.HistoryStart().AddDate(0, 0, 25) })
	service.SetBackup(backup.NewRuntime())
	service.SetLiveDatabasePath(paths.DatabasePath())
	original, err := service.CurrentDatabasePreview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	accounts, err := service.ListAccounts(ctx, domain.AccountFilter{})
	if err != nil || len(accounts) != 1 || accounts[0].LatestValue == nil {
		t.Fatalf("expected one seeded balance: %+v %v", accounts, err)
	}
	bank := accounts[0]
	originalAmount := bank.LatestValue.Amount.CanonicalAmount()
	originalInstitutions, err := service.ListInstitutions(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	store := settings.NewStore(paths.SettingsPath())
	if err := store.Attach(sqlite.NewConfigurationRepository(session.DB)); err != nil {
		t.Fatal(err)
	}
	saved, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	saved.Appearance, saved.DateFormat = settings.AppearanceDark, settings.DateFormatDayFirst
	if err := store.Save(saved); err != nil {
		t.Fatal(err)
	}
	recovery := application.NewRecovery(paths.DatabasePath(), backup.NewRuntime(), service)
	clock := time.Now()
	recovery.SetClock(func() time.Time { return clock })
	defer recovery.Shutdown()
	h, p := generalSettingsHarness(t)
	quit, refreshes := 0, 0
	p.backup = newSettingsBackup(service, recovery, store, func() {}, func() { quit++ }, backupRefreshGate(func() { refreshes++ }))
	d := backupTestDialogs{}
	p.backup.dialogs = func(i18n.Language) native.Dialogs { return d }
	click := func(id i18n.MessageID) { h.click(i18n.English.Text(id), false) }
	wait := func() { p.backup.wait(); h.frame() }
	h.click("Data", false)
	wait()
	click(i18n.BackupCreateAction)
	wait()
	if refreshes != 0 || p.backup.completed != 0 || p.backup.problem != i18n.NoMessage {
		t.Fatal("cancelled picker performed backup")
	}
	d.save = filepath.Join(root, "synthetic-backup")
	click(i18n.BackupCreateAction)
	wait()
	wait()
	archive := d.save + backup.FileExt
	if p.backup.completed != backupCreate || p.backup.status == nil || !p.backup.status.Available || refreshes != 1 {
		t.Fatalf("backup not reflected in Settings: %+v", p.backup.status)
	}
	if pkg, err := backup.ReadPackage(archive); err != nil || len(pkg.Database) == 0 {
		t.Fatalf("invalid created backup: %v", err)
	}

	d.save = filepath.Join(root, "keep.nestworth.json")
	if err := os.WriteFile(d.save, []byte("keep existing export"), 0o600); err != nil {
		t.Fatal(err)
	}
	click(i18n.BackupExportAction)
	wait()
	if got, err := os.ReadFile(d.save); err != nil || string(got) != "keep existing export" {
		t.Fatalf("declined replace changed export: %v", err)
	}
	d.save = filepath.Join(d.save, "bad-destination")
	click(i18n.BackupExportAction)
	wait()
	if p.backup.problem == i18n.NoMessage {
		t.Fatal("failed export lacked error")
	}
	d.save = filepath.Join(root, "synthetic-export")
	click(i18n.BackupExportAction)
	wait()
	if got, err := os.ReadFile(d.save + ".nestworth.json"); err != nil || !bytes.Contains(got, []byte("com.nestworth.export")) {
		t.Fatalf("retry did not export: %v", err)
	}

	if _, err := service.CreateInstitution(ctx, "Synthetic after backup", domain.InstitutionBank); err != nil {
		t.Fatal(err)
	}
	changed := saved
	changed.Appearance, changed.DateFormat = settings.AppearanceLight, settings.DateFormatISO
	if err := store.Save(changed); err != nil {
		t.Fatal(err)
	}
	if _, err := testfixture.AppendAccountValue(service, ctx, bank.Account.ID, "99.50", ""); err != nil {
		t.Fatal(err)
	}
	d.open = filepath.Join(root, "bad-backup")
	if err := os.WriteFile(d.open, []byte("invalid archive"), 0o600); err != nil {
		t.Fatal(err)
	}
	click(i18n.BackupRestoreAction)
	wait()
	if p.backup.preview != nil || p.backup.problem != i18n.BackupInvalid {
		t.Fatal("bad backup was not visibly rejected")
	}
	d.open = archive
	click(i18n.BackupRestoreAction)
	wait()
	if p.backup.preview == nil || p.backup.preview.BackupActivities != original.Activities || p.backup.ready() {
		t.Fatal("restore preview incorrect or unguarded")
	}
	click(i18n.SettingsCancel)
	wait()
	if p.backup.preview != nil || quit != 0 {
		t.Fatal("cancelled restore changed session")
	}
	rows, err := service.ListInstitutions(ctx, false)
	if err != nil || len(rows) != len(originalInstitutions)+1 {
		t.Fatalf("cancel changed current institutions: %d %v", len(rows), err)
	}
	accounts, err = service.ListAccounts(ctx, domain.AccountFilter{})
	if err != nil || accounts[0].LatestValue.Amount.CanonicalAmount() != "99.5" {
		t.Fatalf("cancel did not preserve the newer amount: %+v %v", accounts, err)
	}
	h.focused(&p.backup.restoreButton)
	click(i18n.BackupRestoreAction)
	wait()
	h.click(i18n.English.Text(i18n.BackupTypeConfirm), true)
	h.router.Queue(key.EditEvent{Text: "RESTORE"})
	h.frame()
	if p.backup.ready() {
		t.Fatal("typed confirmation without acknowledgment accepted")
	}
	click(i18n.BackupAcknowledge)
	if !p.backup.ready() {
		t.Fatal("review did not accept both guards")
	}
	clock = clock.Add(application.RestorePreviewTTL + time.Second)
	click(i18n.BackupReplaceConfirm)
	wait()
	if p.backup.problem != i18n.BackupPreviewExpired || p.backup.preview != nil || quit != 0 {
		t.Fatal("expired restore did not fail safely for retry")
	}
	click(i18n.BackupRestoreAction)
	wait()
	h.click(i18n.English.Text(i18n.BackupTypeConfirm), true)
	h.router.Queue(key.EditEvent{Text: "RESTORE"})
	h.frame()
	click(i18n.BackupAcknowledge)
	click(i18n.BackupRestoreChrome)
	click(i18n.BackupRestoreFormat)
	click(i18n.BackupReplaceConfirm)
	wait()
	if quit != 1 || !p.backup.restart {
		t.Fatal("confirmed restore did not request safe quit")
	}
	if err := session.Close(); err != nil {
		t.Fatalf("close after Restore failed: %v", err)
	}
	reopened, err := pilot.OpenSession(ctx, paths)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	read := testfixture.NewService(testfixture.Repository(reopened.DB))
	now, err := read.CurrentDatabasePreview(ctx)
	if err != nil || now != original {
		t.Fatalf("restored readback differs: %+v vs %+v %v", now, original, err)
	}
	rows, err = read.ListInstitutions(ctx, false)
	if err != nil || len(rows) != len(originalInstitutions) {
		t.Fatalf("restored institution count: %d %v", len(rows), err)
	}
	accounts, err = read.ListAccounts(ctx, domain.AccountFilter{})
	if err != nil || len(accounts) != 1 || accounts[0].LatestValue.Amount.CanonicalAmount() != originalAmount {
		t.Fatalf("restore did not recover the exact original amount %q: %+v %v", originalAmount, accounts, err)
	}
	reopenedStore := settings.NewStore(paths.SettingsPath())
	if err := reopenedStore.Attach(sqlite.NewConfigurationRepository(reopened.DB)); err != nil {
		t.Fatal(err)
	}
	restoredPrefs, err := reopenedStore.Load()
	if err != nil || restoredPrefs.Appearance != saved.Appearance || restoredPrefs.DateFormat != saved.DateFormat {
		t.Fatalf("selected presentation preferences did not restore: %v, %v, %v", restoredPrefs.Appearance, restoredPrefs.DateFormat, err)
	}
}

func TestFirstLaunchRestoreBeforeHousehold(t *testing.T) {
	ctx := t.Context()
	sourcePaths := prepareOnboardingProfile(t)
	if err := testledger.Seed(ctx, sourcePaths.DatabasePath(), sourcePaths.SettingsPath()); err != nil {
		t.Fatal(err)
	}
	source, sourceSession := reopenOnboardingProfile(t, sourcePaths)
	source.SetBackup(backup.NewRuntime())
	source.SetLiveDatabasePath(sourcePaths.DatabasePath())
	want, err := source.CurrentDatabasePreview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "existing"+backup.FileExt)
	if _, err := source.CreateBackup(ctx, archive, nil); err != nil {
		t.Fatal(err)
	}
	if err := sourceSession.Close(); err != nil {
		t.Fatal(err)
	}
	paths := prepareOnboardingProfile(t)
	service, session := reopenOnboardingProfile(t, paths)
	prefs := onboardedPreferenceState(t, paths, service, session)
	recovery := application.NewRecovery(paths.DatabasePath(), backup.NewRuntime(), service)
	defer recovery.Shutdown()
	prefs.wait()
	h := newShellHarnessWithPages(t, ledgerPages{prefs: prefs})
	h.size = image.Pt(700, 460)
	quit := 0
	b := &h.shell.settingsPage.backup
	*b = newSettingsBackup(service, recovery, nil, func() {}, func() { quit++ }, nil)
	b.dialogs = func(i18n.Language) native.Dialogs { return backupTestDialogs{open: archive} }
	page := newOnboardingPage(ctx, service, func() time.Time { return onboardingTestTime }, func() {})
	page.backup = b
	h.shell.onboarding = page
	page.read()
	page.workers.Wait()
	h.frame()
	if !page.form {
		t.Fatal("fresh ledger did not open onboarding")
	}
	click := func(id i18n.MessageID) { h.click(i18n.English.Text(id), false) }
	wait := func() { b.wait(); h.frame() }
	click(i18n.BackupRestoreAction)
	wait()
	if b.preview == nil || b.mode != restoreOnboarding || b.preview.BackupHousehold != want.HouseholdName {
		t.Fatalf("first launch restore did not review existing household: %+v", b.preview)
	}
	click(i18n.SettingsCancel)
	wait()
	empty, err := service.CurrentDatabasePreview(ctx)
	if err != nil || empty.HouseholdName != "" || empty.Accounts != 0 || empty.Activities != 0 || quit != 0 || page.attempted {
		t.Fatalf("cancelled first-launch restore created household/history: %+v %v", empty, err)
	}
	// The review itself must remain accessible at the compact size.
	click(i18n.BackupRestoreAction)
	wait()
	h.router.Source().Execute(key.FocusCmd{Tag: &b.confirmation.Editor})
	// A compact review scrolls; use the keyboard to supply the guards in
	// their own controls rather than depending on a physical pointer.
	h.press(key.NamePageDown)
	h.click(i18n.English.Text(i18n.BackupTypeConfirm), true)
	h.router.Queue(key.EditEvent{Text: "RESTORE"})
	h.frame()
	click(i18n.BackupOnboardingAcknowledge)
	if !b.ready() {
		t.Fatal("onboarding restore confirmation not ready")
	}
	click(i18n.BackupOnboardingConfirm)
	wait()
	if quit != 1 || !b.restart || page.attempted {
		t.Fatal("first-launch restore did not quit without onboarding submission")
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	read, _ := reopenOnboardingProfile(t, paths)
	got, err := read.CurrentDatabasePreview(ctx)
	if err != nil || got != want {
		t.Fatalf("restored first-launch ledger differs: %+v vs %+v %v", got, want, err)
	}
}

func TestBlockedStartupPresentationNeverWritesSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	store := settings.NewStore(path)
	value := settings.Default()
	value.Language, value.Appearance, value.Accent = settings.LanguageJa, settings.AppearanceDark, settings.AccentPeach
	value.DateFormat, value.TimeFormat = settings.DateFormatDayFirst, settings.TimeFormat12
	value.Timezone = "Asia/Tokyo"
	if err := store.Save(value); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	state := blockedPreferenceState(t.Context(), store, func() {})
	appearance := state.appearance()
	if appearance.language != i18n.Japanese || !appearance.dark || state.saved.Accent != settings.AccentPeach || state.saved.DateFormat != value.DateFormat || state.saved.TimeFormat != value.TimeFormat || state.displayLocation().String() != "Asia/Tokyo" {
		t.Fatalf("blocked startup presentation did not follow saved settings: %+v", state.saved)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("blocked startup replaced saved settings: %v", err)
	}
	invalid := []byte("synthetic malformed settings")
	if err := os.WriteFile(path, invalid, 0o600); err != nil {
		t.Fatal(err)
	}
	fallback := blockedPreferenceState(t.Context(), store, func() {})
	if fallback.saved.Language != settings.LanguageSystem || fallback.saved.Appearance != settings.AppearanceSystem {
		t.Fatalf("invalid settings did not use system fallback: %+v", fallback.saved)
	}
	after, err = os.ReadFile(path)
	if err != nil || !bytes.Equal(invalid, after) {
		t.Fatalf("blocked startup rewrote malformed settings: %v", err)
	}
}
