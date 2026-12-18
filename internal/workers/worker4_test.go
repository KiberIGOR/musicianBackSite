package workers

import (
	"context"
	"errors"
	"io"
	"reflect"
	"testing"

	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/KiberIGOR/musicianBackSite/internal/service"
)

type deleteImageFake struct {
	filesServiceStub
	steps   []string
	markErr error
}

func (f *deleteImageFake) ChangeImageDeleting(context.Context, int) error {
	f.steps = append(f.steps, "deleting")
	return f.markErr
}

func (f *deleteImageFake) ChangeImageDelete(context.Context, int) error {
	f.steps = append(f.steps, "deleted")
	return nil
}

func (f *deleteImageFake) RestoreImagePending(context.Context, int) error {
	f.steps = append(f.steps, "pending")
	return nil
}

type deleteImageStorage struct {
	steps *[]string
	err   error
}

func (s *deleteImageStorage) Upload(context.Context, string, string, io.Reader, int64) error {
	return nil
}

func (s *deleteImageStorage) Get(context.Context, string) (io.ReadCloser, error) {
	return nil, errors.New("unexpected get")
}

func (s *deleteImageStorage) Delete(_ context.Context, key string) error {
	*s.steps = append(*s.steps, "s3:"+key)
	return s.err
}

func TestDeleteImageMarksDeletedOnlyAfterS3(t *testing.T) {
	files := &deleteImageFake{}
	storage := &deleteImageStorage{steps: &files.steps}
	deleteImage(context.Background(), files, storage, model.ImageDeleteResponce{
		ID:    4,
		S3Key: "images/1/cover.jpg",
	})

	want := []string{"deleting", "s3:images/1/cover.jpg", "deleted"}
	if !reflect.DeepEqual(files.steps, want) {
		t.Fatalf("steps = %v, want %v", files.steps, want)
	}
}

func TestDeleteImageRestoresPendingWhenS3Fails(t *testing.T) {
	files := &deleteImageFake{}
	storage := &deleteImageStorage{steps: &files.steps, err: errors.New("s3 down")}
	deleteImage(context.Background(), files, storage, model.ImageDeleteResponce{
		ID:    4,
		S3Key: "images/1/cover.jpg",
	})

	want := []string{"deleting", "s3:images/1/cover.jpg", "pending"}
	if !reflect.DeepEqual(files.steps, want) {
		t.Fatalf("steps = %v, want %v", files.steps, want)
	}
}

func TestDeleteImageSkipsS3WhenMarkFails(t *testing.T) {
	files := &deleteImageFake{markErr: errors.New("db down")}
	storage := &deleteImageStorage{steps: &files.steps}
	deleteImage(context.Background(), files, storage, model.ImageDeleteResponce{
		ID:    4,
		S3Key: "images/1/cover.jpg",
	})
	if !reflect.DeepEqual(files.steps, []string{"deleting"}) {
		t.Fatalf("steps = %v, want [deleting]", files.steps)
	}
}

func TestDeleteImageIgnoresMissingRow(t *testing.T) {
	files := &deleteImageFake{markErr: service.ErrImageNotFound}
	storage := &deleteImageStorage{steps: &files.steps}
	deleteImage(context.Background(), files, storage, model.ImageDeleteResponce{
		ID:    4,
		S3Key: "images/1/cover.jpg",
	})
	if !reflect.DeepEqual(files.steps, []string{"deleting"}) {
		t.Fatalf("steps = %v, want [deleting]", files.steps)
	}
}

func TestDeleteImageConfirmsEmptyKey(t *testing.T) {
	files := &deleteImageFake{}
	storage := &deleteImageStorage{steps: &files.steps}
	deleteImage(context.Background(), files, storage, model.ImageDeleteResponce{ID: 4})

	want := []string{"deleting", "deleted"}
	if !reflect.DeepEqual(files.steps, want) {
		t.Fatalf("steps = %v, want %v", files.steps, want)
	}
}
