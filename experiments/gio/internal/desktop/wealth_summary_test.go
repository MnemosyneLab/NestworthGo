package desktop

import (
	"context"
	"image"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/settings"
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

func TestWealthSummaryDistinguishesUnknownChangeFromZero(t *testing.T) {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	zero, increase := "0", "41419.82576"
	partialChange := &application.HistoricalOverviewTotalsChange{Liabilities: &zero}
	completeChange := &application.HistoricalOverviewTotalsChange{NetWorth: &increase, Assets: &increase, Liabilities: &zero}
	type comparisonCopy struct {
		language                  settings.Language
		mode, unknown, zero, note string
	}
	english := comparisonCopy{
		settings.LanguageEnglish, "Compare dates", "Change B − A · Unknown", "Change B − A · A$0.00",
		"Right minus left. Balance changes are not investment returns. Scope changes remain labeled.",
	}
	chinese := comparisonCopy{
		settings.LanguageZhCN, "双期对比", "变化 B − A · 未知", "变化 B − A · A$0.00",
		"右侧减左侧。余额差额不等于投资收益。统计范围变化会保留标记。",
	}
	for _, tc := range []struct {
		name, currency           string
		copy                     comparisonCopy
		change                   *application.HistoricalOverviewTotalsChange
		unknown, zero, increases int
	}{
		{name: "partial English", currency: "AUD", copy: english, change: partialChange, unknown: 2, zero: 1},
		{name: "partial Chinese", currency: "AUD", copy: chinese, change: partialChange, unknown: 2, zero: 1},
		{name: "all unknown", currency: "AUD", copy: english, unknown: 3},
		{name: "complete", currency: "AUD", copy: english, change: completeChange, zero: 1, increases: 2},
		{name: "different currency", currency: "USD", copy: english},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reader := wealthSummaryReader{
				wealthHistoryTestReader: wealthHistoryTestReader{origin: &domain.HistoryOrigin{
					StartedAt: now.AddDate(0, -2, 0), Timezone: "UTC",
				}},
				result: application.HistoricalOverviewResult{
					Left:   application.HistoricalOverviewState{Date: "2026-10-31", Currency: "AUD"},
					Right:  &application.HistoricalOverviewState{Date: "2026-11-28", Currency: tc.currency},
					Change: tc.change,
				},
			}
			h, page := openWealthHistoryTest(t, reader, func() time.Time { return now })
			page.workers.Wait()
			h.size = image.Pt(900, 600)
			h.shell.prefs.saved.Language = tc.copy.language
			h.frame()
			for _, label := range []string{tc.copy.unknown, tc.copy.zero, tc.copy.note} {
				if findPageLabel(&h.router, label) != nil {
					t.Fatalf("single-date summary contains %q", label)
				}
			}
			h.click(tc.copy.mode, false)
			page.workers.Wait()
			h.frame()

			counts := make(map[string]int)
			// AppendSemantics already includes descendants in its flat slice.
			for _, node := range h.router.AppendSemantics(nil) {
				counts[node.Desc.Label]++
			}
			expected := map[string]int{
				tc.copy.unknown:               tc.unknown,
				tc.copy.zero:                  tc.zero,
				tc.copy.note:                  1,
				"Change B − A · +A$41,419.83": tc.increases,
			}
			if tc.currency != "AUD" {
				assertPageLabel(t, &h.router, "Base currency differs between A and B.")
			}
			for label, want := range expected {
				if got := counts[label]; got != want {
					t.Errorf("%q appears %d times, want %d", label, got, want)
				}
			}
		})
	}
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
