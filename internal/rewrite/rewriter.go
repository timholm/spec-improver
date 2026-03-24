package rewrite

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/timholm/spec-improver/internal/analyze"
	"github.com/timholm/spec-improver/internal/reader"
)

// EnrichedSpec is the output of the rewriter: a deep, implementation-ready spec.
type EnrichedSpec struct {
	Name     string
	Markdown string
}

// Rewriter generates enriched SPEC.md files from analysis results.
type Rewriter struct {
	claudeBinary string
}

// NewRewriter creates a rewriter that uses Claude to generate enriched specs.
func NewRewriter(claudeBinary string) *Rewriter {
	return &Rewriter{
		claudeBinary: claudeBinary,
	}
}

const rewritePrompt = `You are a principal engineer writing an implementation specification for a new open-source tool.

You have been given:
1. The original shallow spec
2. A deep analysis of the source paper and competing repositories

Your job is to produce a production-ready SPEC.md that a team of engineers could implement without further clarification. The spec MUST include ALL of these sections:

# [Tool Name]

## Overview
2-3 sentence description of what this tool does and why it matters. Be specific about the problem it solves.

## Architecture
- System diagram (described in text)
- Component breakdown with responsibilities
- Data flow between components
- External dependencies

## Core Algorithms
For each key algorithm from the paper:
- Name and citation
- Pseudocode or step-by-step description
- Time/space complexity
- Implementation notes (language-specific optimizations, etc.)

## API Design
For each endpoint or function:
- Signature
- Input/output types with examples
- Error cases
- Rate limiting / pagination if applicable

## Data Model
- Schema definitions
- Relationships
- Indexing strategy
- Migration approach

## Features
Prioritized list with:
- P0 (MVP): Features that must ship
- P1 (Fast Follow): Features for v1.1
- P2 (Future): Nice-to-haves

For each feature: what it does, why it matters, how it differs from existing repos.

## Improvements Over Existing Tools
For each competing repo: what we do better and why. Be specific.

## Test Strategy
- Unit test approach and key test cases
- Integration test plan
- Benchmark targets
- CI/CD pipeline

## Deployment
- Build process
- Container image
- Kubernetes manifest or deploy script
- Environment variables
- Health checks

## Timeline Estimate
Rough estimate of effort for each phase.

Here is the original spec:
Name: %s
Description: %s

Here is the deep analysis:
%s

Write the SPEC.md now. Be extremely specific and technical. No hand-waving.`

// Rewrite generates an enriched spec from the original spec and analysis.
func (r *Rewriter) Rewrite(ctx context.Context, spec reader.Spec, analysis *analyze.Analysis) (*EnrichedSpec, error) {
	prompt := fmt.Sprintf(rewritePrompt, spec.Name, spec.Description, analysis.RawOutput)

	output, err := r.runClaude(ctx, prompt)
	if err != nil {
		return nil, fmt.Errorf("claude rewrite failed: %w", err)
	}

	return &EnrichedSpec{
		Name:     spec.Name,
		Markdown: output,
	}, nil
}

func (r *Rewriter) runClaude(ctx context.Context, prompt string) (string, error) {
	tmpFile, err := os.CreateTemp("", "spec-improver-rewrite-*.txt")
	if err != nil {
		return "", fmt.Errorf("create temp file: %w", err)
	}
	defer os.Remove(tmpFile.Name())

	if _, err := tmpFile.WriteString(prompt); err != nil {
		tmpFile.Close()
		return "", fmt.Errorf("write prompt: %w", err)
	}
	tmpFile.Close()

	cmd := exec.CommandContext(ctx, r.claudeBinary, "--print", "--model", "opus", "--input-file", tmpFile.Name())
	cmd.Env = append(os.Environ(), "CLAUDE_NO_INTERACTIVE=1")

	out, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return "", fmt.Errorf("claude exited %d: %s", exitErr.ExitCode(), string(exitErr.Stderr))
		}
		return "", err
	}

	result := string(out)
	if strings.TrimSpace(result) == "" {
		return "", fmt.Errorf("claude returned empty output")
	}

	return result, nil
}
