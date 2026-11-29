package desktop

import (
	"context"
	"image"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/io/key"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/infrastructure/sqlite"
	"github.com/waltwang/nestworth-go/internal/settings"
	"github.com/waltwang/nestworth-go/internal/testfixture"
)

type countedHealthReport struct {
	data  application.MarketDataHealthReport
	scans atomic.Int32
}

func (r *countedHealthReport) ScanMarketDataHealth(context.Context) (application.MarketDataHealthReport, error) {
	r.scans.Add(1)
	return r.data, nil
}

func TestDataHealthManualFindingReturnsWithoutRescanUntilSave(t *testing.T) {
	ctx := t.Context()
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "focused-manual.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	service := testfixture.NewService(&testfixture.BaselineRepository{Repository: testfixture.Repository(db)})
	clock := func() time.Time { return time.Date(2026, 11, 25, 8, 0, 0, 0, time.UTC) }
	testfixture.SetClock(service, clock)
	if err := service.CompleteOnboarding(ctx, application.OnboardingInput{HouseholdName: "Synthetic focused manual quote", BaseCurrency: "USD", MemberNames: []string{"Sample owner"}}); err != nil {
		t.Fatal(err)
	}
	asset, err := testfixture.CreateInstrument(service, ctx, application.InstrumentInput{Name: "Synthetic missing price", Type: "etf", QuoteCurrency: "USD", QuoteSource: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	price := application.HealthIssue{ID: "price", Kind: application.HealthKindMissingManualPrice, Action: application.HealthActionManualEntry,
		InstrumentID: asset.ID.String(), Label: asset.Name, RangeStart: "2026-11-10", RangeEnd: "2026-11-24"}
	rate := application.HealthIssue{ID: "rate", Kind: application.HealthKindMissingManualFX, Action: application.HealthActionManualEntry,
		CurrencyA: "JPY", CurrencyB: "USD", Label: "Synthetic exchange rate"}
	reader := &countedHealthReport{data: application.MarketDataHealthReport{Issues: []application.HealthIssue{price, rate}}}
	market := &marketDataPage{ctx: ctx, reader: service, invalidate: func() {}, manual: marketManualQuotes{service: service, clock: clock}}
	health := &dataHealthPage{ctx: ctx, reader: reader, invalidate: func() {}}
	t.Cleanup(market.workers.Wait)
	t.Cleanup(health.workers.Wait)
	h := newShellHarnessWithPages(t, ledgerPages{marketData: market, dataHealth: health})
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	h.size = image.Pt(700, 480)
	h.frame()

	for _, tt := range []struct {
		issue  application.HealthIssue
		target marketManualTarget
	}{
		{price, marketManualTarget{instrumentID: asset.ID, date: "2026-11-22"}},
		{rate, marketManualTarget{base: "JPY", quote: "USD"}},
	} {
		focus := healthFindingFocus{id: tt.issue.ID, label: tt.issue.Label, from: "2026-11-22", to: "2026-11-24"}
		h.shell.pendingNavigation = &navigationRequest{target: navigationTarget{route: dataHealthRoute, health: focus}}
		h.frame()
		health.workers.Wait()
		h.frame()
		visit, report, scans := h.shell.trail.current().id, health.report, reader.scans.Load()
		back := semanticBounds(t, &h.router, "Back", false)
		h.click("Add manual quote", false)
		market.workers.Wait()
		h.frame()
		if draft := market.manual.draft; draft == nil || draft.target != tt.target || !draft.available() {
			t.Fatalf("%s opened %+v, want %+v", tt.issue.ID, draft, tt.target)
		}
		finding := market.manual.draft.finding
		if finding.id != tt.issue.ID || finding.kind != tt.issue.Kind {
			t.Fatalf("manual form lost its finding: %+v", finding)
		}
		if tt.issue.ID == "price" {
			assertPageLabel(t, &h.router, "Finding window · 2026-11-22 – 2026-11-24")
		}
		checkRetained := func() {
			t.Helper()
			if market.manual.draft != nil || health.focus != focus || h.shell.trail.current().id != visit || health.report != report || reader.scans.Load() != scans {
				t.Fatal("closing the quote form replaced or rechecked the focused finding")
			}
			h.focused(health.issueActions[tt.issue.ID])
		}
		market.manual.draft.amount.Editor.SetText("12.34")
		h.press(key.NameEscape)
		h.frame()
		checkRetained()
		h.press(key.NameReturn)
		market.workers.Wait()
		h.frame()
		// The toolbar is behind the modal. Back first dismisses the modal.
		h.clickAt(back.Min.Add(back.Max).Div(2))
		h.frame()
		checkRetained()
	}

	if q, err := service.CurrentInstrumentQuote(ctx, asset.ID); err != nil || q != nil {
		t.Fatalf("cancel saved a price = %+v, %v", q, err)
	}
	scans := reader.scans.Load()
	h.press(key.NameReturn)
	market.workers.Wait()
	h.frame()
	market.manual.draft.amount.Editor.SetText("0.0067")
	h.frame()
	h.click("Save manual FX quote", false)
	market.workers.Wait()
	h.frame()
	health.workers.Wait()
	h.frame()
	if reader.scans.Load() != scans+1 || market.manual.draft != nil || !health.manualSaved.saved() {
		t.Fatal("a saved FX quote did not recheck precisely once")
	}
	h.focused(health.issueActions[rate.ID])
}

func TestDataHealthViewGapKeepsPairDatesAndReturnsToTrigger(t *testing.T) {
	service, _, _, _ := openPortfolioFixture(t, "partial")
	issue := application.HealthIssue{
		ID: "missing-sgd", Kind: application.HealthKindMissingManualFX, Action: application.HealthActionManualEntry,
		CurrencyA: "SGD", CurrencyB: "AUD", Reason: "opening_anchor_missing",
		RangeStart: "2026-10-10", RangeEnd: "2026-11-28",
	}
	reader := &countedHealthReport{data: application.MarketDataHealthReport{Issues: []application.HealthIssue{
		issue,
		{ID: "missing-usd", Kind: issue.Kind, Action: issue.Action, CurrencyA: "AUD", CurrencyB: "USD",
			RangeStart: issue.RangeStart, RangeEnd: issue.RangeEnd},
	}}}
	clock := func() time.Time { return time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC) }
	market := &marketDataPage{ctx: t.Context(), reader: service, invalidate: func() {},
		manual: marketManualQuotes{service: service, clock: clock}, quoteHistoryReader: service, quoteHistoryClock: clock}
	health := &dataHealthPage{ctx: t.Context(), reader: reader, invalidate: func() {}}
	h := newShellHarnessWithPages(t, ledgerPages{marketData: market, dataHealth: health})
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	h.size = image.Pt(900, 600)
	t.Cleanup(market.workers.Wait)
	t.Cleanup(health.workers.Wait)
	settle := func() {
		for range 3 {
			h.frame()
			market.workers.Wait()
			health.workers.Wait()
		}
		h.frame()
	}
	parent := healthFindingFocus{from: "2026-10-12", to: "2026-10-15", label: "Synthetic date scope"}
	h.shell.pendingNavigation = &navigationRequest{target: navigationTarget{route: dataHealthRoute, health: parent}}
	settle()
	assertPageLabel(t, &h.router, "View gap")
	assertPageLabel(t, &h.router, "Add manual quote")
	assertPageLabel(t, &h.router, "View quote history")
	button := health.gapActions[issue.ID]
	if button == nil {
		t.Fatal("missing the first issue's gap action")
	}
	h.router.Source().Execute(key.FocusCmd{Tag: button})
	h.frame()
	h.press(key.NameReturn)
	settle()

	want := healthFindingFocus{id: issue.ID, kind: issue.Kind, action: issue.Action, reason: issue.Reason,
		currencyA: "SGD", currencyB: "AUD", label: "SGD/AUD", from: parent.from, to: parent.to}
	if h.shell.activeRoute() != marketDataRoute || market.tab != marketFX || market.focus != want || market.manual.draft != nil {
		t.Fatalf("gap did not open the exact scoped FX view: active=%s focus=%+v", h.shell.activeRoute(), market.focus)
	}
	assertPageLabel(t, &h.router, "Finding window · 2026-10-12 – 2026-10-15")
	assertPageLabel(t, &h.router, "Opening quote missing")
	assertPageLabel(t, &h.router, "A current quote does not fill historical gaps. Data awaiting publication can only be fetched once available.")
	assertPageLabel(t, &h.router, "View quote history")
	manualBounds := semanticBounds(t, &h.router, "Add manual data", false)
	tabBounds := semanticBounds(t, &h.router, "FX rates", false)
	if manualBounds.Max.Y > tabBounds.Min.Y {
		t.Fatalf("finding action is below the FX tab: %v and %v", manualBounds, tabBounds)
	}

	visit, scans := h.shell.trail.current().id, reader.scans.Load()
	h.click("Add manual data", false)
	settle()
	if draft := market.manual.draft; draft == nil || !draft.available() || draft.source != &market.findingManual ||
		draft.target != (marketManualTarget{base: "SGD", quote: "AUD", date: parent.from}) || draft.finding != want {
		t.Fatalf("card did not open the exact manual finding: %+v", market.manual.draft)
	}
	h.press(key.NameEscape)
	settle()
	if market.manual.draft != nil || market.focus != want || h.shell.trail.current().id != visit || reader.scans.Load() != scans {
		t.Fatal("cancelling card entry changed visit, finding, or health scan")
	}
	h.focused(&market.findingManual)

	h.click("View history", false)
	settle()
	if quote := market.quoteHistory; quote == nil || quote.visit.source != &market.findingHistory ||
		quote.visit.target.pair != (marketFXPair{"SGD", "AUD"}) || quote.visit.target.finding != want ||
		quote.visit.window != (analysisDateWindow{from: parent.from, to: parent.to}) {
		t.Fatalf("card history lost its direction, dates, or focus tag: %+v", market.quoteHistory)
	}
	h.press(key.NameEscape)
	settle()
	if market.quoteHistory != nil || market.focus != want {
		t.Fatal("closing card history changed the market scope")
	}
	h.focused(&market.findingHistory)

	h.click("Fix in Data health", false)
	settle()
	if h.shell.activeRoute() != dataHealthRoute || health.focus != want || len(health.findings) != 1 {
		t.Fatalf("card health action lost the finding: %+v", health.focus)
	}
	h.click("Back", false)
	settle()
	if h.shell.activeRoute() != marketDataRoute || market.focus != want {
		t.Fatalf("back lost the scoped market visit: %+v", market.focus)
	}
	h.focused(&market.findingHealth)

	h.click("Back", false)
	settle()
	if h.shell.activeRoute() != dataHealthRoute || health.focus != parent || len(health.findings) != 2 {
		t.Fatalf("back lost the original health scope: %+v", health.focus)
	}
	h.focused(button)
}
