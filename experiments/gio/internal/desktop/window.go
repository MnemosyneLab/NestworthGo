package desktop

import (
	"context"
	"image"
	"math"
	"sync"
	"time"

	"gioui.org/app"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/accessibility"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/pilot"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/preferences"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/settings"
	historyapi "github.com/waltwang/nestworth-go/internal/wailsapi/history"
	"github.com/waltwang/nestworth-go/internal/wailsapi/native"
	quoteapi "github.com/waltwang/nestworth-go/internal/wailsapi/quote"
	"github.com/waltwang/nestworth-go/internal/wailsapi/reconciliation"
	recoveryapi "github.com/waltwang/nestworth-go/internal/wailsapi/recovery"
)

// Run serves the native window and joins pending work before returning to the database owner.
func Run(ctx context.Context, service *application.Service, prefs *preferences.Service, receipts *pilot.CashReceiptStore, clock func() time.Time, wordmark, mark image.Image, integrations Integrations) error {
	ctx, cancel := context.WithCancel(ctx)
	cancelUI := func() {
		cancel()
		if integrations.Cloud != nil {
			// A queued UI request can be waiting for a scheduled cleanup's
			// manager lock. Its cancellation alone cannot release that lock.
			integrations.Cloud.CancelCleanup()
		}
	}
	window := new(app.Window)
	state := newPreferenceState(ctx, prefs, window.Invalidate)
	state.setLanguage = service.SetUILanguage
	stopWatching := preferences.WatchSystemChanges(state.systemUpdate)
	state.reload()
	directory := newDirectoryPage(
		newMembersList(ctx, service, window.Invalidate),
		newInstitutionsPage(ctx, service, window.Invalidate),
		newGroupsList(ctx, service, window.Invalidate),
	)
	timeline := newLedgerHistory(ctx, service, clock, window.Invalidate)
	timeline.investment = &accountInvestment{service: service}
	timeline.reads.repeatAPI = historyapi.NewService(service)
	recovery := &cashReceiptRecovery{ctx: ctx, store: receipts, reader: service, invalidate: window.Invalidate}
	timeline.cashMovements.recovery = recovery
	recovery.read()
	overview := newOverviewPage(ctx, service, clock, window.Invalidate)
	wealthHistory := newWealthHistoryPage(ctx, service, clock, window.Invalidate)
	returns := &returnAnalysisPage{ctx: ctx, reader: service, clock: clock, invalidate: window.Invalidate}
	assets := &assetChangesPage{ctx: ctx, reader: service, clock: clock, invalidate: window.Invalidate}
	marketData := &marketDataPage{ctx: ctx, reader: service, invalidate: window.Invalidate,
		manual: marketManualQuotes{service: service, clock: clock}, latest: marketLatest{service: service},
		quoteHistoryReader: service, quoteHistoryClock: clock, fxSourceWriter: service, instrumentSources: service,
		agentReader: service, closedDateWriter: quoteapi.NewService(service)}
	healthRepair := &dataHealthRepair{service: service, latestBusy: func() bool { return marketData.latest.request != nil }}
	marketData.sync = healthRepair
	service.SetMarketDataSyncListener(func(event string, _ application.SyncJobSnapshot) {
		healthRepair.revision.Add(1)
		window.Invalidate()
		if event == application.SyncEventCompleted && integrations.MCP != nil {
			integrations.MCP.events.changed()
		}
	})
	dataHealth := &dataHealthPage{ctx: ctx, reader: service, invalidate: window.Invalidate, repair: healthRepair,
		snapshots: dataHealthSnapshots{service: service}}
	portfolio := newPortfolioPage(ctx, service, window.Invalidate)
	portfolio.investment, portfolio.clock = &accountInvestment{service: service}, clock
	tasks := newTasksPage(ctx, service, window.Invalidate)
	tasks.holdingRecon = &holdingReconciliation{service: reconciliation.NewService(service), ledger: service, clock: clock}
	tasks.checks = service
	funds := newAvailableFundsPage(ctx, service, window.Invalidate)
	funds.reservationLedger = service
	funds.productLedger, funds.productClock = service, clock
	funds.productPage = newProductDetailPage(ctx, service, window.Invalidate)
	funds.productPage.receipts, funds.productPage.clock = service, clock
	funds.productPage.valuations = service
	funds.productPage.termsLedger = service
	accounts := newAccountsPage(ctx, service, clock, window.Invalidate)
	accounts.productLedger = service
	accounts.creation = &balanceAccountCreation{service: service}
	accounts.maintenance = &accountMaintenance{service: service}
	accounts.cashBalance = &accountCashBalance{service: service}
	accounts.investment = &accountInvestment{service: service}
	accounts.balanceTarget = &accountBalanceTarget{service: service}
	accounts.liabilityPosting = &accountLiabilityPosting{service: service}
	accounts.statement = &accountStatement{service: reconciliation.NewService(service), origin: service}
	onboarding := newOnboardingPage(ctx, service, clock, window.Invalidate)
	onboarding.read()
	shell := newShell(wordmark, mark, ledgerPages{directory: directory, history: timeline, overview: overview, wealthHistory: wealthHistory, returns: returns, assets: assets, marketData: marketData, dataHealth: dataHealth, funds: funds, tasks: tasks, accounts: accounts, portfolio: portfolio, prefs: state,
		version: service.MobileDataVersion})
	shell.historyLedgerWatch = startHistoryLedgerWatcher(ctx, service.MobileDataVersion, clock, window.Invalidate)
	shell.attachAssistant(ctx, integrations.Assistant, window.Invalidate)
	if integrations.Mobile != nil {
		shell.settingsPage.mobile.service = integrations.Mobile
	}
	detachExternal := attachExternalIntegrations(shell, integrations, window.Invalidate)
	defer detachExternal()
	backup := &shell.settingsPage.backup
	*backup = newSettingsBackup(service, integrations.Recovery, integrations.Store, window.Invalidate, nil, nil)
	// Capture the current refresh's cancellation and completion channel on
	// the frame thread, then call the shared refresh gate on the I/O worker
	// only after a destination file is selected or restore is confirmed.
	backup.refreshFactory = func() native.RefreshGate {
		stop, done := marketData.latest.stop, marketData.latest.done
		return backupRefreshGate(func() {
			if stop != nil {
				stop()
			}
			service.CancelMarketDataSyncAndWait()
			if done != nil {
				<-done
			}
		})
	}
	shell.settingsPage.cloud.service = integrations.Cloud
	shell.settingsPage.cloud.openRestore = func(preview recoveryapi.RestorePreviewDTO) {
		backup.showPreview(preview, restoreCloud)
		backup.externalRestoreFocus = shell.settingsPage.cloud.restoreFocus
	}
	backup.onCloudError = func(problem i18n.MessageID) { shell.settingsPage.cloud.problem = problem }
	onboarding.backup = backup
	// No UI worker may use the database after a confirmed restore closes
	// it. Restore uses a distinct worker group so this drain cannot wait
	// for itself. The frame loop freezes normal page work during commit.
	stopUI := sync.OnceFunc(func() {
		stopWatching()
		cancelUI()
		<-shell.historyLedgerWatch.done
		service.CancelMarketDataSyncAndWait()
		state.wait()
		directory.wait()
		timeline.model.Wait()
		timeline.reads.workers.Wait()
		timeline.cashMovements.workers.Wait()
		recovery.workers.Wait()
		overview.workers.Wait()
		wealthHistory.workers.Wait()
		returns.workers.Wait()
		assets.workers.Wait()
		marketData.workers.Wait()
		dataHealth.workers.Wait()
		service.SetMarketDataSyncListener(nil)
		portfolio.workers.Wait()
		tasks.workers.Wait()
		funds.workers.Wait()
		funds.productPage.workers.Wait()
		accounts.workers.Wait()
		accounts.detail.cashActions.form.workers.Wait()
		onboarding.workers.Wait()
		if shell.assistantPanel != nil {
			shell.assistantPanel.workers.Wait()
		}
	})
	defer func() {
		backup.wait()
		stopUI()
	}()
	if integrations.Recovery != nil {
		integrations.Recovery.SetBeforeRestore(func(ctx context.Context) error {
			defer stopUI()
			if integrations.BeforeRestore != nil {
				return integrations.BeforeRestore(ctx)
			}
			return nil
		})
	}
	shell.settingsPage.data = settingsDataRebuild{
		cancelLatest: func() {
			latest := &marketData.latest
			if latest.stop != nil {
				latest.stopping = true
				latest.stop()
			}
		},
		run: func(ctx context.Context) (application.DerivedDataRebuildResult, error) {
			service.CancelMarketDataSyncAndWait()
			return service.RebuildDerivedData(ctx)
		},
	}
	shell.onboarding = onboarding
	return shell.run(window, prefs, cancelUI)
}

func (s *shell) run(window *app.Window, prefs *preferences.Service, cancel context.CancelFunc) error {
	initial := prefs.WindowSize()
	window.Option(app.Title(pilot.DisplayName), app.Size(unit.Dp(initial.X), unit.Dp(initial.Y)),
		app.MinSize(settings.MinWindowWidth, settings.MinWindowHeight))

	pending := make(chan image.Point, 1)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		for size := range pending {
			prefs.RememberWindowSize(s.prefs.ctx, size)
		}
	}()
	var lastSize image.Point
	defer func() {
		finishWindowWorkers(cancel, pending, finished, s.prefs.wait, func() {
			// A Settings reset already in progress may have restored defaults.
			// Flush the actual closing size after earlier writes settle, using
			// a fresh context. Never alter presentation during restore.
			if lastSize != (image.Point{}) && !s.settingsPage.backup.committing() {
				prefs.RememberWindowSize(context.Background(), lastSize)
			}
		})
	}()

	chrome := newNativeTitlebar(window)
	defer chrome.Close()
	menu := newNativeMenu(window)
	defer menu.Close()
	s.settingsPage.backup.quit = func() { menu.RequestClose(window) }
	ax := accessibility.New(window)
	defer ax.Close()
	var ops op.Ops
	events := newWindowEvents(window.Event, menu.Closed())
	for {
		next, open := events.Next()
		if !open {
			return nil
		}
		switch event := next.(type) {
		case app.DestroyEvent:
			return event.Err
		case app.ViewEvent:
			ax.View(event)
			chrome.View(event)
			menu.View(event)
		case app.ConfigEvent:
			if event.Config.Mode == app.Minimized && s.assistantPanel != nil {
				s.assistantPanel.cancelVoice()
			}
			chrome.Config()
			if !event.Config.Focused && s.overlay.Trigger != nil {
				s.overlay.Close()
				window.Invalidate()
			}
		case app.FrameEvent:
			s.titlebar = chrome.Metrics(event.Size)
			size := image.Pt(int(math.Round(float64(event.Metric.PxToDp(event.Size.X)))),
				int(math.Round(float64(event.Metric.PxToDp(event.Size.Y)))))
			if !s.settingsPage.backup.committing() && chrome.FrameSizeValid() && size != lastSize && preferences.ValidWindowSize(size) {
				lastSize = size
				// Keep the newest resize queued without blocking the render loop.
				select {
				case <-pending:
				default:
				}
				pending <- size
			}
			gtx := ax.Begin(app.NewContext(&ops, event))
			s.layout(gtx)
			menu.Language(s.preferences.language)
			// Queue the native hit regions before releasing this frame to AppKit.
			chrome.Publish(s.onboarding == nil, s.preferences.dark, event.Size, event.Metric, s.titlebarDrags())
			s.settingsPage.backup.completeFrame(func() { event.Frame(gtx.Ops) }, func() { ax.Publish(gtx) }, chrome.AfterFrame)
		}
	}
}

// Integration work shares the preference worker group. Cancel its context
// before waiting: an active connection test or retention operation must not
// hold window shutdown until the provider responds and only then be cancelled.
func finishWindowWorkers(cancel context.CancelFunc, pending chan image.Point, finished <-chan struct{}, wait, flush func()) {
	cancel()
	close(pending)
	<-finished
	wait()
	flush()
}
