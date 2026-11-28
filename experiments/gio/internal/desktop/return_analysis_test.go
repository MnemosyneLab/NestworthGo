package desktop

import (
	"context"
	"errors"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/io/key"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/history"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/infrastructure/sqlite"
	"github.com/waltwang/nestworth-go/internal/settings"
	"github.com/waltwang/nestworth-go/internal/testfixture"
	"github.com/waltwang/nestworth-go/internal/wailsapi/analysis"
)

type retryReturnReads struct {
	*application.Service
	failCalendar, failDay, failDriver bool
}

func (r *retryReturnReads) ReturnCalendar(ctx context.Context, query domain.AnalysisQuery, cursor, granularity string) (application.ReturnCalendarResult, error) {
	if r.failCalendar {
		r.failCalendar = false
		return application.ReturnCalendarResult{}, errors.New("synthetic calendar error")
	}
	return r.Service.ReturnCalendar(ctx, query, cursor, granularity)
}

func (r *retryReturnReads) ReturnDay(ctx context.Context, query domain.AnalysisQuery, date domain.LocalDate) (application.ReturnDayResult, error) {
	if r.failDay {
		r.failDay = false
		return application.ReturnDayResult{}, errors.New("synthetic day error")
	}
	return r.Service.ReturnDay(ctx, query, date)
}

func (r *retryReturnReads) AssetDriverDetail(ctx context.Context, query domain.AnalysisQuery, bucket string) (application.AssetDriverDetailResult, error) {
	if r.failDriver {
		r.failDriver = false
		return application.AssetDriverDetailResult{}, errors.New("synthetic driver error")
	}
	return r.Service.AssetDriverDetail(ctx, query, bucket)
}

func TestReturnAnalysisTabLabelsMatchWails(t *testing.T) {
	for _, tc := range []struct {
		language i18n.Language
		labels   [3]string
	}{
		{i18n.English, [3]string{"Return calendar", "Return trend", "Contribution"}},
		{i18n.SimplifiedChinese, [3]string{"收益日历", "收益趋势", "标的贡献"}},
	} {
		t.Run(string(tc.language), func(t *testing.T) {
			view := ui.View{Theme: ui.NewTheme(), Language: tc.language, Colors: &lightPalette}
			gtx := chartTableContext(650)
			new(returnAnalysisPage).layoutTabs(gtx, view)
			var router input.Router
			router.Frame(gtx.Ops)
			for _, label := range tc.labels {
				assertPageLabel(t, &router, label)
			}
		})
	}
}

func TestReturnAnalysisCalendarAndDayMatchWails(t *testing.T) {
	ctx := t.Context()
	now := time.Date(2026, 2, 1, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	path := filepath.Join(t.TempDir(), "seed.db")
	db, err := sqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	seed := testfixture.NewService(&testfixture.BaselineRepository{Repository: testfixture.Repository(db)})
	testfixture.SetClock(seed, clock)
	if err := seed.CompleteOnboarding(ctx, application.OnboardingInput{
		HouseholdName: "Synthetic Return Calendar", BaseCurrency: "USD", MemberNames: []string{"Sample owner"},
	}); err != nil {
		t.Fatal(err)
	}
	bootstrap, err := seed.Bootstrap(ctx)
	if err != nil {
		t.Fatal(err)
	}
	broker, err := testfixture.CreateAccount(seed, ctx, application.AccountInput{
		Name: "Synthetic broker", AccountType: "brokerage", BalanceSheetRole: "asset",
		TrackingMode: "holdings", DefaultCurrency: "USD", IncludeInNetWorth: true,
		OwnerIDs: []domain.MemberID{bootstrap.Members[0].ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	instrument, err := testfixture.CreateInstrument(seed, ctx, application.InstrumentInput{
		Name: "Synthetic fund", Type: "stock", MarketCode: "US", QuoteCurrency: "USD", QuoteSource: "manual",
	})
	if err != nil {
		t.Fatal(err)
	}
	holding, err := testfixture.CreateHolding(seed, ctx, application.HoldingInput{
		AccountID: broker.Account.ID.String(), InstrumentID: instrument.ID.String(), Quantity: "10",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := seed.AppendManualInstrumentQuote(ctx, instrument.ID, "10", "2026-02-01", false); err != nil {
		t.Fatal(err)
	}
	if _, err := testfixture.CaptureSyntheticOriginWithCosts(seed, ctx, "Asia/Singapore", map[domain.HoldingID]string{holding.ID: "100"}); err != nil {
		t.Fatal(err)
	}
	now = now.AddDate(0, 0, 1)
	if _, err := seed.AppendManualInstrumentQuote(ctx, instrument.ID, "12.5", "2026-02-02", false); err != nil {
		t.Fatal(err)
	}
	now = now.Add(32 * time.Hour) // February 4 in Singapore.
	if err := errors.Join(db.CheckpointWAL(ctx), db.Close()); err != nil {
		t.Fatal(err)
	}
	seedBytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	openCopy := func() (*application.Service, *unavailableOverviewProvider) {
		t.Helper()
		copyPath := filepath.Join(t.TempDir(), "copy.db")
		if err := os.WriteFile(copyPath, seedBytes, 0o600); err != nil {
			t.Fatal(err)
		}
		copyDB, err := sqlite.Open(copyPath)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = copyDB.Close() })
		provider := &unavailableOverviewProvider{}
		s := testfixture.NewService(&testfixture.BaselineRepository{Repository: testfixture.Repository(copyDB)}, application.NewMarketDataRegistry(provider))
		testfixture.SetClock(s, clock)
		return s, provider
	}
	wails, wailsProvider := openCopy()
	adapter := analysis.NewService(wails)
	query := analysis.AnalysisQueryRequest{ScopeKind: "household", From: "2026-02-01", To: "2026-02-03", Valuation: "base", Basis: "investment", IncludeCash: true}
	calendar, err := adapter.ReturnCalendar(ctx, query, "2026-02", "day")
	if err != nil {
		t.Fatal(err)
	}
	wailsDay, err := adapter.ReturnDay(ctx, query, "2026-02-02")
	if err != nil {
		t.Fatal(err)
	}
	if calendar.Summary.ReturnAmount == nil || calendar.Summary.ReturnAmount.Amount != "25" ||
		calendar.Summary.ReturnRate == nil || *calendar.Summary.ReturnRate != "0.25" {
		t.Fatalf("fixture did not produce a USD 25 return at 25 percent: %+v", calendar.Summary)
	}

	gio, gioProvider := openCopy()
	reader := &retryReturnReads{Service: gio, failCalendar: true, failDay: true, failDriver: true}
	page := &returnAnalysisPage{ctx: ctx, reader: reader, clock: clock, invalidate: func() {}}
	assets := &assetChangesPage{ctx: ctx, reader: reader, clock: clock, invalidate: func() {}}
	ledger := newLedgerHistory(ctx, gio, clock, func() {})
	t.Cleanup(page.workers.Wait)
	t.Cleanup(assets.workers.Wait)
	t.Cleanup(ledger.model.Wait)
	t.Cleanup(ledger.reads.workers.Wait)
	h := newShellHarnessWithPages(t, ledgerPages{returns: page, assets: assets, history: ledger})
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	h.frame()
	h.click("Return analysis", false)
	for range 3 {
		page.workers.Wait()
		h.frame()
	}
	assertPageLabel(t, &h.router, "Could not load investment returns.")
	h.click("Retry", false)
	page.workers.Wait()
	h.frame()
	if page.current == nil || page.err != nil {
		t.Fatalf("calendar retry did not load: %v", page.err)
	}
	current := page.current
	got := current.summary.Summary
	if current.summaryFrom != query.From || current.summaryTo != query.To ||
		got.ReturnAmount == nil || got.ReturnAmount.CanonicalAmount() != calendar.Summary.ReturnAmount.Amount ||
		got.ReturnRate == nil || got.ReturnRate.String() != *calendar.Summary.ReturnRate ||
		got.Coverage.RatedDays != calendar.Summary.RatedDays || got.Coverage.TotalDays != calendar.Summary.TotalDays {
		t.Fatalf("Gio summary differs from Wails: %+v and %+v", got, calendar.Summary)
	}
	for _, label := range []string{"Return summary", "2026-02-01 to 2026-02-03", "Summary valuation · Base (USD)",
		"Calendar valuation · Base (USD)", "Return amount", "Return rate", "+25%", "+US$25.00", "Day still open"} {
		assertPageLabel(t, &h.router, label)
	}
	wailsYear, err := adapter.ReturnCalendar(ctx, query, "", "day")
	if err != nil || len(wailsYear.Months) != 1 || wailsYear.Months[0].ReturnAmount == nil {
		t.Fatalf("Wails yearly grouping = %+v, %v", wailsYear.Months, err)
	}
	reader.failCalendar = true
	h.click("Year", false)
	page.workers.Wait()
	h.frame()
	assertPageLabel(t, &h.router, "Could not load investment returns.")
	h.click("Retry", false)
	page.workers.Wait()
	h.frame()
	if !page.year || page.current == nil || len(page.current.yearMonths) != 1 {
		t.Fatalf("yearly read = %+v, %v", page.current, page.err)
	}
	month, refMonth := page.current.yearMonths[0], wailsYear.Months[0]
	if month.Month != refMonth.Month || month.ReturnAmount == nil || month.ReturnAmount.CanonicalAmount() != refMonth.ReturnAmount.Amount ||
		month.ReturnRate == nil || refMonth.ReturnRate == nil || month.ReturnRate.String() != *refMonth.ReturnRate ||
		month.Coverage.RatedDays != refMonth.RatedDays || month.Coverage.TotalDays != refMonth.TotalDays {
		t.Fatalf("yearly month differs: Gio %+v, Wails %+v", month, refMonth)
	}
	h.click("February", false)
	page.workers.Wait()
	h.frame()
	if page.year || page.month.Format("2006-01") != "2026-02" {
		t.Fatal("the year card did not open the selected month")
	}
	h.focused(&page.monthMode)
	h.click("2026-02-02 · +25% · +US$25.00", true)
	page.workers.Wait()
	h.frame()
	assertPageLabel(t, &h.router, "Could not load investment returns.")
	h.focused(&page.day.close)
	h.click("Retry", false)
	page.workers.Wait()
	h.frame()
	day := page.day.value
	if day.ReturnAmount == nil || day.ReturnAmount.CanonicalAmount() != wailsDay.ReturnAmount.Amount ||
		day.ReturnRate == nil || day.ReturnRate.String() != *wailsDay.ReturnRate || len(day.Composition) != len(wailsDay.Composition) ||
		gioProvider.requests != 0 || wailsProvider.requests != 0 {
		t.Fatalf("Gio and Wails day or provider reads differ: %+v and %+v", day, wailsDay)
	}
	assertPageLabel(t, &h.router, "Day valuation · Base (USD)")
	assertPageLabel(t, &h.router, "Return amount · +US$25.00")
	assertPageLabel(t, &h.router, "Price Change · +US$25.00")
	assertPageLabel(t, &h.router, "Synthetic fund · +US$25.00")
	trigger := page.day.button
	h.press(key.NameEscape)
	h.frame()
	h.focused(trigger)
	h.press(key.NameReturn)
	if page.day == nil || page.day.date != "2026-02-02" {
		t.Fatal("keyboard focus did not reopen the same return day")
	}
	h.clickAt(image.Pt(340, 420))
	h.frame()
	if page.day != nil {
		t.Fatal("clicking outside the detail sheet did not dismiss it")
	}
	h.focused(trigger)
	dayQuery := query
	dayQuery.From, dayQuery.To = "2026-02-02", "2026-02-02"
	wailsAssets, err := adapter.AssetChange(ctx, dayQuery)
	if err != nil {
		t.Fatal(err)
	}
	h.press(key.NameReturn)
	page.workers.Wait()
	h.frame()
	h.click("View asset changes for this day", false)
	for range 3 {
		assets.workers.Wait()
		h.frame()
	}
	if h.shell.activeRoute() != assetChangesRoute || assets.state.tab != assetDriversTab ||
		assets.current == nil || assets.current.drivers == nil {
		t.Fatalf("asset driver destination unavailable: %v", assets.err)
	}
	report := assets.current.drivers
	if report.Summary.Change == nil || wailsAssets.Summary.Change == nil ||
		report.Summary.Change.CanonicalAmount() != wailsAssets.Summary.Change.Amount ||
		len(report.Waterfall) != len(wailsAssets.Waterfall) || assets.current.query.From != dayQuery.From ||
		assets.current.query.To != dayQuery.To {
		t.Fatalf("Asset Changes differs from Wails for the linked day: %+v and %+v", report, wailsAssets)
	}
	wailsDriver, err := adapter.AssetDriverDetail(ctx, dayQuery, string(domain.BucketPriceChange))
	if err != nil {
		t.Fatal(err)
	}
	h.router.Source().Execute(key.FocusCmd{Tag: &assets.driverChart})
	h.frame()
	h.focused(&assets.driverChart)
	h.press(key.NameHome)
	h.press(key.NameReturn)
	assets.workers.Wait()
	h.frame()
	assertPageLabel(t, &h.router, "Could not load asset changes.")
	h.click("Retry", false)
	assets.workers.Wait()
	h.frame()
	if assets.driver == nil || assets.driver.row.Bucket != domain.BucketPriceChange || assets.driver.value == nil ||
		len(assets.driver.value.ByInstrument) != 1 || len(wailsDriver.ByInstrument) != 1 ||
		assets.driver.value.ByInstrument[0].Amount.CanonicalAmount() != wailsDriver.ByInstrument[0].Amount.Amount {
		t.Fatal("the contributions chart did not open the Wails-backed Price change detail")
	}
	assertPageLabel(t, &h.router, "Total · +US$25.00")
	assertPageLabel(t, &h.router, "By account")
	wantDriverRanks, err := adapter.Contribution(ctx, dayQuery, string(application.ContributionTotalReturn),
		string(application.ContributionGroupInstrument), string(application.ContributionSortAmountDesc))
	if err != nil {
		t.Fatal(err)
	}
	settleHandoff := func() {
		for range 3 {
			page.workers.Wait()
			assets.workers.Wait()
			h.frame()
		}
	}
	h.click("Open return analysis", false)
	settleHandoff()
	if h.shell.activeRoute() != returnAnalysisRoute || page.tab != returnContributionTab ||
		page.current == nil || page.current.contribution == nil || page.current.query.From != dayQuery.From || page.current.query.To != dayQuery.To {
		t.Fatalf("price driver did not open the exact contribution range: %v", page.err)
	}
	driverRanks := page.current.contribution.Rows
	if len(driverRanks) != 1 || len(wantDriverRanks.Rows) != 1 || driverRanks[0].Key != instrument.ID.String() ||
		driverRanks[0].Key != wantDriverRanks.Rows[0].Key || driverRanks[0].Amount == nil || wantDriverRanks.Rows[0].Amount == nil ||
		driverRanks[0].Amount.CanonicalAmount() != "25" || driverRanks[0].Amount.CanonicalAmount() != wantDriverRanks.Rows[0].Amount.Amount {
		t.Fatalf("price driver contribution does not match Wails: %+v and %+v", driverRanks, wantDriverRanks.Rows)
	}
	h.click("Back", false)
	settleHandoff()
	if h.shell.activeRoute() != assetChangesRoute || assets.state.tab != assetDriversTab {
		t.Fatal("Back lost Change drivers")
	}
	h.focused(&assets.driverChart)
	h.click("Forward", false)
	settleHandoff()
	if h.shell.activeRoute() != returnAnalysisRoute || page.tab != returnContributionTab ||
		page.current == nil || page.current.query.From != dayQuery.From || page.current.query.To != dayQuery.To {
		t.Fatal("Forward lost the contribution visit")
	}
	h.click("Back", false)
	settleHandoff()
	h.focused(&assets.driverChart)
	wailsAssetTrend, err := adapter.AssetTrend(ctx, dayQuery, string(application.TrendDay), string(application.TrendNetWorth))
	if err != nil {
		t.Fatal(err)
	}
	h.click("Asset trend", false)
	assets.workers.Wait()
	h.frame()
	if assets.current == nil || assets.current.trend == nil || len(assets.current.trend.Points) != 1 || len(wailsAssetTrend.Points) != 1 {
		t.Fatalf("the linked day's trend did not load: %v", assets.err)
	}
	point, wailsPoint := assets.current.trend.Points[0], wailsAssetTrend.Points[0]
	if point.Period != wailsPoint.Period || point.Value == nil || wailsPoint.Value == nil || point.Value.CanonicalAmount() != wailsPoint.Value.Amount {
		t.Fatalf("trend point %+v differs from Wails %+v", point, wailsPoint)
	}
	wailsRate, err := adapter.AssetTrend(ctx, dayQuery, string(application.TrendDay), string(application.TrendReturnRate))
	if err != nil {
		t.Fatal(err)
	}
	h.click("Metric", true)
	for range 8 {
		h.press(key.NameDownArrow)
	}
	h.press(key.NameReturn)
	assets.workers.Wait()
	h.frame()
	if assets.trendMetric() != application.TrendReturnRate || assets.current == nil || assets.current.trend == nil ||
		assets.current.trend.Rate == nil || wailsRate.Rate == nil || assets.current.trend.Rate.String() != *wailsRate.Rate {
		t.Fatalf("the linked day's return rate differs from Wails: %v", assets.err)
	}
	h.click("View data table", false)
	h.frame()
	assertPageLabel(t, &h.router, "2026-02-02 · +25% · Complete · Rated days 1/1")
	wailsCategories, err := adapter.Categories(ctx, dayQuery, string(application.CategoryInvestmentReturn))
	if err != nil {
		t.Fatal(err)
	}
	h.click("Categories", false)
	assets.workers.Wait()
	h.frame()
	h.click("Category type", true)
	h.click("Investment Return", false)
	assets.workers.Wait()
	h.frame()
	if assets.current == nil || assets.current.categories == nil || wailsCategories.Total == nil ||
		assets.current.categories.Total == nil || assets.current.categories.Total.CanonicalAmount() != wailsCategories.Total.Amount {
		t.Fatalf("linked day's categories differ from Wails: %v", assets.err)
	}
	h.click("Back", false)
	page.workers.Wait()
	h.frame()
	h.focused(trigger)
	if page.tab != returnCalendarTab || page.month.Format("2006-01") != "2026-02" {
		t.Fatal("Contribution handoff overwrote the original Calendar visit")
	}

	wantTrend, err := adapter.ReturnTrend(ctx, query, string(application.ReturnTrendCumulativeAmount))
	if err != nil {
		t.Fatal(err)
	}
	h.click("Return trend", false)
	page.workers.Wait()
	h.frame()
	if page.err != nil || page.current == nil || page.current.trend == nil {
		t.Fatalf("Gio trend did not load: %v", page.err)
	}
	trend := page.current.trend
	if trend.Amount == nil || wantTrend.Amount == nil || trend.Amount.CanonicalAmount() != wantTrend.Amount.Amount ||
		trend.Rate == nil || wantTrend.Rate == nil || trend.Rate.String() != *wantTrend.Rate ||
		len(trend.Points) != len(wantTrend.Points) {
		t.Fatalf("Gio trend differs from Wails: %+v and %+v", trend, wantTrend)
	}
	wantRanks, err := adapter.Contribution(ctx, query, string(application.ContributionTotalReturn),
		string(application.ContributionGroupInstrument), string(application.ContributionSortAmountDesc))
	if err != nil {
		t.Fatal(err)
	}
	h.click("Contribution", false)
	page.workers.Wait()
	h.frame()
	if page.err != nil || page.current == nil || page.current.contribution == nil {
		t.Fatalf("Gio contribution did not load: %v", page.err)
	}
	ranking := page.current.contribution
	if len(ranking.Rows) != len(wantRanks.Rows) || len(ranking.Rows) == 0 ||
		ranking.Rows[0].Key != wantRanks.Rows[0].Key || ranking.Rows[0].Amount == nil || wantRanks.Rows[0].Amount == nil ||
		ranking.Rows[0].Amount.CanonicalAmount() != wantRanks.Rows[0].Amount.Amount ||
		gioProvider.requests != 0 || wailsProvider.requests != 0 {
		t.Fatalf("Gio and Wails contributions or provider reads differ: %+v and %+v", ranking, wantRanks)
	}
	if ranking.Rows[0].Key != instrument.ID.String() {
		t.Fatalf("expected the fund to appear first, got %+v", ranking.Rows)
	}
	h.size.Y = 1000
	h.frame()
	assertPageLabel(t, &h.router, "Contribution valuation · Base (USD)")
	assertPageLabel(t, &h.router, "These views are independent and are not expected to add up to Total Return.")
	assertPageLabel(t, &h.router, "Ordered by absolute contribution amount")
	assertPageLabel(t, &h.router, "All details")
	h.click("Negative", false)
	assertPageLabel(t, &h.router, "Showing 0 of 1 groups. 1 hidden.")
	assertPageLabel(t, &h.router, "Instrument · Contribution / Return rate")
	assertPageLabel(t, &h.router, "Synthetic fund · +US$25.00 · +25%")
	search := semanticBounds(t, &h.router, "Search contributions", true)
	if search.Dy() > h.metric().Dp(ui.ControlDefault+ui.Space4) || !page.output.ranking.search.Field.Editor.SingleLine {
		t.Fatalf("contribution search is not a compact single-line field: %v", search)
	}
	h.click("Search contributions", true)
	h.router.Queue(key.EditEvent{Text: "No match"})
	h.frame()
	h.frame()
	if findPageLabel(&h.router, "Synthetic fund · +US$25.00 · +25%") != nil {
		t.Fatal("the details list did not respond to search")
	}
	h.router.Queue(key.EditEvent{Range: key.Range{End: len("No match")}, Text: "synthetic"})
	h.frame()
	h.frame()
	assertPageLabel(t, &h.router, "Synthetic fund · +US$25.00 · +25%")
	h.click("Largest impact", false)
	h.click("Display count", true)
	countPicker := semanticBounds(t, &h.router, "Display count", true)
	if h.shell.overlay.Trigger != &page.output.ranking.count.Trigger || !h.shell.overlay.Anchor.Overlaps(countPicker) {
		t.Fatalf("contribution count menu did not open at its trigger: control=%v anchor=%v", countPicker, h.shell.overlay.Anchor)
	}
	h.click("Show 20", false)
	assertPageLabel(t, &h.router, "Showing 1 of 1 groups. 0 hidden.")
	h.click("More filters", false)
	h.click("Currency", true)
	h.router.Queue(key.EditEvent{Text: "USD"})
	h.frame()
	h.click("USD", false)
	page.workers.Wait()
	h.frame()
	h.click("Member", true)
	h.click("Sample owner", false)
	page.workers.Wait()
	h.frame()
	h.click("Asset class", true)
	h.click("Stocks", false)
	page.workers.Wait()
	h.frame()
	h.click("Instrument filter", true)
	h.click(instrument.SelectionLabel(), false)
	page.workers.Wait()
	h.frame()
	itemQuery := query
	currency := "USD"
	itemQuery.Currency = &currency
	member := bootstrap.Members[0].ID.String()
	itemQuery.MemberID = &member
	itemQuery.AssetClass = string(domain.InstrumentStock)
	instrumentID := instrument.ID.String()
	itemQuery.InstrumentID = &instrumentID
	wailsItem, err := adapter.ContributionItem(ctx, itemQuery, string(application.ContributionTotalReturn),
		string(application.ContributionGroupInstrument), instrument.ID.String())
	if err != nil {
		t.Fatal(err)
	}
	h.click("Synthetic fund · +US$25.00 · +25%", false)
	page.workers.Wait()
	h.frame()
	if page.item == nil || page.item.value == nil || page.item.value.Amount == nil || wailsItem.Amount == nil ||
		page.item.value.Amount.CanonicalAmount() != wailsItem.Amount.Amount {
		t.Fatalf("the linked contribution item did not match Wails: %+v", page.item)
	}
	assertPageLabel(t, &h.router, "Ledger activity keeps dates, account, instrument and activity type filters. Currency and asset-class filters do not carry over.")
	assertPageLabel(t, &h.router, "The member filter does not carry over to Ledger activity.")
	rank := page.item.trigger
	h.click("View in Ledger activity", false)
	for range 3 {
		ledger.model.Wait()
		ledger.reads.workers.Wait()
		h.frame()
	}
	wantHistory := history.Filters{From: wailsItem.HistoryHint.From, To: wailsItem.HistoryHint.To,
		Account: domain.AccountID(wailsItem.HistoryHint.AccountID), Instrument: domain.InstrumentID(wailsItem.HistoryHint.InstrumentID)}
	if h.shell.activeRoute() != historyRoute || !ledger.model.Filters().Equal(wantHistory) {
		t.Fatalf("History did not use the Wails hint: got %+v, want %+v", ledger.model.Filters(), wantHistory)
	}
	h.click("Back", false)
	page.workers.Wait()
	h.frame()
	h.focused(rank)
	if page.tab != returnContributionTab || page.output.selectedKey != instrument.ID.String() {
		t.Fatal("Back did not restore Contribution and the selected fund")
	}
	if page.output.ranking.search.Field.Text() != "synthetic" || page.output.ranking.limit != 20 {
		t.Fatal("Back lost the Contribution result controls")
	}
	chart := &page.output.ranking.chart
	h.router.Source().Execute(key.FocusCmd{Tag: chart})
	h.frame()
	h.focused(chart)
	h.press(key.NameHome)
	h.press(key.NameReturn)
	page.workers.Wait()
	h.frame()
	if page.item == nil || page.item.trigger != chart || page.item.key != instrument.ID.String() || page.item.value == nil {
		t.Fatal("the chart selection did not open the matching Contribution detail")
	}
	h.click("View in Ledger activity", false)
	for range 3 {
		ledger.model.Wait()
		ledger.reads.workers.Wait()
		h.frame()
	}
	if h.shell.activeRoute() != historyRoute || !ledger.model.Filters().Equal(wantHistory) {
		t.Fatal("the chart selection changed the supported ledger filters")
	}
	h.click("Back", false)
	page.workers.Wait()
	h.frame()
	h.focused(chart)
	h.press(key.NameReturn)
	page.workers.Wait()
	h.frame()
	if page.item == nil || page.item.key != instrument.ID.String() {
		t.Fatal("Back did not restore the originating chart selection")
	}
	h.press(key.NameEscape)
	h.frame()
	h.focused(chart)
}

func TestReturnCalendarGridUsesWholeWeeks(t *testing.T) {
	month := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		sunday bool
		first  string
		count  int
	}{
		{true, "2026-02-01", 28},
		{false, "2026-01-26", 35},
	} {
		first, count := returnGrid(month, tc.sunday)
		if first.Format(time.DateOnly) != tc.first || count != tc.count {
			t.Errorf("grid with Sunday start %v: got %v with %d days", tc.sunday, first, count)
		}
	}
}

func TestContributionHistoryHintKeepsMultipleActivityKinds(t *testing.T) {
	owner := domain.NewAccountID()
	security := domain.NewInstrumentID()
	hint := application.ContributionHistoryHint{From: "2026-08-01", To: "2026-08-29",
		AccountID: owner.String(), InstrumentID: security.String(),
		Kinds: []string{"sell", "cash_dividend"}}
	got, valid := contributionHistoryFilters(hint)
	want := history.Filters{From: hint.From, To: hint.To, Account: owner, Instrument: security,
		Kinds: []domain.ActivityKind{domain.ActivitySell, domain.ActivityCashDividend}}
	if !valid || !got.Equal(want) {
		t.Fatalf("hint produced %+v, want %+v", got, want)
	}
	hint.Kinds = []string{"price_change"}
	if _, valid := contributionHistoryFilters(hint); valid {
		t.Fatal("a return component was accepted as a ledger activity type")
	}
}

type calendarFilterReader struct {
	account    domain.AccountID
	instrument domain.InstrumentID
	secondary  domain.InstrumentID
	member     domain.MemberID
	lastTrend  domain.AnalysisQuery
	lastRanks  domain.AnalysisQuery
	lastAssets domain.AnalysisQuery
}

func (r *calendarFilterReader) Household(context.Context) (domain.Household, error) {
	return domain.Household{BaseCurrency: "USD"}, nil
}

func (r *calendarFilterReader) HistoryOrigin(context.Context) (*domain.HistoryOrigin, error) {
	return &domain.HistoryOrigin{StartedAt: time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC), Timezone: "UTC"}, nil
}

func (r *calendarFilterReader) ListInstruments(context.Context, bool) ([]domain.Instrument, error) {
	return []domain.Instrument{
		{ID: r.instrument, Name: "Synthetic fund"},
		{ID: r.secondary, Name: "Synthetic treasuries"},
	}, nil
}

func (r *calendarFilterReader) ListAccounts(context.Context, domain.AccountFilter) ([]domain.AccountRecord, error) {
	return []domain.AccountRecord{{Account: domain.Account{ID: r.account, Name: "Synthetic brokerage"}}}, nil
}

func (r *calendarFilterReader) ListMembers(context.Context, bool) ([]domain.Member, error) {
	return []domain.Member{{ID: r.member, Name: "Synthetic owner"}}, nil
}

func (r *calendarFilterReader) ReturnCalendar(_ context.Context, q domain.AnalysisQuery, _, _ string) (application.ReturnCalendarResult, error) {
	return application.ReturnCalendarResult{Days: []application.ReturnDayResult{{Date: q.From}}}, nil
}

func (r *calendarFilterReader) AssetChange(_ context.Context, q domain.AnalysisQuery) (application.AssetChangeResult, error) {
	r.lastAssets = q
	return application.AssetChangeResult{
		AnalysisAvailability: application.AnalysisAvailability{Available: true},
		Groups: []application.AssetChangeGroup{
			{Key: "market", Rows: []application.AssetChangeRow{{Key: "price", Bucket: domain.BucketPriceChange}}},
			{Key: "cash", Rows: []application.AssetChangeRow{{Key: "income", Bucket: domain.BucketIncome}}},
		},
	}, nil
}

func (r *calendarFilterReader) AssetDriverDetail(context.Context, domain.AnalysisQuery, string) (application.AssetDriverDetailResult, error) {
	return application.AssetDriverDetailResult{}, nil
}

func (r *calendarFilterReader) AssetTrend(context.Context, domain.AnalysisQuery, application.AssetTrendGranularity, application.AssetTrendMetric) (application.AssetTrendResult, error) {
	return application.AssetTrendResult{}, nil
}

func (r *calendarFilterReader) Categories(context.Context, domain.AnalysisQuery, application.AnalysisCategoryType) (application.CategoriesResult, error) {
	return application.CategoriesResult{}, nil
}

func (r *calendarFilterReader) CategoryDetail(context.Context, domain.AnalysisQuery, application.AnalysisCategoryType, string) (application.CategoryDetailResult, error) {
	return application.CategoryDetailResult{}, nil
}

func (r *calendarFilterReader) ReturnDay(context.Context, domain.AnalysisQuery, domain.LocalDate) (application.ReturnDayResult, error) {
	return application.ReturnDayResult{}, nil
}

func (r *calendarFilterReader) ReturnTrend(_ context.Context, q domain.AnalysisQuery, display application.ReturnTrendDisplay) (application.ReturnTrendResult, error) {
	r.lastTrend = q
	if display != application.ReturnTrendCumulativeAmount {
		return application.ReturnTrendResult{}, errors.New("unexpected default trend mode")
	}
	return application.ReturnTrendResult{}, nil
}

func (r *calendarFilterReader) Contribution(_ context.Context, q domain.AnalysisQuery, metric application.ContributionReturnType, group application.ContributionGroupBy, sort application.ContributionSort) (application.ContributionResult, error) {
	r.lastRanks = q
	if metric != application.ContributionTotalReturn || group != application.ContributionGroupInstrument || sort != application.ContributionSortAmountDesc {
		return application.ContributionResult{}, errors.New("unexpected default contribution options")
	}
	return application.ContributionResult{}, nil
}

func (r *calendarFilterReader) ContributionItem(context.Context, domain.AnalysisQuery, application.ContributionReturnType, application.ContributionGroupBy, string) (application.ContributionItemResult, error) {
	return application.ContributionItemResult{}, nil
}

func TestReturnAnalysisChineseShortcutAndContributionLabels(t *testing.T) {
	reader := &calendarFilterReader{
		account: domain.NewAccountID(), instrument: domain.NewInstrumentID(),
		secondary: domain.NewInstrumentID(), member: domain.NewMemberID(),
	}
	clock := func() time.Time { return time.Date(2026, 9, 7, 12, 0, 0, 0, time.UTC) }
	p := &returnAnalysisPage{ctx: t.Context(), reader: reader, clock: clock, invalidate: func() {}}
	t.Cleanup(p.workers.Wait)
	h := newShellHarnessWithPages(t, ledgerPages{returns: p})
	h.shell.prefs.saved.Language = settings.LanguageZhCN
	h.frame()
	settle := func() {
		for range 3 {
			p.workers.Wait()
			h.frame()
		}
	}
	h.click("收益分析", false)
	settle()
	for _, label := range []string{"1 天", "最近 1 周", "1 月", "3 月", "6 月", "1 年", "全部历史", "上一周期", "下一周期"} {
		assertPageLabel(t, &h.router, label)
	}
	h.click("标的贡献", false)
	settle()
	h.click("分组方式", true)
	assertPageLabel(t, &h.router, "按投资标的")
	assertPageLabel(t, &h.router, "按资产类别")
	h.press(key.NameEscape)
	h.click("排序", true)
	assertPageLabel(t, &h.router, "贡献金额从高到低")
	assertPageLabel(t, &h.router, "贡献金额从低到高")
	for _, item := range []struct {
		group      application.ContributionGroupBy
		key, label string
	}{
		{application.ContributionGroupAssetClass, "cash", "现金"},
		{application.ContributionGroupAssetClass, "stock", "股票"},
		{application.ContributionGroupAssetClass, "etf", "ETF"},
		{application.ContributionGroupInstrument, "cash:AUD", "现金 · AUD"},
	} {
		if got := p.contributionName(i18n.SimplifiedChinese, item.group, application.ContributionRow{Key: item.key}); got != item.label {
			t.Errorf("contribution label for %q = %q, want %q", item.key, got, item.label)
		}
	}
}

func TestReturnAnalysisTabsKeepWailsMonthAndFilters(t *testing.T) {
	reader := &calendarFilterReader{account: domain.NewAccountID(), instrument: domain.NewInstrumentID(),
		secondary: domain.NewInstrumentID(), member: domain.NewMemberID()}
	now := time.Date(2026, 9, 7, 12, 0, 0, 0, time.UTC)
	p := &returnAnalysisPage{ctx: t.Context(), reader: reader, clock: func() time.Time { return now }, invalidate: func() {}}
	assets := &assetChangesPage{ctx: t.Context(), reader: reader, clock: func() time.Time { return now }, invalidate: func() {}}
	t.Cleanup(p.workers.Wait)
	t.Cleanup(assets.workers.Wait)
	h := newShellHarnessWithPages(t, ledgerPages{returns: p, assets: assets})
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	h.frame()
	h.click("Return analysis", false)
	settle := func() {
		for range 3 {
			p.workers.Wait()
			assets.workers.Wait()
			h.frame()
		}
	}
	settle()
	assertPageLabel(t, &h.router, "Base currency (USD) · Include cash")
	help := i18n.English.Text(i18n.ReturnFilterRounding)
	h.click(help, false)
	h.frame()
	assertPageLabel(t, &h.router, i18n.English.Text(i18n.ReturnFilterRoundingHelp))
	h.press(key.NameEscape)
	h.focused(&p.filters.roundingHelp)
	h.click("Last week", false)
	settle()
	if page := p.filters.selection; page.from != "2026-08-31" || page.to != "2026-09-06" {
		t.Fatalf("last week bounds = %+v", page)
	}
	h.click("Previous period", false)
	settle()
	if page := p.filters.selection; page.from != "2026-08-24" || page.to != "2026-08-30" {
		t.Fatalf("previous week bounds = %+v", page)
	}
	h.click("Next period", false)
	settle()
	if page := p.filters.selection; page.from != "2026-08-31" || page.to != "2026-09-06" {
		t.Fatalf("next week bounds = %+v", page)
	}
	h.click("Portfolio defaults", false)
	settle()
	selectOption := func(field, option string) {
		h.click(field, true)
		h.click(option, false)
		settle()
	}
	selectOption("Scope", "Instrument")
	assertPageLabel(t, &h.router, "Choose an account or instrument for this scope.")
	selectOption("Select scope", "Synthetic fund")
	h.click("More filters", false)
	selectOption("Valuation", "Native currency")
	selectOption("Cash", "Exclude cash")
	selectOption("Account filter", "Synthetic brokerage")
	h.click("Currency", true)
	h.router.Queue(key.EditEvent{Text: "USD"})
	h.frame()
	h.click("USD", false)
	settle()
	selectOption("Asset class", "Stocks")
	selectOption("Member", "Synthetic owner")
	selectOption("Instrument filter", "Synthetic treasuries")
	h.click("More filters", false)
	settle()
	h.click("Previous month", false)
	settle()
	assertPageLabel(t, &h.router, "August 2026")

	want := func(got domain.AnalysisQuery, to domain.LocalDate) {
		t.Helper()
		if got.From != "2026-08-01" || got.To != to ||
			got.Scope != (domain.AnalysisScope{Kind: domain.ScopeInstrument, ID: reader.instrument.String()}) ||
			got.Valuation != domain.ValuationNative || got.IncludeCash ||
			got.Filters.AccountID == nil || *got.Filters.AccountID != reader.account ||
			got.Filters.Currency == nil || *got.Filters.Currency != "USD" ||
			got.Filters.AssetClass != "stock" || got.Filters.MemberID == nil || *got.Filters.MemberID != reader.member ||
			got.Filters.InstrumentID == nil || *got.Filters.InstrumentID != reader.secondary {
			t.Fatalf("historical month and typed filters differ from Wails contract: %+v", got)
		}
	}
	h.click("Return trend", false)
	settle()
	want(reader.lastTrend, "2026-08-31")
	h.click("Return calendar", false)
	settle()
	assertPageLabel(t, &h.router, "August 2026")
	h.click("Contribution", false)
	settle()
	want(reader.lastRanks, "2026-08-31")
	h.click("Return calendar", false)
	settle()
	assertPageLabel(t, &h.router, "August 2026")
	if p.filters.selection.from != "2026-08-01" || p.filters.selection.to != "2026-08-31" {
		t.Fatalf("calendar range not retained on return: %+v", p.filters.selection)
	}
	selection := p.filters.selection
	h.click("2026-08-01 · No return data", true)
	settle()
	trigger := p.day.button
	h.click("View asset changes for this day", false)
	settle()
	if h.shell.activeRoute() != assetChangesRoute || assets.state.tab != assetDriversTab {
		t.Fatal("calendar day did not open Change drivers")
	}
	want(reader.lastAssets, "2026-08-01")
	h.click("Income · Unavailable", false)
	settle()
	if findPageLabel(&h.router, "Open return analysis") != nil {
		t.Fatal("a cash-flow driver offered a Contribution handoff")
	}
	h.press(key.NameEscape)
	h.click("Price Change · Unavailable", false)
	settle()
	h.click("Open return analysis", false)
	settle()
	if h.shell.activeRoute() != returnAnalysisRoute || p.tab != returnContributionTab {
		t.Fatal("a price driver did not open Contribution")
	}
	want(reader.lastRanks, "2026-08-01")
	h.click("Back", false)
	settle()
	h.focused(assets.driverButtons["price"])
	h.click("Back", false)
	settle()
	h.focused(trigger)
	assertPageLabel(t, &h.router, "August 2026")
	if p.filters.selection != selection {
		t.Fatal("returning from Asset Changes did not restore the originating filters")
	}
	h.click("More filters", false)
	h.click("Remove filter · Stocks", false)
	settle()
	withoutClass := selection
	withoutClass.assetClass = ""
	if p.filters.selection != withoutClass {
		t.Fatalf("single chip changed more than the selected asset class: %+v", p.filters.selection)
	}
	h.click("Clear additional filters", false)
	settle()
	if p.filters.selection != selection.clearAdditional() {
		t.Fatalf("clearing additional filters changed the dates, scope or valuation: %+v", p.filters.selection)
	}
	h.focused(&p.filters.more)
}
