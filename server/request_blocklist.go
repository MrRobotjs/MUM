package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// The request blocklist: titles that must not be requested, kept by people
// with Block Titles. Nobody can request a blocked title, members don't see it in
// Discover, and blocking it declines its pending requests.

const blockReasonMax = 200

// fillBlocked marks the titles on the blocklist.
func (a *App) fillBlocked(ctx context.Context, titles []*discoverTitle) error {
	if len(titles) == 0 {
		return nil
	}
	pairs, args := []string{}, []any{}
	for _, t := range titles {
		t.Blocked, t.blockedReason = false, nil
		pairs, args = append(pairs, "(t.media_type=? AND t.tmdb_id=?)"), append(args, t.MediaType, t.TMDBID)
	}
	rows, err := a.store.reader.QueryContext(ctx, `SELECT t.media_type,t.tmdb_id,b.reason FROM request_blocklist b JOIN request_titles t ON t.id=b.title_id
	 WHERE `+strings.Join(pairs, " OR "), args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var kind string
		var tmdb int64
		var reason sql.NullString
		if err := rows.Scan(&kind, &tmdb, &reason); err != nil {
			return err
		}
		for _, t := range titles {
			if t.MediaType == kind && t.TMDBID == tmdb {
				t.Blocked, t.blockedReason = true, nullText(reason)
			}
		}
	}
	return rows.Err()
}

// visibleTitles leaves blocked titles out for anyone who can't unblock them.
func visibleTitles(actor Principal, titles []*discoverTitle) []*discoverTitle {
	if actor.can("block_titles") {
		return titles
	}
	return slices.DeleteFunc(titles, func(t *discoverTitle) bool { return t.Blocked })
}

// visibleAlbums does the same for albums.
func visibleAlbums(actor Principal, albums []discoverAlbum) []discoverAlbum {
	if actor.can("block_titles") {
		return albums
	}
	return slices.DeleteFunc(albums, func(v discoverAlbum) bool { return v.Blocked })
}

// blockedTitle has a TMDB ID for a movie or show, and an album ID and artist
// for an album.
type blockedTitle struct {
	MediaType string  `json:"media_type"`
	TMDBID    *int64  `json:"tmdb_id"`
	AlbumID   *string `json:"album_id"`
	TVDBID    *int64  `json:"tvdb_id"`
	Title     string  `json:"title"`
	Artist    *string `json:"artist"`
	Year      *int    `json:"year"`
	PosterURL *string `json:"poster_url"`
	Reason    *string `json:"reason"`
	BlockedBy *string `json:"blocked_by"`
	CreatedAt string  `json:"created_at"`
	UpdatedAt string  `json:"updated_at"`
}

// listBlocklist serves GET /api/admin-requests/blocklist, newest first.
func (a *App) listBlocklist(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "block_titles")
	if !ok {
		return
	}
	session, err := a.sessionID(r)
	if err != nil {
		fail(w, 401, "UNAUTHENTICATED", "Sign in required")
		return
	}
	titles := []blockedTitle{}
	err = a.readOnly(r.Context(), func(tx *sql.Tx) error {
		if err := sessionPermission(r.Context(), tx, actor.UUID, bearer(r), "block_titles"); err != nil {
			return err
		}
		rows, err := tx.QueryContext(r.Context(), `SELECT t.media_type,t.tmdb_id,t.album_id,t.tvdb_id,t.title,t.artist,t.year,coalesce(t.poster,''),b.reason,`+humanNameSQL("u")+`,b.created_at,b.updated_at
		 FROM request_blocklist b JOIN request_titles t ON t.id=b.title_id LEFT JOIN user_accounts u ON u.uuid=b.blocked_by ORDER BY b.created_at DESC,b.title_id DESC LIMIT 2000`)
		if err != nil {
			return err
		}
		defer rows.Close()
		now := time.Now()
		for rows.Next() {
			var b blockedTitle
			var tvdb, year sql.NullInt64
			var reason, by sql.NullString
			var poster string
			if err := rows.Scan(&b.MediaType, &b.TMDBID, &b.AlbumID, &tvdb, &b.Title, &b.Artist, &year, &poster, &reason, &by, &b.CreatedAt, &b.UpdatedAt); err != nil {
				return err
			}
			b.TVDBID, b.Year, b.Reason, b.BlockedBy = nullInt64(tvdb), nullInt(year), nullText(reason), nullText(by)
			if validImageRef(poster) {
				b.PosterURL = a.discoverImageURL(session, poster, now)
			}
			titles = append(titles, b)
		}
		return rows.Err()
	})
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"titles": titles})
}

// titleToBlock describes the title being blocked, answering itself when it
// can't.
func (a *App) titleToBlock(w http.ResponseWriter, r *http.Request, title titleRef, tvdb *int64) (requestTitle, bool) {
	if title.MediaType == "album" {
		album, ok := a.albumOrFail(w, r, title.AlbumID)
		if !ok {
			return requestTitle{}, false
		}
		return album.requestTitle(), true
	}
	details, _, err := a.titleDetails(r.Context(), title.MediaType, title.TMDBID, tvdb)
	switch {
	case errors.Is(err, errTMDBNotFound):
		fail(w, 404, "TITLE_NOT_FOUND", "No such title")
		return requestTitle{}, false
	case err != nil:
		fail(w, 503, "TMDB_UNAVAILABLE", "Blocking needs TMDB or an Arr app that takes requests, and neither can be reached right now")
		return requestTitle{}, false
	}
	return details.requestTitle(title.MediaType), true
}

// blockTitle serves PUT /api/admin-requests/blocklist with {media_type,
// tmdb_id or album_id, tvdb_id, reason}. Blocking a blocked title changes its
// reason.
// Pending requests for the title are declined and their requesters told;
// approved and finished ones are left alone.
func (a *App) blockTitle(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "block_titles")
	if !ok {
		return
	}
	var in struct {
		titleRef
		TVDBID *int64 `json:"tvdb_id"`
		Reason string `json:"reason"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if !in.valid() || in.TVDBID != nil && (in.MediaType != "tv" || !validTMDBID(*in.TVDBID)) ||
		utf8.RuneCountInString(in.Reason) > blockReasonMax {
		fail(w, 400, "INVALID_BLOCK", "Choose a movie, show or album; a reason is at most 200 characters")
		return
	}
	blocked, ok := a.titleToBlock(w, r, in.titleRef, in.TVDBID)
	if !ok {
		return
	}
	var reason any
	declineReason := "Blocked"
	if in.Reason != "" {
		reason, declineReason = in.Reason, "Blocked: "+in.Reason
	}
	declined := []int64{}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := sessionPermission(r.Context(), tx, actor.UUID, bearer(r), "block_titles"); err != nil {
			return err
		}
		now := utcTimestamp(time.Now())
		title, err := saveRequestTitle(r.Context(), tx, blocked, now)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(r.Context(), `INSERT INTO request_blocklist(title_id,reason,blocked_by,created_at,updated_at) VALUES(?,?,?,?,?)
		 ON CONFLICT(title_id) DO UPDATE SET reason=excluded.reason,updated_at=excluded.updated_at`, title, reason, actor.UUID, now, now); err != nil {
			return err
		}
		rows, err := tx.QueryContext(r.Context(), "SELECT id FROM media_requests WHERE title_id=? AND status='pending' ORDER BY id", title)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			declined = append(declined, id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, id := range declined {
			if _, err := tx.ExecContext(r.Context(), `UPDATE media_requests SET status='declined',decided_by=?,decided_at=?,decline_reason=?,failure_code=NULL,revision=revision+1,updated_at=? WHERE id=?`,
				actor.UUID, now, declineReason, now, id); err != nil {
				return err
			}
			if _, err := tx.ExecContext(r.Context(), "DELETE FROM request_handoffs WHERE request_id=?", id); err != nil {
				return err
			}
			if err := resolveRequestNotices(r.Context(), tx, id, noticeRequestPending, noticeRequestFailed); err != nil {
				return err
			}
			if err := notifyRequesters(r.Context(), tx, id, noticeRequestDeclined); err != nil {
				return err
			}
		}
		return auditDetails(r.Context(), tx, actor.UUID, "request.block", blocked.describe(map[string]any{"reason": reason, "declined": declined}))
	})
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, blocked.describe(map[string]any{"declined": len(declined)}))
}

// unblockTitle serves DELETE /api/admin-requests/blocklist/{kind}/{title};
// title is the TMDB ID of a movie or show, or the MusicBrainz ID of an album.
// Requests it declined stay declined.
func (a *App) unblockTitle(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "block_titles")
	if !ok {
		return
	}
	title := titleRef{MediaType: r.PathValue("kind")}
	if title.MediaType == "album" {
		title.AlbumID = r.PathValue("title")
	} else {
		// Anything but a number stays 0, which isn't a title.
		title.TMDBID, _ = strconv.ParseInt(r.PathValue("title"), 10, 64)
	}
	if !title.valid() {
		fail(w, 400, "INVALID_BLOCK", "Choose a movie, show or album")
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := sessionPermission(r.Context(), tx, actor.UUID, bearer(r), "block_titles"); err != nil {
			return err
		}
		result, err := tx.ExecContext(r.Context(), "DELETE FROM request_blocklist WHERE title_id=(SELECT t.id FROM request_titles t WHERE "+titleRefSQL+")", title.args()...)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n == 0 {
			if err == nil {
				err = ErrNotFound
			}
			return err
		}
		return auditDetails(r.Context(), tx, actor.UUID, "request.unblock", title.describe(map[string]any{}))
	})
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, title.describe(map[string]any{}))
}
