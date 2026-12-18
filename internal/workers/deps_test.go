package workers

import (
	"testing"

	"github.com/KiberIGOR/musicianBackSite/internal/mocks"
	"github.com/KiberIGOR/musicianBackSite/internal/service"
	"go.uber.org/mock/gomock"
)

func newMusicianService(t *testing.T, setup func(r *mocks.MockMusicianRepository)) *service.MusicianService {
	t.Helper()
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockMusicianRepository(ctrl)
	if setup != nil {
		setup(repo)
	}
	return service.NewMusicianService(repo)
}

func newFilesDeps(t *testing.T, setup func(f *mocks.MockFilesRepository, s *mocks.MockObjectStorage)) (*service.FilesService, *mocks.MockObjectStorage) {
	t.Helper()
	ctrl := gomock.NewController(t)
	files := mocks.NewMockFilesRepository(ctrl)
	storage := mocks.NewMockObjectStorage(ctrl)
	if setup != nil {
		setup(files, storage)
	}
	return service.NewFilesService(files), storage
}
