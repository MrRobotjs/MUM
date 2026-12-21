package main

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Issues. Anyone with Report issues can report a problem: with a title on a
// media server, with a server, or with anything else. Each issue is a thread:
// the reporter and Manage Issues holders reply, and status changes are posts
// in the thread. A public issue can be read by anyone with View issues; a
// private one only by its reporter and Manage Issues holders. Anyone else gets 404. An anonymous
// issue hides the reporter's name from other members.

const (
	issueMessageMax = 2000
	issueSubjectMax = 120
	issuePage       = 25
	issueAccountMax = 60 // reports and replies per account per hour
)

// titleIssueKinds are the problems a title can have; generalIssueKinds the
// problems of an issue without a title.
var (
	titleIssueKinds   = []string{"video", "audio", "subtitles", "other"}
	generalIssueKinds = []string{"playback", "connection", "account", "requests", "other"}
)

type issueInput struct {
	Subject    string `json:"subject"`
	Kind       string `json:"kind"`
	Message    string `json:"message"`
	Visibility string `json:"visibility"`
	Anonymous  bool   `json:"anonymous"`
	ServerID   *int64 `json:"server_id"`
	MediaType  string `json:"media_type"`
	TMDBID     int64  `json:"tmdb_id"`
	TVDBID     *int64 `json:"tvdb_id"`
	Season     *int   `json:"season"`
	Episode    *int   `json:"episode"`
}

func validIssueMessage(m string) bool {
	m = strings.TrimSpace(m)
	return m != "" && utf8.RuneCountInString(m) <= issueMessageMax
}

// normalize trims the subject, makes an issue public unless asked otherwise
// and keeps account issues private; it reports whether the input is valid.
func (in *issueInput) normalize() bool {
	in.Subject = strings.TrimSpace(in.Subject)
	if n := utf8.RuneCountInString(in.Subject); n < 1 || n > issueSubjectMax || !validIssueMessage(in.Message) {
		return false
	}
	switch in.Visibility {
	case "":
		in.Visibility = "public"
	case "public", "private":
	default:
		return false
	}
	if in.Kind == "account" {
		in.Visibility = "private"
	}
	if in.ServerID != nil && *in.ServerID < 1 {
		return false
	}
	if in.MediaType == "" {
		return slices.Contains(generalIssueKinds, in.Kind) && in.TMDBID == 0 && in.TVDBID == nil && in.Season == nil && in.Episode == nil
	}
	switch {
	case in.MediaType != "movie" && in.MediaType != "tv", in.TMDBID < 1 || in.TMDBID > 2147483648, !slices.Contains(titleIssueKinds, in.Kind):
		return false
	case in.MediaType == "movie":
		return in.Season == nil && in.Episode == nil
	case in.Season != nil && (*in.Season < 0 || *in.Season > 1000):
		return false
	}
	return in.Episode == nil || in.Season != nil && *in.Episode >= 1 && *in.Episode <= 10000
}

var (
	errIssueStatus    = errors.New("issue status not allowed")
	errIssueForbidden = errors.New("issue action not allowed")
	errIssueChange    = errors.New("issue change not allowed")
	errIssueReport    = errors.New("reporting issues not allowed")
	errIssueFollow    = errors.New("issue can't be followed")
	errIssueDuplicate = errors.New("issue can't be the original")
	errIssuePrivate   = errors.New("account issues are private")
	errIssueServer    = errors.New("server not usable")
	errIssueLocked    = errors.New("issue conversation locked")
)

func issueError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errIssueStatus):
		fail(w, 403, "ISSUE_STATUS_NOT_ALLOWED", "You don't have permission to make this issue status or progress change")
	case errors.Is(err, errIssueForbidden):
		fail(w, 403, "ISSUE_NOT_ALLOWED", "Only the reporter, people who have the problem too and people who manage issues can reply to this issue")
	case errors.Is(err, errIssueChange):
		fail(w, 403, "ISSUE_NOT_ALLOWED", "Only the reporter and people who manage issues can change this issue")
	case errors.Is(err, errIssueLocked):
		fail(w, 403, "ISSUE_CONVERSATION_LOCKED", "This conversation is locked")
	case errors.Is(err, errIssueReport):
		fail(w, 403, "ISSUE_NOT_ALLOWED", "You can't report issues")
	case errors.Is(err, errIssueFollow):
		fail(w, 409, "ISSUE_CANNOT_FOLLOW", "Only open issues someone else reported can be followed")
	case errors.Is(err, errIssueDuplicate):
		fail(w, 400, "INVALID_DUPLICATE", "Choose another issue that isn't a duplicate itself; a private one only when the same person reported both")
	case errors.Is(err, errIssuePrivate):
		fail(w, 400, "ISSUE_MUST_BE_PRIVATE", "Account and sign-in issues are always private")
	case errors.Is(err, errIssueServer):
		fail(w, 400, "INVALID_ISSUE_SERVER", "Choose one of the servers you use")
	case errors.Is(err, ErrConflict):
		fail(w, 409, "ISSUE_CHANGED", "This issue changed; reload it and try again")
	default:
		domainError(w, err)
	}
}

// issueViewer is who is looking at issues: Manage Issues holders see every
// issue and every name; View issues adds other people's public issues to one's own.
// Report is whether they may report issues and say "me too".
type issueViewer struct {
	UUID      string
	Moderator bool // holds Manage Issues
	View      bool
	Report    bool
}

// issueViewerFor checks the session inside a transaction and reads what the
// account may see.
func issueViewerFor(ctx context.Context, tx *sql.Tx, actor, access string) (issueViewer, error) {
	v := issueViewer{UUID: actor}
	if err := accountPreferenceAuthority(ctx, tx, actor, access); err != nil {
		return v, err
	}
	held, err := heldPermissions(ctx, tx, actor)
	if err != nil {
		return v, err
	}
	v.Moderator = slices.Contains(held, "manage_issues")
	v.View, v.Report = slices.Contains(held, "view_issues"), slices.Contains(held, "report_issues")
	return v, nil
}

// visible limits issues to those the viewer may read.
func (v issueViewer) visible() (string, []any) {
	switch {
	case v.Moderator:
		return "1=1", nil
	case v.View:
		return "(i.visibility='public' OR i.reported_by=?)", []any{v.UUID}
	}
	return "i.reported_by=?", []any{v.UUID}
}

type issueServer struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	ServiceType string `json:"service_type"`
}

// issueServers lists the servers an issue can name: every active server for
// Manage Issues holders, otherwise the active servers the person has an account on.
func issueServers(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, actor string, moderator bool) ([]issueServer, error) {
	query, args := "SELECT id,server_nickname,service_type FROM media_servers WHERE is_active=1 ORDER BY server_nickname,id", []any{}
	if !moderator {
		query = `SELECT DISTINCT s.id,s.server_nickname,s.service_type FROM service_links l JOIN service_accounts a ON a.uuid=l.service_uuid JOIN media_servers s ON s.id=a.server_id
		 WHERE l.user_uuid=? AND l.link_kind='owner' AND a.removed_at IS NULL AND s.is_active=1 ORDER BY s.server_nickname,s.id`
		args = append(args, actor)
	}
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	servers := []issueServer{}
	for rows.Next() {
		var s issueServer
		if err := rows.Scan(&s.ID, &s.Name, &s.ServiceType); err != nil {
			return nil, err
		}
		servers = append(servers, s)
	}
	return servers, rows.Err()
}

// listIssueServers serves GET /api/issues/servers for the report form.
func (a *App) listIssueServers(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	var servers []issueServer
	err := a.readOnly(r.Context(), func(tx *sql.Tx) error {
		viewer, err := issueViewerFor(r.Context(), tx, actor.UUID, bearer(r))
		if err != nil {
			return err
		}
		servers, err = issueServers(r.Context(), tx, actor.UUID, viewer.Moderator)
		return err
	})
	if err != nil {
		issueError(w, err)
		return
	}
	respond(w, 200, map[string]any{"servers": servers})
}

func issueRateLimited(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "3600")
	fail(w, 429, "ISSUE_RATE_LIMITED", "Too many reports and replies this hour; try again later")
}

// createIssue serves POST /api/issues.
func (a *App) createIssue(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	var in issueInput
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if !in.normalize() {
		fail(w, 400, "INVALID_ISSUE", "Give a subject of up to 120 characters, choose a kind of problem and describe it in up to 2,000 characters; an episode needs its season")
		return
	}
	if err := requirePermission(r.Context(), a.store.reader, actor.UUID, "report_issues"); err != nil {
		if errors.Is(err, ErrForbidden) {
			fail(w, 403, "ISSUE_NOT_ALLOWED", "You can't report issues")
		} else {
			domainError(w, err)
		}
		return
	}
	if !a.issueLimits.allow(actor.UUID, time.Now()) {
		issueRateLimited(w)
		return
	}
	var details discoverDetails
	if in.MediaType != "" {
		var ok bool
		details, ok = a.resolveIssueTitle(w, r, actor, in.MediaType, in.TMDBID, in.TVDBID)
		if !ok {
			return
		}
	}
	message := strings.TrimSpace(in.Message)
	var id int64
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		viewer, err := issueViewerFor(r.Context(), tx, actor.UUID, bearer(r))
		if err != nil {
			return err
		}
		if err := requirePermission(r.Context(), tx, actor.UUID, "report_issues"); err != nil {
			return err
		}
		if in.ServerID != nil {
			servers, err := issueServers(r.Context(), tx, actor.UUID, viewer.Moderator)
			if err != nil {
				return err
			}
			if !slices.ContainsFunc(servers, func(s issueServer) bool { return s.ID == *in.ServerID }) {
				return errIssueServer
			}
		}
		now := utcTimestamp(time.Now())
		var title any
		if in.MediaType != "" {
			if title, err = saveRequestTitle(r.Context(), tx, in.MediaType, details, now); err != nil {
				return err
			}
		}
		if err := tx.QueryRowContext(r.Context(), "UPDATE issue_number_sequence SET last_number=max(last_number,(SELECT coalesce(max(id),0) FROM media_issues))+1 WHERE id=1 RETURNING last_number").Scan(&id); err != nil {
			return err
		}
		if err := tx.QueryRowContext(r.Context(), `INSERT INTO media_issues(id,subject,title_id,server_id,reported_by,kind,visibility,anonymous,season_number,episode_number,created_at,updated_at)
		 VALUES(?,?,?,?,?,?,?,?,?,?,?,?) RETURNING id`, id, in.Subject, title, in.ServerID, actor.UUID, in.Kind, in.Visibility, in.Anonymous, in.Season, in.Episode, now, now).Scan(&id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(r.Context(), "INSERT INTO media_issue_posts(issue_id,author_uuid,kind,body,created_at) VALUES(?,?,'message',?,?)", id, actor.UUID, message, now); err != nil {
			return err
		}
		if err := notifyIssueModerators(r.Context(), tx, id, noticeIssueOpened, now); err != nil {
			return err
		}
		if err := queueIssueChannelNotice(r.Context(), tx, id); err != nil {
			return err
		}
		return auditDetails(r.Context(), tx, actor.UUID, "issue.create", map[string]any{"issue_id": id, "kind": in.Kind, "visibility": in.Visibility, "anonymous": in.Anonymous,
			"server_id": in.ServerID, "media_type": in.MediaType, "tmdb_id": in.TMDBID, "season": in.Season, "episode": in.Episode})
	})
	if err != nil {
		if errors.Is(err, ErrForbidden) {
			fail(w, 403, "ISSUE_NOT_ALLOWED", "You can't report issues")
			return
		}
		issueError(w, err)
		return
	}
	respond(w, 201, map[string]any{"id": id})
}

type issueView struct {
	ID                 int64   `json:"id"`
	Subject            string  `json:"subject"`
	Kind               string  `json:"kind"`
	Visibility         string  `json:"visibility"`
	Anonymous          bool    `json:"anonymous"`
	MediaType          *string `json:"media_type"`
	TMDBID             *int64  `json:"tmdb_id"`
	Title              *string `json:"title"`
	Year               *int    `json:"year"`
	PosterURL          *string `json:"poster_url"`
	Season             *int    `json:"season"`
	Episode            *int    `json:"episode"`
	ServerID           *int64  `json:"server_id"`
	Server             *string `json:"server"`
	ServiceType        *string `json:"service_type"`
	ServerColor        *string `json:"server_color"`
	Status             string  `json:"status"`
	Progress           string  `json:"progress"`
	DuplicateOf        *int64  `json:"duplicate_of"`
	Reporter           string  `json:"reporter"`
	Mine               bool    `json:"mine"`
	ConversationLocked bool    `json:"conversation_locked"`
	CanPost            bool    `json:"can_post"`
	Followers          int     `json:"followers"`
	Following          bool    `json:"following"`
	CanFollow          bool    `json:"can_follow"`
	Posts              int     `json:"posts"`
	LastPostAt         string  `json:"last_post_at"`
	Revision           int64   `json:"revision"`
	HasDetailsEdits    bool    `json:"has_details_edits,omitempty"`
	// Can is sent with the thread: what the viewer may do to the issue.
	Can       *issueAbilities `json:"can,omitempty"`
	CreatedAt string          `json:"created_at"`
	UpdatedAt string          `json:"updated_at"`
}

// anonymousName stands in for a reporter who asked not to be named.
const anonymousName = "Anonymous"

// readIssues returns up to limit issues matching where in issue number order. The
// reporter of an anonymous issue is named only to them and Manage Issues
// holders. The reporter, Manage Issues holders and followers of a public issue may reply;
// anyone else who may report issues can follow an open public one.
func (a *App) readIssues(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, viewer issueViewer, session string, limit int, oldest bool, where string, args ...any) ([]issueView, error) {
	order := "DESC"
	if oldest {
		order = "ASC"
	}
	rows, err := q.QueryContext(ctx, `WITH subscriptions AS MATERIALIZED (SELECT issue_id,user_uuid FROM issue_subscriptions)
	 SELECT i.id,i.subject,i.kind,i.visibility,i.anonymous,t.media_type,t.tmdb_id,t.title,t.year,coalesce(t.poster,''),i.season_number,i.episode_number,
	 s.id,s.server_nickname,s.service_type,nullif(s.color,''),CASE WHEN i.state='open' THEN 'open' WHEN i.closure_reason='done' THEN 'fixed' WHEN i.closure_reason='not_planned' THEN 'not_planned' ELSE 'duplicate' END,i.progress,i.duplicate_of,coalesce(`+humanNameSQL("u")+`,'Someone'),i.reported_by=?,
	 (SELECT count(*) FROM subscriptions f WHERE f.issue_id=i.id),EXISTS(SELECT 1 FROM subscriptions f WHERE f.issue_id=i.id AND f.user_uuid=?),i.conversation_locked,
	 (SELECT count(*) FROM media_issue_posts p WHERE p.issue_id=i.id AND p.kind='message'),
	 coalesce((SELECT max(created_at) FROM media_issue_posts p WHERE p.issue_id=i.id AND p.kind='message'),i.created_at),i.revision,i.created_at,i.updated_at
	 FROM media_issues i LEFT JOIN request_titles t ON t.id=i.title_id LEFT JOIN media_servers s ON s.id=i.server_id LEFT JOIN user_accounts u ON u.uuid=i.reported_by
	 WHERE `+where+` ORDER BY i.id `+order+` LIMIT ?`, append(append([]any{viewer.UUID, viewer.UUID}, args...), limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := time.Now()
	views := []issueView{}
	for rows.Next() {
		var v issueView
		var mediaType, title, server, service, serverColor sql.NullString
		var tmdb, year, season, episode, serverID, duplicateOf sql.NullInt64
		var poster string
		if err := rows.Scan(&v.ID, &v.Subject, &v.Kind, &v.Visibility, &v.Anonymous, &mediaType, &tmdb, &title, &year, &poster, &season, &episode,
			&serverID, &server, &service, &serverColor, &v.Status, &v.Progress, &duplicateOf, &v.Reporter, &v.Mine, &v.Followers, &v.Following, &v.ConversationLocked, &v.Posts, &v.LastPostAt, &v.Revision, &v.CreatedAt, &v.UpdatedAt); err != nil {
			return nil, err
		}
		v.MediaType, v.Title, v.Server, v.ServiceType = nullText(mediaType), nullText(title), nullText(server), nullText(service)
		v.ServerColor = nullText(serverColor)
		v.TMDBID, v.ServerID, v.DuplicateOf = nullInt64(tmdb), nullInt64(serverID), nullInt64(duplicateOf)
		v.Year, v.Season, v.Episode = nullInt(year), nullInt(season), nullInt(episode)
		if v.Anonymous && !v.Mine && !viewer.Moderator {
			v.Reporter = anonymousName
		}
		public := v.Visibility == "public"
		v.CanPost = viewer.Moderator || !v.ConversationLocked && (v.Mine || v.Following && public && viewer.View && viewer.Report)
		v.CanFollow = !v.Mine && !viewer.Moderator && !v.Following && viewer.View && viewer.Report && public && v.Status == "open"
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

func nullInt64(v sql.NullInt64) *int64 {
	if !v.Valid {
		return nil
	}
	return &v.Int64
}

func nullText(v sql.NullString) *string {
	if !v.Valid {
		return nil
	}
	return &v.String
}

const activeIssueCondition = "i.state='open' AND i.progress IN ('in_progress','in_review')"

func issueListSearch(search string) ([]string, []any) {
	if search == "" {
		return nil, nil
	}
	if number, err := strconv.ParseInt(strings.TrimPrefix(search, "#"), 10, 64); err == nil && number > 0 {
		return []string{"i.id=?"}, []any{number}
	}
	return []string{"(instr(lower(i.subject),lower(?))>0 OR instr(lower(t.title),lower(?))>0)"}, []any{search, search}
}

func issueListSearchText(w http.ResponseWriter, r *http.Request) (string, bool) {
	search := strings.TrimSpace(r.URL.Query().Get("q"))
	if utf8.RuneCountInString(search) > 300 {
		fail(w, 400, "INVALID_ISSUE_SEARCH", "Keep issue search terms to 300 characters")
		return "", false
	}
	return search, true
}

// listIssues serves GET /api/issues. The page cursor follows the chosen order.
// All lists the issues the viewer may read; mine only their own.
func (a *App) listIssues(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	session, err := a.sessionID(r)
	if err != nil {
		fail(w, 401, "UNAUTHENTICATED", "Sign in required")
		return
	}
	query := r.URL.Query()
	search, ok := issueListSearchText(w, r)
	if !ok {
		return
	}
	oldest := query.Get("sort") == "oldest"
	if sort := query.Get("sort"); sort != "" && sort != "newest" && !oldest {
		fail(w, 400, "INVALID_SORT", "Choose newest or oldest issues")
		return
	}
	var where []string
	var args []any
	if raw := query.Get("before"); raw != "" {
		cursor, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || cursor < 1 {
			fail(w, 400, "INVALID_CURSOR", "Invalid page")
			return
		}
		op := "<"
		if oldest {
			op = ">"
		}
		where, args = append(where, "i.id"+op+"?"), append(args, cursor)
	}
	mine := false
	switch query.Get("scope") {
	case "", "all":
	case "mine":
		mine = true
	default:
		fail(w, 400, "INVALID_SCOPE", "List all issues or your own")
		return
	}
	switch query.Get("status") {
	case "":
	case "open":
		where = append(where, "i.state='open'")
	case "active":
		where = append(where, activeIssueCondition)
	case "closed":
		where = append(where, "i.state='closed'")
	default:
		fail(w, 400, "INVALID_STATUS", "Choose open, active or closed issues")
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
	var views []issueView
	err = a.readOnly(r.Context(), func(tx *sql.Tx) error {
		viewer, err := issueViewerFor(r.Context(), tx, actor.UUID, bearer(r))
		if err != nil {
			return err
		}
		clauses, values := where, args
		if mine {
			clauses, values = append(clauses, "i.reported_by=?"), append(values, actor.UUID)
		} else {
			clause, more := viewer.visible()
			clauses, values = append(clauses, clause), append(values, more...)
		}
		searchClauses, searchArgs := issueListSearch(search)
		clauses, values = append(clauses, searchClauses...), append(values, searchArgs...)
		views, err = a.readIssues(r.Context(), tx, viewer, session, issuePage+1, oldest, strings.Join(clauses, " AND "), values...)
		return err
	})
	if err != nil {
		issueError(w, err)
		return
	}
	var next any
	if len(views) > issuePage {
		views = views[:issuePage]
		next = views[issuePage-1].ID
	}
	respond(w, 200, map[string]any{"issues": views, "next_before": next})
}

func (a *App) issueCounts(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	search, ok := issueListSearchText(w, r)
	if !ok {
		return
	}
	var open, active, closed, mine int
	err := a.readOnly(r.Context(), func(tx *sql.Tx) error {
		viewer, err := issueViewerFor(r.Context(), tx, actor.UUID, bearer(r))
		if err != nil {
			return err
		}
		visible, visibleArgs := viewer.visible()
		searchClauses, searchArgs := issueListSearch(search)
		clauses := append([]string{visible}, searchClauses...)
		args := append(append([]any{viewer.UUID}, visibleArgs...), searchArgs...)
		return tx.QueryRowContext(r.Context(), `SELECT count(*) FILTER (WHERE i.state='open'),
		 count(*) FILTER (WHERE `+activeIssueCondition+`), count(*) FILTER (WHERE i.state='closed'),
		 count(*) FILTER (WHERE i.reported_by=?) FROM media_issues i
		 LEFT JOIN request_titles t ON t.id=i.title_id
		 WHERE `+strings.Join(clauses, " AND "), args...).Scan(&open, &active, &closed, &mine)
	})
	if err != nil {
		issueError(w, err)
		return
	}
	respond(w, 200, map[string]int{"open": open, "active": active, "closed": closed, "mine": mine})
}

// issueSummary serves GET /api/issues/summary: the open count for the
// sidebar badge of Manage Issues holders.
func (a *App) issueSummary(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r, "manage_issues"); !ok {
		return
	}
	var open int
	if err := a.store.reader.QueryRowContext(r.Context(), "SELECT count(*) FROM media_issues WHERE state='open'").Scan(&open); err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"open": open})
}

const similarIssueMax = 5

// commonIssueWords match too many subjects to suggest anything.
var commonIssueWords = []string{"about", "after", "and", "any", "are", "but", "can", "cant", "does", "doesn", "doesnt", "for", "from", "has", "have",
	"into", "isn", "isnt", "its", "not", "the", "this", "that", "when", "with", "won", "wont", "was", "what", "why", "how"}

// issueWords are the words of a subject worth matching: three letters or
// more, not common, at most six.
func issueWords(subject string) []string {
	words := []string{}
	for word := range strings.FieldsFuncSeq(strings.ToLower(subject), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if utf8.RuneCountInString(word) >= 3 && !slices.Contains(commonIssueWords, word) && !slices.Contains(words, word) {
			words = append(words, word)
		}
		if len(words) == 6 {
			break
		}
	}
	return words
}

// similarIssues serves GET /api/issues/similar?subject=&media_type=&tmdb_id=
// for the report form: up to five issues the person may read whose subject
// or title name shares a word with theirs, or that are about the same title.
// Open issues come first, then the closest matches; duplicates are left out.
func (a *App) similarIssues(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	session, err := a.sessionID(r)
	if err != nil {
		fail(w, 401, "UNAUTHENTICATED", "Sign in required")
		return
	}
	query := r.URL.Query()
	subject := query.Get("subject")
	if utf8.RuneCountInString(subject) > issueSubjectMax {
		fail(w, 400, "INVALID_ISSUE", "Give a subject of up to 120 characters")
		return
	}
	score, args := []string{}, []any{}
	for _, word := range issueWords(subject) {
		score, args = append(score, "(instr(lower(i.subject),?)>0 OR instr(lower(coalesce(t.title,'')),?)>0)"), append(args, word, word)
	}
	if len(score) == 0 {
		score = append(score, "0")
	}
	sameTitle := "0"
	if kind := query.Get("media_type"); kind != "" {
		tmdb, err := strconv.ParseInt(query.Get("tmdb_id"), 10, 64)
		if kind != "movie" && kind != "tv" || err != nil || tmdb < 1 {
			fail(w, 400, "INVALID_TITLE", "Choose a movie or show")
			return
		}
		sameTitle, args = "(t.media_type=? AND t.tmdb_id=?)", append(args, kind, tmdb)
	}
	views := []issueView{}
	if len(args) > 0 {
		err = a.readOnly(r.Context(), func(tx *sql.Tx) error {
			viewer, err := issueViewerFor(r.Context(), tx, actor.UUID, bearer(r))
			if err != nil {
				return err
			}
			visible, more := viewer.visible()
			rows, err := tx.QueryContext(r.Context(), `SELECT id FROM (SELECT i.id,i.state,`+strings.Join(score, "+")+` AS score,coalesce(`+sameTitle+`,0) AS same_title
			 FROM media_issues i LEFT JOIN request_titles t ON t.id=i.title_id WHERE coalesce(i.closure_reason,'')<>'duplicate' AND `+visible+`)
			 WHERE score>0 OR same_title ORDER BY state='open' DESC,same_title DESC,score DESC,id DESC LIMIT ?`, append(append(args, more...), similarIssueMax)...)
			if err != nil {
				return err
			}
			ids := []any{}
			for rows.Next() {
				var id int64
				if err := rows.Scan(&id); err != nil {
					rows.Close()
					return err
				}
				ids = append(ids, id)
			}
			rows.Close()
			if err := rows.Err(); err != nil || len(ids) == 0 {
				return err
			}
			found, err := a.readIssues(r.Context(), tx, viewer, session, similarIssueMax, false, "i.id IN (?"+strings.Repeat(",?", len(ids)-1)+")", ids...)
			if err != nil {
				return err
			}
			for _, id := range ids {
				if at := slices.IndexFunc(found, func(v issueView) bool { return v.ID == id }); at >= 0 {
					views = append(views, found[at])
				}
			}
			return nil
		})
	}
	if err != nil {
		issueError(w, err)
		return
	}
	respond(w, 200, map[string]any{"issues": views})
}

// issueState is what a change to an issue checks.
type issueState struct {
	Reporter, Status, Visibility, Kind string
	Progress                           string
	Revision                           int64
	DuplicateOf                        *int64
	ConversationLocked                 bool
	// Moderator is whether the viewer holds Manage Issues; Owns whether they
	// may change the issue: its reporter or a moderator. Replies also come
	// from the followers of a public issue.
	Moderator, Owns, Replies bool
}

// issueAbilities is what the viewer may do to an issue, worked out from the
// same rules the handlers enforce.
type issueAbilities struct {
	Statuses             []string `json:"statuses"`
	Edit                 bool     `json:"edit"`
	ChangeVisibility     bool     `json:"change_visibility"`
	CloseAsDuplicate     bool     `json:"close_as_duplicate"`
	ChangeProgress       bool     `json:"change_progress"`
	Lock                 bool     `json:"lock"`
	Delete               bool     `json:"delete"`
	SeeAnonymousReporter bool     `json:"see_anonymous_reporter"`
}

// abilities lists the statuses the viewer may set, in the order open, fixed,
// not planned, duplicate, and the other changes they may make. A moderator may
// set any other status, and point a duplicate at a different issue; a
// reporter may mark their open issue fixed, or reopen it if they closed it.
func (st issueState) abilities(ctx context.Context, tx *sql.Tx, id int64) (issueAbilities, error) {
	can := issueAbilities{
		Statuses:             []string{},
		Edit:                 st.Owns,
		ChangeVisibility:     st.Owns && st.Kind != "account",
		ChangeProgress:       st.Moderator,
		Lock:                 st.Moderator,
		Delete:               st.Moderator,
		SeeAnonymousReporter: st.Owns,
	}
	switch {
	case st.Moderator:
		for _, status := range []string{"open", "fixed", "not_planned", "duplicate"} {
			if status != st.Status || status == "duplicate" {
				can.Statuses = append(can.Statuses, status)
			}
		}
	case st.Owns && st.Status == "open":
		can.Statuses = append(can.Statuses, "fixed")
	default:
		reopen, err := st.canReopen(ctx, tx, id)
		if err != nil {
			return can, err
		}
		if reopen {
			can.Statuses = append(can.Statuses, "open")
		}
	}
	can.CloseAsDuplicate = slices.Contains(can.Statuses, "duplicate")
	return can, nil
}

func (st issueState) canReopen(ctx context.Context, tx *sql.Tx, id int64) (bool, error) {
	if st.Moderator {
		return st.Status != "open", nil
	}
	if !st.Owns || st.Status != "fixed" {
		return false, nil
	}
	var closedByReporter bool
	err := tx.QueryRowContext(ctx, `SELECT coalesce((
	 SELECT p.kind='fixed' AND p.author_uuid=? FROM media_issue_posts p
	 WHERE p.issue_id=? AND p.kind IN ('fixed','not_planned','duplicate','open','reopened')
	 ORDER BY p.id DESC LIMIT 1
	),0)`, st.Reporter, id).Scan(&closedByReporter)
	return closedByReporter, err
}

// issueAccess checks, inside a transaction, that the actor may read the issue
// (anyone else gets ErrNotFound) and returns its state.
func issueAccess(ctx context.Context, tx *sql.Tx, actor, access string, id int64) (issueViewer, issueState, error) {
	var st issueState
	viewer, err := issueViewerFor(ctx, tx, actor, access)
	if err != nil {
		return viewer, st, err
	}
	var follows bool
	if err := tx.QueryRowContext(ctx, "SELECT reported_by,CASE WHEN state='open' THEN 'open' WHEN closure_reason='done' THEN 'fixed' WHEN closure_reason='not_planned' THEN 'not_planned' ELSE 'duplicate' END,visibility,kind,progress,revision,duplicate_of,conversation_locked,EXISTS(SELECT 1 FROM issue_subscriptions f WHERE f.issue_id=media_issues.id AND f.user_uuid=?) FROM media_issues WHERE id=?", actor, id).
		Scan(&st.Reporter, &st.Status, &st.Visibility, &st.Kind, &st.Progress, &st.Revision, &st.DuplicateOf, &st.ConversationLocked, &follows); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			err = ErrNotFound
		}
		return viewer, st, err
	}
	public := st.Visibility == "public"
	st.Moderator, st.Owns = viewer.Moderator, viewer.Moderator || st.Reporter == actor
	st.Replies = viewer.Moderator || !st.ConversationLocked && (st.Owns || follows && public && viewer.View && viewer.Report)
	if !st.Owns && (!public || !viewer.View) {
		return viewer, st, ErrNotFound
	}
	return viewer, st, nil
}

// actingIssue is issueAccess for a reply, or for a change when change is set:
// readers who may not do it are refused.
func actingIssue(ctx context.Context, tx *sql.Tx, actor, access string, id int64, change bool) (issueViewer, issueState, error) {
	viewer, st, err := issueAccess(ctx, tx, actor, access, id)
	switch {
	case err != nil:
	case change && !st.Owns:
		err = errIssueChange
	case !change && st.ConversationLocked && !st.Moderator:
		err = errIssueLocked
	case !change && !st.Replies:
		err = errIssueForbidden
	}
	return viewer, st, err
}

func issueID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("issue"), 10, 64)
	if err != nil || id < 1 {
		fail(w, 404, "NOT_FOUND", "No such issue")
		return 0, false
	}
	return id, true
}

// deleteIssue permanently removes an issue and its associated posts and notifications.
func (a *App) deleteIssue(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "manage_issues")
	if !ok {
		return
	}
	id, ok := issueID(w, r)
	if !ok {
		return
	}
	var in struct {
		Revision int64 `json:"revision"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if in.Revision < 1 {
		fail(w, 400, "INVALID_ISSUE", "A valid issue revision is required")
		return
	}
	a.issueWebhookMu.Lock()
	defer a.issueWebhookMu.Unlock()
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		_, st, err := issueAccess(r.Context(), tx, actor.UUID, bearer(r), id)
		if err != nil {
			return err
		}
		if !st.Moderator {
			return ErrForbidden
		}
		if st.Revision != in.Revision {
			return ErrConflict
		}
		if _, err := tx.ExecContext(r.Context(), "UPDATE media_issues SET revision=revision+1 WHERE duplicate_of=?", id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(r.Context(), "DELETE FROM media_issues WHERE id=?", id); err != nil {
			return err
		}
		if err := pruneIssueFollowerNotices(r.Context(), tx); err != nil {
			return err
		}
		return auditDetails(r.Context(), tx, actor.UUID, "issue.delete", map[string]any{"issue_id": id})
	})
	if err != nil {
		issueError(w, err)
		return
	}
	respond(w, 200, map[string]any{"id": id})
}

type issuePostView struct {
	ID                int64                 `json:"id"`
	Kind              string                `json:"kind"`
	Body              *string               `json:"body"`
	DuplicateOf       *int64                `json:"duplicate_of"`
	DuplicateSubject  *string               `json:"duplicate_subject"`
	DuplicateStatus   *string               `json:"duplicate_status"`
	DuplicateProgress *string               `json:"duplicate_progress"`
	DuplicatePrivate  bool                  `json:"duplicate_private"`
	DuplicateSource   *issueReferenceSource `json:"duplicate_source,omitempty"`
	MentionSource     *issueReferenceSource `json:"mention_source,omitempty"`
	MentionedIssues   []int64               `json:"mentioned_issues,omitempty"`
	Author            *string               `json:"author"`
	Owner             bool                  `json:"owner"` // written by the owner of MUM
	Role              *roleLook             `json:"role"`  // the author's highest role
	Reporter          bool                  `json:"reporter"`
	ActorRun          *int64                `json:"actor_run"`
	Mine              bool                  `json:"mine"`
	Revision          int64                 `json:"revision,omitempty"`
	CanEdit           bool                  `json:"can_edit,omitempty"`
	LastEditor        *string               `json:"last_editor,omitempty"`
	CreatedAt         string                `json:"created_at"`
}

type issueParticipant struct {
	Name string `json:"name"`
}

// issueThread serves GET /api/issues/{issue}: the issue and its posts, oldest first.
func (a *App) issueThread(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	session, err := a.sessionID(r)
	if err != nil {
		fail(w, 401, "UNAUTHENTICATED", "Sign in required")
		return
	}
	id, ok := issueID(w, r)
	if !ok {
		return
	}
	var issue issueView
	var can issueAbilities
	posts := []issuePostView{}
	var participants []issueParticipant
	var followerNames []string
	var anonymousFollowers int
	err = a.readOnly(r.Context(), func(tx *sql.Tx) error {
		viewer, st, err := issueAccess(r.Context(), tx, actor.UUID, bearer(r), id)
		if err != nil {
			return err
		}
		can, err = st.abilities(r.Context(), tx, id)
		if err != nil {
			return err
		}
		views, err := a.readIssues(r.Context(), tx, viewer, session, 1, false, "i.id=?", id)
		if err != nil {
			return err
		}
		if len(views) == 0 {
			return ErrNotFound
		}
		issue = views[0]
		issue.Can = &can
		if err := tx.QueryRowContext(r.Context(), `SELECT EXISTS(
		 SELECT 1 FROM media_issue_details_edits WHERE issue_id=? AND (? OR public))`, id, viewer.Moderator || issue.Mine).
			Scan(&issue.HasDetailsEdits); err != nil {
			return err
		}
		participants = []issueParticipant{{Name: issue.Reporter}}
		if viewer.Moderator || issue.Visibility == "public" {
			followerNames, anonymousFollowers, err = issueFollowerNames(r.Context(), tx, id, viewer.Moderator)
			if err != nil {
				return err
			}
		}
		hide := issue.Anonymous && !issue.Mine && !viewer.Moderator
		rows, err := tx.QueryContext(r.Context(), `SELECT p.id,p.kind,p.body,p.duplicate_of,`+humanNameSQL("u")+`,coalesce(u.kind='owner',0),`+topRoleSQL("p.author_uuid")+`,coalesce(p.author_uuid=?,0),
		 coalesce(p.author_uuid=i.reported_by,0),p.created_at,p.author_uuid,p.revision,d.subject,coalesce(target.visibility='private' AND d.id IS NULL,0),
		 CASE WHEN d.id IS NOT NULL OR target.visibility='private' THEN CASE
		  WHEN target.state='open' THEN 'open' WHEN target.closure_reason='done' THEN 'fixed'
		  WHEN target.closure_reason='not_planned' THEN 'not_planned' ELSE 'duplicate' END END,
		 CASE WHEN d.id IS NOT NULL OR target.visibility='private' THEN target.progress END,
		 CASE WHEN ? AND latest.edited_by=i.reported_by THEN ? ELSE `+humanNameSQL("editor")+` END
		 FROM media_issue_posts p JOIN media_issues i ON i.id=p.issue_id LEFT JOIN user_accounts u ON u.uuid=p.author_uuid
		 LEFT JOIN media_issue_post_edits latest ON latest.post_id=p.id AND latest.revision=p.revision
		 LEFT JOIN user_accounts editor ON editor.uuid=latest.edited_by
		 LEFT JOIN media_issues target ON target.id=p.duplicate_of
		 LEFT JOIN media_issues d ON d.id=target.id AND (? OR d.reported_by=? OR (d.visibility='public' AND ?))
		 WHERE p.issue_id=? ORDER BY p.id`, actor.UUID, hide, anonymousName, viewer.Moderator, actor.UUID, viewer.View, id)
		if err != nil {
			return err
		}
		defer rows.Close()
		var lastActor string
		var actorRun int64
		seenParticipants := map[string]bool{st.Reporter: true}
		for rows.Next() {
			var p issuePostView
			var body, author, actorID, duplicateSubject, duplicateStatus, duplicateProgress, lastEditor, role sql.NullString
			var duplicateOf sql.NullInt64
			var revision int64
			if err := rows.Scan(&p.ID, &p.Kind, &body, &duplicateOf, &author, &p.Owner, &role, &p.Mine, &p.Reporter, &p.CreatedAt, &actorID, &revision, &duplicateSubject, &p.DuplicatePrivate, &duplicateStatus, &duplicateProgress, &lastEditor); err != nil {
				return err
			}
			if p.Role, err = readRoleLook(role); err != nil {
				return err
			}
			if p.Kind == "message" {
				p.Revision = revision
				p.CanEdit = st.canEditPost(p.Mine)
				p.LastEditor = nullText(lastEditor)
			}
			if actorID.Valid && actorID.String != "" {
				if actorID.String != lastActor {
					actorRun++
				}
				lastActor = actorID.String
				run := actorRun
				p.ActorRun = &run
			} else {
				lastActor = ""
			}
			p.Body, p.Author, p.DuplicateOf = nullText(body), nullText(author), nullInt64(duplicateOf)
			p.DuplicateSubject, p.DuplicateStatus, p.DuplicateProgress = nullText(duplicateSubject), nullText(duplicateStatus), nullText(duplicateProgress)
			if p.Reporter {
				p.Author = &issue.Reporter
				if hide {
					p.Owner, p.Role = false, nil
				}
			}
			if p.Kind == "message" && actorID.Valid && p.Author != nil && *p.Author != "" {
				if !seenParticipants[actorID.String] {
					seenParticipants[actorID.String] = true
					participants = append(participants, issueParticipant{Name: *p.Author})
				}
			}
			posts = append(posts, p)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}
		duplicates, err := issueDuplicateEvents(r.Context(), tx, id, viewer, st.Reporter, hide)
		if err != nil {
			return err
		}
		mentions, err := issueReplyMentions(r.Context(), tx, viewer, id)
		if err != nil {
			return err
		}
		for n := range posts {
			posts[n].MentionedIssues = mentions[posts[n].ID]
		}
		mentionEvents, err := issueMentionEvents(r.Context(), tx, viewer, id, st.Reporter, hide)
		if err != nil {
			return err
		}
		if len(duplicates)+len(mentionEvents) > 0 {
			posts = append(posts, duplicates...)
			posts = append(posts, mentionEvents...)
			slices.SortFunc(posts, func(a, b issuePostView) int { return cmp.Compare(a.ID, b.ID) })
		}
		return nil
	})
	if err != nil {
		issueError(w, err)
		return
	}
	respond(w, 200, struct {
		Issue              issueView          `json:"issue"`
		Posts              []issuePostView    `json:"posts"`
		Participants       []issueParticipant `json:"participants"`
		FollowerNames      []string           `json:"follower_names,omitempty"`
		AnonymousFollowers int                `json:"anonymous_followers,omitempty"`
	}{issue, posts, participants, followerNames, anonymousFollowers})
}

// reopenIssue opens a closed issue again; a duplicate becomes an issue of its own.
func reopenIssue(ctx context.Context, tx *sql.Tx, id int64, progress, now string) error {
	_, err := tx.ExecContext(ctx, "UPDATE media_issues SET state='open',closure_reason=NULL,duplicate_of=NULL,progress=?,revision=revision+1,updated_at=? WHERE id=? AND state='closed'", progress, now, id)
	return err
}

// replyToIssue adds a message to an open or closed conversation.
func (a *App) replyToIssue(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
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
		issueRateLimited(w)
		return
	}
	message := strings.TrimSpace(in.Message)
	mentions := issueMentionIDs(message, id)
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		viewer, st, err := actingIssue(r.Context(), tx, actor.UUID, bearer(r), id, false)
		if err != nil {
			return err
		}
		now := utcTimestamp(time.Now())
		var postID int64
		if err := tx.QueryRowContext(r.Context(), "INSERT INTO media_issue_posts(issue_id,author_uuid,kind,body,created_at) VALUES(?,?,'message',?,?) RETURNING id", id, actor.UUID, message, now).Scan(&postID); err != nil {
			return err
		}
		if len(mentions) > 0 {
			if err := saveIssueMentions(r.Context(), tx, viewer, postID, mentions); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(r.Context(), "UPDATE media_issues SET updated_at=? WHERE id=?", now, id); err != nil {
			return err
		}
		return issueNotices(r.Context(), tx, id, actor.UUID, st.Moderator, true, now)
	})
	if err != nil {
		issueError(w, err)
		return
	}
	respond(w, 201, map[string]any{"id": id})
}

type issueStatusChange struct {
	Status      string `json:"status"`
	Progress    string `json:"progress"`
	DuplicateOf *int64 `json:"duplicate_of"`
	Revision    int64  `json:"revision"`
}

// setIssueStatus serves PUT /api/issues/{issue}/status with {status,
// duplicate_of, revision}. A status change is recorded in the thread.
func (a *App) setIssueStatus(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	id, ok := issueID(w, r)
	if !ok {
		return
	}
	var in issueStatusChange
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if !slices.Contains([]string{"open", "fixed", "not_planned", "duplicate"}, in.Status) || in.Revision < 1 ||
		(in.Progress != "" && (in.Status != "open" || !slices.Contains([]string{"backlog", "todo", "in_progress", "in_review"}, in.Progress))) || (in.Status == "duplicate") != (in.DuplicateOf != nil) || in.DuplicateOf != nil && *in.DuplicateOf < 1 {
		fail(w, 400, "INVALID_ISSUE_STATUS", "Choose open, fixed, not planned, or the issue this one duplicates")
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		_, st, err := issueAccess(r.Context(), tx, actor.UUID, bearer(r), id)
		if err != nil {
			return err
		}
		if !st.Moderator {
			can, err := st.abilities(r.Context(), tx, id)
			if err != nil {
				return err
			}
			if in.Progress != "" || !slices.Contains(can.Statuses, in.Status) {
				return errIssueStatus
			}
		}
		sameStatus := st.Status == in.Status
		if sameStatus && in.Status == "duplicate" && in.DuplicateOf != nil && (st.DuplicateOf == nil || *st.DuplicateOf != *in.DuplicateOf) {
			sameStatus = false
		}
		if st.Revision != in.Revision || sameStatus {
			return ErrConflict
		}
		if in.DuplicateOf != nil {
			if err := duplicateTarget(r.Context(), tx, id, *in.DuplicateOf, st.Reporter); err != nil {
				return err
			}
		}
		return applyIssueStatus(r.Context(), tx, id, actor.UUID, st, in)
	})
	if err != nil {
		issueError(w, err)
		return
	}
	respond(w, 200, map[string]any{"id": id, "status": in.Status})
}

func applyIssueStatus(ctx context.Context, tx *sql.Tx, id int64, actor string, st issueState, in issueStatusChange) error {
	now := utcTimestamp(time.Now())
	post := in.Status
	if in.Status == "open" {
		progress := in.Progress
		if progress == "" {
			progress = "backlog"
		}
		if err := reopenIssue(ctx, tx, id, progress, now); err != nil {
			return err
		}
		post = "reopened"
	} else if _, err := tx.ExecContext(ctx, "UPDATE media_issues SET state='closed',closure_reason=CASE ? WHEN 'fixed' THEN 'done' WHEN 'not_planned' THEN 'not_planned' ELSE 'duplicate' END,duplicate_of=?,revision=revision+1,updated_at=? WHERE id=?", in.Status, in.DuplicateOf, now, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO media_issue_posts(issue_id,author_uuid,kind,duplicate_of,created_at) VALUES(?,?,?,?,?)", id, actor, post, in.DuplicateOf, now); err != nil {
		return err
	}
	if st.DuplicateOf != nil {
		if err := pruneIssueFollowerNotices(ctx, tx); err != nil {
			return err
		}
	}
	if in.Status == "open" && !st.Moderator {
		if err := notifyIssueModerators(ctx, tx, id, noticeIssueOpened, now); err != nil {
			return err
		}
	} else if err := issueNotices(ctx, tx, id, actor, st.Moderator, false, now); err != nil {
		return err
	}
	return auditDetails(ctx, tx, actor, "issue.status", map[string]any{"issue_id": id, "from": st.Status, "to": in.Status, "duplicate_of": in.DuplicateOf})
}

// setIssueProgress changes the workflow stage of an open issue.
func (a *App) setIssueProgress(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "manage_issues")
	if !ok {
		return
	}
	id, ok := issueID(w, r)
	if !ok {
		return
	}
	var in struct {
		Progress string `json:"progress"`
		Revision int64  `json:"revision"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if !slices.Contains([]string{"backlog", "todo", "in_progress", "in_review"}, in.Progress) || in.Revision < 1 {
		fail(w, 400, "INVALID_ISSUE_PROGRESS", "Choose a valid progress stage")
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		_, st, err := issueAccess(r.Context(), tx, actor.UUID, bearer(r), id)
		if err != nil {
			return err
		}
		if !st.Moderator {
			return errIssueStatus
		}
		if st.Status != "open" || st.Revision != in.Revision {
			return ErrConflict
		}
		return applyIssueProgress(r.Context(), tx, actor.UUID, id, in.Revision, in.Progress)
	})
	if err != nil {
		issueError(w, err)
		return
	}
	respond(w, 200, map[string]any{"id": id, "progress": in.Progress})
}

func applyIssueProgress(ctx context.Context, tx *sql.Tx, actor string, id, revision int64, progress string) error {
	now := utcTimestamp(time.Now())
	result, err := tx.ExecContext(ctx, "UPDATE media_issues SET progress=?,revision=revision+1,updated_at=? WHERE id=? AND revision=? AND progress<>?", progress, now, id, revision, progress)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return ErrConflict
	}
	return auditDetails(ctx, tx, actor, "issue.progress", map[string]any{"issue_id": id, "progress": progress})
}

// setIssueVisibility serves PUT /api/issues/{issue}/visibility with
// {visibility, revision}: the reporter or a Manage Issues holder makes an issue
// public or private. Account issues stay private.
func (a *App) setIssueVisibility(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	id, ok := issueID(w, r)
	if !ok {
		return
	}
	var in struct {
		Visibility string `json:"visibility"`
		Revision   int64  `json:"revision"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if in.Visibility != "public" && in.Visibility != "private" || in.Revision < 1 {
		fail(w, 400, "INVALID_ISSUE_VISIBILITY", "Choose public or private")
		return
	}
	a.issueWebhookMu.Lock()
	defer a.issueWebhookMu.Unlock()
	var revision int64
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		_, st, err := actingIssue(r.Context(), tx, actor.UUID, bearer(r), id, true)
		if err != nil {
			return err
		}
		if st.Kind == "account" && in.Visibility == "public" {
			return errIssuePrivate
		}
		if st.Revision != in.Revision || st.Visibility == in.Visibility {
			return ErrConflict
		}
		if err := tx.QueryRowContext(r.Context(), "UPDATE media_issues SET visibility=?,revision=revision+1,updated_at=? WHERE id=? RETURNING revision",
			in.Visibility, utcTimestamp(time.Now()), id).Scan(&revision); err != nil {
			return err
		}
		if in.Visibility == "private" {
			if err := pruneIssueFollowerNotices(r.Context(), tx); err != nil {
				return err
			}
		}
		return auditDetails(r.Context(), tx, actor.UUID, "issue.visibility", map[string]any{"issue_id": id, "from": st.Visibility, "to": in.Visibility})
	})
	if err != nil {
		issueError(w, err)
		return
	}
	respond(w, 200, map[string]any{"id": id, "visibility": in.Visibility, "revision": revision})
}

// issueNotices sends member replies to the people who manage issues and other
// updates to subscribers.
func issueNotices(ctx context.Context, tx *sql.Tx, issue int64, actor string, moderator, reply bool, now string) error {
	if reply && !moderator {
		return notifyIssueModerators(ctx, tx, issue, noticeIssueReply, now)
	}
	if err := resolveIssueNotices(ctx, tx, issue); err != nil {
		return err
	}
	return notifyIssueFollowers(ctx, tx, issue, actor)
}

// duplicateTarget checks that issue can be closed as a duplicate of original:
// another issue that isn't a duplicate itself, and public unless the same
// person reported both, so its new followers can read it.
func duplicateTarget(ctx context.Context, tx *sql.Tx, issue, original int64, reporter string) error {
	var status, visibility, by string
	switch err := tx.QueryRowContext(ctx, "SELECT CASE WHEN state='open' THEN 'open' WHEN closure_reason='done' THEN 'fixed' WHEN closure_reason='not_planned' THEN 'not_planned' ELSE 'duplicate' END,visibility,reported_by FROM media_issues WHERE id=?", original).Scan(&status, &visibility, &by); {
	case errors.Is(err, sql.ErrNoRows):
		return errIssueDuplicate
	case err != nil:
		return err
	case original == issue, status == "duplicate", visibility != "public" && by != reporter:
		return errIssueDuplicate
	}
	return nil
}

// followIssue serves POST /api/issues/{issue}/follow: someone with the same
// problem says "me too". Only open public issues someone else reported can be
// followed, by people who may report issues.
func (a *App) followIssue(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	id, ok := issueID(w, r)
	if !ok {
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		viewer, st, err := issueAccess(r.Context(), tx, actor.UUID, bearer(r), id)
		switch {
		case err != nil:
			return err
		case !viewer.Report || !viewer.View:
			return errIssueReport
		case st.Owns || st.Status != "open" || st.Visibility != "public":
			return errIssueFollow
		}
		if _, err := tx.ExecContext(r.Context(), "DELETE FROM media_issue_follow_opt_outs WHERE issue_id=? AND user_uuid=?", id, actor.UUID); err != nil {
			return err
		}
		_, err = tx.ExecContext(r.Context(), `INSERT INTO media_issue_followers(issue_id,user_uuid,created_at,name_public) VALUES(?,?,?,1)
		 ON CONFLICT(issue_id,user_uuid) DO UPDATE SET name_public=1`, id, actor.UUID, utcTimestamp(time.Now()))
		return err
	})
	if err != nil {
		issueError(w, err)
		return
	}
	respond(w, 200, map[string]any{"id": id, "following": true})
}

// unfollowIssue serves DELETE /api/issues/{issue}/follow.
func (a *App) unfollowIssue(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	id, ok := issueID(w, r)
	if !ok {
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := accountPreferenceAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(r.Context(), `INSERT OR IGNORE INTO media_issue_follow_opt_outs(issue_id,user_uuid)
		 SELECT issue_id,user_uuid FROM issue_subscriptions WHERE issue_id=? AND user_uuid=?`, id, actor.UUID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(r.Context(), "DELETE FROM media_issue_followers WHERE issue_id=? AND user_uuid=?", id, actor.UUID); err != nil {
			return err
		}
		return pruneIssueFollowerNotices(r.Context(), tx)
	})
	if err != nil {
		issueError(w, err)
		return
	}
	respond(w, 200, map[string]any{"id": id, "following": false})
}

const (
	noticeIssueOpened  = "ISSUE_OPENED"
	noticeIssueReply   = "ISSUE_REPLY"
	noticeIssueUpdated = "ISSUE_UPDATED"
)

// notifyIssueModerators adds a fresh shared notice for the issue,
// replacing an earlier one of the same kind so it is unread again.
func notifyIssueModerators(ctx context.Context, tx *sql.Tx, issue int64, kind, occurredAt string) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM admin_notifications WHERE issue_id=? AND notification_type=? AND audience='administrators'", issue, kind); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "INSERT INTO admin_notifications(notification_type,audience,issue_id,occurred_at) VALUES(?,'administrators',?,?)", kind, issue, occurredAt)
	return err
}

// notifyIssueFollowers tells the reporter, and the followers while the issue
// is public, that it was replied to or changed by someone else; one notice
// per issue for each, unread again each time.
func notifyIssueFollowers(ctx context.Context, tx *sql.Tx, issue int64, actor string) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM admin_notifications WHERE issue_id=? AND notification_type=? AND audience='recipient' AND recipient_uuid<>?", issue, noticeIssueUpdated, actor); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO admin_notifications(notification_type,audience,recipient_uuid,issue_id)
	 SELECT ?,'recipient',u.uuid,? FROM user_accounts u
	 WHERE u.uuid IN (SELECT reported_by FROM media_issues WHERE id=?
	  UNION SELECT f.user_uuid FROM issue_subscriptions f JOIN media_issues i ON i.id=f.issue_id WHERE f.issue_id=? AND i.visibility='public')
	  AND u.uuid<>? AND u.request_notifications=1 AND u.deleted_at IS NULL`, noticeIssueUpdated, issue, issue, issue, actor)
	return err
}

// resolveIssueNotices marks the issue's shared notices handled once someone
// who manages issues has replied or changed its status.
func resolveIssueNotices(ctx context.Context, tx *sql.Tx, issue int64) error {
	_, err := tx.ExecContext(ctx, "UPDATE admin_notifications SET resolved=1 WHERE issue_id=? AND audience='administrators' AND resolved=0", issue)
	return err
}

// issueNotice is what an issue notice is worded from.
type issueNotice struct {
	Kind  string
	Issue int64
	// Title and Year name an issue about a title; Subject names any other.
	Title   string
	Year    *int64
	Subject string
	// Who reported the issue, or replied to it in a reply notice.
	Who string
	// Problem is the kind of problem; Status the issue's status now.
	Problem, Status    string
	Progress, LastKind string
	// DuplicateOf is the issue it was closed as a duplicate of.
	DuplicateOf *int64
	// Yours is whether the recipient reported it rather than follows it.
	Yours bool
}

// text words the notice.
func (n issueNotice) text() (string, string) {
	name := fmt.Sprintf("%q", n.Subject)
	if n.Title != "" {
		name = fmt.Sprintf("%q", n.Title)
		if n.Year != nil {
			name = fmt.Sprintf("%q (%d)", n.Title, *n.Year)
		}
	}
	number := "#" + strconv.FormatInt(n.Issue, 10)
	switch n.Kind {
	case noticeIssueOpened:
		if n.LastKind == "reopened" {
			return "Issue " + number + " reopened", fmt.Sprintf("%s reopened %s.", n.Who, name)
		}
		if n.Title == "" {
			return "New issue " + number, fmt.Sprintf("%s reported %s: %s.", n.Who, name, issueKindLabels[n.Problem])
		}
		return "New issue " + number, fmt.Sprintf("%s reported a problem with %s: %s.", n.Who, name, issueKindLabels[n.Problem])
	case noticeIssueReply:
		return "Issue " + number + " reply", fmt.Sprintf("%s replied about %s.", n.Who, name)
	}
	if n.Kind == noticeIssueUpdated && n.LastKind == "progress" {
		labels := map[string]string{"open": "Open", "backlog": "Backlog", "todo": "Todo", "in_progress": "In progress", "in_review": "In review"}
		return "Issue " + number + " updated", name + " was moved to " + labels[n.Progress] + "."
	}
	about := name
	if n.Yours {
		about = "Your report on " + name
	}
	switch n.Status {
	case "fixed":
		return "Issue " + number + " completed", about + " was closed as completed."
	case "not_planned":
		return "Issue " + number + " closed", about + " was closed as not planned."
	case "duplicate":
		if n.DuplicateOf == nil {
			return "Issue " + number + " closed", about + " was closed as a duplicate."
		}
		return "Issue " + number + " closed", about + " was closed as a duplicate of #" + strconv.FormatInt(*n.DuplicateOf, 10) + "."
	}
	if n.Yours {
		return "Issue " + number + " reply", "There's a new reply about your report on " + name + "."
	}
	return "Issue " + number + " reply", "There's a new reply about " + name + "."
}

var issueKindLabels = map[string]string{"video": "Video", "audio": "Audio", "subtitles": "Subtitles", "playback": "Playback",
	"connection": "Can't connect", "account": "Account or sign-in", "requests": "Requests", "other": "Other"}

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

// queueIssueChannelNotice posts a newly reported issue to the channels whose
// agents have the trigger. Channels may be seen by members, so an anonymous
// reporter stays unnamed there.
func queueIssueChannelNotice(ctx context.Context, tx *sql.Tx, issue int64) error {
	var visibility string
	if err := tx.QueryRowContext(ctx, "SELECT visibility FROM media_issues WHERE id=?", issue).Scan(&visibility); err != nil {
		return err
	}
	url := routedIssueURL(ctx, tx, issue)
	if visibility == "private" {
		return queueNotification(ctx, tx, privateIssueNotification(url, issue))
	}
	var subject, mediaType, title, poster, reporter, reporterUUID, kind, message, server string
	var anonymous bool
	var year, season, episode *int64
	err := tx.QueryRowContext(ctx, `SELECT i.subject,coalesce(t.media_type,''),coalesce(t.title,''),t.year,coalesce(t.poster,''),coalesce(`+humanNameSQL("u")+`,'Someone'),i.reported_by,i.anonymous,
	 i.kind,i.season_number,i.episode_number,coalesce(s.server_nickname,''),
	 coalesce((SELECT body FROM media_issue_posts p WHERE p.issue_id=i.id AND p.kind='message' ORDER BY p.id LIMIT 1),'')
	 FROM media_issues i LEFT JOIN request_titles t ON t.id=i.title_id LEFT JOIN media_servers s ON s.id=i.server_id LEFT JOIN user_accounts u ON u.uuid=i.reported_by WHERE i.id=?`, issue).
		Scan(&subject, &mediaType, &title, &year, &poster, &reporter, &reporterUUID, &anonymous, &kind, &season, &episode, &server, &message)
	if err != nil {
		return err
	}
	full, yearText := subject, ""
	if title != "" {
		full = title
		if year != nil {
			yearText = strconv.FormatInt(*year, 10)
			full = title + " (" + yearText + ")"
		}
	}
	problem := issueKindLabels[kind]
	if title != "" {
		problem += " · " + full
	}
	if where := issueWhere(season, episode); where != "" {
		problem += " · " + where
	}
	if server != "" {
		problem += " · " + server
	}
	if anonymous {
		reporter = anonymousName
	}
	ev := notificationEvent{Trigger: noticeIssueOpened, IssueID: issue, URL: url, Person: reporterUUID, MediaType: mediaType, Values: map[string]string{
		"subject": subject, "full_title": full, "title": title, "year": yearText, "media_type": map[string]string{"movie": "Movie", "tv": "TV show"}[mediaType],
		"reporter": reporter, "problem": problem, "message": message, "number": "#" + strconv.FormatInt(issue, 10),
	}}
	ev.Values["link"] = url
	ev.Thumbnail = posterThumbnail(poster)
	return queueNotification(ctx, tx, ev)
}

func routedIssueURL(ctx context.Context, q queryRower, issue int64) string {
	if public := publicAddressTx(ctx, q); public != "" {
		return public + "/issues/" + strconv.FormatInt(issue, 10)
	}
	return ""
}

func privateIssueNotification(url string, issue int64) notificationEvent {
	return notificationEvent{Trigger: noticeIssueOpened, IssueID: issue, PrivateIssue: true, URL: url,
		Values: map[string]string{"number": "#" + strconv.FormatInt(issue, 10)}}
}
