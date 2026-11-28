package desktop

import (
	"context"
	"fmt"
	"image"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/accessibility"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
)

type taskReviewCoverageReader interface {
	ListReviewCoverageV2(context.Context, domain.ReviewCoverageFilter, string, int) (domain.ReviewCoveragePage, error)
}

type taskReviewRefresher interface {
	ReconcileInvestmentReviewsV2(context.Context) (application.ReviewReconcileResult, error)
}

type taskReviewControls struct {
	status, instrument ui.Select
	search             ui.SearchField
	refresh            widget.Clickable
	refreshRequest     <-chan historyResult[application.ReviewReconcileResult]
	refreshQueued      bool
	startupChecked     bool
	notice             i18n.MessageID
}

const (
	taskReviewStatusUnignored    = "unignored"
	taskReviewStatusAll          = "all"
	taskReviewStatusPending      = "pending"
	taskReviewStatusAcknowledged = "acknowledged"
	taskReviewStatusIgnored      = "ignored"
	taskReviewStatusUnknown      = "unknown"
	taskReviewStatusConfirming   = "confirming"
	taskReviewStatusPaused       = "paused"
	taskReviewStatusCoverage     = "coverage"
)

var taskReviewFilterStates = [...]string{
	taskReviewStatusUnignored, taskReviewStatusAll, taskReviewStatusPending, taskReviewStatusAcknowledged,
	taskReviewStatusIgnored, taskReviewStatusUnknown, taskReviewStatusConfirming, taskReviewStatusPaused, taskReviewStatusCoverage,
}

var taskReviewInstrumentTypes = [...]domain.InstrumentType{
	domain.InstrumentStock, domain.InstrumentETF, domain.InstrumentMutualFund, domain.InstrumentBankInvestmentProduct,
	domain.InstrumentBond, domain.InstrumentPreciousMetal, domain.InstrumentCrypto, domain.InstrumentOther,
}

func taskReviewStatusLabel(status string) i18n.MessageID {
	switch status {
	case "unignored":
		return i18n.TasksReviewUnignored
	case "all":
		return i18n.TasksReviewAll
	case "pending":
		return i18n.TasksReviewNeedsAttention
	case "acknowledged":
		return i18n.TasksReviewRead
	case "ignored":
		return i18n.TasksReviewIgnored
	case "triggered":
		return i18n.TasksReviewTriggeredStatus
	case "confirming":
		return i18n.TasksReviewConfirming
	case "paused":
		return i18n.TasksReviewPaused
	case "coverage":
		return i18n.TasksReviewCoverage
	case "unknown":
		return i18n.TasksReviewMissingData
	case "uncomputed":
		return i18n.TasksReviewUncomputed
	case "healthy":
		return i18n.TasksReviewHealthy
	default:
		return i18n.TasksReviewUnknown
	}
}

func taskReviewCoverageMode(status string) bool {
	switch status {
	case "unknown", "confirming", "paused", "coverage":
		return true
	default:
		return false
	}
}

func normalizeTaskReviewFilter(filter domain.ReviewAlertFilter) domain.ReviewAlertFilter {
	if filter.Status == "" {
		filter.Status = taskReviewStatusUnignored
	}
	return filter
}

func (p *tasksPage) resetReviewPage() {
	p.reviewCursors, p.list.Position = nil, layout.Position{}
}

func (p *tasksPage) changeReviewFilter(gtx layout.Context, filter domain.ReviewAlertFilter) {
	if p.reviewFilter == filter {
		return
	}
	p.reviewFilter = filter
	p.resetReviewPage()
	p.read()
	gtx.Execute(op.InvalidateCmd{})
}

func (p *tasksPage) layoutReviewFilters(gtx layout.Context, view ui.View) layout.Dimensions {
	l, c := view.Language, &p.reviewControls
	filter := p.reviewFilter
	field := func(gtx layout.Context, view ui.View, index int) layout.Dimensions {
		switch index {
		case 0:
			if p.reviewIgnore.fallback && gtx.Enabled() && p.request == nil {
				gtx.Execute(key.FocusCmd{Tag: &c.status.Trigger})
				p.reviewIgnore.fallback = false
			}
			var items []ui.Choice
			_, coverage := p.checks.(taskReviewCoverageReader)
			for _, status := range taskReviewFilterStates {
				if coverage || !taskReviewCoverageMode(status) {
					items = append(items, ui.Choice{ID: status, Label: l.Text(taskReviewStatusLabel(status))})
				}
			}
			c.status.Layout(gtx, view, ui.PickerField{Label: i18n.TasksReviewStatusFilter, Origin: view.Origin, HideLabel: true},
				ui.SelectOptions{Items: items}, filter.Status, func(value string) {
					filter.Status = value
					p.changeReviewFilter(gtx, filter)
				})
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.ControlDefault))}
		case 1:
			items := []ui.Choice{{ID: taskReviewStatusAll, Label: l.Text(i18n.TasksReviewAllTypes)}}
			for _, kind := range taskReviewInstrumentTypes {
				items = append(items, ui.Choice{ID: string(kind), Label: l.Text(instrumentDetailTypes[kind])})
			}
			value := filter.InstrumentType
			if value == "" {
				value = taskReviewStatusAll
			}
			c.instrument.Layout(gtx, view, ui.PickerField{Label: i18n.PortfolioInstrumentType, Origin: view.Origin, HideLabel: true},
				ui.SelectOptions{Items: items}, value, func(value string) {
					if value == taskReviewStatusAll {
						value = ""
					}
					filter.InstrumentType = value
					p.changeReviewFilter(gtx, filter)
				})
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.ControlDefault))}
		default:
			return c.search.LayoutCompact(gtx, view, i18n.TasksReviewSearch, i18n.TasksReviewSearchHint, func(value string) {
				filter.Query = value
				p.changeReviewFilter(gtx, filter)
			})
		}
	}
	return view.Panel(gtx, view.Colors.Divider, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(ui.Space8).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			pad := gtx.Dp(ui.Space8)
			view.Origin = view.Origin.Add(image.Pt(pad, pad))
			const pickerWidth = 158
			const searchWidth = 208
			grid := ui.Grid{MinColumn: pickerWidth, MaxColumns: 2, Gap: ui.Space8}
			width := gtx.Constraints.Max.X
			picker := gtx.Dp(pickerWidth)
			if width >= 2*picker+gtx.Dp(searchWidth)+2*pad {
				status := ui.Place(gtx, view, image.Point{}, picker, func(gtx layout.Context, view ui.View) layout.Dimensions {
					return field(gtx, view, 0)
				})
				kind := ui.Place(gtx, view, image.Pt(picker+pad, 0), picker, func(gtx layout.Context, view ui.View) layout.Dimensions {
					return field(gtx, view, 1)
				})
				search := ui.Place(gtx, view, image.Pt(2*(picker+pad), 0), gtx.Dp(searchWidth), func(gtx layout.Context, view ui.View) layout.Dimensions {
					return field(gtx, view, 2)
				})
				return layout.Dimensions{Size: image.Pt(width, max(status.Size.Y, kind.Size.Y, search.Size.Y))}
			}
			filters := grid.Layout(gtx, view, 2, field)
			y := filters.Size.Y + pad
			search := ui.Place(gtx, view, image.Pt(0, y), width, func(gtx layout.Context, view ui.View) layout.Dimensions {
				return field(gtx, view, 2)
			})
			return layout.Dimensions{Size: image.Pt(width, y+search.Size.Y)}
		})
	})
}

func (p *tasksPage) reviewHeaderActions(view ui.View) layout.Widget {
	if p.tab != tasksInvestment {
		return nil
	}
	var actions []layout.Widget
	if _, supported := p.checks.(taskReviewRefresher); supported {
		actions = append(actions, p.reviewRefreshAction(view))
	}
	if _, supported := p.checks.(taskReviewManager); supported {
		for _, mode := range [...]taskReviewPanel{taskReviewHistory, taskReviewIgnored, taskReviewRules} {
			actions = append(actions, p.reviewManagementTrigger(view, mode))
		}
	}
	if len(actions) == 0 {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		return (ui.Wrap{Gap: ui.Space8, Middle: true}).Layout(gtx, len(actions), func(gtx layout.Context, index int) layout.Dimensions {
			return actions[index](gtx)
		})
	}
}

func (p *tasksPage) reconcileFirstReview() {
	c := &p.reviewControls
	if c.startupChecked || p.tab != tasksInvestment {
		return
	}
	var status string
	if p.review != nil {
		status = p.review.ProjectionStatus
	} else if p.reviewCoverage != nil {
		status = p.reviewCoverage.ProjectionStatus
	} else {
		return
	}
	c.startupChecked = true
	switch status {
	case "pending", "incomplete", "stale":
		p.queueReviewRefresh()
	}
}

func (p *tasksPage) reviewRefreshPending() bool {
	c := &p.reviewControls
	return c.refreshQueued || c.refreshRequest != nil
}

func (p *tasksPage) queueReviewRefresh() bool {
	if _, supported := p.checks.(taskReviewRefresher); !supported {
		return false
	}
	c := &p.reviewControls
	c.refreshQueued, c.notice = true, i18n.TasksReviewRefreshing
	p.startReviewRefresh()
	return true
}

func (p *tasksPage) startReviewRefresh() {
	c := &p.reviewControls
	if !c.refreshQueued || c.refreshRequest != nil || p.request != nil || p.taskBadges.request != nil || p.reviewAck.request != nil || p.reviewIgnoreWriting() {
		return
	}
	refresher := p.checks.(taskReviewRefresher)
	c.refreshQueued = false
	c.refreshRequest = runHistoryRead(&p.workers, p.invalidate, func() (application.ReviewReconcileResult, error) {
		return refresher.ReconcileInvestmentReviewsV2(p.ctx)
	})
}

func (p *tasksPage) reviewRefreshAction(view ui.View) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		c := &p.reviewControls
		if _, ok := p.checks.(taskReviewRefresher); !ok {
			return layout.Dimensions{}
		}
		busy := p.reviewRefreshPending() || p.reviewAck.intent != nil || p.request != nil || p.taskBadges.request != nil || p.reviewIgnoreWriting()
		if busy {
			gtx = gtx.Disabled()
		}
		if gtx.Enabled() && c.refresh.Clicked(gtx) {
			p.queueReviewRefresh()
			gtx.Execute(op.InvalidateCmd{})
		}
		return taskPagerButton(view, &c.refresh, i18n.TasksReviewRefresh, !busy)(gtx)
	}
}

func (p *tasksPage) pollReviewRefresh(active bool) {
	c := &p.reviewControls
	select {
	case result := <-c.refreshRequest:
		c.refreshRequest = nil
		if c.refreshQueued {
			break
		}
		if result.err != nil {
			c.notice = i18n.TasksReviewRefreshFailed
		} else {
			p.reviewAck.generation++
			p.resetReviewPage()
			p.invalidateTaskBadges()
			if p.reviewAck.onChange != nil {
				p.reviewAck.onChange()
			}
		}
		if active && p.tab == tasksInvestment {
			p.read()
			p.rereadOpenReviewHistory(result.err == nil)
		}
	default:
	}
	if active {
		p.startReviewRefresh()
	}
}

func (p *tasksPage) updateReviewRefreshNotice() {
	c := &p.reviewControls
	if c.notice != i18n.TasksReviewRefreshing || p.reviewRefreshPending() {
		return
	}
	status := ""
	if p.review != nil {
		status = p.review.ProjectionStatus
	} else if p.reviewCoverage != nil {
		status = p.reviewCoverage.ProjectionStatus
	}
	c.notice = i18n.NoMessage
	if status == "complete" {
		c.notice = i18n.TasksReviewRefreshed
	}
}

func taskReviewProjection(view ui.View, status string) layout.Widget {
	l := view.Language
	switch status {
	case "complete":
		return nil
	case "stale":
		return view.Message(l.Text(i18n.TasksReviewStale), view.Colors.WarningInk)
	case "needs_repair":
		return view.Message(l.Text(i18n.TasksReviewRepair), view.Colors.ErrorInk)
	default:
		return view.Message(l.Text(i18n.TasksReviewPending), view.Colors.SecondaryInk)
	}
}

func taskReviewBadge(view ui.View, status string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		tone := ui.BadgeNeutral
		switch status {
		case "pending", "unknown", "uncomputed":
			tone = ui.BadgeWarning
		case "acknowledged", "healthy":
			tone = ui.BadgeSuccess
		}
		return view.Badge(gtx, tone, view.Language.Text(taskReviewStatusLabel(status)))
	}
}

func (p *tasksPage) reviewInstrumentAction(view ui.View, id domain.InstrumentID, name string) layout.Widget {
	if _, err := domain.ParseInstrumentID(id.String()); err != nil || p.openInstrument == nil {
		return nil
	}
	button := portfolioButton(p.instruments, id)
	label := fmt.Sprintf(view.Language.Text(i18n.PortfolioOpenInstrument), name)
	return taskLink(view, button, label, func() { p.openInstrument(id, name, button) })
}

func (p *tasksPage) reviewCoverageRows(view ui.View) []layout.Widget {
	l := view.Language
	page := p.reviewCoverage
	var rows []layout.Widget
	if status := taskReviewProjection(view, page.ProjectionStatus); status != nil {
		rows = append(rows, status)
	}
	if len(page.Items) == 0 && page.ProjectionStatus == "complete" {
		rows = append(rows, taskReviewEmptyState(view, i18n.TasksReviewNoCoverage, false))
	}
	for _, group := range page.Items {
		kind := l.Text(instrumentDetailTypes[group.InstrumentType])
		fields := []layout.Widget{view.Message(kind, view.Colors.SecondaryInk), taskReviewBadge(view, group.Status)}
		for _, rule := range group.Rules {
			fields = append(fields, view.Hairline,
				view.Message(rule.Name+" · "+l.Text(taskReviewStatusLabel(rule.State)), view.Colors.Ink))
			if rule.Window.WindowStart != "" && rule.LatestClosedOn != "" {
				window := fmt.Sprintf(l.Text(i18n.TasksReviewCoverageWindow), historyDay(view, rule.Window.WindowStart),
					historyDay(view, rule.LatestClosedOn), rule.Window.HitCount, rule.Window.UnknownCount)
				fields = append(fields, view.Message(window, view.Colors.SecondaryInk))
			}
			var reasons []string
			for _, reason := range rule.Missing {
				reasons = append(reasons, l.Text(taskReviewCoverageReason(reason)))
			}
			if len(reasons) != 0 {
				fields = append(fields, view.Message(strings.Join(reasons, " · "), view.Colors.SecondaryInk))
			}
		}
		if len(group.Rules) == 0 {
			fields = append(fields, view.Message(l.Text(i18n.TasksReviewUncomputedHelp), view.Colors.SecondaryInk))
		}
		if link := p.reviewInstrumentAction(view, group.InstrumentID, group.DisplayName); link != nil {
			fields = append(fields, link)
		}
		card := fundsCard(view, group.DisplayName, fields...)
		rows = append(rows, func(gtx layout.Context) layout.Dimensions { return accessibility.Row(gtx, group.InstrumentID, card) })
	}
	return rows
}

func taskReviewCoverageReason(reason string) i18n.MessageID {
	switch reason {
	case "quote_missing", "daily_close_missing":
		return i18n.TasksReviewPriceMissing
	case "fx_missing":
		return i18n.TasksReviewFXMissing
	case "historical_cost":
		return i18n.TasksReviewCostMissing
	case "historical_amount_unknown":
		return i18n.TasksReviewHoldingAmountUnknown
	case "daily_performance_unknown":
		return i18n.TasksReviewPerformanceUnknown
	default:
		return i18n.TasksReviewAssessmentUnavailable
	}
}
