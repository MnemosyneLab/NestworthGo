package desktop

import (
	"context"
	"image"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/google/uuid"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/assistant"
	"github.com/waltwang/nestworth-go/internal/infrastructure/aicredentials"
	"github.com/waltwang/nestworth-go/internal/infrastructure/aistate"
	"github.com/waltwang/nestworth-go/internal/infrastructure/aiusage"
	"github.com/waltwang/nestworth-go/internal/infrastructure/sqlite"
	"github.com/waltwang/nestworth-go/internal/settings"
)

type aiSettingsFixture struct {
	runtime     *assistant.Runtime
	credentials assistant.Credentials
	repo        *sqlite.ConfigurationRepository
	usage       *aiusage.Store
	close       func()
}

func openAISettingsFixture(t *testing.T, dir string) aiSettingsFixture {
	t.Helper()
	db, err := sqlite.Open(filepath.Join(dir, "synthetic-ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	repo := sqlite.NewConfigurationRepository(db)
	credentials := aicredentials.New(repo)
	private := filepath.Join(dir, "private-ai")
	state, err := aistate.Open(private, "synthetic-settings-ledger")
	if err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	usage, err := aiusage.Open(private)
	if err != nil {
		_ = state.Close()
		_ = db.Close()
		t.Fatal(err)
	}
	runtime, err := assistant.NewRuntime(assistant.Options{
		Ledger: "synthetic-settings-ledger", Store: state, Credentials: credentials, Usage: usage,
		Validate: func(ctx context.Context) bool { return ctx.Err() == nil },
		Factory: func(context.Context, assistant.ModelConfig, []byte, string) (assistant.Engine, error) {
			t.Error("credential and usage settings must never start a provider request")
			return nil, assistant.ErrUnavailable
		},
	})
	if err != nil {
		_ = usage.Close()
		_ = state.Close()
		_ = db.Close()
		t.Fatal(err)
	}
	return aiSettingsFixture{runtime: runtime, credentials: credentials, repo: repo, usage: usage, close: func() {
		if err := runtime.Close(); err != nil {
			t.Error(err)
		}
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	}}
}

func settleAISettings(h *previewHarness, page *settingsPage) {
	h.t.Helper()
	for range 4 {
		page.prefs.wait()
		h.frame()
	}
}

func openAISettingsPage(t *testing.T, f aiSettingsFixture) (*previewHarness, *settingsPage) {
	t.Helper()
	h, page := generalSettingsHarness(t)
	page.ai.runtime = f.runtime
	h.now = time.Date(2026, time.November, 30, 8, 0, 0, 0, time.UTC)
	h.click(i18n.English.Text(i18n.SettingsAgentTab), false)
	settleAISettings(h, page)
	return h, page
}

func assertAIKey(t *testing.T, f aiSettingsFixture, want string) {
	t.Helper()
	var actual string
	err := f.credentials.With(t.Context(), func(key []byte) error {
		actual = string(key)
		return nil
	})
	if want == "" {
		if err == nil {
			t.Fatal("expected no saved credential")
		}
	} else if err != nil || actual != want {
		t.Fatal("credential readback did not match the synthetic entered value")
	}
}

func typeAIKey(h *previewHarness, keyText string) {
	h.t.Helper()
	h.click(i18n.English.Text(i18n.AISettingsKey), true)
	h.router.Queue(key.EditEvent{Text: keyText})
	h.frame()
}

func TestSettingsAICredentialsAndModelConfigThroughFrameAndReopen(t *testing.T) {
	dir := t.TempDir()
	f := openAISettingsFixture(t, dir)
	defer func() { f.close() }()
	if err := f.repo.SaveConfiguration("settings", []byte("synthetic-independent-provider")); err != nil {
		t.Fatal(err)
	}
	h, page := openAISettingsPage(t, f)
	a := &page.ai
	page.edit(i18n.SettingsQuoteCacheTTL, settings.QuoteCacheTTL1h)
	assertPageLabel(t, &h.router, i18n.English.Text(i18n.AISettingsKeyMissing))
	h.router.Source().Execute(key.FocusCmd{Tag: &page.tabs[settingsAgent]})
	h.frame()
	h.press(key.NameTab)
	h.focused(&a.input.Editor)
	// Invalid input is refused by the shared service. Plaintext does not
	// survive the failed request; entering a valid value can be retried.
	before := f.runtime.Snapshot()
	typeAIKey(h, "invalid fixture key")
	if a.input.Editor.Mask == 0 {
		t.Fatal("AI input was unmasked by default")
	}
	h.click(i18n.English.Text(i18n.AISettingsKeySave), false)
	settleAISettings(h, page)
	assertPageLabel(t, &h.router, i18n.English.Text(i18n.AISettingsKeyError))
	assertAIKey(t, f, "")
	if a.input.Text() != "" || f.runtime.Snapshot().Revision != before.Revision {
		t.Fatal("failed write retained key or changed runtime revision")
	}
	typeAIKey(h, "synthetic-ai-settings-first-key")
	h.click(i18n.English.Text(i18n.SettingsSecretShow), false)
	if a.input.Editor.Mask != 0 {
		t.Fatal("could not reveal new input")
	}
	h.click(i18n.English.Text(i18n.AISettingsKeySave), false)
	settleAISettings(h, page)
	assertAIKey(t, f, "synthetic-ai-settings-first-key")
	status := f.runtime.Snapshot()
	if status.Credentials != "present" || status.Available || status.Config.Enabled || status.FullAccess ||
		a.input.Text() != "" || a.input.Editor.Mask == 0 {
		t.Fatal("saving a key activated AI or retained new plaintext")
	}
	h.focused(&a.replace)
	h.click(i18n.English.Text(i18n.SettingsSecretReplace), false)
	h.focused(&a.input.Editor)
	typeAIKey(h, "synthetic-ai-do-not-save")
	h.click(i18n.English.Text(i18n.SettingsCancel), false)
	h.frame()
	assertAIKey(t, f, "synthetic-ai-settings-first-key")
	if f.runtime.Snapshot().Revision != status.Revision || a.input.Text() != "" {
		t.Fatal("cancel wrote credentials or retained a secret")
	}
	h.click(i18n.English.Text(i18n.SettingsSecretReplace), false)
	typeAIKey(h, "synthetic-ai-do-not-save")
	h.click(i18n.English.Text(i18n.SettingsMarketTab), false)
	if a.input.Text() != "" || a.input.Editor.Mask == 0 {
		t.Fatal("tab exit did not retire new credential input")
	}
	h.click(i18n.English.Text(i18n.SettingsAgentTab), false)
	settleAISettings(h, page)
	h.click(i18n.English.Text(i18n.SettingsSecretReplace), false)
	typeAIKey(h, "synthetic-ai-settings-replaced-key")
	h.click(i18n.English.Text(i18n.AISettingsKeySave), false)
	settleAISettings(h, page)
	assertAIKey(t, f, "synthetic-ai-settings-replaced-key")
	// Explicit model list and activation are separate from saving the key,
	// with a shared offline catalogue and manual ID validation.
	model := assistant.ModelCatalog()[0].ID
	h.click(model, false)
	h.click(i18n.English.Text(i18n.AISettingsModel), true)
	h.router.Queue(key.EditEvent{Text: "fixture-custom-model"})
	h.frame()
	h.click(i18n.English.Text(i18n.AISettingsModelAdd), false)
	h.frame()
	if !slices.Equal(a.selectedModels(), []string{model, "fixture-custom-model"}) {
		t.Fatalf("model draft order not preserved: %v", a.selectedModels())
	}
	h.click(i18n.English.Text(i18n.AISettingsEnable), false)
	h.frame()
	if !a.enabled.Value {
		t.Fatal("explicit activation checkbox did not update draft")
	}
	// A concurrent config update moves the authoritative revision after
	// the form was opened. The stale explicit submission must not enable AI.
	previous := f.runtime.Snapshot()
	if err := f.runtime.Configure(t.Context(), previous.Epoch, previous.Revision, previous.Config); err != nil {
		t.Fatal(err)
	}
	advanced := f.runtime.Snapshot()
	h.click(i18n.English.Text(i18n.AISettingsConfigSave), false)
	settleAISettings(h, page)
	assertPageLabel(t, &h.router, i18n.English.Text(i18n.AISettingsConfigError))
	if status := f.runtime.Snapshot(); status.Revision != advanced.Revision || status.Available {
		t.Fatal("stale model submission advanced revision or activated AI")
	}
	// Reloaded authoritative status supports a fresh reviewed selection.
	h.click(model, false)
	h.click(i18n.English.Text(i18n.AISettingsModel), true)
	h.router.Queue(key.EditEvent{Text: "fixture-custom-model"})
	h.frame()
	h.click(i18n.English.Text(i18n.AISettingsModelAdd), false)
	h.frame()
	if !slices.Equal(a.selectedModels(), []string{model, "fixture-custom-model"}) {
		t.Fatalf("retry model draft differs: %v", a.selectedModels())
	}
	h.click(i18n.English.Text(i18n.AISettingsEnable), false)
	h.frame()
	if !a.enabled.Value || !a.configDraft().Valid() {
		t.Fatalf("retry checkbox/model draft not ready: config=%+v", a.configDraft())
	}
	h.click(i18n.English.Text(i18n.AISettingsConfigSave), false)
	settleAISettings(h, page)
	config := f.runtime.Snapshot()
	if !config.Available || !config.Config.Enabled || config.FullAccess ||
		!slices.Equal(config.Config.Models(), []string{model, "fixture-custom-model"}) {
		t.Fatalf("explicit model configuration did not persist or granted unintended Full access: config=%+v available=%v full=%v problem=%v status revision=%d expected prior=%d", config.Config, config.Available, config.FullAccess, a.problem, config.Revision, advanced.Revision)
	}
	if page.draft().QuoteCacheTTL != settings.QuoteCacheTTL1h || page.prefs.saved.QuoteCacheTTL != settings.QuoteCacheTTL12h {
		t.Fatal("AI setup altered the unrelated preference draft")
	}

	// Close and reopen the real shared ledger and assistant sidecar. A new
	// window receives only public configured status, never the stored key.
	page.ai.leave()
	page.prefs.wait()
	f.close()
	f = openAISettingsFixture(t, dir)
	h, page = openAISettingsPage(t, f)
	assertPageLabel(t, &h.router, i18n.English.Text(i18n.AISettingsKeyConfigured))
	assertAIKey(t, f, "synthetic-ai-settings-replaced-key")
	if page.ai.input.Text() != "" || !page.ai.status.Config.Enabled ||
		!slices.Equal(page.ai.selectedModels(), []string{model, "fixture-custom-model"}) {
		t.Fatal("reopened settings lost model configuration or exposed stored input")
	}
	h.click(i18n.English.Text(i18n.AISettingsKeyRemove), false)
	settleAISettings(h, page)
	assertAIKey(t, f, "")
	if status := f.runtime.Snapshot(); status.Available || status.Config.Enabled || status.FullAccess || status.Credentials != "missing" {
		t.Fatal("deleting credential failed to revoke activation")
	}
	existing, found, err := f.repo.LoadConfiguration("settings")
	if err != nil || !found || string(existing) != "synthetic-independent-provider" {
		t.Fatal("AI key operations changed independent configuration")
	}
}

func TestSettingsAIUsageFiltersAndMissingValues(t *testing.T) {
	f := openAISettingsFixture(t, t.TempDir())
	defer f.close()
	start := time.Date(2026, time.November, 28, 12, 0, 0, 0, time.UTC)
	input, output := int64(100), int64(23)
	for i := range 2 {
		started := start.Add(time.Duration(i) * time.Hour)
		end := started.Add(time.Second)
		call := assistant.UsageCall{
			ID: uuid.NewString(), Kind: "conversation", RequestedModel: "fixture-model", Model: "fixture-model",
			Started: started, Finished: &end, Status: "succeeded",
			Input: &input, Output: &output,
		}
		if i == 1 {
			call.Output = nil
		}
		if err := f.usage.Record(call); err != nil {
			t.Fatal(err)
		}
	}
	h, page := openAISettingsPage(t, f)
	u := &page.ai.usage
	if u.report == nil || !u.report.Available || u.report.Total.Calls != 2 ||
		u.report.Total.Tokens != 123 || u.report.Total.MissingTokens != 1 || u.report.Total.UnpricedCalls != 2 {
		t.Fatalf("usage reported incorrect coverage: %+v", u.report)
	}
	view := ui.View{Language: i18n.English, DecimalSeparator: ".", GroupingSeparator: ","}
	if got := aiUsageValue(view, "123", 1, 2); got != "123 · Partial" {
		t.Fatalf("partial total presented as complete: %q", got)
	}
	if got := aiUsageValue(view, "0", 2, 2); got != "Unavailable" {
		t.Fatalf("unknown total presented as zero: %q", got)
	}
	assertPageLabel(t, &h.router, i18n.English.Text(i18n.AISettingsUsageTitle))
	h.click(i18n.English.Text(i18n.AISettingsUsageModel), false)
	settleAISettings(h, page)
	if u.query.GroupBy != "model" || len(u.report.Groups) != 1 || u.report.Groups[0].Label != "fixture-model" {
		t.Fatal("group selector did not refresh authoritative usage")
	}
	// A compact dark window in every supported language still draws the
	// actual integration tab and its status, not an untranslated placeholder.
	h.size = image.Pt(665, 480)
	page.prefs.saved.Appearance = settings.AppearanceDark
	for _, lang := range []i18n.Language{i18n.English, i18n.SimplifiedChinese, i18n.TraditionalChinese, i18n.Japanese} {
		page.prefs.saved.Language = settings.Language(lang)
		h.frame()
		assertPageLabel(t, &h.router, lang.Text(i18n.SettingsAgentTab))
		assertPageLabel(t, &h.router, lang.Text(i18n.AISettingsCredentialsTitle))
		assertPageLabel(t, &h.router, lang.Text(i18n.AISettingsKeyMissing))
	}
}
