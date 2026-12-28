package main

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"time"
)

var errArrNoRequestSettings = errors.New("no request settings chosen")

// setArrTakesRequests serves PUT /api/arr-apps/{app}/requests: whether the
// app takes its type's requests (standard or 4K, by the app). At most one app
// of a type and quality takes them, so turning one on turns the other off;
// turning it off leaves none, and no other app takes over. Nothing is sent to
// the app.
func (a *App) setArrTakesRequests(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "edit_arr_apps")
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("app"), 10, 64)
	if err != nil || id < 1 {
		fail(w, 404, "NOT_FOUND", "Resource not found")
		return
	}
	var input struct {
		Revision      int64 `json:"revision"`
		TakesRequests *bool `json:"takes_requests"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if input.Revision < 1 || input.TakesRequests == nil {
		fail(w, 400, "INVALID_ARR_APP", "Provide the app revision and the switch")
		return
	}
	var saved arrApp
	err = a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := sessionPermission(r.Context(), tx, actor.UUID, bearer(r), "edit_arr_apps"); err != nil {
			return err
		}
		var kind, name string
		var fourK, canAdd bool
		var revision int64
		if err := tx.QueryRowContext(r.Context(), "SELECT kind,name,is_4k,revision,"+arrCanAddSQL+" FROM arr_apps WHERE id=?", id).Scan(&kind, &name, &fourK, &revision, &canAdd); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if revision != input.Revision {
			return ErrConflict
		}
		if *input.TakesRequests && !canAdd {
			return errArrNoRequestSettings
		}
		now := utcTimestamp(time.Now())
		if *input.TakesRequests {
			if _, err := tx.ExecContext(r.Context(), "UPDATE arr_apps SET is_default=0,revision=revision+1,updated_at=? WHERE kind=? AND is_4k=? AND is_default=1 AND id<>?", now, kind, fourK, id); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(r.Context(), "UPDATE arr_apps SET is_default=?,revision=revision+1,updated_at=? WHERE id=?", *input.TakesRequests, now, id); err != nil {
			return err
		}
		if saved, err = scanArrApp(tx.QueryRowContext(r.Context(), "SELECT "+arrAppColumns+" FROM arr_apps WHERE id=?", id)); err != nil {
			return err
		}
		return auditDetails(r.Context(), tx, actor.UUID, "arr.app.requests", map[string]any{"app_id": id, "kind": kind, "name": name, "is_4k": fourK, "takes_requests": *input.TakesRequests})
	})
	if errors.Is(err, errArrNoRequestSettings) {
		fail(w, 409, "ARR_REQUEST_SETTINGS_NEEDED", "Choose its quality profile, metadata profile and root folder first, in its request settings")
		return
	}
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"app": saved})
}
