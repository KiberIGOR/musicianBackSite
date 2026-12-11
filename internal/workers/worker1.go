package workers

import (
	"context"
	"time"

	"github.com/KiberIGOR/musicianBackSite/internal/logger"
	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"go.uber.org/zap"
)

type MusicianService interface {
	GetMusicians(ctx context.Context) ([]model.AdminMusicianResponse, error)
	DecreaseBalance(ctx context.Context, musicianID int, reduce float64) (model.MusicianBalanceResponse, error)
}

func NewMonthlyTicker(ctx context.Context) <-chan time.Time {
	ch := make(chan time.Time)

	go func() {
		defer close(ch)

		for {
			now := time.Now()
			next := time.Date(
				now.Year(),
				now.Month()+1,
				1,
				0, 0, 0, 0,
				now.Location(),
			)

			timer := time.NewTimer(time.Until(next))

			select {
			case <-ctx.Done():
				timer.Stop()
				return

			case t := <-timer.C:
				select {
				case ch <- t:
				case <-ctx.Done():
					return
				}
			}
		}
	}()

	return ch
}

// Данный воркер ежемесячно уменьшает баланс музыканта на сумму monthly_fee
func RunWorker1(ctx context.Context, musicianService MusicianService, ticker <-chan time.Time) {
	for {
		select {
		case <-ctx.Done():
			return
		case _, ok := <-ticker:
			if !ok {
				return
			}
			process1(ctx, musicianService)
		}
	}
}

func process1(ctx context.Context, musicianService MusicianService) {
	tickCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	musicians, err := musicianService.GetMusicians(tickCtx)
	if err != nil {
		logger.Log.Error("worker1 failed to take musicians", zap.Error(err))
		return
	}
	for _, musician := range musicians {
		if tickCtx.Err() != nil {
			logger.Log.Error("worker1 context timeout 60s", zap.Error(tickCtx.Err()))
			return
		}
		_, err = musicianService.DecreaseBalance(tickCtx, musician.ID, musician.MonthlyFee)
		if err != nil {
			logger.Log.Error(
				"worker1 failed to decrease balance",
				zap.Int("musicianID", musician.ID),
				zap.Error(err),
			)
			continue
		}
	}
}
