package desktop

import (
	"fmt"
	"time"

	"gioui.org/layout"
	"github.com/shopspring/decimal"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui/charts"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
)

var assetTrendMetrics = []struct {
	metric application.AssetTrendMetric
	label  i18n.MessageID
}{
	{application.TrendNetWorth, i18n.AssetTrendNetWorth}, {application.TrendAssets, i18n.AssetTrendAssets}, {application.TrendLiabilities, i18n.AssetTrendLiabilities},
	{application.TrendExternalFlow, i18n.AssetExternalFlow}, {application.TrendIncome, i18n.AssetIncome},
	{application.TrendSpending, i18n.AssetSpending}, {application.TrendFees, i18n.AssetFees},
	{application.TrendInvestmentReturn, i18n.AssetTrendInvestmentReturn}, {application.TrendReturnRate, i18n.ReturnRate},
	{application.TrendDividendInterest, i18n.ReturnIncome}, {application.TrendPriceChange, i18n.ReturnPrice},
	{application.TrendFXImpact, i18n.ReturnFX}, {application.TrendFXConversionSpread, i18n.ReturnFXSpread},
	{application.TrendNetChange, i18n.AssetNetChange}, {application.TrendResidual, i18n.AssetResidual},
}

func assetTrendChoices(l i18n.Language) []ui.Choice {
	choices := make([]ui.Choice, len(assetTrendMetrics))
	for i, option := range assetTrendMetrics {
		choices[i] = ui.Choice{ID: string(option.metric), Label: l.Text(option.label)}
	}
	return choices
}

func assetTrendTitle(l i18n.Language, metric application.AssetTrendMetric) string {
	for _, option := range assetTrendMetrics {
		if option.metric == metric {
			return l.Text(option.label)
		}
	}
	return l.Text(i18n.AssetTrend)
}

func assetTrendIsLevel(metric application.AssetTrendMetric) bool {
	return metric == application.TrendNetWorth || metric == application.TrendAssets || metric == application.TrendLiabilities
}

type assetTrendPeriod struct {
	key string
	day time.Time
}

func assetTrendPeriods(from, to domain.LocalDate, interval application.AssetTrendGranularity) []assetTrendPeriod {
	start, validStart := ui.ParseCivilDay(from)
	end, validEnd := ui.ParseCivilDay(to)
	if !validStart || !validEnd || end.Before(start) {
		return nil
	}
	day, months, days := start, 0, 1
	keyLayout := time.DateOnly
	switch interval {
	case application.TrendWeek:
		offset := (int(start.Weekday()) + 6) % 7
		day, days = start.AddDate(0, 0, -offset), 7
	case application.TrendMonth:
		day, months, days = start.AddDate(0, 0, 1-start.Day()), 1, 0
		keyLayout = "2006-01"
	}
	var periods []assetTrendPeriod
	for !day.After(end) {
		plotDay := day
		if plotDay.Before(start) {
			plotDay = start
		}
		periods = append(periods, assetTrendPeriod{key: day.Format(keyLayout), day: plotDay})
		day = day.AddDate(0, months, days)
	}
	return periods
}

func assetTrendLine(view ui.View, trend application.AssetTrendResult, query domain.AnalysisQuery, metric application.AssetTrendMetric, interval application.AssetTrendGranularity) (charts.LineSpec, int) {
	l := view.Language
	label := assetTrendTitle(l, metric)
	series := charts.LineSeries{ID: charts.ID(metric), Name: label, Color: view.Colors.Accent}
	points := make(map[string]application.AssetTrendPoint, len(trend.Points))
	currency := domain.CurrencyCode("")
	if trend.Summary != nil {
		currency = trend.Summary.Currency()
	}
	for _, point := range trend.Points {
		points[point.Period] = point
		if value := point.DisplayValuation; value != nil && currency == "" {
			switch {
			case value.Currency != "":
				currency = value.Currency
			case value.Total != nil:
				currency = value.Total.Currency
			case value.KnownSubtotal != nil:
				currency = value.KnownSubtotal.Currency
			}
		}
		if point.Value != nil && currency == "" {
			currency = point.Value.Currency()
		}
	}
	missing := 0
	for _, period := range assetTrendPeriods(query.From, query.To, interval) {
		point := assetTrendChartPoint(view, metric, period, points[period.key])
		if !point.Value.Valid() {
			missing++
		}
		series.Points = append(series.Points, point)
	}
	start, _ := ui.ParseCivilDay(query.From)
	end, _ := ui.ParseCivilDay(query.To)
	if metric != application.TrendReturnRate && currency != "" {
		label += " · " + string(currency)
	}
	missingLabel := i18n.AssetTrendCoverageUnavailable
	if assetTrendIsLevel(metric) {
		missingLabel = i18n.OverviewNoValue
	}
	return charts.LineSpec{
		Label: label, Summary: l.Text(i18n.AssetTrendChartHelp), Series: []charts.LineSeries{series}, From: start, To: end,
		Area: true, AreaOpacity: 0.10, MarkerThreshold: 24,
		FormatTime: func(day time.Time) string { return ui.FormatDay(day, l, view.DateFormat) },
		FormatValue: func(value float64) string {
			amount := decimal.NewFromFloat(value)
			if metric == application.TrendReturnRate {
				return returnRate(view, &amount)
			}
			return chartAxisNumber(view, value)
		},
		Messages: charts.Messages{Empty: l.Text(i18n.AssetNoData), Missing: l.Text(missingLabel), Selected: l.Text(i18n.ChartSelected)},
	}, missing
}

func assetTrendChartPoint(view ui.View, metric application.AssetTrendMetric, period assetTrendPeriod, value application.AssetTrendPoint) charts.LinePoint {
	l := view.Language
	point := charts.LinePoint{ID: charts.ID(period.key), Time: period.day}
	debts := metric == application.TrendLiabilities
	var money *domain.MoneyView
	if value.Value != nil {
		money = &domain.MoneyView{Currency: value.Value.Currency(), Amount: value.Value.CanonicalAmount()}
	}
	if display := value.DisplayValuation; assetTrendIsLevel(metric) && display != nil && display.Quality.Availability != "" {
		quality := display.Quality
		money, point.Provisional = display.Total, quality.Coverage == domain.CoverageProvisional
		if money == nil && display.KnownSubtotal != nil {
			label := i18n.OverviewKnownSubtotal
			if metric == application.TrendNetWorth {
				label = i18n.OverviewKnownNet
			}
			point.Detail = append(point.Detail, l.Text(label)+" · "+valuationMoney(view, *display.KnownSubtotal, debts))
		}
		switch {
		case quality.Availability == domain.ValuationPartial:
			point.Detail = append(point.Detail, l.Text(i18n.WealthCoveragePartial))
		case point.Provisional:
			point.Detail = append(point.Detail, l.Text(i18n.WealthHistoryProvisional))
		case quality.Availability == domain.ValuationFull && (quality.CarriedCount > 0 || quality.Coverage == domain.CoverageUnavailable):
			point.Detail = append(point.Detail, l.Text(i18n.WealthCoverageEstimated))
		case quality.Coverage == domain.CoverageVerified:
			point.Detail = append(point.Detail, l.Text(i18n.WealthCoverageComplete))
		}
		if quality.UnpricedCount > 0 {
			point.Detail = append(point.Detail, fmt.Sprintf(l.Text(i18n.WealthHistoryMissing), quality.UnpricedCount))
		}
		point.Detail = append(point.Detail, trendQuoteCoverage(view, quality)...)
	} else if status := assetTrendCoverageCopy(value.AnalysisAvailability); status != i18n.NoMessage {
		point.Detail = append(point.Detail, l.Text(status))
	}
	switch {
	case metric == application.TrendReturnRate:
		if value.Rate != nil {
			point.Value, point.Text = charts.Num(value.Rate.InexactFloat64()), returnRate(view, value.Rate)
		}
		if value.Coverage.TotalDays > 0 {
			point.Detail = append(point.Detail, returnCoverage(l, value.Coverage, application.ReturnDayCoverage{}))
		}
	case money != nil:
		if amount, err := decimal.NewFromString(money.Amount); err == nil {
			if debts && amount.IsPositive() {
				amount = amount.Neg()
			}
			point.Value, point.Text = charts.Num(amount.InexactFloat64()), valuationMoney(view, *money, debts)
		}
	}
	if !point.Value.Valid() {
		point.Detail = append(point.Detail, l.Text(i18n.AssetTrendMissingValue))
	}
	return point
}

func assetTrendCoverageCopy(availability application.AnalysisAvailability) i18n.MessageID {
	switch availability.MissingReason {
	case "one or more analysis days are incomplete":
		return i18n.AssetTrendAnalysisDaysIncomplete
	case "no complete analysis inputs are available for this period":
		return i18n.AssetTrendInputsUnavailable
	case "rate coverage is partial":
		return i18n.AssetTrendRatePartial
	case "valuation available; return pending":
		return i18n.AssetTrendValuationReturnPending
	}
	switch availability.Status {
	case domain.CompletenessOK:
		return i18n.AssetTrendCoverageComplete
	case domain.CompletenessPartial:
		return i18n.AssetPartialCoverage
	case domain.CompletenessUnavailable:
		return i18n.AssetTrendCoverageUnavailable
	default:
		return i18n.NoMessage
	}
}

func assetTrendTable(view ui.View, spec charts.LineSpec) charts.Table {
	table := spec.Table(chartTableLabels(view.Language, i18n.ChartCoverage))
	// The single series is ordered by period. Its plotted dates may be clipped
	// to the query range, but each table row describes its natural period.
	for i, point := range spec.Series[0].Points {
		table.Rows[i][0] = wealthDay(view, string(point.ID))
	}
	return table
}

func (p *assetChangesPage) assetTrendRows(view ui.View, data application.AssetTrendResult, query domain.AnalysisQuery) []ui.ColumnChild {
	l := view.Language
	metric := p.trendMetric()
	var rows []ui.ColumnChild
	if data.ValueChange != nil {
		rows = append(rows, ui.Rigid(assetSummary(view, *data.ValueChange, metric == application.TrendLiabilities)))
	}
	rows = append(rows, ui.Rigid(func(gtx layout.Context) layout.Dimensions { return p.options(gtx, view) }))
	if data.ValuationForced != nil {
		rows = append(rows, ui.Rigid(assetValuationWarning(view)))
	}
	switch {
	case data.Status == domain.CompletenessPartial:
		rows = append(rows, ui.Rigid(func(gtx layout.Context) layout.Dimensions {
			return view.Badge(gtx, ui.BadgeWarning, l.Text(i18n.AssetPartialCoverage))
		}))
		if data.MissingReason != "" {
			rows = append(rows, ui.Rigid(view.Message(l.Text(assetCoverageCopy(data.MissingReason)), view.Colors.WarningInk)))
		}
	case !data.Available:
		rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.AssetNoData), view.Colors.SecondaryInk)))
	}
	if len(data.Points) == 0 && data.ValueChange == nil {
		return rows
	}
	spec, missing := assetTrendLine(view, data, query, metric, p.trendInterval())
	if missing > 0 {
		rows = append(rows, ui.Rigid(view.Message(fmt.Sprintf(l.Text(i18n.AssetTrendMissingPeriods), missing), view.Colors.SecondaryInk)))
		if metric != application.TrendReturnRate && p.openHealth != nil {
			rows = append(rows, ui.Rigid(p.assetCoverageLink(view, query)))
		}
	}
	rows = append(rows, ui.Rigid(analysisLineCardTable(view, &p.trendChart, spec, &p.trendSelected, &p.trendTable, lineTableItems(spec), func(current charts.LineSpec) charts.Table {
		return assetTrendTable(view, current)
	})))
	if data.ValueChange == nil {
		value := returnMoney(view, data.Summary)
		if metric == application.TrendReturnRate {
			value = returnRate(view, data.Rate)
			rows = append(rows, ui.Rigid(view.Message(returnCoverage(l, data.Coverage, data.ReturnDayCoverage), view.Colors.SecondaryInk)))
		}
		rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.AssetTrendPeriodValue)+" · "+value, view.Colors.Ink)))
	}
	return rows
}
