package desktop

import (
	"image"
	"testing"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/settings"
)

func TestMarketSyncDetailsGroupsSpecificCausesAndDisjointDates(t *testing.T) {
	const instrument = "instrument:synthetic"
	const provider = "yahoo_finance"
	items := []application.SyncItemProgress{
		{TargetKey: instrument, Label: "Harbor Equity", Provider: provider, Kind: "history_instrument", Status: "blocked", Detail: "missing_history", StartDate: "2026-11-25"},
		{TargetKey: instrument, Label: "Harbor Equity", Provider: provider, Kind: "history_instrument", Status: "blocked", Detail: "missing_history", StartDate: "2026-11-27"},
		{TargetKey: instrument, Label: "Harbor Equity", Provider: provider, Kind: "latest_instrument", Status: "cached"},
		{TargetKey: "fx/SGD/USD", Provider: "frankfurter", Kind: "history_fx", Status: "planned", StartDate: "2026-11-27"},
		{TargetKey: "instrument:successful", Symbol: "DEMO", Kind: "history_instrument", Status: "fetched"},
	}
	blockers := []application.SyncBlocker{
		{TargetKey: instrument, Provider: provider, Reason: "missing_history"},
		{TargetKey: "instrument/synthetic", Provider: provider, Reason: "history_pending", StartDate: "2026-11-27", EndDate: "2026-11-27"},
		{TargetKey: instrument, Provider: provider, Reason: "latest_failed", Code: "provider_authentication"},
		{TargetKey: "fx", Label: "SGD/USD", Provider: "frankfurter", Reason: "provider_not_configured"},
		{TargetKey: "snapshots", Reason: "snapshot_incomplete", StartDate: "2026-11-27"},
	}
	details := groupMarketSyncDetails(nil, items, blockers)
	if details.affected != 3 || len(details.targets) != 4 {
		t.Fatalf("affected %d, groups %+v", details.affected, details.targets)
	}
	equity, fx, snapshot, success := details.targets[0], details.targets[1], details.targets[2], details.targets[3]
	if equity.displayLabel(i18n.English) != "Harbor Equity" || fx.displayLabel(i18n.English) != "SGD/USD" ||
		snapshot.displayLabel(i18n.English) != "Historical valuation snapshots" || success.displayLabel(i18n.English) != "DEMO" {
		t.Fatalf("wrong grouped labels: %+v", details.targets)
	}
	causes := equity.issueLines()
	if len(causes) != 2 || causes[0].reason != i18n.MarketSyncNoHistoricalClose || len(causes[0].dates) != 2 ||
		causes[0].dates[0].start != "2026-11-25" || causes[0].dates[1].end != "2026-11-27" ||
		causes[1].reason != i18n.MarketSyncProviderAuthentication || !causes[1].latest {
		t.Fatalf("missing or merged issue evidence: %+v", causes)
	}
	if len(equity.work) != 1 || equity.work[0].status != i18n.MarketWorkCached || !equity.work[0].latest ||
		len(fx.work) != 1 || fx.work[0].status != i18n.MarketWorkPlanned {
		t.Fatalf("sync work was lost or repeated: equity %+v, FX %+v", equity.work, fx.work)
	}
}

func TestMarketSyncSheetsShowReadableIssueEvidence(t *testing.T) {
	provider := &refreshTestProvider{}
	h, market, _, _ := newMarketOperationsHarness(t, provider, true)
	h.size = image.Pt(1280, 1000)
	h.shell.prefs.saved.Language = settings.LanguageZhCN
	const rawTarget = "instrument:debb46bf-a9f5-413e-a768-ef7bb3a52d88"
	issue := application.SyncBlocker{
		TargetKey: rawTarget, Label: "Harbor ETF", Provider: "yahoo_finance",
		Reason: "missing_history", Code: "history_pending",
		StartDate: "2026-11-25", EndDate: "2026-11-25",
	}
	market.sync.job = application.SyncJobSnapshot{
		JobID: "synthetic", Sequence: 3, Outcome: application.SyncOutcomePartial,
		CompletedTargets: 1, TargetCount: 1,
		Blockers: []application.SyncBlocker{issue, issue, {TargetKey: "snapshots", Reason: "snapshot_incomplete"}},
	}
	market.openMarketOperation(marketDataRoute, marketSyncDetails, &market.syncDetails)
	h.frame()
	assertPageLabel(t, &h.router, "历史同步明细")
	assertPageLabel(t, &h.router, "需要处理的项目 · 2")
	title := assertPageLabel(t, &h.router, "Harbor ETF")
	reason := assertPageLabel(t, &h.router, "数据提供方未返回所选日期的历史收盘价。")
	snapshot := assertPageLabel(t, &h.router, "历史估值快照")
	if title.Min.Y >= reason.Min.Y || reason.Min.Y >= snapshot.Min.Y {
		t.Fatalf("reason is outside its instrument row: %v, %v, %v", title, reason, snapshot)
	}
	assertPageLabelContains(t, &h.router, "2026-11-25", "Yahoo Finance")
	assertPageLabel(t, &h.router, "部分历史快照仍缺少已验证的估值数据。")
	for _, old := range []string{"请在数据健康中检查此前置条件。", rawTarget, issue.Code} {
		if findPageLabel(&h.router, old) != nil {
			t.Fatalf("unexpected legacy or internal label %q", old)
		}
	}
	market.closeMarketOperation()
	market.sync.plan = &application.SyncPlanPreview{
		EstimatedRequestCount: 1, Unresolved: []application.SyncBlocker{issue},
	}
	market.openMarketOperation(marketDataRoute, marketSyncPreview, &market.previewSync)
	h.frame()
	assertPageLabel(t, &h.router, "Harbor ETF")
	assertPageLabel(t, &h.router, "数据提供方未返回所选日期的历史收盘价。")

	market.closeMarketOperation()
	market.sync.owner = dataHealthRoute
	market.sync.plan = &application.SyncPlanPreview{
		Unresolved: []application.SyncBlocker{{
			TargetKey: "fx", Label: "SGD/USD", Provider: "frankfurter", Reason: "provider_not_configured",
		}},
	}
	health := &dataHealthPage{ctx: t.Context(), repair: market.sync, report: &application.MarketDataHealthReport{}}
	h = newShellHarnessWithPages(t, ledgerPages{marketData: market, dataHealth: health})
	h.shell.trail = newNavigationTrail(dataHealthRoute)
	h.shell.prefs.saved.Language = settings.LanguageZhCN
	h.frame()
	assertPageLabel(t, &h.router, "需要处理的项目 · 1")
	assertPageLabel(t, &h.router, "SGD/USD")
	assertPageLabel(t, &h.router, "需要设置数据提供方")
	assertPageLabel(t, &h.router, "Frankfurter")
}
