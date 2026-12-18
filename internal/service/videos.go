package service

import (
	"context"
	"errors"

	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/KiberIGOR/musicianBackSite/internal/repository"
)

var (
	ErrVideoNotFound = errors.New("video not found")
	ErrInvalidVideo  = errors.New("invalid video")
)

type VideosRepository interface {
	GetVideos(ctx context.Context, musicianID int, publishedOnly bool) ([]model.VideoResponse, error)
	CreateVideo(ctx context.Context, musicianID int, video model.VideoRequest) (model.VideoResponse, error)
	PatchVideo(ctx context.Context, musicianID int, videoID int, video model.VideoRequest) (model.VideoResponse, error)
	DeleteVideo(ctx context.Context, musicianID int, videoID int) error
}

type VideosService struct {
	repo VideosRepository
}

func NewVideosService(repo VideosRepository) *VideosService {
	return &VideosService{
		repo: repo,
	}
}

func (v *VideosService) GetVideos(ctx context.Context, musicianID int, publishedOnly bool) ([]model.VideoResponse, error) {
	if musicianID <= 0 {
		return nil, ErrMusicianNotFound
	}
	videos, err := v.repo.GetVideos(ctx, musicianID, publishedOnly)
	if err != nil {
		return nil, err
	}
	return videos, nil
}

func (v *VideosService) CreateVideo(ctx context.Context, musicianID int, video model.VideoRequest) (model.VideoResponse, error) {
	if musicianID <= 0 {
		return model.VideoResponse{}, ErrMusicianNotFound
	}
	if err := validateVideo(video); err != nil {
		return model.VideoResponse{}, err
	}
	created, err := v.repo.CreateVideo(ctx, musicianID, video)
	if err != nil {
		if errors.Is(err, repository.ErrImageUnavailable) {
			return model.VideoResponse{}, ErrImageUnavailable
		}
		if errors.Is(err, repository.ErrNotFound) {
			return model.VideoResponse{}, ErrMusicianNotFound
		}
		return model.VideoResponse{}, err
	}
	return created, nil
}

func (v *VideosService) PatchVideo(ctx context.Context, musicianID int, videoID int, video model.VideoRequest) (model.VideoResponse, error) {
	if musicianID <= 0 || videoID <= 0 {
		return model.VideoResponse{}, ErrVideoNotFound
	}
	if err := validateVideo(video); err != nil {
		return model.VideoResponse{}, err
	}
	updated, err := v.repo.PatchVideo(ctx, musicianID, videoID, video)
	if err != nil {
		if errors.Is(err, repository.ErrImageUnavailable) {
			return model.VideoResponse{}, ErrImageUnavailable
		}
		if errors.Is(err, repository.ErrNotFound) {
			return model.VideoResponse{}, ErrVideoNotFound
		}
		return model.VideoResponse{}, err
	}
	return updated, nil
}

func (v *VideosService) DeleteVideo(ctx context.Context, musicianID int, videoID int) error {
	if musicianID <= 0 || videoID <= 0 {
		return ErrVideoNotFound
	}
	err := v.repo.DeleteVideo(ctx, musicianID, videoID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrVideoNotFound
		}
		return err
	}
	return nil
}

func validateVideo(video model.VideoRequest) error {
	if video.VideoName == "" || video.VideoURL == "" {
		return ErrInvalidVideo
	}
	return nil
}
