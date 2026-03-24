# AGENTS.md -- spec-improver

Instructions for AI agents working on this codebase.

## Project Context

spec-improver is a Go CLI tool in the Claude Code Factory pipeline. It enriches shallow product specs by deep-reading research papers and GitHub repos, running Claude-powered analysis, and producing implementation-ready SPEC.md documents. The enrichment pipeline has four phases: reading, analyzing, rewriting, storing.

## Architecture Constraints

- **No frameworks.** This project uses only the Go standard library plus `lib/pq` and `go-sqlite3`. Do not introduce web frameworks, ORMs, or other dependencies without explicit approval.
- **CLI-first.** The primary interface is the CLI. The HTTP API is secondary and exists for programmatic access from other factory components.
- **Claude CLI as subprocess.** All LLM calls go through the `claude` binary via `exec.Command`. Do not add SDK dependencies or direct API calls.
- **SQLite for state.** The local enrichment queue lives in SQLite. Do not migrate to a different database. Postgres is read-only (import source).

## Code Style

- Go 1.22. Use the new `http.ServeMux` routing patterns (e.g., `"GET /path"`).
- Error handling: wrap with `fmt.Errorf("context: %w", err)`. No bare `return err`.
- Logging: use `log.Printf` with `[component]` prefix where relevant.
- No global state beyond the `main()` function. All dependencies are passed explicitly.
- Packages are organized under `internal/` -- they are not public API.

## How to Make Changes

### Adding a new enrichment phase
1. Create a new package under `internal/` if the logic is non-trivial.
2. Add the phase to `enrichOne()` in `main.go` between the appropriate existing phases.
3. Update the queue status tracking (add a new status string to the state machine).
4. Update the `status` command output if needed.

### Adding a new API endpoint
1. Add the handler method to `*Server` in `internal/api/server.go`.
2. Register the route in `server.routes()`.
3. Use `writeJSON()` for all JSON responses.
4. Follow the existing pattern: validate input, call db, return result.

### Modifying Claude prompts
The prompts are const strings in their respective packages:
- Analysis prompt: `internal/analyze/analyzer.go` (`analysisPrompt`)
- Rewrite prompt: `internal/rewrite/rewriter.go` (`rewritePrompt`)

Changes to prompts should be tested by running `enrich --name <test-spec>` against a known spec.

### Modifying file scoring
File relevance scoring lives in `scoreFile()` in `internal/reader/repo.go`. The function takes a file path and returns an integer score. Higher scores mean the file is more likely to be important. Modify the scoring rules, then test with `enrich` to see which files get selected.

## Testing

```bash
make test    # go test ./... -v -count=1
make lint    # go vet ./...
```

When adding new functionality, write table-driven tests. Place test files next to the code they test (e.g., `analyzer_test.go` in `internal/analyze/`).

## Environment

Required:
- `GITHUB_TOKEN` -- GitHub PAT for API access

Optional:
- `CLAUDE_BINARY` (default: `claude`) -- path to Claude CLI
- `ARCHIVE_URL` (default: `https://arxiv.org`) -- paper archive base URL
- `POSTGRES_URL` -- Postgres connection string for idea-engine
- `SQLITE_PATH` (default: `spec-improver.db`) -- local queue database path
- `LISTEN_ADDR` (default: `:8092`) -- HTTP server address
- `FACTORY_DATA_DIR` (default: `~/factory-data`) -- factory data root

## File Map

| File | Purpose |
|------|---------|
| `main.go` | CLI entry point, command dispatch, enrichment orchestration |
| `internal/config/config.go` | Environment-based configuration |
| `internal/db/db.go` | SQLite queue state machine + Postgres import |
| `internal/reader/reader.go` | DeepReader: parallel paper + repo fetching orchestrator |
| `internal/reader/paper.go` | PaperReader: arxiv/archive paper fetching and HTML parsing |
| `internal/reader/repo.go` | RepoReader: GitHub API client, file scoring, content extraction |
| `internal/analyze/analyzer.go` | Claude-powered gap analysis |
| `internal/rewrite/rewriter.go` | Claude-powered SPEC.md generation |
| `internal/api/server.go` | HTTP API server |

## Important Invariants

- A queue item's status must only move forward: `pending -> reading -> analyzing -> rewriting -> done`. The only backward transition is to `failed`, which can happen from any active state.
- The `enrichOne()` function is the single path for all enrichment. Do not create alternate enrichment paths.
- Temp files created for Claude prompts must be cleaned up (deferred `os.Remove`).
- Paper text is truncated to 100KB, READMEs to 20KB, source files to 50KB, and max 10 source files per repo. These limits prevent overwhelming the Claude context window.
