package main

import (
	"testing"
	"time"
)

func overview(t *testing.T, a *App, token string) map[string]any {
	t.Helper()
	w := apiRequest(a, "GET", "/api/arr-apps/overview", token, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	return responseData(t, w)
}

func overviewAppView(t *testing.T, view map[string]any, id int64) map[string]any {
	t.Helper()
	for _, raw := range view["apps"].([]any) {
		if app := raw.(map[string]any); int64(app["app_id"].(float64)) == id {
			return app
		}
	}
	t.Fatal("app missing from overview", id)
	return nil
}

func snapshot(t *testing.T, s *Store, id int64, missing, cutoff, upgrade, unreleased int) {
	t.Helper()
	activityExec(t, s, "INSERT INTO keep_searching_snapshots(app_id,missing_wanted,cutoff_wanted,upgrade_pool,unreleased,taken_at) VALUES(?,?,?,?,?,?)",
		id, missing, cutoff, upgrade, unreleased, utcTimestamp(time.Now()))
}

func rememberSearch(t *testing.T, s *Store, id int64, list, key, title string, ago time.Duration) {
	t.Helper()
	activityExec(t, s, "INSERT INTO keep_searching_state(app_id,list,remote_key,searched_at,title) VALUES(?,?,?,?,?)", id, list, key, utcTimestamp(time.Now().Add(-ago)), title)
}

func TestOverviewSumsSnapshots(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	radarr := addKeepSearchingApp(t, a, token, newWantedFixture(t, "Radarr"), "radarr")
	sonarr := addKeepSearchingApp(t, a, token, newWantedFixture(t, "Sonarr"), "sonarr")
	saveSearch(t, a, token, radarr, map[string]any{"cutoff_enabled": true, "upgrade_enabled": true})
	snapshot(t, s, radarr, 10, 4, 6, 3)
	snapshot(t, s, sonarr, 5, 0, 0, 1)
	rememberSearch(t, s, radarr, "missing", "m1", "A", time.Hour)
	rememberSearch(t, s, radarr, "missing", "m2", "B", 20*24*time.Hour) // out of its 3-day cooldown
	rememberSearch(t, s, radarr, "cutoff", "m3", "C", time.Hour)
	rememberSearch(t, s, radarr, "upgrade", "m4", "D", time.Hour)
	rememberSearch(t, s, sonarr, "missing", "e1", "E", time.Hour)

	v := overview(t, a, token)
	if v["apps_total"] != float64(2) || v["apps_on"] != float64(1) {
		t.Fatal(v["apps_total"], v["apps_on"])
	}
	library := v["library"].(map[string]any)
	want := map[string]float64{"tracked": 25, "missing_cooldown": 2, "cutoff_cooldown": 1, "upgrade_cooldown": 1, "unreleased": 4, "eligible": 17, "gated": 4}
	for k, n := range want {
		if library[k] != n {
			t.Error(k, library[k], "want", n)
		}
	}
	parts := library["eligible"].(float64) + library["missing_cooldown"].(float64) + library["cutoff_cooldown"].(float64) + library["upgrade_cooldown"].(float64) + library["unreleased"].(float64)
	if parts != library["tracked"] {
		t.Fatal("bar parts don't add up", library)
	}
	app := overviewAppView(t, v, radarr)
	if app["wanted"] != float64(20) || app["eligible"] != float64(14) || app["enabled"] != true || app["type"] != "radarr" || app["name"] != "Main" {
		t.Fatal(app)
	}
	if chips := app["chips"].(map[string]any); chips["sleep_interval_mins"] != float64(15) || chips["upgrade_cooldown_days"] != float64(90) || chips["cutoff_enabled"] != true {
		t.Fatal(chips)
	}
}

func TestOverviewRecentLimitedToFive(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	radarr := addKeepSearchingApp(t, a, token, newWantedFixture(t, "Radarr"), "radarr")
	sonarr := addKeepSearchingApp(t, a, token, newWantedFixture(t, "Sonarr"), "sonarr")
	run := func(id int64, ago time.Duration, titles string) {
		at := utcTimestamp(time.Now().Add(-ago))
		activityExec(t, s, "UPDATE keep_searching_totals SET last_searched_at=? WHERE app_id=?", at, id)
		activityExec(t, s, "INSERT INTO keep_searching_runs(app_id,started_at,finished_at,missing_searched,upgrades_searched,code,message,titles) VALUES(?,?,?,1,1,'searched','',?)", id, at, at, titles)
	}
	run(radarr, 3*time.Hour, `["Old A","Old B"]`)
	run(sonarr, 2*time.Hour, `["Show S01 (request)","Show S02E01 (cutoff)"]`)
	run(radarr, time.Hour, `["New A","New B (upgrade)","New C (cutoff)"]`)
	recent := overview(t, a, token)["recent"].([]any)
	if len(recent) != 5 {
		t.Fatal(recent)
	}
	first, fourth := recent[0].(map[string]any), recent[3].(map[string]any)
	if first["title"] != "New A" || first["pass"] != "missing" || recent[1].(map[string]any)["pass"] != "upgrade" || recent[2].(map[string]any)["pass"] != "cutoff" {
		t.Fatal(recent)
	}
	if fourth["title"] != "Show S01" || fourth["pass"] != "request" || fourth["app_type"] != "sonarr" || int64(fourth["app_id"].(float64)) != sonarr {
		t.Fatal(fourth)
	}
	if v := overview(t, a, token); v["last_search_at"] == nil || overviewAppView(t, v, radarr)["last_search_at"] == nil {
		t.Fatal("last search", v["last_search_at"])
	}
}

func TestOverviewCooldownNextSoonestPerPass(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	id := addKeepSearchingApp(t, a, token, newWantedFixture(t, "Radarr"), "radarr")
	saveSearch(t, a, token, id, map[string]any{"cooldown_days": 3, "cutoff_enabled": true, "cutoff_cooldown_days": 21})
	rememberSearch(t, s, id, "missing", "m1", "Missing soonest", 70*time.Hour) // ready in 2h
	rememberSearch(t, s, id, "missing", "m2", "Missing next", 60*time.Hour)    // ready in 12h
	rememberSearch(t, s, id, "missing", "m3", "Missing later", time.Hour)
	rememberSearch(t, s, id, "cutoff", "m4", "Cutoff one", 20*24*time.Hour) // ready in a day
	app := overviewAppView(t, overview(t, a, token), id)
	next := app["cooldown_next"].([]any)
	if app["cooldown_total"] != float64(4) || len(next) != 3 {
		t.Fatal(app)
	}
	titles := []string{}
	for _, raw := range next {
		titles = append(titles, raw.(map[string]any)["title"].(string))
	}
	// One per pass first (soonest of each), then the next soonest.
	if titles[0] != "Missing soonest" || titles[1] != "Missing next" || titles[2] != "Cutoff one" {
		t.Fatal(titles)
	}
	if next[2].(map[string]any)["pass"] != "cutoff" || next[0].(map[string]any)["ready_at"] == nil {
		t.Fatal(next)
	}
}

func TestOverviewHourlyBudgetClampsUpgrade(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	id := addKeepSearchingApp(t, a, token, newWantedFixture(t, "Radarr"), "radarr")
	saveSearch(t, a, token, id, map[string]any{"hourly_cap": 4, "upgrade_enabled": true, "upgrade_hourly_cap": 9})
	activityExec(t, s, "INSERT INTO keep_searching_sends(app_id,pass,sent_at) VALUES(?,'missing',?),(?,'upgrade',?)", id, utcTimestamp(time.Now()), id, utcTimestamp(time.Now()))
	app := overviewAppView(t, overview(t, a, token), id)
	if app["hourly_used"] != float64(2) || app["hourly_cap"] != float64(9) {
		t.Fatal("4 missing + upgrade held to 5", app["hourly_used"], app["hourly_cap"])
	}
	// A search with no cap leaves the whole budget uncapped.
	saveSearch(t, a, token, id, map[string]any{"hourly_cap": 0, "upgrade_enabled": true})
	if app := overviewAppView(t, overview(t, a, token), id); app["hourly_cap"] != float64(0) {
		t.Fatal(app["hourly_cap"])
	}
}

func TestOverviewNoRunYet(t *testing.T) {
	a, _ := testApp(t)
	token, _ := bootstrapOwner(t, a)
	id := addKeepSearchingApp(t, a, token, newWantedFixture(t, "Radarr"), "radarr")
	v := overview(t, a, token)
	app := overviewAppView(t, v, id)
	if app["wanted"] != nil || app["eligible"] != nil || app["last_search_at"] != nil || app["next_run_at"] != nil || app["enabled"] != false || app["running"] != false {
		t.Fatal(app)
	}
	if v["last_search_at"] != nil || len(v["recent"].([]any)) != 0 || v["apps_on"] != float64(0) || v["library"].(map[string]any)["tracked"] != float64(0) {
		t.Fatal(v)
	}
}

func TestOverviewNeedsAdministrator(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies", "manage_requests")
	if w := apiRequest(a, "GET", "/api/arr-apps/overview", member, nil, nil); w.Code != 403 {
		t.Fatal(w.Code)
	}
}

func TestKeepSearchingRunLeavesASnapshot(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	radarr := newWantedFixture(t, "Radarr")
	future := time.Now().Add(30 * 24 * time.Hour).UTC().Format(time.RFC3339)
	radarr.missing = []map[string]any{movie(1, "Out", nil), movie(2, "Not out", map[string]any{"isAvailable": false, "digitalRelease": future}), movie(3, "Out too", nil)}
	radarr.cutoff = []map[string]any{movie(4, "Better", nil)}
	id := addKeepSearchingApp(t, a, token, radarr, "radarr")
	saveSearch(t, a, token, id, map[string]any{"batch_size": 1, "cutoff_enabled": true})
	runNow(t, a, token, id)
	var missing, cutoff, upgrade, unreleased int
	if err := s.reader.QueryRow("SELECT missing_wanted,cutoff_wanted,upgrade_pool,unreleased FROM keep_searching_snapshots WHERE app_id=?", id).Scan(&missing, &cutoff, &upgrade, &unreleased); err != nil {
		t.Fatal(err)
	}
	if missing != 3 || cutoff != 1 || upgrade != 0 || unreleased != 1 {
		t.Fatal(missing, cutoff, upgrade, unreleased)
	}
	// Searched titles are remembered with their names for the overview.
	var titled int
	if err := s.reader.QueryRow("SELECT count(*) FROM keep_searching_state WHERE app_id=? AND title<>''", id).Scan(&titled); err != nil || titled != 2 {
		t.Fatal(titled, err)
	}
	// A run that can't read a list keeps the last numbers it saw.
	activityExec(t, s, "DELETE FROM keep_searching_sends WHERE app_id=?", id)
	saveSearch(t, a, token, id, map[string]any{"batch_size": 1, "cutoff_enabled": true, "hourly_cap": 1, "cutoff_hourly_cap": 1})
	activityExec(t, s, "INSERT INTO keep_searching_sends(app_id,pass,sent_at) VALUES(?,'missing',?),(?,'cutoff',?)", id, utcTimestamp(time.Now()), id, utcTimestamp(time.Now()))
	runNow(t, a, token, id)
	if err := s.reader.QueryRow("SELECT missing_wanted,unreleased FROM keep_searching_snapshots WHERE app_id=?", id).Scan(&missing, &unreleased); err != nil || missing != 3 || unreleased != 1 {
		t.Fatal(missing, unreleased, err)
	}
}
