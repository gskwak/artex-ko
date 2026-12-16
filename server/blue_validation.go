package server

import (
	"errors"
	"net/http"
	"time"

	"github.com/Autumn-27/artex/db"
)

func (s *Server) registerBlueValidationRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/blue/assets/{id}/validations", s.blueListValidations)
	mux.HandleFunc("POST /api/blue/assets/{id}/validations", s.blueCreateValidation)
	mux.HandleFunc("GET /api/blue/validations/{id}", s.blueGetValidation)
}

func (s *Server) blueCreateValidation(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	assetID, ok := blueAssetIDParam(w, r)
	if !ok {
		return
	}
	var req struct {
		RedTaskID     int64      `json:"red_task_id"`
		BaselineRunID *int64     `json:"baseline_run_id"`
		StartAt       *time.Time `json:"start_at"`
		EndAt         *time.Time `json:"end_at"`
	}
	if !decodeBlueJSON(w, r, &req) {
		return
	}
	if req.RedTaskID <= 0 || (req.BaselineRunID != nil && *req.BaselineRunID <= 0) || (req.StartAt == nil) != (req.EndAt == nil) {
		writeErr(w, http.StatusBadRequest, "red_task_id and a complete optional time window are required")
		return
	}
	var startAt, endAt time.Time
	var err error
	if req.StartAt == nil {
		startAt, endAt, err = pg.BlueValidationTaskWindow(r.Context(), req.RedTaskID)
		if errors.Is(err, db.ErrBlueValidationUnavailable) {
			writeErr(w, http.StatusConflict, "red-team task is unavailable or has not finished")
			return
		}
		if err != nil {
			blueInternal(w, err)
			return
		}
	} else {
		startAt, endAt = req.StartAt.UTC(), req.EndAt.UTC()
	}
	if !endAt.After(startAt) || endAt.Sub(startAt) > 30*24*time.Hour || endAt.After(time.Now().UTC().Add(5*time.Minute)) {
		writeErr(w, http.StatusBadRequest, "validation time window must be ordered, at most 30 days, and not in the future")
		return
	}
	item, err := pg.CreateBlueValidation(r.Context(), assetID, req.RedTaskID, req.BaselineRunID, startAt, endAt)
	if errors.Is(err, db.ErrBlueValidationUnavailable) {
		writeErr(w, http.StatusConflict, "asset, red-team task, baseline, or terminal attack steps are unavailable")
		return
	}
	if err != nil {
		blueInternal(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) blueListValidations(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	assetID, ok := blueAssetIDParam(w, r)
	if !ok {
		return
	}
	items, err := pg.ListBlueValidations(r.Context(), assetID)
	if err != nil {
		blueInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) blueGetValidation(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, ok := blueID(w, r)
	if !ok {
		return
	}
	item, err := pg.GetBlueValidation(r.Context(), id)
	if err != nil {
		blueInternal(w, err)
		return
	}
	if item == nil {
		writeErr(w, http.StatusNotFound, "validation run not found")
		return
	}
	writeJSON(w, http.StatusOK, item)
}
