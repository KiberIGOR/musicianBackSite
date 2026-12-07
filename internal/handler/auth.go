package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/KiberIGOR/musicianBackSite/internal/logger"
	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/KiberIGOR/musicianBackSite/internal/service"
	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
)

var errInvalidAuthRequest = errors.New("invalid auth request")

func respondInternalError(res http.ResponseWriter, err error) {
	logger.Log.Error("internal server error", zap.Error(err))
	http.Error(res, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}

func respondBadRequest(res http.ResponseWriter, err error) {
	logger.Log.Error("bad request", zap.Error(err))
	http.Error(res, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
}

type AuthService interface {
	BuildJWTString(ctx context.Context, userID int, role string, musicianID int) (string, error)
	Auth(ctx context.Context, login string, password string) (model.AuthResponse, error)
	Register(ctx context.Context, login string, password string, role string, musicianID int) (int, error)
	ChangePassword(ctx context.Context, userID int, password string) error
}

type AuthHandler struct {
	auth AuthService
}

func NewAuth(auth AuthService) *AuthHandler {
	return &AuthHandler{auth: auth}
}

func parseAuthRequest(req *http.Request) (model.AuthRequest, error) {
	defer req.Body.Close()

	var creds model.AuthRequest
	decoder := json.NewDecoder(req.Body)
	if err := decoder.Decode(&creds); err != nil {
		return model.AuthRequest{}, err
	}

	creds.Login = strings.TrimSpace(creds.Login)
	if creds.Login == "" || creds.Password == "" {
		return model.AuthRequest{}, errInvalidAuthRequest
	}
	return creds, nil
}

func (h *AuthHandler) setAuthorization(res http.ResponseWriter, req *http.Request, userID int, role string, musicianID int) error {
	token, err := h.auth.BuildJWTString(req.Context(), userID, role, musicianID)
	if err != nil {
		return err
	}
	res.Header().Set("Authorization", "Bearer "+token)
	return nil
}

func (h *AuthHandler) PostRegisterUser(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()
	var creds model.RegisterUserRequest
	decoder := json.NewDecoder(req.Body)
	if err := decoder.Decode(&creds); err != nil {
		respondBadRequest(res, err)
		return
	}
	creds.Login = strings.TrimSpace(creds.Login)
	if creds.Login == "" || creds.Password == "" {
		respondBadRequest(res, errInvalidAuthRequest)
		return
	}
	if creds.Role != "ADMIN" && creds.Role != "MUSICIAN" {
		respondBadRequest(res, errors.New("role must be in ADMIN/MUSICIAN"))
		return
	}
	if creds.Role == "MUSICIAN" && creds.MusicianID <= 0 {
		respondBadRequest(res, errors.New("musician_id is required for MUSICIAN"))
		return
	}

	id, err := h.auth.Register(ctx, creds.Login, creds.Password, creds.Role, creds.MusicianID)
	if err != nil {
		if errors.Is(err, service.ErrLoginTaken) {
			http.Error(res, http.StatusText(http.StatusConflict), http.StatusConflict)
			return
		}
		if errors.Is(err, service.ErrMusicianNotFound) {
			http.Error(res, http.StatusText(http.StatusNotFound), http.StatusNotFound)
			return
		}
		respondInternalError(res, err)
		return
	}

	logger.Log.Info("new user created", zap.Int("user_id", id))
	res.WriteHeader(http.StatusOK)
}

func (h *AuthHandler) PostAuth(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()
	creds, err := parseAuthRequest(req)
	if err != nil {
		respondBadRequest(res, err)
		return
	}

	user, err := h.auth.Auth(ctx, creds.Login, creds.Password)
	if err != nil {
		if errors.Is(err, service.ErrInvalidCredentials) {
			http.Error(res, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
			return
		}
		respondInternalError(res, err)
		return
	}

	if err := h.setAuthorization(res, req, user.ID, user.Role, user.MusicianID); err != nil {
		logger.Log.Error("failed to build JWT", zap.Int("user_id", user.ID), zap.Error(err))
		respondInternalError(res, err)
		return
	}

	res.WriteHeader(http.StatusOK)
}

func (h *AuthHandler) PatchChangePassword(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()
	idStr := chi.URLParam(req, "id")

	id, err := strconv.Atoi(idStr)
	if err != nil || id <= 0 {
		respondBadRequest(res, errors.New("invalid user id"))
		return
	}
	var creds model.ChangePasswordRequest
	decoder := json.NewDecoder(req.Body)
	if err := decoder.Decode(&creds); err != nil {
		respondBadRequest(res, err)
		return
	}

	err = h.auth.ChangePassword(ctx, id, creds.Password)
	if err != nil {
		if errors.Is(err, service.ErrInvalidPassword) {
			respondBadRequest(res, err)
			return
		}
		if errors.Is(err, service.ErrUserNotFound) {
			http.Error(res, http.StatusText(http.StatusNotFound), http.StatusNotFound)
			return
		}
		respondInternalError(res, err)
		return
	}
	res.WriteHeader(http.StatusOK)
}
