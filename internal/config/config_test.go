package config

import (
	"os"
	"testing"
)

func TestLoadWithDefaults(t *testing.T) {
	cfg := LoadWithDefaults()
	if cfg == nil {
		t.Fatal("LoadWithDefaults returned nil")
	}
	if cfg.ListenAddr != ":8092" {
		t.Errorf("expected listen addr :8092, got %s", cfg.ListenAddr)
	}
	if cfg.SQLitePath != "spec-improver.db" {
		t.Errorf("expected sqlite path spec-improver.db, got %s", cfg.SQLitePath)
	}
	if cfg.ArchiveURL != "https://arxiv.org" {
		t.Errorf("expected archive url https://arxiv.org, got %s", cfg.ArchiveURL)
	}
	if cfg.ClaudeBinary != "claude" {
		t.Errorf("expected claude binary 'claude', got %s", cfg.ClaudeBinary)
	}
}

func TestLoadRequiresGitHubToken(t *testing.T) {
	os.Unsetenv("GITHUB_TOKEN")
	_, err := Load()
	if err == nil {
		t.Fatal("expected error when GITHUB_TOKEN is missing")
	}
}

func TestLoadWithGitHubToken(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "test-token-123")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.GitHubToken != "test-token-123" {
		t.Errorf("expected token test-token-123, got %s", cfg.GitHubToken)
	}
}

func TestEnvOverrides(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "tok")
	t.Setenv("LISTEN_ADDR", ":9999")
	t.Setenv("SQLITE_PATH", "/tmp/test.db")
	t.Setenv("CLAUDE_BINARY", "/usr/local/bin/claude-test")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.ListenAddr != ":9999" {
		t.Errorf("expected :9999, got %s", cfg.ListenAddr)
	}
	if cfg.SQLitePath != "/tmp/test.db" {
		t.Errorf("expected /tmp/test.db, got %s", cfg.SQLitePath)
	}
	if cfg.ClaudeBinary != "/usr/local/bin/claude-test" {
		t.Errorf("expected /usr/local/bin/claude-test, got %s", cfg.ClaudeBinary)
	}
}
