package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
)

const (
	imageStatusPending = "Pending"
	imageStatusUsed    = "Used"
)

type imageURLChange struct {
	oldURL string
	newURL string
}

// syncImageFileStatus помечает новые URL как Used, а старые, которых больше нет среди новых, как Pending.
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

	if err := setImageFileStatus(ctx, tx, musicianID, imageStatusPending, released); err != nil {
		return err
	}
	used := make([]string, 0, len(keep))
	for url := range keep {
		used = append(used, url)
	}
	return setImageFileStatus(ctx, tx, musicianID, imageStatusUsed, used)
}

func setImageFileStatus(ctx context.Context, tx pgx.Tx, musicianID int, status string, urls []string) error {
	for _, url := range urls {
		if _, err := tx.Exec(ctx,
			`UPDATE image_files
			 SET status = $1
			 WHERE musician_id = $2
			   AND image_url = $3
			   AND status <> 'Deleted'`,
			status,
			musicianID,
			url,
		); err != nil {
			return err
		}
	}
	return nil
}
