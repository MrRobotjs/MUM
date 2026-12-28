package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"app/server/arrapps/arrapp"
)

// queueFixture is a fake Arr app, Radarr unless app says otherwise, with a download queue. It records every
// removal and drops the download from the queue.
type queueFixture struct {
	*httptest.Server
	app     string
	mu      sync.Mutex
	queue   []map[string]any
	removed []string
	query   string
}

func newQueueFixture(t *testing.T) *queueFixture {
	t.Helper()
	f := &queueFixture{app: "Radarr"}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != arrFixtureKey {
			w.WriteHeader(401)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		path, ok := strings.CutPrefix(r.URL.Path, arrDefinition(strings.ToLower(f.app)).APIPath)
		if !ok {
			w.WriteHeader(404)
			return
		}
		switch {
		case path == "/system/status":
			w.Write([]byte(`{"appName":"` + f.app + `","version":"5.14.0"}`))
		case path == "/qualityprofile":
			w.Write([]byte(`[{"id":4,"name":"HD"}]`))
		case path == "/metadataprofile":
			w.Write([]byte(`[{"id":5,"name":"Standard"}]`))
		case path == "/rootfolder":
			w.Write([]byte(`[{"path":"/media","accessible":true,"freeSpace":1}]`))
		case path == "/tag":
			w.Write([]byte(`[]`))
		case path == "/queue" && r.Method == "GET":
			f.query = r.URL.RawQuery
			json.NewEncoder(w).Encode(map[string]any{"page": 1, "pageSize": 200, "totalRecords": len(f.queue), "records": f.queue})
		case strings.HasPrefix(path, "/queue/") && r.Method == "DELETE":
			id, _ := strconv.ParseInt(strings.TrimPrefix(path, "/queue/"), 10, 64)
			for i, item := range f.queue {
				if int64(item["id"].(int)) == id {
					f.queue = append(f.queue[:i], f.queue[i+1:]...)
					f.removed = append(f.removed, r.URL.Path+"?"+r.URL.RawQuery)
					w.WriteHeader(200)
					return
				}
			}
			w.WriteHeader(404)
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *queueFixture) set(items ...map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queue = items
}

func (f *queueFixture) lastQuery() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.query
}

func (f *queueFixture) removals() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string{}, f.removed...)
}

// download is a torrent grabbed three hours ago with half of it left.
func download(id int, hash string, extra map[string]any) map[string]any {
	d := map[string]any{"id": id, "title": "Release " + hash, "size": 1000, "sizeleft": 500, "status": "downloading", "trackedDownloadStatus": "ok",
		"trackedDownloadState": "downloading", "errorMessage": "", "downloadId": hash, "protocol": "torrent", "added": time.Now().Add(-3 * time.Hour).UTC().Format(time.RFC3339)}
	maps.Copy(d, extra)
	return d
}

func stuckBody(revision int64, extra map[string]any) map[string]any {
	s := map[string]any{"revision": revision, "enabled": true, "dry_run": true, "strikes": 1, "max_size_gb": 25, "max_download_minutes": 120,
		"search_again": true, "remove_failed_imports": false, "interval_minutes": 10}
	maps.Copy(s, extra)
	return s
}

func stuckSetup(t *testing.T) (*App, *Store, string, *queueFixture, int64) {
	t.Helper()
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	f := newQueueFixture(t)
	body := radarrBody("Main", f.URL, arrFixtureKey, 0, true)
	body["root_folder"], body["tags"] = "/media", []int64{}
	w := apiRequest(a, "POST", "/api/arr-apps", owner, body, nil)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	return a, s, owner, f, int64(responseData(t, w)["app"].(map[string]any)["id"].(float64))
}

func saveStuck(t *testing.T, a *App, token string, id int64, body map[string]any) {
	t.Helper()
	if w := apiRequest(a, "PUT", "/api/arr-apps/"+itoa(id)+"/stuck-downloads", token, body, nil); w.Code != 200 {
		t.Fatal("save", w.Code, w.Body.String())
	}
}

func stuckServer(t *testing.T, a *App, token string, id int64) map[string]any {
	t.Helper()
	for _, item := range responseData(t, apiRequest(a, "GET", "/api/arr-apps/stuck-downloads", token, nil, nil))["apps"].([]any) {
		if v := item.(map[string]any); int64(v["app_id"].(float64)) == id {
			return v
		}
	}
	t.Fatal("server missing from stuck downloads", id)
	return nil
}

// runStuck runs the server's check now; the run is done when this returns.
// The last look is moved 10 minutes back first, as if the checks were the
// usual interval apart.
func runStuck(t *testing.T, a *App, token string, id int64) {
	t.Helper()
	activityExec(t, a.store, "UPDATE stuck_downloads_items SET seen_at=?", utcTimestamp(time.Now().Add(-10*time.Minute)))
	if w := apiRequest(a, "POST", "/api/arr-apps/"+itoa(id)+"/stuck-downloads/run", token, map[string]any{}, nil); w.Code != 200 {
		t.Fatal("run now", w.Code, w.Body.String())
	}
	if ran, err := a.runDueStuck(t.Context()); err != nil || !ran {
		t.Fatal("run", ran, err)
	}
}

func TestStuckDecisionRules(t *testing.T) {
	now := time.Now()
	s := defaultStuckSettings()
	rec := func(extra map[string]any) arrapp.QueueRecord {
		encoded, _ := json.Marshal(download(7, "abc", extra))
		var r arrapp.QueueRecord
		json.Unmarshal(encoded, &r)
		return r
	}
	seen := &stuckMemory{SizeLeft: 500, Strikes: 2, FirstSeen: now.Add(-3 * time.Hour), SeenAt: now.Add(-10 * time.Minute)}
	stalled := map[string]any{"status": "warning", "errorMessage": "The download is stalled with no connections"}
	cases := []struct {
		name    string
		rec     arrapp.QueueRecord
		prev    *stuckMemory
		strikes int
		remove  bool
	}{
		{"a stalled download reaching the limit is removed", rec(stalled), seen, 3, true},
		{"a download that hasn't moved since the last run is struck", rec(nil), &stuckMemory{SizeLeft: 500, FirstSeen: seen.FirstSeen, SeenAt: seen.SeenAt}, 1, false},
		{"a download that moved loses its strikes", rec(map[string]any{"sizeleft": 400}), seen, 0, false},
		{"a new download is never struck for no progress", rec(nil), nil, 0, false},
		{"a young download is left alone", rec(map[string]any{"status": "warning", "errorMessage": "stalled", "added": now.Add(-time.Hour).UTC().Format(time.RFC3339)}), nil, 0, false},
		{"delayed downloads keep their strikes untouched", rec(map[string]any{"status": "delay", "errorMessage": "stalled"}), seen, 2, false},
		{"queued downloads are left alone", rec(map[string]any{"status": "queued", "errorMessage": "stalled"}), seen, 2, false},
		{"completed downloads waiting for import are never struck", rec(map[string]any{"status": "completed", "trackedDownloadState": "importPending", "sizeleft": 0}), seen, 0, false},
		{"usenet downloads at 0% are waiting their turn", rec(map[string]any{"protocol": "usenet", "sizeleft": 1000}), seen, 2, false},
		{"downloads above the size limit are left alone", rec(map[string]any{"size": 30 << 30, "sizeleft": 30 << 30, "errorMessage": "stalled"}), seen, 0, false},
		{"a failed import is listed but not struck by default", rec(map[string]any{"trackedDownloadState": "importBlocked", "trackedDownloadStatus": "warning"}), seen, 0, false},
	}
	for _, c := range cases {
		d := stuckDecide(c.rec, c.prev, false, s, now)
		if d.Strikes != c.strikes || d.Remove != c.remove {
			t.Errorf("%s: strikes %d remove %v", c.name, d.Strikes, d.Remove)
		}
	}
	if d := stuckDecide(rec(map[string]any{"trackedDownloadState": "importBlocked"}), nil, false, s, now); !d.FailedImport {
		t.Error("an import blocked download is a failed import")
	}
	removeFailed := s
	removeFailed.RemoveFailedImports, removeFailed.Strikes = true, 1
	if d := stuckDecide(rec(map[string]any{"trackedDownloadState": "importBlocked"}), nil, false, removeFailed, now); !d.Remove || d.Reason != "failed_import" {
		t.Error("failed imports are removed when that switch is on", d)
	}
	if d := stuckDecide(rec(map[string]any{"sizeleft": 0, "status": "downloading"}), nil, true, s, now); !d.Remove || d.Reason != "returned" {
		t.Error("a release removed lately is removed again at once", d)
	}
	// The apps refresh download sizes about once a minute, so a check soon
	// after the last one says nothing about progress and changes nothing.
	soon := &stuckMemory{SizeLeft: 600, Strikes: 1, FirstSeen: seen.FirstSeen, SeenAt: now.Add(-time.Minute)}
	if d := stuckDecide(rec(stalled), soon, false, s, now); d.Struck || d.Strikes != 1 || d.SizeLeft != 600 || !d.SeenAt.Equal(soon.SeenAt) {
		t.Error("a check soon after the last one keeps what that one saw", d)
	}
	if d := stuckDecide(rec(nil), seen, false, s, now); !d.SeenAt.Equal(now) {
		t.Error("a check records when it looked", d.SeenAt)
	}
	if d := stuckDecide(rec(map[string]any{"downloadId": ""}), nil, false, s, now); d.Key != "queue:7" {
		t.Error("downloads without an ID are known by their queue ID", d.Key)
	}
}

func TestStuckDownloadsDryRunRemovesNothing(t *testing.T) {
	a, _, owner, f, id := stuckSetup(t)
	f.set(download(1, "aaa", map[string]any{"status": "warning", "errorMessage": "The download is stalled"}), download(2, "bbb", nil))
	saveStuck(t, a, owner, id, stuckBody(0, nil))
	runStuck(t, a, owner, id)
	if got := f.removals(); len(got) != 0 {
		t.Fatal("a dry run removed", got)
	}
	v := stuckServer(t, a, owner, id)
	removals := v["removals"].([]any)
	if len(removals) != 1 || removals[0].(map[string]any)["outcome"] != "would_remove" || removals[0].(map[string]any)["reason"] != "stalled" {
		t.Fatal(removals)
	}
	run := v["runs"].([]any)[0].(map[string]any)
	if run["checked"] != float64(2) || run["struck"] != float64(1) || run["removed"] != float64(0) {
		t.Fatal(run)
	}
}

func TestStuckDownloadsRemoveAndBlocklistAfterTheirStrikes(t *testing.T) {
	a, s, owner, f, id := stuckSetup(t)
	f.set(download(1, "aaa", map[string]any{"status": "warning", "errorMessage": "stalled"}), download(2, "bbb", nil))
	saveStuck(t, a, owner, id, stuckBody(0, map[string]any{"dry_run": false, "strikes": 2}))
	runStuck(t, a, owner, id)
	if got := f.removals(); len(got) != 0 {
		t.Fatal("removed before the strike limit", got)
	}
	if items := stuckServer(t, a, owner, id)["items"].([]any); len(items) != 1 || items[0].(map[string]any)["strikes"] != float64(1) {
		t.Fatal(items)
	}
	runStuck(t, a, owner, id)
	got := f.removals()
	if len(got) != 1 || got[0] != "/api/v3/queue/1?blocklist=true&removeFromClient=true&skipRedownload=false" {
		t.Fatal(got)
	}
	// The other download hasn't moved for a run either, so it now has a strike.
	if items := stuckServer(t, a, owner, id)["items"].([]any); len(items) != 1 || items[0].(map[string]any)["title"] != "Release bbb" {
		t.Fatal(items)
	}
	var actor, details string
	if err := s.reader.QueryRow("SELECT actor_uuid,details FROM audit_events WHERE action='arr.stuck_downloads.remove'").Scan(&actor, &details); err != nil || !strings.Contains(details, "Release aaa") {
		t.Fatal(err, details)
	}
	var ownerID string
	s.reader.QueryRow("SELECT uuid FROM user_accounts WHERE kind='owner'").Scan(&ownerID)
	if actor != ownerID {
		t.Fatal("removals act for the administrator who turned them on", actor)
	}

	// The same release grabbed again is removed at once.
	f.set(download(5, "aaa", nil))
	runStuck(t, a, owner, id)
	if got := f.removals(); len(got) != 2 || !strings.HasPrefix(got[1], "/api/v3/queue/5?") {
		t.Fatal(got)
	}
}

func TestStuckDownloadsKeepSearchingOffAndTheRunCap(t *testing.T) {
	a, _, owner, f, id := stuckSetup(t)
	items := []map[string]any{}
	for i := 1; i <= 12; i++ {
		items = append(items, download(i, "h"+itoa(int64(i)), map[string]any{"errorMessage": "stalled"}))
	}
	f.set(items...)
	saveStuck(t, a, owner, id, stuckBody(0, map[string]any{"dry_run": false, "search_again": false}))
	runStuck(t, a, owner, id)
	got := f.removals()
	if len(got) != stuckRemovalsPerRun || !strings.Contains(got[0], "skipRedownload=true") {
		t.Fatal(len(got), got)
	}
	runStuck(t, a, owner, id)
	if got := f.removals(); len(got) != 12 {
		t.Fatal("the next run removes the rest", len(got))
	}
}

func TestStuckRemovalNeedsItsAdministrator(t *testing.T) {
	a, s, owner, f, id := stuckSetup(t)
	f.set(download(1, "aaa", map[string]any{"errorMessage": "stalled"}))
	saveStuck(t, a, owner, id, stuckBody(0, map[string]any{"dry_run": false}))
	// The account that turned removal on is no longer an administrator.
	activityExec(t, s, "UPDATE stuck_downloads_settings SET authorized_by=NULL")
	runStuck(t, a, owner, id)
	if got := f.removals(); len(got) != 0 {
		t.Fatal(got)
	}
	run := stuckServer(t, a, owner, id)["runs"].([]any)[0].(map[string]any)
	if !strings.Contains(run["message"].(string), "Stuck Downloads") {
		t.Fatal(run)
	}
	// Saving again as an administrator puts removal back on.
	saveStuck(t, a, owner, id, stuckBody(1, map[string]any{"dry_run": false}))
	runStuck(t, a, owner, id)
	if got := f.removals(); len(got) != 1 {
		t.Fatal(got)
	}
}

func TestStuckDownloadSettingsAreAdminOnlyAndBounded(t *testing.T) {
	a, s, owner, _, id := stuckSetup(t)
	if v := stuckServer(t, a, owner, id); v["revision"] != float64(0) || v["dry_run"] != true || v["strikes"] != float64(3) || v["state"] != "off" {
		t.Fatal("unsaved settings show the defaults", v)
	}
	for _, bad := range []map[string]any{stuckBody(0, map[string]any{"strikes": 0}), stuckBody(0, map[string]any{"interval_minutes": 1}), stuckBody(0, map[string]any{"max_size_gb": 0})} {
		if w := apiRequest(a, "PUT", "/api/arr-apps/"+itoa(id)+"/stuck-downloads", owner, bad, nil); w.Code != 400 {
			t.Fatal(w.Code, bad)
		}
	}
	member, _ := requestMember(t, a, s, owner, "member", "request_movies")
	if w := apiRequest(a, "PUT", "/api/arr-apps/"+itoa(id)+"/stuck-downloads", member, stuckBody(0, nil), nil); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if w := apiRequest(a, "GET", "/api/arr-apps/stuck-downloads", member, nil, nil); w.Code != 403 {
		t.Fatal(w.Code)
	}
	saveStuck(t, a, owner, id, stuckBody(0, nil))
	if w := apiRequest(a, "PUT", "/api/arr-apps/"+itoa(id)+"/stuck-downloads", owner, stuckBody(0, nil), nil); w.Code != 409 {
		t.Fatal("a stale revision", w.Code)
	}
}

func TestStuckDownloadsMigrate(t *testing.T) {
	s := storeBefore(t, "043", `INSERT INTO arr_servers(kind,name,url,api_key,is_default,enabled,quality_profile_id,root_folder,tags,minimum_availability,version,created_at,updated_at)
	 VALUES('radarr','Main','http://radarr','key',1,1,4,'/movies','[]','released','5.14','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')`)
	activityExec(t, s, "INSERT INTO stuck_downloads_settings(app_id,updated_at) VALUES(1,'2026-01-01T00:00:00Z')")
	var enabled, dryRun bool
	if err := s.reader.QueryRow("SELECT enabled,dry_run FROM stuck_downloads_settings").Scan(&enabled, &dryRun); err != nil || enabled || !dryRun {
		t.Fatal("stuck downloads start off and in dry run", err, enabled, dryRun)
	}
}

// A stuck download and its removal are shown with the movie's name, year and
// poster, as Radarr reports them with the queue.
func TestStuckDownloadsShowTheMovie(t *testing.T) {
	a, _, owner, f, id := stuckSetup(t)
	movie := map[string]any{"title": "Fountain of Youth", "year": 2025, "images": []map[string]any{
		{"coverType": "fanart", "remoteUrl": "https://image.tmdb.org/t/p/original/fanart1.jpg"},
		{"coverType": "poster", "remoteUrl": "https://image.tmdb.org/t/p/original/poster1.jpg"},
	}}
	f.set(download(1, "aaa", map[string]any{"status": "warning", "errorMessage": "The download is stalled", "movie": movie}),
		download(2, "bbb", map[string]any{"status": "warning", "errorMessage": "The download is stalled", "movie": map[string]any{"title": "Elsewhere", "images": []map[string]any{{"coverType": "poster", "remoteUrl": "https://example.com/x.jpg"}}}}))
	saveStuck(t, a, owner, id, stuckBody(0, map[string]any{"strikes": 2}))
	runStuck(t, a, owner, id)
	if !strings.Contains(f.lastQuery(), "includeMovie=true") {
		t.Fatal("the queue was read without its movies", f.lastQuery())
	}
	items := stuckServer(t, a, owner, id)["items"].([]any)
	if len(items) != 2 {
		t.Fatal(items)
	}
	byTitle := map[string]map[string]any{}
	for _, item := range items {
		byTitle[item.(map[string]any)["title"].(string)] = item.(map[string]any)
	}
	first := byTitle["Release aaa"]
	if first["name"] != "Fountain of Youth" || first["detail"] != "2025" || !strings.HasPrefix(first["poster_url"].(string), "/api/discover/images?") || !strings.Contains(first["poster_url"].(string), "poster1.jpg") {
		t.Fatal("movie not shown", first)
	}
	second := byTitle["Release bbb"]
	if second["name"] != "Elsewhere" || second["detail"] != "" || second["poster_url"] != nil {
		t.Fatal("a picture off the fixed image hosts was offered", second)
	}
	runStuck(t, a, owner, id)
	removals := stuckServer(t, a, owner, id)["removals"].([]any)
	if len(removals) != 2 {
		t.Fatal(removals)
	}
	for _, r := range removals {
		if r := r.(map[string]any); r["title"] == "Release aaa" && (r["name"] != "Fountain of Youth" || r["poster_url"] == nil) {
			t.Fatal("removal lost the movie", r)
		}
	}
}

func TestStuckMediaReadsSeriesAndEpisodes(t *testing.T) {
	var rec arrapp.QueueRecord
	if err := json.Unmarshal([]byte(`{"title":"The.Bear.S03E04.1080p","series":{"title":"The Bear","year":2022,"images":[{"coverType":"poster","remoteUrl":"https://artworks.thetvdb.com/banners/v4/series/1/posters/abc.jpg"}]},"episode":{"seasonNumber":3,"episodeNumber":4}}`), &rec); err != nil {
		t.Fatal(err)
	}
	if m := stuckMediaOf(rec); m.Name != "The Bear" || m.Detail != "S03E04" || m.Poster != "tvdb/banners/v4/series/1/posters/abc.jpg" {
		t.Fatal(m)
	}
	rec.Episode = nil
	season := 2
	rec.SeasonNumber = &season
	if m := stuckMediaOf(rec); m.Detail != "S02" {
		t.Fatal("a season pack", m)
	}
	if m := stuckMediaOf(arrapp.QueueRecord{Title: "Unknown.Release"}); m != (stuckMedia{}) {
		t.Fatal("a download with no movie or series", m)
	}
}

func TestStuckReleaseGuess(t *testing.T) {
	for _, c := range []struct {
		title string
		want  stuckRelease
	}{
		{"Diary of a Wimpy Kid Dog Days 2012 1080p HMAX WEB-DL DDP5 1 H 264-BLOOM", stuckRelease{Name: "Diary of a Wimpy Kid Dog Days", Year: 2012}},
		{"Fountain.of.Youth.2025.1080p.ATVP.WEB-DL.H.264-EniaHD", stuckRelease{Name: "Fountain of Youth", Year: 2025}},
		{"Blade.Runner.2049.2017.2160p.UHD.BluRay", stuckRelease{Name: "Blade Runner 2049", Year: 2017}},
		{"2012.2009.1080p.BluRay", stuckRelease{Name: "2012", Year: 2009}},
		{"The.Bear.S03E04.1080p.WEB.h264-ETHEL", stuckRelease{Name: "The Bear", TV: true, Season: 3, Episode: 4}},
		{"Silo 2023 S03E08 1080p WEB", stuckRelease{Name: "Silo", Year: 2023, TV: true, Season: 3, Episode: 8}},
		{"Severance.S02.2160p.ATVP.WEB-DL", stuckRelease{Name: "Severance", TV: true, Season: 2}},
		{"Some.Release.1080p", stuckRelease{}},
		{"Percy Jackson and the Olympians / Season: 3 / Episodes: 1-6 of 8 [2026, USA, fantasy, action, adventure, family, WEB-DL 1080p] MVO (HDRezka, Red Head",
			stuckRelease{Name: "Percy Jackson and the Olympians", TV: true, Season: 3}},
		{"Some Show Season 2 Complete 1080p WEB", stuckRelease{Name: "Some Show", TV: true, Season: 2}},
		{"The Movie [2019, 1080p]", stuckRelease{Name: "The Movie", Year: 2019}},
	} {
		if got := stuckReleaseGuess(c.title); got != c.want {
			t.Errorf("%q: got %+v, want %+v", c.title, got, c.want)
		}
	}
}

// A download Radarr or Sonarr didn't describe, including one saved before
// titles were kept, is matched on TMDB by its release name.
func TestStuckDownloadsLookUpUnknownTitlesOnTMDB(t *testing.T) {
	a, _, owner, f, id := stuckSetup(t)
	tmdb := newTMDBFixture(t, a)
	f.set(download(1, "aaa", map[string]any{"title": "The.Matrix.1999.1080p.BluRay.x264", "status": "warning", "errorMessage": "The download is stalled"}),
		download(2, "bbb", map[string]any{"title": "Nothing.Like.It.2001.1080p", "status": "warning", "errorMessage": "The download is stalled"}))
	saveStuck(t, a, owner, id, stuckBody(0, map[string]any{"strikes": 2}))
	runStuck(t, a, owner, id)
	activityExec(t, a.store, "INSERT INTO stuck_downloads_removals(app_id,download_key,title,reason,outcome,strikes,occurred_at) VALUES(?,'old','Thrones.S01E02.720p.HDTV','no_progress','would_remove',3,?)", id, utcTimestamp(time.Now()))
	v := stuckServer(t, a, owner, id)
	byTitle := map[string]map[string]any{}
	for _, item := range append(v["items"].([]any), v["removals"].([]any)...) {
		byTitle[item.(map[string]any)["title"].(string)] = item.(map[string]any)
	}
	matrix := byTitle["The.Matrix.1999.1080p.BluRay.x264"]
	if matrix["name"] != "The Matrix" || matrix["detail"] != "1999" || !strings.Contains(fmt.Sprint(matrix["poster_url"]), "poster.jpg") {
		t.Fatal("movie not matched", matrix)
	}
	if q := tmdb.query("/search/movie"); q.Get("year") == "" {
		t.Fatal("the movie search left out the year", q)
	}
	thrones := byTitle["Thrones.S01E02.720p.HDTV"]
	if thrones["name"] != "Thrones" || thrones["detail"] != "S01E02" || !strings.Contains(fmt.Sprint(thrones["poster_url"]), "thrones.jpg") {
		t.Fatal("episode not matched", thrones)
	}
	if none := byTitle["Nothing.Like.It.2001.1080p"]; none["name"] != "" || none["poster_url"] != nil {
		t.Fatal("a title TMDB doesn't know was given a match", none)
	}
	searches := tmdb.hits("/search/movie") + tmdb.hits("/search/tv")
	stuckServer(t, a, owner, id)
	if again := tmdb.hits("/search/movie") + tmdb.hits("/search/tv"); again != searches {
		t.Fatal("the list searched TMDB again instead of using the cache", searches, again)
	}
}

func TestStuckNotesSayWhy(t *testing.T) {
	now := time.Now()
	s := defaultStuckSettings()
	rec := func(extra map[string]any) arrapp.QueueRecord {
		encoded, _ := json.Marshal(download(7, "abc", extra))
		var r arrapp.QueueRecord
		json.Unmarshal(encoded, &r)
		return r
	}
	blocked := rec(map[string]any{"trackedDownloadState": "importBlocked", "trackedDownloadStatus": "warning", "statusMessages": []map[string]any{
		{"title": "Show.S03E01.mkv", "messages": []string{"Episode wasn't matched", " Episode   wasn't matched "}},
		{"title": "Show.S03E02.mkv", "messages": []string{"Not a valid video file"}},
		{"title": "Show.S03E03.mkv", "messages": []string{"A third reason"}},
	}})
	if d := stuckDecide(blocked, nil, false, s, now); d.Note != "Episode wasn't matched; Not a valid video file" {
		t.Errorf("a failed import says why, each reason once and at most two: %q", d.Note)
	}
	if d := stuckDecide(rec(map[string]any{"status": "warning", "errorMessage": "The download is stalled with no connections"}), nil, false, s, now); d.Note != "The download is stalled with no connections" {
		t.Errorf("the download client's message is used when there are no import messages: %q", d.Note)
	}
	if d := stuckDecide(rec(nil), nil, false, s, now); d.Note != "" {
		t.Errorf("a download nothing is said about has no note: %q", d.Note)
	}
	long := rec(map[string]any{"errorMessage": strings.Repeat("é", 400)})
	if d := stuckDecide(long, nil, false, s, now); len([]rune(d.Note)) != 300 {
		t.Errorf("notes are cut to 300 characters: %d", len([]rune(d.Note)))
	}
}

func TestStuckDownloadsShowWhy(t *testing.T) {
	a, _, owner, f, id := stuckSetup(t)
	f.set(
		download(1, "aaa", map[string]any{"status": "warning", "errorMessage": "The download is stalled"}),
		download(2, "bbb", map[string]any{"status": "completed", "sizeleft": 0, "trackedDownloadState": "importBlocked", "trackedDownloadStatus": "warning",
			"statusMessages": []map[string]any{{"title": "Release bbb", "messages": []string{"Episode wasn't matched"}}}}),
	)
	saveStuck(t, a, owner, id, stuckBody(0, nil))
	runStuck(t, a, owner, id)
	v := stuckServer(t, a, owner, id)
	notes := map[string]any{}
	for _, item := range v["items"].([]any) {
		notes[item.(map[string]any)["title"].(string)] = item.(map[string]any)["note"]
	}
	if notes["Release bbb"] != "Episode wasn't matched" {
		t.Fatal("a failed import keeps its reason", notes)
	}
	removals := v["removals"].([]any)
	if len(removals) != 1 || removals[0].(map[string]any)["note"] != "The download is stalled" {
		t.Fatal("a removal keeps its reason", removals)
	}
}

func TestStuckDownloadsShowWhenSeen(t *testing.T) {
	a, _, owner, f, id := stuckSetup(t)
	f.set(download(2, "bbb", map[string]any{"status": "completed", "sizeleft": 0, "trackedDownloadState": "importBlocked", "trackedDownloadStatus": "warning"}))
	saveStuck(t, a, owner, id, stuckBody(0, nil))
	runStuck(t, a, owner, id)
	items := stuckServer(t, a, owner, id)["items"].([]any)
	if len(items) != 1 {
		t.Fatal("one stuck download", items)
	}
	item := items[0].(map[string]any)
	first, _ := item["first_seen_at"].(string)
	seen, _ := item["checked_at"].(string)
	if first == "" || seen == "" || seen < first {
		t.Fatal("a stuck download says when it was first seen and last checked", item)
	}
}
