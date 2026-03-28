package httpapi

import (
	"net/http"

	"github.com/james/node-port-manager/internal/snapshot"
)

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	if s == nil || s.snapshotSvc == nil {
		writeError(w, http.StatusInternalServerError, "snapshot service not configured")
		return
	}

	events := s.snapshotSvc.RecentEvents()
	if events == nil {
		events = []snapshot.Event{}
	}
	writeJSON(w, http.StatusOK, events)
}
