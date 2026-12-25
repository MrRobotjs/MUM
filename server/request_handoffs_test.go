package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// arrLibraryFixture is a fake Radarr or Sonarr holding a library of movies or
// series. It records every write and can lose the reply to an add.
type arrLibraryFixture struct {
	*httptest.Server
	mu       sync.Mutex
	app      string
	titles   map[int64]map[string]any // by remote id
	episodes []map[string]any
	writes   []string // "METHOD path"
	bodies   []map[string]any
	// addReply: "" answers normally; "lost" adds but answers 500; "dropped"
	// answers 500 without adding; "rejected" answers 400.
	removalFails bool
	beforeRead   func()
	addReply     string
	nextID       int64
	tags         []map[string]any
	queue        []map[string]any // the download queue
}

func newArrLibraryFixture(t *testing.T, app string) *arrLibraryFixture {
	t.Helper()
	f := &arrLibraryFixture{app: app, titles: map[int64]map[string]any{}, nextID: 100, tags: []map[string]any{{"id": float64(2), "label": "mum"}}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != arrFixtureKey {
			w.WriteHeader(401)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		var body map[string]any
		if r.Method != "GET" {
			raw, _ := io.ReadAll(r.Body)
			json.Unmarshal(raw, &body)
			f.writes = append(f.writes, r.Method+" "+r.URL.Path)
			f.bodies = append(f.bodies, body)
		}
		kind, idField := "movie", "tmdbId"
		if app == "Sonarr" {
			kind, idField = "series", "tvdbId"
		}
		list := func(match func(map[string]any) bool) {
			out := []map[string]any{}
			for _, t := range f.titles {
				if match(t) {
					out = append(out, t)
				}
			}
			json.NewEncoder(w).Encode(out)
		}
		switch path := r.URL.Path; {
		case path == "/api/v3/system/status":
			version := "5.14.0"
			if app == "Sonarr" {
				version = "4.0.10"
			}
			w.Write([]byte(`{"appName":"` + app + `","version":"` + version + `"}`))
		case path == "/api/v3/qualityprofile":
			w.Write([]byte(`[{"id":4,"name":"HD"}]`))
		case path == "/api/v3/rootfolder":
			w.Write([]byte(`[{"path":"/media","accessible":true,"freeSpace":1}]`))
		case path == "/api/v3/tag" && r.Method == "GET":
			json.NewEncoder(w).Encode(f.tags)
		case path == "/api/v3/tag" && r.Method == "POST":
			tag := map[string]any{"id": float64(len(f.tags) + 10), "label": body["label"]}
			f.tags = append(f.tags, tag)
			w.WriteHeader(201)
			json.NewEncoder(w).Encode(tag)
		case path == "/api/v3/"+kind && r.Method == "GET":
			want, _ := strconv.ParseFloat(r.URL.Query().Get(idField), 64)
			list(func(t map[string]any) bool { return t[idField] == want })
		case path == "/api/v3/movie/lookup/tmdb":
			json.NewEncoder(w).Encode(map[string]any{"id": 0, "title": "The Matrix", "year": 1999, "tmdbId": 603, "images": []any{}})
		case path == "/api/v3/series/lookup":
			if r.URL.Query().Get("term") != "tvdb:121361" {
				w.Write([]byte(`[]`))
				return
			}
			w.Write([]byte(`[{"title":"Thrones","tvdbId":121361,"seasons":[{"seasonNumber":0,"monitored":true},{"seasonNumber":1,"monitored":true},{"seasonNumber":2,"monitored":true}]}]`))
		case path == "/api/v3/"+kind && r.Method == "POST":
			switch f.addReply {
			case "rejected":
				w.WriteHeader(400)
				w.Write([]byte(`[{"errorMessage":"upstream detail"}]`))
				return
			case "dropped":
				w.WriteHeader(500)
				return
			}
			f.nextID++
			body["id"] = float64(f.nextID)
			f.titles[f.nextID] = body
			if f.addReply == "lost" {
				w.WriteHeader(500)
				return
			}
			w.WriteHeader(201)
			json.NewEncoder(w).Encode(body)
		case strings.HasPrefix(path, "/api/v3/"+kind+"/"):
			id, _ := strconv.ParseInt(strings.TrimPrefix(path, "/api/v3/"+kind+"/"), 10, 64)
			title, ok := f.titles[id]
			if !ok {
				w.WriteHeader(404)
				return
			}
			if r.Method == "GET" && f.beforeRead != nil {
				f.beforeRead()
			}
			if r.Method == "DELETE" {
				if f.removalFails {
					w.WriteHeader(500)
					return
				}
				delete(f.titles, id)
				w.WriteHeader(204)
				return
			}
			if r.Method == "PUT" {
				f.titles[id] = body
				title = body
			}
			json.NewEncoder(w).Encode(title)
		case path == "/api/v3/episode" && r.Method == "GET":
			json.NewEncoder(w).Encode(f.episodes)
		case path == "/api/v3/episode/monitor" && r.Method == "PUT":
			w.WriteHeader(202)
			w.Write([]byte(`[]`))
		case path == "/api/v3/command" && r.Method == "POST":
			w.WriteHeader(201)
			w.Write([]byte(`{"id":1}`))
		case path == "/api/v3/queue" && r.Method == "GET":
			records := f.queue
			if records == nil {
				records = []map[string]any{}
			}
			json.NewEncoder(w).Encode(map[string]any{"page": 1, "pageSize": 200, "totalRecords": len(records), "records": records})
		case path == "/api/v3/wanted/missing" || path == "/api/v3/wanted/cutoff":
			w.Write([]byte(`{"page":1,"pageSize":50,"totalRecords":0,"records":[]}`))
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *arrLibraryFixture) sent() ([]string, []map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string{}, f.writes...), append([]map[string]any{}, f.bodies...)
}

func (f *arrLibraryFixture) set(change func(f *arrLibraryFixture)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change(f)
}

// handoffSetup makes an approved request for The Matrix (movie) or Thrones
// (show) with a default server of the matching kind.
func handoffSetup(t *testing.T, kind string) (*App, *Store, string, *arrLibraryFixture, float64) {
	t.Helper()
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	app, body := "Radarr", movieRequest
	if kind == "sonarr" {
		app, body = "Sonarr", map[string]any{"media_type": "tv", "tmdb_id": 1399, "all_seasons": true}
	}
	f := newArrLibraryFixture(t, app)
	server := radarrBody("Main", f.URL, arrFixtureKey, 0, true)
	server["kind"], server["root_folder"], server["tags"] = kind, "/media", []int64{2}
	if kind == "sonarr" {
		server["minimum_availability"], server["series_type"], server["season_folders"] = nil, "standard", true
	}
	if w := apiRequest(a, "POST", "/api/arr-apps", owner, server, nil); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	member, _ := requestMember(t, a, s, owner, "member", "request_movies", "request_series")
	if w := request(a, member, body); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	pending := reviewList(t, a, owner, "pending")[0].(map[string]any)
	if w := decide(a, owner, pending["id"], "approve", map[string]any{"revision": pending["revision"]}); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	return a, s, owner, f, pending["id"].(float64)
}

func runHandoff(t *testing.T, a *App) bool {
	t.Helper()
	ran, err := a.runDueHandoff(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return ran
}

func requestStatus(t *testing.T, s *Store, id float64) (string, string) {
	t.Helper()
	var status, code string
	if err := s.reader.QueryRow("SELECT status,coalesce(failure_code,'') FROM media_requests WHERE id=?", int64(id)).Scan(&status, &code); err != nil {
		t.Fatal(err)
	}
	return status, code
}

func handoffStage(t *testing.T, s *Store, id float64) string {
	t.Helper()
	var stage string
	if err := s.reader.QueryRow("SELECT stage FROM request_handoffs WHERE request_id=?", int64(id)).Scan(&stage); err != nil {
		t.Fatal(err)
	}
	return stage
}

func TestApprovedMoviesAreAddedToRadarr(t *testing.T) {
	a, s, _, f, id := handoffSetup(t, "radarr")
	if !runHandoff(t, a) {
		t.Fatal("the approved request was not picked up")
	}
	writes, bodies := f.sent()
	if len(writes) != 1 || writes[0] != "POST /api/v3/movie" {
		t.Fatal(writes)
	}
	add := bodies[0]
	options, _ := add["addOptions"].(map[string]any)
	if add["tmdbId"] != float64(603) || add["qualityProfileId"] != float64(4) || add["rootFolderPath"] != "/media" || add["monitored"] != true ||
		add["minimumAvailability"] != "released" || options["searchForMovie"] != true || len(add["tags"].([]any)) != 1 {
		t.Fatal("the add uses the server's choices", add)
	}
	if status, _ := requestStatus(t, s, id); status != "processing" || handoffStage(t, s, id) != "done" {
		t.Fatal(status)
	}
	if runHandoff(t, a) {
		t.Fatal("a finished hand-off ran again")
	}
}

func TestRadarrMoviesAlreadyThereAreMonitored(t *testing.T) {
	a, s, _, f, id := handoffSetup(t, "radarr")
	f.set(func(f *arrLibraryFixture) {
		f.titles[7] = map[string]any{"id": float64(7), "tmdbId": float64(603), "title": "The Matrix", "monitored": false, "hasFile": false, "qualityProfileId": float64(1)}
	})
	runHandoff(t, a)
	writes, bodies := f.sent()
	if len(writes) != 2 || writes[0] != "PUT /api/v3/movie/7" || writes[1] != "POST /api/v3/command" {
		t.Fatal(writes)
	}
	if bodies[0]["monitored"] != true || bodies[0]["qualityProfileId"] != float64(1) || bodies[1]["name"] != "MoviesSearch" {
		t.Fatal("only monitoring changes; the server's own choices for the movie stay", bodies)
	}
	if status, _ := requestStatus(t, s, id); status != "processing" {
		t.Fatal(status)
	}
}

func TestLostRadarrRepliesAreSettledByLookingAgain(t *testing.T) {
	t.Run("the add happened", func(t *testing.T) {
		a, s, _, f, id := handoffSetup(t, "radarr")
		f.set(func(f *arrLibraryFixture) { f.addReply = "lost" })
		runHandoff(t, a)
		if writes, _ := f.sent(); len(writes) != 1 {
			t.Fatal("the add was sent again", writes)
		}
		if status, _ := requestStatus(t, s, id); status != "processing" {
			t.Fatal(status)
		}
	})
	t.Run("the add did not happen", func(t *testing.T) {
		a, s, owner, f, id := handoffSetup(t, "radarr")
		f.set(func(f *arrLibraryFixture) { f.addReply = "dropped" })
		runHandoff(t, a)
		status, code := requestStatus(t, s, id)
		if status != "failed" || code != handoffAddUnconfirmed || handoffStage(t, s, id) != "queued" {
			t.Fatal("an unconfirmed add waits for an administrator", status, code)
		}
		if runHandoff(t, a) {
			t.Fatal("a failed hand-off ran without a retry")
		}
		failed := reviewList(t, a, owner, "failed")[0].(map[string]any)
		if !strings.Contains(failed["failure"].(string), "couldn't be confirmed") {
			t.Fatal(failed)
		}
		f.set(func(f *arrLibraryFixture) { f.addReply = "" })
		if w := apiRequest(a, "POST", "/api/admin-requests/"+itoa(int64(id))+"/retry", owner, map[string]any{"revision": failed["revision"]}, nil); w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		runHandoff(t, a)
		if writes, _ := f.sent(); len(writes) != 2 {
			t.Fatal("the retry sends the add once more", writes)
		}
		if status, _ := requestStatus(t, s, id); status != "processing" {
			t.Fatal(status)
		}
		if countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='request.retry'") != 1 {
			t.Fatal("retry not audited")
		}
	})
	t.Run("a refused add fails at once", func(t *testing.T) {
		a, s, owner, f, id := handoffSetup(t, "radarr")
		f.set(func(f *arrLibraryFixture) { f.addReply = "rejected" })
		runHandoff(t, a)
		if status, code := requestStatus(t, s, id); status != "failed" || code != handoffRejected {
			t.Fatal(status, code)
		}
		if body := apiRequest(a, "GET", "/api/admin-requests?status=failed", owner, nil, nil).Body.String(); strings.Contains(body, "upstream detail") {
			t.Fatal("the server's reply was shown")
		}
	})
}

func TestHandoffsAfterARestartLookBeforeSending(t *testing.T) {
	a, s, _, f, id := handoffSetup(t, "radarr")
	// An earlier process recorded the add and stopped before the reply.
	activityExec(t, s, "UPDATE request_handoffs SET stage='adding',runner_id='old-runner',lease_until='2999-01-01T00:00:00Z' WHERE request_id=?", int64(id))
	if runHandoff(t, a) {
		t.Fatal("a hand-off held by another runner was taken before its lease ran out")
	}
	if err := a.recoverHandoffs(t.Context()); err != nil {
		t.Fatal(err)
	}
	f.set(func(f *arrLibraryFixture) {
		f.titles[9] = map[string]any{"id": float64(9), "tmdbId": float64(603), "title": "The Matrix", "monitored": true, "hasFile": true}
	})
	runHandoff(t, a)
	if writes, _ := f.sent(); len(writes) != 0 {
		t.Fatal("the add was replayed", writes)
	}
	if status, _ := requestStatus(t, s, id); status != "processing" {
		t.Fatal(status)
	}

	b, s2, _, f2, id2 := handoffSetup(t, "radarr")
	activityExec(t, s2, "UPDATE request_handoffs SET stage='adding' WHERE request_id=?", int64(id2))
	runHandoff(t, b)
	if writes, _ := f2.sent(); len(writes) != 0 {
		t.Fatal("an unconfirmed add was sent blindly", writes)
	}
	if status, code := requestStatus(t, s2, id2); status != "failed" || code != handoffAddUnconfirmed {
		t.Fatal(status, code)
	}
}

func TestUnreachableServersAreTriedAgainLater(t *testing.T) {
	a, s, _, f, id := handoffSetup(t, "radarr")
	f.Close()
	runHandoff(t, a)
	var attempts int
	var next string
	s.reader.QueryRow("SELECT attempts,next_attempt_at FROM request_handoffs WHERE request_id=?", int64(id)).Scan(&attempts, &next)
	if status, _ := requestStatus(t, s, id); status != "approved" || attempts != 1 || next == "" || handoffStage(t, s, id) != "queued" {
		t.Fatal("an unreachable server is retried later", status, attempts, next)
	}
	if runHandoff(t, a) {
		t.Fatal("retried before the wait")
	}
	activityExec(t, s, "UPDATE request_handoffs SET attempts=?,next_attempt_at='2000-01-01T00:00:00Z' WHERE request_id=?", handoffMaxAttempts-1, int64(id))
	runHandoff(t, a)
	if status, code := requestStatus(t, s, id); status != "failed" || code != handoffUnreachable {
		t.Fatal("attempts run out", status, code)
	}
}

func TestHandoffsWithoutAServerFailAndCanBeRetriedOrDeclined(t *testing.T) {
	a, s, owner, _, id := handoffSetup(t, "radarr")
	// The server chosen for the hand-off goes away before it is sent.
	activityExec(t, s, "UPDATE request_handoffs SET app_id=(SELECT id FROM arr_apps)")
	activityExec(t, s, "UPDATE arr_apps SET enabled=0")
	runHandoff(t, a)
	if status, code := requestStatus(t, s, id); status != "failed" || code != handoffNoApp {
		t.Fatal(status, code)
	}
	failed := reviewList(t, a, owner, "failed")[0].(map[string]any)
	member, _ := requestMember(t, a, s, owner, "other")
	path := "/api/admin-requests/" + itoa(int64(id)) + "/retry"
	if w := apiRequest(a, "POST", path, member, map[string]any{"revision": failed["revision"]}, nil); w.Code != 403 {
		t.Fatal("a member retried", w.Code)
	}
	if w := apiRequest(a, "POST", path, owner, map[string]any{"revision": float64(1)}, nil); w.Code != 409 || !strings.Contains(w.Body.String(), "REQUEST_CHANGED") {
		t.Fatal("stale revision", w.Code)
	}
	if w := decide(a, owner, failed["id"], "decline", map[string]any{"revision": failed["revision"], "reason": "Not now"}); w.Code != 200 {
		t.Fatal("a failed request can be declined", w.Code, w.Body.String())
	}
	if w := apiRequest(a, "POST", path, owner, map[string]any{"revision": failed["revision"].(float64) + 1}, nil); w.Code != 409 || !strings.Contains(w.Body.String(), "REQUEST_NOT_FAILED") {
		t.Fatal("only failed requests are retried", w.Code)
	}
	if countRows(t, s, "SELECT count(*) FROM request_handoffs") != 0 {
		t.Fatal("a declined request kept its hand-off")
	}
}

// Retry checks the Radarr the hand-off goes to: the one it already chose,
// not whichever is the default now.
func TestRetryChecksTheChosenServer(t *testing.T) {
	a, s, owner, f, id := handoffSetup(t, "radarr")
	activityExec(t, s, "UPDATE request_handoffs SET app_id=(SELECT id FROM arr_apps)")
	activityExec(t, s, "UPDATE arr_apps SET enabled=0")
	runHandoff(t, a)
	// A new default Radarr is connected; the chosen one stays off.
	other := radarrBody("Second", f.URL, arrFixtureKey, 0, true)
	other["root_folder"], other["tags"] = "/media", []int64{2}
	if w := apiRequest(a, "POST", "/api/arr-apps", owner, other, nil); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	activityExec(t, s, "UPDATE arr_apps SET is_default=(name='Second'),enabled=(name='Second')")
	path := "/api/admin-requests/" + itoa(int64(id)) + "/retry"
	failed := reviewList(t, a, owner, "failed")[0].(map[string]any)
	w := apiRequest(a, "POST", path, owner, map[string]any{"revision": failed["revision"]}, nil)
	if w.Code != 409 || !strings.Contains(w.Body.String(), "ARR_NOT_SET_UP") {
		t.Fatal("retried towards a Radarr that is switched off", w.Code, w.Body.String())
	}
	if status, _ := requestStatus(t, s, id); status != "failed" {
		t.Fatal(status)
	}
	// The chosen one is on again but no longer the default: retry goes ahead.
	activityExec(t, s, "UPDATE arr_apps SET enabled=1")
	if w := apiRequest(a, "POST", path, owner, map[string]any{"revision": failed["revision"]}, nil); w.Code != 200 {
		t.Fatal("refused a retry towards the chosen Radarr", w.Code, w.Body.String())
	}
}

func TestApprovedShowsAreAddedToSonarrWithTheirSeasons(t *testing.T) {
	a, s, _, f, id := handoffSetup(t, "sonarr")
	runHandoff(t, a)
	writes, bodies := f.sent()
	if len(writes) != 1 || writes[0] != "POST /api/v3/series" {
		t.Fatal(writes)
	}
	add := bodies[0]
	monitored := map[float64]bool{}
	for _, season := range add["seasons"].([]any) {
		monitored[season.(map[string]any)["seasonNumber"].(float64)] = season.(map[string]any)["monitored"].(bool)
	}
	options, _ := add["addOptions"].(map[string]any)
	if add["tvdbId"] != float64(121361) || add["seriesType"] != "standard" || add["seasonFolder"] != true || add["monitorNewItems"] != "none" ||
		!monitored[1] || monitored[0] || monitored[2] || options["searchForMissingEpisodes"] != true {
		t.Fatal("only the requested season is monitored", add)
	}
	if status, _ := requestStatus(t, s, id); status != "processing" {
		t.Fatal(status)
	}
}

func TestSonarrShowsAlreadyThereGetTheRequestedSeasons(t *testing.T) {
	a, s, _, f, id := handoffSetup(t, "sonarr")
	f.set(func(f *arrLibraryFixture) {
		f.titles[5] = map[string]any{"id": float64(5), "tvdbId": float64(121361), "title": "Thrones", "monitored": false,
			"seasons": []any{map[string]any{"seasonNumber": float64(0), "monitored": false}, map[string]any{"seasonNumber": float64(1), "monitored": false}, map[string]any{"seasonNumber": float64(2), "monitored": true}}}
		f.episodes = []map[string]any{{"id": 51, "seasonNumber": 1, "monitored": false}, {"id": 52, "seasonNumber": 1, "monitored": true}, {"id": 61, "seasonNumber": 2, "monitored": false}}
	})
	runHandoff(t, a)
	writes, bodies := f.sent()
	if strings.Join(writes, ",") != "PUT /api/v3/series/5,PUT /api/v3/episode/monitor,POST /api/v3/command" {
		t.Fatal(writes)
	}
	seasons := bodies[0]["seasons"].([]any)
	if bodies[0]["monitored"] != true || seasons[0].(map[string]any)["monitored"] != false || seasons[1].(map[string]any)["monitored"] != true || seasons[2].(map[string]any)["monitored"] != true {
		t.Fatal("the requested season is monitored and the others are left as they were", seasons)
	}
	if ids := bodies[1]["episodeIds"].([]any); len(ids) != 1 || ids[0] != float64(51) {
		t.Fatal("unmonitored episodes of the requested season", ids)
	}
	if bodies[2]["name"] != "SeasonSearch" || bodies[2]["seasonNumber"] != float64(1) || bodies[2]["seriesId"] != float64(5) {
		t.Fatal(bodies[2])
	}
	if status, _ := requestStatus(t, s, id); status != "processing" {
		t.Fatal(status)
	}
}

// failedAndRequestedAgain fails the set-up request for want of an app, turns
// the app back on and has someone else request the title again.
func failedAndRequestedAgain(t *testing.T, a *App, s *Store, owner string, id float64, body map[string]any) (failed, again map[string]any) {
	t.Helper()
	activityExec(t, s, "UPDATE request_handoffs SET app_id=(SELECT id FROM arr_apps)")
	activityExec(t, s, "UPDATE arr_apps SET enabled=0")
	runHandoff(t, a)
	activityExec(t, s, "UPDATE arr_apps SET enabled=1")
	other, _ := requestMember(t, a, s, owner, "other", "request_movies", "request_series")
	if w := request(a, other, body); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	failed = reviewList(t, a, owner, "failed")[0].(map[string]any)
	if failed["id"] != id {
		t.Fatal(failed)
	}
	return failed, reviewList(t, a, owner, "pending")[0].(map[string]any)
}

func retry(a *App, token string, request map[string]any) (int, string) {
	w := decide(a, token, request["id"], "retry", map[string]any{"revision": request["revision"]})
	return w.Code, w.Body.String()
}

func TestRetryIsRefusedWhileTheTitleIsRequestedAgain(t *testing.T) {
	a, s, owner, _, id := handoffSetup(t, "radarr")
	failed, again := failedAndRequestedAgain(t, a, s, owner, id, movieRequest)
	if failed["requested_again"] != "pending" || again["requested_again"] != nil {
		t.Fatal(failed["requested_again"], again["requested_again"])
	}
	if code, body := retry(a, owner, failed); code != 409 || !strings.Contains(body, "ALREADY_REQUESTED") || !strings.Contains(body, "Pending") {
		t.Fatal(code, body)
	}
	if status, code := requestStatus(t, s, id); status != "failed" || code != handoffNoApp {
		t.Fatal("a refused retry changed the request", status, code)
	}
	if w := decide(a, owner, again["id"], "approve", map[string]any{"revision": again["revision"]}); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	failed = reviewList(t, a, owner, "failed")[0].(map[string]any)
	if failed["requested_again"] != "approved" {
		t.Fatal(failed["requested_again"])
	}
	if code, body := retry(a, owner, failed); code != 409 || strings.Contains(body, "Pending") {
		t.Fatal(code, body)
	}
	// Once the other request is out of the way, the failed one can go.
	activityExec(t, s, "UPDATE media_requests SET status='declined' WHERE id<>?", int64(id))
	failed = reviewList(t, a, owner, "failed")[0].(map[string]any)
	if failed["requested_again"] != nil {
		t.Fatal(failed["requested_again"])
	}
	if code, body := retry(a, owner, failed); code != 200 {
		t.Fatal(code, body)
	}
}

func TestARequestInTheOtherQualityDoesNotStopRetry(t *testing.T) {
	a, s, owner, _, id := handoffSetup(t, "radarr")
	failed, _ := failedAndRequestedAgain(t, a, s, owner, id, movieRequest)
	activityExec(t, s, "UPDATE media_requests SET is_4k=1 WHERE id<>?", int64(id))
	if code, body := retry(a, owner, failed); code != 200 {
		t.Fatal(code, body)
	}
}

func TestShowRetriesAreRefusedOnlyWhenEverySeasonIsRequestedAgain(t *testing.T) {
	a, s, owner, _, id := handoffSetup(t, "sonarr")
	failed, again := failedAndRequestedAgain(t, a, s, owner, id, map[string]any{"media_type": "tv", "tmdb_id": 1399, "all_seasons": true})
	if failed["requested_again"] != "pending" {
		t.Fatal(failed["requested_again"])
	}
	if code, body := retry(a, owner, failed); code != 409 || !strings.Contains(body, "ALREADY_REQUESTED") {
		t.Fatal(code, body)
	}
	// A season only the failed request asks for still needs sending.
	activityExec(t, s, "INSERT INTO media_request_seasons(request_id,season_number) VALUES(?,99)", int64(id))
	failed = reviewList(t, a, owner, "failed")[0].(map[string]any)
	if failed["requested_again"] != nil {
		t.Fatal(failed["requested_again"], again["id"])
	}
	if code, body := retry(a, owner, failed); code != 200 {
		t.Fatal(code, body)
	}
}

func TestAMissingAppIsNotReportedOnceOneIsOn(t *testing.T) {
	a, s, owner, _, _ := handoffSetup(t, "radarr")
	activityExec(t, s, "UPDATE request_handoffs SET app_id=(SELECT id FROM arr_apps)")
	activityExec(t, s, "UPDATE arr_apps SET enabled=0")
	runHandoff(t, a)
	failure := func() any { return reviewList(t, a, owner, "failed")[0].(map[string]any)["failure"] }
	if got := failure(); got != handoffFailureText[handoffNoApp] {
		t.Fatal(got)
	}
	activityExec(t, s, "UPDATE arr_apps SET enabled=1")
	if got := failure(); got != handoffAppBack {
		t.Fatal(got)
	}
	activityExec(t, s, "UPDATE media_requests SET failure_code=?", handoffRejected)
	if got := failure(); got != handoffFailureText[handoffRejected] {
		t.Fatal(got)
	}
}
