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

type SongsService interface {
	DeleteSong(ctx context.Context, musicianID int, songID int) error
	GetSongs(ctx context.Context, musicianID int) ([]model.SongResponse, error)
	GetPublicSongs(ctx context.Context, musicianID int) ([]model.SongPublicResponse, error)
	GetSong(ctx context.Context, musicianID, songID int) (model.SongResponse, error)
	CreateSong(ctx context.Context, musicianID int, song model.SongRequest) (model.SongResponse, error)
	PatchSong(ctx context.Context, musicianID int, songID int, song model.SongRequest) (model.SongResponse, error)
}

type SongsHandler struct {
	songs    SongsService
	musician MusicianService
}

func NewSongsHandler(songs SongsService, musician MusicianService) *SongsHandler {
	return &SongsHandler{
		songs:    songs,
		musician: musician,
	}
}

func (h *SongsHandler) DeleteSong(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()

	JWTResp, ok := req.Context().Value(auth.KeyJWTResponse).(model.JWTResponse)
	if !ok {
		respondInternalError(res, errors.New("DeleteSong error: no JWTResponse"))
		return
	}

	songID, err := songIDFromRequest(req)
	if err != nil {
		respondBadRequest(res, err)
		return
	}

	err = h.songs.DeleteSong(ctx, JWTResp.MusicianID, songID)
	if err != nil {
		if errors.Is(err, service.ErrSongNotFound) {
			http.Error(res, http.StatusText(http.StatusNotFound), http.StatusNotFound)
			return
		}
		respondInternalError(res, err)
		return
	}
	res.WriteHeader(http.StatusOK)
}

func (h *SongsHandler) GetSongs(res http.ResponseWriter, req *http.Request) {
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
	songs, err := h.songs.GetPublicSongs(ctx, musicianID)
	if err != nil {
		if errors.Is(err, service.ErrMusicianNotFound) {
			http.Error(res, http.StatusText(http.StatusNotFound), http.StatusNotFound)
			return
		}
		respondInternalError(res, err)
		return
	}
	respondJSON(res, http.StatusOK, model.APIResponse[[]model.SongPublicResponse]{
		Data: songs,
	})
}

func (h *SongsHandler) GetAllSongs(res http.ResponseWriter, req *http.Request) {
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
	songs, err := h.songs.GetSongs(ctx, musicianID)
	if err != nil {
		if errors.Is(err, service.ErrMusicianNotFound) {
			http.Error(res, http.StatusText(http.StatusNotFound), http.StatusNotFound)
			return
		}
		respondInternalError(res, err)
		return
	}
	respondJSON(res, http.StatusOK, model.APIResponse[[]model.SongResponse]{
		Data: songs,
	})
}

func (h *SongsHandler) GetSong(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()

	slug := chi.URLParam(req, "slug")
	if slug == "" {
		respondBadRequest(res, errors.New("empty musician slug"))
		return
	}
	songID, err := songIDFromRequest(req)
	if err != nil {
		respondBadRequest(res, err)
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
	song, err := h.songs.GetSong(ctx, musicianID, songID)
	if err != nil {
		if errors.Is(err, service.ErrSongNotFound) || errors.Is(err, service.ErrMusicianNotFound) {
			http.Error(res, http.StatusText(http.StatusNotFound), http.StatusNotFound)
			return
		}
		respondInternalError(res, err)
		return
	}
	response := model.APIResponse[model.SongResponse]{
		Data: song,
	}
	respondJSON(res, http.StatusOK, response)
}

func (h *SongsHandler) PostSong(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()

	JWTResp, ok := req.Context().Value(auth.KeyJWTResponse).(model.JWTResponse)
	if !ok {
		respondInternalError(res, errors.New("PostSong error: no JWTResponse"))
		return
	}
	bodyReq, err := decodeSongRequest(req)
	if err != nil {
		respondBadRequest(res, err)
		return
	}
	song, err := h.songs.CreateSong(ctx, JWTResp.MusicianID, bodyReq)
	if err != nil {
		writeSongError(res, err)
		return
	}
	response := model.APIResponse[model.SongResponse]{
		Data: song,
	}
	respondJSON(res, http.StatusCreated, response)
}

func (h *SongsHandler) PatchSong(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()

	JWTResp, ok := req.Context().Value(auth.KeyJWTResponse).(model.JWTResponse)
	if !ok {
		respondInternalError(res, errors.New("PatchSong error: no JWTResponse"))
		return
	}
	songID, err := songIDFromRequest(req)
	if err != nil {
		respondBadRequest(res, err)
		return
	}
	bodyReq, err := decodeSongRequest(req)
	if err != nil {
		respondBadRequest(res, err)
		return
	}
	song, err := h.songs.PatchSong(ctx, JWTResp.MusicianID, songID, bodyReq)
	if err != nil {
		writeSongError(res, err)
		return
	}
	response := model.APIResponse[model.SongResponse]{
		Data: song,
	}
	respondJSON(res, http.StatusOK, response)
}

func songIDFromRequest(req *http.Request) (int, error) {
	songID, err := strconv.Atoi(chi.URLParam(req, "id"))
	if err != nil || songID <= 0 {
		return 0, errors.New("invalid song id")
	}
	return songID, nil
}

func decodeSongRequest(req *http.Request) (model.SongRequest, error) {
	body, err := io.ReadAll(req.Body)
	if err != nil {
		return model.SongRequest{}, err
	}
	var bodyReq model.SongRequest
	if err = json.Unmarshal(body, &bodyReq); err != nil {
		return model.SongRequest{}, err
	}
	return bodyReq, nil
}

func writeSongError(res http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidSong):
		respondBadRequest(res, err)
	case errors.Is(err, service.ErrAudioNotReady):
		http.Error(res, "audio is not ready", http.StatusConflict)
	case errors.Is(err, service.ErrImageUnavailable):
		http.Error(res, "image is not available", http.StatusConflict)
	case errors.Is(err, service.ErrAudioNotFound),
		errors.Is(err, service.ErrSongNotFound),
		errors.Is(err, service.ErrMusicianNotFound):
		http.Error(res, http.StatusText(http.StatusNotFound), http.StatusNotFound)
	default:
		respondInternalError(res, err)
	}
}
