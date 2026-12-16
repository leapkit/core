package db_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"strings"
	"sync"
)

// The postgres driver below is registered only for this test binary so the
// postgres branches of Create/Drop can be exercised without a real server.
func init() {
	sql.Register("postgres", &pgStubDriver{})
}

var pgStub = struct {
	sync.Mutex
	databases map[string]bool
}{databases: map[string]bool{}}

func resetPGStub() {
	pgStub.Lock()
	defer pgStub.Unlock()

	pgStub.databases = map[string]bool{}
}

func pgStubHas(name string) bool {
	pgStub.Lock()
	defer pgStub.Unlock()

	return pgStub.databases[name]
}

func pgStubAdd(name string) {
	pgStub.Lock()
	defer pgStub.Unlock()

	pgStub.databases[name] = true
}

type pgStubDriver struct{}

func (*pgStubDriver) Open(dsn string) (driver.Conn, error) {
	return &pgStubConn{dsn: dsn}, nil
}

type pgStubConn struct {
	dsn string
}

func (c *pgStubConn) Prepare(string) (driver.Stmt, error) {
	return nil, fmt.Errorf("pg stub: prepare not supported")
}

func (c *pgStubConn) Close() error { return nil }
func (c *pgStubConn) Begin() (driver.Tx, error) {
	return nil, fmt.Errorf("pg stub: transactions not supported")
}
func (c *pgStubConn) Ping(context.Context) error { return nil }

func (c *pgStubConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if strings.Contains(c.dsn, "queryfail") {
		return nil, fmt.Errorf("pg stub: connection refused")
	}

	q := strings.TrimSpace(query)
	if !strings.Contains(q, "SELECT COUNT(datname) FROM pg_database WHERE datname ilike $1") {
		return nil, fmt.Errorf("pg stub: unsupported query: %s", q)
	}

	var name string
	if len(args) > 0 {
		name, _ = args[0].Value.(string)
	}

	pgStub.Lock()
	exists := pgStub.databases[name]
	pgStub.Unlock()

	count := int64(0)
	if exists {
		count = 1
	}

	return &stubRows{
		columns: []string{"count"},
		rows:    [][]driver.Value{{count}},
	}, nil
}

func (c *pgStubConn) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	q := strings.TrimSpace(query)

	upper := strings.ToUpper(q)
	switch {
	case strings.HasPrefix(upper, "CREATE DATABASE "):
		name := strings.TrimSpace(q[len("CREATE DATABASE "):])
		if strings.Contains(strings.ToLower(name), "forbid") {
			return nil, fmt.Errorf("pg stub: permission denied")
		}

		pgStub.Lock()
		defer pgStub.Unlock()

		if pgStub.databases[name] {
			return nil, fmt.Errorf("pg stub: database %q already exists", name)
		}

		pgStub.databases[name] = true
		return driver.RowsAffected(1), nil
	case strings.HasPrefix(upper, "DROP DATABASE "):
		name := strings.TrimSpace(q[len("DROP DATABASE "):])

		pgStub.Lock()
		defer pgStub.Unlock()

		if !pgStub.databases[name] {
			return nil, fmt.Errorf("pg stub: database %q does not exist", name)
		}
		if strings.Contains(strings.ToLower(name), "forbid") {
			return nil, fmt.Errorf("pg stub: permission denied")
		}

		delete(pgStub.databases, name)
		return driver.RowsAffected(1), nil
	}

	return nil, fmt.Errorf("pg stub: unsupported exec: %s", q)
}
