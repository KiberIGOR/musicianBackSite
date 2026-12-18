package workers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/KiberIGOR/musicianBackSite/internal/logger"
	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/KiberIGOR/musicianBackSite/internal/service"
	"go.uber.org/zap"
)

type FilesService interface {
	GetPandingAudios(ctx context.Context) ([]model.PandingAudioResponce, error)
	ChangeAudioProcessing(ctx context.Context, audioId int) (time.Time, error)
	ChangeAudioReady(ctx context.Context, audioId int, url string, lockedAt time.Time) error
	GetAudioFileState(ctx context.Context, audioID int) (status, s3Key string, err error)
	ChangeAudioFailed(ctx context.Context, audioId int, audioErr string, lockedAt time.Time) error
	ChangeAudioDeleting(ctx context.Context, audioId int) error
	ChangeAudioDelete(ctx context.Context, audioId int) error
	RestoreAudioReady(ctx context.Context, audioId int) error
	GetAudiosToDelete(ctx context.Context) ([]model.AudioDeleteResponce, error)
	GetOriginalsToDelete(ctx context.Context) ([]model.AudioDeleteResponce, error)
	ClearOriginalAudio(ctx context.Context, audioID int, originalS3Key string) error
	GetImagesToDelete(ctx context.Context) ([]model.ImageDeleteResponce, error)
	ChangeImageDeleting(ctx context.Context, imageID int) error
	ChangeImageDelete(ctx context.Context, imageID int) error
	RestoreImagePending(ctx context.Context, imageID int) error
}

type ObjectStorage interface {
	Upload(ctx context.Context, key, contentType string, body io.Reader, size int64) error
	Delete(ctx context.Context, key string) error
	Get(ctx context.Context, key string) (io.ReadCloser, error)
}

type AudioEvents interface {
	Publish(audioID int)
}

// Данный воркер обрабаотывает загруженные музыкальные композиции.
// Для его работы неоходим установленный ffmpeg
func RunWorker2(stopCtx, workCtx context.Context, filesService FilesService, s3 ObjectStorage, events AudioEvents, ticker *time.Ticker) {
	for {
		if !waitTick(stopCtx, ticker.C) {
			return
		}
		process2(workCtx, filesService, s3, events)
	}
}

const audioProcessWorkers = 2

func process2(ctx context.Context, filesService FilesService, s3 ObjectStorage, events AudioEvents) {
	listCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	audios, err := filesService.GetPandingAudios(listCtx)
	if err != nil {
		logger.Log.Error("worker2 failed to take audios", zap.Error(err))
		return
	}

	jobs := make(chan model.PandingAudioResponce)
	var wg sync.WaitGroup
	for range audioProcessWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for audio := range jobs {
				processPendingAudio(ctx, filesService, s3, events, audio)
			}
		}()
	}
	defer func() {
		close(jobs)
		wg.Wait()
	}()

	for _, audio := range audios {
		select {
		case <-ctx.Done():
			return
		case jobs <- audio:
		}
	}
}

func processPendingAudio(ctx context.Context, filesService FilesService, s3 ObjectStorage, events AudioEvents, audio model.PandingAudioResponce) {
	if ctx.Err() != nil {
		return
	}

	fileCtx, cancelFile := context.WithTimeout(ctx, 8*time.Minute)
	defer cancelFile()

	lockedAt, err := filesService.ChangeAudioProcessing(fileCtx, audio.ID)
	if err != nil {
		logger.Log.Error("worker2 failed to claim audio", zap.Int("audioID", audio.ID), zap.Error(err))
		return
	}
	publishAudioEvent(events, audio.ID)
	processClaimedAudio(fileCtx, ctx, filesService, s3, events, audio, lockedAt)
}

func processClaimedAudio(fileCtx, workerCtx context.Context, filesService FilesService, s3 ObjectStorage, events AudioEvents, audio model.PandingAudioResponce, lockedAt time.Time) {
	fail := func(cause error, userMsg string) {
		markAudioFailed(workerCtx, filesService, s3, events, audio.ID, lockedAt, audio.OriginalS3Key, userMsg, cause)
	}

	reader, err := s3.Get(fileCtx, audio.OriginalS3Key)
	if err != nil {
		fail(err, audioFailedMessage(err))
		return
	}
	defer reader.Close()

	input, err := os.CreateTemp("", "audio-input-*")
	if err != nil {
		fail(err, audioFailedMessage(err))
		return
	}
	defer os.Remove(input.Name())
	defer input.Close()

	if _, err := io.Copy(input, reader); err != nil {
		fail(err, audioFailedMessage(err))
		return
	}
	input.Close()
	reader.Close()

	probe := exec.CommandContext(fileCtx,
		"ffprobe",
		"-v", "error",
		"-select_streams", "a:0",
		"-show_entries", "stream=codec_name",
		"-of", "default=noprint_wrappers=1:nokey=1",
		input.Name(),
	)
	codecOutput, err := probe.Output()
	if err != nil {
		fail(err, audioFailedMessage(err))
		return
	}
	codec := strings.TrimSpace(string(codecOutput))

	output, err := os.CreateTemp("", "audio-output-*.mp3")
	if err != nil {
		fail(err, audioFailedMessage(err))
		return
	}
	defer os.Remove(output.Name())
	output.Close()

	args, err := ffmpegArgs(input.Name(), output.Name(), codec, audio.SongLimiting)
	if err != nil {
		fail(err, "unsupported audio type")
		return
	}

	cmd := exec.CommandContext(fileCtx, "ffmpeg", args...)
	if err := cmd.Run(); err != nil {
		fail(err, audioFailedMessage(err))
		return
	}

	result, err := os.Open(output.Name())
	if err != nil {
		fail(err, audioFailedMessage(err))
		return
	}
	defer result.Close()
	info, err := result.Stat()
	if err != nil {
		fail(err, audioFailedMessage(err))
		return
	}
	fileName, err := makeFileName()
	if err != nil {
		fail(err, audioFailedMessage(err))
		return
	}
	key := fmt.Sprintf("audio/ready/%d/%s.mp3", audio.MusicianID, fileName)
	if err := s3.Upload(fileCtx, key, "audio/mpeg", result, info.Size()); err != nil {
		fail(err, audioFailedMessage(err))
		return
	}
	err = filesService.ChangeAudioReady(fileCtx, audio.ID, key, lockedAt)
	if err != nil {
		logger.Log.Error("worker2 failed to mark audio ready",
			zap.Int("audioID", audio.ID),
			zap.String("key", key),
			zap.Error(err),
		)
		// Ответ с ошибкой не доказывает, что UPDATE откатился: сервер мог
		// зафиксировать Ready и s3_key, а клиент не получил подтверждение.
		committed, absent := confirmReadyUpload(workerCtx, filesService, audio.ID, key)
		if !committed {
			if !absent {
				publishAudioEvent(events, audio.ID)
				return
			}
			if delErr := deleteObject(workerCtx, s3, key); delErr != nil {
				logger.Log.Error("worker2 failed to delete ready audio",
					zap.Int("audioID", audio.ID),
					zap.String("key", key),
					zap.Error(delErr),
				)
			}
			if errors.Is(err, service.ErrAudioLockLost) {
				return
			}
			fail(err, audioFailedMessage(err))
			return
		}
		logger.Log.Info("worker2 audio ready committed despite client error",
			zap.Int("audioID", audio.ID),
			zap.String("key", key),
		)
	}
	publishAudioEvent(events, audio.ID)
	deleteOriginalAudio(workerCtx, filesService, s3, audio.ID, audio.OriginalS3Key)
}

// confirmReadyUpload перечитывает строку после ошибки ChangeAudioReady.
// absent истинен только когда чтение прошло и загруженный ключ в ней не записан:
// только тогда объект в S3 можно удалять.
func confirmReadyUpload(ctx context.Context, filesService FilesService, audioID int, key string) (committed, absent bool) {
	checkCtx, cancel := finishCtx(ctx)
	defer cancel()
	status, storedKey, err := filesService.GetAudioFileState(checkCtx, audioID)
	if errors.Is(err, service.ErrAudioNotFound) {
		return false, true
	}
	if err != nil {
		logger.Log.Error("worker2 cannot confirm audio ready was not committed",
			zap.Int("audioID", audioID),
			zap.String("key", key),
			zap.Error(err),
		)
		return false, false
	}
	if storedKey == key {
		return status == "Ready", false
	}
	return false, true
}

func ffmpegArgs(inputPath, outputPath, codec string, songLimiting int) ([]string, error) {
	args := []string{"-i", inputPath}
	if songLimiting > 0 {
		args = append(args, "-t", strconv.Itoa(songLimiting))
	}
	args = append(args, "-map", "0:a:0", "-vn")
	switch codec {
	case "mp3":
		args = append(args, "-c:a", "copy")
	case "pcm_s16le", "pcm_s24le", "pcm_s32le", "pcm_u8", "pcm_f32le", "pcm_f64le":
		args = append(args, "-c:a", "libmp3lame", "-b:a", "192k")
	default:
		return nil, fmt.Errorf("unsupported codec %s", codec)
	}
	args = append(args, "-y", outputPath)
	return args, nil
}

func markAudioFailed(ctx context.Context, filesService FilesService, s3 ObjectStorage, events AudioEvents, audioID int, lockedAt time.Time, originalKey, userMsg string, cause error) {
	logger.Log.Error("worker2 audio processing failed",
		zap.Int("audioID", audioID),
		zap.String("error", userMsg),
		zap.Error(cause),
	)
	markCtx, cancel := finishCtx(ctx)
	defer cancel()
	if err := filesService.ChangeAudioFailed(markCtx, audioID, userMsg, lockedAt); err != nil {
		logger.Log.Error("worker2 failed to mark audio as failed",
			zap.Int("audioID", audioID),
			zap.Error(err),
		)
		return
	}
	publishAudioEvent(events, audioID)
	deleteOriginalAudio(ctx, filesService, s3, audioID, originalKey)
}

func deleteOriginalAudio(ctx context.Context, filesService FilesService, s3 ObjectStorage, audioID int, originalKey string) {
	if originalKey == "" {
		return
	}
	if err := deleteObject(ctx, s3, originalKey); err != nil {
		logger.Log.Error("failed to delete original audio",
			zap.Int("audioID", audioID),
			zap.String("key", originalKey),
			zap.Error(err),
		)
		return
	}
	clearCtx, cancel := finishCtx(ctx)
	defer cancel()
	if err := filesService.ClearOriginalAudio(clearCtx, audioID, originalKey); err != nil {
		logger.Log.Error("failed to clear original audio key",
			zap.Int("audioID", audioID),
			zap.String("key", originalKey),
			zap.Error(err),
		)
	}
}

func publishAudioEvent(events AudioEvents, audioID int) {
	if events == nil {
		return
	}
	events.Publish(audioID)
}

func audioFailedMessage(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "audio processing timed out"
	}
	return "audio processing failed"
}

func deleteObject(ctx context.Context, s3 ObjectStorage, key string) error {
	deleteCtx, cancel := finishCtx(ctx)
	defer cancel()
	return s3.Delete(deleteCtx, key)
}

func makeFileName() (string, error) {
	// определяем слайс байт нужной длины
	b := make([]byte, 16)
	_, err := rand.Read(b) // записываем байты в слайс b
	if err != nil {
		fmt.Printf("error: %v\n", err)
		return "", err
	}

	return hex.EncodeToString(b), nil
}
