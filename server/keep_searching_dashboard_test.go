package main

import (
	"strings"
	"testing"
	"time"
)

func TestKeepSearchingDashboardTotalsAndReset(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	f := newWantedFixture(t, "Radarr")
	f.missing = []map[string]any{movie(1, "Missing", nil)}
	f.cutoff = []map[string]any{movie(2, "Upgrade", nil)}
	id := addKeepSearchingApp(t, a, token, f, "radarr")
	if w := apiRequest(a, "PUT", "/api/arr-apps/"+itoa(id)+"/keep-searching", token, searchSettings(0, map[string]any{"cutoff_enabled": true}), nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if ran, err := a.runDueKeepSearching(t.Context()); !ran || err != nil {
		t.Fatal(ran, err)
	}
	w := apiRequest(a, "GET", "/api/arr-apps/keep-searching/summary", token, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	row := responseData(t, w)["apps"].([]any)[0].(map[string]any)
	if row["missing_total"] != float64(1) || row["upgrade_total"] != float64(1) || row["hourly_used"] != float64(2) || row["hourly_cap"] != float64(40) {
		// Every search that is on counts, against their caps together.
		t.Fatal(row)
	}
	path := "/api/arr-apps/" + itoa(id) + "/keep-searching/reset"
	if w := apiRequest(a, "POST", path, token, map[string]any{"revision": row["revision"]}, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	w = apiRequest(a, "GET", "/api/arr-apps/keep-searching/summary", token, nil, nil)
	row = responseData(t, w)["apps"].([]any)[0].(map[string]any)
	if row["missing_total"] != float64(0) || row["upgrade_total"] != float64(0) || row["hourly_used"] != float64(2) {
		t.Fatal("reset changed safety cap", row)
	}
	// The last search outlives both the reset and the run log.
	activityExec(t, s, "UPDATE keep_searching_runs SET code='nothing_to_search'")
	if v := overview(t, a, token); v["last_search_at"] == nil || overviewAppView(t, v, id)["last_search_at"] == nil {
		t.Fatal("forgot the last search", v)
	}
	if countRows(t, s, "SELECT count(*) FROM keep_searching_runs WHERE app_id=?", id) != 1 {
		t.Fatal("reset removed history")
	}
	if w := apiRequest(a, "POST", path, token, map[string]any{"revision": 1}, nil); w.Code != 409 {
		t.Fatal("accepted stale reset", w.Code, w.Body.String())
	}
	activityExec(t, s, "UPDATE keep_searching_settings SET run_state='running',runner_id=? WHERE app_id=?", a.scheduler.runner, id)
	if w := apiRequest(a, "POST", path, token, map[string]any{"revision": row["revision"]}, nil); w.Code != 409 {
		t.Fatal("reset during run", w.Code, w.Body.String())
	}
	if w := apiRequest(a, "GET", "/api/arr-apps/keep-searching/summary", "", nil, nil); w.Code != 401 {
		t.Fatal("anonymous access", w.Code)
	}
	if strings.Contains(w.Body.String(), arrFixtureKey) {
		t.Fatal("leaked key")
	}
}

func TestDashboardShowsStuckDownloads(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	id := addKeepSearchingApp(t, a, token, newWantedFixture(t, "Radarr"), "radarr")
	stuck := func() map[string]any {
		t.Helper()
		w := apiRequest(a, "GET", "/api/arr-apps/keep-searching/summary", token, nil, nil)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		return responseData(t, w)["apps"].([]any)[0].(map[string]any)["stuck_downloads"].(map[string]any)
	}
	if got := stuck(); got["state"] != "off" || got["next_run_at"] != nil || got["last_finished_at"] != nil || got["stuck"] != float64(0) {
		t.Fatal("never set up", got)
	}
	now := time.Now()
	recent, old, next := utcTimestamp(now.Add(-time.Hour)), utcTimestamp(now.Add(-31*24*time.Hour)), utcTimestamp(now.Add(5*time.Minute))
	activityExec(t, s, "INSERT INTO stuck_downloads_settings(app_id,enabled,dry_run,next_run_at,last_finished_at,updated_at) VALUES(?,1,0,?,?,?)", id, next, recent, recent)
	for _, item := range []struct {
		key             string
		strikes, failed int
	}{{"moving", 0, 0}, {"stuck-1", 1, 0}, {"stuck-2", 3, 0}, {"failed", 2, 1}} {
		activityExec(t, s, "INSERT INTO stuck_downloads_items(app_id,download_key,title,size_left,strikes,failed_import,first_seen_at,seen_at) VALUES(?,?,?,1,?,?,?,?)", id, item.key, item.key, item.strikes, item.failed, recent, recent)
	}
	for _, removal := range []struct{ outcome, at string }{{"removed", recent}, {"removed", old}, {"would_remove", recent}, {"failed", recent}} {
		activityExec(t, s, "INSERT INTO stuck_downloads_removals(app_id,download_key,title,reason,outcome,strikes,occurred_at) VALUES(?,'k','A','stalled',?,3,?)", id, removal.outcome, removal.at)
	}
	got := stuck()
	if got["state"] != "scheduled" || got["next_run_at"] != next || got["dry_run"] != false || got["stuck"] != float64(2) || got["failed_imports"] != float64(1) ||
		got["removed_30d"] != float64(1) || got["would_remove_30d"] != float64(1) {
		t.Fatal(got)
	}
	activityExec(t, s, "UPDATE arr_apps SET enabled=0")
	if got := stuck(); got["state"] != "paused" || got["next_run_at"] != nil {
		t.Fatal("app off", got)
	}
}

func TestLastSearchUpgrade(t *testing.T) {
	s := storeBefore(t, "106", `INSERT INTO arr_apps(id,kind,name,url,api_key,version,created_at,updated_at) VALUES
 (1,'lidarr','Run','http://a.test','k','5','now','now'),(2,'lidarr','Title','http://b.test','k','4','now','now'),(3,'lidarr','Never','http://c.test','k','3','now','now');
 INSERT INTO keep_searching_runs(app_id,started_at,finished_at,missing_searched,upgrades_searched,code) VALUES
 (1,'2026-12-01T00:00:00Z','2026-12-02T00:00:00Z',1,0,'searched'),(1,'2026-12-03T00:00:00Z','2026-12-03T00:00:00Z',0,0,'nothing_to_search');
 INSERT INTO keep_searching_state(app_id,list,remote_key,searched_at) VALUES(1,'missing','m1','2026-12-01T00:00:00Z'),(2,'missing','m1','2026-12-05T00:00:00Z');`)
	for id, want := range map[int]string{1: "2026-12-02T00:00:00Z", 2: "2026-12-05T00:00:00Z", 3: ""} {
		var got string
		if err := s.reader.QueryRow("SELECT coalesce(last_searched_at,'') FROM keep_searching_totals WHERE app_id=?", id).Scan(&got); err != nil || got != want {
			t.Fatal(id, got, err)
		}
	}
}

func TestKeepSearchingDashboardRequiresAdministrator(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	owner, _ := s.Authenticate(t.Context(), token)
	hash, err := hashPassword("a-strong-member-password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAccount(t.Context(), owner.UUID, "viewer", hash, false); err != nil {
		t.Fatal(err)
	}
	w := apiRequest(a, "POST", "/api/auth/login", "", map[string]any{"username": "viewer", "password": "a-strong-member-password"}, nil)
	memberToken := responseData(t, w)["access_token"].(string)
	viewer, err := s.Authenticate(t.Context(), memberToken)
	if err != nil {
		t.Fatal(err)
	}
	if !a.hub.canSubscribe(t.Context(), owner, keepSearchingChannel) || a.hub.canSubscribe(t.Context(), viewer, keepSearchingChannel) {
		t.Fatal("wrong Keep Searching channel scope")
	}
	for _, tc := range []struct{ method, path string }{
		{"GET", "/api/arr-apps/keep-searching/summary"},
		{"POST", "/api/arr-apps/1/keep-searching/reset"},
	} {
		w := apiRequest(a, tc.method, tc.path, memberToken, map[string]any{"revision": 1}, nil)
		if w.Code != 403 {
			t.Fatalf("%s %s: got %d", tc.method, tc.path, w.Code)
		}
	}
}
