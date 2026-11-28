package desktop

import (
	"context"
	"fmt"
	"image"
	"slices"
	"strings"

	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/accessibility"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui/lucide"
	"github.com/waltwang/nestworth-go/internal/domain"
)

type taskChecksReader interface {
	WithRead(context.Context, func(context.Context) error) error
	ListReviewAlertGroupsV2(context.Context, domain.ReviewAlertFilter, string, int) (domain.ReviewAlertPage, error)
	ListReconciliationSessions(context.Context) ([]domain.ReconciliationSession, error)
	ListAccounts(context.Context, domain.AccountFilter) ([]domain.AccountRecord, error)
	ListMembers(context.Context, bool) ([]domain.Member, error)
}

type taskStatement struct {
	session domain.ReconciliationSession
	account domain.Account
}

func readTaskReconciliation(ctx context.Context, service taskChecksReader, includeHoldings bool) (out []taskStatement, holdings holdingReconDirectory, err error) {
	err = service.WithRead(ctx, func(ctx context.Context) error {
		sessions, err := service.ListReconciliationSessions(ctx)
		if err != nil {
			return err
		}
		var ids []domain.AccountID
		candidates := make(map[string]domain.AccountID)
		for _, s := range sessions {
			if len(s.AccountIDs) != 1 || (s.Status != "in_progress" && s.Status != "paused") {
				continue
			}
			id, err := domain.ParseAccountID(s.AccountIDs[0])
			if err != nil || s.ID == "" {
				continue
			}
			candidates[s.ID] = id
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
		if !includeHoldings && len(ids) == 0 {
			return nil
		}
		filter := domain.AccountFilter{AccountIDs: ids}
		if includeHoldings {
			filter.AccountIDs = nil
		}
		accounts, err := service.ListAccounts(ctx, filter)
		if err != nil {
			return err
		}
		cards := make(map[domain.AccountID]domain.Account)
		for _, row := range accounts {
			if row.Account.ArchivedAt != nil {
				continue
			}
			if statementCard(row.Account) {
				cards[row.Account.ID] = row.Account
			}
			if includeHoldings {
				holdings.accounts = append(holdings.accounts, row)
			}
		}
		if includeHoldings && len(holdings.accounts) != 0 {
			members, memberErr := service.ListMembers(ctx, true)
			holdings.members, holdings.ownersFailed = members, memberErr != nil
		}
		for _, session := range sessions {
			if account, ok := cards[candidates[session.ID]]; ok {
				out = append(out, taskStatement{session, account})
			}
			if includeHoldings && (session.Status == "in_progress" || session.Status == "paused" || session.Status == "completed") {
				holdings.sessions = append(holdings.sessions, session)
			}
		}
		return nil
	})
	return out, holdings, err
}

func (p *tasksPage) reviewRows(view ui.View) []layout.Widget {
	l := view.Language
	report := p.review
	var rows []layout.Widget
	if summary := taskReviewSummary(view, report); summary != nil {
		rows = append(rows, summary)
	}
	if len(report.Items) == 0 && report.ProjectionStatus == "complete" {
		defaultFilter := normalizeTaskReviewFilter(p.reviewFilter) == (domain.ReviewAlertFilter{Status: taskReviewStatusUnignored})
		label := i18n.TasksReviewNoMatches
		if defaultFilter {
			label = i18n.TasksReviewEmpty
		}
		rows = append(rows, taskReviewEmptyState(view, label, defaultFilter))
	}
	for _, group := range report.Items {
		kind := l.Text(instrumentDetailTypes[group.InstrumentType])
		meta := []string{kind}
		if group.Currency != "" {
			meta = append(meta, group.Currency.String())
		}
		title := func(gtx layout.Context) layout.Dimensions {
			return (ui.Column{Gap: ui.Space2}).Layout(gtx,
				ui.Rigid(view.Body(ui.TextHeading, group.DisplayName, view.Colors.Ink)),
				ui.Rigid(view.Body(ui.TextCaption, strings.Join(meta, " · "), view.Colors.SecondaryInk)))
		}
		var fields []layout.Widget
		if link := p.reviewInstrumentAction(view, group.InstrumentID, group.DisplayName); link != nil {
			fields = append(fields, link)
		}
		for _, rule := range group.Rules {
			if len(fields) != 0 {
				fields = append(fields, view.Hairline)
			}
			known, hasKnownRead := p.reviewKnown[rule.EpisodeID]
			fields = append(fields, taskReviewRule(view, rule, p.reviewAcknowledgeButton(view, group.DisplayName, rule), known, hasKnownRead))
		}
		if p.reviewIgnore.reposition && p.reviewIgnore.restore == group.InstrumentID {
			p.list.Position = layout.Position{First: len(rows)}
			p.reviewIgnore.reposition = false
		}
		card := fundsCardWithHeader(view, p.reviewIgnoreHeader(view, group, title), fields...)
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return accessibility.Row(gtx, group.InstrumentID, card)
		})
	}
	return rows
}

func taskReviewSummary(view ui.View, report *domain.ReviewAlertPage) layout.Widget {
	l := view.Language
	status := taskReviewProjection(view, report.ProjectionStatus)
	if report.PublishedOn == "" && report.ProjectionStatus != "complete" {
		return status
	}
	summary := report.Summary
	counts := fmt.Sprintf(l.Text(i18n.TasksReviewSummary), summary.MatchedGroups, summary.TotalGroups, summary.PendingGroups, summary.ActionableRules, summary.UnknownGroups)
	rows := []ui.ColumnChild{ui.Rigid(view.Body(ui.TextLabel, counts, view.Colors.Ink))}
	if report.PublishedOn != "" {
		date := historyDay(view, report.PublishedOn)
		rows = append(rows, ui.Rigid(view.Body(ui.TextCaption, fmt.Sprintf(l.Text(i18n.TasksReviewPublished), date), view.Colors.SecondaryInk)))
	}
	if status != nil {
		rows = append(rows, ui.Rigid(status))
	}
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return view.Panel(gtx, view.Colors.Divider, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(ui.Space12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return (ui.Column{Gap: ui.Space4}).Layout(gtx, rows...)
			})
		})
	}
}

func taskReviewEmptyState(view ui.View, label i18n.MessageID, success bool) layout.Widget {
	icon, ink, fill := lucide.ClipboardCheck, view.Colors.SecondaryInk, view.Colors.HoverSurface
	if success {
		icon, ink = lucide.CircleCheck, view.Colors.Success
		fill = ui.Mix(view.Colors.Surface, ink, 0.12)
	}
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return view.CardPadded(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle, Gap: gtx.Dp(ui.Space8)}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						side := gtx.Dp(40)
						size := image.Pt(side, side)
						gtx.Constraints = layout.Exact(size)
						ui.FillRoundRect(gtx, image.Rectangle{Max: size}, ui.RadiusFull, fill)
						return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							side := gtx.Dp(20)
							gtx.Constraints = layout.Exact(image.Pt(side, side))
							return icon.Layout(gtx, ink)
						})
					}),
					layout.Rigid(view.Body(ui.TextLabel, view.Language.Text(label), view.Colors.Ink)),
				)
			})
		})
	}
}

func (p *tasksPage) statementRows(view ui.View) []layout.Widget {
	l := view.Language
	var rows []layout.Widget
	for _, row := range p.statements {
		if p.reconciliationAccount != "" && row.account.ID != p.reconciliationAccount {
			continue
		}
		s := row.session
		status := l.Text(statementStatus(s))
		when := statementRecordedTime(view, s.StartedAt)
		counts := s.Counts
		fields := []layout.Widget{
			view.Message(status, view.Colors.Ink),
			view.Message(fmt.Sprintf(l.Text(i18n.TasksStatementStarted), when), view.Colors.SecondaryInk),
			view.Message(fmt.Sprintf(l.Text(i18n.TasksStatementCounts), counts.Pending, counts.Unresolved, counts.Confirmed, counts.Skipped), view.Colors.Ink),
		}
		name := row.account.Name
		if len(s.AccountNames) == 1 && s.AccountNames[0] != "" {
			name = s.AccountNames[0]
		}
		if p.openStatement != nil {
			fields = append(fields, p.taskStatementAction(view, row, name))
		}
		rows = append(rows, fundsCard(view, name, fields...))
	}
	if len(rows) == 0 {
		rows = append(rows, view.Message(l.Text(i18n.TasksStatementsEmpty), view.Colors.Ink))
	}
	return rows
}

func (p *tasksPage) taskStatementAction(view ui.View, row taskStatement, name string) layout.Widget {
	s := row.session
	button := portfolioButton(p.statementLinks, s.ID)
	label := fmt.Sprintf(view.Language.Text(i18n.TasksOpenStatement), name, view.Language.Text(statementStatus(s)), statementRecordedTime(view, s.StartedAt))
	return taskLink(view, button, label, func() { p.openStatement(row.account.ID, s.ID, name, button) })
}

func taskLink(view ui.View, button *widget.Clickable, label string, open func()) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if button.Clicked(gtx) {
			open()
			gtx.Execute(op.InvalidateCmd{})
		}
		view.Focus.Watch(gtx, button)
		return layout.W.Layout(gtx, view.Button(button, label))
	}
}

func (p *tasksPage) layoutReviewPager(gtx layout.Context, view ui.View) layout.Dimensions {
	if p.tab != tasksInvestment || p.request != nil || p.err != nil {
		return layout.Dimensions{}
	}
	var cursor string
	switch {
	case p.reviewCoverage != nil:
		cursor = p.reviewCoverage.NextCursor
	case p.review != nil:
		cursor = p.review.NextCursor
	default:
		return layout.Dimensions{}
	}
	if cursor == "" && len(p.reviewCursors) == 0 {
		return layout.Dimensions{}
	}
	if cursor != "" && p.next.Clicked(gtx) {
		p.reviewCursors = append(p.reviewCursors, cursor)
		p.list.Position = layout.Position{}
		p.read()
	}
	if len(p.reviewCursors) > 0 && p.previous.Clicked(gtx) {
		p.reviewCursors = p.reviewCursors[:len(p.reviewCursors)-1]
		p.list.Position = layout.Position{}
		p.read()
	}
	return layout.Flex{Gap: gtx.Dp(8)}.Layout(gtx,
		layout.Rigid(taskPagerButton(view, &p.previous, i18n.TasksPrevious, len(p.reviewCursors) > 0)),
		layout.Rigid(taskPagerButton(view, &p.next, i18n.TasksNext, cursor != "")))
}

func taskPagerButton(view ui.View, button *widget.Clickable, label i18n.MessageID, enabled bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if !enabled {
			gtx = gtx.Disabled()
		}
		view.Focus.Watch(gtx, button)
		return view.Button(button, view.Language.Text(label))(gtx)
	}
}

type openTaskStatement func(domain.AccountID, string, string, event.Tag)
