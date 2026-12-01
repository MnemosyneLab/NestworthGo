package desktop

import (
	"context"
	"fmt"
	"slices"
	"time"

	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui/lucide"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/format"
	"github.com/waltwang/nestworth-go/internal/settings"
)

type overviewUpcoming struct {
	reader      upcomingActionsReader
	checks      taskChecksReader
	request     <-chan historyResult[domain.UpcomingActions]
	cancel      context.CancelFunc
	current     *domain.UpcomingActions
	err         error
	dirty       bool
	retry, all  widget.Clickable
	products    map[string]*widget.Clickable
	links       upcomingActionLinks
	openTasks   func(tasksTab, event.Tag)
	openProduct func(domain.ProductContractID, string, bool, event.Tag)
	summary     overviewTaskCounts
}

type overviewTaskCounts struct {
	request             <-chan historyResult[taskReviewReconciliationCounts]
	cancel              context.CancelFunc
	review, sessions    *int
	reviewErr, reconErr error
	dirty               bool
	links               [3]widget.Clickable
	retry               widget.Clickable
}

func (u *overviewUpcoming) retire() {
	if u.cancel != nil {
		u.cancel()
	}
	u.cancel, u.request = nil, nil
}

func (u *overviewUpcoming) invalidate() {
	u.retire()
	u.dirty = true
	u.summary.invalidate()
}

func (s *overviewTaskCounts) retire() {
	if s.cancel != nil {
		s.cancel()
	}
	s.cancel, s.request = nil, nil
}

func (s *overviewTaskCounts) invalidate() {
	s.retire()
	s.dirty = true
}

func (s *overviewTaskCounts) reviewChanged() {
	s.review, s.reviewErr = nil, nil
	s.invalidate()
}

func (p *overviewPage) updateUpcoming() {
	u := &p.upcoming
	if p.current == nil || p.current.value.AccountCount == 0 || u.reader == nil {
		return
	}
	select {
	case result := <-u.request:
		u.retire()
		u.err = result.err
		if result.err == nil {
			u.current = &result.value
			u.links.retained(result.value.Items)
		}
	default:
	}
	if u.request == nil && (u.dirty || u.current == nil && u.err == nil) && p.ctx.Err() == nil {
		ctx, cancel := context.WithCancel(p.ctx)
		u.cancel, u.dirty, u.err = cancel, false, nil
		u.request = runHistoryRead(&p.workers, p.invalidate, func() (domain.UpcomingActions, error) {
			return u.reader.UpcomingActions(ctx)
		})
	}
	if u.checks != nil && u.openTasks != nil {
		p.updateTaskSummary()
	}
}

func (p *overviewPage) updateTaskSummary() {
	u := &p.upcoming
	s := &u.summary
	select {
	case result := <-s.request:
		s.retire()
		data := result.value
		s.reviewErr, s.reconErr = data.reviewErr, data.reconErr
		if data.reviewErr == nil {
			s.review = &data.review
		}
		if data.reconErr == nil {
			s.sessions = &data.sessions
		}
	default:
	}
	if s.request != nil || p.ctx.Err() != nil || !s.dirty && (s.review != nil || s.reviewErr != nil) {
		return
	}
	ctx, cancel := context.WithCancel(p.ctx)
	s.cancel, s.dirty = cancel, false
	s.request = runHistoryRead(&p.workers, p.invalidate, func() (taskReviewReconciliationCounts, error) {
		return readReviewAndReconciliationCounts(ctx, u.checks), nil
	})
}

func (p *overviewPage) overviewTaskSummary(view ui.View) layout.Widget {
	u, l := &p.upcoming, view.Language
	s := &u.summary
	attention := (*int)(nil)
	if u.current != nil {
		attention = &u.current.Counts.Attention
	}
	counts := [3]*int{attention, s.review, s.sessions}
	fields := []ui.ColumnChild{ui.Rigid(view.Hairline), ui.Rigid(view.Body(ui.TextCaptionStrong, l.Text(i18n.NavTasks), view.Colors.Ink))}
	fields = append(fields, ui.Rigid(func(gtx layout.Context) layout.Dimensions {
		rows := make([]ui.ColumnChild, 0, len(counts))
		for i := range counts {
			i := i
			rows = append(rows, ui.Rigid(func(gtx layout.Context) layout.Dimensions {
				button := &s.links[i]
				if button.Clicked(gtx) {
					u.openTasks(tasksTab(i), button)
					gtx.Execute(op.InvalidateCmd{})
				}
				label := l.Text(taskTabLabels[i])
				if count := counts[i]; count != nil {
					label = fmt.Sprintf(l.Text(taskSummaryLabels[i]), *count)
				}
				return view.ButtonOf(button, ui.ButtonSpec{Variant: ui.ButtonLink, Size: ui.ButtonCompact, Title: label})(gtx)
			}))
		}
		return (ui.Column{Gap: ui.Space4}).Layout(gtx, rows...)
	}))
	if s.reviewErr != nil || s.reconErr != nil {
		fields = append(fields, ui.Rigid(func(gtx layout.Context) layout.Dimensions {
			if s.retry.Clicked(gtx) {
				s.invalidate()
				gtx.Execute(op.InvalidateCmd{})
			}
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(ui.Space8)}.Layout(gtx,
				layout.Flexed(1, view.Message(l.Text(i18n.OverviewTaskReadFailed), view.Colors.ErrorInk)),
				layout.Rigid(returnMonthButton(view, &s.retry, i18n.HistoryRetry, nil, s.request == nil)))
		}))
	}
	return func(gtx layout.Context) layout.Dimensions { return (ui.Column{Gap: ui.Space4}).Layout(gtx, fields...) }
}

func (p *overviewPage) overviewUpcomingCard(gtx layout.Context, view ui.View) layout.Dimensions {
	u, l := &p.upcoming, view.Language
	var fields []layout.Widget
	switch {
	case u.err != nil:
		if u.retry.Clicked(gtx) {
			u.invalidate()
			gtx.Execute(op.InvalidateCmd{})
		}
		message := i18n.OverviewUpcomingReadFailed
		if u.current != nil {
			message = i18n.OverviewUpcomingReadStale
		}
		fields = append(fields, view.Message(l.Text(message), view.Colors.ErrorInk),
			returnMonthButton(view, &u.retry, i18n.HistoryRetry, nil, true))
	case u.request != nil:
		fields = append(fields, view.Message(l.Text(i18n.FundsLoading), view.Colors.SecondaryInk))
	}
	if data := u.current; data != nil {
		window := fmt.Sprintf(l.Text(i18n.OverviewUpcomingWindow), historyDay(view, data.WindowStartOn), historyDay(view, data.WindowEndOn))
		fields = append(fields, view.Body(ui.TextCaption, window, view.Colors.SecondaryInk))
		if zone, err := time.LoadLocation(data.Timezone); err == nil && !data.AsOf.IsZero() {
			stamp := format.LocalDateTimeSeconds(data.AsOf.In(zone), settings.Settings{DateFormat: view.DateFormat, TimeFormat: view.TimeFormat}, settings.Language(l))
			fields = append(fields, view.Body(ui.TextCaption, fmt.Sprintf(l.Text(i18n.TasksReadAt), stamp), view.Colors.SecondaryInk))
		}
		if data.Counts.Total > 0 {
			counts := fmt.Sprintf(l.Text(i18n.OverviewUpcomingCounts), data.Counts.Attention, data.Counts.Scheduled)
			fields = append(fields, view.Body(ui.TextLabel, counts, view.Colors.Ink))
		} else {
			fields = append(fields, func(gtx layout.Context) layout.Dimensions {
				if data.Completeness != domain.StatusComplete || u.err != nil {
					return view.Message(l.Text(i18n.OverviewUpcomingEmpty), view.Colors.SecondaryInk)(gtx)
				}
				return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(ui.Space6)}.Layout(gtx,
					layout.Rigid(func(g layout.Context) layout.Dimensions {
						return ui.LayoutGlyph(g, lucide.CircleCheck, 16, view.Colors.Success)
					}),
					layout.Flexed(1, view.Body(ui.TextCaption, l.Text(i18n.OverviewUpcomingEmpty), view.Colors.SecondaryInk)))
			})
		}
		seen := 0
		for _, row := range data.Items {
			if row.Group != "attention" && row.Group != "scheduled" {
				continue
			}
			fields = append(fields, view.Hairline, p.overviewUpcomingItem(view, row))
			seen++
			if seen == 3 {
				break
			}
		}
		if data.Counts.DataChecks > 0 || data.Counts.Eligible > 0 || data.Counts.ScopeNotes > 0 {
			details := fmt.Sprintf(l.Text(i18n.OverviewUpcomingOther), data.Counts.Eligible, data.Counts.DataChecks, data.Counts.ScopeNotes)
			fields = append(fields, view.Body(ui.TextCaption, details, view.Colors.SecondaryInk))
		}
		if data.Completeness == domain.StatusPartial {
			fields = append(fields, view.Message(l.Text(i18n.OverviewIncomplete), view.Colors.SecondaryInk))
		}
		if u.openTasks != nil && (data.Counts.Total > 0 || data.Counts.DataChecks > 0 || data.Counts.Eligible > 0 || data.Counts.ScopeNotes > 0) {
			if u.all.Clicked(gtx) {
				u.openTasks(tasksUpcoming, &u.all)
				gtx.Execute(op.InvalidateCmd{})
			}
			fields = append(fields, view.ButtonOf(&u.all, ui.ButtonSpec{
				Variant: ui.ButtonLink, Size: ui.ButtonSmall, Title: l.Text(i18n.OverviewUpcomingAll),
			}))
		}
	}
	return fundsCard(view, l.Text(i18n.OverviewUpcomingTitle), fields...)(gtx)
}

func (p *overviewPage) overviewUpcomingItem(view ui.View, row domain.UpcomingAction) layout.Widget {
	u, l := &p.upcoming, view.Language
	fields := []ui.ColumnChild{ui.Rigid(view.Body(ui.TextLabel, row.DisplayName, view.Colors.Ink))}
	state := taskPhase(row)
	if state != i18n.OverviewNoValue {
		fields = append(fields, ui.Rigid(view.Body(ui.TextCaption, l.Text(state), view.Colors.SecondaryInk)))
	}
	if row.MaturityOn != nil {
		fields = append(fields, ui.Rigid(productMaturity(view, row.MaturityOn)))
	} else if row.EligibilityOn != nil {
		label := fmt.Sprintf(l.Text(i18n.TasksEligibilityOn), historyDay(view, *row.EligibilityOn))
		fields = append(fields, ui.Rigid(view.Body(ui.TextCaption, label, view.Colors.SecondaryInk)))
	}
	if row.EstimatedReceiptOn != nil {
		label := fmt.Sprintf(l.Text(i18n.ProductReceiptDate), historyDay(view, *row.EstimatedReceiptOn))
		fields = append(fields, ui.Rigid(view.Body(ui.TextCaption, label, view.Colors.SecondaryInk)))
	}
	if row.RequestedReserve != nil {
		fields = append(fields, ui.Rigid(fundsAmount(view, i18n.FundsRequested, row.RequestedReserve)))
	}
	if row.Amount != nil {
		fields = append(fields, ui.Rigid(fundsAmount(view, upcomingAmountLabel(row.AmountRole), row.Amount)))
	}
	if id := taskProductID(row); id != "" && u.openProduct != nil {
		if u.products == nil {
			u.products = make(map[string]*widget.Clickable)
		}
		button := portfolioButton(u.products, row.ID)
		fields = append(fields, ui.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !taskReceiptDue(row) {
				return productLink(view, id, row.DisplayName, button, func(id domain.ProductContractID, name string, from event.Tag) {
					u.openProduct(id, name, false, from)
				})(gtx)
			}
			if button.Clicked(gtx) {
				u.openProduct(id, row.DisplayName, true, button)
				gtx.Execute(op.InvalidateCmd{})
			}
			label := fmt.Sprintf(l.Text(i18n.TasksVerify), row.DisplayName)
			return layout.W.Layout(gtx, view.Button(button, label))
		}))
	}
	for _, link := range u.links.layoutLinks(view, row) {
		fields = append(fields, ui.Rigid(link))
	}
	return func(gtx layout.Context) layout.Dimensions { return (ui.Column{Gap: ui.Space4}).Layout(gtx, fields...) }
}

func (p *overviewPage) overviewRecentActivity(gtx layout.Context, view ui.View, result domain.OverviewResult) layout.Dimensions {
	l := view.Language
	header := func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{layout.Flexed(1, view.Body(ui.TextHeading, l.Text(i18n.OverviewRecentTitle), view.Colors.Ink))}
		if p.openLedger != nil {
			if p.recent.Clicked(gtx) {
				p.openLedger(&p.recent)
				gtx.Execute(op.InvalidateCmd{})
			}
			children = append(children, layout.Rigid(view.ButtonOf(&p.recent, ui.ButtonSpec{
				Variant: ui.ButtonGhost, Size: ui.ButtonSmall, Title: l.Text(i18n.OverviewRecentAll),
			})))
		}
		return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(ui.Space12)}.Layout(gtx, children...)
	}
	rows := []ui.ColumnChild{ui.Rigid(header)}
	if len(result.RecentActivities) == 0 {
		rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.OverviewRecentEmpty), view.Colors.SecondaryInk)))
	}
	names := historyRowNames{
		accounts: make(map[domain.AccountID]domain.Account), instruments: make(map[domain.InstrumentID]string),
	}
	for _, row := range result.AccountLabels {
		if row.Name != row.ID {
			names.accounts[domain.AccountID(row.ID)] = domain.Account{Name: row.Name, BalanceSheetRole: row.BalanceSheetRole}
		}
	}
	for _, row := range result.InstrumentLabels {
		names.instruments[domain.InstrumentID(row.ID)] = domain.InstrumentDisplayLabel(row.Name, row.Symbol, row.ShortName)
	}
	if slices.ContainsFunc(result.RecentActivities, func(activity domain.Activity) bool {
		return activity.Kind == domain.ActivityPositionTransfer
	}) {
		names.holdingAccounts = make(map[domain.HoldingID]domain.AccountID, len(result.HoldingLabels))
		for _, row := range result.HoldingLabels {
			names.holdingAccounts[domain.HoldingID(row.ID)] = domain.AccountID(row.AccountID)
		}
	}
	for start := 0; start < len(result.RecentActivities); {
		day := result.RecentActivities[start].EffectiveLocalDate
		group := []ui.ColumnChild{ui.Rigid(view.Body(ui.TextCaptionStrong, historyDay(view, day), view.Colors.SecondaryInk))}
		for start < len(result.RecentActivities) && result.RecentActivities[start].EffectiveLocalDate == day {
			activity := result.RecentActivities[start]
			group = append(group, ui.Rigid(func(gtx layout.Context) layout.Dimensions {
				icon, tone := overviewActivityStyle(activity.Kind)
				return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(ui.Space12)}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return view.IconTile(gtx, icon, 32, view.Colors.CategorySoft(tone), view.Colors.Category[tone])
					}),
					layout.Flexed(1, view.Body(ui.TextBody, overviewActivitySentence(view, activity, names), view.Colors.Ink)),
				)
			}))
			start++
		}
		rows = append(rows, ui.Rigid(func(gtx layout.Context) layout.Dimensions {
			return (ui.Column{Gap: ui.Space12}).Layout(gtx, group...)
		}))
	}
	return view.CardPadded(gtx, func(gtx layout.Context) layout.Dimensions {
		return (ui.Column{Gap: 20}).Layout(gtx, rows...)
	})
}

func overviewActivityStyle(kind domain.ActivityKind) (ui.Glyph, int) {
	switch kind {
	case domain.ActivityCashIn:
		return lucide.ArrowDownRight, 1
	case domain.ActivityCashOut:
		return lucide.ArrowUpRight, 2
	case domain.ActivityCashDividend:
		return lucide.Coins, 3
	case domain.ActivityValueUpdate, domain.ActivityCostAdjustment:
		return lucide.Pencil, 4
	case domain.ActivityCashTransfer, domain.ActivityPositionTransfer:
		return lucide.GitCompareArrows, 0
	case domain.ActivityFXConversion:
		return lucide.RefreshCw, 7
	case domain.ActivityBuy:
		return lucide.TrendingUp, 0
	case domain.ActivitySell:
		return lucide.TrendingDown, 5
	case domain.ActivityDebtDraw, domain.ActivityDebtPayment:
		return lucide.ReceiptText, 6
	default:
		return lucide.History, 7
	}
}

func overviewActivitySentence(view ui.View, activity domain.Activity, names historyRowNames) string {
	l := view.Language
	fallback := func() string { return historyRowSummary(view, activity, names) }
	if activity.ReversesActivityID != nil || activity.ProductContext != nil {
		return fallback()
	}
	role := func(want domain.EffectRole) domain.ActivityEffect {
		for _, effect := range activity.Effects {
			if effect.Role == want {
				return effect
			}
		}
		return domain.ActivityEffect{}
	}
	preference := settings.Settings{DecimalSeparator: view.DecimalSeparator, GroupingSeparator: view.GroupingSeparator}
	money := func(value *domain.Money) string {
		if value == nil {
			return ""
		}
		return format.AuditMoney(value.CanonicalAmount(), value.Currency().String(), preference)
	}
	var first domain.ActivityEffect
	for _, effect := range activity.Effects {
		if effect.Money != nil {
			first = effect
			break
		}
	}
	account, value := names.endpoint(first), money(first.Money)
	reason := repeatReasonLabels[activity.Reason]
	var sentence i18n.MessageID
	var text string
	var fee *domain.Money
	switch {
	case activity.Reason == domain.ReasonCardPurchase:
		sentence, reason = i18n.OverviewRecentCardPurchase, i18n.NoMessage
	case activity.Reason == domain.ReasonCardRefund:
		sentence, reason = i18n.OverviewRecentCardRefund, i18n.NoMessage
	case activity.Kind == domain.ActivityCashIn:
		sentence = i18n.OverviewRecentAdded
	case activity.Kind == domain.ActivityCashOut:
		sentence = i18n.OverviewRecentRemoved
	case activity.Kind == domain.ActivityCashDividend:
		detail := activity.DividendDetail
		if detail == nil || account == "" || names.instruments[detail.InstrumentID] == "" {
			return fallback()
		}
		text = fmt.Sprintf(l.Text(i18n.OverviewRecentDividend), account, money(&detail.Amount), names.instruments[detail.InstrumentID])
		reason = i18n.NoMessage
	case activity.Kind == domain.ActivityBuy || activity.Kind == domain.ActivitySell:
		principal, movement := role(domain.EffectRolePrincipal), role(domain.EffectRoleQuantity)
		gross, quantity := principal.Money, movement.Quantity
		var instrument domain.InstrumentID
		if movement.InstrumentID != nil {
			instrument = *movement.InstrumentID
		}
		if detail := activity.TradeDetail; detail != nil {
			gross, quantity, instrument, fee = &detail.Gross, &detail.Quantity, detail.InstrumentID, detail.Fee
		} else {
			fee = role(domain.EffectRoleFee).Money
		}
		account, value = names.endpoint(principal), money(gross)
		if account == "" || value == "" || quantity == nil || names.instruments[instrument] == "" {
			return fallback()
		}
		trade := i18n.OverviewRecentBought
		if activity.Kind == domain.ActivitySell {
			trade = i18n.OverviewRecentSold
		}
		text = fmt.Sprintf(l.Text(trade), account, value, format.ExactDecimal(quantity.Canonical(), preference), names.instruments[instrument])
		reason = i18n.NoMessage
	case activity.Kind == domain.ActivityCashTransfer || activity.Kind == domain.ActivityFXConversion:
		from, to := role(domain.EffectRoleTransferFrom), role(domain.EffectRoleTransferTo)
		sent, received := money(from.Money), money(to.Money)
		fromName, toName := names.endpoint(from), names.endpoint(to)
		if fromName == "" || toName == "" || sent == "" || received == "" {
			return fallback()
		}
		switch {
		case activity.Kind == domain.ActivityFXConversion:
			text = fmt.Sprintf(l.Text(i18n.OverviewRecentConverted), fromName, sent, received)
		case sent != received:
			text = fmt.Sprintf(l.Text(i18n.OverviewRecentTransferReceived), fromName, toName, sent, received)
		default:
			text = fmt.Sprintf(l.Text(i18n.OverviewRecentTransferred), fromName, toName, sent)
		}
		fee = role(domain.EffectRoleFee).Money
	case activity.Kind == domain.ActivityPositionTransfer:
		from, to := role(domain.EffectRoleTransferFrom), role(domain.EffectRoleTransferTo)
		fromName, toName := names.endpoint(from), names.endpoint(to)
		if fromName == "" || toName == "" || from.Quantity == nil || from.InstrumentID == nil {
			return fallback()
		}
		instrument := names.instruments[*from.InstrumentID]
		if instrument == "" {
			return fallback()
		}
		text = fmt.Sprintf(l.Text(i18n.OverviewRecentMovedPosition), fromName, toName, format.ExactDecimal(from.Quantity.Canonical(), preference), instrument)
	case activity.Kind == domain.ActivityValueUpdate:
		if len(activity.Resulting) == 0 {
			return fallback()
		}
		result := activity.Resulting[0]
		if result.Amount == "" || result.Currency == "" {
			return fallback()
		}
		entry := names.account(result.AccountID)
		account = entry.Name
		value = valuationMoney(view, domain.MoneyView{Amount: result.Amount, Currency: result.Currency}, entry.IsLiability())
		sentence = i18n.OverviewRecentUpdated
		if activity.Reason == domain.ReasonReconciliation {
			reason = i18n.LiabilityReasonReconciliation
		}
	default:
		return fallback()
	}
	if text == "" {
		if account == "" || value == "" {
			return fallback()
		}
		text = fmt.Sprintf(l.Text(sentence), account, value)
	}
	if fee != nil {
		text = fmt.Sprintf(l.Text(i18n.OverviewRecentWithFee), text, money(fee))
	}
	if reason != i18n.NoMessage && activity.Reason != domain.ReasonOther {
		text = fmt.Sprintf(l.Text(i18n.OverviewRecentWithReason), text, l.Text(reason))
	}
	return text
}
