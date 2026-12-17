package workers

import (
	"context"
	"testing"
	"time"
)

func TestShutdownWaitsForWorkers(t *testing.T) {
	g := NewGroup()
	release := make(chan struct{})
	workErr := make(chan error, 1)
	g.Go(func(stopCtx, workCtx context.Context) {
		<-stopCtx.Done()
		if err := workCtx.Err(); err != nil {
			workErr <- err
		}
		<-release
	})

	done := make(chan struct{})
	go func() {
		g.Shutdown(time.Second)
		close(done)
	}()

	select {
	case <-done:
		t.Fatal("shutdown returned before the worker finished")
	case <-time.After(50 * time.Millisecond):
	}

	select {
	case err := <-workErr:
		t.Fatalf("work context cancelled while worker is still finishing: %v", err)
	default:
	}
	close(release)

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("shutdown did not return after the worker finished")
	}
}

func TestShutdownCancelsWorkAfterGrace(t *testing.T) {
	g := NewGroup()
	started := make(chan struct{})
	g.Go(func(stopCtx, workCtx context.Context) {
		close(started)
		<-workCtx.Done()
	})
	<-started

	done := make(chan struct{})
	go func() {
		g.Shutdown(30 * time.Millisecond)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("shutdown hung after cancelling in-flight work")
	}
}

func TestFinishCtxSurvivesParentCancel(t *testing.T) {
	parent, cancel := context.WithCancel(context.Background())
	ctx, stop := finishCtx(parent)
	defer stop()
	cancel()
	if err := ctx.Err(); err != nil {
		t.Fatalf("finish context was cancelled with parent: %v", err)
	}
}

func TestWaitTickRunsUntilStop(t *testing.T) {
	stopCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ticks := make(chan time.Time, 1)
	ticks <- time.Now()
	if !waitTick(stopCtx, ticks) {
		t.Fatal("expected tick to start work")
	}
}

func TestWaitTickDoesNotStartAfterStop(t *testing.T) {
	stopCtx, cancel := context.WithCancel(context.Background())
	cancel()
	ticks := make(chan time.Time, 1)
	ticks <- time.Now()
	if waitTick(stopCtx, ticks) {
		t.Fatal("tick started work after stop")
	}
}
