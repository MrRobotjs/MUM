package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// Making a backup. SQLite writes a copy of the database as it is at one
// moment, which people using MUM don't notice. The copy, the key files and, if
// wanted, the saved pictures go into one file in the backup folder. The file
// gets its name only after MUM has read it back and found it complete.

const (
	databaseFile = "mum.sqlite"
	// backupWork holds the unprotected copy of the database for a moment. It is
	// in the data folder, never in the backup folder.
	backupWork = "Backup Work"
)

// keyFiles are the keys beside the database. What they protect can't be read
// without them.
var keyFiles = []string{"invitation.key", "plex.key", "authenticator.key", stripeSecret.file, discordBotSecret.file, backupKeySecret.file}

var (
	errBackupNoFolder    = errors.New("the backup folder is missing")
	errBackupNotWritable = errors.New("MUM can't write in the backup folder")
	errDatabaseDamaged   = errors.New("the copy of the database is damaged")
)

func sqliteFull(err error) bool {
	problem, ok := errors.AsType[*sqlite.Error](err)
	return ok && problem.Code()&0xff == sqlite3.SQLITE_FULL
}

// backupJob is one backup to make.
type backupJob struct {
	db       *sql.DB // from openCopySource, or before the store is open
	dataDir  string
	folder   string
	settings backupSettings
	key      []byte // of the backup password, if there is one
	reason   string
	version  string // of the MUM that used the data
	now      time.Time
}

// prepareBackupFolder makes the folder inside the data folder when needed. One
// the owner chose has to be there: it may be a disk that isn't connected.
func prepareBackupFolder(dataDir, folder string) error {
	if folder == filepath.Join(dataDir, backupFolder) {
		if err := os.MkdirAll(folder, 0o700); err != nil {
			return errors.Join(errBackupNotWritable, err)
		}
	}
	info, err := os.Stat(folder)
	if err != nil || !info.IsDir() {
		return errors.Join(errBackupNoFolder, err)
	}
	probe, err := os.CreateTemp(folder, ".mum-write-test-*")
	if err != nil {
		return errors.Join(errBackupNotWritable, err)
	}
	return errors.Join(probe.Close(), os.Remove(probe.Name()))
}

// checkDatabase makes sure that a copy of the database is whole.
func checkDatabase(ctx context.Context, db *sql.DB) error {
	var result string
	if err := db.QueryRowContext(ctx, "PRAGMA integrity_check(1)").Scan(&result); err != nil {
		return errors.Join(errDatabaseDamaged, err)
	}
	if result != "ok" {
		return errDatabaseDamaged
	}
	return nil
}

// openDatabaseCopy opens a copy only to read it.
func openDatabaseCopy(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", sqliteDSN(path, true))
	if err == nil {
		db.SetMaxOpenConns(1)
	}
	return db, err
}

// openCopySource opens MUM's own database to copy it. The connection can't
// change it, but unlike MUM's other readers it may write the copy.
func (s *Store) openCopySource() (*sql.DB, error) {
	db, err := sql.Open("sqlite", strings.Replace(sqliteDSN(s.path, false), "mode=rwc", "mode=ro", 1))
	if err == nil {
		db.SetMaxOpenConns(1)
	}
	return db, err
}

func newestMigration(ctx context.Context, db *sql.DB) (string, error) {
	var newest string
	err := db.QueryRowContext(ctx, "SELECT coalesce(max(version),'') FROM schema_migrations").Scan(&newest)
	return newest, err
}

// snapshotDatabase writes a checked copy of the database and returns its
// newest migration.
func snapshotDatabase(ctx context.Context, db *sql.DB, path string) (string, error) {
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", path); err != nil {
		return "", err
	}
	snapshot, err := openDatabaseCopy(path)
	if err != nil {
		return "", err
	}
	defer snapshot.Close()
	if err := checkDatabase(ctx, snapshot); err != nil {
		return "", err
	}
	return newestMigration(ctx, snapshot)
}

// contextReader ends a long copy when MUM stops.
type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (c contextReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

// packedFile is what went into a backup, to compare when it is read back.
type packedFile struct {
	name string
	size int64
	sum  string
}

// run makes the backup and returns its file name.
func (j backupJob) run(ctx context.Context) (string, error) {
	if err := prepareBackupFolder(j.dataDir, j.folder); err != nil {
		return "", err
	}
	work := filepath.Join(j.dataDir, backupWork)
	if err := errors.Join(os.RemoveAll(work), os.Mkdir(work, 0o700)); err != nil {
		return "", err
	}
	defer os.RemoveAll(work)
	snapshot := filepath.Join(work, databaseFile)
	migration, err := snapshotDatabase(ctx, j.db, snapshot)
	if err != nil {
		return "", err
	}
	header := backupHeader{MadeAt: utcTimestamp(j.now), Reason: j.reason, Version: j.version, Migration: migration, Pictures: j.settings.Pictures, Instance: j.settings.Instance}
	if j.settings.lock != nil {
		lock := *j.settings.lock
		header.Lock = &lock
	}
	name, err := freeBackupName(j.folder, j.now, j.reason)
	if err != nil {
		return "", err
	}
	part := filepath.Join(j.folder, name+".part")
	defer os.Remove(part)
	packed, err := j.write(ctx, part, snapshot, header)
	if err != nil {
		return "", err
	}
	if err := j.verify(ctx, part, packed); err != nil {
		return "", err
	}
	return name, os.Rename(part, filepath.Join(j.folder, name))
}

func (j backupJob) write(ctx context.Context, part, snapshot string, header backupHeader) (packed []packedFile, err error) {
	file, err := os.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, errors.Join(errBackupNotWritable, err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	w, err := newBackupWriter(file, header, j.key)
	if err != nil {
		return nil, err
	}
	add := func(name string, size int64, content io.Reader) error {
		sum := sha256.New()
		if err := w.add(name, size, io.TeeReader(contextReader{ctx, content}, sum)); err != nil {
			return err
		}
		packed = append(packed, packedFile{name, size, digest(sum)})
		return nil
	}
	database, err := os.Open(snapshot)
	if err != nil {
		return nil, err
	}
	defer database.Close()
	info, err := database.Stat()
	if err != nil {
		return nil, err
	}
	if err := add(databaseFile, info.Size(), database); err != nil {
		return nil, err
	}
	// The keys are read after the database: a key made meanwhile only protects
	// what the copy doesn't have yet.
	for _, name := range append(slices.Clone(keyFiles), runtimeConfigFile) {
		body, err := os.ReadFile(filepath.Join(j.dataDir, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if err := add(name, int64(len(body)), bytes.NewReader(body)); err != nil {
			return nil, err
		}
	}
	if j.settings.Pictures {
		if err := j.addPictures(add); err != nil {
			return nil, err
		}
	}
	return packed, errors.Join(w.Close(), file.Sync())
}

// addPictures adds the saved pictures. They come and go while MUM runs, so one
// that is gone is left out.
func (j backupJob) addPictures(add func(string, int64, io.Reader) error) error {
	root := filepath.Join(j.dataDir, diskCacheDir)
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil || !entry.Type().IsRegular() {
			return err
		}
		body, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		inside, err := filepath.Rel(j.dataDir, path)
		if err != nil {
			return err
		}
		return add(filepath.ToSlash(inside), int64(len(body)), bytes.NewReader(body))
	})
}

// verify reads the finished file back and compares it with what went in.
func (j backupJob) verify(ctx context.Context, path string, packed []packedFile) error {
	b, err := openBackup(path, func(*backupLock) []byte { return j.key })
	if err != nil {
		return err
	}
	defer b.Close()
	for i := 0; ; i++ {
		name, size, err := b.next()
		if errors.Is(err, io.EOF) && i == len(packed) {
			return nil
		}
		if err != nil {
			return errors.Join(errBackupInvalid, err)
		}
		sum := sha256.New()
		if _, err := io.Copy(sum, contextReader{ctx, b}); err != nil {
			return err
		}
		if i >= len(packed) || packed[i] != (packedFile{name, size, digest(sum)}) {
			return errBackupInvalid
		}
	}
}

func digest(h hash.Hash) string { return fmt.Sprintf("%x", h.Sum(nil)) }

// freeBackupName names a backup after when and why it was made, in the
// server's local time, as people read it in the folder.
func freeBackupName(folder string, now time.Time, reason string) (string, error) {
	base := "mum-" + now.In(time.Local).Format("2006-01-02-150405") + "-" + strings.ReplaceAll(reason, "_", "-")
	for i := 1; i < 100; i++ {
		name := base + backupExtension
		if i > 1 {
			name = fmt.Sprintf("%s-%d%s", base, i, backupExtension)
		}
		if _, err := os.Lstat(filepath.Join(folder, name)); errors.Is(err, fs.ErrNotExist) {
			return name, nil
		} else if err != nil {
			return "", err
		}
	}
	return "", errors.New("no free name for the backup")
}
