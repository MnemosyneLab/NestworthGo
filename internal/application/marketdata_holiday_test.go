package application

import (
	"slices"
	"testing"
	"time"

	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/infrastructure/sqlite"
)

func TestThanksgivingPlanAndValuationUseExistingCoverage(t *testing.T) {
	t.Parallel()
	s, repo, instrument, _ := newSyncFixture(t, &syncFakeProvider{key: YahooFinanceProviderKey})
	ctx := t.Context()
	market := "NASDAQ"
	symbol := "SYNTH-THANKSGIVING"
	s.setClock(func() time.Time { return time.Date(2026, 11, 25, 1, 0, 0, 0, time.UTC) })
	var err error
	instrument, err = s.fixtureUpdateInstrument(ctx, instrument.ID, InstrumentInput{Name: instrument.Name, Type: "stock", QuoteCurrency: "USD", QuoteSource: "provider", ProviderKey: YahooFinanceProviderKey, ProviderSymbol: symbol, MarketCode: market})
	if err != nil {
		t.Fatal(err)
	}
	checkedAt := time.Date(2026, 11, 30, 6, 38, 0, 0, time.UTC)
	s.setClock(func() time.Time { return checkedAt })
	holiday := domain.USEquityThanksgiving2026
	anchorDay, earlyCloseDay := "2026-11-25", "2026-11-27"
	observation := func(date, value string, day int) sqlite.InstrumentHistoryObservation {
		return sqlite.InstrumentHistoryObservation{
			MarketDate: date, Value: value, Currency: "USD",
			ValueEffectiveAt: time.Date(2026, 11, day, 21, 0, 0, 0, time.UTC),
			Kind:             "close", PriceBasis: string(PriceBasisYahooClose), TimestampBasis: string(TimestampBasisSessionClose),
		}
	}
	commit := sqlite.InstrumentHistoryCommit{
		HouseholdID: instrument.HouseholdID, InstrumentID: instrument.ID, ProviderKey: YahooFinanceProviderKey, ProviderSymbol: symbol,
		QuoteCurrency: "USD", Market: market, Status: string(MappingMapped), Adapter: "go-yfinance", SourcePolicy: string(PriceBasisYahooClose),
		FetchedAt: checkedAt.Add(-time.Minute), Reason: HistoryPendingCloseReason,
		Observations:  []sqlite.InstrumentHistoryObservation{observation(anchorDay, "185.25", 25)},
		PendingRanges: []sqlite.DateSpan{{Start: holiday, End: earlyCloseDay}},
	}
	if _, err := repo.CommitInstrumentHistory(ctx, commit); err != nil {
		t.Fatal(err)
	}
	coverage, err := repo.ListInstrumentHistoryCoverage(ctx, instrument.HouseholdID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(coverage, func(item domain.InstrumentHistoryCoverage) bool {
		return item.InstrumentID == instrument.ID && item.Market == market && slices.Contains(item.UnverifiedDates, holiday)
	}) {
		t.Fatalf("expected persisted legacy pending record for %s, got %+v", market, coverage)
	}
	containsDate := func(ranges []DateRange, date string) bool {
		return slices.ContainsFunc(ranges, func(r DateRange) bool { return r.Start <= MarketDate(date) && r.End >= MarketDate(date) })
	}
	for _, force := range []bool{false, true} {
		plan, err := s.PlanHistorySync(ctx, HistorySyncOptions{ForceRecheck: force})
		if err != nil {
			t.Fatal(err)
		}
		index := slices.IndexFunc(plan.Instruments, func(need InstrumentRepairNeed) bool { return need.InstrumentID == instrument.ID })
		if index < 0 {
			t.Fatal("instrument absent from repair plan")
		}
		need := plan.Instruments[index]
		if !containsDate(need.MissingRanges, earlyCloseDay) || containsDate(need.MissingRanges, holiday) {
			t.Fatalf("force=%t: expected early-close gap and no holiday gap: %+v", force, need.MissingRanges)
		}
		if slices.ContainsFunc(need.FetchRanges, func(r DateRange) bool { return r.Start == MarketDate(holiday) || r.End == MarketDate(holiday) }) {
			t.Fatalf("force=%t: requested the holiday as a range boundary: %+v", force, need.FetchRanges)
		}
	}
	instrument, err = repo.Instrument(ctx, instrument.HouseholdID, instrument.ID)
	if err != nil {
		t.Fatal(err)
	}
	quotes, err := repo.ListInstrumentQuotes(ctx, instrument.ID)
	if err != nil {
		t.Fatal(err)
	}
	selected := selectHistoricalInstrumentQuoteWithCoverageAtMarketDate(instrument, quotes, coverage, holiday, checkedAt)
	if !selected.coverageComplete || selected.quote == nil || selected.quote.EffectiveDate != anchorDay || selected.quote.UnitPrice.Canonical() != "185.25" {
		t.Fatalf("holiday did not preserve the eligible preceding observation: %+v", selected)
	}
	commit.Reason, commit.PendingRanges = "", nil
	commit.Observations = []sqlite.InstrumentHistoryObservation{observation(holiday, "186.25", 26)}
	if _, err := repo.CommitInstrumentHistory(ctx, commit); err != nil {
		t.Fatal(err)
	}
	coverage, err = repo.ListInstrumentHistoryCoverage(ctx, instrument.HouseholdID)
	if err != nil {
		t.Fatal(err)
	}
	quotes, err = repo.ListInstrumentQuotes(ctx, instrument.ID)
	if err != nil {
		t.Fatal(err)
	}
	selected = selectHistoricalInstrumentQuoteWithCoverageAtMarketDate(instrument, quotes, coverage, holiday, checkedAt)
	if !selected.coverageComplete || selected.quote == nil || selected.quote.EffectiveDate != holiday || selected.quote.UnitPrice.Canonical() != "186.25" {
		t.Fatalf("holiday displaced a stored observation: %+v", selected)
	}
}

func TestThanksgivingStoredPartialSnapshotCanRebuildWithoutChangingQuote(t *testing.T) {
	t.Parallel()
	holiday := domain.USEquityThanksgiving2026
	reason := snapshotHistoryCoverageMissingReason
	id, holding, quote := domain.NewInstrumentID(), domain.NewHoldingID(), "synthetic quote ID"
	item := domain.DailyValuationSnapshotItem{InstrumentID: &id, HoldingID: &holding, QuoteID: &quote, BaseAmountExact: "185.25", MissingReason: &reason}
	stored := domain.DailyValuationSnapshot{LocalDate: holiday, MissingCount: 2, Items: []domain.DailyValuationSnapshotItem{item}}
	item.Complete = true
	fresh := domain.DailyValuationSnapshot{LocalDate: holiday, MissingCount: 1, Items: []domain.DailyValuationSnapshotItem{item}}
	if !snapshotHolidayCoverageImproved(stored, fresh) {
		t.Fatal("an unrelated remaining gap hid an improved holiday snapshot")
	}
	stored.LocalDate = "2026-11-27"
	if snapshotHolidayCoverageImproved(stored, fresh) {
		t.Fatal("a non-holiday snapshot was scheduled for holiday recovery")
	}
}
