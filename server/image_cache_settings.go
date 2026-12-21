package main

import (
	"context"
	"database/sql"
	"net/http"
	"time"
)

const maxImageCacheLimitMB = 1048576

// Each media server and TMDB artwork has a cache mode: "global" shares the
// global limit, "override" keeps to a limit of its own, and "disabled"
// keeps nothing.
var imageCacheModes = map[string]bool{"global": true, "override": true, "disabled": true}

type imageCacheServerSetting struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Provider   string `json:"provider"`
	Mode       string `json:"mode"`
	LimitMB    int64  `json:"limit_mb"`
	UsageBytes int64  `json:"usage_bytes"`
}
type imageCacheTMDBSetting struct {
	Mode       string `json:"mode"`
	LimitMB    int64  `json:"limit_mb"`
	UsageBytes int64  `json:"usage_bytes"`
}
type imageCacheSettings struct {
	LimitMB    int64                     `json:"limit_mb"`
	Revision   int64                     `json:"revision"`
	UsageBytes int64                     `json:"usage_bytes"`
	Available  bool                      `json:"available"`
	Servers    []imageCacheServerSetting `json:"servers"`
	TMDB       imageCacheTMDBSetting     `json:"tmdb"`
}

func readImageCacheSettings(ctx context.Context, db *sql.Tx) (imageCacheSettings, diskCachePolicy, error) {
	var settings imageCacheSettings
	if err := db.QueryRowContext(ctx, `SELECT shared_limit_mb,revision,tmdb_mode,tmdb_limit_mb FROM image_cache_settings WHERE singleton=1`).Scan(&settings.LimitMB, &settings.Revision, &settings.TMDB.Mode, &settings.TMDB.LimitMB); err != nil {
		return settings, diskCachePolicy{}, err
	}
	settings.Servers = []imageCacheServerSetting{}
	policy := diskCachePolicy{sharedBytes: settings.LimitMB << 20, serverModes: map[int64]string{discoverCacheServer: settings.TMDB.Mode},
		serverBytes: map[int64]int64{discoverCacheServer: settings.TMDB.LimitMB << 20}, revision: settings.Revision}
	rows, err := db.QueryContext(ctx, `SELECT s.id,s.server_nickname,s.service_type,CASE WHEN s.cache_images=0 THEN 'disabled' ELSE coalesce(l.mode,'global') END,coalesce(l.limit_mb,1024)
	 FROM media_servers s LEFT JOIN image_cache_server_limits l ON l.server_id=s.id ORDER BY s.id`)
	if err != nil {
		return settings, policy, err
	}
	defer rows.Close()
	for rows.Next() {
		var item imageCacheServerSetting
		if err := rows.Scan(&item.ID, &item.Name, &item.Provider, &item.Mode, &item.LimitMB); err != nil {
			return settings, policy, err
		}
		settings.Servers = append(settings.Servers, item)
		policy.serverModes[item.ID] = item.Mode
		policy.serverBytes[item.ID] = item.LimitMB << 20
	}
	return settings, policy, rows.Err()
}
func (a *App) imageCachePolicy(ctx context.Context) (diskCachePolicy, error) {
	tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return diskCachePolicy{}, err
	}
	defer tx.Rollback()
	_, policy, err := readImageCacheSettings(ctx, tx)
	return policy, err
}
func (a *App) reconcileImageCacheFolders(ctx context.Context) error {
	if a.diskImages == nil {
		return nil
	}
	tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	settings, _, err := readImageCacheSettings(ctx, tx)
	_ = tx.Rollback()
	if err != nil {
		return err
	}
	for _, server := range settings.Servers {
		if err := a.diskImages.renameServer(server.ID, server.Provider, server.Name); err != nil {
			return err
		}
	}
	return nil
}
func (a *App) getImageCacheSettings(w http.ResponseWriter, r *http.Request) {
	p, ok := a.require(w, r, "administrator")
	if !ok {
		return
	}
	tx, err := a.beginAdminRoleRead(r.Context(), p.UUID, bearer(r))
	if err != nil {
		domainError(w, err)
		return
	}
	settings, _, err := readImageCacheSettings(r.Context(), tx)
	_ = tx.Rollback()
	if err != nil {
		domainError(w, err)
		return
	}
	if a.diskImages != nil {
		settings.Available = true
		total, usage := a.diskImages.usage()
		settings.UsageBytes = total
		for i := range settings.Servers {
			settings.Servers[i].UsageBytes = usage[settings.Servers[i].ID]
		}
		settings.TMDB.UsageBytes = usage[discoverCacheServer]
	}
	check, err := a.beginAdminRoleRead(r.Context(), p.UUID, bearer(r))
	if err != nil {
		domainError(w, err)
		return
	}
	_ = check.Rollback()
	respond(w, 200, settings)
}

// saveImageCacheSettings saves the Cache page: the global limit, and the mode
// and limit of each listed server and of TMDB artwork. Servers left out keep
// their settings. Turning a server or TMDB off clears its cached images.
func (a *App) saveImageCacheSettings(w http.ResponseWriter, r *http.Request) {
	p, ok := a.require(w, r, "administrator")
	if !ok {
		return
	}
	type modeInput struct {
		ID      int64  `json:"id"`
		Mode    string `json:"mode"`
		LimitMB int64  `json:"limit_mb"`
	}
	var input struct {
		Revision int64       `json:"revision"`
		LimitMB  int64       `json:"limit_mb"`
		Servers  []modeInput `json:"servers"`
		TMDB     modeInput   `json:"tmdb"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	valid := func(m modeInput) bool {
		return imageCacheModes[m.Mode] && m.LimitMB >= 1 && m.LimitMB <= maxImageCacheLimitMB
	}
	ok = input.Revision >= 1 && input.LimitMB >= 1 && input.LimitMB <= maxImageCacheLimitMB && len(input.Servers) <= 1000 && input.TMDB.ID == 0 && valid(input.TMDB)
	seen := map[int64]bool{}
	for _, server := range input.Servers {
		ok = ok && server.ID > 0 && !seen[server.ID] && valid(server)
		seen[server.ID] = true
	}
	if !ok {
		fail(w, 400, "INVALID_CACHE_SETTINGS", "Choose a valid cache mode and size")
		return
	}
	var turnedOff []int64
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		turnedOff = nil
		if err := notificationAuthority(r.Context(), tx, p.UUID, bearer(r)); err != nil {
			return err
		}
		if err := requirePermission(r.Context(), tx, p.UUID, "administrator"); err != nil {
			return err
		}
		var tmdbMode string
		if err := tx.QueryRowContext(r.Context(), `SELECT tmdb_mode FROM image_cache_settings WHERE singleton=1`).Scan(&tmdbMode); err != nil {
			return err
		}
		result, err := tx.ExecContext(r.Context(), `UPDATE image_cache_settings SET shared_limit_mb=?,tmdb_mode=?,tmdb_limit_mb=?,revision=revision+1 WHERE singleton=1 AND revision=?`,
			input.LimitMB, input.TMDB.Mode, input.TMDB.LimitMB, input.Revision)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrConflict
		}
		if tmdbMode != "disabled" && input.TMDB.Mode == "disabled" {
			turnedOff = append(turnedOff, discoverCacheServer)
		}
		for _, server := range input.Servers {
			var cached bool
			if err := tx.QueryRowContext(r.Context(), `SELECT cache_images FROM media_servers WHERE id=?`, server.ID).Scan(&cached); err != nil {
				if err == sql.ErrNoRows {
					return ErrNotFound
				}
				return err
			}
			on := server.Mode != "disabled"
			if cached && !on {
				turnedOff = append(turnedOff, server.ID)
			}
			if _, err := tx.ExecContext(r.Context(), `UPDATE media_servers SET cache_images=? WHERE id=?`, on, server.ID); err != nil {
				return err
			}
			// A server that is turned off keeps its last mode and limit.
			upsert := `INSERT INTO image_cache_server_limits(server_id,limit_mb,mode) VALUES(?,?,?) ON CONFLICT(server_id) DO UPDATE SET limit_mb=excluded.limit_mb,mode=excluded.mode`
			args := []any{server.ID, server.LimitMB, server.Mode}
			if !on {
				upsert = `INSERT INTO image_cache_server_limits(server_id,limit_mb) VALUES(?,?) ON CONFLICT(server_id) DO UPDATE SET limit_mb=excluded.limit_mb`
				args = args[:2]
			}
			if _, err := tx.ExecContext(r.Context(), upsert, args...); err != nil {
				return err
			}
		}
		return auditAction(r.Context(), tx, p.UUID, "image_cache.settings")
	})
	if err != nil {
		domainError(w, err)
		return
	}
	for _, server := range turnedOff {
		a.imageCache.clear(server)
		if a.diskImages != nil {
			if err := a.diskImages.clear(server); err != nil {
				a.logger.Warn("Could not clear image cache", "server_id", server, "error", err)
			}
		}
	}
	if err := a.applyImageCachePolicy(); err != nil {
		a.logger.Warn("Could not enforce image cache limit", "error", err)
		fail(w, 500, "IMAGE_CACHE_ENFORCEMENT_FAILED", "Settings were saved, but the cache limit could not be enforced")
		return
	}
	respond(w, 200, map[string]any{"revision": input.Revision + 1})
}

// clearTMDBImageCache removes the TMDB artwork kept on disk.
func (a *App) clearTMDBImageCache(w http.ResponseWriter, r *http.Request) {
	p, ok := a.require(w, r, "administrator")
	if !ok {
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := notificationAuthority(r.Context(), tx, p.UUID, bearer(r)); err != nil {
			return err
		}
		if err := requirePermission(r.Context(), tx, p.UUID, "administrator"); err != nil {
			return err
		}
		return auditAction(r.Context(), tx, p.UUID, "image_cache.clear_tmdb")
	})
	if err != nil {
		domainError(w, err)
		return
	}
	if a.diskImages == nil {
		fail(w, 503, "IMAGE_CACHE_UNAVAILABLE", "The disk image cache is unavailable")
		return
	}
	a.imageCache.clear(discoverCacheServer)
	if err := a.diskImages.clear(discoverCacheServer); err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]bool{"cleared": true})
}
func (a *App) applyImageCachePolicy() error {
	if a.diskImages == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	policy, err := a.imageCachePolicy(ctx)
	if err != nil {
		return err
	}
	return a.diskImages.applyPolicy(policy)
}
func (a *App) clearAllImageCache(w http.ResponseWriter, r *http.Request) {
	p, ok := a.require(w, r, "administrator")
	if !ok {
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := notificationAuthority(r.Context(), tx, p.UUID, bearer(r)); err != nil {
			return err
		}
		if err := requirePermission(r.Context(), tx, p.UUID, "administrator"); err != nil {
			return err
		}
		return auditAction(r.Context(), tx, p.UUID, "image_cache.clear_all")
	})
	if err != nil {
		domainError(w, err)
		return
	}
	if a.diskImages == nil {
		fail(w, 503, "IMAGE_CACHE_UNAVAILABLE", "The disk image cache is unavailable")
		return
	}
	a.imageCache.clear(0)
	if err := a.diskImages.clear(0); err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]bool{"cleared": true})
}
