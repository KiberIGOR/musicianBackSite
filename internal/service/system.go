package service

import (
	"context"

	"github.com/KiberIGOR/musicianBackSite/internal/model"
)

type SystemService struct {
	repo SongsRepository
}

func NewSystemService() *SystemService {
	return &SystemService{}
}

func (s *SystemService) GetStatstics(ctx context.Context) (model.StatisticsResponse, error) {
	return model.StatisticsResponse{}, ErrNotImplemented
}
