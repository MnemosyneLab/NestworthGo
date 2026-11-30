package desktop

import (
	"fmt"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
)

func (p *wealthHistoryPage) wealthAccountSummary(view ui.View, result *application.HistoricalOverviewResult) []ui.ColumnChild {
	l := view.Language
	compared := result.Right != nil
	headline := result.Left
	var headlineDate string
	if compared {
		headline = *result.Right
		headlineDate = wealthEndpointLabel(l, view, headline, 1)
	}
	baselineDate := wealthEndpointLabel(l, view, result.Left, 0)
	metrics := [...]struct {
		label      i18n.MessageID
		main, base domain.ValuationAmount
		change     *string
	}{
		{label: i18n.NetWorth, main: headline.DisplayValuation.NetWorth, base: result.Left.DisplayValuation.NetWorth},
		{label: i18n.Assets, main: headline.DisplayValuation.Assets, base: result.Left.DisplayValuation.Assets},
		{label: i18n.Liabilities, main: headline.DisplayValuation.Liabilities, base: result.Left.DisplayValuation.Liabilities},
	}
	change := result.EstimatedChange
	if change == nil {
		change = result.Change
	}
	comparable := compared && headline.Currency == result.Left.Currency
	if comparable && change != nil {
		metrics[0].change, metrics[1].change, metrics[2].change = change.NetWorth, change.Assets, change.Liabilities
	}
	rows := []ui.ColumnChild{ui.Rigid(func(gtx layout.Context) layout.Dimensions {
		return (ui.Grid{MinColumn: 178, MaxColumns: 3, Gap: ui.Space8}).Layout(gtx, view, len(metrics),
			func(gtx layout.Context, view ui.View, i int) layout.Dimensions {
				metric := metrics[i]
				return view.CardPadded(gtx, func(gtx layout.Context) layout.Dimensions {
					main := []ui.ColumnChild{
						ui.Rigid(view.Body(ui.TextCaptionStrong, l.Text(metric.label), view.Colors.SecondaryInk)),
					}
					main = append(main, wealthSummaryFigure(view, metric.label, headlineDate, metric.main, ui.TextMoneyLG)...)
					if !compared && metric.main.Total != nil && metric.main.Quality.Availability == domain.ValuationFull {
						status, _ := wealthEndpointCoverage(headline)
						if status == i18n.WealthCoverageComplete {
							main = append(main, ui.Rigid(view.Body(ui.TextCaption, l.Text(status), view.Colors.SecondaryInk)))
						}
					}
					if comparable {
						value := l.Text(i18n.WealthAccountDeltaUnknown)
						if metric.change != nil {
							value = wealthExactMoney(view, metric.change, headline.Currency, metric.label == i18n.Liabilities, true)
						}
						main = append(main, ui.Rigid(view.Body(ui.TextCaptionStrong, l.Text(i18n.WealthAccountDelta)+" · "+value, view.Colors.SecondaryInk)))
					}
					if compared {
						main = append(main, ui.Rigid(view.Hairline))
						main = append(main, wealthSummaryFigure(view, metric.label, baselineDate, metric.base, ui.TextLabel)...)
					}
					return (ui.Column{Gap: ui.Space4}).Layout(gtx, main...)
				})
			})
	})}
	if compared {
		rows = append(rows, ui.Rigid(view.Body(ui.TextCaption, l.Text(i18n.WealthAccountDeltaNote), view.Colors.SecondaryInk)))
	}
	rows = append(rows, ui.Rigid(func(gtx layout.Context) layout.Dimensions {
		states := []application.HistoricalOverviewState{result.Left}
		if result.Right != nil {
			states = append(states, *result.Right)
		}
		statuses := make([]layout.Widget, 0, len(states)+1)
		for i, state := range states {
			status, tone := wealthEndpointCoverage(state)
			date := wealthSummaryDate(view, state, i, result.Right != nil)
			label := date + " · " + l.Text(status)
			badge := func(gtx layout.Context) layout.Dimensions { return view.Badge(gtx, tone, label) }
			var row *application.HistoricalOverviewRow
			if status == i18n.WealthCoveragePartial {
				row = wealthIncompleteAccount(result.Rows, i)
			}
			if row == nil {
				statuses = append(statuses, badge)
				if !compared && p.lens == wealthAllocationLens {
					statuses = append(statuses, func(g layout.Context) layout.Dimensions {
						if p.coverageAccounts.Clicked(g) {
							p.selectEndpointLens(wealthAccountsLens)
							g.Execute(key.FocusCmd{Tag: &p.accountsTab})
							g.Execute(op.InvalidateCmd{})
						}
						return view.ButtonOf(&p.coverageAccounts, ui.ButtonSpec{Title: l.Text(i18n.WealthCoverageEvidence), Variant: ui.ButtonOutline, Size: ui.ButtonSmall})(g)
					})
				}
				continue
			}
			pair := [...]layout.Widget{badge, p.wealthCoverageEvidence(view, result, row, i, date)}
			statuses = append(statuses, func(gtx layout.Context) layout.Dimensions {
				return (ui.Wrap{Gap: ui.Space6, Middle: true}).Layout(gtx, len(pair), func(gtx layout.Context, j int) layout.Dimensions {
					return pair[j](gtx)
				})
			})
		}
		if result.Right != nil && result.Left.Currency != result.Right.Currency {
			statuses = append(statuses, view.Body(ui.TextCaption, l.Text(i18n.WealthAllocationCurrencyChanged), view.Colors.SecondaryInk))
		}
		return view.CardPadded(gtx, func(g layout.Context) layout.Dimensions {
			if !compared && len(statuses) == 2 && ui.WidthAtLeast(g, g.Constraints.Max.X, 400) {
				return layout.Flex{Alignment: layout.Middle, Gap: g.Dp(ui.Space8)}.Layout(g, layout.Flexed(1, func(g layout.Context) layout.Dimensions {
					dims := statuses[0](g)
					dims.Size.X = g.Constraints.Max.X
					return dims
				}), layout.Rigid(statuses[1]))
			}
			return (ui.Wrap{Gap: ui.Space6, Middle: true}).Layout(g, len(statuses), func(g layout.Context, i int) layout.Dimensions { return statuses[i](g) })
		})
	}))
	return rows
}

func wealthSummaryFigure(view ui.View, label i18n.MessageID, date string, value domain.ValuationAmount, style ui.TextStyle) []ui.ColumnChild {
	_, display := wealthAmountParts(view, label, value)
	if value.Total == nil && value.KnownSubtotal == nil {
		style.Serif = false
	}
	if qualifier := wealthAmountQualifier(label, value); qualifier != i18n.NoMessage {
		if date != "" {
			date += " · "
		}
		date += view.Language.Text(qualifier)
	}
	var rows []ui.ColumnChild
	if date != "" {
		rows = append(rows, ui.Rigid(view.Body(ui.TextCaption, date, view.Colors.SecondaryInk)))
	}
	rows = append(rows, ui.Rigid(view.Body(style, display, view.Colors.Ink)))
	if count := value.Quality.UnpricedCount; count > 0 {
		missing := fmt.Sprintf(view.Language.Text(i18n.WealthCoverageUnpriced), count)
		rows = append(rows, ui.Rigid(view.Body(ui.TextCaptionStrong, missing, view.Colors.WarningInk)))
	}
	return rows
}

func wealthIncompleteAccount(rows []application.HistoricalOverviewRow, side int) *application.HistoricalOverviewRow {
	for i := range rows {
		row := &rows[i]
		if row.Kind != "account" {
			continue
		}
		cell := row.Left
		if side == 1 {
			cell = row.Right
		}
		if cell != nil && cell.Included && !cell.Complete {
			return row
		}
	}
	return nil
}

func (p *wealthHistoryPage) wealthCoverageEvidence(view ui.View, result *application.HistoricalOverviewResult, row *application.HistoricalOverviewRow, side int, date string) layout.Widget {
	button := &p.coverageEvidence[side]
	return func(gtx layout.Context) layout.Dimensions {
		p.watchWealthDetailFocus(gtx, view, button)
		if button.Clicked(gtx) {
			p.openWealthDetail(result, row, button)
			p.detail.modal = true
			gtx.Execute(op.InvalidateCmd{})
		}
		return view.ButtonOf(button, ui.ButtonSpec{
			Title: view.Language.Text(i18n.WealthCoverageEvidence), Description: date,
			Variant: ui.ButtonOutline, Size: ui.ButtonSmall,
		})(gtx)
	}
}

func wealthSummaryDate(view ui.View, state application.HistoricalOverviewState, side int, compared bool) string {
	if compared {
		return wealthEndpointLabel(view.Language, view, state, side)
	}
	return wealthDay(view, state.Date)
}

func wealthEndpointCoverage(state application.HistoricalOverviewState) (i18n.MessageID, ui.BadgeTone) {
	values := state.DisplayValuation
	estimated := !state.Complete
	for _, value := range [...]domain.ValuationAmount{values.NetWorth, values.Assets, values.Liabilities} {
		if value.Total == nil || value.Quality.Availability != domain.ValuationFull {
			return i18n.WealthCoveragePartial, ui.BadgeWarning
		}
		q := value.Quality
		estimated = estimated || q.CarriedCount > 0 || q.Coverage == domain.CoverageProvisional || q.Coverage == domain.CoverageUnavailable
	}
	if estimated {
		return i18n.WealthCoverageEstimated, ui.BadgeWarning
	}
	return i18n.WealthCoverageComplete, ui.BadgeSuccess
}
