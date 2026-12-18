package service

import (
	"context"
	"errors"
	"time"

	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/KiberIGOR/musicianBackSite/internal/repository"
)

var (
	ErrAudioLimit       = errors.New("audio limit reached")
	ErrAudioLockLost    = errors.New("audio lock lost")
	ErrAudioNotFound    = errors.New("audio not found")
	ErrImageNotFound    = errors.New("image not found")
	ErrImageUnavailable = errors.New("image unavailable")
)

type FilesRepository interface {
	CountActiveAudio(ctx context.Context, musicianID int) (int, error)
	CreatePendingAudio(ctx context.Context, musicianID int, originalS3Key string, songLimiting int) (model.UploadAudioResponce, error)
	FindAudioByOriginalKey(ctx context.Context, musicianID int, originalS3Key string) (model.UploadAudioResponce, error)
	GetPendingAudios(ctx context.Context) ([]model.PandingAudioResponce, error)
	ChangeAudioProcessing(ctx context.Context, audioID int) (time.Time, error)
	ChangeAudioReady(ctx context.Context, audioID int, url string, lockedAt time.Time) error
	GetAudioFileState(ctx context.Context, audioID int) (status, s3Key string, err error)
	ChangeAudioFailed(ctx context.Context, audioID int, audioErr string, lockedAt time.Time) error
	ChangeAudioDeleting(ctx context.Context, audioID int) error
	ChangeAudioDelete(ctx context.Context, audioID int) error
	RestoreAudioReady(ctx context.Context, audioID int) error
	GetAudioStatus(ctx context.Context, musicianID, audioID int) (model.StatusAudioResponce, error)
	GetAudiosToDelete(ctx context.Context) ([]model.AudioDeleteResponce, error)
	GetOriginalsToDelete(ctx context.Context) ([]model.AudioDeleteResponce, error)
	ClearOriginalAudio(ctx context.Context, audioID int, originalS3Key string) error
	CreatePendingImage(ctx context.Context, musicianID int, s3Key, imageURL string) (model.UploadImageResponce, error)
	FindImageByS3Key(ctx context.Context, musicianID int, s3Key string) (model.UploadImageResponce, error)
	GetImagesToDelete(ctx context.Context) ([]model.ImageDeleteResponce, error)
	ChangeImageDeleting(ctx context.Context, imageID int) error
	ChangeImageDelete(ctx context.Context, imageID int) error
	RestoreImagePending(ctx context.Context, imageID int) error
}

type FilesService struct {
	repo FilesRepository
}

func NewFilesService(repo FilesRepository) *FilesService {
	return &FilesService{repo: repo}
}

func (s *FilesService) CheckMaxAudioLimit(ctx context.Context, musicianID int) error {
	if musicianID <= 0 {
		return ErrMusicianNotFound
	}
	count, err := s.repo.CountActiveAudio(ctx, musicianID)
	if err != nil {
		return err
	}
	if count >= repository.MaxActiveAudio {
		return ErrAudioLimit
	}
	return nil
}

func (s *FilesService) CreatePadingAudio(ctx context.Context, musicianID int, originalS3Key string, filePromoLimitingInt int) (model.UploadAudioResponce, error) {
	if musicianID <= 0 {
		return model.UploadAudioResponce{}, ErrMusicianNotFound
	}
	if originalS3Key == "" {
		return model.UploadAudioResponce{}, errors.New("empty audio key")
	}
	audio, err := s.repo.CreatePendingAudio(ctx, musicianID, originalS3Key, filePromoLimitingInt)
	if errors.Is(err, repository.ErrActiveAudioLimit) {
		return model.UploadAudioResponce{}, ErrAudioLimit
	}
	return audio, err
}

func (s *FilesService) FindAudioByOriginalKey(ctx context.Context, musicianID int, originalS3Key string) (model.UploadAudioResponce, error) {
	if musicianID <= 0 || originalS3Key == "" {
		return model.UploadAudioResponce{}, ErrAudioNotFound
	}
	audio, err := s.repo.FindAudioByOriginalKey(ctx, musicianID, originalS3Key)
	if errors.Is(err, repository.ErrNotFound) {
		return model.UploadAudioResponce{}, ErrAudioNotFound
	}
	return audio, err
}

func (s *FilesService) GetPandingAudios(ctx context.Context) ([]model.PandingAudioResponce, error) {
	return s.repo.GetPendingAudios(ctx)
}

func (s *FilesService) ChangeAudioProcessing(ctx context.Context, audioId int) (time.Time, error) {
	if audioId <= 0 {
		return time.Time{}, errors.New("invalid audio id")
	}
	return s.repo.ChangeAudioProcessing(ctx, audioId)
}

func (s *FilesService) ChangeAudioReady(ctx context.Context, audioId int, url string, lockedAt time.Time) error {
	if audioId <= 0 {
		return errors.New("invalid audio id")
	}
	err := s.repo.ChangeAudioReady(ctx, audioId, url, lockedAt)
	if errors.Is(err, repository.ErrAudioLockLost) || errors.Is(err, repository.ErrNotFound) {
		return ErrAudioLockLost
	}
	return err
}

func (s *FilesService) GetAudioFileState(ctx context.Context, audioID int) (string, string, error) {
	if audioID <= 0 {
		return "", "", ErrAudioNotFound
	}
	status, s3Key, err := s.repo.GetAudioFileState(ctx, audioID)
	if errors.Is(err, repository.ErrNotFound) {
		return "", "", ErrAudioNotFound
	}
	return status, s3Key, err
}

func (s *FilesService) GetAudioStatus(ctx context.Context, musicianID, audioID int) (model.StatusAudioResponce, error) {
	if musicianID <= 0 {
		return model.StatusAudioResponce{}, ErrMusicianNotFound
	}
	if audioID <= 0 {
		return model.StatusAudioResponce{}, ErrAudioNotFound
	}
	status, err := s.repo.GetAudioStatus(ctx, musicianID, audioID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.StatusAudioResponce{}, ErrAudioNotFound
		}
		return model.StatusAudioResponce{}, err
	}
	switch status.Status {
	case "Ready":
		status.Error = ""
	case "Failed":
		status.URL = ""
	default:
		status.URL = ""
		status.Error = ""
	}
	return status, nil
}

func (s *FilesService) GetAudiosToDelete(ctx context.Context) ([]model.AudioDeleteResponce, error) {
	return s.repo.GetAudiosToDelete(ctx)
}

func (s *FilesService) GetOriginalsToDelete(ctx context.Context) ([]model.AudioDeleteResponce, error) {
	return s.repo.GetOriginalsToDelete(ctx)
}

func (s *FilesService) ClearOriginalAudio(ctx context.Context, audioID int, originalS3Key string) error {
	if audioID <= 0 || originalS3Key == "" {
		return errors.New("invalid audio original")
	}
	return s.repo.ClearOriginalAudio(ctx, audioID, originalS3Key)
}

func (s *FilesService) ChangeAudioFailed(ctx context.Context, audioId int, audioErr string, lockedAt time.Time) error {
	if audioId <= 0 {
		return errors.New("invalid audio id")
	}
	return s.repo.ChangeAudioFailed(ctx, audioId, audioErr, lockedAt)
}

func (s *FilesService) ChangeAudioDeleting(ctx context.Context, audioId int) error {
	if audioId <= 0 {
		return errors.New("invalid audio id")
	}
	err := s.repo.ChangeAudioDeleting(ctx, audioId)
	if errors.Is(err, repository.ErrNotFound) {
		return ErrAudioNotFound
	}
	return err
}

func (s *FilesService) ChangeAudioDelete(ctx context.Context, audioId int) error {
	if audioId <= 0 {
		return errors.New("invalid audio id")
	}
	err := s.repo.ChangeAudioDelete(ctx, audioId)
	if errors.Is(err, repository.ErrNotFound) {
		return ErrAudioNotFound
	}
	return err
}

func (s *FilesService) RestoreAudioReady(ctx context.Context, audioId int) error {
	if audioId <= 0 {
		return errors.New("invalid audio id")
	}
	err := s.repo.RestoreAudioReady(ctx, audioId)
	if errors.Is(err, repository.ErrNotFound) {
		return ErrAudioNotFound
	}
	return err
}

func (s *FilesService) CreatePendingImage(ctx context.Context, musicianID int, s3Key, imageURL string) (model.UploadImageResponce, error) {
	if musicianID <= 0 {
		return model.UploadImageResponce{}, ErrMusicianNotFound
	}
	if s3Key == "" || imageURL == "" {
		return model.UploadImageResponce{}, errors.New("empty image key")
	}
	return s.repo.CreatePendingImage(ctx, musicianID, s3Key, imageURL)
}

func (s *FilesService) FindImageByS3Key(ctx context.Context, musicianID int, s3Key string) (model.UploadImageResponce, error) {
	if musicianID <= 0 || s3Key == "" {
		return model.UploadImageResponce{}, ErrImageNotFound
	}
	image, err := s.repo.FindImageByS3Key(ctx, musicianID, s3Key)
	if errors.Is(err, repository.ErrNotFound) {
		return model.UploadImageResponce{}, ErrImageNotFound
	}
	return image, err
}

func (s *FilesService) GetImagesToDelete(ctx context.Context) ([]model.ImageDeleteResponce, error) {
	return s.repo.GetImagesToDelete(ctx)
}

func (s *FilesService) ChangeImageDeleting(ctx context.Context, imageID int) error {
	if imageID <= 0 {
		return errors.New("invalid image id")
	}
	err := s.repo.ChangeImageDeleting(ctx, imageID)
	if errors.Is(err, repository.ErrNotFound) {
		return ErrImageNotFound
	}
	return err
}

func (s *FilesService) ChangeImageDelete(ctx context.Context, imageID int) error {
	if imageID <= 0 {
		return errors.New("invalid image id")
	}
	err := s.repo.ChangeImageDelete(ctx, imageID)
	if errors.Is(err, repository.ErrNotFound) {
		return ErrImageNotFound
	}
	return err
}

func (s *FilesService) RestoreImagePending(ctx context.Context, imageID int) error {
	if imageID <= 0 {
		return errors.New("invalid image id")
	}
	err := s.repo.RestoreImagePending(ctx, imageID)
	if errors.Is(err, repository.ErrNotFound) {
		return ErrImageNotFound
	}
	return err
}
