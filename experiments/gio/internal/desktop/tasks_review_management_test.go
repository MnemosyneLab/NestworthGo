package desktop

import (
	"image"
	"reflect"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/settings"
)

func TestTaskReviewManagementUsesSavedRulesSuppressionsAndHistory(t *testing.T) {
	ctx := t.Context()
	app, _, _, base := openManagedProductFixture(t)
	fixture, err := seedTaskChecks(ctx, app, base, accountTestClock)
	if err != nil {
		t.Fatal(err)
	}
	rules, err := app.ListReviewRulesV2(ctx, "", 10)
	if err != nil || len(rules) != 1 {
		t.Fatalf("read synthetic rules: %v / %v", rules, err)
	}
	rule := rules[0]
	report, err := app.ListReviewAlertGroupsV2(ctx, domain.ReviewAlertFilter{Status: "pending"}, "", 10)
	if err != nil || len(report.Items) != 1 || len(report.Items[0].Rules) != 1 {
		t.Fatalf("read synthetic review report: %v / %v", report, err)
	}
	episode := report.Items[0].Rules[0]
	ack, err := app.AcknowledgeReviewEpisodeV2(ctx, string(episode.EpisodeID), domain.NewMutationID().String(), episode.EpisodeRevision)
	if err != nil || ack.Revision != episode.EpisodeRevision+1 {
		t.Fatalf("acknowledge synthetic episode: %v / %v", ack, err)
	}
	if _, err := app.SetReviewSuppressionV2(ctx, application.SetReviewSuppressionV2Input{
		SuppressionID: string(domain.NewReviewSuppressionID()), MutationID: domain.NewMutationID().String(),
		InstrumentID: fixture.instrument.String(), Mode: "permanent",
	}); err != nil {
		t.Fatal(err)
	}
	tasks := newTasksPage(ctx, app, func() {})
	tasks.checks = app
	h := newShellHarnessWithPages(t, ledgerPages{tasks: tasks})
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	h.size = image.Pt(900, 600)
	t.Cleanup(tasks.workers.Wait)
	settle := func() {
		for range 4 {
			h.frame()
			tasks.workers.Wait()
		}
		h.frame()
	}
	click := func(label string) {
		t.Helper()
		h.click(label, false)
		settle()
	}
	settle()
	click("Tasks & checks")
	click("Investment review")
	click("Rules")
	if !tasks.reviewManagementOpen() {
		t.Fatal("the Rules sheet did not open")
	}
	h.focused(&tasks.reviewManagement.dialog.panel.close)
	assertPageLabel(t, &h.router, rule.Name)
	assertPageLabel(t, &h.router, "Review Stock")
	click("Pause · " + rule.Name)
	paused, err := app.ListReviewRulesV2(ctx, "", 10)
	if err != nil || len(paused) != 1 || paused[0].Enabled || paused[0].RowRevision != rule.RowRevision+1 ||
		paused[0].CurrentConditionVersion != rule.CurrentConditionVersion || !reflect.DeepEqual(paused[0].Spec, rule.Spec) {
		t.Fatalf("pause must preserve the condition version and spec: %v / %v", paused, err)
	}
	click("Enable · " + rule.Name)
	enabled, err := app.ListReviewRulesV2(ctx, "", 10)
	if err != nil || len(enabled) != 1 || !enabled[0].Enabled || enabled[0].RowRevision != paused[0].RowRevision+1 ||
		enabled[0].CurrentConditionVersion != rule.CurrentConditionVersion || !reflect.DeepEqual(enabled[0].Spec, rule.Spec) {
		t.Fatalf("enable must preserve the condition version and spec: %v / %v", enabled, err)
	}
	h.press(key.NameEscape)
	settle()
	if tasks.reviewManagementOpen() {
		t.Fatal("Escape did not close the Rules sheet")
	}
	h.focused(&tasks.reviewManagement.triggers[taskReviewRules])

	click("Ignored investments")
	assertPageLabel(t, &h.router, "Ignored permanently")
	click("Resume · Review Stock")
	suppressions, err := app.ListReviewSuppressionsV2(ctx, "", 10)
	if err != nil || len(suppressions) != 0 {
		t.Fatalf("resume must clear the saved suppression: %v / %v", suppressions, err)
	}
	h.press(key.NameEscape)
	settle()
	h.focused(&tasks.reviewManagement.triggers[taskReviewIgnored])

	click("History")
	click(rule.Name)
	assertPageLabel(t, &h.router, "Review Stock")
	assertPageLabel(t, &h.router, "Acknowledged · Condition version 1")
	click("Events · Review Stock")
	assertPageLabel(t, &h.router, "Alert opened")
	assertPageLabel(t, &h.router, "Acknowledged")
	h.press(key.NameEscape)
	settle()
	h.focused(&tasks.reviewManagement.triggers[taskReviewHistory])
}

func TestTaskReviewManagementSuppressionExpiresOnItsSavedCivilDay(t *testing.T) {
	view := ui.View{Language: i18n.English, DateFormat: settings.DateFormatISO, TimeLocation: time.UTC}
	item := domain.ReviewSuppression{
		InstrumentID: domain.NewInstrumentID(), Mode: "until_date", UntilOn: "2026-11-28", Timezone: "Asia/Singapore",
	}
	boundary := time.Date(2026, 11, 27, 16, 0, 0, 0, time.UTC)
	active, expired := reviewSuppressionManagementLabel(view, item, boundary.Add(-time.Second))
	if expired || !strings.Contains(active, "Ignored until 2026-11-28 (Asia/Singapore)") {
		t.Fatalf("before local midnight: %q / %v", active, expired)
	}
	inactive, expired := reviewSuppressionManagementLabel(view, item, boundary)
	if !expired || !strings.Contains(inactive, "Ignore expired on 2026-11-28 (Asia/Singapore)") {
		t.Fatalf("at local midnight: %q / %v", inactive, expired)
	}
}
