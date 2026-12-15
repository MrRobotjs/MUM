package main

import (
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

func (a *App) resolveIssueTitle(w http.ResponseWriter, r *http.Request, actor Principal, mediaType string, tmdb int64, tvdb *int64) (discoverDetails, bool) {
	if !a.discoverAvailable(w, r) {
		return discoverDetails{}, false
	}
	details, _, err := a.titleDetails(r.Context(), mediaType, tmdb, tvdb)
	switch {
	case errors.Is(err, errTMDBNotFound):
		fail(w, 404, "TITLE_NOT_FOUND", "No such title")
		return discoverDetails{}, false
	case err != nil:
		fail(w, 503, "TMDB_UNAVAILABLE", "TMDB can't be reached right now; try again later")
		return discoverDetails{}, false
	}
	if err := a.fillAvailability(r.Context(), actor, "", []*discoverTitle{&details.discoverTitle}); err != nil {
		domainError(w, err)
		return discoverDetails{}, false
	}
	if len(details.Availability) == 0 {
		fail(w, 409, "NOT_ON_A_SERVER", "Problems can be reported only for titles on a media server")
		return discoverDetails{}, false
	}
	return details, true
}

var errIssueCategory = errors.New("issue category requires a different attachment")

func (a *App) editIssue(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r, false)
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
			MediaType string `json:"media_type"`
			TMDBID    int64  `json:"tmdb_id"`
			TVDBID    *int64 `json:"tvdb_id"`
		} `json:"attachment"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	in.Subject = strings.TrimSpace(in.Subject)
	if n := utf8.RuneCountInString(in.Subject); n < 1 || n > issueSubjectMax || in.Revision < 1 ||
		(!slices.Contains(titleIssueKinds, in.Kind) && !slices.Contains(generalIssueKinds, in.Kind)) {
		fail(w, 400, "INVALID_ISSUE", "Enter a title of up to 120 characters and choose a category")
		return
	}
	ctx, access := r.Context(), bearer(r)
	var details discoverDetails
	if attachment := in.Attachment; attachment != nil {
		if attachment.MediaType != "" {
			if (attachment.MediaType != "movie" && attachment.MediaType != "tv") ||
				attachment.TMDBID < 1 || attachment.TMDBID > 2147483648 || !slices.Contains(titleIssueKinds, in.Kind) ||
				attachment.TVDBID != nil && (attachment.MediaType != "tv" || *attachment.TVDBID < 1) {
				fail(w, 400, "INVALID_ISSUE", "Choose a valid movie or show and a category for it")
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
			details, ok = a.resolveIssueTitle(w, r, actor, attachment.MediaType, attachment.TMDBID, attachment.TVDBID)
			if !ok {
				return
			}
		} else if attachment.TMDBID != 0 || attachment.TVDBID != nil {
			fail(w, 400, "INVALID_ISSUE", "Choose a valid movie or show")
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
		var title sql.NullInt64
		if err := tx.QueryRowContext(ctx, "SELECT title_id FROM media_issues WHERE id=?", id).Scan(&title); err != nil {
			return err
		}
		next := title
		now := utcTimestamp(time.Now())
		if attachment := in.Attachment; attachment != nil {
			next = sql.NullInt64{}
			if attachment.MediaType != "" {
				next.Int64, err = saveRequestTitle(ctx, tx, attachment.MediaType, details, now)
				if err != nil {
					return err
				}
				next.Valid = true
			}
		}
		kinds := generalIssueKinds
		if next.Valid {
			kinds = titleIssueKinds
		}
		if !slices.Contains(kinds, in.Kind) {
			return errIssueCategory
		}
		visibility := st.Visibility
		if in.Kind == "account" {
			visibility = "private"
		}
		if _, err := tx.ExecContext(ctx, `UPDATE media_issues SET subject=?,kind=?,title_id=?,visibility=?,
		 season_number=CASE WHEN ? THEN season_number END,episode_number=CASE WHEN ? THEN episode_number END,
		 revision=revision+1,updated_at=? WHERE id=?`, in.Subject, in.Kind, next, visibility, title == next, title == next, now, id); err != nil {
			return err
		}
		if visibility != st.Visibility {
			if err := pruneIssueFollowerNotices(ctx, tx); err != nil {
				return err
			}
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
