package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"
)

// TMDB settings: every administrator sees which TMDB key Discover uses; only
// the owner can save their own key or remove it. The key is tested with TMDB
// before it is stored and is never returned.

func (a *App) loadTMDBKey(ctx context.Context) error {
	var key string
	if err := a.store.reader.QueryRowContext(ctx, "SELECT coalesce(api_key,'') FROM tmdb_settings WHERE id=1").Scan(&key); err != nil {
		return err
	}
	a.tmdb.setOwn(key)
	return nil
}

func (a *App) tmdbSettingsView(ctx context.Context, actor Principal) (map[string]any, error) {
	var revision int64
	var updated sql.NullString
	if err := a.store.reader.QueryRowContext(ctx, "SELECT revision,updated_at FROM tmdb_settings WHERE id=1").Scan(&revision, &updated); err != nil {
		return nil, err
	}
	a.tmdb.mu.Lock()
	builtIn := a.tmdb.builtIn != ""
	a.tmdb.mu.Unlock()
	view := map[string]any{"revision": revision, "source": a.tmdb.source(), "built_in": builtIn, "can_edit": actor.Kind == "owner", "updated_at": nil}
	if updated.Valid {
		view["updated_at"] = updated.String
	}
	return view, nil
}

func (a *App) getTMDBSettings(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "administrator")
	if !ok {
		return
	}
	view, err := a.tmdbSettingsView(r.Context(), actor)
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, view)
}

// tmdbOwnerAuthority checks, inside the write, that the caller is still the
// signed-in owner.
func tmdbOwnerAuthority(ctx context.Context, tx *sql.Tx, actor Principal, access string) error {
	if err := accountPreferenceAuthority(ctx, tx, actor.UUID, access); err != nil {
		return err
	}
	var kind string
	if err := tx.QueryRowContext(ctx, "SELECT kind FROM user_accounts WHERE uuid=? AND is_active=1", actor.UUID).Scan(&kind); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrForbidden
		}
		return err
	}
	if kind != "owner" {
		return ErrForbidden
	}
	return nil
}

func (a *App) tmdbOwner(w http.ResponseWriter, r *http.Request) (Principal, bool) {
	actor, ok := a.require(w, r, "administrator")
	if !ok {
		return actor, false
	}
	if actor.Kind != "owner" {
		fail(w, 403, "FORBIDDEN", "Only the owner can change the TMDB key")
		return actor, false
	}
	return actor, true
}

// writeTMDBKey stores key (empty removes it) when revision is current, then
// reloads the key in use from what was committed.
func (a *App) writeTMDBKey(w http.ResponseWriter, r *http.Request, actor Principal, revision int64, key string) {
	action := "tmdb.key.update"
	if key == "" {
		action = "tmdb.key.remove"
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := tmdbOwnerAuthority(r.Context(), tx, actor, bearer(r)); err != nil {
			return err
		}
		var stored any
		if key != "" {
			stored = key
		}
		result, err := tx.ExecContext(r.Context(), "UPDATE tmdb_settings SET api_key=?,revision=revision+1,updated_at=? WHERE id=1 AND revision=?", stored, utcTimestamp(time.Now()), revision)
		if err != nil {
			return err
		}
		if n, _ := result.RowsAffected(); n != 1 {
			return ErrConflict
		}
		return auditDetails(r.Context(), tx, actor.UUID, action, map[string]any{"kind": map[bool]string{true: "read_access_token", false: "api_key"}[strings.HasPrefix(key, "eyJ")], "removed": key == ""})
	})
	if err != nil {
		domainError(w, err)
		return
	}
	if err := a.loadTMDBKey(r.Context()); err != nil {
		domainError(w, err)
		return
	}
	view, err := a.tmdbSettingsView(r.Context(), actor)
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, view)
}

// saveTMDBKey serves PUT /api/settings/tmdb {revision, api_key}.
func (a *App) saveTMDBKey(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.tmdbOwner(w, r)
	if !ok {
		return
	}
	var input struct {
		Revision int64  `json:"revision"`
		APIKey   string `json:"api_key"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	key := strings.TrimSpace(input.APIKey)
	if input.Revision < 1 || len(key) > 1024 || !validTMDBKey.MatchString(key) {
		fail(w, 400, "INVALID_TMDB_KEY", "Paste TMDB's API Read Access Token or API Key")
		return
	}
	// The key is tested before anything is written; no writer is held meanwhile.
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	err := a.tmdb.check(ctx, key)
	cancel()
	switch {
	case errors.Is(err, errTMDBKeyRejected):
		fail(w, 400, "TMDB_KEY_REJECTED", "TMDB didn't accept this key")
		return
	case err != nil:
		fail(w, 503, "TMDB_UNAVAILABLE", "TMDB can't be reached to check the key; try again")
		return
	}
	a.writeTMDBKey(w, r, actor, input.Revision, key)
}

// removeTMDBKey serves DELETE /api/settings/tmdb {revision}; Discover goes back
// to the built-in key, if the build has one.
func (a *App) removeTMDBKey(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.tmdbOwner(w, r)
	if !ok {
		return
	}
	var input struct {
		Revision int64 `json:"revision"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if input.Revision < 1 {
		fail(w, 400, "REVISION_REQUIRED", "Read the current TMDB settings first")
		return
	}
	a.writeTMDBKey(w, r, actor, input.Revision, "")
}
