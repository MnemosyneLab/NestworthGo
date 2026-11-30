package application

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/waltwang/nestworth-go/internal/domain"
)

func (s *Service) runMarketDataSync(ctx context.Context, job *syncJobState, request SyncRequest, work *marketSyncWork) {
	ctx = withMetalFetchCache(ctx)
	if work != nil {
		ctx = context.WithValue(ctx, reviewedMarketSyncKey{}, reviewedMarketSync{
			marketData: work.marketData, provider: work.provider, preferences: work.preferences, epoch: job.epoch,
		})
	}
	defer s.syncWG.Done()
	defer job.cancel()
	outcome := SyncOutcomeFailed
	phase := SyncPhaseFailed
	defer func() {
		if ctx.Err() != nil || phase == SyncPhaseCancelled {
			outcome = SyncOutcomeCancelled
			phase = SyncPhaseCancelled
		}
		s.finishSync(job, phase, outcome)
	}()

	s.publishSync(job, SyncEventProgress, func() {
		job.snapshot.Phase = SyncPhasePlan
	})
	if aborted(ctx) || !s.jobMayWrite(job) {
		phase = SyncPhaseCancelled
		return
	}

	var plan HistoryRepairPlan
	var household domain.HouseholdID
	var instrumentTasks []instrumentHistoryTask
	var fxTasks []fxHistoryTask
	var fxBlockers []SyncBlocker
	if work != nil {
		plan, household, instrumentTasks, fxTasks = work.plan, work.household, work.instruments, work.fx
	} else {
		current, err := s.PlanHistorySync(ctx, HistorySyncOptions{ForceRecheck: request.ForceRecheck})
		if err != nil {
			s.failSync(job, err)
			return
		}
		hh, err := s.requireHousehold(ctx)
		if err != nil {
			s.failSync(job, err)
			return
		}
		plan, household = current, hh.ID
		needs := filterInstrumentNeeds(plan.Instruments, request)
		for _, need := range needs {
			if len(need.UnavailableRanges) > 0 {
				blocker := s.syncInstrumentPlanBlocker(ctx, household, need, need.UnavailableRanges, "coingecko_history_limit_365_days", "coingecko_history_limit_365_days")
				s.recordBlocker(job, blocker)
			}
		}
		instrumentTasks = s.instrumentHistoryTasksFromNeeds(needs)
		if request.Scope != SyncScopeInstrument {
			fxTasks, fxBlockers = s.planFXHistoryRanges(ctx, household, plan, request)
		}
	}

	s.publishSync(job, SyncEventProgress, func() {
		job.snapshot.Phase = SyncPhaseHistoricalInstruments
		if work == nil {
			job.snapshot.PlanRevision = plan.ResolverPolicyVersion
		}
		job.snapshot.TargetCount = len(uniqueInstrumentIDs(instrumentTasks)) + len(fxTasks)
		job.snapshot.Blockers = append(job.snapshot.Blockers, fxBlockers...)
	})

	providerKeys := orderedProviderKeys(instrumentTasks, fxTasks)
	stopped := map[string]string{}

	if !s.runInstrumentHistoryPhase(ctx, job, instrumentTasks, providerKeys, stopped) {
		if aborted(ctx) {
			phase = SyncPhaseCancelled
		}
		return
	}
	if aborted(ctx) {
		phase = SyncPhaseCancelled
		return
	}

	s.publishSync(job, SyncEventProgress, func() {
		job.snapshot.Phase = SyncPhaseHistoricalFX
	})
	if !s.runFXHistoryPhase(ctx, job, household, fxTasks, stopped) {
		if aborted(ctx) {
			phase = SyncPhaseCancelled
		}
		return
	}
	if aborted(ctx) {
		phase = SyncPhaseCancelled
		return
	}

	if request.Scope != SyncScopeFX {
		s.publishSync(job, SyncEventProgress, func() {
			job.snapshot.Phase = SyncPhaseLatestInstruments
		})
		s.runSyncLatest(ctx, job, request, work, RefreshInstrumentTarget, stopped)
	}
	if aborted(ctx) {
		phase = SyncPhaseCancelled
		return
	}
	if request.Scope != SyncScopeInstrument {
		s.publishSync(job, SyncEventProgress, func() {
			job.snapshot.Phase = SyncPhaseLatestFX
		})
		s.runSyncLatest(ctx, job, request, work, RefreshFXTarget, stopped)
	}
	if aborted(ctx) {
		phase = SyncPhaseCancelled
		return
	}

	if !s.jobMayWrite(job) {
		phase = SyncPhaseCancelled
		return
	}

	s.publishSync(job, SyncEventProgress, func() {
		job.snapshot.Phase = SyncPhaseInvalidateSnapshots
	})
	s.publishSync(job, SyncEventProgress, func() {
		job.snapshot.Phase = SyncPhaseRebuildSnapshots
	})
	var through string
	if work != nil {
		through = plan.YesterdayLocal
	}
	rebuilt, rebuildErr := s.rebuildDirtySnapshots(ctx, through)
	snapshotItem := SyncItemProgress{TargetKey: "snapshots"}
	if rebuildErr != nil && !aborted(ctx) {
		job.rebuildErr = true
		s.recordBlocker(job, newSyncBlocker(snapshotItem, string(domain.ErrHistoryUpdateFailed), "rebuild_failed"))
	}
	s.publishSync(job, SyncEventProgress, func() {
		job.snapshot.SnapshotDaysRebuilt = rebuilt
	})
	if aborted(ctx) {
		phase = SyncPhaseCancelled
		return
	}

	s.publishSync(job, SyncEventProgress, func() {
		job.snapshot.Phase = SyncPhaseVerify
	})
	state, stateErr := s.repository.DailySnapshotState(ctx, household)
	dirtyLeft := false
	if stateErr == nil {
		_, _, dirtyLeft = dirtySnapshotRange(state, plan)
	}
	// Finishing a rebuild is not proof that its valuation inputs were complete.
	if stateErr != nil {
		s.recordBlocker(job, newSyncBlocker(snapshotItem, string(domain.ErrHistoryUpdateFailed), "snapshot_verification_failed"))
	} else {
		snapshots, verifyErr := s.repository.ListDailyValuationSnapshots(ctx, household, time.Time{}, time.Time{})
		if verifyErr != nil {
			s.recordBlocker(job, newSyncBlocker(snapshotItem, string(domain.ErrHistoryUpdateFailed), "snapshot_verification_failed"))
		} else {
			for _, snapshot := range snapshots {
				if snapshot.LocalDate >= plan.OriginLocalDate && snapshot.LocalDate <= plan.YesterdayLocal && !snapshot.Complete {
					snapshotItem.StartDate, snapshotItem.EndDate = snapshot.LocalDate, snapshot.LocalDate
					s.recordBlocker(job, newSyncBlocker(snapshotItem, string(domain.ErrHistoryUpdateFailed), "snapshot_incomplete"))
					break
				}
			}
		}
	}
	s.syncMu.Lock()
	committed := job.committed
	blockers := len(job.snapshot.Blockers)
	rateLimited := job.rateLimited
	rebuildFailed := job.rebuildErr
	s.syncMu.Unlock()

	switch {
	case rebuildFailed && !committed:
		outcome, phase = SyncOutcomeFailed, SyncPhaseFailed
	case blockers > 0 || dirtyLeft || rateLimited || rebuildFailed:
		outcome, phase = SyncOutcomePartial, SyncPhaseComplete
	default:
		outcome, phase = SyncOutcomeSucceeded, SyncPhaseComplete
	}
}

func (s *Service) finishSync(job *syncJobState, phase, outcome string) {
	s.publishSync(job, SyncEventCompleted, func() {
		job.snapshot.Phase = phase
		job.snapshot.Outcome = outcome
	})
}

func (s *Service) failSync(job *syncJobState, err error) {
	code := string(domain.ErrUnavailable)
	var domainErr *domain.Error
	if errors.As(err, &domainErr) && domainErr != nil {
		code = string(domainErr.Code)
	}
	s.publishSync(job, SyncEventProgress, func() {
		job.snapshot.ErrorCode = code
		job.snapshot.Blockers = append(job.snapshot.Blockers, SyncBlocker{Code: code, Reason: "sync_failed"})
	})
}

func (s *Service) instrumentHistoryTasksFromNeeds(needs []InstrumentRepairNeed) []instrumentHistoryTask {
	maxDays := s.historyMaxDays()
	tasks := make([]instrumentHistoryTask, 0)
	for _, need := range needs {
		if need.RouteStatus != domain.InstrumentRouteOK {
			continue
		}
		identity := InstrumentMarketIdentity{
			ProviderKey:    need.ProviderKey,
			ProviderSymbol: need.ProviderSymbol,
			QuoteCurrency:  need.QuoteCurrency,
			Market:         need.Market,
			InstrumentType: need.InstrumentType,
		}
		for _, rng := range CapHistoryRanges(need.FetchRanges, maxDays) {
			tasks = append(tasks, instrumentHistoryTask{need: need, rng: rng, identity: identity})
		}
	}
	sort.Slice(tasks, func(i, j int) bool {
		if tasks[i].identity.ProviderKey != tasks[j].identity.ProviderKey {
			return tasks[i].identity.ProviderKey < tasks[j].identity.ProviderKey
		}
		if tasks[i].need.InstrumentID.String() != tasks[j].need.InstrumentID.String() {
			return tasks[i].need.InstrumentID.String() < tasks[j].need.InstrumentID.String()
		}
		return string(tasks[i].rng.Start) < string(tasks[j].rng.Start)
	})
	return tasks
}

func uniqueInstrumentIDs(tasks []instrumentHistoryTask) map[domain.InstrumentID]struct{} {
	out := make(map[domain.InstrumentID]struct{})
	for _, task := range tasks {
		out[task.need.InstrumentID] = struct{}{}
	}
	return out
}

func orderedProviderKeys(instrumentTasks []instrumentHistoryTask, fxTasks []fxHistoryTask) []string {
	seen := map[string]struct{}{}
	for _, task := range instrumentTasks {
		seen[strings.ToLower(task.identity.ProviderKey)] = struct{}{}
	}
	for _, task := range fxTasks {
		seen[strings.ToLower(task.identity.ProviderKey)] = struct{}{}
	}
	keys := make([]string, 0, len(seen))
	for key := range seen {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func (s *Service) runInstrumentHistoryPhase(ctx context.Context, job *syncJobState, tasks []instrumentHistoryTask, providerOrder []string, stopped map[string]string) bool {
	for _, providerKey := range providerOrder {
		if stopped[providerKey] != "" {
			continue
		}
		for _, task := range tasks {
			if strings.ToLower(task.identity.ProviderKey) != providerKey {
				continue
			}
			if aborted(ctx) {
				return false
			}
			if reason := stopped[providerKey]; reason != "" {
				item, _ := s.syncInstrumentHistoryItem(ctx, job.snapshot.HouseholdID, task)
				item.Kind = "instrument"
				s.recordItem(job, item, "skipped", reason)
				continue
			}
			ok := s.fetchAndCommitInstrumentRange(ctx, job, task, stopped)
			if !ok && aborted(ctx) {
				return false
			}
		}
	}
	return true
}

func (s *Service) runFXHistoryPhase(ctx context.Context, job *syncJobState, householdID domain.HouseholdID, tasks []fxHistoryTask, stopped map[string]string) bool {
	for _, task := range tasks {
		if aborted(ctx) {
			return false
		}
		providerKey := strings.ToLower(task.identity.ProviderKey)
		if reason := stopped[providerKey]; reason != "" {
			item := syncHistoryItem(fxIdentityKey(task.identity), providerKey, task.rng, nil)
			item.Kind = "fx"
			s.recordItem(job, item, "skipped", reason)
			continue
		}
		if !s.fetchAndCommitFXRange(ctx, job, householdID, task, stopped) && aborted(ctx) {
			return false
		}
	}
	return true
}

func (s *Service) fetchAndCommitInstrumentRange(ctx context.Context, job *syncJobState, task instrumentHistoryTask, stopped map[string]string) bool {
	item, inst := s.syncInstrumentHistoryItem(ctx, job.snapshot.HouseholdID, task)
	target, providerKey := item.TargetKey, item.Provider
	registry := s.syncMarketRegistry(ctx)
	if registry == nil {
		s.recordBlocker(job, newSyncBlocker(item, string(domain.ErrUnavailable), "provider_not_configured"))
		return true
	}
	provider, err := registry.Resolve(task.identity.ProviderKey)
	if err != nil {
		s.recordBlocker(job, newSyncBlocker(item, string(domain.ErrUnavailable), "provider_not_configured"))
		return true
	}
	history, ok := provider.(InstrumentHistoryProvider)
	if !ok {
		s.recordBlocker(job, newSyncBlocker(item, string(domain.ErrUnavailable), "instrument_history_unsupported"))
		return true
	}
	identity := task.identity
	var metal *domain.Instrument
	if inst != nil {
		identity.QuoteCurrency = inst.QuoteCurrency
		if inst.UsesMetalConversion() {
			metal = inst
			identity.QuoteCurrency = "USD"
		}
		identity.InstrumentType = string(inst.Type)
		if identity.Market == "" {
			identity.Market = instrumentMarket(*inst)
		}
	}
	s.beginSyncItem(job, item)
	defer s.publishSync(job, SyncEventProgress, func() { job.snapshot.Current = nil })
	outcome, fetchErr := s.fetchInstrumentHistoryWithRetry(ctx, job, history, identity, task.rng, item, stopped)
	if aborted(ctx) {
		return false
	}
	if fetchErr != nil {
		return true
	}
	if outcome.Status == MappingUnsupported || outcome.Status == MappingInvalid {
		s.recordBlocker(job, newSyncBlocker(item, string(outcome.Status), outcome.Reason))
		item.Kind = "instrument"
		s.recordItem(job, item, "blocked", outcome.Reason)
		return true
	}
	if err := RefuseFailClosedInstrumentHistory(outcome); err != nil {
		s.recordBlocker(job, newSyncBlocker(item, "unsupported_price_basis", "refusing_fail_closed_history"))
		item.Kind = "instrument"
		s.recordItem(job, item, "blocked", "unsupported_price_basis")
		return true
	}
	if metal != nil {
		var conversionErr error
		outcome, conversionErr = s.convertMetalHistory(ctx, job, *metal, task.rng, outcome, stopped)
		if conversionErr != nil {
			s.recordBlocker(job, newSyncBlocker(item, string(domain.ErrUnavailable), "metal_fx_history_unavailable"))
			return !aborted(ctx)
		}
		identity.QuoteCurrency = metal.QuoteCurrency
	}
	if outcome.Reason == HistoryPendingCloseReason {
		// A recheck can span an existing close or an explicitly closed date.
		// Only report and persist gaps the local coverage plan still needs.
		var missing []DateRange
		for _, pending := range outcome.Batch.PendingRanges {
			for _, gap := range task.need.MissingRanges {
				start, end := max(pending.Start, gap.Start), min(pending.End, gap.End)
				if start <= end {
					missing = append(missing, DateRange{Start: start, End: end})
				}
			}
		}
		outcome.Batch.PendingRanges = missing
	}
	if !s.jobMayWrite(job) {
		s.recordBlocker(job, newSyncBlocker(item, string(domain.ErrBackupRestoreBusy), "workspace_fenced"))
		return false
	}
	result, persistErr := s.persistInstrumentHistory(ctx, job, CommitInstrumentHistoryRequest{
		HouseholdID:  job.snapshot.HouseholdID,
		InstrumentID: task.need.InstrumentID,
		Identity:     identity,
		Market:       task.need.Market,
		Outcome:      outcome,
		FetchedAt:    s.clock(),
	}, metal)
	if persistErr != nil {
		if isWorkspaceFence(persistErr) || aborted(ctx) {
			s.recordBlocker(job, newSyncBlocker(item, string(domain.ErrBackupRestoreBusy), "workspace_fenced"))
			return false
		}
		s.recordBlocker(job, newSyncBlocker(item, string(domain.ErrUnavailable), "persist_failed"))
		return true
	}
	s.publishSync(job, SyncEventItem, func() {
		job.snapshot.CompletedRequests++
		if !result.Unchanged {
			job.committed = true
			job.snapshot.CommittedBatches++
		}
		job.snapshot.CompletedTargets++
		if outcome.Reason == HistoryPendingCloseReason && len(outcome.Batch.PendingRanges) > 0 {
			blocker := newSyncBlocker(item, "history_pending", HistoryPendingCloseReason)
			blocker.StartDate, blocker.EndDate = "", ""
			if len(outcome.Batch.PendingRanges) == 1 {
				rng := outcome.Batch.PendingRanges[0]
				blocker.StartDate, blocker.EndDate = string(rng.Start), string(rng.End)
			}
			job.snapshot.Blockers = append(job.snapshot.Blockers, blocker)
			for _, pending := range outcome.Batch.PendingRanges {
				pendingItem := item
				pendingItem.Status, pendingItem.Detail = "blocked", HistoryPendingCloseReason
				pendingItem.StartDate, pendingItem.EndDate = string(pending.Start), string(pending.End)
				job.snapshot.Items = append(job.snapshot.Items, pendingItem)
			}
			return
		}
		job.snapshot.Items = append(job.snapshot.Items, SyncItemProgress{
			TargetKey: target,
			Kind:      "instrument",
			Status:    "fetched",
			Detail:    string(task.rng.Start) + ".." + string(task.rng.End),
			Provider:  providerKey,
		})
	})
	return true
}

func (s *Service) fetchAndCommitFXRange(ctx context.Context, job *syncJobState, householdID domain.HouseholdID, task fxHistoryTask, stopped map[string]string) bool {
	providerKey := strings.ToLower(task.identity.ProviderKey)
	target := fxIdentityKey(task.identity)
	item := syncHistoryItem(target, providerKey, task.rng, nil)
	registry := s.syncMarketRegistry(ctx)
	if registry == nil {
		s.recordBlocker(job, newSyncBlocker(item, string(domain.ErrUnavailable), "provider_not_configured"))
		return true
	}
	provider, err := registry.Resolve(task.identity.ProviderKey)
	if err != nil {
		s.recordBlocker(job, newSyncBlocker(item, string(domain.ErrUnavailable), "provider_not_configured"))
		return true
	}
	history, ok := provider.(FXHistoryProvider)
	if !ok {
		s.recordBlocker(job, newSyncBlocker(item, string(domain.ErrUnavailable), "fx_history_unsupported"))
		return true
	}
	s.beginSyncItem(job, item)
	defer s.publishSync(job, SyncEventProgress, func() { job.snapshot.Current = nil })
	outcome, fetchErr := s.fetchFXHistoryWithRetry(ctx, job, history, task.identity, task.rng, providerKey, stopped)
	if aborted(ctx) {
		return false
	}
	if fetchErr != nil {
		return true
	}
	if outcome.Status == MappingUnsupported || outcome.Status == MappingInvalid {
		s.recordBlocker(job, newSyncBlocker(item, string(outcome.Status), outcome.Reason))
		return true
	}
	if err := RefuseFailClosedFXHistory(outcome); err != nil {
		s.recordBlocker(job, newSyncBlocker(item, "unsupported_mapping", "refusing_fail_closed_history"))
		return true
	}
	if !s.jobMayWrite(job) {
		s.recordBlocker(job, newSyncBlocker(item, string(domain.ErrBackupRestoreBusy), "workspace_fenced"))
		return false
	}
	result, persistErr := s.persistFXHistory(ctx, job, CommitFXHistoryRequest{
		HouseholdID: householdID,
		Identity:    task.identity,
		Outcome:     outcome,
		FetchedAt:   s.clock(),
	})
	if persistErr != nil {
		if isWorkspaceFence(persistErr) || aborted(ctx) {
			s.recordBlocker(job, newSyncBlocker(item, string(domain.ErrBackupRestoreBusy), "workspace_fenced"))
			return false
		}
		s.recordBlocker(job, newSyncBlocker(item, string(domain.ErrUnavailable), "persist_failed"))
		return true
	}
	s.publishSync(job, SyncEventItem, func() {
		job.snapshot.CompletedRequests++
		if !result.Unchanged {
			job.committed = true
			job.snapshot.CommittedBatches++
		}
		job.snapshot.CompletedTargets++
		job.snapshot.Items = append(job.snapshot.Items, SyncItemProgress{
			TargetKey: target,
			Kind:      "fx",
			Status:    "fetched",
			Detail:    string(task.rng.Start) + ".." + string(task.rng.End),
			Provider:  providerKey,
		})
	})
	return true
}

func (s *Service) fetchInstrumentHistoryWithRetry(ctx context.Context, job *syncJobState, history InstrumentHistoryProvider, identity InstrumentMarketIdentity, rng DateRange, item SyncItemProgress, stopped map[string]string) (MappingOutcome[InstrumentDailyObservation], error) {
	var last MappingOutcome[InstrumentDailyObservation]
	for attempt := 1; attempt <= SyncMaxTransientAttempts; attempt++ {
		if aborted(ctx) {
			return MappingOutcome[InstrumentDailyObservation]{}, ctx.Err()
		}
		outcome, err := history.InstrumentDailyHistory(ctx, identity, rng)
		if err == nil {
			return outcome, nil
		}
		handle := s.classifyProviderFetchError(ctx, job, err, item, stopped)
		if handle == fetchStopProvider || handle == fetchFail {
			return MappingOutcome[InstrumentDailyObservation]{}, err
		}
		if handle == fetchAbort {
			return MappingOutcome[InstrumentDailyObservation]{}, ctx.Err()
		}
		if attempt == SyncMaxTransientAttempts {
			s.recordBlocker(job, newSyncBlocker(item, string(domain.ErrProviderUnavailable), "transient_retries_exhausted"))
			return last, err
		}
		if sleepErr := s.sleepSync(ctx, syncBackoff(attempt)); sleepErr != nil {
			return MappingOutcome[InstrumentDailyObservation]{}, sleepErr
		}
		last = outcome
	}
	return last, &domain.Error{Code: domain.ErrProviderUnavailable, Message: "provider is unavailable"}
}

func (s *Service) fetchFXHistoryWithRetry(ctx context.Context, job *syncJobState, history FXHistoryProvider, identity FXMarketIdentity, rng DateRange, providerKey string, stopped map[string]string) (MappingOutcome[FXDailyObservation], error) {
	item := syncHistoryItem(fxIdentityKey(identity), providerKey, rng, nil)
	var last MappingOutcome[FXDailyObservation]
	for attempt := 1; attempt <= SyncMaxTransientAttempts; attempt++ {
		if aborted(ctx) {
			return MappingOutcome[FXDailyObservation]{}, ctx.Err()
		}
		outcome, err := history.FXDailyHistory(ctx, identity, rng)
		if err == nil {
			return outcome, nil
		}
		handle := s.classifyProviderFetchError(ctx, job, err, item, stopped)
		if handle == fetchStopProvider || handle == fetchFail {
			return MappingOutcome[FXDailyObservation]{}, err
		}
		if handle == fetchAbort {
			return MappingOutcome[FXDailyObservation]{}, ctx.Err()
		}
		if attempt == SyncMaxTransientAttempts {
			s.recordBlocker(job, newSyncBlocker(item, string(domain.ErrProviderUnavailable), "transient_retries_exhausted"))
			return last, err
		}
		if sleepErr := s.sleepSync(ctx, syncBackoff(attempt)); sleepErr != nil {
			return MappingOutcome[FXDailyObservation]{}, sleepErr
		}
		last = outcome
	}
	return last, &domain.Error{Code: domain.ErrProviderUnavailable, Message: "provider is unavailable"}
}

type fetchHandle int

const (
	fetchRetry fetchHandle = iota
	fetchStopProvider
	fetchFail
	fetchAbort
)

func (s *Service) classifyProviderFetchError(ctx context.Context, job *syncJobState, err error, item SyncItemProgress, stopped map[string]string) fetchHandle {
	if aborted(ctx) {
		return fetchAbort
	}
	code := providerErrorCode(err)
	switch code {
	case domain.ErrProviderRateLimit:
		stopped[item.Provider] = "rate_limited"
		next := s.clock().Add(time.Hour)
		s.publishSync(job, SyncEventItem, func() {
			job.rateLimited = true
			job.snapshot.NextEligibilityAt = &next
			job.snapshot.Blockers = append(job.snapshot.Blockers, newSyncBlocker(item, string(code), "rate_limited"))
			job.snapshot.Items = append(job.snapshot.Items, SyncItemProgress{TargetKey: item.TargetKey, Status: "rate_limited", Provider: item.Provider})
		})
		return fetchStopProvider
	case domain.ErrProviderAuthentication:
		stopped[item.Provider] = "authentication"
		s.recordBlocker(job, newSyncBlocker(item, string(code), "provider_authentication"))
		return fetchStopProvider
	case domain.ErrProviderUnavailable:
		return fetchRetry
	default:
		s.recordBlocker(job, newSyncBlocker(item, string(code), "provider_error"))
		return fetchFail
	}
}

func (s *Service) runSyncLatest(ctx context.Context, job *syncJobState, request SyncRequest, work *marketSyncWork, kind RefreshTargetKind, stopped map[string]string) {
	var targets []refreshTarget
	if work != nil {
		targets = work.latest
	} else {
		var err error
		targets, err = s.syncLatestTargets(ctx, request)
		if err != nil {
			s.recordBlocker(job, SyncBlocker{TargetKey: "latest", Code: string(domain.ErrUnavailable), Reason: "latest_plan_failed"})
			return
		}
	}
	var selected []refreshTarget
	for _, target := range targets {
		if target.kind != kind {
			continue
		}
		detail := refreshDetail(target)
		if target.skip {
			s.publishSync(job, SyncEventItem, func() { job.snapshot.Items = append(job.snapshot.Items, detail) })
			continue
		}
		provider := target.providerKey
		if provider == "" {
			provider = s.syncFXProvider(ctx)
		}
		if reason := stopped[strings.ToLower(provider)]; reason != "" {
			detail.Kind, detail.Provider = string(kind), provider
			s.recordItem(job, detail, "skipped", reason)
			continue
		}
		selected = append(selected, target)
	}
	var failedDetails map[string]SyncItemProgress
	ctx = WithRefreshProgress(ctx, func(item SyncItemProgress) {
		if item.Status == "running" {
			s.beginSyncItem(job, item)
		} else {
			if item.Status == string(RefreshFailed) || item.Status == string(RefreshRateLimited) {
				if failedDetails == nil {
					failedDetails = make(map[string]SyncItemProgress)
				}
				failedDetails[item.TargetKey] = item
			}
			s.publishSync(job, SyncEventItem, func() { job.snapshot.Items = append(job.snapshot.Items, item); job.snapshot.Current = nil })
		}
	})
	if aborted(ctx) {
		return
	}
	result := s.refreshTargets(context.WithValue(ctx, syncLatestKey{}, true), selected)
	attempted := map[string]bool{}
	for _, item := range result.Items {
		if item.Status != RefreshSkipped {
			attempted[item.TargetKey] = true
		}
	}
	var completed []refreshTarget
	for _, target := range selected {
		if attempted[target.key] {
			completed = append(completed, target)
		}
	}
	s.publishSync(job, SyncEventProgress, func() { job.snapshot.CompletedRequests += s.latestRequestEstimate(ctx, completed) })
	s.applyLatestRefreshResult(job, result, failedDetails)
}

func (s *Service) applyLatestRefreshResult(job *syncJobState, result RefreshResult, failedDetails map[string]SyncItemProgress) {
	for _, item := range result.Items {
		if item.Status == RefreshFailed || item.Status == RefreshRateLimited {
			detail := failedDetails[item.TargetKey]
			detail.TargetKey = item.TargetKey
			s.recordBlocker(job, newSyncBlocker(detail, string(item.ErrorCode), "latest_failed"))
		}
		if item.Status == RefreshRateLimited {
			s.publishSync(job, SyncEventItem, func() {
				job.rateLimited = true
				next := s.clock().Add(time.Hour)
				job.snapshot.NextEligibilityAt = &next
			})
		}
	}
}

func (s *Service) persistInstrumentHistory(ctx context.Context, job *syncJobState, request CommitInstrumentHistoryRequest, metal *domain.Instrument) (CommitHistoryResult, error) {
	writer, err := s.historyWriter()
	if err != nil {
		return CommitHistoryResult{}, err
	}
	var result CommitHistoryResult
	err = s.persistRefreshWrite(ctx, job.epoch, func(ctx context.Context) error {
		if s.workspaceIdentity() != job.workspace {
			return backupRestoreBusy()
		}
		persist := func() error {
			var persistErr error
			result, persistErr = writer.PersistInstrumentHistory(ctx, request)
			return persistErr
		}
		if metal != nil {
			return s.withReviewedMetalFXPolicy(ctx, *metal, persist)
		}
		return persist()
	})
	return result, err
}

func (s *Service) persistFXHistory(ctx context.Context, job *syncJobState, request CommitFXHistoryRequest) (CommitHistoryResult, error) {
	writer, err := s.historyWriter()
	if err != nil {
		return CommitHistoryResult{}, err
	}
	var result CommitHistoryResult
	err = s.persistRefreshWrite(ctx, job.epoch, func(ctx context.Context) error {
		if s.workspaceIdentity() != job.workspace {
			return backupRestoreBusy()
		}
		var persistErr error
		result, persistErr = writer.PersistFXHistory(ctx, request)
		return persistErr
	})
	return result, err
}

func (s *Service) jobMayWrite(job *syncJobState) bool {
	if s.refreshEpoch.Load() != job.epoch {
		return false
	}
	return s.workspaceIdentity() == job.workspace
}

func (s *Service) recordBlocker(job *syncJobState, blocker SyncBlocker) {
	s.publishSync(job, SyncEventItem, func() {
		job.snapshot.Blockers = append(job.snapshot.Blockers, blocker)
		if current := job.snapshot.Current; current != nil && current.TargetKey == blocker.TargetKey {
			item := *current
			item.Status = "failed"
			item.Detail = blocker.Code
			job.snapshot.Items = append(job.snapshot.Items, item)
		}
	})
}

func (s *Service) recordItem(job *syncJobState, item SyncItemProgress, status, detail string) {
	item.Status, item.Detail = status, detail
	s.publishSync(job, SyncEventItem, func() {
		job.snapshot.Items = append(job.snapshot.Items, item)
	})
}

func aborted(ctx context.Context) bool {
	return ctx.Err() != nil
}

func providerErrorCode(err error) domain.ErrorCode {
	var domainErr *domain.Error
	if errors.As(err, &domainErr) && domainErr != nil {
		return domainErr.Code
	}
	return domain.ErrProviderUnavailable
}

func isWorkspaceFence(err error) bool {
	var domainErr *domain.Error
	return errors.As(err, &domainErr) && domainErr != nil && domainErr.Code == domain.ErrBackupRestoreBusy
}

func syncBackoff(attempt int) time.Duration {
	wait := 50 * time.Millisecond
	for i := 1; i < attempt; i++ {
		wait *= 2
	}
	return wait
}

func fxIdentityKey(identity FXMarketIdentity) string {
	return "fx:" + fxPairKey(identity.BaseCurrency, identity.QuoteCurrency)
}
