package desktop

import (
	"context"
	"errors"
	"image"
	"testing"

	"gioui.org/io/key"

	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/settings"
)

type controlledMarketHealthReader struct {
	report application.MarketDataHealthReport
	err    error
	wait   <-chan struct{}
}

func (r *controlledMarketHealthReader) ScanMarketDataHealth(ctx context.Context) (application.MarketDataHealthReport, error) {
	if r.wait != nil {
		select {
		case <-r.wait:
		case <-ctx.Done():
			return application.MarketDataHealthReport{}, ctx.Err()
		}
	}
	return r.report, r.err
}

func TestMarketHealthIndicatorUsesAuthoritativeStatusAndRetainsScope(t *testing.T) {
	ctx := t.Context()
	service, _, _, _ := openPortfolioFixture(t, "partial")
	pending := make(chan struct{})
	scope := healthFindingFocus{
		id: "manual-fx", currencyA: "EUR", currencyB: "USD", from: "2026-11-17", to: "2026-11-21",
		action: application.HealthActionManualEntry,
	}
	reader := &controlledMarketHealthReader{
		wait: pending,
		report: application.MarketDataHealthReport{IssueCount: 2, PrerequisiteCount: 1, Issues: []application.HealthIssue{
			{ID: scope.id, Kind: application.HealthKindMissingManualFX, CurrencyA: scope.currencyA, CurrencyB: scope.currencyB,
				RangeStart: scope.from, RangeEnd: scope.to, Action: scope.action},
			{ID: "different-issue", Kind: application.HealthKindMissingAccountValue, Action: application.HealthActionNone},
		}},
	}
	market := &marketDataPage{ctx: ctx, reader: service, invalidate: func() {}}
	health := &dataHealthPage{ctx: ctx, reader: reader, invalidate: func() {}}
	t.Cleanup(market.workers.Wait)
	t.Cleanup(health.workers.Wait)
	h := newShellHarnessWithPages(t, ledgerPages{marketData: market, dataHealth: health})
	h.size = image.Pt(900, 600)
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	settle := func() {
		for range 3 {
			h.frame()
			market.workers.Wait()
			health.workers.Wait()
		}
		h.frame()
	}

	h.shell.pendingNavigation = &navigationRequest{target: navigationTarget{route: marketDataRoute, health: scope}}
	h.frame()
	assertPageLabel(t, &h.router, "View data health")
	close(pending)
	settle()
	if bounds := assertPageLabel(t, &h.router, "Data health · 2 issues"); !bounds.Overlaps(image.Rectangle{Max: h.size}) {
		t.Fatalf("health status is outside the first viewport: %v", bounds)
	}
	h.click("Data health · 2 issues", false)
	settle()
	if h.shell.activeRoute() != dataHealthRoute || health.focus != scope || len(health.findings) != 1 {
		t.Fatalf("health link did not preserve the exact finding: %+v (rows %d)", health.focus, len(health.findings))
	}
	h.click("Back", false)
	settle()
	if h.shell.activeRoute() != marketDataRoute || market.focus != scope || market.tab != marketFX {
		t.Fatalf("Back did not restore the scoped FX visit: %+v", market.visit())
	}
	h.focused(&market.health)

	reader.report = application.MarketDataHealthReport{Healthy: true, Issues: []application.HealthIssue{{
		Kind: application.HealthKindValuationProvisional, Severity: application.HealthSeverityInfo,
	}}}
	h.shell.refreshLedgerReads()
	settle()
	assertPageLabel(t, &h.router, "Data health · Awaiting update")
	if findPageLabel(&h.router, "Data health · No outstanding gaps") != nil {
		t.Fatal("zero-gap provisional valuation was presented as healthy")
	}
	h.press(key.NameReturn)
	settle()
	if h.shell.activeRoute() != dataHealthRoute || health.focus != scope {
		t.Fatal("the updated status link lost keyboard focus or finding scope")
	}
	h.click("Back", false)
	settle()

	reader.report.Issues = nil
	h.shell.refreshLedgerReads()
	settle()
	assertPageLabel(t, &h.router, "Data health · No outstanding gaps")
	reader.err = errors.New("synthetic read failure")
	h.shell.refreshLedgerReads()
	settle()
	assertPageLabel(t, &h.router, "Could not check data health.")
	if findPageLabel(&h.router, "Data health · No outstanding gaps") != nil {
		t.Fatal("the prior healthy status survived a failed scan")
	}
}

func TestHealthReportProvisionalUsesVisibleCoverageEvidence(t *testing.T) {
	for _, tc := range []struct {
		name  string
		issue application.HealthIssue
		want  bool
	}{
		{name: "provisional kind", issue: application.HealthIssue{Kind: application.HealthKindValuationProvisional}, want: true},
		{name: "pending reason", issue: application.HealthIssue{Reason: "valuation_coverage_pending"}, want: true},
		{name: "pending finalized date", issue: application.HealthIssue{Severity: application.HealthSeverityInfo, Code: "daily_reference_pending"}, want: true},
		{name: "collapsed", issue: application.HealthIssue{Kind: application.HealthKindValuationProvisional, Collapsed: true}},
		{name: "blocking", issue: application.HealthIssue{Severity: application.HealthSeverityBlocking, Kind: application.HealthKindHistoryPending}},
		{name: "unrelated info", issue: application.HealthIssue{Severity: application.HealthSeverityInfo}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report := application.MarketDataHealthReport{Issues: []application.HealthIssue{tc.issue}}
			if got := healthReportProvisional(&report); got != tc.want {
				t.Fatalf("provisional coverage = %t, want %t", got, tc.want)
			}
		})
	}
}
