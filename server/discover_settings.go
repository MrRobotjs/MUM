package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"
)

// Discover is off until an administrator turns it on in Settings → Discover.
// Off, Discover, requests and request notices are unavailable and the
// requests worker waits. Requests are turned on per media type, and a type
// can only be requested while its Radarr or Sonarr is connected; its titles
// can still be looked up either way.

type discoverSettings struct {
	Enabled     bool
	Movies      bool
	TV          bool
	RadarrReady bool
	SonarrReady bool
	Revision    int64
}

// errArrNotSetUp means no enabled default Radarr or Sonarr takes this kind of
// request.
var errArrNotSetUp = errors.New("radarr or sonarr not set up")

const arrReadySQL = "EXISTS(SELECT 1 FROM arr_servers WHERE kind=? AND enabled=1 AND is_default=1)"

func readDiscoverSettings(ctx context.Context, q queryRower) (discoverSettings, error) {
	var d discoverSettings
	err := q.QueryRowContext(ctx, "SELECT enabled,request_movies,request_tv,revision,"+arrReadySQL+","+arrReadySQL+" FROM discover_settings WHERE singleton=1", "radarr", "sonarr").
		Scan(&d.Enabled, &d.Movies, &d.TV, &d.Revision, &d.RadarrReady, &d.SonarrReady)
	return d, err
}

// allows reports whether a title of this kind ("movie" or "tv") can be
// requested now.
func (d discoverSettings) allows(kind string) bool {
	return d.Enabled && (kind == "movie" && d.Movies && d.RadarrReady || kind == "tv" && d.TV && d.SonarrReady)
}

func (d discoverSettings) flags() map[string]bool {
	return map[string]bool{"discover": d.Enabled, "request_movies": d.allows("movie"), "request_tv": d.allows("tv")}
}

// requireArrReady checks that a Radarr (movies) or Sonarr (shows) can take a
// request of this kind.
func requireArrReady(ctx context.Context, q queryRower, kind string) error {
	arr := "radarr"
	if kind == "tv" {
		arr = "sonarr"
	}
	var ready bool
	if err := q.QueryRowContext(ctx, "SELECT "+arrReadySQL, arr).Scan(&ready); err != nil {
		return err
	}
	if !ready {
		return errArrNotSetUp
	}
	return nil
}

// requireHandoffServer checks that the server a retried hand-off goes to is
// switched on: the one it already chose, or the kind's default when it
// hasn't chosen one.
func requireHandoffServer(ctx context.Context, q queryRower, request int64, kind string) error {
	var server sql.NullInt64
	err := q.QueryRowContext(ctx, "SELECT server_id FROM request_handoffs WHERE request_id=?", request).Scan(&server)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if !server.Valid {
		return requireArrReady(ctx, q, kind)
	}
	var enabled bool
	if err := q.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM arr_servers WHERE id=? AND enabled=1)", server.Int64).Scan(&enabled); err != nil {
		return err
	}
	if !enabled {
		return errArrNotSetUp
	}
	return nil
}

// arrNotSetUp answers a decision or retry that has nowhere to send the
// request.
func arrNotSetUp(w http.ResponseWriter, kind string) {
	if kind == "tv" {
		fail(w, 409, "ARR_NOT_SET_UP", "Sonarr isn't set up; connect it on Integrations")
		return
	}
	fail(w, 409, "ARR_NOT_SET_UP", "Radarr isn't set up; connect it on Integrations")
}

// discoverAvailable answers 404 while Discover is off.
func (a *App) discoverAvailable(w http.ResponseWriter, r *http.Request) bool {
	d, err := readDiscoverSettings(r.Context(), a.store.reader)
	if err != nil {
		domainError(w, err)
		return false
	}
	if !d.Enabled {
		fail(w, 404, "DISCOVER_OFF", "Discover is turned off")
		return false
	}
	return true
}

// discoverSettingsView serves GET /api/settings/discover.
func (a *App) discoverSettingsView(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r, true)
	if !ok {
		return
	}
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	if err := notificationAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
		domainError(w, err)
		return
	}
	d, err := readDiscoverSettings(r.Context(), tx)
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"enabled": d.Enabled, "movies": d.Movies, "tv": d.TV, "revision": d.Revision,
		"radarr_ready": d.RadarrReady, "sonarr_ready": d.SonarrReady, "tmdb": a.tmdb.key() != ""})
}

// saveDiscoverSettings serves PUT /api/settings/discover. A media type's
// requests can only be turned on while its Radarr or Sonarr is connected.
func (a *App) saveDiscoverSettings(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r, true)
	if !ok {
		return
	}
	var in struct {
		Revision int64 `json:"revision"`
		Enabled  *bool `json:"enabled"`
		Movies   *bool `json:"movies"`
		TV       *bool `json:"tv"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if in.Revision < 1 || in.Enabled == nil || in.Movies == nil || in.TV == nil {
		fail(w, 400, "INVALID_DISCOVER_SETTINGS", "Give the revision and every switch")
		return
	}
	var missing string
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := notificationAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
			return err
		}
		current, err := readDiscoverSettings(r.Context(), tx)
		if err != nil {
			return err
		}
		if current.Revision != in.Revision {
			return ErrConflict
		}
		// A type already on may stay on after its Radarr or Sonarr goes away
		// (it just can't be requested); turning one on needs it connected.
		switch {
		case *in.Movies && !current.Movies && !current.RadarrReady:
			missing = "radarr"
		case *in.TV && !current.TV && !current.SonarrReady:
			missing = "sonarr"
		}
		if missing != "" {
			return errArrNotSetUp
		}
		if _, err := tx.ExecContext(r.Context(), "UPDATE discover_settings SET enabled=?,request_movies=?,request_tv=?,revision=revision+1,updated_at=? WHERE singleton=1",
			*in.Enabled, *in.Movies, *in.TV, utcTimestamp(time.Now())); err != nil {
			return err
		}
		return auditDetails(r.Context(), tx, actor.UUID, "settings.discover", map[string]any{"enabled": *in.Enabled, "movies": *in.Movies, "tv": *in.TV})
	})
	switch {
	case missing == "radarr":
		fail(w, 400, "RADARR_NOT_SET_UP", "Connect Radarr on Integrations first")
	case missing == "sonarr":
		fail(w, 400, "SONARR_NOT_SET_UP", "Connect Sonarr on Integrations first")
	case errors.Is(err, ErrConflict):
		fail(w, 409, "DISCOVER_SETTINGS_CHANGED", "These settings changed since you opened them; reload and try again")
	case err != nil:
		domainError(w, err)
	default:
		respond(w, 200, map[string]any{"saved": true})
	}
}
