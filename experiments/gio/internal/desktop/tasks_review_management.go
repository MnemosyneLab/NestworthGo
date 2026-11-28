package desktop

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/format"
	"github.com/waltwang/nestworth-go/internal/settings"
)

type taskReviewManager interface {
	ListReviewRulesV2(context.Context, string, int) ([]domain.ReviewRule, error)
	UpdateReviewRuleV2(context.Context, application.SaveReviewRuleV2Input) (domain.ReviewRule, error)
	ListReviewSuppressionsV2(context.Context, string, int) ([]domain.ReviewSuppression, error)
	ClearReviewSuppressionV2(context.Context, string, string, int) error
	ListReviewEpisodeHistoryV2(context.Context, string, string, int) (domain.ReviewEpisodeHistoryPage, error)
	ListReviewEpisodeEventsV2(context.Context, string, string, int) (domain.ReviewEpisodeEventPage, error)
	ListInstruments(context.Context, bool) ([]domain.Instrument, error)
}

type taskReviewPanel uint8

const (
	taskReviewRules taskReviewPanel = iota
	taskReviewIgnored
	taskReviewHistory
	taskReviewEpisodes
	taskReviewEvents
)

var taskReviewPanelTitles = [...]i18n.MessageID{
	i18n.TasksReviewManageRules, i18n.TasksReviewManageIgnored, i18n.TasksReviewManageHistory,
}

const taskReviewManagementLimit = 20

type taskReviewManagement struct {
	triggers    [len(taskReviewPanelTitles)]widget.Clickable
	dialog      *taskReviewManagementSheet
	restore     *widget.Clickable
	pendingRule *taskReviewRuleDraft
}

type taskReviewManagementSheet struct {
	panel                       analysisSheet
	editor                      *taskReviewRuleDraft
	newRule, retryRule          widget.Clickable
	editorRestore               *widget.Clickable
	origin                      *widget.Clickable
	mode                        taskReviewPanel
	rule                        domain.ReviewRule
	episode                     domain.ReviewEpisodeHistoryItem
	cursors                     []string
	ruleCursors, episodeCursors []string
	back, previous, next        widget.Clickable
	buttons                     map[string]*widget.Clickable
	ruleEdits, ruleArchives     map[domain.ReviewRuleID]*widget.Clickable
	cancel                      context.CancelFunc
	loading                     <-chan historyResult[taskReviewManagementRead]
	current                     taskReviewManagementRead
	readErr                     error
	writing                     <-chan historyResult[struct{}]
	write                       func(context.Context) error
	writeErr                    error
	saved                       bool
}

type taskReviewManagementRead struct {
	rules               []domain.ReviewRule
	suppressions        []domain.ReviewSuppression
	history             []domain.ReviewEpisodeHistoryItem
	events              []domain.ReviewEpisodeEvent
	instruments         map[domain.InstrumentID]string
	archivedInstruments map[domain.InstrumentID]bool
	currency            domain.CurrencyCode
	timezone            string
	next                string
}

func (p *tasksPage) reviewManagementOpen() bool {
	return p.tab == tasksInvestment && p.reviewManagement.dialog != nil
}

func (p *tasksPage) layoutReviewManagement(gtx layout.Context, view ui.View) layout.Dimensions {
	if _, ok := p.checks.(taskReviewManager); !ok {
		return layout.Dimensions{}
	}
	m := &p.reviewManagement
	if m.restore != nil && gtx.Enabled() {
		gtx.Execute(key.FocusCmd{Tag: m.restore})
		m.restore = nil
	}
	return (ui.Wrap{Gap: ui.Space8, Middle: true}).Layout(gtx, len(m.triggers), func(gtx layout.Context, i int) layout.Dimensions {
		trigger := &m.triggers[i]
		if trigger.Clicked(gtx) {
			panel := newAnalysisSheet()
			panel.modal, panel.width = true, 550
			m.dialog = &taskReviewManagementSheet{panel: panel, origin: trigger, mode: taskReviewPanel(i), buttons: make(map[string]*widget.Clickable)}
			p.readReviewManagement()
			gtx.Execute(op.InvalidateCmd{})
		}
		view.Focus.Watch(gtx, trigger)
		return view.ButtonOf(trigger, ui.ButtonSpec{Variant: ui.ButtonOutline, Size: ui.ButtonSmall, Title: view.Language.Text(taskReviewPanelTitles[i])})(gtx)
	})
}

func (p *tasksPage) readReviewManagement() {
	d := p.reviewManagement.dialog
	if d.cancel != nil {
		d.cancel()
	}
	if p.reviewRefreshPending() && d.usesPublishedReviewHistory() {
		d.cancel, d.loading, d.readErr = nil, nil, nil
		return
	}
	manager := p.checks.(taskReviewManager)
	ctx, cancel := context.WithCancel(p.ctx)
	d.cancel, d.readErr = cancel, nil
	mode, rule, episode := d.mode, d.rule.ID, d.episode.EpisodeID
	cursor := ""
	if n := len(d.cursors); n != 0 {
		cursor = d.cursors[n-1]
	}
	d.loading = runHistoryRead(&p.workers, p.invalidate, func() (taskReviewManagementRead, error) {
		return readReviewManagementPage(ctx, manager, mode, cursor, rule, episode)
	})
}

func (d *taskReviewManagementSheet) usesPublishedReviewHistory() bool {
	return d.mode == taskReviewEpisodes || d.mode == taskReviewEvents
}

func (p *tasksPage) rereadOpenReviewHistory(published bool) {
	d := p.reviewManagement.dialog
	if d == nil || !d.usesPublishedReviewHistory() {
		return
	}
	if published {
		d.cursors, d.episodeCursors = nil, nil
		d.panel.list.Position = layout.Position{}
	}
	p.readReviewManagement()
}

func readReviewManagementPage(ctx context.Context, manager taskReviewManager, mode taskReviewPanel, cursor string, rule domain.ReviewRuleID, episode domain.ReviewEpisodeID) (result taskReviewManagementRead, err error) {
	switch mode {
	case taskReviewRules, taskReviewHistory:
		result.rules, err = manager.ListReviewRulesV2(ctx, cursor, taskReviewManagementLimit)
		if len(result.rules) == taskReviewManagementLimit {
			result.next = string(result.rules[len(result.rules)-1].ID)
		}
	case taskReviewIgnored:
		result.suppressions, err = manager.ListReviewSuppressionsV2(ctx, cursor, taskReviewManagementLimit)
		if len(result.suppressions) == taskReviewManagementLimit {
			result.next = result.suppressions[len(result.suppressions)-1].ID
		}
	case taskReviewEpisodes:
		page, e := manager.ListReviewEpisodeHistoryV2(ctx, string(rule), cursor, taskReviewManagementLimit)
		result.history, result.next, err = page.Items, page.NextCursor, e
	case taskReviewEvents:
		page, e := manager.ListReviewEpisodeEventsV2(ctx, string(episode), cursor, taskReviewManagementLimit)
		result.events, result.next, err = page.Items, page.NextCursor, e
	}
	if err != nil || !(mode == taskReviewRules || mode == taskReviewIgnored) {
		return result, err
	}
	instruments, err := manager.ListInstruments(ctx, true)
	if err != nil {
		return result, err
	}
	result.instruments = make(map[domain.InstrumentID]string, len(instruments))
	if mode == taskReviewRules {
		result.archivedInstruments = make(map[domain.InstrumentID]bool)
	}
	for _, instrument := range instruments {
		result.instruments[instrument.ID] = instrument.Name
		if result.archivedInstruments != nil && instrument.ArchivedAt != nil {
			result.archivedInstruments[instrument.ID] = true
		}
	}
	if commands, ok := manager.(taskReviewRuleCommands); ok && mode == taskReviewRules {
		household, readErr := commands.Household(ctx)
		if readErr != nil {
			return result, readErr
		}
		result.currency = household.BaseCurrency
		origin, readErr := commands.HistoryOrigin(ctx)
		if readErr == nil && origin != nil && origin.Timezone != "" && origin.Timezone != "Local" {
			if _, err := domain.LoadFinancialLocation(origin.Timezone); err == nil {
				result.timezone = origin.Timezone
			}
		}
	}
	return result, nil
}

func (p *tasksPage) writeReviewManagement() {
	d := p.reviewManagement.dialog
	write := d.write
	d.writeErr, d.saved = nil, false
	d.writing = runHistoryRead(&p.workers, p.invalidate, func() (struct{}, error) {
		return struct{}{}, write(p.ctx)
	})
}

func (p *tasksPage) pollReviewManagement(d *taskReviewManagementSheet) {
	select {
	case result := <-d.loading:
		d.cancel()
		d.cancel, d.loading = nil, nil
		d.current, d.readErr = result.value, result.err
	default:
	}
	select {
	case result := <-d.writing:
		d.writing, d.writeErr = nil, result.err
		var conflict *domain.Error
		if result.err == nil || errors.As(result.err, &conflict) && (conflict.Code == domain.ErrConflict || conflict.Code == domain.ErrNotFound) {
			d.write, d.saved = nil, result.err == nil
			if result.err != nil || d.mode != taskReviewRules || !p.queueReviewRefresh() {
				p.reviewAck.generation++
				p.resetReviewPage()
				p.invalidateTaskBadges()
				p.read()
			}
			p.readReviewManagement()
		}
	default:
	}
}

func (p *tasksPage) layoutReviewManagementSheet(gtx layout.Context, view ui.View) {
	d := p.reviewManagement.dialog
	if d == nil {
		return
	}
	p.pollReviewManagement(d)
	if d.editor != nil {
		p.layoutReviewRuleEditor(gtx, view, d)
		return
	}
	if d.editorRestore != nil && d.loading == nil && !p.reviewRefreshPending() {
		gtx.Execute(key.FocusCmd{Tag: d.editorRestore})
		d.editorRestore = nil
	}
	tags := []event.Tag{&d.back, &d.previous, &d.next, &d.newRule, &d.retryRule}
	for _, button := range d.buttons {
		tags = append(tags, button)
	}
	for _, buttons := range []map[domain.ReviewRuleID]*widget.Clickable{d.ruleEdits, d.ruleArchives} {
		for _, button := range buttons {
			tags = append(tags, button)
		}
	}
	canClose := d.writing == nil
	if d.panel.dismissed(gtx, tags...) && canClose {
		if d.cancel != nil {
			d.cancel()
		}
		p.reviewManagement.dialog, p.reviewManagement.restore = nil, d.origin
		gtx.Execute(op.InvalidateCmd{})
		return
	}
	var title string
	switch d.mode {
	case taskReviewEpisodes:
		title = d.rule.Name
	case taskReviewEvents:
		title = d.episode.InstrumentName
	default:
		title = view.Language.Text(taskReviewPanelTitles[d.mode])
	}
	d.panel.layoutPanel(gtx, view, title, func(gtx layout.Context, body ui.View) layout.Dimensions {
		rows := p.reviewManagementRows(body, d)
		return body.List(&d.panel.list).Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
			return layout.Inset{Bottom: ui.Space8}.Layout(gtx, rows[i])
		})
	}, p.reviewManagementFooter(view, d), canClose)
}

func (p *tasksPage) reviewManagementRows(view ui.View, d *taskReviewManagementSheet) []layout.Widget {
	l := view.Language
	var rows []layout.Widget
	refreshPending := p.reviewRefreshPending()
	if refreshPending && d.usesPublishedReviewHistory() {
		return []layout.Widget{view.Message(l.Text(i18n.TasksReviewRefreshing), view.Colors.SecondaryInk)}
	}
	if p.reviewControls.notice == i18n.TasksReviewRefreshFailed && d.mode != taskReviewIgnored {
		rows = append(rows, view.Message(l.Text(i18n.TasksReviewRefreshFailed), view.Colors.ErrorInk))
	}
	switch {
	case d.writing != nil:
		return []layout.Widget{view.Message(l.Text(i18n.SettingsPending), view.Colors.SecondaryInk)}
	case d.loading != nil:
		return append(rows, view.Message(l.Text(i18n.TasksChecksLoading), view.Colors.SecondaryInk))
	case d.readErr != nil:
		return append(rows, view.Message(l.Text(i18n.TasksChecksReadFailed), view.Colors.ErrorInk))
	}
	if d.writeErr != nil {
		message := i18n.TasksReviewManageChanged
		if d.write != nil {
			message = i18n.TasksReviewManageUnverified
		}
		rows = append(rows, view.Message(l.Text(message), view.Colors.ErrorInk))
	} else if d.saved {
		rows = append(rows, view.Message(l.Text(i18n.TasksReviewManageSaved), view.Colors.Ink))
	}
	if refreshPending && d.mode == taskReviewRules {
		rows = append(rows, view.Message(l.Text(i18n.TasksReviewRefreshing), view.Colors.SecondaryInk))
	}
	manager := p.checks.(taskReviewManager)
	if _, canEdit := p.checks.(taskReviewRuleCommands); canEdit && d.mode == taskReviewRules && d.write == nil {
		if p.reviewManagement.pendingRule != nil {
			rows = append(rows, view.Message(l.Text(i18n.TasksReviewManageUnverified), view.Colors.WarningInk),
				p.reviewManagementButton(view, &d.retryRule, i18n.TasksReviewRuleRetry, !refreshPending, func() { p.resumeReviewRuleSave(d) }))
		} else {
			rows = append(rows, p.reviewManagementButton(view, &d.newRule, i18n.TasksReviewRuleNew, d.current.timezone != "" && !refreshPending, func() {
				p.openReviewRuleEditor(d, domain.ReviewRule{}, &d.newRule, false)
			}))
			if d.current.timezone == "" {
				rows = append(rows, view.Message(l.Text(i18n.TasksReviewRuleZoneUnavailable), view.Colors.WarningInk))
			}
		}
	}
	start := len(rows)
	switch d.mode {
	case taskReviewRules:
		for _, rule := range d.current.rules {
			if rule.ArchivedAt != nil {
				continue
			}
			rows = append(rows, p.reviewRuleManagementRow(view, manager, d, rule))
		}
	case taskReviewIgnored:
		for _, item := range d.current.suppressions {
			rows = append(rows, p.reviewSuppressionManagementRow(view, manager, d, item))
		}
	case taskReviewHistory:
		for _, rule := range d.current.rules {
			selectRule := func() {
				d.rule, d.ruleCursors, d.mode = rule, d.cursors, taskReviewEpisodes
				p.changeReviewManagementPage(nil)
			}
			rows = append(rows, taskLink(view, portfolioButton(d.buttons, string(rule.ID)), rule.Name, selectRule))
		}
	case taskReviewEpisodes:
		for _, episode := range d.current.history {
			rows = append(rows, p.reviewEpisodeManagementRow(view, d, episode))
		}
	case taskReviewEvents:
		for _, item := range d.current.events {
			label := l.Text(taskReviewEpisodeEventLabel(item.Kind))
			rows = append(rows, fundsCard(view, label, view.Message(statementRecordedTime(view, item.CreatedAt), view.Colors.SecondaryInk)))
		}
	}
	if len(rows) == start {
		rows = append(rows, view.Message(l.Text(i18n.TasksReviewManageEmpty), view.Colors.SecondaryInk))
	}
	return rows
}

func (p *tasksPage) changeReviewManagementPage(cursors []string) {
	d := p.reviewManagement.dialog
	d.cursors, d.panel.list.Position = cursors, layout.Position{}
	d.panel.focus = true
	p.readReviewManagement()
}

func (p *tasksPage) reviewManagementFooter(view ui.View, d *taskReviewManagementSheet) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		var buttons []layout.Widget
		if d.mode == taskReviewEpisodes || d.mode == taskReviewEvents {
			buttons = append(buttons, p.reviewManagementButton(view, &d.back, i18n.TasksReviewManageBack, d.writing == nil, func() {
				if d.mode == taskReviewEvents {
					d.mode = taskReviewEpisodes
					p.changeReviewManagementPage(d.episodeCursors)
				} else {
					d.mode = taskReviewHistory
					p.changeReviewManagementPage(d.ruleCursors)
				}
			}))
		}
		switch {
		case d.readErr != nil:
			buttons = append(buttons, p.reviewManagementButton(view, &d.panel.retry, i18n.HistoryRetry, true, func() { p.changeReviewManagementPage(nil) }))
		case d.writeErr != nil && d.write != nil:
			buttons = append(buttons, p.reviewManagementButton(view, &d.panel.retry, i18n.HistoryRetry, true, p.writeReviewManagement))
		case d.loading == nil && d.writing == nil && !(d.usesPublishedReviewHistory() && p.reviewRefreshPending()) && (d.current.next != "" || len(d.cursors) > 0):
			buttons = append(buttons,
				p.reviewManagementButton(view, &d.previous, i18n.TasksPrevious, len(d.cursors) != 0, func() { p.changeReviewManagementPage(d.cursors[:len(d.cursors)-1]) }),
				p.reviewManagementButton(view, &d.next, i18n.TasksNext, d.current.next != "", func() { p.changeReviewManagementPage(append(d.cursors, d.current.next)) }),
			)
		}
		return (ui.Wrap{Gap: ui.Space8}).Layout(gtx, len(buttons), func(gtx layout.Context, i int) layout.Dimensions { return buttons[i](gtx) })
	}
}

func (p *tasksPage) reviewManagementButton(view ui.View, button *widget.Clickable, label i18n.MessageID, enabled bool, action func(), subject ...string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if !enabled {
			gtx = gtx.Disabled()
		}
		if button.Clicked(gtx) {
			action()
			gtx.Execute(op.InvalidateCmd{})
		}
		title := view.Language.Text(label)
		name := title
		if len(subject) == 1 {
			name += " · " + subject[0]
		}
		view.Focus.Watch(gtx, button)
		return view.ButtonOf(button, ui.ButtonSpec{Variant: ui.ButtonOutline, Title: title, Name: name})(gtx)
	}
}

func (p *tasksPage) reviewRuleManagementRow(view ui.View, manager taskReviewManager, d *taskReviewManagementSheet, rule domain.ReviewRule) layout.Widget {
	l := view.Language
	state, toggle := i18n.TasksReviewManageDisabled, i18n.TasksReviewManageEnable
	if rule.Enabled {
		state, toggle = i18n.TasksReviewManageEnabled, i18n.TasksReviewManagePause
	}
	priority, _ := taskReviewPriority(rule.Severity)
	rows := []layout.Widget{
		view.Message(l.Text(state)+" · "+l.Text(priority)+" · "+fmt.Sprintf(l.Text(i18n.TasksReviewManageVersion), rule.CurrentConditionVersion), view.Colors.Ink),
		view.Message(reviewRuleManagementScope(view, d.current.instruments, rule.Spec.Target), view.Colors.SecondaryInk),
		view.Message(reviewRuleManagementTrigger(view, rule.Spec), view.Colors.SecondaryInk),
		view.Message(reviewRuleManagementPredicate(view, d.current.instruments, rule.Spec.Predicate), view.Colors.Ink),
	}
	if d.write == nil && p.reviewManagement.pendingRule == nil {
		start := func() {
			input := application.SaveReviewRuleV2Input{RuleID: string(rule.ID), MutationID: domain.NewMutationID().String(),
				ExpectedRevision: rule.RowRevision, Name: rule.Name, Enabled: !rule.Enabled, Severity: rule.Severity, Spec: rule.Spec}
			d.write = func(ctx context.Context) error {
				_, err := manager.UpdateReviewRuleV2(ctx, input)
				return err
			}
			d.panel.focus = true
			p.writeReviewManagement()
		}
		rows = append(rows, p.reviewManagementButton(view, portfolioButton(d.buttons, string(rule.ID)), toggle, rule.RowRevision > 0 && !p.reviewRefreshPending(), start, rule.Name))
		if _, canEdit := manager.(taskReviewRuleCommands); canEdit {
			if d.ruleEdits == nil {
				d.ruleEdits = make(map[domain.ReviewRuleID]*widget.Clickable)
				d.ruleArchives = make(map[domain.ReviewRuleID]*widget.Clickable)
			}
			edit := portfolioButton(d.ruleEdits, rule.ID)
			archive := portfolioButton(d.ruleArchives, rule.ID)
			rows = append(rows,
				p.reviewManagementButton(view, edit, i18n.TasksReviewRuleEdit, rule.RowRevision > 0 && !p.reviewRefreshPending(), func() {
					p.openReviewRuleEditor(d, rule, edit, false)
				}, rule.Name),
				p.reviewManagementButton(view, archive, i18n.TasksReviewRuleArchive, rule.RowRevision > 0 && !p.reviewRefreshPending(), func() {
					p.openReviewRuleEditor(d, rule, archive, true)
				}, rule.Name),
			)
		}
	}
	return fundsCard(view, rule.Name, rows...)
}

func reviewRuleManagementScope(view ui.View, names map[domain.InstrumentID]string, target domain.ReviewRuleTarget) string {
	if target.Kind == "all_current" {
		return view.Language.Text(i18n.TasksReviewManageAllCurrent)
	}
	return strings.Join(reviewManagementInstrumentNames(view, names, target.InstrumentIDs), ", ")
}

func reviewManagementInstrumentNames(view ui.View, names map[domain.InstrumentID]string, ids []domain.InstrumentID) []string {
	labels := make([]string, 0, len(ids))
	for _, id := range ids {
		name := names[id]
		if name == "" {
			name = view.Language.Text(i18n.TasksReviewManageUnnamedInstrument)
		}
		labels = append(labels, name)
	}
	return labels
}

func reviewRuleManagementTrigger(view ui.View, spec domain.ReviewRuleSpec) string {
	l := view.Language
	policy := spec.TriggerPolicy
	label := l.Text(i18n.TasksReviewManageSingle)
	switch policy.Kind {
	case "consecutive":
		label = fmt.Sprintf(l.Text(i18n.TasksReviewManageConsecutive), policy.Count)
	case "rolling":
		label = fmt.Sprintf(l.Text(i18n.TasksReviewManageCount), policy.MinHits, policy.WindowDays)
	}
	return label + " · " + spec.Schedule.Timezone
}

func reviewRuleManagementPredicate(view ui.View, names map[domain.InstrumentID]string, node domain.ReviewPredicateNode) string {
	l := view.Language
	if node.Leaf != nil {
		leaf := node.Leaf
		switch leaf.Metric {
		case "instrument":
			return strings.Join(reviewManagementInstrumentNames(view, names, leaf.InstrumentIDs), ", ")
		case "type":
			var labels []string
			for _, kind := range leaf.Types {
				labels = append(labels, l.Text(instrumentDetailTypes[kind]))
			}
			return strings.Join(labels, ", ")
		}
		metric := l.Text(taskReviewMetric(leaf.Metric))
		if leaf.LookbackDays > 0 {
			metric += " · " + fmt.Sprintf(l.Text(i18n.TasksReviewLookbackDays), leaf.LookbackDays)
		}
		preferences := settings.Settings{DecimalSeparator: view.DecimalSeparator, GroupingSeparator: view.GroupingSeparator}
		threshold := format.ExactDecimal(leaf.Value, preferences)
		if leaf.Currency == "" {
			return metric + " " + leaf.Operator + " " + threshold + "%"
		}
		threshold += " " + leaf.Currency.String()
		if leaf.FXMode == "convert_on_day" {
			threshold += " · " + l.Text(i18n.TasksReviewManageConvertOnDay)
		}
		return metric + " " + leaf.Operator + " " + threshold
	}
	children, joiner := node.All, i18n.TasksReviewManageAnd
	if len(node.Any) > 0 {
		children, joiner = node.Any, i18n.TasksReviewManageOr
	}
	labels := make([]string, 0, len(children))
	for _, child := range children {
		labels = append(labels, reviewRuleManagementPredicate(view, names, child))
	}
	return "(" + strings.Join(labels, " "+l.Text(joiner)+" ") + ")"
}

func (p *tasksPage) reviewSuppressionManagementRow(view ui.View, manager taskReviewManager, d *taskReviewManagementSheet, item domain.ReviewSuppression) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		name := reviewManagementInstrumentNames(view, d.current.instruments, []domain.InstrumentID{item.InstrumentID})[0]
		label, expired := reviewSuppressionManagementLabel(view, item, gtx.Now)
		rows := []layout.Widget{view.Message(label, view.Colors.SecondaryInk)}
		if item.RuleID != "" {
			rows = append(rows, view.Message(view.Language.Text(i18n.TasksReviewManageRuleScope), view.Colors.SecondaryInk))
		}
		if d.write == nil {
			resume := func() {
				mutationID := domain.NewMutationID().String()
				d.write = func(ctx context.Context) error {
					return manager.ClearReviewSuppressionV2(ctx, item.ID, mutationID, item.Revision)
				}
				d.panel.focus = true
				p.writeReviewManagement()
			}
			action := i18n.TasksReviewManageResume
			if expired {
				action = i18n.TasksReviewManageRemoveExpired
			}
			rows = append(rows, p.reviewManagementButton(view, portfolioButton(d.buttons, item.ID), action, item.Revision > 0, resume, name))
		}
		return fundsCard(view, name, rows...)(gtx)
	}
}

func reviewSuppressionManagementLabel(view ui.View, item domain.ReviewSuppression, now time.Time) (string, bool) {
	l := view.Language
	if item.Mode == "permanent" {
		return l.Text(i18n.TasksReviewManagePermanent), false
	}
	active, err := domain.ActiveReviewSuppression([]domain.ReviewSuppression{item}, item.InstrumentID, item.RuleID, now)
	if err != nil {
		return l.Text(i18n.TasksReviewManageUnknownExpiry), false
	}
	state := i18n.TasksReviewManageUntil
	if active == nil {
		state = i18n.TasksReviewManageExpired
	}
	return fmt.Sprintf(l.Text(state), historyDay(view, item.UntilOn), item.Timezone), active == nil
}

func (p *tasksPage) reviewEpisodeManagementRow(view ui.View, d *taskReviewManagementSheet, episode domain.ReviewEpisodeHistoryItem) layout.Widget {
	l := view.Language
	state := i18n.TasksReviewManageOpenEpisode
	if episode.ResolvedAt != "" {
		state = reviewEpisodeResolutionLabel(episode.ResolvedReason)
	} else if episode.AcknowledgedAt != "" {
		state = i18n.TasksReviewManageAckEpisode
	}
	rows := []layout.Widget{
		view.Message(l.Text(state)+" · "+fmt.Sprintf(l.Text(i18n.TasksReviewManageVersion), episode.OpenedConditionVersion), view.Colors.Ink),
		view.Message(fmt.Sprintf(l.Text(i18n.TasksReviewTriggered), historyDay(view, episode.TriggeredOn)), view.Colors.SecondaryInk),
		view.Message(fmt.Sprintf(l.Text(i18n.TasksReviewWindow), historyDay(view, episode.WindowStart), historyDay(view, episode.WindowEnd), episode.HitCount), view.Colors.SecondaryInk),
	}
	if episode.AcknowledgedAt != "" {
		rows = append(rows, view.Message(fmt.Sprintf(l.Text(i18n.TasksReviewManageAcknowledgedAt), statementRecordedTime(view, episode.AcknowledgedAt)), view.Colors.Ink))
	}
	if episode.ResolvedAt != "" {
		rows = append(rows, view.Message(fmt.Sprintf(l.Text(i18n.TasksReviewManageResolvedAt), statementRecordedTime(view, episode.ResolvedAt)), view.Colors.Ink))
	}
	events := func() {
		d.episode, d.episodeCursors, d.mode = episode, d.cursors, taskReviewEvents
		p.changeReviewManagementPage(nil)
	}
	return fundsCard(view, episode.InstrumentName, append(rows, p.reviewManagementButton(view, portfolioButton(d.buttons, string(episode.EpisodeID)), i18n.TasksReviewManageEvents, true, events, episode.InstrumentName))...)
}

func reviewEpisodeResolutionLabel(reason string) i18n.MessageID {
	switch reason {
	case "recovered":
		return i18n.TasksReviewManageRecovered
	case "position_closed":
		return i18n.TasksReviewManagePositionClosed
	case "rule_archived":
		return i18n.TasksReviewManageRuleArchived
	case "rule_replaced":
		return i18n.TasksReviewManageRuleReplaced
	case "evidence_corrected":
		return i18n.TasksReviewManageEvidenceCorrected
	default:
		return i18n.TasksReviewManageResolved
	}
}

func taskReviewEpisodeEventLabel(kind string) i18n.MessageID {
	switch kind {
	case "opened":
		return i18n.TasksReviewManageEventOpened
	case "acknowledged":
		return i18n.TasksReviewManageAckEpisode
	case "resolved":
		return i18n.TasksReviewManageResolved
	default:
		return i18n.TasksReviewManageEvents
	}
}
