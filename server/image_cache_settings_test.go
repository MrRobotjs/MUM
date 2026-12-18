package main

import (
	"database/sql"
	"fmt"
	"net/http"
	"path/filepath"
	"testing"
	"time"
)

func TestImageCacheSettingsDefaultAndPerServerModes(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	server := createManagedServer(t, a, token, "plex", "http://127.0.0.1:1")
	other := createManagedServer(t, a, token, "jellyfin", "http://127.0.0.1:2")
	w := apiRequest(a, http.MethodGet, "/api/settings/image-cache", token, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	data := responseData(t, w)
	rows := data["servers"].([]any)
	tmdb := data["tmdb"].(map[string]any)
	if data["limit_mb"] != float64(1024) || len(rows) != 2 || rows[0].(map[string]any)["mode"] != "global" || tmdb["mode"] != "global" || tmdb["limit_mb"] != float64(1024) {
		t.Fatal(data)
	}
	rev := data["revision"]
	body := map[string]any{"revision": rev, "limit_mb": 2048,
		"servers": []map[string]any{{"id": server, "mode": "override", "limit_mb": 512}, {"id": other, "mode": "disabled", "limit_mb": 1024}},
		"tmdb":    map[string]any{"mode": "override", "limit_mb": 256}}
	if w = apiRequest(a, http.MethodPut, "/api/settings/image-cache", token, body, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	w = apiRequest(a, http.MethodGet, "/api/settings/image-cache", token, nil, nil)
	data = responseData(t, w)
	rows = data["servers"].([]any)
	first, second := rows[0].(map[string]any), rows[1].(map[string]any)
	tmdb = data["tmdb"].(map[string]any)
	if data["limit_mb"] != float64(2048) || first["mode"] != "override" || first["limit_mb"] != float64(512) || second["mode"] != "disabled" || tmdb["mode"] != "override" || tmdb["limit_mb"] != float64(256) {
		t.Fatal(data)
	}
	// Disabling a server turns off its image caching everywhere.
	var enabled bool
	if err := s.reader.QueryRow("SELECT cache_images FROM media_servers WHERE id=?", other).Scan(&enabled); err != nil || enabled {
		t.Fatal("disabled server still caches images", enabled, err)
	}
	if w = apiRequest(a, http.MethodPut, "/api/settings/image-cache", token, body, nil); w.Code != 409 {
		t.Fatal("stale write", w.Code, w.Body.String())
	}
	if w = apiRequest(a, http.MethodGet, "/api/settings/image-cache", "", nil, nil); w.Code != 401 {
		t.Fatal("unauthenticated", w.Code)
	}
	for _, bad := range []map[string]any{
		{"revision": data["revision"], "limit_mb": 0, "servers": []map[string]any{}, "tmdb": map[string]any{"mode": "global", "limit_mb": 1}},
		{"revision": data["revision"], "limit_mb": 10, "servers": []map[string]any{{"id": server, "mode": "sometimes", "limit_mb": 1}}, "tmdb": map[string]any{"mode": "global", "limit_mb": 1}},
		{"revision": data["revision"], "limit_mb": 10, "servers": []map[string]any{{"id": server, "mode": "global", "limit_mb": 1}, {"id": server, "mode": "global", "limit_mb": 1}}, "tmdb": map[string]any{"mode": "global", "limit_mb": 1}},
		{"revision": data["revision"], "limit_mb": 10, "servers": []map[string]any{}, "tmdb": map[string]any{"mode": "global", "limit_mb": 0}},
	} {
		if w = apiRequest(a, http.MethodPut, "/api/settings/image-cache", token, bad, nil); w.Code != 400 {
			t.Fatal("invalid settings accepted", bad, w.Code)
		}
	}
	if w = apiRequest(a, http.MethodPut, "/api/settings/image-cache", token, map[string]any{"revision": data["revision"], "limit_mb": 10, "servers": []map[string]any{{"id": 9999, "mode": "global", "limit_mb": 1}}, "tmdb": map[string]any{"mode": "global", "limit_mb": 1}}, nil); w.Code != 404 {
		t.Fatal("unknown server accepted", w.Code)
	}
	// Turning a server back on keeps the limit it had.
	body["revision"] = data["revision"]
	body["servers"] = []map[string]any{{"id": other, "mode": "override", "limit_mb": 1024}}
	if w = apiRequest(a, http.MethodPut, "/api/settings/image-cache", token, body, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if err := s.reader.QueryRow("SELECT cache_images FROM media_servers WHERE id=?", other).Scan(&enabled); err != nil || !enabled {
		t.Fatal("server not turned back on", enabled, err)
	}
	data = responseData(t, apiRequest(a, http.MethodGet, "/api/settings/image-cache", token, nil, nil))
	if data["servers"].([]any)[0].(map[string]any)["mode"] != "override" {
		t.Fatal("unlisted server changed", data)
	}
}

// Clearing TMDB artwork leaves the media servers' images alone.
func TestImageCacheClearsTMDBArtworkOnly(t *testing.T) {
	a, _ := testApp(t)
	token, _ := bootstrapOwner(t, a)
	now := time.Now()
	policy := diskCachePolicy{sharedBytes: 1 << 20, serverModes: map[int64]string{}, serverBytes: map[int64]int64{}}
	artwork := imageCacheKey{server: discoverCacheServer, purpose: "discover", external: "tmdb/w342/a.jpg"}
	poster := imageCacheKey{server: 1, revision: 1, purpose: "poster", external: "p"}
	if err := a.diskImages.put(artwork, "", "", "image/jpeg", []byte("art"), now, policy, a.diskImages.generation(artwork.server)); err != nil {
		t.Fatal(err)
	}
	if err := a.diskImages.put(poster, "plex", "Plex", "image/jpeg", []byte("poster"), now, policy, a.diskImages.generation(poster.server)); err != nil {
		t.Fatal(err)
	}
	if w := apiRequest(a, http.MethodPost, "/api/settings/image-cache/tmdb/clear", token, nil, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if _, _, ok := a.diskImages.get(artwork, now); ok {
		t.Fatal("TMDB artwork kept")
	}
	if _, _, ok := a.diskImages.get(poster, now); !ok {
		t.Fatal("server image removed")
	}
}

func TestImageCacheSettingsMigrationPreservesExistingServer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.sqlite")
	db, err := sql.Open("sqlite", sqliteDSN(path, false))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`CREATE TABLE schema_migrations(version TEXT PRIMARY KEY,checksum TEXT NOT NULL,applied_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"001_baseline.sql", "002_remove_legacy_import.sql"} {
		body, err := migrationFiles.ReadFile("go_migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec(string(body)); err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec(`INSERT INTO schema_migrations VALUES(?,?,?)`, name, migrationChecksum(body), "now"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = db.Exec(`INSERT INTO media_servers(id,server_nickname,service_type,url) VALUES(1,'Existing','plex','http://fixture.invalid')`); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := OpenStore(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var nickname, namespace, mode string
	var limit int
	if err = s.reader.QueryRow(`SELECT s.server_nickname,c.namespace,g.tmdb_mode,g.shared_limit_mb FROM media_servers s JOIN image_cache_server_identity c ON c.server_id=s.id CROSS JOIN image_cache_settings g WHERE s.id=1`).Scan(&nickname, &namespace, &mode, &limit); err != nil {
		t.Fatal(err)
	}
	if nickname != "Existing" || len(namespace) != 32 || mode != "global" || limit != 1024 {
		t.Fatal(nickname, namespace, mode, limit)
	}
	if err = s.CheckIntegrity(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// Servers with their own limits keep them as overrides; TMDB follows the
// old mode.
func TestImageCacheModesMigrationKeepsPerServerLimits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.sqlite")
	db, err := sql.Open("sqlite", sqliteDSN(path, false))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`CREATE TABLE schema_migrations(version TEXT PRIMARY KEY,checksum TEXT NOT NULL,applied_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	entries, err := migrationFiles.ReadDir("go_migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() >= "076" {
			break
		}
		body, err := migrationFiles.ReadFile("go_migrations/" + entry.Name())
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec(string(body)); err != nil {
			t.Fatal(entry.Name(), err)
		}
		if _, err = db.Exec(`INSERT INTO schema_migrations VALUES(?,?,?)`, entry.Name(), migrationChecksum(body), "now"); err != nil {
			t.Fatal(err)
		}
	}
	for _, statement := range []string{
		`INSERT INTO media_servers(id,server_nickname,service_type,url) VALUES(1,'Limited','plex','http://one.invalid'),(2,'Default','plex','http://two.invalid')`,
		`INSERT INTO image_cache_server_limits(server_id,limit_mb) VALUES(1,300)`,
		`UPDATE image_cache_settings SET mode='per_server',shared_limit_mb=4096`,
	} {
		if _, err = db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := OpenStore(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	rows, err := s.reader.Query(`SELECT server_id,mode,limit_mb FROM image_cache_server_limits ORDER BY server_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var id, limit int64
		var mode string
		if err := rows.Scan(&id, &mode, &limit); err != nil {
			t.Fatal(err)
		}
		got = append(got, fmt.Sprintf("%d %s %d", id, mode, limit))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	var tmdb string
	var shared int64
	if err := s.reader.QueryRow(`SELECT tmdb_mode,shared_limit_mb FROM image_cache_settings`).Scan(&tmdb, &shared); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(got) != "[1 override 300 2 override 1024]" || tmdb != "override" || shared != 4096 {
		t.Fatal(got, tmdb, shared)
	}
}

func TestImageCacheSettingsRequireAdministrator(t *testing.T) {
	a, s := testApp(t)
	ownerToken, _ := bootstrapOwner(t, a)
	owner, err := s.Authenticate(t.Context(), ownerToken)
	if err != nil {
		t.Fatal(err)
	}
	user, err := s.CreateAccount(t.Context(), owner.UUID, "cache-user", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	session, err := s.issueSession(t.Context(), user, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, request := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/api/settings/image-cache", nil},
		{http.MethodPut, "/api/settings/image-cache", map[string]any{"revision": 1, "limit_mb": 1, "servers": []any{}, "tmdb": map[string]any{"mode": "global", "limit_mb": 1}}},
		{http.MethodPost, "/api/settings/image-cache/clear", nil},
		{http.MethodPost, "/api/settings/image-cache/tmdb/clear", nil},
	} {
		w := apiRequest(a, request.method, request.path, session.Access, request.body, nil)
		if w.Code != 403 {
			t.Fatalf("%s %s: %d %s", request.method, request.path, w.Code, w.Body.String())
		}
	}
}

func TestImageCacheServerIdentityChangesWhenIDIsReused(t *testing.T) {
	_, s := testApp(t)
	activityExec(t, s, `INSERT INTO media_servers(id,server_nickname,service_type,url) VALUES(73,'First','plex','http://fixture.invalid')`)
	var first, second string
	if err := s.reader.QueryRow(`SELECT namespace FROM image_cache_server_identity WHERE server_id=73`).Scan(&first); err != nil {
		t.Fatal(err)
	}
	activityExec(t, s, `DELETE FROM media_servers WHERE id=73`)
	activityExec(t, s, `INSERT INTO media_servers(id,server_nickname,service_type,url) VALUES(73,'Second','plex','http://fixture.invalid')`)
	if err := s.reader.QueryRow(`SELECT namespace FROM image_cache_server_identity WHERE server_id=73`).Scan(&second); err != nil {
		t.Fatal(err)
	}
	if first == second || mediaCacheIdentity("plex", "item", first) == mediaCacheIdentity("plex", "item", second) {
		t.Fatal("reused server ID inherited prior cache identity")
	}
}
