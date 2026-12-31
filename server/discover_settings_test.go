package main

import (
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func discoverSettingsView(t *testing.T, a *App, token string) map[string]any {
	t.Helper()
	w := apiRequest(a, "GET", "/api/settings/discover", token, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	return responseData(t, w)
}

func saveDiscover(a *App, token string, body map[string]any) int {
	return apiRequest(a, "PUT", "/api/settings/discover", token, body, nil).Code
}

func sessionFlags(t *testing.T, a *App, token string) map[string]any {
	t.Helper()
	w := apiRequest(a, "GET", "/api/auth/session", token, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	return responseData(t, w)["feature_flags"].(map[string]any)
}

// setDiscover turns Discover on or off directly.
func setDiscover(t *testing.T, s *Store, enabled bool) {
	t.Helper()
	if _, err := s.writer.Exec("UPDATE discover_settings SET enabled=?,revision=revision+1 WHERE singleton=1", enabled); err != nil {
		t.Fatal(err)
	}
}

// standInArr connects a Radarr or Sonarr that answers nothing, so requests of
// that kind can be made, unless one is connected already.
func standInArr(t *testing.T, s *Store, kind string) {
	t.Helper()
	availability, seriesType, folders := any("released"), any(nil), any(nil)
	switch kind {
	case "sonarr":
		availability, seriesType, folders = nil, "standard", 1
	case "lidarr":
		availability = nil
	}
	if _, err := s.writer.Exec(`INSERT INTO arr_apps(kind,name,url,api_key,is_default,enabled,quality_profile_id,root_folder,minimum_availability,series_type,season_folders,version,created_at,updated_at)
	 SELECT ?,'Stand-in','http://127.0.0.1:9','stand-in-key',1,1,1,'/media',?,?,?,'5.0.0','2000-01-01T00:00:00Z','2000-01-01T00:00:00Z'
	 WHERE NOT EXISTS(SELECT 1 FROM arr_apps WHERE kind=? AND is_default=1)`, kind, availability, seriesType, folders, kind); err != nil {
		t.Fatal(err)
	}
}

func TestDiscoverSettingsStartOffAndSaveWithRevision(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)

	view := discoverSettingsView(t, a, owner)
	if _, stored := view["movies"]; stored || view["enabled"] != false || view["revision"] != float64(1) ||
		view["radarr_ready"] != false || view["sonarr_ready"] != false || view["tmdb"] == nil {
		t.Fatal(view)
	}
	user, err := s.CreateAccount(t.Context(), mustAuthenticate(t, s, owner), "member", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	session, _ := s.issueSession(t.Context(), user, false)
	member := session.Access
	if w := apiRequest(a, "GET", "/api/settings/discover", member, nil, nil); w.Code != 403 {
		t.Fatal("a member read the Discover settings", w.Code)
	}
	if code := saveDiscover(a, member, map[string]any{"revision": 1, "enabled": true, "requests_enabled": true}); code != 403 {
		t.Fatal("a member changed the Discover settings", code)
	}
	// Which types can be requested follows the apps that take requests, so
	// there are no per-type switches to send.
	if code := saveDiscover(a, owner, map[string]any{"revision": 1, "enabled": true, "requests_enabled": true, "movies": true, "tv": false}); code != 400 {
		t.Fatal("per-type switches were accepted", code)
	}
	if code := saveDiscover(a, owner, map[string]any{"revision": 1, "enabled": true, "requests_enabled": true}); code != 200 {
		t.Fatal(code)
	}
	if code := saveDiscover(a, owner, map[string]any{"revision": 1, "enabled": false, "requests_enabled": true}); code != 409 {
		t.Fatal("a stale save was accepted", code)
	}
	standInArr(t, s, "radarr")
	if view := discoverSettingsView(t, a, owner); view["radarr_ready"] != true || view["revision"] != float64(2) {
		t.Fatal(view)
	}
	if code := saveDiscover(a, owner, map[string]any{"revision": 2, "enabled": true, "requests_enabled": true}); code != 200 {
		t.Fatal(code)
	}
	if countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='settings.discover'") != 2 {
		t.Fatal("changes are not audited")
	}
}

func TestRequestsSwitchStopsNewRequestsButKeepsBrowsing(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies", "request_series")
	setDiscover(t, s, true)
	view := discoverSettingsView(t, a, owner)
	if view["requests_enabled"] != true {
		t.Fatal("requests start on", view)
	}
	revision := view["revision"]
	if code := saveDiscover(a, owner, map[string]any{"revision": revision, "enabled": true}); code != 400 {
		t.Fatal("a save without the requests switch was accepted", code)
	}
	if code := saveDiscover(a, owner, map[string]any{"revision": revision, "enabled": true, "requests_enabled": false}); code != 200 {
		t.Fatal(code)
	}
	if view := discoverSettingsView(t, a, owner); view["requests_enabled"] != false || view["enabled"] != true {
		t.Fatal(view)
	}
	if w := apiRequest(a, "GET", "/api/discover/movie/603", member, nil, nil); w.Code != 200 {
		t.Fatal("browsing stopped with requests off", w.Code, w.Body.String())
	}
	for _, token := range []string{owner, member} {
		if w := request(a, token, movieRequest); w.Code != 403 {
			t.Fatal("requested with requests off", w.Code, w.Body.String())
		}
		if f := sessionFlags(t, a, token); f["discover"] != true || f["request_movies"] != false || f["request_tv"] != false || f["request_movies_4k"] != false {
			t.Fatal("requests offered while off", f)
		}
	}
	w := apiRequest(a, "GET", "/api/auth/session", member, nil, nil)
	if perms := responseData(t, w)["permissions"].([]any); slices.ContainsFunc(perms, func(p any) bool { return strings.HasPrefix(p.(string), "request_") }) {
		t.Fatal("request rights shown while requests are off", perms)
	}
	// Reviewers keep their rights, so requests made earlier can still be decided.
	reviewer, _ := requestMember(t, a, s, owner, "reviewer", "manage_requests", "view_requests")
	w = apiRequest(a, "GET", "/api/auth/session", reviewer, nil, nil)
	if perms := responseData(t, w)["permissions"].([]any); !slices.Contains(perms, any("manage_requests")) || !slices.Contains(perms, any("view_requests")) {
		t.Fatal("reviewers lost their rights with requests off", perms)
	}
	if countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='settings.discover' AND details LIKE '%requests_enabled%'") != 1 {
		t.Fatal("the requests switch is not audited")
	}
}

func mustAuthenticate(t *testing.T, s *Store, token string) string {
	t.Helper()
	p, err := s.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	return p.UUID
}

func TestSessionCarriesDiscoverFlags(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	member, _ := requestMember(t, a, s, owner, "member")
	setDiscover(t, s, false)
	for _, token := range []string{owner, member} {
		if f := sessionFlags(t, a, token); f["discover"] != false || f["request_movies"] != false || f["request_tv"] != false {
			t.Fatal("Discover shows as on while off", f)
		}
	}
	setDiscover(t, s, true)
	activityExec(t, s, "UPDATE arr_apps SET is_default=0 WHERE kind='sonarr'")
	for _, token := range []string{owner, member} {
		if f := sessionFlags(t, a, token); f["discover"] != true || f["request_movies"] != true || f["request_tv"] != false {
			t.Fatal(f)
		}
	}
	// Without an enabled Radarr, movies can't be requested even while it takes requests.
	activityExec(t, s, "UPDATE arr_apps SET enabled=0 WHERE kind='radarr'")
	if f := sessionFlags(t, a, owner); f["request_movies"] != false {
		t.Fatal(f)
	}
}

func TestDiscoverOffHidesEverything(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies", "request_series")
	setDiscover(t, s, false)
	for _, token := range []string{owner, member} {
		for _, call := range [][2]string{
			{"GET", "/api/discover/search?query=matrix"}, {"GET", "/api/discover/movie/603"}, {"GET", "/api/discover/lists/trending"}, {"GET", "/api/discover/browse/movie"},
			{"GET", "/api/discover/genres/movie"}, {"GET", "/api/discover/genres/movie/pictures"}, {"GET", "/api/discover/music/genres/pictures?genres=pop"}, {"GET", "/api/discover/languages"}, {"GET", "/api/discover/regions"}, {"GET", "/api/discover/certifications/movie"}, {"GET", "/api/discover/providers/movie"},
			{"GET", "/api/discover/companies?query=pixar"}, {"GET", "/api/discover/keywords?query=space"},
			{"GET", "/api/requests"}, {"POST", "/api/requests"}, {"GET", "/api/admin-requests"}, {"GET", "/api/admin-requests/summary"},
		} {
			if token == member && strings.HasPrefix(call[1], "/api/admin-requests") {
				continue // members are refused administrators' pages first
			}
			var body any
			if call[0] == "POST" {
				body = movieRequest
			}
			if w := apiRequest(a, call[0], call[1], token, body, nil); w.Code != 404 || !strings.Contains(w.Body.String(), "DISCOVER_OFF") {
				t.Fatal(call, "answered while Discover is off", w.Code, w.Body.String())
			}
		}
	}
	w := apiRequest(a, "GET", "/api/auth/session", member, nil, nil)
	if perms := responseData(t, w)["permissions"].([]any); slices.ContainsFunc(perms, func(p any) bool { return strings.HasPrefix(p.(string), "request_") }) {
		t.Fatal("request rights shown while Discover is off", perms)
	}
}

func TestBrowseOnlyDiscover(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies", "request_series")
	setDiscover(t, s, true)
	activityExec(t, s, "UPDATE arr_apps SET is_default=0")
	if w := apiRequest(a, "GET", "/api/discover/movie/603", member, nil, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, token := range []string{owner, member} {
		if w := request(a, token, movieRequest); w.Code != 403 {
			t.Fatal("requested while only browsing", w.Code)
		}
	}
	if f := sessionFlags(t, a, member); f["discover"] != true || f["request_movies"] != false || f["request_tv"] != false {
		t.Fatal(f)
	}
}

func TestTypeOffStillShowsTitlesButRefusesRequests(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies", "request_series")
	setDiscover(t, s, true)
	activityExec(t, s, "UPDATE arr_apps SET is_default=0 WHERE kind='radarr'")
	if w := apiRequest(a, "GET", "/api/discover/movie/603", member, nil, nil); w.Code != 200 {
		t.Fatal("a movie page didn't open with movie requests off", w.Code, w.Body.String())
	}
	for _, token := range []string{owner, member} {
		if w := request(a, token, movieRequest); w.Code != 403 {
			t.Fatal("a movie was requested with movie requests off", w.Code, w.Body.String())
		}
	}
	w := apiRequest(a, "GET", "/api/auth/session", member, nil, nil)
	if perms := responseData(t, w)["permissions"].([]any); len(perms) != 3 || perms[0] != "report_issues" || perms[1] != "request_series" || perms[2] != "view_issues" {
		t.Fatal(perms)
	}
	if w := request(a, member, map[string]any{"media_type": "tv", "tmdb_id": 1399, "all_seasons": true}); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestRequestTypesNeedTheirArr(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies")
	if w := request(a, member, movieRequest); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	// Radarr goes away: nobody can request a movie, and the waiting request
	// can't be approved until it's back.
	activityExec(t, s, "UPDATE arr_apps SET enabled=0 WHERE kind='radarr'")
	activityExec(t, s, "DELETE FROM media_requests")
	if w := request(a, owner, movieRequest); w.Code != 403 {
		t.Fatal("the owner requested a movie without Radarr", w.Code, w.Body.String())
	}
	activityExec(t, s, "UPDATE arr_apps SET enabled=1 WHERE kind='radarr'")
	request(a, member, movieRequest)
	activityExec(t, s, "UPDATE arr_apps SET enabled=0 WHERE kind='radarr'")
	view := reviewList(t, a, owner, "pending")[0].(map[string]any)
	w := decide(a, owner, view["id"], "approve", map[string]any{"revision": view["revision"]})
	if w.Code != 409 || !strings.Contains(w.Body.String(), "ARR_NOT_SET_UP") {
		t.Fatal("approved without Radarr", w.Code, w.Body.String())
	}
	if status, _ := requestStatus(t, s, view["id"].(float64)); status != "pending" {
		t.Fatal(status)
	}
	if w := decide(a, owner, view["id"], "decline", map[string]any{"revision": view["revision"]}); w.Code != 200 {
		t.Fatal("couldn't decline", w.Code, w.Body.String())
	}
}

func TestDiscoverOffPausesTheWorker(t *testing.T) {
	a, s, owner, f, id, server, remote := searchRequestSetup(t, "radarr")
	f.set(func(f *arrLibraryFixture) { f.titles[remote]["isAvailable"] = true })
	activityExec(t, s, "UPDATE request_handoffs SET sent_at=? WHERE request_id=?", utcTimestamp(time.Now().Add(-2*time.Hour)), int64(id))
	setDiscover(t, s, false)
	// Keep searching still runs, without requests.
	if commands := searchRun(t, a, s, f, server); len(commands) != 0 {
		t.Fatal("searched a request while Discover is off", commands)
	}
	// The movie arriving doesn't complete it or notify anyone.
	notices := countRows(t, s, "SELECT count(*) FROM admin_notifications")
	catalogueTitle(t, s, "movie", 603, nil)
	checkRequests(t, a)
	if status, _ := requestStatus(t, s, id); status != "processing" || countRows(t, s, "SELECT count(*) FROM admin_notifications") != notices {
		t.Fatal("the request moved on while Discover is off", status)
	}

	// A second approved request waits instead of being handed off.
	setDiscover(t, s, true)
	member, _ := requestMember(t, a, s, owner, "second", "request_series")
	if w := request(a, member, map[string]any{"media_type": "tv", "tmdb_id": 1399, "all_seasons": true}); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	pending := reviewList(t, a, owner, "pending")[0].(map[string]any)
	if w := decide(a, owner, pending["id"], "approve", map[string]any{"revision": pending["revision"]}); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	setDiscover(t, s, false)
	tried := func() int {
		return countRows(t, s, "SELECT count(*) FROM request_handoffs h JOIN media_requests r ON r.id=h.request_id WHERE r.media_type='tv' AND (h.attempts>0 OR h.next_attempt_at>?)", utcTimestamp(time.Now()))
	}
	if runHandoff(t, a) || tried() != 0 {
		t.Fatal("a hand-off ran while Discover is off")
	}
	setDiscover(t, s, true)
	runHandoff(t, a)
	if tried() != 1 {
		t.Fatal("the hand-off didn't resume")
	}
}

func TestApprovedRequestsWaitForAServer(t *testing.T) {
	a, s, owner, _, id := handoffSetup(t, "radarr")
	// Radarr goes away after the approval but before the hand-off.
	activityExec(t, s, "UPDATE arr_apps SET enabled=0")
	if view := discoverSettingsView(t, a, owner); view["radarr_ready"] != false {
		t.Fatal("a disabled Radarr counts as connected", view)
	}
	runHandoff(t, a)
	if status, _ := requestStatus(t, s, id); status != "approved" || countRows(t, s, "SELECT count(*) FROM admin_notifications WHERE notification_type='REQUEST_FAILED'") != 0 {
		t.Fatal("a request without a server failed instead of waiting", status)
	}
	if countRows(t, s, "SELECT count(*) FROM request_handoffs WHERE request_id=? AND next_attempt_at>? AND runner_id IS NULL", int64(id), utcTimestamp(time.Now())) != 1 {
		t.Fatal("the hand-off isn't waiting to look again")
	}
	activityExec(t, s, "UPDATE arr_apps SET enabled=1")
	activityExec(t, s, "UPDATE request_handoffs SET next_attempt_at=?", utcTimestamp(time.Now().Add(-time.Second)))
	runHandoff(t, a)
	if status, _ := requestStatus(t, s, id); status != "processing" {
		t.Fatal("the request wasn't sent once Radarr was back", status)
	}
}

// takesRequests flips an app's Takes requests switch.
func takesRequests(a *App, token string, id, revision int64, on bool) *httptest.ResponseRecorder {
	return apiRequest(a, "PUT", "/api/arr-apps/"+itoa(id)+"/requests", token, map[string]any{"revision": revision, "takes_requests": on}, nil)
}

func arrAppRevision(t *testing.T, s *Store, id int64) int64 {
	t.Helper()
	var revision int64
	if err := s.reader.QueryRow("SELECT revision FROM arr_apps WHERE id=?", id).Scan(&revision); err != nil {
		t.Fatal(err)
	}
	return revision
}

func TestRequestTypesFollowTheAppsThatTakeRequests(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies", "request_series")
	var first int64
	if err := s.reader.QueryRow("SELECT id FROM arr_apps WHERE kind='radarr'").Scan(&first); err != nil {
		t.Fatal(err)
	}
	activityExec(t, s, `INSERT INTO arr_apps(kind,name,url,api_key,is_default,enabled,quality_profile_id,root_folder,minimum_availability,version,created_at,updated_at)
	 VALUES('radarr','Second','http://127.0.0.1:9','stand-in-key',0,1,1,'/media','released','5.0.0','2000-01-01T00:00:00Z','2000-01-01T00:00:00Z')`)
	var second int64
	s.reader.QueryRow("SELECT id FROM arr_apps WHERE name='Second'").Scan(&second)

	// Turning one on turns off the other of its type and quality.
	if w := takesRequests(a, owner, second, arrAppRevision(t, s, second), true); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM arr_apps WHERE kind='radarr' AND is_default=1 AND name='Second'") != 1 || countRows(t, s, "SELECT count(*) FROM arr_apps WHERE kind='radarr' AND is_default=1") != 1 {
		t.Fatal("the other Radarr still takes requests")
	}
	if f := sessionFlags(t, a, member); f["request_movies"] != true {
		t.Fatal(f)
	}
	// With none taking requests, movies can't be requested and none takes over.
	if w := takesRequests(a, owner, second, arrAppRevision(t, s, second), false); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM arr_apps WHERE kind='radarr' AND is_default=1") != 0 {
		t.Fatal("another Radarr took requests on its own")
	}
	if f := sessionFlags(t, a, member); f["request_movies"] != false || f["request_tv"] != true {
		t.Fatal(f)
	}
	if view := discoverSettingsView(t, a, owner); view["radarr_ready"] != false {
		t.Fatal(view)
	}
	if w := request(a, member, movieRequest); w.Code != 403 {
		t.Fatal("a movie was requested with no Radarr taking requests", w.Code)
	}
	// A 4K app taking requests leaves the standard one alone.
	activityExec(t, s, "UPDATE arr_apps SET is_4k=1 WHERE id=?", second)
	takesRequests(a, owner, first, arrAppRevision(t, s, first), true)
	if w := takesRequests(a, owner, second, arrAppRevision(t, s, second), true); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM arr_apps WHERE kind='radarr' AND is_default=1") != 2 {
		t.Fatal("a 4K app turned off the standard one")
	}
	if countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='arr.app.requests'") != 4 {
		t.Fatal("the switch is not audited")
	}
}

func TestTakesRequestsNeedsAdministratorAndCurrentRevision(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies", "manage_requests")
	var id int64
	s.reader.QueryRow("SELECT id FROM arr_apps WHERE kind='radarr'").Scan(&id)
	revision := arrAppRevision(t, s, id)
	if w := takesRequests(a, member, id, revision, false); w.Code != 403 {
		t.Fatal("a non-administrator changed where requests go", w.Code)
	}
	if w := takesRequests(a, owner, id, revision+1, false); w.Code != 409 {
		t.Fatal("a stale revision was accepted", w.Code)
	}
	if w := takesRequests(a, owner, id+100, 1, false); w.Code != 404 {
		t.Fatal("a missing app", w.Code)
	}
	if w := apiRequest(a, "PUT", "/api/arr-apps/"+itoa(id)+"/requests", owner, map[string]any{"revision": revision}, nil); w.Code != 400 {
		t.Fatal("a save without the switch", w.Code)
	}
	if countRows(t, s, "SELECT count(*) FROM arr_apps WHERE id=? AND is_default=1 AND revision=?", id, revision) != 1 {
		t.Fatal("a refused change was stored")
	}
}

func TestDiscoverMigrationKeepsTheSwitchAndDropsTypeFlags(t *testing.T) {
	s := storeBefore(t, "087", "UPDATE discover_settings SET enabled=1,request_movies=0,request_tv=1 WHERE singleton=1")
	if countRows(t, s, "SELECT count(*) FROM discover_settings WHERE singleton=1 AND enabled=1") != 1 {
		t.Fatal("Discover didn't stay on")
	}
	if countRows(t, s, "SELECT count(*) FROM pragma_table_info('discover_settings') WHERE name IN ('request_movies','request_tv')") != 0 {
		t.Fatal("the per-type flags are still stored")
	}
}
