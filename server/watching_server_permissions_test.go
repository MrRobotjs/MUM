package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

// watchedServer adds a server at the address with a library, a synced movie
// and one person's account that is playing it from a known address.
func (f delegateFixture) watchedServer(t *testing.T, address, person string) (server int64, history string) {
	t.Helper()
	activityExec(t, f.s, "UPDATE provider_settings SET enabled=1 WHERE provider_id='jellyfin'")
	activityExec(t, f.s, `INSERT INTO media_servers(server_nickname,service_type,url,api_key,public_url,last_version) VALUES('Home','jellyfin',?,'fixture-secret','https://watch.invalid','10.11.0')`, address)
	if err := f.s.reader.QueryRow("SELECT id FROM media_servers").Scan(&server); err != nil {
		t.Fatal(err)
	}
	activityExec(t, f.s, "INSERT INTO media_libraries(server_id,internal_id,external_id,name,library_type) VALUES(?,'movies','movies','Movies','movie')", server)
	activityExec(t, f.s, "INSERT INTO media_items(library_id,server_id,external_id,title,item_type) SELECT id,server_id,'film','A Film','movie' FROM media_libraries")
	account := seedExternalService(t, f.s, server, "viewer-1")
	if person != "" {
		activityExec(t, f.s, "INSERT INTO service_links(service_uuid,user_uuid,link_kind,created_at) VALUES(?,?,'owner','2026-01-01T00:00:00Z')", account, person)
	}
	now := utcTimestamp(time.Now())
	activityExec(t, f.s, `INSERT INTO media_activity_history(server_id,external_session_id,service_uuid,owner_uuid,item_id,media_type,title,first_seen_at,last_seen_at,paused,ip_address,device_name)
	 VALUES(?,'live-1',?,nullif(?,''),'film','Movie','A Film',?,?,0,'203.0.113.7','Living room')`, server, account, person, now, now)
	display, _ := json.Marshal(activityDisplay{IP: "203.0.113.7", Location: "Lisbon, Portugal", LocationType: "WAN", RawDataJSON: `{"RemoteEndPoint":"203.0.113.7"}`, PlayerTitle: "Living room",
		Latitude: new(38.7), Longitude: new(-9.1), PublicIP: new(true)})
	activityExec(t, f.s, `INSERT INTO media_activity_current(server_id,external_session_id,history_id,display_json) SELECT server_id,external_session_id,id,? FROM media_activity_history`, string(display))
	if err := f.s.reader.QueryRow("SELECT CAST(history_id AS TEXT) FROM media_activity_current").Scan(&history); err != nil {
		t.Fatal(err)
	}
	return server, history
}

// Everyone's streams and history open with their own permission, and neither
// opens the other.
func TestStreamsAndHistoryNeedTheirOwnPermission(t *testing.T) {
	f := newDelegateFixture(t)
	person := f.person(t, "viewer")
	server, _ := f.watchedServer(t, "http://home.invalid", person)
	timeline := fmt.Sprintf("/api/activity/timeline?server=%d", server)
	opens := map[string][]string{
		"/api/activity/current?scope=all":                                    {"view_streams"},
		"/api/activity/summary?scope=all":                                    {"view_streams", "view_history"},
		"/api/activity/history?scope=all":                                    {"view_history"},
		"/api/activity/identities/" + person + "/current?scope=all":          {"view_streams"},
		"/api/activity/identities/" + person + "/history?scope=all":          {"view_history"},
		"/api/activity/identities/" + person + "/timeline?scope=all":         {"view_history"},
		"/api/activity/identities/" + person + "/plays?scope=all&source=all": {"view_history"},
		timeline:                                                          {"view_history"},
		"/api/activity/statistics?days=7":                                 {"view_history"},
		"/api/graphs/play-history":                                        {"view_history"},
		"/api/graphs/analytics":                                           {"view_history"},
		"/api/graphs/breakdowns":                                          {"view_history"},
		"/api/libraries/1/activity":                                       {"view_history"},
		"/api/libraries/1/media/1/activity":                               {"view_history"},
		"/api/libraries/1/stats":                                          {"view_libraries"},
		"/api/libraries/1/media":                                          {"view_libraries"},
		"/api/libraries":                                                  {"view_libraries"},
		fmt.Sprintf("/api/servers/%d/library-activity", server):           {"view_libraries"},
		fmt.Sprintf("/api/servers/%d/accounts", server):                   {"view_media_servers"},
		fmt.Sprintf("/api/servers/%d/uptime", server):                     {"view_media_servers"},
		fmt.Sprintf("/api/servers/%d/refresh-settings", server):           {"edit_media_servers"},
		"/api/settings/scheduled-tasks":                                   {"edit_media_servers", "sync_libraries"},
		"/api/settings/activity-monitoring":                               {"edit_media_servers"},
		"/api/sync/status":                                                {"edit_media_servers", "sync_libraries"},
		"/api/providers":                                                  {"view_media_servers"},
		"/api/servers":                                                    {"view_media_servers", "view_streams", "view_history", "view_libraries"},
		fmt.Sprintf("/api/servers/%d/accounts/lookup?username=x", server): {"view_media_servers", "view_users"},
	}
	for _, permission := range []string{"view_streams", "view_history", "view_libraries", "view_media_servers", "edit_media_servers", "sync_libraries", "view_users", "see_ip_addresses"} {
		token, _ := f.holder(t, permission, permission)
		held := append([]string{permission}, permissionByName(permission).Includes...)
		for path, needed := range opens {
			status, body := f.call("GET", path, token, nil)
			allowed := slices.ContainsFunc(held, func(name string) bool { return slices.Contains(needed, name) })
			if (status != 403) != allowed || status >= 500 || status == 400 {
				t.Error(permission, path, status, body)
			}
		}
	}
}

// Addresses and places are shown only with See IP Addresses.
func TestAddressesAreHiddenWithoutTheirPermission(t *testing.T) {
	f := newDelegateFixture(t)
	person := f.person(t, "viewer")
	server, _ := f.watchedServer(t, "http://home.invalid", person)
	reads := []string{"/api/activity/current?scope=all", fmt.Sprintf("/api/activity/timeline?server=%d", server), "/api/activity/identities/" + person + "/timeline?scope=all", fmt.Sprintf("/api/servers/%d/accounts", server)}
	without, _ := f.holder(t, "without", "view_streams", "view_history", "view_media_servers")
	with, _ := f.holder(t, "with", "view_streams", "view_history", "view_media_servers", "see_ip_addresses")
	for _, path := range reads {
		if status, body := f.call("GET", path, without, nil); status != 200 || !strings.Contains(body, "Living room") || strings.Contains(body, "203.0.113.7") || strings.Contains(body, "Lisbon") || strings.Contains(body, "38.7") || strings.Contains(body, "WAN") {
			t.Error(path, status, body)
		}
		if status, body := f.call("GET", path, with, nil); status != 200 || !strings.Contains(body, "203.0.113.7") {
			t.Error("hidden from who may see it", path, status, body)
		}
	}
	sorted := fmt.Sprintf("/api/servers/%d/accounts?sort=last_ip_asc", server)
	if status, body := f.call("GET", sorted, without, nil); status != 403 {
		t.Error("sorted by an address the reader can't see", status, body)
	}
	if status, body := f.call("GET", sorted, with, nil); status != 200 {
		t.Error(status, body)
	}
	if status, _ := f.call("GET", "/api/activity/map-tiles/dark/0/0/0", without, nil); status != 403 {
		t.Error("map pictures without the permission", status)
	}
}

// What someone played, and links into libraries, follow their own permission
// wherever they are shown.
func TestPlaysAndLibraryLinksFollowTheirPermission(t *testing.T) {
	f := newDelegateFixture(t)
	person := f.person(t, "viewer")
	server, _ := f.watchedServer(t, "http://home.invalid", person)
	accounts := fmt.Sprintf("/api/servers/%d/accounts", server)
	servers, _ := f.holder(t, "servers", "view_media_servers")
	if status, body := f.call("GET", accounts, servers, nil); status != 200 || strings.Contains(body, "A Film") {
		t.Error("shows the last play without View History", status, body)
	}
	if status, _ := f.call("GET", accounts+"?sort=last_played_asc", servers, nil); status != 403 {
		t.Error("sorted by a play the reader can't see", status)
	}
	libraries, _ := f.holder(t, "libraries", "view_libraries")
	if status, body := f.call("GET", "/api/libraries/1/media/1", libraries, nil); status != 200 || !strings.Contains(body, `"last_viewer":null`) {
		t.Error("shows who played it last", status, body)
	}
	plays, _ := f.holder(t, "plays", "view_streams", "view_history")
	both, _ := f.holder(t, "both", "view_streams", "view_history", "view_libraries")
	for _, path := range []string{"/api/activity/current?scope=all", fmt.Sprintf("/api/activity/timeline?server=%d", server)} {
		if status, body := f.call("GET", path, plays, nil); status != 200 || strings.Contains(body, `"media_id"`) {
			t.Error("links to a library the reader can't open", path, status, body)
		}
		if status, body := f.call("GET", path, both, nil); status != 200 || !strings.Contains(body, `"media_id":1`) {
			t.Error(path, status, body)
		}
	}
	if status, body := f.call("GET", "/api/libraries/1/media/1", both, nil); status != 200 || strings.Contains(body, `"last_viewer":null`) {
		t.Error(status, body)
	}
}

// Without View Media Servers a server is only a name.
func TestServersShowOnlyTheirNameWithoutViewMediaServers(t *testing.T) {
	f := newDelegateFixture(t)
	server, _ := f.watchedServer(t, "http://home.invalid", "")
	for _, permission := range []string{"view_streams", "view_history", "view_libraries", "view_media_servers"} {
		token, _ := f.holder(t, permission, permission)
		for _, path := range []string{"/api/servers", fmt.Sprintf("/api/servers/%d", server)} {
			status, body := f.call("GET", path, token, nil)
			full := strings.Contains(body, "home.invalid") && strings.Contains(body, "watch.invalid") && strings.Contains(body, "10.11.0") && strings.Contains(body, `"has_api_key":true`)
			none := !strings.Contains(body, "invalid") && !strings.Contains(body, "10.11.0") && strings.Contains(body, `"has_api_key":false`)
			if status != 200 || !strings.Contains(body, `"server_nickname":"Home"`) || permission == "view_media_servers" && !full || permission != "view_media_servers" && !none {
				t.Error(permission, path, status, body)
			}
		}
	}
}

// Someone who isn't an administrator stops only their own streams and those of
// people who rank below their role.
func TestStoppingStreamsFollowsTheRanks(t *testing.T) {
	for _, c := range []struct {
		name    string
		viewer  func(t *testing.T, f delegateFixture, actor string) string
		stopper []string
		allowed bool
	}{
		{"below", func(t *testing.T, f delegateFixture, _ string) string { return f.person(t, "viewer") }, []string{"stop_streams"}, true},
		{"not linked to anyone", func(*testing.T, delegateFixture, string) string { return "" }, []string{"stop_streams"}, true},
		{"their own", func(_ *testing.T, _ delegateFixture, actor string) string { return actor }, []string{"stop_streams"}, true},
		{"above", func(t *testing.T, f delegateFixture, _ string) string {
			return f.person(t, "viewer", f.role(t, "high", 60))
		}, []string{"stop_streams"}, false},
		{"an administrator", func(t *testing.T, f delegateFixture, _ string) string {
			return f.person(t, "viewer", f.role(t, "low-admin", 5, "admin"))
		}, []string{"manage_streams"}, false},
		{"the owner", func(_ *testing.T, f delegateFixture, _ string) string { return f.owner }, []string{"stop_streams"}, false},
		{"the owner, by an administrator", func(_ *testing.T, f delegateFixture, _ string) string { return f.owner }, []string{"admin"}, true},
		{"anyone, with only View Streams", func(t *testing.T, f delegateFixture, _ string) string { return f.person(t, "viewer") }, []string{"view_streams"}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newDelegateFixture(t)
			up := newTerminateUpstream(t)
			f.a.ProviderHTTP = up.server.Client()
			token, actor := f.holder(t, "stopper", c.stopper...)
			_, history := f.watchedServer(t, up.server.URL, c.viewer(t, f, actor))
			w := terminate(f.a, token, history, "")
			if (w.Code == 200) != c.allowed || !c.allowed && (w.Code != 403 || len(up.seen()) != 0) {
				t.Fatal(w.Code, w.Body.String(), up.seen())
			}
		})
	}
}

func TestDeletingAndImportingHistoryAreSeparate(t *testing.T) {
	f := newDelegateFixture(t)
	server, _ := f.watchedServer(t, "http://home.invalid", "")
	activityExec(t, f.s, "DELETE FROM media_activity_current")
	remove := fmt.Sprintf("/api/activity/servers/%d/timeline/delete", server)
	play := map[string]any{"ids": []string{"mum-1"}}
	status := fmt.Sprintf("/api/servers/%d/play-history", server)
	for permission, opens := range map[string]string{"view_history": "", "import_history": status, "delete_history": remove} {
		token, _ := f.holder(t, permission, permission)
		if code, body := f.call("GET", status, token, nil); (code == 200) != (opens == status) {
			t.Error(permission, "import", code, body)
		}
		if code, body := f.call("POST", remove, token, play); (code != 403) != (opens == remove) {
			t.Error(permission, "delete", code, body)
		}
	}
}

// Someone who may edit servers but isn't an administrator can't have MUM send
// a saved key to an address of their choice.
func TestChangingAServersAddressNeedsItsKey(t *testing.T) {
	f := newDelegateFixture(t)
	server, _ := f.watchedServer(t, "http://home.invalid", "")
	path := fmt.Sprintf("/api/servers/%d", server)
	token, _ := f.holder(t, "editor", "edit_media_servers")
	admin, _ := f.holder(t, "admin", "admin")
	if status, body := f.call("PATCH", path, token, map[string]any{"url": "http://elsewhere.invalid"}); status != 400 || !strings.Contains(body, "API_KEY_REQUIRED") {
		t.Error(status, body)
	}
	for _, change := range []map[string]any{{"server_nickname": "House"}, {"url": "http://home.invalid", "color": "#112233"}, {"url": "http://elsewhere.invalid", "api_key": "another"}} {
		if status, body := f.call("PATCH", path, token, change); status != 200 {
			t.Error(change, status, body)
		}
	}
	if status, body := f.call("PATCH", path, admin, map[string]any{"url": "http://third.invalid"}); status != 200 {
		t.Error(status, body)
	}
	if status, _ := f.call("DELETE", path, token, nil); status != 403 {
		t.Error("removed without its permission", status)
	}
	remover, _ := f.holder(t, "remover", "remove_media_servers")
	if status, _ := f.call("DELETE", path, remover, nil); status != 409 {
		t.Error("the server still has accounts", status)
	}
	if status, _ := f.call("PATCH", path, remover, map[string]any{"server_nickname": "Mine"}); status != 403 {
		t.Error("changed without its permission", status)
	}
}

// Whoever changes how often a server is checked, the checks run for the owner.
func TestServerChecksKeepRunningForTheOwner(t *testing.T) {
	f := newDelegateFixture(t)
	token, actor := f.holder(t, "editor", "edit_media_servers")
	w := apiRequest(f.a, "POST", "/api/servers", token, map[string]any{"server_nickname": "Home", "service_type": "jellyfin", "url": "http://home.invalid", "api_key": "fixture-secret"}, nil)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	server := int64(responseData(t, w)["id"].(float64))
	read := func() (revision, config int64, interval int, owner sql.NullString, enabled bool) {
		if err := f.s.reader.QueryRow("SELECT q.revision,s.config_revision,q.interval_seconds,q.authorized_by,q.enabled FROM activity_monitor_schedules q JOIN media_servers s ON s.id=q.server_id WHERE s.id=?", server).Scan(&revision, &config, &interval, &owner, &enabled); err != nil {
			t.Fatal(err)
		}
		return
	}
	revision, config, _, owner, enabled := read()
	if owner.String != f.owner || !enabled {
		t.Fatal("a server someone else added isn't checked", owner, enabled)
	}
	if status, body := f.call("PUT", fmt.Sprintf("/api/settings/activity-monitoring/%d", server), token, map[string]any{"expected_actor_uuid": actor, "revision": revision, "server_revision": config, "interval_seconds": 60}); status != 200 {
		t.Fatal(status, body)
	}
	if _, _, interval, owner, enabled := read(); interval != 60 || owner.String != f.owner || !enabled {
		t.Error(interval, owner, enabled)
	}
}

// A sync reads only what the caller may read.
func TestSyncReadsOnlyWhatTheCallerMay(t *testing.T) {
	f := newDelegateFixture(t)
	var asked []string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		_, _ = w.Write([]byte("[]"))
	}))
	defer up.Close()
	f.a.ProviderHTTP = up.Client()
	server, _ := f.watchedServer(t, up.URL, "")
	users, _ := f.holder(t, "users", "edit_media_servers")
	libraries, _ := f.holder(t, "libraries", "sync_libraries")
	path := fmt.Sprintf("/api/servers/%d/", server)
	for _, c := range []struct{ token, path string }{{libraries, "sync"}, {libraries, "sync-users"}, {users, "sync-libraries"}, {users, "refresh-libraries"}} {
		if status, _ := f.call("POST", path+c.path, c.token, map[string]any{"expected_server_revision": 0}); status != 403 {
			t.Error(c.path, status)
		}
	}
	if status, _ := f.call("POST", "/api/users/sync-all", libraries, nil); status != 403 || len(asked) != 0 {
		t.Error(status, asked)
	}
	if _, body := f.call("POST", path+"sync", users, nil); slices.ContainsFunc(asked, func(p string) bool { return strings.Contains(p, "VirtualFolders") }) || len(asked) == 0 {
		t.Error("read the libraries too", asked, body)
	}
}

// Sync Libraries shows the library refreshes, and only those.
func TestSyncLibrariesReadsOnlyLibraryTasks(t *testing.T) {
	f := newDelegateFixture(t)
	f.watchedServer(t, "http://home.invalid", "")
	scopes := func(permission string) []string {
		token, _ := f.holder(t, permission, permission)
		if p, err := f.s.Authenticate(t.Context(), token); err != nil || !f.a.hub.canSubscribe(t.Context(), p, scheduledTasksChannel) {
			t.Error(permission, "gets no task events", err)
		}
		status, body := f.call("GET", "/api/settings/scheduled-tasks", token, nil)
		var answer struct {
			Data struct{ Tasks []struct{ Scope string } }
		}
		if status != 200 || json.Unmarshal([]byte(body), &answer) != nil {
			t.Fatal(permission, status, body)
		}
		var got []string
		for _, task := range answer.Data.Tasks {
			got = append(got, task.Scope)
		}
		return got
	}
	if got := scopes("sync_libraries"); !slices.Equal(got, []string{"libraries"}) {
		t.Error("Sync Libraries", got)
	}
	if got := scopes("edit_media_servers"); !slices.Contains(got, "users") || !slices.Contains(got, "libraries") {
		t.Error("Edit Media Servers", got)
	}
}

// A server's accounts say who someone is in MUM only with View Users.
func TestServerAccountsHideThePersonWithoutViewUsers(t *testing.T) {
	f := newDelegateFixture(t)
	person := f.person(t, "viewer")
	server, _ := f.watchedServer(t, "http://home.invalid", person)
	activityExec(t, f.s, "UPDATE service_accounts SET notes='a private note'")
	activityExec(t, f.s, "UPDATE user_accounts SET last_login_at='2026-12-01T10:00:00Z' WHERE uuid=?", person)
	for name, permissions := range map[string][]string{"servers": {"view_media_servers"}, "people": {"view_media_servers", "view_users"}} {
		token, _ := f.holder(t, name, permissions...)
		status, body := f.call("GET", fmt.Sprintf("/api/servers/%d/accounts", server), token, nil)
		if status != 200 {
			t.Fatal(status, body)
		}
		for _, detail := range []string{"a private note", "2026-12-01T10:00:00Z", person} {
			if strings.Contains(body, detail) != (name == "people") {
				t.Error(name, detail, body)
			}
		}
	}
}
