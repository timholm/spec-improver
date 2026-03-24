package reader

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
)

// Spec represents a shallow spec from the idea-engine build queue.
type Spec struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	PaperID     string   `json:"paper_id"`
	PaperURL    string   `json:"paper_url"`
	RepoRefs    []string `json:"repo_refs"` // "owner/name" format
	Status      string   `json:"status"`
}

// DeepReading is the full context gathered for a spec.
type DeepReading struct {
	Spec    Spec
	Paper   *PaperContent
	Repos   []*RepoContent
	Errors  []string
}

// DeepReader orchestrates fetching full paper and repo content for a spec.
type DeepReader struct {
	paperReader *PaperReader
	repoReader  *RepoReader
}

// NewDeepReader creates a reader that fetches papers and repos.
func NewDeepReader(archiveURL, githubToken string) *DeepReader {
	return &DeepReader{
		paperReader: NewPaperReader(archiveURL),
		repoReader:  NewRepoReader(githubToken),
	}
}

// Read performs deep reading for a single spec: fetches the full paper and
// all referenced repos in parallel.
func (dr *DeepReader) Read(ctx context.Context, spec Spec) (*DeepReading, error) {
	result := &DeepReading{
		Spec: spec,
	}

	var wg sync.WaitGroup
	var mu sync.Mutex

	// Fetch paper.
	if spec.PaperID != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			paper, err := dr.paperReader.FetchPaper(ctx, spec.PaperID)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errMsg := fmt.Sprintf("paper %s: %v", spec.PaperID, err)
				result.Errors = append(result.Errors, errMsg)
				log.Printf("[reader] %s", errMsg)
			} else {
				result.Paper = paper
				log.Printf("[reader] fetched paper %s: %s (%d bytes)", spec.PaperID, paper.Title, len(paper.FullText))
			}
		}()
	}

	// Fetch repos in parallel.
	for _, ref := range spec.RepoRefs {
		ref := ref
		wg.Add(1)
		go func() {
			defer wg.Done()
			repo, err := dr.repoReader.FetchRepo(ctx, ref)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errMsg := fmt.Sprintf("repo %s: %v", ref, err)
				result.Errors = append(result.Errors, errMsg)
				log.Printf("[reader] %s", errMsg)
			} else {
				result.Repos = append(result.Repos, repo)
				log.Printf("[reader] fetched repo %s: %d stars, %d source files", ref, repo.Stars, len(repo.SourceFiles))
			}
		}()
	}

	wg.Wait()

	if result.Paper == nil && len(result.Repos) == 0 {
		return nil, fmt.Errorf("failed to fetch any content for spec %q: %s", spec.Name, strings.Join(result.Errors, "; "))
	}

	return result, nil
}

// Summary returns a text summary of the deep reading suitable for analysis.
func (dr *DeepReading) Summary() string {
	var b strings.Builder

	b.WriteString(fmt.Sprintf("# Deep Reading: %s\n\n", dr.Spec.Name))
	b.WriteString(fmt.Sprintf("Description: %s\n\n", dr.Spec.Description))

	if dr.Paper != nil {
		b.WriteString("## Paper\n\n")
		b.WriteString(fmt.Sprintf("ID: %s\n", dr.Paper.ID))
		b.WriteString(fmt.Sprintf("Title: %s\n", dr.Paper.Title))
		b.WriteString(fmt.Sprintf("URL: %s\n\n", dr.Paper.URL))
		if dr.Paper.Abstract != "" {
			b.WriteString(fmt.Sprintf("### Abstract\n%s\n\n", dr.Paper.Abstract))
		}
		if dr.Paper.FullText != "" {
			// Truncate to avoid overwhelming the model.
			text := dr.Paper.FullText
			if len(text) > 100000 {
				text = text[:100000] + "\n\n[TRUNCATED]"
			}
			b.WriteString(fmt.Sprintf("### Full Text\n%s\n\n", text))
		}
	}

	if len(dr.Repos) > 0 {
		b.WriteString("## Referenced Repositories\n\n")
		for i, repo := range dr.Repos {
			b.WriteString(fmt.Sprintf("### Repo %d: %s\n", i+1, repo.FullName))
			b.WriteString(fmt.Sprintf("Stars: %d | Language: %s\n", repo.Stars, repo.Language))
			b.WriteString(fmt.Sprintf("Description: %s\n", repo.Description))
			if len(repo.Topics) > 0 {
				b.WriteString(fmt.Sprintf("Topics: %s\n", strings.Join(repo.Topics, ", ")))
			}
			if repo.README != "" {
				readme := repo.README
				if len(readme) > 20000 {
					readme = readme[:20000] + "\n\n[TRUNCATED]"
				}
				b.WriteString(fmt.Sprintf("\n#### README\n%s\n\n", readme))
			}
			for _, sf := range repo.SourceFiles {
				content := sf.Content
				if len(content) > 10000 {
					content = content[:10000] + "\n\n[TRUNCATED]"
				}
				b.WriteString(fmt.Sprintf("#### Source: %s\n```\n%s\n```\n\n", sf.Path, content))
			}
		}
	}

	if len(dr.Errors) > 0 {
		b.WriteString("## Fetch Errors\n\n")
		for _, e := range dr.Errors {
			b.WriteString(fmt.Sprintf("- %s\n", e))
		}
	}

	return b.String()
}
