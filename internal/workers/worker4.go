package workers

import (
	"context"
	"errors"
	"time"

	"github.com/KiberIGOR/musicianBackSite/internal/logger"
	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/KiberIGOR/musicianBackSite/internal/service"
	"go.uber.org/zap"
)

const imageCleanupOffset = 30 * time.Minute

// RunWorker4 раз в час удаляет картинки, которые дольше двух часов остаются в Pending.
// Первый запуск сдвинут на 30 минут относительно worker3, и обе очистки берут cleanupLock.
func RunWorker4(stopCtx, workCtx context.Context, filesService FilesService, s3 ObjectStorage) {
	if !wait(stopCtx, imageCleanupOffset) {
		return
	}
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		if !waitTick(stopCtx, ticker.C) {
			return
		}
		runExclusive(func() {
			process4(workCtx, filesService, s3)
		})
	}
}

func wait(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return ctx.Err() == nil
	}
}

func runExclusive(fn func()) {
	cleanupLock.Lock()
	defer cleanupLock.Unlock()
	fn()
}

func process4(ctx context.Context, filesService FilesService, s3 ObjectStorage) {
	tickCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	images, err := filesService.GetImagesToDelete(tickCtx)
	if err != nil {
		logger.Log.Error("worker4 failed to take images", zap.Error(err))
		return
	}
	for _, image := range images {
		if tickCtx.Err() != nil {
			logger.Log.Error("worker4 context timeout", zap.Error(tickCtx.Err()))
			return
		}
		deleteImage(tickCtx, filesService, s3, image)
	}
}

func deleteImage(ctx context.Context, filesService FilesService, s3 ObjectStorage, image model.ImageDeleteResponce) {
	// Deleting фиксирует намерение удалить объект. Если процесс оборвётся до S3,
	// следующий запуск снова выберет запись и доведёт её до Deleted.
	// Пока статус Deleting или Deleted, обложку на этот файл поставить нельзя.
	markCtx, cancelMark := finishCtx(ctx)
	err := filesService.ChangeImageDeleting(markCtx, image.ID)
	cancelMark()
	if err != nil {
		if errors.Is(err, service.ErrImageNotFound) {
			return
		}
		logger.Log.Error("worker4 failed to mark image deleting",
			zap.Int("imageID", image.ID),
			zap.String("key", image.S3Key),
			zap.Error(err),
		)
		return
	}
	if image.S3Key != "" {
		if err := deleteObject(ctx, s3, image.S3Key); err != nil {
			logger.Log.Error("worker4 failed to delete s3 object",
				zap.Int("imageID", image.ID),
				zap.String("key", image.S3Key),
				zap.Error(err),
			)
			restoreCtx, cancelRestore := finishCtx(ctx)
			restoreErr := filesService.RestoreImagePending(restoreCtx, image.ID)
			cancelRestore()
			if restoreErr != nil {
				logger.Log.Error("worker4 failed to restore image pending",
					zap.Int("imageID", image.ID),
					zap.String("key", image.S3Key),
					zap.Error(restoreErr),
				)
				return
			}
			logger.Log.Error("worker4 restored image pending after s3 delete error",
				zap.Int("imageID", image.ID),
				zap.String("key", image.S3Key),
			)
			return
		}
	}
	deletedCtx, cancelDeleted := finishCtx(ctx)
	err = filesService.ChangeImageDelete(deletedCtx, image.ID)
	cancelDeleted()
	if err != nil && !errors.Is(err, service.ErrImageNotFound) {
		logger.Log.Error("worker4 failed to mark image deleted",
			zap.Int("imageID", image.ID),
			zap.String("key", image.S3Key),
			zap.Error(err),
		)
	}
}
