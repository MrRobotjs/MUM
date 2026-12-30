package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"path/filepath"
	"time"
)

// backupFolder is where backups go unless the owner chose another folder. In
// Docker it is always this one: a disk of its own is mounted there.
const backupFolder = "backups"

// How many backups stay of those MUM makes before an update and before a
// restore. Older ones are deleted; those made by hand never are.
const backupsKeptBefore = 3

const noticeBackupFailed = "BACKUP_FAILED"

// backupKeySecret protects the key made from the backup password, so MUM can
// protect backups without keeping the password.
var backupKeySecret = sealedSecret{"backup.key", []byte("backup.password.v1")}

// Why a backup or a restore didn't work.
const (
	backupDiskFull    = "disk_full"
	backupNoFolder    = "folder_missing"
	backupNotWritable = "folder_not_writable"
	backupCheckFailed = "check_failed"
	backupKeyLost     = "password_key_missing"
	backupOther       = "other"
	restoreNewer      = "newer_version"
	restoreInvalid    = "invalid"
)

type backupSettings struct {
	Automatic bool
	Frequency string // day or week
	Time      string // HH:MM in the server's time zone
	Keep      int
	Folder    string // empty for the one in the data folder
	Pictures  bool
	// How the password's key is made, and the key sealed. Empty without one.
	lock       *backupLock
	sealedKey  []byte
	Instance   string
	Version    string // that last used the database
	Next       *string
	Failed     *backupFailure
	Downloaded *string
	Revision   int64
}

type backupFailure struct {
	At      string `json:"at"`
	Reason  string `json:"reason"`
	Problem string `json:"problem"`
}

// readBackupSettings reads the settings. A database from before backups has
// none, so the usual ones count.
func readBackupSettings(ctx context.Context, db queryRower) (backupSettings, error) {
	s := backupSettings{Automatic: true, Frequency: "day", Time: "04:00", Keep: 7}
	var there bool
	if err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='backup_settings')").Scan(&there); err != nil || !there {
		return s, err
	}
	var salt []byte
	var cost, failedAt, reason, problem sql.NullString
	err := db.QueryRowContext(ctx, `SELECT automatic,frequency,time,keep,folder,pictures,password_key,password_salt,password_cost,instance,mum_version,next_run_at,failed_at,failed_reason,failed_problem,last_downloaded_at,revision FROM backup_settings WHERE singleton=1`).
		Scan(&s.Automatic, &s.Frequency, &s.Time, &s.Keep, &s.Folder, &s.Pictures, &s.sealedKey, &salt, &cost, &s.Instance, &s.Version, &s.Next, &failedAt, &reason, &problem, &s.Downloaded, &s.Revision)
	if err != nil {
		return s, err
	}
	if s.sealedKey != nil {
		s.lock = &backupLock{}
		if err := json.Unmarshal([]byte(cost.String), s.lock); err != nil {
			return s, err
		}
		s.lock.Salt = salt
	}
	if failedAt.Valid {
		s.Failed = &backupFailure{At: failedAt.String, Reason: reason.String, Problem: problem.String}
	}
	return s, nil
}

// folderIn is the folder the backups are in.
func (s backupSettings) folderIn(dataDir string, docker bool) string {
	if s.Folder == "" || docker {
		return filepath.Join(dataDir, backupFolder)
	}
	return s.Folder
}

// newBackupKey makes the key of a new backup password.
func (s *Store) newBackupKey(password string) (sealed, salt []byte, cost string, err error) {
	salt = make([]byte, 16)
	if _, err = rand.Read(salt); err != nil {
		return nil, nil, "", err
	}
	c := backupArgon2
	if sealed, err = s.sealSecret(backupKeySecret, base64.StdEncoding.EncodeToString(backupPasswordKey(password, salt, c))); err != nil {
		return nil, nil, "", err
	}
	encoded, err := json.Marshal(backupLock{Memory: c.memory, Time: c.time, Threads: c.threads})
	return sealed, salt, string(encoded), err
}

// backupKey opens the saved key. It is nil when no password is set.
func (s *Store) backupKey(settings backupSettings) ([]byte, error) {
	if settings.lock == nil {
		return nil, nil
	}
	encoded, err := s.openSecret(backupKeySecret, settings.sealedKey)
	if err != nil {
		return nil, err
	}
	key, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(key) != 32 {
		return nil, errSecretKeyLost
	}
	return key, nil
}

// nextBackup is the next time a backup is due after now, in the server's
// local time.
func nextBackup(now time.Time, frequency, clock string) time.Time {
	next := nextNightly(now, clock)
	for frequency == "week" && next.In(time.Local).Weekday() != time.Monday {
		next = nextNightly(next, clock)
	}
	return next
}

// recordBackup notes how a backup went. A failure of one MUM made by itself
// also tells the owner; the next good one settles that.
func recordBackup(ctx context.Context, tx *sql.Tx, reason, problem string, now time.Time) error {
	at := utcTimestamp(now)
	if problem == "" {
		_, err := tx.ExecContext(ctx, "UPDATE backup_settings SET failed_at=NULL,failed_reason=NULL,failed_problem=NULL WHERE singleton=1")
		if err == nil {
			_, err = tx.ExecContext(ctx, "UPDATE admin_notifications SET resolved=1 WHERE notification_type=? AND resolved=0", noticeBackupFailed)
		}
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE backup_settings SET failed_at=?,failed_reason=?,failed_problem=? WHERE singleton=1", at, reason, problem); err != nil || reason == backupByHand {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM admin_notifications WHERE notification_type=?", noticeBackupFailed); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "INSERT INTO admin_notifications(notification_type,audience,recipient_uuid) SELECT ?,'recipient',uuid FROM user_accounts WHERE kind='owner'", noticeBackupFailed)
	return err
}

// backupProblem names what went wrong for the page.
func backupProblem(err error) string {
	switch {
	case err == nil:
		return ""
	case diskFull(err), sqliteFull(err):
		return backupDiskFull
	case errors.Is(err, errBackupNoFolder):
		return backupNoFolder
	case errors.Is(err, errBackupNotWritable):
		return backupNotWritable
	case errors.Is(err, errSecretKeyLost):
		return backupKeyLost
	case errors.Is(err, errBackupInvalid), errors.Is(err, errBackupPassword), errors.Is(err, errDatabaseDamaged):
		return backupCheckFailed
	}
	return backupOther
}
