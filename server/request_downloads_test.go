package main

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// queueRecord is one download in a Radarr or Sonarr queue.
func queueRecord(extra map[string]any) map[string]any {
	r := map[string]any{"id": 1, "title": "Release", "size": 1000, "sizeleft": 250, "status": "downloading", "trackedDownloadStatus": "ok",
		"trackedDownloadState": "downloading", "downloadId": "download-id-secret", "protocol": "torrent", "estimatedCompletionTime": "2026-12-10T13:00:00Z"}
	maps.Copy(r, extra)
	return r
}

func refreshDownloads(t *testing.T, a *App) {
	t.Helper()
	if err := a.refreshRequestDownloads(t.Context(), time.Now()); err != nil {
		t.Fatal(err)
	}
}

// requestDownload returns a request's download as administrators and the
// person who asked see it.
func requestDownload(t *testing.T, a *App, s *Store, token string, id float64) (any, any) {
	t.Helper()
	var admin any = "missing"
	for _, raw := range reviewList(t, a, token, "all") {
		if view := raw.(map[string]any); view["id"] == id {
			admin = view["download"]
		}
	}
	var mine any = "missing"
	for _, raw := range responseData(t, apiRequest(a, "GET", "/api/requests", mustSession(t, s, id), nil, nil))["requests"].([]any) {
		if view := raw.(map[string]any); view["id"] == id {
			mine = view["download"]
		}
	}
	return admin, mine
}

func TestRadarrDownloadProgressShowsOnTheRequest(t *testing.T) {
	a, s, owner, f, id, _, remote := searchRequestSetup(t, "radarr")
	f.set(func(f *arrLibraryFixture) {
		f.queue = []map[string]any{queueRecord(map[string]any{"movieId": remote}), queueRecord(map[string]any{"id": 2, "movieId": remote + 50, "sizeleft": 0, "downloadId": "other"})}
	})
	refreshDownloads(t, a)
	admin, mine := requestDownload(t, a, s, owner, id)
	want := map[string]any{"percent": float64(75), "state": "downloading", "eta": "2026-12-10T13:00:00Z", "downloads": float64(1)}
	for _, got := range []any{admin, mine} {
		d, ok := got.(map[string]any)
		if !ok || len(d) != len(want) {
			t.Fatal(got)
		}
		for k, v := range want {
			if d[k] != v {
				t.Fatal(k, d)
			}
		}
	}
	if raw := apiRequest(a, "GET", "/api/requests", mustSession(t, s, id), nil, nil).Body.String(); strings.Contains(raw, "Release") || strings.Contains(raw, "download-id-secret") {
		t.Fatal("release names or download IDs reach the requester", raw)
	}

	// Gone from the queue: the progress goes with it.
	f.set(func(f *arrLibraryFixture) { f.queue = nil })
	refreshDownloads(t, a)
	if admin, _ := requestDownload(t, a, s, owner, id); admin != nil {
		t.Fatal(admin)
	}
}

func TestSonarrDownloadProgressCountsRequestedSeasonsOnce(t *testing.T) {
	a, s, owner, f, id, _, remote := searchRequestSetup(t, "sonarr")
	f.set(func(f *arrLibraryFixture) {
		f.queue = []map[string]any{
			// A season pack is listed once per episode with the same download.
			queueRecord(map[string]any{"id": 1, "seriesId": remote, "seasonNumber": 1, "episodeId": 11, "downloadId": "pack", "size": 4000, "sizeleft": 1000}),
			queueRecord(map[string]any{"id": 2, "seriesId": remote, "seasonNumber": 1, "episodeId": 12, "downloadId": "pack", "size": 4000, "sizeleft": 1000}),
			queueRecord(map[string]any{"id": 3, "seriesId": remote, "seasonNumber": 1, "episodeId": 13, "downloadId": "single", "size": 1000, "sizeleft": 1000,
				"status": "queued", "estimatedCompletionTime": "2026-12-10T15:00:00Z"}),
			// A season nobody asked for.
			queueRecord(map[string]any{"id": 4, "seriesId": remote, "seasonNumber": 9, "episodeId": 91, "downloadId": "extra", "size": 9000, "sizeleft": 9000}),
		}
	})
	refreshDownloads(t, a)
	admin, _ := requestDownload(t, a, s, owner, id)
	d, ok := admin.(map[string]any)
	if !ok || d["percent"] != float64(60) || d["downloads"] != float64(2) || d["state"] != "downloading" || d["eta"] != "2026-12-10T15:00:00Z" {
		t.Fatal(admin)
	}
}

func TestDownloadStates(t *testing.T) {
	cases := []struct {
		name    string
		records []map[string]any
		want    string
	}{
		{"waiting in the client", []map[string]any{queueRecord(map[string]any{"status": "queued"})}, "queued"},
		{"stalled", []map[string]any{queueRecord(map[string]any{"status": "warning", "errorMessage": "The download is stalled"})}, "stalled"},
		{"waiting for import", []map[string]any{queueRecord(map[string]any{"status": "completed", "trackedDownloadState": "importPending", "sizeleft": 0})}, "importing"},
		{"import blocked", []map[string]any{queueRecord(map[string]any{"status": "completed", "trackedDownloadState": "importBlocked", "trackedDownloadStatus": "warning", "sizeleft": 0})}, "import_failed"},
		{"any one downloading wins", []map[string]any{queueRecord(map[string]any{"status": "queued", "downloadId": "a"}), queueRecord(map[string]any{"downloadId": "b"})}, "downloading"},
	}
	for _, c := range cases {
		a, s, owner, f, id, _, remote := searchRequestSetup(t, "radarr")
		for _, r := range c.records {
			r["movieId"] = remote
		}
		f.set(func(f *arrLibraryFixture) { f.queue = c.records })
		refreshDownloads(t, a)
		admin, _ := requestDownload(t, a, s, owner, id)
		if d, ok := admin.(map[string]any); !ok || d["state"] != c.want {
			t.Errorf("%s: %v", c.name, admin)
		}
	}
}

func TestDownloadProgressSurvivesAnUnreachableServerButNotForLong(t *testing.T) {
	a, s, owner, f, id, _, remote := searchRequestSetup(t, "radarr")
	f.set(func(f *arrLibraryFixture) { f.queue = []map[string]any{queueRecord(map[string]any{"movieId": remote})} })
	refreshDownloads(t, a)
	f.Close()
	refreshDownloads(t, a)
	if admin, _ := requestDownload(t, a, s, owner, id); admin == nil {
		t.Fatal("an unreachable Radarr cleared what it last said")
	}
	activityExec(t, s, "UPDATE request_downloads SET seen_at=?", utcTimestamp(time.Now().Add(-10*time.Minute)))
	if admin, _ := requestDownload(t, a, s, owner, id); admin != nil {
		t.Fatal("progress Radarr hasn't confirmed lately is still shown", admin)
	}
}

func TestDownloadProgressOnlyForSentRequests(t *testing.T) {
	a, s, owner, f, id, _, remote := searchRequestSetup(t, "radarr")
	f.set(func(f *arrLibraryFixture) { f.queue = []map[string]any{queueRecord(map[string]any{"movieId": remote})} })
	refreshDownloads(t, a)
	activityExec(t, s, "UPDATE media_requests SET status='completed' WHERE id=?", int64(id))
	if admin, _ := requestDownload(t, a, s, owner, id); admin != nil {
		t.Fatal("a completed request still shows a download", admin)
	}
	refreshDownloads(t, a)
	if n := countRows(t, s, "SELECT count(*) FROM request_downloads"); n != 0 {
		t.Fatal("progress kept for a request that's no longer sent", n)
	}
}

// The same stage shows on Discover, in the requester's list and in the review
// list, and picks the review list's requests by stage.
func TestDownloadStageIsTheSameEverywhere(t *testing.T) {
	a, s, owner, f, id, _, remote := searchRequestSetup(t, "radarr")
	member := mustSession(t, s, id)
	expect := func(why string, stage any, status string) {
		t.Helper()
		state := search(t, a, member, "matrix")["results"].([]any)[0].(map[string]any)["request"].(map[string]any)
		if state["download_stage"] != stage {
			t.Fatal(why, "on Discover", state)
		}
		if mine := myRequests(t, a, member)[0].(map[string]any); mine["download_stage"] != stage {
			t.Fatal(why, "in My requests", mine["download_stage"])
		}
		for _, filter := range []string{"searching", "downloading", "downloaded"} {
			list := reviewList(t, a, owner, filter)
			if (len(list) == 1) != (filter == status) {
				t.Fatal(why, filter, list)
			}
			if len(list) == 1 && (list[0].(map[string]any)["id"] != id || list[0].(map[string]any)["download_stage"] != stage) {
				t.Fatal(why, list)
			}
		}
	}
	expect("nothing found yet", nil, "searching")
	f.set(func(f *arrLibraryFixture) { f.queue = []map[string]any{queueRecord(map[string]any{"movieId": remote})} })
	refreshDownloads(t, a)
	expect("in the queue", "downloading", "downloading")
	activityExec(t, s, "UPDATE request_handoffs SET arr_ready_at=?", utcTimestamp(time.Now()))
	expect("one file there, another downloading", "downloading", "downloading")
	activityExec(t, s, "UPDATE request_downloads SET seen_at=?", utcTimestamp(time.Now().Add(-10*time.Minute)))
	expect("the files are there", "downloaded", "downloaded")
	activityExec(t, s, "UPDATE request_handoffs SET arr_ready_at=NULL")
	expect("an old reading", nil, "searching")
	activityExec(t, s, "UPDATE media_requests SET status='pending'")
	expect("pending", nil, "")
}

func TestRequestStateFollowsItsFurthestRequest(t *testing.T) {
	var state *discoverRequestState
	state = state.add("pending", "", false, false, 2)
	state = state.add("processing", "", true, false, 1)
	state = state.add("processing", "downloading", false, false, 3)
	state = state.add("processing", "downloaded", false, true, 3)
	if state.Status != "processing" || state.DownloadStage == nil || *state.DownloadStage != "downloading" || !state.Mine || !state.Following || !slices.Equal(state.Seasons, []int{1, 2, 3}) {
		t.Fatal(state)
	}
	stages := []string{}
	for _, season := range state.SeasonStates {
		stage := ""
		if season.DownloadStage != nil {
			stage = *season.DownloadStage
		}
		stages = append(stages, strconv.Itoa(season.Number)+" "+season.Status+" "+stage)
	}
	if !slices.Equal(stages, []string{"1 processing ", "2 pending ", "3 processing downloading"}) {
		t.Fatal(stages)
	}
}
