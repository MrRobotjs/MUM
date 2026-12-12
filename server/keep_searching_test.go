package main

import (
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// wantedFixture is a fake Radarr/Sonarr with Wanted lists and a queue. It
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
			json.NewEncoder(w).Encode(map[string]any{"page": 1, "pageSize": 50, "totalRecords": len(records), "records": records})
		}
		switch {
		case r.URL.Path == "/api/v3/system/status":
			version := "5.14.0"
			if f.app == "Sonarr" {
				version = "4.0.10"
			}
			w.Write([]byte(`{"appName":"` + f.app + `","version":"` + version + `"}`))
		case r.URL.Path == "/api/v3/qualityprofile":
			w.Write([]byte(`[{"id":4,"name":"HD"}]`))
		case r.URL.Path == "/api/v3/rootfolder":
			w.Write([]byte(`[{"path":"/media","accessible":true,"freeSpace":1}]`))
		case r.URL.Path == "/api/v3/tag":
			w.Write([]byte(`[{"id":2,"label":"mum"},{"id":9,"label":"no-search"}]`))
		case r.URL.Path == "/api/v3/wanted/missing":
			page(f.missing)
		case r.URL.Path == "/api/v3/wanted/cutoff":
			page(f.cutoff)
		case r.URL.Path == "/api/v3/movie/lookup" || r.URL.Path == "/api/v3/series/lookup":
			f.terms = append(f.terms, r.URL.Query().Get("term"))
			json.NewEncoder(w).Encode(append([]map[string]any{}, f.lookup...))
		case r.URL.Path == "/api/v3/queue":
			w.Write([]byte(`{"totalRecords":` + itoa(int64(f.queue)) + `}`))
		case r.URL.Path == "/api/v3/command" && r.Method == "POST":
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
	s := map[string]any{"revision": revision, "enabled": true, "missing_per_run": 1, "upgrades_per_run": 0, "interval_minutes": 15, "hourly_cap": 20,
		"monitored_only": true, "skip_unreleased": true, "release_delay_days": 0, "forget_hours": 72, "queue_limit": nil, "skip_tags": []int64{9}, "search_by": "season"}
	maps.Copy(s, extra)
	return s
}

// keepSearchingServer adds a server of the fixture's kind and returns its id.
func keepSearchingServer(t *testing.T, a *App, token string, f *wantedFixture, kind string) int64 {
	t.Helper()
	body := radarrBody("Main", f.URL, arrFixtureKey, 0, true)
	body["kind"], body["root_folder"], body["tags"] = kind, "/media", []int64{}
	if kind == "sonarr" {
		body["minimum_availability"], body["series_type"], body["season_folders"] = nil, "standard", true
	}
	w := apiRequest(a, "POST", "/api/arr-servers", token, body, nil)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	return int64(responseData(t, w)["server"].(map[string]any)["id"].(float64))
}

func keepSearchingView(t *testing.T, a *App, token string, id int64) map[string]any {
	t.Helper()
	for _, item := range responseData(t, apiRequest(a, "GET", "/api/arr-servers/keep-searching", token, nil, nil))["servers"].([]any) {
		if v := item.(map[string]any); int64(v["server_id"].(float64)) == id {
			return v
		}
	}
	t.Fatal("server missing from keep searching", id)
	return nil
}

func runNow(t *testing.T, a *App, token string, id int64) {
	t.Helper()
	if w := apiRequest(a, "POST", "/api/arr-servers/"+itoa(id)+"/keep-searching/run", token, map[string]any{}, nil); w.Code != 200 {
		t.Fatal("run now", w.Code, w.Body.String())
	}
	ran, err := a.runDueArrSearch(t.Context())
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
	id := keepSearchingServer(t, a, token, radarr, "radarr")

	view := keepSearchingView(t, a, token, id)
	if view["enabled"] != false || view["revision"] != float64(0) || view["state"] != "off" || view["missing_per_run"] != float64(1) {
		t.Fatal("defaults", view)
	}
	if ran, err := a.runDueArrSearch(t.Context()); ran || err != nil {
		t.Fatal("ran while off", ran, err)
	}
	if w := apiRequest(a, "PUT", "/api/arr-servers/"+itoa(id)+"/keep-searching", token, searchSettings(0, map[string]any{"upgrades_per_run": 1}), nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	// Turning it on runs straight away.
	if ran, err := a.runDueArrSearch(t.Context()); !ran || err != nil {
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
		t.Fatal("expected one wanted movie and the upgrade", first)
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
		t.Fatal("each title searched once within the forget period", all)
	}
	view = keepSearchingView(t, a, token, id)
	runs := view["runs"].([]any)
	if len(runs) != 3 || runs[0].(map[string]any)["code"] != "nothing_to_search" || runs[2].(map[string]any)["code"] != "searched" || view["searches_24h"] != float64(3) || view["state"] != "scheduled" || view["next_run_at"] == nil {
		t.Fatal(view)
	}
	if titles := runs[2].(map[string]any)["titles"].([]any); len(titles) != 2 || !strings.Contains(strings.Join([]string{titles[0].(string), titles[1].(string)}, ","), "Upgrade me (upgrade)") {
		t.Fatal(titles)
	}

	// Saving while a run is in progress is not a conflict, and the run finishes.
	revision := int64(view["revision"].(float64))
	activityExec(t, s, "UPDATE arr_search_settings SET run_state='running',runner_id=? WHERE server_id=?", a.scheduler.runner, id)
	if w := apiRequest(a, "PUT", "/api/arr-servers/"+itoa(id)+"/keep-searching", token, searchSettings(revision, map[string]any{"enabled": false}), nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	activityExec(t, s, "UPDATE arr_search_settings SET run_state='idle',runner_id=NULL WHERE server_id=?", id)
	if v := keepSearchingView(t, a, token, id); v["state"] != "off" || v["next_run_at"] != nil {
		t.Fatal("turned off", v)
	}
	if w := apiRequest(a, "POST", "/api/arr-servers/"+itoa(id)+"/keep-searching/run", token, map[string]any{}, nil); w.Code != 409 {
		t.Fatal("run now while off", w.Code)
	}
	if w := apiRequest(a, "PUT", "/api/arr-servers/"+itoa(id)+"/keep-searching", token, searchSettings(revision, nil), nil); w.Code != 409 {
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
	id := keepSearchingServer(t, a, token, radarr, "radarr")
	if w := apiRequest(a, "PUT", "/api/arr-servers/"+itoa(id)+"/keep-searching", token, searchSettings(0, map[string]any{"missing_per_run": 5, "hourly_cap": 3}), nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	a.runDueArrSearch(t.Context())
	if n := len(radarr.sent()); n != 3 {
		t.Fatal("hourly cap", n)
	}
	runNow(t, a, token, id)
	if n := len(radarr.sent()); n != 3 || keepSearchingView(t, a, token, id)["runs"].([]any)[0].(map[string]any)["code"] != "cap_reached" {
		t.Fatal("cap not held", n)
	}

	// A full download queue pauses searching.
	activityExec(t, s, "DELETE FROM arr_search_counts")
	view := keepSearchingView(t, a, token, id)
	radarr.queue = 8
	if w := apiRequest(a, "PUT", "/api/arr-servers/"+itoa(id)+"/keep-searching", token, searchSettings(int64(view["revision"].(float64)), map[string]any{"queue_limit": 5}), nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	runNow(t, a, token, id)
	run := keepSearchingView(t, a, token, id)["runs"].([]any)[0].(map[string]any)
	if len(radarr.sent()) != 3 || run["code"] != "queue_full" {
		t.Fatal("queue limit", run)
	}

	// A failed command is recorded with fixed text and the schedule continues.
	radarr.queue = 0
	radarr.failPost = true
	runNow(t, a, token, id)
	view = keepSearchingView(t, a, token, id)
	run = view["runs"].([]any)[0].(map[string]any)
	if run["code"] != "failed" || run["message"] != "Radarr returned HTTP 500" || view["state"] != "scheduled" {
		t.Fatal("failure", view)
	}

	// Runs left running by an earlier process are reset.
	activityExec(t, s, "UPDATE arr_search_settings SET run_state='running',runner_id='earlier-process',next_run_at=NULL WHERE server_id=?", id)
	if err := a.recoverArrSearch(t.Context()); err != nil {
		t.Fatal(err)
	}
	if v := keepSearchingView(t, a, token, id); v["state"] != "scheduled" || v["next_run_at"] == nil {
		t.Fatal("not recovered", v)
	}
}

func TestKeepSearchingSonarrSearchesBySeasonShowOrEpisode(t *testing.T) {
	a, _ := testApp(t)
	token, _ := bootstrapOwner(t, a)
	sonarr := newWantedFixture(t, "Sonarr")
	sonarr.missing = []map[string]any{
		episode(11, 1, 1, 1, nil),
		episode(12, 1, 1, 2, nil),
		episode(13, 2, 3, 1, map[string]any{"series": map[string]any{"id": 2, "title": "Unmonitored show", "monitored": false, "tags": []int64{}}}),
	}
	id := keepSearchingServer(t, a, token, sonarr, "sonarr")
	if w := apiRequest(a, "PUT", "/api/arr-servers/"+itoa(id)+"/keep-searching", token, searchSettings(0, map[string]any{"missing_per_run": 5}), nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	a.runDueArrSearch(t.Context())
	sent := sonarr.sent()
	if len(sent) != 1 || sent[0]["name"] != "SeasonSearch" || sent[0]["seriesId"] != float64(1) || sent[0]["seasonNumber"] != float64(1) {
		t.Fatal("two episodes of one season are one season search", sent)
	}
	view := keepSearchingView(t, a, token, id)
	if titles := view["runs"].([]any)[0].(map[string]any)["titles"].([]any); len(titles) != 1 || titles[0] != "Show 1 S01" {
		t.Fatal(titles)
	}
	revision := int64(view["revision"].(float64))
	if w := apiRequest(a, "PUT", "/api/arr-servers/"+itoa(id)+"/keep-searching", token, searchSettings(revision, map[string]any{"missing_per_run": 5, "search_by": "episode", "forget_hours": 1}), nil); w.Code != 200 {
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
	id := keepSearchingServer(t, a, token, radarr, "radarr")
	for name, extra := range map[string]map[string]any{
		"episode on radarr": {"search_by": "episode"},
		"cap zero":          {"hourly_cap": 0},
		"too often":         {"interval_minutes": 0},
		"too many":          {"missing_per_run": 51},
		"repeated tag":      {"skip_tags": []int64{9, 9}},
		"negative queue":    {"queue_limit": -1},
	} {
		if w := apiRequest(a, "PUT", "/api/arr-servers/"+itoa(id)+"/keep-searching", token, searchSettings(0, extra), nil); w.Code != 400 {
			t.Fatal(name, w.Code, w.Body.String())
		}
	}
	if w := apiRequest(a, "PUT", "/api/arr-servers/999/keep-searching", token, searchSettings(0, nil), nil); w.Code != 404 {
		t.Fatal("unknown server", w.Code)
	}
	member, _ := s.CreateAccount(t.Context(), owner.UUID, "member", "fixture-hash", false)
	session, _ := s.issueSession(t.Context(), member, false)
	for _, c := range []struct{ method, path string }{{"GET", "/api/arr-servers/keep-searching"}, {"PUT", "/api/arr-servers/" + itoa(id) + "/keep-searching"}, {"POST", "/api/arr-servers/" + itoa(id) + "/keep-searching/run"}} {
		var body any = map[string]any{}
		if c.method == "PUT" {
			body = searchSettings(0, nil)
		}
		if w := apiRequest(a, c.method, c.path, session.Access, body, nil); w.Code != 403 {
			t.Fatal(c.path, w.Code)
		}
	}
	if countRows(t, s, "SELECT count(*) FROM arr_search_settings") != 0 {
		t.Fatal("member changed settings")
	}
	// Removing the server removes its settings, memory and runs.
	if w := apiRequest(a, "PUT", "/api/arr-servers/"+itoa(id)+"/keep-searching", token, searchSettings(0, nil), nil); w.Code != 200 {
		t.Fatal(w.Code)
	}
	a.runDueArrSearch(t.Context())
	var revision int64
	s.reader.QueryRow("SELECT revision FROM arr_servers WHERE id=?", id).Scan(&revision)
	if w := apiRequest(a, "DELETE", "/api/arr-servers/"+itoa(id), token, map[string]any{"revision": revision}, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT (SELECT count(*) FROM arr_search_settings)+(SELECT count(*) FROM arr_search_runs)+(SELECT count(*) FROM arr_search_state)") != 0 {
		t.Fatal("keep searching data left behind")
	}
}
