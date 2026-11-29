package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

var errRefreshRunning = errors.New("library refresh already running")

// startLibrariesRefresh starts a server's libraries refresh now: the same run
// the schedule makes (the library list, then every library's items), shown in
// Scheduled Tasks and the Activity menu with its progress and run log. The
// request asks whether this one run also reads TV episodes and music tracks;
// the server's setting is left as it is. The refresh worker claims the run
// within a second, after any libraries refresh already under way, and the next
// scheduled run moves to one interval after it.
func (a *App) startLibrariesRefresh(w http.ResponseWriter, r *http.Request) {
	p, ok := a.principal(w, r, true)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "server")
	if !ok {
		return
	}
	var input struct {
		Include *bool `json:"include_episodes_and_tracks"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if input.Include == nil {
		fail(w, 400, "INVALID_REFRESH_REQUEST", "Say whether to include TV episodes and music tracks")
		return
	}
	s, err := a.loadServer(r.Context(), id)
	if err != nil {
		domainError(w, err)
		return
	}
	if _, reads := moduleRules(s.Type).(libraryReader); !reads {
		fail(w, 409, "LIBRARIES_UNSUPPORTED", "This server has no libraries to sync")
		return
	}
	if *input.Include && !childCatalogueSupported(s.Type, episodeChildren) && !childCatalogueSupported(s.Type, trackChildren) {
		fail(w, 400, "CHILDREN_UNSUPPORTED", "This server has no TV episodes or music tracks to sync")
		return
	}
	if !s.EffectiveActive {
		fail(w, 409, "SERVER_INACTIVE", "Turn the server and its media service on before syncing")
		return
	}
	err = a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := accountPreferenceAuthority(r.Context(), tx, p.UUID, bearer(r)); err != nil {
			return err
		}
		if err := requirePermission(r.Context(), tx, p.UUID, "administrator"); err != nil {
			return err
		}
		var state string
		err := tx.QueryRowContext(r.Context(), `SELECT run_state FROM server_refresh_schedules WHERE server_id=? AND scope='libraries'`, id).Scan(&state)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if state == "running" {
			return errRefreshRunning
		}
		if _, err := tx.ExecContext(r.Context(), `UPDATE server_refresh_schedules SET next_run_at=strftime('%Y-%m-%dT%H:%M:%fZ','now'),requested_episodes_and_tracks=?,revision=revision+1 WHERE server_id=? AND scope='libraries' AND run_state<>'running'`, *input.Include, id); err != nil {
			return err
		}
		details, _ := json.Marshal(map[string]any{"server_id": id, "include_episodes_and_tracks": *input.Include})
		_, err = tx.ExecContext(r.Context(), `INSERT INTO audit_events(actor_uuid,action,details,occurred_at) VALUES(?,'server.refresh.request',?,?)`, p.UUID, string(details), utcTimestamp(time.Now()))
		return err
	})
	if errors.Is(err, errRefreshRunning) {
		fail(w, 409, "REFRESH_RUNNING", "A library sync is already running on this server")
		return
	}
	if err != nil {
		domainError(w, err)
		return
	}
	a.tasksChanged()
	respond(w, 202, map[string]any{"server_id": id, "include_episodes_and_tracks": *input.Include})
}
