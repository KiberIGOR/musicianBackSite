package service

import (
	"context"
	"errors"

	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/KiberIGOR/musicianBackSite/internal/repository"
)

var (
	ErrSongNotFound  = errors.New("song not found")
	ErrInvalidSong   = errors.New("invalid song")
	ErrAudioNotReady = errors.New("audio is not ready")
)

type SongsRepository interface {
	GetSongs(ctx context.Context, musicianID int) ([]model.SongResponse, error)
	GetPublicSongs(ctx context.Context, musicianID int) ([]model.SongPublicResponse, error)
	GetSong(ctx context.Context, musicianID, songID int) (model.SongResponse, error)
	CreateSong(ctx context.Context, musicianID int, song model.SongRequest) (model.SongResponse, error)
	PatchSong(ctx context.Context, musicianID int, songID int, song model.SongRequest) (model.SongResponse, error)
	DeleteSong(ctx context.Context, musicianID int, songID int) error
}

type SongsService struct {
	repo SongsRepository
}

func NewSongsService(repo SongsRepository) *SongsService {
	return &SongsService{
		repo: repo,
	}
}

func (s *SongsService) GetSongs(ctx context.Context, musicianID int) ([]model.SongResponse, error) {
	if musicianID <= 0 {
		return nil, ErrMusicianNotFound
	}
	songs, err := s.repo.GetSongs(ctx, musicianID)
	if err != nil {
		return nil, err
	}
	return songs, nil
}

func (s *SongsService) GetPublicSongs(ctx context.Context, musicianID int) ([]model.SongPublicResponse, error) {
	if musicianID <= 0 {
		return nil, ErrMusicianNotFound
	}
	songs, err := s.repo.GetPublicSongs(ctx, musicianID)
	if err != nil {
		return nil, err
	}
	return songs, nil
}

func (s *SongsService) GetSong(ctx context.Context, musicianID, songID int) (model.SongResponse, error) {
	if musicianID <= 0 || songID <= 0 {
		return model.SongResponse{}, ErrSongNotFound
	}
	song, err := s.repo.GetSong(ctx, musicianID, songID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.SongResponse{}, ErrSongNotFound
		}
		return model.SongResponse{}, err
	}
	return song, nil
}

func (s *SongsService) CreateSong(ctx context.Context, musicianID int, song model.SongRequest) (model.SongResponse, error) {
	if musicianID <= 0 {
		return model.SongResponse{}, ErrMusicianNotFound
	}
	if err := validateSong(song); err != nil {
		return model.SongResponse{}, err
	}
	created, err := s.repo.CreateSong(ctx, musicianID, song)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrAudioURLMismatch):
			return model.SongResponse{}, ErrInvalidSong
		case errors.Is(err, repository.ErrAudioNotReady):
			return model.SongResponse{}, ErrAudioNotReady
		case errors.Is(err, repository.ErrAudioNotFound):
			return model.SongResponse{}, ErrAudioNotFound
		case errors.Is(err, repository.ErrImageUnavailable):
			return model.SongResponse{}, ErrImageUnavailable
		case errors.Is(err, repository.ErrNotFound):
			return model.SongResponse{}, ErrMusicianNotFound
		default:
			return model.SongResponse{}, err
		}
	}
	return created, nil
}

func (s *SongsService) PatchSong(ctx context.Context, musicianID int, songID int, song model.SongRequest) (model.SongResponse, error) {
	if musicianID <= 0 || songID <= 0 {
		return model.SongResponse{}, ErrSongNotFound
	}
	if err := validateSong(song); err != nil {
		return model.SongResponse{}, err
	}
	updated, err := s.repo.PatchSong(ctx, musicianID, songID, song)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrAudioURLMismatch):
			return model.SongResponse{}, ErrInvalidSong
		case errors.Is(err, repository.ErrAudioNotReady):
			return model.SongResponse{}, ErrAudioNotReady
		case errors.Is(err, repository.ErrAudioNotFound):
			return model.SongResponse{}, ErrAudioNotFound
		case errors.Is(err, repository.ErrImageUnavailable):
			return model.SongResponse{}, ErrImageUnavailable
		case errors.Is(err, repository.ErrNotFound):
			return model.SongResponse{}, ErrSongNotFound
		default:
			return model.SongResponse{}, err
		}
	}
	return updated, nil
}

func (s *SongsService) DeleteSong(ctx context.Context, musicianID int, songID int) error {
	if musicianID <= 0 || songID <= 0 {
		return ErrSongNotFound
	}
	err := s.repo.DeleteSong(ctx, musicianID, songID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrSongNotFound
		}
		return err
	}
	return nil
}

func validateSong(song model.SongRequest) error {
	if song.SongName == "" || song.ReleasedAt.IsZero() {
		return ErrInvalidSong
	}
	return nil
}
