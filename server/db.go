package main

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed go_migrations/*.sql
var migrationFiles embed.FS

// Store owns the only writable connection pool. Callers must not open another
// writable handle to this file. Read queries use a separate query-only pool.
type Store struct {
	writer                  *sql.DB
	reader                  *sql.DB
	path                    string
	dataDir                 string
	secretsMu               sync.Mutex
	directoryLock           *dataDirectoryLock
	activitySocketConnected func(int64, time.Time) bool
}

func sqliteDSN(path string, readOnly bool) string {
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path // A Windows drive path in a file URI.
	}
	u := url.URL{Scheme: "file", Path: path}
	q := url.Values{}
	q.Set("mode", "rwc")
	for _, pragma := range []string{"busy_timeout(5000)", "foreign_keys(ON)", "synchronous(NORMAL)"} {
		q.Add("_pragma", pragma)
	}
	if readOnly {
		q.Set("mode", "ro")
		q.Add("_pragma", "query_only(ON)")
		// Each reader has its own cache; keep four readers within 16 MiB.
		q.Add("_pragma", "cache_size(-4000)")
	} else {
		q.Add("_pragma", "cache_size(-8000)")
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// OpenStore opens a disk-backed database and verifies/applies embedded migrations.
// Existing Flask databases are rejected, never upgraded implicitly in place.
func OpenStore(ctx context.Context, path string) (*Store, error) {
	return openStore(ctx, path, false, nil)
}

// OpenPreparedStore is OpenStore that first runs prepare on the data folder,
// while no other MUM can use it and the database isn't open yet.
func OpenPreparedStore(ctx context.Context, path string, prepare func(directory string) error) (*Store, error) {
	return openStore(ctx, path, false, prepare)
}

// Recovery requires an existing fully current Go schema; it never creates or migrates a database.
func OpenRecoveryStore(ctx context.Context, path string) (*Store, error) {
	return openStore(ctx, path, true, nil)
}
func openStore(ctx context.Context, path string, recovery bool, prepare func(directory string) error) (_ *Store, err error) {
	if path == "" || path == ":memory:" {
		return nil, errors.New("a disk-backed database path is required")
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	info, e := os.Lstat(absolute)
	if e == nil && !info.Mode().IsRegular() {
		return nil, errors.New("database must be a regular file, not a link")
	}
	if e != nil && !errors.Is(e, os.ErrNotExist) {
		return nil, e
	}
	if recovery && e != nil {
		return nil, e
	}
	if !recovery {
		if err = os.MkdirAll(filepath.Dir(absolute), 0700); err != nil {
			return nil, err
		}
	}

	directory, err := filepath.EvalSymlinks(filepath.Dir(absolute))
	if err != nil {
		return nil, err
	}
	absolute = filepath.Join(directory, filepath.Base(absolute))
	lock, err := lockDataDirectory(directory)
	if err != nil {
		return nil, err
	}
	if prepare != nil {
		if err = prepare(directory); err != nil {
			lock.Close()
			return nil, err
		}
	}
	dsn := sqliteDSN(absolute, false)
	if recovery {
		dsn = strings.Replace(dsn, "mode=rwc", "mode=rw", 1)
	}
	writer, err := sql.Open("sqlite", dsn)
	if err != nil {
		lock.Close()
		return nil, err
	}
	s := &Store{writer: writer, path: absolute, dataDir: filepath.Dir(absolute), directoryLock: lock}
	defer func() {
		if err != nil {
			_ = s.Close()
		}
	}()
	writer.SetMaxOpenConns(1)
	writer.SetMaxIdleConns(1)
	if err = writer.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("open writer: %w", err)
	}
	// Check before setting persistent WAL mode so legacy source databases are not changed.
	var count, versioned int
	if err = writer.QueryRowContext(ctx, `SELECT count(*), count(CASE WHEN name='schema_migrations' THEN 1 END)
		FROM sqlite_schema WHERE type='table' AND name NOT LIKE 'sqlite_%'`).Scan(&count, &versioned); err != nil {
		return nil, err
	}
	if count > 0 && versioned == 0 {
		return nil, errors.New("unrecognized database: select a new Go application data directory")
	}
	if !recovery && versioned != 0 {
		if err = s.verifyKnownMigrationHistory(ctx); err != nil {
			return nil, err
		}
	}
	if recovery {
		if err = s.verifyCurrentSchema(ctx); err != nil {
			return nil, err
		}
	}
	var journal string
	journalQuery := "PRAGMA journal_mode=WAL"
	if recovery {
		journalQuery = "PRAGMA journal_mode"
	}
	if err = writer.QueryRowContext(ctx, journalQuery).Scan(&journal); err != nil {
		return nil, err
	}
	if !strings.EqualFold(journal, "wal") {
		return nil, fmt.Errorf("SQLite refused WAL mode: %s", journal)
	}
	if !recovery {
		if err = s.migrate(ctx); err != nil {
			return nil, err
		}
	}
	s.reader, err = sql.Open("sqlite", sqliteDSN(absolute, true))
	if err != nil {
		return nil, err
	}
	s.reader.SetMaxOpenConns(4)
	s.reader.SetMaxIdleConns(4)
	// Each reader holds a cache of its own, so those not in use are closed.
	s.reader.SetConnMaxIdleTime(time.Minute)
	if err = s.reader.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("open reader: %w", err)
	}
	return s, nil
}

// Refuse unknown, altered or incomplete histories before changing database settings.
func (s *Store) verifyKnownMigrationHistory(ctx context.Context) error {
	files, err := migrationFiles.ReadDir("go_migrations")
	if err != nil {
		return err
	}
	rows, err := s.writer.QueryContext(ctx, "SELECT version,checksum FROM schema_migrations ORDER BY version")
	if err != nil {
		return fmt.Errorf("unrecognized migration history: %w", err)
	}
	defer rows.Close()
	i := 0
	for rows.Next() {
		var version, checksum string
		if err := rows.Scan(&version, &checksum); err != nil {
			return err
		}
		if i >= len(files) || version != files[i].Name() {
			return fmt.Errorf("database has unsupported migration %q; use a fresh database", version)
		}
		body, err := migrationFiles.ReadFile("go_migrations/" + version)
		if err != nil {
			return err
		}
		if checksum != migrationChecksum(body) {
			return fmt.Errorf("migration %s has changed", version)
		}
		i++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if i == 0 {
		return errors.New("database has no recognized migration history; use a fresh database")
	}
	return nil
}

func (s *Store) Close() error {
	var readErr, writeErr error
	if s.reader != nil {
		readErr = s.reader.Close()
	}
	if s.writer != nil {
		writeErr = s.writer.Close()
	}
	return errors.Join(readErr, writeErr, s.directoryLock.Close())
}

func (s *Store) write(ctx context.Context, action func(*sql.Tx) error) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := action(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// rebuildMigrations rebuild tables others point at. Each runs in a transaction
// of its own, as the ones around them rely on foreign keys being enforced.
var rebuildMigrations = []string{"095_lidarr_apps.sql", "100_album_requests.sql"}

// migrate applies the migrations this database doesn't have yet.
func (s *Store) migrate(ctx context.Context) error {
	files, err := migrationNames()
	if err != nil {
		return err
	}
	// This is the only startup connection.
	conn, err := s.writer.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	var versioned, applied int
	if err = conn.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_schema WHERE type='table' AND name='schema_migrations'`).Scan(&versioned); err != nil {
		return err
	}
	last := ""
	if versioned != 0 {
		if err = conn.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE version='005_tofa.sql'),coalesce(max(version),'') FROM schema_migrations`).Scan(&applied, &last); err != nil {
			return err
		}
	}
	for i, rebuild := range rebuildMigrations {
		at := slices.Index(files, rebuild)
		if at < 0 {
			return fmt.Errorf("migration %s is missing", rebuild)
		}
		// The first migrations rebuild tables too, on a database without them.
		if err := migrateThrough(ctx, conn, files, at, i == 0 && applied == 0); err != nil {
			return err
		}
		if last < rebuild {
			if err := migrateThrough(ctx, conn, files, at+1, true); err != nil {
				return err
			}
		}
	}
	return migrateThrough(ctx, conn, files, len(files), false)
}

// migrateThrough applies the missing migrations among the first count files in
// one transaction, after checking the whole history. SQLite requires foreign
// keys to be disabled outside the transaction while rebuilding a referenced
// table: rebuild does that, checks the complete graph before commit and
// restores enforcement before release.
func migrateThrough(ctx context.Context, conn *sql.Conn, files []string, count int, rebuild bool) (result error) {
	if rebuild {
		if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys=OFF`); err != nil {
			return err
		}
		defer func() {
			cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_, e := conn.ExecContext(cleanup, `PRAGMA foreign_keys=ON`)
			result = errors.Join(result, e)
		}()
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version TEXT PRIMARY KEY, checksum TEXT NOT NULL, applied_at TEXT NOT NULL)`); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, "SELECT version, checksum FROM schema_migrations ORDER BY version")
	if err != nil {
		return err
	}
	applied := make(map[string]string)
	for rows.Next() {
		var version, checksum string
		if err := rows.Scan(&version, &checksum); err != nil {
			rows.Close()
			return err
		}
		applied[version] = checksum
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	for version := range applied {
		if !slices.Contains(files, version) {
			return fmt.Errorf("database has unsupported migration %q", version)
		}
	}
	missing := false
	bodies := make([][]byte, len(files))
	for i, file := range files {
		if bodies[i], err = migrationFiles.ReadFile("go_migrations/" + file); err != nil {
			return err
		}
		previous, ok := applied[file]
		if ok && (missing || previous != migrationChecksum(bodies[i])) {
			return fmt.Errorf("migration %s has changed or its history has a gap", file)
		}
		missing = missing || !ok
	}
	for i, file := range files[:count] {
		if _, ok := applied[file]; ok {
			continue
		}
		if _, err := tx.ExecContext(ctx, string(bodies[i])); err != nil {
			return fmt.Errorf("migration %s: %w", file, err)
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO schema_migrations VALUES (?, ?, ?)", file, migrationChecksum(bodies[i]), utcTimestamp(time.Now())); err != nil {
			return err
		}
	}
	if rebuild {
		rows, err := tx.QueryContext(ctx, `PRAGMA foreign_key_check`)
		if err != nil {
			return err
		}
		invalid := rows.Next()
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return err
		}
		if invalid {
			return errors.New("migration violates foreign key integrity")
		}
	}
	return tx.Commit()
}

// Fixed fractional width preserves lexical ordering for newly stored UTC times.
func utcTimestamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000000000Z") }

// CheckIntegrity checks both structural integrity and referential integrity.
func (s *Store) CheckIntegrity(ctx context.Context) error {
	rows, err := s.reader.QueryContext(ctx, "PRAGMA integrity_check")
	if err != nil {
		return err
	}
	for rows.Next() {
		var result string
		if err := rows.Scan(&result); err != nil {
			rows.Close()
			return err
		}
		if result != "ok" {
			rows.Close()
			return fmt.Errorf("integrity check: %s", result)
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	rows, err = s.reader.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return err
	}
	defer rows.Close()
	if rows.Next() {
		return errors.New("foreign key check failed")
	}
	return rows.Err()
}

func (s *Store) verifyCurrentSchema(ctx context.Context) error {
	files, err := migrationFiles.ReadDir("go_migrations")
	if err != nil {
		return err
	}
	rows, err := s.writer.QueryContext(ctx, "SELECT version,checksum FROM schema_migrations ORDER BY version")
	if err != nil {
		return errors.New("recovery requires an existing current Go database")
	}
	defer rows.Close()
	i := 0
	for rows.Next() {
		var version, checksum string
		if err = rows.Scan(&version, &checksum); err != nil {
			return err
		}
		if i >= len(files) || version != files[i].Name() {
			return errors.New("recovery requires the fully current migration history")
		}
		body, e := migrationFiles.ReadFile("go_migrations/" + version)
		if e != nil {
			return e
		}
		if checksum != migrationChecksum(body) {
			return errors.New("recovery refuses a changed migration checksum")
		}
		i++
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if i != len(files) {
		return errors.New("start the normal runtime to apply current migrations before owner recovery")
	}
	return nil
}
