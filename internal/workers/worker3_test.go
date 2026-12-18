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

type deleteAudioFake struct {
	filesServiceStub
	steps   []string
	markErr error
}

func (f *deleteAudioFake) ChangeAudioDeleting(context.Context, int) error {
	f.steps = append(f.steps, "deleting")
	return f.markErr
}

func (f *deleteAudioFake) ChangeAudioDelete(context.Context, int) error {
	f.steps = append(f.steps, "deleted")
	return nil
}

func (f *deleteAudioFake) RestoreAudioReady(context.Context, int) error {
	f.steps = append(f.steps, "ready")
	return nil
}

func (f *deleteAudioFake) ClearOriginalAudio(context.Context, int, string) error {
	f.steps = append(f.steps, "clear-original")
	return nil
}

type deleteStorageFake struct {
	steps *[]string
	err   error
}

func (s *deleteStorageFake) Upload(context.Context, string, string, io.Reader, int64) error {
	return nil
}

func (s *deleteStorageFake) Get(context.Context, string) (io.ReadCloser, error) {
	return nil, errors.New("unexpected get")
}

func (s *deleteStorageFake) Delete(_ context.Context, key string) error {
	*s.steps = append(*s.steps, "s3:"+key)
	if s.err != nil && key == "audio/ready.mp3" {
		return s.err
	}
	return nil
}

func TestDeleteAudioMarksDeletedOnlyAfterS3(t *testing.T) {
	files := &deleteAudioFake{}
	storage := &deleteStorageFake{steps: &files.steps}
	deleteAudio(context.Background(), files, storage, model.AudioDeleteResponce{
		ID:            7,
		S3Key:         "audio/ready.mp3",
		OriginalS3Key: "audio/original.wav",
	})

	want := []string{
		"deleting",
		"s3:audio/original.wav",
		"clear-original",
		"s3:audio/ready.mp3",
		"deleted",
	}
	if !reflect.DeepEqual(files.steps, want) {
		t.Fatalf("steps = %v, want %v", files.steps, want)
	}
}

func TestDeleteAudioRestoresReadyWhenS3Fails(t *testing.T) {
	files := &deleteAudioFake{}
	storage := &deleteStorageFake{steps: &files.steps, err: errors.New("s3 down")}
	deleteAudio(context.Background(), files, storage, model.AudioDeleteResponce{
		ID:    7,
		S3Key: "audio/ready.mp3",
	})

	want := []string{"deleting", "s3:audio/ready.mp3", "ready"}
	if !reflect.DeepEqual(files.steps, want) {
		t.Fatalf("steps = %v, want %v", files.steps, want)
	}
}

func TestDeleteAudioSkipsS3WhenMarkFails(t *testing.T) {
	files := &deleteAudioFake{markErr: errors.New("db down")}
	storage := &deleteStorageFake{steps: &files.steps}
	deleteAudio(context.Background(), files, storage, model.AudioDeleteResponce{
		ID:    7,
		S3Key: "audio/ready.mp3",
	})
	if !reflect.DeepEqual(files.steps, []string{"deleting"}) {
		t.Fatalf("steps = %v, want [deleting]", files.steps)
	}
}

func TestDeleteAudioIgnoresMissingRow(t *testing.T) {
	files := &deleteAudioFake{markErr: service.ErrAudioNotFound}
	storage := &deleteStorageFake{steps: &files.steps}
	deleteAudio(context.Background(), files, storage, model.AudioDeleteResponce{
		ID:    7,
		S3Key: "audio/ready.mp3",
	})
	if !reflect.DeepEqual(files.steps, []string{"deleting"}) {
		t.Fatalf("steps = %v, want [deleting]", files.steps)
	}
}

func TestDeleteAudioConfirmsEmptyKey(t *testing.T) {
	files := &deleteAudioFake{}
	storage := &deleteStorageFake{steps: &files.steps}
	deleteAudio(context.Background(), files, storage, model.AudioDeleteResponce{ID: 7})

	want := []string{"deleting", "deleted"}
	if !reflect.DeepEqual(files.steps, want) {
		t.Fatalf("steps = %v, want %v", files.steps, want)
	}
}
