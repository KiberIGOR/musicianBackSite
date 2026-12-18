package repository

import (
	"context"
	"errors"

	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type VideosRepo struct {
	pool *pgxpool.Pool
}

func NewVideosRepo(pool *pgxpool.Pool) *VideosRepo {
	return &VideosRepo{pool: pool}
}

const videoColumns = `id, COALESCE(video_url, ''), COALESCE(video_name, ''),
	COALESCE(avatar_url, ''), COALESCE(is_published, FALSE)`

func scanVideo(row pgx.Row) (model.VideoResponse, error) {
	var video model.VideoResponse
	err := row.Scan(
		&video.ID,
		&video.VideoURL,
		&video.VideoName,
		&video.AvatarUrl,
		&video.IsPublished,
	)
	return video, err
}

func (r *VideosRepo) GetVideos(ctx context.Context, musicianID int, publishedOnly bool) ([]model.VideoResponse, error) {
	query := `SELECT ` + videoColumns + `
		 FROM videos
		 WHERE musician_id = $1`
	if publishedOnly {
		query += ` AND is_published IS TRUE`
	}
	query += ` ORDER BY created_at DESC, id DESC`
	rows, err := r.pool.Query(ctx, query, musicianID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	videos := make([]model.VideoResponse, 0)
	for rows.Next() {
		video, err := scanVideo(rows)
		if err != nil {
			return nil, err
		}
		videos = append(videos, video)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return videos, nil
}

func (r *VideosRepo) CreateVideo(ctx context.Context, musicianID int, video model.VideoRequest) (model.VideoResponse, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return model.VideoResponse{}, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	created, err := scanVideo(tx.QueryRow(ctx,
		`INSERT INTO videos (video_url, video_name, avatar_url, is_published, musician_id)
		 VALUES (NULLIF($1, ''), NULLIF($2, ''), NULLIF($3, ''), $4, $5)
		 RETURNING `+videoColumns,
		video.VideoURL,
		video.VideoName,
		video.AvatarUrl,
		video.IsPublished,
		musicianID,
	))
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation {
			return model.VideoResponse{}, ErrNotFound
		}
		return model.VideoResponse{}, err
	}
	if err = syncImageFileStatus(ctx, tx, musicianID, imageURLChange{newURL: video.AvatarUrl}); err != nil {
		return model.VideoResponse{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return model.VideoResponse{}, err
	}
	return created, nil
}

func (r *VideosRepo) PatchVideo(ctx context.Context, musicianID int, videoID int, video model.VideoRequest) (model.VideoResponse, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return model.VideoResponse{}, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var oldAvatar string
	err = tx.QueryRow(ctx,
		`SELECT COALESCE(avatar_url, '')
		 FROM videos
		 WHERE id = $1 AND musician_id = $2
		 FOR UPDATE`,
		videoID,
		musicianID,
	).Scan(&oldAvatar)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.VideoResponse{}, ErrNotFound
		}
		return model.VideoResponse{}, err
	}

	updated, err := scanVideo(tx.QueryRow(ctx,
		`UPDATE videos
		 SET video_url = NULLIF($3, ''),
		     video_name = NULLIF($4, ''),
		     avatar_url = NULLIF($5, ''),
		     is_published = $6
		 WHERE id = $1 AND musician_id = $2
		 RETURNING `+videoColumns,
		videoID,
		musicianID,
		video.VideoURL,
		video.VideoName,
		video.AvatarUrl,
		video.IsPublished,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.VideoResponse{}, ErrNotFound
		}
		return model.VideoResponse{}, err
	}
	if err = syncImageFileStatus(ctx, tx, musicianID, imageURLChange{oldURL: oldAvatar, newURL: video.AvatarUrl}); err != nil {
		return model.VideoResponse{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return model.VideoResponse{}, err
	}
	return updated, nil
}

func (r *VideosRepo) DeleteVideo(ctx context.Context, musicianID int, videoID int) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var avatar string
	err = tx.QueryRow(ctx,
		`SELECT COALESCE(avatar_url, '')
		 FROM videos
		 WHERE id = $1 AND musician_id = $2
		 FOR UPDATE`,
		videoID,
		musicianID,
	).Scan(&avatar)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	tag, err := tx.Exec(ctx,
		`DELETE FROM videos WHERE id = $1 AND musician_id = $2`,
		videoID, musicianID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err = syncImageFileStatus(ctx, tx, musicianID, imageURLChange{oldURL: avatar}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
