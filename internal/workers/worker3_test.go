package workers

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/KiberIGOR/musicianBackSite/internal/mocks"
	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/KiberIGOR/musicianBackSite/internal/repository"
	"go.uber.org/mock/gomock"
)

func TestRunWorker3(t *testing.T) {
	files, storage := newFilesDeps(t, nil)
	stop, cancel := context.WithCancel(context.Background())
	cancel()
	RunWorker3(stop, context.Background(), files, storage)
}

func TestRunExclusive(t *testing.T) {
	called := false
	runExclusive(func() { called = true })
	if !called {
		t.Fatal("exclusive function was not called")
	}
}

func TestProcess3(t *testing.T) {
	audio := model.AudioDeleteResponce{ID: 7, S3Key: "audio/ready.mp3", OriginalS3Key: "audio/original.wav"}
	original := model.AudioDeleteResponce{ID: 8, OriginalS3Key: "audio/original-only.wav"}

	tests := []struct {
		name   string
		cancel bool
		setup  func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage)
	}{
		{
			name: "list failed",
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				f.EXPECT().GetAudiosToDelete(gomock.Any()).Return(nil, errors.New("db down"))
			},
		},
		{
			name:   "stops when the pass context is done",
			cancel: true,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				f.EXPECT().GetAudiosToDelete(gomock.Any()).Return([]model.AudioDeleteResponce{audio}, nil)
			},
		},
		{
			name: "originals list failed",
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				gomock.InOrder(
					f.EXPECT().GetAudiosToDelete(gomock.Any()).Return([]model.AudioDeleteResponce{}, nil),
					f.EXPECT().GetOriginalsToDelete(gomock.Any()).Return(nil, errors.New("db down")),
				)
			},
		},
		{
			name:   "stops before an original",
			cancel: true,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				gomock.InOrder(
					f.EXPECT().GetAudiosToDelete(gomock.Any()).Return([]model.AudioDeleteResponce{}, nil),
					f.EXPECT().GetOriginalsToDelete(gomock.Any()).Return([]model.AudioDeleteResponce{original}, nil),
				)
			},
		},
		{
			name: "deletes audios and leftover originals",
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				gomock.InOrder(
					f.EXPECT().GetAudiosToDelete(gomock.Any()).Return([]model.AudioDeleteResponce{audio}, nil),
					f.EXPECT().ChangeAudioDeleting(gomock.Any(), 7).Return(nil),
					s.EXPECT().Delete(gomock.Any(), "audio/original.wav").Return(nil),
					f.EXPECT().ClearOriginalAudio(gomock.Any(), 7, "audio/original.wav").Return(nil),
					s.EXPECT().Delete(gomock.Any(), "audio/ready.mp3").Return(nil),
					f.EXPECT().ChangeAudioDelete(gomock.Any(), 7).Return(nil),
					f.EXPECT().GetOriginalsToDelete(gomock.Any()).Return([]model.AudioDeleteResponce{original}, nil),
					s.EXPECT().Delete(gomock.Any(), "audio/original-only.wav").Return(nil),
					f.EXPECT().ClearOriginalAudio(gomock.Any(), 8, "audio/original-only.wav").Return(nil),
				)
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			files, storage := newFilesDeps(t, test.setup)
			ctx := context.Background()
			if test.cancel {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			process3(ctx, files, storage)
		})
	}
}

func TestDeleteAudio(t *testing.T) {
	withOriginal := model.AudioDeleteResponce{ID: 7, S3Key: "audio/ready.mp3", OriginalS3Key: "audio/original.wav"}
	readyOnly := model.AudioDeleteResponce{ID: 7, S3Key: "audio/ready.mp3"}
	empty := model.AudioDeleteResponce{ID: 7}

	tests := []struct {
		name  string
		audio model.AudioDeleteResponce
		setup func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage)
	}{
		{
			name:  "marks deleted only after s3",
			audio: withOriginal,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				gomock.InOrder(
					f.EXPECT().ChangeAudioDeleting(gomock.Any(), 7).Return(nil),
					s.EXPECT().Delete(gomock.Any(), "audio/original.wav").Return(nil),
					f.EXPECT().ClearOriginalAudio(gomock.Any(), 7, "audio/original.wav").Return(nil),
					s.EXPECT().Delete(gomock.Any(), "audio/ready.mp3").Return(nil),
					f.EXPECT().ChangeAudioDelete(gomock.Any(), 7).Return(nil),
				)
			},
		},
		{
			name:  "restores ready when s3 fails",
			audio: readyOnly,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				gomock.InOrder(
					f.EXPECT().ChangeAudioDeleting(gomock.Any(), 7).Return(nil),
					s.EXPECT().Delete(gomock.Any(), "audio/ready.mp3").Return(errors.New("s3 down")),
					f.EXPECT().RestoreAudioReady(gomock.Any(), 7).Return(nil),
				)
			},
		},
		{
			name:  "restore failure stays deleting",
			audio: readyOnly,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				gomock.InOrder(
					f.EXPECT().ChangeAudioDeleting(gomock.Any(), 7).Return(nil),
					s.EXPECT().Delete(gomock.Any(), "audio/ready.mp3").Return(errors.New("s3 down")),
					f.EXPECT().RestoreAudioReady(gomock.Any(), 7).Return(errors.New("db down")),
				)
			},
		},
		{
			name:  "original delete does not stop the ready object",
			audio: withOriginal,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				gomock.InOrder(
					f.EXPECT().ChangeAudioDeleting(gomock.Any(), 7).Return(nil),
					s.EXPECT().Delete(gomock.Any(), "audio/original.wav").Return(errors.New("s3 down")),
					s.EXPECT().Delete(gomock.Any(), "audio/ready.mp3").Return(nil),
					f.EXPECT().ChangeAudioDelete(gomock.Any(), 7).Return(nil),
				)
			},
		},
		{
			name:  "skips s3 when mark fails",
			audio: readyOnly,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				f.EXPECT().ChangeAudioDeleting(gomock.Any(), 7).Return(errors.New("db down"))
			},
		},
		{
			name:  "ignores a missing row",
			audio: readyOnly,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				f.EXPECT().ChangeAudioDeleting(gomock.Any(), 7).Return(repository.ErrNotFound)
			},
		},
		{
			name:  "confirms an empty key",
			audio: empty,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				gomock.InOrder(
					f.EXPECT().ChangeAudioDeleting(gomock.Any(), 7).Return(nil),
					f.EXPECT().ChangeAudioDelete(gomock.Any(), 7).Return(nil),
				)
			},
		},
		{
			name:  "missing row on the final mark is ignored",
			audio: empty,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				gomock.InOrder(
					f.EXPECT().ChangeAudioDeleting(gomock.Any(), 7).Return(nil),
					f.EXPECT().ChangeAudioDelete(gomock.Any(), 7).Return(repository.ErrNotFound),
				)
			},
		},
		{
			name:  "final mark failure is logged",
			audio: empty,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				gomock.InOrder(
					f.EXPECT().ChangeAudioDeleting(gomock.Any(), 7).Return(nil),
					f.EXPECT().ChangeAudioDelete(gomock.Any(), 7).Return(errors.New("db down")),
				)
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			files, storage := newFilesDeps(t, test.setup)
			deleteAudio(context.Background(), files, storage, test.audio)
		})
	}
}

func TestWait(t *testing.T) {
	tests := []struct {
		name  string
		ctx   func() (context.Context, context.CancelFunc)
		delay time.Duration
		want  bool
	}{
		{
			name:  "timer fires",
			ctx:   func() (context.Context, context.CancelFunc) { return context.WithCancel(context.Background()) },
			delay: time.Millisecond,
			want:  true,
		},
		{
			name: "stop wins",
			ctx: func() (context.Context, context.CancelFunc) {
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				return ctx, cancel
			},
			delay: time.Hour,
			want:  false,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := test.ctx()
			defer cancel()
			if got := wait(ctx, test.delay); got != test.want {
				t.Fatalf("wait = %v, want %v", got, test.want)
			}
		})
	}
}
