package db_test

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.leapkit.dev/core/db"
	badmigrations "go.leapkit.dev/core/db/testdata/badmigrations"
	migrations "go.leapkit.dev/core/db/testdata/migrations"
)

func openStubDB(t *testing.T) *sql.DB {
	t.Helper()

	conn, err := sql.Open(testDriverName, filepath.Join(t.TempDir(), "database.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	return conn
}

func tableExists(t *testing.T, conn *sql.DB, name string) bool {
	t.Helper()

	row := conn.QueryRow("SELECT name FROM sqlite_master WHERE type='table' AND name='" + name + "';")
	var got string
	return row.Scan(&got) == nil
}

func TestRunMigrationsDir(t *testing.T) {
	t.Run("applies matching migrations recursively and skips other files", func(t *testing.T) {
		dir := t.TempDir()
		writeFile := func(name, content string) {
			t.Helper()
			if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}

		writeFile("20240101000000_create_users.sql", "CREATE TABLE users (id INTEGER PRIMARY KEY);")
		writeFile("20240102000000_create_posts.sql", "CREATE TABLE posts (id INTEGER PRIMARY KEY);")
		writeFile("README.md", "not a migration")

		nested := filepath.Join(dir, "nested")
		if err := os.Mkdir(nested, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(nested, "20240103000000_ignored.sql"), []byte("CREATE TABLE ignored (id INTEGER);"), 0o600); err != nil {
			t.Fatal(err)
		}

		conn := openStubDB(t)
		if err := db.RunMigrationsDir(dir, conn); err != nil {
			t.Fatalf("RunMigrationsDir failed: %v", err)
		}

		for _, table := range []string{"schema_migrations", "users", "posts", "ignored"} {
			if !tableExists(t, conn, table) {
				t.Errorf("expected table %q to exist", table)
			}
		}

		// Running again must be a no-op rather than re-applying migrations.
		if err := db.RunMigrationsDir(dir, conn); err != nil {
			t.Fatalf("second RunMigrationsDir failed: %v", err)
		}
	})

	t.Run("returns error for missing directory", func(t *testing.T) {
		conn := openStubDB(t)
		err := db.RunMigrationsDir(filepath.Join(t.TempDir(), "missing"), conn)
		if err == nil || !strings.Contains(err.Error(), "error walking migrations directory") {
			t.Fatalf("expected walk error, got %v", err)
		}
	})

	t.Run("returns setup error for closed database", func(t *testing.T) {
		conn := openStubDB(t)
		if err := conn.Close(); err != nil {
			t.Fatal(err)
		}

		err := db.RunMigrationsDir(t.TempDir(), conn)
		if err == nil || !strings.Contains(err.Error(), "error setting up migrations") {
			t.Fatalf("expected setup error, got %v", err)
		}
	})

	t.Run("returns migration error for failing migration", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "20240101000000_broken.sql"), []byte("BROKEN SQL"), 0o600); err != nil {
			t.Fatal(err)
		}

		conn := openStubDB(t)
		err := db.RunMigrationsDir(dir, conn)
		if err == nil || !strings.Contains(err.Error(), "20240101000000-broken") {
			t.Fatalf("expected migration error with name, got %v", err)
		}
		if !strings.Contains(err.Error(), "error running migration") {
			t.Errorf("expected running migration error, got %v", err)
		}
	})

	t.Run("returns read error for unreadable migration file", func(t *testing.T) {
		dir := t.TempDir()
		link := filepath.Join(dir, "20240101000000_missing.sql")
		if err := os.Symlink(filepath.Join(dir, "does-not-exist"), link); err != nil {
			t.Skipf("symlink not supported: %v", err)
		}

		conn := openStubDB(t)
		err := db.RunMigrationsDir(dir, conn)
		if err == nil || !strings.Contains(err.Error(), "error opening migration file") {
			t.Fatalf("expected file open error, got %v", err)
		}
	})
}

func TestRunMigrations(t *testing.T) {
	t.Run("applies embedded migrations in order", func(t *testing.T) {
		conn := openStubDB(t)
		if err := db.RunMigrations(migrations.FS, conn); err != nil {
			t.Fatalf("RunMigrations failed: %v", err)
		}

		for _, table := range []string{"schema_migrations", "users", "posts"} {
			if !tableExists(t, conn, table) {
				t.Errorf("expected table %q to exist", table)
			}
		}
		if tableExists(t, conn, "ignored_nested") {
			t.Error("expected embedded nested directory migrations to be skipped")
		}

		if err := db.RunMigrations(migrations.FS, conn); err != nil {
			t.Fatalf("second RunMigrations failed: %v", err)
		}
	})

	t.Run("wraps migration failure with the file name", func(t *testing.T) {
		conn := openStubDB(t)
		err := db.RunMigrations(badmigrations.FS, conn)
		if err == nil {
			t.Fatal("expected error running broken migration")
		}
		if !strings.Contains(err.Error(), "error processing migration 20240101000000_broken.sql") {
			t.Errorf("expected file name in error, got %v", err)
		}
	})

	t.Run("returns setup error for closed database", func(t *testing.T) {
		conn := openStubDB(t)
		if err := conn.Close(); err != nil {
			t.Fatal(err)
		}

		err := db.RunMigrations(migrations.FS, conn)
		if err == nil || !strings.Contains(err.Error(), "error setting up migrations") {
			t.Fatalf("expected setup error, got %v", err)
		}
	})
}

func TestMigratorErrors(t *testing.T) {
	t.Run("Setup returns error on closed database", func(t *testing.T) {
		conn := openStubDB(t)
		if err := conn.Close(); err != nil {
			t.Fatal(err)
		}

		err := db.NewMigrator(conn).Setup()
		if err == nil || !strings.Contains(err.Error(), "error creating migrations table") {
			t.Fatalf("expected setup error, got %v", err)
		}
	})

	t.Run("Run returns error checking existing migrations on closed database", func(t *testing.T) {
		conn := openStubDB(t)
		migrator := db.NewMigrator(conn)
		if err := migrator.Setup(); err != nil {
			t.Fatal(err)
		}
		if err := conn.Close(); err != nil {
			t.Fatal(err)
		}

		err := migrator.Run("20240101000000", "test", "CREATE TABLE x (id INTEGER);")
		if err == nil || !strings.Contains(err.Error(), "error checking last migration") {
			t.Fatalf("expected check error, got %v", err)
		}
	})

	t.Run("Run returns error when migration sql fails", func(t *testing.T) {
		conn := openStubDB(t)
		migrator := db.NewMigrator(conn)
		if err := migrator.Setup(); err != nil {
			t.Fatal(err)
		}

		err := migrator.Run("20240101000000", "broken", "BROKEN SQL")
		if err == nil || !strings.Contains(err.Error(), "20240101000000-broken") {
			t.Fatalf("expected named migration error, got %v", err)
		}
	})

	t.Run("Run returns error when recording the migration fails", func(t *testing.T) {
		conn, err := sql.Open(testDriverName, filepath.Join(t.TempDir(), "insert_fail.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })

		migrator := db.NewMigrator(conn)
		if err := migrator.Setup(); err != nil {
			t.Fatal(err)
		}

		err = migrator.Run("20240101000000", "record", "CREATE TABLE recorded (id INTEGER);")
		if err == nil || !strings.Contains(err.Error(), "simulated insert failure") {
			t.Fatalf("expected insert failure, got %v", err)
		}
	})
}
