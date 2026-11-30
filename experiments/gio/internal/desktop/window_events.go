package desktop

import (
	"gioui.org/app"
	"gioui.org/io/event"
	"gioui.org/op"
)

// windowEvents keeps the application owner and the native driver lifetime
// separate on macOS. Gio v0.10.3 emits DestroyEvent from GioView.dealloc,
// which can be delayed indefinitely after AppKit has closed its window.
// The actual, token-bound NSWindowWillClose signal ends application UI
// ownership; it does not pretend to be a Gio DestroyEvent.
//
// Event polling must continue during ordinary Go shutdown: Gio can still
// deliver view-detach, frame and Destroy events (and waits for a subsequent
// Event call to flush non-terminal events). One request per Next preserves
// the existing frame/AX/chrome ordering while the window is live. After the
// native close, only the reader drains driver events. The process's normal
// main.run cleanup, not view deallocation, controls process exit.
type windowEvents struct {
	read         func() event.Event
	nativeClosed <-chan struct{}
	requests     chan struct{}
	events       chan event.Event
	retire       chan struct{}
	done         chan struct{}
}

func newWindowEvents(read func() event.Event, nativeClosed <-chan struct{}) *windowEvents {
	w := &windowEvents{read: read, nativeClosed: nativeClosed}
	if nativeClosed != nil {
		w.requests = make(chan struct{})
		w.events = make(chan event.Event)
		w.retire = make(chan struct{})
		w.done = make(chan struct{})
		go w.poll()
	}
	return w
}

// Next is called by the sole UI owner only after handling the previous event.
// false means AppKit has confirmed closure. The owner returns through all of
// its existing shutdown defers, while the driver reader remains available.
func (w *windowEvents) Next() (event.Event, bool) {
	if w.nativeClosed == nil {
		return w.read(), true
	}
	select {
	case <-w.nativeClosed:
		close(w.retire)
		return nil, false
	default:
	}
	select {
	case <-w.nativeClosed:
		close(w.retire)
		return nil, false
	case w.requests <- struct{}{}:
	}
	select {
	case <-w.nativeClosed:
		close(w.retire)
		return nil, false
	case e := <-w.events:
		if _, destroyed := e.(app.DestroyEvent); destroyed {
			return e, true
		}
		// If closure arrived concurrently with delivery, acknowledge any
		// outstanding frame without starting more application work.
		select {
		case <-w.nativeClosed:
			discardWindowEvent(e)
			close(w.retire)
			return nil, false
		default:
			return e, true
		}
	}
}

func (w *windowEvents) poll() {
	defer close(w.done)
	started := false
	for {
		select {
		case <-w.retire:
			if started {
				w.drain()
			}
			return
		case <-w.requests:
			started = true
		}
		e := w.read()
		_, destroyed := e.(app.DestroyEvent)
		select {
		case w.events <- e:
			if destroyed {
				return
			}
		case <-w.retire:
			if !destroyed {
				discardWindowEvent(e)
				w.drain()
			}
			return
		}
	}
}

// AppKit has accepted closure; do not perform layout, run business queries,
// publish native state, or write settings during driver-only draining.
// If the view is retained and Destroy never comes, this reader may remain
// parked in Event until the normal single-window process shutdown completes.
func (w *windowEvents) drain() {
	for {
		e := w.read()
		if _, destroyed := e.(app.DestroyEvent); destroyed {
			return
		}
		discardWindowEvent(e)
	}
}

func discardWindowEvent(e event.Event) {
	if frame, ok := e.(app.FrameEvent); ok {
		frame.Frame(new(op.Ops))
	}
}
