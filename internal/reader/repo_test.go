package reader

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRepoReaderFetchRepo(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		switch {
		case strings.HasSuffix(path, "/readme"):
			json.NewEncoder(w).Encode(map[string]interface{}{
				"content": "IyBSZWFkbWU=",
			})
		case strings.Contains(path, "/git/trees/"):
			json.NewEncoder(w).Encode(map[string]interface{}{
				"tree": []interface{}{
					map[string]interface{}{"path": "main.go", "type": "blob"},
				},
			})
		case strings.Contains(path, "/contents/"):
			json.NewEncoder(w).Encode(map[string]interface{}{
				"content": "cGFja2FnZSBtYWlu",
			})
		default:
			json.NewEncoder(w).Encode(map[string]interface{}{
				"description":      "Test repository",
				"stargazers_count": 100.0,
				"language":         "Go",
				"topics":           []string{"cli", "tool"},
			})
		}
	}))
	defer srv.Close()

	rr := NewRepoReader("test-token")
	rr.httpClient = &http.Client{
		Transport: &rewriteHostTransport{target: srv.URL},
	}

	repo, err := rr.FetchRepo(context.Background(), "owner/repo")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.FullName != "owner/repo" {
		t.Errorf("expected fullname 'owner/repo', got %q", repo.FullName)
	}
	if repo.Stars != 100 {
		t.Errorf("expected 100 stars, got %d", repo.Stars)
	}
	if repo.Language != "Go" {
		t.Errorf("expected language 'Go', got %q", repo.Language)
	}
}

func TestRepoReaderInvalidRef(t *testing.T) {
	rr := NewRepoReader("")
	_, err := rr.FetchRepo(context.Background(), "invalid-no-slash")
	if err == nil {
		t.Fatal("expected error for invalid repo reference")
	}
	if !strings.Contains(err.Error(), "expected owner/name") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestScoreFile(t *testing.T) {
	tests := []struct {
		path     string
		positive bool
	}{
		{"main.go", true},
		{"src/core/engine.go", true},
		{"internal/api/server.go", true},
		{"go.mod", true},
		{"Makefile", true},
		{"vendor/lib/foo.go", false},
		{"node_modules/pkg/index.js", false},
		{"testdata/fixture.json", false},
	}
	for _, tt := range tests {
		score := scoreFile(tt.path)
		if tt.positive && score <= 0 {
			t.Errorf("scoreFile(%q) = %d, expected > 0", tt.path, score)
		}
		if !tt.positive && score > 0 {
			t.Errorf("scoreFile(%q) = %d, expected 0", tt.path, score)
		}
	}
}
