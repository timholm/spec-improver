package reader

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// RepoReader fetches README and key source files from GitHub repos.
type RepoReader struct {
	token      string
	httpClient *http.Client
}

// NewRepoReader creates a reader that uses the given GitHub token.
func NewRepoReader(token string) *RepoReader {
	return &RepoReader{
		token: token,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// RepoContent holds content extracted from a GitHub repository.
type RepoContent struct {
	Owner       string
	Name        string
	FullName    string
	Description string
	README      string
	SourceFiles []SourceFile
	Stars       int
	Language    string
	Topics      []string
}

// SourceFile is a single file from the repo.
type SourceFile struct {
	Path    string
	Content string
}

// FetchRepo retrieves the README and key source files from a GitHub repo.
// repoRef is "owner/name" format.
func (r *RepoReader) FetchRepo(ctx context.Context, repoRef string) (*RepoContent, error) {
	parts := strings.SplitN(repoRef, "/", 2)
	if len(parts) != 2 {
		return nil, fmt.Errorf("invalid repo reference %q, expected owner/name", repoRef)
	}

	rc := &RepoContent{
		Owner:    parts[0],
		Name:     parts[1],
		FullName: repoRef,
	}

	// Fetch repo metadata.
	meta, err := r.githubAPI(ctx, fmt.Sprintf("/repos/%s", repoRef))
	if err != nil {
		return nil, fmt.Errorf("fetch repo metadata: %w", err)
	}

	if desc, ok := meta["description"].(string); ok {
		rc.Description = desc
	}
	if stars, ok := meta["stargazers_count"].(float64); ok {
		rc.Stars = int(stars)
	}
	if lang, ok := meta["language"].(string); ok {
		rc.Language = lang
	}
	if topics, ok := meta["topics"].([]interface{}); ok {
		for _, t := range topics {
			if s, ok := t.(string); ok {
				rc.Topics = append(rc.Topics, s)
			}
		}
	}

	// Fetch README.
	readme, err := r.fetchReadme(ctx, repoRef)
	if err == nil {
		rc.README = readme
	}

	// Fetch key source files from the repo tree.
	sourceFiles, err := r.fetchKeyFiles(ctx, repoRef)
	if err == nil {
		rc.SourceFiles = sourceFiles
	}

	return rc, nil
}

func (r *RepoReader) fetchReadme(ctx context.Context, repoRef string) (string, error) {
	data, err := r.githubAPI(ctx, fmt.Sprintf("/repos/%s/readme", repoRef))
	if err != nil {
		return "", err
	}

	content, ok := data["content"].(string)
	if !ok {
		return "", fmt.Errorf("no content field in readme response")
	}

	// README content is base64 encoded.
	decoded, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(content, "\n", ""))
	if err != nil {
		return "", fmt.Errorf("decode readme: %w", err)
	}

	return string(decoded), nil
}

// fetchKeyFiles gets the repo tree and reads important files.
// It prioritizes: main entry points, config files, core source files.
func (r *RepoReader) fetchKeyFiles(ctx context.Context, repoRef string) ([]SourceFile, error) {
	data, err := r.githubAPI(ctx, fmt.Sprintf("/repos/%s/git/trees/HEAD?recursive=1", repoRef))
	if err != nil {
		return nil, err
	}

	tree, ok := data["tree"].([]interface{})
	if !ok {
		return nil, fmt.Errorf("no tree in response")
	}

	// Score each file by relevance.
	type candidate struct {
		path  string
		score int
	}
	var candidates []candidate

	for _, item := range tree {
		node, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		path, _ := node["path"].(string)
		nodeType, _ := node["type"].(string)
		if nodeType != "blob" || path == "" {
			continue
		}

		score := scoreFile(path)
		if score > 0 {
			candidates = append(candidates, candidate{path: path, score: score})
		}
	}

	// Sort by score descending, take top 10.
	for i := 0; i < len(candidates); i++ {
		for j := i + 1; j < len(candidates); j++ {
			if candidates[j].score > candidates[i].score {
				candidates[i], candidates[j] = candidates[j], candidates[i]
			}
		}
	}
	if len(candidates) > 10 {
		candidates = candidates[:10]
	}

	var files []SourceFile
	for _, c := range candidates {
		content, err := r.fetchFileContent(ctx, repoRef, c.path)
		if err != nil {
			continue
		}
		// Limit per-file size to 50KB.
		if len(content) > 50*1024 {
			content = content[:50*1024]
		}
		files = append(files, SourceFile{
			Path:    c.path,
			Content: content,
		})
	}

	return files, nil
}

// scoreFile assigns a relevance score to a file path.
func scoreFile(path string) int {
	lower := strings.ToLower(path)

	// Skip vendor, test fixtures, generated files.
	if strings.Contains(lower, "vendor/") || strings.Contains(lower, "node_modules/") {
		return 0
	}
	if strings.Contains(lower, "testdata/") || strings.Contains(lower, "fixture") {
		return 0
	}

	score := 0

	// Main entry points.
	if strings.HasSuffix(lower, "main.go") || strings.HasSuffix(lower, "main.py") ||
		strings.HasSuffix(lower, "main.rs") || strings.HasSuffix(lower, "index.ts") {
		score += 10
	}

	// Config and build files.
	base := lower
	if idx := strings.LastIndex(lower, "/"); idx >= 0 {
		base = lower[idx+1:]
	}
	configFiles := []string{"config", "setup.py", "pyproject.toml", "cargo.toml", "go.mod", "package.json", "makefile", "dockerfile"}
	for _, cf := range configFiles {
		if strings.Contains(base, cf) {
			score += 5
		}
	}

	// Source code files.
	sourceExts := []string{".go", ".py", ".rs", ".ts", ".js", ".java", ".c", ".cpp"}
	for _, ext := range sourceExts {
		if strings.HasSuffix(lower, ext) {
			score += 3
		}
	}

	// Core/lib/src directories.
	if strings.Contains(lower, "/core/") || strings.Contains(lower, "/lib/") ||
		strings.Contains(lower, "/src/") || strings.Contains(lower, "/internal/") {
		score += 2
	}

	// Depth penalty: deeply nested files are less likely to be key.
	depth := strings.Count(path, "/")
	if depth > 3 {
		score -= (depth - 3)
	}

	if score < 0 {
		score = 0
	}
	return score
}

func (r *RepoReader) fetchFileContent(ctx context.Context, repoRef, path string) (string, error) {
	data, err := r.githubAPI(ctx, fmt.Sprintf("/repos/%s/contents/%s", repoRef, path))
	if err != nil {
		return "", err
	}

	content, ok := data["content"].(string)
	if !ok {
		return "", fmt.Errorf("no content field for %s", path)
	}

	decoded, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(content, "\n", ""))
	if err != nil {
		return "", fmt.Errorf("decode %s: %w", path, err)
	}

	return string(decoded), nil
}

func (r *RepoReader) githubAPI(ctx context.Context, endpoint string) (map[string]interface{}, error) {
	url := "https://api.github.com" + endpoint
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Accept", "application/vnd.github.v3+json")
	req.Header.Set("User-Agent", "spec-improver/1.0")
	if r.token != "" {
		req.Header.Set("Authorization", "Bearer "+r.token)
	}

	resp, err := r.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return nil, fmt.Errorf("GitHub API %s returned %d: %s", endpoint, resp.StatusCode, string(body))
	}

	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return result, nil
}
