package desktop

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"github.com/shopspring/decimal"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/accessibility"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui/lucide"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
)

func (p *returnAnalysisPage) layout(gtx layout.Context, view ui.View) layout.Dimensions {
	p.update(view.WeekStart == "sunday")
	l := view.Language
	for i := range p.tabs {
		if p.tabs[i].Clicked(gtx) {
			p.changeTab(returnAnalysisTab(i))
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	tabs := func(gtx layout.Context) layout.Dimensions { return p.layoutTabs(gtx, view) }
	if p.refs.origin == nil {
		status := i18n.ReturnNoOrigin
		switch {
		case p.refsRead != nil:
			status = i18n.ReturnLoading
		case p.err != nil:
			status = i18n.ReturnFailed
		}
		return ui.Column{Gap: 12}.Layout(gtx, ui.Rigid(tabs),
			ui.Rigid(view.Message(l.Text(status), view.Colors.SecondaryInk)),
			ui.Rigid(func(gtx layout.Context) layout.Dimensions {
				if p.err == nil || p.refsRead != nil {
					return layout.Dimensions{}
				}
				if p.reload.Clicked(gtx) {
					p.readRefs()
					gtx.Execute(op.InvalidateCmd{})
				}
				view.Focus.Watch(gtx, &p.reload)
				return view.Button(&p.reload, l.Text(i18n.HistoryRetry))(gtx)
			}),
		)
	}
	origin := p.refs.origin
	width := gtx.Constraints.Max.X
	gtx.Constraints.Min.Y = 0
	offset := tabs(gtx).Size.Y + gtx.Dp(12)
	filter := ui.Place(gtx, view, image.Pt(0, offset), width, func(gtx layout.Context, view ui.View) layout.Dimensions {
		now := p.clock()
		effective := p.periodQuery(p.month, now)
		style := returnFilterLayout{baseCurrency: p.refs.baseCurrency, compact: p.tab == returnContributionTab}
		return p.filters.layoutFilters(gtx, view, p.refs.analysisReferences, origin, now, effective, &style, p.changeFilters)
	})
	offset += filter.Size.Y + gtx.Dp(12)
	layoutBody := p.layoutCalendar
	if p.tab != returnCalendarTab {
		layoutBody = p.layoutProjection
	}
	body := ui.Place(gtx, view, image.Pt(0, offset), width, layoutBody)
	return layout.Dimensions{Size: image.Pt(width, offset+body.Size.Y)}
}

func (p *returnAnalysisPage) layoutTabs(gtx layout.Context, view ui.View) layout.Dimensions {
	labels := [...]i18n.MessageID{i18n.ReturnCalendar, i18n.ReturnTrend, i18n.ReturnContributionTab}
	return view.TabTrack(gtx, len(labels), func(gtx layout.Context, index int) layout.Dimensions {
		return view.TabSegment(&p.tabs[index], view.Language.Text(labels[index]), p.tab == returnAnalysisTab(index))(gtx)
	})
}

func (p *returnAnalysisPage) layoutCalendar(gtx layout.Context, view ui.View) layout.Dimensions {
	l, origin := view.Language, p.refs.origin
	localNow := p.clock().In(origin.location)
	thisMonth := returnMonth(localNow)
	earliest, _ := time.Parse("2006-01", origin.first[:7])
	p.updateMonthButtons(gtx, earliest, thisMonth)
	p.updateYearSelection(gtx, earliest, thisMonth)
	rows := []ui.ColumnChild{ui.Rigid(func(gtx layout.Context) layout.Dimensions {
		return p.monthControls(gtx, view, earliest, thisMonth)
	})}
	switch {
	case !p.filters.selection.ready():
		label := i18n.AnalysisScopeRequired
		if p.filters.selection.from != "" && p.filters.selection.to != "" && p.filters.selection.from > p.filters.selection.to {
			label = i18n.AnalysisInvalidRange
		}
		rows = append(rows, ui.Rigid(emptyState(view, l.Text(label))))
	case p.request != nil:
		rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.ReturnLoading), view.Colors.SecondaryInk)))
	case p.err != nil:
		rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.ReturnFailed), view.Colors.ErrorInk)))
		if p.current != nil {
			rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.WealthHistoryRetained), view.Colors.SecondaryInk)))
		}
	}
	if data := p.current; data != nil {
		rows = append(rows, p.calendarSummary(view)...)
		// The grid has a separate valuation window. Keep the grid and its
		// own basis when data was unavailable for some or all of its dates.
		showGrid := len(data.days) > 0 || data.summary.Available || data.summaryFrom > data.summaryTo
		if p.year {
			showGrid = len(data.yearMonths) > 0
		}
		if showGrid {
			if data.gridBasis.valuation != "" {
				rows = append(rows, ui.Rigid(returnValuationLabel(view, i18n.ReturnCalendarValuation, data.gridBasis)))
			}
			rows = append(rows, ui.Rigid(func(gtx layout.Context) layout.Dimensions {
				if p.year {
					return p.layoutYear(gtx, view, earliest, thisMonth)
				}
				return p.monthGrid(gtx, view, localNow.Format(time.DateOnly))
			}))
		}
		if !p.year && data.summary.Available && len(data.summary.TopContributors) > 0 {
			rows = append(rows, ui.Rigid(func(gtx layout.Context) layout.Dimensions {
				return p.contributors(gtx, view, data.summary.TopContributors)
			}))
		}
	}
	return ui.Column{Gap: ui.Space12}.Layout(gtx, rows...)
}

func (p *returnAnalysisPage) updateMonthButtons(gtx layout.Context, earliest, latest time.Time) {
	month := p.month
	before, after := p.periodDirections(earliest, latest)
	modeChanged, step := false, 1
	if p.year {
		step = 12
	}
	switch {
	case p.monthMode.Clicked(gtx) && p.year:
		p.year, modeChanged = false, true
	case p.yearMode.Clicked(gtx) && !p.year:
		p.year, modeChanged = true, true
	case p.previous.Clicked(gtx) && before:
		month = month.AddDate(0, -step, 0)
	case p.next.Clicked(gtx) && after:
		month = month.AddDate(0, step, 0)
	case p.today.Clicked(gtx):
		month = latest
	}
	if p.year {
		if month.Before(earliest) {
			month = earliest
		}
		if month.After(latest) {
			month = latest
		}
	}
	if modeChanged {
		p.current = nil
	}
	retry := p.err != nil && p.request == nil && p.reload.Clicked(gtx)
	if modeChanged || month != p.month || retry {
		p.readMonth(month, p.sunday)
		gtx.Execute(op.InvalidateCmd{})
	}
}

func (p *returnAnalysisPage) monthControls(gtx layout.Context, view ui.View, earliest, latest time.Time) layout.Dimensions {
	l := view.Language
	name, previous, next := l.Text(i18n.DateMonthLayout), i18n.DatePreviousMonth, i18n.DateNextMonth
	if p.year {
		name, previous, next = l.Text(i18n.ReturnYearLayout), i18n.ReturnPreviousYear, i18n.ReturnNextYear
	}
	before, after := p.periodDirections(earliest, latest)
	controls := []layout.Widget{
		returnMonthButton(view, &p.previous, previous, ui.Glyph(lucide.ChevronLeft), before),
		view.Body(ui.TextPageTitle, p.month.Format(name), view.Colors.Ink),
		returnMonthButton(view, &p.next, next, ui.Glyph(lucide.ChevronRight), after),
		func(gtx layout.Context) layout.Dimensions {
			if p.month == latest {
				gtx = gtx.Disabled()
			}
			return view.ButtonOf(&p.today, ui.ButtonSpec{
				Variant: ui.ButtonGhost, Size: ui.ButtonSmall, Title: l.Text(i18n.ReturnToday),
			})(gtx)
		},
	}
	if p.err != nil {
		controls = append(controls, returnMonthButton(view, &p.reload, i18n.HistoryRetry, nil, p.request == nil))
	}
	period := func(gtx layout.Context) layout.Dimensions {
		return (ui.Wrap{Gap: ui.Space8, Middle: true}).Layout(gtx, len(controls), func(gtx layout.Context, index int) layout.Dimensions {
			return controls[index](gtx)
		})
	}
	mode := func(gtx layout.Context) layout.Dimensions {
		return view.TabTrack(gtx, 2, func(gtx layout.Context, index int) layout.Dimensions {
			if index == 0 {
				return view.TabSegment(&p.monthMode, l.Text(i18n.ReturnMonth), !p.year)(gtx)
			}
			return view.TabSegment(&p.yearMode, l.Text(i18n.ReturnYear), p.year)(gtx)
		})
	}
	return analysisDateRow(gtx, period, mode)
}

func returnMonthButton(view ui.View, button *widget.Clickable, label i18n.MessageID, icon ui.Glyph, enabled bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if !enabled {
			gtx = gtx.Disabled()
		}
		view.Focus.Watch(gtx, button)
		text := view.Language.Text(label)
		spec := ui.ButtonSpec{Variant: ui.ButtonOutline, Size: ui.ButtonSmall, Name: text, ShortName: text, Icon: icon}
		if icon == nil {
			spec.Title = text
		}
		return view.ButtonOf(button, spec)(gtx)
	}
}

func (p *returnAnalysisPage) calendarSummary(view ui.View) []ui.ColumnChild {
	l := view.Language
	frame := p.current
	data := frame.summary
	switch {
	case frame.summaryFrom > frame.summaryTo:
		return []ui.ColumnChild{ui.Rigid(emptyState(view, l.Text(i18n.ReturnNoClosedDays)))}
	case !data.Available && data.Summary.MissingValuationDays == 0:
		label := i18n.ReturnNoInvestments
		if len(data.Days) > 0 {
			label = i18n.ReturnInsufficient
		}
		return []ui.ColumnChild{ui.Rigid(emptyState(view, l.Text(label)))}
	}
	dateRange := fmt.Sprintf(l.Text(i18n.ReturnSummaryRange), wealthDay(view, string(frame.summaryFrom)),
		wealthDay(view, string(frame.summaryTo)))
	summary := data.Summary
	return []ui.ColumnChild{
		ui.Rigid(returnValuationLabel(view, i18n.ReturnSummaryValuation, calendarValuation(data))),
		ui.Rigid(func(gtx layout.Context) layout.Dimensions {
			return calendarSummaryCard(gtx, view, summary, dateRange)
		}),
	}
}

func calendarSummaryCard(gtx layout.Context, view ui.View, summary application.ReturnCalendarSummary, dateRange string) layout.Dimensions {
	l := view.Language
	amount, rate := returnSignedMoney(view, summary.ReturnAmount), returnRate(view, summary.ReturnRate)
	amountInk, rateInk := view.Colors.Ink, view.Colors.Ink
	if summary.ReturnAmount != nil {
		amountInk = returnSignInk(view, summary.ReturnAmount.Amount().Sign())
	}
	if summary.ReturnRate != nil {
		rateInk = returnSignInk(view, summary.ReturnRate.Sign())
	}
	header := func(gtx layout.Context) layout.Dimensions {
		parts := [...]layout.Widget{
			view.Body(ui.TextHeading, l.Text(i18n.ReturnSummary), view.Colors.Ink),
			view.Body(ui.TextCaption, dateRange, view.Colors.SecondaryInk),
		}
		return (ui.Wrap{Gap: ui.Space12, Middle: true}).Layout(gtx, len(parts), func(gtx layout.Context, i int) layout.Dimensions {
			return parts[i](gtx)
		})
	}
	figures := func(gtx layout.Context) layout.Dimensions {
		values := [...]struct {
			label  i18n.MessageID
			value  string
			ink    color.NRGBA
			status i18n.MessageID
		}{
			{i18n.ReturnAmount, amount, amountInk, returnAmountStatusLabel(summary.AmountStatus)},
			{i18n.ReturnRate, rate, rateInk, i18n.NoMessage},
			{i18n.ReturnBeginning, returnMoney(view, summary.BeginningInvestedValue), view.Colors.Ink, i18n.NoMessage},
			{i18n.ReturnEnding, returnMoney(view, summary.EndingInvestedValue), view.Colors.Ink, i18n.NoMessage},
		}
		return (ui.Grid{MinColumn: 140, Gap: ui.Space12, MaxColumns: 4, Balanced: true}).Layout(gtx, view, len(values),
			func(gtx layout.Context, view ui.View, i int) layout.Dimensions {
				figure := values[i]
				rows := []ui.ColumnChild{
					ui.Rigid(view.Body(ui.TextCaption, l.Text(figure.label), view.Colors.SecondaryInk)),
					ui.Rigid(summaryFigure(view, ui.TextMetricMD, figure.value, figure.ink)),
				}
				if figure.status != i18n.NoMessage {
					rows = append(rows, ui.Rigid(view.Body(ui.TextCaption, l.Text(figure.status), view.Colors.WarningInk)))
				}
				return (ui.Column{Gap: ui.Space2}).Layout(gtx, rows...)
			})
	}
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return view.Card(gtx, func(gtx layout.Context) layout.Dimensions {
		return (layout.Inset{Top: ui.Space12, Bottom: ui.Space12, Left: ui.Space16, Right: ui.Space16}).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return (ui.Column{Gap: ui.Space8}).Layout(gtx, ui.Rigid(header), ui.Rigid(figures),
				ui.Rigid(returnPeriodCoverage(view, summary.ReturnRate, summary.Coverage, summary.ReturnDayCoverage)))
		})
	})
}

func returnSignInk(view ui.View, sign int) color.NRGBA {
	switch {
	case sign > 0:
		return view.Colors.Success
	case sign < 0:
		return view.Colors.Destructive
	default:
		return view.Colors.Ink
	}
}

var returnWeekdayLabels = [...]i18n.MessageID{i18n.WeekdaySunday, i18n.WeekdayMonday, i18n.WeekdayTuesday,
	i18n.WeekdayWednesday, i18n.WeekdayThursday, i18n.WeekdayFriday, i18n.WeekdaySaturday}

func (p *returnAnalysisPage) monthGrid(gtx layout.Context, view ui.View, today string) layout.Dimensions {
	l := view.Language
	start, count := returnGrid(p.month, p.sunday)
	columns := ui.Grid{MinColumn: 1, MaxColumns: 7, Gap: 4}
	board := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return columns.Layout(gtx, view, 7, func(gtx layout.Context, view ui.View, i int) layout.Dimensions {
			return layout.Center.Layout(gtx, view.Body(ui.TextCaption,
				fmt.Sprintf(l.Text(i18n.ReturnWeekdayLabel), l.Text(returnWeekdayLabels[(int(start.Weekday())+i)%7])), view.Colors.SecondaryInk))
		})
	})}
	board = append(board, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return columns.Layout(gtx, view, count, func(gtx layout.Context, view ui.View, i int) layout.Dimensions {
			return p.dayCell(gtx, view, start.AddDate(0, 0, i), today, &p.cells[i])
		})
	}))
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(5)}.Layout(gtx, board...)
}

func (p *returnAnalysisPage) dayCell(gtx layout.Context, view ui.View, date time.Time, today string, button *widget.Clickable) layout.Dimensions {
	view = view.WithoutTextSelection()
	l := view.Language
	day := date.Format(time.DateOnly)
	data, exists := p.current.days[day]
	title, rate, amount := fmt.Sprint(date.Day()), "", ""
	var coverage string
	amountStatus := i18n.NoMessage
	if date.Month() != p.month.Month() || date.Day() == 1 {
		title = date.Format(l.Text(i18n.ReturnCalendarDayLayout))
	}
	switch {
	case day == today:
		rate = l.Text(i18n.ReturnDayOpen)
	case day < today && exists:
		if data.Available {
			rate = returnRate(view, data.ReturnRate)
			amount = returnSignedMoney(view, data.ReturnAmount)
		} else if data.AmountStatus != application.ReturnAmountUnavailable {
			rate = l.Text(i18n.ReturnNoData)
		}
		if data.Coverage.RatedDays < data.Coverage.TotalDays {
			coverage = fmt.Sprintf(l.Text(i18n.ReturnRateDaysShort), data.Coverage.RatedDays, data.Coverage.TotalDays)
		}
		amountStatus = returnAmountStatusLabel(data.AmountStatus)
	case day < today:
		rate = l.Text(i18n.ReturnNoData)
	default:
		rate = "—"
	}
	nameParts := []string{wealthDay(view, day)}
	for _, part := range []string{rate, amount, coverage, l.Text(amountStatus)} {
		if part != "" {
			nameParts = append(nameParts, part)
		}
	}
	name := strings.Join(nameParts, " · ")
	selection := p.filters.selection
	selected := selection.from != "" && selection.to != "" && day >= selection.from && day <= selection.to
	enabled := day < today && exists && gtx.Enabled()
	palette := view.Colors
	border, fill, ink := palette.Divider, palette.Surface, palette.SecondaryInk
	if data.Available && day < today {
		if data.ReturnAmount != nil {
			rounded := data.ReturnAmount.Amount().RoundBank(int32(domain.CurrencyFractionDigits(data.ReturnAmount.Currency())))
			if !rounded.IsZero() {
				fill = ui.Mix(fill, returnSignInk(view, rounded.Sign()), 0.12)
			}
		}
		if data.ReturnRate != nil {
			ink = returnSignInk(view, data.ReturnRate.Sign())
		}
	}
	if selected || day == today || enabled && button.Hovered() {
		border = ui.Mix(palette.Surface, palette.Accent, 0.5)
	}
	if gtx.Focused(button) {
		border = palette.Accent
	}
	if !enabled {
		gtx = gtx.Disabled()
	} else {
		view.Focus.Watch(gtx, button)
		if p.returnFocus == button {
			p.returnFocus = nil
			gtx.Execute(key.FocusCmd{Tag: button})
		}
		if button.Clicked(gtx) {
			p.openDay(day, button)
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	gtx.Constraints.Min.Y = gtx.Dp(76)
	return accessibility.ButtonWithSelection(gtx, button, name, "", selected, func(gtx layout.Context) layout.Dimensions {
		return button.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			semantic.Button.Add(gtx.Ops)
			semantic.LabelOp(name).Add(gtx.Ops)
			semantic.SelectedOp(selected).Add(gtx.Ops)
			semantic.DescriptionOp(name).Add(gtx.Ops)
			return view.Surface(gtx, ui.SurfaceSpec{Fill: fill, Border: border, Radius: ui.RadiusLG}, func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(ui.Space8).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					dateHeading := view.Body(ui.TextCaption, title, palette.SecondaryInk)
					if day == today {
						dateHeading = func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Spacing: layout.SpaceBetween, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(view.Body(ui.TextCaption, title, palette.SecondaryInk)),
								layout.Rigid(view.Body(ui.TextCaption, l.Text(i18n.ReturnToday), palette.SecondaryInk)),
							)
						}
					}
					rows := []ui.ColumnChild{ui.Rigid(dateHeading)}
					if rate != "" {
						rows = append(rows, ui.Rigid(view.Body(ui.TextCaptionStrong, rate, ink)))
					}
					if coverage != "" {
						rows = append(rows, ui.Rigid(view.Body(ui.TextCaption, coverage, palette.WarningInk)))
					}
					if amount != "" {
						rows = append(rows, ui.Rigid(view.Body(ui.TextCaption, amount, palette.SecondaryInk)))
					}
					if amountStatus != i18n.NoMessage {
						rows = append(rows, ui.Rigid(view.Body(ui.TextCaption, l.Text(amountStatus), palette.WarningInk)))
					}
					return (ui.Column{Gap: ui.Space2}).Layout(gtx, rows...)
				})
			})
		})
	})
}

func (p *returnAnalysisPage) layoutDay(gtx layout.Context, view ui.View) {
	sheet := p.day
	sheet.modal = true
	if sheet.dismissed(gtx) {
		p.closeDay()
		gtx.Execute(op.InvalidateCmd{})
		return
	}
	select {
	case result := <-sheet.request:
		sheet.cancel()
		sheet.request, sheet.err = nil, result.err
		if result.err == nil {
			sheet.value, sheet.hasValue = result.value, true
		}
	default:
	}
	if sheet.err != nil && sheet.retry.Clicked(gtx) {
		p.readDay()
		gtx.Execute(key.FocusCmd{Tag: &sheet.close})
		gtx.Execute(op.InvalidateCmd{})
	}
	hasAction := p.openAssets != nil && sheet.hasValue
	if hasAction && sheet.action.Clicked(gtx) {
		selection := p.filters.selection
		selection.from, selection.to = sheet.date, sheet.date
		p.closeDay()
		p.openAssets(selection, sheet.button)
		gtx.Execute(op.InvalidateCmd{})
		return
	}
	sheet.layoutPanel(gtx, view, wealthDay(view, sheet.date), func(gtx layout.Context, view ui.View) layout.Dimensions {
		if !hasAction {
			return p.dayDetails(gtx, view, sheet)
		}
		// Keep the action adjacent to the evidence when it fits, with a
		// reserved spot below the scrolling list in a compact window.
		gtx.Constraints.Min.Y = 0
		return (layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(ui.Space12)}).Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = 0
				return p.dayDetails(gtx, view, sheet)
			}),
			layout.Rigid(view.ButtonOf(&sheet.action, ui.ButtonSpec{
				Variant: ui.ButtonOutline, Title: view.Language.Text(i18n.AssetOpenDay), Fill: true,
			})),
		)
	}, nil, true)
}

func (p *returnAnalysisPage) dayDetails(gtx layout.Context, view ui.View, sheet *returnDaySheet) layout.Dimensions {
	l := view.Language
	switch {
	case sheet.request != nil:
		return view.Message(l.Text(i18n.ReturnLoading), view.Colors.SecondaryInk)(gtx)
	case sheet.err != nil:
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(ui.Space8)}.Layout(gtx,
			layout.Rigid(view.Message(l.Text(i18n.ReturnFailed), view.Colors.ErrorInk)),
			layout.Rigid(view.Button(&sheet.retry, l.Text(i18n.HistoryRetry))),
		)
	case !sheet.hasValue:
		return emptyState(view, l.Text(i18n.ReturnNoData))(gtx)
	}
	data := sheet.value
	return view.List(&sheet.list).Layout(gtx, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		basis := returnValuationContext{data.Valuation, data.Currency, data.ValuationForced}
		rows := []ui.ColumnChild{ui.Rigid(returnValuationLabel(view, i18n.ReturnDayValuation, basis))}
		amount, label := returnSignedMoney(view, data.ReturnAmount), l.Text(i18n.ReturnAmount)
		rows = append(rows, ui.Rigid(func(gtx layout.Context) layout.Dimensions {
			return semanticRow(gtx, label+" · "+amount, func(gtx layout.Context) layout.Dimensions {
				figures := []ui.ColumnChild{
					ui.Rigid(view.Body(ui.TextCaption, label, view.Colors.SecondaryInk)),
					ui.Rigid(summaryFigure(view, ui.TextMoneyLG, amount, view.Colors.Ink)),
				}
				if status := returnAmountStatusLabel(data.AmountStatus); status != i18n.NoMessage {
					figures = append(figures, ui.Rigid(view.Body(ui.TextCaption, l.Text(status), view.Colors.WarningInk)))
				}
				return (ui.Column{Gap: ui.Space2}).Layout(gtx, figures...)
			})
		}), ui.Rigid(view.Body(ui.TextCaption, l.Text(i18n.ReturnRate)+" · "+returnRate(view, data.ReturnRate), view.Colors.SecondaryInk)))
		if data.Coverage.RatedDays < data.Coverage.TotalDays {
			coverage := fmt.Sprintf(l.Text(i18n.ReturnRateDaysShort), data.Coverage.RatedDays, data.Coverage.TotalDays)
			rows = append(rows, ui.Rigid(view.Body(ui.TextCaption, coverage, view.Colors.WarningInk)))
		}
		if len(data.Composition) > 0 {
			rows = append(rows, ui.Rigid(view.Hairline), ui.Rigid(view.Body(ui.TextLabel, l.Text(i18n.ReturnComposition), view.Colors.Ink)))
			for _, component := range data.Composition {
				label, amount := returnComponentLabel(l, component.Component), returnSignedMoney(view, component.Amount)
				rows = append(rows, ui.Rigid(labeledRow(view, label+" · "+amount, label, amount, view.Colors.Ink)))
			}
		}
		if len(data.Contributors) > 0 {
			rows = append(rows, ui.Rigid(func(gtx layout.Context) layout.Dimensions {
				return p.contributors(gtx, view, data.Contributors)
			}))
		}
		if len(data.Issues) > 0 {
			rows = append(rows, ui.Rigid(returnIssuePanel(view, data.Issues)))
		}
		return (ui.Column{Gap: ui.Space8}).Layout(gtx, rows...)
	})
}

func returnIssuePanel(view ui.View, issues []application.ReturnIssue) layout.Widget {
	palette := view.Colors
	var rows []ui.ColumnChild
	seen := make(map[i18n.MessageID]bool)
	for _, issue := range issues {
		label := returnIssueLabel(issue.MissingReason)
		if !seen[label] {
			seen[label] = true
			text := view.Language.Text(label)
			rows = append(rows, ui.Rigid(func(gtx layout.Context) layout.Dimensions {
				return semanticRow(gtx, text, view.Body(ui.TextCaption, text, palette.WarningInk))
			}))
		}
	}
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return view.Surface(gtx, ui.SurfaceSpec{Fill: ui.Mix(palette.Surface, palette.WarningInk, 0.07),
			Border: ui.Mix(palette.Surface, palette.WarningInk, 0.28)}, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(ui.Space12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return (ui.Column{Gap: ui.Space4}).Layout(gtx, rows...)
			})
		})
	}
}

func returnIssueLabel(reason string) i18n.MessageID {
	switch reason {
	case "funding cash is recorded after the product start":
		return i18n.WealthHistoryFundingGap
	case "missing quote", "instrument price is unavailable", "holding quote is unavailable":
		return i18n.OverviewMissingPrice
	case "an FX rate is unavailable for the activity", "foreign-exchange rate is unavailable", "current foreign-exchange rate is unavailable":
		return i18n.OverviewMissingFX
	case "missing account value or FX rate":
		return i18n.ReturnIssueAccountValueFX
	case "missing instrument price or FX rate":
		return i18n.ReturnIssueInstrumentValueFX
	default:
		return i18n.ReturnInsufficient
	}
}

func analysisBasis(l i18n.Language, valuation domain.Valuation, forced *string) string {
	switch {
	case forced != nil:
		return l.Text(i18n.AnalysisBaseFallback)
	case valuation == domain.ValuationNative:
		return l.Text(i18n.AnalysisNative)
	default:
		return l.Text(i18n.AnalysisBase)
	}
}

func returnValuationLabel(view ui.View, section i18n.MessageID, basis returnValuationContext) layout.Widget {
	l := view.Language
	label := i18n.ReturnBaseAmount
	if basis.valuation == domain.ValuationNative && basis.forced == nil {
		label = i18n.ReturnNativeAmount
	}
	denomination := basis.currency.String()
	if denomination == "" {
		denomination = l.Text(i18n.OverviewNoValue)
	}
	text := fmt.Sprintf(l.Text(section), fmt.Sprintf(l.Text(label), denomination))
	rows := []ui.ColumnChild{ui.Rigid(view.Body(ui.TextCaption, text, view.Colors.SecondaryInk))}
	if basis.forced != nil {
		rows = append(rows, ui.Rigid(view.Body(ui.TextCaption, l.Text(i18n.AnalysisBaseFallback), view.Colors.WarningInk)))
	}
	return func(gtx layout.Context) layout.Dimensions {
		return (ui.Column{Gap: ui.Space2}).Layout(gtx, rows...)
	}
}

func (p *returnAnalysisPage) contributors(gtx layout.Context, view ui.View, values []application.ReturnContributor) layout.Dimensions {
	l := view.Language
	rows := []layout.FlexChild{layout.Rigid(view.Hairline), layout.Rigid(view.Body(ui.TextLabel, l.Text(i18n.ReturnContributors), view.Colors.Ink))}
	for _, value := range values {
		name := p.refs.names[value.Key]
		kind, currency, _ := strings.Cut(value.Key, ":")
		switch {
		case kind == domain.BucketCash && currency == "":
			name = l.Text(i18n.AccountCash)
		case kind == domain.BucketCash:
			name = l.Text(i18n.AccountCash) + " · " + currency
		case name == "":
			name = l.Text(i18n.HistoryInstrumentUnavailable)
		}
		amount := returnSignedMoney(view, value.Amount)
		rows = append(rows, layout.Rigid(labeledRow(view, name+" · "+amount, name, amount, view.Colors.Ink)))
	}
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(ui.Space8)}.Layout(gtx, rows...)
}

func returnComponentLabel(l i18n.Language, component domain.ReturnComponent) string {
	labels := map[domain.ReturnComponent]i18n.MessageID{
		domain.ReturnPriceChange: i18n.ReturnComponentPrice, domain.ReturnFXImpact: i18n.ReturnComponentHoldingFX,
		domain.ReturnFXConversionSpread: i18n.ReturnComponentSpread, domain.ReturnDividendInterest: i18n.RankingDividendInterest,
		domain.ReturnInvestmentFee: i18n.ReturnFee,
	}
	label, ok := labels[component]
	if !ok {
		label = i18n.OverviewEvidenceUnavailable
	}
	return l.Text(label)
}

func returnCoverage(l i18n.Language, core domain.RateCoverage, gaps application.ReturnDayCoverage) string {
	parts := []string{fmt.Sprintf(l.Text(i18n.ReturnCoverage), core.RatedDays, core.TotalDays)}
	if gaps.MissingValuationDays > 0 {
		parts = append(parts, fmt.Sprintf(l.Text(i18n.ReturnMissingValuation), gaps.MissingValuationDays))
	}
	if gaps.AmountWithoutRateDays > 0 {
		parts = append(parts, fmt.Sprintf(l.Text(i18n.ReturnAmountOnly), gaps.AmountWithoutRateDays))
	}
	return strings.Join(parts, " · ")
}

func returnPeriodCoverage(view ui.View, rate *decimal.Decimal, core domain.RateCoverage, gaps application.ReturnDayCoverage) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if core.TotalDays <= 0 {
			return layout.Dimensions{}
		}
		l := view.Language
		label := i18n.ReturnRateDaysLinked
		if rate == nil {
			label = i18n.ReturnRateDaysUnavailable
		}
		rows := []ui.ColumnChild{ui.Rigid(view.Body(ui.TextCaption, fmt.Sprintf(l.Text(label), core.RatedDays, core.TotalDays), view.Colors.SecondaryInk))}
		other := core.TotalDays - core.RatedDays - gaps.MissingValuationDays - gaps.AmountWithoutRateDays
		for _, gap := range [...]struct {
			label i18n.MessageID
			days  int
		}{
			{i18n.ReturnMissingValuation, gaps.MissingValuationDays},
			{i18n.ReturnAmountOnly, gaps.AmountWithoutRateDays},
			{i18n.ReturnOtherCoverageGaps, other},
		} {
			if gap.days > 0 {
				rows = append(rows, ui.Rigid(view.Body(ui.TextCaption, fmt.Sprintf(l.Text(gap.label), gap.days), view.Colors.WarningInk)))
			}
		}
		return (ui.Column{Gap: ui.Space2}).Layout(gtx, rows...)
	}
}

func returnAmountStatusLabel(status string) i18n.MessageID {
	switch status {
	case application.ReturnAmountPartial:
		return i18n.ReturnAmountPartialLabel
	case application.ReturnAmountUnavailable:
		return i18n.ReturnAmountUnavailableLabel
	default:
		return i18n.NoMessage
	}
}

func returnMoney(view ui.View, value *domain.SignedMoney) string {
	if value == nil {
		return view.Language.Text(i18n.OverviewNoValue)
	}
	return valuationMoney(view, domain.MoneyView{Amount: value.CanonicalAmount(), Currency: value.Currency()}, false)
}

func returnSignedMoney(view ui.View, value *domain.SignedMoney) string {
	display := returnMoney(view, value)
	if value != nil && value.Amount().RoundBank(int32(domain.CurrencyFractionDigits(value.Currency()))).IsPositive() {
		return "+" + display
	}
	return display
}

func returnAmountText(view ui.View, value *domain.SignedMoney, status string) string {
	text := returnSignedMoney(view, value)
	if status == application.ReturnAmountPartial {
		return text + " · " + view.Language.Text(i18n.OverviewKnownSubtotal)
	}
	return text
}

// returnTone is the sign that colors a day or summary: the rate when known,
// otherwise the amount.
func returnTone(rate *decimal.Decimal, amount *domain.SignedMoney) int {
	switch {
	case rate != nil:
		return rate.Shift(2).RoundBank(2).Sign()
	case amount != nil:
		return amount.Amount().Sign()
	}
	return 0
}

func returnRate(view ui.View, value *decimal.Decimal) string {
	return returnRatePlaces(view, value, 2)
}

func returnRatePlaces(view ui.View, value *decimal.Decimal, places int32) string {
	if value == nil {
		return view.Language.Text(i18n.OverviewNoValue)
	}
	percentage := value.Shift(2).RoundBank(places)
	if percentage.IsZero() {
		return "0%"
	}
	prefix := ""
	if percentage.IsPositive() {
		prefix = "+"
	}
	return prefix + strings.Replace(percentage.String(), ".", view.DecimalSeparator, 1) + "%"
}
