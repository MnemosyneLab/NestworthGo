package desktop

import (
	"context"
	"image"
	"reflect"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/widget"
	"github.com/shopspring/decimal"

	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/settings"
)

type returnCalendarFallbackReader struct {
	calendarFilterReader
	summary, grid application.ReturnCalendarResult
	day           application.ReturnDayResult
	calendarReads []domain.AnalysisQuery
	dayRead       domain.AnalysisQuery
	dayDate       domain.LocalDate
}

func (r *returnCalendarFallbackReader) ReturnCalendar(_ context.Context, query domain.AnalysisQuery, _, _ string) (application.ReturnCalendarResult, error) {
	r.calendarReads = append(r.calendarReads, query)
	if query.From == "2026-11-02" && query.To == "2026-11-03" {
		return r.summary, nil
	}
	return r.grid, nil
}

func (r *returnCalendarFallbackReader) ReturnDay(_ context.Context, query domain.AnalysisQuery, date domain.LocalDate) (application.ReturnDayResult, error) {
	r.dayRead, r.dayDate = query, date
	return r.day, nil
}

func TestReturnCalendarUsesEffectiveGridBasisForUnavailableDay(t *testing.T) {
	const date = "2026-11-02"
	forced := "mixed_currency"
	rate := decimal.RequireFromString("0.02")
	amount, err := domain.ParseSignedMoney("10", "CNY")
	if err != nil {
		t.Fatal(err)
	}
	reader := &returnCalendarFallbackReader{
		summary: application.ReturnCalendarResult{
			AnalysisAvailability: application.AnalysisAvailability{Available: true},
			Valuation:            domain.ValuationNative,
			Currency:             "CNY",
			Summary: application.ReturnCalendarSummary{
				ReturnAmount: &amount, AmountStatus: application.ReturnAmountComplete, ReturnRate: &rate,
				Coverage: domain.RateCoverage{RatedDays: 2, TotalDays: 2},
			},
		},
		day: application.ReturnDayResult{
			AnalysisAvailability: application.AnalysisAvailability{ValuationForced: &forced},
			Date:                 date,
			Valuation:            domain.ValuationBase,
			Currency:             "USD",
			AmountStatus:         application.ReturnAmountUnavailable,
			Coverage:             domain.RateCoverage{TotalDays: 1},
			Issues:               []application.ReturnIssue{{Date: date, MissingReason: "missing account value or FX rate"}},
		},
	}
	reader.grid = application.ReturnCalendarResult{
		AnalysisAvailability: application.AnalysisAvailability{ValuationForced: &forced},
		Valuation:            domain.ValuationBase,
		Currency:             "USD",
		Days:                 []application.ReturnDayResult{reader.day},
	}
	page := &returnAnalysisPage{
		ctx: t.Context(), reader: reader, invalidate: func() {},
		openAssets: func(analysisSelection, *widget.Clickable) {},
		clock:      func() time.Time { return time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC) },
		refs:       analysisContext{origin: &wealthHistoryOrigin{first: "2026-10-25", location: time.UTC}},
		month:      time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC),
	}
	page.filters.selection = analysisSelection{valuation: domain.ValuationNative, from: date, to: "2026-11-03"}
	t.Cleanup(page.workers.Wait)
	h := newShellHarnessWithPages(t, ledgerPages{returns: page})
	h.size = image.Pt(900, 600)
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	h.frame()
	h.click("Return analysis", false)
	page.workers.Wait()
	h.frame()

	selected := domain.AnalysisQuery{
		Scope: domain.AnalysisScope{Kind: domain.ScopeHousehold}, From: date, To: "2026-11-03",
		Valuation: domain.ValuationNative, Basis: domain.ReturnBasisInvestment, IncludeCash: true,
	}
	grid := selected
	grid.From, grid.To = "2026-10-26", "2026-12-06"
	if !reflect.DeepEqual(reader.calendarReads, []domain.AnalysisQuery{selected, grid}) {
		t.Fatalf("summary and grid requests = %+v", reader.calendarReads)
	}
	for _, label := range []string{"Summary valuation · Native (CNY)", "+CN¥10.00", "+2%",
		"This rate links 2 of 2 days.", "Calendar valuation · Base (USD)", "Native currency valuation is unavailable. Showing base currency."} {
		assertPageLabel(t, &h.router, label)
	}

	const dayLabel = "2026-11-02 · Rate days 0/1 · Amount unavailable"
	if node := findPageLabel(&h.router, dayLabel); node == nil || node.Desc.Class != semantic.Button || !node.Desc.Selected {
		t.Fatalf("unavailable date is not an operable selected-range button: %+v", node)
	}
	h.click(dayLabel, true)
	page.workers.Wait()
	h.frame()
	if page.day == nil || !page.day.hasValue || !reflect.DeepEqual(reader.dayRead, grid) || reader.dayDate != date {
		t.Fatalf("day details did not preserve the effective grid scope: query=%+v date=%q", reader.dayRead, reader.dayDate)
	}
	for _, label := range []string{"Day valuation · Base (USD)", "Return amount · Unavailable",
		"Amount unavailable", "Missing account value or exchange rate"} {
		assertPageLabel(t, &h.router, label)
	}
	if findPageLabel(&h.router, "US$0.00") != nil {
		t.Fatal("missing FX was rendered as a zero amount")
	}
	issue := assertPageLabel(t, &h.router, "Missing account value or exchange rate")
	action := semanticBounds(t, &h.router, "View asset changes for this day", false)
	if action.Min.Y < issue.Max.Y || action.Min.Y-issue.Max.Y > 36 || action.Max.Y > h.size.Y {
		t.Fatalf("day action does not follow the visible evidence: issue=%v action=%v", issue, action)
	}
	h.focused(&page.day.close)
	h.router.MoveFocus(key.FocusForward)
	h.frame()
	h.focused(&page.day.action)
	trigger := page.day.button
	h.press(key.NameEscape)
	h.frame()
	h.focused(trigger)
	if page.day != nil || page.filters.selection.from != date || page.filters.selection.to != selected.To {
		t.Fatal("Escape did not restore the selected calendar range")
	}
}
