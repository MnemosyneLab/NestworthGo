package desktop

import (
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
)

func (p *marketDataPage) layoutFXFindingCard(gtx layout.Context, view ui.View, pair marketFXPair) layout.Dimensions {
	finding := p.focus
	// The market row is keyed by a normalized pair. The finding retains the
	// user's original quote direction for history and entry.
	base, _ := domain.ParseCurrency(finding.currencyA)
	if base != pair.first {
		pair.first, pair.second = pair.second, pair.first
	}
	label := finding.label
	if label == "" {
		label = pair.first.String() + "/" + pair.second.String()
	}
	finding.label = ""
	target := marketQuoteHistoryTarget{pair: pair, finding: p.focus}
	actions := p.fxFindingActions(gtx, view, target)
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	gtx.Constraints.Min.Y = 0
	return view.CardPadded(gtx, func(gtx layout.Context) layout.Dimensions {
		rows := []ui.ColumnChild{
			ui.Rigid(view.Body(ui.TextLabel, label, view.Colors.Ink)),
			ui.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layoutMarketFindingContext(gtx, view, finding)
			}),
			ui.Rigid(view.Message(view.Language.Text(i18n.MarketFindingHistoryNote), view.Colors.SecondaryInk)),
		}
		if len(actions) != 0 {
			rows = append(rows, ui.Rigid(func(gtx layout.Context) layout.Dimensions {
				return (ui.Wrap{Gap: ui.Space8, Middle: true}).Layout(gtx, len(actions), func(gtx layout.Context, i int) layout.Dimensions {
					return actions[i](gtx)
				})
			}))
		}
		return (ui.Column{Gap: ui.Space8}).Layout(gtx, rows...)
	})
}

func (p *marketDataPage) fxFindingActions(gtx layout.Context, view ui.View, target marketQuoteHistoryTarget) []layout.Widget {
	var actions []layout.Widget
	finding, pair := target.finding, target.pair
	if p.manual.service != nil && finding.action == application.HealthActionManualEntry {
		base, baseErr := domain.ParseSupportedCurrency(pair.first.String())
		quote, quoteErr := domain.ParseSupportedCurrency(pair.second.String())
		if baseErr == nil && quoteErr == nil {
			button := &p.findingManual
			if button.Clicked(gtx) {
				draft := marketManualTarget{base: base, quote: quote, date: marketQuoteFindingWindow(finding).from}
				p.openManualQuoteForFinding(draft, finding, button)
				gtx.Execute(op.InvalidateCmd{})
			}
			actions = append(actions, returnMonthButton(view, button, i18n.MarketFindingAddManual, nil, true))
		}
	}
	if p.quoteHistoryReader != nil {
		actions = append(actions, p.quoteHistoryButton(gtx, view, target, &p.findingHistory, i18n.MarketFindingViewHistory, true))
	}
	if p.openHealth != nil {
		button := &p.findingHealth
		if button.Clicked(gtx) {
			p.openHealth(button)
			gtx.Execute(op.InvalidateCmd{})
		}
		actions = append(actions, returnMonthButton(view, button, i18n.OverviewFixInHealth, nil, true))
	}
	return actions
}
