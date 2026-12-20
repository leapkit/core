package db_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// testDriverName is the database/sql driver registered by this file. The db
// package does not bundle a driver, so the tests register a tiny in-memory
// stub instead of depending on a real (CGO) database driver.
const testDriverName = "leapkit_test"

func init() {
	sql.Register(testDriverName, &stubDriver{})
}

type stubDriver struct{}

func (*stubDriver) Open(dsn string) (driver.Conn, error) {
	return &stubConn{
		state: stubStateFor(dsn),
		dsn:   dsn,
	}, nil
}

// stubState is the in-memory database shared by connections opened to the
// same DSN. It tracks the tables created and the migration timestamps
// recorded through Exec.
type stubState struct {
	moot       sync.Mutex
	tables     map[string]bool
	migrations map[string]bool
	txBegins   int
}

var (
	stubStatesMoot sync.Mutex
	stubStates     = map[string]*stubState{}
)

func stubStateFor(dsn string) *stubState {
	stubStatesMoot.Lock()
	defer stubStatesMoot.Unlock()

	state, ok := stubStates[dsn]
	if !ok {
		state = &stubState{
			tables:     map[string]bool{},
			migrations: map[string]bool{},
		}
		stubStates[dsn] = state
	}

	return state
}

type stubConn struct {
	state *stubState
	dsn   string
}

func (c *stubConn) Prepare(query string) (driver.Stmt, error) {
	return &stubStmt{conn: c, query: query}, nil
}

func (c *stubConn) Close() error { return nil }

func (c *stubConn) Begin() (driver.Tx, error) {
	if strings.Contains(c.dsn, "begin_fail") {
		return nil, fmt.Errorf("stub driver: simulated begin failure")
	}

	c.state.moot.Lock()
	defer c.state.moot.Unlock()

	c.state.txBegins++

	tablesSnap := make(map[string]bool, len(c.state.tables))
	for k, v := range c.state.tables {
		tablesSnap[k] = v
	}
	migrationsSnap := make(map[string]bool, len(c.state.migrations))
	for k, v := range c.state.migrations {
		migrationsSnap[k] = v
	}

	return &stubTx{
		conn:       c,
		tables:     tablesSnap,
		migrations: migrationsSnap,
	}, nil
}

type stubTx struct {
	conn       *stubConn
	tables     map[string]bool
	migrations map[string]bool
	done       bool
}

func (t *stubTx) Commit() error {
	if t.done {
		return nil
	}
	t.done = true
	if strings.Contains(t.conn.dsn, "commit_fail") {
		t.restore()
		return fmt.Errorf("stub driver: simulated commit failure")
	}
	return nil
}

func (t *stubTx) Rollback() error {
	if t.done {
		return nil
	}
	t.done = true
	t.restore()
	return nil
}

func (t *stubTx) restore() {
	t.conn.state.moot.Lock()
	defer t.conn.state.moot.Unlock()

	t.conn.state.tables = t.tables
	t.conn.state.migrations = t.migrations
}

func (c *stubConn) Ping(ctx context.Context) error { return nil }

func (c *stubConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	return c.exec(query, args)
}

func (c *stubConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	return c.query(query, args)
}

var (
	createTableExp = regexp.MustCompile(`(?i)CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?["']?([A-Za-z_][A-Za-z0-9_]*)`)
	insertExp      = regexp.MustCompile(`(?i)INSERT\s+INTO\s+["']?([A-Za-z_][A-Za-z0-9_]*)`)
)

func (c *stubConn) exec(query string, args []driver.NamedValue) (driver.Result, error) {
	q := strings.TrimSpace(query)

	c.state.moot.Lock()
	defer c.state.moot.Unlock()

	switch {
	case createTableExp.MatchString(q):
		name := createTableExp.FindStringSubmatch(q)[1]
		c.state.tables[name] = true
		return driver.RowsAffected(0), nil

	case insertExp.MatchString(q):
		table := insertExp.FindStringSubmatch(q)[1]
		if table != "schema_migrations" {
			return nil, fmt.Errorf("stub driver: unexpected insert into %s", table)
		}

		if strings.Contains(c.dsn, "insert_fail") {
			return nil, fmt.Errorf("stub driver: simulated insert failure")
		}

		if len(args) == 0 {
			return nil, fmt.Errorf("stub driver: insert into %s without arguments", table)
		}

		timestamp, ok := args[0].Value.(string)
		if !ok {
			return nil, fmt.Errorf("stub driver: expected string timestamp, got %T", args[0].Value)
		}

		c.state.migrations[timestamp] = true
		return driver.RowsAffected(1), nil
	}

	return nil, fmt.Errorf("stub driver: unsupported exec: %s", q)
}

var (
	existsMigrationExp = regexp.MustCompile(`(?i)SELECT\s+EXISTS\s*\(\s*SELECT\s+1\s+FROM\s+schema_migrations\s+WHERE\s+timestamp\s*=\s*\$1`)
	tableExistsExp     = regexp.MustCompile(`(?i)SELECT\s+name\s+FROM\s+sqlite_master\s+WHERE\s+type\s*=\s*'table'\s+AND\s+name\s*=\s*'([^']+)'`)
)

func (c *stubConn) query(query string, args []driver.NamedValue) (driver.Rows, error) {
	q := strings.TrimSpace(query)

	c.state.moot.Lock()
	defer c.state.moot.Unlock()

	switch {
	case existsMigrationExp.MatchString(q):
		var timestamp string
		if len(args) > 0 {
			timestamp, _ = args[0].Value.(string)
		}

		return &stubRows{
			columns: []string{"exists"},
			rows:    [][]driver.Value{{c.state.migrations[timestamp]}},
		}, nil

	case tableExistsExp.MatchString(q):
		name := tableExistsExp.FindStringSubmatch(q)[1]

		var rows [][]driver.Value
		if c.state.tables[name] {
			rows = append(rows, []driver.Value{name})
		}

		return &stubRows{columns: []string{"name"}, rows: rows}, nil

	case strings.EqualFold(q, "pragma cache_size;"), strings.EqualFold(q, "pragma cache_size"):
		return &stubRows{
			columns: []string{"cache_size"},
			rows:    [][]driver.Value{{c.cacheSize()}},
		}, nil
	}

	return nil, fmt.Errorf("stub driver: unsupported query: %s", q)
}

// cacheSize returns the _cache_size parameter from the connection DSN,
// emulating SQLite's "pragma cache_size" query.
func (c *stubConn) cacheSize() int64 {
	_, rawQuery, ok := strings.Cut(c.dsn, "?")
	if !ok {
		return 0
	}

	values, err := url.ParseQuery(rawQuery)
	if err != nil {
		return 0
	}

	size, _ := strconv.ParseInt(values.Get("_cache_size"), 10, 64)
	return size
}

type stubStmt struct {
	conn  *stubConn
	query string
}

func (s *stubStmt) Close() error  { return nil }
func (s *stubStmt) NumInput() int { return -1 }

func (s *stubStmt) Exec(args []driver.Value) (driver.Result, error) {
	return s.conn.exec(s.query, namedValues(args))
}

func (s *stubStmt) Query(args []driver.Value) (driver.Rows, error) {
	return s.conn.query(s.query, namedValues(args))
}

func namedValues(args []driver.Value) []driver.NamedValue {
	result := make([]driver.NamedValue, len(args))
	for i, value := range args {
		result[i] = driver.NamedValue{Ordinal: i + 1, Value: value}
	}

	return result
}

type stubRows struct {
	columns []string
	rows    [][]driver.Value
	next    int
}

func (r *stubRows) Columns() []string { return r.columns }
func (r *stubRows) Close() error      { return nil }

func (r *stubRows) Next(dest []driver.Value) error {
	if r.next >= len(r.rows) {
		return io.EOF
	}

	copy(dest, r.rows[r.next])
	r.next++

	return nil
}
