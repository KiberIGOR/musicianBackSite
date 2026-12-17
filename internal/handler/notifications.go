package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/KiberIGOR/musicianBackSite/internal/service"
	"github.com/go-chi/chi/v5"
)

type NotificationsService interface {
	DeleteNotification(ctx context.Context, notificationID int) error
	GetNotifications(ctx context.Context) ([]model.NotificationResponse, error)
	CreateNotification(ctx context.Context, notification model.NotificationRequest) (model.NotificationResponse, error)
	PatchNotification(ctx context.Context, notificationID int, notification model.NotificationRequest) (model.NotificationResponse, error)
}

type NotificationsHandler struct {
	notifications NotificationsService
}

func NewNotificationsHandler(notifications NotificationsService) *NotificationsHandler {
	return &NotificationsHandler{
		notifications: notifications,
	}
}

func (h *NotificationsHandler) DeleteNotification(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()

	notificationID, err := notificationIDFromRequest(req)
	if err != nil {
		respondBadRequest(res, err)
		return
	}

	err = h.notifications.DeleteNotification(ctx, notificationID)
	if err != nil {
		if errors.Is(err, service.ErrNotificationNotFound) {
			http.Error(res, http.StatusText(http.StatusNotFound), http.StatusNotFound)
			return
		}
		respondInternalError(res, err)
		return
	}
	res.WriteHeader(http.StatusOK)
}

func (h *NotificationsHandler) GetNotifications(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()

	notifications, err := h.notifications.GetNotifications(ctx)
	if err != nil {
		respondInternalError(res, err)
		return
	}
	response := model.APIResponse[[]model.NotificationResponse]{
		Data: notifications,
	}
	respondJSON(res, http.StatusOK, response)
}

func (h *NotificationsHandler) PostNotification(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()

	body, err := io.ReadAll(req.Body)
	if err != nil {
		respondBadRequest(res, err)
		return
	}
	var bodyReq model.NotificationRequest
	if err = json.Unmarshal(body, &bodyReq); err != nil {
		respondBadRequest(res, err)
		return
	}
	notification, err := h.notifications.CreateNotification(ctx, bodyReq)
	if err != nil {
		if errors.Is(err, service.ErrInvalidNotification) {
			respondBadRequest(res, err)
			return
		}
		respondInternalError(res, err)
		return
	}
	response := model.APIResponse[model.NotificationResponse]{
		Data: notification,
	}
	respondJSON(res, http.StatusCreated, response)
}
func (h *NotificationsHandler) PatchNotification(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()

	body, err := io.ReadAll(req.Body)
	if err != nil {
		respondBadRequest(res, err)
		return
	}
	var bodyReq model.NotificationRequest
	if err = json.Unmarshal(body, &bodyReq); err != nil {
		respondBadRequest(res, err)
		return
	}
	notificationID, err := notificationIDFromRequest(req)
	if err != nil {
		respondBadRequest(res, err)
		return
	}
	notification, err := h.notifications.PatchNotification(ctx, notificationID, bodyReq)
	if err != nil {
		if errors.Is(err, service.ErrInvalidNotification) {
			respondBadRequest(res, err)
			return
		}
		if errors.Is(err, service.ErrNotificationNotFound) {
			http.Error(res, http.StatusText(http.StatusNotFound), http.StatusNotFound)
			return
		}
		respondInternalError(res, err)
		return
	}
	response := model.APIResponse[model.NotificationResponse]{
		Data: notification,
	}
	respondJSON(res, http.StatusOK, response)
}

func notificationIDFromRequest(req *http.Request) (int, error) {
	notificationID, err := strconv.Atoi(chi.URLParam(req, "id"))
	if err != nil || notificationID <= 0 {
		return 0, errors.New("invalid notification id")
	}
	return notificationID, nil
}
