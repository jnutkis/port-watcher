package httpapi

import (
	"net/http"

	"github.com/james/node-port-manager/internal/model"
)

func (s *Server) handlePorts(w http.ResponseWriter, r *http.Request) {
	if s == nil || s.snapshotSvc == nil {
		writeError(w, http.StatusInternalServerError, "snapshot service not configured")
		return
	}

	ports := s.snapshotSvc.Current()
	if ports == nil {
		ports = []model.PortRecord{}
	}
	writeJSON(w, http.StatusOK, ports)
}
