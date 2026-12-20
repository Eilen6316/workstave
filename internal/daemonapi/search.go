package daemonapi

import (
	"net/http"
	"strings"
)

func (s *Server) handleMessageSearch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Query  string `json:"query"`
		Before string `json:"before"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid search request")
		return
	}
	q := strings.TrimSpace(req.Query)
	if q == "" || len([]rune(q)) > 128 || strings.ContainsRune(q, 0) {
		writeError(w, http.StatusBadRequest, "expected 1 to 128 characters")
		return
	}
	hits, more, err := s.db.SearchMessages(r.Context(), q, req.Before, 40)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"hits": hits, "more": more})
}
