package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	// uploadedBackup names the backup the owner sent as a file.
	uploadedBackup = "file"
	// backupUploadLimit is the largest file taken: the database, and saved
	// pictures if they were added.
	backupUploadLimit = 32 << 30
	backupUploadKeep  = time.Hour // for an uploaded backup that isn't restored
	backupTicketLife  = time.Minute
	// backupStall ends an upload or download that stopped moving.
	backupStall = 2 * time.Minute
)

// How a restore is doing until MUM restarts.
const (
	restoreChecking = "checking"
	restoreReady    = "ready"
	restoreFailed   = "failed"
)

// backupRuntime is what is going on with backups right now.
type backupRuntime struct {
	mu        sync.Mutex
	making    bool
	receiving bool
	file      *savedBackup // sent by the owner, waiting to be restored
	expiry    *time.Timer
	restore   *backupRestore
	tickets   map[string]backupTicket
}

type backupRestore struct {
	State   string  `json:"state"`
	Problem *string `json:"problem"`
	MadeAt  string  `json:"made_at"`
	Version string  `json:"version"`
	cancel  context.CancelFunc
}

// backupTicket lets a browser download one backup, once.
type backupTicket struct {
	name, session string
	expires       time.Time
}

type backupView struct {
	ID        string `json:"id"`
	MadeAt    string `json:"made_at"`
	Reason    string `json:"reason"`
	Version   string `json:"version"`
	Size      int64  `json:"size_bytes"`
	Protected bool   `json:"protected"`
	Pictures  bool   `json:"pictures"`
}

type backupLocation struct {
	Folder   string  `json:"folder"`
	Default  bool    `json:"default"`
	Docker   bool    `json:"docker"`
	SameDisk bool    `json:"same_disk"`
	Problem  *string `json:"problem"`
}

type backupSettingsView struct {
	Automatic bool   `json:"automatic"`
	Frequency string `json:"frequency"`
	Time      string `json:"time"`
	Keep      int    `json:"keep"`
	Pictures  bool   `json:"pictures"`
	Protected bool   `json:"protected"`
	Revision  int64  `json:"revision"`
}

type backupsView struct {
	Backups    []backupView        `json:"backups"`
	Making     bool                `json:"making"`
	Next       *string             `json:"next_run_at"`
	Failure    *backupFailure      `json:"last_failure"`
	Downloaded *string             `json:"last_downloaded_at"`
	File       *backupView         `json:"file"`
	Restore    *backupRestore      `json:"restore"`
	Location   *backupLocation     `json:"location"`
	Settings   *backupSettingsView `json:"settings"`
}

func viewBackup(id string, b savedBackup) backupView {
	return backupView{ID: id, MadeAt: b.Header.MadeAt, Reason: b.Header.Reason, Version: b.Header.Version, Size: b.Size, Protected: b.Header.Lock != nil, Pictures: b.Header.Pictures}
}

func (a *App) backupsInDocker() bool { return inDocker(a.startup.getenv) }
func (a *App) restoreDir() string    { return filepath.Join(a.store.dataDir, restoreFolder) }
func (a *App) uploadedPath() string  { return filepath.Join(a.restoreDir(), restoreUpload) }

// requireBackupOwner admits only the owner: a backup holds everyone's data and
// every key.
func (a *App) requireBackupOwner(w http.ResponseWriter, r *http.Request) (Principal, bool) {
	p, ok := a.principal(w, r)
	if ok && p.Kind != "owner" {
		fail(w, 403, "FORBIDDEN", "Owner permission required")
		return p, false
	}
	return p, ok
}

// backupOwnerAuthority rechecks the owner's session inside a transaction.
func backupOwnerAuthority(ctx context.Context, tx *sql.Tx, actor, access string) error {
	if err := accountPreferenceAuthority(ctx, tx, actor, access); err != nil {
		return err
	}
	var owner bool
	if err := tx.QueryRowContext(ctx, "SELECT kind='owner' FROM user_accounts WHERE uuid=?", actor).Scan(&owner); err != nil {
		return err
	}
	if !owner {
		return ErrForbidden
	}
	return nil
}

// auditBackup records what the owner did, if it is still the owner's session.
func (a *App) auditBackup(r *http.Request, actor, action string, details map[string]any) error {
	return a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := backupOwnerAuthority(r.Context(), tx, actor, bearer(r)); err != nil {
			return err
		}
		return auditDetails(r.Context(), tx, actor, action, details)
	})
}

func (a *App) backupsPage(w http.ResponseWriter, r *http.Request) {
	p, ok := a.require(w, r, "make_backups")
	if ok {
		a.respondBackups(w, r, 200, p)
	}
}

func (a *App) respondBackups(w http.ResponseWriter, r *http.Request, status int, p Principal) {
	settings, err := readBackupSettings(r.Context(), a.store.reader)
	if err != nil {
		domainError(w, err)
		return
	}
	docker := a.backupsInDocker()
	folder := settings.folderIn(a.store.dataDir, docker)
	view := backupsView{Backups: []backupView{}, Failure: settings.Failed, Downloaded: settings.Downloaded}
	if settings.Automatic {
		view.Next = settings.Next
	}
	saved, err := listBackups(folder)
	for _, b := range saved {
		view.Backups = append(view.Backups, viewBackup(b.Name, b))
	}
	b := &a.backups
	b.mu.Lock()
	view.Making = b.making
	if p.Kind == "owner" {
		if b.file != nil {
			file := viewBackup(uploadedBackup, *b.file)
			view.File = &file
		}
		if b.restore != nil {
			restore := *b.restore
			view.Restore = &restore
		}
	}
	b.mu.Unlock()
	if p.Kind == "owner" {
		view.Location = &backupLocation{Folder: folder, Default: folder == filepath.Join(a.store.dataDir, backupFolder), Docker: docker}
		if err == nil {
			view.Location.SameDisk = sameDisk(a.store.dataDir, folder)
		} else if !view.Location.Default || !errors.Is(err, os.ErrNotExist) {
			problem := backupNoFolder
			view.Location.Problem = &problem
		} else {
			// MUM makes its own folder with the first backup.
			view.Location.SameDisk = true
		}
		view.Settings = &backupSettingsView{Automatic: settings.Automatic, Frequency: settings.Frequency, Time: settings.Time, Keep: settings.Keep, Pictures: settings.Pictures, Protected: settings.lock != nil, Revision: settings.Revision}
	}
	respond(w, status, view)
}

// begin takes the only place for making a backup.
func (b *backupRuntime) begin() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.making {
		return false
	}
	b.making = true
	return true
}

func (b *backupRuntime) end() {
	b.mu.Lock()
	b.making = false
	b.mu.Unlock()
}

// makeBackup makes a backup, cleans up old ones and records how it went. The
// caller holds the place for it.
func (a *App) makeBackup(ctx context.Context, reason string) error {
	settings, err := readBackupSettings(ctx, a.store.reader)
	var key []byte
	if err == nil {
		key, err = a.store.backupKey(settings)
	}
	now := time.Now()
	folder := settings.folderIn(a.store.dataDir, a.backupsInDocker())
	var source *sql.DB
	if err == nil {
		source, err = a.store.openCopySource()
	}
	if err == nil {
		job := backupJob{db: source, dataDir: a.store.dataDir, folder: folder, settings: settings, key: key, reason: reason, version: version, now: now}
		_, err = job.run(ctx)
		_ = source.Close()
	}
	if ctx.Err() != nil {
		return ctx.Err() // MUM is stopping, which is no failure
	}
	problem := backupProblem(err)
	if err == nil {
		if cleaned := removeOldBackups(folder, settings, now); cleaned != nil {
			a.logger.Warn("Could not remove old backups")
		}
	} else {
		a.logger.Error("Could not make a backup", "reason", reason, "problem", problem)
	}
	recorded := a.store.write(ctx, func(tx *sql.Tx) error { return recordBackup(ctx, tx, reason, problem, now) })
	return errors.Join(err, recorded)
}

func (a *App) makeBackupNow(w http.ResponseWriter, r *http.Request) {
	p, ok := a.require(w, r, "make_backups")
	if !ok {
		return
	}
	if !a.startBackground(w) {
		return
	}
	if !a.backups.begin() {
		a.provisionWG.Done()
		fail(w, 409, "BACKUP_RUNNING", "MUM is already making a backup")
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := sessionPermission(r.Context(), tx, p.UUID, bearer(r), "make_backups"); err != nil {
			return err
		}
		return auditDetails(r.Context(), tx, p.UUID, "backup.make", map[string]any{})
	})
	if err != nil {
		a.backups.end()
		a.provisionWG.Done()
		domainError(w, err)
		return
	}
	go func() {
		defer a.provisionWG.Done()
		defer a.backups.end()
		_ = a.makeBackup(a.provisionCtx, backupByHand) // it logs and records its own failure
	}()
	a.respondBackups(w, r, 202, p)
}

// runBackupLoop makes the scheduled backups. One that came due while MUM was
// off is made after it starts.
func (a *App) runBackupLoop(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		if err := a.runDueBackup(ctx, time.Now()); err != nil && ctx.Err() == nil {
			a.logger.Warn("A scheduled backup didn't finish", "problem", backupProblem(err))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (a *App) runDueBackup(ctx context.Context, now time.Time) error {
	settings, err := readBackupSettings(ctx, a.store.reader)
	if err != nil || !settings.Automatic {
		return err
	}
	if settings.Next != nil {
		if next, err := time.Parse(time.RFC3339Nano, *settings.Next); err == nil && now.Before(next) {
			return nil
		}
		if !a.backups.begin() {
			return nil // one is being made; the next look tries again
		}
		err = a.makeBackup(ctx, backupScheduled)
		a.backups.end()
		if ctx.Err() != nil {
			return err
		}
	}
	// The settings may have changed meanwhile, so the next time comes from them.
	return errors.Join(err, a.store.write(ctx, func(tx *sql.Tx) error {
		current, err := readBackupSettings(ctx, tx)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE backup_settings SET next_run_at=? WHERE singleton=1", utcTimestamp(nextBackup(time.Now(), current.Frequency, current.Time)))
		return err
	}))
}

// folderProblem reports why backups can't go to a folder, before it is saved.
func (a *App) folderProblem(folder string) error {
	if !filepath.IsAbs(folder) {
		return errBackupNoFolder
	}
	return prepareBackupFolder(a.store.dataDir, folder)
}

func (a *App) saveBackupSettings(w http.ResponseWriter, r *http.Request) {
	p, ok := a.requireBackupOwner(w, r)
	if !ok {
		return
	}
	var input struct {
		Automatic *bool   `json:"automatic"`
		Frequency string  `json:"frequency"`
		Time      string  `json:"time"`
		Keep      int     `json:"keep"`
		Folder    *string `json:"folder"`
		Pictures  *bool   `json:"pictures"`
		Protected *bool   `json:"protected"`
		Password  string  `json:"password"`
		Revision  int64   `json:"revision"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	_, clock := nightlyClock(input.Time)
	if input.Automatic == nil || input.Pictures == nil || input.Protected == nil || input.Frequency != "day" && input.Frequency != "week" || !clock || input.Keep != 3 && input.Keep != 7 && input.Keep != 14 && input.Keep != 30 {
		fail(w, 400, "INVALID_SETTINGS", "Send automatic, frequency, time, keep, pictures and protected")
		return
	}
	if input.Password != "" && (!*input.Protected || utf8.RuneCountInString(input.Password) < 12 || len(input.Password) > 1024) {
		fail(w, 400, "INVALID_BACKUP_PASSWORD", "Use at least 12 characters for the backup password")
		return
	}
	docker := a.backupsInDocker()
	settings, err := readBackupSettings(r.Context(), a.store.reader)
	if err != nil {
		domainError(w, err)
		return
	}
	folder := settings.Folder
	if input.Folder != nil {
		wanted := filepath.Clean(strings.TrimSpace(*input.Folder))
		if strings.TrimSpace(*input.Folder) == "" || wanted == filepath.Join(a.store.dataDir, backupFolder) {
			wanted = ""
		}
		if docker && wanted != "" {
			fail(w, 409, "FOLDER_FIXED", "In Docker, change where the backups folder goes in the compose file")
			return
		}
		if wanted != folder && wanted != "" {
			if err := a.folderProblem(wanted); errors.Is(err, errBackupNoFolder) {
				fail(w, 400, "BACKUP_FOLDER_MISSING", "There is no such folder. Make it first, and enter its full path.")
				return
			} else if err != nil {
				fail(w, 400, "BACKUP_FOLDER_NOT_WRITABLE", "MUM can't save files in this folder")
				return
			}
		}
		if !docker {
			folder = wanted
		}
	}
	if *input.Protected && settings.lock == nil && input.Password == "" {
		fail(w, 400, "INVALID_BACKUP_PASSWORD", "Choose a backup password first")
		return
	}
	var sealed, salt []byte
	var cost string
	if input.Password != "" {
		if !a.passwordAdmission(w, r) {
			return
		}
		sealed, salt, cost, err = a.store.newBackupKey(input.Password)
		<-a.passwordSlots
		if err != nil {
			a.logger.Error("Could not save the backup password's key")
			fail(w, 503, "BACKUP_KEY_MISSING", "MUM can't save the backup password: backup.key is missing from its data folder, or was changed")
			return
		}
	}
	ctx, now := r.Context(), time.Now()
	err = a.store.write(ctx, func(tx *sql.Tx) error {
		if err := backupOwnerAuthority(ctx, tx, p.UUID, bearer(r)); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, "UPDATE backup_settings SET automatic=?,frequency=?,time=?,keep=?,folder=?,pictures=?,next_run_at=?,revision=revision+1 WHERE singleton=1 AND revision=?",
			*input.Automatic, input.Frequency, input.Time, input.Keep, folder, *input.Pictures, utcTimestamp(nextBackup(now, input.Frequency, input.Time)), input.Revision)
		if err != nil {
			return err
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return errors.Join(ErrConflict, err)
		}
		switch {
		case !*input.Protected:
			_, err = tx.ExecContext(ctx, "UPDATE backup_settings SET password_key=NULL,password_salt=NULL,password_cost=NULL WHERE singleton=1")
		case sealed != nil:
			_, err = tx.ExecContext(ctx, "UPDATE backup_settings SET password_key=?,password_salt=?,password_cost=? WHERE singleton=1", sealed, salt, cost)
		}
		if err != nil {
			return err
		}
		return auditDetails(ctx, tx, p.UUID, "settings.backups.save", map[string]any{"automatic": *input.Automatic, "frequency": input.Frequency, "time": input.Time, "keep": input.Keep, "folder": folder, "pictures": *input.Pictures, "protected": *input.Protected, "new_password": sealed != nil})
	})
	if err != nil {
		domainError(w, err)
		return
	}
	a.respondBackups(w, r, 200, p)
}

// backupFile finds a listed backup, or the uploaded one.
func (a *App) backupFile(w http.ResponseWriter, r *http.Request, uploaded bool) (string, savedBackup, bool) {
	id := r.PathValue("backup")
	if id == uploadedBackup && uploaded {
		a.backups.mu.Lock()
		defer a.backups.mu.Unlock()
		if a.backups.file != nil {
			return a.uploadedPath(), *a.backups.file, true
		}
	} else {
		settings, err := readBackupSettings(r.Context(), a.store.reader)
		if err != nil {
			domainError(w, err)
			return "", savedBackup{}, false
		}
		folder := settings.folderIn(a.store.dataDir, a.backupsInDocker())
		if b, found := findBackup(folder, id); found {
			return filepath.Join(folder, b.Name), b, true
		}
	}
	fail(w, 404, "BACKUP_NOT_FOUND", "This backup isn't there any more")
	return "", savedBackup{}, false
}

func (a *App) deleteBackup(w http.ResponseWriter, r *http.Request) {
	p, ok := a.requireBackupOwner(w, r)
	if !ok {
		return
	}
	path, b, ok := a.backupFile(w, r, true)
	if !ok {
		return
	}
	if err := a.auditBackup(r, p.UUID, "backup.delete", map[string]any{"made_at": b.Header.MadeAt, "uploaded": path == a.uploadedPath()}); err != nil {
		domainError(w, err)
		return
	}
	if path == a.uploadedPath() {
		a.backups.mu.Lock()
		a.dropUpload()
		a.backups.mu.Unlock()
	} else if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		a.logger.Error("Could not delete a backup")
		fail(w, 500, "BACKUP_NOT_DELETED", "MUM can't delete files in the backup folder")
		return
	}
	a.respondBackups(w, r, 200, p)
}

// confirmOwnerPassword checks the owner's own password before something that
// reaches everything MUM has. It answers a wrong one. While it holds a place
// for checking passwords, also runs.
func (a *App) confirmOwnerPassword(w http.ResponseWriter, r *http.Request, user, password string, also func() error) bool {
	if !a.passwordAdmission(w, r) {
		return false
	}
	_, err := a.confirmPassword(r, user, password)
	if err == nil && also != nil {
		err = also()
	}
	<-a.passwordSlots
	switch {
	case err == nil:
		return true
	case errors.Is(err, errBackupPassword):
		fail(w, 403, "BACKUP_PASSWORD_INVALID", "That isn't the backup's password")
	case errors.Is(err, errBackupInvalid):
		fail(w, 409, "BACKUP_DAMAGED", "This backup is damaged")
	default:
		authenticatorError(w, err)
	}
	return false
}

func (a *App) startBackupDownload(w http.ResponseWriter, r *http.Request) {
	p, ok := a.requireBackupOwner(w, r)
	if !ok {
		return
	}
	var input struct {
		Password string `json:"current_password"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	_, b, ok := a.backupFile(w, r, false)
	if !ok || !a.confirmOwnerPassword(w, r, p.UUID, input.Password, nil) {
		return
	}
	session, err := a.sessionID(r)
	if err != nil {
		domainError(w, ErrForbidden)
		return
	}
	if err := a.auditBackup(r, p.UUID, "backup.download", map[string]any{"made_at": b.Header.MadeAt}); err != nil {
		domainError(w, err)
		return
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		domainError(w, err)
		return
	}
	ticket, now := hex.EncodeToString(raw), time.Now()
	a.backups.mu.Lock()
	for key, old := range a.backups.tickets {
		if now.After(old.expires) {
			delete(a.backups.tickets, key)
		}
	}
	if a.backups.tickets == nil {
		a.backups.tickets = map[string]backupTicket{}
	}
	a.backups.tickets[ticket] = backupTicket{name: b.Name, session: session, expires: now.Add(backupTicketLife)}
	a.backups.mu.Unlock()
	respond(w, 200, map[string]string{"download_url": "/api/settings/backups/download/" + ticket})
}

// downloadBackup sends a file to the browser, which can't add an access token
// to a download. The ticket works once and only while its session is the
// owner's.
func (a *App) downloadBackup(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("ticket")
	a.backups.mu.Lock()
	ticket, found := a.backups.tickets[key]
	delete(a.backups.tickets, key)
	a.backups.mu.Unlock()
	var owner bool
	if found && time.Now().Before(ticket.expires) {
		if err := a.store.reader.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM app_sessions s JOIN user_accounts u ON u.uuid=s.user_uuid WHERE s.id=? AND s.refresh_expires_at>? AND u.kind='owner' AND u.is_active=1)", ticket.session, utcTimestamp(time.Now())).Scan(&owner); err != nil {
			domainError(w, err)
			return
		}
	}
	if !owner {
		fail(w, 404, "DOWNLOAD_ENDED", "This download link has ended. Start the download again.")
		return
	}
	settings, err := readBackupSettings(r.Context(), a.store.reader)
	if err != nil {
		domainError(w, err)
		return
	}
	folder := settings.folderIn(a.store.dataDir, a.backupsInDocker())
	b, found := findBackup(folder, ticket.name)
	if !found {
		fail(w, 404, "BACKUP_NOT_FOUND", "This backup isn't there any more")
		return
	}
	file, err := os.Open(filepath.Join(folder, b.Name))
	if err != nil {
		fail(w, 404, "BACKUP_NOT_FOUND", "This backup isn't there any more")
		return
	}
	defer file.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.FormatInt(b.Size, 10))
	w.Header().Set("Content-Disposition", contentDisposition(b.Name))
	w.WriteHeader(200)
	control := http.NewResponseController(w)
	stop := context.AfterFunc(a.provisionCtx, func() { _ = control.SetWriteDeadline(time.Now()) })
	defer stop()
	sent, err := io.Copy(stallWriter{w, control, a.provisionCtx}, io.LimitReader(file, b.Size))
	if err != nil || sent != b.Size {
		return
	}
	if err := a.store.write(context.WithoutCancel(r.Context()), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE backup_settings SET last_downloaded_at=? WHERE singleton=1", utcTimestamp(time.Now()))
		return err
	}); err != nil {
		a.logger.Warn("Could not note that a backup was downloaded")
	}
}

// contentDisposition names a download. A file someone put in the folder may
// have any name, so what a header can't carry is replaced.
func contentDisposition(name string) string {
	safe := strings.Map(func(c rune) rune {
		if c < ' ' || c > '~' || c == '"' || c == '\\' {
			return '_'
		}
		return c
	}, name)
	return `attachment; filename="` + safe + `"`
}

// stallWriter gives every piece of a long download its own time limit.
type stallWriter struct {
	w       io.Writer
	control *http.ResponseController
	stop    context.Context
}

func (s stallWriter) Write(p []byte) (int, error) {
	if err := s.stop.Err(); err != nil {
		return 0, err
	}
	_ = s.control.SetWriteDeadline(time.Now().Add(backupStall))
	return s.w.Write(p)
}

// stallReader does the same for an upload.
type stallReader struct {
	r       io.Reader
	control *http.ResponseController
	stop    context.Context
}

func (s stallReader) Read(p []byte) (int, error) {
	if err := s.stop.Err(); err != nil {
		return 0, err
	}
	_ = s.control.SetReadDeadline(time.Now().Add(backupStall))
	return s.r.Read(p)
}

// dropUpload deletes the uploaded backup. The lock is held.
func (a *App) dropUpload() {
	b := &a.backups
	if b.expiry != nil {
		b.expiry.Stop()
	}
	b.file, b.expiry = nil, nil
	if err := os.Remove(a.uploadedPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		a.logger.Warn("Could not remove an uploaded backup")
	}
}

func (a *App) uploadBackup(w http.ResponseWriter, r *http.Request) {
	p, ok := a.requireBackupOwner(w, r)
	if !ok {
		return
	}
	if r.Header.Get("Content-Type") != "application/octet-stream" {
		fail(w, 415, "FILE_REQUIRED", "Send the backup as application/octet-stream")
		return
	}
	if r.ContentLength > backupUploadLimit {
		fail(w, 413, "FILE_TOO_LARGE", "The file is larger than MUM can take.")
		return
	}
	if !a.startBackground(w) {
		return
	}
	defer a.provisionWG.Done()
	b := &a.backups
	b.mu.Lock()
	if b.receiving || b.restore != nil && b.restore.State != restoreFailed {
		b.mu.Unlock()
		fail(w, 409, "RESTORE_BUSY", "MUM is already restoring a backup. Cancel that first.")
		return
	}
	b.receiving, b.restore = true, nil
	a.dropUpload()
	b.mu.Unlock()
	saved, err := a.receiveBackup(w, r)
	b.mu.Lock()
	b.receiving = false
	if err != nil {
		a.dropUpload()
	} else {
		b.file = &saved
		var expiry *time.Timer
		expiry = time.AfterFunc(backupUploadKeep, func() {
			b.mu.Lock()
			defer b.mu.Unlock()
			if b.expiry == expiry && (b.restore == nil || b.restore.State == restoreFailed) {
				a.dropUpload()
			}
		})
		b.expiry = expiry
	}
	b.mu.Unlock()
	switch {
	case err == nil:
		a.respondBackups(w, r, 201, p)
	case errors.Is(err, errBackupInvalid):
		fail(w, 400, "NOT_A_BACKUP", "This isn't a backup made by MUM.")
	case errors.Is(err, errUploadTooLarge):
		fail(w, 413, "FILE_TOO_LARGE", "The file is larger than MUM can take.")
	case diskFull(err):
		fail(w, 507, "DISK_FULL", "There isn't enough space in MUM's data folder for this file.")
	default:
		fail(w, 400, "UPLOAD_FAILED", "The file didn't arrive. Try again.")
	}
}

var errUploadTooLarge = errors.New("the file is too large")

func (a *App) receiveBackup(w http.ResponseWriter, r *http.Request) (savedBackup, error) {
	if err := os.MkdirAll(a.restoreDir(), 0o700); err != nil {
		return savedBackup{}, err
	}
	file, err := os.OpenFile(a.uploadedPath(), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return savedBackup{}, err
	}
	control := http.NewResponseController(w)
	stop := context.AfterFunc(a.provisionCtx, func() { _ = control.SetReadDeadline(time.Now()) })
	size, err := io.Copy(file, stallReader{io.LimitReader(r.Body, backupUploadLimit+1), control, a.provisionCtx})
	stop()
	_ = control.SetWriteDeadline(time.Now().Add(time.Minute))
	if err = errors.Join(err, file.Close()); err != nil {
		return savedBackup{}, err
	}
	if size > backupUploadLimit {
		return savedBackup{}, errUploadTooLarge
	}
	return readBackupFile(a.uploadedPath())
}

func (a *App) restoreBackup(w http.ResponseWriter, r *http.Request) {
	p, ok := a.requireBackupOwner(w, r)
	if !ok {
		return
	}
	var input struct {
		Password       string `json:"current_password"`
		BackupPassword string `json:"backup_password"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	path, saved, ok := a.backupFile(w, r, true)
	if !ok {
		return
	}
	var opened *backupReader
	if len(input.BackupPassword) > 1024 || !a.confirmOwnerPassword(w, r, p.UUID, input.Password, func() (err error) {
		opened, err = openBackup(path, func(lock *backupLock) []byte {
			return backupPasswordKey(input.BackupPassword, lock.Salt, argon2Cost{memory: lock.Memory, time: lock.Time, threads: lock.Threads})
		})
		return err
	}) {
		if len(input.BackupPassword) > 1024 {
			fail(w, 403, "BACKUP_PASSWORD_INVALID", "That isn't the backup's password")
		}
		return
	}
	if !a.startBackground(w) {
		opened.Close()
		return
	}
	b := &a.backups
	ctx, cancel := context.WithCancel(a.provisionCtx)
	restore := &backupRestore{State: restoreChecking, MadeAt: saved.Header.MadeAt, Version: saved.Header.Version, cancel: cancel}
	b.mu.Lock()
	busy := b.receiving || b.restore != nil && b.restore.State != restoreFailed
	if !busy {
		b.restore = restore
	}
	b.mu.Unlock()
	var err error
	if !busy {
		err = a.auditBackup(r, p.UUID, "backup.restore", map[string]any{"made_at": saved.Header.MadeAt, "uploaded": path == a.uploadedPath()})
	}
	if busy || err != nil {
		cancel()
		opened.Close()
		a.provisionWG.Done()
		if busy {
			fail(w, 409, "RESTORE_BUSY", "MUM is already restoring a backup. Cancel that first.")
			return
		}
		b.mu.Lock()
		b.restore = nil
		b.mu.Unlock()
		domainError(w, err)
		return
	}
	go func() {
		defer a.provisionWG.Done()
		defer cancel()
		err := unpackRestore(ctx, a.store.dataDir, opened)
		opened.Close()
		a.finishUnpacking(ctx, restore, err)
	}()
	a.respondBackups(w, r, 202, p)
}

func (a *App) finishUnpacking(ctx context.Context, restore *backupRestore, err error) {
	b := &a.backups
	b.mu.Lock()
	defer b.mu.Unlock()
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	if err == nil {
		restore.State = restoreReady
		a.dropUpload() // it is unpacked, so the space can be used
		return
	}
	a.dropUnpacked()
	if ctx.Err() != nil {
		b.restore = nil // cancelled, or MUM is stopping
		return
	}
	problem := backupProblem(err)
	switch {
	case errors.Is(err, errBackupNewer):
		problem = restoreNewer
	case problem == backupCheckFailed:
		problem = restoreInvalid
	}
	restore.State, restore.Problem = restoreFailed, &problem
	a.logger.Warn("A backup can't be restored", "problem", problem)
}

// dropUnpacked removes what a restore unpacked, first the file that would make
// the next start use it.
func (a *App) dropUnpacked() {
	if err := os.Remove(filepath.Join(a.restoreDir(), restorePlan)); err != nil && !errors.Is(err, os.ErrNotExist) {
		a.logger.Error("Could not cancel a restore")
	}
	if err := os.RemoveAll(filepath.Join(a.restoreDir(), restoreFiles)); err != nil {
		a.logger.Warn("Could not remove an unpacked backup")
	}
}

func (a *App) cancelRestore(w http.ResponseWriter, r *http.Request) {
	p, ok := a.requireBackupOwner(w, r)
	if !ok {
		return
	}
	if err := a.auditBackup(r, p.UUID, "backup.restore.cancel", map[string]any{}); err != nil {
		domainError(w, err)
		return
	}
	b := &a.backups
	b.mu.Lock()
	if b.restore != nil {
		if b.restore.State == restoreChecking {
			b.restore.cancel() // its own end removes what it unpacked
		} else {
			a.dropUnpacked()
			b.restore = nil
		}
	}
	b.mu.Unlock()
	a.respondBackups(w, r, 200, p)
}
