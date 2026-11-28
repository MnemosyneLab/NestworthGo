package desktop

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
)

type taskReviewRuleCommands interface {
	CreateReviewRuleV2(context.Context, application.SaveReviewRuleV2Input) (domain.ReviewRule, error)
	UpdateReviewRuleV2(context.Context, application.SaveReviewRuleV2Input) (domain.ReviewRule, error)
	ArchiveReviewRuleV2(context.Context, string, string, int) (domain.ReviewRule, error)
	PreviewReviewRuleV2(context.Context, domain.ReviewRuleSpec, string, string, string) (application.ReviewRulePreview, error)
	Household(context.Context) (domain.Household, error)
	HistoryOrigin(context.Context) (*domain.HistoryOrigin, error)
}

const (
	reviewRuleAllCurrent     = "all_current"
	reviewRuleSelected       = "instruments"
	reviewRuleAll            = "all"
	reviewRuleAny            = "any"
	reviewRuleType           = "type"
	reviewRuleInstrument     = "instrument"
	reviewRuleAmount         = "amount"
	reviewRuleCost           = "cost"
	reviewRuleChange         = "price_change"
	reviewRuleAnnual         = "annualized"
	reviewRuleNative         = "native"
	reviewRuleConvert        = "convert_on_day"
	reviewRuleInclude        = "in"
	reviewRuleExclude        = "not_in"
	reviewRuleSingle         = "single"
	reviewRuleStreak         = "consecutive"
	reviewRuleRolling        = "rolling"
	reviewRulePriorityHigh   = "p0"
	reviewRulePriorityWarn   = "p1"
	reviewRulePriorityNormal = "p2"
	reviewRuleCivilDay       = "calendar_day"
	reviewRuleNameField      = "name"
)

const reviewRuleMaxLeaves = 20

type taskReviewRuleDraft struct {
	panel   analysisSheet
	overlay ui.Overlay
	origin  *widget.Clickable
	tags    []event.Tag
	focus   bool

	original   domain.ReviewRule
	id         domain.ReviewRuleID
	currency   domain.CurrencyCode
	template   domain.ReviewRuleSpec
	predicate  *taskReviewPredicateDraft
	severity   string
	enabled    widget.Bool
	targetKind string
	targetIDs  taskReviewRuleSet[domain.InstrumentID]
	policy     string
	timezone   string

	name, count, window, hits                                             ui.TextField
	priorityPicker, targetPicker, policyPicker, zonePicker, previewPicker ui.Select
	cancel, save, previewButton                                           widget.Clickable

	archive       bool
	archiveDialog ui.Confirmation
	intent        func(context.Context) (domain.ReviewRule, error)
	request       <-chan historyResult[domain.ReviewRule]
	writeMessage  i18n.MessageID
	conflict      bool

	previewInstrument domain.InstrumentID
	previewRequest    <-chan historyResult[application.ReviewRulePreview]
	previewCancel     context.CancelFunc
	previewResult     *application.ReviewRulePreview
	previewFailed     bool
}

type taskReviewRuleSet[T ~string] struct {
	values []T
	picker ui.Select
	remove map[T]*widget.Clickable
}

type taskReviewPredicateDraft struct {
	any      bool
	children []*taskReviewPredicateDraft
	leaf     *domain.ReviewRuleLeaf

	value                                          ui.TextField
	instruments                                    taskReviewRuleSet[domain.InstrumentID]
	types                                          taskReviewRuleSet[domain.InstrumentType]
	mode, metric, operator, currency, fx, lookback ui.Select
	addLeaf, addGroup, remove                      widget.Clickable
}

func newTaskReviewRuleDraft(rule domain.ReviewRule, currency domain.CurrencyCode, zone string, trigger *widget.Clickable, archive bool) *taskReviewRuleDraft {
	panel := newAnalysisSheet()
	panel.width, panel.modal, panel.focus = 650, true, false
	d := &taskReviewRuleDraft{
		panel: panel, origin: trigger, focus: !archive, original: rule, id: rule.ID, currency: currency, archive: archive,
		name: ui.NewTextField(true), count: ui.NewTextField(true), window: ui.NewTextField(true), hits: ui.NewTextField(true),
		severity: reviewRulePriorityNormal, targetKind: reviewRuleAllCurrent, policy: reviewRuleSingle, timezone: zone,
	}
	if archive {
		d.archiveDialog.Open()
	}
	d.enabled.Value = true
	d.count.Editor.SetText("3")
	d.window.Editor.SetText("10")
	d.hits.Editor.SetText("5")
	if rule.ID == "" {
		d.id = domain.NewReviewRuleID()
		d.template = domain.ReviewRuleSpec{
			SpecVersion: domain.ReviewSpecVersion, MetricPolicyVersion: domain.ReviewMetricPolicyVersion, Evaluator: domain.ReviewEvaluator,
			Schedule:   domain.ReviewRuleSchedule{Period: reviewRuleCivilDay, CutoffVersion: domain.ReviewCutoffVersion},
			DataPolicy: domain.DefaultReviewRuleDataPolicy(),
		}
		d.predicate = &taskReviewPredicateDraft{children: []*taskReviewPredicateDraft{newTaskReviewLeaf(reviewRuleAmount, currency)}}
		return d
	}
	d.template = rule.Spec
	d.name.Editor.SetText(rule.Name)
	d.enabled.Value = rule.Enabled
	if priority, ok := domain.NormalizeReviewPriority(rule.Severity); ok {
		d.severity = priority
	}
	d.targetKind, d.policy, d.timezone = rule.Spec.Target.Kind, rule.Spec.TriggerPolicy.Kind, rule.Spec.Schedule.Timezone
	d.targetIDs.values = slices.Clone(rule.Spec.Target.InstrumentIDs)
	d.predicate = newTaskReviewPredicateDraft(rule.Spec.Predicate)
	if len(d.targetIDs.values) > 0 {
		d.previewInstrument = d.targetIDs.values[0]
	}
	if policy := rule.Spec.TriggerPolicy; policy.Kind == reviewRuleStreak {
		d.count.Editor.SetText(strconv.Itoa(policy.Count))
	} else if policy.Kind == reviewRuleRolling {
		d.window.Editor.SetText(strconv.Itoa(policy.WindowDays))
		d.hits.Editor.SetText(strconv.Itoa(policy.MinHits))
	}
	return d
}

func newTaskReviewPredicateDraft(node domain.ReviewPredicateNode) *taskReviewPredicateDraft {
	if node.Leaf != nil {
		leaf := *node.Leaf
		d := &taskReviewPredicateDraft{leaf: &leaf, value: ui.NewTextField(true)}
		d.value.Editor.SetText(leaf.Value)
		d.instruments.values = slices.Clone(leaf.InstrumentIDs)
		d.types.values = slices.Clone(leaf.Types)
		return d
	}
	children := node.All
	if node.Any != nil {
		children = node.Any
	}
	d := &taskReviewPredicateDraft{any: node.Any != nil}
	for _, child := range children {
		d.children = append(d.children, newTaskReviewPredicateDraft(child))
	}
	return d
}

func newTaskReviewLeaf(metric string, currency domain.CurrencyCode) *taskReviewPredicateDraft {
	leaf := domain.ReviewRuleLeaf{Metric: metric}
	switch metric {
	case reviewRuleType:
		leaf.Operator = reviewRuleInclude
		leaf.Types = []domain.InstrumentType{domain.InstrumentBankInvestmentProduct}
	case reviewRuleInstrument:
		leaf.Operator = reviewRuleInclude
	case reviewRuleChange, reviewRuleAnnual:
		leaf.Operator, leaf.Value, leaf.LookbackDays = "<", "0", 30
	default:
		leaf.Operator, leaf.Value, leaf.Currency, leaf.FXMode = ">", "1000", currency, reviewRuleNative
	}
	return newTaskReviewPredicateDraft(domain.ReviewPredicateNode{Leaf: &leaf})
}

func (d *taskReviewPredicateDraft) setMetric(metric string, currency domain.CurrencyCode) {
	fresh := newTaskReviewLeaf(metric, currency)
	d.leaf, d.instruments, d.types = fresh.leaf, fresh.instruments, fresh.types
	d.value.Editor.SetText(fresh.value.Text())
}

func (d *taskReviewPredicateDraft) leafCount() int {
	if d.leaf != nil {
		return 1
	}
	count := 0
	for _, child := range d.children {
		count += child.leafCount()
	}
	return count
}

func (d *taskReviewPredicateDraft) spec() domain.ReviewPredicateNode {
	if d.leaf != nil {
		leaf := *d.leaf
		leaf.Value = strings.TrimSpace(d.value.Text())
		leaf.InstrumentIDs, leaf.Types = slices.Clone(d.instruments.values), slices.Clone(d.types.values)
		return domain.ReviewPredicateNode{Leaf: &leaf}
	}
	children := make([]domain.ReviewPredicateNode, 0, len(d.children))
	for _, child := range d.children {
		children = append(children, child.spec())
	}
	if d.any {
		return domain.ReviewPredicateNode{Any: children}
	}
	return domain.ReviewPredicateNode{All: children}
}

func (d *taskReviewRuleDraft) specification() (domain.ReviewRuleSpec, error) {
	spec := d.template
	spec.Schedule.Timezone = d.timezone
	spec.Target = domain.ReviewRuleTarget{Kind: d.targetKind}
	if d.targetKind == reviewRuleSelected {
		spec.Target.InstrumentIDs = slices.Clone(d.targetIDs.values)
	}
	spec.Predicate = d.predicate.spec()
	spec.TriggerPolicy = domain.ReviewTriggerPolicy{Kind: d.policy}
	if d.policy == reviewRuleStreak {
		spec.TriggerPolicy.Count, _ = strconv.Atoi(strings.TrimSpace(d.count.Text()))
	} else if d.policy == reviewRuleRolling {
		spec.TriggerPolicy.WindowDays, _ = strconv.Atoi(strings.TrimSpace(d.window.Text()))
		spec.TriggerPolicy.MinHits, _ = strconv.Atoi(strings.TrimSpace(d.hits.Text()))
	}
	return spec.Normalize()
}

func (d *taskReviewRuleDraft) saveInput() (application.SaveReviewRuleV2Input, error) {
	name := strings.TrimSpace(d.name.Text())
	if length := len([]rune(name)); length < 1 || length > 120 {
		return application.SaveReviewRuleV2Input{}, &domain.Error{Code: domain.ErrValidation, Field: reviewRuleNameField}
	}
	spec, err := d.specification()
	return application.SaveReviewRuleV2Input{
		RuleID: string(d.id), ExpectedRevision: d.original.RowRevision, Name: name, Enabled: d.enabled.Value, Severity: d.severity, Spec: spec,
	}, err
}

func reviewRuleEditorProblem(err error) i18n.MessageID {
	var problem *domain.Error
	if !errors.As(err, &problem) {
		return i18n.TasksReviewRuleInvalid
	}
	switch problem.Field {
	case "name":
		return i18n.TasksReviewRuleNameInvalid
	case "target":
		return i18n.TasksReviewRuleTargetInvalid
	case "triggerPolicy":
		return i18n.TasksReviewRulePolicyInvalid
	case "timezone", "schedule":
		return i18n.TasksReviewRuleZoneInvalid
	default:
		return i18n.TasksReviewRuleConditionInvalid
	}
}

func (d *taskReviewRuleDraft) clearPreview() {
	if d.previewCancel != nil {
		d.previewCancel()
	}
	d.previewRequest, d.previewCancel, d.previewResult, d.previewFailed = nil, nil, nil, false
}

func (d *taskReviewRuleDraft) previewEligible() bool {
	return d.previewInstrument != "" && (d.targetKind != reviewRuleSelected || slices.Contains(d.targetIDs.values, d.previewInstrument))
}

func (p *tasksPage) startReviewRulePreview(d *taskReviewRuleDraft, commands taskReviewRuleCommands, spec domain.ReviewRuleSpec) {
	d.clearPreview()
	ctx, cancel := context.WithCancel(p.ctx)
	d.previewCancel = cancel
	instrument := d.previewInstrument.String()
	d.previewRequest = runHistoryRead(&p.workers, p.invalidate, func() (application.ReviewRulePreview, error) {
		return commands.PreviewReviewRuleV2(ctx, spec, instrument, "", "")
	})
}

func (p *tasksPage) submitReviewRule(d *taskReviewRuleDraft) {
	if d.request == nil && d.intent != nil {
		d.writeMessage = i18n.NoMessage
		intent := d.intent
		d.request = runHistoryRead(&p.workers, p.invalidate, func() (domain.ReviewRule, error) { return intent(p.ctx) })
	}
}

func (p *tasksPage) prepareReviewRuleSave(d *taskReviewRuleDraft, commands taskReviewRuleCommands, input application.SaveReviewRuleV2Input) {
	input.MutationID = domain.NewMutationID().String()
	d.intent = func(ctx context.Context) (domain.ReviewRule, error) {
		if d.original.ID == "" {
			return commands.CreateReviewRuleV2(ctx, input)
		}
		return commands.UpdateReviewRuleV2(ctx, input)
	}
	p.submitReviewRule(d)
}

func (p *tasksPage) prepareReviewRuleArchive(d *taskReviewRuleDraft, commands taskReviewRuleCommands) {
	id, mutation, revision := string(d.original.ID), domain.NewMutationID().String(), d.original.RowRevision
	d.intent = func(ctx context.Context) (domain.ReviewRule, error) {
		return commands.ArchiveReviewRuleV2(ctx, id, mutation, revision)
	}
	p.submitReviewRule(d)
}

func (p *tasksPage) leaveReviewRuleEditor(sheet *taskReviewManagementSheet, saved bool) {
	d := sheet.editor
	d.clearPreview()
	sheet.editor, sheet.editorRestore = nil, d.origin
	if !saved && !d.archive && d.intent != nil {
		p.reviewManagement.pendingRule = d
		sheet.editorRestore = &sheet.retryRule
		p.readReviewManagement()
		return
	}
	if saved && d.archive {
		sheet.editorRestore = &sheet.newRule
	}
	if saved || d.conflict || d.archive && d.intent != nil {
		sheet.saved, sheet.writeErr = saved, nil
		if saved && p.queueReviewRefresh() {
			p.readReviewManagement()
			return
		}
		p.reviewAck.generation++
		p.resetReviewPage()
		p.invalidateTaskBadges()
		p.read()
		p.readReviewManagement()
		if p.reviewAck.onChange != nil {
			p.reviewAck.onChange()
		}
	}
}

func (p *tasksPage) pollReviewRuleEditor(sheet *taskReviewManagementSheet) {
	d := sheet.editor
	select {
	case result := <-d.previewRequest:
		d.clearPreview()
		d.previewFailed = result.err != nil
		if result.err == nil {
			d.previewResult = &result.value
		}
	default:
	}
	select {
	case result := <-d.request:
		d.request = nil
		if result.err == nil {
			p.leaveReviewRuleEditor(sheet, true)
			return
		}
		if !d.archive {
			d.panel.focus = true
		}
		var problem *domain.Error
		if errors.As(result.err, &problem) {
			switch problem.Code {
			case domain.ErrConflict, domain.ErrNotFound:
				d.intent, d.conflict, d.writeMessage = nil, true, i18n.TasksReviewManageChanged
				return
			case domain.ErrValidation:
				d.intent, d.writeMessage = nil, reviewRuleEditorProblem(result.err)
				return
			}
		}
		d.writeMessage = i18n.TasksReviewManageUnverified
	default:
	}
}

func (p *tasksPage) resumeReviewRuleSave(sheet *taskReviewManagementSheet) {
	d := p.reviewManagement.pendingRule
	if d == nil {
		return
	}
	p.reviewManagement.pendingRule, sheet.editor = nil, d
	d.origin = &sheet.newRule
	if sheet.current.timezone == "" {
		d.origin = &sheet.panel.close
	}
	p.submitReviewRule(d)
}

func (p *tasksPage) openReviewRuleEditor(sheet *taskReviewManagementSheet, rule domain.ReviewRule, trigger *widget.Clickable, archive bool) {
	if p.reviewManagement.pendingRule != nil || rule.ID == "" && sheet.current.timezone == "" {
		return
	}
	sheet.saved, sheet.writeErr = false, nil
	sheet.editor = newTaskReviewRuleDraft(rule, sheet.current.currency, sheet.current.timezone, trigger, archive)
}

func (d *taskReviewRuleDraft) title() i18n.MessageID {
	if d.original.ID != "" {
		return i18n.TasksReviewRuleEdit
	}
	return i18n.TasksReviewRuleNew
}

func (d *taskReviewRuleDraft) dismissalAllowed() bool { return d.request == nil }

func (s *taskReviewRuleSet[T]) button(id T) *widget.Clickable {
	if s.remove == nil {
		s.remove = make(map[T]*widget.Clickable)
	}
	return portfolioButton(s.remove, id)
}

func (d *taskReviewRuleDraft) requestLayout(gtx layout.Context, view ui.View) layout.Dimensions {
	return view.Message(view.Language.Text(i18n.SettingsPending), view.Colors.SecondaryInk)(gtx)
}
