package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/timholm/spec-improver/internal/db"
	"github.com/timholm/spec-improver/internal/reader"
)

func setupTestServer(t *testing.T) *Server {
	t.Helper()
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test-api.db")

	database, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { database.Close() })

	return NewServer(database, ":0")
}

func TestHealthEndpoint(t *testing.T) {
	s := setupTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()
	s.mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	var body map[string]string
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body["status"] != "ok" {
		t.Errorf("expected status 'ok', got %q", body["status"])
	}
	if body["service"] != "spec-improver" {
		t.Errorf("expected service 'spec-improver', got %q", body["service"])
	}
}

func TestQueueEndpoint_Empty(t *testing.T) {
	s := setupTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/queue", nil)
	w := httptest.NewRecorder()
	s.mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	var body map[string]interface{}
	json.NewDecoder(w.Body).Decode(&body)

	total := int(body["total"].(float64))
	if total != 0 {
		t.Errorf("expected 0 items, got %d", total)
	}
}

func TestQueueEndpoint_WithItems(t *testing.T) {
	s := setupTestServer(t)

	s.db.Enqueue(reader.Spec{Name: "item-1", Description: "first"})
	s.db.Enqueue(reader.Spec{Name: "item-2", Description: "second"})

	req := httptest.NewRequest(http.MethodGet, "/queue", nil)
	w := httptest.NewRecorder()
	s.mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	var body map[string]interface{}
	json.NewDecoder(w.Body).Decode(&body)

	total := int(body["total"].(float64))
	if total != 2 {
		t.Errorf("expected 2 items, got %d", total)
	}
}

func TestEnrichedEndpoint_NotFound(t *testing.T) {
	s := setupTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/enriched/nonexistent", nil)
	w := httptest.NewRecorder()
	s.mux.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

func TestEnrichedEndpoint_Found(t *testing.T) {
	s := setupTestServer(t)

	s.db.Enqueue(reader.Spec{Name: "enriched-api-test"})
	s.db.UpdateEnriched("enriched-api-test", "# Enriched Spec\nContent here.")

	req := httptest.NewRequest(http.MethodGet, "/enriched/enriched-api-test", nil)
	w := httptest.NewRecorder()
	s.mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	var item db.QueueItem
	json.NewDecoder(w.Body).Decode(&item)
	if item.Name != "enriched-api-test" {
		t.Errorf("expected name 'enriched-api-test', got %q", item.Name)
	}
	if item.EnrichedMD == "" {
		t.Error("expected non-empty enriched markdown")
	}
}

func TestEnrichedEndpoint_Markdown(t *testing.T) {
	s := setupTestServer(t)

	s.db.Enqueue(reader.Spec{Name: "md-test"})
	s.db.UpdateEnriched("md-test", "# The Spec\nRaw markdown.")

	req := httptest.NewRequest(http.MethodGet, "/enriched/md-test", nil)
	req.Header.Set("Accept", "text/markdown")
	w := httptest.NewRecorder()
	s.mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "text/markdown" {
		t.Errorf("expected Content-Type text/markdown, got %q", ct)
	}
	if w.Body.String() != "# The Spec\nRaw markdown." {
		t.Errorf("unexpected body: %q", w.Body.String())
	}
}

func TestEnrichedEndpoint_EmptyName(t *testing.T) {
	s := setupTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/enriched/", nil)
	w := httptest.NewRecorder()
	s.mux.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestWriteJSON(t *testing.T) {
	w := httptest.NewRecorder()
	writeJSON(w, http.StatusCreated, map[string]string{"key": "value"})

	if w.Code != http.StatusCreated {
		t.Errorf("expected 201, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("expected Content-Type application/json, got %q", ct)
	}
}
