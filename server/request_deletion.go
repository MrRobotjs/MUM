package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"app/server/arrapps/arrapp"
)

type requestDeletionView struct {
	CreatedAt string `json:"created_at"`
	Revision  int64  `json:"revision"`
	Mode      string `json:"mode"`
	AppName   string `json:"app_name"`
	Action    string `json:"action"`
	CanRemove bool   `json:"can_remove"`
	Reason    string `json:"reason"`
	Blocked   bool   `json:"blocked"`
	Token     string `json:"token"`
}

type requestDeletionPlan struct {
	requestDeletionView
	id, appID, remoteID int64
	kind, url, key      string
	want                arrapp.Request
	operation, state    string
}

// A confirmation is valid only for the same request, handoff, app settings
// and permissions. A reused SQLite row ID alone never identifies a request.
func readRequestDeletion(ctx context.Context, tx *sql.Tx, id int64, user, access, ownOperation string) (requestDeletionPlan, error) {
	p := requestDeletionPlan{id: id}
	if err := accountPreferenceAuthority(ctx, tx, user, access); err != nil {
		return p, err
	}
	if err := requirePermission(ctx, tx, user, "delete_requests"); err != nil {
		return p, err
	}
	settings, err := readDiscoverSettings(ctx, tx)
	if err != nil {
		return p, err
	}
	if !settings.Enabled {
		return p, ErrForbidden
	}
	var status, stage string
	var busy, added, enabled, shared bool
	var appRevision, started int64
	err = tx.QueryRowContext(ctx, `SELECT r.revision,r.status,r.created_at,r.media_type,
 coalesce(t.tmdb_id,0),coalesce(t.tvdb_id,0),coalesce(t.album_id,''),
 coalesce(h.stage,''),h.runner_id IS NOT NULL,coalesce(h.remote_id,0),coalesce(h.added_by_request,0),
 coalesce(a.id,0),coalesce(a.name,''),coalesce(a.kind,''),coalesce(a.url,''),coalesce(a.api_key,''),
 coalesce(a.enabled,0),coalesce(a.revision,0),coalesce(a.request_deletion,'mum'),
 coalesce(d.operation,''),coalesce(d.state,''),coalesce(d.started_at,0),
 EXISTS(SELECT 1 FROM media_requests other LEFT JOIN request_handoffs oh ON oh.request_id=other.id
 WHERE other.id<>r.id AND other.status IN ('pending','approved','processing','failed')
 AND ((other.title_id=r.title_id AND other.is_4k=r.is_4k) OR (oh.app_id=h.app_id AND oh.remote_id=h.remote_id)))
 FROM media_requests r JOIN request_titles t ON t.id=r.title_id
 LEFT JOIN request_handoffs h ON h.request_id=r.id
 LEFT JOIN arr_apps a ON a.id=h.app_id AND a.kind=h.kind AND a.is_4k=r.is_4k
 LEFT JOIN request_removals d ON d.request_id=r.id WHERE r.id=?`, id).Scan(
		&p.Revision, &status, &p.CreatedAt, &p.Action, &p.want.TMDBID, &p.want.TVDBID, &p.want.AlbumID,
		&stage, &busy, &p.remoteID, &added, &p.appID, &p.AppName, &p.kind, &p.url, &p.key,
		&enabled, &appRevision, &p.Mode, &p.operation, &p.state, &started, &shared)
	if err != nil {
		return p, err
	}
	if p.Action == "tv" {
		p.Action = "seasons"
		rows, err := tx.QueryContext(ctx, "SELECT season_number FROM media_request_seasons WHERE request_id=? ORDER BY season_number", id)
		if err != nil {
			return p, err
		}
		defer rows.Close()
		for rows.Next() {
			var season int
			if err := rows.Scan(&season); err != nil {
				return p, err
			}
			p.want.Seasons = append(p.want.Seasons, season)
		}
		if err := rows.Err(); err != nil {
			return p, err
		}
	}
	permitted, err := hasPermission(ctx, tx, user, "remove_requested_media")
	if err != nil {
		return p, err
	}
	switch {
	case p.operation != "" && p.operation != ownOperation:
		p.Mode = "mum"
		p.Blocked = p.state == "sending" && time.Now().Unix()-started < 90
		switch {
		case p.Blocked:
			p.Reason = "Removal is in progress. Check again shortly."
		case p.state == "removed":
			p.Reason = "The Arr change succeeded. Only the MUM request remains."
		default:
			p.Reason = "The previous removal could not be confirmed. Check the Arr app before deleting only the MUM request. MUM will not send the removal again."
		}
	case busy || stage == "adding" || stage == "monitoring":
		p.Blocked = true
		p.Reason = "The handoff is in progress or unresolved. Resolve it before deleting this request."
	case stage != "done" || p.appID == 0:
		p.Mode = "mum"
	case status == "completed":
		p.Mode = "mum"
		p.Reason = "Completed media will stay in the Arr app."
	case !added || shared || status != "processing":
		p.Mode = "mum"
		p.Reason = "This media is shared or MUM cannot verify that this request added it. Only the request will be deleted."
	case p.Mode == "mum":
	case !enabled:
		p.Blocked = p.Mode == "both"
		p.Reason = "The Arr app is disabled. No media can be removed."
	case !permitted:
		p.Blocked = p.Mode == "both"
		p.Reason = "Removing media requires the Remove Requested Media permission."
	default:
		p.CanRemove = true
	}
	if !p.CanRemove {
		p.Action = ""
	}
	p.Token = tokenHash(fmt.Sprintf("%q:%d:%q:%d:%d:%d:%q:%q:%v:%v:%q", user, id, p.CreatedAt, p.appID, p.remoteID, appRevision, status, stage, p.want, p.requestDeletionView, ownRemovalState(p, ownOperation)))
	return p, nil
}

func ownRemovalState(p requestDeletionPlan, own string) string {
	if p.operation == own {
		return ""
	}
	return p.operation + p.state
}

func (a *App) requestDeletion(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "delete_requests")
	if !ok || !a.discoverAvailable(w, r) {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("request"), 10, 64)
	if err != nil || id < 1 {
		domainError(w, ErrNotFound)
		return
	}
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	p, err := readRequestDeletion(r.Context(), tx, id, actor.UUID, bearer(r), "")
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, p.requestDeletionView)
}

func (p requestDeletionPlan) clear(ctx context.Context, tx *sql.Tx, user string, removed bool) error {
	result, err := tx.ExecContext(ctx, "DELETE FROM media_requests WHERE id=? AND revision=?", p.id, p.Revision)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return errors.Join(err, ErrConflict)
	}
	return auditDetails(ctx, tx, user, "request.delete", map[string]any{"request_id": p.id, "app_id": p.appID, "removed_media": removed, "operation": p.operation, "removal_state": p.state})
}

func (a *App) deleteRequest(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "delete_requests")
	if !ok || !a.discoverAvailable(w, r) {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("request"), 10, 64)
	if err != nil || id < 1 {
		domainError(w, ErrNotFound)
		return
	}
	var input struct {
		Revision int64  `json:"revision"`
		Token    string `json:"token"`
		Remove   *bool  `json:"remove_media"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if input.Revision < 1 || input.Remove == nil || input.Token == "" {
		fail(w, 400, "INVALID_DELETION", "Confirm the current request and removal choice.")
		return
	}
	var p requestDeletionPlan
	user, access := actor.UUID, bearer(r)
	ctx := r.Context()
	err = a.store.write(ctx, func(tx *sql.Tx) error {
		var err error
		p, err = readRequestDeletion(ctx, tx, id, user, access, "")
		if err != nil {
			return err
		}
		if p.Revision != input.Revision || p.Token != input.Token || p.Blocked || (*input.Remove && !p.CanRemove) || (!*input.Remove && p.Mode == "both") {
			return ErrConflict
		}
		if !*input.Remove {
			return p.clear(ctx, tx, user, false)
		}
		p.operation = newUUID()
		if _, err = tx.ExecContext(ctx, `INSERT INTO request_removals(request_id,operation,state,started_at) VALUES(?,?,'sending',?)`, id, p.operation, time.Now().Unix()); err != nil {
			return err
		}
		return auditDetails(ctx, tx, user, "request.removal.start", map[string]any{"request_id": id, "app_id": p.appID, "operation": p.operation})
	})
	if err != nil {
		domainError(w, err)
		return
	}
	if *input.Remove {
		remoteCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		client, remoteErr := newArrRequests(p.kind, p.url, p.key, a.ProviderHTTP)
		if remoteErr == nil {
			remoteErr = client.RemoveRequestedMedia(remoteCtx, p.remoteID, p.want, func() error {
				// The initial lookup can outlive a grant or an app configuration.
				return a.store.write(remoteCtx, func(tx *sql.Tx) error {
					current, err := readRequestDeletion(remoteCtx, tx, id, user, access, p.operation)
					if err != nil {
						return err
					}
					if current.operation != p.operation || current.state != "sending" || current.Token != p.Token || !current.CanRemove {
						return ErrConflict
					}
					return nil
				})
			})
		}
		cancel()
		// Preserve the result even if the browser disconnected during the call.
		finish, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer stop()
		err = a.finishRequestRemoval(finish, p, user, access, remoteErr)
		if err != nil {
			domainError(w, err)
			return
		}
		switch {
		case errors.Is(remoteErr, ErrConflict), errors.Is(remoteErr, ErrForbidden), errors.Is(remoteErr, sql.ErrNoRows):
			domainError(w, remoteErr)
			return
		case errors.Is(remoteErr, arrapp.ErrRemovalUncertain):
			fail(w, 502, "REMOVAL_UNCONFIRMED", "Check the Arr app. Removal could not be confirmed and the request was kept.")
			return
		case errors.Is(remoteErr, arrapp.ErrRemovalUnsafe):
			fail(w, 409, "REMOVAL_UNSAFE", "The media already has files or could not be safely identified. The request was kept.")
			return
		case remoteErr != nil:
			fail(w, 502, "REMOVAL_FAILED", "Could not check the Arr app. The request was kept.")
			return
		}
	}
	respond(w, 200, map[string]bool{"deleted": true})
}

// A confirmed remote change may outlive the initiating session. Record its
// result even when authority or the request changed before local deletion.
func (a *App) finishRequestRemoval(ctx context.Context, p requestDeletionPlan, user, access string, remoteErr error) error {
	var conflict error
	err := a.store.write(ctx, func(tx *sql.Tx) error {
		state := "unsent"
		var result sql.Result
		var err error
		switch {
		case remoteErr == nil:
			state = "removed"
		case errors.Is(remoteErr, arrapp.ErrRemovalUncertain):
			state = "uncertain"
		}
		if state == "unsent" {
			result, err = tx.ExecContext(ctx, "DELETE FROM request_removals WHERE request_id=? AND operation=?", p.id, p.operation)
		} else {
			result, err = tx.ExecContext(ctx, "UPDATE request_removals SET state=? WHERE request_id=? AND operation=?", state, p.id, p.operation)
		}
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return errors.Join(err, ErrConflict)
		}
		if err := auditDetails(ctx, tx, user, "request.removal.finish", map[string]any{"request_id": p.id, "app_id": p.appID, "operation": p.operation, "outcome": state}); err != nil {
			return err
		}
		if remoteErr != nil {
			return nil
		}
		current, err := readRequestDeletion(ctx, tx, p.id, user, access, p.operation)
		if err != nil {
			conflict = err
			return nil
		}
		if current.Token != p.Token || !current.CanRemove {
			conflict = ErrConflict
			return nil
		}
		return current.clear(ctx, tx, user, true)
	})
	if err != nil {
		return err
	}
	return conflict
}
