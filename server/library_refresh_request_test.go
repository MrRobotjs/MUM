package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
)

// A library synced on its own from the Libraries page waits for the libraries
// refresh worker, then reads only the chosen libraries, with episodes only
// where asked, and leaves the next scheduled refresh where it was.
func TestLibraryRefreshRunsChosenLibrariesInBackground(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	var mu sync.Mutex
	hits := map[string]int{}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits[r.URL.Path]++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/xml")
		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, `<MediaContainer friendlyName="Plex Fixture" version="1" machineIdentifier="fixture-machine"/>`)
		case "/library/sections":
			fmt.Fprint(w, `<MediaContainer><Directory key="7" title="Movies" type="movie"/><Directory key="8" title="Shows" type="show"/></MediaContainer>`)
		case "/library/sections/7/all":
			fmt.Fprint(w, `<MediaContainer offset="0" size="1" totalSize="1"><Video ratingKey="100" type="movie" title="Film"/></MediaContainer>`)
		case "/library/sections/8/all":
			fmt.Fprint(w, `<MediaContainer offset="0" size="1" totalSize="1"><Directory ratingKey="201" type="show" title="First Show"/></MediaContainer>`)
		case "/library/sections/7/collections", "/library/sections/8/collections":
			fmt.Fprint(w, `<MediaContainer offset="0" size="0" totalSize="0"/>`)
		case "/library/metadata/201/allLeaves":
			fmt.Fprint(w, `<MediaContainer offset="0" size="1" totalSize="1"><Video ratingKey="2011" type="episode" title="Pilot" grandparentRatingKey="201" parentIndex="1" index="1"/></MediaContainer>`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()
	server := createManagedServer(t, a, token, "plex", upstream.URL)
	if w := apiRequest(a, "POST", fmt.Sprintf("/api/servers/%d/sync-libraries", server), token, nil, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	// The server's own setting reads episodes; a chosen library follows the request.
	activityExec(t, s, "UPDATE server_refresh_settings SET include_episodes_and_tracks=1 WHERE server_id=?", server)
	activityExec(t, s, "UPDATE server_refresh_schedules SET next_run_at='2099-01-01T00:00:00Z' WHERE server_id=?", server)
	libraryID := func(external string) int64 {
		var id int64
		if err := s.reader.QueryRow("SELECT id FROM media_libraries WHERE server_id=? AND external_id=?", server, external).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	movies, shows := libraryID("7"), libraryID("8")
	request := func(library int64, body any) *httptest.ResponseRecorder {
		return apiRequest(a, "POST", fmt.Sprintf("/api/libraries/%d/refresh", library), token, body, nil)
	}
	run := func() {
		t.Helper()
		mu.Lock()
		clear(hits)
		mu.Unlock()
		if err := a.runDueLibraryRequest(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	queued := func() []int64 {
		t.Helper()
		w := apiRequest(a, "GET", "/api/settings/scheduled-tasks", token, nil, nil)
		var body struct {
			Data struct {
				Tasks []struct {
					Server int64   `json:"server_id"`
					Scope  string  `json:"scope"`
					Queued []int64 `json:"queued_library_ids"`
				} `json:"tasks"`
			} `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(w.Code, w.Body.String())
		}
		for _, task := range body.Data.Tasks {
			if task.Server == server && task.Scope == "libraries" {
				return task.Queued
			}
		}
		t.Fatal("no libraries task", w.Body.String())
		return nil
	}

	if w := request(movies, map[string]any{}); w.Code != 400 {
		t.Fatal("request without the choice", w.Code, w.Body.String())
	}
	if w := request(movies, map[string]any{"include_episodes_and_tracks": true}); w.Code != 400 {
		t.Fatal("episodes for a movie library", w.Code, w.Body.String())
	}
	if w := request(movies, map[string]any{"include_episodes_and_tracks": false}); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	if got := queued(); !slices.Equal(got, []int64{movies}) {
		t.Fatal("queued libraries", got)
	}

	// Only the movies: the shows and their episodes are left alone.
	run()
	if hits["/library/sections/7/all"] != 1 || hits["/library/sections/8/all"] != 0 || hits["/library/metadata/201/allLeaves"] != 0 || hits["/library/sections"] != 0 {
		t.Fatal("movies run", hits)
	}
	if got := queued(); len(got) != 0 {
		t.Fatal("request kept after its run", got)
	}
	var next, state string
	if err := s.reader.QueryRow("SELECT next_run_at,run_state FROM server_refresh_schedules WHERE server_id=? AND scope='libraries'", server).Scan(&next, &state); err != nil || next != "2099-01-01T00:00:00Z" || state != "succeeded" {
		t.Fatal("schedule after a library sync", next, state, err)
	}
	runs := refreshRunLog(t, a, token, server, "libraries")
	if len(runs) == 0 || !runLogHas(runs[0], refreshLogInformation, "Started from the Libraries page") {
		t.Fatal("library sync not described in the run log", runs)
	}

	// The shows without episodes, then asked again with them: one request
	// that reads the episodes.
	if w := request(shows, map[string]any{"include_episodes_and_tracks": false}); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request(shows, map[string]any{"include_episodes_and_tracks": true}); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	run()
	if hits["/library/sections/8/all"] != 1 || hits["/library/metadata/201/allLeaves"] != 1 || hits["/library/sections/7/all"] != 0 {
		t.Fatal("shows run", hits)
	}

	// While another refresh runs the request waits instead of running.
	activityExec(t, s, "UPDATE server_refresh_schedules SET run_state='running',claim_token='other-run',runner_id='other-runner',lease_until='2099-01-01T00:00:00Z' WHERE server_id=? AND scope='libraries'", server)
	if w := request(movies, map[string]any{"include_episodes_and_tracks": false}); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	run()
	if hits["/library/sections/7/all"] != 0 {
		t.Fatal("ran during another refresh", hits)
	}
	if got := queued(); !slices.Equal(got, []int64{movies}) {
		t.Fatal("request dropped while busy", got)
	}
	if n := countRows(t, s, `SELECT count(*) FROM audit_events WHERE action='library.refresh.request'`); n != 4 {
		t.Fatal("audited requests", n)
	}
}

// The server's Libraries page says which libraries can be synced on their
// own, and whether that sync can read episodes or tracks.
func TestServerLibrariesSayWhatEachCanSync(t *testing.T) {
	cases := map[string]struct {
		provider, kind string
		children       string
		ok             bool
	}{
		"plex shows":    {"plex", "show", "episodes", true},
		"plex music":    {"plex", "artist", "tracks", true},
		"jellyfin tv":   {"jellyfin", "tvshows", "episodes", true},
		"plex movies":   {"plex", "movie", "", false},
		"kavita comics": {"kavita", "comic", "books", true},
		"komga comics":  {"komga", "comic", "books", true},
		"podcasts":      {"audiobookshelf", "podcast", "episodes", true},
		"audiobooks":    {"audiobookshelf", "book", "", false},
		"romm platform": {"romm", "rom", "", false},
	}
	for name, c := range cases {
		got, ok := libraryChildCatalogue(c.provider, c.kind)
		if ok != c.ok || ok && got.Noun != c.children {
			t.Errorf("%s: %q %v", name, got.Noun, ok)
		}
	}
}
