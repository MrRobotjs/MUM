package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Issue reports. Someone who may request a type of title can report a problem
// with a title that is on a media server. Each issue is a thread: the reporter
// and administrators reply, and status changes are posts in the thread. Only
// the reporter and administrators can see an issue; anyone else gets 404.

const (
	issueMessageMax = 2000
	issuePage       = 25
	issueAccountMax = 60 // reports and replies per account per hour
)

var issueKinds = map[string]bool{"video": true, "audio": true, "subtitles": true, "other": true}

type issueInput struct {
	MediaType string `json:"media_type"`
	TMDBID    int64  `json:"tmdb_id"`
	TVDBID    *int64 `json:"tvdb_id"`
	Kind      string `json:"kind"`
	Season    *int   `json:"season"`
	Episode   *int   `json:"episode"`
	Message   string `json:"message"`
}

func validIssueMessage(m string) bool {
	m = strings.TrimSpace(m)
	return m != "" && utf8.RuneCountInString(m) <= issueMessageMax
}

func (in issueInput) valid() bool {
	switch {
	case in.MediaType != "movie" && in.MediaType != "tv", in.TMDBID < 1 || in.TMDBID > 2147483648, !issueKinds[in.Kind], !validIssueMessage(in.Message):
		return false
	case in.MediaType == "movie":
		return in.Season == nil && in.Episode == nil
	case in.Season != nil && (*in.Season < 0 || *in.Season > 1000):
		return false
	}
	return in.Episode == nil || in.Season != nil && *in.Episode >= 1 && *in.Episode <= 10000
}

// errIssueOpen is a report of a problem that already has an open issue; ID is
// set only when the open issue is the reporter's own.
type errIssueOpen struct{ ID *int64 }

func (errIssueOpen) Error() string { return "issue already open" }

var errIssueStatus = errors.New("issue status not allowed")

func issueOpenError(w http.ResponseWriter, e errIssueOpen) {
	message := "Someone already reported this problem; an administrator is looking at it"
	if e.ID != nil {
		message = "You've already reported this problem"
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(409)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "ISSUE_ALREADY_OPEN", "message": message, "details": map[string]any{"issue_id": e.ID}}})
}

func issueError(w http.ResponseWriter, err error) {
	var open errIssueOpen
	switch {
	case errors.As(err, &open):
		issueOpenError(w, open)
	case errors.Is(err, errIssueStatus):
		fail(w, 403, "ISSUE_STATUS_NOT_ALLOWED", "Only administrators can mark an issue won't fix")
	case errors.Is(err, ErrConflict):
		fail(w, 409, "ISSUE_CHANGED", "This issue changed; reload it and try again")
	case errors.Is(err, errNoRequestAccount):
		requestAccountError(w, err)
	default:
		domainError(w, err)
	}
}

// openIssueFor returns the open issue for the same problem, if there is one.
func openIssueFor(ctx context.Context, tx *sql.Tx, title int64, kind string, season, episode *int) (id int64, reporter string, err error) {
	err = tx.QueryRowContext(ctx, `SELECT id,reported_by FROM media_issues WHERE title_id=? AND kind=? AND coalesce(season_number,-1)=coalesce(?,-1)
	 AND coalesce(episode_number,-1)=coalesce(?,-1) AND status='open'`, title, kind, season, episode).Scan(&id, &reporter)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", nil
	}
	return id, reporter, err
}

// createIssue serves POST /api/issues.
func (a *App) createIssue(w http.ResponseWriter, r *http.Request) {
	actor, session, ok := a.discoverPrincipal(w, r)
	if !ok {
		return
	}
	var in issueInput
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if !in.valid() {
		fail(w, 400, "INVALID_ISSUE", "Choose a kind of problem and describe it in up to 2,000 characters; an episode needs its season")
		return
	}
	if err := requireRequestPermission(r.Context(), a.store.reader, actor.UUID, in.MediaType, false); err != nil {
		fail(w, 403, "ISSUE_NOT_ALLOWED", map[string]string{"movie": "You can't report problems with movies", "tv": "You can't report problems with shows"}[in.MediaType])
		return
	}
	if !a.issueLimits.allow(actor.UUID, time.Now()) {
		w.Header().Set("Retry-After", "3600")
		fail(w, 429, "ISSUE_RATE_LIMITED", "Too many reports and replies this hour; try again later")
		return
	}
	details, _, err := a.titleDetails(r.Context(), in.MediaType, in.TMDBID, in.TVDBID)
	switch {
	case errors.Is(err, errTMDBNotFound):
		fail(w, 404, "TITLE_NOT_FOUND", "No such title")
		return
	case err != nil:
		fail(w, 503, "TMDB_UNAVAILABLE", "TMDB can't be reached right now; try again later")
		return
	}
	if err := a.fillAvailability(r.Context(), actor, session, []*discoverTitle{&details.discoverTitle}); err != nil {
		domainError(w, err)
		return
	}
	if len(details.Availability) == 0 {
		fail(w, 409, "NOT_ON_A_SERVER", "Problems can be reported only for titles on a media server")
		return
	}
	message := strings.TrimSpace(in.Message)
	var id int64
	err = a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := accountPreferenceAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
			return err
		}
		if err := requireRequestPermission(r.Context(), tx, actor.UUID, in.MediaType, false); err != nil {
			return err
		}
		now := utcTimestamp(time.Now())
		title, err := saveRequestTitle(r.Context(), tx, in.MediaType, details, now)
		if err != nil {
			return err
		}
		open, reporter, err := openIssueFor(r.Context(), tx, title, in.Kind, in.Season, in.Episode)
		if err != nil {
			return err
		}
		if open != 0 {
			if reporter == actor.UUID {
				return errIssueOpen{ID: &open}
			}
			return errIssueOpen{}
		}
		if err := tx.QueryRowContext(r.Context(), `INSERT INTO media_issues(title_id,reported_by,kind,season_number,episode_number,created_at,updated_at) VALUES(?,?,?,?,?,?,?) RETURNING id`,
			title, actor.UUID, in.Kind, in.Season, in.Episode, now, now).Scan(&id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(r.Context(), "INSERT INTO media_issue_posts(issue_id,author_uuid,kind,body,created_at) VALUES(?,?,'message',?,?)", id, actor.UUID, message, now); err != nil {
			return err
		}
		if err := notifyIssueAdministrators(r.Context(), tx, id, noticeIssueOpened); err != nil {
			return err
		}
		return auditDetails(r.Context(), tx, actor.UUID, "issue.create", map[string]any{"issue_id": id, "media_type": in.MediaType, "tmdb_id": in.TMDBID, "kind": in.Kind, "season": in.Season, "episode": in.Episode})
	})
	if err != nil {
		issueError(w, err)
		return
	}
	respond(w, 201, map[string]any{"id": id})
}

type issueView struct {
	ID         int64   `json:"id"`
	MediaType  string  `json:"media_type"`
	TMDBID     int64   `json:"tmdb_id"`
	Title      string  `json:"title"`
	Year       *int    `json:"year"`
	PosterURL  *string `json:"poster_url"`
	Kind       string  `json:"kind"`
	Season     *int    `json:"season"`
	Episode    *int    `json:"episode"`
	Status     string  `json:"status"`
	Reporter   string  `json:"reporter"`
	Mine       bool    `json:"mine"`
	Posts      int     `json:"posts"`
	LastPostAt string  `json:"last_post_at"`
	Revision   int64   `json:"revision"`
	CreatedAt  string  `json:"created_at"`
	UpdatedAt  string  `json:"updated_at"`
}

// readIssues returns up to limit issues matching where, newest activity first
// when byActivity, otherwise newest first.
func (a *App) readIssues(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, viewer, session string, limit int, where string, args ...any) ([]issueView, error) {
	rows, err := q.QueryContext(ctx, `SELECT i.id,t.media_type,t.tmdb_id,t.title,t.year,coalesce(t.poster,''),i.kind,i.season_number,i.episode_number,i.status,
	 coalesce(`+humanNameSQL("u")+`,'Someone'),i.reported_by=?,(SELECT count(*) FROM media_issue_posts p WHERE p.issue_id=i.id),
	 coalesce((SELECT max(created_at) FROM media_issue_posts p WHERE p.issue_id=i.id),i.created_at),i.revision,i.created_at,i.updated_at
	 FROM media_issues i JOIN request_titles t ON t.id=i.title_id LEFT JOIN user_accounts u ON u.uuid=i.reported_by
	 WHERE `+where+` ORDER BY i.id DESC LIMIT ?`, append(append([]any{viewer}, args...), limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := time.Now()
	views := []issueView{}
	for rows.Next() {
		var v issueView
		var year, season, episode sql.NullInt64
		var poster string
		if err := rows.Scan(&v.ID, &v.MediaType, &v.TMDBID, &v.Title, &year, &poster, &v.Kind, &season, &episode, &v.Status,
			&v.Reporter, &v.Mine, &v.Posts, &v.LastPostAt, &v.Revision, &v.CreatedAt, &v.UpdatedAt); err != nil {
			return nil, err
		}
		v.Year, v.Season, v.Episode = nullInt(year), nullInt(season), nullInt(episode)
		if validImageRef(poster) {
			v.PosterURL = a.discoverImageURL(session, poster, now)
		}
		views = append(views, v)
	}
	return views, rows.Err()
}

// readOnly runs action in a read-only transaction on a reader.
func (a *App) readOnly(ctx context.Context, action func(*sql.Tx) error) error {
	tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	return action(tx)
}

func nullInt(v sql.NullInt64) *int {
	if !v.Valid {
		return nil
	}
	n := int(v.Int64)
	return &n
}

// listIssues serves GET /api/issues?scope=mine|all&status=open|closed&media_type=&tmdb_id=&before=.
// Everyone lists their own issues; administrators may list all of them.
func (a *App) listIssues(w http.ResponseWriter, r *http.Request) {
	actor, session, ok := a.discoverPrincipal(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	where, args := []string{"i.id<?"}, []any{}
	before := int64(1 << 62)
	if raw := query.Get("before"); raw != "" {
		var err error
		if before, err = strconv.ParseInt(raw, 10, 64); err != nil || before < 1 {
			fail(w, 400, "INVALID_CURSOR", "Invalid page")
			return
		}
	}
	args = append(args, before)
	switch query.Get("scope") {
	case "", "mine":
		where, args = append(where, "i.reported_by=?"), append(args, actor.UUID)
	case "all":
		if err := a.readOnly(r.Context(), func(tx *sql.Tx) error { return requestReviewAuthority(r.Context(), tx, actor.UUID, bearer(r)) }); err != nil {
			domainError(w, err)
			return
		}
	default:
		fail(w, 400, "INVALID_SCOPE", "List your own issues, or all of them as an administrator")
		return
	}
	switch query.Get("status") {
	case "":
	case "open":
		where = append(where, "i.status='open'")
	case "closed":
		where = append(where, "i.status<>'open'")
	default:
		fail(w, 400, "INVALID_STATUS", "Choose open or closed issues")
		return
	}
	if kind := query.Get("media_type"); kind != "" {
		tmdb, err := strconv.ParseInt(query.Get("tmdb_id"), 10, 64)
		if kind != "movie" && kind != "tv" || err != nil || tmdb < 1 {
			fail(w, 400, "INVALID_TITLE", "Choose a movie or show")
			return
		}
		where, args = append(where, "t.media_type=? AND t.tmdb_id=?"), append(args, kind, tmdb)
	}
	views, err := a.readIssues(r.Context(), a.store.reader, actor.UUID, session, issuePage+1, strings.Join(where, " AND "), args...)
	if err != nil {
		domainError(w, err)
		return
	}
	var next any
	if len(views) > issuePage {
		views = views[:issuePage]
		next = views[issuePage-1].ID
	}
	respond(w, 200, map[string]any{"issues": views, "next_before": next})
}

// issueAccess checks, inside a transaction, that the actor may see the issue:
// its reporter or an administrator. It returns the issue's reporter, status
// and revision, and whether the actor is staff.
func issueAccess(ctx context.Context, tx *sql.Tx, actor, access string, id int64) (reporter, status string, revision int64, staff bool, err error) {
	if err = accountPreferenceAuthority(ctx, tx, actor, access); err != nil {
		return
	}
	if err = tx.QueryRowContext(ctx, "SELECT reported_by,status,revision FROM media_issues WHERE id=?", id).Scan(&reporter, &status, &revision); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			err = ErrNotFound
		}
		return
	}
	if staff, err = staffAccount(ctx, tx, actor); err != nil {
		return
	}
	if staff {
		err = requestReviewAuthority(ctx, tx, actor, access)
	} else if reporter != actor {
		err = ErrNotFound
	}
	return
}

func issueID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("issue"), 10, 64)
	if err != nil || id < 1 {
		fail(w, 404, "NOT_FOUND", "No such issue")
		return 0, false
	}
	return id, true
}

type issuePostView struct {
	ID        int64   `json:"id"`
	Kind      string  `json:"kind"`
	Body      *string `json:"body"`
	Author    *string `json:"author"`
	Staff     bool    `json:"staff"`
	Mine      bool    `json:"mine"`
	CreatedAt string  `json:"created_at"`
}

// issueThread serves GET /api/issues/{issue}: the issue and its posts, oldest first.
func (a *App) issueThread(w http.ResponseWriter, r *http.Request) {
	actor, session, ok := a.discoverPrincipal(w, r)
	if !ok {
		return
	}
	id, ok := issueID(w, r)
	if !ok {
		return
	}
	var issue issueView
	posts := []issuePostView{}
	err := a.readOnly(r.Context(), func(tx *sql.Tx) error {
		if _, _, _, _, err := issueAccess(r.Context(), tx, actor.UUID, bearer(r), id); err != nil {
			return err
		}
		views, err := a.readIssues(r.Context(), tx, actor.UUID, session, 1, "i.id=?", id)
		if err != nil {
			return err
		}
		if len(views) == 0 {
			return ErrNotFound
		}
		issue = views[0]
		rows, err := tx.QueryContext(r.Context(), `SELECT p.id,p.kind,p.body,`+humanNameSQL("u")+`,coalesce(u.kind='owner' OR `+administratorAccountSQL("u.uuid")+`,0),coalesce(p.author_uuid=?,0),p.created_at
		 FROM media_issue_posts p LEFT JOIN user_accounts u ON u.uuid=p.author_uuid WHERE p.issue_id=? ORDER BY p.id`, actor.UUID, id)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var p issuePostView
			var body, author sql.NullString
			if err := rows.Scan(&p.ID, &p.Kind, &body, &author, &p.Staff, &p.Mine, &p.CreatedAt); err != nil {
				return err
			}
			if body.Valid {
				p.Body = &body.String
			}
			if author.Valid {
				p.Author = &author.String
			}
			posts = append(posts, p)
		}
		return rows.Err()
	})
	if err != nil {
		issueError(w, err)
		return
	}
	respond(w, 200, map[string]any{"issue": issue, "posts": posts})
}

// reopenIssue opens a closed issue again unless a newer report of the same
// problem is open; it reports whether it reopened.
func reopenIssue(ctx context.Context, tx *sql.Tx, id int64, now string) (bool, error) {
	result, err := tx.ExecContext(ctx, `UPDATE media_issues SET status='open',revision=revision+1,updated_at=? WHERE id=? AND status<>'open'
	 AND NOT EXISTS(SELECT 1 FROM media_issues o WHERE o.status='open' AND o.id<>media_issues.id AND o.title_id=media_issues.title_id AND o.kind=media_issues.kind
	  AND coalesce(o.season_number,-1)=coalesce(media_issues.season_number,-1) AND coalesce(o.episode_number,-1)=coalesce(media_issues.episode_number,-1))`, now, id)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}

// replyToIssue serves POST /api/issues/{issue}/posts. The reporter's reply to
// a closed issue reopens it, unless a newer report of the same problem is open.
func (a *App) replyToIssue(w http.ResponseWriter, r *http.Request) {
	actor, _, ok := a.discoverPrincipal(w, r)
	if !ok {
		return
	}
	id, ok := issueID(w, r)
	if !ok {
		return
	}
	var in struct {
		Message string `json:"message"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if !validIssueMessage(in.Message) {
		fail(w, 400, "INVALID_ISSUE_POST", "Write a reply of up to 2,000 characters")
		return
	}
	if !a.issueLimits.allow(actor.UUID, time.Now()) {
		w.Header().Set("Retry-After", "3600")
		fail(w, 429, "ISSUE_RATE_LIMITED", "Too many reports and replies this hour; try again later")
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		reporter, status, _, staff, err := issueAccess(r.Context(), tx, actor.UUID, bearer(r), id)
		if err != nil {
			return err
		}
		now := utcTimestamp(time.Now())
		reopened := false
		if status != "open" && reporter == actor.UUID {
			if reopened, err = reopenIssue(r.Context(), tx, id, now); err != nil {
				return err
			}
			if reopened {
				if _, err := tx.ExecContext(r.Context(), "INSERT INTO media_issue_posts(issue_id,author_uuid,kind,created_at) VALUES(?,?,'reopened',?)", id, actor.UUID, now); err != nil {
					return err
				}
			}
		}
		if _, err := tx.ExecContext(r.Context(), "INSERT INTO media_issue_posts(issue_id,author_uuid,kind,body,created_at) VALUES(?,?,'message',?,?)", id, actor.UUID, strings.TrimSpace(in.Message), now); err != nil {
			return err
		}
		if _, err := tx.ExecContext(r.Context(), "UPDATE media_issues SET updated_at=? WHERE id=?", now, id); err != nil {
			return err
		}
		return issueNotices(r.Context(), tx, id, staff, reporter == actor.UUID, reopened, true)
	})
	if err != nil {
		issueError(w, err)
		return
	}
	respond(w, 201, map[string]any{"id": id})
}

// setIssueStatus serves PUT /api/issues/{issue}/status with {status, revision}.
// Administrators set any status; the reporter may mark their issue fixed or
// open it again. The change is a post in the thread.
func (a *App) setIssueStatus(w http.ResponseWriter, r *http.Request) {
	actor, _, ok := a.discoverPrincipal(w, r)
	if !ok {
		return
	}
	id, ok := issueID(w, r)
	if !ok {
		return
	}
	var in struct {
		Status   string `json:"status"`
		Revision int64  `json:"revision"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if in.Status != "open" && in.Status != "fixed" && in.Status != "wont_fix" || in.Revision < 1 {
		fail(w, 400, "INVALID_ISSUE_STATUS", "Choose open, fixed or won't fix")
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		reporter, status, revision, staff, err := issueAccess(r.Context(), tx, actor.UUID, bearer(r), id)
		if err != nil {
			return err
		}
		if !staff && in.Status == "wont_fix" {
			return errIssueStatus
		}
		if revision != in.Revision || status == in.Status {
			return ErrConflict
		}
		now := utcTimestamp(time.Now())
		post := in.Status
		if in.Status == "open" {
			reopened, err := reopenIssue(r.Context(), tx, id, now)
			if err != nil {
				return err
			}
			if !reopened {
				return ErrConflict
			}
			post = "reopened"
		} else if _, err := tx.ExecContext(r.Context(), "UPDATE media_issues SET status=?,revision=revision+1,updated_at=? WHERE id=?", in.Status, now, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(r.Context(), "INSERT INTO media_issue_posts(issue_id,author_uuid,kind,created_at) VALUES(?,?,?,?)", id, actor.UUID, post, now); err != nil {
			return err
		}
		if err := issueNotices(r.Context(), tx, id, staff, reporter == actor.UUID, in.Status == "open", false); err != nil {
			return err
		}
		return auditDetails(r.Context(), tx, actor.UUID, "issue.status", map[string]any{"issue_id": id, "from": status, "to": in.Status})
	})
	if err != nil {
		issueError(w, err)
		return
	}
	respond(w, 200, map[string]any{"id": id, "status": in.Status})
}

// issueNotices tells the other side of the thread about a reply or status
// change. An administrator's action settles the administrators' notices and
// tells the reporter; the reporter's reply tells administrators, as a new
// issue when it reopened one. A reporter closing their own issue settles the
// administrators' notices.
func issueNotices(ctx context.Context, tx *sql.Tx, issue int64, staff, reporter, reopened, reply bool) error {
	switch {
	case staff:
		if err := resolveIssueNotices(ctx, tx, issue); err != nil || reporter {
			return err
		}
		return notifyIssueReporter(ctx, tx, issue)
	case reopened:
		return notifyIssueAdministrators(ctx, tx, issue, noticeIssueOpened)
	case reply:
		return notifyIssueAdministrators(ctx, tx, issue, noticeIssueReply)
	}
	return resolveIssueNotices(ctx, tx, issue)
}

const (
	noticeIssueOpened  = "ISSUE_OPENED"
	noticeIssueReply   = "ISSUE_REPLY"
	noticeIssueUpdated = "ISSUE_UPDATED"
)

// notifyIssueAdministrators adds a fresh shared notice for the issue,
// replacing an earlier one of the same kind so it is unread again. A new or
// reopened issue also goes to the notification channels.
func notifyIssueAdministrators(ctx context.Context, tx *sql.Tx, issue int64, kind string) error {
	if feature, err := readDiscoverSettings(ctx, tx); err != nil || !feature.Enabled {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM admin_notifications WHERE issue_id=? AND notification_type=? AND audience='administrators'", issue, kind); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO admin_notifications(notification_type,audience,issue_id) VALUES(?,'administrators',?)", kind, issue); err != nil {
		return err
	}
	if kind != noticeIssueOpened {
		return nil
	}
	return queueIssueChannelNotice(ctx, tx, issue)
}

// notifyIssueReporter tells the reporter that an administrator replied or
// changed the status; one notice per issue, unread again each time.
func notifyIssueReporter(ctx context.Context, tx *sql.Tx, issue int64) error {
	if feature, err := readDiscoverSettings(ctx, tx); err != nil || !feature.Enabled {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM admin_notifications WHERE issue_id=? AND notification_type=? AND audience='recipient'", issue, noticeIssueUpdated); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO admin_notifications(notification_type,audience,recipient_uuid,issue_id)
	 SELECT ?,'recipient',u.uuid,i.id FROM media_issues i JOIN user_accounts u ON u.uuid=i.reported_by
	 WHERE i.id=? AND u.request_notifications=1 AND u.deleted_at IS NULL`, noticeIssueUpdated, issue)
	return err
}

// resolveIssueNotices marks the issue's administrator notices handled once an
// administrator has replied or changed its status.
func resolveIssueNotices(ctx context.Context, tx *sql.Tx, issue int64) error {
	_, err := tx.ExecContext(ctx, "UPDATE admin_notifications SET resolved=1 WHERE issue_id=? AND audience='administrators' AND resolved=0", issue)
	return err
}

// issueNoticeText words an issue notice. who is the reporter, problem the kind
// of problem, and status the issue's status now.
func issueNoticeText(kind string, issue int64, title string, year *int64, who, problem, status string) (string, string) {
	name := fmt.Sprintf("%q", title)
	if year != nil {
		name = fmt.Sprintf("%q (%d)", title, *year)
	}
	number := "#" + strconv.FormatInt(issue, 10)
	switch kind {
	case noticeIssueOpened:
		return "New issue " + number, fmt.Sprintf("%s reported a problem with %s: %s.", who, name, issueKindLabels[problem])
	case noticeIssueReply:
		return "Issue " + number + " reply", fmt.Sprintf("%s replied about %s.", who, name)
	}
	switch status {
	case "fixed":
		return "Issue " + number + " fixed", fmt.Sprintf("Your report on %s was marked fixed.", name)
	case "wont_fix":
		return "Issue " + number + " closed", fmt.Sprintf("Your report on %s was marked won't fix.", name)
	}
	return "Issue " + number + " reply", fmt.Sprintf("An administrator replied about your report on %s.", name)
}

var issueKindLabels = map[string]string{"video": "Video", "audio": "Audio", "subtitles": "Subtitles", "other": "Other"}

// issueWhere names the part of a show an issue is about; empty for a movie.
func issueWhere(season, episode *int64) string {
	switch {
	case season == nil:
		return ""
	case episode == nil && *season == 0:
		return "Specials"
	case episode == nil:
		return "Season " + strconv.FormatInt(*season, 10)
	case *season == 0:
		return "Specials · Episode " + strconv.FormatInt(*episode, 10)
	}
	return "Season " + strconv.FormatInt(*season, 10) + " · Episode " + strconv.FormatInt(*episode, 10)
}

// queueIssueChannelNotice posts a new or reopened issue to the channels whose
// agents have the trigger.
func queueIssueChannelNotice(ctx context.Context, tx *sql.Tx, issue int64) error {
	var mediaType, title, poster, reporter, reporterUUID, kind, message string
	var year, season, episode *int64
	err := tx.QueryRowContext(ctx, `SELECT t.media_type,t.title,t.year,coalesce(t.poster,''),coalesce(`+humanNameSQL("u")+`,'Someone'),i.reported_by,i.kind,i.season_number,i.episode_number,
	 coalesce((SELECT body FROM media_issue_posts p WHERE p.issue_id=i.id AND p.kind='message' ORDER BY p.id LIMIT 1),'')
	 FROM media_issues i JOIN request_titles t ON t.id=i.title_id LEFT JOIN user_accounts u ON u.uuid=i.reported_by WHERE i.id=?`, issue).
		Scan(&mediaType, &title, &year, &poster, &reporter, &reporterUUID, &kind, &season, &episode, &message)
	if err != nil {
		return err
	}
	full, yearText := title, ""
	if year != nil {
		yearText = strconv.FormatInt(*year, 10)
		full = title + " (" + yearText + ")"
	}
	problem := issueKindLabels[kind]
	if where := issueWhere(season, episode); where != "" {
		problem += " · " + where
	}
	ev := notificationEvent{Trigger: noticeIssueOpened, Person: reporterUUID, MediaType: mediaType, Values: map[string]string{
		"full_title": full, "title": title, "year": yearText, "media_type": map[string]string{"movie": "Movie", "tv": "TV show"}[mediaType],
		"reporter": reporter, "problem": problem, "message": message, "number": "#" + strconv.FormatInt(issue, 10),
	}}
	if public := publicAddressTx(ctx, tx); public != "" {
		ev.URL = public + "/discover/issues/" + strconv.FormatInt(issue, 10)
		ev.Values["link"] = ev.URL
	}
	ev.Thumbnail = posterThumbnail(poster)
	return queueNotification(ctx, tx, ev)
}
