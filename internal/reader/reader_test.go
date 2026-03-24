package reader

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDeepReaderRead_PaperAndRepos(t *testing.T) {
	// Fake arxiv server.
	arxiv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/html/") {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`<html><title>Test Paper</title><body><div class="abstract"><p>Some abstract text.</p></div></body></html>`))
			return
		}
		http.NotFound(w, r)
	}))
	defer arxiv.Close()

	// Fake GitHub API server.
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		switch {
		case strings.HasSuffix(path, "/readme"):
			json.NewEncoder(w).Encode(map[string]interface{}{
				"content": "IyBUZXN0IFJlYWRtZQ==",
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
				"description":      "A test repo",
				"stargazers_count": 42.0,
				"language":         "Go",
				"topics":           []string{"testing"},
			})
		}
	}))
	defer gh.Close()

	dr := NewDeepReader(arxiv.URL, "test-token")
	dr.repoReader.httpClient = &http.Client{
		Transport: &rewriteHostTransport{target: gh.URL},
	}

	spec := Spec{
		Name:     "test-spec",
		PaperID:  "2401.12345",
		RepoRefs: []string{"owner/repo"},
	}

	reading, err := dr.Read(context.Background(), spec)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if reading.Paper == nil {
		t.Fatal("expected paper to be fetched")
	}
	if reading.Paper.Title != "Test Paper" {
		t.Errorf("expected title 'Test Paper', got %q", reading.Paper.Title)
	}
	if len(reading.Repos) != 1 {
		t.Fatalf("expected 1 repo, got %d", len(reading.Repos))
	}
	if reading.Repos[0].Stars != 42 {
		t.Errorf("expected 42 stars, got %d", reading.Repos[0].Stars)
	}
}

func TestDeepReaderRead_NoPaperNoRepos(t *testing.T) {
	dr := NewDeepReader("http://localhost:1", "")
	spec := Spec{Name: "empty-spec"}

	_, err := dr.Read(context.Background(), spec)
	if err == nil {
		t.Fatal("expected error when no paper and no repos")
	}
	if !strings.Contains(err.Error(), "failed to fetch any content") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestDeepReadingSummary(t *testing.T) {
	dr := &DeepReading{
		Spec: Spec{
			Name:        "test",
			Description: "test description",
		},
		Paper: &PaperContent{
			ID:       "123",
			Title:    "Paper Title",
			URL:      "http://example.com",
			Abstract: "Some abstract",
			FullText: "Full paper text here",
		},
		Repos: []*RepoContent{
			{
				FullName:    "owner/repo",
				Stars:       10,
				Language:    "Go",
				Description: "Repo desc",
				README:      "# Readme",
				SourceFiles: []SourceFile{
					{Path: "main.go", Content: "package main"},
				},
			},
		},
		Errors: []string{"some error"},
	}

	summary := dr.Summary()
	if !strings.Contains(summary, "test") {
		t.Error("summary should contain spec name")
	}
	if !strings.Contains(summary, "Paper Title") {
		t.Error("summary should contain paper title")
	}
	if !strings.Contains(summary, "owner/repo") {
		t.Error("summary should contain repo name")
	}
	if !strings.Contains(summary, "some error") {
		t.Error("summary should contain errors")
	}
}

func TestDeepReadingSummary_Truncation(t *testing.T) {
	longText := strings.Repeat("x", 200000)
	dr := &DeepReading{
		Spec: Spec{Name: "trunc"},
		Paper: &PaperContent{
			ID:       "1",
			FullText: longText,
		},
	}
	summary := dr.Summary()
	if !strings.Contains(summary, "[TRUNCATED]") {
		t.Error("expected paper text to be truncated")
	}
}

// rewriteHostTransport rewrites all requests to point to a test server.
type rewriteHostTransport struct {
	target string
}

func (t *rewriteHostTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req.URL.Scheme = "http"
	parts := strings.SplitN(t.target, "://", 2)
	if len(parts) == 2 {
		req.URL.Host = parts[1]
	}
	return http.DefaultTransport.RoundTrip(req)
}
