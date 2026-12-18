package service

import (
	"context"
	"errors"

	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/KiberIGOR/musicianBackSite/internal/repository"
)

var (
	ErrConcertNotFound = errors.New("concert not found")
	ErrInvalidConcert  = errors.New("invalid concert")
)

type ConcertsRepository interface {
	GetConcerts(ctx context.Context, musicianID int, publishedOnly bool) ([]model.ConcertResponse, error)
	CreateConcert(ctx context.Context, musicianID int, concert model.ConcertRequest) (model.ConcertResponse, error)
	PatchConcert(ctx context.Context, musicianID int, concertID int, concert model.ConcertRequest) (model.ConcertResponse, error)
	DeleteConcert(ctx context.Context, musicianID int, concertID int) error
}

type ConcertsService struct {
	repo ConcertsRepository
}

func NewConcertsService(repo ConcertsRepository) *ConcertsService {
	return &ConcertsService{
		repo: repo,
	}
}

func (c *ConcertsService) GetConcerts(ctx context.Context, musicianID int, publishedOnly bool) ([]model.ConcertResponse, error) {
	if musicianID <= 0 {
		return nil, ErrMusicianNotFound
	}
	concerts, err := c.repo.GetConcerts(ctx, musicianID, publishedOnly)
	if err != nil {
		return nil, err
	}
	return concerts, nil
}

func (c *ConcertsService) CreateConcert(ctx context.Context, musicianID int, concert model.ConcertRequest) (model.ConcertResponse, error) {
	if musicianID <= 0 {
		return model.ConcertResponse{}, ErrMusicianNotFound
	}
	if err := validateConcert(concert); err != nil {
		return model.ConcertResponse{}, err
	}
	created, err := c.repo.CreateConcert(ctx, musicianID, concert)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.ConcertResponse{}, ErrMusicianNotFound
		}
		return model.ConcertResponse{}, err
	}
	return created, nil
}

func (c *ConcertsService) PatchConcert(ctx context.Context, musicianID int, concertID int, concert model.ConcertRequest) (model.ConcertResponse, error) {
	if musicianID <= 0 || concertID <= 0 {
		return model.ConcertResponse{}, ErrConcertNotFound
	}
	if err := validateConcert(concert); err != nil {
		return model.ConcertResponse{}, err
	}
	updated, err := c.repo.PatchConcert(ctx, musicianID, concertID, concert)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.ConcertResponse{}, ErrConcertNotFound
		}
		return model.ConcertResponse{}, err
	}
	return updated, nil
}

func (c *ConcertsService) DeleteConcert(ctx context.Context, musicianID int, concertID int) error {
	if musicianID <= 0 || concertID <= 0 {
		return ErrConcertNotFound
	}
	err := c.repo.DeleteConcert(ctx, musicianID, concertID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrConcertNotFound
		}
		return err
	}
	return nil
}

func validateConcert(concert model.ConcertRequest) error {
	if concert.City == "" || concert.ConcertDate.IsZero() {
		return ErrInvalidConcert
	}
	if concert.IsURL && concert.ConcertURL == "" {
		return ErrInvalidConcert
	}
	if !concert.IsURL && concert.ConcertHTML == "" {
		return ErrInvalidConcert
	}
	return nil
}
