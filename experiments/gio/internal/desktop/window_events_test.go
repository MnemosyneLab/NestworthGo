package desktop

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/io/event"
	"gioui.org/op"
)

type windowEventResult struct {
	event event.Event
	open  bool
}

func nextWindowEvent(w *windowEvents) <-chan windowEventResult {
	out := make(chan windowEventResult, 1)
	go func() {
		e, open := w.Next()
		out <- windowEventResult{event: e, open: open}
	}()
	return out
}

func awaitWindowTest[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for window lifecycle event")
		var zero T
		return zero
	}
}

func sendWindowTest(t *testing.T, ch chan<- event.Event, e event.Event) {
	t.Helper()
	select {
	case ch <- e:
	case <-time.After(3 * time.Second):
		t.Fatal("driver was not polled")
	}
}

func testWindowReader(t *testing.T) (func() event.Event, chan event.Event, chan struct{}) {
	t.Helper()
	input := make(chan event.Event)
	polled := make(chan struct{})
	return func() event.Event {
		select {
		case polled <- struct{}{}:
		case <-t.Context().Done():
			return app.DestroyEvent{}
		}
		select {
		case e := <-input:
			return e
		case <-t.Context().Done():
			return app.DestroyEvent{}
		}
	}, input, polled
}

func TestNativeWindowClosureReleasesOwnerWithoutGioDestroy(t *testing.T) {
	closed := make(chan struct{})
	read, input, polled := testWindowReader(t)
	w := newWindowEvents(read, closed)

	// ClosingEvent is only a request. The owner allows Gio to flush by
	// polling again; actual AppKit WillClose is the terminal signal.
	first := nextWindowEvent(w)
	awaitWindowTest(t, polled)
	sendWindowTest(t, input, &app.ClosingEvent{})
	if got := awaitWindowTest(t, first); !got.open {
		t.Fatal("an abortable Gio ClosingEvent shut down the owner")
	}
	next := nextWindowEvent(w)
	awaitWindowTest(t, polled)
	close(closed)
	if got := awaitWindowTest(t, next); got.open || got.event != nil {
		t.Fatalf("owner must be released without Destroy: %+v", got)
	}
	select {
	case <-w.done:
		t.Fatal("reader stopped instead of allowing Gio's remaining callbacks to flush")
	default:
	}

	// Model a delayed native callback and an in-flight frame after the
	// application has stopped. It is acknowledged without any UI actions.
	ack := make(chan *op.Ops, 1)
	sendWindowTest(t, input, app.FrameEvent{Frame: func(ops *op.Ops) { ack <- ops }})
	if awaitWindowTest(t, ack) == nil {
		t.Fatal("discarded frame was not completed with empty operations")
	}
	awaitWindowTest(t, polled)
	sendWindowTest(t, input, app.ConfigEvent{})
	awaitWindowTest(t, polled)
	sendWindowTest(t, input, app.DestroyEvent{})
	awaitWindowTest(t, w.done)
}

func TestWindowEventReaderPreservesFrameOwnerAndRealDestroy(t *testing.T) {
	closed := make(chan struct{})
	read, input, polled := testWindowReader(t)
	w := newWindowEvents(read, closed)
	first := nextWindowEvent(w)
	awaitWindowTest(t, polled)
	ack := make(chan *op.Ops, 1)
	sendWindowTest(t, input, app.FrameEvent{Frame: func(ops *op.Ops) { ack <- ops }})
	got := awaitWindowTest(t, first)
	frame, ok := got.event.(app.FrameEvent)
	if !ok || !got.open {
		t.Fatalf("expected live frame: %+v", got)
	}

	// The reader may not poll behind an in-progress application frame.
	select {
	case <-polled:
		t.Fatal("reader advanced before the owner completed the frame")
	case <-time.After(20 * time.Millisecond):
	}
	ops := new(op.Ops)
	frame.Frame(ops)
	if awaitWindowTest(t, ack) != ops {
		t.Fatal("reader replaced a live application frame")
	}
	next := nextWindowEvent(w)
	awaitWindowTest(t, polled)
	want := errors.New("synthetic driver error")
	sendWindowTest(t, input, app.DestroyEvent{Err: want})
	destroyed := awaitWindowTest(t, next)
	d, ok := destroyed.event.(app.DestroyEvent)
	if !destroyed.open || !ok || d.Err != want {
		t.Fatalf("real Gio DestroyEvent/error lost: %+v", destroyed)
	}
	awaitWindowTest(t, w.done)
}

func TestNativeWindowClosureWhileSourceWaitingForOwner(t *testing.T) {
	closed := make(chan struct{})
	read, input, polled := testWindowReader(t)
	w := newWindowEvents(read, closed)
	next := nextWindowEvent(w)
	awaitWindowTest(t, polled)
	sendWindowTest(t, input, app.ConfigEvent{})
	if got := awaitWindowTest(t, next); !got.open {
		t.Fatal("native owner stopped before confirmation")
	}
	// Close arrives while the reader is waiting for another request, not
	// sitting inside Event. Shutdown must still have a driver drainer.
	close(closed)
	if got := awaitWindowTest(t, nextWindowEvent(w)); got.open {
		t.Fatal("native owner did not stop")
	}
	awaitWindowTest(t, polled)
	sendWindowTest(t, input, app.DestroyEvent{})
	awaitWindowTest(t, w.done)
}

func TestClosedBeforeFirstPollDoesNotInitializeAnotherWindow(t *testing.T) {
	closed := make(chan struct{})
	close(closed)
	var reads atomic.Int32
	w := newWindowEvents(func() event.Event {
		reads.Add(1)
		return app.DestroyEvent{}
	}, closed)
	if got := awaitWindowTest(t, nextWindowEvent(w)); got.open {
		t.Fatal("already closed window was reopened")
	}
	awaitWindowTest(t, w.done)
	if reads.Load() != 0 {
		t.Fatal("reader initialized an already closed window")
	}
}

func TestWindowEventsWithoutNativeSignalUsesDirectDriver(t *testing.T) {
	calls := 0
	want := errors.New("direct driver error")
	w := newWindowEvents(func() event.Event {
		calls++
		return app.DestroyEvent{Err: want}
	}, nil)
	got, open := w.Next()
	if d, ok := got.(app.DestroyEvent); !open || !ok || d.Err != want || calls != 1 || w.done != nil {
		t.Fatalf("direct driver behavior changed: %v, %t, calls=%d", got, open, calls)
	}
}
