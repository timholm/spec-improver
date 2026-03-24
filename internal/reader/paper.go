package reader

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// PaperReader fetches full paper text from an archive.
type PaperReader struct {
	baseURL    string
	httpClient *http.Client
}

// NewPaperReader creates a reader that fetches papers from the given archive URL.
func NewPaperReader(archiveURL string) *PaperReader {
	return &PaperReader{
		baseURL: strings.TrimRight(archiveURL, "/"),
		httpClient: &http.Client{
			Timeout: 60 * time.Second,
		},
	}
}

// PaperContent holds the full text extracted from a paper.
type PaperContent struct {
	ID       string // e.g. "2401.12345"
	Title    string
	Abstract string
	FullText string
	URL      string
}

// FetchPaper retrieves the full text of a paper by its archive ID.
// It tries the HTML endpoint first (for full text), then falls back to abstract.
func (r *PaperReader) FetchPaper(ctx context.Context, paperID string) (*PaperContent, error) {
	if paperID == "" {
		return nil, fmt.Errorf("paper ID is empty")
	}

	content := &PaperContent{
		ID:  paperID,
		URL: fmt.Sprintf("%s/abs/%s", r.baseURL, paperID),
	}

	// Try fetching the HTML version for full text.
	htmlURL := fmt.Sprintf("%s/html/%s", r.baseURL, paperID)
	body, err := r.fetch(ctx, htmlURL)
	if err == nil && body != "" {
		content.FullText = body
		content.Title = extractTitle(body)
		content.Abstract = extractAbstract(body)
		return content, nil
	}

	// Fallback: fetch the abstract page.
	absURL := fmt.Sprintf("%s/abs/%s", r.baseURL, paperID)
	body, err = r.fetch(ctx, absURL)
	if err != nil {
		return nil, fmt.Errorf("fetch paper %s: %w", paperID, err)
	}

	content.FullText = body
	content.Title = extractTitle(body)
	content.Abstract = extractAbstract(body)
	return content, nil
}

func (r *PaperReader) fetch(ctx context.Context, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "spec-improver/1.0")

	resp, err := r.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d for %s", resp.StatusCode, url)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, 5*1024*1024)) // 5MB max
	if err != nil {
		return "", err
	}

	return string(data), nil
}

// extractTitle pulls the title from HTML content. Simple heuristic.
func extractTitle(html string) string {
	// Look for <title> tag.
	start := strings.Index(html, "<title>")
	if start == -1 {
		return ""
	}
	start += len("<title>")
	end := strings.Index(html[start:], "</title>")
	if end == -1 {
		return ""
	}
	return strings.TrimSpace(html[start : start+end])
}

// extractAbstract pulls the abstract from HTML content. Simple heuristic.
func extractAbstract(html string) string {
	// Look for common abstract markers.
	markers := []string{
		`class="abstract"`,
		`id="abstract"`,
		"Abstract</h",
		"ABSTRACT",
	}
	for _, marker := range markers {
		idx := strings.Index(html, marker)
		if idx == -1 {
			continue
		}
		// Grab a chunk after the marker.
		chunk := html[idx:]
		// Find the next paragraph-ish content.
		pStart := strings.Index(chunk, "<p")
		if pStart == -1 {
			pStart = strings.Index(chunk, ">")
			if pStart == -1 {
				continue
			}
		}
		pEnd := strings.Index(chunk[pStart:], "</p>")
		if pEnd == -1 {
			pEnd = 2000
			if pEnd > len(chunk)-pStart {
				pEnd = len(chunk) - pStart
			}
		}
		text := chunk[pStart : pStart+pEnd]
		// Strip tags crudely.
		text = stripTags(text)
		return strings.TrimSpace(text)
	}
	return ""
}

// stripTags removes HTML tags from a string.
func stripTags(s string) string {
	var b strings.Builder
	inTag := false
	for _, r := range s {
		if r == '<' {
			inTag = true
			continue
		}
		if r == '>' {
			inTag = false
			continue
		}
		if !inTag {
			b.WriteRune(r)
		}
	}
	return b.String()
}
