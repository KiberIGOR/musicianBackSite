package workers

import (
	"context"
	"errors"
	"time"

	"github.com/KiberIGOR/musicianBackSite/internal/logger"
	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"go.uber.org/zap"
)

const monthlyBillingPass = 60 * time.Second

type MusicianService interface {
	GetMusicians(ctx context.Context) ([]model.AdminMusicianResponse, error)
	ListMonthlyChargePeriods(ctx context.Context) (map[int]map[string]struct{}, error)
	ApplyMonthlyCharge(ctx context.Context, musicianID int, period string) error
}

// RunWorker1 списывает ежемесячную плату в день месяца, совпадающий с датой
// регистрации музыканта. Первый проход начинается сразу, дальше — по тикеру.
// Проход длиннее monthlyBillingPass прерывается: уже записанные списания
// сохраняются, остальные закрывает следующий запуск.
func RunWorker1(stopCtx, workCtx context.Context, musicianService MusicianService, ticker <-chan time.Time) {	
	for {
		if stopCtx.Err() != nil {
			return
		}
		runExclusive(func() {
			processMonthlyFees(workCtx, musicianService, time.Now())
		})
		if !waitTick(stopCtx, ticker) {
			return
		}
	}
}

// processMonthlyFees закрывает открытые периоды всех неудалённых музыкантов.
// На проход даётся monthlyBillingPass. Ошибка одного музыканта не останавливает
// остальных: его следующие периоды в этом проходе пропускаются и повторяются
// в следующий запуск.
func processMonthlyFees(ctx context.Context, musicianService MusicianService, now time.Time) {
	tickCtx, cancel := context.WithTimeout(ctx, monthlyBillingPass)
	defer cancel()

	musicians, err := musicianService.GetMusicians(tickCtx)
	if err != nil {
		logger.Log.Error("worker1 failed to take musicians", zap.Error(err))
		return
	}
	charged, err := musicianService.ListMonthlyChargePeriods(tickCtx)
	if err != nil {
		logger.Log.Error("worker1 failed to take monthly charges", zap.Error(err))
		return
	}

	for _, musician := range musicians {
		if billingPassStopped(tickCtx) {
			return
		}
		for _, period := range openBillingPeriods(duePeriods(musician.CreatedAT, now, now.Location()), charged[musician.ID]) {
			if billingPassStopped(tickCtx) {
				return
			}
			key := billingPeriodKey(period)
			if err := musicianService.ApplyMonthlyCharge(tickCtx, musician.ID, key); err != nil {
				if billingPassStopped(tickCtx) {
					return
				}
				logger.Log.Error(
					"worker1 failed to charge monthly fee",
					zap.Int("musicianID", musician.ID),
					zap.String("period", key),
					zap.Error(err),
				)
				break
			}
		}
	}
}

// billingPassStopped сообщает, что контекст прохода уже завершён.
// Истечение лимита в 60 секунд пишется в лог. Отмена при остановке приложения
// завершает проход без этой записи.
func billingPassStopped(ctx context.Context) bool {
	err := ctx.Err()
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		logger.Log.Error("worker1 billing pass stopped after 60s", zap.Error(err))
	}
	return true
}
