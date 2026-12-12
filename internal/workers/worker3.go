package workers

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/KiberIGOR/musicianBackSite/internal/logger"
	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/KiberIGOR/musicianBackSite/internal/service"
	"go.uber.org/zap"
)

// cleanupLock не даёт worker3 и worker4 удалять объекты одновременно.
var cleanupLock sync.Mutex

// RunWorker3 раз в час удаляет готовые аудио, которые так и не привязали к песне.
func RunWorker3(ctx context.Context, systemService SystemService, s3 ObjectStorage, ticker *time.Ticker) {
	for {
		select {
		case <-ctx.Done():
			return
		case _, ok := <-ticker.C:
			if !ok {
				return
			}
			runExclusive(func() {
				process3(ctx, systemService, s3)
			})
		}
	}
}

// Данный воркер проводит очитку s3 от не используемых audio файлов
func process3(ctx context.Context, systemService SystemService, s3 ObjectStorage) {
	tickCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	audios, err := systemService.GetAudiosToDelete(tickCtx)
	if err != nil {
		logger.Log.Error("worker3 failed to take audios", zap.Error(err))
		return
	}
	for _, audio := range audios {
		if tickCtx.Err() != nil {
			logger.Log.Error("worker3 context timeout", zap.Error(tickCtx.Err()))
			return
		}
		deleteAudio(tickCtx, systemService, s3, audio)
	}
	originals, err := systemService.GetOriginalsToDelete(tickCtx)
	if err != nil {
		logger.Log.Error("worker3 failed to take original audios", zap.Error(err))
		return
	}
	for _, audio := range originals {
		if tickCtx.Err() != nil {
			logger.Log.Error("worker3 context timeout", zap.Error(tickCtx.Err()))
			return
		}
		deleteOriginalAudio(tickCtx, systemService, s3, audio.ID, audio.OriginalS3Key)
	}
}

func deleteAudio(ctx context.Context, systemService SystemService, s3 ObjectStorage, audio model.AudioDeleteResponce) {
	if err := systemService.ChangeAudioDelete(ctx, audio.ID); err != nil {
		if errors.Is(err, service.ErrAudioNotFound) {
			return
		}
		logger.Log.Error("worker3 failed to mark audio deleted",
			zap.Int("audioID", audio.ID),
			zap.String("key", audio.S3Key),
			zap.Error(err),
		)
		return
	}
	deleteOriginalAudio(ctx, systemService, s3, audio.ID, audio.OriginalS3Key)
	if audio.S3Key == "" {
		return
	}
	if err := deleteObject(ctx, s3, audio.S3Key); err != nil {
		logger.Log.Error("worker3 failed to delete s3 object",
			zap.Int("audioID", audio.ID),
			zap.String("key", audio.S3Key),
			zap.Error(err),
		)
		if restoreErr := systemService.RestoreAudioReady(ctx, audio.ID); restoreErr != nil {
			logger.Log.Error("worker3 failed to restore audio ready",
				zap.Int("audioID", audio.ID),
				zap.String("key", audio.S3Key),
				zap.Error(restoreErr),
			)
			return
		}
		logger.Log.Error("worker3 restored audio ready after s3 delete error",
			zap.Int("audioID", audio.ID),
			zap.String("key", audio.S3Key),
		)
	}
}
