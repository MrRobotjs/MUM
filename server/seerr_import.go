package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"app/server/seerr"
)

// Importing requests, issues and blocked titles from Seerr, Overseerr or
// seerr-ng. It takes two steps: a check reads them and says what an import
// would add; the import then stores it. The API key is used for the check and
// never saved. What was read is kept in memory for an hour.
//
// An import has no side effects: nothing is sent to an Arr app and nobody is
// notified. What MUM already has always stays as it is.

const (
	seerrReadLimit = time.Hour // to read everything
	seerrKeep      = time.Hour // a finished check that isn't imported
)

// seerrBatch is the number of entries stored per transaction (tests lower it).
var seerrBatch = 50

// seerrCheck is one check and the import that follows it. Its fields are
// guarded by the board's lock.
type seerrCheck struct {
	state   string // reading, ready, failed or importing
	code    string
	plan    *seerrPlan
	summary *seerrSummary
	cancel  context.CancelFunc
	expiry  *time.Timer
	// While it is reading or importing.
	began       time.Time
	step        string
	done, total int
}

type seerrBoard struct {
	mu    sync.Mutex
	check *seerrCheck
}

func (b *seerrBoard) show(check *seerrCheck, step string, done, total int) {
	b.mu.Lock()
	check.step, check.done, check.total = step, done, total
	b.mu.Unlock()
}

// drop ends a check. The board's lock is held.
func (b *seerrBoard) drop() {
	if b.check == nil {
		return
	}
	b.check.cancel()
	if b.check.expiry != nil {
		b.check.expiry.Stop()
	}
	b.check = nil
}

func (b *seerrBoard) busy() bool {
	return b.check != nil && (b.check.state == "reading" || b.check.state == "importing")
}

type seerrLastImport struct {
	State         string `json:"state"`
	FinishedAt    string `json:"finished_at"`
	Requests      int    `json:"requests"`
	Issues        int    `json:"issues"`
	BlockedTitles int    `json:"blocked_titles"`
	PeopleSkipped int    `json:"people_skipped"`
}

func (a *App) seerrStatus(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r, "administrator"); !ok {
		return
	}
	a.respondSeerr(w, r, 200)
}

func (a *App) respondSeerr(w http.ResponseWriter, r *http.Request, status int) {
	out := map[string]any{"state": "none", "error_code": nil, "progress": nil, "summary": nil, "last_import": nil}
	// The board is read first: an import that ends in between has already
	// saved how it ended.
	a.seerr.mu.Lock()
	if check := a.seerr.check; check != nil {
		out["state"] = check.state
		if check.code != "" {
			out["error_code"] = check.code
		}
		if a.seerr.busy() {
			progress := map[string]any{"step": check.step, "done": check.done, "total": nil, "seconds": int64(time.Since(check.began) / time.Second)}
			if check.total > 0 {
				progress["total"] = check.total
			}
			out["progress"] = progress
		}
		if check.summary != nil && check.state == "ready" {
			out["summary"] = *check.summary
		}
	}
	a.seerr.mu.Unlock()
	var last seerrLastImport
	err := a.store.reader.QueryRowContext(r.Context(), "SELECT state,finished_at,requests,issues,blocked_titles,people_skipped FROM seerr_last_import").
		Scan(&last.State, &last.FinishedAt, &last.Requests, &last.Issues, &last.BlockedTitles, &last.PeopleSkipped)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		domainError(w, err)
		return
	}
	if err == nil {
		out["last_import"] = last
	}
	respond(w, status, out)
}

var seerrErrorCodes = []struct {
	err  error
	code string
}{
	{seerr.ErrUnreachable, "seerr_unreachable"}, {seerr.ErrKeyRefused, "key_refused"}, {seerr.ErrNotSeerr, "not_seerr"}, {seerr.ErrTooLarge, "too_large"},
	{errSeerrTitles, "titles_unavailable"}, {context.DeadlineExceeded, "timed_out"}, {context.Canceled, "shutdown"},
}

func seerrErrorCode(err error) string {
	for _, known := range seerrErrorCodes {
		if errors.Is(err, known.err) {
			return known.code
		}
	}
	return "check_failed"
}

// checkSeerr serves POST /api/admin-requests/seerr-import/check.
func (a *App) checkSeerr(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r, "administrator"); !ok {
		return
	}
	var input struct {
		Address string `json:"address"`
		Key     string `json:"api_key"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	client, err := seerr.New(a.ProviderHTTP, strings.TrimSpace(input.Address), strings.TrimSpace(input.Key))
	if err != nil {
		fail(w, 400, "INVALID_SEERR", "Enter Seerr's address, starting with http:// or https://, and its API key.")
		return
	}
	if !a.startBackground(w) {
		return
	}
	a.seerr.mu.Lock()
	if a.seerr.busy() {
		a.seerr.mu.Unlock()
		a.provisionWG.Done()
		fail(w, 409, "SEERR_BUSY", "MUM is already reading or importing from Seerr.")
		return
	}
	a.seerr.drop()
	ctx, cancel := context.WithTimeout(a.provisionCtx, seerrReadLimit)
	check := &seerrCheck{state: "reading", step: "connecting", cancel: cancel, began: time.Now()}
	a.seerr.check = check
	a.seerr.mu.Unlock()
	go func() {
		defer a.provisionWG.Done()
		plan, summary, err := a.planSeerr(ctx, client, func(step string, done, total int) { a.seerr.show(check, step, done, total) })
		if err != nil && ctx.Err() != nil {
			err = ctx.Err()
		}
		if err != nil && seerrErrorCode(err) == "check_failed" {
			a.logger.Error("Checking Seerr failed", "code", consoleErrorCode(err))
		}
		a.finishSeerrCheck(check, plan, summary, err)
	}()
	a.respondSeerr(w, r, 202)
}

func (a *App) finishSeerrCheck(check *seerrCheck, plan *seerrPlan, summary *seerrSummary, err error) {
	a.seerr.mu.Lock()
	defer a.seerr.mu.Unlock()
	check.cancel()
	if a.seerr.check != check {
		return
	}
	if err != nil {
		check.state, check.code = "failed", seerrErrorCode(err)
		return
	}
	check.state, check.plan, check.summary = "ready", plan, summary
	check.expiry = time.AfterFunc(seerrKeep, func() {
		a.seerr.mu.Lock()
		defer a.seerr.mu.Unlock()
		if a.seerr.check == check && check.state == "ready" {
			a.seerr.drop()
		}
	})
}

// discardSeerr serves DELETE /api/admin-requests/seerr-import. An import that
// has started goes on.
func (a *App) discardSeerr(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r, "administrator"); !ok {
		return
	}
	a.seerr.mu.Lock()
	importing := a.seerr.check != nil && a.seerr.check.state == "importing"
	if !importing {
		a.seerr.drop()
	}
	a.seerr.mu.Unlock()
	if importing {
		fail(w, 409, "SEERR_BUSY", "The import from Seerr has started and can't be stopped.")
		return
	}
	a.respondSeerr(w, r, 200)
}

// startSeerrImport serves POST /api/admin-requests/seerr-import/start.
func (a *App) startSeerrImport(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "administrator")
	if !ok {
		return
	}
	var input struct {
		Requests      bool `json:"requests"`
		Issues        bool `json:"issues"`
		BlockedTitles bool `json:"blocked_titles"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if !input.Requests && !input.Issues && !input.BlockedTitles {
		fail(w, 400, "NOTHING_CHOSEN", "Choose what to import: requests, issues or blocked titles.")
		return
	}
	if !a.startBackground(w) {
		return
	}
	started := false
	defer func() {
		if !started {
			a.provisionWG.Done()
		}
	}()
	a.seerr.mu.Lock()
	check := a.seerr.check
	if check == nil || check.state != "ready" {
		a.seerr.mu.Unlock()
		fail(w, 409, "SEERR_NOT_CHECKED", "Check Seerr first.")
		return
	}
	check.expiry.Stop()
	check.state, check.step, check.done, check.total, check.began = "importing", "importing", 0, 0, time.Now()
	a.seerr.mu.Unlock()
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := requestAdminAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
			return err
		}
		return auditDetails(r.Context(), tx, actor.UUID, "request.seerr_import", map[string]any{"requests": input.Requests, "issues": input.Issues, "blocked_titles": input.BlockedTitles})
	})
	if err != nil {
		a.seerr.mu.Lock()
		check.state = "ready"
		check.expiry.Reset(seerrKeep)
		a.seerr.mu.Unlock()
		domainError(w, err)
		return
	}
	plan := *check.plan
	if !input.Requests {
		plan.requests = nil
	}
	if !input.Issues {
		plan.issues = nil
	}
	if !input.BlockedTitles {
		plan.blocked = nil
	}
	started = true
	go func() {
		defer a.provisionWG.Done()
		last := seerrLastImport{State: "completed", PeopleSkipped: len(check.summary.Skipped)}
		if err := a.storeSeerr(a.provisionCtx, check, plan, &last); err != nil {
			last.State = "failed"
			if a.provisionCtx.Err() != nil {
				last.State = "stopped"
			} else {
				a.logger.Error("Importing from Seerr failed", "code", consoleErrorCode(err))
			}
		}
		a.finishSeerrImport(check, last)
	}()
	a.respondSeerr(w, r, 202)
}

func (a *App) finishSeerrImport(check *seerrCheck, last seerrLastImport) {
	record, cancel := context.WithTimeout(context.WithoutCancel(a.provisionCtx), 5*time.Second)
	defer cancel()
	if err := a.store.write(record, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(record, `INSERT INTO seerr_last_import(singleton,state,finished_at,requests,issues,blocked_titles,people_skipped) VALUES(1,?,?,?,?,?,?)
		 ON CONFLICT(singleton) DO UPDATE SET state=excluded.state,finished_at=excluded.finished_at,requests=excluded.requests,issues=excluded.issues,blocked_titles=excluded.blocked_titles,people_skipped=excluded.people_skipped`,
			last.State, utcTimestamp(time.Now()), last.Requests, last.Issues, last.BlockedTitles, last.PeopleSkipped)
		return err
	}); err != nil {
		a.logger.Warn("The result of the import from Seerr was not saved", "state", last.State)
	}
	a.seerr.mu.Lock()
	defer a.seerr.mu.Unlock()
	if a.seerr.check == check {
		a.seerr.drop()
	}
}

// storeSeerr stores a plan a batch at a time and counts what it added.
func (a *App) storeSeerr(ctx context.Context, check *seerrCheck, plan seerrPlan, last *seerrLastImport) error {
	total, done := len(plan.requests)+len(plan.issues)+len(plan.blocked), 0
	a.seerr.show(check, "importing", 0, total)
	// One transaction for each batch, so other changes get their turn.
	store := func(count int, added *int, one func(tx *sql.Tx, n int, now time.Time) (bool, error)) error {
		for from := 0; from < count; from += seerrBatch {
			to, batch := min(from+seerrBatch, count), 0
			err := a.store.write(ctx, func(tx *sql.Tx) error {
				batch = 0
				now := time.Now()
				for n := from; n < to; n++ {
					stored, err := one(tx, n, now)
					if err != nil {
						return err
					}
					if stored {
						batch++
					}
				}
				return nil
			})
			if err != nil {
				return err
			}
			*added += batch
			done += to - from
			a.seerr.show(check, "importing", done, total)
		}
		return nil
	}
	if err := store(len(plan.blocked), &last.BlockedTitles, func(tx *sql.Tx, n int, now time.Time) (bool, error) {
		return storeSeerrBlocked(ctx, tx, plan.blocked[n], now)
	}); err != nil {
		return err
	}
	if err := store(len(plan.requests), &last.Requests, func(tx *sql.Tx, n int, now time.Time) (bool, error) {
		return storeSeerrRequest(ctx, tx, plan.requests[n], now)
	}); err != nil {
		return err
	}
	return store(len(plan.issues), &last.Issues, func(tx *sql.Tx, n int, now time.Time) (bool, error) {
		return storeSeerrIssue(ctx, tx, plan.issues[n], plan.accounts, now)
	})
}

// seerrTime is a time from Seerr as MUM stores it: between the time of what
// it belongs to and now.
func seerrTime(t, from, now time.Time) string {
	if t.Before(from) {
		t = from
	}
	if t.After(now) {
		t = now
	}
	return utcTimestamp(t)
}

// claimSeerrEntry reports whether an entry still has to be stored: it wasn't
// imported meanwhile and its person's account is still there.
func claimSeerrEntry(ctx context.Context, tx *sql.Tx, kind, key, user string) (bool, error) {
	var fresh bool
	err := tx.QueryRowContext(ctx, "SELECT NOT EXISTS(SELECT 1 FROM seerr_imported WHERE kind=? AND source_key=?) AND EXISTS(SELECT 1 FROM user_accounts WHERE uuid=?)", kind, key, user).Scan(&fresh)
	return fresh, err
}

// existingAccount is the account to name, or nothing when it is gone.
const existingAccountSQL = "(SELECT uuid FROM user_accounts WHERE uuid=?)"

func storeSeerrRequest(ctx context.Context, tx *sql.Tx, r seerrRequest, now time.Time) (bool, error) {
	if fresh, err := claimSeerrEntry(ctx, tx, "request", r.key, r.by); err != nil || !fresh {
		return false, err
	}
	// The Arr app may have been removed since the check.
	if r.status == "processing" {
		var there bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM arr_apps WHERE id=? AND enabled=1)", r.app).Scan(&there); err != nil {
			return false, err
		}
		if !there {
			r.status, r.code = "failed", handoffNoApp
		}
	}
	seasons, err := newSeerrSeasons(ctx, tx, r)
	if err != nil || len(seasons) == 0 {
		return false, err
	}
	stamp := utcTimestamp(now)
	title, err := saveRequestTitle(ctx, tx, r.title, stamp)
	if err != nil {
		return false, err
	}
	created := seerrTime(r.request.Created, time.Time{}, now)
	updated := seerrTime(r.request.Updated, r.request.Created, now)
	var decidedAt, completedAt any
	decidedBy := ""
	if r.status != "pending" {
		decidedAt, decidedBy = updated, r.decidedBy
	}
	if r.status == "completed" {
		completedAt = updated
	}
	var id int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO media_requests(id,title_id,media_type,requested_by,created_at,updated_at,is_4k,status,decided_by,decided_at,completed_at,failure_code)
	 VALUES((SELECT last_id+1 FROM request_sequence),?,?,?,?,?,?,?,`+existingAccountSQL+`,?,?,nullif(?,'')) RETURNING id`,
		title, r.request.Title.MediaType, r.by, created, updated, r.request.Is4K, r.status, decidedBy, decidedAt, completedAt, r.code).Scan(&id); err != nil {
		return false, err
	}
	for _, season := range seasons {
		if season < 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO media_request_seasons(request_id,season_number) VALUES(?,?)", id, season); err != nil {
			return false, err
		}
	}
	if r.status == "processing" {
		var ready any
		if r.ready {
			ready = stamp
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO request_handoffs(request_id,kind,app_id,stage,remote_id,created_at,updated_at,sent_at,arr_ready_at) VALUES(?,?,?,'done',?,?,?,?,?)",
			id, arrKindFor(r.request.Title.MediaType), r.app, r.remote, stamp, stamp, updated, ready); err != nil {
			return false, err
		}
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO seerr_imported(kind,source_key,request_id) VALUES('request',?,?)", r.key, id)
	return true, err
}

// seerrIssueKinds are Seerr's kinds of issue in MUM's words, with what to call
// one nobody described.
var seerrIssueKinds = map[int][2]string{1: {"video", "Video problem"}, 2: {"audio", "Audio problem"}, 3: {"subtitles", "Subtitle problem"}, 4: {"other", "Problem"}}

func storeSeerrIssue(ctx context.Context, tx *sql.Tx, i seerrIssue, accounts map[int64]string, now time.Time) (bool, error) {
	if fresh, err := claimSeerrEntry(ctx, tx, "issue", i.key, i.by); err != nil || !fresh {
		return false, err
	}
	title, err := saveRequestTitle(ctx, tx, i.title, utcTimestamp(now))
	if err != nil {
		return false, err
	}
	kind, ok := seerrIssueKinds[i.issue.Kind]
	if !ok {
		kind = seerrIssueKinds[4]
	}
	comments := slices.Clone(i.issue.Comments)
	if len(comments) == 0 || clip(comments[0].Message, 2000) == "" {
		comments = slices.Insert(comments, 0, seerr.Comment{By: i.issue.By, Message: kind[1], Created: i.issue.Created})
	}
	first, _, _ := strings.Cut(strings.TrimSpace(comments[0].Message), "\n")
	subject := clip(first, 120)
	if subject == "" {
		subject = kind[1]
	}
	created := seerrTime(i.issue.Created, time.Time{}, now)
	updated := seerrTime(i.issue.Updated, i.issue.Created, now)
	state, closure := "open", any(nil)
	if !i.issue.Open {
		state, closure = "closed", "done"
	}
	var season, episode any
	if i.issue.Season > 0 {
		season = i.issue.Season
		if i.issue.Episode > 0 {
			episode = i.issue.Episode
		}
	}
	var id int64
	if err := tx.QueryRowContext(ctx, "UPDATE issue_number_sequence SET last_number=max(last_number,(SELECT coalesce(max(id),0) FROM media_issues))+1 WHERE id=1 RETURNING last_number").Scan(&id); err != nil {
		return false, err
	}
	// Seerr shows an issue to its reporter and those who handle issues only.
	if _, err := tx.ExecContext(ctx, `INSERT INTO media_issues(id,subject,title_id,reported_by,kind,visibility,season_number,episode_number,state,closure_reason,created_at,updated_at) VALUES(?,?,?,?,?,'private',?,?,?,?,?,?)`,
		id, subject, title, i.by, kind[0], season, episode, state, closure, created, updated); err != nil {
		return false, err
	}
	post := func(author, kind string, body any, at string) error {
		_, err := tx.ExecContext(ctx, "INSERT INTO media_issue_posts(issue_id,author_uuid,kind,body,created_at) VALUES(?,"+existingAccountSQL+",?,?,?)", id, author, kind, body, at)
		return err
	}
	for n, comment := range comments {
		body, author := clip(comment.Message, 2000), accounts[comment.By]
		if body == "" {
			continue
		}
		if n == 0 {
			author = i.by
		}
		if err := post(author, "message", body, seerrTime(comment.Created, i.issue.Created, now)); err != nil {
			return false, err
		}
	}
	if !i.issue.Open {
		if err := post(accounts[i.issue.ClosedBy], "fixed", nil, updated); err != nil {
			return false, err
		}
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO seerr_imported(kind,source_key,issue_id) VALUES('issue',?,?)", i.key, id)
	return true, err
}

func storeSeerrBlocked(ctx context.Context, tx *sql.Tx, b seerrBlocked, now time.Time) (bool, error) {
	if known, err := titleBlockedNow(ctx, tx, b.blocked.Title); err != nil || known {
		return false, err
	}
	title, err := saveRequestTitle(ctx, tx, b.title, utcTimestamp(now))
	if err != nil {
		return false, err
	}
	at := utcTimestamp(now)
	if !b.blocked.Created.IsZero() {
		at = seerrTime(b.blocked.Created, time.Time{}, now)
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO request_blocklist(title_id,blocked_by,created_at,updated_at) VALUES(?,"+existingAccountSQL+",?,?)", title, b.by, at, at)
	return true, err
}
