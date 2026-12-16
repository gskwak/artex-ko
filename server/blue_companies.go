package server

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/Autumn-27/artex/db"
)

func blueCompanyID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "invalid blue-team company ID")
		return 0, false
	}
	return id, true
}

func (s *Server) blueListCompanies(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	items, err := pg.ListBlueCompanies(r.Context())
	if err != nil {
		blueInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) blueCreateCompany(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	var req struct {
		Name  string          `json:"name"`
		Scope []db.ScopeInput `json:"scope"`
	}
	if !decodeBlueJSON(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Name) == "" || len(req.Name) > 200 {
		writeErr(w, http.StatusBadRequest, "invalid company name")
		return
	}
	item, err := pg.CreateBlueCompany(r.Context(), req.Name, req.Scope)
	if err != nil {
		blueCompanyError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func blueCompanyError(w http.ResponseWriter, err error) {
	if errors.Is(err, db.ErrBlueCompanyNotFound) {
		writeErr(w, http.StatusNotFound, "blue-team company not found")
		return
	}
	if errors.Is(err, db.ErrBlueCompanyScopeInvalid) {
		writeErr(w, http.StatusBadRequest, "invalid blue-team company scope; use domain, IP or CIDR")
		return
	}
	var validation *db.CompanyScopeValidationError
	if errors.As(err, &validation) {
		writeErr(w, http.StatusBadRequest, validation.Error())
		return
	}
	if blueAssetUnique(err) {
		writeErr(w, http.StatusConflict, "blue-team company already exists")
		return
	}
	blueInternal(w, err)
}

func (s *Server) blueReplaceCompanyScope(w http.ResponseWriter, r *http.Request) {
	s.blueChangeCompanyScope(w, r, true)
}
func (s *Server) blueAppendCompanyScope(w http.ResponseWriter, r *http.Request) {
	s.blueChangeCompanyScope(w, r, false)
}

func (s *Server) blueChangeCompanyScope(w http.ResponseWriter, r *http.Request, replace bool) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, ok := blueCompanyID(w, r)
	if !ok {
		return
	}
	var req struct {
		Scope []db.ScopeInput `json:"scope"`
	}
	if !decodeBlueJSON(w, r, &req) {
		return
	}
	if err := pg.ChangeBlueCompanyScope(r.Context(), id, req.Scope, replace); err != nil {
		blueCompanyError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) blueDeleteCompany(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, ok := blueCompanyID(w, r)
	if !ok {
		return
	}
	deleted, err := pg.DeleteBlueCompany(r.Context(), id)
	if err != nil {
		blueCompanyError(w, err)
		return
	}
	if !deleted {
		writeErr(w, http.StatusNotFound, "blue-team company not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) blueAssetCounts(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	dsl := strings.TrimSpace(r.URL.Query().Get("dsl"))
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	companyID, ok := blueQueryID(w, r, "company_id")
	if !ok {
		return
	}
	if len(query) > 200 || len(dsl) > 500 || (status != "" && !validBlueAssetStatus(status)) {
		writeErr(w, http.StatusBadRequest, "invalid asset search or status")
		return
	}
	var counts map[string]int64
	var total int64
	var err error
	if dsl != "" {
		if validationErr := db.ValidateBlueAssetDSL(dsl); validationErr != nil {
			writeErr(w, http.StatusBadRequest, validationErr.Error())
			return
		}
		counts, total, err = pg.BlueAssetCountsDSL(r.Context(), dsl, status, companyID)
	} else {
		counts, total, err = pg.BlueAssetCounts(r.Context(), query, status, companyID)
	}
	if err != nil {
		blueInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"counts": counts, "total": total})
}
