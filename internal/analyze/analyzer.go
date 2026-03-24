package analyze

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Analysis is the result of Claude analyzing the deep reading.
type Analysis struct {
	SpecName       string
	PaperInsights  string
	RepoStrengths  string
	RepoWeaknesses string
	NovelAngles    string
	RawOutput      string
}

// Analyzer sends deep readings to Claude for gap analysis.
type Analyzer struct {
	claudeBinary string
}

// NewAnalyzer creates an analyzer that uses the given Claude binary.
func NewAnalyzer(claudeBinary string) *Analyzer {
	return &Analyzer{
		claudeBinary: claudeBinary,
	}
}

const analysisPrompt = `You are a senior software architect analyzing research and existing implementations to design a superior tool.

You have been given:
1. The full text of a research paper
2. The full README and source code of multiple GitHub repositories that implement related ideas

Your job is to produce a thorough gap analysis with these sections:

## Paper Insights
What are the key technical contributions of this paper? What specific algorithms, architectures, or techniques does it propose? Be precise — name the methods, describe the data structures, specify the complexity.

## Repository Strengths
For each repository analyzed, what does it do well? Be specific about implementation quality, API design, performance characteristics, and user experience.

## Repository Weaknesses
For each repository, what are the gaps? Missing features, poor API design, scalability issues, missing tests, bad error handling, no docs? Be ruthless and specific.

## Novel Combination
Given the paper's contributions and the gaps in existing repos, what novel combination would create the most value? This should be a specific, actionable vision — not vague. Describe:
- The exact technical approach (which algorithms from the paper to implement)
- Which repo features to improve upon and how
- What new capabilities no existing repo offers
- Why this combination is uniquely valuable

Be technical, specific, and opinionated. No hedging.

Here is the deep reading:

%s`

// Analyze sends the deep reading summary to Claude and returns structured analysis.
func (a *Analyzer) Analyze(ctx context.Context, deepReadingSummary string) (*Analysis, error) {
	prompt := fmt.Sprintf(analysisPrompt, deepReadingSummary)

	output, err := a.runClaude(ctx, prompt)
	if err != nil {
		return nil, fmt.Errorf("claude analysis failed: %w", err)
	}

	analysis := &Analysis{
		RawOutput: output,
	}

	// Parse sections from the output.
	analysis.PaperInsights = extractSection(output, "## Paper Insights", "##")
	analysis.RepoStrengths = extractSection(output, "## Repository Strengths", "##")
	analysis.RepoWeaknesses = extractSection(output, "## Repository Weaknesses", "##")
	analysis.NovelAngles = extractSection(output, "## Novel Combination", "##")

	return analysis, nil
}

func (a *Analyzer) runClaude(ctx context.Context, prompt string) (string, error) {
	// Write prompt to temp file to avoid arg length limits.
	tmpFile, err := os.CreateTemp("", "spec-improver-prompt-*.txt")
	if err != nil {
		return "", fmt.Errorf("create temp file: %w", err)
	}
	defer os.Remove(tmpFile.Name())

	if _, err := tmpFile.WriteString(prompt); err != nil {
		tmpFile.Close()
		return "", fmt.Errorf("write prompt: %w", err)
	}
	tmpFile.Close()

	cmd := exec.CommandContext(ctx, a.claudeBinary, "--print", "--model", "opus", "--input-file", tmpFile.Name())
	cmd.Env = append(os.Environ(), "CLAUDE_NO_INTERACTIVE=1")

	out, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return "", fmt.Errorf("claude exited %d: %s", exitErr.ExitCode(), string(exitErr.Stderr))
		}
		return "", err
	}

	return string(out), nil
}

// extractSection pulls text between a heading and the next heading of the same or higher level.
func extractSection(text, heading, nextPrefix string) string {
	idx := strings.Index(text, heading)
	if idx == -1 {
		return ""
	}

	// Skip past the heading line.
	start := idx + len(heading)
	rest := text[start:]

	// Find the next section heading.
	nextIdx := -1
	lines := strings.Split(rest, "\n")
	pos := 0
	for i, line := range lines {
		if i == 0 {
			pos += len(line) + 1
			continue
		}
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, nextPrefix) && trimmed != heading {
			nextIdx = pos
			break
		}
		pos += len(line) + 1
	}

	if nextIdx > 0 {
		return strings.TrimSpace(rest[:nextIdx])
	}
	return strings.TrimSpace(rest)
}
