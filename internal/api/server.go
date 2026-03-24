package api

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/timholm/spec-improver/internal/db"
)

// Server is the HTTP API for spec-improver.
type Server struct {
	db   *db.DB
	mux  *http.ServeMux
	addr string
}

// NewServer creates a new API server.
func NewServer(database *db.DB, addr string) *Server {
	s := &Server{
		db:   database,
		mux:  http.NewServeMux(),
		addr: addr,
	}
	s.routes()
	return s
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /health", s.handleHealth)
	s.mux.HandleFunc("GET /queue", s.handleQueue)
	s.mux.HandleFunc("GET /enriched/", s.handleEnriched)
}

// ListenAndServe starts the HTTP server.
func (s *Server) ListenAndServe() error {
	srv := &http.Server{
		Addr:         s.addr,
		Handler:      s.mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
	log.Printf("[api] listening on %s", s.addr)
	return srv.ListenAndServe()
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "ok",
		"service": "spec-improver",
	})
}

func (s *Server) handleQueue(w http.ResponseWriter, r *http.Request) {
	items, err := s.db.ListAll()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if items == nil {
		items = []db.QueueItem{}
	}

	// Summary stats.
	stats := map[string]int{}
	for _, item := range items {
		stats[item.Status]++
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"items": items,
		"stats": stats,
		"total": len(items),
	})
}

func (s *Server) handleEnriched(w http.ResponseWriter, r *http.Request) {
	// Extract name from path: /enriched/{name}
	name := strings.TrimPrefix(r.URL.Path, "/enriched/")
	name = strings.TrimSpace(name)
	if name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name is required"})
		return
	}

	item, err := s.db.GetByName(name)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if item == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}

	// If requesting the raw markdown, check Accept header.
	if r.Header.Get("Accept") == "text/markdown" {
		w.Header().Set("Content-Type", "text/markdown")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(item.EnrichedMD))
		return
	}

	writeJSON(w, http.StatusOK, item)
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.Encode(v)
}
