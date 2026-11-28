package desktop

import (
	"fmt"
	"slices"
	"time"

	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui/lucide"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/format"
	"github.com/waltwang/nestworth-go/internal/settings"
)

const upcomingWideRowMinWidth unit.Dp = 620

type taskLinks struct {
	product, receipt, reservations widget.Clickable
	showReservations               bool
}

func (p *tasksPage) rows(view ui.View) []layout.Widget {
	data := p.current
	rows := make([]layout.Widget, 0, 8)
	if p.err != nil {
		rows = append(rows, upcomingSection(upcomingNotice(view, view.Language.Text(i18n.TasksUpcomingStale), true)))
	}
	rows = append(rows, upcomingSection(p.upcomingSummary(view, data)), upcomingSection(p.upcomingFilterTabs(view)))
	rows = p.upcomingRows(view, rows, data.Items)
	rows = p.upcomingEligibleRows(view, rows, data)
	return append(rows, upcomingSection(p.upcomingDataMaintenance(view, data.Counts)),
		upcomingNotice(view, view.Language.Text(i18n.TasksUpcomingNormalOnly), false))
}

func (p *tasksPage) upcomingRefreshAction(view ui.View) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		// Apply a completed read before drawing the header or the refreshed list.
		p.update()
		if p.request != nil {
			gtx = gtx.Disabled()
		} else if p.upcomingRefresh.Clicked(gtx) {
			p.invalidateTaskBadges()
			p.read()
			gtx.Execute(op.InvalidateCmd{})
		}
		return view.ButtonOf(&p.upcomingRefresh, ui.ButtonSpec{
			Variant: ui.ButtonOutline, Size: ui.ButtonSmall, Title: view.Language.Text(i18n.TasksRefreshUpcoming),
		})(gtx)
	}
}

func upcomingSection(content layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return (layout.Inset{Bottom: ui.Space16}).Layout(gtx, content)
	}
}

func upcomingCardRow(view ui.View, first, last bool, content layout.Widget) layout.Widget {
	row := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return view.RowCard(gtx, first, last, content)
	}
	if last {
		return upcomingSection(row)
	}
	return row
}

func upcomingSectionHeading(view ui.View, title string) layout.Widget {
	return upcomingCardRow(view, true, false, func(gtx layout.Context) layout.Dimensions {
		return (layout.Background{}).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Min
			paint.FillShape(gtx.Ops, view.Colors.HoverSurface, clip.Rect{Max: size}.Op())
			return layout.Dimensions{Size: size}
		}, func(gtx layout.Context) layout.Dimensions {
			inset := layout.Inset{Top: ui.Space12, Bottom: ui.Space12, Left: ui.Space20, Right: ui.Space20}
			return inset.Layout(gtx, view.Body(ui.TextHeading, title, view.Colors.Ink))
		})
	})
}

func (p *tasksPage) upcomingEligibleRows(view ui.View, rows []layout.Widget, data *domain.UpcomingActions) []layout.Widget {
	var eligible []domain.UpcomingAction
	if p.showEligible {
		for _, row := range data.Items {
			if row.Group == "eligible" {
				eligible = append(eligible, row)
			}
		}
	}
	label := fmt.Sprintf(view.Language.Text(i18n.TasksUpcomingEligibleSection), data.Counts.Eligible)
	rows = append(rows, upcomingCardRow(view, true, len(eligible) == 0, func(gtx layout.Context) layout.Dimensions {
		if p.eligible.Clicked(gtx) {
			p.showEligible = !p.showEligible
			gtx.Execute(op.InvalidateCmd{})
		}
		icon := lucide.ChevronRight
		if p.showEligible {
			icon = lucide.ChevronDown
		}
		return view.ButtonOf(&p.eligible, ui.ButtonSpec{Variant: ui.ButtonGhost, Name: label, Fill: true, Toggle: true,
			Selected: p.showEligible, Content: func(gtx layout.Context) layout.Dimensions {
				alignment := layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(ui.Space8)}
				return alignment.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.LayoutGlyph(gtx, icon, 16, view.Colors.SecondaryInk)
					}),
					layout.Flexed(1, view.Body(ui.TextLabel, label, view.Colors.Ink)),
				)
			}})(gtx)
	}))
	for i, row := range eligible {
		rows = append(rows, p.card(view, row, false, i == len(eligible)-1))
	}
	return rows
}

func (p *tasksPage) upcomingDataMaintenance(view ui.View, counts domain.UpcomingCounts) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := view.Language
		label := i18n.TasksDataChecks
		if counts.DataChecks == 1 {
			label = i18n.TasksUpcomingOneDataCheck
		}
		details := view.Body(ui.TextCaption, fmt.Sprintf(l.Text(label), counts.DataChecks), view.Colors.SecondaryInk)
		if p.upcomingLinks.openHealth == nil {
			return details(gtx)
		}
		if p.upcomingHealth.Clicked(gtx) {
			p.upcomingLinks.openHealth(healthFindingFocus{}, &p.upcomingHealth)
			gtx.Execute(op.InvalidateCmd{})
		}
		action := view.ButtonOf(&p.upcomingHealth, ui.ButtonSpec{
			Variant: ui.ButtonLink, Size: ui.ButtonSmall, Title: l.Text(i18n.TasksOpenDataMaintenance),
		})
		return (ui.Wrap{Gap: ui.Space8, Middle: true}).Layout(gtx, 2, func(gtx layout.Context, i int) layout.Dimensions {
			return [...]layout.Widget{details, action}[i](gtx)
		})
	}
}

func upcomingEmpty(view ui.View) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return view.Surface(gtx, ui.SurfaceSpec{Fill: ui.Mix(view.Colors.PageBackground, view.Colors.Surface, 0.4)}, func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return (layout.Inset{Top: ui.Space24, Bottom: ui.Space24, Left: ui.Space24, Right: ui.Space24}).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return (layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle, Gap: gtx.Dp(ui.Space8)}).Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return view.IconTile(gtx, lucide.CircleCheck, 40, ui.Mix(view.Colors.Surface, view.Colors.Success, 0.12), view.Colors.Success)
						}),
						layout.Rigid(view.Body(ui.TextLabel, view.Language.Text(i18n.TasksEmpty), view.Colors.Ink)),
					)
				})
			})
		})
	}
}

func (p *tasksPage) upcomingSummary(view ui.View, data *domain.UpcomingActions) layout.Widget {
	l, counts := view.Language, data.Counts
	countText := fmt.Sprintf(l.Text(i18n.TasksUpcomingSummary), counts.Attention, counts.Scheduled, counts.ReceiptDue, counts.ReservationIssues)
	window := fmt.Sprintf(l.Text(i18n.TasksUpcomingWindow), historyDay(view, data.LocalDate), data.Timezone)
	readLabel := l.Text(i18n.TasksUpcomingReadUnavailable)
	if zone, err := time.LoadLocation(data.Timezone); data.Timezone != "" && err == nil && !data.AsOf.IsZero() {
		prefs := settings.Settings{DateFormat: view.DateFormat, TimeFormat: view.TimeFormat}
		readAt := format.LocalDateTime(data.AsOf.In(zone), prefs, settings.Language(l))
		readLabel = fmt.Sprintf(l.Text(i18n.TasksUpcomingReadAt), readAt, data.Timezone)
	}
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return view.CardPadded(gtx, func(gtx layout.Context) layout.Dimensions {
			rows := []ui.ColumnChild{
				ui.Rigid(view.Body(ui.TextHeading, countText, view.Colors.Ink)),
				ui.Rigid(view.Body(ui.TextCaption, window, view.Colors.SecondaryInk)),
				ui.Rigid(view.Body(ui.TextCaption, readLabel, view.Colors.SecondaryInk)),
			}
			if data.Completeness == domain.StatusPartial {
				rows = append(rows, ui.Rigid(upcomingNotice(view, l.Text(i18n.TasksUpcomingPartial), true)))
			}
			return (ui.Column{Gap: ui.Space4}).Layout(gtx, rows...)
		})
	}
}

func upcomingNotice(view ui.View, message string, warning bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		icon, ink := lucide.Info, view.Colors.SecondaryInk
		fill, border := ui.Mix(view.Colors.Surface, view.Colors.HoverSurface, 0.6), view.Colors.Divider
		if warning {
			icon, ink = lucide.TriangleAlert, view.Colors.WarningInk
			fill = ui.Mix(view.Colors.Surface, view.Colors.Warning, 0.12)
			border = ui.Mix(view.Colors.Divider, view.Colors.Warning, 0.4)
		}
		return view.Surface(gtx, ui.SurfaceSpec{Fill: fill, Border: border, Radius: ui.RadiusMD}, func(gtx layout.Context) layout.Dimensions {
			inset := layout.Inset{Top: ui.Space8, Bottom: ui.Space8, Left: ui.Space12, Right: ui.Space12}
			return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return (layout.Flex{Gap: gtx.Dp(ui.Space8)}).Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return ui.LayoutGlyph(gtx, icon, 16, ink) }),
					layout.Flexed(1, view.Body(ui.TextCaption, message, ink)),
				)
			})
		})
	}
}

func (p *tasksPage) card(view ui.View, row domain.UpcomingAction, first, last bool) layout.Widget {
	buttons := p.links[row.ID]
	if buttons == nil {
		buttons = new(taskLinks)
		p.links[row.ID] = buttons
	}
	details := upcomingTaskDetails(view, row)
	if len(row.ReservationLabels) > 0 {
		details = append(details, ui.Rigid(upcomingReservationLabels(view, buttons, row.ReservationLabels)))
	}

	var links []layout.Widget
	if upcomingActionSupported(row) {
		links = p.upcomingLinks.layoutLinks(view, row)
		id := taskProductID(row)
		switch {
		case id != "" && taskReceiptDue(row) && p.verify != nil:
			title := view.Language.Text(i18n.TasksUpcomingVerifyReceipt)
			links = append(links, upcomingTaskLink(view, &buttons.receipt, title, title+" · "+row.DisplayName, id, row.DisplayName, p.verify))
		case id != "" && p.openProduct != nil:
			title := view.Language.Text(i18n.TasksUpcomingOpenTerms)
			links = append(links, upcomingTaskLink(view, &buttons.product, title, title+" · "+row.DisplayName, id, row.DisplayName, p.openProduct))
		}
	}
	facts := upcomingTaskAmounts(view, row, links)

	return upcomingCardRow(view, first, last, func(gtx layout.Context) layout.Dimensions {
		inset := layout.Inset{Top: ui.Space16, Bottom: ui.Space16, Left: ui.Space20, Right: ui.Space20}
		return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			detailPane := func(gtx layout.Context) layout.Dimensions {
				return (ui.Column{Gap: ui.Space4}).Layout(gtx, details...)
			}
			amountPane := func(gtx layout.Context) layout.Dimensions {
				return (ui.Column{Gap: ui.Space8}).Layout(gtx, facts...)
			}
			if !ui.WidthAtLeast(gtx, gtx.Constraints.Max.X, upcomingWideRowMinWidth) {
				return (ui.Column{Gap: ui.Space12}).Layout(gtx, ui.Rigid(detailPane), ui.Rigid(amountPane))
			}
			return (layout.Flex{Gap: gtx.Dp(ui.Space16)}).Layout(gtx, layout.Flexed(3, detailPane),
				layout.Flexed(2, func(gtx layout.Context) layout.Dimensions { return layout.E.Layout(gtx, amountPane) }))
		})
	})
}

func upcomingTaskDetails(view ui.View, row domain.UpcomingAction) []ui.ColumnChild {
	l := view.Language
	details := []ui.ColumnChild{ui.Rigid(view.Body(ui.TextHeading, row.DisplayName, view.Colors.Ink))}
	if row.AccountName != nil && *row.AccountName != "" && *row.AccountName != row.DisplayName {
		details = append(details, ui.Rigid(view.Body(ui.TextCaption, *row.AccountName, view.Colors.SecondaryInk)))
	}
	title, tone := upcomingTaskStatus(view, row)
	details = append(details, ui.Rigid(func(gtx layout.Context) layout.Dimensions {
		return view.Badge(gtx, tone, title)
	}))
	caption := func(message string) ui.ColumnChild {
		return ui.Rigid(view.Body(ui.TextCaption, message, view.Colors.SecondaryInk))
	}
	if row.MaturityOn != nil {
		details = append(details, ui.Rigid(productMaturity(view, row.MaturityOn)))
	}
	if row.EligibilityOn != nil {
		details = append(details, caption(fmt.Sprintf(l.Text(i18n.TasksEligibilityOn), historyDay(view, *row.EligibilityOn))))
	}
	if row.SortOn != nil {
		date := historyDay(view, *row.SortOn)
		if row.DaysFromToday != nil && *row.DaysFromToday > 0 {
			date = fmt.Sprintf(l.Text(i18n.TasksUpcomingSortInDays), date, *row.DaysFromToday)
		}
		details = append(details, caption(date))
	}
	if row.EstimatedReceiptOn != nil {
		basis := i18n.TasksUpcomingTimingUnknown
		switch row.ReceiptBasis {
		case "fixed_schedule":
			basis = i18n.TasksUpcomingFixedSchedule
		case "request_on_eligible_date":
			basis = i18n.TasksUpcomingEligibleRequest
		case "request_today":
			basis = i18n.TasksUpcomingRequestToday
		}
		details = append(details, caption(fmt.Sprintf(l.Text(i18n.TasksUpcomingReceiptDate), historyDay(view, *row.EstimatedReceiptOn), l.Text(basis))))
	}
	if row.Phase == "receipt_due" {
		details = append(details, caption(l.Text(i18n.TasksUpcomingReceiptUnconfirmed)))
	}
	if row.ReferenceOn != nil {
		details = append(details, caption(fmt.Sprintf(l.Text(i18n.TasksUpcomingReference), historyDay(view, *row.ReferenceOn))))
	}
	if slices.Contains(row.Assumptions, string(domain.AssumptionWeekdaysNoHolidays)) {
		details = append(details, caption(l.Text(i18n.TasksWeekdays)))
	}
	var reported []i18n.MessageID
	for _, reason := range row.ReasonCodes {
		label := taskReason(reason)
		if !slices.Contains(reported, label) {
			reported = append(reported, label)
			details = append(details, ui.Rigid(upcomingNotice(view, l.Text(label), true)))
		}
	}
	return details
}

func upcomingTaskAmounts(view ui.View, row domain.UpcomingAction, links []layout.Widget) []ui.ColumnChild {
	value := view.Language.Text(i18n.TasksUpcomingUnknownAmount)
	if row.Amount != nil {
		value = fundsAmountText(view, row.Amount)
	}
	label := i18n.TasksUpcomingUnknownRole
	switch row.AmountRole {
	case "reserve_shortfall":
		label = i18n.TasksUpcomingShortfallAmount
	case "reservation_requested":
		label = i18n.TasksUpcomingReserveAmount
	case "estimated_net_proceeds":
		label = i18n.ProductForecastNet
		if row.Amount != nil && row.AmountStatus == "partial" {
			label = i18n.TasksPartialEstimate
		}
	}
	rows := []ui.ColumnChild{ui.Rigid(view.Body(ui.TextLabel, fmt.Sprintf(view.Language.Text(label), value), view.Colors.Ink))}
	if row.RequestedReserve != nil {
		requested := fmt.Sprintf(view.Language.Text(i18n.TasksUpcomingReserveTotal), fundsAmountText(view, row.RequestedReserve))
		rows = append(rows, ui.Rigid(view.Body(ui.TextCaption, requested, view.Colors.SecondaryInk)))
	}
	if len(links) > 0 {
		rows = append(rows, ui.Rigid(func(gtx layout.Context) layout.Dimensions {
			return (ui.Wrap{Gap: ui.Space8}).Layout(gtx, len(links), func(gtx layout.Context, i int) layout.Dimensions {
				return links[i](gtx)
			})
		}))
	}
	return rows
}

func upcomingReservationLabels(view ui.View, buttons *taskLinks, labels []string) layout.Widget {
	title := fmt.Sprintf(view.Language.Text(i18n.TasksUpcomingReserveLabels), len(labels))
	return func(gtx layout.Context) layout.Dimensions {
		if buttons.reservations.Clicked(gtx) {
			buttons.showReservations = !buttons.showReservations
			gtx.Execute(op.InvalidateCmd{})
		}
		rows := []ui.ColumnChild{ui.Rigid(analysisDisclosure(view, &buttons.reservations, title, buttons.showReservations))}
		if buttons.showReservations {
			for _, label := range labels {
				rows = append(rows, ui.Rigid(view.Body(ui.TextCaption, label, view.Colors.SecondaryInk)))
			}
		}
		return (ui.Column{Gap: ui.Space4}).Layout(gtx, rows...)
	}
}

func upcomingTaskLink(view ui.View, button *widget.Clickable, title, name string, id domain.ProductContractID,
	productName string, open func(domain.ProductContractID, string, event.Tag)) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if button.Clicked(gtx) {
			open(id, productName, button)
			gtx.Execute(op.InvalidateCmd{})
		}
		return view.ButtonOf(button, ui.ButtonSpec{Variant: ui.ButtonOutline, Size: ui.ButtonSmall, Title: title, Name: name})(gtx)
	}
}

func upcomingActionSupported(row domain.UpcomingAction) bool {
	switch row.Kind {
	case "product_schedule", "source_access", "reservation_shortfall", "reservation_unresolved":
	default:
		return false
	}
	switch row.Phase {
	case "receipt_due", "blocked", "today", "upcoming", "awaiting_receipt", "scheduled_receipt", "eligible", "current_issue":
		return row.Group == "attention" || row.Group == "scheduled" || row.Group == "eligible"
	default:
		return false
	}
}

func upcomingTaskStatus(view ui.View, row domain.UpcomingAction) (string, ui.BadgeTone) {
	l := view.Language
	if !upcomingActionSupported(row) {
		return l.Text(i18n.TasksUpcomingUnsupported), ui.BadgeNeutral
	}
	if row.DaysFromToday != nil && *row.DaysFromToday < 0 {
		switch row.Phase {
		case "receipt_due":
			days := -*row.DaysFromToday
			label := i18n.TasksUpcomingOverdue
			if days == 1 {
				label = i18n.TasksUpcomingOverdueOne
			}
			return fmt.Sprintf(l.Text(label), days), ui.BadgeDestructive
		case "blocked":
			return l.Text(i18n.TasksUpcomingBlockedOverdue), ui.BadgeDestructive
		}
	}
	phase := taskPhase(row)
	message := ""
	switch row.Phase {
	case "today", "upcoming":
		if row.AnchorOn != nil {
			label := i18n.TasksUpcomingEligibleOn
			if row.AnchorKind == "maturity" {
				label = i18n.TasksUpcomingMaturesOn
			}
			message = fmt.Sprintf(l.Text(label), historyDay(view, *row.AnchorOn))
		}
	case "awaiting_receipt", "scheduled_receipt":
		if row.EstimatedReceiptOn != nil {
			label := i18n.TasksUpcomingAwaitingOn
			if row.Phase == "scheduled_receipt" {
				label = i18n.TasksUpcomingScheduledOn
			}
			message = fmt.Sprintf(l.Text(label), historyDay(view, *row.EstimatedReceiptOn))
		}
	case "receipt_due":
		phase = i18n.TasksUpcomingDueToday
	}
	switch row.Kind {
	case "reservation_shortfall":
		phase = i18n.TasksUpcomingReserveShortfall
	case "reservation_unresolved":
		phase = i18n.TasksUpcomingReserveUnresolved
	}
	if message == "" {
		message = l.Text(phase)
	}
	switch row.Group {
	case "attention":
		return message, ui.BadgeWarning
	case "eligible":
		return message, ui.BadgeSuccess
	default:
		return message, ui.BadgeAccent
	}
}

func taskProductID(row domain.UpcomingAction) domain.ProductContractID {
	target := row.PrimaryTarget
	if target.Kind != "product" || target.ProductID == nil || row.ProductID == nil || *target.ProductID != *row.ProductID {
		return ""
	}
	id, err := domain.ParseProductContractID(target.ProductID.String())
	if err != nil {
		return ""
	}
	return id
}

func taskPhase(row domain.UpcomingAction) i18n.MessageID {
	switch row.Kind {
	case "reservation_shortfall":
		return i18n.OverviewUpcomingShortfall
	case "reservation_unresolved":
		return i18n.OverviewUpcomingUnresolved
	}
	switch row.Phase {
	case "receipt_due":
		if row.DaysFromToday != nil && *row.DaysFromToday < 0 {
			return i18n.TasksOverdue
		}
		return i18n.FundsDue
	case "blocked":
		return i18n.TasksBlocked
	case "today":
		if row.AnchorKind == "eligibility" {
			return i18n.TasksAccessToday
		}
		return i18n.TasksMaturesToday
	case "upcoming":
		if row.AnchorKind == "eligibility" {
			return i18n.TasksAccessUpcoming
		}
		return i18n.TasksUpcoming
	case "eligible":
		return i18n.TasksAccessEligible
	case "awaiting_receipt", "scheduled_receipt":
		return i18n.TasksAwaiting
	default:
		return i18n.OverviewNoValue
	}
}

func taskReason(reason string) i18n.MessageID {
	switch reason {
	case "missing_policy":
		return i18n.TasksUpcomingMissingPolicy
	case "unknown_access":
		return i18n.FundsMissingRules
	case "unknown_receipt_timing":
		return i18n.TasksUpcomingUnknownTiming
	case "due_route_suppressed":
		return i18n.TasksUpcomingDueSuppressed
	case "unknown_amount":
		return i18n.FundsMissingAmount
	case "unknown_fee":
		return i18n.FundsMissingFee
	case "missing_fx":
		return i18n.TasksUpcomingMissingFX
	case "currency_mismatch":
		return i18n.FundsReservationCurrency
	case "source_missing", "source_archived", "source_zero_quantity", "source_liability":
		return i18n.FundsUnresolvedReason
	default:
		return i18n.FundsUnknownRoute
	}
}
