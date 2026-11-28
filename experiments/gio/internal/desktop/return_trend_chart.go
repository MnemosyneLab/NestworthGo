package desktop

import (
	"image/color"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"github.com/shopspring/decimal"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui/charts"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/settings"
)

const (
	returnTrendDisplayWidth    unit.Dp = 182
	returnTrendInlineWidth     unit.Dp = 540
	returnTrendHintWidth       unit.Dp = 350
	returnTrendShareWidth      unit.Dp = 70
	returnTrendMarkerThreshold         = 24
)

func (p *returnAnalysisPage) trendOptions(gtx layout.Context, view ui.View) layout.Dimensions {
	out, l := &p.output, view.Language
	modes := []ui.Choice{
		{ID: string(application.ReturnTrendCumulativeAmount), Label: l.Text(i18n.ReturnCumulative)},
		{ID: string(application.ReturnTrendLinkedRate), Label: l.Text(i18n.ReturnLinked)},
		{ID: string(application.ReturnTrendPeriodReturnAmount), Label: l.Text(i18n.ReturnPeriodAmount)},
	}
	picker := analysisSelect(&out.mode, i18n.ReturnDisplay, modes, string(out.trendDisplay()), false, func(value string) {
		out.display = application.ReturnTrendDisplay(value)
		p.changeProjection()
	})
	display := func(gtx layout.Context) layout.Dimensions {
		width := min(gtx.Dp(returnTrendDisplayWidth), gtx.Constraints.Max.X)
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = width, width
		return picker(gtx, view)
	}
	hint := i18n.ReturnTrendModeHint
	if out.trendDisplay() == application.ReturnTrendLinkedRate {
		hint = i18n.ReturnDailyRateHint
	}
	message := view.Body(ui.TextCaption, l.Text(hint), view.Colors.SecondaryInk)
	if gtx.Constraints.Max.X < gtx.Dp(returnTrendInlineWidth) {
		return (ui.Column{Gap: ui.Space8}).Layout(gtx, ui.Rigid(display), ui.Rigid(message))
	}
	return (layout.Flex{Alignment: layout.End, Gap: gtx.Dp(ui.Space12)}).Layout(gtx,
		layout.Rigid(display),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(returnTrendHintWidth))
				return message(gtx)
			})
		}),
	)
}

func returnTrendSummary(view ui.View, trend application.ReturnTrendResult, basis returnValuationContext) layout.Widget {
	l, colors := view.Language, view.Colors
	signInk := func(sign int) color.NRGBA {
		switch {
		case sign > 0:
			return colors.Success
		case sign < 0:
			return colors.Destructive
		default:
			return colors.Ink
		}
	}
	amount := returnSignedMoney(view, trend.Amount)
	amountNote := ""
	if trend.Amount != nil && trend.Status == domain.CompletenessPartial {
		amountNote = l.Text(i18n.OverviewKnownSubtotal)
	}
	fields := [...]struct {
		label i18n.MessageID
		value string
		style ui.TextStyle
		ink   color.NRGBA
	}{
		{i18n.ReturnAmount, amount, ui.TextMoneyLG, signInk(returnTone(nil, trend.Amount))},
		{i18n.ReturnRate, returnRate(view, trend.Rate), ui.TextMetricLG, signInk(returnTone(trend.Rate, nil))},
	}
	figures := func(gtx layout.Context) layout.Dimensions {
		return (ui.Grid{MinColumn: 180, Gap: ui.Space16, MaxColumns: 2}).Layout(gtx, view, len(fields),
			func(gtx layout.Context, view ui.View, i int) layout.Dimensions {
				figure := fields[i]
				name := l.Text(figure.label)
				label := name + " · " + figure.value
				details := []ui.ColumnChild{
					ui.Rigid(view.Body(ui.TextCaption, name, colors.SecondaryInk)),
					ui.Rigid(summaryFigure(view, figure.style, figure.value, figure.ink)),
				}
				if figure.label == i18n.ReturnAmount && amountNote != "" {
					label += " · " + amountNote
					details = append(details, ui.Rigid(view.Body(ui.TextCaption, amountNote, colors.SecondaryInk)))
				}
				rows := []ui.ColumnChild{ui.Rigid(func(gtx layout.Context) layout.Dimensions {
					return semanticRow(gtx, label, func(gtx layout.Context) layout.Dimensions {
						return (ui.Column{Gap: ui.Space4}).Layout(gtx, details...)
					})
				})}
				if figure.label == i18n.ReturnRate {
					rows = append(rows, ui.Rigid(returnPeriodCoverage(view, trend.Rate, trend.Coverage, trend.ReturnDayCoverage)))
				}
				return (ui.Column{Gap: ui.Space4}).Layout(gtx, rows...)
			})
	}
	return func(gtx layout.Context) layout.Dimensions {
		return overviewBreakdownCard(gtx, view, []ui.ColumnChild{
			ui.Rigid(view.Body(ui.TextHeading, l.Text(i18n.ReturnSummary), colors.Ink)),
			ui.Rigid(returnValuationLabel(view, i18n.ReturnSummaryValuation, basis)),
			ui.Rigid(figures),
		})
	}
}

func (p *returnAnalysisPage) returnTrendChart(view ui.View, trend application.ReturnTrendResult, from, to domain.LocalDate) layout.Widget {
	spec := returnTrendLine(view, trend, from, to)
	start, _ := ui.ParseCivilDay(from)
	header := []ui.ColumnChild{ui.Rigid(view.Body(ui.TextHeading, spec.Label, view.Colors.Ink))}
	if spec.From.Before(start) {
		header = append(header, ui.Rigid(view.Body(ui.TextCaption, view.Language.Text(i18n.ReturnCumulativeBaselineHint), view.Colors.SecondaryInk)))
	}
	out := &p.output
	chart := analysisLineBodyTable(view, &out.trendChart, spec, &out.trendSelection, &out.trendTable, lineTableItems(spec), func(current charts.LineSpec) charts.Table {
		return current.Table(chartTableLabels(view.Language, i18n.ChartCoverage))
	})
	return func(gtx layout.Context) layout.Dimensions {
		return view.Card(gtx, func(gtx layout.Context) layout.Dimensions {
			return (ui.Column{Gap: ui.Space4}).Layout(gtx,
				ui.Rigid(func(gtx layout.Context) layout.Dimensions {
					return (layout.Inset{Top: ui.Space12, Left: ui.Space12, Right: ui.Space12}).Layout(gtx,
						func(gtx layout.Context) layout.Dimensions {
							return (ui.Column{Gap: ui.Space8}).Layout(gtx, header...)
						})
				}),
				ui.Rigid(chart),
			)
		})
	}
}

func returnTrendSources(view ui.View, sources []application.ReturnSource) layout.Widget {
	l, colors := view.Language, view.Colors
	rows := []ui.ColumnChild{ui.Rigid(view.Body(ui.TextHeading, l.Text(i18n.ReturnSources), colors.Ink))}
	for _, source := range sources {
		name := returnComponentLabel(l, domain.ReturnComponent(source.Key))
		amount := returnSignedMoney(view, source.Amount)
		share := "—"
		if source.Share != nil {
			share = strings.TrimPrefix(returnRatePlaces(view, source.Share, 1), "+")
		}
		rows = append(rows, ui.Rigid(func(gtx layout.Context) layout.Dimensions {
			return semanticRow(gtx, name+" · "+amount+" · "+share, func(gtx layout.Context) layout.Dimensions {
				return (layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(ui.Space12)}).Layout(gtx,
					layout.Flexed(1, view.Body(ui.TextBody, name, colors.Ink)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return view.Line(gtx, ui.TextLabel, amount, colors.Ink)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						width := min(gtx.Constraints.Max.X, gtx.Dp(returnTrendShareWidth))
						gtx.Constraints.Min.X, gtx.Constraints.Max.X = width, width
						return view.LineEnd(gtx, ui.TextCaption, share, colors.SecondaryInk)
					}),
				)
			})
		}))
	}
	return func(gtx layout.Context) layout.Dimensions { return overviewBreakdownCard(gtx, view, rows) }
}

func returnTrendLine(view ui.View, trend application.ReturnTrendResult, from, to domain.LocalDate) charts.LineSpec {
	l := view.Language
	label := i18n.ReturnCumulative
	switch trend.Display {
	case application.ReturnTrendLinkedRate:
		label = i18n.ReturnLinked
	case application.ReturnTrendPeriodReturnAmount:
		label = i18n.ReturnPeriodAmount
	}
	series := charts.LineSeries{ID: charts.ID(trend.Display), Name: l.Text(label), Color: view.Colors.Accent}
	start, _ := ui.ParseCivilDay(from)
	end, _ := ui.ParseCivilDay(to)
	currency := returnTrendCurrency(trend)
	for _, point := range trend.Points {
		day, valid := ui.ParseCivilDay(point.Date)
		if !valid {
			continue
		}
		series.Points = append(series.Points, returnTrendObservation(view, trend.Display, point, day))
	}
	baseline := start.AddDate(0, 0, -1)
	if trend.Display == application.ReturnTrendCumulativeAmount && baseline.Year() > 0 && currency != "" {
		for _, observation := range series.Points {
			if observation.Value.Valid() {
				start = baseline
				zero := valuationMoney(view, domain.MoneyView{Amount: "0", Currency: currency}, false)
				series.Points = append([]charts.LinePoint{{ID: charts.ID(start.Format(time.DateOnly)), Time: start,
					Value: charts.Num(0), Text: zero, Detail: []string{l.Text(i18n.ReturnTrendBaseline)}}}, series.Points...)
				break
			}
		}
	}
	return charts.LineSpec{
		Label: l.Text(label), Summary: l.Text(i18n.ReturnTrendChartSummary), Series: []charts.LineSeries{series},
		From: start, To: end, IncludeZero: trend.Display != application.ReturnTrendLinkedRate,
		Area: true, AreaOpacity: 0.10, MarkerThreshold: returnTrendMarkerThreshold, Height: 280,
		FormatTime: func(day time.Time) string { return ui.FormatDay(day, l, view.DateFormat) },
		FormatTick: func(day time.Time) string { return returnTrendAxisDate(view, day, start.AddDate(1, 0, 0).Before(end)) },
		FormatValue: func(tick float64) string {
			number := decimal.NewFromFloat(tick)
			if trend.Display == application.ReturnTrendLinkedRate {
				places := int32(2)
				switch magnitude := number.Abs(); {
				case magnitude.LessThan(decimal.New(1, -3)):
					places = 4
				case magnitude.LessThan(decimal.New(1, -2)):
					places = 3
				}
				return returnRatePlaces(view, &number, places)
			}
			return chartAxisNumber(view, tick)
		},
		Messages: charts.Messages{Empty: l.Text(i18n.ReturnInsufficient), Missing: l.Text(i18n.OverviewNoValue), Selected: l.Text(i18n.ChartSelected)},
	}
}

func returnTrendAxisDate(view ui.View, day time.Time, multiYear bool) string {
	if multiYear {
		if view.DateFormat != settings.DateFormatLocalized {
			return day.Format("2006-01")
		}
		return day.Format(view.Language.Text(i18n.ReturnTrendMonthLayout))
	}
	switch view.DateFormat {
	case settings.DateFormatDayFirst:
		return day.Format("02/01")
	case settings.DateFormatMonthFirst:
		return day.Format("01/02")
	case settings.DateFormatLocalized:
		return day.Format(view.Language.Text(i18n.ReturnCalendarDayLayout))
	default:
		return day.Format("01-02")
	}
}

func returnTrendCurrency(trend application.ReturnTrendResult) domain.CurrencyCode {
	if trend.Amount != nil {
		return trend.Amount.Currency()
	}
	for _, point := range trend.Points {
		if point.Value != nil {
			return point.Value.Currency()
		}
		if point.Amount != nil {
			return point.Amount.Currency()
		}
	}
	return ""
}

func returnTrendObservation(view ui.View, display application.ReturnTrendDisplay, point application.ReturnTrendPoint, day time.Time) charts.LinePoint {
	l := view.Language
	observation := charts.LinePoint{ID: charts.ID(point.Date), Time: day,
		Detail:      []string{returnCoverage(l, point.Coverage, application.ReturnDayCoverage{})},
		Provisional: point.Status == domain.CompletenessPartial}
	switch {
	case point.ValuationMissing:
		observation.Detail = append(observation.Detail, l.Text(i18n.ReturnTrendValuationGap))
	case display == application.ReturnTrendLinkedRate && point.Rate != nil:
		observation.Value, observation.Text = charts.Num(point.Rate.InexactFloat64()), returnRate(view, point.Rate)
	case display == application.ReturnTrendLinkedRate && point.Amount != nil:
		observation.Detail = append(observation.Detail, l.Text(i18n.ReturnTrendRateGap))
	case display != application.ReturnTrendLinkedRate && point.Value != nil && point.Amount != nil:
		// The cumulative service value carries across missing observations. A
		// missing daily amount still interrupts the plotted line and table.
		observation.Value, observation.Text = charts.Num(point.Value.Amount().InexactFloat64()), returnSignedMoney(view, point.Value)
	default:
		observation.Detail = append(observation.Detail, l.Text(i18n.ReturnTrendGap))
	}
	return observation
}
