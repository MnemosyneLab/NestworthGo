package desktop

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/waltwang/nestworth-go/internal/settings"
	historyapi "github.com/waltwang/nestworth-go/internal/wailsapi/history"
)

func TestHistoryLedgerWatcherChecksWithoutDrawingAndStopsOffRoute(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		var version, samples, wakes atomic.Int32
		version.Store(1)
		read := func() string {
			samples.Add(1)
			if version.Load() == 1 {
				return "initial"
			}
			return "changed"
		}
		w := startHistoryLedgerWatcher(ctx, read, time.Now, func() { wakes.Add(1) })
		defer func() { cancel(); <-w.done }()

		w.update(historyLedgerFrame{active: true, version: "initial"})
		synctest.Wait()
		time.Sleep(3 * ledgerPollInterval)
		synctest.Wait()
		if samples.Load() < 3 || wakes.Load() != 0 {
			t.Fatalf("stable ledger: %d checks, %d wake requests", samples.Load(), wakes.Load())
		}

		version.Store(2)
		time.Sleep(ledgerPollInterval)
		synctest.Wait()
		if wakes.Load() != 1 {
			t.Fatalf("a changed version should request a frame, got %d", wakes.Load())
		}
		// Simulate Gio coalescing the request with a frame that had already
		// sampled the old version. Only frame acknowledgement ends retries.
		time.Sleep(ledgerPollInterval)
		synctest.Wait()
		if wakes.Load() != 2 {
			t.Fatalf("a lost redraw should be retried, got %d requests", wakes.Load())
		}
		w.update(historyLedgerFrame{active: true, version: "changed"})
		synctest.Wait()
		time.Sleep(ledgerPollInterval)
		synctest.Wait()
		if wakes.Load() != 2 {
			t.Fatal("watcher requested a frame after the new version was acknowledged")
		}
		w.update(historyLedgerFrame{})
		synctest.Wait()
		before := samples.Load()
		time.Sleep(3 * ledgerPollInterval)
		synctest.Wait()
		if samples.Load() != before || wakes.Load() != 2 {
			t.Fatal("watcher still sampled or requested a frame after leaving Ledger activity")
		}

		w.update(historyLedgerFrame{active: true, version: "changed"})
		synctest.Wait()
		if samples.Load() == before || wakes.Load() != 2 {
			t.Fatal("returning to Ledger activity did not restart quiet checks")
		}
		cancel()
		<-w.done
		before = samples.Load()
		time.Sleep(3 * ledgerPollInterval)
		if samples.Load() != before || wakes.Load() != 2 {
			t.Fatal("watcher sampled or requested a frame after shutdown")
		}
	})
}

func TestHistoryLedgerWatcherWakesOnLedgerMidnightAndWallClockResume(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		location := time.FixedZone("history", 8*60*60)
		start := time.Date(2026, time.December, 1, 23, 59, 59, 750_000_000, location)
		boot := time.Now()
		var wallJump atomic.Int64
		now := func() time.Time { return start.Add(time.Since(boot) + time.Duration(wallJump.Load())) }
		var wakes atomic.Int32
		w := startHistoryLedgerWatcher(ctx, func() string { return "stable" }, now, func() { wakes.Add(1) })
		defer func() { cancel(); <-w.done }()
		ack := func() {
			w.update(historyLedgerFrame{active: true, version: "stable", location: location, day: civilDayAt(now(), location)})
			synctest.Wait()
		}
		advance := func(delay time.Duration) { time.Sleep(delay); synctest.Wait() }

		ack()
		advance(249 * time.Millisecond)
		if wakes.Load() != 0 {
			t.Fatal("render requested before the ledger's midnight")
		}
		advance(time.Millisecond)
		if wakes.Load() != 1 {
			t.Fatalf("midnight was not requested precisely: got %d requests", wakes.Load())
		}
		ack()
		// Model a wall clock that advanced during real-world system sleep
		// while the poll timer's monotonic clock was paused.
		wallJump.Store(int64(36 * time.Hour))
		advance(ledgerPollInterval)
		if wakes.Load() != 2 {
			t.Fatal("post-resume check missed the changed civil day")
		}
		ack()
		advance(ledgerPollInterval)
		if wakes.Load() != 2 {
			t.Fatal("same civil day kept requesting frames")
		}
	})
}

func TestLedgerDateCheckAtSkippedMidnight(t *testing.T) {
	zone, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Fatal(err)
	}
	boundary := time.Date(2026, time.September, 6, 4, 0, 0, 0, time.UTC)
	before := boundary.Add(-time.Millisecond).In(zone)
	if after := boundary.In(zone); before.Day() == after.Day() || after.Hour() != 1 {
		t.Fatalf("test does not straddle a skipped midnight: %v to %v", before, after)
	}
	if got := nextLedgerDateCheck(before); !got.Equal(boundary) {
		t.Fatalf("ledger civil day checks at %v; want %v", got, boundary)
	}
}

func TestLedgerActivityWaitsForRealVersionChangeAndReadsBackUnconfirmedWrite(t *testing.T) {
	service, _, _, bank := seedBankBalanceFixture(t, true)
	ctx, cancel := context.WithCancel(t.Context())
	clock := func() time.Time { return accountTestClock }
	ledger := newLedgerHistory(ctx, service, clock, func() {})
	wake := make(chan struct{}, 1)
	h := newShellHarnessWithPages(t, ledgerPages{history: ledger, version: service.MobileDataVersion})
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	h.shell.trail = newNavigationTrail(historyRoute)
	h.now = clock()
	w := startHistoryLedgerWatcher(ctx, service.MobileDataVersion, clock, func() {
		select {
		case wake <- struct{}{}:
		default:
		}
	})
	h.shell.historyLedgerWatch = w
	t.Cleanup(func() { cancel(); <-w.done; ledger.model.Wait(); ledger.reads.workers.Wait() })

	settle := func() {
		for range 4 {
			h.frame()
			ledger.model.Wait()
			ledger.reads.workers.Wait()
		}
		h.frame()
	}
	settle()
	if at, requested := h.router.WakeupTime(); requested {
		t.Fatalf("settled Ledger activity requested an idle frame at %v", at)
	}
	if got := len(ledger.model.Rows()); got != 0 {
		t.Fatalf("expected the empty synthetic activity list, got %d", got)
	}
	app := historyapi.NewService(service)
	note := "Synthetic write without a callback"
	unconfirmed := errors.New("synthetic confirmation lost after commit")
	err := service.WithWrite(ctx, func(ctx context.Context) error {
		_, err := app.RecordChange(ctx, historyapi.ChangeCommandRequest{
			Kind: historyapi.ChangeMoneyAdded, AccountID: bank.String(), Amount: "5",
			Currency: "USD", Reason: "income", EffectiveAt: clock().Format(time.RFC3339),
			Note: &note,
		})
		if err != nil {
			return err
		}
		return unconfirmed
	})
	if !errors.Is(err, unconfirmed) {
		t.Fatalf("could not commit the synthetic write: %v", err)
	}
	select {
	case <-wake:
	case <-time.After(4 * ledgerPollInterval):
		t.Fatal("watcher did not request a native redraw after the unconfirmed write")
	}
	settle()
	assertPageLabel(t, &h.router, note)
	if h.shell.seenLedgerVersion != service.MobileDataVersion() {
		t.Fatal("frame did not consume the changed version")
	}
}
