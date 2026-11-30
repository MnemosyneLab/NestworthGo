package application

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/infrastructure/sqlite"
	"github.com/waltwang/nestworth-go/internal/testfixture/repos"
)

type syncFakeProvider struct {
	key                 string
	now                 time.Time
	latestInstrumentErr error

	mu           sync.Mutex
	historyCalls int
	history      func(ctx context.Context, identity InstrumentMarketIdentity, rng DateRange, call int) (MappingOutcome[InstrumentDailyObservation], error)
	fx           func(ctx context.Context, identity FXMarketIdentity, rng DateRange) (MappingOutcome[FXDailyObservation], error)
}

func (p *syncFakeProvider) Key() string { return p.key }

func (p *syncFakeProvider) Capabilities() MarketDataCapabilities {
	return MarketDataCapabilities{LatestInstrument: true, LatestFX: true, InstrumentDailyHistory: true, FXDailyHistory: true}
}

func (p *syncFakeProvider) LatestInstrument(_ context.Context, identity InstrumentMarketIdentity) (LatestInstrumentQuote, error) {
	if p.latestInstrumentErr != nil {
		return LatestInstrumentQuote{}, p.latestInstrumentErr
	}
	price, _ := domain.ParseUnitPrice("185.25")
	quoted := p.now
	if quoted.IsZero() {
		quoted = time.Date(2026, 9, 10, 0, 5, 0, 0, time.UTC)
	}
	return LatestInstrumentQuote{Price: price, Currency: identity.QuoteCurrency, SourceKey: p.key, QuotedAt: quoted.UTC()}, nil
}

func (p *syncFakeProvider) LatestFX(_ context.Context, identity FXMarketIdentity) (LatestFXQuote, error) {
	rate, _ := domain.ParseFxRate("1.35")
	quoted := p.now
	if quoted.IsZero() {
		quoted = time.Date(2026, 9, 10, 0, 5, 0, 0, time.UTC)
	}
	return LatestFXQuote{Rate: rate, BaseCurrency: identity.BaseCurrency, QuoteCurrency: identity.QuoteCurrency, SourceKey: p.key, QuotedAt: quoted.UTC()}, nil
}

func (p *syncFakeProvider) InstrumentDailyHistory(ctx context.Context, identity InstrumentMarketIdentity, rng DateRange) (MappingOutcome[InstrumentDailyObservation], error) {
	p.mu.Lock()
	p.historyCalls++
	call := p.historyCalls
	hook := p.history
	p.mu.Unlock()
	if hook == nil {
		return MappingOutcome[InstrumentDailyObservation]{Status: MappingUnsupported, Reason: "unsupported_price_basis"}, nil
	}
	return hook(ctx, identity, rng, call)
}

func (p *syncFakeProvider) FXDailyHistory(ctx context.Context, identity FXMarketIdentity, rng DateRange) (MappingOutcome[FXDailyObservation], error) {
	if p.fx == nil {
		return MappingOutcome[FXDailyObservation]{Status: MappingUnsupported, Reason: "unsupported"}, nil
	}
	return p.fx(ctx, identity, rng)
}

func mappedYahooCryptoBar(date, value string) MappingOutcome[InstrumentDailyObservation] {
	effective := time.Date(2026, 9, 4, 23, 59, 59, 999000000, time.UTC)
	return MappingOutcome[InstrumentDailyObservation]{
		Status: MappingMapped,
		Batch: HistoryBatch[InstrumentDailyObservation]{
			Observations: []InstrumentDailyObservation{{
				MarketDate:       MarketDate(date),
				Value:            value,
				Currency:         "USD",
				ValueEffectiveAt: effective,
				Kind:             InstrumentObservationClose,
				PriceBasis:       PriceBasisYahooClose,
				TimestampBasis:   TimestampBasisPolicyDerived,
			}},
			VerifiedRanges: []DateRange{{Start: MarketDate(date), End: MarketDate(date)}},
			Evidence: ResponseEvidence{
				Adapter: "yahoo_chart", PriceBasis: PriceBasisYahooClose, SourcePolicy: string(PriceBasisYahooClose),
				TimestampBasis: TimestampBasisPolicyDerived, SessionPolicy: domain.YahooCryptoUTCDailyBarPolicy,
			},
		},
	}
}

func mappedFXRate(date, rate string) MappingOutcome[FXDailyObservation] {
	effective := time.Date(2026, 9, 6, 16, 0, 0, 0, time.UTC)
	return MappingOutcome[FXDailyObservation]{
		Status: MappingMapped,
		Batch: HistoryBatch[FXDailyObservation]{
			Observations: []FXDailyObservation{{
				MarketDate:       MarketDate(date),
				Rate:             rate,
				BaseCurrency:     "USD",
				QuoteCurrency:    "SGD",
				ValueEffectiveAt: effective,
				Kind:             FXObservationDailyReference,
				TimestampBasis:   TimestampBasisPolicyDerived,
			}},
			VerifiedRanges: []DateRange{{Start: MarketDate(date), End: MarketDate(date)}},
			Evidence:       ResponseEvidence{Adapter: "frankfurter", SourcePolicy: "frankfurter_v2"},
		},
	}
}

func newSyncFixture(t *testing.T, providers ...MarketDataProvider) (*Service, *sqlite.Repository, domain.Instrument, domain.Instrument) {
	t.Helper()
	sgt, err := time.LoadLocation("Asia/Singapore")
	if err != nil {
		t.Fatal(err)
	}
	originClock := time.Date(2026, 9, 6, 12, 0, 0, 0, sgt)
	repairClock := time.Date(2026, 9, 10, 0, 5, 0, 0, sgt)
	database, err := sqlite.Open(t.TempDir() + "/sync.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	repo := repos.New(database)
	registry := NewMarketDataRegistry(providers...)
	service := NewService(repo, registry)
	service.SetLiveDatabasePath(database.Path)
	service.SetHistoryPersister(testHistoryPersist{repo: repo})
	service.syncSleep = func(ctx context.Context, wait time.Duration) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return nil
	}
	service.setClock(func() time.Time { return originClock })
	ctx := context.Background()
	if err := service.completeBaselineFixture(ctx, OnboardingInput{HouseholdName: "Sync", BaseCurrency: "SGD", MemberNames: []string{"Owner"}}); err != nil {
		t.Fatal(err)
	}
	bootstrap, err := service.Bootstrap(ctx)
	if err != nil {
		t.Fatal(err)
	}
	account, accountErr := service.fixtureCreateAccount(ctx, AccountInput{
		Name: "Brokerage", AccountType: "brokerage", BalanceSheetRole: "asset", TrackingMode: "holdings",
		DefaultCurrency: "USD", IncludeInNetWorth: true, IncludeInPortfolio: true,
		Ownership: []domain.OwnershipShare{{MemberID: bootstrap.Members[0].ID, ShareBPS: domain.TotalOwnershipBPS}},
	})
	if accountErr != nil {
		t.Fatal(accountErr)
	}
	first, err := service.fixtureCreateInstrument(ctx, InstrumentInput{
		Name: "Apple", Type: "stock", QuoteCurrency: "USD", QuoteSource: "provider",
		ProviderKey: YahooFinanceProviderKey, ProviderSymbol: "AAPL", MarketCode: "US",
	})
	if err != nil {
		t.Fatal(err)
	}
	second, err := service.fixtureCreateInstrument(ctx, InstrumentInput{
		Name: "Ethereum", Type: "crypto", QuoteCurrency: "USD", QuoteSource: "provider",
		ProviderKey: CoinGeckoProviderKey, ProviderSymbol: "ethereum", MarketCode: "CRYPTO",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.CaptureSyntheticOrigin(ctx, "Asia/Singapore"); err != nil {
		t.Fatal(err)
	}
	for _, instrument := range []domain.Instrument{first, second} {
		if _, err := service.fixtureCreateHolding(ctx, HoldingInput{AccountID: account.Account.ID.String(), InstrumentID: instrument.ID.String(), Quantity: "1", UnitCost: "1"}); err != nil {
			t.Fatal(err)
		}
	}
	service.setClock(func() time.Time { return repairClock })
	for _, provider := range providers {
		if fake, ok := provider.(*syncFakeProvider); ok {
			fake.now = repairClock
		}
	}
	return service, repo, first, second
}

func waitSyncTerminal(t *testing.T, service *Service) SyncJobSnapshot {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		snap, ok := service.GetCurrentSyncJob()
		if ok && snap.Outcome != "" && snap.Outcome != SyncOutcomeRunning {
			return snap
		}
		time.Sleep(5 * time.Millisecond)
	}
	snap, _ := service.GetCurrentSyncJob()
	t.Fatalf("job did not finish: %+v", snap)
	return SyncJobSnapshot{}
}

func TestCapHistoryRangesDoesNotExpandScope(t *testing.T) {
	t.Parallel()
	ranges := CapHistoryRanges([]DateRange{{Start: "2025-09-06", End: "2026-09-08"}}, 366)
	if len(ranges) != 2 {
		t.Fatalf("capped ranges = %d, want 2", len(ranges))
	}
	if ranges[0].Start != "2025-09-06" || ranges[len(ranges)-1].End != "2026-09-08" {
		t.Fatalf("capped = %+v", ranges)
	}
}

func TestPreviewMarketDataSyncEstimatesRequestsAndPrerequisites(t *testing.T) {
	t.Parallel()
	equity := &syncFakeProvider{key: YahooFinanceProviderKey}
	crypto := &syncFakeProvider{key: CoinGeckoProviderKey}
	service, _, first, second := newSyncFixture(t, equity, crypto)
	preview, err := service.PreviewMarketDataSync(context.Background(), SyncRequest{Scope: SyncScopeRepairAll})
	if err != nil {
		t.Fatal(err)
	}
	if preview.EstimatedRequestCount <= 0 || preview.InstrumentTargets < 1 || preview.FetchRanges < 1 {
		t.Fatalf("preview = %+v", preview)
	}
	if preview.ConfigRevision != domain.MarketDataResolverPolicy {
		t.Fatalf("revision = %s", preview.ConfigRevision)
	}
	single, err := service.PreviewMarketDataSync(context.Background(), SyncRequest{Scope: SyncScopeInstrument, InstrumentID: first.ID.String()})
	if err != nil {
		t.Fatal(err)
	}
	if single.InstrumentTargets != 1 || single.LatestFXCount != 0 {
		t.Fatalf("single-instrument preview = %+v", single)
	}
	service.SetMarketDataRegistry(NewMarketDataRegistry(equity))
	blocked, err := service.PreviewMarketDataSync(t.Context(), SyncRequest{Scope: SyncScopeInstrument, InstrumentID: second.ID.String()})
	if err != nil {
		t.Fatal(err)
	}
	for _, blocker := range blocked.Unresolved {
		if blocker.TargetKey == instrumentTargetKey(second.ID) && blocker.Reason == domain.HistoryCapabilityUnavailable &&
			blocker.Label == second.DisplayLabel() && blocker.Provider == CoinGeckoProviderKey {
			return
		}
	}
	t.Fatalf("missing named unavailable provider prerequisite: %+v", blocked.Unresolved)
}

func TestStartMarketDataSyncAttachesEquivalentAndRejectsDifferentScope(t *testing.T) {
	t.Parallel()
	started := make(chan struct{})
	release := make(chan struct{})
	var startOnce sync.Once
	equity := &syncFakeProvider{key: YahooFinanceProviderKey, history: func(ctx context.Context, identity InstrumentMarketIdentity, rng DateRange, call int) (MappingOutcome[InstrumentDailyObservation], error) {
		if identity.ProviderSymbol == "AAPL" {
			startOnce.Do(func() { close(started) })
			select {
			case <-release:
			case <-ctx.Done():
				return MappingOutcome[InstrumentDailyObservation]{}, ctx.Err()
			}
		}
		return mappedYahooClose("2026-09-04", "185.25"), nil
	}}
	crypto := &syncFakeProvider{key: CoinGeckoProviderKey}
	service, _, first, _ := newSyncFixture(t, equity, crypto)
	firstStart, err := service.StartMarketDataSync(context.Background(), SyncRequest{Scope: SyncScopeRepairAll})
	if err != nil || firstStart.Job.JobID == "" {
		t.Fatalf("start = %+v err=%v", firstStart, err)
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("job did not reach history fetch")
	}
	attached, err := service.StartMarketDataSync(context.Background(), SyncRequest{Scope: SyncScopeRepairAll})
	if err != nil || !attached.Attached || attached.Job.JobID != firstStart.Job.JobID {
		t.Fatalf("attach = %+v err=%v", attached, err)
	}
	current, ok := service.GetCurrentSyncJob()
	if !ok || current.JobID != firstStart.Job.JobID || current.Outcome != SyncOutcomeRunning {
		t.Fatalf("reopen snapshot = %+v ok=%v", current, ok)
	}
	conflict, err := service.StartMarketDataSync(context.Background(), SyncRequest{Scope: SyncScopeInstrument, InstrumentID: first.ID.String()})
	if err != nil || !conflict.Conflict || conflict.Reason != "different_scope_not_scheduled" {
		t.Fatalf("conflict = %+v err=%v", conflict, err)
	}
	close(release)
	waitSyncTerminal(t, service)
}

func TestCancelSyncJobRetainsCommittedBatches(t *testing.T) {
	t.Parallel()
	startedSecond := make(chan struct{})
	release := make(chan struct{})
	var secondOnce sync.Once
	equity := &syncFakeProvider{key: YahooFinanceProviderKey, history: func(ctx context.Context, identity InstrumentMarketIdentity, rng DateRange, call int) (MappingOutcome[InstrumentDailyObservation], error) {
		if identity.ProviderSymbol == "AAPL" && call == 1 {
			return mappedYahooClose("2026-09-04", "185.25"), nil
		}
		secondOnce.Do(func() { close(startedSecond) })
		select {
		case <-release:
			return mappedYahooClose("2026-09-08", "186.00"), nil
		case <-ctx.Done():
			return MappingOutcome[InstrumentDailyObservation]{}, ctx.Err()
		}
	}}
	service, repo, first, _ := newSyncFixture(t, equity)
	service.historyRequestMaxDays = 3
	start, err := service.StartMarketDataSync(context.Background(), SyncRequest{Scope: SyncScopeRepairAll})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-startedSecond:
	case <-time.After(2 * time.Second):
		t.Fatal("second range did not start")
	}
	cancelled, ok := service.CancelSyncJob(start.Job.JobID)
	if !ok || cancelled.Outcome != SyncOutcomeCancelled {
		t.Fatalf("cancelled = %+v ok=%v", cancelled, ok)
	}
	if cancelled.CommittedBatches < 1 {
		t.Fatalf("expected retained committed batch, got %+v", cancelled)
	}
	ctx := context.Background()
	coverage, err := repo.ListInstrumentHistoryCoverage(ctx, cancelled.HouseholdID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range coverage {
		if item.InstrumentID == first.ID && len(item.CloseMarketDates) > 0 {
			found = true
		}
	}
	if !found {
		t.Fatal("cancelled job dropped committed closes")
	}
	state, err := repo.DailySnapshotState(ctx, cancelled.HouseholdID)
	if err != nil {
		t.Fatal(err)
	}
	if state.DirtyFrom == nil || *state.DirtyFrom == "" {
		t.Fatalf("dirty range was cleared on cancel: %+v", state)
	}
	close(release)
}

func TestSyncJobRateLimitStopsProviderAndRecordsEligibility(t *testing.T) {
	t.Parallel()
	equity := &syncFakeProvider{key: YahooFinanceProviderKey, history: func(context.Context, InstrumentMarketIdentity, DateRange, int) (MappingOutcome[InstrumentDailyObservation], error) {
		return MappingOutcome[InstrumentDailyObservation]{}, &domain.Error{Code: domain.ErrProviderRateLimit, Message: "provider rate limit reached"}
	}}
	frankfurter := &syncFakeProvider{key: FrankfurterProviderKey, fx: func(context.Context, FXMarketIdentity, DateRange) (MappingOutcome[FXDailyObservation], error) {
		return mappedFXRate("2026-09-08", "1.35"), nil
	}}
	service, _, instrument, _ := newSyncFixture(t, equity, frankfurter)
	if err := service.SetFXProvider(FrankfurterProviderKey); err != nil {
		t.Fatal(err)
	}
	if _, err := service.fixtureSetFXPreference(context.Background(), "USD", "SGD", "provider"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.StartMarketDataSync(context.Background(), SyncRequest{Scope: SyncScopeRepairAll}); err != nil {
		t.Fatal(err)
	}
	snap := waitSyncTerminal(t, service)
	if snap.NextEligibilityAt == nil {
		t.Fatalf("expected next eligibility, got %+v", snap)
	}
	foundRate := false
	foundFX := false
	for _, blocker := range snap.Blockers {
		if blocker.Code == string(domain.ErrProviderRateLimit) && blocker.TargetKey == instrumentTargetKey(instrument.ID) &&
			blocker.Label == instrument.DisplayLabel() && blocker.Provider == YahooFinanceProviderKey && blocker.StartDate != "" && blocker.EndDate != "" {
			foundRate = true
		}
	}
	for _, item := range snap.Items {
		if item.Kind == "fx" && item.Status == "fetched" {
			foundFX = true
		}
	}
	if !foundRate {
		t.Fatalf("rate limit not recorded: %+v", snap.Blockers)
	}
	if !foundFX {
		t.Fatalf("frankfurter work did not continue after equity 429: %+v", snap.Items)
	}
	if snap.Outcome != SyncOutcomePartial {
		t.Fatalf("outcome = %s, want partial", snap.Outcome)
	}
}

func TestSyncJobDoesNotPersistAfterWorkspaceFence(t *testing.T) {
	t.Parallel()
	started := make(chan struct{})
	release := make(chan struct{})
	var startOnce sync.Once
	equity := &syncFakeProvider{key: YahooFinanceProviderKey, history: func(ctx context.Context, identity InstrumentMarketIdentity, rng DateRange, call int) (MappingOutcome[InstrumentDailyObservation], error) {
		startOnce.Do(func() { close(started) })
		select {
		case <-release:
			return mappedYahooClose("2026-09-04", "185.25"), nil
		case <-ctx.Done():
			return MappingOutcome[InstrumentDailyObservation]{}, ctx.Err()
		}
	}}
	service, repo, first, _ := newSyncFixture(t, equity)
	if _, err := service.StartMarketDataSync(context.Background(), SyncRequest{Scope: SyncScopeRepairAll}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("job did not start fetch")
	}
	service.refreshEpoch.Add(1)
	close(release)
	snap := waitSyncTerminal(t, service)
	ctx := context.Background()
	coverage, err := repo.ListInstrumentHistoryCoverage(ctx, snap.HouseholdID)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range coverage {
		if item.InstrumentID == first.ID && len(item.CloseMarketDates) > 0 {
			t.Fatalf("fenced job wrote closes: %+v", item.CloseMarketDates)
		}
	}
}

func TestYahooHistoryFailClosedIsPartialNotInvented(t *testing.T) {
	t.Parallel()
	equity := &syncFakeProvider{key: YahooFinanceProviderKey, history: func(context.Context, InstrumentMarketIdentity, DateRange, int) (MappingOutcome[InstrumentDailyObservation], error) {
		return mappedYahooClose("2026-09-04", "185.25"), nil
	}}
	crypto := &syncFakeProvider{key: CoinGeckoProviderKey, history: func(context.Context, InstrumentMarketIdentity, DateRange, int) (MappingOutcome[InstrumentDailyObservation], error) {
		return MappingOutcome[InstrumentDailyObservation]{Status: MappingUnsupported, Reason: "unsupported_price_basis"}, nil
	}}
	service, repo, first, second := newSyncFixture(t, equity, crypto)
	if _, err := service.StartMarketDataSync(context.Background(), SyncRequest{Scope: SyncScopeRepairAll}); err != nil {
		t.Fatal(err)
	}
	snap := waitSyncTerminal(t, service)
	if snap.Outcome != SyncOutcomePartial && snap.Outcome != SyncOutcomeSucceeded {
		t.Fatalf("outcome = %s", snap.Outcome)
	}
	ctx := context.Background()
	coverage, err := repo.ListInstrumentHistoryCoverage(ctx, snap.HouseholdID)
	if err != nil {
		t.Fatal(err)
	}
	var appleCloses, msftCloses int
	for _, item := range coverage {
		if item.InstrumentID == first.ID {
			appleCloses = len(item.CloseMarketDates)
		}
		if item.InstrumentID == second.ID {
			msftCloses = len(item.CloseMarketDates)
		}
	}
	if appleCloses == 0 {
		t.Fatal("equity closes were not committed")
	}
	if msftCloses != 0 {
		t.Fatalf("crypto history invented %d closes", msftCloses)
	}
	foundYahooBlocker := false
	for _, blocker := range snap.Blockers {
		if blocker.Reason == "unsupported_price_basis" || blocker.Code == string(MappingUnsupported) {
			foundYahooBlocker = true
		}
	}
	if !foundYahooBlocker {
		t.Fatalf("crypto blocker missing: %+v", snap.Blockers)
	}
}

func TestYahooSyncRetriesLegacyAbsenceAndReportsPendingDate(t *testing.T) {
	t.Parallel()
	missing := DateRange{Start: "2026-09-08", End: "2026-09-08"}
	equity := &syncFakeProvider{key: YahooFinanceProviderKey, history: func(_ context.Context, _ InstrumentMarketIdentity, rng DateRange, _ int) (MappingOutcome[InstrumentDailyObservation], error) {
		outcome := mappedYahooClose("2026-09-04", "185.25")
		if rng.Start <= missing.Start && rng.End >= missing.End {
			outcome.Reason = HistoryPendingCloseReason
			outcome.Batch.PendingRanges = []DateRange{missing}
		}
		return outcome, nil
	}}
	service, repo, instrument, _ := newSyncFixture(t, equity)
	ctx := t.Context()
	household, err := service.requireHousehold(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = repo.CommitInstrumentHistory(ctx, sqlite.InstrumentHistoryCommit{
		HouseholdID: household.ID, InstrumentID: instrument.ID, ProviderKey: YahooFinanceProviderKey, ProviderSymbol: "AAPL",
		QuoteCurrency: "USD", Market: "US", Status: string(MappingMapped), Adapter: "go-yfinance",
		SourcePolicy: string(PriceBasisYahooClose), FetchedAt: service.clock().Add(-time.Minute),
		VerifiedRanges: []sqlite.DateSpan{{Start: string(missing.Start), End: string(missing.End)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	health, err := service.ScanMarketDataHealth(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var repairable bool
	for _, issue := range health.Issues {
		if issue.TargetKey == instrumentTargetKey(instrument.ID) && issue.RangeEnd == string(missing.End) && issue.Executable {
			repairable = true
		}
	}
	if !repairable {
		t.Fatalf("legacy gap missing from health: %+v", health.Issues)
	}
	if _, err := service.StartMarketDataSync(ctx, SyncRequest{Scope: SyncScopeInstrument, InstrumentID: instrument.ID.String()}); err != nil {
		t.Fatal(err)
	}
	job := waitSyncTerminal(t, service)
	var pending bool
	for _, item := range job.Items {
		if item.TargetKey == instrumentTargetKey(instrument.ID) && item.StartDate == string(missing.Start) && item.EndDate == string(missing.End) && item.Status == "blocked" {
			pending = true
		}
	}
	var namedBlocker bool
	for _, blocker := range job.Blockers {
		if blocker.TargetKey == instrumentTargetKey(instrument.ID) && blocker.Reason == HistoryPendingCloseReason &&
			blocker.Label == instrument.DisplayLabel() && blocker.Provider == YahooFinanceProviderKey &&
			blocker.StartDate == string(missing.Start) && blocker.EndDate == string(missing.End) {
			namedBlocker = true
		}
	}
	if job.Outcome != SyncOutcomePartial || !pending || !namedBlocker {
		t.Fatalf("pending date not reported: %+v", job)
	}
}

func TestSyncLatestFailureRetainsTargetEvidence(t *testing.T) {
	t.Parallel()
	provider := &syncFakeProvider{key: YahooFinanceProviderKey, latestInstrumentErr: &domain.Error{Code: domain.ErrProviderAuthentication}}
	service, _, instrument, _ := newSyncFixture(t, provider)
	if _, err := service.StartMarketDataSync(t.Context(), SyncRequest{Scope: SyncScopeInstrument, InstrumentID: instrument.ID.String()}); err != nil {
		t.Fatal(err)
	}
	job := waitSyncTerminal(t, service)
	for _, blocker := range job.Blockers {
		if blocker.Reason != "latest_failed" {
			continue
		}
		if blocker.TargetKey != instrumentTargetKey(instrument.ID) || blocker.Label != instrument.DisplayLabel() || blocker.Provider != YahooFinanceProviderKey ||
			blocker.Code != string(domain.ErrProviderAuthentication) || blocker.StartDate != "" || blocker.EndDate != "" {
			t.Fatalf("unexpected latest blocker: %+v", blocker)
		}
		return
	}
	t.Fatalf("missing latest blocker: %+v", job.Blockers)
}

func TestSyncFXFailureRetainsNormalizedPairAndDates(t *testing.T) {
	t.Parallel()
	frankfurter := &syncFakeProvider{key: FrankfurterProviderKey, fx: func(context.Context, FXMarketIdentity, DateRange) (MappingOutcome[FXDailyObservation], error) {
		return MappingOutcome[FXDailyObservation]{}, &domain.Error{Code: domain.ErrProviderRateLimit}
	}}
	service, _, _, _ := newSyncFixture(t, frankfurter)
	ctx := t.Context()
	if _, err := service.fixtureSetFXPreference(ctx, "USD", "SGD", "provider"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.StartMarketDataSync(ctx, SyncRequest{Scope: SyncScopeFX, CurrencyA: "USD", CurrencyB: "SGD"}); err != nil {
		t.Fatal(err)
	}
	job := waitSyncTerminal(t, service)
	for _, blocker := range job.Blockers {
		if blocker.TargetKey == "fx:SGD/USD" && blocker.Label == "SGD/USD" && blocker.Provider == FrankfurterProviderKey &&
			blocker.Reason == "rate_limited" && blocker.Code == string(domain.ErrProviderRateLimit) &&
			blocker.StartDate != "" && blocker.EndDate != "" {
			return
		}
	}
	t.Fatalf("missing named FX blocker: %+v", job.Blockers)
}

func TestTransientHistoryRetriesThenSucceeds(t *testing.T) {
	t.Parallel()
	calls := 0
	equity := &syncFakeProvider{key: YahooFinanceProviderKey, history: func(context.Context, InstrumentMarketIdentity, DateRange, int) (MappingOutcome[InstrumentDailyObservation], error) {
		calls++
		if calls < 3 {
			return MappingOutcome[InstrumentDailyObservation]{}, &domain.Error{Code: domain.ErrProviderUnavailable, Message: "provider is unavailable"}
		}
		return mappedYahooClose("2026-09-04", "185.25"), nil
	}}
	service, _, _, _ := newSyncFixture(t, equity)
	if _, err := service.StartMarketDataSync(context.Background(), SyncRequest{Scope: SyncScopeRepairAll}); err != nil {
		t.Fatal(err)
	}
	snap := waitSyncTerminal(t, service)
	if calls < 3 {
		t.Fatalf("attempts = %d, want 3", calls)
	}
	if snap.CommittedBatches < 1 {
		t.Fatalf("expected persist after retries: %+v", snap)
	}
}

type testHistoryPersist struct {
	repo *sqlite.Repository
}

func (p testHistoryPersist) PersistInstrumentHistory(ctx context.Context, request CommitInstrumentHistoryRequest) (CommitHistoryResult, error) {
	commit := sqlite.InstrumentHistoryCommit{
		HouseholdID: request.HouseholdID, InstrumentID: request.InstrumentID,
		ProviderKey: request.Identity.ProviderKey, ProviderSymbol: request.Identity.ProviderSymbol,
		QuoteCurrency: request.Identity.QuoteCurrency, Market: request.Market,
		Status: string(request.Outcome.Status), Reason: request.Outcome.Reason,
		Adapter: request.Outcome.Batch.Evidence.Adapter, SourcePolicy: SourcePolicyVersion(request.Outcome.Batch.Evidence),
		FetchedAt: request.FetchedAt, NextCheckAt: request.Outcome.Batch.NextCheckAt,
	}
	for _, observation := range request.Outcome.Batch.Observations {
		commit.Observations = append(commit.Observations, sqlite.InstrumentHistoryObservation{
			MarketDate: string(observation.MarketDate), Value: observation.Value, Currency: observation.Currency,
			ValueEffectiveAt: observation.ValueEffectiveAt, ProviderTimestamp: observation.ProviderTimestamp,
			Kind: string(observation.Kind), PriceBasis: string(observation.PriceBasis), TimestampBasis: string(observation.TimestampBasis),
			SplitFactor: observation.SplitFactor, DividendCash: observation.DividendCash,
		})
	}
	for _, rng := range request.Outcome.Batch.VerifiedRanges {
		commit.VerifiedRanges = append(commit.VerifiedRanges, sqlite.DateSpan{Start: string(rng.Start), End: string(rng.End)})
	}
	for _, rng := range request.Outcome.Batch.PendingRanges {
		commit.PendingRanges = append(commit.PendingRanges, sqlite.DateSpan{Start: string(rng.Start), End: string(rng.End)})
	}
	result, err := p.repo.CommitInstrumentHistory(ctx, commit)
	if err != nil {
		return CommitHistoryResult{}, err
	}
	return CommitHistoryResult{PersistedObservations: result.PersistedObservations, NewRevisions: result.NewRevisions, CoverageDays: result.CoverageDays, CanonicalSlots: result.CanonicalSlots, InputGeneration: result.InputGeneration, Unchanged: result.Unchanged}, nil
}

func (p testHistoryPersist) PersistFXHistory(ctx context.Context, request CommitFXHistoryRequest) (CommitHistoryResult, error) {
	commit := sqlite.FXHistoryCommit{
		HouseholdID: request.HouseholdID, ProviderKey: request.Identity.ProviderKey,
		BaseCurrency: request.Identity.BaseCurrency, QuoteCurrency: request.Identity.QuoteCurrency,
		Status: string(request.Outcome.Status), Reason: request.Outcome.Reason,
		Adapter: request.Outcome.Batch.Evidence.Adapter, SourcePolicy: SourcePolicyVersion(request.Outcome.Batch.Evidence),
		FetchedAt: request.FetchedAt, NextCheckAt: request.Outcome.Batch.NextCheckAt,
	}
	for _, observation := range request.Outcome.Batch.Observations {
		commit.Observations = append(commit.Observations, sqlite.FXHistoryObservation{
			MarketDate: string(observation.MarketDate), Rate: observation.Rate,
			BaseCurrency: observation.BaseCurrency, QuoteCurrency: observation.QuoteCurrency,
			ValueEffectiveAt: observation.ValueEffectiveAt, Kind: string(observation.Kind), TimestampBasis: string(observation.TimestampBasis),
		})
	}
	for _, rng := range request.Outcome.Batch.VerifiedRanges {
		commit.VerifiedRanges = append(commit.VerifiedRanges, sqlite.DateSpan{Start: string(rng.Start), End: string(rng.End)})
	}
	result, err := p.repo.CommitFXHistory(ctx, commit)
	if err != nil {
		return CommitHistoryResult{}, err
	}
	return CommitHistoryResult{PersistedObservations: result.PersistedObservations, NewRevisions: result.NewRevisions, CoverageDays: result.CoverageDays, CanonicalSlots: result.CanonicalSlots, InputGeneration: result.InputGeneration, Unchanged: result.Unchanged}, nil
}

func TestSyncReportsIncompleteSnapshotsAfterRebuild(t *testing.T) {
	t.Parallel()
	service, repo, _, _ := newSyncFixture(t, &syncFakeProvider{key: YahooFinanceProviderKey}, &syncFakeProvider{key: CoinGeckoProviderKey})
	if _, err := service.StartMarketDataSync(context.Background(), SyncRequest{Scope: SyncScopeRepairAll}); err != nil {
		t.Fatal(err)
	}
	result := waitSyncTerminal(t, service)
	if result.Outcome != SyncOutcomePartial {
		t.Fatalf("outcome = %s", result.Outcome)
	}
	found := false
	for _, blocker := range result.Blockers {
		if blocker.Reason == "snapshot_incomplete" && blocker.TargetKey == "snapshots" &&
			blocker.StartDate != "" && blocker.StartDate == blocker.EndDate {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing snapshot completeness blocker: %+v", result.Blockers)
	}
	household, err := repo.Household(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	state, err := repo.DailySnapshotState(context.Background(), household.ID)
	if err != nil {
		t.Fatal(err)
	}
	if state.DirtyFrom != nil {
		t.Fatal("fixture must complete the rebuild while retaining incomplete valuations")
	}
}

func mappedYahooClose(date, value string) MappingOutcome[InstrumentDailyObservation] {
	effective := time.Date(2026, 9, 4, 20, 0, 0, 0, time.UTC)
	return MappingOutcome[InstrumentDailyObservation]{
		Status: MappingMapped,
		Batch: HistoryBatch[InstrumentDailyObservation]{
			Observations: []InstrumentDailyObservation{{
				MarketDate:       MarketDate(date),
				Value:            value,
				Currency:         "USD",
				ValueEffectiveAt: effective,
				Kind:             InstrumentObservationClose,
				PriceBasis:       PriceBasisYahooClose,
				TimestampBasis:   TimestampBasisSessionClose,
			}},
			VerifiedRanges: []DateRange{{Start: MarketDate(date), End: MarketDate(date)}},
			Evidence:       ResponseEvidence{Adapter: "yahoo_chart", PriceBasis: PriceBasisYahooClose, SourcePolicy: string(PriceBasisYahooClose)},
		},
	}
}

func mappedCoinGeckoClose(date, value string) MappingOutcome[InstrumentDailyObservation] {
	outcome := mappedYahooClose(date, value)
	outcome.Batch.Observations[0].PriceBasis = PriceBasis(domain.CoinGeckoDailyPriceBasis)
	outcome.Batch.Observations[0].TimestampBasis = TimestampBasisObservedPublication
	outcome.Batch.Evidence = ResponseEvidence{Adapter: CoinGeckoProviderKey, SourcePolicy: domain.CoinGeckoDailyPriceBasis}
	return outcome
}
