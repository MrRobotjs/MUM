package main

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Each Arr app and settings route opens with its own permission, one that
// includes it, or Administrator, and with nothing else.
func TestArrAppsAndSettingsNeedTheirOwnPermission(t *testing.T) {
	f := newDelegateFixture(t)
	newTMDBFixture(t, f.a)
	server, _ := f.watchedServer(t, "http://home.invalid", "")
	_ = server
	opens := map[string][]string{
		"GET /api/arr-apps":                                 {"view_arr_apps"},
		"GET /api/arr-apps/overview":                        {"view_arr_apps"},
		"GET /api/arr-apps/health":                          {"view_arr_apps"},
		"POST /api/arr-apps/health/check":                   {"view_arr_apps"},
		"GET /api/arr-apps/keep-searching":                  {"view_arr_apps"},
		"GET /api/arr-apps/keep-searching/summary":          {"view_arr_apps"},
		"GET /api/arr-apps/1/keep-searching/cooldowns":      {"view_arr_apps"},
		"GET /api/arr-apps/1/keep-searching/history":        {"view_arr_apps"},
		"GET /api/arr-apps/1/keep-searching/runs":           {"view_arr_apps"},
		"GET /api/arr-apps/stuck-downloads":                 {"view_arr_apps"},
		"GET /api/arr-apps/1/stuck-downloads/removals":      {"view_arr_apps"},
		"GET /api/arr-apps/1/stuck-downloads/runs":          {"view_arr_apps"},
		"POST /api/arr-apps":                                {"edit_arr_apps"},
		"POST /api/arr-apps/test":                           {"edit_arr_apps", "keep_searching"},
		"PUT /api/arr-apps/1":                               {"edit_arr_apps"},
		"PUT /api/arr-apps/0":                               {"edit_arr_apps"},
		"PUT /api/arr-apps/1/requests":                      {"edit_arr_apps"},
		"DELETE /api/arr-apps/1":                            {"remove_arr_apps"},
		"PUT /api/arr-apps/1/keep-searching":                {"keep_searching"},
		"POST /api/arr-apps/1/keep-searching/run":           {"keep_searching"},
		"POST /api/arr-apps/1/keep-searching/reset":         {"keep_searching"},
		"PUT /api/arr-apps/1/stuck-downloads":               {"stuck_downloads"},
		"POST /api/arr-apps/1/stuck-downloads/run":          {"stuck_downloads"},
		"PATCH /api/settings/general":                       {"general_settings"},
		"PUT /api/settings/home-message":                    {"general_settings"},
		"GET /api/settings/profiles":                        {"general_settings"},
		"GET /api/badges":                                   {"general_settings"},
		"PUT /api/settings/profiles":                        {"general_settings"},
		"GET /api/settings/sign-in":                         {"sign_in_settings"},
		"PUT /api/settings/sign-in":                         {"sign_in_settings"},
		"GET /api/settings/sign-in/passwordless":            {"sign_in_settings"},
		"GET /api/settings/discover":                        {"discover_settings"},
		"PUT /api/settings/discover":                        {"discover_settings"},
		"GET /api/settings/request-limits":                  {"discover_settings"},
		"PUT /api/settings/request-limits":                  {"discover_settings"},
		"GET /api/settings/tmdb":                            {"discover_settings"},
		"PUT /api/settings/tmdb":                            {"discover_settings"},
		"DELETE /api/settings/tmdb":                         {"discover_settings"},
		"GET /api/settings/discord":                         {"integrations_destinations"},
		"PATCH /api/settings/discord":                       {"integrations_destinations"},
		"POST /api/settings/discord/test":                   {"integrations_destinations"},
		"GET /api/settings/discord-bot":                     {"discord_bot"},
		"PUT /api/settings/discord-bot":                     {"discord_bot"},
		"PUT /api/settings/discord-bot/token":               {"discord_bot"},
		"GET /api/settings/discord-bot/channels":            {"discord_bot"},
		"GET /api/settings/destinations":                    {"integrations_destinations"},
		"POST /api/settings/destinations":                   {"integrations_destinations"},
		"PUT /api/settings/destinations/1":                  {"integrations_destinations"},
		"DELETE /api/settings/destinations/1":               {"integrations_destinations"},
		"PUT /api/settings/destinations/1/enabled":          {"integrations_destinations"},
		"POST /api/settings/destinations/preview":           {"integrations_destinations"},
		"POST /api/settings/destinations/test":              {"integrations_destinations"},
		"GET /api/settings/streaming-map":                   {"integrations_destinations"},
		"PUT /api/settings/streaming-map":                   {"integrations_destinations"},
		"GET /api/settings/network":                         {"system_settings"},
		"PATCH /api/settings/network":                       {"system_settings"},
		"GET /api/settings/backups":                         {"make_backups"},
		"POST /api/settings/backups":                        {"make_backups"},
		"PUT /api/settings/log-level":                       {"system_settings"},
		"GET /api/settings/sessions":                        {"system_settings"},
		"PUT /api/settings/sessions":                        {"system_settings"},
		"GET /api/settings/runtime-info":                    {"system_settings"},
		"GET /api/settings/image-cache":                     {"system_settings"},
		"PUT /api/settings/image-cache":                     {"system_settings"},
		"POST /api/settings/image-cache/clear":              {"system_settings"},
		"POST /api/settings/image-cache/catalogues/x/clear": {"system_settings"},
		"POST /api/servers/1/image-cache/clear":             {"system_settings"},
		"PUT /api/settings/debug-logging":                   {"system_settings"},
		"DELETE /api/settings/debug-logging/files":          {"system_settings"},
		"GET /api/settings/debug-logging":                   {"view_logs", "system_settings"},
		"GET /api/settings/debug-logging/entries":           {"view_logs"},
		"GET /api/settings/debug-logging/files/x":           {"view_logs"},
		"GET /api/audit-events":                             {"view_logs"},
		"GET /api/settings/scheduled-tasks":                 {"system_settings", "edit_media_servers", "sync_libraries"},
		"GET /api/servers/1/refresh-settings":               {"system_settings", "edit_media_servers"},
		"PUT /api/servers/1/refresh-settings":               {"system_settings", "edit_media_servers"},
		"GET /api/servers/1/refresh-runs?scope=users":       {"system_settings", "edit_media_servers"},
		"POST /api/servers/1/sync-users":                    {"edit_media_servers"},
		"POST /api/admin-requests/seerr-import/start":       {},
		"GET /api/admin-requests/seerr-import":              {},
	}
	for _, permission := range []string{"view_arr_apps", "edit_arr_apps", "remove_arr_apps", "keep_searching", "stuck_downloads", "manage_arr_apps",
		"general_settings", "sign_in_settings", "discover_settings", "integrations_destinations", "discord_bot", "system_settings", "make_backups", "view_logs", "manage_settings", "view_media_servers"} {
		token, _ := f.holder(t, permission, permission)
		held := append([]string{permission}, permissionByName(permission).Includes...)
		for route, needed := range opens {
			method, path, _ := strings.Cut(route, " ")
			var body any
			if method != "GET" {
				body = map[string]any{}
			}
			status, answer := f.call(method, path, token, body)
			allowed := slices.ContainsFunc(held, func(name string) bool { return slices.Contains(needed, name) })
			if (status != 403) != allowed || status == 401 || status == 500 || status == 405 {
				t.Error(permission, route, status, answer)
			}
		}
	}
}

// Who sets Discover up can also save and remove the TMDB key.
func TestDiscoverSettingsChangeTheTMDBKey(t *testing.T) {
	f := newDelegateFixture(t)
	newTMDBFixture(t, f.a)
	token, _ := f.holder(t, "discover", "discover_settings")
	if status, body := f.call("PUT", "/api/settings/tmdb", token, map[string]any{"revision": 1, "api_key": ownTMDBKey}); status != 200 || strings.Contains(body, ownTMDBKey) {
		t.Fatal(status, body)
	}
	if status, body := f.call("DELETE", "/api/settings/tmdb", token, map[string]any{"revision": 2}); status != 200 {
		t.Fatal(status, body)
	}
}

// A saved removal keeps working only while the person who turned it on still
// holds Stuck Downloads.
func TestStuckRemovalActsForAHolderOfItsPermission(t *testing.T) {
	a, s, owner, _, id := stuckSetup(t)
	f := delegateFixture{a: a, s: s, ownerToken: owner}
	if p, err := s.Authenticate(t.Context(), owner); err != nil {
		t.Fatal(err)
	} else {
		f.owner = p.UUID
	}
	token, person := f.holder(t, "helper", "stuck_downloads")
	saveStuck(t, a, token, id, stuckBody(0, map[string]any{"dry_run": false}))
	revision := int64(stuckServer(t, a, owner, id)["revision"].(float64))
	activityExec(t, s, "UPDATE stuck_downloads_settings SET run_state='running',runner_id=? WHERE app_id=?", a.scheduler.runner, id)
	job := &stuckJob{}
	job.AppID, job.Revision = id, revision
	if actor, message, err := a.removalAuthorized(t.Context(), job); err != nil || actor != person || message != "" {
		t.Fatal(actor, message, err)
	}
	activityExec(t, s, "DELETE FROM admin_privileges WHERE user_uuid=?", person)
	if actor, message, err := a.removalAuthorized(t.Context(), job); err != nil || actor != "" || !strings.Contains(message, "no longer has access") {
		t.Fatal("removes for someone without the permission", actor, message, err)
	}
}

// Recorded traffic holds addresses, so reading it needs See IP Addresses too.
func TestLogFilesNeedSeeIPAddresses(t *testing.T) {
	f := newDelegateFixture(t)
	if f.a.debugLogs.dir == "" {
		f.a.debugLogs.dir = t.TempDir()
	}
	if err := os.MkdirAll(f.a.debugLogs.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.a.debugLogs.dir, "plex-http.log"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !debugLogFileName.MatchString("plex-http.log") {
		t.Fatal("the fixture's file name is not one MUM writes")
	}
	logs, _ := f.holder(t, "logs", "view_logs")
	both, _ := f.holder(t, "both", "view_logs", "see_ip_addresses")
	for _, path := range []string{"/api/settings/debug-logging/entries?provider=plex&transport=http", "/api/settings/debug-logging/files/plex-http.log"} {
		if status, body := f.call("GET", path, logs, nil); status != 403 || !strings.Contains(body, "See IP Addresses") {
			t.Error(path, status, body)
		}
		if status, body := f.call("GET", path, both, nil); status != 200 {
			t.Error(path, status, body)
		}
	}
}

// Signing in with Discord belongs to Sign-in Settings, the rest of Discord to
// Integrations and Destinations.
func TestDiscordSignInNeedsSignInSettings(t *testing.T) {
	f := newDelegateFixture(t)
	discordFixture(t, f.a)
	activityExec(t, f.s, "INSERT INTO settings(key,value,value_type) VALUES('APP_BASE_URL','https://mum.example','string') ON CONFLICT(key) DO UPDATE SET value=excluded.value")
	save := func(token string, revision int, extra map[string]any) (int, string) {
		body := discordBody(revision, map[string]any{"enable_oauth": true, "client_id": discordFixtureClient, "client_secret": "valid-discord-secret"})
		maps.Copy(body, extra)
		return f.call("PATCH", "/api/settings/discord", token, body)
	}
	integrations, _ := f.holder(t, "integrations", "integrations_destinations")
	both, _ := f.holder(t, "both", "integrations_destinations", "sign_in_settings")
	if status, body := save(integrations, 1, map[string]any{"sign_in_enabled": true}); status != 403 || !strings.Contains(body, "Sign-in Settings") {
		t.Fatal(status, body)
	}
	if status, body := save(both, 1, map[string]any{"sign_in_enabled": true}); status != 200 {
		t.Fatal(status, body)
	}
	if status, body := save(integrations, 2, map[string]any{"sign_in_enabled": true, "default_require_discord_auth": true}); status != 200 {
		t.Fatal("keeps the switch as it is", status, body)
	}
}

// Email addresses of people without a password are for View Users.
func TestPasswordlessEmailsNeedViewUsers(t *testing.T) {
	f := newDelegateFixture(t)
	person := f.person(t, "nopassword")
	activityExec(t, f.s, "UPDATE user_accounts SET password_hash=NULL,email='person@example.invalid' WHERE uuid=?", person)
	server, _ := f.watchedServer(t, "http://home.invalid", person)
	_ = server
	alone, _ := f.holder(t, "alone", "sign_in_settings")
	both, _ := f.holder(t, "both", "sign_in_settings", "view_users")
	if status, body := f.call("GET", "/api/settings/sign-in/passwordless", alone, nil); status != 200 || !strings.Contains(body, "nopassword") || strings.Contains(body, "person@example.invalid") {
		t.Error(status, body)
	}
	if status, body := f.call("GET", "/api/settings/sign-in/passwordless", both, nil); status != 200 || !strings.Contains(body, "person@example.invalid") {
		t.Error(status, body)
	}
}

// Only the live update of Arr apps' searches opens with View Arr Apps.
func TestSearchUpdatesNeedViewArrApps(t *testing.T) {
	a, _ := testApp(t)
	viewer := Principal{UUID: "viewer", held: []string{"view_arr_apps"}}
	logs := Principal{UUID: "logs", held: []string{"view_logs"}}
	system := Principal{UUID: "system", held: []string{"system_settings"}}
	for _, c := range []struct {
		p       Principal
		channel string
		want    bool
	}{{viewer, keepSearchingChannel, true}, {logs, keepSearchingChannel, false}, {viewer, scheduledTasksChannel, false}, {system, scheduledTasksChannel, true}, {system, "system.sync_status", false}, {logs, serverHealthChannel, false}} {
		if got := a.hub.canSubscribe(t.Context(), c.p, c.channel); got != c.want {
			t.Error(c.p.UUID, c.channel, got)
		}
	}
}

// Links into a library from Discover are for people who can open it.
func TestDiscoverLinksNeedViewLibraries(t *testing.T) {
	f := newDelegateFixture(t)
	f.watchedServer(t, "http://home.invalid", "")
	activityExec(t, f.s, "UPDATE media_items SET tmdb_id='603'")
	for held, want := range map[string]bool{"view_libraries": true, "view_requests": false} {
		title := &discoverTitle{MediaType: "movie", TMDBID: 603, Availability: []discoverAvailability{}}
		if err := f.a.fillAvailability(t.Context(), Principal{UUID: "viewer", held: []string{held}}, "session", []*discoverTitle{title}); err != nil {
			t.Fatal(err)
		}
		encoded, _ := json.Marshal(title.Availability)
		if len(title.Availability) != 1 || (title.Availability[0].Link != nil) != want {
			t.Error(held, string(encoded))
		}
	}
}

func TestKeepSearchingReadsOnlySavedArrApps(t *testing.T) {
	f := newDelegateFixture(t)
	calls := 0
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("X-Api-Key") != "saved" {
			t.Error("another key was sent")
		}
		http.Error(w, "{}", 500)
	}))
	defer app.Close()
	activityExec(t, f.a.store, `INSERT INTO arr_apps(id,kind,name,url,api_key,is_default,enabled,quality_profile_id,root_folder,minimum_availability,version,created_at,updated_at)
	 VALUES(5,'radarr','Movies',?,'saved',1,1,1,'/movies','released','5.0.0','2000-01-01T00:00:00Z','2000-01-01T00:00:00Z')`, app.URL)
	token, _ := f.holder(t, "searcher", "keep_searching")
	for name, body := range map[string]map[string]any{
		"new app":         {"kind": "radarr", "url": app.URL, "api_key": "typed"},
		"another key":     {"app_id": 5, "kind": "radarr", "url": app.URL, "api_key": "typed"},
		"another address": {"app_id": 5, "kind": "radarr", "url": "http://127.0.0.1:9", "api_key": ""},
	} {
		if status, answer := f.call("POST", "/api/arr-apps/test", token, body); status != 403 && status != 400 || calls != 0 {
			t.Error(name, status, answer, calls)
		}
	}
	if status, answer := f.call("POST", "/api/arr-apps/test", token, map[string]any{"app_id": 5, "kind": "radarr", "url": app.URL, "api_key": ""}); status == 403 || calls == 0 {
		t.Error("the saved app wasn't asked", status, answer)
	}
}
