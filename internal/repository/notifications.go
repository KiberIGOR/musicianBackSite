package repository

import (
	"context"
	"errors"

	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type NotificationsRepo struct {
	pool *pgxpool.Pool
}

func NewNotificationsRepo(pool *pgxpool.Pool) *NotificationsRepo {
	return &NotificationsRepo{pool: pool}
}

const notificationColumns = `id, title, new_message, new_date`

func scanNotification(row pgx.Row) (model.NotificationResponse, error) {
	var notification model.NotificationResponse
	err := row.Scan(
		&notification.ID,
		&notification.Title,
		&notification.NewMessage,
		&notification.NewDate,
	)
	return notification, err
}

func (r *NotificationsRepo) GetNotifications(ctx context.Context) ([]model.NotificationResponse, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+notificationColumns+`
		 FROM notifications
		 ORDER BY new_date DESC, id DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	notifications := make([]model.NotificationResponse, 0)
	for rows.Next() {
		notification, err := scanNotification(rows)
		if err != nil {
			return nil, err
		}
		notifications = append(notifications, notification)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return notifications, nil
}

func (r *NotificationsRepo) CreateNotification(ctx context.Context, notification model.NotificationRequest) (model.NotificationResponse, error) {
	created, err := scanNotification(r.pool.QueryRow(ctx,
		`INSERT INTO notifications (title, new_message, new_date)
		 VALUES ($1, $2, $3)
		 RETURNING `+notificationColumns,
		notification.Title,
		notification.NewMessage,
		notification.NewDate,
	))
	if err != nil {
		return model.NotificationResponse{}, err
	}
	return created, nil
}

func (r *NotificationsRepo) PatchNotification(ctx context.Context, notificationID int, notification model.NotificationRequest) (model.NotificationResponse, error) {
	updated, err := scanNotification(r.pool.QueryRow(ctx,
		`UPDATE notifications
		 SET title = $2,
		     new_message = $3,
		     new_date = $4
		 WHERE id = $1
		 RETURNING `+notificationColumns,
		notificationID,
		notification.Title,
		notification.NewMessage,
		notification.NewDate,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.NotificationResponse{}, ErrNotFound
		}
		return model.NotificationResponse{}, err
	}
	return updated, nil
}

func (r *NotificationsRepo) DeleteNotification(ctx context.Context, notificationID int) error {
	tag, err := r.pool.Exec(ctx,
		`DELETE FROM notifications WHERE id = $1`,
		notificationID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
