// Package server exposes lr-copy over a lightweight HTTP API so that a host
// script (e.g. an Unraid "disk mounted" hook) can trigger imports.
package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/1teenarp/lr-copy/internal/config"
	"github.com/1teenarp/lr-copy/internal/copy"
	"github.com/1teenarp/lr-copy/internal/importer"
)

// Report is the JSON shape of an import result.
type Report struct {
	OK       bool   `json:"ok"`
	DryRun   bool   `json:"dry_run"`
	Running  bool   `json:"running"`
	Source   string `json:"source,omitempty"`
	Dest     string `json:"destination,omitempty"`
	Files    int    `json:"files"`
	Summary  string `json:"summary,omitempty"`
	Preview  string `json:"preview,omitempty"`
	Duration string `json:"duration,omitempty"`
	Copied   int    `json:"copied"`
	Replaced int    `json:"replaced"`
	Renamed  int    `json:"renamed"`
	Skipped  int    `json:"skipped"`
	Errors   int    `json:"errors"`
	Message  string `json:"message,omitempty"`
	Error    string `json:"error,omitempty"`
}

// ImportRequest is the accepted POST /import body.
type ImportRequest struct {
	Source      string `json:"source"`
	Destination string `json:"destination"`
	DryRun      bool   `json:"dry_run"`
	Dedupe      string `json:"dedupe"`
	Workers     int    `json:"workers"`
	Verbose     bool   `json:"verbose"`
}

// Server is an HTTP front-end to the import pipeline.
type Server struct {
	base *config.Config

	mu      sync.Mutex
	running bool
	start   time.Time
	last    *Report
}

// New returns a Server using base as the template for defaults (destination,
// dedupe mode, workers, file types).
func New(base *config.Config) *Server {
	if base == nil {
		base = config.Default()
	}
	return &Server{base: base}
}

// Handler returns the HTTP handler for the lr-copy API.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleRoot)
	mux.HandleFunc("/status", s.handleStatus)
	mux.HandleFunc("/import", s.handleImport)
	return mux
}

func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprintln(w, "lr-copy")
	fmt.Fprintln(w, "  GET  /status")
	fmt.Fprintln(w, "  POST /import   {\"source\":\"...\",\"destination\":\"...\",\"dry_run\":false,\"dedupe\":\"skip\"}")
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	last := s.last
	running := s.running
	s.mu.Unlock()

	resp := Report{
		OK:      true,
		Running: running,
		Dest:    s.base.Destination,
	}
	if last != nil {
		resp = *last
		resp.Running = running
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, Report{OK: false, Message: "POST required"})
		return
	}

	var req ImportRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, Report{OK: false, Message: "invalid JSON body: " + err.Error()})
		return
	}

	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		writeJSON(w, http.StatusConflict, Report{OK: false, Running: true, Message: "an import is already running"})
		return
	}
	s.running = true
	s.start = time.Now()
	s.mu.Unlock()

	rep := s.doImport(req)

	s.mu.Lock()
	s.running = false
	s.last = rep
	s.mu.Unlock()

	code := http.StatusOK
	if rep.Error != "" {
		code = http.StatusBadRequest
	}
	writeJSON(w, code, rep)
}

// doImport runs the import outside the mutex so it doesn't block /status.
func (s *Server) doImport(req ImportRequest) *Report {
	cfg := *s.base // shallow copy for defaults
	if req.Source != "" {
		cfg.Source = req.Source
	}
	if req.Destination != "" {
		cfg.Destination = req.Destination
	}
	if req.DryRun {
		cfg.DryRun = true
	}
	if req.Workers > 0 {
		cfg.Workers = req.Workers
	}
	if req.Dedupe != "" {
		cfg.Dedupe.Mode = req.Dedupe
	}
	cfg.Normalize()

	mode, err := copy.ParseMode(cfg.Dedupe.Mode)
	if err != nil {
		return &Report{OK: false, Error: err.Error(), Source: cfg.Source, Dest: cfg.Destination}
	}

	res, err := importer.Run(&cfg, importer.Options{
		Mode:    mode,
		Workers: cfg.Workers,
		DryRun:  req.DryRun,
		Verbose: req.Verbose,
		Out:     discard{},
	})
	rep := &Report{
		OK:       err == nil,
		DryRun:   req.DryRun,
		Source:   cfg.Source,
		Dest:     cfg.Destination,
		Duration: importer.DurationLabel(time.Since(s.start)),
	}
	if res != nil {
		rep.Preview = res.Preview
		rep.Summary = res.Summary
		rep.Files = res.Files
		rep.Copied = res.Report.Copied
		rep.Replaced = res.Report.Replaced
		rep.Renamed = res.Report.Renamed
		rep.Skipped = res.Report.Skipped
		rep.Errors = res.Report.Errors
	}
	if err != nil {
		rep.Error = err.Error()
	}
	return rep
}

// discard is a no-op io.Writer so verbose copy logs don't clutter the API.
type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
