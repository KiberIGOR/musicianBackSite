package service

import (
	"context"
	"errors"
	"time"

	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/KiberIGOR/musicianBackSite/internal/repository"
)

var (
	ErrAudioLimit    = errors.New("audio limit reached")
	ErrAudioLockLost = errors.New("audio lock lost")
	ErrAudioNotFound = errors.New("audio not found")
	ErrImageNotFound = errors.New("image not found")
)

type SystemRepository interface {
	CountActiveAudio(ctx context.Context, musicianID int) (int, error)
	CreatePendingAudio(ctx context.Context, musicianID int, originalS3Key string, songLimiting int) (model.UploadAudioResponce, error)
	GetPendingAudios(ctx context.Context) ([]model.PandingAudioResponce, error)
	ChangeAudioProcessing(ctx context.Context, audioID int) (time.Time, error)
	ChangeAudioReady(ctx context.Context, audioID int, url string, lockedAt time.Time) error
	ChangeAudioFailed(ctx context.Context, audioID int, audioErr string, lockedAt time.Time) error
	ChangeAudioDelete(ctx context.Context, audioID int) error
	RestoreAudioReady(ctx context.Context, audioID int) error
	GetAudioStatus(ctx context.Context, musicianID, audioID int) (model.StatusAudioResponce, error)
	GetAudiosToDelete(ctx context.Context) ([]model.AudioDeleteResponce, error)
	GetOriginalsToDelete(ctx context.Context) ([]model.AudioDeleteResponce, error)
	ClearOriginalAudio(ctx context.Context, audioID int, originalS3Key string) error
	CreatePendingImage(ctx context.Context, musicianID int, s3Key, imageURL string) (model.UploadImageResponce, error)
	GetImagesToDelete(ctx context.Context) ([]model.ImageDeleteResponce, error)
	ChangeImageDelete(ctx context.Context, imageID int) error
	RestoreImagePending(ctx context.Context, imageID int) error
}

type SystemService struct {
	repo SystemRepository
}

func NewSystemService(repo SystemRepository) *SystemService {
	return &SystemService{repo: repo}
}

func (s *SystemService) GetStatstics(ctx context.Context) (model.StatisticsResponse, error) {
	return model.StatisticsResponse{}, ErrNotImplemented
}

func (s *SystemService) CheckMaxAudioLimit(ctx context.Context, musicianID int) error {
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

func (s *SystemService) CreatePadingAudio(ctx context.Context, musicianID int, originalS3Key string, filePromoLimitingInt int) (model.UploadAudioResponce, error) {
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

func (s *SystemService) GetPandingAudios(ctx context.Context) ([]model.PandingAudioResponce, error) {
	return s.repo.GetPendingAudios(ctx)
}

func (s *SystemService) ChangeAudioProcessing(ctx context.Context, audioId int) (time.Time, error) {
	if audioId <= 0 {
		return time.Time{}, errors.New("invalid audio id")
	}
	return s.repo.ChangeAudioProcessing(ctx, audioId)
}

func (s *SystemService) ChangeAudioReady(ctx context.Context, audioId int, url string, lockedAt time.Time) error {
	if audioId <= 0 {
		return errors.New("invalid audio id")
	}
	err := s.repo.ChangeAudioReady(ctx, audioId, url, lockedAt)
	if errors.Is(err, repository.ErrAudioLockLost) || errors.Is(err, repository.ErrNotFound) {
		return ErrAudioLockLost
	}
	return err
}

func (s *SystemService) GetAudioStatus(ctx context.Context, musicianID, audioID int) (model.StatusAudioResponce, error) {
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

func (s *SystemService) GetAudiosToDelete(ctx context.Context) ([]model.AudioDeleteResponce, error) {
	return s.repo.GetAudiosToDelete(ctx)
}

func (s *SystemService) GetOriginalsToDelete(ctx context.Context) ([]model.AudioDeleteResponce, error) {
	return s.repo.GetOriginalsToDelete(ctx)
}

func (s *SystemService) ClearOriginalAudio(ctx context.Context, audioID int, originalS3Key string) error {
	if audioID <= 0 || originalS3Key == "" {
		return errors.New("invalid audio original")
	}
	return s.repo.ClearOriginalAudio(ctx, audioID, originalS3Key)
}

func (s *SystemService) ChangeAudioFailed(ctx context.Context, audioId int, audioErr string, lockedAt time.Time) error {
	if audioId <= 0 {
		return errors.New("invalid audio id")
	}
	return s.repo.ChangeAudioFailed(ctx, audioId, audioErr, lockedAt)
}

func (s *SystemService) ChangeAudioDelete(ctx context.Context, audioId int) error {
	if audioId <= 0 {
		return errors.New("invalid audio id")
	}
	err := s.repo.ChangeAudioDelete(ctx, audioId)
	if errors.Is(err, repository.ErrNotFound) {
		return ErrAudioNotFound
	}
	return err
}

func (s *SystemService) RestoreAudioReady(ctx context.Context, audioId int) error {
	if audioId <= 0 {
		return errors.New("invalid audio id")
	}
	err := s.repo.RestoreAudioReady(ctx, audioId)
	if errors.Is(err, repository.ErrNotFound) {
		return ErrAudioNotFound
	}
	return err
}

func (s *SystemService) CreatePendingImage(ctx context.Context, musicianID int, s3Key, imageURL string) (model.UploadImageResponce, error) {
	if musicianID <= 0 {
		return model.UploadImageResponce{}, ErrMusicianNotFound
	}
	if s3Key == "" || imageURL == "" {
		return model.UploadImageResponce{}, errors.New("empty image key")
	}
	return s.repo.CreatePendingImage(ctx, musicianID, s3Key, imageURL)
}

func (s *SystemService) GetImagesToDelete(ctx context.Context) ([]model.ImageDeleteResponce, error) {
	return s.repo.GetImagesToDelete(ctx)
}

func (s *SystemService) ChangeImageDelete(ctx context.Context, imageID int) error {
	if imageID <= 0 {
		return errors.New("invalid image id")
	}
	err := s.repo.ChangeImageDelete(ctx, imageID)
	if errors.Is(err, repository.ErrNotFound) {
		return ErrImageNotFound
	}
	return err
}

func (s *SystemService) RestoreImagePending(ctx context.Context, imageID int) error {
	if imageID <= 0 {
		return errors.New("invalid image id")
	}
	err := s.repo.RestoreImagePending(ctx, imageID)
	if errors.Is(err, repository.ErrNotFound) {
		return ErrImageNotFound
	}
	return err
}
