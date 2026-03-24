# CLAUDE.md -- spec-improver

## What This Project Is

spec-improver is a Go CLI and HTTP service that takes shallow product specs from an idea-engine Postgres build queue, performs deep research (full paper text + GitHub repo source code), runs two-phase Claude analysis, and produces implementation-ready SPEC.md documents. It is a core component of the Claude Code Factory pipeline.

## Build and Run

```bash
make build                    # Compile binary
make test                     # Run all tests
make lint                     # go vet
./spec-improver enrich        # Enrich all pending specs
./spec-improver enrich --name foo  # Enrich one spec
./spec-improver serve         # HTTP API on :8092
./spec-improver import        # Pull candidates from Postgres
./spec-improver status        # Show queue status
```

Required env: `GITHUB_TOKEN`. Optional: `CLAUDE_BINARY`, `ARCHIVE_URL`, `POSTGRES_URL`, `SQLITE_PATH`, `LISTEN_ADDR`, `FACTORY_DATA_DIR`.

## Project Structure

```
main.go                          CLI entry point, command dispatch, enrichment loop
internal/
  config/config.go               Env-var based configuration with sensible defaults
  db/db.go                       SQLite queue (state machine) + Postgres import
  reader/
    reader.go                    DeepReader: orchestrates parallel paper+repo fetching
    paper.go                     PaperReader: arxiv HTML/abstract fetching, HTML parsing
    repo.go                      RepoReader: GitHub API, file scoring, key file extraction
  analyze/analyzer.go            Claude CLI invocation for gap analysis
  rewrite/rewriter.go            Claude CLI invocation for SPEC.md generation
  api/server.go                  HTTP API: /health, /queue, /enriched/{name}
```

## Key Design Decisions

- **SQLite for local state**: The queue is a single-table SQLite database with WAL mode. This keeps the tool self-contained -- no external DB needed for the enrichment pipeline itself.
- **Postgres is read-only source**: The `import` command pulls from the idea-engine `build_queue` table but never writes back. The local SQLite queue is the source of truth during enrichment.
- **Claude CLI as subprocess**: Analysis and rewrite invoke `claude --print --model opus --input-file <tmpfile>`. Prompts are written to temp files to avoid arg length limits. The `CLAUDE_NO_INTERACTIVE=1` env var is set.
- **File relevance scoring**: The repo reader scores each file in the repo tree by type (entry point, config, source), directory (core/lib/src/internal), and depth. Top 10 files are fetched, max 50KB each.
- **Paper truncation**: Full paper text is capped at 100KB. Per-repo READMEs at 20KB.
- **Parallel I/O**: Paper and all repos are fetched concurrently via goroutines in `DeepReader.Read`.

## Conventions

- Go 1.22 with standard library HTTP routing (`"GET /path"` patterns in ServeMux).
- No external frameworks. Dependencies are only `lib/pq` (Postgres driver) and `go-sqlite3`.
- Errors are propagated up with `fmt.Errorf` wrapping. No panics except in `log.Fatalf` at the top level.
- JSON responses use 2-space indented encoding via `json.Encoder.SetIndent`.
- Queue states: `pending`, `reading`, `analyzing`, `rewriting`, `done`, `failed`.

## Common Tasks

**Add a new CLI command**: Add a case to the `switch` in `main()`, implement `runXxx()`.

**Add an API endpoint**: Add a `HandleFunc` in `server.routes()`, implement the handler method on `*Server`.

**Change enrichment pipeline phases**: Modify `enrichOne()` in `main.go`. Each phase updates the queue status, runs its work, and either advances or marks as failed.

**Change what files the repo reader fetches**: Modify `scoreFile()` in `internal/reader/repo.go`. Higher scores mean higher priority.

**Change the Claude analysis or rewrite prompts**: Edit the `analysisPrompt` const in `internal/analyze/analyzer.go` or `rewritePrompt` in `internal/rewrite/rewriter.go`.
