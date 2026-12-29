package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"
)

// Discover is off until someone turns it on in Settings → Discover.
// Off, Discover, requests and request notices are unavailable and the
// requests worker waits. With Discover on, the requests switch decides
// whether new requests can be made; off, people browse only and requests
// made earlier carry on. A media type can be requested while an enabled
// Radarr (movies), Sonarr (shows) or Lidarr (albums) takes requests; its titles
// can still be looked up either way.

type discoverSettings struct {
	Enabled         bool
	RequestsEnabled bool
	RadarrReady     bool
	SonarrReady     bool
	LidarrReady     bool
	// Radarr4KReady and Sonarr4KReady: a default 4K app takes 4K requests.
	Radarr4KReady bool
	Sonarr4KReady bool
	Revision      int64
}

// errArrNotSetUp means no enabled default Arr app takes this kind of request.
var errArrNotSetUp = errors.New("no arr app takes this kind of request")

// arrReadySQL is true while the kind has an enabled default app of the
// quality (is_4k 0 or 1).
const arrReadySQL = "EXISTS(SELECT 1 FROM arr_apps WHERE kind=? AND enabled=1 AND is_default=1 AND is_4k=?)"

func readDiscoverSettings(ctx context.Context, q queryRower) (discoverSettings, error) {
	var d discoverSettings
	err := q.QueryRowContext(ctx, "SELECT enabled,requests_enabled,revision,"+arrReadySQL+","+arrReadySQL+","+arrReadySQL+","+arrReadySQL+","+arrReadySQL+" FROM discover_settings WHERE singleton=1",
		"radarr", false, "sonarr", false, "radarr", true, "sonarr", true, "lidarr", false).
		Scan(&d.Enabled, &d.RequestsEnabled, &d.Revision, &d.RadarrReady, &d.SonarrReady, &d.Radarr4KReady, &d.Sonarr4KReady, &d.LidarrReady)
	return d, err
}

// allows reports whether a title of this kind ("movie", "tv" or "album") can be
// requested now.
func (d discoverSettings) allows(kind string) bool {
	return d.Enabled && d.RequestsEnabled && (kind == "movie" && d.RadarrReady || kind == "tv" && d.SonarrReady || kind == "album" && d.LidarrReady)
}

// allows4K reports whether a title of this kind can be requested in 4K now:
// its standard requests are on and a 4K app takes them.
func (d discoverSettings) allows4K(kind string) bool {
	return d.allows(kind) && (kind == "movie" && d.Radarr4KReady || kind == "tv" && d.Sonarr4KReady)
}

// reviewable reports whether requests can be looked at and decided: Discover
// is on and an app takes them, even while new requests are switched off.
func (d discoverSettings) reviewable() bool {
	return d.Enabled && (d.RadarrReady || d.SonarrReady || d.LidarrReady)
}

func (d discoverSettings) flags() map[string]bool {
	return map[string]bool{"discover": d.Enabled, "request_movies": d.allows("movie"), "request_tv": d.allows("tv"), "request_music": d.allows("album"),
		"request_movies_4k": d.allows4K("movie"), "request_tv_4k": d.allows4K("tv")}
}

// requireArrReady checks that an Arr app of the request's quality can take a
// request of this kind.
func requireArrReady(ctx context.Context, q queryRower, kind string, fourK bool) error {
	var ready bool
	if err := q.QueryRowContext(ctx, "SELECT "+arrReadySQL, arrKindFor(kind), fourK).Scan(&ready); err != nil {
		return err
	}
	if !ready {
		return errArrNotSetUp
	}
	return nil
}

// requireHandoffApp checks that the app a retried hand-off goes to is
// switched on: the one it already chose, or the kind's default when it
// hasn't chosen one.
func requireHandoffApp(ctx context.Context, q queryRower, request int64, kind string) error {
	var server sql.NullInt64
	var fourK bool
	err := q.QueryRowContext(ctx, "SELECT h.app_id,r.is_4k FROM media_requests r LEFT JOIN request_handoffs h ON h.request_id=r.id WHERE r.id=?", request).Scan(&server, &fourK)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if !server.Valid {
		return requireArrReady(ctx, q, kind, fourK)
	}
	var enabled bool
	if err := q.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM arr_apps WHERE id=? AND enabled=1)", server.Int64).Scan(&enabled); err != nil {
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
	fail(w, 409, "ARR_NOT_SET_UP", arrNotSetUpText(kind))
}

func arrNotSetUpText(kind string) string {
	return arrDefinition(arrKindFor(kind)).Name + " isn't set up; add it in Settings → Arr Apps"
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
	actor, ok := a.require(w, r, "discover_settings")
	if !ok {
		return
	}
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	if err := sessionPermission(r.Context(), tx, actor.UUID, bearer(r), "discover_settings"); err != nil {
		domainError(w, err)
		return
	}
	d, err := readDiscoverSettings(r.Context(), tx)
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"enabled": d.Enabled, "requests_enabled": d.RequestsEnabled, "revision": d.Revision,
		"radarr_ready": d.RadarrReady, "sonarr_ready": d.SonarrReady, "lidarr_ready": d.LidarrReady, "tmdb": a.tmdb.key() != ""})
}

// saveDiscoverSettings serves PUT /api/settings/discover.
func (a *App) saveDiscoverSettings(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "discover_settings")
	if !ok {
		return
	}
	var in struct {
		Revision        int64 `json:"revision"`
		Enabled         *bool `json:"enabled"`
		RequestsEnabled *bool `json:"requests_enabled"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if in.Revision < 1 || in.Enabled == nil || in.RequestsEnabled == nil {
		fail(w, 400, "INVALID_DISCOVER_SETTINGS", "Give the revision and both switches")
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := sessionPermission(r.Context(), tx, actor.UUID, bearer(r), "discover_settings"); err != nil {
			return err
		}
		result, err := tx.ExecContext(r.Context(), "UPDATE discover_settings SET enabled=?,requests_enabled=?,revision=revision+1,updated_at=? WHERE singleton=1 AND revision=?",
			*in.Enabled, *in.RequestsEnabled, utcTimestamp(time.Now()), in.Revision)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return errors.Join(err, ErrConflict)
		}
		return auditDetails(r.Context(), tx, actor.UUID, "settings.discover", map[string]any{"enabled": *in.Enabled, "requests_enabled": *in.RequestsEnabled})
	})
	switch {
	case errors.Is(err, ErrConflict):
		fail(w, 409, "DISCOVER_SETTINGS_CHANGED", "These settings changed since you opened them; reload and try again")
	case err != nil:
		domainError(w, err)
	default:
		respond(w, 200, map[string]any{"saved": true})
	}
}
