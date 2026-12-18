package handler

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/KiberIGOR/musicianBackSite/internal/audionotify"
	"github.com/KiberIGOR/musicianBackSite/internal/auth"
	"github.com/KiberIGOR/musicianBackSite/internal/logger"
	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/KiberIGOR/musicianBackSite/internal/service"
	"github.com/KiberIGOR/musicianBackSite/internal/storage"
	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
)

type ObjectStorage interface {
	Upload(ctx context.Context, key, contentType string, body io.Reader, size int64) error
	Delete(ctx context.Context, key string) error
	URL(key string) string
}

type FilesService interface {
	CheckMaxAudioLimit(ctx context.Context, musicianID int) error
	CreatePadingAudio(ctx context.Context, musicianID int, originalS3Key string, filePromoLimitingInt int) (model.UploadAudioResponce, error)
	FindAudioByOriginalKey(ctx context.Context, musicianID int, originalS3Key string) (model.UploadAudioResponce, error)
	CreatePendingImage(ctx context.Context, musicianID int, s3Key, imageURL string) (model.UploadImageResponce, error)
	FindImageByS3Key(ctx context.Context, musicianID int, s3Key string) (model.UploadImageResponce, error)
	GetAudioStatus(ctx context.Context, musicianID, audioId int) (model.StatusAudioResponce, error)
}

type FilesHandler struct {
	files   FilesService
	storage ObjectStorage
	events  *audionotify.Hub
}

func NewFilesHandler(files FilesService, s3Service *storage.S3, events *audionotify.Hub) *FilesHandler {
	return &FilesHandler{
		files:   files,
		storage: s3Service,
		events:  events,
	}
}

func (h *FilesHandler) UploadAudio(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 2*time.Minute)
	defer cancel()
	JWTResp, ok := req.Context().Value(auth.KeyJWTResponse).(model.JWTResponse)
	if !ok {
		respondInternalError(res, errors.New("PatchMusician error: no JWTResponse"))
		return
	}
	//Проверяем что запросов на загрузку файла не больше MaxActiveAudio
	err := h.files.CheckMaxAudioLimit(ctx, JWTResp.MusicianID)
	if err != nil {
		if errors.Is(err, service.ErrAudioLimit) {
			http.Error(res, "request limit reached", http.StatusTooManyRequests)
			return
		}
		respondInternalError(res, err)
		return
	}
	//Получаем ограничение аудиофайла по секундам из url
	q := req.URL.Query()
	filePromoLimiting := q.Get("filepromo")
	filePromoLimitingInt, err := strconv.Atoi(filePromoLimiting)
	if err != nil || filePromoLimitingInt < 0 {
		http.Error(res, "invalid filepromo limiting", http.StatusBadRequest)
		return
	}
	//Ограничиваем файл размером 220мб
	req.Body = http.MaxBytesReader(res, req.Body, 220<<20)
	if err := req.ParseMultipartForm(32 << 20); err != nil {
		http.Error(res, "invalid form", http.StatusBadRequest)
		return
	}
	file, header, err := req.FormFile("file")
	if err != nil {
		http.Error(res, "invalid file", http.StatusBadRequest)
		return
	}
	defer file.Close()
	//Проверка, что файл mp3/wav
	prefix := make([]byte, 12)
	if _, err := io.ReadFull(file, prefix); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			http.Error(res, "unsupported audio type", http.StatusBadRequest)
			return
		}
		respondInternalError(res, err)
		return
	}
	if !isAllowedAudio(prefix) {
		http.Error(res, "unsupported audio type", http.StatusBadRequest)
		return
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		respondInternalError(res, err)
		return
	}
	//Генерируем файл name для s3
	fileName, err := makeFileName()
	if err != nil {
		respondInternalError(res, err)
		return
	}
	key := fmt.Sprintf("audio/original/%d/%s", JWTResp.MusicianID, fileName)
	if err := h.storage.Upload(ctx, key, header.Header.Get("Content-Type"), file, header.Size); err != nil {
		respondInternalError(res, err)
		return
	}
	audioRes, err := h.files.CreatePadingAudio(ctx, JWTResp.MusicianID, key, filePromoLimitingInt)
	if err != nil {
		// Ошибка клиента не доказывает, что COMMIT не прошёл.
		saved, found, findErr := readCommittedUpload(ctx, func(ctx context.Context) (model.UploadAudioResponce, error) {
			return h.files.FindAudioByOriginalKey(ctx, JWTResp.MusicianID, key)
		}, service.ErrAudioNotFound)
		if findErr != nil {
			respondInternalError(res, fmt.Errorf("kept s3 object %s, audio insert unconfirmed: %w", key, errors.Join(err, findErr)))
			return
		}
		if found {
			logger.Log.Info("upload audio insert committed despite client error",
				zap.Int("audioID", saved.ID),
				zap.String("key", key),
				zap.Error(err),
			)
			respondJSON(res, http.StatusAccepted, model.APIResponse[model.UploadAudioResponce]{Data: saved})
			return
		}
		if delErr := h.deleteUncommitted(ctx, key); delErr != nil {
			respondInternalError(res, errors.Join(err, delErr))
			return
		}
		if errors.Is(err, service.ErrAudioLimit) {
			http.Error(res, "request limit reached", http.StatusTooManyRequests)
			return
		}
		respondInternalError(res, err)
		return
	}
	response := model.APIResponse[model.UploadAudioResponce]{
		Data: audioRes,
	}
	respondJSON(res, http.StatusAccepted, response)
}

func isAllowedAudio(prefix []byte) bool {
	if len(prefix) < 12 {
		return false
	}
	if bytes.HasPrefix(prefix, []byte("ID3")) {
		return true
	}
	if prefix[0] == 0xFF && (prefix[1]&0xE0) == 0xE0 {
		return true
	}
	return bytes.HasPrefix(prefix, []byte("RIFF")) && bytes.Equal(prefix[8:12], []byte("WAVE"))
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

func (h *FilesHandler) AudioStatusSSEEvents(res http.ResponseWriter, req *http.Request) {
	JWTResp, ok := req.Context().Value(auth.KeyJWTResponse).(model.JWTResponse)
	if !ok {
		respondInternalError(res, errors.New("AudioStatusSSEEvents error: no JWTResponse"))
		return
	}
	idStr := chi.URLParam(req, "id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		respondBadRequest(res, err)
		return
	}
	updates, unsubscribe := h.events.Subscribe(id)
	defer unsubscribe()

	status, err := h.audioStatus(req.Context(), JWTResp.MusicianID, id)
	if err != nil {
		writeAudioStatusError(res, err)
		return
	}

	flusher, ok := res.(http.Flusher)
	if !ok {
		http.Error(res, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	// Поток живёт, пока обрабатывается аудио. Серверные дедлайны рассчитаны на обычный запрос.
	if err = clearStreamDeadlines(res); err != nil {
		respondInternalError(res, err)
		return
	}
	res.Header().Set("Content-Type", "text/event-stream")
	res.Header().Set("Cache-Control", "no-cache")
	res.Header().Set("X-Accel-Buffering", "no")
	res.WriteHeader(http.StatusOK)
	if err = writeAudioStatus(res, flusher, status); err != nil {
		return
	}
	if audioStatusFinished(status.Status) {
		return
	}

	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-req.Context().Done():
			return
		case <-heartbeat.C:
			if _, err = fmt.Fprint(res, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case <-updates:
			status, err = h.audioStatus(req.Context(), JWTResp.MusicianID, id)
			if err != nil {
				return
			}
			if err = writeAudioStatus(res, flusher, status); err != nil {
				return
			}
			if audioStatusFinished(status.Status) {
				return
			}
		}
	}
}

func (h *FilesHandler) audioStatus(ctx context.Context, musicianID, audioID int) (model.StatusAudioResponce, error) {
	status, err := h.files.GetAudioStatus(ctx, musicianID, audioID)
	if err != nil {
		return model.StatusAudioResponce{}, err
	}
	if status.URL != "" {
		status.URL = h.storage.URL(status.URL)
	}
	return status, nil
}

func clearStreamDeadlines(res http.ResponseWriter) error {
	rc := http.NewResponseController(res)
	if err := rc.SetReadDeadline(time.Time{}); err != nil {
		return fmt.Errorf("clear read deadline: %w", err)
	}
	if err := rc.SetWriteDeadline(time.Time{}); err != nil {
		return fmt.Errorf("clear write deadline: %w", err)
	}
	return nil
}

func writeAudioStatusError(res http.ResponseWriter, err error) {
	if errors.Is(err, service.ErrAudioNotFound) || errors.Is(err, service.ErrMusicianNotFound) {
		http.Error(res, http.StatusText(http.StatusNotFound), http.StatusNotFound)
		return
	}
	respondInternalError(res, err)
}

func audioStatusFinished(status string) bool {
	return status == "Ready" || status == "Failed" || status == "Deleting" || status == "Deleted"
}

func writeAudioStatus(res http.ResponseWriter, flusher http.Flusher, status model.StatusAudioResponce) error {
	payload, err := json.Marshal(status)
	if err != nil {
		return err
	}
	if _, err = fmt.Fprintf(res, "event: audio\ndata: %s\n\n", payload); err != nil {
		return err
	}
	flusher.Flush()
	return nil
}

const maxImageBytes = 15 << 20 // 15 МиБ

func (h *FilesHandler) UploadImage(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 30*time.Second)
	defer cancel()
	JWTResp, ok := req.Context().Value(auth.KeyJWTResponse).(model.JWTResponse)
	if !ok {
		respondInternalError(res, errors.New("UploadImage error: no JWTResponse"))
		return
	}

	req.Body = http.MaxBytesReader(res, req.Body, maxImageBytes+1<<20)
	if err := req.ParseMultipartForm(8 << 20); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			http.Error(res, "file too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(res, "invalid form", http.StatusBadRequest)
		return
	}
	file, header, err := req.FormFile("file")
	if err != nil {
		http.Error(res, "invalid file", http.StatusBadRequest)
		return
	}
	defer file.Close()
	if header.Size <= 0 {
		http.Error(res, "invalid file", http.StatusBadRequest)
		return
	}
	if header.Size > maxImageBytes {
		http.Error(res, "file too large", http.StatusRequestEntityTooLarge)
		return
	}

	prefix := make([]byte, 512)
	n, err := io.ReadFull(file, prefix)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		respondInternalError(res, err)
		return
	}
	prefix = prefix[:n]
	contentType, ext, ok := detectImage(prefix)
	if !ok {
		http.Error(res, "unsupported image type", http.StatusBadRequest)
		return
	}

	fileName, err := makeFileName()
	if err != nil {
		respondInternalError(res, err)
		return
	}
	key := fmt.Sprintf("images/%d/%s%s", JWTResp.MusicianID, fileName, ext)
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		respondInternalError(res, err)
		return
	}
	if err := h.storage.Upload(ctx, key, contentType, file, header.Size); err != nil {
		respondInternalError(res, err)
		return
	}

	imageURL := h.storage.URL(key)
	imageRes, err := h.files.CreatePendingImage(ctx, JWTResp.MusicianID, key, imageURL)
	if err != nil {
		// Ошибка клиента не доказывает, что INSERT не зафиксирован.
		saved, found, findErr := readCommittedUpload(ctx, func(ctx context.Context) (model.UploadImageResponce, error) {
			return h.files.FindImageByS3Key(ctx, JWTResp.MusicianID, key)
		}, service.ErrImageNotFound)
		if findErr != nil {
			respondInternalError(res, fmt.Errorf("kept s3 object %s, image insert unconfirmed: %w", key, errors.Join(err, findErr)))
			return
		}
		if found {
			if saved.URL == "" {
				saved.URL = imageURL
			}
			logger.Log.Info("upload image insert committed despite client error",
				zap.String("key", key),
				zap.Error(err),
			)
			respondJSON(res, http.StatusCreated, model.APIResponse[model.UploadImageResponce]{Data: saved})
			return
		}
		if delErr := h.deleteUncommitted(ctx, key); delErr != nil {
			respondInternalError(res, errors.Join(err, delErr))
			return
		}
		if errors.Is(err, service.ErrMusicianNotFound) {
			http.Error(res, http.StatusText(http.StatusNotFound), http.StatusNotFound)
			return
		}
		respondInternalError(res, err)
		return
	}
	respondJSON(res, http.StatusCreated, model.APIResponse[model.UploadImageResponce]{
		Data: imageRes,
	})
}

func detectImage(prefix []byte) (contentType, ext string, ok bool) {
	switch ct := http.DetectContentType(prefix); ct {
	case "image/jpeg":
		return ct, ".jpg", true
	case "image/png":
		return ct, ".png", true
	case "image/gif":
		return ct, ".gif", true
	case "image/webp":
		return ct, ".webp", true
	}
	if len(prefix) >= 12 && string(prefix[4:8]) == "ftyp" {
		switch string(prefix[8:12]) {
		case "avif", "avis":
			return "image/avif", ".avif", true
		}
	}
	return "", "", false
}

// commitCheckTimeout ограничивает повторное чтение и удаление объекта.
// Они не должны обрываться вместе с исходным запросом: иначе нельзя отличить
// зафиксированную запись от отката.
const commitCheckTimeout = 15 * time.Second

func readCommittedUpload[T any](ctx context.Context, lookup func(context.Context) (T, error), notFound error) (value T, found bool, err error) {
	checkCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), commitCheckTimeout)
	defer cancel()
	value, err = lookup(checkCtx)
	if err == nil {
		return value, true, nil
	}
	if errors.Is(err, notFound) {
		var zero T
		return zero, false, nil
	}
	var zero T
	return zero, false, err
}

func (h *FilesHandler) deleteUncommitted(ctx context.Context, key string) error {
	deleteCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), commitCheckTimeout)
	defer cancel()
	return h.storage.Delete(deleteCtx, key)
}
