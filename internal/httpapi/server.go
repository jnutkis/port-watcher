package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/james/node-port-manager/internal/model"
	"github.com/james/node-port-manager/internal/process"
	"github.com/james/node-port-manager/internal/snapshot"
)

const DefaultAddr = "127.0.0.1:43117"

type SnapshotService interface {
	Current() []model.PortRecord
	RecentEvents() []snapshot.Event
}

type ProcessService interface {
	Kill(pid int32) process.KillResult
}

type Server struct {
	addr        string
	mux         *http.ServeMux
	snapshotSvc SnapshotService
	processSvc  ProcessService
	httpServer  *http.Server
}

func NewServer(snapshotSvc SnapshotService, processSvc ProcessService) *Server {
	mux := http.NewServeMux()
	server := &Server{
		addr:        DefaultAddr,
		mux:         mux,
		snapshotSvc: snapshotSvc,
		processSvc:  processSvc,
	}
	server.registerRoutes()
	server.httpServer = &http.Server{
		Addr:    server.addr,
		Handler: mux,
	}
	return server
}

func (s *Server) Addr() string {
	if s == nil {
		return DefaultAddr
	}
	return s.addr
}

func (s *Server) Handler() http.Handler {
	if s == nil {
		return http.NewServeMux()
	}
	return s.mux
}

func (s *Server) HTTPServer() *http.Server {
	if s == nil {
		return &http.Server{Addr: DefaultAddr, Handler: http.NewServeMux()}
	}
	return s.httpServer
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /api/ports", s.handlePorts)
	s.mux.HandleFunc("GET /api/events", s.handleEvents)
	s.mux.HandleFunc("POST /api/processes/{pid}/kill", s.handleKillProcess)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"message": message})
}
