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

type VideosService interface {
	DeleteVideo(ctx context.Context, musicianID int, videoID int) error
	GetVideos(ctx context.Context, musicianID int, publishedOnly bool) ([]model.VideoResponse, error)
	CreateVideo(ctx context.Context, musicianID int, video model.VideoRequest) (model.VideoResponse, error)
	PatchVideo(ctx context.Context, musicianID int, videoID int, video model.VideoRequest) (model.VideoResponse, error)
}

type VideosHandler struct {
	videos   VideosService
	musician MusicianService
}

func NewVideosHandler(videos VideosService, musician MusicianService) *VideosHandler {
	return &VideosHandler{
		videos:   videos,
		musician: musician,
	}
}

func (h *VideosHandler) DeleteVideo(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()

	JWTResp, ok := req.Context().Value(auth.KeyJWTResponse).(model.JWTResponse)
	if !ok {
		respondInternalError(res, errors.New("DeleteVideo error: no JWTResponse"))
		return
	}
	videoID, err := videoIDFromRequest(req)
	if err != nil {
		respondBadRequest(res, err)
		return
	}

	err = h.videos.DeleteVideo(ctx, JWTResp.MusicianID, videoID)
	if err != nil {
		if errors.Is(err, service.ErrVideoNotFound) {
			http.Error(res, http.StatusText(http.StatusNotFound), http.StatusNotFound)
			return
		}
		respondInternalError(res, err)
		return
	}
	res.WriteHeader(http.StatusOK)
}

func (h *VideosHandler) GetVideos(res http.ResponseWriter, req *http.Request) {
	h.getVideos(res, req, true)
}

func (h *VideosHandler) GetAllVideos(res http.ResponseWriter, req *http.Request) {
	h.getVideos(res, req, false)
}

func (h *VideosHandler) getVideos(res http.ResponseWriter, req *http.Request, publishedOnly bool) {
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
	videos, err := h.videos.GetVideos(ctx, musicianID, publishedOnly)
	if err != nil {
		if errors.Is(err, service.ErrMusicianNotFound) {
			http.Error(res, http.StatusText(http.StatusNotFound), http.StatusNotFound)
			return
		}
		respondInternalError(res, err)
		return
	}
	response := model.APIResponse[[]model.VideoResponse]{
		Data: videos,
	}
	respondJSON(res, http.StatusOK, response)
}

func (h *VideosHandler) PostVideo(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()

	JWTResp, ok := req.Context().Value(auth.KeyJWTResponse).(model.JWTResponse)
	if !ok {
		respondInternalError(res, errors.New("PostVideos error: no JWTResponse"))
		return
	}
	bodyReq, err := decodeVideoRequest(req)
	if err != nil {
		respondBadRequest(res, err)
		return
	}
	video, err := h.videos.CreateVideo(ctx, JWTResp.MusicianID, bodyReq)
	if err != nil {
		writeVideoError(res, err)
		return
	}
	response := model.APIResponse[model.VideoResponse]{
		Data: video,
	}
	respondJSON(res, http.StatusCreated, response)
}

func (h *VideosHandler) PatchVideo(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()

	JWTResp, ok := req.Context().Value(auth.KeyJWTResponse).(model.JWTResponse)
	if !ok {
		respondInternalError(res, errors.New("PatchVideos error: no JWTResponse"))
		return
	}
	videoID, err := videoIDFromRequest(req)
	if err != nil {
		respondBadRequest(res, err)
		return
	}
	bodyReq, err := decodeVideoRequest(req)
	if err != nil {
		respondBadRequest(res, err)
		return
	}
	video, err := h.videos.PatchVideo(ctx, JWTResp.MusicianID, videoID, bodyReq)
	if err != nil {
		writeVideoError(res, err)
		return
	}
	response := model.APIResponse[model.VideoResponse]{
		Data: video,
	}
	respondJSON(res, http.StatusOK, response)
}

func videoIDFromRequest(req *http.Request) (int, error) {
	videoID, err := strconv.Atoi(chi.URLParam(req, "id"))
	if err != nil || videoID <= 0 {
		return 0, errors.New("invalid video id")
	}
	return videoID, nil
}

func decodeVideoRequest(req *http.Request) (model.VideoRequest, error) {
	body, err := io.ReadAll(req.Body)
	if err != nil {
		return model.VideoRequest{}, err
	}
	var bodyReq model.VideoRequest
	if err = json.Unmarshal(body, &bodyReq); err != nil {
		return model.VideoRequest{}, err
	}
	return bodyReq, nil
}

func writeVideoError(res http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidVideo):
		respondBadRequest(res, err)
	case errors.Is(err, service.ErrImageUnavailable):
		http.Error(res, "image is not available", http.StatusConflict)
	case errors.Is(err, service.ErrVideoNotFound), errors.Is(err, service.ErrMusicianNotFound):
		http.Error(res, http.StatusText(http.StatusNotFound), http.StatusNotFound)
	default:
		respondInternalError(res, err)
	}
}
