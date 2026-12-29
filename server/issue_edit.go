package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// resolveIssueTitle is issueTitle for a request to MUM, which it answers
// itself when there is no such title.
func (a *App) resolveIssueTitle(w http.ResponseWriter, r *http.Request, actor Principal, title titleRef, tvdb *int64) (requestTitle, bool) {
	if !a.discoverAvailable(w, r) {
		return requestTitle{}, false
	}
	found, err := a.issueTitle(r.Context(), actor, title, tvdb)
	if err != nil {
		failRequest(w, err)
	}
	return found, err == nil
}

// issueTitle describes the title a problem is reported with, or answers why
// it can't be: there is none, or no media server has it.
func (a *App) issueTitle(ctx context.Context, actor Principal, title titleRef, tvdb *int64) (requestTitle, error) {
	none := requestTitle{}
	if title.MediaType == "album" {
		album, err := a.findAlbum(ctx, title.AlbumID)
		if err != nil {
			return none, err
		}
		found, err := a.discoverAlbums(ctx, actor, "", []catalogueAlbum{album.catalogueAlbum})
		if err != nil {
			return none, err
		}
		if len(found[0].Availability) == 0 {
			return none, notOnAServer
		}
		return album.requestTitle(), nil
	}
	details, _, err := a.titleDetails(ctx, title.MediaType, title.TMDBID, tvdb)
	switch {
	case errors.Is(err, errTMDBNotFound):
		return none, &requestProblem{404, "TITLE_NOT_FOUND", "No such title"}
	case err != nil:
		return none, &requestProblem{503, "TMDB_UNAVAILABLE", "TMDB can't be reached right now; try again later"}
	}
	if err := a.fillAvailability(ctx, actor, "", []*discoverTitle{&details.discoverTitle}); err != nil {
		return none, err
	}
	if len(details.Availability) == 0 {
		return none, notOnAServer
	}
	return details.requestTitle(title.MediaType), nil
}

var notOnAServer = &requestProblem{409, "NOT_ON_A_SERVER", "Problems can be reported only for titles on a media server"}

var errIssueCategory = errors.New("issue category requires a different attachment")

func (a *App) editIssue(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	id, ok := issueID(w, r)
	if !ok {
		return
	}
	var in struct {
		Subject    string `json:"subject"`
		Kind       string `json:"kind"`
		Revision   int64  `json:"revision"`
		Attachment *struct {
			titleRef
			TVDBID *int64 `json:"tvdb_id"`
		} `json:"attachment"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	in.Subject = strings.TrimSpace(in.Subject)
	if n := utf8.RuneCountInString(in.Subject); n < 1 || n > issueSubjectMax || in.Revision < 1 ||
		issueKindLabels[in.Kind] == "" {
		fail(w, 400, "INVALID_ISSUE", "Enter a title of up to 120 characters and choose a category")
		return
	}
	ctx, access := r.Context(), bearer(r)
	var attached requestTitle
	if attachment := in.Attachment; attachment != nil {
		if attachment.MediaType != "" {
			if !attachment.valid() || !slices.Contains(issueKinds[attachment.MediaType], in.Kind) ||
				attachment.TVDBID != nil && (attachment.MediaType != "tv" || *attachment.TVDBID < 1) {
				fail(w, 400, "INVALID_ISSUE", "Choose a valid movie, show or album and a category for it")
				return
			}
			if err := a.readOnly(ctx, func(tx *sql.Tx) error {
				_, st, err := actingIssue(ctx, tx, actor.UUID, access, id, true)
				if err == nil && st.Revision != in.Revision {
					return ErrConflict
				}
				return err
			}); err != nil {
				issueError(w, err)
				return
			}
			attached, ok = a.resolveIssueTitle(w, r, actor, attachment.titleRef, attachment.TVDBID)
			if !ok {
				return
			}
		} else if attachment.titleRef != (titleRef{}) || attachment.TVDBID != nil {
			fail(w, 400, "INVALID_ISSUE", "Choose a valid movie, show or album")
			return
		}
	}
	if in.Kind == "account" {
		a.issueWebhookMu.Lock()
		defer a.issueWebhookMu.Unlock()
	}
	err := a.store.write(ctx, func(tx *sql.Tx) error {
		_, st, err := actingIssue(ctx, tx, actor.UUID, access, id, true)
		if err != nil {
			return err
		}
		if st.Revision != in.Revision {
			return ErrConflict
		}
		title, before, err := readIssueDetailsSnapshot(ctx, tx, id)
		if err != nil {
			return err
		}
		next, mediaType := title, ""
		if before.MediaType != nil {
			mediaType = *before.MediaType
		}
		now := utcTimestamp(time.Now())
		if attachment := in.Attachment; attachment != nil {
			next, mediaType = sql.NullInt64{}, attachment.MediaType
			if attachment.MediaType != "" {
				next.Int64, err = saveRequestTitle(ctx, tx, attached, now)
				if err != nil {
					return err
				}
				next.Valid = true
			}
		}
		if !slices.Contains(issueKinds[mediaType], in.Kind) {
			return errIssueCategory
		}
		visibility := st.Visibility
		if in.Kind == "account" {
			visibility = "private"
		}
		if before.Subject == in.Subject && before.Kind == in.Kind && title == next && st.Visibility == visibility {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE media_issues SET subject=?,kind=?,title_id=?,visibility=?,
		 season_number=CASE WHEN ? THEN season_number END,episode_number=CASE WHEN ? THEN episode_number END,
		 disc_number=CASE WHEN ? THEN disc_number END,track_number=CASE WHEN ? THEN track_number END,
		 revision=revision+1,updated_at=? WHERE id=?`, in.Subject, in.Kind, next, visibility, title == next, title == next, title == next, title == next, now, id); err != nil {
			return err
		}
		if visibility != st.Visibility {
			if err := pruneIssueFollowerNotices(ctx, tx); err != nil {
				return err
			}
		}
		_, after, err := readIssueDetailsSnapshot(ctx, tx, id)
		if err != nil {
			return err
		}
		oldDetails, err := json.Marshal(before)
		if err != nil {
			return err
		}
		newDetails, err := json.Marshal(after)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO media_issue_details_edits(issue_id,revision,edited_by,edited_at,public,before_details,after_details) VALUES(?,?,?,?,?,?,?)",
			id, st.Revision+1, actor.UUID, now, st.Visibility == "public" && visibility == "public", string(oldDetails), string(newDetails)); err != nil {
			return err
		}
		return auditDetails(ctx, tx, actor.UUID, "issue.edit", map[string]any{"issue_id": id, "kind": in.Kind, "visibility": visibility, "attachment_changed": title != next})
	})
	if errors.Is(err, errIssueCategory) {
		fail(w, 400, "INVALID_ISSUE_CATEGORY", "Choose a category that matches the attached content")
		return
	}
	if err != nil {
		issueError(w, err)
		return
	}
	respond(w, 200, map[string]int64{"id": id})
}

type issueDetailsSnapshot struct {
	Subject    string  `json:"subject"`
	Kind       string  `json:"kind"`
	Title      *string `json:"title"`
	Artist     *string `json:"artist"`
	MediaType  *string `json:"media_type"`
	TMDBID     *int64  `json:"tmdb_id"`
	AlbumID    *string `json:"album_id"`
	Year       *int    `json:"year"`
	Season     *int    `json:"season"`
	Episode    *int    `json:"episode"`
	Disc       *int    `json:"disc"`
	Track      *int    `json:"track"`
	Visibility string  `json:"visibility"`
}

func readIssueDetailsSnapshot(ctx context.Context, tx *sql.Tx, id int64) (sql.NullInt64, issueDetailsSnapshot, error) {
	var snapshot issueDetailsSnapshot
	var titleID sql.NullInt64
	err := tx.QueryRowContext(ctx, `SELECT i.title_id,i.subject,i.kind,t.title,t.artist,t.media_type,t.tmdb_id,t.album_id,t.year,i.season_number,i.episode_number,i.disc_number,i.track_number,i.visibility
	 FROM media_issues i LEFT JOIN request_titles t ON t.id=i.title_id WHERE i.id=?`, id).
		Scan(&titleID, &snapshot.Subject, &snapshot.Kind, &snapshot.Title, &snapshot.Artist, &snapshot.MediaType, &snapshot.TMDBID, &snapshot.AlbumID, &snapshot.Year, &snapshot.Season, &snapshot.Episode, &snapshot.Disc, &snapshot.Track, &snapshot.Visibility)
	return titleID, snapshot, err
}

type issueDetailsEditView struct {
	issuePostEditView
	First  bool            `json:"first"`
	Before json.RawMessage `json:"before"`
	After  json.RawMessage `json:"after"`
}

func (a *App) issueDetailsEdits(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	id, ok := issueID(w, r)
	if !ok {
		return
	}
	var before int64
	if raw := r.URL.Query().Get("before"); raw != "" {
		var err error
		before, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || before < 2 {
			fail(w, 400, "INVALID_ISSUE", "Provide a valid edit revision")
			return
		}
	}
	ctx := r.Context()
	const pageSize = 20
	edits := make([]issueDetailsEditView, 0, pageSize+1)
	err := a.readOnly(ctx, func(tx *sql.Tx) error {
		viewer, st, err := issueAccess(ctx, tx, actor.UUID, bearer(r), id)
		if err != nil {
			return err
		}
		authorized := viewer.Moderator || viewer.UUID == st.Reporter
		rows, err := tx.QueryContext(ctx, `SELECT e.revision,
		 CASE WHEN i.anonymous AND NOT ? AND e.edited_by=i.reported_by THEN ? ELSE `+humanNameSQL("u")+` END,
		 e.edited_at,e.before_details,e.after_details,
		 e.revision=(SELECT min(revision) FROM media_issue_details_edits WHERE issue_id=e.issue_id)
		 FROM media_issue_details_edits e JOIN media_issues i ON i.id=e.issue_id
		 LEFT JOIN user_accounts u ON u.uuid=e.edited_by
		 WHERE e.issue_id=? AND (? OR e.public) AND (?=0 OR e.revision<?)
		 ORDER BY e.revision DESC LIMIT ?`, st.SeeReporter, anonymousName, id, authorized, before, before, pageSize+1)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var edit issueDetailsEditView
			var editor sql.NullString
			var previous, current string
			if err := rows.Scan(&edit.Revision, &editor, &edit.EditedAt, &previous, &current, &edit.First); err != nil {
				return err
			}
			edit.Editor = nullText(editor)
			edit.Before, edit.After = json.RawMessage(previous), json.RawMessage(current)
			edits = append(edits, edit)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		return rows.Close()
	})
	if err != nil {
		issueError(w, err)
		return
	}
	var next *int64
	if len(edits) > pageSize {
		edits = edits[:pageSize]
		next = &edits[pageSize-1].Revision
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, 200, struct {
		Edits []issueDetailsEditView `json:"edits"`
		Next  *int64                 `json:"next_before"`
	}{edits, next})
}
