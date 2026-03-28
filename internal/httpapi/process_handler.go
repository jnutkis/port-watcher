package httpapi

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/james/node-port-manager/internal/model"
)

const observedIdentityHeader = "X-Portwatch-Observed-Identity"

func (s *Server) handleKillProcess(w http.ResponseWriter, r *http.Request) {
	if s == nil || s.processSvc == nil {
		writeError(w, http.StatusInternalServerError, "process service not configured")
		return
	}

	pid, err := strconv.ParseInt(r.PathValue("pid"), 10, 32)
	if err != nil || pid <= 0 {
		writeError(w, http.StatusBadRequest, "invalid pid")
		return
	}

	if !hasAllowedKillOrigin(r, s.addr) {
		writeError(w, http.StatusForbidden, "kill requests must originate from the local portwatch UI")
		return
	}
	if s.snapshotSvc == nil {
		writeError(w, http.StatusInternalServerError, "snapshot service not configured")
		return
	}

	observedIdentity := r.Header.Get(observedIdentityHeader)
	if observedIdentity == "" {
		writeError(w, http.StatusBadRequest, "missing observed process identity")
		return
	}
	if !matchesCurrentObservation(s.snapshotSvc.Current(), int32(pid), observedIdentity) {
		writeError(w, http.StatusConflict, "process observation is no longer current")
		return
	}

	result := s.processSvc.Kill(int32(pid))
	writeJSON(w, killStatusCode(result.Status, result.Killed), result)
}

func hasAllowedKillOrigin(r *http.Request, addr string) bool {
	if r == nil {
		return false
	}

	origin := r.Header.Get("Origin")
	if origin == "" {
		return false
	}

	parsed, err := url.Parse(origin)
	if err != nil {
		return false
	}

	hostname := strings.ToLower(parsed.Hostname())
	if hostname != "127.0.0.1" && hostname != "localhost" {
		return false
	}

	_, wantPort, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}

	return parsed.Port() == wantPort
}

func matchesCurrentObservation(records []model.PortRecord, pid int32, observedIdentity string) bool {
	for _, record := range records {
		if record.PID == pid && observedIdentityForRecord(record) == observedIdentity {
			return true
		}
	}
	return false
}

func observedIdentityForRecord(record model.PortRecord) string {
	return fmt.Sprintf("%s|%d", record.IdentityKey(), record.FirstSeenUnix)
}

func killStatusCode(status string, killed bool) int {
	if killed {
		return http.StatusOK
	}

	switch status {
	case "not-found":
		return http.StatusNotFound
	case "denied":
		return http.StatusForbidden
	default:
		return http.StatusInternalServerError
	}
}
