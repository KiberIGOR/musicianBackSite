package workers

import (
	"context"
	"sync"
	"time"

	"github.com/KiberIGOR/musicianBackSite/internal/logger"
	"go.uber.org/zap"
)

const (
	// ShutdownGrace — сколько текущая итерация может завершиться сама,
	// прежде чем её контекст будет отменён.
	ShutdownGrace = 15 * time.Second
	// finishTimeout ограничивает запись статуса или удаление файла,
	// которые должны дойти до конца после отмены рабочей итерации.
	finishTimeout = 15 * time.Second
	// drainTimeout — сколько ждать выход горутин после отмены работы.
	// Хватает на цепочку компенсирующих операций worker2/worker3/worker4.
	drainTimeout = 90 * time.Second
)

// Group запускает фоновые воркеры и дожидается их выхода до закрытия соединений.
type Group struct {
	wg      sync.WaitGroup
	stopCtx context.Context
	workCtx context.Context
	stop    context.CancelFunc
	cancel  context.CancelFunc
}

func NewGroup() *Group {
	stopCtx, stop := context.WithCancel(context.Background())
	workCtx, cancel := context.WithCancel(context.Background())
	return &Group{
		stopCtx: stopCtx,
		workCtx: workCtx,
		stop:    stop,
		cancel:  cancel,
	}
}

// StopContext отменяется в Shutdown и запрещает начинать новые итерации.
func (g *Group) StopContext() context.Context {
	return g.stopCtx
}

// Go запускает воркер. stopCtx завершает цикл, workCtx остаётся живым,
// пока текущая итерация не закончит компенсирующие операции.
func (g *Group) Go(fn func(stopCtx, workCtx context.Context)) {
	g.wg.Add(1)
	go func() {
		defer g.wg.Done()
		fn(g.stopCtx, g.workCtx)
	}()
}

// Cancel отменяет оба контекста и не ждёт горутины.
func (g *Group) Cancel() {
	g.stop()
	g.cancel()
}

// Shutdown запрещает новые итерации и ждёт выхода воркеров.
// Текущая итерация продолжает работу в течение grace, затем отменяется,
// но запись статусов и удаление файлов ещё могут завершиться.
func (g *Group) Shutdown(grace time.Duration) {
	g.stop()
	if g.wait(grace) {
		g.cancel()
		return
	}
	logger.Log.Error("workers exceeded shutdown grace, cancelling in-flight work",
		zap.Duration("grace", grace),
	)
	g.cancel()
	if !g.wait(drainTimeout) {
		logger.Log.Error("workers still running after shutdown drain",
			zap.Duration("drain", drainTimeout),
		)
	}
}

func (g *Group) wait(timeout time.Duration) bool {
	done := make(chan struct{})
	go func() {
		g.wg.Wait()
		close(done)
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-done:
		return true
	case <-timer.C:
		return false
	}
}

// finishCtx переживает отмену воркера: компенсирующая запись или удаление
// должны успеть завершиться до закрытия соединений.
func finishCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), finishTimeout)
}

// waitTick ждёт следующий тик. После сигнала остановки новый проход не начинается,
// даже если тик уже лежит в канале.
func waitTick(stopCtx context.Context, ticks <-chan time.Time) bool {
	select {
	case <-stopCtx.Done():
		return false
	case _, ok := <-ticks:
		return ok && stopCtx.Err() == nil
	}
}
