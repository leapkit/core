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
		if err := os.WriteFile(filepath.Join(nested, "20240103000000_nested.sql"), []byte("CREATE TABLE nested_table (id INTEGER);"), 0o600); err != nil {
			t.Fatal(err)
		}

		conn := openStubDB(t)
		if err := db.RunMigrationsDir(dir, conn); err != nil {
			t.Fatalf("RunMigrationsDir failed: %v", err)
		}

		for _, table := range []string{"schema_migrations", "users", "posts", "nested_table"} {
			if !tableExists(t, conn, table) {
				t.Errorf("expected table %q to exist", table)
			}
		}

		// Rewrite an already-recorded migration with invalid SQL. If the second
		// run re-applied it instead of skipping the timestamp, this would fail.
		if err := os.WriteFile(filepath.Join(dir, "20240101000000_create_users.sql"), []byte("BROKEN SQL"), 0o600); err != nil {
			t.Fatal(err)
		}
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
	t.Run("applies embedded migrations and skips directories", func(t *testing.T) {
		entries, err := migrations.FS.ReadDir(".")
		if err != nil {
			t.Fatal(err)
		}

		var sawMigrationNamedDir bool
		for _, entry := range entries {
			if entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") {
				sawMigrationNamedDir = true
				break
			}
		}
		if !sawMigrationNamedDir {
			t.Fatal("testdata must include a migration-named directory")
		}

		conn := openStubDB(t)
		if err := db.RunMigrations(migrations.FS, conn); err != nil {
			t.Fatalf("RunMigrations failed: %v", err)
		}

		for _, table := range []string{"schema_migrations", "users", "posts"} {
			if !tableExists(t, conn, table) {
				t.Errorf("expected table %q to exist", table)
			}
		}
		// The embedded FS includes a directory whose name matches the migration
		// pattern. It must be skipped rather than treated as a migration file.
		if tableExists(t, conn, "inside_skipped_dir") {
			t.Error("expected embedded migration directory to be skipped")
		}

		if err := db.RunMigrations(migrations.FS, conn); err != nil {
			t.Fatalf("second RunMigrations failed: %v", err)
		}

		// The bad migration shares a timestamp with an already-recorded
		// migration, so it must be skipped even though its SQL is invalid.
		if err := db.RunMigrations(badmigrations.FS, conn); err != nil {
			t.Fatalf("already-recorded migration was re-applied: %v", err)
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
		if tableExists(t, conn, "recorded") {
			t.Fatal("expected table creation to roll back when recording migration fails")
		}
	})

	t.Run("Run rolls back on begin and commit failures", func(t *testing.T) {
		beginConn, err := sql.Open(testDriverName, filepath.Join(t.TempDir(), "begin_fail.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = beginConn.Close() })

		migrator := db.NewMigrator(beginConn)
		if err := migrator.Setup(); err != nil {
			t.Fatal(err)
		}
		if err := migrator.Run("20240101000000", "begin", "CREATE TABLE t1 (id INTEGER);"); err == nil || !strings.Contains(err.Error(), "error starting migration transaction") {
			t.Fatalf("expected begin failure, got %v", err)
		}

		commitConn, err := sql.Open(testDriverName, filepath.Join(t.TempDir(), "commit_fail.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = commitConn.Close() })

		migrator = db.NewMigrator(commitConn)
		if err := migrator.Setup(); err != nil {
			t.Fatal(err)
		}
		if err := migrator.Run("20240101000000", "commit", "CREATE TABLE t2 (id INTEGER);"); err == nil || !strings.Contains(err.Error(), "error committing migration") {
			t.Fatalf("expected commit failure, got %v", err)
		}
		if tableExists(t, commitConn, "t2") {
			t.Fatal("expected table creation to roll back on commit failure")
		}
	})

	t.Run("Run honors leading -- no-transaction directive", func(t *testing.T) {
		dsn := filepath.Join(t.TempDir(), "notx.db")
		conn, err := sql.Open(testDriverName, dsn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })

		migrator := db.NewMigrator(conn)
		if err := migrator.Setup(); err != nil {
			t.Fatal(err)
		}

		sqlWithDirective := "-- rebuild table without a transaction\n-- no-transaction\nCREATE TABLE notx_table (id INTEGER);"
		if err := migrator.Run("20240101000000", "notx", sqlWithDirective); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !tableExists(t, conn, "notx_table") {
			t.Fatal("expected notx_table to exist")
		}
		if got := stubStateFor(dsn).txBegins; got != 0 {
			t.Fatalf("expected 0 transactions for -- no-transaction migration, got %d", got)
		}

		// A comment after SQL does not disable the transaction.
		sqlLateComment := "CREATE TABLE tx_table (id INTEGER);\n-- no-transaction"
		if err := migrator.Run("20240102000000", "tx", sqlLateComment); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got := stubStateFor(dsn).txBegins; got != 1 {
			t.Fatalf("expected 1 transaction when directive appears after SQL, got %d", got)
		}
	})

	t.Run("Run returns errors in -- no-transaction mode", func(t *testing.T) {
		conn := openStubDB(t)
		migrator := db.NewMigrator(conn)
		if err := migrator.Setup(); err != nil {
			t.Fatal(err)
		}
		if err := migrator.Run("20240101000000", "notx_broken", "-- no-transaction\nBROKEN SQL"); err == nil || !strings.Contains(err.Error(), "error running migration") {
			t.Fatalf("expected migration error, got %v", err)
		}

		failConn, err := sql.Open(testDriverName, filepath.Join(t.TempDir(), "notx_insert_fail.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = failConn.Close() })

		migrator = db.NewMigrator(failConn)
		if err := migrator.Setup(); err != nil {
			t.Fatal(err)
		}
		if err := migrator.Run("20240101000000", "notx_record", "--no-transaction\nCREATE TABLE notx_rec (id INTEGER);"); err == nil || !strings.Contains(err.Error(), "simulated insert failure") {
			t.Fatalf("expected insert failure, got %v", err)
		}
	})
}
