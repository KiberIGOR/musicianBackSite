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
	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/KiberIGOR/musicianBackSite/internal/service"
	"github.com/go-chi/chi/v5"
)

type ConcertsService interface {
	DeleteConcert(ctx context.Context, musicianID int, concertID int) error
	GetConcerts(ctx context.Context, musicianID int, publishedOnly bool) ([]model.ConcertResponse, error)
	CreateConcert(ctx context.Context, musicianID int, concert model.ConcertRequest) (model.ConcertResponse, error)
	PatchConcert(ctx context.Context, musicianID int, concertID int, concert model.ConcertRequest) (model.ConcertResponse, error)
}

type ConcertsHandler struct {
	concerts ConcertsService
	musician MusicianService
}

func NewConcertsHandler(concerts ConcertsService, musician MusicianService) *ConcertsHandler {
	return &ConcertsHandler{
		concerts: concerts,
		musician: musician,
	}
}

func (h *ConcertsHandler) DeleteConcert(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()

	JWTResp, ok := req.Context().Value(auth.KeyJWTResponse).(model.JWTResponse)
	if !ok {
		respondInternalError(res, errors.New("DeleteConcert error: no JWTResponse"))
		return
	}
	concertID, err := concertIDFromRequest(req)
	if err != nil {
		respondBadRequest(res, err)
		return
	}

	err = h.concerts.DeleteConcert(ctx, JWTResp.MusicianID, concertID)
	if err != nil {
		if errors.Is(err, service.ErrConcertNotFound) {
			http.Error(res, http.StatusText(http.StatusNotFound), http.StatusNotFound)
			return
		}
		respondInternalError(res, err)
		return
	}
	res.WriteHeader(http.StatusOK)
}

func (h *ConcertsHandler) GetConcerts(res http.ResponseWriter, req *http.Request) {
	h.getConcerts(res, req, true)
}

func (h *ConcertsHandler) GetAllConcerts(res http.ResponseWriter, req *http.Request) {
	h.getConcerts(res, req, false)
}

func (h *ConcertsHandler) getConcerts(res http.ResponseWriter, req *http.Request, publishedOnly bool) {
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
	concerts, err := h.concerts.GetConcerts(ctx, musicianID, publishedOnly)
	if err != nil {
		if errors.Is(err, service.ErrMusicianNotFound) {
			http.Error(res, http.StatusText(http.StatusNotFound), http.StatusNotFound)
			return
		}
		respondInternalError(res, err)
		return
	}
	response := model.APIResponse[[]model.ConcertResponse]{
		Data: concerts,
	}
	respondJSON(res, http.StatusOK, response)
}

func (h *ConcertsHandler) PostConcert(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()

	JWTResp, ok := req.Context().Value(auth.KeyJWTResponse).(model.JWTResponse)
	if !ok {
		respondInternalError(res, errors.New("PostConcert error: no JWTResponse"))
		return
	}
	bodyReq, err := decodeConcertRequest(req)
	if err != nil {
		respondBadRequest(res, err)
		return
	}
	concert, err := h.concerts.CreateConcert(ctx, JWTResp.MusicianID, bodyReq)
	if err != nil {
		writeConcertError(res, err)
		return
	}
	response := model.APIResponse[model.ConcertResponse]{
		Data: concert,
	}
	respondJSON(res, http.StatusCreated, response)
}

func (h *ConcertsHandler) PatchConcert(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()

	JWTResp, ok := req.Context().Value(auth.KeyJWTResponse).(model.JWTResponse)
	if !ok {
		respondInternalError(res, errors.New("PatchConcert error: no JWTResponse"))
		return
	}
	concertID, err := concertIDFromRequest(req)
	if err != nil {
		respondBadRequest(res, err)
		return
	}
	bodyReq, err := decodeConcertRequest(req)
	if err != nil {
		respondBadRequest(res, err)
		return
	}
	concert, err := h.concerts.PatchConcert(ctx, JWTResp.MusicianID, concertID, bodyReq)
	if err != nil {
		writeConcertError(res, err)
		return
	}
	response := model.APIResponse[model.ConcertResponse]{
		Data: concert,
	}
	respondJSON(res, http.StatusOK, response)
}

func concertIDFromRequest(req *http.Request) (int, error) {
	concertID, err := strconv.Atoi(chi.URLParam(req, "id"))
	if err != nil || concertID <= 0 {
		return 0, errors.New("invalid concert id")
	}
	return concertID, nil
}

func decodeConcertRequest(req *http.Request) (model.ConcertRequest, error) {
	body, err := io.ReadAll(req.Body)
	if err != nil {
		return model.ConcertRequest{}, err
	}
	var bodyReq model.ConcertRequest
	if err = json.Unmarshal(body, &bodyReq); err != nil {
		return model.ConcertRequest{}, err
	}
	return bodyReq, nil
}

func writeConcertError(res http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidConcert):
		respondBadRequest(res, err)
	case errors.Is(err, service.ErrConcertNotFound), errors.Is(err, service.ErrMusicianNotFound):
		http.Error(res, http.StatusText(http.StatusNotFound), http.StatusNotFound)
	default:
		respondInternalError(res, err)
	}
}
