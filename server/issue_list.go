package main

import (
	"context"
	"database/sql"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type issueView struct {
	ID                 int64   `json:"id"`
	Subject            string  `json:"subject"`
	Kind               string  `json:"kind"`
	Visibility         string  `json:"visibility"`
	Anonymous          bool    `json:"anonymous"`
	MediaType          *string `json:"media_type"`
	TMDBID             *int64  `json:"tmdb_id"`
	AlbumID            *string `json:"album_id"`
	Title              *string `json:"title"`
	Artist             *string `json:"artist"`
	Year               *int    `json:"year"`
	PosterURL          *string `json:"poster_url"`
	Season             *int    `json:"season"`
	Episode            *int    `json:"episode"`
	Disc               *int    `json:"disc"`
	Track              *int    `json:"track"`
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

// readIssues returns up to limit issues matching where, by when they were reported. The
// reporter of an anonymous issue is named only to them and Reveal Anonymous Reporters
// holders. The reporter, Review Issues holders and followers of a public issue may reply;
// anyone else who may report issues can follow an open public one.
func (a *App) readIssues(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, viewer issueViewer, session string, limit int, oldest bool, where string, args ...any) ([]issueView, error) {
	order := "DESC"
	if oldest {
		order = "ASC"
	}
	rows, err := q.QueryContext(ctx, `WITH subscriptions AS MATERIALIZED (SELECT issue_id,user_uuid FROM issue_subscriptions)
	 SELECT i.id,i.subject,i.kind,i.visibility,i.anonymous,t.media_type,t.tmdb_id,t.album_id,t.title,t.artist,t.year,coalesce(t.poster,''),i.season_number,i.episode_number,i.disc_number,i.track_number,
	 s.id,s.server_nickname,s.service_type,nullif(s.color,''),CASE WHEN i.state='open' THEN 'open' WHEN i.closure_reason='done' THEN 'fixed' WHEN i.closure_reason='not_planned' THEN 'not_planned' ELSE 'duplicate' END,i.progress,i.duplicate_of,coalesce(`+humanNameSQL("u")+`,'Someone'),i.reported_by=?,
	 (SELECT count(*) FROM subscriptions f WHERE f.issue_id=i.id),EXISTS(SELECT 1 FROM subscriptions f WHERE f.issue_id=i.id AND f.user_uuid=?),i.conversation_locked,
	 (SELECT count(*) FROM media_issue_posts p WHERE p.issue_id=i.id AND p.kind='message'),
	 coalesce((SELECT max(created_at) FROM media_issue_posts p WHERE p.issue_id=i.id AND p.kind='message'),i.created_at),i.revision,i.created_at,i.updated_at
	 FROM media_issues i LEFT JOIN request_titles t ON t.id=i.title_id LEFT JOIN media_servers s ON s.id=i.server_id LEFT JOIN user_accounts u ON u.uuid=i.reported_by
	 WHERE `+where+` ORDER BY i.created_at `+order+`,i.id `+order+` LIMIT ?`, append(append([]any{viewer.UUID, viewer.UUID}, args...), limit)...)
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
		if err := rows.Scan(&v.ID, &v.Subject, &v.Kind, &v.Visibility, &v.Anonymous, &mediaType, &tmdb, &v.AlbumID, &title, &v.Artist, &year, &poster, &season, &episode, &v.Disc, &v.Track,
			&serverID, &server, &service, &serverColor, &v.Status, &v.Progress, &duplicateOf, &v.Reporter, &v.Mine, &v.Followers, &v.Following, &v.ConversationLocked, &v.Posts, &v.LastPostAt, &v.Revision, &v.CreatedAt, &v.UpdatedAt); err != nil {
			return nil, err
		}
		v.MediaType, v.Title, v.Server, v.ServiceType = nullText(mediaType), nullText(title), nullText(server), nullText(service)
		v.ServerColor = nullText(serverColor)
		v.TMDBID, v.ServerID, v.DuplicateOf = nullInt64(tmdb), nullInt64(serverID), nullInt64(duplicateOf)
		v.Year, v.Season, v.Episode = nullInt(year), nullInt(season), nullInt(episode)
		if v.Anonymous && !v.Mine && !viewer.Reveal {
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

const activeIssueCondition = "i.state='open' AND i.progress IN ('in_progress','in_review')"

func issueListSearch(search string) ([]string, []any) {
	if search == "" {
		return nil, nil
	}
	if number, err := strconv.ParseInt(strings.TrimPrefix(search, "#"), 10, 64); err == nil && number > 0 {
		return []string{"i.id=?"}, []any{number}
	}
	return []string{"(instr(lower(i.subject),lower(?))>0 OR instr(lower(t.title),lower(?))>0 OR instr(lower(t.artist),lower(?))>0)"}, []any{search, search, search}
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
		where, args = append(where, afterEntrySQL("media_issues", "i", oldest)), append(args, cursor, cursor)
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
	if query.Get("media_type") != "" {
		title, ok := titleRefFrom(query)
		if !ok {
			fail(w, 400, "INVALID_TITLE", "Choose a movie, show or album")
			return
		}
		where, args = append(where, titleRefSQL), append(args, title.args()...)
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
// sidebar badge of Review Issues holders.
func (a *App) issueSummary(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r, "review_issues"); !ok {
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

// similarIssues serves GET /api/issues/similar?subject=&media_type=&tmdb_id=&album_id=
// for the report form: up to five issues the person may read whose subject,
// title name or artist shares a word with theirs, or that are about the same
// title.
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
		score, args = append(score, "(instr(lower(i.subject),?)>0 OR instr(lower(coalesce(t.title,'')),?)>0 OR instr(lower(coalesce(t.artist,'')),?)>0)"), append(args, word, word, word)
	}
	if len(score) == 0 {
		score = append(score, "0")
	}
	sameTitle := "0"
	if query.Get("media_type") != "" {
		title, ok := titleRefFrom(query)
		if !ok {
			fail(w, 400, "INVALID_TITLE", "Choose a movie, show or album")
			return
		}
		sameTitle, args = "("+titleRefSQL+")", append(args, title.args()...)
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
