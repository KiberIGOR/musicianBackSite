package service

import (
	"context"
	"time"

	"github.com/KiberIGOR/musicianBackSite/internal/model"
)

var moscow = time.FixedZone("MSK", 3*60*60)

type SystemRepository interface {
	GetStatstics(ctx context.Context, today, week, month time.Time) (model.StatisticsResponse, error)
}

type SystemService struct {
	repo SystemRepository
}

func NewSystemService(repo SystemRepository) *SystemService {
	return &SystemService{repo: repo}
}

func (s *SystemService) GetStatstics(ctx context.Context) (model.StatisticsResponse, error) {
	today, week, month := statisticsBounds(time.Now())
	return s.repo.GetStatstics(ctx, today, week, month)
}

func statisticsBounds(now time.Time) (today, week, month time.Time) {
	now = now.In(moscow)
	today = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, moscow)
	weekday := int(now.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	week = today.AddDate(0, 0, 1-weekday)
	month = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, moscow)
	return today, week, month
}
