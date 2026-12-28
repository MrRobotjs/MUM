package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"
)

// TMDB settings: which TMDB key Discover uses, for people with Discover
// Settings, who can save their own key or remove it. The key is tested with TMDB
// before it is stored and is never returned.

func (a *App) loadTMDBKey(ctx context.Context) error {
	var key string
	if err := a.store.reader.QueryRowContext(ctx, "SELECT coalesce(api_key,'') FROM tmdb_settings WHERE id=1").Scan(&key); err != nil {
		return err
	}
	a.tmdb.setOwn(key)
	return nil
}

func (a *App) tmdbSettingsView(ctx context.Context) (map[string]any, error) {
	var revision int64
	var updated sql.NullString
	if err := a.store.reader.QueryRowContext(ctx, "SELECT revision,updated_at FROM tmdb_settings WHERE id=1").Scan(&revision, &updated); err != nil {
		return nil, err
	}
	a.tmdb.mu.Lock()
	builtIn := a.tmdb.builtIn != ""
	a.tmdb.mu.Unlock()
	view := map[string]any{"revision": revision, "source": a.tmdb.source(), "built_in": builtIn, "updated_at": nil}
	if updated.Valid {
		view["updated_at"] = updated.String
	}
	return view, nil
}

func (a *App) getTMDBSettings(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r, "discover_settings"); !ok {
		return
	}
	view, err := a.tmdbSettingsView(r.Context())
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, view)
}

// writeTMDBKey stores key (empty removes it) when revision is current, then
// reloads the key in use from what was committed.
func (a *App) writeTMDBKey(w http.ResponseWriter, r *http.Request, actor Principal, revision int64, key string) {
	action := "tmdb.key.update"
	if key == "" {
		action = "tmdb.key.remove"
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := sessionPermission(r.Context(), tx, actor.UUID, bearer(r), "discover_settings"); err != nil {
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
	view, err := a.tmdbSettingsView(r.Context())
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, view)
}

// saveTMDBKey serves PUT /api/settings/tmdb {revision, api_key}.
func (a *App) saveTMDBKey(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "discover_settings")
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
	actor, ok := a.require(w, r, "discover_settings")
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
