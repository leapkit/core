package db_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.leapkit.dev/core/db"
)

func TestCreateAndDropSQLiteErrors(t *testing.T) {
	t.Run("create fails for malformed url", func(t *testing.T) {
		err := db.Create("://bad")
		if err == nil || !strings.Contains(err.Error(), "parsing database URL") {
			t.Fatalf("expected parsing error, got %v", err)
		}
	})

	t.Run("drop fails for malformed url", func(t *testing.T) {
		err := db.Drop("://bad")
		if err == nil || !strings.Contains(err.Error(), "parsing database URL") {
			t.Fatalf("expected parsing error, got %v", err)
		}
	})

	t.Run("create fails when the parent directory does not exist", func(t *testing.T) {
		target := filepath.Join(t.TempDir(), "missing", "database.db")
		err := db.Create(target)
		if err == nil {
			t.Fatal("expected an error creating database in missing directory")
		}
		if !strings.Contains(err.Error(), "creating database file") {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("drop ignores databases that do not exist", func(t *testing.T) {
		if err := db.Drop(filepath.Join(t.TempDir(), "missing.db")); err != nil {
			t.Fatalf("expected nil dropping missing database, got %v", err)
		}
	})

	t.Run("drop reports errors removing a non-empty directory", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "keep.txt"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}

		err := db.Drop(dir)
		if err == nil {
			t.Fatal("expected error dropping non-empty directory")
		}
		if !strings.Contains(err.Error(), "dropping database") {
			t.Errorf("unexpected error: %v", err)
		}
	})
}

func TestCreatePostgres(t *testing.T) {
	t.Run("creates database when missing and skips when present", func(t *testing.T) {
		resetPGStub()
		t.Cleanup(resetPGStub)

		url := "postgres://user:pass@localhost:5432/leapkit_test"
		if err := db.Create(url); err != nil {
			t.Fatalf("first create failed: %v", err)
		}
		if !pgStubHas("leapkit_test") {
			t.Fatal("expected database to be created")
		}

		if err := db.Create(url); err != nil {
			t.Fatalf("second create failed: %v", err)
		}
	})

	t.Run("returns invalid url error for malformed postgres url", func(t *testing.T) {
		err := db.Create("postgres://not-a-valid-url")
		if err == nil || !strings.Contains(err.Error(), "invalid database URL") {
			t.Fatalf("expected invalid database URL error, got %v", err)
		}
	})

	t.Run("propagates query errors from the database", func(t *testing.T) {
		resetPGStub()
		t.Cleanup(resetPGStub)

		err := db.Create("postgres://queryfail:pass@localhost:5432/leapkit_fail")
		if err == nil || !strings.Contains(err.Error(), "connection refused") {
			t.Fatalf("expected query error, got %v", err)
		}
	})

	t.Run("propagates create database errors", func(t *testing.T) {
		resetPGStub()
		t.Cleanup(resetPGStub)

		err := db.Create("postgres://user:pass@localhost:5432/forbidden")
		if err == nil || !strings.Contains(err.Error(), "creating database") {
			t.Fatalf("expected create database error, got %v", err)
		}
	})
}

func TestDropPostgres(t *testing.T) {
	t.Run("drops existing database and ignores missing database", func(t *testing.T) {
		resetPGStub()
		t.Cleanup(resetPGStub)

		pgStubAdd("leapkit_drop")
		url := "postgres://user:pass@localhost:5432/leapkit_drop"
		if err := db.Drop(url); err != nil {
			t.Fatalf("drop failed: %v", err)
		}
		if pgStubHas("leapkit_drop") {
			t.Fatal("expected database to be dropped")
		}

		// A second drop must hit the not-found branch without issuing DROP
		// DATABASE again; the stub errors if DROP targets a missing database.
		if err := db.Drop(url); err != nil {
			t.Fatalf("expected nil dropping missing database, got %v", err)
		}
	})

	t.Run("propagates query errors from the database", func(t *testing.T) {
		resetPGStub()
		t.Cleanup(resetPGStub)

		err := db.Drop("postgres://queryfail:pass@localhost:5432/leapkit_drop")
		if err == nil || !strings.Contains(err.Error(), "connection refused") {
			t.Fatalf("expected query error, got %v", err)
		}
	})

	t.Run("propagates drop database errors", func(t *testing.T) {
		resetPGStub()
		t.Cleanup(resetPGStub)

		pgStubAdd("leapkit_forbid")
		err := db.Drop("postgres://user:pass@localhost:5432/leapkit_forbid")
		if err == nil || !strings.Contains(err.Error(), "dropping database") {
			t.Fatalf("expected drop database error, got %v", err)
		}
	})
}

func TestDropPostgresInvalidURL(t *testing.T) {
	err := db.Drop("postgres://not-a-valid-url")
	if err == nil || !strings.Contains(err.Error(), "invalid database URL") {
		t.Fatalf("expected invalid database URL error, got %v", err)
	}
}
