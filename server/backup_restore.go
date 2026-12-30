package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Restoring a backup takes two steps, because MUM can't swap the database it
// is using. While MUM runs, the backup is unpacked beside the data and checked;
// nothing changes yet and it can still be cancelled. The next start makes a
// backup of how things are, puts the unpacked files in place and signs
// everyone out. If that is interrupted, the start after it goes on.

const (
	restoreFolder = "Restore"
	restorePlan   = "restore.json" // written last: the restore is ready
	restoreFiles  = "files"
	restoreUpload = "upload" + backupExtension
	// Limits on what is unpacked besides the database.
	restoreKeyLimit     = 64 << 10
	restorePictureLimit = 64 << 20
)

var errBackupNewer = errors.New("the backup was made by a newer version of MUM")

// pendingRestore is a restore that waits for the next start.
type pendingRestore struct {
	MadeAt  string `json:"made_at"`
	Version string `json:"mum_version"`
	// Applying is set once the present data is backed up: from then on the
	// start only goes forward. Folder is this computer's backup folder, which
	// stays.
	Applying bool   `json:"applying"`
	Folder   string `json:"folder"`
}

func readPendingRestore(dataDir string) (pendingRestore, bool, error) {
	var p pendingRestore
	raw, err := os.ReadFile(filepath.Join(dataDir, restoreFolder, restorePlan))
	if errors.Is(err, fs.ErrNotExist) {
		return p, false, nil
	}
	if err == nil {
		err = json.Unmarshal(raw, &p)
	}
	return p, err == nil, err
}

func (p pendingRestore) save(dataDir string) error {
	encoded, err := json.Marshal(p)
	if err != nil {
		return err
	}
	target := filepath.Join(dataDir, restoreFolder, restorePlan)
	file, err := os.OpenFile(target+".new", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(encoded)
	if err = errors.Join(err, file.Sync(), file.Close()); err != nil {
		return err
	}
	return os.Rename(target+".new", target)
}

// unpackRestore unpacks a backup beside the data, checks it and marks it ready
// for the next start.
func unpackRestore(ctx context.Context, dataDir string, b *backupReader) error {
	files := filepath.Join(dataDir, restoreFolder, restoreFiles)
	if err := os.Remove(filepath.Join(dataDir, restoreFolder, restorePlan)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := errors.Join(os.RemoveAll(files), os.MkdirAll(files, 0o700)); err != nil {
		return err
	}
	root, err := os.OpenRoot(files)
	if err != nil {
		return err
	}
	defer root.Close()
	for {
		name, size, err := b.next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		switch {
		case name == databaseFile:
		case slices.Contains(keyFiles, name) && size <= restoreKeyLimit:
		case name == runtimeConfigFile:
			// How this computer is reached stays as it is, or MUM might not
			// start or open any more. The file is there for a restore by hand.
			continue
		case strings.HasPrefix(name, diskCacheDir+"/") && filepath.IsLocal(filepath.FromSlash(name)) && size <= restorePictureLimit:
			if err := root.MkdirAll(filepath.FromSlash(path.Dir(name)), 0o700); err != nil {
				return err
			}
		default:
			return errBackupInvalid
		}
		if err := unpackFile(ctx, root, filepath.FromSlash(name), b); err != nil {
			return err
		}
	}
	if err := checkRestorable(ctx, filepath.Join(files, databaseFile)); err != nil {
		return err
	}
	return pendingRestore{MadeAt: b.Header.MadeAt, Version: b.Header.Version}.save(dataDir)
}

func unpackFile(ctx context.Context, root *os.Root, name string, content io.Reader) error {
	file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return errBackupInvalid // the same file twice
	}
	if err != nil {
		return err
	}
	_, err = io.Copy(file, contextReader{ctx, content})
	return errors.Join(err, file.Sync(), file.Close())
}

// checkRestorable makes sure this version of MUM can open the database, before
// anything is replaced.
func checkRestorable(ctx context.Context, path string) error {
	if _, err := os.Stat(path); err != nil {
		return errors.Join(errBackupInvalid, err)
	}
	db, err := openDatabaseCopy(path)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := checkDatabase(ctx, db); err != nil {
		return err
	}
	newest, err := newestMigration(ctx, db)
	if err != nil {
		return errors.Join(errBackupInvalid, err)
	}
	if known, err := migrationNames(); err != nil {
		return err
	} else if newest > known[len(known)-1] {
		return errBackupNewer
	}
	if err := (&Store{writer: db}).verifyKnownMigrationHistory(ctx); err != nil {
		return errors.Join(errBackupInvalid, err)
	}
	var owner bool
	if err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM user_accounts WHERE kind='owner')").Scan(&owner); err != nil || !owner {
		return errors.Join(errBackupInvalid, err)
	}
	return nil
}

func migrationNames() ([]string, error) {
	entries, err := migrationFiles.ReadDir("go_migrations")
	if err != nil {
		return nil, err
	}
	names := make([]string, len(entries))
	for i, entry := range entries {
		names[i] = entry.Name()
	}
	return names, nil
}

// startupBackups is what happened to backups before the database was opened.
type startupBackups struct {
	reason, problem string // of a backup that failed
}

// prepareData runs at the start, with the data folder locked and the database
// not open yet: it finishes a restore, or makes a backup when this version is
// about to change the database. A backup that fails doesn't keep MUM from
// starting: the change is made in one step, or not at all. A restore isn't
// started without a backup of how things are.
func prepareData(ctx context.Context, dataDir string, docker bool) (startupBackups, error) {
	if err := os.RemoveAll(filepath.Join(dataDir, backupWork)); err != nil {
		slog.Warn("Could not remove an unfinished backup")
	}
	pending, waiting, err := readPendingRestore(dataDir)
	if err != nil {
		slog.Error("A waiting restore can't be read, so it was dropped")
	}
	if !waiting {
		if err := os.RemoveAll(filepath.Join(dataDir, restoreFolder)); err != nil {
			slog.Warn("Could not remove a leftover restore")
		}
		return backupBeforeMigrating(ctx, dataDir, docker), nil
	}
	if !pending.Applying {
		folder, err := backupPresentData(ctx, dataDir, docker, backupBeforeRestore)
		if err != nil {
			slog.Error("The restore was dropped: MUM couldn't back up how things are first", "problem", backupProblem(err))
			return startupBackups{backupBeforeRestore, backupProblem(err)}, os.RemoveAll(filepath.Join(dataDir, restoreFolder))
		}
		pending.Applying, pending.Folder = true, folder
		if err := pending.save(dataDir); err != nil {
			return startupBackups{}, fmt.Errorf("prepare the restore: %w", err)
		}
	}
	if err := putRestoredFiles(dataDir); err != nil {
		return startupBackups{}, fmt.Errorf("finish the restore (start MUM again to go on): %w", err)
	}
	slog.Info("A backup was restored", "made_at", pending.MadeAt)
	return startupBackups{}, nil
}

// putRestoredFiles replaces the data with the unpacked files. The database
// comes last: once it is in place, the others are too.
func putRestoredFiles(dataDir string) error {
	files := filepath.Join(dataDir, restoreFolder, restoreFiles)
	database := filepath.Join(files, databaseFile)
	if _, err := os.Stat(database); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	// The log of the old database must never be applied to the restored one.
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if err := os.Remove(filepath.Join(dataDir, databaseFile+suffix)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	for _, name := range keyFiles {
		if err := os.Rename(filepath.Join(files, name), filepath.Join(dataDir, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	// Saved pictures belong to the servers of the old database.
	if err := os.RemoveAll(filepath.Join(dataDir, diskCacheDir)); err != nil {
		return err
	}
	if err := os.Rename(filepath.Join(files, diskCacheDir), filepath.Join(dataDir, diskCacheDir)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.Rename(database, filepath.Join(dataDir, databaseFile))
}

// backupBeforeMigrating makes a backup when the database is from an earlier
// version that this one will change.
func backupBeforeMigrating(ctx context.Context, dataDir string, docker bool) startupBackups {
	due, err := migrationsDue(ctx, filepath.Join(dataDir, databaseFile))
	if err == nil && due {
		slog.Info("Making a backup before the database is updated")
		_, err = backupPresentData(ctx, dataDir, docker, backupBeforeUpdate)
	}
	if err != nil {
		slog.Warn("Could not make a backup before the update", "problem", backupProblem(err))
		return startupBackups{backupBeforeUpdate, backupProblem(err)}
	}
	return startupBackups{}
}

// migrationsDue reports whether a database that MUM knows lacks migrations.
// What it doesn't know is for OpenStore to refuse.
func migrationsDue(ctx context.Context, path string) (bool, error) {
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
		return false, nil
	}
	db, err := openPresentData(path)
	if err != nil {
		return false, err
	}
	defer db.Close()
	var known bool
	if err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='schema_migrations')").Scan(&known); err != nil || !known {
		return false, err
	}
	newest, err := newestMigration(ctx, db)
	if err != nil {
		return false, err
	}
	names, err := migrationNames()
	return err == nil && newest != "" && newest < names[len(names)-1], err
}

// openPresentData opens the database before MUM uses it. It may write, so
// SQLite can take in what a stopped MUM left in its log.
func openPresentData(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", strings.Replace(sqliteDSN(path, false), "mode=rwc", "mode=rw", 1))
	if err == nil {
		db.SetMaxOpenConns(1)
	}
	return db, err
}

// backupPresentData makes a backup before the store is open and returns the
// folder the owner chose.
func backupPresentData(ctx context.Context, dataDir string, docker bool, reason string) (string, error) {
	db, err := openPresentData(filepath.Join(dataDir, databaseFile))
	if err != nil {
		return "", err
	}
	defer db.Close()
	settings, err := readBackupSettings(ctx, db)
	if err != nil {
		return "", err
	}
	key, err := (&Store{dataDir: dataDir}).backupKey(settings)
	if err != nil {
		return "", err
	}
	folder := settings.folderIn(dataDir, docker)
	job := backupJob{db: db, dataDir: dataDir, folder: folder, settings: settings, key: key, reason: reason, version: settings.Version, now: time.Now()}
	if _, err := job.run(ctx); err != nil {
		return "", err
	}
	if err := removeOldBackups(folder, settings, time.Now()); err != nil {
		slog.Warn("Could not remove old backups")
	}
	return settings.Folder, nil
}

// settleStart records in the opened database what prepareData did. After a
// restore it signs everyone out and drops what was waiting to be sent when the
// backup was made: it was sent since, or is out of date.
func (s *Store) settleStart(ctx context.Context, start startupBackups) error {
	pending, waiting, err := readPendingRestore(s.dataDir)
	if err != nil {
		return err
	}
	restored := waiting && pending.Applying
	now := time.Now()
	err = s.write(ctx, func(tx *sql.Tx) error {
		if start.problem != "" {
			if err := recordBackup(ctx, tx, start.reason, start.problem, now); err != nil {
				return err
			}
		}
		if restored {
			if err := settleRestore(ctx, tx, pending, now); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, "UPDATE backup_settings SET mum_version=? WHERE singleton=1 AND mum_version<>?", version, version)
		return err
	})
	if err != nil || !restored {
		return err
	}
	return os.RemoveAll(filepath.Join(s.dataDir, restoreFolder))
}

func settleRestore(ctx context.Context, tx *sql.Tx, pending pendingRestore, now time.Time) error {
	at := utcTimestamp(now)
	for _, statement := range []string{
		"DELETE FROM app_sessions", "DELETE FROM sign_in_code_checks", "DELETE FROM authenticator_setups",
		"DELETE FROM notification_deliveries", "DELETE FROM device_deliveries", "DELETE FROM device_notices",
	} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	// The folder is about this computer, not about the backup.
	if _, err := tx.ExecContext(ctx, "UPDATE backup_settings SET folder=?,next_run_at=NULL,revision=revision+1 WHERE singleton=1", pending.Folder); err != nil {
		return err
	}
	// Someone may have paid after the backup was made, so no plan ends by
	// itself on what the backup says: an administrator decides.
	result, err := tx.ExecContext(ctx, `UPDATE plan_members SET held_at=?1,revision=revision+1,updated_at=?1 WHERE ended_at IS NULL AND access_ended_at IS NULL AND ending_at IS NULL AND held_at IS NULL AND end_approved=0 AND by_stripe=0 AND julianday(ends_at)<=julianday(?1)`, at)
	if err != nil {
		return err
	}
	if held, err := result.RowsAffected(); err != nil {
		return err
	} else if held > 0 {
		if err := noticeHeldEndings(ctx, tx, at); err != nil {
			return err
		}
	}
	return auditDetails(ctx, tx, "", "backup.restored", map[string]any{"made_at": pending.MadeAt})
}
