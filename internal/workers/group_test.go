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

func TestWaitTick(t *testing.T) {
	tests := []struct {
		name string
		stop bool
		tick bool
		open bool
		want bool
	}{
		{name: "tick starts work", tick: true, open: true, want: true},
		{name: "stop wins over a queued tick", stop: true, tick: true, open: true, want: false},
		{name: "closed ticker does not start work", open: false, want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			stopCtx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if test.stop {
				cancel()
			}
			ticks := make(chan time.Time)
			if !test.open {
				close(ticks)
			} else if test.tick {
				ticks = make(chan time.Time, 1)
				ticks <- time.Now()
			}
			if got := waitTick(stopCtx, ticks); got != test.want {
				t.Fatalf("waitTick = %v, want %v", got, test.want)
			}
		})
	}
}

func TestGroupCancelAndStopContext(t *testing.T) {
	g := NewGroup()
	if err := g.StopContext().Err(); err != nil {
		t.Fatalf("stop context is already done: %v", err)
	}
	g.Cancel()
	if err := g.StopContext().Err(); err == nil {
		t.Fatal("cancel did not stop the group")
	}
}
