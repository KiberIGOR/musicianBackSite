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

func (r *VideosRepo) GetVideos(ctx context.Context, musicianID int) ([]model.VideoResponse, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+videoColumns+`
		 FROM videos
		 WHERE musician_id = $1 AND is_published IS TRUE
		 ORDER BY created_at DESC, id DESC`,
		musicianID,
	)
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
	created, err := scanVideo(r.pool.QueryRow(ctx,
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
	return created, nil
}

func (r *VideosRepo) PatchVideo(ctx context.Context, musicianID int, videoID int, video model.VideoRequest) (model.VideoResponse, error) {
	updated, err := scanVideo(r.pool.QueryRow(ctx,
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
	return updated, nil
}

func (r *VideosRepo) DeleteVideo(ctx context.Context, musicianID int, videoID int) error {
	tag, err := r.pool.Exec(ctx,
		`DELETE FROM videos WHERE id = $1 AND musician_id = $2`,
		videoID, musicianID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
