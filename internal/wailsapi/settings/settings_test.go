package settings_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/infrastructure/sqlite"
	"github.com/waltwang/nestworth-go/internal/jsoncodec"
	appsettings "github.com/waltwang/nestworth-go/internal/settings"
	"github.com/waltwang/nestworth-go/internal/wailsapi/apierror"
	"github.com/waltwang/nestworth-go/internal/wailsapi/household"
	"github.com/waltwang/nestworth-go/internal/wailsapi/settings"
	"github.com/waltwang/nestworth-go/internal/wailsapi/wailstest"
)

func newTestService(t *testing.T) *settings.Service {
	t.Helper()
	store := appsettings.NewStore(filepath.Join(t.TempDir(), "settings.json"))
	app := wailstest.NewService(t)
	return settings.NewService(store, app)
}

func defaultDTO() settings.SettingsDTO {
	value := appsettings.Default()
	return settings.SettingsDTO{
		SchemaVersion: value.SchemaVersion, Appearance: value.Appearance, Accent: value.Accent,
		Language: value.Language, Timezone: value.Timezone, WeekStart: value.WeekStart,
		DateFormat: value.DateFormat, TimeFormat: value.TimeFormat, Currency: value.Currency,
		DecimalSeparator: value.DecimalSeparator, GroupingSeparator: value.GroupingSeparator,
		DecimalPlaces: value.DecimalPlaces, WindowWidth: value.WindowWidth, WindowHeight: value.WindowHeight,
		FXProvider: value.FXProvider, QuoteCacheTTL: value.QuoteCacheTTL,
	}
}

func TestLoadReturnsDefaultsWhenNoFileExists(t *testing.T) {
	settingsPath := filepath.Join(t.TempDir(), "settings.json")
	service := settings.NewService(appsettings.NewStore(settingsPath), wailstest.NewService(t))
	want := defaultDTO()
	want.LogFilePath = filepath.Join(filepath.Dir(settingsPath), "logs", "nestworth.log")
	value, err := service.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if value != want {
		t.Fatalf("Load() = %+v, want defaults", value)
	}
}

func TestSaveAndLoadRoundTrip(t *testing.T) {
	service := newTestService(t)
	updated := defaultDTO()
	updated.Appearance = appsettings.AppearanceDark
	updated.Language = appsettings.LanguageZhCN
	if err := service.Save(updated); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := service.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.Appearance != appsettings.AppearanceDark || loaded.Language != appsettings.LanguageZhCN {
		t.Fatalf("loaded = %+v, want dark/zh-CN", loaded)
	}
}

func TestSaveFailurePreservesSettingsAndRuntimeUntilRetry(t *testing.T) {
	dir := t.TempDir()
	path, database := filepath.Join(dir, "settings.json"), filepath.Join(dir, "nestworth.db")
	open := func() (*sqlite.DB, *sqlite.ConfigurationRepository, *appsettings.Store, *application.Service, *settings.Service) {
		t.Helper()
		db, err := sqlite.Open(database)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = db.Close() })
		repo := sqlite.NewConfigurationRepository(db)
		store := appsettings.NewStore(path)
		if err := store.Attach(repo); err != nil {
			t.Fatal(err)
		}
		ledger := application.NewService(sqlite.NewRepository(db))
		return db, repo, store, ledger, settings.NewService(store, ledger)
	}
	db, repo, _, ledger, service := open()
	if _, err := service.SaveCoinGeckoAPIKey("synthetic-d2-provider-key"); err != nil {
		t.Fatal(err)
	}
	before, found, err := repo.LoadConfiguration("settings")
	if err != nil || !found {
		t.Fatalf("load durable defaults: found=%v err=%v", found, err)
	}
	// A byte-exact rollback must keep the original layout too.
	before = append([]byte("\n "), before...)
	if err := repo.SaveConfiguration("settings", before); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(dir, "prior-settings.json")
	if err := os.Rename(path, backup); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	updated := defaultDTO()
	updated.Timezone = "Asia/Singapore"
	updated.Appearance = appsettings.AppearanceDark
	updated.QuoteCacheTTL = appsettings.QuoteCacheTTL1h
	if err := service.Save(updated); err == nil {
		t.Fatal("expected the settings file replacement to fail")
	}
	if ledger.QuoteCacheTTL() != 12*time.Hour {
		t.Error("failed save applied a new runtime quote-cache duration")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(backup, path); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	_, repo, store, ledger, service := open()
	after, found, err := repo.LoadConfiguration("settings")
	if err != nil || !found || !bytes.Equal(before, after) {
		t.Error("failed save changed the prior durable document after reopen")
	}
	original, err := store.Load()
	if err != nil || original.Timezone != appsettings.TimezoneSystem || original.Appearance != appsettings.AppearanceSystem ||
		original.QuoteCacheTTL != appsettings.QuoteCacheTTL12h || original.CoinGeckoAPIKey != "synthetic-d2-provider-key" {
		t.Error("reopened preferences do not match the state before the failed save")
	}
	if err := service.Save(updated); err != nil {
		t.Fatalf("retry Save: %v", err)
	}
	got, err := store.Load()
	if err != nil || got.Timezone != updated.Timezone || got.Appearance != updated.Appearance ||
		got.QuoteCacheTTL != updated.QuoteCacheTTL || ledger.QuoteCacheTTL() != time.Hour || got.CoinGeckoAPIKey != "synthetic-d2-provider-key" {
		t.Fatal("retry failed to apply the preferences and runtime TTL while retaining the provider key")
	}
}

func TestSaveRejectsInvalidSettings(t *testing.T) {
	service := newTestService(t)
	invalid := defaultDTO()
	invalid.Appearance = "not-a-real-appearance"
	err := service.Save(invalid)
	if err == nil {
		t.Fatal("want a validation error for an invalid appearance")
	}
	wireErr, ok := apierror.Parse(err.Error())
	if !ok || wireErr.Code != "validation" {
		t.Fatalf("err = %v, want validation", err)
	}
}

func TestSaveRejectsUnsupportedFXProvider(t *testing.T) {
	service := newTestService(t)
	invalid := defaultDTO()
	invalid.FXProvider = "does-not-exist"
	err := service.Save(invalid)
	if err == nil {
		t.Fatal("want a validation error for an unsupported FX provider before it ever reaches SetFXProvider")
	}
}

func TestResetRestoresDefaults(t *testing.T) {
	settingsPath := filepath.Join(t.TempDir(), "settings.json")
	service := settings.NewService(appsettings.NewStore(settingsPath), wailstest.NewService(t))
	want := defaultDTO()
	want.LogFilePath = filepath.Join(filepath.Dir(settingsPath), "logs", "nestworth.log")
	updated := defaultDTO()
	updated.Appearance = appsettings.AppearanceDark
	if err := service.Save(updated); err != nil {
		t.Fatalf("Save: %v", err)
	}
	reset, err := service.Reset()
	if err != nil {
		t.Fatalf("Reset: %v", err)
	}
	if reset != want {
		t.Fatalf("Reset() = %+v, want defaults", reset)
	}
	loaded, err := service.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded != want {
		t.Fatalf("Load() after Reset = %+v, want defaults", loaded)
	}
}

func TestResetExplicitlyRecoversMalformedSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"appearance":`), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	service := settings.NewService(appsettings.NewStore(path), nil)

	if _, err := service.Reset(); err != nil {
		t.Fatalf("Reset: %v", err)
	}
	loaded, err := appsettings.NewStore(path).Load()
	if err != nil {
		t.Fatalf("Load after explicit reset: %v", err)
	}
	if loaded != appsettings.Default() {
		t.Fatalf("Load after explicit reset = %#v, want defaults %#v", loaded, appsettings.Default())
	}
}

func TestSaveReturnsBusyDuringExclusive(t *testing.T) {
	store := appsettings.NewStore(filepath.Join(t.TempDir(), "settings.json"))
	app := wailstest.NewService(t)
	service := settings.NewService(store, app)
	started := make(chan struct{})
	release := make(chan struct{})
	go func() {
		_ = app.WithExclusive(context.Background(), application.ExclusiveBackup, func(context.Context) error {
			close(started)
			<-release
			return nil
		})
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("exclusive operation did not start")
	}
	err := service.Save(defaultDTO())
	close(release)
	if err == nil {
		t.Fatal("expected settings save to be busy during backup")
	}
	wireErr, ok := apierror.Parse(err.Error())
	if !ok || wireErr.Code != "backup_restore_busy" {
		t.Fatalf("err = %v, want backup_restore_busy", err)
	}
}

func TestSettingsDTOUsesCamelCaseWireKeys(t *testing.T) {
	payload, err := jsoncodec.Marshal(defaultDTO())
	if err != nil {
		t.Fatal(err)
	}
	encoded := string(payload)
	for _, key := range []string{"schemaVersion", "weekStart", "dateFormat", "fxProvider", "quoteCacheTTL"} {
		if !strings.Contains(encoded, `"`+key+`"`) {
			t.Fatalf("payload = %s, missing camelCase key %q", encoded, key)
		}
	}
	for _, key := range []string{"schema_version", "week_start", "date_format", "fx_provider", "quote_cache_ttl"} {
		if strings.Contains(encoded, `"`+key+`"`) {
			t.Fatalf("payload = %s, contains persisted snake_case key %q", encoded, key)
		}
	}
}

func TestLoggingPreferencesRoundTripAndReset(t *testing.T) {
	service := newTestService(t)
	value, err := service.Load()
	if err != nil {
		t.Fatal(err)
	}
	if value.LogLevel != "" || !strings.HasSuffix(value.LogFilePath, filepath.Join("logs", "nestworth.log")) {
		t.Fatalf("unexpected log defaults: %+v", value)
	}
	value.LogLevel = "debug"
	value.LogFilePath = "/ignored-client-path"
	if err := service.Save(value); err != nil {
		t.Fatal(err)
	}
	saved, err := service.Load()
	if err != nil || saved.LogLevel != "debug" || saved.LogFilePath == value.LogFilePath {
		t.Fatalf("logging round trip: %+v %v", saved, err)
	}
	value.LogLevel = "invalid"
	if err := service.Save(value); err == nil {
		t.Fatal("accepted invalid log level")
	}
	reset, err := service.Reset()
	if err != nil || reset.LogLevel != "" || reset.LogFilePath == "" {
		t.Fatalf("logging reset: %+v %v", reset, err)
	}
}

func TestCoinGeckoKeyConfigurationPersistsWithoutReturningTheSecret(t *testing.T) {
	store := appsettings.NewStore(filepath.Join(t.TempDir(), "settings.json"))
	service := settings.NewService(store, nil)

	missing, err := service.CoinGeckoKeyStatus()
	if err != nil {
		t.Fatalf("CoinGeckoKeyStatus before save: %v", err)
	}
	if missing.Configured {
		t.Fatalf("missing status = %+v", missing)
	}

	saved, err := service.SaveCoinGeckoAPIKey("  session-test-key  ")
	if err != nil {
		t.Fatalf("SaveCoinGeckoAPIKey: %v", err)
	}
	if !saved.Configured {
		t.Fatalf("saved status = %+v", saved)
	}
	encoded, err := jsoncodec.Marshal(saved)
	if err != nil {
		t.Fatalf("marshal saved status: %v", err)
	}
	if strings.Contains(string(encoded), "session-test-key") {
		t.Fatal("CoinGecko key leaked through the status DTO")
	}

	loaded, err := store.Load()
	if err != nil || loaded.CoinGeckoAPIKey != "session-test-key" {
		t.Fatalf("settings key = %q, err = %v", loaded.CoinGeckoAPIKey, err)
	}

	deleted, err := service.DeleteCoinGeckoAPIKey()
	if err != nil {
		t.Fatalf("DeleteCoinGeckoAPIKey: %v", err)
	}
	if deleted.Configured {
		t.Fatalf("deleted status = %+v", deleted)
	}
}

func TestGeneralSettingsSaveAndResetPreserveCoinGeckoKey(t *testing.T) {
	store := appsettings.NewStore(filepath.Join(t.TempDir(), "settings.json"))
	service := settings.NewService(store, nil)
	if _, err := service.SaveCoinGeckoAPIKey("keep-me"); err != nil {
		t.Fatalf("SaveCoinGeckoAPIKey: %v", err)
	}
	updated := defaultDTO()
	updated.Appearance = appsettings.AppearanceDark
	if err := service.Save(updated); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := store.Load()
	if err != nil || loaded.CoinGeckoAPIKey != "keep-me" {
		t.Fatalf("key after Save = %q, err = %v", loaded.CoinGeckoAPIKey, err)
	}
	if _, err := service.Reset(); err != nil {
		t.Fatalf("Reset: %v", err)
	}
	loaded, err = store.Load()
	if err != nil || loaded.CoinGeckoAPIKey != "keep-me" {
		t.Fatalf("key after Reset = %q, err = %v", loaded.CoinGeckoAPIKey, err)
	}
}

func TestFollowSystemLanguagePersistsPreferenceAndSeedsLocalizedDirectory(t *testing.T) {
	for _, test := range []struct {
		language    appsettings.Language
		institution string
		group       string
	}{
		{appsettings.LanguageZhTW, "預設機構", "預設分組"},
		{appsettings.LanguageJa, "既定の金融機関", "既定のグループ"},
	} {
		t.Run(string(test.language), func(t *testing.T) {
			store := appsettings.NewStore(filepath.Join(t.TempDir(), "settings.json"))
			ledger := wailstest.NewService(t)
			var changes []appsettings.Language
			service := settings.NewServiceWithLanguage(store, ledger, test.language, func(language appsettings.Language) {
				changes = append(changes, language)
			})
			english := defaultDTO()
			english.Language = appsettings.LanguageEnglish
			if err := service.Save(english); err != nil {
				t.Fatal(err)
			}
			got, err := service.Reset()
			if err != nil {
				t.Fatal(err)
			}
			if got.Language != appsettings.LanguageSystem || got.SystemLanguage != test.language {
				t.Fatalf("reset language = %q / %q", got.Language, got.SystemLanguage)
			}
			if len(changes) != 2 || changes[0] != appsettings.LanguageEnglish || changes[1] != test.language {
				t.Fatalf("language notifications = %v", changes)
			}

			ctx := context.Background()
			api := household.NewService(ledger)
			if err := api.CompleteOnboarding(ctx, household.CompleteOnboardingRequest{
				HouseholdName: "Synthetic household",
				BaseCurrency:  "TWD",
				MemberNames:   []string{"Synthetic member"},
			}); err != nil {
				t.Fatal(err)
			}
			result, err := api.Bootstrap(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Institutions) != 1 || result.Institutions[0].Name != test.institution ||
				len(result.Groups) != 1 || result.Groups[0].Name != test.group {
				t.Fatalf("default directory = %+v / %+v", result.Institutions, result.Groups)
			}
		})
	}
}
