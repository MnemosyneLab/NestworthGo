package desktop

import (
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
)

func assetDetailTotal(view ui.View, label i18n.MessageID, value *domain.SignedMoney) layout.Widget {
	name, amount := view.Language.Text(label), assetSignedMoney(view, value)
	return func(gtx layout.Context) layout.Dimensions {
		return semanticRow(gtx, name+" · "+amount, func(gtx layout.Context) layout.Dimensions {
			return (ui.Column{Gap: ui.Space2}).Layout(gtx,
				ui.Rigid(view.Body(ui.TextCaption, name, view.Colors.SecondaryInk)),
				ui.Rigid(summaryFigure(view, ui.TextMoneyLG, amount, view.Colors.Ink)))
		})
	}
}

func assetDetailAvailability(view ui.View, value application.AnalysisAvailability) []layout.Widget {
	l := view.Language
	var rows []layout.Widget
	if value.ValuationForced != nil {
		rows = append(rows, view.Message(l.Text(i18n.AssetValuationForced), view.Colors.WarningInk))
	}
	if value.Status == domain.CompletenessPartial {
		note := view.Message(l.Text(assetCoverageCopy(value.MissingReason)), view.Colors.WarningInk)
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return view.Panel(gtx, ui.Mix(view.Colors.Divider, view.Colors.Warning, 0.4), func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(ui.Space8).Layout(gtx, note)
			})
		})
	}
	return rows
}

func assetDetailList(gtx layout.Context, view ui.View, list *widget.List, title string, rows []layout.Widget) layout.Dimensions {
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	return keyboardList(gtx, view, list, title, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		return (layout.Inset{Right: ui.Space8, Bottom: ui.Space4}).Layout(gtx, rows[i])
	})
}

func assetDetailRecord(view ui.View, name, amount string, action layout.Widget, warning bool) layout.Widget {
	border := view.Colors.Divider
	if warning {
		border = ui.Mix(border, view.Colors.Warning, 0.4)
	}
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return view.Panel(gtx, border, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(ui.Space8).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				rows := []ui.ColumnChild{ui.Rigid(headingRow(view, name+" · "+amount, name, amount, view.Colors.Ink))}
				if action != nil {
					rows = append(rows, ui.Rigid(action))
				}
				return (ui.Column{Gap: ui.Space4}).Layout(gtx, rows...)
			})
		})
	}
}
