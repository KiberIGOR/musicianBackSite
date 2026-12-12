package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/KiberIGOR/musicianBackSite/internal/model"
)

type SystemService interface {
	GetStatstics(ctx context.Context) (model.StatisticsResponse, error)
}

type SystemHandler struct {
	system SystemService
}

func NewSystemHandler(sys SystemService) *SystemHandler {
	return &SystemHandler{
		system: sys,
	}
}

func (h *SystemHandler) GetStatstics(res http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()
	statistics, err := h.system.GetStatstics(ctx)
	if err != nil {
		respondInternalError(res, err)
		return
	}
	response := model.APIResponse[model.StatisticsResponse]{
		Data: statistics,
	}

	respondJSON(res, http.StatusOK, response)
}
