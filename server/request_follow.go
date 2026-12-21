package main

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"
)

// Following a request: anyone who could request a title may follow the open
// requests someone else made for it, in the same quality. A follower gets the
// request's notices and sees it with their own requests. Following never
// changes the request, never counts against a limit and never makes the
// request the follower's.

// followInput names the title and quality to follow or leave.
type followInput struct {
	MediaType string `json:"media_type"`
	TMDBID    int64  `json:"tmdb_id"`
	Is4K      bool   `json:"is_4k"`
}

func (in followInput) valid() bool {
	return (in.MediaType == "movie" || in.MediaType == "tv") && validTMDBID(in.TMDBID)
}

var errNothingToFollow = errors.New("no open request to follow")

// followRequests serves POST /api/requests/follow and answers with the
// requests now followed.
func (a *App) followRequests(w http.ResponseWriter, r *http.Request) {
	actor, session, ok := a.discoverPrincipal(w, r)
	if !ok {
		return
	}
	var in followInput
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if !in.valid() {
		fail(w, 400, "INVALID_REQUEST", "Choose a movie or a show")
		return
	}
	if !a.requestLimits.allow(actor.UUID, time.Now()) {
		w.Header().Set("Retry-After", "3600")
		fail(w, 429, "REQUEST_RATE_LIMITED", "Too many requests this hour; try again later")
		return
	}
	var followed []any
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		followed = followed[:0]
		if err := accountPreferenceAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
			return err
		}
		if err := requireRequestPermission(r.Context(), tx, actor.UUID, in.MediaType, in.Is4K); err != nil {
			return err
		}
		rows, err := tx.QueryContext(r.Context(), `SELECT r.id FROM media_requests r JOIN request_titles t ON t.id=r.title_id
		 WHERE t.media_type=? AND t.tmdb_id=? AND r.is_4k=? AND r.status IN `+openRequestStatuses+` AND r.requested_by<>? ORDER BY r.id`,
			in.MediaType, in.TMDBID, in.Is4K, actor.UUID)
		if err != nil {
			return err
		}
		var ids []int64
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, id)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		if len(ids) == 0 {
			return errNothingToFollow
		}
		now := utcTimestamp(time.Now())
		for _, id := range ids {
			if _, err := tx.ExecContext(r.Context(), "INSERT INTO media_request_followers(request_id,user_uuid,created_at) VALUES(?,?,?) ON CONFLICT DO NOTHING", id, actor.UUID, now); err != nil {
				return err
			}
			followed = append(followed, id)
		}
		return auditDetails(r.Context(), tx, actor.UUID, "request.follow", map[string]any{"media_type": in.MediaType, "tmdb_id": in.TMDBID, "is_4k": in.Is4K, "request_ids": followed})
	})
	switch {
	case errors.Is(err, errNothingToFollow):
		fail(w, 409, "NOTHING_TO_FOLLOW", "There's no request of someone else's to follow")
		return
	case errors.Is(err, errNo4KServer):
		fail(w, 409, "NO_4K_SERVER", "4K requests need a default 4K server")
		return
	case errors.Is(err, ErrForbidden):
		fail(w, 403, "REQUEST_NOT_ALLOWED", "You can't follow this request")
		return
	case err != nil:
		domainError(w, err)
		return
	}
	views, err := a.readRequests(r.Context(), a.store.reader, actor.UUID, session, len(followed), "r.id IN ("+strings.TrimSuffix(strings.Repeat("?,", len(followed)), ",")+")", followed...)
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"requests": views})
}

// unfollowRequests serves POST /api/requests/unfollow: the caller stops
// following the title's open requests in that quality.
func (a *App) unfollowRequests(w http.ResponseWriter, r *http.Request) {
	actor, _, ok := a.discoverPrincipal(w, r)
	if !ok {
		return
	}
	var in followInput
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if !in.valid() {
		fail(w, 400, "INVALID_REQUEST", "Choose a movie or a show")
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := accountPreferenceAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
			return err
		}
		result, err := tx.ExecContext(r.Context(), `DELETE FROM media_request_followers WHERE user_uuid=? AND request_id IN (
		 SELECT r.id FROM media_requests r JOIN request_titles t ON t.id=r.title_id
		 WHERE t.media_type=? AND t.tmdb_id=? AND r.is_4k=? AND r.status IN `+openRequestStatuses+`)`, actor.UUID, in.MediaType, in.TMDBID, in.Is4K)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return ErrNotFound
		}
		return auditDetails(r.Context(), tx, actor.UUID, "request.unfollow", map[string]any{"media_type": in.MediaType, "tmdb_id": in.TMDBID, "is_4k": in.Is4K})
	})
	switch {
	case errors.Is(err, ErrNotFound):
		fail(w, 404, "NOT_FOLLOWING", "You aren't following a request for this")
	case err != nil:
		domainError(w, err)
	default:
		respond(w, 200, map[string]any{"outcome": "unfollowed"})
	}
}
