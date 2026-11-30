package desktop

import (
	"context"
	"errors"
	"image"
	"reflect"
	"sync"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/io/event"

	"github.com/waltwang/nestworth-go/internal/application"
)

func TestRestoreCloseWaitsForAcknowledgedFrame(t *testing.T) {
	for _, host := range []struct {
		name   string
		chrome bool
	}{{"normal", true}, {"blocked", false}} {
		for _, scenario := range []string{"installed", "failed_requires_explicit_quit", "ordinary_quit"} {
			if host.chrome && scenario == "ordinary_quit" {
				continue
			}
			t.Run(host.name+"/"+scenario, func(t *testing.T) {
				var b settingsBackup
				var order []string
				events := make(chan event.Event, 2)
				outstandingFrame := true
				want := []string{"frame", "accessibility"}
				var chrome func()
				if host.chrome {
					want = append(want, "chrome")
					chrome = func() { order = append(order, "chrome") }
				}
				b.quit = func() {
					if outstandingFrame || !reflect.DeepEqual(order, want) {
						t.Fatalf("driver closed with a frame still outstanding: %v", order)
					}
					order = append(order, "close")
					// Model the native async close request; the driver does
					// not wait for this owner to consume close notifications.
					events <- &app.ClosingEvent{}
					events <- app.DestroyEvent{}
				}
				restore := scenario != "ordinary_quit"
				if restore {
					result := make(chan historyResult[application.RestoreResult], 1)
					r := historyResult[application.RestoreResult]{value: application.RestoreResult{RestartRequired: true}}
					if scenario == "failed_requires_explicit_quit" {
						r.err = errors.New("synthetic restore failure after fencing")
					}
					result <- r
					b.commit = result
					b.update()
					if !b.restart || b.closePending != (scenario == "installed") {
						t.Fatalf("incorrect restart/explicit Quit state: restart=%v pending=%v", b.restart, b.closePending)
					}
				}
				if scenario != "installed" {
					// A blocked owner may Quit normally, but a fenced
					// failed restore waits for explicit Quit as well.
					b.requestQuit()
				}
				if len(order) != 0 || len(events) != 0 {
					t.Fatal("native close dispatched during layout")
				}
				b.completeFrame(
					func() { order = append(order, "frame"); outstandingFrame = false },
					func() { order = append(order, "accessibility") },
					chrome,
				)
				want = append(want, "close")
				if !reflect.DeepEqual(order, want) || !b.closeDispatched || b.committing() != restore {
					t.Fatalf("restore close ordering or restore fence lost: %v", order)
				}
				// The event owner can continue polling without trying to
				// paint again after the simulated native Destroy event.
				if len(events) != 2 {
					t.Fatalf("missing close notifications: %d", len(events))
				}
				if _, ok := (<-events).(*app.ClosingEvent); !ok {
					t.Fatal("expected ClosingEvent first")
				}
				if _, ok := (<-events).(app.DestroyEvent); !ok {
					t.Fatal("expected DestroyEvent after ClosingEvent")
				}
				b.requestQuit()
				b.completeFrame(func() {}, nil, nil)
				if len(events) != 0 || !reflect.DeepEqual(order, want) {
					t.Fatalf("close dispatched twice: %v", order)
				}
			})
		}
	}
}

func TestWindowShutdownCancelsIntegrationBeforeJoiningPreferenceWorkers(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	pending := make(chan image.Point, 1)
	finished := make(chan struct{})
	go func() {
		for range pending {
		}
		close(finished)
	}()
	var workers sync.WaitGroup
	workerDone := make(chan struct{})
	workers.Go(func() {
		// Model a connection test or retention operation that is waiting
		// for cancellation rather than completing on its own.
		<-ctx.Done()
		close(workerDone)
	})
	closing := make(chan struct{})
	var flushedAfterWorker bool
	go func() {
		finishWindowWorkers(cancel, pending, finished, workers.Wait, func() {
			select {
			case <-workerDone:
				flushedAfterWorker = true
			default:
			}
		})
		close(closing)
	}()
	select {
	case <-closing:
		if !flushedAfterWorker {
			t.Fatal("flushed final window size before the settings operation finished")
		}
	case <-time.After(2 * time.Second):
		cancel()
		<-closing
		t.Fatal("window shutdown waited for the integration before cancelling it")
	}
}
