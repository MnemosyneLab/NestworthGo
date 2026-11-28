package desktop

import (
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui/charts"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/settings"
)

func TestAssetTrendLineKeepsEmptyPeriodsAndKnownSubtotals(t *testing.T) {
	view := ui.View{Language: i18n.English, DateFormat: settings.DateFormatISO, DecimalSeparator: ".", GroupingSeparator: ",", Colors: &lightPalette}
	q := domain.AnalysisQuery{From: "2026-08-04", To: "2026-08-26"}
	quoteDay := "2026-08-23"
	legacy, err := domain.NewSignedMoney(decimal.NewFromInt(90), "USD")
	if err != nil {
		t.Fatal(err)
	}
	data := application.AssetTrendResult{Points: []application.AssetTrendPoint{
		{Period: "2026-08-03", Value: &legacy},
		{Period: "2026-08-10", Value: &legacy, DisplayValuation: &domain.ValuationAmount{
			Currency: "USD", KnownSubtotal: &domain.MoneyView{Amount: "45.25", Currency: "USD"},
			Quality: domain.ValuationQuality{Availability: domain.ValuationPartial, Coverage: domain.CoverageUnavailable, UnpricedCount: 1}}},
		{Period: "2026-08-24", DisplayValuation: &domain.ValuationAmount{
			Currency: "USD", Total: &domain.MoneyView{Amount: "102.75", Currency: "USD"},
			Quality: domain.ValuationQuality{Availability: domain.ValuationFull, Coverage: domain.CoverageProvisional, OldestMarketDate: &quoteDay}}},
	}}
	spec, missing := assetTrendLine(view, data, q, application.TrendNetWorth, application.TrendWeek)
	points := spec.Series[0].Points
	if len(points) != 4 || missing != 2 || len(spec.Validate()) != 0 || spec.From.Format(time.DateOnly) != q.From || spec.To.Format(time.DateOnly) != q.To {
		t.Fatalf("weekly coverage or viewport changed: %+v", spec)
	}
	if points[0].ID != "2026-08-03" || points[0].Time.Format(time.DateOnly) != q.From || points[0].Value != charts.Num(90) ||
		points[1].Value.Valid() || points[2].ID != "2026-08-17" || points[2].Value.Valid() || !points[3].Provisional || points[3].Value != charts.Num(102.75) {
		t.Fatalf("weekly observations lost the clamped first week, a gap or provisional value: %+v", points)
	}
	table := assetTrendTable(view, spec)
	if len(table.Rows) != 4 || table.Rows[0][0] != "2026-08-03" ||
		!strings.Contains(table.Rows[1][2], "Known net contribution · US$45.25") ||
		!strings.Contains(table.Rows[1][2], "Partial coverage") ||
		table.Rows[3][1] != "US$102.75" || !strings.Contains(table.Rows[3][2], "Provisional · Quote dates 2026-08-23") {
		t.Fatalf("the data table lost evidence: %+v", table)
	}
	months := assetTrendPeriods("2026-02-24", "2026-04-04", application.TrendMonth)
	if len(months) != 3 || months[0].key != "2026-02" || months[0].day.Format(time.DateOnly) != "2026-02-24" || months[2].key != "2026-04" {
		t.Fatalf("month boundaries changed: %+v", months)
	}
}

func TestAssetTrendTableKeepsNaturalPeriodsAndClippedPlotDates(t *testing.T) {
	view := ui.View{Language: i18n.English, DateFormat: settings.DateFormatDayFirst,
		DecimalSeparator: ".", GroupingSeparator: ",", Colors: &lightPalette}
	for _, tc := range []struct {
		interval                   application.AssetTrendGranularity
		from, to, period           string
		wantTableDay, wantChartDay string
	}{
		{application.TrendWeek, "2026-11-01", "2026-11-08", "2026-10-26", "26/10/2026", "01/11/2026"},
		{application.TrendMonth, "2026-11-15", "2026-12-03", "2026-11", "2026-11", "15/11/2026"},
	} {
		t.Run(string(tc.interval), func(t *testing.T) {
			quoteDay := tc.from
			data := application.AssetTrendResult{Points: []application.AssetTrendPoint{{
				Period: tc.period,
				DisplayValuation: &domain.ValuationAmount{
					Total: &domain.MoneyView{Amount: "38422.66", Currency: "USD"},
					Quality: domain.ValuationQuality{Availability: domain.ValuationFull, Coverage: domain.CoverageVerified,
						OldestMarketDate: &quoteDay},
				},
			}}}
			query := domain.AnalysisQuery{From: tc.from, To: tc.to}
			spec, _ := assetTrendLine(view, data, query, application.TrendNetWorth, tc.interval)
			point := spec.Series[0].Points[0]
			spec.Selected = charts.Selection{Series: spec.Series[0].ID, Item: point.ID}
			row := spec.Rows()[0]
			table := assetTrendTable(view, spec)
			if point.Time != spec.From || row.Detail[0] != tc.wantChartDay || table.Rows[0][0] != tc.wantTableDay ||
				!row.Selected || table.Selected != 0 {
				t.Fatalf("chart selection, actual range or natural period changed: point %+v, row %+v, table %+v", point, row, table)
			}
			if table.Rows[0][1] != "US$38,422.66" || table.Rows[0][2] != "Coverage verified · Quote dates "+tc.wantChartDay {
				t.Fatalf("table lost exact money or independent quote date: %+v", table)
			}
			if spec.Label != "Net worth · USD" || table.Columns[1].Title != "Net worth" ||
				!spec.Area || spec.AreaOpacity != 0.10 || spec.MarkerThreshold != 24 {
				t.Fatalf("trend chart lost its unit label or area and marker settings: %+v", spec)
			}
		})
	}
}

func TestAssetTrendLocalizesCoverageForPartialMissingAndZeroAmounts(t *testing.T) {
	view := ui.View{Language: i18n.SimplifiedChinese, DateFormat: settings.DateFormatISO,
		DecimalSeparator: ".", GroupingSeparator: ",", Colors: &lightPalette}
	known, err := domain.NewSignedMoney(decimal.RequireFromString("45.25"), "USD")
	if err != nil {
		t.Fatal(err)
	}
	zero, err := domain.NewSignedMoney(decimal.Zero, "USD")
	if err != nil {
		t.Fatal(err)
	}
	data := application.AssetTrendResult{Points: []application.AssetTrendPoint{
		{Period: "2026-11-01", Value: &known, AnalysisAvailability: application.AnalysisAvailability{
			Available: true, Status: domain.CompletenessPartial, MissingReason: "one or more analysis days are incomplete",
		}},
		{Period: "2026-11-02", AnalysisAvailability: application.AnalysisAvailability{
			Status: domain.CompletenessUnavailable, MissingReason: "no complete analysis inputs are available for this period",
		}},
		{Period: "2026-11-03", Value: &zero, AnalysisAvailability: application.AnalysisAvailability{
			Available: true, Status: domain.CompletenessOK,
		}},
		{Period: "2026-11-04", Value: &known, AnalysisAvailability: application.AnalysisAvailability{
			Available: true, Status: domain.CompletenessPartial, MissingReason: "synthetic future diagnostic",
		}},
	}}
	query := domain.AnalysisQuery{From: "2026-11-01", To: "2026-11-04"}
	spec, missing := assetTrendLine(view, data, query, application.TrendPriceChange, application.TrendDay)
	table, readouts := assetTrendTable(view, spec), spec.Rows()
	if missing != 1 || readouts[0].Missing || !readouts[1].Missing || readouts[2].Missing ||
		spec.Series[0].Points[2].Value != charts.Num(0) {
		t.Fatalf("partial, missing or genuine zero changed plot eligibility: %+v", readouts)
	}
	for i, want := range []struct{ value, coverage string }{
		{"US$45.25", "一个或多个分析日期的信息不完整。"},
		{"不可用", "此期间没有完整的分析输入。"},
		{"US$0.00", "完整"},
		{"US$45.25", "部分覆盖"},
	} {
		if row := table.Rows[i]; row[1] != want.value || !strings.Contains(row[2], want.coverage) {
			t.Fatalf("table row %d = %q; want %s, %s", i, row, want.value, want.coverage)
		}
		if detail := strings.Join(readouts[i].Detail, " · "); !strings.Contains(detail, want.coverage) {
			t.Fatalf("point readout %d lost localized coverage: %s", i, detail)
		}
	}
}

func TestAssetTrendRatesShowMinorityAndMajorityCoverage(t *testing.T) {
	view := ui.View{Language: i18n.SimplifiedChinese, DateFormat: settings.DateFormatISO,
		DecimalSeparator: ".", GroupingSeparator: ",", Colors: &lightPalette}
	for _, tc := range []struct {
		interval                     application.AssetTrendGranularity
		from, to, minority, majority string
	}{
		{application.TrendWeek, "2026-08-07", "2026-08-12", "2026-08-03", "2026-08-10"},
		{application.TrendMonth, "2026-08-29", "2026-09-03", "2026-08", "2026-09"},
	} {
		t.Run(string(tc.interval), func(t *testing.T) {
			// This controlled projection represents the backend's omitted 1/3
			// and geometrically linked (1.10 × 1.20) − 1 at 2/3.
			linked := decimal.RequireFromString("0.32")
			partial := application.AnalysisAvailability{
				Available: true, Status: domain.CompletenessPartial, MissingReason: "rate coverage is partial",
			}
			data := application.AssetTrendResult{Points: []application.AssetTrendPoint{
				{Period: tc.minority, Coverage: domain.RateCoverage{RatedDays: 1, TotalDays: 3}, AnalysisAvailability: partial},
				{Period: tc.majority, Rate: &linked, Coverage: domain.RateCoverage{RatedDays: 2, TotalDays: 3}, AnalysisAvailability: partial},
			}}
			query := domain.AnalysisQuery{From: tc.from, To: tc.to}
			spec, missing := assetTrendLine(view, data, query, application.TrendReturnRate, tc.interval)
			points := spec.Series[0].Points
			if missing != 1 || points[0].Value.Valid() || points[1].Value != charts.Num(0.32) ||
				spec.Label != "收益率" {
				t.Fatalf("omitted or exact linked rate changed: %+v", spec)
			}
			table := assetTrendTable(view, spec)
			for i, want := range []struct{ value, count string }{{"不可用", "1/3"}, {"+32%", "2/3"}} {
				row := table.Rows[i]
				spec.Selected = charts.Selection{Series: spec.Series[0].ID, Item: points[i].ID}
				selected := spec.Rows()[i]
				if row[1] != want.value || !strings.Contains(row[2], "收益率覆盖不完整。") || !strings.Contains(row[2], want.count) ||
					!selected.Selected || !strings.Contains(strings.Join(selected.Detail, " · "), row[2]) {
					t.Fatalf("table and selected date have inconsistent coverage: %q / %+v", row, selected)
				}
			}
		})
	}
}

func TestAssetTrendUsesSignedDebtLevelsAndExactRates(t *testing.T) {
	view := ui.View{Language: i18n.English, DecimalSeparator: ".", GroupingSeparator: ","}
	level := domain.ValuationAmount{Currency: "USD", Total: &domain.MoneyView{Amount: "25.10", Currency: "USD"},
		Quality: domain.ValuationQuality{Availability: domain.ValuationFull}}
	rate := decimal.RequireFromString("0.0525")
	data := application.AssetTrendPoint{DisplayValuation: &level, Rate: &rate, Coverage: domain.RateCoverage{RatedDays: 1, TotalDays: 1}}
	period := assetTrendPeriod{key: "2026-08-04"}
	debt := assetTrendChartPoint(view, application.TrendLiabilities, period, data)
	if debt.Value != charts.Num(-25.1) || debt.Text != "-US$25.10" {
		t.Fatalf("debt level sign changed: %+v", debt)
	}
	point := assetTrendChartPoint(view, application.TrendReturnRate, period, data)
	if point.Value != charts.Num(0.0525) || point.Text != "+5.25%" || len(point.Detail) != 1 || point.Detail[0] != "Rated days 1/1" {
		t.Fatalf("return rate or coverage changed: %+v", point)
	}
	data.Rate = nil
	if gap := assetTrendChartPoint(view, application.TrendReturnRate, period, data); gap.Value.Valid() {
		t.Fatal("the return rate used a valuation as an available percentage")
	}
}
