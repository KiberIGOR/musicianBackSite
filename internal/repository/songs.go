package repository

import (
	"context"
	"errors"

	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const foreignKeyViolation = "23503"

type SongsRepo struct {
	pool *pgxpool.Pool
}

func NewSongsRepo(pool *pgxpool.Pool) *SongsRepo {
	return &SongsRepo{pool: pool}
}

const songColumns = `id, song_name, COALESCE(feat, ''), released_at,
	COALESCE(clip_url, ''), COALESCE(avatar_url, ''), COALESCE(song_url, ''),
	COALESCE(song_text, ''), COALESCE(bandlink_url, ''), is_published`

func scanSong(row pgx.Row) (model.SongResponse, error) {
	var song model.SongResponse
	err := row.Scan(
		&song.ID,
		&song.SongName,
		&song.Feat,
		&song.ReleasedAt,
		&song.ClipURL,
		&song.AvatarURL,
		&song.SongURL,
		&song.SongText,
		&song.BandlinkURL,
		&song.IsPublished,
	)
	return song, err
}

func (r *SongsRepo) GetSongs(ctx context.Context, musicianID int) ([]model.SongResponse, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+songColumns+`
		 FROM songs
		 WHERE musician_id = $1 AND is_published IS TRUE
		 ORDER BY released_at DESC, id DESC`,
		musicianID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	songs := make([]model.SongResponse, 0)
	for rows.Next() {
		song, err := scanSong(rows)
		if err != nil {
			return nil, err
		}
		songs = append(songs, song)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return songs, nil
}

func (r *SongsRepo) CreateSong(ctx context.Context, musicianID int, song model.SongRequest) (model.SongResponse, error) {
	created, err := scanSong(r.pool.QueryRow(ctx,
		`INSERT INTO songs (
			feat, song_name, released_at, avatar_url, song_url, clip_url,
			song_text, bandlink_url, is_published, musician_id
		) VALUES (
			NULLIF($1, ''), $2, $3, NULLIF($4, ''), NULLIF($5, ''), NULLIF($6, ''),
			NULLIF($7, ''), NULLIF($8, ''), $9, $10
		) RETURNING `+songColumns,
		song.Feat,
		song.SongName,
		song.ReleasedAt,
		song.AvatarUrl,
		song.SongUrl,
		song.ClipURL,
		song.SongText,
		song.BandlinkURL,
		song.IsPublished,
		musicianID,
	))
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation {
			return model.SongResponse{}, ErrNotFound
		}
		return model.SongResponse{}, err
	}
	return created, nil
}

func (r *SongsRepo) PatchSong(ctx context.Context, musicianID int, songID int, song model.SongRequest) (model.SongResponse, error) {
	updated, err := scanSong(r.pool.QueryRow(ctx,
		`UPDATE songs
		 SET feat = NULLIF($3, ''),
		     song_name = $4,
		     released_at = $5,
		     avatar_url = NULLIF($6, ''),
		     song_url = NULLIF($7, ''),
		     clip_url = NULLIF($8, ''),
		     song_text = NULLIF($9, ''),
		     bandlink_url = NULLIF($10, ''),
		     is_published = $11
		 WHERE id = $1 AND musician_id = $2
		 RETURNING `+songColumns,
		songID,
		musicianID,
		song.Feat,
		song.SongName,
		song.ReleasedAt,
		song.AvatarUrl,
		song.SongUrl,
		song.ClipURL,
		song.SongText,
		song.BandlinkURL,
		song.IsPublished,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.SongResponse{}, ErrNotFound
		}
		return model.SongResponse{}, err
	}
	return updated, nil
}

func (r *SongsRepo) DeleteSong(ctx context.Context, musicianID int, songID int) error {
	tag, err := r.pool.Exec(ctx,
		`DELETE FROM songs WHERE id = $1 AND musician_id = $2`,
		songID, musicianID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
