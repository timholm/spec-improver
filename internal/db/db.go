package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	_ "github.com/lib/pq"
	_ "github.com/mattn/go-sqlite3"

	"github.com/timholm/spec-improver/internal/reader"
)

// DB manages the local SQLite enrichment state and reads candidates from Postgres.
type DB struct {
	sqlite *sql.DB
}

// QueueItem is a spec in the enrichment queue with its current state.
type QueueItem struct {
	Name        string    `json:"name"`
	Description string    `json:"description"`
	PaperID     string    `json:"paper_id"`
	RepoRefs    []string  `json:"repo_refs"`
	Status      string    `json:"status"` // pending, reading, analyzing, rewriting, done, failed
	EnrichedMD  string    `json:"enriched_md,omitempty"`
	Error       string    `json:"error,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Open opens (or creates) the SQLite database and runs migrations.
func Open(path string) (*DB, error) {
	sqlite, err := sql.Open("sqlite3", path+"?_journal_mode=WAL&_busy_timeout=5000")
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	if err := migrate(sqlite); err != nil {
		sqlite.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}

	return &DB{sqlite: sqlite}, nil
}

func migrate(db *sql.DB) error {
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS queue (
			name        TEXT PRIMARY KEY,
			description TEXT NOT NULL DEFAULT '',
			paper_id    TEXT NOT NULL DEFAULT '',
			repo_refs   TEXT NOT NULL DEFAULT '[]',
			status      TEXT NOT NULL DEFAULT 'pending',
			enriched_md TEXT NOT NULL DEFAULT '',
			error       TEXT NOT NULL DEFAULT '',
			created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		);

		CREATE INDEX IF NOT EXISTS idx_queue_status ON queue(status);
	`)
	return err
}

// Close closes the database connection.
func (db *DB) Close() error {
	return db.sqlite.Close()
}

// Enqueue adds a spec to the enrichment queue if it doesn't already exist.
func (db *DB) Enqueue(spec reader.Spec) error {
	refsJSON, _ := json.Marshal(spec.RepoRefs)

	_, err := db.sqlite.Exec(`
		INSERT OR IGNORE INTO queue (name, description, paper_id, repo_refs, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, 'pending', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`, spec.Name, spec.Description, spec.PaperID, string(refsJSON))

	return err
}

// ListPending returns all specs in the queue with status "pending".
func (db *DB) ListPending() ([]QueueItem, error) {
	return db.listByStatus("pending")
}

// ListAll returns all items in the queue.
func (db *DB) ListAll() ([]QueueItem, error) {
	return db.listByStatus("")
}

func (db *DB) listByStatus(status string) ([]QueueItem, error) {
	query := `SELECT name, description, paper_id, repo_refs, status, enriched_md, error, created_at, updated_at FROM queue`
	var args []interface{}

	if status != "" {
		query += ` WHERE status = ?`
		args = append(args, status)
	}
	query += ` ORDER BY created_at ASC`

	rows, err := db.sqlite.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []QueueItem
	for rows.Next() {
		var item QueueItem
		var refsJSON string
		if err := rows.Scan(&item.Name, &item.Description, &item.PaperID, &refsJSON, &item.Status, &item.EnrichedMD, &item.Error, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(refsJSON), &item.RepoRefs)
		items = append(items, item)
	}

	return items, rows.Err()
}

// GetByName returns a single queue item by name.
func (db *DB) GetByName(name string) (*QueueItem, error) {
	var item QueueItem
	var refsJSON string

	err := db.sqlite.QueryRow(`
		SELECT name, description, paper_id, repo_refs, status, enriched_md, error, created_at, updated_at
		FROM queue WHERE name = ?
	`, name).Scan(&item.Name, &item.Description, &item.PaperID, &refsJSON, &item.Status, &item.EnrichedMD, &item.Error, &item.CreatedAt, &item.UpdatedAt)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	_ = json.Unmarshal([]byte(refsJSON), &item.RepoRefs)
	return &item, nil
}

// UpdateStatus updates the status of a queue item.
func (db *DB) UpdateStatus(name, status string) error {
	_, err := db.sqlite.Exec(`
		UPDATE queue SET status = ?, updated_at = CURRENT_TIMESTAMP WHERE name = ?
	`, status, name)
	return err
}

// UpdateError marks a queue item as failed with an error message.
func (db *DB) UpdateError(name, errMsg string) error {
	_, err := db.sqlite.Exec(`
		UPDATE queue SET status = 'failed', error = ?, updated_at = CURRENT_TIMESTAMP WHERE name = ?
	`, errMsg, name)
	return err
}

// UpdateEnriched stores the enriched spec and marks the item as done.
func (db *DB) UpdateEnriched(name, markdown string) error {
	_, err := db.sqlite.Exec(`
		UPDATE queue SET status = 'done', enriched_md = ?, updated_at = CURRENT_TIMESTAMP WHERE name = ?
	`, markdown, name)
	return err
}

// ImportFromPostgres reads candidates from the Postgres idea-engine database
// and imports them into the local SQLite queue.
func (db *DB) ImportFromPostgres(postgresURL string) (int, error) {
	if postgresURL == "" {
		return 0, fmt.Errorf("POSTGRES_URL not set")
	}

	pg, err := sql.Open("postgres", postgresURL)
	if err != nil {
		return 0, fmt.Errorf("connect postgres: %w", err)
	}
	defer pg.Close()

	rows, err := pg.Query(`
		SELECT name, description, paper_id, repo_refs
		FROM build_queue
		WHERE status = 'approved' AND enriched = false
		ORDER BY created_at ASC
	`)
	if err != nil {
		return 0, fmt.Errorf("query postgres: %w", err)
	}
	defer rows.Close()

	imported := 0
	for rows.Next() {
		var spec reader.Spec
		var refsJSON string
		if err := rows.Scan(&spec.Name, &spec.Description, &spec.PaperID, &refsJSON); err != nil {
			return imported, fmt.Errorf("scan row: %w", err)
		}
		_ = json.Unmarshal([]byte(refsJSON), &spec.RepoRefs)

		if err := db.Enqueue(spec); err != nil {
			return imported, fmt.Errorf("enqueue %s: %w", spec.Name, err)
		}
		imported++
	}

	return imported, rows.Err()
}

// ToSpec converts a QueueItem to a reader.Spec.
func (item *QueueItem) ToSpec() reader.Spec {
	return reader.Spec{
		Name:        item.Name,
		Description: item.Description,
		PaperID:     item.PaperID,
		RepoRefs:    item.RepoRefs,
		Status:      item.Status,
	}
}
