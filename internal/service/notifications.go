package service

import (
	"context"
	"errors"

	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/KiberIGOR/musicianBackSite/internal/repository"
)

var (
	ErrNotificationNotFound = errors.New("notification not found")
	ErrInvalidNotification  = errors.New("invalid notification")
)

type NotificationsRepository interface {
	GetNotifications(ctx context.Context) ([]model.NotificationResponse, error)
	CreateNotification(ctx context.Context, notification model.NotificationRequest) (model.NotificationResponse, error)
	PatchNotification(ctx context.Context, notificationID int, notification model.NotificationRequest) (model.NotificationResponse, error)
	DeleteNotification(ctx context.Context, notificationID int) error
}

type NotificationsService struct {
	repo NotificationsRepository
}

func NewNotificationsService(repo NotificationsRepository) *NotificationsService {
	return &NotificationsService{
		repo: repo,
	}
}

func (n *NotificationsService) GetNotifications(ctx context.Context) ([]model.NotificationResponse, error) {
	notifications, err := n.repo.GetNotifications(ctx)
	if err != nil {
		return nil, err
	}
	return notifications, nil
}

func (n *NotificationsService) CreateNotification(ctx context.Context, notification model.NotificationRequest) (model.NotificationResponse, error) {
	if err := validateNotification(notification); err != nil {
		return model.NotificationResponse{}, err
	}
	created, err := n.repo.CreateNotification(ctx, notification)
	if err != nil {
		return model.NotificationResponse{}, err
	}
	return created, nil
}

func (n *NotificationsService) PatchNotification(ctx context.Context, notificationID int, notification model.NotificationRequest) (model.NotificationResponse, error) {
	if notificationID <= 0 {
		return model.NotificationResponse{}, ErrNotificationNotFound
	}
	if err := validateNotification(notification); err != nil {
		return model.NotificationResponse{}, err
	}
	updated, err := n.repo.PatchNotification(ctx, notificationID, notification)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.NotificationResponse{}, ErrNotificationNotFound
		}
		return model.NotificationResponse{}, err
	}
	return updated, nil
}

func (n *NotificationsService) DeleteNotification(ctx context.Context, notificationID int) error {
	if notificationID <= 0 {
		return ErrNotificationNotFound
	}
	err := n.repo.DeleteNotification(ctx, notificationID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrNotificationNotFound
		}
		return err
	}
	return nil
}

func validateNotification(notification model.NotificationRequest) error {
	if notification.Title == "" || notification.NewMessage == "" || notification.NewDate.IsZero() {
		return ErrInvalidNotification
	}
	return nil
}
