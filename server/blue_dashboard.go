package server

import "net/http"

func (s *Server) blueDashboardStats(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	stats, err := pg.BlueDashboardStats(r.Context())
	if err != nil {
		blueInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (s *Server) blueDashboardTokens(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	source := r.URL.Query().Get("source")
	if source != "usage" && source != "records" {
		writeErr(w, http.StatusBadRequest, "source must be usage or records")
		return
	}
	stats, err := pg.BlueDashboardTokens(r.Context(), source)
	if err != nil {
		blueInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}
