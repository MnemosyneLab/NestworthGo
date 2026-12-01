package desktop

import (
	"context"
	"errors"
	"image"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/infrastructure/sqlite"
	"github.com/waltwang/nestworth-go/internal/settings"
	"github.com/waltwang/nestworth-go/internal/testfixture"
	"github.com/waltwang/nestworth-go/internal/wailsapi/marketdata"
)

type retryHealthRead struct {
	*application.Service
	fail bool
}

func (r *retryHealthRead) ScanMarketDataHealth(ctx context.Context) (application.MarketDataHealthReport, error) {
	if r.fail {
		r.fail = false
		return application.MarketDataHealthReport{}, errors.New("synthetic health read error")
	}
	return r.Service.ScanMarketDataHealth(ctx)
}

func TestDataHealthRecheckMatchesWails(t *testing.T) {
	ctx := t.Context()
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "health.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	provider := &unavailableOverviewProvider{}
	service := testfixture.NewService(testfixture.Repository(db), application.NewMarketDataRegistry(provider))
	now := time.Date(2026, time.November, 4, 8, 0, 0, 0, time.UTC)
	testfixture.SetClock(service, func() time.Time { return now })
	if err := service.CompleteOnboarding(ctx, application.OnboardingInput{HouseholdName: "Synthetic Data Health", BaseCurrency: "USD", MemberNames: []string{"Sample owner"}}); err != nil {
		t.Fatal(err)
	}
	bootstrap, err := service.Bootstrap(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := testfixture.CreateAccount(service, ctx, application.AccountInput{
		Name: "Synthetic yen", AccountType: "bank_account", BalanceSheetRole: "asset", TrackingMode: "balance",
		DefaultCurrency: "JPY", InitialAmount: "100", IncludeInNetWorth: true, OwnerIDs: []domain.MemberID{bootstrap.Members[0].ID},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := testfixture.SetFXPreference(service, ctx, "JPY", "USD", "manual"); err != nil {
		t.Fatal(err)
	}
	reader := &retryHealthRead{Service: service}
	market := &marketDataPage{ctx: ctx, reader: service, invalidate: func() {}}
	health := &dataHealthPage{ctx: ctx, reader: reader, invalidate: func() {},
		repair: &dataHealthRepair{service: service}}
	t.Cleanup(market.workers.Wait)
	t.Cleanup(health.workers.Wait)
	h := newShellHarnessWithPages(t, ledgerPages{marketData: market, dataHealth: health})
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	h.frame()
	h.click("Data maintenance", false)
	market.workers.Wait()
	h.frame()
	if market.healthScan.report == nil {
		t.Fatal("Market data did not finish reading its health indicator")
	}
	reader.fail = true // Fail the health page's scan after the market header has read its own.
	h.click("Issues & repair", false)
	h.frame()
	health.workers.Wait()
	h.frame()
	if h.shell.activeRoute() != dataHealthRoute || health.err == nil {
		t.Fatal("Data Health did not show the failed scan")
	}
	h.click("Retry", false)
	health.workers.Wait()
	h.frame()

	ref := marketdata.NewService(service, nil)
	want, err := ref.ScanMarketDataHealth()
	if err != nil || want.Healthy || want.IssueCount != 1 || want.PrerequisiteCount != 1 {
		t.Fatalf("Wails FX prerequisite = %+v, %v", want, err)
	}
	if health.report == nil || !reflect.DeepEqual(marketdata.HealthReportDTO(*health.report), want) {
		t.Fatalf("Gio health report = %+v, Wails = %+v", health.report, want)
	}
	assertPageLabel(t, &h.router, "Manual prerequisites")
	assertPageLabel(t, &h.router, "Missing initial manual FX rate")
	assertPageLabel(t, &h.router, "No automatic repair is available. Complete the manual prerequisites below.")
	if button := findPageLabel(&h.router, "Repair all"); button == nil || !button.Desc.Disabled {
		t.Fatal("a manual-only health report offered automatic repair")
	}
	if _, err := service.AppendManualFXQuote(ctx, "USD", "JPY", "140.1234", now.Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	h.click("Recheck", false)
	health.workers.Wait()
	h.frame()
	want, err = ref.ScanMarketDataHealth()
	if err != nil || !want.Healthy || want.IssueCount != 0 || health.report == nil || !reflect.DeepEqual(marketdata.HealthReportDTO(*health.report), want) {
		t.Fatalf("rechecked Gio report = %+v, Wails = %+v, %v", health.report, want, err)
	}
	assertPageLabel(t, &h.router, "All data is healthy")
	h.click("Back", false)
	market.workers.Wait()
	h.frame()
	if h.shell.activeRoute() != marketDataRoute {
		t.Fatal("Back did not return to Market data")
	}
	h.focused(&h.shell.maintenanceTabs[0])
	if provider.requests != 0 {
		t.Fatalf("local checks contacted a provider %d times", provider.requests)
	}
}

type fixedDataHealthRead application.MarketDataHealthReport

func (r fixedDataHealthRead) ScanMarketDataHealth(context.Context) (application.MarketDataHealthReport, error) {
	return application.MarketDataHealthReport(r), nil
}

func TestDataHealthOpensProviderSettingsAndRestoresFocus(t *testing.T) {
	ctx := t.Context()
	issue := application.HealthIssue{
		ID: "synthetic-provider", Kind: application.HealthKindMissingProviderKey, Severity: application.HealthSeverityBlocking,
		Label: "CoinGecko", Action: application.HealthActionProviderSettings,
	}
	health := &dataHealthPage{ctx: ctx, reader: fixedDataHealthRead{Issues: []application.HealthIssue{
		issue, {ID: "collapsed-snapshot", Kind: application.HealthKindSnapshotMissing, Collapsed: true},
	}, IssueCount: 1, PrerequisiteCount: 1}, invalidate: func() {}}
	t.Cleanup(health.workers.Wait)
	h := newShellHarnessWithPages(t, ledgerPages{marketData: &marketDataPage{}, dataHealth: health})
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	h.shell.trail = newNavigationTrail(dataHealthRoute)
	health.read()
	health.workers.Wait()
	h.frame()
	if len(healthIssueRows(focusedHealthFindings(health.report.Issues, healthFindingFocus{}))) != 1 {
		t.Fatal("collapsed prerequisite details escaped into the global findings")
	}
	h.click("Open provider settings", false)
	h.frame()
	if h.shell.activeRoute() != settingsRoute || h.shell.settingsPage.active != settingsMarket {
		t.Fatal("provider link did not open Settings on the Market data tab")
	}
	h.click("Back", false)
	health.workers.Wait()
	h.frame()
	h.focused(health.issueActions[issue.ID])
}

func TestDataHealthExplainsReportedOnlyFindingsAndKeepsRepairGlobal(t *testing.T) {
	issue := application.HealthIssue{
		ID: "unsupported", Kind: application.HealthKindUnsupportedCoverage, Action: application.HealthActionNone,
		Severity: application.HealthSeverityWarning, Label: "Synthetic instrument",
		RangeStart: "2026-10-10", RangeEnd: "2026-10-12",
	}
	health := &dataHealthPage{
		ctx: t.Context(), invalidate: func() {}, repair: &dataHealthRepair{},
		reader: fixedDataHealthRead{IssueCount: 1, IncompleteSince: issue.RangeStart, Issues: []application.HealthIssue{issue}},
	}
	t.Cleanup(health.workers.Wait)
	h := newShellHarnessWithPages(t, ledgerPages{marketData: &marketDataPage{}, dataHealth: health})
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	h.shell.trail = newNavigationTrail(dataHealthRoute)
	health.read()
	health.workers.Wait()
	h.frame()

	assertPageLabel(t, &h.router, "Reported coverage")
	assertPageLabel(t, &h.router, "Not auto-repairable")
	assertPageLabel(t, &h.router, "None of the current findings can be repaired automatically.")
	if button := findPageLabel(&h.router, "Repair all"); button == nil || !button.Desc.Disabled {
		t.Fatal("reported-only coverage offered automatic repair")
	}

	focus := healthFindingFocus{id: issue.ID, label: issue.Label, from: issue.RangeStart, to: issue.RangeEnd}
	health.enter(health.list.Position, focus)
	health.workers.Wait()
	h.frame()
	assertPageLabel(t, &h.router, "Use “Show all Data health findings” to see all findings. Repair all covers the entire household.")
	if findPageLabel(&h.router, "Repair all") != nil || health.focus != focus {
		t.Fatal("focused coverage lost its selection or offered household repair")
	}
}

func TestDataHealthShowsPendingCoverageWithoutClaimingHealthy(t *testing.T) {
	health := &dataHealthPage{
		ctx: t.Context(), invalidate: func() {},
		reader: fixedDataHealthRead{Healthy: true, Issues: []application.HealthIssue{{
			Kind: application.HealthKindValuationProvisional, Severity: application.HealthSeverityInfo, Action: application.HealthActionNone,
		}}},
	}
	t.Cleanup(health.workers.Wait)
	h := newShellHarnessWithPages(t, ledgerPages{marketData: &marketDataPage{}, dataHealth: health})
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	h.shell.trail = newNavigationTrail(dataHealthRoute)
	health.read()
	health.workers.Wait()
	h.frame()

	assertPageLabel(t, &h.router, "Awaiting update")
	assertPageLabel(t, &h.router, "Provisional valuation")
	if findPageLabel(&h.router, "No outstanding gaps") != nil || findPageLabel(&h.router, "Repair all") != nil {
		t.Fatal("pending coverage claimed a healthy state or offered repair")
	}
}

func TestDataHealthSummaryAndGroupLayoutAcrossWindows(t *testing.T) {
	for _, tc := range []struct {
		name       string
		size       image.Point
		appearance settings.Appearance
	}{
		{name: "wide light", size: image.Pt(1280, 800), appearance: settings.AppearanceLight},
		{name: "narrow dark", size: image.Pt(900, 600), appearance: settings.AppearanceDark},
	} {
		t.Run(tc.name, func(t *testing.T) {
			issue := application.HealthIssue{
				ID: "opening-fx", Kind: application.HealthKindMissingManualFX, Action: application.HealthActionManualEntry,
				Severity: application.HealthSeverityBlocking, CurrencyA: "AUD", CurrencyB: "SGD",
				RangeStart: "2026-10-10", RangeEnd: "2026-11-28",
			}
			health := &dataHealthPage{
				ctx: t.Context(), invalidate: func() {}, repair: &dataHealthRepair{},
				reader: fixedDataHealthRead{IssueCount: 1, PrerequisiteCount: 1, IncompleteSince: issue.RangeStart,
					Issues: []application.HealthIssue{issue}},
			}
			t.Cleanup(health.workers.Wait)
			h := newShellHarnessWithPages(t, ledgerPages{marketData: &marketDataPage{}, dataHealth: health})
			h.shell.prefs.saved.Language = settings.LanguageEnglish
			h.shell.prefs.saved.Appearance = tc.appearance
			h.shell.trail = newNavigationTrail(dataHealthRoute)
			h.size = tc.size
			health.read()
			health.workers.Wait()
			h.frame()

			title := assertPageLabel(t, &h.router, "Data health")
			incomplete := assertPageLabel(t, &h.router, "Data incomplete since 2026-10-10")
			repair := semanticBounds(t, &h.router, "Repair all", false)
			reason := assertPageLabel(t, &h.router, "No automatic repair is available. Complete the manual prerequisites below.")
			recheck := semanticBounds(t, &h.router, "Recheck", false)
			section := assertPageLabel(t, &h.router, "Manual prerequisites")
			group := assertPageLabel(t, &h.router, "Missing initial manual FX rate")
			pair := assertPageLabel(t, &h.router, "AUD/SGD")
			assertPageLabel(t, &h.router, "Blocking")
			// Body text can report the stage's unconstrained height in its
			// semantic bounds. Its origin and the actual button bounds track layout.
			if title.Min.Y >= h.shell.chrome.height || repair.Min.X <= incomplete.Min.X || incomplete.Min.Y >= repair.Max.Y ||
				reason.Min.Y < repair.Max.Y || recheck.Min.Y <= reason.Min.Y || section.Min.Y < recheck.Max.Y ||
				group.Min.Y <= section.Min.Y || pair.Min.Y <= group.Min.Y || pair.Min.X <= section.Min.X {
				t.Fatalf("health heading, summary, actions or groups lost their layout: title=%v summary=%v repair=%v reason=%v recheck=%v section=%v group=%v pair=%v",
					title, incomplete, repair, reason, recheck, section, group, pair)
			}
			viewport := image.Rectangle{Max: tc.size}
			for _, bounds := range []image.Rectangle{title, incomplete, reason, section, group, pair} {
				if !bounds.Min.In(viewport) {
					t.Fatalf("health information starts outside the initial %v view: %v", tc.size, bounds)
				}
			}
			for _, bounds := range []image.Rectangle{repair, recheck} {
				if bounds.Empty() || !bounds.In(viewport) {
					t.Fatalf("health action is outside the initial %v view: %v", tc.size, bounds)
				}
			}
		})
	}
}
