package service

import (
	"context"

	"github.com/KiberIGOR/musicianBackSite/internal/model"
)

type SystemRepository interface{}

type SystemService struct {
	repo SystemRepository
}

func NewSystemService(repo SystemRepository) *SystemService {
	return &SystemService{repo: repo}
}

func (s *SystemService) GetStatstics(ctx context.Context) (model.StatisticsResponse, error) {
	return model.StatisticsResponse{}, ErrNotImplemented
}
