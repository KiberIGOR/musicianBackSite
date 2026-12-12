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
func RunWorker4(ctx context.Context, systemService SystemService, s3 ObjectStorage) {
	if !wait(ctx, imageCleanupOffset) {
		return
	}
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case _, ok := <-ticker.C:
			if !ok {
				return
			}
			runExclusive(func() {
				process4(ctx, systemService, s3)
			})
		}
	}
}

func wait(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func runExclusive(fn func()) {
	cleanupLock.Lock()
	defer cleanupLock.Unlock()
	fn()
}

func process4(ctx context.Context, systemService SystemService, s3 ObjectStorage) {
	tickCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	images, err := systemService.GetImagesToDelete(tickCtx)
	if err != nil {
		logger.Log.Error("worker4 failed to take images", zap.Error(err))
		return
	}
	for _, image := range images {
		if tickCtx.Err() != nil {
			logger.Log.Error("worker4 context timeout", zap.Error(tickCtx.Err()))
			return
		}
		deleteImage(tickCtx, systemService, s3, image)
	}
}

func deleteImage(ctx context.Context, systemService SystemService, s3 ObjectStorage, image model.ImageDeleteResponce) {
	if err := systemService.ChangeImageDelete(ctx, image.ID); err != nil {
		if errors.Is(err, service.ErrImageNotFound) {
			return
		}
		logger.Log.Error("worker4 failed to mark image deleted",
			zap.Int("imageID", image.ID),
			zap.String("key", image.S3Key),
			zap.Error(err),
		)
		return
	}
	if image.S3Key == "" {
		return
	}
	if err := deleteObject(ctx, s3, image.S3Key); err != nil {
		logger.Log.Error("worker4 failed to delete s3 object",
			zap.Int("imageID", image.ID),
			zap.String("key", image.S3Key),
			zap.Error(err),
		)
		if restoreErr := systemService.RestoreImagePending(ctx, image.ID); restoreErr != nil {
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
	}
}
