package service

import (
	"context"
	"errors"

	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/KiberIGOR/musicianBackSite/internal/repository"
)

var (
	ErrSlugTaken       = errors.New("slug already taken")
	ErrInvalidMusician = errors.New("invalid musician")
	ErrInvalidAmount   = errors.New("invalid amount")
)

type MusicianRepository interface {
	GetMusicianIDBySlug(ctx context.Context, slug string) (int, error)
	GetBalance(ctx context.Context, musicianID int) (float64, float64, error)
	DeleteMusician(ctx context.Context, musicianID int) error
	GetMusician(ctx context.Context, musicianID int) (model.MusicianResponse, error)
	GetMusicians(ctx context.Context) ([]model.AdminMusicianResponse, error)
	CreateMusician(ctx context.Context, musician *model.MusicianObject) (int, error)
	PatchMusician(ctx context.Context, musicianID int, req model.PatchMusicianRequest) (model.PatchMusicianResponse, error)
	PatchAdminMusician(ctx context.Context, musicianID int, req model.PatchAdminMusicianRequest) (model.PatchAdminMusicianResponse, error)
	IncreaseBalance(ctx context.Context, musicianID int, add float64) (float64, float64, error)
	DecreaseBalance(ctx context.Context, musicianID int, reduce float64) (float64, float64, error)
	GetDebtors(ctx context.Context) ([]model.AdminMusicianResponse, error)
	ListMonthlyChargePeriods(ctx context.Context) (map[int]map[string]struct{}, error)
	ApplyMonthlyCharge(ctx context.Context, musicianID int, period string) error
}

type MusicianService struct {
	repo MusicianRepository
}

func NewMusicianService(repo MusicianRepository) *MusicianService {
	return &MusicianService{
		repo: repo,
	}
}

func (m *MusicianService) GetMusicianIDBySlug(ctx context.Context, slug string) (int, error) {
	id, err := m.repo.GetMusicianIDBySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return 0, ErrMusicianNotFound
		}
		return 0, err
	}
	return id, nil
}
func (m *MusicianService) DeleteMusician(ctx context.Context, musicianID int) error {
	err := m.repo.DeleteMusician(ctx, musicianID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrMusicianNotFound
		}
		return err
	}
	return nil
}
func (m *MusicianService) GetMusician(ctx context.Context, musicianID int) (model.MusicianResponse, error) {
	musician, err := m.repo.GetMusician(ctx, musicianID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.MusicianResponse{}, ErrMusicianNotFound
		}
		return model.MusicianResponse{}, err
	}
	return musician, nil
}
func (m *MusicianService) GetMusicians(ctx context.Context) ([]model.AdminMusicianResponse, error) {
	musicians, err := m.repo.GetMusicians(ctx)
	if err != nil {
		return nil, err
	}
	return musicians, nil
}
func (m *MusicianService) CreateMusician(ctx context.Context, musicianObject *model.MusicianObject) (model.CreateMusicianResponse, error) {
	if err := validateMusician(musicianObject); err != nil {
		return model.CreateMusicianResponse{}, err
	}

	id, err := m.repo.CreateMusician(ctx, musicianObject)
	if err != nil {
		if errors.Is(err, repository.ErrConflict) {
			return model.CreateMusicianResponse{}, ErrSlugTaken
		}
		return model.CreateMusicianResponse{}, err
	}
	return model.CreateMusicianResponse{ID: id}, nil
}

func validateMusician(musician *model.MusicianObject) error {
	if musician == nil || musician.ArtistName == "" || musician.Slug == "" || musician.MonthlyFee < 0 {
		return ErrInvalidMusician
	}
	for _, song := range musician.Songs {
		if song.SongName == "" {
			return ErrInvalidMusician
		}
	}
	for _, concert := range musician.Concerts {
		if concert.City == "" {
			return ErrInvalidMusician
		}
	}
	return nil
}
func (m *MusicianService) PatchMusician(ctx context.Context, musicianID int, req model.PatchMusicianRequest) (model.PatchMusicianResponse, error) {
	musician, err := m.repo.PatchMusician(ctx, musicianID, req)
	if err != nil {
		if errors.Is(err, repository.ErrImageUnavailable) {
			return model.PatchMusicianResponse{}, ErrImageUnavailable
		}
		if errors.Is(err, repository.ErrNotFound) {
			return model.PatchMusicianResponse{}, ErrMusicianNotFound
		}
		return model.PatchMusicianResponse{}, err
	}
	return musician, nil
}
func (m *MusicianService) PatchAdminMusician(ctx context.Context, musicianID int, req model.PatchAdminMusicianRequest) (model.PatchAdminMusicianResponse, error) {
	if req.ArtistName == "" || req.Slug == "" || req.MonthlyFee < 0 {
		return model.PatchAdminMusicianResponse{}, ErrInvalidMusician
	}

	musician, err := m.repo.PatchAdminMusician(ctx, musicianID, req)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.PatchAdminMusicianResponse{}, ErrMusicianNotFound
		}
		if errors.Is(err, repository.ErrConflict) {
			return model.PatchAdminMusicianResponse{}, ErrSlugTaken
		}
		return model.PatchAdminMusicianResponse{}, err
	}
	return musician, nil
}
func (m *MusicianService) GetBalance(ctx context.Context, musicianID int) (model.MusicianBalanceResponse, error) {
	balance, monthlyFee, err := m.repo.GetBalance(ctx, musicianID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.MusicianBalanceResponse{}, ErrMusicianNotFound
		}
		return model.MusicianBalanceResponse{}, err
	}
	return model.MusicianBalanceResponse{
		Balance:    balance,
		MonthlyFee: monthlyFee,
	}, nil
}
func (m *MusicianService) IncreaseBalance(ctx context.Context, musicianID int, add float64) (model.MusicianBalanceResponse, error) {
	if add == 0 {
		return model.MusicianBalanceResponse{}, ErrInvalidAmount
	}
	balance, monthlyFee, err := m.repo.IncreaseBalance(ctx, musicianID, add)
	return balanceResponse(balance, monthlyFee, err)
}

func (m *MusicianService) DecreaseBalance(ctx context.Context, musicianID int, reduce float64) (model.MusicianBalanceResponse, error) {
	if reduce < 0 {
		return model.MusicianBalanceResponse{}, ErrInvalidAmount
	}
	if reduce == 0 {
		return m.GetBalance(ctx, musicianID)
	}
	balance, monthlyFee, err := m.repo.DecreaseBalance(ctx, musicianID, reduce)
	return balanceResponse(balance, monthlyFee, err)
}

func balanceResponse(balance, monthlyFee float64, err error) (model.MusicianBalanceResponse, error) {
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.MusicianBalanceResponse{}, ErrMusicianNotFound
		}
		return model.MusicianBalanceResponse{}, err
	}
	return model.MusicianBalanceResponse{
		Balance:    balance,
		MonthlyFee: monthlyFee,
	}, nil
}
func (m *MusicianService) GetDebtors(ctx context.Context) ([]model.AdminMusicianResponse, error) {
	musicians, err := m.repo.GetDebtors(ctx)
	if err != nil {
		return nil, err
	}
	return musicians, nil
}

func (m *MusicianService) ListMonthlyChargePeriods(ctx context.Context) (map[int]map[string]struct{}, error) {
	return m.repo.ListMonthlyChargePeriods(ctx)
}

func (m *MusicianService) ApplyMonthlyCharge(ctx context.Context, musicianID int, period string) error {
	return m.repo.ApplyMonthlyCharge(ctx, musicianID, period)
}
