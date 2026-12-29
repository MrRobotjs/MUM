package main

import (
	"context"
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
	titleRef
	Is4K bool `json:"is_4k"`
}

func (in followInput) valid() bool {
	return in.titleRef.valid() && !(in.MediaType == "album" && in.Is4K)
}

var errNothingToFollow = errors.New("no open request to follow")

// newFollow is someone following the open requests for a title.
type newFollow struct {
	actor string
	input followInput
	// authority checks, inside the write, that actor is still signed in.
	authority func(ctx context.Context, tx *sql.Tx) error
	// discordUser is who hears from the bot how the requests go.
	discordUser string
}

// saveFollow follows the open requests and answers with their IDs, or why
// there is nothing to follow.
func (a *App) saveFollow(ctx context.Context, n newFollow) ([]any, error) {
	if !a.requestLimits.allow(n.actor, time.Now()) {
		return nil, requestsTooFast
	}
	in, followed := n.input, []any{}
	err := a.store.write(ctx, func(tx *sql.Tx) error {
		followed = followed[:0]
		if err := n.authority(ctx, tx); err != nil {
			return err
		}
		if err := requireRequestPermission(ctx, tx, n.actor, in.MediaType, in.Is4K); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `SELECT r.id FROM media_requests r JOIN request_titles t ON t.id=r.title_id
		 WHERE `+titleRefSQL+` AND r.is_4k=? AND r.status IN `+openRequestStatuses+` AND r.requested_by<>? ORDER BY r.id`,
			append(in.args(), in.Is4K, n.actor)...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				return err
			}
			followed = append(followed, id)
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return err
		}
		if len(followed) == 0 {
			return errNothingToFollow
		}
		now := utcTimestamp(time.Now())
		for _, id := range followed {
			if _, err := tx.ExecContext(ctx, "INSERT INTO media_request_followers(request_id,user_uuid,created_at) VALUES(?,?,?) ON CONFLICT DO NOTHING", id, n.actor, now); err != nil {
				return err
			}
			if n.discordUser == "" {
				continue
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO discord_request_people(request_id,discord_user_id,told) SELECT id,?,CASE status WHEN 'pending' THEN 'pending' ELSE 'approved' END FROM media_requests WHERE id=? ON CONFLICT DO NOTHING`, n.discordUser, id); err != nil {
				return err
			}
		}
		return auditDetails(ctx, tx, n.actor, "request.follow", in.describe(map[string]any{"is_4k": in.Is4K, "request_ids": followed}))
	})
	switch {
	case errors.Is(err, errNothingToFollow):
		return nil, &requestProblem{409, "NOTHING_TO_FOLLOW", "There's no request of someone else's to follow"}
	case errors.Is(err, errNo4KApp):
		return nil, &requestProblem{409, "NO_4K_APP", "4K requests need a default 4K app"}
	case errors.Is(err, ErrForbidden):
		return nil, &requestProblem{403, "REQUEST_NOT_ALLOWED", "You can't follow this request"}
	}
	return followed, err
}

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
		fail(w, 400, "INVALID_REQUEST", "Choose a movie, a show or an album")
		return
	}
	followed, err := a.saveFollow(r.Context(), newFollow{actor: actor.UUID, input: in, authority: func(ctx context.Context, tx *sql.Tx) error {
		return accountPreferenceAuthority(ctx, tx, actor.UUID, bearer(r))
	}})
	if err != nil {
		failRequest(w, err)
		return
	}
	views, err := a.readRequests(r.Context(), a.store.reader, actor.UUID, session, len(followed), requestFilters{where: "r.id IN (" + strings.TrimSuffix(strings.Repeat("?,", len(followed)), ",") + ")", args: followed})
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
		fail(w, 400, "INVALID_REQUEST", "Choose a movie, a show or an album")
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := accountPreferenceAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
			return err
		}
		result, err := tx.ExecContext(r.Context(), `DELETE FROM media_request_followers WHERE user_uuid=? AND request_id IN (
		 SELECT r.id FROM media_requests r JOIN request_titles t ON t.id=r.title_id
		 WHERE `+titleRefSQL+` AND r.is_4k=? AND r.status IN `+openRequestStatuses+`)`, append(append([]any{actor.UUID}, in.args()...), in.Is4K)...)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return ErrNotFound
		}
		return auditDetails(r.Context(), tx, actor.UUID, "request.unfollow", in.describe(map[string]any{"is_4k": in.Is4K}))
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
