package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

const (
	imageStatusPending  = "Pending"
	imageStatusUsed     = "Used"
	imageStatusDeleting = "Deleting"
	imageStatusDeleted  = "Deleted"
)

var ErrImageUnavailable = errors.New("image unavailable")

type imageURLChange struct {
	oldURL string
	newURL string
}

type imageFileState struct {
	id     int
	status string
}

// syncImageFileStatus помечает новые URL как Used, а старые, которых больше нет среди новых, как Pending.
// Привязка и удаление блокируют одну и ту же строку: Used допустим только из Pending или Used.
// Deleting и Deleted привязать нельзя, иначе в БД останется ссылка на удаляемый объект.
func syncImageFileStatus(ctx context.Context, tx pgx.Tx, musicianID int, changes ...imageURLChange) error {
	keep := make(map[string]struct{})
	for _, change := range changes {
		if change.newURL != "" {
			keep[change.newURL] = struct{}{}
		}
	}

	released := make([]string, 0)
	seen := make(map[string]struct{})
	for _, change := range changes {
		if change.oldURL == "" {
			continue
		}
		if _, ok := keep[change.oldURL]; ok {
			continue
		}
		if _, ok := seen[change.oldURL]; ok {
			continue
		}
		seen[change.oldURL] = struct{}{}
		released = append(released, change.oldURL)
	}

	for _, url := range released {
		if err := releaseImageFile(ctx, tx, musicianID, url); err != nil {
			return err
		}
	}
	for url := range keep {
		if err := claimImageFile(ctx, tx, musicianID, url); err != nil {
			return err
		}
	}
	return nil
}

func claimImageFile(ctx context.Context, tx pgx.Tx, musicianID int, url string) error {
	states, err := lockImageFiles(ctx, tx, musicianID, url)
	if err != nil || len(states) == 0 {
		return err
	}
	statuses := make([]string, len(states))
	for i, state := range states {
		statuses[i] = state.status
	}
	if !imageStatusesClaimable(statuses) {
		return ErrImageUnavailable
	}
	tag, err := tx.Exec(ctx,
		`UPDATE image_files
		 SET status = $3
		 WHERE musician_id = $1
		   AND image_url = $2
		   AND status IN ($4, $5)`,
		musicianID,
		url,
		imageStatusUsed,
		imageStatusPending,
		imageStatusUsed,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != int64(len(states)) {
		return ErrImageUnavailable
	}
	return nil
}

func releaseImageFile(ctx context.Context, tx pgx.Tx, musicianID int, url string) error {
	states, err := lockImageFiles(ctx, tx, musicianID, url)
	if err != nil || len(states) == 0 {
		return err
	}
	referenced, err := imageURLReferenced(ctx, tx, musicianID, url)
	if err != nil {
		return err
	}
	for _, state := range states {
		next, ok := imageReleaseTarget(state.status, referenced)
		if !ok {
			continue
		}
		tag, err := tx.Exec(ctx,
			`UPDATE image_files
			 SET status = $2
			 WHERE id = $1 AND status = $3`,
			state.id,
			next,
			state.status,
		)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrImageUnavailable
		}
	}
	return nil
}

func lockImageFiles(ctx context.Context, tx pgx.Tx, musicianID int, url string) ([]imageFileState, error) {
	rows, err := tx.Query(ctx,
		`SELECT id, status
		 FROM image_files
		 WHERE musician_id = $1 AND image_url = $2
		 ORDER BY id
		 FOR UPDATE`,
		musicianID,
		url,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	states := make([]imageFileState, 0)
	for rows.Next() {
		var state imageFileState
		if err := rows.Scan(&state.id, &state.status); err != nil {
			return nil, err
		}
		states = append(states, state)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return states, nil
}

func imageURLReferenced(ctx context.Context, tx pgx.Tx, musicianID int, url string) (bool, error) {
	var referenced bool
	err := tx.QueryRow(ctx,
		`SELECT
		    EXISTS (
		        SELECT 1 FROM musicians
		        WHERE id = $1 AND (avatar_url = $2 OR banner_url = $2)
		    )
		    OR EXISTS (
		        SELECT 1 FROM songs
		        WHERE musician_id = $1 AND avatar_url = $2
		    )
		    OR EXISTS (
		        SELECT 1 FROM videos
		        WHERE musician_id = $1 AND avatar_url = $2
		    )`,
		musicianID,
		url,
	).Scan(&referenced)
	return referenced, err
}

// imageStatusesClaimable разрешает привязку только из Pending и Used.
// Пустой список сюда не попадает: URL без строки image_files — внешняя ссылка.
func imageStatusesClaimable(statuses []string) bool {
	if len(statuses) == 0 {
		return false
	}
	for _, status := range statuses {
		if status != imageStatusPending && status != imageStatusUsed {
			return false
		}
	}
	return true
}

// imageReleaseTarget возвращает следующий статус отпущенного файла.
// Пока URL ещё где-то записан, Pending поднимается обратно в Used.
// Deleting и Deleted не меняются: удаление уже начато.
func imageReleaseTarget(status string, referenced bool) (string, bool) {
	switch {
	case referenced && status == imageStatusPending:
		return imageStatusUsed, true
	case !referenced && status == imageStatusUsed:
		return imageStatusPending, true
	default:
		return "", false
	}
}
