package application

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/waltwang/nestworth-go/internal/domain"
)

const (
	SyncPhaseScan                  = "scan"
	SyncPhasePlan                  = "plan"
	SyncPhaseHistoricalInstruments = "historical_instruments"
	SyncPhaseHistoricalFX          = "historical_fx"
	SyncPhaseLatestInstruments     = "latest_instruments"
	SyncPhaseLatestFX              = "latest_fx"
	SyncPhaseInvalidateSnapshots   = "invalidate_snapshots"
	SyncPhaseRebuildSnapshots      = "rebuild_snapshots"
	SyncPhaseVerify                = "verify"
	SyncPhaseComplete              = "complete"
	SyncPhaseFailed                = "failed"
	SyncPhaseCancelled             = "cancelled"

	SyncOutcomeRunning   = "running"
	SyncOutcomeSucceeded = "succeeded"
	SyncOutcomePartial   = "partial"
	SyncOutcomeFailed    = "failed"
	SyncOutcomeCancelled = "cancelled"

	SyncScopeRepairAll  SyncScopeKind = "repair_all"
	SyncScopeInstrument SyncScopeKind = "instrument"
	SyncScopeFX         SyncScopeKind = "fx"

	SyncEventStarted   = "started"
	SyncEventProgress  = "progress"
	SyncEventItem      = "item"
	SyncEventCompleted = "completed"

	DefaultHistoryRequestMaxDays = 366
	SyncMaxTransientAttempts     = 3
)

type SyncScopeKind string

// MarketDataSyncListener receives job snapshots. Events are hints to reread
// backend state; GetCurrentSyncJob / GetSyncJob are the record of truth.
type MarketDataSyncListener func(event string, snapshot SyncJobSnapshot)

// HistoryPersister commits qualified historical batches. sqlite implements it
// through appports so application never imports sqlite.
type HistoryPersister interface {
	PersistInstrumentHistory(context.Context, CommitInstrumentHistoryRequest) (CommitHistoryResult, error)
	PersistFXHistory(context.Context, CommitFXHistoryRequest) (CommitHistoryResult, error)
}

type SyncRequest struct {
	Scope        SyncScopeKind
	InstrumentID string
	CurrencyA    string
	CurrencyB    string
	ForceRecheck bool
}

func (r SyncRequest) Normalized() SyncRequest {
	out := r
	out.Scope = SyncScopeKind(strings.ToLower(strings.TrimSpace(string(r.Scope))))
	if out.Scope == "" {
		out.Scope = SyncScopeRepairAll
	}
	out.InstrumentID = strings.TrimSpace(r.InstrumentID)
	out.CurrencyA = strings.ToUpper(strings.TrimSpace(r.CurrencyA))
	out.CurrencyB = strings.ToUpper(strings.TrimSpace(r.CurrencyB))
	return out
}

func (r SyncRequest) Equivalent(other SyncRequest) bool {
	a, b := r.Normalized(), other.Normalized()
	return a.Scope == b.Scope && a.InstrumentID == b.InstrumentID && a.CurrencyA == b.CurrencyA && a.CurrencyB == b.CurrencyB && a.ForceRecheck == b.ForceRecheck
}

// SyncBlocker records a safe reason and optional evidence for one sync problem.
// Dates identify a single applicable range when available.
type SyncBlocker struct {
	TargetKey string
	Code      string
	Reason    string
	Label     string
	Provider  string
	StartDate string
	EndDate   string
}

type SyncItemProgress struct {
	Label     string
	Symbol    string
	StartDate string
	EndDate   string
	TargetKey string
	Kind      string
	Status    string
	Detail    string
	Provider  string
}

type SyncJobSnapshot struct {
	Current             *SyncItemProgress
	JobID               string
	WorkspaceID         string
	HouseholdID         domain.HouseholdID
	PlanRevision        string
	Sequence            int
	Phase               string
	Outcome             string
	Scope               SyncRequest
	EstimatedRequests   int
	CompletedRequests   int
	TargetCount         int
	CompletedTargets    int
	SnapshotDaysPlanned int
	SnapshotDaysRebuilt int
	CommittedBatches    int
	Items               []SyncItemProgress
	Blockers            []SyncBlocker
	Prerequisites       []SyncBlocker
	NextEligibilityAt   *time.Time
	ErrorCode           string
}

func (s SyncJobSnapshot) Clone() SyncJobSnapshot {
	out := s
	if s.Current != nil {
		item := *s.Current
		out.Current = &item
	}
	out.Items = append([]SyncItemProgress(nil), s.Items...)
	out.Blockers = append([]SyncBlocker(nil), s.Blockers...)
	out.Prerequisites = append([]SyncBlocker(nil), s.Prerequisites...)
	if s.NextEligibilityAt != nil {
		copied := *s.NextEligibilityAt
		out.NextEligibilityAt = &copied
	}
	return out
}

type SyncPlanPreview struct {
	Items                 []SyncItemProgress
	AsOf                  time.Time
	ReviewID              string    `json:"-"`
	ExpiresAt             time.Time `json:"-"`
	ConfigRevision        string
	Scope                 SyncRequest
	EstimatedRequestCount int
	SnapshotWorkEstimate  int
	Unresolved            []SyncBlocker
	InstrumentTargets     int
	FXTargets             int
	LatestInstrumentCount int
	LatestFXCount         int
	FetchRanges           int
}

type SyncStartResult struct {
	Job      SyncJobSnapshot
	Attached bool
	Conflict bool
	Reason   string
}

type syncJobState struct {
	startedAt   time.Time
	cancel      context.CancelFunc
	epoch       uint64
	workspace   string
	snapshot    SyncJobSnapshot
	committed   bool
	blockers    int
	rateLimited bool
	rebuildErr  bool
}

func (s *Service) SetMarketDataSyncListener(fn MarketDataSyncListener) {
	s.syncMu.Lock()
	s.syncListener = fn
	s.syncMu.Unlock()
}

func (s *Service) SetHistoryPersister(persister HistoryPersister) {
	s.stateMu.Lock()
	s.historyPersist = persister
	s.stateMu.Unlock()
}

func (s *Service) historyWriter() (HistoryPersister, error) {
	s.stateMu.RLock()
	persister := s.historyPersist
	s.stateMu.RUnlock()
	if persister == nil {
		return nil, &domain.Error{Code: domain.ErrUnavailable, Message: "history persistence is not configured"}
	}
	return persister, nil
}

func (s *Service) historyMaxDays() int {
	if s.historyRequestMaxDays > 0 {
		return s.historyRequestMaxDays
	}
	return DefaultHistoryRequestMaxDays
}

func (s *Service) sleepSync(ctx context.Context, wait time.Duration) error {
	fn := s.syncSleep
	if fn == nil {
		fn = defaultSyncSleep
	}
	return fn(ctx, wait)
}

func defaultSyncSleep(ctx context.Context, wait time.Duration) error {
	if wait <= 0 {
		return nil
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (s *Service) workspaceIdentity() string {
	if path := strings.TrimSpace(s.repository.Path()); path != "" {
		return path
	}
	return s.livePath()
}

// PreviewMarketDataSync estimates work for a requested scope without HTTP.
func (s *Service) PreviewMarketDataSync(ctx context.Context, request SyncRequest) (SyncPlanPreview, error) {
	return s.previewMarketDataSync(ctx, request, nil)
}

func (s *Service) previewMarketDataSync(ctx context.Context, request SyncRequest, work *marketSyncWork) (SyncPlanPreview, error) {
	request = request.Normalized()
	if err := validateSyncRequest(request); err != nil {
		return SyncPlanPreview{}, err
	}
	household, err := s.requireHousehold(ctx)
	if err != nil {
		return SyncPlanPreview{}, err
	}
	plan, err := s.PlanHistorySync(ctx, HistorySyncOptions{ForceRecheck: request.ForceRecheck})
	if err != nil {
		return SyncPlanPreview{}, err
	}
	preview := SyncPlanPreview{
		AsOf:           s.clock(),
		ConfigRevision: plan.ResolverPolicyVersion,
		Scope:          request,
	}
	instruments := filterInstrumentNeeds(plan.Instruments, request)
	if work != nil {
		work.plan = plan
		work.household = household.ID
		work.instruments = s.instrumentHistoryTasksFromNeeds(instruments)
		records := make(map[domain.InstrumentID]*domain.Instrument)
		for i := range work.instruments {
			task := &work.instruments[i]
			id := task.need.InstrumentID
			if records[id] == nil {
				record, lookupErr := s.repository.Instrument(ctx, household.ID, id)
				if lookupErr != nil {
					return SyncPlanPreview{}, lookupErr
				}
				records[id] = &record
			}
			task.instrument = records[id]
		}
	}
	maxDays := s.historyMaxDays()
	for _, need := range instruments {
		if len(need.UnavailableRanges) > 0 {
			preview.Unresolved = append(preview.Unresolved, s.syncInstrumentPlanBlocker(ctx, household.ID, need, need.UnavailableRanges, "coingecko_history_limit_365_days", "coingecko_history_limit_365_days"))
		}
		if need.RouteStatus != domain.InstrumentRouteOK {
			preview.Unresolved = append(preview.Unresolved, s.syncInstrumentPlanBlocker(ctx, household.ID, need, need.MissingRanges, need.RouteStatus, need.SkipReason))
			continue
		}
		capped := CapHistoryRanges(need.FetchRanges, maxDays)
		if len(capped) == 0 {
			continue
		}
		preview.InstrumentTargets++
		preview.FetchRanges += len(capped)
		preview.EstimatedRequestCount += len(capped)
		for _, rng := range capped {
			preview.Items = append(preview.Items, s.syncHistoryDetail(ctx, household.ID, instrumentTargetKey(need.InstrumentID), need.ProviderKey, rng))
		}
	}
	if request.Scope != SyncScopeInstrument {
		fxRanges, fxBlockers := s.planFXHistoryRanges(ctx, household.ID, plan, request)
		if work != nil {
			work.fx = fxRanges
		}
		preview.Unresolved = append(preview.Unresolved, fxBlockers...)
		preview.FXTargets = len(fxRanges)
		preview.FetchRanges += len(fxRanges)
		preview.EstimatedRequestCount += len(fxRanges)
		for _, task := range fxRanges {
			preview.Items = append(preview.Items, s.syncHistoryDetail(ctx, household.ID, fxIdentityKey(task.identity), task.identity.ProviderKey, task.rng))
		}
	}
	targets, err := s.syncLatestTargets(ctx, request)
	if err != nil {
		return SyncPlanPreview{}, err
	}
	if work != nil {
		work.latest = targets
	}
	for _, target := range targets {
		preview.Items = append(preview.Items, refreshDetail(target))
		if target.skip {
			continue
		}
		if target.kind == RefreshInstrumentTarget {
			preview.LatestInstrumentCount++
		} else {
			preview.LatestFXCount++
		}
	}
	preview.EstimatedRequestCount += s.latestRequestEstimate(ctx, targets)
	state, err := s.repository.DailySnapshotState(ctx, household.ID)
	if err != nil {
		return SyncPlanPreview{}, err
	}
	preview.SnapshotWorkEstimate = estimateDirtyDays(state, plan)
	origin, err := s.HistoryOrigin(ctx)
	if err != nil {
		return SyncPlanPreview{}, err
	}
	if origin == nil {
		return SyncPlanPreview{}, missingHistoryOrigin()
	}
	if work != nil {
		work.zone = origin.Timezone
	}
	issues, err := s.incompleteSnapshotHealth(ctx, origin, plan, nil)
	if err != nil {
		return SyncPlanPreview{}, err
	}
	from, to, ok := dirtySnapshotRange(state, plan)
	for _, date := range readySnapshotDates(issues) {
		if !ok || date < from || date > to {
			preview.SnapshotWorkEstimate++
		}
	}
	return preview, nil
}

func validateSyncRequest(request SyncRequest) error {
	switch request.Scope {
	case SyncScopeRepairAll:
		return nil
	case SyncScopeInstrument:
		if request.InstrumentID == "" {
			return &domain.Error{Code: domain.ErrValidation, Field: "instrumentId", Message: "instrument scope requires an instrument id"}
		}
		if _, err := domain.ParseInstrumentID(request.InstrumentID); err != nil {
			return err
		}
		return nil
	case SyncScopeFX:
		if request.CurrencyA == "" || request.CurrencyB == "" {
			return &domain.Error{Code: domain.ErrValidation, Field: "fx", Message: "fx scope requires a currency pair"}
		}
		return nil
	default:
		return &domain.Error{Code: domain.ErrValidation, Field: "scope", Message: "unsupported market-data sync scope"}
	}
}

func filterInstrumentNeeds(needs []InstrumentRepairNeed, request SyncRequest) []InstrumentRepairNeed {
	if request.Scope == SyncScopeFX {
		return nil
	}
	if request.Scope != SyncScopeInstrument {
		return needs
	}
	filtered := make([]InstrumentRepairNeed, 0, 1)
	for _, need := range needs {
		if need.InstrumentID.String() == request.InstrumentID {
			filtered = append(filtered, need)
		}
	}
	return filtered
}

func fxPreferenceMatches(preference domain.FXPreference, request SyncRequest) bool {
	requested, errA := domain.ParseSupportedCurrency(request.CurrencyA)
	other, errB := domain.ParseSupportedCurrency(request.CurrencyB)
	if errA != nil || errB != nil {
		return false
	}
	return fxPairKey(preference.CurrencyA, preference.CurrencyB) == fxPairKey(requested, other)
}

// dirtySnapshotRange describes pending invalidation, never actual coverage.
// Missing/stale rows are inspected separately; the watermark is only a maximum.
// A dirty cursor on today's open day is not repairable work yet.
func dirtySnapshotRange(state domain.DailySnapshotState, plan HistoryRepairPlan) (string, string, bool) {
	from := ""
	if state.DirtyFrom != nil {
		from = strings.TrimSpace(*state.DirtyFrom)
	}
	if from == "" {
		return "", "", false
	}
	if from < plan.OriginLocalDate {
		from = plan.OriginLocalDate
	}
	to := plan.YesterdayLocal
	if state.DirtyTo != nil && strings.TrimSpace(*state.DirtyTo) != "" && strings.TrimSpace(*state.DirtyTo) < to {
		to = strings.TrimSpace(*state.DirtyTo)
	}
	return from, to, from != "" && to != "" && from <= to
}

func estimateDirtyDays(state domain.DailySnapshotState, plan HistoryRepairPlan) int {
	from, to, ok := dirtySnapshotRange(state, plan)
	if !ok {
		return 0
	}
	dates, err := domain.InclusiveMarketDates(from, to)
	if err != nil {
		return 0
	}
	return len(dates)
}

// CapHistoryRanges splits planned ranges to adapter-sized requests without
// expanding the approved date set.
func CapHistoryRanges(ranges []DateRange, maxDays int) []DateRange {
	if maxDays <= 0 {
		maxDays = DefaultHistoryRequestMaxDays
	}
	out := make([]DateRange, 0, len(ranges))
	for _, rng := range ranges {
		dates, err := InclusiveMarketDates(rng)
		if err != nil || len(dates) == 0 {
			continue
		}
		for start := 0; start < len(dates); start += maxDays {
			end := start + maxDays - 1
			if end >= len(dates) {
				end = len(dates) - 1
			}
			out = append(out, DateRange{Start: dates[start], End: dates[end]})
		}
	}
	return out
}

func (s *Service) planFXHistoryRanges(ctx context.Context, householdID domain.HouseholdID, plan HistoryRepairPlan, request SyncRequest) ([]fxHistoryTask, []SyncBlocker) {
	fx := SyncItemProgress{TargetKey: "fx"}
	if request.Scope == SyncScopeFX {
		fx.Label = fxPairKey(domain.CurrencyCode(request.CurrencyA), domain.CurrencyCode(request.CurrencyB))
	}
	prefs, err := s.repository.ListFXPreferences(ctx, householdID)
	if err != nil {
		return nil, []SyncBlocker{newSyncBlocker(fx, string(domain.ErrUnavailable), "fx_preferences")}
	}
	hasProviderPreference := false
	for _, preference := range prefs {
		if preference.SourceKind == domain.QuoteSourceProvider {
			hasProviderPreference = true
			break
		}
	}
	if !hasProviderPreference {
		return nil, nil
	}
	providerKey := s.FXProviderKey()
	fx.Provider = providerKey
	if providerKey == "" {
		if !request.ForceRecheck {
			agentDates, agentErr := s.agentFXDailyDates(ctx, householdID)
			if agentErr == nil {
				required, dateErr := domain.InclusiveMarketDates(plan.OriginLocalDate, plan.LastFinalizedMarketDate)
				if dateErr == nil {
					allCovered := true
					for _, preference := range prefs {
						if preference.SourceKind != domain.QuoteSourceProvider || (request.Scope == SyncScopeFX && !fxPreferenceMatches(preference, request)) {
							continue
						}
						covered := indexStrings(agentDates[fxPairKey(preference.CurrencyA, preference.CurrencyB)])
						for _, date := range required {
							if !hasString(covered, string(date)) {
								allCovered = false
								break
							}
						}
					}
					if allCovered {
						return nil, nil
					}
				}
			}
		}
		return nil, []SyncBlocker{newSyncBlocker(fx, string(domain.ErrUnavailable), "provider_not_configured")}
	}
	maxDays := s.historyMaxDays()
	tasks := make([]fxHistoryTask, 0)
	var blockers []SyncBlocker
	origin := plan.OriginLocalDate
	end := plan.LastFinalizedMarketDate
	if origin == "" || end == "" || origin > end {
		return nil, nil
	}
	coverage, err := s.repository.ListFXHistoryCoverage(ctx, householdID)
	if err != nil {
		return nil, []SyncBlocker{newSyncBlocker(fx, string(domain.ErrUnavailable), "fx_coverage")}
	}
	agentDates, err := s.agentFXDailyDates(ctx, householdID)
	if err != nil {
		return nil, []SyncBlocker{newSyncBlocker(fx, string(domain.ErrUnavailable), "agent_fx_coverage")}
	}
	byPair := make(map[string]domain.FXHistoryCoverage, len(coverage))
	for _, item := range coverage {
		if strings.EqualFold(strings.TrimSpace(item.ProviderKey), providerKey) && item.SourcePolicyVersion == fxSourcePolicy(providerKey) {
			byPair[fxPairKey(item.BaseCurrency, item.QuoteCurrency)] = item
		}
	}
	for _, preference := range prefs {
		if preference.SourceKind != domain.QuoteSourceProvider {
			continue
		}
		if request.Scope == SyncScopeFX && !fxPreferenceMatches(preference, request) {
			continue
		}
		pair := fxPairKey(preference.CurrencyA, preference.CurrencyB)
		item := byPair[pair]
		pairDetail := SyncItemProgress{TargetKey: "fx:" + pair, Label: pair, Provider: providerKey}
		item.DailyReferenceDates = append(item.DailyReferenceDates, agentDates[pair]...)
		start := origin
		closes := make([]domain.OracleClose, 0, len(item.DailyReferenceDates))
		for _, date := range item.DailyReferenceDates {
			closes = append(closes, domain.OracleClose{MarketDate: date})
		}
		if anchor, missing := domain.FindOpeningAnchor(origin, closes); !missing && anchor != "" {
			start = anchor
		} else {
			windowDays, _, windowErr := nextOpeningAnchorWindowForDates(item.DailyReferenceDates, item.NoObservationDates, origin)
			if windowErr != nil {
				blockers = append(blockers, newSyncBlocker(pairDetail, string(domain.ErrValidation), "invalid_origin"))
				continue
			}
			if windowDays > 0 {
				start, windowErr = openingAnchorWindowStart(origin, windowDays)
				if windowErr != nil {
					blockers = append(blockers, newSyncBlocker(pairDetail, string(domain.ErrValidation), "invalid_origin"))
					continue
				}
			}
		}
		dates, dateErr := domain.InclusiveMarketDates(start, end)
		if dateErr != nil {
			blockers = append(blockers, newSyncBlocker(pairDetail, string(domain.ErrValidation), "invalid_range"))
			continue
		}
		closeSet := indexStrings(item.DailyReferenceDates)
		agentCloseSet := indexStrings(agentDates[pair])
		if request.ForceRecheck {
			closeSet = indexStrings(byPair[pair].DailyReferenceDates)
		}
		noObsSet := indexStrings(item.NoObservationDates)
		fetchDates := make([]string, 0)
		for _, date := range dates {
			label := string(date)
			if !request.ForceRecheck && hasString(agentCloseSet, label) {
				continue
			}
			decision := domain.DecideHistoryFetch(domain.HistoryFetchInput{
				Date: label, LastFinalized: end, Now: s.clock(), ForceRecheck: request.ForceRecheck,
				HasClose: hasString(closeSet, label), CloseFetchedAt: item.DailyReferenceFetchedAt[label],
				HasNoObservation: hasString(noObsSet, label), NoObservationExpiresAt: item.NoObservationExpiresAt[label], NoObservationHasExpiry: !item.NoObservationExpiresAt[label].IsZero(), NoObservationCheckedAt: item.NoObservationCheckedAt[label],
			})
			if decision.Action == domain.HistoryFetch {
				fetchDates = append(fetchDates, label)
			}
		}
		ranges := dateRangesFromDates(fetchDates)
		capped := CapHistoryRanges(ranges, maxDays)
		for _, item := range capped {
			tasks = append(tasks, fxHistoryTask{
				identity: FXMarketIdentity{ProviderKey: providerKey, BaseCurrency: preference.CurrencyA, QuoteCurrency: preference.CurrencyB},
				rng:      item,
			})
		}
	}
	return tasks, blockers
}

func (s *Service) agentFXDailyDates(ctx context.Context, householdID domain.HouseholdID) (map[string][]string, error) {
	quotes, err := s.repository.ListFXQuotes(ctx, householdID)
	if err != nil {
		return nil, err
	}
	byPair := make(map[string][]string)
	for _, quote := range quotes {
		if quote.SourceKind == domain.QuoteSourceAgent && quote.ObservationKind == string(FXObservationDailyReference) && quote.EffectiveDate != "" && quote.SourcePolicyVersion != "" {
			pair := fxPairKey(quote.BaseCurrency, quote.QuoteCurrency)
			byPair[pair] = append(byPair[pair], quote.EffectiveDate)
		}
	}
	return byPair, nil
}

func fxSourcePolicy(providerKey string) string {
	if strings.EqualFold(strings.TrimSpace(providerKey), FrankfurterProviderKey) {
		return domain.FrankfurterV2BlendedPolicy
	}
	return strings.TrimSpace(providerKey)
}

func hasString(values map[string]struct{}, value string) bool {
	_, ok := values[value]
	return ok
}

type fxHistoryTask struct {
	identity FXMarketIdentity
	rng      DateRange
}

type instrumentHistoryTask struct {
	instrument *domain.Instrument
	need       InstrumentRepairNeed
	rng        DateRange
	identity   InstrumentMarketIdentity
}

// StartMarketDataSync starts a job or attaches to an equivalent in-flight job.
// A different scope is not scheduled and is not silently merged.
func (s *Service) StartMarketDataSync(ctx context.Context, request SyncRequest) (SyncStartResult, error) {
	request = request.Normalized()
	preview, err := s.PreviewMarketDataSync(ctx, request)
	if err != nil {
		return SyncStartResult{}, err
	}
	household, err := s.requireHousehold(ctx)
	if err != nil {
		return SyncStartResult{}, err
	}
	result, launch, err := s.admitMarketDataSync(preview, household.ID, nil)
	if launch != nil {
		launch()
	}
	return result, err
}

func (s *Service) admitMarketDataSync(preview SyncPlanPreview, household domain.HouseholdID, work *marketSyncWork) (SyncStartResult, func(), error) {
	request := preview.Scope
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	if work != nil {
		if _, valid := s.syncReviews[preview.ReviewID]; !valid {
			return SyncStartResult{}, nil, staleMarketSyncReview()
		}
	}
	if s.latestRun != nil {
		return SyncStartResult{Conflict: true, Reason: "latest_refresh_in_progress"}, nil, nil
	}
	if current, ok := s.syncJobs[s.currentSyncID]; ok && current != nil && current.snapshot.Outcome == SyncOutcomeRunning {
		snap := current.snapshot.Clone()
		if current.snapshot.Scope.Equivalent(request) {
			if work != nil {
				return SyncStartResult{Job: snap, Conflict: true, Reason: "another_plan_running"}, nil, nil
			}
			return SyncStartResult{Job: snap, Attached: true}, nil, nil
		}
		return SyncStartResult{Job: snap, Conflict: true, Reason: "different_scope_not_scheduled"}, nil, nil
	}
	jobCtx, cancel := context.WithCancel(context.Background())
	jobID := uuid.NewString()
	workspace := s.workspaceIdentity()
	epoch := s.refreshEpoch.Load()
	planRevision := preview.ConfigRevision
	if work != nil {
		planRevision = preview.ReviewID
		workspace, epoch = work.workspace, work.epoch
	}
	job := &syncJobState{
		startedAt: s.clock(),
		cancel:    cancel,
		epoch:     epoch,
		workspace: workspace,
		snapshot: SyncJobSnapshot{
			JobID:               jobID,
			WorkspaceID:         workspace,
			HouseholdID:         household,
			PlanRevision:        planRevision,
			Sequence:            1,
			Phase:               SyncPhaseScan,
			Outcome:             SyncOutcomeRunning,
			Scope:               request,
			EstimatedRequests:   preview.EstimatedRequestCount,
			TargetCount:         preview.InstrumentTargets + preview.FXTargets,
			SnapshotDaysPlanned: preview.SnapshotWorkEstimate,
			Prerequisites:       append([]SyncBlocker(nil), preview.Unresolved...),
			Blockers:            append([]SyncBlocker(nil), preview.Unresolved...),
		},
	}
	s.syncJobs[jobID] = job
	s.currentSyncID = jobID
	delete(s.syncReviews, preview.ReviewID)
	listener := s.syncListener
	started := job.snapshot.Clone()
	s.syncWG.Add(1)
	return SyncStartResult{Job: started}, func() {
		slog.Info("market data sync started", "targets", started.TargetCount, "estimated_requests", started.EstimatedRequests)
		if listener != nil {
			listener(SyncEventStarted, started)
		}
		go s.runMarketDataSync(jobCtx, job, request, work)
	}, nil
}

func (s *Service) GetCurrentSyncJob() (SyncJobSnapshot, bool) {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	job, ok := s.syncJobs[s.currentSyncID]
	if !ok || job == nil {
		return SyncJobSnapshot{}, false
	}
	return job.snapshot.Clone(), true
}

func (s *Service) GetSyncJob(jobID string) (SyncJobSnapshot, bool) {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	job, ok := s.syncJobs[strings.TrimSpace(jobID)]
	if !ok || job == nil {
		return SyncJobSnapshot{}, false
	}
	return job.snapshot.Clone(), true
}

func (s *Service) CancelSyncJob(jobID string) (SyncJobSnapshot, bool) {
	s.syncMu.Lock()
	job, ok := s.syncJobs[strings.TrimSpace(jobID)]
	if !ok || job == nil {
		s.syncMu.Unlock()
		return SyncJobSnapshot{}, false
	}
	cancel := job.cancel
	s.syncMu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.syncWG.Wait()
	return s.GetSyncJob(jobID)
}

func (s *Service) CancelMarketDataSyncAndWait() {
	s.refreshEpoch.Add(1)
	s.syncMu.Lock()
	cancels := make([]context.CancelFunc, 0, len(s.syncJobs))
	for _, job := range s.syncJobs {
		if job != nil && job.cancel != nil && job.snapshot.Outcome == SyncOutcomeRunning {
			cancels = append(cancels, job.cancel)
		}
	}
	s.syncMu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
	s.syncWG.Wait()
}

func (s *Service) publishSync(job *syncJobState, event string, mutate func()) {
	s.syncMu.Lock()
	if mutate != nil {
		before := len(job.snapshot.Items)
		mutate()
		if current := job.snapshot.Current; current != nil {
			for index := before; index < len(job.snapshot.Items); index++ {
				item := &job.snapshot.Items[index]
				if item.TargetKey == current.TargetKey && item.Label == "" {
					item.Label = current.Label
					item.Symbol = current.Symbol
					item.StartDate = current.StartDate
					item.EndDate = current.EndDate
				}
			}
		}
	}
	job.snapshot.Sequence++
	snap := job.snapshot.Clone()
	listener := s.syncListener
	s.syncMu.Unlock()
	if event == SyncEventStarted || event == SyncEventCompleted {
		slog.Info("market data sync", "event", event, "phase", snap.Phase, "outcome", snap.Outcome, "requests", snap.CompletedRequests, "batches", snap.CommittedBatches, "snapshot_days", snap.SnapshotDaysRebuilt, "blockers", len(snap.Blockers))
		if snap.ErrorCode != "" {
			slog.Error("market data sync failed", "code", snap.ErrorCode)
		}
	} else {
		slog.Debug("market data sync progress", "phase", snap.Phase, "requests", snap.CompletedRequests, "batches", snap.CommittedBatches)
	}
	if listener != nil {
		listener(event, snap)
	}
}
