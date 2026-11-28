package desktop

import (
	"context"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/history"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
)

type contributionSheet struct {
	analysisSheet
	query   domain.AnalysisQuery
	group   application.ContributionGroupBy
	metric  application.ContributionReturnType
	key     string
	name    string
	trigger event.Tag
	request <-chan historyResult[application.ContributionItemResult]
	cancel  context.CancelFunc
	value   *application.ContributionItemResult
	err     error
}

func (p *returnAnalysisPage) openContribution(rowKey, name string, trigger event.Tag) {
	result := p.current
	p.item = &contributionSheet{
		analysisSheet: newAnalysisSheet(), query: result.query,
		group: result.contribution.GroupBy, metric: result.contribution.ReturnType,
		key: rowKey, name: name, trigger: trigger,
	}
	p.item.modal = true
	p.output.selectedKey = rowKey
	p.readContribution()
}

func (p *returnAnalysisPage) readContribution() {
	sheet := p.item
	ctx, cancel := context.WithCancel(p.ctx)
	sheet.cancel, sheet.err = cancel, nil
	query, metric, group, id := sheet.query, sheet.metric, sheet.group, sheet.key
	sheet.request = runHistoryRead(&p.workers, p.invalidate, func() (application.ContributionItemResult, error) {
		return p.reader.ContributionItem(ctx, query, metric, group, id)
	})
}

func (p *returnAnalysisPage) closeContribution() {
	p.item.cancel()
	p.returnFocus = p.item.trigger
	p.item = nil
}

func (p *returnAnalysisPage) layoutContributionSheet(gtx layout.Context, view ui.View) {
	sheet := p.item
	if sheet.dismissed(gtx) {
		p.closeContribution()
		gtx.Execute(op.InvalidateCmd{})
		return
	}
	select {
	case result := <-sheet.request:
		sheet.cancel()
		sheet.request, sheet.err = nil, result.err
		if result.err == nil {
			sheet.value = &result.value
		}
	default:
	}
	if sheet.err != nil && sheet.retry.Clicked(gtx) {
		p.readContribution()
		gtx.Execute(key.FocusCmd{Tag: &sheet.close})
		gtx.Execute(op.InvalidateCmd{})
	}
	var action layout.Widget
	if p.openHistory != nil && sheet.value != nil && sheet.request == nil && sheet.err == nil {
		if filters, ok := contributionHistoryFilters(sheet.value.HistoryHint); ok {
			if sheet.action.Clicked(gtx) {
				p.closeContribution()
				p.openHistory(filters, sheet.trigger)
				gtx.Execute(op.InvalidateCmd{})
				return
			}
			action = contributionLedgerAction(view, sheet, filters)
		}
	}
	sheet.layoutPanel(gtx, view, sheet.name, func(gtx layout.Context, view ui.View) layout.Dimensions {
		if action == nil {
			return p.contributionDetails(gtx, view, sheet)
		}
		// Let short evidence end at its natural height and reserve space for
		// the Ledger action when the evidence needs to scroll.
		gtx.Constraints.Min.Y = 0
		return (layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(ui.Space12)}).Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = 0
				return p.contributionDetails(gtx, view, sheet)
			}),
			layout.Rigid(action),
		)
	}, nil, true)
}

func contributionLedgerAction(view ui.View, sheet *contributionSheet, filters history.Filters) layout.Widget {
	l := view.Language
	var rows []ui.ColumnChild
	if sheet.query.Filters.Currency != nil || sheet.query.Filters.AssetClass != "" ||
		sheet.group == application.ContributionGroupCurrency || sheet.group == application.ContributionGroupAssetClass {
		rows = append(rows, ui.Rigid(view.Body(ui.TextCaption, l.Text(i18n.ContributionHistoryWider), view.Colors.WarningInk)))
	}
	if sheet.query.Filters.MemberID != nil {
		rows = append(rows, ui.Rigid(view.Body(ui.TextCaption, l.Text(i18n.ContributionHistoryMember), view.Colors.WarningInk)))
	}
	if filters.Account == "" && filters.Instrument == "" && len(sheet.value.ByAccount) > 1 {
		rows = append(rows, ui.Rigid(view.Body(ui.TextCaption, l.Text(i18n.ContributionHistoryFullRange), view.Colors.SecondaryInk)))
	}
	rows = append(rows, ui.Rigid(view.ButtonOf(&sheet.action, ui.ButtonSpec{
		Variant: ui.ButtonOutline, Title: l.Text(i18n.ContributionOpenHistory), Fill: true,
	})))
	return func(gtx layout.Context) layout.Dimensions { return (ui.Column{Gap: ui.Space4}).Layout(gtx, rows...) }
}

func contributionHistoryFilters(hint application.ContributionHistoryHint) (history.Filters, bool) {
	filters := history.Filters{From: hint.From, To: hint.To}
	if _, ok := ui.ParseCivilDay(hint.From); !ok {
		return history.Filters{}, false
	}
	if _, ok := ui.ParseCivilDay(hint.To); !ok || hint.To < hint.From {
		return history.Filters{}, false
	}
	if hint.AccountID != "" {
		id, err := domain.ParseAccountID(hint.AccountID)
		if err != nil {
			return history.Filters{}, false
		}
		filters.Account = id
	}
	if hint.InstrumentID != "" {
		id, err := domain.ParseInstrumentID(hint.InstrumentID)
		if err != nil {
			return history.Filters{}, false
		}
		filters.Instrument = id
	}
	for _, value := range hint.Kinds {
		kind, err := domain.ParseActivityKind(value)
		if err != nil {
			return history.Filters{}, false
		}
		filters.Kinds = append(filters.Kinds, kind)
	}
	if len(filters.Kinds) == 1 {
		filters.Kind, filters.Kinds = filters.Kinds[0], nil
	}
	return filters, true
}

func (p *returnAnalysisPage) contributionDetails(gtx layout.Context, view ui.View, sheet *contributionSheet) layout.Dimensions {
	l := view.Language
	switch {
	case sheet.request != nil:
		return view.Message(l.Text(i18n.ReturnLoading), view.Colors.SecondaryInk)(gtx)
	case sheet.err != nil:
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(10)}.Layout(gtx,
			layout.Rigid(view.Message(l.Text(i18n.ReturnFailed), view.Colors.ErrorInk)),
			layout.Rigid(view.Button(&sheet.retry, l.Text(i18n.HistoryRetry))))
	case sheet.value == nil:
		return view.Message(l.Text(i18n.ReturnNoData), view.Colors.SecondaryInk)(gtx)
	}
	value := sheet.value
	figures := []ui.ColumnChild{
		ui.Rigid(view.Body(ui.TextCaption, l.Text(i18n.ReturnContribution), view.Colors.SecondaryInk)),
		ui.Rigid(summaryFigure(view, ui.TextMetricLG, returnSignedMoney(view, value.Amount), view.Colors.Ink)),
	}
	if sheet.metric == application.ContributionTotalReturn || (sheet.metric == application.ContributionUnrealized && value.Rate != nil) {
		figures = append(figures, ui.Rigid(view.Body(ui.TextLabel, returnRate(view, value.Rate), view.Colors.SecondaryInk)))
		if value.Coverage.TotalDays > 0 {
			figures = append(figures, ui.Rigid(view.Body(ui.TextCaption, returnCoverage(l, value.Coverage, application.ReturnDayCoverage{}), view.Colors.SecondaryInk)))
		}
	}
	rows := []layout.Widget{func(gtx layout.Context) layout.Dimensions {
		return (ui.Column{Gap: ui.Space2}).Layout(gtx, figures...)
	}}
	if value.ValuationForced != nil {
		rows = append(rows, view.Message(l.Text(i18n.AnalysisBaseFallback), view.Colors.WarningInk))
	}
	if value.Status == domain.CompletenessPartial || value.Status == domain.CompletenessUnavailable {
		note := view.Message(l.Text(contributionAvailabilityCopy(value.AnalysisAvailability)), view.Colors.WarningInk)
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return view.Panel(gtx, ui.Mix(view.Colors.Divider, view.Colors.Warning, 0.4), func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(ui.Space8).Layout(gtx, note)
			})
		})
	}
	rows = append(rows, view.Body(ui.TextCaption, l.Text(i18n.RankingIndependent), view.Colors.SecondaryInk))
	if len(value.Components) > 0 {
		rows = append(rows, contributionBreakdown(view, i18n.ReturnComposition, value.Components, func(part application.ContributionComponent) string {
			if part.InstrumentID != "" {
				return p.contributionName(l, application.ContributionGroupInstrument, application.ContributionRow{Key: part.InstrumentID})
			}
			return returnComponentLabel(l, domain.ReturnComponent(part.Key))
		}))
	}
	if len(value.ByAccount) > 0 {
		rows = append(rows, contributionBreakdown(view, i18n.RankingByAccount, value.ByAccount, func(part application.ContributionComponent) string {
			if name := p.refs.names[part.AccountID]; name != "" {
				return name
			}
			return l.Text(i18n.AccountReferenceUnavailable)
		}))
	}
	if _, valid := contributionHistoryFilters(value.HistoryHint); !valid {
		rows = append(rows, view.Message(l.Text(i18n.ContributionHistoryUnavailable), view.Colors.SecondaryInk))
	}
	const compactSheetBodyHeight = 440
	gap := ui.Space12
	if gtx.Constraints.Max.Y < gtx.Dp(compactSheetBodyHeight) {
		gap = ui.Space4
	}
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	return keyboardList(gtx, view, &sheet.list, l.Text(i18n.ReturnContribution), len(rows), func(gtx layout.Context, index int) layout.Dimensions {
		inset := layout.Inset{Right: ui.Space8}
		if index > 0 {
			inset.Top = gap
		}
		return inset.Layout(gtx, rows[index])
	})
}

func contributionBreakdown(view ui.View, heading i18n.MessageID, parts []application.ContributionComponent, label func(application.ContributionComponent) string) layout.Widget {
	rows := make([]ui.ColumnChild, 0, len(parts)+1)
	rows = append(rows, ui.Rigid(view.Body(ui.TextLabel, view.Language.Text(heading), view.Colors.Ink)))
	for _, part := range parts {
		name, amount := label(part), returnSignedMoney(view, part.Amount)
		rows = append(rows, ui.Rigid(labeledRow(view, name+" · "+amount, name, amount, view.Colors.Ink)))
	}
	return func(gtx layout.Context) layout.Dimensions {
		return (ui.Column{Gap: ui.Space4}).Layout(gtx, rows...)
	}
}

func contributionAvailabilityCopy(value application.AnalysisAvailability) i18n.MessageID {
	switch value.MissingReason {
	case "one or more return days are incomplete":
		return i18n.ContributionDaysIncomplete
	case "return days are unavailable":
		return i18n.ContributionDaysUnavailable
	case "funding cash is recorded after the product start":
		return i18n.WealthHistoryFundingGap
	case "realized gain foreign-exchange rate is unavailable":
		return i18n.ContributionRealizedFXUnavailable
	}
	if value.Status == domain.CompletenessUnavailable {
		return i18n.ReturnNoData
	}
	return i18n.OverviewIncomplete
}
