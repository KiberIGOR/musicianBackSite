package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/KiberIGOR/musicianBackSite/internal/audionotify"
	"github.com/KiberIGOR/musicianBackSite/internal/mocks"
	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/KiberIGOR/musicianBackSite/internal/repository"
	"github.com/KiberIGOR/musicianBackSite/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

const plainType = "text/plain; charset=utf-8"

var (
	mp3Bytes  = []byte("ID3" + "0123456789extra")
	wavBytes  = []byte("RIFF\x00\x00\x00\x00WAVE")
	jpegBytes = []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00, 0x01, 0x00, 0xD9}
)

func statusBody(code int) string {
	return http.StatusText(code) + "\n"
}

func textBody(message string) string {
	return message + "\n"
}

func audioEvent(t *testing.T, status model.StatusAudioResponce) string {
	t.Helper()
	payload, err := json.Marshal(status)
	require.NoError(t, err)
	return "event: audio\ndata: " + string(payload) + "\n\n"
}

type deadlineResponseWriter struct {
	*httptest.ResponseRecorder
}

func (w *deadlineResponseWriter) SetReadDeadline(time.Time) error  { return nil }
func (w *deadlineResponseWriter) SetWriteDeadline(time.Time) error { return nil }

func newFilesHandler(t *testing.T, setup func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage)) (*FilesHandler, *audionotify.Hub) {
	t.Helper()
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockFilesRepository(ctrl)
	storage := mocks.NewMockObjectStorage(ctrl)
	if setup != nil {
		setup(repo, storage)
	}
	hub := audionotify.New()
	return &FilesHandler{
		files:   service.NewFilesService(repo),
		storage: storage,
		events:  hub,
	}, hub
}

func newFileRequest(t *testing.T, target string, asForm bool, field, filename string, content []byte, authenticated bool, musicianID int) *http.Request {
	t.Helper()
	var body io.Reader
	contentType := "text/plain"
	if asForm {
		buf := &bytes.Buffer{}
		form := multipart.NewWriter(buf)
		if field != "" {
			part, err := form.CreateFormFile(field, filename)
			require.NoError(t, err)
			_, err = part.Write(content)
			require.NoError(t, err)
		}
		require.NoError(t, form.Close())
		body = buf
		contentType = form.FormDataContentType()
	} else {
		body = bytes.NewReader(content)
	}
	req := httptest.NewRequest(http.MethodPost, target, body)
	req.Header.Set("Content-Type", contentType)
	if authenticated {
		req = withJWT(req, musicianID)
	}
	return req
}

func readRecorder(t *testing.T, rec *httptest.ResponseRecorder) (int, string, string) {
	t.Helper()
	res := rec.Result()
	t.Cleanup(func() { res.Body.Close() })
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	return res.StatusCode, string(body), res.Header.Get("content-type")
}

func TestUploadAudio(t *testing.T) {
	pending := model.UploadAudioResponce{ID: 9, Status: "Pending"}

	type want struct {
		code        int
		response    string
		contentType string
		audio       *model.UploadAudioResponce
	}
	tests := []struct {
		name     string
		want     want
		target   string
		asForm   bool
		field    string
		filename string
		content  []byte
		withJWT  bool
		setup    func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage)
	}{
		{
			name: "positive test mp3",
			want: want{
				code:        http.StatusAccepted,
				contentType: "application/json",
				audio:       &pending,
			},
			target:   "/uploadaudio?filepromo=30",
			asForm:   true,
			field:    "file",
			filename: "song.mp3",
			content:  mp3Bytes,
			withJWT:  true,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				f.EXPECT().CountActiveAudio(gomock.Any(), 7).Return(1, nil)
				s.EXPECT().
					Upload(gomock.Any(), gomock.Any(), "application/octet-stream", gomock.Any(), int64(len(mp3Bytes))).
					Return(nil)
				f.EXPECT().
					CreatePendingAudio(gomock.Any(), 7, gomock.Any(), 30).
					Return(pending, nil)
			},
		},
		{
			name: "positive test wav",
			want: want{
				code:        http.StatusAccepted,
				contentType: "application/json",
				audio:       &pending,
			},
			target:   "/uploadaudio?filepromo=0",
			asForm:   true,
			field:    "file",
			filename: "song.wav",
			content:  wavBytes,
			withJWT:  true,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				f.EXPECT().CountActiveAudio(gomock.Any(), 7).Return(1, nil)
				s.EXPECT().
					Upload(gomock.Any(), gomock.Any(), "application/octet-stream", gomock.Any(), int64(len(wavBytes))).
					Return(nil)
				f.EXPECT().
					CreatePendingAudio(gomock.Any(), 7, gomock.Any(), 0).
					Return(pending, nil)
			},
		},
		{
			name: "negative test no jwt",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			target: "/uploadaudio?filepromo=30",
		},
		{
			name: "negative test audio limit",
			want: want{
				code:        http.StatusTooManyRequests,
				response:    textBody("request limit reached"),
				contentType: plainType,
			},
			target:  "/uploadaudio?filepromo=30",
			withJWT: true,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				f.EXPECT().CountActiveAudio(gomock.Any(), 7).Return(repository.MaxActiveAudio, nil)
			},
		},
		{
			name: "negative test limit check failed",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			target:  "/uploadaudio?filepromo=30",
			withJWT: true,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				f.EXPECT().CountActiveAudio(gomock.Any(), 7).Return(0, errors.New("db down"))
			},
		},
		{
			name: "negative test invalid filepromo",
			want: want{
				code:        http.StatusBadRequest,
				response:    textBody("invalid filepromo limiting"),
				contentType: plainType,
			},
			target:  "/uploadaudio",
			withJWT: true,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				f.EXPECT().CountActiveAudio(gomock.Any(), 7).Return(1, nil)
			},
		},
		{
			name: "negative test negative filepromo",
			want: want{
				code:        http.StatusBadRequest,
				response:    textBody("invalid filepromo limiting"),
				contentType: plainType,
			},
			target:  "/uploadaudio?filepromo=-1",
			withJWT: true,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				f.EXPECT().CountActiveAudio(gomock.Any(), 7).Return(1, nil)
			},
		},
		{
			name: "negative test invalid form",
			want: want{
				code:        http.StatusBadRequest,
				response:    textBody("invalid form"),
				contentType: plainType,
			},
			target:  "/uploadaudio?filepromo=30",
			content: []byte("nope"),
			withJWT: true,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				f.EXPECT().CountActiveAudio(gomock.Any(), 7).Return(1, nil)
			},
		},
		{
			name: "negative test invalid file",
			want: want{
				code:        http.StatusBadRequest,
				response:    textBody("invalid file"),
				contentType: plainType,
			},
			target:  "/uploadaudio?filepromo=30",
			asForm:  true,
			withJWT: true,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				f.EXPECT().CountActiveAudio(gomock.Any(), 7).Return(1, nil)
			},
		},
		{
			name: "negative test short audio",
			want: want{
				code:        http.StatusBadRequest,
				response:    textBody("unsupported audio type"),
				contentType: plainType,
			},
			target:   "/uploadaudio?filepromo=30",
			asForm:   true,
			field:    "file",
			filename: "song.mp3",
			content:  []byte("ID"),
			withJWT:  true,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				f.EXPECT().CountActiveAudio(gomock.Any(), 7).Return(1, nil)
			},
		},
		{
			name: "negative test unsupported audio",
			want: want{
				code:        http.StatusBadRequest,
				response:    textBody("unsupported audio type"),
				contentType: plainType,
			},
			target:   "/uploadaudio?filepromo=30",
			asForm:   true,
			field:    "file",
			filename: "song.bin",
			content:  bytes.Repeat([]byte{0}, 12),
			withJWT:  true,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				f.EXPECT().CountActiveAudio(gomock.Any(), 7).Return(1, nil)
			},
		},
		{
			name: "negative test upload failed",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			target:   "/uploadaudio?filepromo=30",
			asForm:   true,
			field:    "file",
			filename: "song.mp3",
			content:  mp3Bytes,
			withJWT:  true,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				f.EXPECT().CountActiveAudio(gomock.Any(), 7).Return(1, nil)
				s.EXPECT().
					Upload(gomock.Any(), gomock.Any(), "application/octet-stream", gomock.Any(), int64(len(mp3Bytes))).
					Return(errors.New("s3 down"))
			},
		},
		{
			name: "positive test insert committed despite client error",
			want: want{
				code:        http.StatusAccepted,
				contentType: "application/json",
				audio:       &pending,
			},
			target:   "/uploadaudio?filepromo=30",
			asForm:   true,
			field:    "file",
			filename: "song.mp3",
			content:  mp3Bytes,
			withJWT:  true,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				f.EXPECT().CountActiveAudio(gomock.Any(), 7).Return(1, nil)
				s.EXPECT().
					Upload(gomock.Any(), gomock.Any(), "application/octet-stream", gomock.Any(), int64(len(mp3Bytes))).
					Return(nil)
				f.EXPECT().
					CreatePendingAudio(gomock.Any(), 7, gomock.Any(), 30).
					Return(model.UploadAudioResponce{}, errors.New("conn reset"))
				f.EXPECT().
					FindAudioByOriginalKey(gomock.Any(), 7, gomock.Any()).
					Return(pending, nil)
			},
		},
		{
			name: "negative test delete object when insert is absent",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			target:   "/uploadaudio?filepromo=30",
			asForm:   true,
			field:    "file",
			filename: "song.mp3",
			content:  mp3Bytes,
			withJWT:  true,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				f.EXPECT().CountActiveAudio(gomock.Any(), 7).Return(1, nil)
				s.EXPECT().
					Upload(gomock.Any(), gomock.Any(), "application/octet-stream", gomock.Any(), int64(len(mp3Bytes))).
					Return(nil)
				f.EXPECT().
					CreatePendingAudio(gomock.Any(), 7, gomock.Any(), 30).
					Return(model.UploadAudioResponce{}, errors.New("conn reset"))
				f.EXPECT().
					FindAudioByOriginalKey(gomock.Any(), 7, gomock.Any()).
					Return(model.UploadAudioResponce{}, repository.ErrNotFound)
				s.EXPECT().Delete(gomock.Any(), gomock.Any()).Return(nil)
			},
		},
		{
			name: "negative test keep object when insert check fails",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			target:   "/uploadaudio?filepromo=30",
			asForm:   true,
			field:    "file",
			filename: "song.mp3",
			content:  mp3Bytes,
			withJWT:  true,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				f.EXPECT().CountActiveAudio(gomock.Any(), 7).Return(1, nil)
				s.EXPECT().
					Upload(gomock.Any(), gomock.Any(), "application/octet-stream", gomock.Any(), int64(len(mp3Bytes))).
					Return(nil)
				f.EXPECT().
					CreatePendingAudio(gomock.Any(), 7, gomock.Any(), 30).
					Return(model.UploadAudioResponce{}, errors.New("conn reset"))
				f.EXPECT().
					FindAudioByOriginalKey(gomock.Any(), 7, gomock.Any()).
					Return(model.UploadAudioResponce{}, errors.New("db down"))
			},
		},
		{
			name: "negative test limit after upload",
			want: want{
				code:        http.StatusTooManyRequests,
				response:    textBody("request limit reached"),
				contentType: plainType,
			},
			target:   "/uploadaudio?filepromo=30",
			asForm:   true,
			field:    "file",
			filename: "song.mp3",
			content:  mp3Bytes,
			withJWT:  true,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				f.EXPECT().CountActiveAudio(gomock.Any(), 7).Return(1, nil)
				s.EXPECT().
					Upload(gomock.Any(), gomock.Any(), "application/octet-stream", gomock.Any(), int64(len(mp3Bytes))).
					Return(nil)
				f.EXPECT().
					CreatePendingAudio(gomock.Any(), 7, gomock.Any(), 30).
					Return(model.UploadAudioResponce{}, repository.ErrActiveAudioLimit)
				f.EXPECT().
					FindAudioByOriginalKey(gomock.Any(), 7, gomock.Any()).
					Return(model.UploadAudioResponce{}, repository.ErrNotFound)
				s.EXPECT().Delete(gomock.Any(), gomock.Any()).Return(nil)
			},
		},
		{
			name: "negative test delete failed",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			target:   "/uploadaudio?filepromo=30",
			asForm:   true,
			field:    "file",
			filename: "song.mp3",
			content:  mp3Bytes,
			withJWT:  true,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				f.EXPECT().CountActiveAudio(gomock.Any(), 7).Return(1, nil)
				s.EXPECT().
					Upload(gomock.Any(), gomock.Any(), "application/octet-stream", gomock.Any(), int64(len(mp3Bytes))).
					Return(nil)
				f.EXPECT().
					CreatePendingAudio(gomock.Any(), 7, gomock.Any(), 30).
					Return(model.UploadAudioResponce{}, errors.New("conn reset"))
				f.EXPECT().
					FindAudioByOriginalKey(gomock.Any(), 7, gomock.Any()).
					Return(model.UploadAudioResponce{}, repository.ErrNotFound)
				s.EXPECT().Delete(gomock.Any(), gomock.Any()).Return(errors.New("s3 down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h, _ := newFilesHandler(t, test.setup)
			request := newFileRequest(t, test.target, test.asForm, test.field, test.filename, test.content, test.withJWT, 7)
			rec := httptest.NewRecorder()
			h.UploadAudio(rec, request)

			code, body, contentType := readRecorder(t, rec)
			assert.Equal(t, test.want.code, code)
			if test.want.audio != nil {
				var got model.APIResponse[model.UploadAudioResponce]
				require.NoError(t, json.Unmarshal([]byte(body), &got))
				assert.Equal(t, *test.want.audio, got.Data)
			} else {
				assert.Equal(t, test.want.response, body)
			}
			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, contentType)
			}
		})
	}
}

func TestUploadImage(t *testing.T) {
	image := model.UploadImageResponce{URL: "https://cdn.example/images/7/pic.jpg"}

	type want struct {
		code        int
		response    string
		contentType string
		image       *model.UploadImageResponce
	}
	tests := []struct {
		name         string
		want         want
		asForm       bool
		field        string
		filename     string
		content      []byte
		large        bool
		withJWT      bool
		zeroMusician bool
		setup        func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage)
	}{
		{
			name: "positive test",
			want: want{
				code:        http.StatusCreated,
				contentType: "application/json",
				image:       &image,
			},
			asForm:   true,
			field:    "file",
			filename: "cover.jpg",
			content:  jpegBytes,
			withJWT:  true,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				s.EXPECT().
					Upload(gomock.Any(), gomock.Any(), "image/jpeg", gomock.Any(), int64(len(jpegBytes))).
					Return(nil)
				s.EXPECT().URL(gomock.Any()).Return(image.URL)
				f.EXPECT().
					CreatePendingImage(gomock.Any(), 7, gomock.Any(), image.URL).
					Return(image, nil)
			},
		},
		{
			name: "negative test no jwt",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
		},
		{
			name: "negative test invalid form",
			want: want{
				code:        http.StatusBadRequest,
				response:    textBody("invalid form"),
				contentType: plainType,
			},
			content: []byte("nope"),
			withJWT: true,
		},
		{
			name: "negative test invalid file",
			want: want{
				code:        http.StatusBadRequest,
				response:    textBody("invalid file"),
				contentType: plainType,
			},
			asForm:  true,
			withJWT: true,
		},
		{
			name: "negative test empty file",
			want: want{
				code:        http.StatusBadRequest,
				response:    textBody("invalid file"),
				contentType: plainType,
			},
			asForm:   true,
			field:    "file",
			filename: "cover.jpg",
			withJWT:  true,
		},
		{
			name: "negative test unsupported image",
			want: want{
				code:        http.StatusBadRequest,
				response:    textBody("unsupported image type"),
				contentType: plainType,
			},
			asForm:   true,
			field:    "file",
			filename: "notes.txt",
			content:  []byte("not-an-image"),
			withJWT:  true,
		},
		{
			name: "negative test file too large",
			want: want{
				code:        http.StatusRequestEntityTooLarge,
				response:    textBody("file too large"),
				contentType: plainType,
			},
			asForm:   true,
			field:    "file",
			filename: "cover.jpg",
			large:    true,
			withJWT:  true,
		},
		{
			name: "negative test upload failed",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			asForm:   true,
			field:    "file",
			filename: "cover.jpg",
			content:  jpegBytes,
			withJWT:  true,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				s.EXPECT().
					Upload(gomock.Any(), gomock.Any(), "image/jpeg", gomock.Any(), int64(len(jpegBytes))).
					Return(errors.New("s3 down"))
			},
		},
		{
			name: "positive test insert committed despite client error",
			want: want{
				code:        http.StatusCreated,
				contentType: "application/json",
				image:       &image,
			},
			asForm:   true,
			field:    "file",
			filename: "cover.jpg",
			content:  jpegBytes,
			withJWT:  true,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				s.EXPECT().
					Upload(gomock.Any(), gomock.Any(), "image/jpeg", gomock.Any(), int64(len(jpegBytes))).
					Return(nil)
				s.EXPECT().URL(gomock.Any()).Return("https://cdn.example/images/7/generated.jpg")
				f.EXPECT().
					CreatePendingImage(gomock.Any(), 7, gomock.Any(), "https://cdn.example/images/7/generated.jpg").
					Return(model.UploadImageResponce{}, errors.New("conn reset"))
				f.EXPECT().
					FindImageByS3Key(gomock.Any(), 7, gomock.Any()).
					Return(image, nil)
			},
		},
		{
			name: "positive test fills empty saved url",
			want: want{
				code:        http.StatusCreated,
				contentType: "application/json",
				image:       &image,
			},
			asForm:   true,
			field:    "file",
			filename: "cover.jpg",
			content:  jpegBytes,
			withJWT:  true,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				s.EXPECT().
					Upload(gomock.Any(), gomock.Any(), "image/jpeg", gomock.Any(), int64(len(jpegBytes))).
					Return(nil)
				s.EXPECT().URL(gomock.Any()).Return(image.URL)
				f.EXPECT().
					CreatePendingImage(gomock.Any(), 7, gomock.Any(), image.URL).
					Return(model.UploadImageResponce{}, errors.New("conn reset"))
				f.EXPECT().
					FindImageByS3Key(gomock.Any(), 7, gomock.Any()).
					Return(model.UploadImageResponce{}, nil)
			},
		},
		{
			name: "negative test musician not found",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			asForm:       true,
			field:        "file",
			filename:     "cover.jpg",
			content:      jpegBytes,
			withJWT:      true,
			zeroMusician: true,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				s.EXPECT().
					Upload(gomock.Any(), gomock.Any(), "image/jpeg", gomock.Any(), int64(len(jpegBytes))).
					Return(nil)
				s.EXPECT().URL(gomock.Any()).Return(image.URL)
				s.EXPECT().Delete(gomock.Any(), gomock.Any()).Return(nil)
			},
		},
		{
			name: "negative test keep object when insert check fails",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			asForm:   true,
			field:    "file",
			filename: "cover.jpg",
			content:  jpegBytes,
			withJWT:  true,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				s.EXPECT().
					Upload(gomock.Any(), gomock.Any(), "image/jpeg", gomock.Any(), int64(len(jpegBytes))).
					Return(nil)
				s.EXPECT().URL(gomock.Any()).Return(image.URL)
				f.EXPECT().
					CreatePendingImage(gomock.Any(), 7, gomock.Any(), image.URL).
					Return(model.UploadImageResponce{}, errors.New("conn reset"))
				f.EXPECT().
					FindImageByS3Key(gomock.Any(), 7, gomock.Any()).
					Return(model.UploadImageResponce{}, errors.New("db down"))
			},
		},
		{
			name: "negative test delete failed",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			asForm:   true,
			field:    "file",
			filename: "cover.jpg",
			content:  jpegBytes,
			withJWT:  true,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				s.EXPECT().
					Upload(gomock.Any(), gomock.Any(), "image/jpeg", gomock.Any(), int64(len(jpegBytes))).
					Return(nil)
				s.EXPECT().URL(gomock.Any()).Return(image.URL)
				f.EXPECT().
					CreatePendingImage(gomock.Any(), 7, gomock.Any(), image.URL).
					Return(model.UploadImageResponce{}, errors.New("conn reset"))
				f.EXPECT().
					FindImageByS3Key(gomock.Any(), 7, gomock.Any()).
					Return(model.UploadImageResponce{}, repository.ErrNotFound)
				s.EXPECT().Delete(gomock.Any(), gomock.Any()).Return(errors.New("s3 down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			content := test.content
			if test.large {
				content = bytes.Repeat([]byte{0xFF, 0xD8, 0xFF, 0xE0}, (maxImageBytes/4)+1)
			}
			h, _ := newFilesHandler(t, test.setup)
			musicianID := 7
			if test.zeroMusician {
				musicianID = 0
			}
			request := newFileRequest(t, "/uploadimage", test.asForm, test.field, test.filename, content, test.withJWT, musicianID)
			rec := httptest.NewRecorder()
			h.UploadImage(rec, request)

			code, body, contentType := readRecorder(t, rec)
			assert.Equal(t, test.want.code, code)
			if test.want.image != nil {
				var got model.APIResponse[model.UploadImageResponce]
				require.NoError(t, json.Unmarshal([]byte(body), &got))
				assert.Equal(t, *test.want.image, got.Data)
			} else {
				assert.Equal(t, test.want.response, body)
			}
			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, contentType)
			}
		})
	}
}

func TestAudioStatusSSEEvents(t *testing.T) {
	ready := model.StatusAudioResponce{ID: 5, Status: "Ready", URL: "audio/ready/5.mp3"}
	readyURL := model.StatusAudioResponce{ID: 5, Status: "Ready", URL: "https://cdn.example/audio/ready/5.mp3"}
	failed := model.StatusAudioResponce{ID: 5, Status: "Failed", Error: "decode failed"}
	pending := model.StatusAudioResponce{ID: 5, Status: "Pending"}
	statusSeen := make(chan struct{})

	type want struct {
		code         int
		response     string
		contentType  string
		cacheControl string
		events       []model.StatusAudioResponce
	}
	tests := []struct {
		name         string
		want         want
		withJWT      bool
		setID        bool
		audioID      string
		cancel       bool
		publish      bool
		zeroMusician bool
		seen         chan struct{}
		setup        func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage)
	}{
		{
			name: "negative test no jwt",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			setID:   true,
			audioID: "5",
		},
		{
			name: "negative test invalid id",
			want: want{
				code:        http.StatusBadRequest,
				response:    statusBody(http.StatusBadRequest),
				contentType: plainType,
			},
			withJWT: true,
			setID:   true,
			audioID: "abc",
		},
		{
			name: "negative test audio not found",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			withJWT: true,
			setID:   true,
			audioID: "5",
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				f.EXPECT().
					GetAudioStatus(gomock.Any(), 7, 5).
					Return(model.StatusAudioResponce{}, repository.ErrNotFound)
			},
		},
		{
			name: "negative test musician not found",
			want: want{
				code:        http.StatusNotFound,
				response:    statusBody(http.StatusNotFound),
				contentType: plainType,
			},
			withJWT:      true,
			zeroMusician: true,
			setID:        true,
			audioID:      "5",
		},
		{
			name: "negative test internal error",
			want: want{
				code:        http.StatusInternalServerError,
				response:    statusBody(http.StatusInternalServerError),
				contentType: plainType,
			},
			withJWT: true,
			setID:   true,
			audioID: "5",
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				f.EXPECT().
					GetAudioStatus(gomock.Any(), 7, 5).
					Return(model.StatusAudioResponce{}, errors.New("db down"))
			},
		},
		{
			name: "positive test ready",
			want: want{
				code:         http.StatusOK,
				contentType:  "text/event-stream",
				cacheControl: "no-cache",
				events:       []model.StatusAudioResponce{readyURL},
			},
			withJWT: true,
			setID:   true,
			audioID: "5",
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				f.EXPECT().GetAudioStatus(gomock.Any(), 7, 5).Return(ready, nil)
				s.EXPECT().URL(ready.URL).Return(readyURL.URL)
			},
		},
		{
			name: "positive test failed",
			want: want{
				code:         http.StatusOK,
				contentType:  "text/event-stream",
				cacheControl: "no-cache",
				events:       []model.StatusAudioResponce{failed},
			},
			withJWT: true,
			setID:   true,
			audioID: "5",
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				f.EXPECT().GetAudioStatus(gomock.Any(), 7, 5).Return(failed, nil)
			},
		},
		{
			name: "positive test pending stops with request",
			want: want{
				code:         http.StatusOK,
				contentType:  "text/event-stream",
				cacheControl: "no-cache",
				events:       []model.StatusAudioResponce{pending},
			},
			withJWT: true,
			setID:   true,
			audioID: "5",
			cancel:  true,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				f.EXPECT().GetAudioStatus(gomock.Any(), 7, 5).Return(pending, nil)
			},
		},
		{
			name: "positive test pending then ready",
			want: want{
				code:         http.StatusOK,
				contentType:  "text/event-stream",
				cacheControl: "no-cache",
				events:       []model.StatusAudioResponce{pending, readyURL},
			},
			withJWT: true,
			setID:   true,
			audioID: "5",
			publish: true,
			seen:    statusSeen,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				gomock.InOrder(
					f.EXPECT().
						GetAudioStatus(gomock.Any(), 7, 5).
						DoAndReturn(func(context.Context, int, int) (model.StatusAudioResponce, error) {
							close(statusSeen)
							return pending, nil
						}),
					f.EXPECT().
						GetAudioStatus(gomock.Any(), 7, 5).
						Return(ready, nil),
				)
				s.EXPECT().URL(ready.URL).Return(readyURL.URL)
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h, hub := newFilesHandler(t, test.setup)
			request := httptest.NewRequest(http.MethodGet, "/audio/"+test.audioID+"/status", nil)
			if test.cancel {
				ctx, cancel := context.WithCancel(request.Context())
				cancel()
				request = request.WithContext(ctx)
			}
			if test.withJWT {
				musicianID := 7
				if test.zeroMusician {
					musicianID = 0
				}
				request = withJWT(request, musicianID)
			}
			if test.setID {
				request = withChiURLParam(request, "id", test.audioID)
			}

			rec := httptest.NewRecorder()
			w := &deadlineResponseWriter{ResponseRecorder: rec}
			if test.publish {
				done := make(chan struct{})
				go func() {
					defer close(done)
					h.AudioStatusSSEEvents(w, request)
				}()
				select {
				case <-test.seen:
				case <-time.After(2 * time.Second):
					t.Fatal("audio status was not read")
				}
				hub.Publish(5)
				select {
				case <-done:
				case <-time.After(2 * time.Second):
					t.Fatal("sse handler did not finish")
				}
			} else {
				h.AudioStatusSSEEvents(w, request)
			}

			code, body, contentType := readRecorder(t, rec)
			assert.Equal(t, test.want.code, code)
			if test.want.events != nil {
				var response string
				for _, event := range test.want.events {
					response += audioEvent(t, event)
				}
				assert.Equal(t, response, body)
			} else {
				assert.Equal(t, test.want.response, body)
			}
			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, contentType)
			}
			if test.want.cacheControl != "" {
				assert.Equal(t, test.want.cacheControl, rec.Header().Get("Cache-Control"))
			}
		})
	}
}
