package sync

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestService_CloseWaitsForASweepInProgress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sweeping, release := make(chan struct{}), make(chan struct{})
		svc := &service{stopSweep: make(chan struct{}), sweepDone: make(chan struct{})}
		svc.sessions = newSessionTracker(time.Now, func(closedSync) {
			close(sweeping)
			<-release
		})
		mergedRequest(svc.sessions, "key1", device("A"), mergeObservation{uploadedItems: 1})
		go svc.sweepSessions()
		<-sweeping
		closed := make(chan struct{})
		go func() {
			svc.Close()
			close(closed)
		}()
		synctest.Wait()

		select {
		case <-closed:
			t.Fatal("Close returned while a sweep was still running")
		default:
		}

		close(release)
		synctest.Wait()
		select {
		case <-closed:
		default:
			t.Fatal("Close did not return after the sweep finished")
		}
	})
}
