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

const audioCleanupOffset = 15 * time.Minute

// RunWorker3 раз в час удаляет готовые аудио, которые так и не привязали к песне.
func RunWorker3(stopCtx, workCtx context.Context, filesService FilesService, s3 ObjectStorage) {
	if !wait(stopCtx, audioCleanupOffset) {
		return
	}
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		if !waitTick(stopCtx, ticker.C) {
			return
		}
		runExclusive(func() {
			process3(workCtx, filesService, s3)
		})
	}
}

// Данный воркер проводит очитку s3 от не используемых audio файлов
func process3(ctx context.Context, filesService FilesService, s3 ObjectStorage) {
	tickCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	audios, err := filesService.GetAudiosToDelete(tickCtx)
	if err != nil {
		logger.Log.Error("worker3 failed to take audios", zap.Error(err))
		return
	}
	for _, audio := range audios {
		if tickCtx.Err() != nil {
			logger.Log.Error("worker3 context timeout", zap.Error(tickCtx.Err()))
			return
		}
		deleteAudio(tickCtx, filesService, s3, audio)
	}
	originals, err := filesService.GetOriginalsToDelete(tickCtx)
	if err != nil {
		logger.Log.Error("worker3 failed to take original audios", zap.Error(err))
		return
	}
	for _, audio := range originals {
		if tickCtx.Err() != nil {
			logger.Log.Error("worker3 context timeout", zap.Error(tickCtx.Err()))
			return
		}
		deleteOriginalAudio(tickCtx, filesService, s3, audio.ID, audio.OriginalS3Key)
	}
}

func deleteAudio(ctx context.Context, filesService FilesService, s3 ObjectStorage, audio model.AudioDeleteResponce) {
	// Deleting фиксирует намерение удалить объект. Если процесс оборвётся до S3,
	// следующий запуск снова выберет запись и доведёт её до Deleted.
	markCtx, cancelMark := finishCtx(ctx)
	err := filesService.ChangeAudioDeleting(markCtx, audio.ID)
	cancelMark()
	if err != nil {
		if errors.Is(err, service.ErrAudioNotFound) {
			return
		}
		logger.Log.Error("worker3 failed to mark audio deleting",
			zap.Int("audioID", audio.ID),
			zap.String("key", audio.S3Key),
			zap.Error(err),
		)
		return
	}
	deleteOriginalAudio(ctx, filesService, s3, audio.ID, audio.OriginalS3Key)
	if audio.S3Key != "" {
		if err := deleteObject(ctx, s3, audio.S3Key); err != nil {
			logger.Log.Error("worker3 failed to delete s3 object",
				zap.Int("audioID", audio.ID),
				zap.String("key", audio.S3Key),
				zap.Error(err),
			)
			restoreCtx, cancelRestore := finishCtx(ctx)
			restoreErr := filesService.RestoreAudioReady(restoreCtx, audio.ID)
			cancelRestore()
			if restoreErr != nil {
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
			return
		}
	}
	deletedCtx, cancelDeleted := finishCtx(ctx)
	err = filesService.ChangeAudioDelete(deletedCtx, audio.ID)
	cancelDeleted()
	if err != nil && !errors.Is(err, service.ErrAudioNotFound) {
		logger.Log.Error("worker3 failed to mark audio deleted",
			zap.Int("audioID", audio.ID),
			zap.String("key", audio.S3Key),
			zap.Error(err),
		)
	}
}
