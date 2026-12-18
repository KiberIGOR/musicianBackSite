package repository

import (
	"context"
	"time"

	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/jackc/pgx/v5/pgxpool"
)

type SystemRepo struct {
	pool *pgxpool.Pool
}

func NewSystemRepo(pool *pgxpool.Pool) *SystemRepo {
	return &SystemRepo{pool: pool}
}

func (r *SystemRepo) GetStatstics(ctx context.Context, today, week, month time.Time) (model.StatisticsResponse, error) {
	var stats model.StatisticsResponse
	err := r.pool.QueryRow(ctx, entityStatisticsSQL, today, week, month).Scan(
		&stats.Users.Total, &stats.Users.Today, &stats.Users.ThisWeek, &stats.Users.ThisMonth,
		&stats.Musicians.Total, &stats.Musicians.Today, &stats.Musicians.ThisWeek, &stats.Musicians.ThisMonth,
		&stats.Songs.Total, &stats.Songs.Today, &stats.Songs.ThisWeek, &stats.Songs.ThisMonth,
		&stats.Videos.Total, &stats.Videos.Today, &stats.Videos.ThisWeek, &stats.Videos.ThisMonth,
		&stats.Concerts.Total, &stats.Concerts.Today, &stats.Concerts.ThisWeek, &stats.Concerts.ThisMonth,
	)
	if err != nil {
		return model.StatisticsResponse{}, err
	}

	err = r.pool.QueryRow(ctx, fileStatisticsSQL, today, week, month).Scan(
		&stats.Files.Audio.Uploaded.Total, &stats.Files.Audio.Uploaded.Today, &stats.Files.Audio.Uploaded.ThisWeek, &stats.Files.Audio.Uploaded.ThisMonth,
		&stats.Files.Audio.Deleted.Total, &stats.Files.Audio.Deleted.Today, &stats.Files.Audio.Deleted.ThisWeek, &stats.Files.Audio.Deleted.ThisMonth,
		&stats.Files.Images.Uploaded.Total, &stats.Files.Images.Uploaded.Today, &stats.Files.Images.Uploaded.ThisWeek, &stats.Files.Images.Uploaded.ThisMonth,
		&stats.Files.Images.Deleted.Total, &stats.Files.Images.Deleted.Today, &stats.Files.Images.Deleted.ThisWeek, &stats.Files.Images.Deleted.ThisMonth,
	)
	if err != nil {
		return model.StatisticsResponse{}, err
	}

	err = r.pool.QueryRow(ctx, moneyStatisticsSQL, today, week, month, balanceDeposit, balanceWithdrawal).Scan(
		&stats.MoneyAdded.Total, &stats.MoneyAdded.Today, &stats.MoneyAdded.ThisWeek, &stats.MoneyAdded.ThisMonth,
		&stats.MoneyReduced.Total, &stats.MoneyReduced.Today, &stats.MoneyReduced.ThisWeek, &stats.MoneyReduced.ThisMonth,
	)
	if err != nil {
		return model.StatisticsResponse{}, err
	}
	return stats, nil
}

const entityStatisticsSQL = `
SELECT
	u.total, u.today, u.week, u.month,
	m.total, m.today, m.week, m.month,
	s.total, s.today, s.week, s.month,
	v.total, v.today, v.week, v.month,
	c.total, c.today, c.week, c.month
FROM
	(SELECT
		COUNT(*) FILTER (WHERE deleted_at IS NULL) AS total,
		COUNT(*) FILTER (WHERE deleted_at IS NULL AND created_at >= $1) AS today,
		COUNT(*) FILTER (WHERE deleted_at IS NULL AND created_at >= $2) AS week,
		COUNT(*) FILTER (WHERE deleted_at IS NULL AND created_at >= $3) AS month
	 FROM users) u
CROSS JOIN
	(SELECT
		COUNT(*) FILTER (WHERE deleted_at IS NULL) AS total,
		COUNT(*) FILTER (WHERE deleted_at IS NULL AND created_at >= $1) AS today,
		COUNT(*) FILTER (WHERE deleted_at IS NULL AND created_at >= $2) AS week,
		COUNT(*) FILTER (WHERE deleted_at IS NULL AND created_at >= $3) AS month
	 FROM musicians) m
CROSS JOIN
	(SELECT
		COUNT(*) AS total,
		COUNT(*) FILTER (WHERE created_at >= $1) AS today,
		COUNT(*) FILTER (WHERE created_at >= $2) AS week,
		COUNT(*) FILTER (WHERE created_at >= $3) AS month
	 FROM songs) s
CROSS JOIN
	(SELECT
		COUNT(*) AS total,
		COUNT(*) FILTER (WHERE created_at >= $1) AS today,
		COUNT(*) FILTER (WHERE created_at >= $2) AS week,
		COUNT(*) FILTER (WHERE created_at >= $3) AS month
	 FROM videos) v
CROSS JOIN
	(SELECT
		COUNT(*) AS total,
		COUNT(*) FILTER (WHERE created_at >= $1) AS today,
		COUNT(*) FILTER (WHERE created_at >= $2) AS week,
		COUNT(*) FILTER (WHERE created_at >= $3) AS month
	 FROM concerts) c`

const fileStatisticsSQL = `
SELECT
	a.uploaded_total, a.uploaded_today, a.uploaded_week, a.uploaded_month,
	a.deleted_total, a.deleted_today, a.deleted_week, a.deleted_month,
	i.uploaded_total, i.uploaded_today, i.uploaded_week, i.uploaded_month,
	i.deleted_total, i.deleted_today, i.deleted_week, i.deleted_month
FROM
	(SELECT
		COUNT(*) AS uploaded_total,
		COUNT(*) FILTER (WHERE created_at >= $1) AS uploaded_today,
		COUNT(*) FILTER (WHERE created_at >= $2) AS uploaded_week,
		COUNT(*) FILTER (WHERE created_at >= $3) AS uploaded_month,
		COUNT(*) FILTER (WHERE deleted_at IS NOT NULL) AS deleted_total,
		COUNT(*) FILTER (WHERE deleted_at >= $1) AS deleted_today,
		COUNT(*) FILTER (WHERE deleted_at >= $2) AS deleted_week,
		COUNT(*) FILTER (WHERE deleted_at >= $3) AS deleted_month
	 FROM audio_files) a
CROSS JOIN
	(SELECT
		COUNT(*) AS uploaded_total,
		COUNT(*) FILTER (WHERE created_at >= $1) AS uploaded_today,
		COUNT(*) FILTER (WHERE created_at >= $2) AS uploaded_week,
		COUNT(*) FILTER (WHERE created_at >= $3) AS uploaded_month,
		COUNT(*) FILTER (WHERE deleted_at IS NOT NULL) AS deleted_total,
		COUNT(*) FILTER (WHERE deleted_at >= $1) AS deleted_today,
		COUNT(*) FILTER (WHERE deleted_at >= $2) AS deleted_week,
		COUNT(*) FILTER (WHERE deleted_at >= $3) AS deleted_month
	 FROM image_files) i`

const moneyStatisticsSQL = `
SELECT
	COALESCE(ROUND(SUM(amount) FILTER (WHERE type = $4)), 0)::bigint,
	COALESCE(ROUND(SUM(amount) FILTER (WHERE type = $4 AND created_at >= $1)), 0)::bigint,
	COALESCE(ROUND(SUM(amount) FILTER (WHERE type = $4 AND created_at >= $2)), 0)::bigint,
	COALESCE(ROUND(SUM(amount) FILTER (WHERE type = $4 AND created_at >= $3)), 0)::bigint,
	COALESCE(ROUND(SUM(amount) FILTER (WHERE type = $5)), 0)::bigint,
	COALESCE(ROUND(SUM(amount) FILTER (WHERE type = $5 AND created_at >= $1)), 0)::bigint,
	COALESCE(ROUND(SUM(amount) FILTER (WHERE type = $5 AND created_at >= $2)), 0)::bigint,
	COALESCE(ROUND(SUM(amount) FILTER (WHERE type = $5 AND created_at >= $3)), 0)::bigint
FROM transactions`
