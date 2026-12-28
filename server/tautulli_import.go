package main

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"app/server/providers/plex"
	"app/server/tautulli"
)

// Importing the plays a Tautulli install recorded for a Plex server. It takes
// two steps: a check reads a copy of Tautulli's database, fetched through its
// API or uploaded as a file, and says what an import would do; the import then
// stores it. The API key is used for the one download and never saved, and the
// copy is deleted after the import, when it is discarded, an hour after the
// check, and when MUM starts.
//
// MUM's own recording of a play always wins. A play the Plex import already
// brought in gains Tautulli's details instead of being stored twice.

// tautulliFolder holds the one copy being checked, in the data directory.
const tautulliFolder = "Tautulli Import"

const (
	tautulliReadLimit = 30 * time.Minute // to fetch or receive, and check, a copy
	tautulliKeep      = time.Hour        // a checked copy that isn't imported
)

// tautulliBatch is the number of plays stored per transaction (tests lower it).
var tautulliBatch = 500

type tautulliSummary struct {
	Plays           int     `json:"plays"`
	People          int     `json:"people"`
	UnknownPeople   int     `json:"unknown_people"`
	Oldest          *string `json:"oldest_play"`
	Newest          *string `json:"newest_play"`
	New             int     `json:"new_plays"`
	Updates         int     `json:"updated_plays"`
	AlreadyStored   int     `json:"already_stored"`
	AlreadyRecorded int     `json:"already_recorded"`
	Skipped         int     `json:"skipped"`
	OtherServers    bool    `json:"other_servers"`
}

// tautulliProgress is how far a check is: Tautulli making the copy, the copy
// arriving (in bytes) or MUM going through the plays. Total is 0 while it
// isn't known.
type tautulliProgress struct {
	step        string // waiting, receiving or reading
	done, total int64
}

// tautulliCheck is the check of one copy. Its fields are guarded by the
// board's lock.
type tautulliCheck struct {
	server  int64
	source  string // connection or file
	state   string // reading, ready or failed
	code    string
	summary *tautulliSummary
	path    string
	cancel  context.CancelFunc
	expiry  *time.Timer
	// While it is reading.
	began    time.Time
	progress tautulliProgress
}

// tautulliBoard holds one check at a time: a copy can be large.
type tautulliBoard struct {
	mu    sync.Mutex
	check *tautulliCheck
}

// showStep moves a check to its next step.
func (b *tautulliBoard) showStep(check *tautulliCheck, step string, total int64) {
	b.mu.Lock()
	check.progress = tautulliProgress{step: step, total: total}
	b.mu.Unlock()
}

func (b *tautulliBoard) advance(check *tautulliCheck, by int64) {
	b.mu.Lock()
	check.progress.done += by
	b.mu.Unlock()
}

// tautulliReceiver writes a copy and shows how much of it arrived.
type tautulliReceiver struct {
	board *tautulliBoard
	check *tautulliCheck
	file  *os.File
}

func (r tautulliReceiver) Write(p []byte) (int, error) {
	n, err := r.file.Write(p)
	r.board.advance(r.check, int64(n))
	return n, err
}

func (a *App) tautulliDir() string { return filepath.Join(a.store.dataDir, tautulliFolder) }

// clearTautulliCopies removes copies left by a MUM that stopped.
func (a *App) clearTautulliCopies() {
	if err := os.RemoveAll(a.tautulliDir()); err != nil {
		a.logger.Warn("Could not remove a leftover Tautulli copy")
	}
}

// drop ends a check and deletes its copy. The board's lock is held.
func (b *tautulliBoard) drop() {
	if b.check == nil {
		return
	}
	b.check.cancel()
	if b.check.expiry != nil {
		b.check.expiry.Stop()
	}
	if b.check.path != "" {
		_ = os.Remove(b.check.path) // a reader still using it removes it when it ends
	}
	b.check = nil
}

// tautulliServer admits who may import history and loads an active Plex server.
func (a *App) tautulliServer(w http.ResponseWriter, r *http.Request) (Principal, ManagedServer, bool) {
	actor, ok := a.require(w, r, "import_history")
	if !ok {
		return actor, ManagedServer{}, false
	}
	id, ok := pathID(w, r, "server")
	if !ok {
		return actor, ManagedServer{}, false
	}
	server, err := a.loadServer(r.Context(), id)
	if err != nil {
		domainError(w, err)
		return actor, server, false
	}
	if server.Type != "plex" || !server.EffectiveActive || !server.HasAPIKey {
		fail(w, 409, "HISTORY_UNAVAILABLE", "Tautulli's history can only be imported for an active Plex server.")
		return actor, server, false
	}
	return actor, server, true
}

func (a *App) tautulliStatus(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r, "import_history"); !ok {
		return
	}
	id, ok := pathID(w, r, "server")
	if !ok {
		return
	}
	if _, err := a.loadServer(r.Context(), id); err != nil {
		domainError(w, err)
		return
	}
	a.respondTautulli(w, 200, id)
}

func (a *App) respondTautulli(w http.ResponseWriter, status int, server int64) {
	out := map[string]any{"server_id": server, "state": "none", "source": nil, "error_code": nil, "progress": nil, "summary": nil}
	a.tautulli.mu.Lock()
	if check := a.tautulli.check; check != nil && check.server == server {
		out["state"], out["source"] = check.state, check.source
		if check.code != "" {
			out["error_code"] = check.code
		}
		if check.state == "reading" {
			progress := map[string]any{"step": check.progress.step, "done": check.progress.done, "total": nil, "seconds": int64(time.Since(check.began) / time.Second)}
			if total := check.progress.total; total > 0 {
				progress["done"], progress["total"] = min(check.progress.done, total), total
			}
			out["progress"] = progress
		}
		if check.summary != nil {
			out["summary"] = *check.summary
		}
	}
	a.tautulli.mu.Unlock()
	respond(w, status, out)
}

// startBackground registers work that shutdown waits for, or answers that MUM
// is stopping. The caller ends it with provisionWG.Done.
func (a *App) startBackground(w http.ResponseWriter) bool {
	a.provisionMu.Lock()
	defer a.provisionMu.Unlock()
	if a.provisionClosing {
		fail(w, 503, "SHUTTING_DOWN", "MUM is shutting down")
		return false
	}
	a.provisionWG.Add(1)
	return true
}

// beginTautulliCheck takes the board for a new check, replacing a finished
// one, and opens the file its copy goes into.
func (a *App) beginTautulliCheck(w http.ResponseWriter, server int64, source string) (context.Context, *tautulliCheck, *os.File, bool) {
	a.tautulli.mu.Lock()
	defer a.tautulli.mu.Unlock()
	if current := a.tautulli.check; current != nil && current.state == "reading" {
		fail(w, 409, "TAUTULLI_BUSY", "MUM is already reading a Tautulli history.")
		return nil, nil, nil, false
	}
	a.tautulli.drop()
	file, err := (*os.File)(nil), os.MkdirAll(a.tautulliDir(), 0o700)
	if err == nil {
		file, err = os.CreateTemp(a.tautulliDir(), "copy-*.db")
	}
	if err != nil {
		a.logger.Error("Could not create a file for the Tautulli copy")
		fail(w, 500, "INTERNAL_ERROR", "MUM could not save the copy")
		return nil, nil, nil, false
	}
	ctx, cancel := context.WithTimeout(a.provisionCtx, tautulliReadLimit)
	check := &tautulliCheck{server: server, source: source, state: "reading", path: file.Name(), cancel: cancel, began: time.Now(), progress: tautulliProgress{step: "waiting"}}
	a.tautulli.check = check
	return ctx, check, file, true
}

// finishTautulliCheck records how a check ended. A copy that failed, or whose
// check was discarded meanwhile, is deleted.
func (a *App) finishTautulliCheck(check *tautulliCheck, summary *tautulliSummary, err error) {
	a.tautulli.mu.Lock()
	defer a.tautulli.mu.Unlock()
	check.cancel()
	current := a.tautulli.check == check
	if err != nil || !current {
		_ = os.Remove(check.path)
		check.path = ""
	}
	if !current {
		return
	}
	if err != nil {
		check.state, check.code = "failed", tautulliErrorCode(err)
		return
	}
	check.state, check.summary = "ready", summary
	check.expiry = time.AfterFunc(tautulliKeep, func() {
		a.tautulli.mu.Lock()
		defer a.tautulli.mu.Unlock()
		if a.tautulli.check == check {
			a.tautulli.drop()
		}
	})
}

var (
	errTautulliServer = errors.New("another Plex server")
	errPlexIdentity   = errors.New("the Plex server could not be read")
)

func tautulliErrorCode(err error) string {
	for _, known := range []struct {
		err  error
		code string
	}{
		{tautulli.ErrUnreachable, "tautulli_unreachable"}, {tautulli.ErrKeyRefused, "key_refused"}, {tautulli.ErrNoDownload, "no_download"}, {tautulli.ErrTooLarge, "too_large"},
		{tautulli.ErrNotTautulli, "not_tautulli"}, {tautulli.ErrStorage, "not_saved"}, {errTautulliServer, "other_server"}, {errPlexIdentity, "server_read_failed"},
		{context.DeadlineExceeded, "timed_out"}, {context.Canceled, "shutdown"},
	} {
		if errors.Is(err, known.err) {
			return known.code
		}
	}
	return "check_failed"
}

func (a *App) connectTautulli(w http.ResponseWriter, r *http.Request) {
	_, server, ok := a.tautulliServer(w, r)
	if !ok {
		return
	}
	var input struct {
		Address string `json:"address"`
		Key     string `json:"api_key"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	address, key := strings.TrimRight(strings.TrimSpace(input.Address), "/"), strings.TrimSpace(input.Key)
	if tautulli.ValidConnection(address, key) != nil {
		fail(w, 400, "INVALID_TAUTULLI", "Enter Tautulli's address, starting with http:// or https://, and its API key.")
		return
	}
	if !a.startBackground(w) {
		return
	}
	ctx, check, file, ok := a.beginTautulliCheck(w, server.ID, "connection")
	if !ok {
		a.provisionWG.Done()
		return
	}
	go func() {
		defer a.provisionWG.Done()
		err := tautulli.Download(ctx, a.ProviderHTTP, address, key, tautulliReceiver{&a.tautulli, check, file}, func(size int64) {
			a.tautulli.showStep(check, "receiving", size)
		})
		a.checkTautulliCopy(ctx, server, check, file, err)
	}()
	a.respondTautulli(w, 202, server.ID)
}

func (a *App) uploadTautulli(w http.ResponseWriter, r *http.Request) {
	_, server, ok := a.tautulliServer(w, r)
	if !ok {
		return
	}
	if r.Header.Get("Content-Type") != "application/octet-stream" {
		fail(w, 415, "FILE_REQUIRED", "Send the database file as application/octet-stream")
		return
	}
	if r.ContentLength > tautulli.MaxDatabase {
		fail(w, 413, "FILE_TOO_LARGE", "The database file is larger than MUM can import.")
		return
	}
	if !a.startBackground(w) {
		return
	}
	ctx, check, file, ok := a.beginTautulliCheck(w, server.ID, "file")
	if !ok {
		a.provisionWG.Done()
		return
	}
	// A large file takes longer than other requests may.
	control := http.NewResponseController(w)
	deadline := time.Now().Add(tautulliReadLimit)
	_, _ = control.SetReadDeadline(deadline), control.SetWriteDeadline(deadline.Add(time.Minute))
	// Stopping or discarding ends an upload that is still arriving.
	stop := context.AfterFunc(ctx, func() { _ = control.SetReadDeadline(time.Now()) })
	a.tautulli.showStep(check, "receiving", max(0, r.ContentLength))
	err := tautulli.Save(io.LimitReader(r.Body, tautulli.MaxDatabase+1), tautulliReceiver{&a.tautulli, check, file})
	stop()
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	go func() {
		defer a.provisionWG.Done()
		a.checkTautulliCopy(ctx, server, check, file, err)
	}()
	a.respondTautulli(w, 202, server.ID)
}

// checkTautulliCopy closes the copy once it arrived, or failed to, and checks
// what importing it would do.
func (a *App) checkTautulliCopy(ctx context.Context, server ManagedServer, check *tautulliCheck, file *os.File, err error) {
	if closed := file.Close(); err == nil && closed != nil {
		err = tautulli.ErrStorage
	}
	var summary *tautulliSummary
	if err == nil {
		a.tautulli.showStep(check, "reading", 0)
		err = tautulli.Unpack(ctx, file.Name())
	}
	if err == nil {
		summary, err = a.summarizeTautulli(ctx, server, check, file.Name())
	}
	if err != nil && ctx.Err() != nil {
		err = ctx.Err()
	}
	if err != nil && tautulliErrorCode(err) == "check_failed" {
		a.logger.Error("Checking a Tautulli history failed", "server_id", server.ID, "code", consoleErrorCode(err))
	}
	a.finishTautulliCheck(check, summary, err)
}

func (a *App) summarizeTautulli(ctx context.Context, server ManagedServer, check *tautulliCheck, path string) (*tautulliSummary, error) {
	source, err := tautulli.Open(ctx, path)
	if err != nil {
		return nil, err
	}
	defer source.Close()
	// Rating keys mean something only on the server they came from.
	connection, err := newServerConnection(ProviderConfig{server.Type, server.URL, server.apiKey}, a.ProviderHTTP)
	if err != nil {
		return nil, errPlexIdentity
	}
	reader, ok := connection.module().(interface {
		Identity(context.Context) (plex.Identity, error)
	})
	if !ok {
		return nil, errPlexIdentity
	}
	identity, err := reader.Identity(ctx)
	if err != nil || identity.Machine == "" {
		return nil, errPlexIdentity
	}
	servers, err := source.Servers(ctx)
	if err != nil {
		return nil, err
	}
	summary := &tautulliSummary{}
	found := false
	for _, id := range servers {
		if id == identity.Machine {
			found = true
		} else {
			summary.OtherServers = true
		}
	}
	if !found {
		return nil, errTautulliServer
	}
	total, err := source.Total(ctx)
	if err != nil {
		return nil, err
	}
	a.tautulli.showStep(check, "reading", total)
	tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	people := map[string]bool{} // whether MUM knows them
	var oldest, newest time.Time
	summary.Skipped, err = source.Plays(ctx, time.Now(), func(play tautulli.Play) error {
		match, err := matchTautulliPlay(ctx, tx, server.ID, play)
		if err != nil {
			return err
		}
		summary.Plays++
		a.tautulli.advance(check, 1)
		people[match.account] = match.known
		if oldest.IsZero() || play.Started.Before(oldest) {
			oldest = play.Started
		}
		if play.Started.After(newest) {
			newest = play.Started
		}
		switch match.outcome {
		case tautulliStored:
			summary.AlreadyStored++
		case tautulliRecorded:
			summary.AlreadyRecorded++
		case tautulliUpdates:
			summary.Updates++
		default:
			summary.New++
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	summary.People = len(people)
	for _, known := range people {
		if !known {
			summary.UnknownPeople++
		}
	}
	if summary.Plays > 0 {
		first, last := utcTimestamp(oldest), utcTimestamp(newest)
		summary.Oldest, summary.Newest = &first, &last
	}
	return summary, nil
}

func (a *App) discardTautulli(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r, "import_history"); !ok {
		return
	}
	id, ok := pathID(w, r, "server")
	if !ok {
		return
	}
	if _, err := a.loadServer(r.Context(), id); err != nil {
		domainError(w, err)
		return
	}
	a.tautulli.mu.Lock()
	if a.tautulli.check != nil && a.tautulli.check.server == id {
		a.tautulli.drop()
	}
	a.tautulli.mu.Unlock()
	a.respondTautulli(w, 200, id)
}

func (a *App) importTautulli(w http.ResponseWriter, r *http.Request) {
	actor, server, ok := a.tautulliServer(w, r)
	if !ok || !a.startBackground(w) {
		return
	}
	started := false
	defer func() {
		if !started {
			a.provisionWG.Done()
		}
	}()
	a.tautulli.mu.Lock()
	check := a.tautulli.check
	if check == nil || check.server != server.ID || check.state != "ready" {
		a.tautulli.mu.Unlock()
		fail(w, 409, "TAUTULLI_NOT_CHECKED", "Check the Tautulli history first.")
		return
	}
	// The import takes the copy over: nothing else can discard it.
	check.expiry.Stop()
	a.tautulli.check = nil
	a.tautulli.mu.Unlock()
	now := utcTimestamp(time.Now())
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		return startHistoryRun(r.Context(), tx, actor.UUID, server.ID, "tautulli", now)
	})
	if err != nil {
		a.tautulli.mu.Lock()
		if a.tautulli.check == nil {
			a.tautulli.check = check
			check.expiry.Reset(tautulliKeep)
		} else {
			_ = os.Remove(check.path)
		}
		a.tautulli.mu.Unlock()
		if errors.Is(err, errHistoryRunning) {
			fail(w, 409, "HISTORY_RUNNING", "An import is already running for this server.")
			return
		}
		domainError(w, err)
		return
	}
	started = true
	go func() {
		defer a.provisionWG.Done()
		state, code := a.storeTautulli(a.provisionCtx, server.ID, check.path, check.summary.Plays)
		_ = os.Remove(check.path)
		a.finishHistoryImport(a.provisionCtx, server.ID, state, code)
	}()
	respond(w, 202, map[string]any{"server_id": server.ID, "state": "running", "started_at": now})
}

// storeTautulli stores every play of a copy, a batch at a time, and says how
// it ended.
func (a *App) storeTautulli(ctx context.Context, server int64, path string, total int) (state, code string) {
	source, err := tautulli.Open(ctx, path)
	if err == nil {
		defer source.Close()
		batch := make([]tautulli.Play, 0, tautulliBatch)
		_, err = source.Plays(ctx, time.Now(), func(play tautulli.Play) error {
			batch = append(batch, play)
			if len(batch) < tautulliBatch {
				return nil
			}
			err := a.storeTautulliPlays(ctx, server, total, batch)
			batch = batch[:0]
			return err
		})
		if err == nil {
			err = a.storeTautulliPlays(ctx, server, total, batch)
		}
	}
	switch {
	case err == nil:
		return "completed", ""
	case ctx.Err() != nil:
		return "stopped", "shutdown"
	case errors.Is(err, tautulli.ErrNotTautulli):
		return "failed", "file_unreadable"
	case errors.Is(err, ErrNotFound):
		return "failed", "server_removed"
	}
	return "failed", "store_failed"
}

type tautulliOutcome int

const (
	tautulliNew      tautulliOutcome = iota
	tautulliStored                   // imported from Tautulli before
	tautulliRecorded                 // MUM recorded it itself
	tautulliUpdates                  // imported from Plex: it gains details
)

type tautulliMatch struct {
	outcome tautulliOutcome
	account string
	known   bool
	key     string
	pieces  []tautulli.Piece // those MUM didn't record
	rows    []int64          // the Plex entries it replaces
}

// Servers write a play's entry around its end, and clocks differ a little.
const (
	playMatchBefore = 5 * time.Minute
	playMatchAfter  = 15 * time.Minute
)

// matchTautulliPlay finds what MUM already has of a play. A title matches too,
// because an item added to the library again gets another ID.
func matchTautulliPlay(ctx context.Context, tx *sql.Tx, server int64, play tautulli.Play) (tautulliMatch, error) {
	match := tautulliMatch{account: play.User}
	if play.Owner {
		match.account = plex.OwnerAccountID
	}
	var err error
	if match.account, match.known, err = resolveHistoryAccount(ctx, tx, server, "plex", match.account); err != nil {
		return match, err
	}
	// Tautulli renumbers its rows when histories are merged, so the key is
	// what stays the same.
	match.key = "tautulli:" + utcTimestamp(play.Started) + ":" + match.account + ":" + play.Item
	var stored bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM history_imports WHERE server_id=? AND entry_key=?)", server, match.key).Scan(&stored); err != nil {
		return match, err
	}
	if stored {
		match.outcome = tautulliStored
		return match, nil
	}
	for _, piece := range play.Pieces {
		var recorded bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM service_accounts s JOIN media_activity_history h ON h.service_uuid=s.uuid
		 WHERE s.server_id=? AND s.external_user_id=? AND h.server_id=s.server_id AND h.first_seen_at<=? AND h.last_seen_at>=? AND (h.item_id=? OR h.title=? AND lower(h.media_type)=?))`,
			server, match.account, utcTimestamp(piece.Stop.Add(playMatchBefore)), utcTimestamp(piece.Start.Add(-playMatchBefore)), play.Item, play.Title, play.Type).Scan(&recorded); err != nil {
			return match, err
		}
		if recorded {
			continue
		}
		match.pieces = append(match.pieces, piece)
		// The nearest entry only: a song on repeat has one for every play.
		var row int64
		err := tx.QueryRowContext(ctx, `SELECT rowid FROM history_imports WHERE server_id=? AND account_id=? AND started_at IS NULL AND viewed_at BETWEEN ? AND ?
		 AND (item_id=? OR title=? AND media_type=?) ORDER BY abs(julianday(viewed_at)-julianday(?)) LIMIT 1`,
			server, match.account, utcTimestamp(piece.Start.Add(-playMatchBefore)), utcTimestamp(piece.Stop.Add(playMatchAfter)), play.Item, play.Title, play.Type, utcTimestamp(piece.Stop)).Scan(&row)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return match, err
		}
		if err == nil {
			match.rows = append(match.rows, row)
		}
	}
	switch {
	case len(match.pieces) == 0:
		match.outcome = tautulliRecorded
	case len(match.rows) > 0:
		match.outcome = tautulliUpdates
	}
	return match, nil
}

// importedFromTautulli matches a Plex entry (server, account, time viewed
// twice, item, title, type) to a play already imported from Tautulli.
const importedFromTautulli = `SELECT EXISTS(SELECT 1 FROM history_imports WHERE server_id=? AND account_id=? AND started_at IS NOT NULL
 AND viewed_at<=? AND stopped_at>=? AND (item_id=? OR title=? AND media_type=?))`

func (a *App) storeTautulliPlays(ctx context.Context, server int64, total int, plays []tautulli.Play) error {
	now := utcTimestamp(time.Now())
	return a.store.write(ctx, func(tx *sql.Tx) error {
		var kind string
		if err := tx.QueryRowContext(ctx, "SELECT service_type FROM media_servers WHERE id=?", server).Scan(&kind); errors.Is(err, sql.ErrNoRows) || err == nil && kind != "plex" {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		var added, updated, stored, recorded, unknown int
		for _, play := range plays {
			match, err := matchTautulliPlay(ctx, tx, server, play)
			if err != nil {
				return err
			}
			switch match.outcome {
			case tautulliStored:
				stored++
				continue
			case tautulliRecorded:
				recorded++
				continue
			case tautulliUpdates:
				updated++
			default:
				added++
				if !match.known {
					unknown++
				}
			}
			if err := storeTautulliPlay(ctx, tx, server, play, match, now); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `UPDATE history_import_runs SET total=?,read_count=read_count+?,added=added+?,updated=updated+?,already_stored=already_stored+?,already_recorded=already_recorded+?,unknown_accounts=unknown_accounts+? WHERE server_id=? AND state='running'`,
			total, len(plays), added, updated, stored, recorded, unknown, server)
		return err
	})
}

func storeTautulliPlay(ctx context.Context, tx *sql.Tx, server int64, play tautulli.Play, match tautulliMatch, now string) error {
	first, last := match.pieces[0], match.pieces[len(match.pieces)-1]
	var watched, paused time.Duration
	for _, piece := range match.pieces {
		watched += piece.Watched()
		paused += piece.Paused
	}
	if play.Duration > 0 {
		watched = min(watched, play.Duration)
	}
	poster, path := play.PosterItem, play.Thumb
	if !validPosterReference("plex", poster, path) {
		poster, path = "", ""
	}
	start := utcTimestamp(first.Start)
	seconds := func(d time.Duration) any {
		if d <= 0 {
			return nil
		}
		return int64(d / time.Second)
	}
	values := []any{match.key, start, start, utcTimestamp(last.Stop), utcTimestamp(first.Start.Add(watched + paused)), int64(watched / time.Second), int64(paused / time.Second),
		play.Type, play.Item, play.Parent, play.Section, play.Title, play.Season, play.Show, poster, path, seconds(play.Position), seconds(play.Duration),
		play.Product, play.Player, play.Platform, play.IP, play.Method, activityResolution(play.SourceResolution), activityResolution(play.StreamResolution)}
	if match.outcome == tautulliUpdates {
		// What Plex knew stays where Tautulli has nothing.
		if _, err := tx.ExecContext(ctx, `UPDATE history_imports SET entry_key=?,viewed_at=?,started_at=?,stopped_at=?,playing_until=?,watched_seconds=?,paused_seconds=?,
		 media_type=coalesce(nullif(?,''),media_type),item_id=coalesce(nullif(?,''),item_id),parent_item_id=nullif(?,''),library_id=coalesce(nullif(?,''),library_id),title=coalesce(nullif(?,''),title),
		 parent_title=coalesce(nullif(?,''),parent_title),grandparent_title=coalesce(nullif(?,''),grandparent_title),poster_item=coalesce(nullif(?,''),poster_item),poster_path=coalesce(nullif(?,''),poster_path),
		 position_seconds=?,duration_seconds=?,client=nullif(?,''),device_name=nullif(?,''),platform=nullif(?,''),ip_address=nullif(?,''),play_method=nullif(?,''),source_resolution=nullif(?,''),stream_resolution=nullif(?,'')
		 WHERE rowid=?`, append(values, match.rows[0])...); err != nil {
			return err
		}
		// Plex keeps an entry for each time a play was resumed.
		for _, row := range match.rows[1:] {
			if row == match.rows[0] {
				continue
			}
			if _, err := tx.ExecContext(ctx, "DELETE FROM history_imports WHERE rowid=?", row); err != nil {
				return err
			}
		}
		return nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO history_imports(entry_key,viewed_at,started_at,stopped_at,playing_until,watched_seconds,paused_seconds,media_type,item_id,parent_item_id,library_id,title,parent_title,grandparent_title,
	 poster_item,poster_path,position_seconds,duration_seconds,client,device_name,platform,ip_address,play_method,source_resolution,stream_resolution,server_id,account_id,imported_at)
	 VALUES(?,?,?,?,?,?,?,nullif(?,''),nullif(?,''),nullif(?,''),nullif(?,''),nullif(?,''),nullif(?,''),nullif(?,''),nullif(?,''),nullif(?,''),?,?,nullif(?,''),nullif(?,''),nullif(?,''),nullif(?,''),nullif(?,''),nullif(?,''),nullif(?,''),?,?,?)`,
		append(values, server, match.account, now)...)
	return err
}
