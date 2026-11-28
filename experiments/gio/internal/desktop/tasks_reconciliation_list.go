package desktop

import (
	"fmt"
	"image"
	"slices"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/statement"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui/lucide"
	"github.com/waltwang/nestworth-go/internal/domain"
)

const reconciliationSessionsPerPage = 25

type reconciliationSessionFilter int

const (
	reconciliationCompleted reconciliationSessionFilter = iota
	reconciliationAll
	reconciliationInProgress
	reconciliationPaused
)

var reconciliationSessionFilters = [...]struct {
	filter reconciliationSessionFilter
	label  i18n.MessageID
}{
	{reconciliationAll, i18n.ReconciliationAllSessions},
	{reconciliationInProgress, i18n.ReconciliationFilterInProgress},
	{reconciliationPaused, i18n.StatementPaused},
	{reconciliationCompleted, i18n.StatementCompleted},
}

func (f reconciliationSessionFilter) matches(session domain.ReconciliationSession) bool {
	switch f {
	case reconciliationCompleted:
		return session.Status == "completed"
	case reconciliationInProgress:
		return session.Status == "in_progress"
	case reconciliationPaused:
		return session.Status == "paused"
	default:
		return true
	}
}

type reconciliationListEntry struct {
	working, present bool
	scroll           int
	position         layout.Position
}

type reconciliationListVisit struct {
	filter   reconciliationSessionFilter
	page     int
	position layout.Position
	entry    reconciliationListEntry
	start    *holdingReconDraft
}

type reconciliationSessionList struct {
	reconciliationListVisit
	working                    map[string]*widget.Clickable
	statusFilter               ui.Select
	previous, next             widget.Clickable
	scrollHistory, focusFilter bool
	returned                   string
	rowOrigin                  image.Point
	viewport                   image.Rectangle
	rowHeights                 []int
}

func (p *tasksPage) layoutReconciliationList(gtx layout.Context, view ui.View) layout.Dimensions {
	state := &p.reconciliationList
	viewport := image.Rectangle{Min: view.Origin, Max: view.Origin.Add(gtx.Constraints.Max)}
	state.viewport = viewport
	if view.Overlay != nil {
		view.Overlay.ScrollOutsidePanel(gtx, &p.list, viewport)
	}
	rows := p.holdingReconciliationRows(view)
	p.list.Position = restoredPosition(p.list.Position, len(rows))
	dims := pageListGapWithRowOrigins(gtx, view, &p.list, view.Language.Text(i18n.NavTasks),
		len(rows), ui.Space12, view.Origin, &state.rowHeights, func(origin image.Point, _, _ int) {
			state.rowOrigin = origin.Add(image.Pt(0, p.list.Position.Offset))
		}, func(gtx layout.Context, i int) layout.Dimensions {
			return rows[i](gtx)
		})
	if view.Overlay != nil {
		view.Overlay.OffsetScrollAnchor(&p.list, viewport)
	}
	return dims
}

func (p *tasksPage) holdingReconciliationRows(view ui.View) []layout.Widget {
	c, state, l := p.holdingRecon, &p.reconciliationList, view.Language
	if c == nil {
		return nil
	}
	if c.sessionButtons == nil {
		c.sessionButtons = make(map[string]*widget.Clickable)
	}
	if state.working == nil {
		state.working = make(map[string]*widget.Clickable)
	}

	rows := []layout.Widget{view.Message(l.Text(i18n.ReconciliationLocalOnly), view.Colors.SecondaryInk)}
	accountID := p.reconciliationAccount.String()
	if accountID != "" {
		if account, ok := c.directory.account(accountID); ok {
			rows = append(rows, view.Message(account.Name, view.Colors.SecondaryInk))
		}
	}
	var matching []domain.ReconciliationSession
	working := false
	for _, session := range c.directory.sessions {
		if accountID != "" && !slices.Contains(session.AccountIDs, accountID) {
			continue
		}
		if session.Status != "completed" {
			if session.ID == state.returned && state.entry.working {
				working = true
				c.restore = portfolioButton(state.working, session.ID)
			}
			rows = append(rows, p.reconciliationSessionCard(view, session, true))
		}
		if state.filter.matches(session) {
			matching = append(matching, session)
		}
	}
	_, selectedAccountActive := c.directory.account(accountID)
	if len(c.directory.accounts) != 0 && (accountID == "" || selectedAccountActive) {
		if state.start == nil {
			state.start = newHoldingReconDraft(&c.start)
			state.start.action, state.start.initialFocus = statement.Start, false
			state.start.selection = &reconciliationSelection{checks: make(map[domain.AccountID]*widget.Bool)}
			if accountID != "" {
				state.start.selection.freeze([]string{accountID})
			}
		}
		rows = append(rows, p.reconciliationSelectionCard(view, state.start))
	} else if len(c.directory.accounts) == 0 {
		rows = append(rows, view.Message(l.Text(i18n.ReconciliationNoActiveAccounts), view.Colors.SecondaryInk))
	}
	pages := max(1, (len(matching)+reconciliationSessionsPerPage-1)/reconciliationSessionsPerPage)
	state.page = min(state.page, pages-1)
	if state.returned != "" && !working {
		if at := slices.IndexFunc(matching, func(row domain.ReconciliationSession) bool { return row.ID == state.returned }); at >= 0 {
			page := at / reconciliationSessionsPerPage
			if state.entry.working || page != state.page {
				state.page = page
				p.list.Position = layout.Position{First: len(rows) + 1 + at%reconciliationSessionsPerPage}
			}
			c.restore = portfolioButton(c.sessionButtons, state.returned)
		} else {
			state.scrollHistory, state.focusFilter = true, true
		}
	}
	state.returned = ""
	state.entry = reconciliationListEntry{}
	if state.scrollHistory {
		p.list.Position = layout.Position{First: len(rows)}
		state.scrollHistory = false
	}
	rows = append(rows, p.reconciliationHistoryHeader(view))
	if len(matching) == 0 {
		empty := i18n.ReconciliationHistoryNoMatches
		if state.filter == reconciliationAll {
			empty = i18n.ReconciliationHistoryEmpty
		}
		return append(rows, view.Message(l.Text(empty), view.Colors.SecondaryInk))
	}
	start := state.page * reconciliationSessionsPerPage
	for _, session := range matching[start:min(start+reconciliationSessionsPerPage, len(matching))] {
		rows = append(rows, p.reconciliationSessionCard(view, session, false))
	}
	if pages > 1 {
		rows = append(rows, p.reconciliationSessionPager(view, pages))
	}
	return rows
}

func (p *tasksPage) reconciliationSessionCard(view ui.View, session domain.ReconciliationSession, working bool) layout.Widget {
	c, state, l := p.holdingRecon, &p.reconciliationList, view.Language
	buttons := c.sessionButtons
	if working {
		buttons = state.working
	}
	button := portfolioButton(buttons, session.ID)
	name := strings.Join(session.AccountNames, " · ")
	status := l.Text(statementStatus(session))
	if session.Status == "completed" && session.Partial {
		status = l.Text(i18n.StatementCompleted) + " · " + status
	}
	when := statementRecordedTime(view, session.StartedAt)
	openLabel := i18n.ReconciliationOpen
	if len(session.AccountIDs) == 1 {
		if a, ok := c.directory.account(session.AccountIDs[0]); ok && a.TrackingMode == domain.TrackingHoldings {
			openLabel = i18n.HoldingReconOpen
		}
	}
	label, context := fmt.Sprintf(l.Text(openLabel), name), status+" · "+when
	open := func(gtx layout.Context) {
		if button.Clicked(gtx) {
			state.entry = reconciliationListEntry{working: working, present: true, scroll: view.PageScrollOffset(), position: p.list.Position}
			view.RestorePageScroll(0)
			p.openHoldingReconciliation(session.ID, button)
			gtx.Execute(op.InvalidateCmd{})
		}
		c.restoreFocus(gtx, button)
	}
	if !working {
		return func(gtx layout.Context) layout.Dimensions {
			open(gtx)
			return view.ButtonOf(button, ui.ButtonSpec{
				Variant: ui.ButtonOutline, Name: label, Description: context, Fill: true,
				Content: func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(ui.Space12)}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return holdingReconColumn(gtx, []layout.Widget{
								view.Body(ui.TextLabel, name, view.Colors.Ink),
								func(gtx layout.Context) layout.Dimensions {
									indicators := []layout.Widget{
										view.Body(ui.TextCaption, when, view.Colors.SecondaryInk),
										func(gtx layout.Context) layout.Dimensions {
											return view.Badge(gtx, reconciliationSessionTone(session.Status), l.Text(reconciliationStatusLabel(session.Status)))
										},
									}
									if session.Partial {
										indicators = append(indicators, func(gtx layout.Context) layout.Dimensions {
											return view.Badge(gtx, ui.BadgeWarning, l.Text(i18n.StatementPartial))
										})
									}
									return (ui.Wrap{Gap: ui.Space8}).Layout(gtx, len(indicators), func(gtx layout.Context, i int) layout.Dimensions {
										return indicators[i](gtx)
									})
								},
							})
						}), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return ui.LayoutGlyph(gtx, lucide.ChevronRight, 16, view.Colors.SecondaryInk)
						}))
				},
			})(gtx)
		}
	}
	return func(gtx layout.Context) layout.Dimensions {
		open(gtx)
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return view.CardPadded(gtx, func(gtx layout.Context) layout.Dimensions {
			heading := func(gtx layout.Context) layout.Dimensions {
				return holdingReconColumn(gtx, []layout.Widget{
					view.Body(ui.TextLabel, name+" · "+status, view.Colors.Ink),
					holdingReconCounts(view, session),
				})
			}
			continued := view.ButtonOf(button, ui.ButtonSpec{
				Variant: ui.ButtonPrimary, Title: l.Text(i18n.ReconciliationContinue), Name: label, Description: context,
			})
			fields := []layout.Widget{func(gtx layout.Context) layout.Dimensions {
				if ui.WidthAtLeast(gtx, gtx.Constraints.Max.X, 520) {
					return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(ui.Space12)}.Layout(gtx,
						layout.Flexed(1, heading), layout.Rigid(continued))
				}
				return holdingReconColumn(gtx, []layout.Widget{heading, continued})
			}}
			for _, row := range p.statements {
				if row.session.ID == session.ID && p.openStatement != nil {
					fields = append(fields, p.taskStatementAction(view, row, name))
					break
				}
			}
			return holdingReconColumn(gtx, fields)
		})
	}
}

func reconciliationStatusLabel(status string) i18n.MessageID {
	switch status {
	case "completed":
		return i18n.StatementCompleted
	case "paused":
		return i18n.StatementPaused
	default:
		return i18n.ReconciliationFilterInProgress
	}
}

func reconciliationSessionTone(status string) ui.BadgeTone {
	switch status {
	case "completed":
		return ui.BadgeSuccess
	case "paused":
		return ui.BadgeWarning
	default:
		return ui.BadgeAccent
	}
}

func (p *tasksPage) reconciliationHistoryHeader(view ui.View) layout.Widget {
	state, l := &p.reconciliationList, view.Language
	view = view.WithScrollAnchors(&p.list)
	options := make([]ui.Choice, 0, len(reconciliationSessionFilters))
	for _, filter := range reconciliationSessionFilters {
		options = append(options, ui.Choice{ID: fmt.Sprint(filter.filter), Label: l.Text(filter.label)})
	}
	title := view.Body(ui.TextHeading, l.Text(i18n.ReconciliationHistoryTitle), view.Colors.Ink)
	return func(gtx layout.Context) layout.Dimensions {
		origin := state.rowOrigin
		picker := func(gtx layout.Context) layout.Dimensions {
			if state.focusFilter && gtx.Enabled() {
				gtx.Execute(key.FocusCmd{Tag: &state.statusFilter.Trigger})
				state.focusFilter = false
			}
			state.statusFilter.Layout(gtx, view, ui.PickerField{
				Label: i18n.ReconciliationHistoryTitle, HideLabel: true, Origin: origin, Disabled: !gtx.Enabled(),
			}, ui.SelectOptions{Items: options}, fmt.Sprint(state.filter), func(id string) {
				for _, option := range reconciliationSessionFilters {
					if fmt.Sprint(option.filter) == id && option.filter != state.filter {
						state.filter, state.page = option.filter, 0
						state.scrollHistory, state.focusFilter = true, true
						gtx.Execute(op.InvalidateCmd{})
						break
					}
				}
			})
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.ControlDefault))}
		}
		if ui.WidthAtLeast(gtx, gtx.Constraints.Max.X, 480) {
			width := gtx.Dp(208)
			origin.X += gtx.Constraints.Max.X - width
			return layout.Flex{Gap: gtx.Dp(ui.Space12)}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 4}.Layout(gtx, title)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = width, width
					return picker(gtx)
				}))
		}
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(ui.Space8)}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return fieldPosition(gtx, &origin, title) }),
			layout.Rigid(picker))
	}
}

func (p *tasksPage) reconciliationSessionPager(view ui.View, pages int) layout.Widget {
	state, l := &p.reconciliationList, view.Language
	return func(gtx layout.Context) layout.Dimensions {
		switch {
		case state.page > 0 && state.previous.Clicked(gtx):
			state.page--
			state.scrollHistory, state.focusFilter = true, true
			gtx.Execute(op.InvalidateCmd{})
		case state.page+1 < pages && state.next.Clicked(gtx):
			state.page++
			state.scrollHistory, state.focusFilter = true, true
			gtx.Execute(op.InvalidateCmd{})
		}
		return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(ui.Space8)}.Layout(gtx,
			layout.Rigid(taskPagerButton(view, &state.previous, i18n.ReconciliationHistoryPrevious, state.page > 0)),
			layout.Rigid(view.Body(ui.TextCaption, fmt.Sprintf(l.Text(i18n.ReconciliationHistoryPage), state.page+1, pages), view.Colors.SecondaryInk)),
			layout.Rigid(taskPagerButton(view, &state.next, i18n.ReconciliationHistoryNext, state.page+1 < pages)),
		)
	}
}

func (p *tasksPage) backToReconciliationList(view ui.View) {
	c, state := p.holdingRecon, &p.reconciliationList
	id, entry, trigger := c.id, state.entry, c.sessionEntry
	c.discard()
	if entry.present {
		p.list.Position = entry.position
		view.RestorePageScroll(entry.scroll)
		state.returned = id
		return
	}
	if trigger == &c.start {
		c.restore = trigger
		return
	}
	state.scrollHistory, state.focusFilter = true, true
}
