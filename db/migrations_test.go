package db_test

import (
	"database/sql"
	"io/fs"
	"path/filepath"
	"testing"
	"testing/fstest"

	"go.leapkit.dev/core/db"
)

func TestSetup(t *testing.T) {
	td := t.TempDir()
	conn, err := sql.Open(testDriverName, filepath.Join(td, "database.db"))
	if err != nil {
		t.Fatal(err)
	}

	adapter := db.NewMigrator(conn)
	err = adapter.Setup()
	if err != nil {
		t.Fatal(err)
	}

	var name string
	rows, err := conn.Query("SELECT name FROM sqlite_master WHERE type='table' AND name='schema_migrations';")
	if err != nil {
		t.Fatal("schema_migrations table not found")
	}

	if !rows.Next() {
		t.Fatal("schema_migrations table not found")
	}

	err = rows.Scan(&name)
	if err != nil {
		t.Fatal(err)
	}

	if name != "schema_migrations" {
		t.Fatal("schema_migrations table not found")
	}
}

func TestRun(t *testing.T) {
	t.Run("migration not found", func(t *testing.T) {
		td := t.TempDir()
		conn, err := sql.Open(testDriverName, filepath.Join(td, "database.db"))
		if err != nil {
			t.Fatal(err)
		}

		adapter := db.NewMigrator(conn)
		err = adapter.Setup()
		if err != nil {
			t.Fatal(err)
		}

		err = adapter.Run("20210101000000", "name", "CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT);")
		if err != nil {
			t.Fatal(err)
		}

		var name string
		row := conn.QueryRow("SELECT name FROM sqlite_master WHERE type='table' AND name='users';")
		err = row.Scan(&name)
		if err != nil {
			t.Fatal("users table not found")
		}
	})

	t.Run("migration found", func(t *testing.T) {
		td := t.TempDir()
		conn, err := sql.Open(testDriverName, filepath.Join(td, "database.db"))
		if err != nil {
			t.Fatal(err)
		}

		adapter := db.NewMigrator(conn)
		err = adapter.Setup()
		if err != nil {
			t.Fatal(err)
		}

		err = adapter.Run("20210101000000", "name", "CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT);")
		if err != nil {
			t.Fatal(err)
		}

		err = adapter.Run("20210101000000", "name", "CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT);")
		if err != nil {
			t.Fatal(err)
		}

		var name string
		row := conn.QueryRow("SELECT name FROM sqlite_master WHERE type='table' AND name='users';")
		err = row.Scan(&name)
		if err != nil {
			t.Fatal("users table not found")
		}
	})
}

func TestRunMigrationsFS(t *testing.T) {
	t.Run("walks nested subdirectory in fs.FS", func(t *testing.T) {
		td := t.TempDir()
		conn, err := sql.Open(testDriverName, filepath.Join(td, "database.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })

		fsys := fstest.MapFS{
			"migrations/20240101000000_create_items.sql": {
				Data: []byte("CREATE TABLE items (id INTEGER PRIMARY KEY);"),
			},
			"migrations/README.md": {
				Data: []byte("ignored"),
			},
		}

		if err := db.RunMigrations(fsys, conn); err != nil {
			t.Fatalf("expected no error, got %v", err)
		}

		var name string
		if err := conn.QueryRow("SELECT name FROM sqlite_master WHERE type='table' AND name='items';").Scan(&name); err != nil {
			t.Fatalf("expected items table to be created: %v", err)
		}
	})

	t.Run("supports fs.Sub", func(t *testing.T) {
		td := t.TempDir()
		conn, err := sql.Open(testDriverName, filepath.Join(td, "database.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })

		raw := fstest.MapFS{
			"migrations/20240102000000_create_notes.sql": {
				Data: []byte("CREATE TABLE notes (id INTEGER PRIMARY KEY);"),
			},
		}
		sub, err := fs.Sub(raw, "migrations")
		if err != nil {
			t.Fatal(err)
		}

		if err := db.RunMigrations(sub, conn); err != nil {
			t.Fatalf("expected no error, got %v", err)
		}

		var name string
		if err := conn.QueryRow("SELECT name FROM sqlite_master WHERE type='table' AND name='notes';").Scan(&name); err != nil {
			t.Fatalf("expected notes table to be created: %v", err)
		}
	})
}
