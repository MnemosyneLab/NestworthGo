package desktop

import (
	"context"
	"sync"
	"time"
)

const ledgerPollInterval = time.Second

type ledgerCivilDay struct {
	year  int
	month time.Month
	day   int
}

func civilDayAt(now time.Time, location *time.Location) ledgerCivilDay {
	if location == nil {
		return ledgerCivilDay{}
	}
	y, m, d := now.In(location).Date()
	return ledgerCivilDay{y, m, d}
}

type historyLedgerFrame struct {
	active   bool
	version  string
	location *time.Location
	day      ledgerCivilDay
}

// historyLedgerWatcher checks writes that have no workspace notification.
// Only the window goroutine consumes versions and starts replacement reads.
type historyLedgerWatcher struct {
	version    func() string
	clock      func() time.Time
	invalidate func()
	changed    chan struct{}
	done       chan struct{}

	mu      sync.Mutex
	frame   historyLedgerFrame
	sampled historyLedgerFrame
}

func startHistoryLedgerWatcher(ctx context.Context, version func() string, clock func() time.Time, invalidate func()) *historyLedgerWatcher {
	w := &historyLedgerWatcher{
		version: version, clock: clock, invalidate: invalidate,
		changed: make(chan struct{}, 1), done: make(chan struct{}),
	}
	go w.run(ctx)
	return w
}

func (w *historyLedgerWatcher) update(frame historyLedgerFrame) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.frame == frame {
		return
	}
	if !frame.active || w.frame.location != frame.location {
		w.sampled = historyLedgerFrame{}
	}
	w.frame = frame
	select {
	case w.changed <- struct{}{}:
	default:
	}
}

func (w *historyLedgerWatcher) run(ctx context.Context) {
	defer close(w.done)
	timer := time.NewTimer(ledgerPollInterval)
	timer.Stop()
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-w.changed:
		case <-timer.C:
		}
		if ctx.Err() != nil {
			return
		}
		timer.Stop()
		if interval := w.check(); interval > 0 {
			timer.Reset(interval)
		}
	}
}

func (w *historyLedgerWatcher) check() time.Duration {
	w.mu.Lock()
	defer w.mu.Unlock()
	f := w.frame
	if !f.active {
		return 0
	}

	now := w.clock()
	version, day := w.version(), civilDayAt(now, f.location)
	if version != f.version && version != w.sampled.version ||
		day != f.day && day != w.sampled.day {
		w.invalidate()
	}
	w.sampled.version, w.sampled.day = version, day
	// Check the wall date on every sample so a resume or wall-clock change
	// is noticed even when the timer itself uses a clock that paused in sleep.
	if f.location != nil {
		return min(ledgerPollInterval, nextLedgerDateCheck(now.In(f.location)).Sub(now))
	}
	return ledgerPollInterval
}

// A zone offset change can move midnight or straddle a civil date boundary.
// Check at the offset change first, using the actual local date on each side.
func nextLedgerDateCheck(local time.Time) time.Time {
	y, m, d := local.Date()
	_, offset := local.Zone()
	midnight := time.Date(y, m, d+1, 0, 0, 0, 0, time.UTC).Add(-time.Duration(offset) * time.Second)
	if _, end := local.ZoneBounds(); !end.IsZero() && end.Before(midnight) {
		return end
	}
	return midnight
}

func (s *shell) updateHistoryLedgerWatch(now time.Time) {
	if s.onboarding != nil || s.settingsPage.backup.committing() || s.activeRoute() != historyRoute {
		s.historyLedgerWatch.update(historyLedgerFrame{})
		return
	}
	location := s.historyPage.dateLocation()
	s.historyLedgerWatch.update(historyLedgerFrame{
		active: true, version: s.seenLedgerVersion, location: location, day: civilDayAt(now, location),
	})
}

// The timeline filters and cash/repeat editors derive their date bounds from
// the history origin. A standalone detail without its repeat editor shows
// recorded dates only.
func (p *historyPage) dateLocation() *time.Location {
	if p == nil || p.reads == nil {
		return nil
	}
	if m := p.cashMovements; m != nil && m.draft != nil && m.draft.sources != nil && m.draft.review == nil {
		return m.draft.sources.Location
	}
	if detail := p.reads.detail; detail != nil {
		if draft := detail.repeatDraft; draft != nil && draft.sources != nil && draft.review == nil {
			return draft.sources.Location
		}
		if !detail.contextual {
			return nil
		}
	}
	if refs := p.reads.references; refs != nil && refs.Origin != nil && p.reads.refsErr == nil {
		return refs.Location
	}
	return nil
}
