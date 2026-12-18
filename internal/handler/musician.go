package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/KiberIGOR/musicianBackSite/internal/auth"
	"github.com/KiberIGOR/musicianBackSite/internal/logger"
	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/KiberIGOR/musicianBackSite/internal/service"
	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
)

type MusicianService interface {
	DeleteMusician(ctx context.Context, musicianID int) error
	GetMusician(ctx context.Context, musicianID int) (model.MusicianResponse, error)
	GetMusicians(ctx context.Context) ([]model.AdminMusicianResponse, error)
	CreateMusician(ctx context.Context, musicianObject *model.MusicianObject) (model.CreateMusicianResponse, error)
	PatchMusician(ctx context.Context, musicianID int, req model.PatchMusicianRequest) (model.PatchMusicianResponse, error)
	PatchAdminMusician(ctx context.Context, musicianID int, req model.PatchAdminMusicianRequest) (model.PatchAdminMusicianResponse, error)
	GetBalance(ctx context.Context, musicianID int) (model.MusicianBalanceResponse, error)
	IncreaseBalance(ctx context.Context, musicianID int, add float64) (model.MusicianBalanceResponse, error)
	GetDebtors(ctx context.Context) ([]model.AdminMusicianResponse, error)
	GetMusicianIDBySlug(ctx context.Context, slug string) (int, error)
}

type MusicianHandler struct {
	musician MusicianService
}

func NewMusicianHandler(musician MusicianService) *MusicianHandler {
	return &MusicianHandler{
		musician: musician,
	}
}
func respondJSON[T any](w http.ResponseWriter, status int, response model.APIResponse[T]) {
	resp, err := json.Marshal(response)
	if err != nil {
		respondInternalError(w, err)
		return
	}
	w.Header().Set("content-type", "application/json")
	w.Header().Set("content-length", strconv.Itoa(len(resp)))
	w.WriteHeader(status)
	if _, err = w.Write(resp); err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
}

func (h *MusicianHandler) DeleteMusician(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()

	slug := chi.URLParam(req, "slug")
	if slug == "" {
		respondBadRequest(res, errors.New("empty musician slug"))
		return
	}

	musicianID, err := h.musician.GetMusicianIDBySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, service.ErrMusicianNotFound) {
			http.Error(res, http.StatusText(http.StatusNotFound), http.StatusNotFound)
			return
		}
		respondInternalError(res, err)
		return
	}

	if err = h.musician.DeleteMusician(ctx, musicianID); err != nil {
		if errors.Is(err, service.ErrMusicianNotFound) {
			http.Error(res, http.StatusText(http.StatusNotFound), http.StatusNotFound)
			return
		}
		respondInternalError(res, err)
		return
	}

	res.WriteHeader(http.StatusOK)
}

func (h *MusicianHandler) GetMusician(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()

	slug := chi.URLParam(req, "slug")
	if slug == "" {
		respondBadRequest(res, errors.New("empty musician slug"))
		return
	}

	musicianID, err := h.musician.GetMusicianIDBySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, service.ErrMusicianNotFound) {
			http.Error(res, http.StatusText(http.StatusNotFound), http.StatusNotFound)
			return
		}
		respondInternalError(res, err)
		return
	}

	musician, err := h.musician.GetMusician(ctx, musicianID)
	if err != nil {
		if errors.Is(err, service.ErrMusicianNotFound) {
			http.Error(res, http.StatusText(http.StatusNotFound), http.StatusNotFound)
			return
		}
		respondInternalError(res, err)
		return
	}

	response := model.APIResponse[model.MusicianResponse]{
		Data: musician,
	}
	respondJSON(res, http.StatusOK, response)
}

func (h *MusicianHandler) GetMusicians(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()

	musicians, err := h.musician.GetMusicians(ctx)
	if err != nil {
		respondInternalError(res, err)
		return
	}
	response := model.APIResponse[[]model.AdminMusicianResponse]{
		Data: musicians,
	}

	respondJSON(res, http.StatusOK, response)
}

func (h *MusicianHandler) PostMusician(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()
	body, err := io.ReadAll(req.Body)
	if err != nil {
		respondBadRequest(res, err)
		return
	}
	var bodyReq model.CreateMusicianRequest
	err = json.Unmarshal(body, &bodyReq)
	if err != nil {
		respondBadRequest(res, err)
		return
	}
	musicianObj := model.NewMusician(
		model.WithArtist(bodyReq.ArtistName),
		model.WithSlug(bodyReq.Slug),
		model.WithTelegram(bodyReq.Telegram),
		model.WithContact(bodyReq.OtherContact),
		model.WithFee(bodyReq.MonthlyFee),
	)
	musician, err := h.musician.CreateMusician(ctx, musicianObj)
	if err != nil {
		if errors.Is(err, service.ErrInvalidMusician) {
			respondBadRequest(res, err)
			return
		}
		if errors.Is(err, service.ErrSlugTaken) {
			http.Error(res, http.StatusText(http.StatusConflict), http.StatusConflict)
			return
		}
		respondInternalError(res, err)
		return
	}
	response := model.APIResponse[model.CreateMusicianResponse]{
		Data: musician,
	}

	respondJSON(res, http.StatusCreated, response)

	logger.Log.Info("new musician created", zap.Int("musician_id", musician.ID))
}

func (h *MusicianHandler) PatchMusician(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()
	JWTResp, ok := req.Context().Value(auth.KeyJWTResponse).(model.JWTResponse)
	if !ok {
		respondInternalError(res, errors.New("PatchMusician error: no JWTResponse"))
		return
	}
	body, err := io.ReadAll(req.Body)
	if err != nil {
		respondBadRequest(res, err)
		return
	}
	var bodyReq model.PatchMusicianRequest
	err = json.Unmarshal(body, &bodyReq)
	if err != nil {
		respondBadRequest(res, err)
		return
	}
	musician, err := h.musician.PatchMusician(ctx, JWTResp.MusicianID, bodyReq)
	if err != nil {
		if errors.Is(err, service.ErrImageUnavailable) {
			http.Error(res, "image is not available", http.StatusConflict)
			return
		}
		if errors.Is(err, service.ErrMusicianNotFound) {
			http.Error(res, http.StatusText(http.StatusNotFound), http.StatusNotFound)
			return
		}
		respondInternalError(res, err)
		return
	}
	response := model.APIResponse[model.PatchMusicianResponse]{
		Data: musician,
	}

	respondJSON(res, http.StatusOK, response)
}
func (h *MusicianHandler) PatchAdminMusician(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()
	slug := chi.URLParam(req, "slug")
	if slug == "" {
		respondBadRequest(res, errors.New("empty musician slug"))
		return
	}
	musicianID, err := h.musician.GetMusicianIDBySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, service.ErrMusicianNotFound) {
			http.Error(res, http.StatusText(http.StatusNotFound), http.StatusNotFound)
			return
		}
		respondInternalError(res, err)
		return
	}
	body, err := io.ReadAll(req.Body)
	if err != nil {
		respondBadRequest(res, err)
		return
	}
	var bodyReq model.PatchAdminMusicianRequest
	err = json.Unmarshal(body, &bodyReq)
	if err != nil {
		respondBadRequest(res, err)
		return
	}
	musician, err := h.musician.PatchAdminMusician(ctx, musicianID, bodyReq)
	if err != nil {
		if errors.Is(err, service.ErrMusicianNotFound) {
			http.Error(res, http.StatusText(http.StatusNotFound), http.StatusNotFound)
			return
		}
		if errors.Is(err, service.ErrInvalidMusician) {
			respondBadRequest(res, err)
			return
		}
		if errors.Is(err, service.ErrSlugTaken) {
			http.Error(res, http.StatusText(http.StatusConflict), http.StatusConflict)
			return
		}
		respondInternalError(res, err)
		return
	}
	response := model.APIResponse[model.PatchAdminMusicianResponse]{
		Data: musician,
	}

	respondJSON(res, http.StatusOK, response)
}
func (h *MusicianHandler) GetMusicianBalance(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()
	JWTResp, ok := req.Context().Value(auth.KeyJWTResponse).(model.JWTResponse)
	if !ok {
		respondInternalError(res, errors.New("GetMusicianBalance error: no JWTResponse"))
		return
	}
	balance, err := h.musician.GetBalance(ctx, JWTResp.MusicianID)
	if err != nil {
		if errors.Is(err, service.ErrMusicianNotFound) {
			http.Error(res, http.StatusText(http.StatusNotFound), http.StatusNotFound)
			return
		}
		respondInternalError(res, err)
		return
	}
	response := model.APIResponse[model.MusicianBalanceResponse]{
		Data: balance,
	}

	respondJSON(res, http.StatusOK, response)
}
func (h *MusicianHandler) PostIncreaseBalance(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()
	slug := chi.URLParam(req, "slug")
	if slug == "" {
		respondBadRequest(res, errors.New("empty musician slug"))
		return
	}
	musicianID, err := h.musician.GetMusicianIDBySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, service.ErrMusicianNotFound) {
			http.Error(res, http.StatusText(http.StatusNotFound), http.StatusNotFound)
			return
		}
		respondInternalError(res, err)
		return
	}
	body, err := io.ReadAll(req.Body)
	if err != nil {
		respondBadRequest(res, err)
		return
	}
	var bodyReq model.IncreaseMusicianBalanceRequest
	err = json.Unmarshal(body, &bodyReq)
	if err != nil {
		respondBadRequest(res, err)
		return
	}
	if bodyReq.Add == 0 {
		respondBadRequest(res, errors.New("amount must not be zero"))
		return
	}
	balance, err := h.musician.IncreaseBalance(ctx, musicianID, bodyReq.Add)
	if err != nil {
		if errors.Is(err, service.ErrMusicianNotFound) {
			http.Error(res, http.StatusText(http.StatusNotFound), http.StatusNotFound)
			return
		}
		if errors.Is(err, service.ErrInvalidAmount) {
			respondBadRequest(res, err)
			return
		}
		respondInternalError(res, err)
		return
	}
	response := model.APIResponse[model.MusicianBalanceResponse]{
		Data: balance,
	}

	respondJSON(res, http.StatusOK, response)
}

func (h *MusicianHandler) GetDebtors(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()

	musicians, err := h.musician.GetDebtors(ctx)
	if err != nil {
		respondInternalError(res, err)
		return
	}
	response := model.APIResponse[[]model.AdminMusicianResponse]{
		Data: musicians,
	}

	respondJSON(res, http.StatusOK, response)
}
