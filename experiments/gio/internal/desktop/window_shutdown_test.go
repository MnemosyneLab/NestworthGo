package desktop

import (
	"context"
	"image"
	"sync"
	"testing"
	"time"
)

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
