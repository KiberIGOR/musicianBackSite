package workers

import (
	"context"
	"errors"
	"testing"

	"github.com/KiberIGOR/musicianBackSite/internal/mocks"
	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/KiberIGOR/musicianBackSite/internal/repository"
	"go.uber.org/mock/gomock"
)

func TestRunWorker4(t *testing.T) {
	files, storage := newFilesDeps(t, nil)
	stop, cancel := context.WithCancel(context.Background())
	cancel()
	RunWorker4(stop, context.Background(), files, storage)
}

func TestProcess4(t *testing.T) {
	image := model.ImageDeleteResponce{ID: 4, S3Key: "images/1/cover.jpg"}

	tests := []struct {
		name   string
		cancel bool
		setup  func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage)
	}{
		{
			name: "list failed",
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				f.EXPECT().GetImagesToDelete(gomock.Any()).Return(nil, errors.New("db down"))
			},
		},
		{
			name:   "stops when the pass context is done",
			cancel: true,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				f.EXPECT().GetImagesToDelete(gomock.Any()).Return([]model.ImageDeleteResponce{image}, nil)
			},
		},
		{
			name: "deletes an image",
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				gomock.InOrder(
					f.EXPECT().GetImagesToDelete(gomock.Any()).Return([]model.ImageDeleteResponce{image}, nil),
					f.EXPECT().ChangeImageDeleting(gomock.Any(), 4).Return(nil),
					s.EXPECT().Delete(gomock.Any(), "images/1/cover.jpg").Return(nil),
					f.EXPECT().ChangeImageDelete(gomock.Any(), 4).Return(nil),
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
			process4(ctx, files, storage)
		})
	}
}

func TestDeleteImage(t *testing.T) {
	image := model.ImageDeleteResponce{ID: 4, S3Key: "images/1/cover.jpg"}
	empty := model.ImageDeleteResponce{ID: 4}

	tests := []struct {
		name  string
		image model.ImageDeleteResponce
		setup func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage)
	}{
		{
			name:  "marks deleted only after s3",
			image: image,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				gomock.InOrder(
					f.EXPECT().ChangeImageDeleting(gomock.Any(), 4).Return(nil),
					s.EXPECT().Delete(gomock.Any(), "images/1/cover.jpg").Return(nil),
					f.EXPECT().ChangeImageDelete(gomock.Any(), 4).Return(nil),
				)
			},
		},
		{
			name:  "restores pending when s3 fails",
			image: image,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				gomock.InOrder(
					f.EXPECT().ChangeImageDeleting(gomock.Any(), 4).Return(nil),
					s.EXPECT().Delete(gomock.Any(), "images/1/cover.jpg").Return(errors.New("s3 down")),
					f.EXPECT().RestoreImagePending(gomock.Any(), 4).Return(nil),
				)
			},
		},
		{
			name:  "restore failure stays deleting",
			image: image,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				gomock.InOrder(
					f.EXPECT().ChangeImageDeleting(gomock.Any(), 4).Return(nil),
					s.EXPECT().Delete(gomock.Any(), "images/1/cover.jpg").Return(errors.New("s3 down")),
					f.EXPECT().RestoreImagePending(gomock.Any(), 4).Return(errors.New("db down")),
				)
			},
		},
		{
			name:  "skips s3 when mark fails",
			image: image,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				f.EXPECT().ChangeImageDeleting(gomock.Any(), 4).Return(errors.New("db down"))
			},
		},
		{
			name:  "ignores a missing row",
			image: image,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				f.EXPECT().ChangeImageDeleting(gomock.Any(), 4).Return(repository.ErrNotFound)
			},
		},
		{
			name:  "confirms an empty key",
			image: empty,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				gomock.InOrder(
					f.EXPECT().ChangeImageDeleting(gomock.Any(), 4).Return(nil),
					f.EXPECT().ChangeImageDelete(gomock.Any(), 4).Return(nil),
				)
			},
		},
		{
			name:  "missing row on the final mark is ignored",
			image: empty,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				gomock.InOrder(
					f.EXPECT().ChangeImageDeleting(gomock.Any(), 4).Return(nil),
					f.EXPECT().ChangeImageDelete(gomock.Any(), 4).Return(repository.ErrNotFound),
				)
			},
		},
		{
			name:  "final mark failure is logged",
			image: empty,
			setup: func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage) {
				gomock.InOrder(
					f.EXPECT().ChangeImageDeleting(gomock.Any(), 4).Return(nil),
					f.EXPECT().ChangeImageDelete(gomock.Any(), 4).Return(errors.New("db down")),
				)
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			files, storage := newFilesDeps(t, test.setup)
			deleteImage(context.Background(), files, storage, test.image)
		})
	}
}
