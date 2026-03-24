# spec-improver

Deep spec enrichment engine for the Claude Code Factory pipeline. Takes shallow product specs from the idea-engine build queue, performs deep research (fetching full papers and analyzing reference repositories), runs multi-phase Claude analysis, and produces implementation-ready SPEC.md documents.

## How It Works

spec-improver runs a four-phase enrichment pipeline on each queued spec:

1. **Deep Reading** -- Fetches the full text of the referenced research paper (from arxiv or a configured archive) and clones key source files from every referenced GitHub repository. Papers are fetched via HTML endpoint with abstract fallback. Repos are scored by file relevance (entry points, config, core source) and the top 10 files are pulled.

2. **Analysis** -- Sends the assembled deep reading to Claude (via the CLI in `--print` mode with Opus) with a structured gap-analysis prompt. The output covers paper insights, repo strengths, repo weaknesses, and a novel-combination thesis.

3. **Rewrite** -- Sends the original spec plus the full analysis back to Claude with a production-spec prompt. The output is a complete SPEC.md covering architecture, algorithms, API design, data model, prioritized features, test strategy, deployment, and timeline.

4. **Storage** -- Writes the enriched markdown back to the local SQLite queue and marks the item as done.

## Architecture

```
                    +------------------+
  Postgres          |  spec-improver   |
  (idea-engine) --> |                  |
                    |  import command  |
                    +--------+---------+
                             |
                    +--------v---------+
                    |  SQLite Queue     |
                    |  (enrichment      |
                    |   state machine)  |
                    +--------+---------+
                             |
              +--------------+--------------+
              |              |              |
      +-------v------+ +----v----+ +-------v------+
      | Deep Reader   | | Analyzer| | Rewriter     |
      | - PaperReader | | (Claude | | (Claude CLI) |
      | - RepoReader  | |   CLI)  | |              |
      +-------+------+ +----+----+ +------+-------+
              |              |             |
         arxiv + GitHub   Claude CLI    Claude CLI
```

**Packages:**

| Package | Path | Responsibility |
|---------|------|---------------|
| `config` | `internal/config/` | Environment-based configuration with defaults |
| `db` | `internal/db/` | SQLite queue state machine, Postgres import |
| `reader` | `internal/reader/` | Paper fetching, GitHub repo analysis, file scoring |
| `analyze` | `internal/analyze/` | Claude-powered gap analysis of deep readings |
| `rewrite` | `internal/rewrite/` | Claude-powered spec generation from analysis |
| `api` | `internal/api/` | HTTP API for queue inspection and enriched spec retrieval |

## Requirements

- Go 1.22+
- [Claude CLI](https://docs.anthropic.com/en/docs/claude-code) (`claude` binary on PATH, or set `CLAUDE_BINARY`)
- GitHub personal access token (for GitHub API access)
- SQLite3 (linked via cgo through `go-sqlite3`)
- PostgreSQL (optional, only needed for `import` command)

## Installation

```bash
git clone https://github.com/timholm/spec-improver.git
cd spec-improver
make build
# or
make install  # copies binary to /usr/local/bin/
```

## Configuration

All configuration is via environment variables:

| Variable | Default | Required | Description |
|----------|---------|----------|-------------|
| `GITHUB_TOKEN` | -- | Yes | GitHub PAT for API access |
| `CLAUDE_BINARY` | `claude` | No | Path to the Claude CLI binary |
| `ARCHIVE_URL` | `https://arxiv.org` | No | Base URL for paper archive |
| `POSTGRES_URL` | -- | For `import` | Postgres connection string for idea-engine |
| `SQLITE_PATH` | `spec-improver.db` | No | Path to local SQLite database |
| `LISTEN_ADDR` | `:8092` | No | HTTP server listen address |
| `FACTORY_DATA_DIR` | `~/factory-data` | No | Root directory for factory build data |

## Usage

### Import candidates from Postgres

Pull approved, un-enriched specs from the idea-engine build queue:

```bash
export POSTGRES_URL="postgres://user:pass@host:5432/ideaengine?sslmode=disable"
export GITHUB_TOKEN="ghp_..."
spec-improver import
```

### Enrich all pending specs

Run the full enrichment pipeline on every pending item in the queue:

```bash
export GITHUB_TOKEN="ghp_..."
spec-improver enrich
```

### Enrich a single spec

```bash
spec-improver enrich --name my-tool-name
```

### Check queue status

```bash
spec-improver status
```

Output shows per-item status (pending, reading, analyzing, rewriting, done, failed), paper references, repo count, enriched byte count, and errors.

### Start the HTTP API

```bash
spec-improver serve
```

### API Endpoints

| Method | Path | Description |
|--------|------|-------------|
| `GET` | `/health` | Health check (`{"status":"ok"}`) |
| `GET` | `/queue` | List all queue items with stats |
| `GET` | `/enriched/{name}` | Get enriched spec (JSON or `text/markdown` via Accept header) |

## Queue State Machine

Each spec moves through these states:

```
pending -> reading -> analyzing -> rewriting -> done
                \          \            \
                 +----------+-----------+--> failed
```

Failed items retain their error message in the `error` column for diagnosis.

## Development

```bash
make build      # Build the binary
make test       # Run all tests
make lint       # Run go vet
make clean      # Remove binary and db files
make run-enrich # Build and run enrich
make run-serve  # Build and run serve
```

## License

MIT -- see [LICENSE](LICENSE).
