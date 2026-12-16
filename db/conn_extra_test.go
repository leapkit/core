package db_test

import (
	"testing"

	"go.leapkit.dev/core/db"
)

func TestConnectionUnknownDriver(t *testing.T) {
	_, err := db.ConnectionFn("unknown-driver.db", db.WithDriver("driver_that_does_not_exist"))()
	if err == nil {
		t.Fatal("expected sql.Open error for unknown driver")
	}
}
