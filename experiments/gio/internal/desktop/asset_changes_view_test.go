package desktop

import (
	"context"
	"errors"
	"image"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/io/key"
	"github.com/shopspring/decimal"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/settings"
)

func TestAssetDriverSummaryKeepsScopeAndFigures(t *testing.T) {
	rate := decimal.RequireFromString("0.004949009901")
	report := application.AssetChangeResult{Summary: application.AssetChangeSummary{
		BeginningValue: assetTestMoney(t, "40400", "USD"),
		EndingValue:    assetTestMoney(t, "40599.9375", "USD"),
		Change:         assetTestMoney(t, "199.9375", "USD"),
		ChangeRate:     &rate,
	}}
	for _, tc := range []struct {
		scope    domain.ScopeKind
		language i18n.Language
		title    string
		labels   [4]string
	}{
		{domain.ScopeHousehold, i18n.English, "Net Worth Change", [4]string{"Beginning value", "Ending value", "Change", "Period change (%)"}},
		{domain.ScopeAccount, i18n.English, "Account Value Change", [4]string{"Beginning value", "Ending value", "Change", "Period change (%)"}},
		{domain.ScopeInstrument, i18n.SimplifiedChinese, "投资资产变化", [4]string{"期初价值", "期末价值", "变化", "区间变化率"}},
	} {
		t.Run(string(tc.scope), func(t *testing.T) {
			view := ui.View{Theme: ui.NewTheme(), Language: tc.language, Colors: &lightPalette, DecimalSeparator: ".", GroupingSeparator: ","}
			gtx := chartTableContext(650)
			assetDriverSummary(view, report, tc.scope)(gtx)
			var router input.Router
			router.Frame(gtx.Ops)
			assertPageLabel(t, &router, tc.title)
			for _, label := range tc.labels {
				assertPageLabel(t, &router, label)
			}
			for _, figure := range []string{"US$40,400.00", "US$40,599.94", "+US$199.94", "+0.49%"} {
				assertPageLabel(t, &router, figure)
			}
		})
	}
}

func TestAssetTrendSummaryDistinguishesValueChangeFromReturn(t *testing.T) {
	view := ui.View{Theme: ui.NewTheme(), Language: i18n.SimplifiedChinese, Colors: &lightPalette, DecimalSeparator: ".", GroupingSeparator: ","}
	rate := decimal.RequireFromString("0.03")
	totals := application.AssetChangeSummary{
		BeginningValue: assetTestMoney(t, "1000", "USD"),
		EndingValue:    assetTestMoney(t, "1030", "USD"),
		Change:         assetTestMoney(t, "30", "USD"),
		ChangeRate:     &rate,
	}
	for _, tc := range []struct {
		name  string
		width int
		wide  bool
	}{
		{"1280 with expanded sidebar", 1000, true},
		{"900 with collapsed sidebar", 780, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gtx := chartTableContext(tc.width)
			gtx.Constraints.Min.Y = 0
			assetSummary(view, totals, false)(gtx)
			var router input.Router
			router.Frame(gtx.Ops)
			beginning := assertPageLabel(t, &router, "期初价值")
			ending := assertPageLabel(t, &router, "期末价值")
			change := assertPageLabel(t, &router, "变化")
			changeRate := assertPageLabel(t, &router, "区间变化率")
			if beginning.Min.Y != ending.Min.Y || change.Min.Y != changeRate.Min.Y {
				t.Fatalf("trend summary labels do not form complete rows: %v %v %v %v", beginning, ending, change, changeRate)
			}
			if tc.wide && (beginning.Min.Y != change.Min.Y || ending.Max.X > change.Min.X) ||
				!tc.wide && (beginning.Min.Y >= change.Min.Y || beginning.Min.X != change.Min.X || ending.Min.X != changeRate.Min.X) {
				t.Fatalf("wrong trend summary columns: %v %v %v %v", beginning, ending, change, changeRate)
			}
			assertPageLabel(t, &router, "+US$30.00")
			assertPageLabel(t, &router, "+3%")
			assertPageLabel(t, &router, "变化率 =（期末价值 − 期初价值）÷ 期初价值，包含资金进出，不代表投资收益率。")
		})
	}
}

type assetTrendHeaderReader struct {
	calendarFilterReader
	weekResult <-chan struct{}
	summary    application.AssetChangeSummary
}

func (r *assetTrendHeaderReader) AssetTrend(ctx context.Context, q domain.AnalysisQuery, interval application.AssetTrendGranularity, _ application.AssetTrendMetric) (application.AssetTrendResult, error) {
	switch interval {
	case application.TrendWeek:
		select {
		case <-r.weekResult:
			return application.AssetTrendResult{}, errors.New("synthetic trend read failure")
		case <-ctx.Done():
			return application.AssetTrendResult{}, ctx.Err()
		}
	case application.TrendMonth:
		return application.AssetTrendResult{}, nil
	default:
		return application.AssetTrendResult{
			ValueChange:          &r.summary,
			AnalysisAvailability: application.AnalysisAvailability{Available: true},
			Points:               []application.AssetTrendPoint{{Period: q.From, Value: r.summary.BeginningValue}},
		}, nil
	}
}

func TestAssetTrendHeaderPreservesPickerAnchorsAndFocusWhenDataChanges(t *testing.T) {
	weekResult := make(chan struct{})
	reader := &assetTrendHeaderReader{weekResult: weekResult,
		summary: application.AssetChangeSummary{
			BeginningValue: assetTestMoney(t, "1000", "USD"),
			EndingValue:    assetTestMoney(t, "1030", "USD"),
		},
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	now := time.Date(2026, 9, 7, 12, 0, 0, 0, time.UTC)
	page := &assetChangesPage{ctx: ctx, reader: reader, clock: func() time.Time { return now }, invalidate: func() {}}
	t.Cleanup(page.workers.Wait)
	h := newShellHarnessWithPages(t, ledgerPages{assets: page})
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	h.size = image.Pt(900, 600)
	h.frame()
	h.click("Asset changes", false)
	finish := func() {
		for range 3 {
			page.workers.Wait()
			h.frame()
		}
	}
	finish()
	title := assertPageLabel(t, &h.router, "Net worth · USD")
	interval := semanticBounds(t, &h.router, "Granularity", true)
	metric := semanticBounds(t, &h.router, "Metric", true)
	var chartRange image.Rectangle
	var findChartRange func(nodes []input.SemanticNode)
	findChartRange = func(nodes []input.SemanticNode) {
		for _, node := range nodes {
			if node.Desc.Label == "2026-09-01 – 2026-09-06" && node.Desc.Bounds.Min.Y >= interval.Max.Y {
				chartRange = node.Desc.Bounds
			}
			findChartRange(node.Children)
		}
	}
	findChartRange(h.router.AppendSemantics(nil))
	if title.Min.Y >= interval.Max.Y || interval.Min.Y != metric.Min.Y || interval.Max.X >= metric.Min.X ||
		interval.Dx() >= 120 || metric.Dx() >= 240 || chartRange.Empty() {
		t.Fatalf("trend chart title, controls and range do not form a compact header: %v %v %v %v", title, interval, metric, chartRange)
	}
	h.click("Granularity", true)
	interval = semanticBounds(t, &h.router, "Granularity", true)
	if h.shell.overlay.Trigger != &page.interval.Trigger || !h.shell.overlay.Anchor.Overlaps(interval) {
		t.Fatalf("trend menu anchor %v does not overlap %v", h.shell.overlay.Anchor, interval)
	}
	h.press(key.NameEscape)
	h.focused(&page.interval.Trigger)
	selectNextInterval := func(want application.AssetTrendGranularity) {
		t.Helper()
		h.press(key.NameReturn)
		h.focused(&page.interval)
		h.press(key.NameDownArrow)
		h.press(key.NameReturn)
		if page.trendInterval() != want {
			t.Fatalf("selected granularity = %q, want %q", page.trendInterval(), want)
		}
	}
	selectNextInterval(application.TrendWeek)
	assertPageLabel(t, &h.router, "Loading asset changes…")
	semanticBounds(t, &h.router, "Metric", true)
	h.focused(&page.interval.Trigger)
	close(weekResult)
	finish()
	assertPageLabel(t, &h.router, "Could not load asset changes.")
	h.focused(&page.interval.Trigger)
	selectNextInterval(application.TrendMonth)
	finish()
	assertPageLabel(t, &h.router, "No asset changes are available for this period.")
	semanticBounds(t, &h.router, "Metric", true)
	h.focused(&page.interval.Trigger)

	h.click("Categories", false)
	finish()
	category := semanticBounds(t, &h.router, "Category type", true)
	hint := assertPageLabel(t, &h.router, i18n.English.Text(i18n.AssetCategoryHint))
	if category.Dx() > 190 || category.Max.X >= hint.Min.X || hint.Min.Y >= category.Max.Y {
		t.Fatalf("category picker and explanation were laid out separately: %v %v", category, hint)
	}
}

func TestAssetCategoryEmptyHasLocalizedNextStepWithoutAnInventedTotal(t *testing.T) {
	for _, tc := range []struct {
		language i18n.Language
		result   application.CategoriesResult
		title    string
		hint     string
	}{
		{i18n.English, application.CategoriesResult{AnalysisAvailability: application.AnalysisAvailability{Available: true}},
			"No category data for this period.", "Try a different period or category type."},
		{i18n.SimplifiedChinese, application.CategoriesResult{AnalysisAvailability: application.AnalysisAvailability{Available: true}},
			"此期间没有分类数据。", "请尝试其他期间或分类类型。"},
		{i18n.English, application.CategoriesResult{}, "No investment assets are available for this scope.", "Add an investment position or choose another scope."},
		{i18n.English, application.CategoriesResult{Rows: []application.CategoryRow{{Key: "cash"}}},
			"Not enough historical data to calculate returns.", "Try a more recent period."},
	} {
		t.Run(tc.title, func(t *testing.T) {
			view := ui.View{Theme: ui.NewTheme(), Language: tc.language, Colors: &lightPalette}
			gtx := chartTableContext(650)
			ui.Column{}.Layout(gtx, new(assetChangesPage).categoryRows(view, tc.result)...)
			var router input.Router
			router.Frame(gtx.Ops)
			assertPageLabel(t, &router, tc.title)
			assertPageLabel(t, &router, tc.hint)
			if findPageLabel(&router, view.Language.Text(i18n.AssetCategoryTotal)) != nil {
				t.Fatal("empty category includes an invented total")
			}
		})
	}
}

func TestAssetCategoryTotalRendersPlainLocalizedLabelAndMoney(t *testing.T) {
	for _, tc := range []struct {
		language i18n.Language
		label    string
		coverage string
	}{
		{i18n.English, "Total", "One or more asset days are incomplete."},
		{i18n.SimplifiedChinese, "合计", "此期间有部分日期的资产数据不完整。"},
	} {
		for _, figure := range []struct {
			amount   string
			currency domain.CurrencyCode
			display  string
		}{
			{"1234.5678", "USD", "+US$1,234.57"},
			{"-1234.5649", "AUD", "-A$1,234.56"},
		} {
			t.Run(string(tc.language)+"/"+figure.amount, func(t *testing.T) {
				total, err := domain.ParseSignedMoney(figure.amount, figure.currency)
				if err != nil {
					t.Fatal(err)
				}
				view := ui.View{Theme: ui.NewTheme(), Language: tc.language, Colors: &lightPalette, DecimalSeparator: ".", GroupingSeparator: ","}
				page := new(assetChangesPage)
				gtx := chartTableContext(650)
				gtx.Constraints.Min.Y = 0
				result := application.CategoriesResult{Total: &total, AnalysisAvailability: application.AnalysisAvailability{
					Available: true, Status: domain.CompletenessPartial, MissingReason: "one or more asset days are incomplete",
				}}
				ui.Column{}.Layout(gtx, page.categoryRows(view, result)...)
				var router input.Router
				router.Frame(gtx.Ops)
				assertPageLabel(t, &router, tc.label)
				assertPageLabel(t, &router, figure.display)
				assertPageLabel(t, &router, tc.coverage)
				if tc.language.Text(i18n.AssetCategoryTotal) != tc.label || total.CanonicalAmount() != figure.amount {
					t.Fatal("category display changed the translation key or the exact amount")
				}
			})
		}
	}
}

type assetChangesReadFault struct {
	*application.Service
	origin, categories bool
}

func (r *assetChangesReadFault) HistoryOrigin(ctx context.Context) (*domain.HistoryOrigin, error) {
	if r.origin {
		r.origin = false
		return nil, errors.New("synthetic origin read failure")
	}
	return r.Service.HistoryOrigin(ctx)
}

func (r *assetChangesReadFault) Categories(ctx context.Context, query domain.AnalysisQuery, category application.AnalysisCategoryType) (application.CategoriesResult, error) {
	if r.categories {
		r.categories = false
		return application.CategoriesResult{}, errors.New("synthetic categories read failure")
	}
	return r.Service.Categories(ctx, query, category)
}

func TestAssetChangesRetriesBeforeAnySuccessfulResult(t *testing.T) {
	service, _, _, _ := openPortfolioFixture(t, "complete")
	reader := &assetChangesReadFault{Service: service, origin: true, categories: true}
	page := &assetChangesPage{ctx: t.Context(), reader: reader, clock: func() time.Time { return accountTestClock }, invalidate: func() {}}
	t.Cleanup(page.workers.Wait)
	h := newShellHarnessWithPages(t, ledgerPages{assets: page})
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	h.size = image.Pt(1280, 820)
	click := func(label string) {
		t.Helper()
		h.click(label, false)
		for range 4 {
			page.workers.Wait()
			h.frame()
		}
	}
	h.frame()
	click("Asset changes")
	assertPageLabel(t, &h.router, "Could not load asset changes.")
	click("Retry")
	if page.err != nil || page.current == nil || page.current.trend == nil {
		t.Fatal("retry did not load the asset trend after the origin was unavailable")
	}
	click("Categories")
	assertPageLabel(t, &h.router, "Could not load asset changes.")
	click("Retry")
	if page.err != nil || page.current == nil || page.current.categories == nil || page.categoryType() != application.CategorySpending {
		t.Fatal("retry did not load the selected spending category")
	}
}
