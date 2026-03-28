package main

import (
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"time"

	"github.com/james/node-port-manager/internal/collector/windows"
	"github.com/james/node-port-manager/internal/detect"
	"github.com/james/node-port-manager/internal/httpapi"
	"github.com/james/node-port-manager/internal/model"
	"github.com/james/node-port-manager/internal/process"
	"github.com/james/node-port-manager/internal/snapshot"
	"github.com/james/node-port-manager/web"
)

// cmd/portwatch remains a transitional localhost runner for desktop migration
// debugging and compatibility checks. The repo-root Wails runtime is the
// primary PortWatch entrypoint.
func main() {
	procSvc := process.NewService()
	collector := &enrichingCollector{
		collector: windows.NewService(),
		procSvc:   procSvc,
	}

	snapSvc := snapshot.NewService(100)
	snapSvc.Collector = collector

	apiServer := httpapi.NewServer(snapSvc, procSvc)
	mux := newAppMux(apiServer.Handler(), serveStatic())

	httpServer := &http.Server{
		Addr:    httpapi.DefaultAddr,
		Handler: mux,
	}

	go runPoller(snapSvc)

	log.Printf("transitional localhost runner active at http://%s (primary runtime: repo-root Wails desktop app)", httpapi.DefaultAddr)
	if err := httpServer.ListenAndServe(); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

func newAppMux(apiHandler http.Handler, staticHandler http.Handler) *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("/api/", apiHandler)
	mux.Handle("/static/", http.StripPrefix("/static", staticHandler))
	mux.HandleFunc("/", serveIndex)
	return mux
}

func serveStatic() http.Handler {
	sub, err := fs.Sub(web.StaticFS, "static")
	if err != nil {
		log.Fatalf("failed to sub static fs: %v", err)
	}
	return http.FileServer(http.FS(sub))
}

func serveIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	data, err := web.StaticFS.ReadFile("static/index.html")
	if err != nil {
		http.Error(w, "index not found", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(data)
}

func runPoller(snapSvc *snapshot.Service) {
	refreshSnapshot(snapSvc)

	ticker := time.NewTicker(1500 * time.Millisecond)
	defer ticker.Stop()

	for range ticker.C {
		refreshSnapshot(snapSvc)
	}
}

func refreshSnapshot(snapSvc *snapshot.Service) {
	_, _, err := snapSvc.Refresh(time.Now())
	if err != nil {
		log.Printf("refresh error: %v", err)
	}
}

type enrichingCollector struct {
	collector interface {
		Collect() ([]model.PortRecord, error)
	}
	procSvc process.Service
}

func (e *enrichingCollector) Collect() ([]model.PortRecord, error) {
	records, err := e.collector.Collect()
	if err != nil {
		return nil, err
	}

	for i := range records {
		e.enrich(&records[i])
	}

	return records, nil
}

func (e *enrichingCollector) enrich(record *model.PortRecord) {
	info, err := e.procSvc.Lookup(record.PID)
	if err != nil {
		record.ProcessName = fmt.Sprintf("PID %d", record.PID)
		return
	}

	record.ProcessName = info.ProcessName
	record.ExecutablePath = info.ExecutablePath
	record.CommandLine = info.CommandLine

	isNode, reason := detect.DetectNode(info.ProcessName, info.CommandLine)
	record.IsNode = isNode
	record.NodeReason = reason
}
