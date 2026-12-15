// Package storage persists local LingQ analytics using the SQLite command line shell.
package storage

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

//go:embed migrations/*.sql import.sql
var scripts embed.FS

// Store is a file-backed SQLite database. Each operation uses its own connection.
type Store struct{ path string }

// Open creates the database if needed and applies pending migrations.
func Open(ctx context.Context, path string) (*Store, error) {
	if path == "" {
		return nil, fmt.Errorf("database path is empty")
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve database path: %w", err)
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, fmt.Errorf("create database directory: %w", err)
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if err = f.Close(); err != nil {
		return nil, fmt.Errorf("close database: %w", err)
	}
	db := &Store{path: path}
	if err = db.migrate(ctx); err != nil {
		return nil, fmt.Errorf("migrate analytics database: %w", err)
	}
	return db, nil
}

func (db *Store) run(ctx context.Context, sql string) (string, error) {
	cmd := exec.CommandContext(ctx, "sqlite3", "-batch", "-bail", "-init", os.DevNull, db.path)
	cmd.Stdin = strings.NewReader(".timeout 5000\nPRAGMA foreign_keys=ON;\n" + sql + "\n")
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		// SQLite parse errors can echo private data from the input.
		if e, ok := err.(*exec.ExitError); ok {
			line, _, _ := strings.Cut(string(e.Stderr), "\n")
			return "", fmt.Errorf("sqlite3: %s: %w", line, err)
		}
		return "", fmt.Errorf("run sqlite3: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

func (db *Store) migrate(ctx context.Context) error {
	files, err := scripts.ReadDir("migrations")
	if err != nil {
		return err
	}
	raw, err := db.run(ctx, "PRAGMA user_version;")
	if err != nil {
		return err
	}
	version, err := strconv.Atoi(raw)
	if err != nil || version < 0 || version > len(files) {
		return fmt.Errorf("unsupported schema version %q", raw)
	}
	if version == len(files) {
		return nil
	}
	var sql strings.Builder
	sql.WriteString("BEGIN IMMEDIATE;\n")
	// Fail safely if another initializer changed the version before we took the lock.
	fmt.Fprintf(&sql, "CREATE TEMP TABLE expected(v INTEGER CHECK(v=%d)); INSERT INTO expected SELECT user_version FROM pragma_user_version;\n", version)
	for i, file := range files {
		if !strings.HasPrefix(file.Name(), fmt.Sprintf("%03d_", i+1)) {
			return fmt.Errorf("unexpected migration %s", file.Name())
		}
		if i < version {
			continue
		}
		body, err := scripts.ReadFile("migrations/" + file.Name())
		if err != nil {
			return err
		}
		sql.Write(body)
		fmt.Fprintf(&sql, "\nPRAGMA user_version=%d;\n", i+1)
	}
	sql.WriteString("COMMIT;")
	_, err = db.run(ctx, sql.String())
	return err
}

// Batch contains one account's observed data. Reuse RunID only for an identical retry.
type Batch struct {
	AccountID    int64
	RunID        string
	ObservedAt   time.Time
	Status       string
	Courses      []Course      `json:",omitempty"`
	Lessons      []Lesson      `json:",omitempty"`
	Transactions []Transaction `json:",omitempty"`
}

// Course describes an owned course as seen at sync time.
type Course struct {
	ID                                             int64
	Language, Title, Visibility, Level, RemoteDate string
}

// Lesson records a cumulative counter. Nil means the view count was unavailable.
type Lesson struct {
	ID, CourseID                  int64
	Title, Visibility, RemoteDate string
	Views                         *int64
}

// Transaction holds a signed point amount in hundredths, independent of cash receipts.
type Transaction struct {
	ID               int64
	OccurredAt, Kind string
	AmountHundredths int64
}

// Import stores a run atomically. Partial and failed runs contribute no observations.
func (db *Store) Import(ctx context.Context, b Batch) error {
	if b.ObservedAt.IsZero() {
		return fmt.Errorf("missing observation time")
	}
	payload, err := json.Marshal(b)
	if err != nil {
		return fmt.Errorf("encode analytics batch: %w", err)
	}
	script, err := scripts.ReadFile("import.sql")
	if err != nil {
		return err
	}
	// JSON escapes control characters. Quote the single SQL literal and keep it off argv.
	input := strings.ReplaceAll(string(payload), "'", "''")
	const stamp = "2006-01-02T15:04:05.000000000Z"
	day := b.ObservedAt.In(time.FixedZone("SGT", 8*60*60)).Format(time.DateOnly)
	sql := fmt.Sprintf(`BEGIN IMMEDIATE;
CREATE TEMP TABLE incoming AS
SELECT payload, payload ->> 'AccountID' AS account_id, payload ->> 'RunID' AS run_id,
       payload ->> 'Status' AS status, '%s' AS observed_at, '%s' AS observation_day,
       '%x' AS payload_hash
FROM (SELECT '%s' AS payload);
%s
COMMIT;`, b.ObservedAt.UTC().Format(stamp), day, sha256.Sum256(payload), input, script)
	_, err = db.run(ctx, sql)
	if err != nil {
		return fmt.Errorf("import analytics batch: %w", err)
	}
	return nil
}
