package config

import (
	"fmt"
	"os"
	"path/filepath"
)

// Config holds all configuration for spec-improver.
type Config struct {
	// FactoryDataDir is the root directory where factory stores build queue data.
	FactoryDataDir string

	// ArchiveURL is the base URL for the paper archive API (e.g. arxiv proxy).
	ArchiveURL string

	// GitHubToken is a GitHub personal access token for API access.
	GitHubToken string

	// ClaudeBinary is the path to the Claude CLI binary.
	ClaudeBinary string

	// PostgresURL is the connection string for the Postgres database
	// where idea-engine stores candidates.
	PostgresURL string

	// SQLitePath is the path to the local SQLite database for enrichment state.
	SQLitePath string

	// ListenAddr is the address the HTTP server listens on.
	ListenAddr string
}

// Load reads configuration from environment variables with sensible defaults.
func Load() (*Config, error) {
	c := &Config{
		FactoryDataDir: envOr("FACTORY_DATA_DIR", filepath.Join(os.Getenv("HOME"), "factory-data")),
		ArchiveURL:     envOr("ARCHIVE_URL", "https://arxiv.org"),
		GitHubToken:    os.Getenv("GITHUB_TOKEN"),
		ClaudeBinary:   envOr("CLAUDE_BINARY", "claude"),
		PostgresURL:    os.Getenv("POSTGRES_URL"),
		SQLitePath:     envOr("SQLITE_PATH", "spec-improver.db"),
		ListenAddr:     envOr("LISTEN_ADDR", ":8092"),
	}

	if c.GitHubToken == "" {
		return nil, fmt.Errorf("GITHUB_TOKEN is required")
	}

	return c, nil
}

// LoadWithDefaults returns a config that won't fail on missing env vars.
// Useful for testing and local dev.
func LoadWithDefaults() *Config {
	return &Config{
		FactoryDataDir: envOr("FACTORY_DATA_DIR", filepath.Join(os.Getenv("HOME"), "factory-data")),
		ArchiveURL:     envOr("ARCHIVE_URL", "https://arxiv.org"),
		GitHubToken:    os.Getenv("GITHUB_TOKEN"),
		ClaudeBinary:   envOr("CLAUDE_BINARY", "claude"),
		PostgresURL:    envOr("POSTGRES_URL", ""),
		SQLitePath:     envOr("SQLITE_PATH", "spec-improver.db"),
		ListenAddr:     envOr("LISTEN_ADDR", ":8092"),
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
