package db

import (
	"database/sql"
	"fmt"
	"strings"
)

type Migrator struct {
	db *sql.DB
}

func NewMigrator(db *sql.DB) *Migrator {
	return &Migrator{db: db}
}

// Setup prepares the database to track the migrations inside.
func (m *Migrator) Setup() error {
	_, err := m.db.Exec("CREATE TABLE IF NOT EXISTS schema_migrations (timestamp TEXT);")
	if err != nil {
		return fmt.Errorf("error creating migrations table: %w", err)
	}

	return nil
}

// Run applies a single database migration and records its timestamp in
// schema_migrations. By default, both run inside a single database transaction
// so a failed or interrupted migration rolls back atomically. Migrations that
// cannot run inside a transaction can opt out with a leading
// "-- no-transaction" comment line.
func (m *Migrator) Run(timestamp, name, migrationSQL string) error {
	var exists bool
	row := m.db.QueryRow("SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE timestamp = $1)", timestamp)
	err := row.Scan(&exists)
	if err != nil {
		return fmt.Errorf("❌ error checking last migration: %w", err)
	}

	if exists {
		return nil
	}

	migName := timestamp + "-" + name

	if hasNoTransactionDirective(migrationSQL) {
		if _, err := m.db.Exec(migrationSQL); err != nil {
			return fmt.Errorf("❌ %s: error running migration: %w", migName, err)
		}

		if _, err := m.db.Exec("INSERT INTO schema_migrations (timestamp) VALUES ($1);", timestamp); err != nil {
			return fmt.Errorf("❌ %w", err)
		}

		fmt.Printf("✅ Migration %v (%v) applied.\n", migName, timestamp)
		return nil
	}

	tx, err := m.db.Begin()
	if err != nil {
		return fmt.Errorf("❌ %s: error starting migration transaction: %w", migName, err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	if _, err := tx.Exec(migrationSQL); err != nil {
		return fmt.Errorf("❌ %s: error running migration: %w", migName, err)
	}

	if _, err := tx.Exec("INSERT INTO schema_migrations (timestamp) VALUES ($1);", timestamp); err != nil {
		return fmt.Errorf("❌ %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("❌ %s: error committing migration: %w", migName, err)
	}

	fmt.Printf("✅ Migration %v (%v) applied.\n", migName, timestamp)

	return nil
}

// hasNoTransactionDirective reports whether migrationSQL has a leading
// "-- no-transaction" comment directive before any SQL statement.
func hasNoTransactionDirective(migrationSQL string) bool {
	for line := range strings.SplitSeq(migrationSQL, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if !strings.HasPrefix(trimmed, "--") {
			return false
		}
		directive := strings.TrimSpace(strings.TrimPrefix(trimmed, "--"))
		if strings.EqualFold(directive, "no-transaction") {
			return true
		}
	}
	return false
}
