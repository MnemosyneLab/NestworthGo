package desktop

import (
	"context"
	"image"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
)

type wealthSummaryReader struct {
	wealthHistoryTestReader
	result application.HistoricalOverviewResult
}

func (r wealthSummaryReader) HistoricalOverview(_ context.Context, _, to string) (application.HistoricalOverviewResult, error) {
	result := r.result
	if to == "" {
		result.Right = nil
	}
	return result, nil
}

func TestWealthSummaryFlagsUnpricedFiguresAndOpensMatchingEvidence(t *testing.T) {
	const currency = "AUD"
	known := &domain.MoneyView{Amount: "18300", Currency: currency}
	zero := &domain.MoneyView{Amount: "0", Currency: currency}
	complete := func(money *domain.MoneyView) domain.ValuationAmount {
		return domain.ValuationAmount{Currency: currency, Total: money, Quality: domain.ValuationQuality{Availability: domain.ValuationFull, Coverage: domain.CoverageVerified}}
	}
	incomplete := func(subtotal *domain.MoneyView, missing int) domain.ValuationAmount {
		quality := domain.ValuationQuality{Availability: domain.ValuationPartial, Coverage: domain.CoverageProvisional, UnpricedCount: missing}
		if subtotal == nil {
			quality.Availability, quality.Coverage = domain.ValuationNone, domain.CoverageUnavailable
		}
		return domain.ValuationAmount{Currency: currency, KnownSubtotal: subtotal, Quality: quality}
	}
	gap := func(currency string) *application.HistoricalOverviewCell {
		return &application.HistoricalOverviewCell{
			Status: "unknown", Included: true, Currency: currency,
			MissingDetails: []application.HistoricalMissingDetail{{
				Kind: string(domain.MissingFXRate), BaseCurrency: "AUD", QuoteCurrency: currency, Source: string(domain.QuoteSourceManual),
			}},
		}
	}
	excluded := &application.HistoricalOverviewCell{}
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	reader := wealthSummaryReader{
		wealthHistoryTestReader: wealthHistoryTestReader{origin: &domain.HistoryOrigin{
			StartedAt: now.AddDate(0, -2, 0), Timezone: "UTC",
		}},
		result: application.HistoricalOverviewResult{
			Timezone: "UTC",
			Left: application.HistoricalOverviewState{Date: "2026-10-31", Currency: currency, DisplayValuation: domain.HouseholdDisplayValuation{
				NetWorth: incomplete(known, 5), Assets: incomplete(known, 5), Liabilities: complete(zero),
			}},
			Right: &application.HistoricalOverviewState{Date: "2026-11-28", Currency: currency, DisplayValuation: domain.HouseholdDisplayValuation{
				NetWorth: incomplete(known, 1), Assets: complete(known), Liabilities: incomplete(nil, 1),
			}},
			Rows: []application.HistoricalOverviewRow{
				{Kind: "account", Key: "excluded", Name: "Excluded account", Left: excluded, Right: excluded},
				{Kind: "account", Key: "debt", Name: "Later debt", Role: string(domain.RoleLiability), Right: gap("EUR")},
				{Kind: "account", Key: "cash", Name: "Baseline cash", Role: string(domain.RoleAsset), Left: gap("USD")},
			},
		},
	}
	h, page := openWealthHistoryTest(t, reader, func() time.Time { return now })
	page.workers.Wait()
	h.size = image.Pt(1280, 800)
	h.frame()
	for _, label := range []string{"Known net contribution", "Known subtotal", "A$18,300.00", "A$0.00", "Unpriced items · 5"} {
		assertPageLabel(t, &h.router, label)
	}

	assertEvidence := func(side int, name, currency string) {
		t.Helper()
		if page.detail == nil || page.detail.row == nil || page.detail.row.Name != name || page.detail.result != page.accounts.visibleCapture() {
			t.Fatalf("side %d did not open %s from the displayed capture: %+v", side, name, page.detail)
		}
		h.focused(&page.detail.close)
		assertPageLabel(t, &h.router, "Missing exchange rate · AUD / "+currency+" · Manual quote")
		h.press(key.NameEscape)
		if page.detail != nil {
			t.Fatal("Escape left the evidence open")
		}
		h.focused(&page.coverageEvidence[side])
	}
	h.click("View account evidence", false)
	h.frame()
	assertEvidence(0, "Baseline cash", "USD")

	h.click("Compare dates", false)
	page.workers.Wait()
	h.frame()
	for _, label := range []string{
		"A · 2026-10-31 · Known net contribution", "A · 2026-10-31 · Known subtotal",
		"B · 2026-11-28 · Known net contribution", "B · 2026-11-28 · Partial coverage",
		"Unavailable", "Unpriced items · 5", "Unpriced items · 1",
	} {
		assertPageLabel(t, &h.router, label)
	}
	for i, row := range []struct{ name, currency string }{{"Baseline cash", "USD"}, {"Later debt", "EUR"}} {
		h.router.Source().Execute(key.FocusCmd{Tag: &page.coverageEvidence[i]})
		h.frame()
		h.focused(&page.coverageEvidence[i])
		h.press(key.NameReturn)
		h.frame()
		assertEvidence(i, row.name, row.currency)
	}
}
