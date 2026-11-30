package desktop

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"github.com/shopspring/decimal"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/accessibility"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui/charts"
	"github.com/waltwang/nestworth-go/internal/domain"
)

type overviewTrendReader interface {
	NetWorthTrend(context.Context, domain.TrendRange) (domain.NetWorthTrend, error)
}

// overviewTrendOriginReader is the optional history-origin read. Without it
// the window is bounded by an unbounded past, as the Wails card does while the
// origin is unknown.
type overviewTrendOriginReader interface {
	HistoryOrigin(context.Context) (*domain.HistoryOrigin, error)
}

// overviewTrendDefaultPreset is the one-month shortcut, the card's first view.
const overviewTrendDefaultPreset = 2

const overviewTrendNoOrigin = "1970-01-01"

type overviewTrend struct {
	reader       overviewTrendReader
	request      <-chan historyResult[domain.NetWorthTrend]
	cancel       context.CancelFunc
	current      *domain.NetWorthTrend
	err          error
	requested    domain.TrendRange
	stale        bool
	origin       *wealthHistoryOrigin
	originRead   <-chan historyResult[*wealthHistoryOrigin]
	originLoaded bool
	dates        analysisDateShortcuts
	window       analysisDateWindow
	chosen       bool
	// allTime is the explicit All history choice. It is not inferred from
	// whether the visible dates currently cover the whole ledger.
	allTime                   bool
	allQueriedOn              string
	history, gaps, gap, retry widget.Clickable
	dayGaps                   map[string]*widget.Clickable
	chart                     charts.LineChart
	chartPresentation         overviewTrendPresentation
	table                     chartDataTable
	selected                  charts.Selection
}

// invalidate drops the loaded series and the history origin; the ledger may
// have changed under both.
func (t *overviewTrend) invalidate() {
	t.refetch()
	t.originLoaded = false
}

// refetch reads the series again for the selected window.
func (t *overviewTrend) refetch() {
	t.retire()
	t.stale = true
}

// bounds are the first day with history and today. Both are civil days in the
// household's history time zone.
func (t *overviewTrend) bounds(view ui.View, now time.Time) (earliest, latest string) {
	earliest, location := overviewTrendNoOrigin, view.TimeLocation
	if t.origin != nil {
		earliest, location = t.origin.first, t.origin.location
	}
	if location == nil {
		location = time.UTC
	}
	return earliest, now.In(location).Format(time.DateOnly)
}

// selection is the visible window. All history follows the history start and
// today. A range the user chose or paged to stays on those dates. Before any
// choice, the card shows the default month.
func (t *overviewTrend) selection(earliest, latest string) analysisDateWindow {
	if t.allTime {
		return analysisDateWindow{from: earliest, to: latest}
	}
	window := t.window
	if !t.chosen {
		window = analysisPresetRange(overviewTrendDefaultPreset, latest, earliest)
	}
	window.from, window.to = max(window.from, earliest), min(window.to, latest)
	return window
}

// overviewTrendQuery is the trend range read for the current choice. All
// history is the named range, not a date pair that happened to span the ledger.
func overviewTrendQuery(allTime bool, window analysisDateWindow) domain.TrendRange {
	if allTime {
		return domain.TrendAllTime
	}
	return domain.TrendRange(window.from + ":" + window.to)
}

func (t *overviewTrend) retire() {
	if t.cancel != nil {
		t.cancel()
	}
	t.cancel, t.request = nil, nil
}

func (p *overviewPage) leave() {
	p.funds.invalidate()
	if p.upcoming.request != nil || p.upcoming.summary.request != nil {
		p.upcoming.invalidate()
	}
	if p.loading {
		p.refresh()
	}
	if p.trend.request != nil {
		p.trend.invalidate()
	}
	if p.healthScan.request != nil {
		p.healthScan.invalidate()
	}
}

func (p *overviewPage) updateTrend(gtx layout.Context, view ui.View) {
	t := &p.trend
	if p.current == nil || p.current.value.AccountCount == 0 || t.reader == nil {
		t.retire()
		return
	}
	if origin, ok := p.reader.(overviewTrendOriginReader); ok && !t.originLoaded && t.originRead == nil {
		t.originRead = runHistoryRead(&p.workers, p.invalidate, func() (*wealthHistoryOrigin, error) {
			origin, err := origin.HistoryOrigin(p.ctx)
			if err != nil || origin == nil {
				return nil, err
			}
			location, err := time.LoadLocation(origin.Timezone)
			if err != nil {
				return nil, err
			}
			return &wealthHistoryOrigin{first: origin.StartedAt.In(location).Format(time.DateOnly), location: location}, nil
		})
	}
	select {
	case result := <-t.originRead:
		t.originRead, t.originLoaded = nil, true
		if result.err == nil {
			t.origin = result.value
		}
	default:
	}
	select {
	case result := <-t.request:
		t.retire()
		t.err = result.err
		if result.err == nil {
			t.current = &result.value
			t.selected = charts.Selection{}
		}
	default:
	}
	earliest, latest := t.bounds(view, p.clock())
	window := t.selection(earliest, latest)
	want := overviewTrendQuery(t.allTime, window)
	// A later ledger day still uses "all", so compare the civil day as well
	// as the query text.
	dayMoved := t.allTime && t.allQueriedOn != "" && t.allQueriedOn != latest
	if t.requested != want || dayMoved || (t.err != nil && t.retry.Clicked(gtx)) {
		t.refetch()
	}
	if t.request != nil || (!t.stale && (t.current != nil || t.err != nil)) {
		return
	}
	ctx, cancel := context.WithCancel(p.ctx)
	period := want
	t.cancel, t.err, t.stale, t.requested = cancel, nil, false, want
	if t.allTime {
		t.allQueriedOn = latest
	} else {
		t.allQueriedOn = ""
	}
	t.request = runHistoryRead(&p.workers, p.invalidate, func() (domain.NetWorthTrend, error) {
		return t.reader.NetWorthTrend(ctx, period)
	})
}

func overviewTrendTotal(point domain.NetWorthTrendPoint) *domain.MoneyView {
	value := point.DisplayValuation.NetWorth
	if value.Quality.Availability != "" || point.NetWorth == nil || !point.Complete {
		return value.Total
	}
	return &domain.MoneyView{Amount: point.NetWorth.Amount().String(), Currency: point.NetWorth.Currency()}
}

func overviewTrendGaps(trend *domain.NetWorthTrend) (coverage, gaps int, first, last string) {
	for _, point := range trend.Points {
		if point.Current {
			continue
		}
		if first == "" {
			first = point.LocalDate
		}
		last = point.LocalDate
		coverage++
		if overviewTrendTotal(point) == nil {
			gaps++
		}
	}
	return
}

const overviewTrendSeries charts.ID = "overview-net-worth"

// overviewTrendPresentation keeps only the current series. A trend returned by
// the service is an immutable snapshot; refresh replaces the pointer.
type overviewTrendPresentation struct {
	trend  *domain.NetWorthTrend
	format overviewTrendFormat
	spec   charts.LineSpec
}

type overviewTrendFormat struct {
	language                i18n.Language
	date, decimal, grouping string
}

func (p *overviewTrendPresentation) lineSpec(view ui.View, trend *domain.NetWorthTrend) charts.LineSpec {
	format := overviewTrendFormat{view.Language, view.DateFormat, view.DecimalSeparator, view.GroupingSeparator}
	if p.trend != trend || p.format != format {
		p.trend, p.format = trend, format
		// Do not capture the frame's theme, motion, focus or overlay in the
		// formatter closures: they only need presentation preferences.
		p.spec = overviewTrendSpec(ui.View{
			Language: format.language, DateFormat: format.date,
			DecimalSeparator: format.decimal, GroupingSeparator: format.grouping,
		}, trend)
	}
	return p.spec
}

func overviewTrendSpec(view ui.View, trend *domain.NetWorthTrend) charts.LineSpec {
	l := view.Language
	from, _ := ui.ParseCivilDay(trend.StartDate)
	to, _ := ui.ParseCivilDay(trend.EndDate)
	spec := charts.LineSpec{
		Label: l.Text(i18n.OverviewNetWorthTrend), Summary: l.Text(i18n.OverviewTrendBasis),
		From: from, To: to, Height: 245, Area: true,
		FormatTime:  func(day time.Time) string { return ui.FormatDay(day, l, view.DateFormat) },
		FormatValue: func(value float64) string { return chartAxisNumber(view, value) },
		Messages:    charts.Messages{Empty: l.Text(i18n.OverviewTrendEmpty), Missing: l.Text(i18n.OverviewNoValue), Selected: l.Text(i18n.ChartSelected)},
	}
	series := charts.LineSeries{ID: overviewTrendSeries, Name: l.Text(i18n.NetWorth), Points: make([]charts.LinePoint, 0, len(trend.Points))}
	for _, raw := range trend.Points {
		date, ok := ui.ParseCivilDay(raw.LocalDate)
		if !ok {
			continue
		}
		p := charts.LinePoint{ID: charts.ID(raw.LocalDate), Time: date, Provisional: raw.Current ||
			raw.DisplayValuation.NetWorth.Quality.Coverage == domain.CoverageProvisional}
		if value := overviewTrendTotal(raw); value != nil {
			p.Value, p.Text = wealthChartValue(value.Amount, false), valuationMoney(view, *value, false)
		}
		if raw.Current {
			p.Detail = append(p.Detail, l.Text(i18n.OverviewCurrentEstimate))
		}
		if !p.Value.Valid() {
			p.Detail = append(p.Detail, wealthAmount(view, i18n.NetWorth, raw.DisplayValuation.NetWorth))
		}
		if raw.MissingCount > 0 {
			p.Detail = append(p.Detail, fmt.Sprintf(l.Text(i18n.WealthHistoryMissing), raw.MissingCount))
		}
		series.Points = append(series.Points, p)
	}
	spec.Series = []charts.LineSeries{series}
	return spec
}

func (p *overviewPage) overviewTrendCard(gtx layout.Context, view ui.View) layout.Dimensions {
	l, t := view.Language, &p.trend
	header := []layout.FlexChild{layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
		return view.Line(gtx, ui.TextHeading, l.Text(i18n.OverviewNetWorthTrend), view.Colors.Ink)
	})}
	if p.openHistory != nil {
		label := i18n.OverviewOpenWealthHistory
		accessibility.RegisterPageActivate(gtx, &t.history, func() { p.openHistory(true, &t.history); gtx.Execute(op.InvalidateCmd{}) })
		if t.history.Clicked(gtx) {
			p.openHistory(true, &t.history)
			gtx.Execute(op.InvalidateCmd{})
		}
		header = append(header, layout.Rigid(returnMonthButton(view, &t.history, label, nil, true)))
	}
	rows := []ui.ColumnChild{ui.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(ui.Space12)}.Layout(gtx, header...)
	})}
	if t.reader != nil {
		rows = append(rows, p.overviewTrendRows(gtx, view)...)
	}
	return view.CardPadded(gtx, func(gtx layout.Context) layout.Dimensions {
		return (ui.Column{Gap: ui.Space12}).Layout(gtx, rows...)
	})
}

func (p *overviewPage) overviewTrendRows(gtx layout.Context, view ui.View) []ui.ColumnChild {
	l, t := view.Language, &p.trend
	earliest, latest := t.bounds(view, p.clock())
	t.dates.showRange = true
	rows := []ui.ColumnChild{ui.Rigid(func(gtx layout.Context) layout.Dimensions {
		// All history is an explicit choice. A later ledger day can make that
		// window identical to another shortcut, so keep this one highlighted.
		t.dates.pinned = t.allTime
		if t.allTime {
			t.dates.pinnedPreset = analysisAllDates
		}
		return t.dates.layout(gtx, view, t.selection(earliest, latest), earliest, latest, func(window analysisDateWindow) {
			t.allTime = t.dates.chosen == analysisAllDates
			t.window, t.chosen = window, true
			gtx.Execute(op.InvalidateCmd{})
		})
	})}
	switch {
	case t.request != nil:
		rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.OverviewTrendLoading), view.Colors.SecondaryInk)))
	case t.err != nil:
		rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.OverviewTrendLoadFailed), view.Colors.ErrorInk)),
			ui.Rigid(returnMonthButton(view, &t.retry, i18n.HistoryRetry, nil, true)))
		if t.current != nil {
			rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.WealthHistoryRetained), view.Colors.SecondaryInk)))
		}
	}
	trend := t.current
	if trend == nil {
		return rows
	}
	if len(trend.Points) == 0 {
		return append(rows, ui.Rigid(view.Message(l.Text(i18n.OverviewTrendEmpty), view.Colors.SecondaryInk)))
	}
	closed, gaps, from, to := overviewTrendGaps(trend)
	caption := fmt.Sprintf(l.Text(i18n.OverviewTrendCoverage), closed-gaps, closed)
	if closed == 0 {
		caption = l.Text(i18n.OverviewTrendEmpty)
	}
	change, amount := i18n.OverviewTrendChange, trend.Change
	if amount == nil && trend.EstimatedChange != nil {
		change, amount = i18n.OverviewTrendEstimate, trend.EstimatedChange
	}
	changeLabel, changeValue := l.Text(change)+":", returnMoney(view, amount)
	changeFields := [...]layout.Widget{
		view.Body(ui.TextMetricMD, changeLabel, view.Colors.Ink),
		summaryFigure(view, ui.TextMoneyMD, changeValue, view.Colors.Ink),
	}
	rows = append(rows,
		ui.Rigid(view.Message(wealthDay(view, trend.StartDate)+" – "+wealthDay(view, trend.EndDate)+" · "+string(trend.Currency), view.Colors.SecondaryInk)),
		ui.Rigid(func(gtx layout.Context) layout.Dimensions {
			return semanticRow(gtx, changeLabel+" "+changeValue, func(gtx layout.Context) layout.Dimensions {
				return (ui.Wrap{Gap: ui.Space6, Middle: true}).Layout(gtx, len(changeFields), func(gtx layout.Context, i int) layout.Dimensions {
					return changeFields[i](gtx)
				})
			})
		}),
		ui.Rigid(func(gtx layout.Context) layout.Dimensions {
			if gaps == 0 || p.openHealth == nil {
				return view.Message(caption, view.Colors.SecondaryInk)(gtx)
			}
			if t.gaps.Clicked(gtx) {
				p.openHealth(healthFindingFocus{from: from, to: to}, &t.gaps)
				gtx.Execute(op.InvalidateCmd{})
			}
			return layout.W.Layout(gtx, view.ButtonOf(&t.gaps, ui.ButtonSpec{
				Variant: ui.ButtonLink, Size: ui.ButtonSmall, Title: caption,
			}))
		}))
	rows = append(rows, ui.Rigid(analysisLineBody(view, &t.chart, t.chartPresentation.lineSpec(view, trend), &t.selected)))
	for _, point := range trend.Points {
		if charts.ID(point.LocalDate) == t.selected.Item && !point.Current && overviewTrendTotal(point) == nil && p.openHealth != nil {
			if t.gap.Clicked(gtx) {
				p.openHealth(healthFindingFocus{from: point.LocalDate, to: point.LocalDate}, &t.gap)
				gtx.Execute(op.InvalidateCmd{})
			}
			rows = append(rows, ui.Rigid(returnMonthButton(view, &t.gap, i18n.OverviewTrendSelectedGap, nil, true)))
			break
		}
	}
	rows = append(rows, ui.Rigid(t.table.layoutWithActions(view, len(trend.Points), func() charts.Table {
		return overviewTrendTable(view, trend, t.selected)
	}, func(row int) layout.Widget {
		return p.overviewTrendGapAction(gtx, view, trend.Points[row])
	})))
	return rows
}

// overviewTrendTable is the net worth chart's data table, with the columns of
// the Wails net worth card: each day's net worth, assets and liabilities and
// what the valuation covers.
func overviewTrendTable(view ui.View, trend *domain.NetWorthTrend, selected charts.Selection) charts.Table {
	l := view.Language
	table := charts.Table{Columns: []charts.TableColumn{{Title: l.Text(i18n.ChartDate)},
		{Title: l.Text(i18n.NetWorth), Numeric: true}, {Title: l.Text(i18n.Assets), Numeric: true},
		{Title: l.Text(i18n.Liabilities), Numeric: true}, {Title: l.Text(i18n.ChartCoverage), Wrap: true}}, Selected: charts.NoRow}
	amount := func(label i18n.MessageID, value domain.ValuationAmount) string {
		name, display := wealthAmountParts(view, label, value)
		if qualifier := strings.TrimPrefix(strings.TrimPrefix(name, l.Text(label)), " · "); qualifier != "" {
			display += " · " + qualifier
		}
		return display
	}
	for i, point := range trend.Points {
		values := point.DisplayValuation
		table.Rows = append(table.Rows, []string{wealthDay(view, point.LocalDate),
			amount(i18n.NetWorth, values.NetWorth), amount(i18n.Assets, values.Assets),
			amount(i18n.Liabilities, values.Liabilities), overviewTrendCoverage(view, point)})
		if charts.ID(point.LocalDate) == selected.Item {
			table.Selected = i
		}
	}
	return table
}

// overviewTrendGapAction opens Data health on a closed day without a
// valuation, from that day's row of the data table.
func (p *overviewPage) overviewTrendGapAction(gtx layout.Context, view ui.View, point domain.NetWorthTrendPoint) layout.Widget {
	if p.openHealth == nil || point.Current || overviewTrendTotal(point) != nil {
		return nil
	}
	if p.trend.dayGaps == nil {
		p.trend.dayGaps = make(map[string]*widget.Clickable)
	}
	button := portfolioButton(p.trend.dayGaps, point.LocalDate)
	if button.Clicked(gtx) {
		p.openHealth(healthFindingFocus{from: point.LocalDate, to: point.LocalDate}, button)
		gtx.Execute(op.InvalidateCmd{})
	}
	return returnMonthButton(view, button, i18n.OverviewTrendSelectedGap, nil, true)
}

func overviewTrendCoverage(view ui.View, point domain.NetWorthTrendPoint) string {
	l := view.Language
	var parts []string
	if point.Current {
		parts = append(parts, l.Text(i18n.OverviewCurrentEstimate))
	}
	if point.MissingCount > 0 {
		parts = append(parts, fmt.Sprintf(l.Text(i18n.WealthHistoryMissing), point.MissingCount))
	}
	parts = append(parts, trendQuoteCoverage(view, point.DisplayValuation.NetWorth.Quality)...)
	if len(parts) == 0 {
		return "—"
	}
	return strings.Join(parts, " · ")
}

func trendQuoteCoverage(view ui.View, q domain.ValuationQuality) []string {
	l := view.Language
	var parts []string
	if q.OldestMarketDate != nil {
		dates := wealthDay(view, *q.OldestMarketDate)
		if q.NewestMarketDate != nil && *q.NewestMarketDate != *q.OldestMarketDate {
			dates += " – " + wealthDay(view, *q.NewestMarketDate)
		}
		parts = append(parts, fmt.Sprintf(l.Text(i18n.OverviewQuoteDates), dates))
	}
	if q.CarriedCount > 0 || q.StaleCount > 0 {
		parts = append(parts, fmt.Sprintf(l.Text(i18n.WealthHistoryQuoteAge), q.CarriedCount, q.StaleCount))
	}
	return parts
}

// chartAxisNumber labels a value tick as a grouped whole number, as the Wails
// axes do. The amounts, tooltips and tables keep their exact currency text;
// this is display rounding of an axis position only.
func chartAxisNumber(view ui.View, value float64) string {
	// Axis ticks are round values, so two places only keep the fraction of a
	// small scale such as 0.25; whole ticks show no decimals.
	digits := decimal.NewFromFloat(value).Round(2).String()
	digits, negative := strings.CutPrefix(digits, "-")
	digits, fraction, _ := strings.Cut(digits, ".")
	var grouped strings.Builder
	for i, r := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			grouped.WriteString(view.GroupingSeparator)
		}
		grouped.WriteRune(r)
	}
	if fraction != "" {
		separator := view.DecimalSeparator
		if separator == "" {
			separator = "."
		}
		grouped.WriteString(separator)
		grouped.WriteString(fraction)
	}
	if negative && grouped.String() != "0" {
		return "-" + grouped.String()
	}
	return grouped.String()
}
