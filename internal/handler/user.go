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

type UsersService interface {
	DeleteUser(ctx context.Context, userID int) error
	GetUsers(ctx context.Context) ([]model.UserResponse, error)
	PatchUser(ctx context.Context, userID int, bodyReq model.UserResponse) (model.UserResponse, error)
}

type UsersHandler struct {
	users UsersService
}

func NewUsersHandler(users UsersService) *UsersHandler {
	return &UsersHandler{
		users: users,
	}
}

func (h *UsersHandler) DeleteUser(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()

	userID, err := userIDFromRequest(req)
	if err != nil {
		respondBadRequest(res, err)
		return
	}

	err = h.users.DeleteUser(ctx, userID)
	if err != nil {
		if errors.Is(err, service.ErrUserNotFound) {
			http.Error(res, http.StatusText(http.StatusNotFound), http.StatusNotFound)
			return
		}
		respondInternalError(res, err)
		return
	}
	res.WriteHeader(http.StatusOK)
}

func (h *UsersHandler) GetUsers(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()

	users, err := h.users.GetUsers(ctx)
	if err != nil {
		respondInternalError(res, err)
		return
	}
	response := model.APIResponse[[]model.UserResponse]{
		Data: users,
	}
	respondJSON(res, http.StatusOK, response)
}

func (h *UsersHandler) PatchUser(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()

	userID, err := userIDFromRequest(req)
	if err != nil {
		respondBadRequest(res, err)
		return
	}
	body, err := io.ReadAll(req.Body)
	if err != nil {
		respondBadRequest(res, err)
		return
	}
	var bodyReq model.UserResponse
	if err = json.Unmarshal(body, &bodyReq); err != nil {
		respondBadRequest(res, err)
		return
	}
	user, err := h.users.PatchUser(ctx, userID, bodyReq)
	if err != nil {
		writeUserError(res, err)
		return
	}
	response := model.APIResponse[model.UserResponse]{
		Data: user,
	}
	respondJSON(res, http.StatusOK, response)
}

func userIDFromRequest(req *http.Request) (int, error) {
	userID, err := strconv.Atoi(chi.URLParam(req, "id"))
	if err != nil || userID <= 0 {
		return 0, errors.New("invalid user id")
	}
	return userID, nil
}

func writeUserError(res http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidUser):
		respondBadRequest(res, err)
	case errors.Is(err, service.ErrLoginTaken):
		http.Error(res, http.StatusText(http.StatusConflict), http.StatusConflict)
	case errors.Is(err, service.ErrUserNotFound), errors.Is(err, service.ErrMusicianNotFound):
		http.Error(res, http.StatusText(http.StatusNotFound), http.StatusNotFound)
	default:
		respondInternalError(res, err)
	}
}
