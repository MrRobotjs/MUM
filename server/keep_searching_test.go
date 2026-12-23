package main

import (
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// wantedFixture is a fake Arr app with Wanted lists and a queue. It
// records every search command it receives and answers title lookups.
type wantedFixture struct {
	*httptest.Server
	mu       sync.Mutex
	app      string
	missing  []map[string]any
	cutoff   []map[string]any
	queue    int
	commands []map[string]any
	failPost bool
	lookup   []map[string]any
	terms    []string
	// queued downloads; failQueue makes the queue unreadable
	queued    []map[string]any
	failQueue bool
	// failCutoff makes the cutoff list unreadable; slow holds up the library
	failCutoff bool
	slow       time.Duration
	// the library (movies or albums) for the upgrade pass, and the episodes of each series
	library  []map[string]any
	series   []map[string]any
	episodes map[int64][]map[string]any
	// the query of every wanted page and episode list read
	reads []string
}

func newWantedFixture(t *testing.T, app string) *wantedFixture {
	t.Helper()
	f := &wantedFixture{app: app}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != arrFixtureKey {
			w.WriteHeader(401)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		page := func(records []map[string]any) {
			number, size := 1, 50
			if n, err := strconv.Atoi(r.URL.Query().Get("pageSize")); err == nil && n > 0 {
				size = n
			}
			if n, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && n > 0 {
				number = n
			}
			start := min((number-1)*size, len(records))
			json.NewEncoder(w).Encode(map[string]any{"page": number, "pageSize": size, "totalRecords": len(records), "records": records[start:min(start+size, len(records))]})
		}
		path, ok := strings.CutPrefix(r.URL.Path, arrDefinition(strings.ToLower(f.app)).APIPath)
		if !ok {
			w.WriteHeader(404)
			return
		}
		switch {
		case path == "/system/status":
			version := "5.14.0"
			if f.app == "Sonarr" {
				version = "4.0.10"
			}
			if f.app == "Lidarr" {
				version = "3.1.6"
			}
			w.Write([]byte(`{"appName":"` + f.app + `","version":"` + version + `"}`))
		case path == "/qualityprofile":
			w.Write([]byte(`[{"id":4,"name":"HD"}]`))
		case path == "/metadataprofile":
			w.Write([]byte(`[{"id":5,"name":"Standard"}]`))
		case path == "/rootfolder":
			w.Write([]byte(`[{"path":"/media","accessible":true,"freeSpace":1}]`))
		case path == "/tag":
			w.Write([]byte(`[{"id":2,"label":"mum"},{"id":9,"label":"no-search"}]`))
		case path == "/wanted/missing":
			f.reads = append(f.reads, "missing?"+r.URL.RawQuery)
			page(f.missing)
		case path == "/wanted/cutoff":
			f.reads = append(f.reads, "cutoff?"+r.URL.RawQuery)
			if f.failCutoff {
				w.WriteHeader(500)
				return
			}
			page(f.cutoff)
		case path == "/movie" || path == "/album":
			time.Sleep(f.slow)
			json.NewEncoder(w).Encode(append([]map[string]any{}, f.library...))
		case path == "/series":
			json.NewEncoder(w).Encode(append([]map[string]any{}, f.series...))
		case path == "/episode":
			f.reads = append(f.reads, "episode?"+r.URL.RawQuery)
			series, _ := strconv.ParseInt(r.URL.Query().Get("seriesId"), 10, 64)
			json.NewEncoder(w).Encode(append([]map[string]any{}, f.episodes[series]...))
		case path == "/movie/lookup" || path == "/series/lookup":
			f.terms = append(f.terms, r.URL.Query().Get("term"))
			json.NewEncoder(w).Encode(append([]map[string]any{}, f.lookup...))
		case path == "/queue":
			if f.failQueue {
				w.WriteHeader(500)
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"totalRecords": max(f.queue, len(f.queued)), "records": append([]map[string]any{}, f.queued...)})
		case path == "/command" && r.Method == "POST":
			if f.failPost {
				w.WriteHeader(500)
				return
			}
			body, _ := io.ReadAll(r.Body)
			var command map[string]any
			json.Unmarshal(body, &command)
			f.commands = append(f.commands, command)
			w.WriteHeader(201)
			w.Write([]byte(`{"id":1}`))
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *wantedFixture) sent() []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]map[string]any{}, f.commands...)
}

func movie(id int64, title string, extra map[string]any) map[string]any {
	m := map[string]any{"id": id, "title": title, "monitored": true, "tags": []int64{}, "isAvailable": true, "digitalRelease": "2020-01-01T00:00:00Z"}
	maps.Copy(m, extra)
	return m
}

func episode(id, series int64, season, number int, extra map[string]any) map[string]any {
	e := map[string]any{"id": id, "seriesId": series, "seasonNumber": season, "episodeNumber": number, "title": "Episode", "monitored": true, "airDateUtc": "2020-01-01T00:00:00Z",
		"series": map[string]any{"id": series, "title": "Show " + itoa(series), "monitored": true, "tags": []int64{}}}
	maps.Copy(e, extra)
	return e
}

func searchSettings(revision int64, extra map[string]any) map[string]any {
	s := map[string]any{"revision": revision, "enabled": true, "missing_enabled": true, "batch_size": 1, "sleep_interval_mins": 15, "hourly_cap": 20,
		"cooldown_days": 3, "post_release_grace_hrs": 0, "missing_hot_retry_window_hrs": 0, "missing_hot_retry_interval_hrs": 2, "queue_limit": 0,
		"allowed_time_window": "", "search_order": "random", "tag_filter_include": []int64{}, "tag_filter_exclude": []int64{9}, "tag_filter_missing_exclude": []int64{},
		"sonarr_search_mode": "season_context", "cutoff_enabled": false, "cutoff_batch_size": 1, "cutoff_cooldown_days": 21, "cutoff_hourly_cap": 20, "tag_filter_cutoff_exclude": []int64{},
		"upgrade_enabled": false, "upgrade_batch_size": 1, "upgrade_cooldown_days": 90, "upgrade_hourly_cap": 1, "tag_filter_upgrade_exclude": []int64{},
		"upgrade_sonarr_search_mode": "episode", "upgrade_series_window_size": 5, "lidarr_search_mode": "album", "upgrade_lidarr_search_mode": "album"}
	maps.Copy(s, extra)
	return s
}

// keepSearchingServer adds a server of the fixture's kind and returns its id.
func addKeepSearchingApp(t *testing.T, a *App, token string, f *wantedFixture, kind string) int64 {
	t.Helper()
	body := radarrBody("Main", f.URL, arrFixtureKey, 0, true)
	if kind == "lidarr" {
		body = lidarrBody("Main", f.URL, arrFixtureKey, 0)
	} else {
		body["root_folder"] = "/media"
	}
	body["kind"], body["tags"] = kind, []int64{}
	if kind == "sonarr" {
		body["minimum_availability"], body["series_type"], body["season_folders"] = nil, "standard", true
	}
	w := apiRequest(a, "POST", "/api/arr-apps", token, body, nil)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	return int64(responseData(t, w)["app"].(map[string]any)["id"].(float64))
}

func fetchKeepSearchingView(t *testing.T, a *App, token string, id int64) map[string]any {
	t.Helper()
	for _, item := range responseData(t, apiRequest(a, "GET", "/api/arr-apps/keep-searching", token, nil, nil))["apps"].([]any) {
		if v := item.(map[string]any); int64(v["app_id"].(float64)) == id {
			return v
		}
	}
	t.Fatal("server missing from keep searching", id)
	return nil
}

func runNow(t *testing.T, a *App, token string, id int64) {
	t.Helper()
	if w := apiRequest(a, "POST", "/api/arr-apps/"+itoa(id)+"/keep-searching/run", token, map[string]any{}, nil); w.Code != 200 {
		t.Fatal("run now", w.Code, w.Body.String())
	}
	ran, err := a.runDueKeepSearching(t.Context())
	if err != nil || !ran {
		t.Fatal("no run", ran, err)
	}
}

func TestKeepSearchingSearchesSmallBatchesAndRemembers(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	radarr := newWantedFixture(t, "Radarr")
	future := time.Now().Add(30 * 24 * time.Hour).UTC().Format(time.RFC3339)
	radarr.missing = []map[string]any{
		movie(1, "Unmonitored", map[string]any{"monitored": false}),
		movie(2, "Not out yet", map[string]any{"isAvailable": false, "digitalRelease": future}),
		movie(3, "Skipped by tag", map[string]any{"tags": []int64{9}}),
		movie(4, "No release date", map[string]any{"digitalRelease": nil}),
		movie(5, "Wanted A", nil),
		movie(6, "Wanted B", nil),
	}
	radarr.cutoff = []map[string]any{movie(7, "Upgrade me", nil)}
	id := addKeepSearchingApp(t, a, token, radarr, "radarr")

	view := fetchKeepSearchingView(t, a, token, id)
	if view["enabled"] != false || view["revision"] != float64(0) || view["state"] != "off" || view["batch_size"] != float64(2) {
		t.Fatal("defaults", view)
	}
	if ran, err := a.runDueKeepSearching(t.Context()); ran || err != nil {
		t.Fatal("ran while off", ran, err)
	}
	if w := apiRequest(a, "PUT", "/api/arr-apps/"+itoa(id)+"/keep-searching", token, searchSettings(0, map[string]any{"cutoff_enabled": true}), nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	// Turning it on runs straight away.
	if ran, err := a.runDueKeepSearching(t.Context()); !ran || err != nil {
		t.Fatal("first run", ran, err)
	}
	first := radarr.sent()
	if len(first) != 2 || first[0]["name"] != "MoviesSearch" || first[1]["name"] != "MoviesSearch" {
		t.Fatal(first)
	}
	searched := map[float64]bool{}
	for _, c := range first {
		searched[c["movieIds"].([]any)[0].(float64)] = true
	}
	if !searched[7] || !(searched[5] || searched[6]) {
		t.Fatal("expected one wanted movie and the cutoff one", first)
	}
	// The next run takes the other wanted movie, then nothing is left.
	runNow(t, a, token, id)
	runNow(t, a, token, id)
	all := radarr.sent()
	ids := map[float64]int{}
	for _, c := range all {
		ids[c["movieIds"].([]any)[0].(float64)]++
	}
	if len(all) != 3 || ids[5] != 1 || ids[6] != 1 || ids[7] != 1 {
		t.Fatal("each title searched once within the cooldown", all)
	}
	view = fetchKeepSearchingView(t, a, token, id)
	runs := view["runs"].([]any)
	if len(runs) != 3 || runs[0].(map[string]any)["code"] != "nothing_to_search" || runs[2].(map[string]any)["code"] != "searched" || view["searches_24h"] != float64(3) || view["state"] != "scheduled" || view["next_run_at"] == nil {
		t.Fatal(view)
	}
	if titles := runs[2].(map[string]any)["titles"].([]any); len(titles) != 2 || !strings.Contains(strings.Join([]string{titles[0].(string), titles[1].(string)}, ","), "Upgrade me (cutoff)") {
		t.Fatal(titles)
	}

	// Saving while a run is in progress is not a conflict, and the run finishes.
	revision := int64(view["revision"].(float64))
	activityExec(t, s, "UPDATE keep_searching_settings SET run_state='running',runner_id=? WHERE app_id=?", a.scheduler.runner, id)
	if w := apiRequest(a, "PUT", "/api/arr-apps/"+itoa(id)+"/keep-searching", token, searchSettings(revision, map[string]any{"enabled": false}), nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	activityExec(t, s, "UPDATE keep_searching_settings SET run_state='idle',runner_id=NULL WHERE app_id=?", id)
	if v := fetchKeepSearchingView(t, a, token, id); v["state"] != "off" || v["next_run_at"] != nil {
		t.Fatal("turned off", v)
	}
	if w := apiRequest(a, "POST", "/api/arr-apps/"+itoa(id)+"/keep-searching/run", token, map[string]any{}, nil); w.Code != 409 {
		t.Fatal("run now while off", w.Code)
	}
	if w := apiRequest(a, "PUT", "/api/arr-apps/"+itoa(id)+"/keep-searching", token, searchSettings(revision, nil), nil); w.Code != 409 {
		t.Fatal("stale revision", w.Code)
	}
}

func TestKeepSearchingRespectsCapQueueAndFailures(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	radarr := newWantedFixture(t, "Radarr")
	for i := range int64(10) {
		radarr.missing = append(radarr.missing, movie(i+1, "Movie "+itoa(i+1), nil))
	}
	id := addKeepSearchingApp(t, a, token, radarr, "radarr")
	if w := apiRequest(a, "PUT", "/api/arr-apps/"+itoa(id)+"/keep-searching", token, searchSettings(0, map[string]any{"batch_size": 5, "hourly_cap": 3}), nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	a.runDueKeepSearching(t.Context())
	if n := len(radarr.sent()); n != 3 {
		t.Fatal("hourly cap", n)
	}
	runNow(t, a, token, id)
	if n := len(radarr.sent()); n != 3 || fetchKeepSearchingView(t, a, token, id)["runs"].([]any)[0].(map[string]any)["code"] != "cap_reached" {
		t.Fatal("cap not held", n)
	}

	// A full download queue pauses searching.
	activityExec(t, s, "DELETE FROM keep_searching_sends")
	view := fetchKeepSearchingView(t, a, token, id)
	radarr.queue = 8
	if w := apiRequest(a, "PUT", "/api/arr-apps/"+itoa(id)+"/keep-searching", token, searchSettings(int64(view["revision"].(float64)), map[string]any{"queue_limit": 5}), nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	runNow(t, a, token, id)
	run := fetchKeepSearchingView(t, a, token, id)["runs"].([]any)[0].(map[string]any)
	if len(radarr.sent()) != 3 || run["code"] != "queue_full" {
		t.Fatal("queue limit", run)
	}

	// A failed command is recorded with fixed text and the schedule continues.
	radarr.queue = 0
	radarr.failPost = true
	runNow(t, a, token, id)
	view = fetchKeepSearchingView(t, a, token, id)
	run = view["runs"].([]any)[0].(map[string]any)
	if run["code"] != "failed" || run["message"] != "Radarr returned HTTP 500" || view["state"] != "scheduled" {
		t.Fatal("failure", view)
	}

	// Runs left running by an earlier process are reset.
	activityExec(t, s, "UPDATE keep_searching_settings SET run_state='running',runner_id='earlier-process',next_run_at=NULL WHERE app_id=?", id)
	if err := a.recoverKeepSearching(t.Context()); err != nil {
		t.Fatal(err)
	}
	if v := fetchKeepSearchingView(t, a, token, id); v["state"] != "scheduled" || v["next_run_at"] == nil {
		t.Fatal("not recovered", v)
	}
}

func TestKeepSearchingSonarrSearchesBySeasonOrEpisode(t *testing.T) {
	a, _ := testApp(t)
	token, _ := bootstrapOwner(t, a)
	sonarr := newWantedFixture(t, "Sonarr")
	sonarr.missing = []map[string]any{
		episode(11, 1, 1, 1, nil),
		episode(12, 1, 1, 2, nil),
		episode(13, 2, 3, 1, map[string]any{"series": map[string]any{"id": 2, "title": "Unmonitored show", "monitored": false, "tags": []int64{}}}),
	}
	id := addKeepSearchingApp(t, a, token, sonarr, "sonarr")
	if w := apiRequest(a, "PUT", "/api/arr-apps/"+itoa(id)+"/keep-searching", token, searchSettings(0, map[string]any{"batch_size": 5}), nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	a.runDueKeepSearching(t.Context())
	sent := sonarr.sent()
	if len(sent) != 1 || sent[0]["name"] != "SeasonSearch" || sent[0]["seriesId"] != float64(1) || sent[0]["seasonNumber"] != float64(1) {
		t.Fatal("two episodes of one season are one season search", sent)
	}
	view := fetchKeepSearchingView(t, a, token, id)
	if titles := view["runs"].([]any)[0].(map[string]any)["titles"].([]any); len(titles) != 1 || titles[0] != "Show 1 S01" {
		t.Fatal(titles)
	}
	revision := int64(view["revision"].(float64))
	if w := apiRequest(a, "PUT", "/api/arr-apps/"+itoa(id)+"/keep-searching", token, searchSettings(revision, map[string]any{"batch_size": 5, "sonarr_search_mode": "episode", "cooldown_days": 0}), nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	runNow(t, a, token, id)
	sent = sonarr.sent()[1:]
	if len(sent) != 2 || sent[0]["name"] != "EpisodeSearch" || sent[1]["name"] != "EpisodeSearch" {
		t.Fatal("episode searches", sent)
	}
}

func TestKeepSearchingSettingsAreValidatedAndAdminOnly(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	owner, _ := s.Authenticate(t.Context(), token)
	radarr := newWantedFixture(t, "Radarr")
	id := addKeepSearchingApp(t, a, token, radarr, "radarr")
	for name, extra := range map[string]map[string]any{
		"show search":  {"sonarr_search_mode": "show"},
		"negative cap": {"hourly_cap": -1},
		"too often":    {"sleep_interval_mins": 0},
		"too many":     {"batch_size": 251},
		"repeated tag": {"tag_filter_exclude": []int64{9, 9}},
		"too many tags": {"tag_filter_include": func() []int64 {
			tags := []int64{}
			for i := range int64(33) {
				tags = append(tags, i+1)
			}
			return tags
		}()},
		"negative queue":  {"queue_limit": -1},
		"unknown order":   {"search_order": "newest"},
		"old field":       {"missing_per_run": 1},
		"window too long": {"allowed_time_window": strings.Repeat("1", 201)},
	} {
		if w := apiRequest(a, "PUT", "/api/arr-apps/"+itoa(id)+"/keep-searching", token, searchSettings(0, extra), nil); w.Code != 400 {
			t.Fatal(name, w.Code, w.Body.String())
		}
	}
	if w := apiRequest(a, "PUT", "/api/arr-apps/999/keep-searching", token, searchSettings(0, nil), nil); w.Code != 404 {
		t.Fatal("unknown server", w.Code)
	}
	member, _ := s.CreateAccount(t.Context(), owner.UUID, "member", "fixture-hash", false)
	session, _ := s.issueSession(t.Context(), member, false)
	for _, c := range []struct{ method, path string }{{"GET", "/api/arr-apps/keep-searching"}, {"PUT", "/api/arr-apps/" + itoa(id) + "/keep-searching"}, {"POST", "/api/arr-apps/" + itoa(id) + "/keep-searching/run"}} {
		var body any = map[string]any{}
		if c.method == "PUT" {
			body = searchSettings(0, nil)
		}
		if w := apiRequest(a, c.method, c.path, session.Access, body, nil); w.Code != 403 {
			t.Fatal(c.path, w.Code)
		}
	}
	if countRows(t, s, "SELECT count(*) FROM keep_searching_settings") != 0 {
		t.Fatal("member changed settings")
	}
	// Removing the server removes its settings, memory and runs.
	if w := apiRequest(a, "PUT", "/api/arr-apps/"+itoa(id)+"/keep-searching", token, searchSettings(0, nil), nil); w.Code != 200 {
		t.Fatal(w.Code)
	}
	a.runDueKeepSearching(t.Context())
	var revision int64
	s.reader.QueryRow("SELECT revision FROM arr_apps WHERE id=?", id).Scan(&revision)
	if w := apiRequest(a, "DELETE", "/api/arr-apps/"+itoa(id), token, map[string]any{"revision": revision}, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT (SELECT count(*) FROM keep_searching_settings)+(SELECT count(*) FROM keep_searching_runs)+(SELECT count(*) FROM keep_searching_state)") != 0 {
		t.Fatal("keep searching data left behind")
	}
}

func TestKeepSearchingDefaultsMatchTheSettingsTable(t *testing.T) {
	a, _ := testApp(t)
	token, _ := bootstrapOwner(t, a)
	id := addKeepSearchingApp(t, a, token, newWantedFixture(t, "Sonarr"), "sonarr")
	view := fetchKeepSearchingView(t, a, token, id)
	want := map[string]any{"enabled": false, "missing_enabled": true, "batch_size": 2.0, "sleep_interval_mins": 30.0, "hourly_cap": 4.0, "cooldown_days": 14.0,
		"post_release_grace_hrs": 6.0, "missing_hot_retry_window_hrs": 0.0, "missing_hot_retry_interval_hrs": 2.0, "queue_limit": 0.0, "allowed_time_window": "",
		"search_order": "random", "sonarr_search_mode": "episode", "cutoff_enabled": false, "cutoff_batch_size": 1.0, "cutoff_cooldown_days": 21.0, "cutoff_hourly_cap": 1.0,
		"upgrade_enabled": false, "upgrade_batch_size": 1.0, "upgrade_cooldown_days": 90.0, "upgrade_hourly_cap": 1.0, "upgrade_sonarr_search_mode": "episode", "upgrade_series_window_size": 5.0,
		"lidarr_search_mode": "album", "upgrade_lidarr_search_mode": "album"}
	for key, value := range want {
		if view[key] != value {
			t.Errorf("%s: got %v, want %v", key, view[key], value)
		}
	}
	for _, key := range []string{"tag_filter_include", "tag_filter_exclude", "tag_filter_missing_exclude", "tag_filter_cutoff_exclude", "tag_filter_upgrade_exclude"} {
		if tags, ok := view[key].([]any); !ok || len(tags) != 0 {
			t.Errorf("%s: %v", key, view[key])
		}
	}
}

func TestKeepSearchingRangeEdges(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	id := addKeepSearchingApp(t, a, token, newWantedFixture(t, "Sonarr"), "sonarr")
	path := "/api/arr-apps/" + itoa(id) + "/keep-searching"
	revision := func() int64 {
		var r int64
		s.reader.QueryRow("SELECT coalesce((SELECT revision FROM keep_searching_settings WHERE app_id=?),0)", id).Scan(&r)
		return r
	}
	for field, limits := range map[string][2]int{
		"batch_size": {1, 250}, "sleep_interval_mins": {1, 525600}, "hourly_cap": {0, 10000}, "cooldown_days": {0, 3650}, "post_release_grace_hrs": {0, 8760},
		"missing_hot_retry_window_hrs": {0, 8760}, "missing_hot_retry_interval_hrs": {0, 8760}, "queue_limit": {0, 10000},
		"cutoff_batch_size": {1, 250}, "cutoff_cooldown_days": {0, 3650}, "cutoff_hourly_cap": {0, 10000},
		"upgrade_batch_size": {1, 250}, "upgrade_cooldown_days": {0, 3650}, "upgrade_hourly_cap": {0, 10000}, "upgrade_series_window_size": {1, 100},
	} {
		for _, value := range limits {
			if w := apiRequest(a, "PUT", path, token, searchSettings(revision(), map[string]any{field: value}), nil); w.Code != 200 {
				t.Errorf("%s=%d refused: %d %s", field, value, w.Code, w.Body.String())
			}
		}
		for _, value := range []int{limits[0] - 1, limits[1] + 1} {
			if w := apiRequest(a, "PUT", path, token, searchSettings(revision(), map[string]any{field: value}), nil); w.Code != 400 {
				t.Errorf("%s=%d accepted: %d", field, value, w.Code)
			}
		}
	}
}

func TestKeepSearchingClampsUpgradeLimits(t *testing.T) {
	a, _ := testApp(t)
	token, _ := bootstrapOwner(t, a)
	id := addKeepSearchingApp(t, a, token, newWantedFixture(t, "Radarr"), "radarr")
	body := searchSettings(0, map[string]any{"upgrade_enabled": true, "upgrade_batch_size": 200, "upgrade_hourly_cap": 50, "upgrade_cooldown_days": 2})
	if w := apiRequest(a, "PUT", "/api/arr-apps/"+itoa(id)+"/keep-searching", token, body, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	view := fetchKeepSearchingView(t, a, token, id)
	if view["upgrade_batch_size"] != 5.0 || view["upgrade_hourly_cap"] != 5.0 || view["upgrade_cooldown_days"] != 7.0 {
		t.Fatal("upgrade limits not clamped", view["upgrade_batch_size"], view["upgrade_hourly_cap"], view["upgrade_cooldown_days"])
	}
	// No hourly cap stays no cap.
	body = searchSettings(int64(view["revision"].(float64)), map[string]any{"upgrade_hourly_cap": 0})
	if w := apiRequest(a, "PUT", "/api/arr-apps/"+itoa(id)+"/keep-searching", token, body, nil); w.Code != 200 || fetchKeepSearchingView(t, a, token, id)["upgrade_hourly_cap"] != 0.0 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestKeepSearchingMigrationCarriesSettingsOver(t *testing.T) {
	s := storeBefore(t, "088", `INSERT INTO arr_apps(id,kind,name,url,api_key,is_default,enabled,quality_profile_id,root_folder,tags,minimum_availability,version,created_at,updated_at)
	 VALUES(21,'radarr','Movies','http://radarr','key',1,1,4,'/movies','[]','released','5.14','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z');
	 INSERT INTO arr_apps(id,kind,name,url,api_key,is_default,enabled,quality_profile_id,root_folder,tags,series_type,season_folders,version,created_at,updated_at)
	 VALUES(22,'sonarr','Shows','http://sonarr','key',1,1,4,'/tv','[]','standard',1,'4.0','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z');
	 INSERT INTO keep_searching_settings(app_id,enabled,missing_per_run,upgrades_per_run,interval_minutes,hourly_cap,skip_unreleased,release_delay_days,forget_hours,queue_limit,skip_tags,search_by,schedule,revision,updated_at)
	 VALUES(21,1,0,3,45,12,1,2,36,NULL,'[4]','season','[{"minute":60,"action":"disable","limit":0}]',5,'2026-01-01T00:00:00Z');
	 INSERT INTO keep_searching_settings(app_id,enabled,missing_per_run,upgrades_per_run,interval_minutes,hourly_cap,skip_unreleased,release_delay_days,forget_hours,queue_limit,skip_tags,search_by,revision,updated_at)
	 VALUES(22,0,5,0,15,20,0,0,72,7,'[]','show',2,'2026-01-01T00:00:00Z');
	 INSERT INTO keep_searching_state(app_id,list,remote_key,searched_at) VALUES(21,'upgrade','m7','2026-01-01T00:00:00Z'),(21,'missing','m5','2026-01-01T00:00:00Z');
	 INSERT INTO keep_searching_counts(app_id,hour,searches) VALUES(21,'2026-01-01T00',3);`)
	type row struct {
		enabled, missingEnabled, batch, sleep, cap, cooldown, grace, queue, cutoffEnabled, cutoffBatch, cutoffCooldown, cutoffCap, upgradeCooldown, revision int
		exclude, mode, window, order                                                                                                                         string
	}
	read := func(id int) row {
		var r row
		if err := s.reader.QueryRow(`SELECT enabled,missing_enabled,batch_size,sleep_interval_mins,hourly_cap,cooldown_days,post_release_grace_hrs,queue_limit,cutoff_enabled,cutoff_batch_size,cutoff_cooldown_days,cutoff_hourly_cap,upgrade_cooldown_days,revision,tag_filter_exclude,sonarr_search_mode,allowed_time_window,search_order
		 FROM keep_searching_settings WHERE app_id=?`, id).Scan(&r.enabled, &r.missingEnabled, &r.batch, &r.sleep, &r.cap, &r.cooldown, &r.grace, &r.queue, &r.cutoffEnabled, &r.cutoffBatch, &r.cutoffCooldown, &r.cutoffCap, &r.upgradeCooldown, &r.revision, &r.exclude, &r.mode, &r.window, &r.order); err != nil {
			t.Fatal(id, err)
		}
		return r
	}
	if got, want := read(21), (row{1, 0, 2, 45, 12, 2, 48, 0, 1, 3, 21, 1, 90, 5, "[4]", "season_context", "", "random"}); got != want {
		t.Errorf("movies: got %+v, want %+v", got, want)
	}
	if got, want := read(22), (row{0, 1, 5, 15, 20, 3, 6, 7, 0, 1, 21, 1, 90, 2, "[]", "season_context", "", "random"}); got != want {
		t.Errorf("shows: got %+v, want %+v", got, want)
	}
	if countRows(t, s, "SELECT count(*) FROM keep_searching_state WHERE app_id=21 AND list='cutoff' AND remote_key='m7'") != 1 || countRows(t, s, "SELECT count(*) FROM keep_searching_state WHERE list='upgrade'") != 0 {
		t.Error("cutoff memory not carried over")
	}
	if countRows(t, s, "SELECT count(*) FROM sqlite_master WHERE name IN ('keep_searching_counts')") != 0 || countRows(t, s, "SELECT count(*) FROM pragma_table_info('keep_searching_settings') WHERE name IN ('missing_per_run','schedule','forget_hours','search_by')") != 0 {
		t.Error("old storage left behind")
	}
	activityExec(t, s, "INSERT INTO keep_searching_sends(app_id,pass,sent_at) VALUES(21,'upgrade','2026-01-01T00:00:00Z')")
	activityExec(t, s, "DELETE FROM arr_apps WHERE id=21")
	if countRows(t, s, "SELECT (SELECT count(*) FROM keep_searching_sends)+(SELECT count(*) FROM keep_searching_settings WHERE app_id=21)+(SELECT count(*) FROM keep_searching_state)") != 0 {
		t.Error("removing the app left Keep searching data")
	}
}

func TestKeepSearchingLargeBatchKeepsTheRunLogShort(t *testing.T) {
	a, _ := testApp(t)
	token, _ := bootstrapOwner(t, a)
	radarr := newWantedFixture(t, "Radarr")
	for i := range int64(150) {
		radarr.missing = append(radarr.missing, movie(i+1, "Movie "+itoa(i+1), nil))
	}
	id := addKeepSearchingApp(t, a, token, radarr, "radarr")
	if w := apiRequest(a, "PUT", "/api/arr-apps/"+itoa(id)+"/keep-searching", token, searchSettings(0, map[string]any{"batch_size": 150, "hourly_cap": 0}), nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if ran, err := a.runDueKeepSearching(t.Context()); !ran || err != nil {
		t.Fatal(ran, err)
	}
	run := fetchKeepSearchingView(t, a, token, id)["runs"].([]any)[0].(map[string]any)
	if len(radarr.sent()) != 150 || run["missing_searched"] != 150.0 || len(run["titles"].([]any)) != 100 {
		t.Fatal("a large batch", len(radarr.sent()), run["missing_searched"], len(run["titles"].([]any)))
	}
}
