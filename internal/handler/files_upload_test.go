package handler

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/KiberIGOR/musicianBackSite/internal/auth"
	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/KiberIGOR/musicianBackSite/internal/service"
)

type uploadFiles struct {
	createAudioErr error
	createdAudio   model.UploadAudioResponce
	findAudio      model.UploadAudioResponce
	findAudioErr   error
	findAudioCalls int

	createImageErr error
	createdImage   model.UploadImageResponce
	findImage      model.UploadImageResponce
	findImageErr   error
	findImageCalls int
}

func (f *uploadFiles) CheckMaxAudioLimit(context.Context, int) error { return nil }

func (f *uploadFiles) CreatePadingAudio(context.Context, int, string, int) (model.UploadAudioResponce, error) {
	if f.createAudioErr != nil {
		return model.UploadAudioResponce{}, f.createAudioErr
	}
	return f.createdAudio, nil
}

func (f *uploadFiles) FindAudioByOriginalKey(context.Context, int, string) (model.UploadAudioResponce, error) {
	f.findAudioCalls++
	return f.findAudio, f.findAudioErr
}

func (f *uploadFiles) CreatePendingImage(context.Context, int, string, string) (model.UploadImageResponce, error) {
	if f.createImageErr != nil {
		return model.UploadImageResponce{}, f.createImageErr
	}
	return f.createdImage, nil
}

func (f *uploadFiles) FindImageByS3Key(context.Context, int, string) (model.UploadImageResponce, error) {
	f.findImageCalls++
	return f.findImage, f.findImageErr
}

func (f *uploadFiles) GetAudioStatus(context.Context, int, int) (model.StatusAudioResponce, error) {
	panic("unexpected GetAudioStatus")
}

type uploadStorage struct {
	deleted []string
}

func (s *uploadStorage) Upload(context.Context, string, string, io.Reader, int64) error { return nil }

func (s *uploadStorage) Delete(_ context.Context, key string) error {
	s.deleted = append(s.deleted, key)
	return nil
}

func (s *uploadStorage) URL(key string) string { return "https://cdn.example/" + key }

func TestUploadAudioDoesNotDeleteCommittedInsert(t *testing.T) {
	files := &uploadFiles{
		createAudioErr: errors.New("conn reset"),
		findAudio:      model.UploadAudioResponce{ID: 9, Status: "Pending"},
	}
	storage := &uploadStorage{}
	h := &FilesHandler{files: files, storage: storage}

	rec := httptest.NewRecorder()
	h.UploadAudio(rec, newAudioUpload(t))

	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusAccepted)
	}
	if len(storage.deleted) != 0 {
		t.Fatalf("deleted %v, want none", storage.deleted)
	}
	if files.findAudioCalls != 1 {
		t.Fatalf("find calls = %d, want 1", files.findAudioCalls)
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte(`"id":9`)) {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestUploadAudioDeletesObjectWhenInsertIsAbsent(t *testing.T) {
	files := &uploadFiles{
		createAudioErr: errors.New("conn reset"),
		findAudioErr:   service.ErrAudioNotFound,
	}
	storage := &uploadStorage{}
	h := &FilesHandler{files: files, storage: storage}

	rec := httptest.NewRecorder()
	h.UploadAudio(rec, newAudioUpload(t))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if len(storage.deleted) != 1 {
		t.Fatalf("deleted %v, want one object", storage.deleted)
	}
}

func TestUploadAudioKeepsObjectWhenInsertCheckFails(t *testing.T) {
	files := &uploadFiles{
		createAudioErr: errors.New("conn reset"),
		findAudioErr:   errors.New("db down"),
	}
	storage := &uploadStorage{}
	h := &FilesHandler{files: files, storage: storage}

	rec := httptest.NewRecorder()
	h.UploadAudio(rec, newAudioUpload(t))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if len(storage.deleted) != 0 {
		t.Fatalf("deleted %v, want none", storage.deleted)
	}
}

func TestUploadImageDoesNotDeleteCommittedInsert(t *testing.T) {
	files := &uploadFiles{
		createImageErr: errors.New("conn reset"),
		findImage:      model.UploadImageResponce{URL: "https://cdn.example/images/7/pic.jpg"},
	}
	storage := &uploadStorage{}
	h := &FilesHandler{files: files, storage: storage}

	rec := httptest.NewRecorder()
	h.UploadImage(rec, newImageUpload(t))

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusCreated)
	}
	if len(storage.deleted) != 0 {
		t.Fatalf("deleted %v, want none", storage.deleted)
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte(`https://cdn.example/images/7/pic.jpg`)) {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestUploadImageDeletesObjectWhenInsertIsAbsent(t *testing.T) {
	files := &uploadFiles{
		createImageErr: service.ErrMusicianNotFound,
		findImageErr:   service.ErrImageNotFound,
	}
	storage := &uploadStorage{}
	h := &FilesHandler{files: files, storage: storage}

	rec := httptest.NewRecorder()
	h.UploadImage(rec, newImageUpload(t))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
	if len(storage.deleted) != 1 {
		t.Fatalf("deleted %v, want one object", storage.deleted)
	}
}

func TestUploadImageKeepsObjectWhenInsertCheckFails(t *testing.T) {
	files := &uploadFiles{
		createImageErr: errors.New("conn reset"),
		findImageErr:   errors.New("db down"),
	}
	storage := &uploadStorage{}
	h := &FilesHandler{files: files, storage: storage}

	rec := httptest.NewRecorder()
	h.UploadImage(rec, newImageUpload(t))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if len(storage.deleted) != 0 {
		t.Fatalf("deleted %v, want none", storage.deleted)
	}
}

func newAudioUpload(t *testing.T) *http.Request {
	t.Helper()
	body := &bytes.Buffer{}
	form := multipart.NewWriter(body)
	part, err := form.CreateFormFile("file", "song.mp3")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = part.Write([]byte("ID3" + "0123456789extra")); err != nil {
		t.Fatal(err)
	}
	if err = form.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/uploadaudio?filepromo=30", body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	ctx := context.WithValue(req.Context(), auth.KeyJWTResponse, model.JWTResponse{MusicianID: 7})
	return req.WithContext(ctx)
}

func newImageUpload(t *testing.T) *http.Request {
	t.Helper()
	body := &bytes.Buffer{}
	form := multipart.NewWriter(body)
	part, err := form.CreateFormFile("file", "cover.jpg")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = part.Write([]byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00, 0xD9}); err != nil {
		t.Fatal(err)
	}
	if err = form.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/uploadimage", body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	ctx := context.WithValue(req.Context(), auth.KeyJWTResponse, model.JWTResponse{MusicianID: 7})
	return req.WithContext(ctx)
}
