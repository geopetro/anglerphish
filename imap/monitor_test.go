package imap

import (
	"context"
	"testing"
	"time"

	"github.com/gophish/gophish/models"
)

type fakeWorkers struct {
	started chan int64
	stopped chan int64
}

func newFakeWorkers() *fakeWorkers {
	return &fakeWorkers{started: make(chan int64, 10), stopped: make(chan int64, 10)}
}

func (f *fakeWorkers) run(ctx context.Context, im models.IMAP) {
	f.started <- im.Id
	<-ctx.Done()
	f.stopped <- im.Id
}

func expectIds(t *testing.T, ch chan int64, want ...int64) {
	t.Helper()
	got := map[int64]bool{}
	for range want {
		select {
		case id := <-ch:
			got[id] = true
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for %v, got %v", want, got)
		}
	}
	for _, id := range want {
		if !got[id] {
			t.Fatalf("want %v, got %v", want, got)
		}
	}
	select {
	case id := <-ch:
		t.Fatalf("unexpected extra id %d", id)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestSupervisorRunsOneWorkerPerConfig(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f := newFakeWorkers()
	s := newSupervisor(f.run)

	s.sync(ctx, []models.IMAP{{Id: 1, TeamId: 1, Enabled: true}, {Id: 2, TeamId: 1, Enabled: true}, {Id: 3, TeamId: 2, Enabled: false}})
	expectIds(t, f.started, 1, 2)

	s.sync(ctx, []models.IMAP{{Id: 1, TeamId: 1, Enabled: true}, {Id: 2, TeamId: 1, Enabled: true}})
	expectIds(t, f.started)

	s.sync(ctx, []models.IMAP{{Id: 1, TeamId: 1, Enabled: true}, {Id: 2, TeamId: 1, Enabled: false}})
	expectIds(t, f.stopped, 2)

	s.sync(ctx, []models.IMAP{{Id: 2, TeamId: 1, Enabled: true}})
	expectIds(t, f.stopped, 1)
	expectIds(t, f.started, 2)

	cancel()
	expectIds(t, f.stopped, 2)
}

func TestSupervisorRestartsExitedWorker(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan int64, 10)
	s := newSupervisor(func(ctx context.Context, im models.IMAP) { started <- im.Id })

	ims := []models.IMAP{{Id: 7, TeamId: 1, Enabled: true}}
	s.sync(ctx, ims)
	expectIds(t, started, 7)
	deadline := time.Now().Add(2 * time.Second)
	for s.running(7) {
		if time.Now().After(deadline) {
			t.Fatal("exited worker still marked running")
		}
		time.Sleep(5 * time.Millisecond)
	}
	s.sync(ctx, ims)
	expectIds(t, started, 7)
}
