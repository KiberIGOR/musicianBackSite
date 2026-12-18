package repository

import (
	"context"
	"errors"
	"time"

	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	MaxActiveAudio         = 2
	audioAdvisoryLockClass = 42
	claimableAudioWhere    = `status = 'Pending'
		   OR (status = 'Processing' AND locked_at < NOW() - INTERVAL '10 minutes')`
)

var (
	ErrActiveAudioLimit = errors.New("active audio limit")
	ErrAudioNotPending  = errors.New("audio is not pending")
	ErrAudioLockLost    = errors.New("audio lock lost")
	ErrAudioNotReady    = errors.New("audio is not ready")
	ErrAudioNotFound    = errors.New("audio not found")
)

type FilesRepo struct {
	pool *pgxpool.Pool
}

func NewFilesRepo(pool *pgxpool.Pool) *FilesRepo {
	return &FilesRepo{pool: pool}
}

func (r *FilesRepo) CountActiveAudio(ctx context.Context, musicianID int) (int, error) {
	var count int
	err := r.pool.QueryRow(ctx,
		`SELECT COUNT(*)
		 FROM audio_files
		 WHERE musician_id = $1
		   AND status IN ('Pending', 'Processing')`,
		musicianID,
	).Scan(&count)
	if err != nil {
		return 0, err
	}
	return count, nil
}

func (r *FilesRepo) CreatePendingAudio(ctx context.Context, musicianID int, originalS3Key string, songLimiting int) (model.UploadAudioResponce, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return model.UploadAudioResponce{}, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1, $2)`, int32(audioAdvisoryLockClass), int32(musicianID)); err != nil {
		return model.UploadAudioResponce{}, err
	}

	var count int
	err = tx.QueryRow(ctx,
		`SELECT COUNT(*)
		 FROM audio_files
		 WHERE musician_id = $1
		   AND status IN ('Pending', 'Processing')`,
		musicianID,
	).Scan(&count)
	if err != nil {
		return model.UploadAudioResponce{}, err
	}
	if count >= MaxActiveAudio {
		return model.UploadAudioResponce{}, ErrActiveAudioLimit
	}

	var audio model.UploadAudioResponce
	err = tx.QueryRow(ctx,
		`INSERT INTO audio_files (status, musician_id, original_s3_key, song_limiting)
		 VALUES ('Pending', $1, $2, $3)
		 RETURNING id, status`,
		musicianID,
		originalS3Key,
		songLimiting,
	).Scan(&audio.ID, &audio.Status)
	if err != nil {
		return model.UploadAudioResponce{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return model.UploadAudioResponce{}, err
	}
	return audio, nil
}

func (r *FilesRepo) FindAudioByOriginalKey(ctx context.Context, musicianID int, originalS3Key string) (model.UploadAudioResponce, error) {
	var audio model.UploadAudioResponce
	err := r.pool.QueryRow(ctx,
		`SELECT id, status
		 FROM audio_files
		 WHERE musician_id = $1 AND original_s3_key = $2
		 ORDER BY id DESC
		 LIMIT 1`,
		musicianID,
		originalS3Key,
	).Scan(&audio.ID, &audio.Status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.UploadAudioResponce{}, ErrNotFound
		}
		return model.UploadAudioResponce{}, err
	}
	return audio, nil
}

func (r *FilesRepo) GetPendingAudios(ctx context.Context) ([]model.PandingAudioResponce, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, status, locked_at, COALESCE(original_s3_key, ''), song_limiting, COALESCE(musician_id, 0)
		 FROM audio_files
		 WHERE `+claimableAudioWhere+`
		 ORDER BY created_at, id`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	audios := make([]model.PandingAudioResponce, 0)
	for rows.Next() {
		var audio model.PandingAudioResponce
		var lockedAt *time.Time
		if err := rows.Scan(
			&audio.ID,
			&audio.Status,
			&lockedAt,
			&audio.OriginalS3Key,
			&audio.SongLimiting,
			&audio.MusicianID,
		); err != nil {
			return nil, err
		}
		if lockedAt != nil {
			audio.LockedAt = *lockedAt
		}
		audios = append(audios, audio)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return audios, nil
}

func (r *FilesRepo) ChangeAudioProcessing(ctx context.Context, audioID int) (time.Time, error) {
	var lockedAt time.Time
	err := r.pool.QueryRow(ctx,
		`UPDATE audio_files
		 SET status = 'Processing', locked_at = NOW()
		 WHERE id = $1
		   AND (`+claimableAudioWhere+`)
		 RETURNING locked_at`,
		audioID,
	).Scan(&lockedAt)
	if err == nil {
		return lockedAt, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, err
	}
	found, err := r.audioExists(ctx, audioID)
	if err != nil {
		return time.Time{}, err
	}
	if !found {
		return time.Time{}, ErrNotFound
	}
	return time.Time{}, ErrAudioNotPending
}

func (r *FilesRepo) ChangeAudioReady(ctx context.Context, audioID int, url string, lockedAt time.Time) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE audio_files
		 SET status = 'Ready', s3_key = $2
		 WHERE id = $1 AND status = 'Processing' AND locked_at = $3`,
		audioID,
		url,
		lockedAt,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 1 {
		return nil
	}
	return r.audioClaimLost(ctx, audioID)
}

func (r *FilesRepo) GetAudioFileState(ctx context.Context, audioID int) (status, s3Key string, err error) {
	err = r.pool.QueryRow(ctx,
		`SELECT status, COALESCE(s3_key, '')
		 FROM audio_files
		 WHERE id = $1`,
		audioID,
	).Scan(&status, &s3Key)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", ErrNotFound
		}
		return "", "", err
	}
	return status, s3Key, nil
}

func (r *FilesRepo) ChangeAudioFailed(ctx context.Context, audioID int, audioErr string, lockedAt time.Time) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE audio_files
		 SET status = 'Failed', error = $2
		 WHERE id = $1 AND status = 'Processing' AND locked_at = $3`,
		audioID,
		audioErr,
		lockedAt,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 1 {
		return nil
	}
	return r.audioClaimLost(ctx, audioID)
}

func (r *FilesRepo) ChangeAudioDeleting(ctx context.Context, audioID int) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE audio_files
		 SET status = 'Deleting'
		 WHERE id = $1 AND song_id IS NULL AND status IN ('Ready', 'Deleting')`,
		audioID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *FilesRepo) ChangeAudioDelete(ctx context.Context, audioID int) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE audio_files
		 SET status = 'Deleted', deleted_at = NOW()
		 WHERE id = $1 AND song_id IS NULL AND status = 'Deleting'`,
		audioID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *FilesRepo) RestoreAudioReady(ctx context.Context, audioID int) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE audio_files
		 SET status = 'Ready', deleted_at = NULL
		 WHERE id = $1 AND song_id IS NULL AND status = 'Deleting'`,
		audioID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *FilesRepo) GetAudioStatus(ctx context.Context, musicianID, audioID int) (model.StatusAudioResponce, error) {
	var status model.StatusAudioResponce
	err := r.pool.QueryRow(ctx,
		`SELECT id, status, COALESCE(s3_key, ''), COALESCE(error, '')
		 FROM audio_files
		 WHERE id = $1 AND musician_id = $2`,
		audioID,
		musicianID,
	).Scan(&status.ID, &status.Status, &status.URL, &status.Error)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.StatusAudioResponce{}, ErrNotFound
		}
		return model.StatusAudioResponce{}, err
	}
	return status, nil
}

func (r *FilesRepo) GetAudiosToDelete(ctx context.Context) ([]model.AudioDeleteResponce, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, COALESCE(s3_key, ''), COALESCE(original_s3_key, '')
		 FROM audio_files
		 WHERE song_id IS NULL
		   AND (
		     (status = 'Ready' AND locked_at < NOW() - INTERVAL '2 hours')
		     OR status = 'Deleting'
		   )
		 ORDER BY locked_at, id`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	audios := make([]model.AudioDeleteResponce, 0)
	for rows.Next() {
		var audio model.AudioDeleteResponce
		if err := rows.Scan(&audio.ID, &audio.S3Key, &audio.OriginalS3Key); err != nil {
			return nil, err
		}
		audios = append(audios, audio)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return audios, nil
}

func (r *FilesRepo) GetOriginalsToDelete(ctx context.Context) ([]model.AudioDeleteResponce, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, original_s3_key
		 FROM audio_files
		 WHERE original_s3_key IS NOT NULL
		   AND status IN ('Ready', 'Failed', 'Deleting', 'Deleted')
		 ORDER BY id`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	audios := make([]model.AudioDeleteResponce, 0)
	for rows.Next() {
		var audio model.AudioDeleteResponce
		if err := rows.Scan(&audio.ID, &audio.OriginalS3Key); err != nil {
			return nil, err
		}
		audios = append(audios, audio)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return audios, nil
}

func (r *FilesRepo) ClearOriginalAudio(ctx context.Context, audioID int, originalS3Key string) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE audio_files
		 SET original_s3_key = NULL
		 WHERE id = $1 AND original_s3_key = $2`,
		audioID,
		originalS3Key,
	)
	return err
}

func (r *FilesRepo) audioClaimLost(ctx context.Context, audioID int) error {
	found, err := r.audioExists(ctx, audioID)
	if err != nil {
		return err
	}
	if !found {
		return ErrNotFound
	}
	return ErrAudioLockLost
}

func (r *FilesRepo) audioExists(ctx context.Context, audioID int) (bool, error) {
	var found bool
	err := r.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM audio_files WHERE id = $1)`,
		audioID,
	).Scan(&found)
	return found, err
}

func (r *FilesRepo) CreatePendingImage(ctx context.Context, musicianID int, s3Key, imageURL string) (model.UploadImageResponce, error) {
	var image model.UploadImageResponce
	err := r.pool.QueryRow(ctx,
		`INSERT INTO image_files (status, musician_id, s3_key, image_url)
		 VALUES ('Pending', $1, $2, $3)
		 RETURNING image_url`,
		musicianID,
		s3Key,
		imageURL,
	).Scan(&image.URL)
	if err != nil {
		return model.UploadImageResponce{}, err
	}
	return image, nil
}

func (r *FilesRepo) FindImageByS3Key(ctx context.Context, musicianID int, s3Key string) (model.UploadImageResponce, error) {
	var image model.UploadImageResponce
	err := r.pool.QueryRow(ctx,
		`SELECT COALESCE(image_url, '')
		 FROM image_files
		 WHERE musician_id = $1 AND s3_key = $2
		 ORDER BY id DESC
		 LIMIT 1`,
		musicianID,
		s3Key,
	).Scan(&image.URL)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.UploadImageResponce{}, ErrNotFound
		}
		return model.UploadImageResponce{}, err
	}
	return image, nil
}

func (r *FilesRepo) GetImagesToDelete(ctx context.Context) ([]model.ImageDeleteResponce, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, COALESCE(s3_key, '')
		 FROM image_files
		 WHERE (status = 'Pending' AND created_at < NOW() - INTERVAL '2 hours')
		    OR status = 'Deleting'
		 ORDER BY created_at, id`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	images := make([]model.ImageDeleteResponce, 0)
	for rows.Next() {
		var image model.ImageDeleteResponce
		if err := rows.Scan(&image.ID, &image.S3Key); err != nil {
			return nil, err
		}
		images = append(images, image)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return images, nil
}

func (r *FilesRepo) ChangeImageDeleting(ctx context.Context, imageID int) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE image_files
		 SET status = 'Deleting'
		 WHERE id = $1 AND status IN ('Pending', 'Deleting')`,
		imageID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *FilesRepo) ChangeImageDelete(ctx context.Context, imageID int) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE image_files
		 SET status = 'Deleted', deleted_at = NOW()
		 WHERE id = $1 AND status = 'Deleting'`,
		imageID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *FilesRepo) RestoreImagePending(ctx context.Context, imageID int) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE image_files
		 SET status = 'Pending', deleted_at = NULL
		 WHERE id = $1 AND status = 'Deleting'`,
		imageID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
