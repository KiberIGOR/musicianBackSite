package repository

import (
	"context"
	"errors"
	"strings"

	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const foreignKeyViolation = "23503"

var ErrAudioURLMismatch = errors.New("song url does not contain audio key")

type SongsRepo struct {
	pool *pgxpool.Pool
}

func NewSongsRepo(pool *pgxpool.Pool) *SongsRepo {
	return &SongsRepo{pool: pool}
}

const songColumns = `id, song_name, COALESCE(feat, ''), released_at,
	COALESCE(clip_url, ''), COALESCE(avatar_url, ''), COALESCE(song_url, ''),
	COALESCE(song_text, ''), COALESCE(bandlink_url, ''), is_published`

const songPublicColumns = `id, song_name, COALESCE(feat, ''), released_at,
	COALESCE(clip_url, ''), COALESCE(avatar_url, ''), COALESCE(song_url, ''),
	COALESCE(bandlink_url, ''), is_published`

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

func scanPublicSong(row pgx.Row) (model.SongPublicResponse, error) {
	var song model.SongPublicResponse
	err := row.Scan(
		&song.ID,
		&song.SongName,
		&song.Feat,
		&song.ReleasedAt,
		&song.ClipURL,
		&song.AvatarURL,
		&song.SongURL,
		&song.BandlinkURL,
		&song.IsPublished,
	)
	return song, err
}

func (r *SongsRepo) GetSongs(ctx context.Context, musicianID int) ([]model.SongResponse, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+songColumns+`
		 FROM songs
		 WHERE musician_id = $1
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

func (r *SongsRepo) GetPublicSongs(ctx context.Context, musicianID int) ([]model.SongPublicResponse, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+songPublicColumns+`
		 FROM songs
		 WHERE musician_id = $1 AND is_published IS TRUE
		 ORDER BY released_at DESC, id DESC`,
		musicianID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	songs := make([]model.SongPublicResponse, 0)
	for rows.Next() {
		song, err := scanPublicSong(rows)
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

func (r *SongsRepo) GetSong(ctx context.Context, musicianID, songID int) (model.SongResponse, error) {
	song, err := scanSong(r.pool.QueryRow(ctx,
		`SELECT `+songColumns+`
		 FROM songs
		 WHERE id = $1 AND musician_id = $2 AND is_published IS TRUE`,
		songID,
		musicianID,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.SongResponse{}, ErrNotFound
		}
		return model.SongResponse{}, err
	}
	return song, nil
}

func (r *SongsRepo) CreateSong(ctx context.Context, musicianID int, song model.SongRequest) (model.SongResponse, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return model.SongResponse{}, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if song.AudioID > 0 {
		var status string
		var key *string
		err = tx.QueryRow(ctx,
			`SELECT status, s3_key
			 FROM audio_files
			 WHERE id = $1 AND musician_id = $2 AND song_id IS NULL
			 FOR UPDATE`,
			song.AudioID,
			musicianID,
		).Scan(&status, &key)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return model.SongResponse{}, ErrAudioNotFound
			}
			return model.SongResponse{}, err
		}
		if status != "Ready" || key == nil || *key == "" {
			return model.SongResponse{}, ErrAudioNotReady
		}
		if !strings.Contains(song.SongUrl, *key) {
			return model.SongResponse{}, ErrAudioURLMismatch
		}
	}

	created, err := scanSong(tx.QueryRow(ctx,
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
	if song.AudioID > 0 {
		tag, err := tx.Exec(ctx,
			`UPDATE audio_files
			 SET song_id = $1
			 WHERE id = $2 AND musician_id = $3 AND song_id IS NULL AND status = 'Ready'`,
			created.ID,
			song.AudioID,
			musicianID,
		)
		if err != nil {
			return model.SongResponse{}, err
		}
		if tag.RowsAffected() == 0 {
			return model.SongResponse{}, ErrAudioNotFound
		}
	}
	if err = syncImageFileStatus(ctx, tx, musicianID, imageURLChange{newURL: song.AvatarUrl}); err != nil {
		return model.SongResponse{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return model.SongResponse{}, err
	}
	return created, nil
}

func (r *SongsRepo) PatchSong(ctx context.Context, musicianID int, songID int, song model.SongRequest) (model.SongResponse, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return model.SongResponse{}, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var oldAvatar string
	err = tx.QueryRow(ctx,
		`SELECT COALESCE(avatar_url, '')
		 FROM songs
		 WHERE id = $1 AND musician_id = $2
		 FOR UPDATE`,
		songID,
		musicianID,
	).Scan(&oldAvatar)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.SongResponse{}, ErrNotFound
		}
		return model.SongResponse{}, err
	}

	if song.AudioID > 0 {
		var status string
		var key *string
		err = tx.QueryRow(ctx,
			`SELECT status, s3_key
			 FROM audio_files
			 WHERE id = $1 AND musician_id = $2
			   AND (song_id IS NULL OR song_id = $3)
			 FOR UPDATE`,
			song.AudioID,
			musicianID,
			songID,
		).Scan(&status, &key)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return model.SongResponse{}, ErrAudioNotFound
			}
			return model.SongResponse{}, err
		}
		if status != "Ready" || key == nil || *key == "" {
			return model.SongResponse{}, ErrAudioNotReady
		}
		if !strings.Contains(song.SongUrl, *key) {
			return model.SongResponse{}, ErrAudioURLMismatch
		}
	}
	updated, err := scanSong(tx.QueryRow(ctx,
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
	if song.AudioID > 0 {
		if _, err = tx.Exec(ctx,
			`UPDATE audio_files
			 SET song_id = NULL
			 WHERE song_id = $1 AND musician_id = $2 AND id <> $3`,
			updated.ID,
			musicianID,
			song.AudioID,
		); err != nil {
			return model.SongResponse{}, err
		}
		tag, err := tx.Exec(ctx,
			`UPDATE audio_files
			 SET song_id = $1
			 WHERE id = $2 AND musician_id = $3 AND status = 'Ready'
			   AND (song_id IS NULL OR song_id = $1)`,
			updated.ID,
			song.AudioID,
			musicianID,
		)
		if err != nil {
			return model.SongResponse{}, err
		}
		if tag.RowsAffected() == 0 {
			return model.SongResponse{}, ErrAudioNotFound
		}
	}
	if err = syncImageFileStatus(ctx, tx, musicianID, imageURLChange{oldURL: oldAvatar, newURL: song.AvatarUrl}); err != nil {
		return model.SongResponse{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return model.SongResponse{}, err
	}
	return updated, nil
}

func (r *SongsRepo) DeleteSong(ctx context.Context, musicianID int, songID int) error {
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
		 FROM songs
		 WHERE id = $1 AND musician_id = $2
		 FOR UPDATE`,
		songID,
		musicianID,
	).Scan(&avatar)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	tag, err := tx.Exec(ctx,
		`DELETE FROM songs WHERE id = $1 AND musician_id = $2`,
		songID, musicianID,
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
