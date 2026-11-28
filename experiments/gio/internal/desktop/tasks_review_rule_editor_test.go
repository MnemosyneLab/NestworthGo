package desktop

import (
	"context"
	"errors"
	"image"
	"reflect"
	"slices"
	"testing"

	"gioui.org/io/key"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/settings"
)

func TestReviewRuleEditorPreservesNestedSpecAndExactDecimals(t *testing.T) {
	first, second := domain.NewInstrumentID(), domain.NewInstrumentID()
	rule := domain.ReviewRule{
		ID: domain.NewReviewRuleID(), Name: "Synthetic complex rule", Severity: "p0", Enabled: false, RowRevision: 5, CurrentConditionVersion: 4,
		Spec: domain.ReviewRuleSpec{
			SpecVersion: domain.ReviewSpecVersion, MetricPolicyVersion: domain.ReviewMetricPolicyVersion, Evaluator: domain.ReviewEvaluator,
			Target:        domain.ReviewRuleTarget{Kind: "instruments", InstrumentIDs: []domain.InstrumentID{second, first}},
			Schedule:      domain.ReviewRuleSchedule{Period: "calendar_day", Timezone: "America/New_York", CutoffVersion: domain.ReviewCutoffVersion},
			TriggerPolicy: domain.ReviewTriggerPolicy{Kind: "rolling", WindowDays: 31, MinHits: 12}, DataPolicy: domain.DefaultReviewRuleDataPolicy(),
			Predicate: domain.ReviewPredicateNode{Any: []domain.ReviewPredicateNode{
				{Leaf: &domain.ReviewRuleLeaf{Metric: "amount", Operator: ">=", Currency: "USD", FXMode: "convert_on_day", Value: "100.01"}},
				{All: []domain.ReviewPredicateNode{
					{Leaf: &domain.ReviewRuleLeaf{Metric: "type", Operator: "in", Types: []domain.InstrumentType{domain.InstrumentMutualFund, domain.InstrumentETF}}},
					{Leaf: &domain.ReviewRuleLeaf{Metric: "instrument", Operator: "not_in", InstrumentIDs: []domain.InstrumentID{second}}},
					{Leaf: &domain.ReviewRuleLeaf{Metric: "annualized", Operator: "<=", LookbackDays: 180, Value: "-1.12345678"}},
				}},
			}},
		},
	}
	original, err := rule.Spec.Normalize()
	if err != nil {
		t.Fatal(err)
	}
	rule.Spec = original
	draft := newTaskReviewRuleDraft(rule, "JPY", "Asia/Singapore", nil, false)
	input, err := draft.saveInput()
	if err != nil || input.RuleID != string(rule.ID) || input.ExpectedRevision != 5 || input.Enabled || input.Severity != "p0" || !reflect.DeepEqual(input.Spec, original) {
		t.Fatalf("unchanged editor lost saved rule data: %+v / %v", input, err)
	}
	var group *taskReviewPredicateDraft
	for _, child := range draft.predicate.children {
		if child.leaf == nil {
			group = child
		}
	}
	if group == nil || group.leafCount() != 3 {
		t.Fatalf("nested branch did not survive the draft: %+v", group)
	}
	for _, child := range group.children {
		if child.leaf.Metric == "annualized" {
			child.value.Editor.SetText("-1.12345679")
		}
	}
	draft.targetIDs.values = slices.DeleteFunc(draft.targetIDs.values, func(id domain.InstrumentID) bool { return id == second })
	changed, err := draft.saveInput()
	if err != nil || len(changed.Spec.Target.InstrumentIDs) != 1 || len(original.Target.InstrumentIDs) != 2 {
		t.Fatalf("target edit mutated the original or failed to validate: %+v / %v", changed, err)
	}
	var annualValue, originalValue string
	for _, node := range changed.Spec.Predicate.Any {
		for _, child := range node.All {
			if child.Leaf.Metric == "annualized" {
				annualValue = child.Leaf.Value
			}
		}
	}
	for _, node := range original.Predicate.Any {
		for _, child := range node.All {
			if child.Leaf.Metric == "annualized" {
				originalValue = child.Leaf.Value
			}
		}
	}
	if annualValue != "-1.12345679" || originalValue != "-1.12345678" {
		t.Fatalf("annualized threshold changed precision or mutated the original: %q / %q", annualValue, originalValue)
	}
}

func TestReviewRuleEditorCreatesEditsAndArchivesAcrossRulesSheet(t *testing.T) {
	ctx := t.Context()
	app, _, _, base := openManagedProductFixture(t)
	if _, err := seedTaskChecks(ctx, app, base, accountTestClock); err != nil {
		t.Fatal(err)
	}
	tasks := newTasksPage(ctx, app, func() {})
	tasks.checks = app
	h := newShellHarnessWithPages(t, ledgerPages{tasks: tasks})
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	h.size = image.Pt(900, 600)
	t.Cleanup(tasks.workers.Wait)
	settle := func() {
		for range 5 {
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
	findRule := func(label string) domain.ReviewRule {
		t.Helper()
		rules, err := app.ListReviewRulesV2(ctx, "", 20)
		if err != nil {
			t.Fatal(err)
		}
		for _, rule := range rules {
			if rule.Name == label {
				return rule
			}
		}
		return domain.ReviewRule{}
	}
	settle()
	click("Tasks & checks")
	click("Investment review")
	click("Rules")
	click("New rule")
	sheet := tasks.reviewManagement.dialog
	d := sheet.editor
	if d == nil {
		t.Fatal("new rule did not open the editor")
	}
	h.focused(&d.name.Editor)
	click("Save changes")
	if sheet.editor == nil || sheet.editor.writeMessage == 0 {
		t.Fatal("blank rule name did not keep the editor open with an error")
	}
	setBankField(h, "Name", &d.name, "Synthetic new rule")
	h.press(key.NameEscape)
	settle()
	if sheet.editor != nil || findRule("Synthetic new rule").ID != "" {
		t.Fatal("Escape should cancel the unsaved new rule")
	}
	h.focused(&sheet.newRule)
	click("New rule")
	d = sheet.editor
	setBankField(h, "Name", &d.name, "Synthetic new rule")
	click("Save changes")
	created := findRule("Synthetic new rule")
	if sheet.editor != nil || created.ID == "" || created.RowRevision != 1 || created.CurrentConditionVersion != 1 || created.Spec.Target.Kind != "all_current" {
		t.Fatalf("creation did not persist expected defaults: %+v", created)
	}

	showCreated := func() {
		sheet.panel.list.ScrollTo(2)
		settle()
	}
	showCreated()
	click("Edit · Synthetic new rule")
	d = sheet.editor
	if d == nil || d.original.ID != created.ID || d.original.RowRevision != 1 {
		t.Fatal("editor did not open the exact saved rule and revision")
	}
	setBankField(h, "Name", &d.name, "Synthetic edited rule")
	click("Save changes")
	edited := findRule("Synthetic edited rule")
	if edited.ID != created.ID || edited.RowRevision != 2 || edited.CurrentConditionVersion != 1 || !reflect.DeepEqual(edited.Spec, created.Spec) {
		t.Fatalf("name-only edit must preserve identity, spec and condition version: %+v", edited)
	}
	showCreated()
	click("Archive · Synthetic edited rule")
	confirmation := sheet.editor
	h.focused(&confirmation.archiveDialog.Cancel)
	text := "Archive Synthetic edited rule? Existing episodes and daily evidence stay in history, but this rule stops producing alerts."
	assertPageLabel(t, &h.router, text)
	click("Cancel")
	h.focused(sheet.ruleArchives[edited.ID])
	if findRule("Synthetic edited rule").ArchivedAt != nil {
		t.Fatal("cancelling archive changed the saved rule")
	}
	click("Archive · Synthetic edited rule")
	click("Archive")
	archived := findRule("Synthetic edited rule")
	if archived.ID != edited.ID || archived.ArchivedAt == nil || archived.RowRevision != 3 || archived.CurrentConditionVersion != 1 {
		t.Fatalf("archive did not preserve versioned rule history: %+v", archived)
	}
}

type reviewRuleReplyLoss struct {
	*application.Service
	creates []application.SaveReviewRuleV2Input
}

func (s *reviewRuleReplyLoss) CreateReviewRuleV2(ctx context.Context, input application.SaveReviewRuleV2Input) (domain.ReviewRule, error) {
	s.creates = append(s.creates, input)
	result, err := s.Service.CreateReviewRuleV2(ctx, input)
	if len(s.creates) == 1 && err == nil {
		return domain.ReviewRule{}, errors.New("synthetic rule reply lost after commit")
	}
	return result, err
}

func TestReviewRuleEditorPreviewRetryAndRevisionConflict(t *testing.T) {
	ctx := t.Context()
	app, _, _, base := openManagedProductFixture(t)
	fixture, err := seedTaskChecks(ctx, app, base, accountTestClock)
	if err != nil {
		t.Fatal(err)
	}
	service := &reviewRuleReplyLoss{Service: app}
	p := newTasksPage(ctx, app, func() {})
	p.checks, p.tab = service, tasksInvestment
	t.Cleanup(p.workers.Wait)
	rules, err := app.ListReviewRulesV2(ctx, "", 20)
	if err != nil || len(rules) != 1 {
		t.Fatalf("synthetic rules: %v / %v", rules, err)
	}
	sheet := &taskReviewManagementSheet{}
	p.reviewManagement.dialog = sheet
	d := newTaskReviewRuleDraft(rules[0], "USD", "Asia/Singapore", nil, false)
	sheet.editor = d
	input, err := d.saveInput()
	if err != nil || d.previewInstrument != fixture.instrument {
		t.Fatalf("unexpected preview initial state: %v / %v", input, err)
	}
	p.startReviewRulePreview(d, service, input.Spec)
	p.workers.Wait()
	p.pollReviewRuleEditor(sheet)
	if d.previewResult == nil || d.previewResult.Window.HitCount != 1 || len(d.previewResult.Days) != 1 {
		t.Fatalf("preview did not evaluate the exact persisted evidence: %+v", d.previewResult)
	}
	p.startReviewRulePreview(d, service, input.Spec)
	d.clearPreview()
	p.workers.Wait()
	p.pollReviewRuleEditor(sheet)
	if d.previewResult != nil || d.previewFailed {
		t.Fatal("a retired preview became visible")
	}
	newer := input
	newer.Name, newer.MutationID = "Concurrent rule update", domain.NewMutationID().String()
	if _, err := app.UpdateReviewRuleV2(ctx, newer); err != nil {
		t.Fatal(err)
	}
	p.prepareReviewRuleSave(d, service, input)
	p.workers.Wait()
	p.pollReviewRuleEditor(sheet)
	if !d.conflict || d.intent != nil || d.writeMessage != i18n.TasksReviewManageChanged || sheet.editor == nil {
		t.Fatal("a stale editor must stop and keep the version conflict visible")
	}
	p.leaveReviewRuleEditor(sheet, false)
	p.workers.Wait()

	d = newTaskReviewRuleDraft(domain.ReviewRule{}, "USD", "Asia/Singapore", nil, false)
	d.name.Editor.SetText("Create once")
	sheet.editor = d
	input, err = d.saveInput()
	if err != nil {
		t.Fatal(err)
	}
	p.prepareReviewRuleSave(d, service, input)
	if d.dismissalAllowed() {
		t.Fatal("an in-flight save cannot be dismissed")
	}
	p.workers.Wait()
	p.pollReviewRuleEditor(sheet)
	if d.intent == nil || !d.dismissalAllowed() || d.writeMessage != i18n.TasksReviewManageUnverified {
		t.Fatal("reply loss must allow dismissal while preserving the same request")
	}
	p.leaveReviewRuleEditor(sheet, false)
	p.workers.Wait()
	if sheet.editor != nil || p.reviewManagement.pendingRule != d || sheet.editorRestore != &sheet.retryRule {
		t.Fatal("dismissal must return to Rules with the same intent and a reachable retry control")
	}
	sheet = &taskReviewManagementSheet{current: taskReviewManagementRead{timezone: "Asia/Singapore"}}
	p.reviewManagement.dialog = sheet
	p.openReviewRuleEditor(sheet, domain.ReviewRule{}, &sheet.newRule, false)
	if sheet.editor != nil {
		t.Fatal("reopening Rules allowed a second new draft before resolving the first")
	}
	p.resumeReviewRuleSave(sheet)
	p.workers.Wait()
	p.pollReviewRuleEditor(sheet)
	p.workers.Wait()
	if !sheet.saved || sheet.editor != nil || len(service.creates) != 2 || !reflect.DeepEqual(service.creates[0], service.creates[1]) {
		t.Fatalf("retry did not reuse the identical request: %+v", service.creates)
	}
	rules, err = app.ListReviewRulesV2(ctx, "", 20)
	if err != nil || len(rules) != 2 || slices.IndexFunc(rules, func(rule domain.ReviewRule) bool {
		return rule.Name == "Concurrent rule update" && rule.RowRevision == 2
	}) == -1 ||
		slices.IndexFunc(rules, func(rule domain.ReviewRule) bool { return rule.Name == "Create once" && rule.RowRevision == 1 }) == -1 {
		t.Fatalf("post-retry archive has an unexpected duplicate or overwritten rule: %v / %v", rules, err)
	}
}

type reviewRuleNoOrigin struct {
	*application.Service
	instruments []domain.Instrument
}

func (s reviewRuleNoOrigin) HistoryOrigin(context.Context) (*domain.HistoryOrigin, error) {
	return nil, nil
}

func (s reviewRuleNoOrigin) ListInstruments(_ context.Context, archived bool) ([]domain.Instrument, error) {
	if !archived {
		return nil, errors.New("expected archived labels to remain available")
	}
	return s.instruments, nil
}

func TestReviewRuleEditorRequiresOriginOnlyForNewAndRetainsArchivedChoices(t *testing.T) {
	ctx := t.Context()
	app, _, _, base := openManagedProductFixture(t)
	fixture, err := seedTaskChecks(ctx, app, base, accountTestClock)
	if err != nil {
		t.Fatal(err)
	}
	archivedAt := accountTestClock
	active := domain.NewInstrumentID()
	service := reviewRuleNoOrigin{Service: app, instruments: []domain.Instrument{
		{ID: fixture.instrument, Name: "Previously selected", ArchivedAt: &archivedAt},
		{ID: active, Name: "Active instrument"},
	}}
	page, err := readReviewManagementPage(ctx, service, taskReviewRules, "", "", "")
	if err != nil || len(page.rules) != 1 || page.timezone != "" {
		t.Fatalf("missing origin should keep the existing rules without a timezone default: %+v / %v", page, err)
	}
	p := newTasksPage(ctx, app, func() {})
	p.checks = service
	sheet := &taskReviewManagementSheet{current: page}
	p.openReviewRuleEditor(sheet, domain.ReviewRule{}, &sheet.newRule, false)
	if sheet.editor != nil {
		t.Fatal("a new rule opened without an authoritative origin")
	}
	p.openReviewRuleEditor(sheet, page.rules[0], nil, false)
	d := sheet.editor
	if d == nil || d.timezone != page.rules[0].Spec.Schedule.Timezone {
		t.Fatal("an existing rule did not keep its saved timezone")
	}
	form := reviewRuleEditorForm{draft: d, instruments: page.instruments, archived: page.archivedInstruments}
	choices := form.instrumentChoices()
	if len(choices) != 1 || choices[0].ID != active.String() || page.instruments[fixture.instrument] != "Previously selected" {
		t.Fatalf("archived selection was either offered as active or lost its historical name: %v / %v", choices, page.instruments)
	}
	input, err := d.saveInput()
	if err != nil || !slices.Equal(input.Spec.Target.InstrumentIDs, []domain.InstrumentID{fixture.instrument}) {
		t.Fatalf("saving existing rules must preserve archived membership: %+v / %v", input, err)
	}
}
