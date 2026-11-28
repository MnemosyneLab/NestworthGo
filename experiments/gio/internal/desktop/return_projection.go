package desktop

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/accessibility"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui/charts"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
)

type returnProjectionControls struct {
	display application.ReturnTrendDisplay
	metric  application.ContributionReturnType
	group   application.ContributionGroupBy
	sort    application.ContributionSort

	mode, kind, groupBy, order ui.Select
	list                       widget.List
	ranking                    contributionRanking
	rankButtons                map[string]*widget.Clickable
	selectedKey                string
	trendChart                 charts.LineChart
	trendTable                 chartDataTable
	trendSelection             charts.Selection
	resetTrend                 widget.Clickable
}

func (p *returnProjectionControls) trendDisplay() application.ReturnTrendDisplay {
	if p.display == "" {
		return application.ReturnTrendCumulativeAmount
	}
	return p.display
}

func (p *returnProjectionControls) contributionMetric() application.ContributionReturnType {
	if p.metric == "" {
		return application.ContributionTotalReturn
	}
	return p.metric
}

func (p *returnProjectionControls) contributionGroup() application.ContributionGroupBy {
	if p.group == "" || p.contributionMetric() == application.ContributionRealized &&
		(p.group == application.ContributionGroupCurrency || p.group == application.ContributionGroupAssetClass) {
		return application.ContributionGroupInstrument
	}
	return p.group
}

func (p *returnProjectionControls) contributionSort() application.ContributionSort {
	if p.sort == "" || p.contributionMetric() != application.ContributionTotalReturn &&
		(p.sort == application.ContributionSortRateAsc || p.sort == application.ContributionSortRateDesc) {
		return application.ContributionSortAmountDesc
	}
	return p.sort
}

func (p *returnAnalysisPage) changeProjection() {
	p.current = nil
	p.output.list.Position = layout.Position{}
	p.readMonth(p.month, p.sunday)
}

func (p *returnAnalysisPage) layoutProjection(gtx layout.Context, view ui.View) layout.Dimensions {
	l := view.Language
	gtx.Constraints.Min.Y = 0
	width := gtx.Constraints.Max.X
	options := p.projectionOptions(gtx, view)
	offset := options.Size.Y + gtx.Dp(10)
	if p.err != nil && p.request == nil && p.reload.Clicked(gtx) {
		p.readMonth(p.month, p.sunday)
		gtx.Execute(op.InvalidateCmd{})
	}
	body := ui.Place(gtx, view, image.Pt(0, offset), width, func(gtx layout.Context, view ui.View) layout.Dimensions {
		status := i18n.NoMessage
		switch {
		case !p.filters.selection.ready():
			status = i18n.AnalysisScopeRequired
			if scope := p.filters.selection; scope.from != "" && scope.to != "" && scope.from > scope.to {
				status = i18n.AnalysisInvalidRange
			}
		case p.request != nil:
			status = i18n.ReturnLoading
		case p.err != nil:
			status = i18n.ReturnFailed
		case p.current == nil || p.current.summaryFrom > p.current.summaryTo:
			status = i18n.ReturnNoClosedDays
		}
		var rows []ui.ColumnChild
		contributionIndex := -1
		contributionOrigin := view.Origin
		if status != i18n.NoMessage {
			ink := view.Colors.SecondaryInk
			if status == i18n.ReturnFailed {
				ink = view.Colors.ErrorInk
			}
			rows = append(rows, ui.Rigid(view.Message(l.Text(status), ink)))
			if status == i18n.ReturnFailed {
				rows = append(rows, ui.Rigid(returnMonthButton(view, &p.reload, i18n.HistoryRetry, nil, true)))
				if p.current != nil {
					rows = append(rows, ui.Rigid(view.Body(ui.TextCaption, l.Text(i18n.WealthHistoryRetained), view.Colors.SecondaryInk)))
				}
			}
		}
		if p.current != nil {
			if p.current.trend != nil {
				rows = append(rows, p.trendRows(gtx, view, *p.current.trend, p.current.summaryFrom, p.current.summaryTo)...)
			}
			if data := p.current.contribution; data != nil {
				if data.Available {
					contributionIndex = len(rows)
					rows = append(rows, ui.Fill(func(gtx layout.Context) layout.Dimensions {
						view.Origin = contributionOrigin
						return p.layoutContribution(gtx, view, *data)
					}))
				} else {
					rows = append(rows, ui.Rigid(emptyState(view, l.Text(i18n.RankingUnavailable))))
				}
			}
		}
		return (ui.Column{Gap: 10, MinFill: 310}).LayoutWithOrigins(gtx, view.Origin, func(index int, at image.Point) {
			if index == contributionIndex {
				contributionOrigin = at
			}
		}, rows...)
	})
	return layout.Dimensions{Size: image.Pt(width, offset+body.Size.Y)}
}

func (p *returnAnalysisPage) projectionOptions(gtx layout.Context, view ui.View) layout.Dimensions {
	if p.tab == returnTrendTab {
		return p.trendOptions(gtx, view)
	}
	out, l := &p.output, view.Language
	metrics := []ui.Choice{
		{ID: string(application.ContributionTotalReturn), Label: l.Text(i18n.RankingTotalReturn)},
		{ID: string(application.ContributionRealized), Label: l.Text(i18n.ReturnRealized)},
		{ID: string(application.ContributionDividendInterest), Label: l.Text(i18n.RankingDividendInterest)},
	}
	groups := []ui.Choice{
		{ID: string(application.ContributionGroupInstrument), Label: l.Text(i18n.RankingByInstrument)},
		{ID: string(application.ContributionGroupAccount), Label: l.Text(i18n.RankingByAccount)},
	}
	if out.contributionMetric() != application.ContributionRealized {
		groups = append(groups,
			ui.Choice{ID: string(application.ContributionGroupCurrency), Label: l.Text(i18n.RankingByCurrency)},
			ui.Choice{ID: string(application.ContributionGroupAssetClass), Label: l.Text(i18n.RankingByAssetClass)})
	}
	fields := []analysisFilterField{
		analysisSelect(&out.kind, i18n.ReturnMetric, metrics, string(out.contributionMetric()), false, func(value string) {
			out.metric = application.ContributionReturnType(value)
			out.group, out.sort = out.contributionGroup(), out.contributionSort()
			out.selectedKey = ""
			p.changeProjection()
		}),
		analysisSelect(&out.groupBy, i18n.ReturnGroupBy, groups, string(out.contributionGroup()), false, func(value string) {
			out.group = application.ContributionGroupBy(value)
			out.selectedKey = ""
			p.changeProjection()
		}),
	}
	if p.current == nil || p.current.contribution == nil || !p.current.contribution.Available {
		fields = append(fields, p.contributionSortControl(l))
	}
	return view.Panel(gtx, view.Colors.Divider, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(ui.Space8).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			const fieldWidth, minimumHintWidth = 168, 210
			pad := gtx.Dp(ui.Space8)
			width := gtx.Constraints.Max.X
			view.Origin = view.Origin.Add(image.Pt(pad, pad))
			controlsWidth := min(width, len(fields)*gtx.Dp(fieldWidth)+(len(fields)-1)*pad)
			controls := ui.Place(gtx, view, image.Point{}, controlsWidth, func(gtx layout.Context, view ui.View) layout.Dimensions {
				return (ui.Grid{MinColumn: 152, MaxColumns: len(fields), Gap: ui.Space8, Balanced: true}).Layout(gtx, view, len(fields),
					func(gtx layout.Context, view ui.View, i int) layout.Dimensions { return fields[i](gtx, view) })
			})
			x, y := 0, controls.Size.Y+pad
			if width-controlsWidth-pad >= gtx.Dp(minimumHintWidth) {
				x, y = controlsWidth+pad, pad
			}
			hint := ui.Place(gtx, view, image.Pt(x, y), width-x, func(gtx layout.Context, view ui.View) layout.Dimensions {
				return view.Body(ui.TextCaption, l.Text(i18n.RankingIndependent), view.Colors.SecondaryInk)(gtx)
			})
			return layout.Dimensions{Size: image.Pt(width, max(controls.Size.Y, y+hint.Size.Y))}
		})
	})
}

func (p *returnAnalysisPage) contributionSortControl(l i18n.Language) analysisFilterField {
	out := &p.output
	sorts := []ui.Choice{
		{ID: string(application.ContributionSortAmountDesc), Label: l.Text(i18n.ReturnSortLargest)},
		{ID: string(application.ContributionSortAmountAsc), Label: l.Text(i18n.ReturnSortSmallest)},
	}
	if out.contributionMetric() == application.ContributionTotalReturn {
		sorts = append(sorts,
			ui.Choice{ID: string(application.ContributionSortRateDesc), Label: l.Text(i18n.RankingRateDesc)},
			ui.Choice{ID: string(application.ContributionSortRateAsc), Label: l.Text(i18n.RankingRateAsc)})
	}
	sorts = append(sorts, ui.Choice{ID: string(application.ContributionSortNameAsc), Label: l.Text(i18n.ReturnSortName)})
	return analysisSelect(&out.order, i18n.ReturnSort, sorts, string(out.contributionSort()), false, func(value string) {
		out.sort = application.ContributionSort(value)
		p.changeProjection()
	})
}

func (p *returnAnalysisPage) trendRows(gtx layout.Context, view ui.View, trend application.ReturnTrendResult, from, to domain.LocalDate) []ui.ColumnChild {
	l := view.Language
	if !trend.Available && trend.MissingValuationDays == 0 {
		label := i18n.ReturnNoInvestments
		if len(trend.Points) != 0 {
			label = i18n.ReturnInsufficient
		}
		return []ui.ColumnChild{ui.Rigid(emptyState(view, l.Text(label)))}
	}
	basis := returnValuationContext{p.current.query.Valuation, returnTrendCurrency(trend), trend.ValuationForced}
	rows := []ui.ColumnChild{ui.Rigid(returnTrendSummary(view, trend, basis))}
	if len(trend.Points) != 0 {
		rows = append(rows, ui.Rigid(p.returnTrendChart(view, trend, from, to)))
	}
	if len(trend.Sources) != 0 {
		rows = append(rows, ui.Rigid(returnTrendSources(view, trend.Sources)))
	}
	if p.output.trendDisplay() != application.ReturnTrendCumulativeAmount {
		if p.output.resetTrend.Clicked(gtx) {
			p.output.display = application.ReturnTrendCumulativeAmount
			p.changeProjection()
			gtx.Execute(key.FocusCmd{Tag: &p.output.mode.Trigger})
			gtx.Execute(op.InvalidateCmd{})
		}
		rows = append(rows, ui.Rigid(returnMonthButton(view, &p.output.resetTrend, i18n.ReturnTrendReset, nil, true)))
	}
	return rows
}

func analysisResultList(gtx layout.Context, view ui.View, list *widget.List, title string, count int, row layout.ListElement) layout.Dimensions {
	list.Axis = layout.Vertical
	border := view.Colors.Divider
	if gtx.Focused(list) {
		border = view.Colors.Accent
	}
	return view.Panel(gtx, border, func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		return keyboardList(gtx, view, list, title, count, func(gtx layout.Context, i int) layout.Dimensions {
			// A hairline above every row but the first turns the list into a
			// table without drawing a box per row.
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if i == 0 {
						return layout.Dimensions{}
					}
					return view.Hairline(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 8, Bottom: 8, Left: 14, Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return row(gtx, i)
					})
				}),
			)
		})
	})
}

// pageList is the scrolling body of a page whose rows are cards and sections.
// Unlike analysisResultList it draws no panel of its own: the rows sit on the
// page background, and the list extends into the page's right gutter so its
// scrollbar rests against the window edge, as the Wails page scrollbar does.
// Keyboard focus is shown as an accent outline.
func pageList(gtx layout.Context, view ui.View, list *widget.List, title string, count int, row layout.ListElement) layout.Dimensions {
	return pageListGap(gtx, view, list, title, count, ui.Space16, row)
}

// pageListGap is pageList with a caller-chosen space under each row, for lists
// whose rows join into one card.
func pageListGap(gtx layout.Context, view ui.View, list *widget.List, title string, count int, gap unit.Dp, row layout.ListElement) layout.Dimensions {
	list.Axis = layout.Vertical
	bleed := gtx.Dp(pageInset.Right)
	gtx.Constraints.Max.X += bleed
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	dims := keyboardList(gtx, view, list, title, count, func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Inset{Right: pageInset.Right, Bottom: gap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return row(gtx, i)
		})
	})
	if gtx.Focused(list) {
		ui.StrokeRoundRect(gtx, image.Rectangle{Max: dims.Size}, ui.RadiusXL, 2, ui.WithAlpha(view.Colors.Accent, 0.5))
	}
	return dims
}

// pageListGapWithRowOrigins lays out the same compact page list while
// reporting each visible row's window-relative origin. This keeps overlays
// attached to their trigger when variable-height rows live in a scrolling
// list.
func pageListGapWithRowOrigins(gtx layout.Context, view ui.View, list *widget.List, title string, count int, gap unit.Dp, viewportOrigin image.Point, rowHeights *[]int, setRowOrigin func(image.Point, int, int), row layout.ListElement) layout.Dimensions {
	list.Axis = layout.Vertical
	bleed := gtx.Dp(pageInset.Right)
	gtx.Constraints.Max.X += bleed
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	if len(*rowHeights) != count {
		*rowHeights = make([]int, count)
	}
	first, offset, havePosition := 0, 0, false
	dims := keyboardList(gtx, view, list, title, count, func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Inset{Right: pageInset.Right, Bottom: gap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			if !havePosition {
				first, offset, havePosition = list.Position.First, list.Position.Offset, true
			}
			y := -offset
			if i >= first {
				for row := first; row < i && row < len(*rowHeights); row++ {
					y += (*rowHeights)[row]
				}
			} else {
				for row := i; row < first && row < len(*rowHeights); row++ {
					y -= (*rowHeights)[row]
				}
			}
			if setRowOrigin != nil {
				setRowOrigin(viewportOrigin.Add(image.Pt(0, y)), gtx.Constraints.Max.X, i)
			}
			rowDims := row(gtx, i)
			(*rowHeights)[i] = rowDims.Size.Y + gtx.Dp(gap)
			return rowDims
		})
	})
	if gtx.Focused(list) {
		ui.StrokeRoundRect(gtx, image.Rectangle{Max: dims.Size}, ui.RadiusXL, 2, ui.WithAlpha(view.Colors.Accent, 0.5))
	}
	return dims
}

// keyboardList makes a list a single tab stop that scrolls with the arrow,
// page, Home and End keys.
func keyboardList(gtx layout.Context, view ui.View, list *widget.List, title string, count int, row layout.ListElement) layout.Dimensions {
	view.Focus.Watch(gtx, list)
	event.Op(gtx.Ops, list)
	for _, press := range ui.PressedKeys(gtx, list, key.NameUpArrow, key.NameDownArrow, key.NamePageUp, key.NamePageDown, key.NameHome, key.NameEnd) {
		switch press.Name {
		case key.NameUpArrow:
			list.ScrollBy(-1)
		case key.NameDownArrow:
			list.ScrollBy(1)
		case key.NamePageUp:
			list.ScrollBy(-float32(max(1, list.Position.Count-1)))
		case key.NamePageDown:
			list.ScrollBy(float32(max(1, list.Position.Count-1)))
		case key.NameHome:
			list.ScrollTo(0)
		case key.NameEnd:
			list.ScrollTo(count - 1)
		}
	}
	return accessibility.List(gtx, list, title, func(gtx layout.Context) layout.Dimensions {
		return view.List(list).Layout(gtx, count, row)
	})
}
