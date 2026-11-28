package desktop

import (
	"fmt"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/accessibility"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/application"
)

const returnYearFourColumnMinWidth unit.Dp = 800

func (p *returnAnalysisPage) periodDirections(earliest, latest time.Time) (previous, next bool) {
	if p.year {
		return p.month.Year() > earliest.Year(), p.month.Year() < latest.Year()
	}
	return p.month.After(earliest), p.month.Before(latest)
}

func (p *returnAnalysisPage) updateYearSelection(gtx layout.Context, earliest, latest time.Time) {
	if !p.year || p.current == nil {
		return
	}
	first := time.Date(p.month.Year(), time.January, 1, 0, 0, 0, 0, time.UTC)
	for index := range p.yearCells {
		month := first.AddDate(0, index, 0)
		if !month.Before(earliest) && !month.After(latest) && p.yearCells[index].Clicked(gtx) {
			p.year, p.current = false, nil
			p.readMonth(month, p.sunday)
			gtx.Execute(key.FocusCmd{Tag: &p.monthMode})
			gtx.Execute(op.InvalidateCmd{})
			return
		}
	}
}

func (p *returnAnalysisPage) layoutYear(gtx layout.Context, view ui.View, earliest, latest time.Time) layout.Dimensions {
	l := view.Language
	first := time.Date(p.month.Year(), time.January, 1, 0, 0, 0, 0, time.UTC)
	data := make(map[string]application.ReturnCalendarMonthResult, len(p.current.yearMonths))
	for _, row := range p.current.yearMonths {
		data[row.Month] = row
	}
	columns := 2
	if ui.WidthAtLeast(gtx, gtx.Constraints.Max.X, returnYearFourColumnMinWidth) {
		columns = 4
	}
	return (ui.Grid{MinColumn: 145, Gap: ui.Space12, MaxColumns: columns}).Layout(gtx, view, len(p.yearCells),
		func(gtx layout.Context, view ui.View, index int) layout.Dimensions {
			month := first.AddDate(0, index, 0)
			button := &p.yearCells[index]
			if month.Before(earliest) || month.After(latest) {
				gtx = gtx.Disabled()
			}
			name := month.Format(l.Text(i18n.ReturnMonthLayout))
			return returnYearMonth(gtx, view, button, name, data[month.Format("2006-01")])
		})
}

func returnYearMonth(gtx layout.Context, view ui.View, button *widget.Clickable, name string, data application.ReturnCalendarMonthResult) layout.Dimensions {
	view = view.WithoutTextSelection()
	l := view.Language
	rate, amount, coverage := "—", "—", "—"
	amountStatus := i18n.NoMessage
	if data.ReturnRate != nil {
		rate = returnRate(view, data.ReturnRate)
	}
	if data.ReturnAmount != nil {
		amount = returnSignedMoney(view, data.ReturnAmount)
	}
	if data.Coverage.TotalDays > 0 {
		coverage = fmt.Sprintf(l.Text(i18n.ReturnRateDaysShort), data.Coverage.RatedDays, data.Coverage.TotalDays)
		amountStatus = returnAmountStatusLabel(data.AmountStatus)
	}
	description := strings.Join([]string{rate, amount, coverage}, " · ")
	if amountStatus != i18n.NoMessage {
		description += " · " + l.Text(amountStatus)
	}
	view.Focus.Watch(gtx, button)
	gtx.Constraints.Min.Y = gtx.Dp(86)
	return accessibility.Button(gtx, button, name, description, false,
		func(gtx layout.Context) layout.Dimensions {
			return button.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				semantic.Button.Add(gtx.Ops)
				semantic.LabelOp(name).Add(gtx.Ops)
				border, ink := view.Colors.Divider, view.Colors.Ink
				if !gtx.Enabled() {
					ink = view.Colors.SecondaryInk
				} else if gtx.Focused(button) || button.Hovered() {
					border = view.Colors.Accent
				}
				return view.Panel(gtx, border, func(gtx layout.Context) layout.Dimensions {
					return layout.UniformInset(ui.Space12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						heading := func(gtx layout.Context) layout.Dimensions {
							return (layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(ui.Space8)}).Layout(gtx,
								layout.Flexed(1, view.Body(ui.TextLabel, name, ink)),
								layout.Rigid(view.Body(ui.TextCaptionStrong, rate, ink)),
							)
						}
						rows := []ui.ColumnChild{
							ui.Rigid(heading),
							ui.Rigid(view.Body(ui.TextMetricMD, amount, ink)),
						}
						if amountStatus != i18n.NoMessage {
							rows = append(rows, ui.Rigid(view.Body(ui.TextCaption, l.Text(amountStatus), view.Colors.WarningInk)))
						}
						rows = append(rows, ui.Rigid(view.Body(ui.TextCaption, coverage, view.Colors.SecondaryInk)))
						return (ui.Column{Gap: ui.Space4}).Layout(gtx, rows...)
					})
				})
			})
		})
}
