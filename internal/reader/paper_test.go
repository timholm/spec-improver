package reader

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPaperReaderFetchPaper_HTML(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`<html><title>Deep Learning Paper</title><body><div class="abstract"><p>We propose a novel approach.</p></div>Full text content here.</body></html>`))
	}))
	defer srv.Close()

	pr := NewPaperReader(srv.URL)
	paper, err := pr.FetchPaper(context.Background(), "2401.12345")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if paper.Title != "Deep Learning Paper" {
		t.Errorf("expected title 'Deep Learning Paper', got %q", paper.Title)
	}
	if paper.ID != "2401.12345" {
		t.Errorf("expected ID '2401.12345', got %q", paper.ID)
	}
}

func TestPaperReaderFetchPaper_FallbackToAbstract(t *testing.T) {
	callCount := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		if callCount == 1 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`<html><title>Fallback Paper</title><body>Abstract page content.</body></html>`))
	}))
	defer srv.Close()

	pr := NewPaperReader(srv.URL)
	paper, err := pr.FetchPaper(context.Background(), "2401.99999")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if paper.Title != "Fallback Paper" {
		t.Errorf("expected title 'Fallback Paper', got %q", paper.Title)
	}
}

func TestPaperReaderFetchPaper_EmptyID(t *testing.T) {
	pr := NewPaperReader("http://localhost")
	_, err := pr.FetchPaper(context.Background(), "")
	if err == nil {
		t.Fatal("expected error for empty paper ID")
	}
}

func TestExtractTitle(t *testing.T) {
	tests := []struct {
		name string
		html string
		want string
	}{
		{"basic", "<title>Test Title</title>", "Test Title"},
		{"empty", "<html>no title</html>", ""},
		{"whitespace", "<title>  Spaced  </title>", "Spaced"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := extractTitle(tt.html)
			if got != tt.want {
				t.Errorf("extractTitle(%q) = %q, want %q", tt.html, got, tt.want)
			}
		})
	}
}

func TestExtractAbstract(t *testing.T) {
	html := `<html><div class="abstract"><p>This is the abstract.</p></div></html>`
	got := extractAbstract(html)
	if got != "This is the abstract." {
		t.Errorf("expected 'This is the abstract.', got %q", got)
	}
}

func TestStripTags(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"<p>hello</p>", "hello"},
		{"no tags", "no tags"},
		{"<b>bold</b> and <i>italic</i>", "bold and italic"},
		{"", ""},
	}
	for _, tt := range tests {
		got := stripTags(tt.input)
		if got != tt.want {
			t.Errorf("stripTags(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}
