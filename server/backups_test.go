package main

import (
	"bytes"
	"database/sql"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

const backupsPath = "/api/settings/backups"

// startMUM starts MUM on a data folder the way the program does.
func startMUM(t *testing.T, dir string) (*App, *Store, func()) {
	t.Helper()
	var start startupBackups
	s, err := OpenPreparedStore(t.Context(), filepath.Join(dir, databaseFile), func(directory string) (err error) {
		start, err = prepareData(t.Context(), directory, false)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.settleStart(t.Context(), start); err != nil {
		t.Fatal(err)
	}
	q, err := NewLogQueue(s, QueueOptions{})
	if err != nil {
		t.Fatal(err)
	}
	a, err := NewApp(s, q, fstest.MapFS{"index.html": {Data: []byte("<html></html>")}})
	if err != nil {
		t.Fatal(err)
	}
	a.startup.getenv = func(string) string { return "" }
	stopped := false
	stop := func() {
		if stopped {
			return
		}
		stopped = true
		a.CloseScheduler()
		a.CloseProvisioning()
		a.CloseCatalogue()
		a.CloseRealtime()
		if err := errors.Join(q.Shutdown(t.Context()), s.Close()); err != nil && t.Context().Err() == nil {
			t.Error(err)
		}
	}
	t.Cleanup(stop)
	return a, s, stop
}

func newMUM(t *testing.T) (*App, *Store, string, string, func()) {
	t.Helper()
	dir := t.TempDir()
	if err := copyMigratedTemplate(filepath.Join(dir, databaseFile)); err != nil {
		t.Fatal(err)
	}
	a, s, stop := startMUM(t, dir)
	owner, _ := bootstrapOwner(t, a)
	return a, s, owner, s.dataDir, stop
}

func backupsNow(t *testing.T, a *App, token string) map[string]any {
	t.Helper()
	w := apiRequest(a, "GET", backupsPath, token, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	return responseData(t, w)
}

// settledBackups waits until nothing is being made or checked.
func settledBackups(t *testing.T, a *App, token string) map[string]any {
	t.Helper()
	for range 500 {
		view := backupsNow(t, a, token)
		restore, _ := view["restore"].(map[string]any)
		if view["making"] == false && (restore == nil || restore["state"] != restoreChecking) {
			return view
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("backups never settled")
	return nil
}

func makeOne(t *testing.T, a *App, token string) string {
	t.Helper()
	if w := apiRequest(a, "POST", backupsPath, token, nil, nil); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	view := settledBackups(t, a, token)
	if view["last_failure"] != nil {
		t.Fatal(view["last_failure"])
	}
	return view["backups"].([]any)[0].(map[string]any)["id"].(string)
}

func backupChange(view map[string]any, changes map[string]any) map[string]any {
	body := maps.Clone(view["settings"].(map[string]any))
	maps.Copy(body, changes)
	return body
}

func upload(a *App, token string, body []byte) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", backupsPath+"/file", bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/octet-stream")
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	return w
}

func readAll(b *backupReader) (map[string][]byte, error) {
	files := map[string][]byte{}
	for {
		name, _, err := b.next()
		if errors.Is(err, io.EOF) {
			return files, nil
		}
		if err != nil {
			return files, err
		}
		if files[name], err = io.ReadAll(b); err != nil {
			return files, err
		}
	}
}

func TestBackupFileFormat(t *testing.T) {
	random := make([]byte, 3*backupChunk)
	for i := range random {
		random[i] = byte(i * i >> 3)
	}
	header := backupHeader{MadeAt: utcTimestamp(time.Now()), Reason: backupByHand, Version: "dev", Instance: "abc"}
	right, wrong := bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32)
	for _, locked := range []bool{false, true} {
		h := header
		if locked {
			h.Lock = &backupLock{Salt: make([]byte, 16), Memory: 64, Time: 1, Threads: 1}
		}
		var out bytes.Buffer
		w, err := newBackupWriter(&out, h, right)
		if err != nil {
			t.Fatal(err)
		}
		for name, body := range map[string][]byte{"a": random, "empty": {}} {
			if err := w.add(name, int64(len(body)), bytes.NewReader(body)); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		open := func(body, key []byte) (map[string][]byte, error) {
			b, err := readBackup(bytes.NewReader(body), func(*backupLock) []byte { return key })
			if err != nil {
				return nil, err
			}
			return readAll(b)
		}
		whole := out.Bytes()
		files, err := open(whole, right)
		if err != nil || len(files) != 2 || !bytes.Equal(files["a"], random) {
			t.Fatal(locked, err, len(files))
		}
		if locked {
			if _, err := open(whole, wrong); !errors.Is(err, errBackupPassword) {
				t.Fatal("a wrong password", err)
			}
			if bytes.Contains(whole, []byte("empty")) {
				t.Fatal("a name can be read without the password")
			}
		}
		// Whatever byte is changed or missing, the file isn't taken as whole.
		for at := len(whole) - 1; at > len(backupMagic); at -= 1 + len(whole)/60 {
			changed := bytes.Clone(whole)
			changed[at] ^= 1
			if got, err := open(changed, right); err == nil && (locked || !bytes.Equal(got["a"], random)) {
				t.Fatal("changed at", at, locked)
			}
			if _, err := open(whole[:at], right); err == nil {
				t.Fatal("cut at", at, locked)
			}
		}
	}
}

// Chunks that end exactly where the content does are read back too.
func TestSealedChunkSizes(t *testing.T) {
	lock := &backupLock{Salt: make([]byte, 16), FileSalt: make([]byte, 32)}
	for _, size := range []int{0, 1, backupChunk - 1, backupChunk, backupChunk + 1, 2 * backupChunk} {
		aead, err := backupCipher(make([]byte, 32), lock)
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		w := &sealedWriter{w: &out, aead: aead, plain: make([]byte, 0, backupChunk)}
		body := bytes.Repeat([]byte("x"), size)
		if _, err := w.Write(body); err != nil || w.Close() != nil {
			t.Fatal(err)
		}
		r := newSealedReader(&out, aead, nil)
		if got, err := io.ReadAll(r); err != nil || !bytes.Equal(got, body) {
			t.Fatal(size, len(got), err)
		}
	}
}

func TestBackupAndRestore(t *testing.T) {
	a, s, owner, dir, stop := newMUM(t)
	picture := filepath.Join(dir, diskCacheDir, "one", "picture.jpg")
	write := func(path, body string) {
		t.Helper()
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte(body), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(dir, "plex.key"), "the plex key of then")
	write(filepath.Join(dir, runtimeConfigFile), `{}`)
	write(picture, "then")
	activityExec(t, s, "INSERT INTO settings(key,value,value_type) VALUES('APP_NAME','Then','string') ON CONFLICT(key) DO UPDATE SET value='Then'")

	// A password protects backups from then on, and pictures are added.
	view := backupsNow(t, a, owner)
	password := "correct horse battery"
	w := apiRequest(a, "PUT", backupsPath, owner, backupChange(view, map[string]any{"pictures": true, "protected": true, "password": password}), nil)
	if w.Code != 200 || responseData(t, w)["settings"].(map[string]any)["protected"] != true {
		t.Fatal(w.Code, w.Body.String())
	}
	id := makeOne(t, a, owner)
	made := backupsNow(t, a, owner)["backups"].([]any)[0].(map[string]any)
	if made["protected"] != true || made["pictures"] != true || made["reason"] != backupByHand {
		t.Fatal(made)
	}
	if _, err := os.Stat(filepath.Join(dir, backupWork)); !os.IsNotExist(err) {
		t.Fatal("the unprotected copy stayed")
	}

	// Things change after the backup.
	activityExec(t, s, "UPDATE settings SET value='Now' WHERE key='APP_NAME'")
	write(filepath.Join(dir, "plex.key"), "the plex key of now")
	write(filepath.Join(dir, runtimeConfigFile), `{"open_browser":false}`)
	write(picture, "now")
	write(filepath.Join(dir, diskCacheDir, "two.jpg"), "now")

	path := backupsPath + "/" + id + "/restore"
	expectCode(t, apiRequest(a, "POST", path, owner, map[string]any{"current_password": "not-the-right-password", "backup_password": password}, nil), 403, "CURRENT_PASSWORD_INVALID")
	expectCode(t, apiRequest(a, "POST", path, owner, map[string]any{"current_password": ownerPassword["current_password"], "backup_password": "something else"}, nil), 403, "BACKUP_PASSWORD_INVALID")
	body := map[string]any{"current_password": ownerPassword["current_password"], "backup_password": password}
	restore := func() {
		t.Helper()
		if w := apiRequest(a, "POST", path, owner, body, nil); w.Code != 202 {
			t.Fatal(w.Code, w.Body.String())
		}
		if got := settledBackups(t, a, owner)["restore"].(map[string]any); got["state"] != restoreReady {
			t.Fatal(got)
		}
	}
	restore()
	expectCode(t, apiRequest(a, "POST", path, owner, body, nil), 409, "RESTORE_BUSY")
	// Cancelling leaves nothing for the next start.
	if w := apiRequest(a, "DELETE", backupsPath+"/restore", owner, nil, nil); w.Code != 200 || responseData(t, w)["restore"] != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	if _, waiting, _ := readPendingRestore(dir); waiting {
		t.Fatal("a cancelled restore waits")
	}
	restore()
	if a.setting(t.Context(), "APP_NAME", "") != "Now" {
		t.Fatal("something changed before MUM restarted")
	}
	stop()

	a, s, stop = startMUM(t, dir)
	if got := a.setting(t.Context(), "APP_NAME", ""); got != "Then" {
		t.Fatal(got)
	}
	for name, want := range map[string]string{"plex.key": "the plex key of then", runtimeConfigFile: `{"open_browser":false}`, filepath.Join(diskCacheDir, "one", "picture.jpg"): "then"} {
		if got, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(got) != want {
			t.Error(name, string(got), err)
		}
	}
	for _, gone := range []string{restoreFolder, filepath.Join(diskCacheDir, "two.jpg")} {
		if _, err := os.Stat(filepath.Join(dir, gone)); !os.IsNotExist(err) {
			t.Error(gone, "is still there")
		}
	}
	if w := apiRequest(a, "GET", backupsPath, owner, nil, nil); w.Code != 401 {
		t.Fatal("someone is still signed in", w.Code)
	}
	if countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='backup.restored'") != 1 {
		t.Fatal("the restore isn't recorded")
	}
	if w := passwordSignIn(a); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	} else {
		owner = responseData(t, w)["access_token"].(string)
	}
	reasons := map[string]int{}
	for _, b := range backupsNow(t, a, owner)["backups"].([]any) {
		reasons[b.(map[string]any)["reason"].(string)]++
	}
	if reasons[backupBeforeRestore] != 1 || reasons[backupByHand] != 1 || reasons[backupBeforeUpdate] != 0 {
		t.Fatal(reasons)
	}
	// The restore isn't done again, and the restored key still makes backups.
	makeOne(t, a, owner)
	stop()
	a, _, _ = startMUM(t, dir)
	if got := a.setting(t.Context(), "APP_NAME", ""); got != "Then" {
		t.Fatal(got)
	}
}

// Each step of putting the files in place can be the last before a power cut.
func TestInterruptedRestoreGoesOn(t *testing.T) {
	a, s, owner, dir, stop := newMUM(t)
	activityExec(t, s, "INSERT INTO settings(key,value,value_type) VALUES('APP_NAME','Then','string') ON CONFLICT(key) DO UPDATE SET value='Then'")
	id := makeOne(t, a, owner)
	activityExec(t, s, "UPDATE settings SET value='Now' WHERE key='APP_NAME'")
	if w := apiRequest(a, "POST", backupsPath+"/"+id+"/restore", owner, ownerPassword, nil); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	settledBackups(t, a, owner)
	stop()
	// Everything is in place, but the database wasn't opened yet.
	pending, waiting, err := readPendingRestore(dir)
	if !waiting || err != nil {
		t.Fatal(err)
	}
	pending.Applying = true
	if err := errors.Join(pending.save(dir), putRestoredFiles(dir), putRestoredFiles(dir)); err != nil {
		t.Fatal(err)
	}
	a, s, _ = startMUM(t, dir)
	if got := a.setting(t.Context(), "APP_NAME", ""); got != "Then" || countRows(t, s, "SELECT count(*) FROM app_sessions") != 0 {
		t.Fatal(got)
	}
	if _, err := os.Stat(filepath.Join(dir, restoreFolder)); !os.IsNotExist(err) {
		t.Fatal("the restore isn't finished")
	}
}

// Without a backup of how things are, a restore isn't started.
func TestRestoreNeedsABackupFirst(t *testing.T) {
	a, s, owner, dir, stop := newMUM(t)
	id := makeOne(t, a, owner)
	activityExec(t, s, "INSERT INTO settings(key,value,value_type) VALUES('APP_NAME','Now','string') ON CONFLICT(key) DO UPDATE SET value='Now'")
	if w := apiRequest(a, "POST", backupsPath+"/"+id+"/restore", owner, ownerPassword, nil); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	settledBackups(t, a, owner)
	activityExec(t, s, "UPDATE backup_settings SET folder=?", filepath.Join(dir, "not connected"))
	stop()
	a, s, _ = startMUM(t, dir)
	if got := a.setting(t.Context(), "APP_NAME", ""); got != "Now" {
		t.Fatal(got)
	}
	failure := backupsNow(t, a, owner)["last_failure"].(map[string]any)
	if failure["reason"] != backupBeforeRestore || failure["problem"] != backupNoFolder || len(notices(t, a, owner, noticeBackupFailed)) != 1 {
		t.Fatal(failure)
	}
	if _, err := os.Stat(filepath.Join(dir, restoreFolder)); !os.IsNotExist(err) {
		t.Fatal("the restore still waits")
	}
}

func TestPlansDontEndRightAfterARestore(t *testing.T) {
	a, s, owner, user, _, _ := planMemberSetup(t)
	addMember(t, a, owner, user, memberPlan(t, a, s, owner, nil, monthly))
	activityExec(t, s, "UPDATE plan_members SET started_at='2026-01-01T00:00:00Z',ends_at='2026-02-01T00:00:00Z',grace_ends_at='2026-02-04T00:00:00Z'")
	if err := errors.Join(os.Mkdir(filepath.Join(s.dataDir, restoreFolder), 0o700), pendingRestore{MadeAt: "2026-01-20T00:00:00Z", Applying: true}.save(s.dataDir)); err != nil {
		t.Fatal(err)
	}
	if err := s.settleStart(t.Context(), startupBackups{}); err != nil {
		t.Fatal(err)
	}
	checkEndings(t, a)
	if countRows(t, s, "SELECT count(*) FROM plan_members WHERE held_at IS NOT NULL AND ended_at IS NULL AND ending_at IS NULL") != 1 || countNotices(t, s, noticeEndingsHeld, "administrators") != 1 {
		t.Fatal("the plan wasn't held")
	}
}

func TestBackupBeforeAnUpdate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, databaseFile)
	databaseBefore(t, path, "140", `
INSERT INTO identities(uuid,kind) VALUES('owner-1','owner');
INSERT INTO user_accounts(uuid,kind,local_username,password_hash,created_at,updated_at) VALUES('owner-1','owner','owner','h','2026','2026');
INSERT INTO admin_notifications(id,notification_type,audience,recipient_uuid,subject_uuid,occurred_at) VALUES(41,'ADMIN_ACCESS_STARTED','recipient','owner-1','owner-1','2026-12-01T00:00:00Z');
INSERT INTO admin_notification_receipts(notification_id,user_uuid,is_read) VALUES(41,'owner-1',1);
INSERT INTO device_notices(notification_id) VALUES(41);
`)
	_, s, stop := startMUM(t, dir)
	backups, err := listBackups(filepath.Join(dir, backupFolder))
	if err != nil || len(backups) != 1 || backups[0].Header.Reason != backupBeforeUpdate || !strings.HasPrefix(backups[0].Header.Migration, "139_") {
		t.Fatal(backups, err)
	}
	// The new kind of notice keeps earlier ones with everything about them.
	for _, query := range []string{"SELECT count(*) FROM admin_notifications WHERE id=41 AND occurred_at='2026-12-01T00:00:00Z'", "SELECT count(*) FROM admin_notification_receipts WHERE notification_id=41 AND is_read=1", "SELECT count(*) FROM device_notices WHERE notification_id=41"} {
		if countRows(t, s, query) != 1 {
			t.Error(query)
		}
	}
	if err := s.CheckIntegrity(t.Context()); err != nil {
		t.Fatal(err)
	}
	stop()
	_, s, _ = startMUM(t, dir)
	if backups, _ = listBackups(filepath.Join(dir, backupFolder)); len(backups) != 1 {
		t.Fatal("a start without an update made a backup", len(backups))
	}
	var known string
	if err := s.reader.QueryRow("SELECT mum_version FROM backup_settings").Scan(&known); err != nil || known != version {
		t.Fatal(known, err)
	}
}

// A backup that fails doesn't keep MUM from updating and starting.
func TestUpdateGoesOnWithoutABackup(t *testing.T) {
	dir := t.TempDir()
	databaseBefore(t, filepath.Join(dir, databaseFile), "140", "")
	if err := os.WriteFile(filepath.Join(dir, backupFolder), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	_, s, _ := startMUM(t, dir)
	if countRows(t, s, "SELECT count(*) FROM backup_settings WHERE failed_reason='before_update'") != 1 {
		t.Fatal("the failure isn't recorded")
	}
}

func TestOldBackupsAreRemoved(t *testing.T) {
	folder, now := t.TempDir(), time.Now()
	add := func(reason, instance string, days int) string {
		t.Helper()
		at := now.Add(-time.Duration(days) * 24 * time.Hour)
		name, err := freeBackupName(folder, at, reason)
		if err != nil {
			t.Fatal(err)
		}
		file, err := os.Create(filepath.Join(folder, name))
		if err != nil {
			t.Fatal(err)
		}
		w, err := newBackupWriter(file, backupHeader{MadeAt: utcTimestamp(at), Reason: reason, Instance: instance}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(w.Close(), file.Close()); err != nil {
			t.Fatal(err)
		}
		return name
	}
	keep, gone := []string{}, []string{}
	for day := range 5 {
		for _, reason := range []string{backupScheduled, backupBeforeUpdate, backupBeforeRestore} {
			if name := add(reason, "me", day); day < 3 {
				keep = append(keep, name)
			} else {
				gone = append(gone, name)
			}
		}
		keep = append(keep, add(backupByHand, "me", day), add(backupScheduled, "another", day))
	}
	for name, age := range map[string]time.Duration{"mum-old.mumbackup.part": 48 * time.Hour, "mum-new.mumbackup.part": 0, "holiday.jpg": 48 * time.Hour, "mum-broken.mumbackup": 48 * time.Hour} {
		path := filepath.Join(folder, name)
		if err := errors.Join(os.WriteFile(path, []byte("x"), 0o600), os.Chtimes(path, now.Add(-age), now.Add(-age))); err != nil {
			t.Fatal(err)
		}
		if name == "mum-old.mumbackup.part" {
			gone = append(gone, name)
		} else {
			keep = append(keep, name)
		}
	}
	if err := removeOldBackups(folder, backupSettings{Keep: 3, Instance: "me"}, now); err != nil {
		t.Fatal(err)
	}
	for _, name := range keep {
		if _, err := os.Stat(filepath.Join(folder, name)); err != nil {
			t.Error(name, "was removed")
		}
	}
	for _, name := range gone {
		if _, err := os.Stat(filepath.Join(folder, name)); !os.IsNotExist(err) {
			t.Error(name, "stayed")
		}
	}
}

func TestScheduledBackups(t *testing.T) {
	a, s, owner, dir, _ := newMUM(t)
	now := time.Now()
	due := func() int {
		t.Helper()
		if err := a.runDueBackup(t.Context(), now); err != nil {
			t.Fatal(err)
		}
		return len(backupsNow(t, a, owner)["backups"].([]any))
	}
	// The first look only plans the next one.
	if due() != 0 || backupsNow(t, a, owner)["next_run_at"] == nil {
		t.Fatal("made too early")
	}
	activityExec(t, s, "UPDATE backup_settings SET next_run_at=?", utcTimestamp(now.Add(-time.Hour)))
	if first, second := due(), due(); first != 1 || second != 1 {
		t.Fatal("not made once")
	}
	next, err := time.Parse(time.RFC3339Nano, backupsNow(t, a, owner)["next_run_at"].(string))
	if err != nil || !next.After(now) || next.In(time.Local).Hour() != 4 {
		t.Fatal(next, err)
	}

	// The owner hears of a failure once, until a backup works again.
	if err := os.RemoveAll(filepath.Join(dir, backupFolder)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, backupFolder), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		activityExec(t, s, "UPDATE backup_settings SET next_run_at=?", utcTimestamp(now.Add(-time.Hour)))
		if err := a.runDueBackup(t.Context(), now); !errors.Is(err, errBackupNotWritable) {
			t.Fatal(err)
		}
	}
	if failure, _ := backupsNow(t, a, owner)["last_failure"].(map[string]any); failure["problem"] != backupNotWritable || len(notices(t, a, owner, noticeBackupFailed)) != 1 {
		t.Fatal(failure)
	}
	if err := os.Remove(filepath.Join(dir, backupFolder)); err != nil {
		t.Fatal(err)
	}
	makeOne(t, a, owner)
	if got := notices(t, a, owner, noticeBackupFailed); len(got) != 1 || got[0]["resolved"] != true {
		t.Fatal(got)
	}

	activityExec(t, s, "UPDATE backup_settings SET automatic=0,next_run_at=?", utcTimestamp(now.Add(-time.Hour)))
	if due() != 1 {
		t.Fatal("made while turned off")
	}
}

func TestNextWeeklyBackupIsOnMonday(t *testing.T) {
	from := time.Date(2026, 12, 28, 5, 0, 0, 0, time.Local) // a Monday, after four
	if got := nextBackup(from, "week", "04:00").In(time.Local); got.Weekday() != time.Monday || got.Day() != 4 || got.Hour() != 4 {
		t.Fatal(got)
	}
	if got := nextBackup(from.Add(-2*time.Hour), "week", "04:00").In(time.Local); got.Day() != 28 {
		t.Fatal(got)
	}
}

func TestBackupSettings(t *testing.T) {
	a, s, owner, dir, _ := newMUM(t)
	put := func(changes map[string]any) *httptest.ResponseRecorder {
		return apiRequest(a, "PUT", backupsPath, owner, backupChange(backupsNow(t, a, owner), changes), nil)
	}
	for name, c := range map[string]struct {
		change map[string]any
		code   string
	}{
		"keep":           {map[string]any{"keep": 5}, "INVALID_SETTINGS"},
		"time":           {map[string]any{"time": "4:00"}, "INVALID_SETTINGS"},
		"short password": {map[string]any{"protected": true, "password": "short"}, "INVALID_BACKUP_PASSWORD"},
		"no password":    {map[string]any{"protected": true}, "INVALID_BACKUP_PASSWORD"},
		"relative":       {map[string]any{"folder": "elsewhere"}, "BACKUP_FOLDER_MISSING"},
		"missing":        {map[string]any{"folder": filepath.Join(dir, "missing")}, "BACKUP_FOLDER_MISSING"},
	} {
		if w := put(c.change); w.Code != 400 || !strings.Contains(w.Body.String(), c.code) {
			t.Error(name, w.Code, w.Body.String())
		}
	}
	stale := backupChange(backupsNow(t, a, owner), nil)
	other := t.TempDir()
	if w := put(map[string]any{"folder": other, "frequency": "week", "keep": 14}); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := apiRequest(a, "PUT", backupsPath, owner, stale, nil); w.Code != 409 {
		t.Fatal("an old page saved over a newer one", w.Code)
	}
	makeOne(t, a, owner)
	if saved, err := listBackups(other); err != nil || len(saved) != 1 {
		t.Fatal(saved, err)
	}
	// Leaving the password out keeps it.
	if w := put(map[string]any{"protected": true, "password": "correct horse battery"}); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := put(map[string]any{"keep": 30}); w.Code != 200 || countRows(t, s, "SELECT count(*) FROM backup_settings WHERE password_key IS NOT NULL") != 1 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := put(map[string]any{"protected": false}); w.Code != 200 || countRows(t, s, "SELECT count(*) FROM backup_settings WHERE password_key IS NULL") != 1 {
		t.Fatal(w.Code, w.Body.String())
	}

	// In Docker the folder is chosen in the compose file.
	a.startup.getenv = func(name string) string { return map[string]string{"MUM_DOCKER": "true"}[name] }
	if location := backupsNow(t, a, owner)["location"].(map[string]any); location["docker"] != true || location["folder"] != filepath.Join(dir, backupFolder) {
		t.Fatal(location)
	}
	expectCode(t, put(map[string]any{"folder": t.TempDir()}), 409, "FOLDER_FIXED")
	if w := put(map[string]any{"folder": filepath.Join(dir, backupFolder)}); w.Code != 200 || countRows(t, s, "SELECT count(*) FROM backup_settings WHERE folder=?", other) != 1 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestBackupDownload(t *testing.T) {
	a, s, owner, dir, _ := newMUM(t)
	id := makeOne(t, a, owner)
	path := backupsPath + "/" + id + "/download"
	expectCode(t, apiRequest(a, "POST", path, owner, map[string]any{"current_password": "not-the-right-password"}, nil), 403, "CURRENT_PASSWORD_INVALID")
	link := func() string {
		t.Helper()
		w := apiRequest(a, "POST", path, owner, ownerPassword, nil)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		return responseData(t, w)["download_url"].(string)
	}
	url := link()
	w := apiRequest(a, "GET", url, "", nil, nil)
	want, err := os.ReadFile(filepath.Join(dir, backupFolder, id))
	if err != nil || w.Code != 200 || !bytes.Equal(w.Body.Bytes(), want) || w.Header().Get("Content-Disposition") != `attachment; filename="`+id+`"` {
		t.Fatal(w.Code, w.Header(), err)
	}
	if backupsNow(t, a, owner)["last_downloaded_at"] == nil {
		t.Fatal("the download isn't noted")
	}
	expectCode(t, apiRequest(a, "GET", url, "", nil, nil), 404, "DOWNLOAD_ENDED")
	url = link()
	activityExec(t, s, "DELETE FROM app_sessions")
	expectCode(t, apiRequest(a, "GET", url, "", nil, nil), 404, "DOWNLOAD_ENDED")
	if got := contentDisposition("a\"b\r\nc\\é.mumbackup"); strings.ContainsAny(got[len(`attachment; filename="`):len(got)-1], "\"\r\n\\é") {
		t.Fatal(got)
	}
}

func TestUploadedBackup(t *testing.T) {
	a, _, owner, dir, _ := newMUM(t)
	id := makeOne(t, a, owner)
	body, err := os.ReadFile(filepath.Join(dir, backupFolder, id))
	if err != nil {
		t.Fatal(err)
	}
	expectCode(t, upload(a, owner, []byte("a holiday picture")), 400, "NOT_A_BACKUP")
	if _, err := os.Stat(a.uploadedPath()); !os.IsNotExist(err) {
		t.Fatal("a refused file stayed")
	}
	w := upload(a, owner, body)
	if file, _ := responseData(t, w)["file"].(map[string]any); w.Code != 201 || file["id"] != uploadedBackup {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := apiRequest(a, "POST", backupsPath+"/file/restore", owner, ownerPassword, nil); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	if view := settledBackups(t, a, owner); view["restore"].(map[string]any)["state"] != restoreReady || view["file"] != nil {
		t.Fatal(view)
	}
	expectCode(t, upload(a, owner, body), 409, "RESTORE_BUSY")
	apiRequest(a, "DELETE", backupsPath+"/restore", owner, nil, nil)

	// A file that starts well but is cut short isn't restored.
	if w := upload(a, owner, body[:len(body)-20]); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := apiRequest(a, "POST", backupsPath+"/file/restore", owner, ownerPassword, nil); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	if restore := settledBackups(t, a, owner)["restore"].(map[string]any); restore["state"] != restoreFailed || restore["problem"] != restoreInvalid {
		t.Fatal(restore)
	}
	if w := apiRequest(a, "DELETE", backupsPath+"/file", owner, nil, nil); w.Code != 200 || responseData(t, w)["file"] != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	expectCode(t, apiRequest(a, "DELETE", backupsPath+"/file", owner, nil, nil), 404, "BACKUP_NOT_FOUND")
}

// craftBackup makes a backup with chosen files, as someone else could.
func craftBackup(t *testing.T, files ...string) *backupReader {
	t.Helper()
	var out bytes.Buffer
	w, err := newBackupWriter(&out, backupHeader{MadeAt: utcTimestamp(time.Now()), Reason: backupByHand}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(files); i += 2 {
		if err := w.add(files[i], int64(len(files[i+1])), strings.NewReader(files[i+1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	b, err := readBackup(&out, nil)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestOnlyKnownFilesAreUnpacked(t *testing.T) {
	template := filepath.Join(t.TempDir(), databaseFile)
	if err := copyMigratedTemplate(template); err != nil {
		t.Fatal(err)
	}
	change := func(statements string) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), databaseFile)
		db, err := sql.Open("sqlite", sqliteDSN(path, false))
		if err != nil {
			t.Fatal(err)
		}
		if err := copyMigratedTemplate(path); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(statements + ";PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
			t.Fatal(err)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	const owner = "INSERT INTO identities(uuid,kind) VALUES('o','owner');INSERT INTO user_accounts(uuid,kind,local_username,password_hash,created_at,updated_at) VALUES('o','owner','owner','h','2026','2026')"
	good := change(owner)
	for name, c := range map[string]struct {
		files []string
		want  error
	}{
		"good":               {[]string{databaseFile, good, "plex.key", "k", diskCacheDir + "/a/b.jpg", "p"}, nil},
		"outside":            {[]string{databaseFile, good, "../evil", "x"}, errBackupInvalid},
		"outside by picture": {[]string{databaseFile, good, diskCacheDir + "/../../evil", "x"}, errBackupInvalid},
		"unknown":            {[]string{databaseFile, good, "mum.exe", "x"}, errBackupInvalid},
		"twice":              {[]string{databaseFile, good, databaseFile, good}, errBackupInvalid},
		"large key":          {[]string{databaseFile, good, "plex.key", strings.Repeat("x", restoreKeyLimit+1)}, errBackupInvalid},
		"no database":        {[]string{"plex.key", "k"}, errBackupInvalid},
		"not a database":     {[]string{databaseFile, strings.Repeat("x", 9000)}, errDatabaseDamaged},
		"no owner":           {[]string{databaseFile, change("SELECT 1")}, errBackupInvalid},
		"newer":              {[]string{databaseFile, change(owner + ";INSERT INTO schema_migrations VALUES('999_later.sql','x','now')")}, errBackupNewer},
	} {
		dir := t.TempDir()
		err := unpackRestore(t.Context(), dir, craftBackup(t, c.files...))
		_, waiting, _ := readPendingRestore(dir)
		if !errors.Is(err, c.want) || waiting != (c.want == nil) {
			t.Error(name, err, waiting)
		}
		if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "evil")); !os.IsNotExist(err) {
			t.Error(name, "wrote outside")
		}
	}
}

// Someone with Make Backups sees the list and makes one, and nothing else.
func TestMakeBackupsPermission(t *testing.T) {
	a, s, owner, _, _ := newMUM(t)
	helper, _ := requestMember(t, a, s, owner, "helper", "make_backups")
	administrator, _ := requestMember(t, a, s, owner, "administrator", "admin")
	id := makeOne(t, a, owner)
	for _, token := range []string{helper, administrator} {
		view := backupsNow(t, a, token)
		if len(view["backups"].([]any)) != 1 || view["location"] != nil || view["settings"] != nil {
			t.Fatal(view)
		}
		for _, c := range [][2]string{{"PUT", ""}, {"POST", "/file"}, {"DELETE", "/" + id}, {"POST", "/" + id + "/download"}, {"POST", "/" + id + "/restore"}, {"DELETE", "/restore"}} {
			if w := apiRequest(a, c[0], backupsPath+c[1], token, ownerPassword, nil); w.Code != http.StatusForbidden {
				t.Error(c, w.Code)
			}
		}
	}
	makeOne(t, a, helper)
	if w := apiRequest(a, "DELETE", backupsPath+"/"+id, owner, nil, nil); w.Code != 200 || len(responseData(t, w)["backups"].([]any)) != 1 {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, outside := range []string{"..%2Fmum.sqlite", "mum.sqlite", "%2E%2E"} {
		if w := apiRequest(a, "DELETE", backupsPath+"/"+outside, owner, nil, nil); w.Code != 404 {
			t.Error(outside, w.Code)
		}
	}
}
