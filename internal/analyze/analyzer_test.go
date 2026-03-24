package analyze

import (
	"context"
	"os"
	"testing"
)

func TestNewAnalyzer(t *testing.T) {
	a := NewAnalyzer("/usr/bin/echo")
	if a == nil {
		t.Fatal("NewAnalyzer returned nil")
	}
	if a.claudeBinary != "/usr/bin/echo" {
		t.Errorf("expected /usr/bin/echo, got %s", a.claudeBinary)
	}
}

func TestExtractSection(t *testing.T) {
	input := `# Title

## Paper Insights
This is the paper insights section.
It has multiple lines.

## Repository Strengths
Strengths go here.

## Repository Weaknesses
Weaknesses here.

## Novel Combination
Novel angles here.
`

	tests := []struct {
		heading  string
		contains string
	}{
		{"## Paper Insights", "paper insights section"},
		{"## Repository Strengths", "Strengths go here"},
		{"## Repository Weaknesses", "Weaknesses here"},
		{"## Novel Combination", "Novel angles here"},
	}

	for _, tt := range tests {
		got := extractSection(input, tt.heading, "##")
		if got == "" {
			t.Errorf("extractSection(%q) returned empty", tt.heading)
			continue
		}
		if !containsStr(got, tt.contains) {
			t.Errorf("extractSection(%q) = %q, expected to contain %q", tt.heading, got, tt.contains)
		}
	}
}

func TestExtractSection_Missing(t *testing.T) {
	got := extractSection("no headings here", "## Missing", "##")
	if got != "" {
		t.Errorf("expected empty string for missing section, got %q", got)
	}
}

func TestExtractSection_LastSection(t *testing.T) {
	input := `## Only Section
Content of the only section here.
More content.`

	got := extractSection(input, "## Only Section", "##")
	if got == "" {
		t.Error("expected non-empty result for last section")
	}
	if !containsStr(got, "Content of the only section") {
		t.Errorf("unexpected result: %q", got)
	}
}

func TestAnalyze_WithScript(t *testing.T) {
	tmpScript, err := os.CreateTemp("", "fake-claude-*.sh")
	if err != nil {
		t.Fatalf("create temp script: %v", err)
	}
	defer os.Remove(tmpScript.Name())

	tmpScript.WriteString("#!/bin/sh\ncat <<'ANALYSIS'\n## Paper Insights\nKey contribution: a novel attention mechanism.\n\n## Repository Strengths\nRepo A has excellent test coverage.\n\n## Repository Weaknesses\nRepo A lacks proper error handling.\n\n## Novel Combination\nCombine attention mechanism with robust error handling.\nANALYSIS\n")
	tmpScript.Close()
	os.Chmod(tmpScript.Name(), 0755)

	a := NewAnalyzer(tmpScript.Name())
	analysis, err := a.Analyze(context.Background(), "test deep reading summary")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if analysis.RawOutput == "" {
		t.Error("expected non-empty raw output")
	}
	if !containsStr(analysis.PaperInsights, "attention mechanism") {
		t.Errorf("expected paper insights to contain 'attention mechanism', got %q", analysis.PaperInsights)
	}
	if !containsStr(analysis.RepoStrengths, "test coverage") {
		t.Errorf("expected repo strengths to contain 'test coverage', got %q", analysis.RepoStrengths)
	}
}

func containsStr(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
