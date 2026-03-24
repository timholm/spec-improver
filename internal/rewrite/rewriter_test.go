package rewrite

import (
	"context"
	"os"
	"testing"

	"github.com/timholm/spec-improver/internal/analyze"
	"github.com/timholm/spec-improver/internal/reader"
)

func TestNewRewriter(t *testing.T) {
	r := NewRewriter("/usr/bin/echo")
	if r == nil {
		t.Fatal("NewRewriter returned nil")
	}
	if r.claudeBinary != "/usr/bin/echo" {
		t.Errorf("expected /usr/bin/echo, got %s", r.claudeBinary)
	}
}

func TestRewrite_WithScript(t *testing.T) {
	// Create a fake Claude script that outputs a spec.
	tmpScript, err := os.CreateTemp("", "fake-claude-rewrite-*.sh")
	if err != nil {
		t.Fatalf("create temp script: %v", err)
	}
	defer os.Remove(tmpScript.Name())

	tmpScript.WriteString(`#!/bin/sh
cat <<'SPEC'
# Test Tool

## Overview
A tool for testing spec enrichment.

## Architecture
Single binary with modular internals.
SPEC
`)
	tmpScript.Close()
	os.Chmod(tmpScript.Name(), 0755)

	r := NewRewriter(tmpScript.Name())
	spec := reader.Spec{
		Name:        "test-tool",
		Description: "A tool for testing.",
	}
	analysis := &analyze.Analysis{
		RawOutput: "Some analysis output.",
	}

	enriched, err := r.Rewrite(context.Background(), spec, analysis)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if enriched.Name != "test-tool" {
		t.Errorf("expected name 'test-tool', got %q", enriched.Name)
	}
	if enriched.Markdown == "" {
		t.Error("expected non-empty markdown")
	}
	if !contains(enriched.Markdown, "Test Tool") {
		t.Errorf("expected markdown to contain 'Test Tool', got %q", enriched.Markdown)
	}
}

func TestRewrite_BinaryNotFound(t *testing.T) {
	r := NewRewriter("/nonexistent/binary/path")
	spec := reader.Spec{Name: "fail-test"}
	analysis := &analyze.Analysis{RawOutput: "analysis"}

	_, err := r.Rewrite(context.Background(), spec, analysis)
	if err == nil {
		t.Fatal("expected error when binary does not exist")
	}
}

func contains(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
