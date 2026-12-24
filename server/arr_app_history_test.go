package main

import (
	"fmt"
	"testing"
	"time"
)

func arrAppList(t *testing.T, a *App, token string, id int64, path string) map[string]any {
	t.Helper()
	w := apiRequest(a, "GET", "/api/arr-apps/"+itoa(id)+path, token, nil, nil)
	if w.Code != 200 {
		t.Fatal(path, w.Code, w.Body.String())
	}
	return responseData(t, w)
}

func titlesOf(v map[string]any) []string {
	titles := []string{}
	for _, raw := range v["items"].([]any) {
		titles = append(titles, raw.(map[string]any)["title"].(string))
	}
	return titles
}

func TestSearchHistoryMigrationKeepsWhatRunsSearched(t *testing.T) {
	s := storeBefore(t, "107", `INSERT INTO arr_apps(id,kind,name,url,api_key,version,created_at,updated_at) VALUES(1,'lidarr','Main','http://a.test','k','5','now','now');
 INSERT INTO keep_searching_runs(app_id,started_at,finished_at,missing_searched,upgrades_searched,code,titles) VALUES
 (1,'2026-12-01T00:00:00Z','2026-12-01T00:00:00Z',2,2,'searched','["A (2020)","B (request)","C (cutoff)","D (upgrade)"]'),
 (1,'2026-12-02T00:00:00Z','2026-12-02T00:00:00Z',0,0,'nothing_to_search','[]');`)
	rows, err := s.reader.Query("SELECT title,pass,searched_at FROM keep_searching_history ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := ""
	for rows.Next() {
		var title, pass, at string
		if err := rows.Scan(&title, &pass, &at); err != nil {
			t.Fatal(err)
		}
		got += title + "/" + pass + "/" + at[:10] + " "
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if want := "A (2020)/missing/2026-12-01 B/request/2026-12-01 C/cutoff/2026-12-01 D/upgrade/2026-12-01 "; got != want {
		t.Fatal(got)
	}
}

func TestCooldownsListTheSoonestFirst(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	id := addKeepSearchingApp(t, a, token, newWantedFixture(t, "Radarr"), "radarr")
	saveSearch(t, a, token, id, map[string]any{"cooldown_days": 14, "cutoff_cooldown_days": 21, "upgrade_cooldown_days": 7})
	day := 24 * time.Hour
	rememberSearch(t, s, id, "missing", "m1", "Later", 1*day)
	rememberSearch(t, s, id, "missing", "m2", "Soon", 13*day)
	rememberSearch(t, s, id, "missing", "m3", "Ready", 15*day)
	rememberSearch(t, s, id, "missing", "m4", "Unwanted", 1*day)
	activityExec(t, s, "UPDATE keep_searching_state SET wanted=0 WHERE title='Unwanted'")
	rememberSearch(t, s, id, "cutoff", "c1", "Cutoff", 19*day)
	rememberSearch(t, s, id, "upgrade", "u1", "Upgrade", 156*time.Hour)

	all := arrAppList(t, a, token, id, "/keep-searching/cooldowns")
	if got := fmt.Sprint(titlesOf(all)); got != "[Upgrade Soon Cutoff Later]" {
		t.Fatal(got)
	}
	if n := all["pagination"].(map[string]any)["total_items"]; n != float64(4) || n != overviewAppView(t, overview(t, a, token), id)["cooldown_total"] {
		t.Fatal("total", n)
	}
	first := arrAppList(t, a, token, id, "/keep-searching/cooldowns?pass=missing&page_size=1")
	if fmt.Sprint(titlesOf(first)) != "[Soon]" || first["pagination"].(map[string]any)["total_pages"] != float64(2) {
		t.Fatal(first)
	}
	item := first["items"].([]any)[0].(map[string]any)
	searched, _ := time.Parse(time.RFC3339Nano, item["searched_at"].(string))
	ready, _ := time.Parse(time.RFC3339Nano, item["ready_at"].(string))
	if ready.Sub(searched) != 14*day {
		t.Fatal(item)
	}
	if got := titlesOf(arrAppList(t, a, token, id, "/keep-searching/cooldowns?pass=missing&page_size=1&page=2")); fmt.Sprint(got) != "[Later]" {
		t.Fatal(got)
	}
	if w := apiRequest(a, "GET", "/api/arr-apps/"+itoa(id)+"/keep-searching/cooldowns?pass=request", token, nil, nil); w.Code != 400 {
		t.Fatal(w.Code)
	}
}

func TestSearchHistoryKeepsThirtyDays(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	radarr := newWantedFixture(t, "Radarr")
	radarr.missing = []map[string]any{movie(1, "New Movie", nil)}
	id := addKeepSearchingApp(t, a, token, radarr, "radarr")
	other := addKeepSearchingApp(t, a, token, newWantedFixture(t, "Sonarr"), "sonarr")
	add := func(app int64, title string, ago time.Duration) {
		activityExec(t, s, "INSERT INTO keep_searching_history(app_id,title,pass,searched_at) VALUES(?,?,'cutoff',?)", app, title, utcTimestamp(time.Now().Add(-ago)))
	}
	add(id, "Yesterday", 24*time.Hour)
	add(id, "Too old", 31*24*time.Hour)
	add(other, "Another app", time.Hour)
	if got := titlesOf(arrAppList(t, a, token, id, "/keep-searching/history")); fmt.Sprint(got) != "[Yesterday]" {
		t.Fatal(got)
	}
	saveSearch(t, a, token, id, nil)
	runNow(t, a, token, id)
	got := arrAppList(t, a, token, id, "/keep-searching/history")
	if titles := titlesOf(got); len(titles) != 2 || titles[1] != "Yesterday" || got["items"].([]any)[0].(map[string]any)["pass"] != "missing" {
		t.Fatal(got)
	}
	if n := countRows(t, s, "SELECT count(*) FROM keep_searching_history"); n != 3 {
		t.Fatal("the run clears what is older than 30 days", n)
	}
	runs := arrAppList(t, a, token, id, "/keep-searching/runs")["runs"].([]any)
	if len(runs) == 0 || len(runs[0].(map[string]any)["titles"].([]any)) != 1 {
		t.Fatal(runs)
	}
	if library := overviewAppView(t, overview(t, a, token), id)["library"].(map[string]any); library["tracked"] != float64(1) || library["missing_cooldown"] != float64(1) {
		t.Fatal(library)
	}
}

func TestStuckRemovalsAreListedForThirtyDays(t *testing.T) {
	a, s, token, f, id := stuckSetup(t)
	f.set(download(1, "AAA", map[string]any{"status": "stalled"}))
	saveStuck(t, a, token, id, stuckBody(0, map[string]any{"dry_run": true}))
	for i, ago := range []time.Duration{40 * 24 * time.Hour, 48 * time.Hour, time.Hour} {
		activityExec(t, s, "INSERT INTO stuck_downloads_removals(app_id,download_key,title,reason,outcome,strikes,occurred_at,media_name) VALUES(?,?,?,'stalled','removed',3,?,'Known')", id, fmt.Sprint("k", i), fmt.Sprint("R", i), utcTimestamp(time.Now().Add(-ago)))
	}
	v := arrAppList(t, a, token, id, "/stuck-downloads/removals?page_size=1")
	if fmt.Sprint(titlesOf(v)) != "[R2]" || v["pagination"].(map[string]any)["total_items"] != float64(2) {
		t.Fatal(v)
	}
	runStuck(t, a, token, id)
	runs := arrAppList(t, a, token, id, "/stuck-downloads/runs")["runs"].([]any)
	if len(runs) == 0 || runs[0].(map[string]any)["checked"] != float64(1) {
		t.Fatal(runs)
	}
}

func TestArrAppListsNeedAnAdministratorAndAnApp(t *testing.T) {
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
	member := responseData(t, apiRequest(a, "POST", "/api/auth/login", "", map[string]any{"username": "viewer", "password": "a-strong-member-password"}, nil))["access_token"].(string)
	id := addKeepSearchingApp(t, a, token, newWantedFixture(t, "Radarr"), "radarr")
	for _, path := range []string{"/keep-searching/cooldowns", "/keep-searching/history", "/keep-searching/runs", "/stuck-downloads/removals", "/stuck-downloads/runs"} {
		for _, tc := range []struct {
			app   int64
			token string
			code  int
		}{{id, token, 200}, {id, member, 403}, {id + 50, token, 404}} {
			if w := apiRequest(a, "GET", "/api/arr-apps/"+itoa(tc.app)+path, tc.token, nil, nil); w.Code != tc.code {
				t.Error(path, tc.app, w.Code, "want", tc.code)
			}
		}
	}
}
