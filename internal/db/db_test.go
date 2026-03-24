package db

import (
	"path/filepath"
	"testing"

	"github.com/timholm/spec-improver/internal/reader"
)

func setupTestDB(t *testing.T) *DB {
	t.Helper()
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	database, err := Open(dbPath)
	if err != nil {
		t.Fatalf("failed to open test db: %v", err)
	}
	t.Cleanup(func() { database.Close() })
	return database
}

func TestOpenAndClose(t *testing.T) {
	db := setupTestDB(t)
	if db == nil {
		t.Fatal("expected non-nil db")
	}
}

func TestEnqueueAndGetByName(t *testing.T) {
	db := setupTestDB(t)

	spec := reader.Spec{
		Name:        "test-tool",
		Description: "A test tool",
		PaperID:     "2401.12345",
		RepoRefs:    []string{"owner/repo1", "owner/repo2"},
	}

	if err := db.Enqueue(spec); err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	item, err := db.GetByName("test-tool")
	if err != nil {
		t.Fatalf("get by name: %v", err)
	}
	if item == nil {
		t.Fatal("expected item, got nil")
	}
	if item.Name != "test-tool" {
		t.Errorf("expected name 'test-tool', got %q", item.Name)
	}
	if item.Status != "pending" {
		t.Errorf("expected status 'pending', got %q", item.Status)
	}
	if item.PaperID != "2401.12345" {
		t.Errorf("expected paper ID '2401.12345', got %q", item.PaperID)
	}
	if len(item.RepoRefs) != 2 {
		t.Errorf("expected 2 repo refs, got %d", len(item.RepoRefs))
	}
}

func TestEnqueueDuplicate(t *testing.T) {
	db := setupTestDB(t)

	spec := reader.Spec{Name: "dup-test", Description: "First"}
	if err := db.Enqueue(spec); err != nil {
		t.Fatalf("first enqueue: %v", err)
	}

	spec.Description = "Second"
	if err := db.Enqueue(spec); err != nil {
		t.Fatalf("second enqueue: %v", err)
	}

	item, _ := db.GetByName("dup-test")
	if item.Description != "First" {
		t.Errorf("expected 'First', got %q", item.Description)
	}
}

func TestGetByName_NotFound(t *testing.T) {
	db := setupTestDB(t)

	item, err := db.GetByName("nonexistent")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if item != nil {
		t.Errorf("expected nil for nonexistent item, got %+v", item)
	}
}

func TestListPending(t *testing.T) {
	db := setupTestDB(t)

	db.Enqueue(reader.Spec{Name: "spec-a"})
	db.Enqueue(reader.Spec{Name: "spec-b"})
	db.Enqueue(reader.Spec{Name: "spec-c"})

	db.UpdateStatus("spec-b", "done")

	pending, err := db.ListPending()
	if err != nil {
		t.Fatalf("list pending: %v", err)
	}
	if len(pending) != 2 {
		t.Errorf("expected 2 pending, got %d", len(pending))
	}
}

func TestListAll(t *testing.T) {
	db := setupTestDB(t)

	db.Enqueue(reader.Spec{Name: "all-a"})
	db.Enqueue(reader.Spec{Name: "all-b"})

	items, err := db.ListAll()
	if err != nil {
		t.Fatalf("list all: %v", err)
	}
	if len(items) != 2 {
		t.Errorf("expected 2 items, got %d", len(items))
	}
}

func TestUpdateStatus(t *testing.T) {
	db := setupTestDB(t)

	db.Enqueue(reader.Spec{Name: "status-test"})

	if err := db.UpdateStatus("status-test", "reading"); err != nil {
		t.Fatalf("update status: %v", err)
	}

	item, _ := db.GetByName("status-test")
	if item.Status != "reading" {
		t.Errorf("expected status 'reading', got %q", item.Status)
	}
}

func TestUpdateError(t *testing.T) {
	db := setupTestDB(t)

	db.Enqueue(reader.Spec{Name: "error-test"})

	if err := db.UpdateError("error-test", "something broke"); err != nil {
		t.Fatalf("update error: %v", err)
	}

	item, _ := db.GetByName("error-test")
	if item.Status != "failed" {
		t.Errorf("expected status 'failed', got %q", item.Status)
	}
	if item.Error != "something broke" {
		t.Errorf("expected error 'something broke', got %q", item.Error)
	}
}

func TestUpdateEnriched(t *testing.T) {
	db := setupTestDB(t)

	db.Enqueue(reader.Spec{Name: "enriched-test"})

	md := "# Enriched Spec\n\nFull content here."
	if err := db.UpdateEnriched("enriched-test", md); err != nil {
		t.Fatalf("update enriched: %v", err)
	}

	item, _ := db.GetByName("enriched-test")
	if item.Status != "done" {
		t.Errorf("expected status 'done', got %q", item.Status)
	}
	if item.EnrichedMD != md {
		t.Errorf("expected enriched markdown to match")
	}
}

func TestToSpec(t *testing.T) {
	item := &QueueItem{
		Name:        "convert-test",
		Description: "desc",
		PaperID:     "123",
		RepoRefs:    []string{"a/b"},
		Status:      "pending",
	}

	spec := item.ToSpec()
	if spec.Name != "convert-test" {
		t.Errorf("expected name 'convert-test', got %q", spec.Name)
	}
	if len(spec.RepoRefs) != 1 || spec.RepoRefs[0] != "a/b" {
		t.Errorf("unexpected repo refs: %v", spec.RepoRefs)
	}
}

func TestImportFromPostgres_EmptyURL(t *testing.T) {
	db := setupTestDB(t)

	_, err := db.ImportFromPostgres("")
	if err == nil {
		t.Fatal("expected error for empty postgres URL")
	}
}
