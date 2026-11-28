package desktop

import (
	"context"
	"image"
	"slices"
	"sync"

	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/domain"
)

type upcomingActionsReader interface {
	UpcomingActions(context.Context) (domain.UpcomingActions, error)
}

type tasksTab int

const (
	tasksUpcoming tasksTab = iota
	tasksInvestment
	tasksReconciliation
)

var taskTabLabels = [...]i18n.MessageID{i18n.TasksUpcomingTab, i18n.TasksInvestmentTab, i18n.TasksReconciliationTab}

type tasksVisit struct {
	tab                          tasksTab
	showEligible                 bool
	upcomingFilter               taskUpcomingFilter
	upcomingLimit                int
	position                     layout.Position
	reviewCursors                []string
	reviewFilter                 domain.ReviewAlertFilter
	reviewGeneration             uint64
	reconciliationAccount        domain.AccountID
	reconciliationList           reconciliationListVisit
	holdingSession               string
	holdingReceipt               domain.ActivityID
	holdingAudit                 []domain.ActivityID
	holdingAttempts              []string
	linkedJournal, recentJournal reconciliationJournalVisit
	journalReceipt               reconciliationReceiptKey
}

type tasksRead struct {
	upcoming    *domain.UpcomingActions
	review      *domain.ReviewAlertPage
	coverage    *domain.ReviewCoveragePage
	reviewKnown map[domain.ReviewEpisodeID]taskReviewKnown
	statements  []taskStatement
	holdings    holdingReconDirectory
}

type tasksPage struct {
	ctx              context.Context
	service          upcomingActionsReader
	invalidate       func()
	workers          sync.WaitGroup
	cancel           context.CancelFunc
	request          <-chan historyResult[tasksRead]
	current          *domain.UpcomingActions
	err              error
	list             widget.List
	reload           widget.Clickable
	links            map[string]*taskLinks
	openProduct      func(domain.ProductContractID, string, event.Tag)
	upcomingLinks    upcomingActionLinks
	showEligible     bool
	eligible         widget.Clickable
	upcomingHealth   widget.Clickable
	upcomingRefresh  widget.Clickable
	upcomingFilter   taskUpcomingFilter
	upcomingLimit    int
	upcomingTabs     [len(taskUpcomingFilters)]widget.Clickable
	upcomingMore     widget.Clickable
	verify           func(domain.ProductContractID, string, event.Tag)
	checks           taskChecksReader
	tab              tasksTab
	tabs             [len(taskTabLabels)]widget.Clickable
	taskBadges       taskCategoryBadges
	review           *domain.ReviewAlertPage
	reviewCoverage   *domain.ReviewCoveragePage
	reviewFilter     domain.ReviewAlertFilter
	reviewControls   taskReviewControls
	reviewIgnore     taskReviewIgnoreState
	reviewManagement taskReviewManagement
	reviewKnown      map[domain.ReviewEpisodeID]taskReviewKnown
	reviewCursors    []string
	reviewAck        taskReviewAcknowledgement
	statements       []taskStatement
	instruments      map[domain.InstrumentID]*widget.Clickable
	statementLinks   map[string]*widget.Clickable
	previous, next   widget.Clickable
	openInstrument   func(domain.InstrumentID, string, event.Tag)
	openStatement    openTaskStatement
	openActivity     func(domain.ActivityID, event.Tag)
	holdingRecon     *holdingReconciliation

	reconciliationAccount domain.AccountID
	reconciliationList    reconciliationSessionList
}

func newTasksPage(ctx context.Context, service upcomingActionsReader, invalidate func()) *tasksPage {
	return &tasksPage{ctx: ctx, service: service, invalidate: invalidate,
		list: widget.List{List: layout.List{Axis: layout.Vertical}}, links: make(map[string]*taskLinks),
		instruments: make(map[domain.InstrumentID]*widget.Clickable), statementLinks: make(map[string]*widget.Clickable)}
}

func (p *tasksPage) enter(visit tasksVisit, scroll int) event.Tag {
	p.tab, p.list.Position, p.showEligible = visit.tab, visit.position, visit.showEligible
	p.reconciliationAccount = visit.reconciliationAccount
	p.reconciliationList.reconciliationListVisit = visit.reconciliationList
	p.reconciliationList.returned = ""
	p.reconciliationList.scrollHistory, p.reconciliationList.focusTab = false, false
	p.upcomingFilter, p.upcomingLimit = visit.upcomingFilter, visit.upcomingLimit
	p.reviewFilter = normalizeTaskReviewFilter(visit.reviewFilter)
	if p.reviewControls.search.Field.Text() != p.reviewFilter.Query {
		p.reviewControls.search.Field.Editor.SetText(p.reviewFilter.Query)
	}
	p.reviewCursors = nil
	if visit.reviewGeneration == p.reviewAck.generation {
		p.reviewCursors = slices.Clone(visit.reviewCursors)
	} else if len(visit.reviewCursors) > 0 {
		p.list.Position = layout.Position{}
	}
	p.read()
	if c := p.holdingRecon; c != nil && visit.holdingSession != "" {
		if c.sessionButtons == nil {
			c.sessionButtons = make(map[string]*widget.Clickable)
		}
		buttons := c.sessionButtons
		if visit.reconciliationList.entry.working {
			if p.reconciliationList.working == nil {
				p.reconciliationList.working = make(map[string]*widget.Clickable)
			}
			buttons = p.reconciliationList.working
		}
		p.openHoldingReconciliation(visit.holdingSession, portfolioButton(buttons, visit.holdingSession))
		// The loading placeholder cannot keep the session's previous offset.
		// Restore it when the receipt and its preceding evidence are drawn.
		c.editScroll, c.restoreEditScroll = scroll, scroll != 0
		for _, id := range visit.holdingAudit {
			c.audit[id] = &holdingEvidenceDisclosure{open: true}
		}
		for _, item := range visit.holdingAttempts {
			c.itemButtons[item] = &holdingReconItemActions{attempts: holdingEvidenceDisclosure{open: true}}
		}
		c.linkedJournal.reconciliationJournalVisit, c.recentJournal.reconciliationJournalVisit = visit.linkedJournal, visit.recentJournal
		if visit.journalReceipt.operation != "" {
			c.journalReturn = visit.journalReceipt
			c.restore = nil
			return c.journalReceiptButton(visit.journalReceipt)
		}
		if visit.holdingReceipt != "" {
			c.restore = nil
			return portfolioButton(c.receiptButtons, visit.holdingReceipt)
		}
	}
	return nil
}

func (p *tasksPage) visit(focus event.Tag) tasksVisit {
	visit := tasksVisit{
		tab: p.tab, position: p.list.Position, showEligible: p.showEligible, reviewCursors: slices.Clone(p.reviewCursors),
		reconciliationAccount: p.reconciliationAccount,
		reconciliationList:    p.reconciliationList.reconciliationListVisit,
		reviewGeneration:      p.reviewAck.generation,
		reviewFilter:          p.reviewFilter,
		upcomingFilter:        p.upcomingFilter, upcomingLimit: p.upcomingLimit,
	}
	if c := p.holdingRecon; c != nil && c.id != "" {
		visit.holdingSession = c.id
		visit.linkedJournal, visit.recentJournal = c.linkedJournal.reconciliationJournalVisit, c.recentJournal.reconciliationJournalVisit
		for id, button := range c.journalReceipts {
			if focus == button {
				visit.journalReceipt = id
				break
			}
		}
		for id, state := range c.audit {
			if state.open {
				visit.holdingAudit = append(visit.holdingAudit, id)
			}
		}
		for id, state := range c.itemButtons {
			if state.attempts.open {
				visit.holdingAttempts = append(visit.holdingAttempts, id)
			}
		}
		for id, button := range c.receiptButtons {
			if focus == button {
				visit.holdingReceipt = id
				break
			}
		}
	}
	return visit
}

func (p *tasksPage) leave() {
	if p.cancel != nil {
		p.cancel()
	}
	p.cancel, p.request = nil, nil
}

func (p *tasksPage) read() {
	if p.tab == tasksInvestment && (p.reviewControls.refreshRequest != nil || p.reviewIgnoreWriting()) {
		return
	}
	p.leave()
	p.err = nil
	ctx, cancel := context.WithCancel(p.ctx)
	p.cancel = cancel
	tab := p.tab
	includeHoldings := p.holdingRecon != nil
	filter := normalizeTaskReviewFilter(p.reviewFilter)
	cursor := ""
	if len(p.reviewCursors) != 0 {
		cursor = p.reviewCursors[len(p.reviewCursors)-1]
	}
	p.request = runHistoryRead(&p.workers, p.invalidate, func() (tasksRead, error) {
		switch tab {
		case tasksInvestment:
			if taskReviewCoverageMode(filter.Status) {
				if reader, ok := p.checks.(taskReviewCoverageReader); ok {
					status := filter.Status
					if status == taskReviewStatusCoverage {
						status = taskReviewStatusAll
					}
					page, err := reader.ListReviewCoverageV2(ctx, domain.ReviewCoverageFilter{
						Status: status, InstrumentType: filter.InstrumentType, Query: filter.Query,
					}, cursor, 50)
					return tasksRead{coverage: &page}, err
				}
			}
			page, err := p.checks.ListReviewAlertGroupsV2(ctx, filter, cursor, 50)
			if err != nil {
				return tasksRead{}, err
			}
			return tasksRead{review: &page, reviewKnown: readTaskReviewKnown(ctx, p.checks, page)}, nil
		case tasksReconciliation:
			sessions, holdings, err := readTaskReconciliation(ctx, p.checks, includeHoldings)
			return tasksRead{statements: sessions, holdings: holdings}, err
		default:
			actions, err := p.service.UpcomingActions(ctx)
			return tasksRead{upcoming: &actions}, err
		}
	})
}

func (p *tasksPage) update() {
	defer p.updateTaskBadges()
	select {
	case result := <-p.request:
		p.leave()
		previous := p.current
		p.err, p.current, p.review, p.reviewCoverage, p.reviewKnown, p.statements = result.err, nil, nil, nil, nil, nil
		if p.err != nil {
			if p.tab == tasksUpcoming {
				p.current = previous
			}
			p.updateReviewRefreshNotice()
			p.releaseReviewIgnoreFocus()
			return
		}
		p.review, p.reviewCoverage = result.value.review, result.value.coverage
		if p.review != nil {
			p.taskBadges.values[tasksInvestment] = p.review.Summary.ActionableRules
		}
		p.updateReviewRefreshNotice()
		p.releaseReviewIgnoreFocus()
		p.reviewKnown, p.statements = result.value.reviewKnown, result.value.statements
		if p.tab == tasksReconciliation && p.holdingRecon != nil {
			p.holdingRecon.directory = result.value.holdings
		}
		actions := result.value.upcoming
		if actions == nil {
			return
		}
		p.current = actions
		p.upcomingLinks.retained(actions.Items)
		present := make(map[string]bool, len(actions.Items))
		for _, row := range actions.Items {
			present[row.ID] = true
		}
		for id := range p.links {
			if !present[id] {
				delete(p.links, id)
			}
		}
	default:
	}
}

func (p *tasksPage) layout(gtx layout.Context, view ui.View) layout.Dimensions {
	p.update()
	if p.holdingRecon.active() {
		if p.startReconciliationDraft() == nil {
			p.pollHoldingReconciliation()
		}
		return p.layoutHoldingReconciliation(gtx, view)
	}
	if p.checks != nil {
		for i := range p.tabs {
			if p.tabs[i].Clicked(gtx) && p.tab != tasksTab(i) {
				if p.tab == tasksReconciliation {
					p.reconciliationList.position = p.list.Position
				}
				visit := tasksVisit{tab: tasksTab(i), showEligible: p.showEligible, reviewFilter: p.reviewFilter,
					reviewGeneration: p.reviewAck.generation, upcomingFilter: p.upcomingFilter, upcomingLimit: p.upcomingLimit,
					reconciliationAccount: p.reconciliationAccount,
					reconciliationList:    p.reconciliationList.reconciliationListVisit}
				if visit.tab == tasksReconciliation {
					visit.position = visit.reconciliationList.position
				}
				p.enter(visit, 0)
				gtx.Execute(op.InvalidateCmd{})
			}
		}
	}
	if p.err != nil && p.request == nil && p.reload.Clicked(gtx) {
		p.invalidateTaskBadges()
		if p.tab == tasksInvestment {
			p.resetReviewPage()
		}
		p.read()
		gtx.Execute(op.InvalidateCmd{})
	}
	l := view.Language
	rows := []ui.ColumnChild{
		ui.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(8)}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if p.checks == nil {
						return tradeTitle(view, i18n.TasksUpcomingActions)(gtx)
					}
					return view.TabTrack(gtx, len(p.tabs), func(gtx layout.Context, i int) layout.Dimensions {
						return p.taskTabButton(gtx, view, tasksTab(i))
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if p.err == nil || p.tab == tasksUpcoming && p.current != nil {
						return layout.Dimensions{}
					}
					return taskPagerButton(view, &p.reload, i18n.HistoryRetry, p.request == nil)(gtx)
				}))
		}),
	}
	filterIndex, filterOrigin := -1, view.Origin
	if p.tab == tasksInvestment {
		filterIndex = len(rows)
		rows = append(rows, ui.Rigid(func(gtx layout.Context) layout.Dimensions {
			filterView := view
			filterView.Origin = filterOrigin
			return p.layoutReviewFilters(gtx, filterView)
		}))
		rows = append(rows, ui.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(ui.Space8)}.Layout(gtx,
				layout.Rigid(p.reviewRefreshAction(view)),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return p.layoutReviewManagement(gtx, view) }))
		}))
		if p.reviewControls.notice != i18n.NoMessage {
			rows = append(rows, ui.Rigid(view.Message(l.Text(p.reviewControls.notice), view.Colors.SecondaryInk)))
		}
		if p.reviewIgnore.notice != i18n.NoMessage {
			rows = append(rows, ui.Rigid(func(gtx layout.Context) layout.Dimensions { return p.layoutReviewIgnoreNotice(gtx, view) }))
		}
		if p.reviewAck.status != i18n.NoMessage {
			rows = append(rows, ui.Rigid(func(gtx layout.Context) layout.Dimensions { return p.layoutReviewAcknowledgement(gtx, view) }))
		}
	}
	listIndex, listOrigin := len(rows), view.Origin
	rows = append(rows,
		ui.Fill(func(gtx layout.Context) layout.Dimensions {
			loading, failed := i18n.TasksLoading, i18n.TasksReadFailed
			if p.tab != tasksUpcoming {
				loading, failed = i18n.TasksChecksLoading, i18n.TasksChecksReadFailed
			}
			hasUpcoming := p.tab == tasksUpcoming && p.current != nil
			switch {
			case p.request != nil && !hasUpcoming:
				return view.Message(l.Text(loading), view.Colors.SecondaryInk)(gtx)
			case p.err != nil && !hasUpcoming:
				return view.Message(l.Text(failed), view.Colors.ErrorInk)(gtx)
			}
			var rows []layout.Widget
			switch p.tab {
			case tasksInvestment:
				if p.reviewCoverage != nil {
					rows = p.reviewCoverageRows(view)
				} else if p.review != nil {
					listView := view.WithScrollAnchors(&p.list)
					return p.layoutReviewAlertRows(gtx, listView, listOrigin)
				}
			case tasksReconciliation:
				if p.holdingRecon == nil {
					rows = p.statementRows(view)
				} else {
					listView := view
					listView.Origin = listOrigin
					return p.layoutReconciliationList(gtx, listView)
				}
			default:
				if p.current != nil {
					rows = p.rows(view)
				}
			}
			p.list.Position = restoredPosition(p.list.Position, len(rows))
			return pageListGap(gtx, view, &p.list, l.Text(i18n.NavTasks), len(rows), ui.Space12, func(gtx layout.Context, i int) layout.Dimensions {
				return rows[i](gtx)
			})
		}),
		ui.Rigid(func(gtx layout.Context) layout.Dimensions { return p.layoutReviewPager(gtx, view) }))
	return (ui.Column{Gap: 10}).LayoutWithOrigins(gtx, view.Origin, func(index int, origin image.Point) {
		switch index {
		case filterIndex:
			filterOrigin = origin
		case listIndex:
			listOrigin = origin
		}
	}, rows...)
}
