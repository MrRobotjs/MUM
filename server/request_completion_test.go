package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func checkRequests(t *testing.T, a *App) int {
	t.Helper()
	n, err := a.checkRequests(t.Context(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRequestsCompleteWhenTheMovieReachesALibrary(t *testing.T) {
	a, s, _, _, id := handoffSetup(t, "radarr")
	runHandoff(t, a)
	if n := checkRequests(t, a); n != 0 {
		t.Fatal("completed before the movie arrived", n)
	}

	// A movie in a library that is switched off doesn't count.
	catalogueTitle(t, s, "movie", 603, nil)
	activityExec(t, s, "UPDATE media_libraries SET is_available=0")
	if n := checkRequests(t, a); n != 0 {
		t.Fatal("completed from an unavailable library", n)
	}
	// A pending request is left for an administrator even when its movie is there.
	activityExec(t, s, "INSERT INTO request_titles(media_type,tmdb_id,title,created_at,updated_at) VALUES('movie',604,'Reloaded','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')")
	activityExec(t, s, "INSERT INTO media_requests(title_id,media_type,requested_by,created_at,updated_at) SELECT id,'movie',(SELECT requested_by FROM media_requests LIMIT 1),'2026-01-01T00:00:00Z','2026-01-01T00:00:00Z' FROM request_titles WHERE tmdb_id=604")
	catalogueTitle(t, s, "movie", 604, nil)

	activityExec(t, s, "UPDATE media_libraries SET is_available=1")
	var revision int64
	s.reader.QueryRow("SELECT revision FROM media_requests WHERE id=?", int64(id)).Scan(&revision)
	if n := checkRequests(t, a); n != 1 {
		t.Fatal("completed", n)
	}
	if status, _ := requestStatus(t, s, id); status != "completed" {
		t.Fatal(status)
	}
	var completedAt string
	var after int64
	s.reader.QueryRow("SELECT coalesce(completed_at,''),revision FROM media_requests WHERE id=?", int64(id)).Scan(&completedAt, &after)
	if completedAt == "" || after != revision+1 {
		t.Fatal("completion not recorded", completedAt, after, revision)
	}
	if countRows(t, s, "SELECT count(*) FROM media_requests WHERE status='pending'") != 1 {
		t.Fatal("a pending request was completed")
	}
	if n := checkRequests(t, a); n != 0 {
		t.Fatal("completed twice", n)
	}
}

func TestFailedRequestsCompleteWhenTheTitleArrivesAnyway(t *testing.T) {
	a, s, _, _, id := handoffSetup(t, "radarr")
	activityExec(t, s, "UPDATE media_requests SET status='failed',failure_code=? WHERE id=?", handoffUnreachable, int64(id))
	catalogueTitle(t, s, "movie", 603, nil)
	checkRequests(t, a)
	if status, code := requestStatus(t, s, id); status != "completed" || code != "" {
		t.Fatal(status, code)
	}
}

func TestShowRequestsCompleteOnceEverySeasonIsThere(t *testing.T) {
	a, s, _, _, id := handoffSetup(t, "sonarr")
	runHandoff(t, a)
	show := catalogueTitle(t, s, "show", nil, 121361)
	episodes := func(from, to int) {
		for n := from; n <= to; n++ {
			activityExec(t, s, `INSERT INTO media_items(library_id,server_id,external_id,parent_id,title,item_type,season_number,episode_number)
			 SELECT library_id,server_id,?,external_id,'Episode','episode',1,? FROM media_items WHERE id=?`, "ep-1-"+itoa(int64(n)), n, show)
		}
	}
	// TMDB lists 10 episodes in season 1.
	episodes(1, 5)
	if n := checkRequests(t, a); n != 0 {
		t.Fatal("completed with half a season", n)
	}
	episodes(6, 10)
	if n := checkRequests(t, a); n != 1 {
		t.Fatal("not completed with the whole season", n)
	}
	if status, _ := requestStatus(t, s, id); status != "completed" {
		t.Fatal(status)
	}
}

// searchRequestSetup sends a request to Radarr or Sonarr and turns Keep
// searching on for that server. It returns the server and remote IDs.
func searchRequestSetup(t *testing.T, kind string) (*App, *Store, string, *arrLibraryFixture, float64, int64, int64) {
	t.Helper()
	a, s, owner, f, id := handoffSetup(t, kind)
	runHandoff(t, a)
	var server, remote int64
	if err := s.reader.QueryRow("SELECT app_id,remote_id FROM request_handoffs WHERE request_id=?", int64(id)).Scan(&server, &remote); err != nil {
		t.Fatal(err)
	}
	if w := apiRequest(a, "PUT", "/api/arr-apps/"+itoa(server)+"/keep-searching", owner, searchSettings(0, map[string]any{"tag_filter_exclude": []int64{}}), nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	return a, s, owner, f, id, server, remote
}

// searchRun runs Keep searching now and returns the commands it sent.
func searchRun(t *testing.T, a *App, s *Store, f *arrLibraryFixture, server int64) []map[string]any {
	t.Helper()
	activityExec(t, s, "UPDATE keep_searching_settings SET next_run_at=? WHERE app_id=?", utcTimestamp(time.Now()), server)
	before, _ := f.sent()
	if ran, err := a.runDueKeepSearching(t.Context()); err != nil || !ran {
		t.Fatal("run", ran, err)
	}
	writes, bodies := f.sent()
	commands := []map[string]any{}
	for i := len(before); i < len(writes); i++ {
		if writes[i] == "POST /api/v3/command" {
			commands = append(commands, bodies[i])
		}
	}
	return commands
}

func TestKeepSearchingSearchesRequestsFirst(t *testing.T) {
	a, s, owner, f, id, server, remote := searchRequestSetup(t, "radarr")
	f.set(func(f *arrLibraryFixture) { f.titles[remote]["isAvailable"] = true })

	// Just sent: the first search waits an hour.
	if commands := searchRun(t, a, s, f, server); len(commands) != 0 {
		t.Fatal("searched a request that was just sent", commands)
	}
	activityExec(t, s, "UPDATE request_handoffs SET sent_at=? WHERE request_id=?", utcTimestamp(time.Now().Add(-2*time.Hour)), int64(id))
	commands := searchRun(t, a, s, f, server)
	if len(commands) != 1 || commands[0]["name"] != "MoviesSearch" || commands[0]["movieIds"].([]any)[0] != float64(remote) {
		t.Fatal("request not searched", commands)
	}
	var searches int
	var last string
	s.reader.QueryRow("SELECT searches,coalesce(last_searched_at,'') FROM request_handoffs WHERE request_id=?", int64(id)).Scan(&searches, &last)
	if searches != 1 || last == "" {
		t.Fatal("search not recorded", searches, last)
	}
	if runs := fetchKeepSearchingView(t, a, owner, server)["runs"].([]any); !slices.Contains(runs[0].(map[string]any)["titles"].([]any), any("The Matrix (request)")) {
		t.Fatal("run log", runs[0])
	}
	// The next search waits six hours.
	if commands := searchRun(t, a, s, f, server); len(commands) != 0 {
		t.Fatal("searched again too soon", commands)
	}
	activityExec(t, s, "UPDATE request_handoffs SET last_searched_at=? WHERE request_id=?", utcTimestamp(time.Now().Add(-7*time.Hour)), int64(id))
	// A movie Radarr already has a file for isn't searched.
	f.set(func(f *arrLibraryFixture) { f.titles[remote]["hasFile"] = true })
	if commands := searchRun(t, a, s, f, server); len(commands) != 0 {
		t.Fatal("searched a movie with a file", commands)
	}
	// Nor one an administrator stopped monitoring.
	f.set(func(f *arrLibraryFixture) { f.titles[remote]["hasFile"], f.titles[remote]["monitored"] = false, false })
	if commands := searchRun(t, a, s, f, server); len(commands) != 0 {
		t.Fatal("searched an unmonitored movie", commands)
	}
	// Nor one removed from Radarr.
	f.set(func(f *arrLibraryFixture) { delete(f.titles, remote) })
	if commands := searchRun(t, a, s, f, server); len(commands) != 0 {
		t.Fatal("searched a removed movie", commands)
	}
	if view := fetchKeepSearchingView(t, a, owner, server)["runs"].([]any)[0].(map[string]any); view["code"] == "failed" {
		t.Fatal("a removed movie failed the run", view)
	}
}

func TestKeepSearchingSearchesRequestedSeasonsStillMissing(t *testing.T) {
	a, s, _, f, id, server, remote := searchRequestSetup(t, "sonarr")
	activityExec(t, s, "UPDATE request_handoffs SET sent_at=? WHERE request_id=?", utcTimestamp(time.Now().Add(-2*time.Hour)), int64(id))
	season := func(n, episodes, files int) map[string]any {
		return map[string]any{"seasonNumber": n, "monitored": true, "statistics": map[string]any{"episodeCount": episodes, "episodeFileCount": files}}
	}
	f.set(func(f *arrLibraryFixture) {
		// Season 1 was requested and is missing episodes; season 2 wasn't requested.
		f.titles[remote]["seasons"] = []any{season(1, 10, 4), season(2, 10, 0)}
	})
	commands := searchRun(t, a, s, f, server)
	if len(commands) != 1 || commands[0]["name"] != "SeasonSearch" || commands[0]["seasonNumber"] != float64(1) || commands[0]["seriesId"] != float64(remote) {
		t.Fatal(commands)
	}
	// A requested season with every episode on disk isn't searched, nor one
	// that hasn't aired yet.
	for name, s1 := range map[string]map[string]any{"complete": season(1, 10, 10), "unaired": season(1, 0, 0)} {
		activityExec(t, s, "UPDATE request_handoffs SET last_searched_at=? WHERE request_id=?", utcTimestamp(time.Now().Add(-7*time.Hour)), int64(id))
		f.set(func(f *arrLibraryFixture) { f.titles[remote]["seasons"] = []any{s1} })
		if commands := searchRun(t, a, s, f, server); len(commands) != 0 {
			t.Fatal("searched a season that is", name, commands)
		}
	}
}

func TestRequestsStillSearchingAfterTwoWeeksAreFlagged(t *testing.T) {
	a, s, owner, _, id, _, _ := searchRequestSetup(t, "radarr")
	view := reviewList(t, a, owner, "processing")[0].(map[string]any)
	searching, ok := view["searching"].(map[string]any)
	if !ok || searching["keep_searching"] != true || searching["still_searching"] != false || searching["searches"] != float64(0) || searching["last_searched_at"] != nil {
		t.Fatal(view["searching"])
	}
	activityExec(t, s, "UPDATE request_handoffs SET sent_at=? WHERE request_id=?", utcTimestamp(time.Now().Add(-15*24*time.Hour)), int64(id))
	activityExec(t, s, "UPDATE keep_searching_settings SET enabled=0")
	searching = reviewList(t, a, owner, "processing")[0].(map[string]any)["searching"].(map[string]any)
	if searching["still_searching"] != true || searching["keep_searching"] != false {
		t.Fatal(searching)
	}
	// Once it arrives the flag goes with the processing state.
	catalogueTitle(t, s, "movie", 603, nil)
	checkRequests(t, a)
	if view := reviewList(t, a, owner, "completed")[0].(map[string]any); view["searching"] != nil {
		t.Fatal(view["searching"])
	}
}

// requestArr is the Radarr or Sonarr status an administrator sees on a request.
func requestArr(t *testing.T, a *App, token string, id float64) any {
	t.Helper()
	for _, raw := range reviewList(t, a, token, "processing") {
		if view := raw.(map[string]any); view["id"] == id {
			return view["arr"]
		}
	}
	t.Fatal("request not listed as processing")
	return nil
}

func TestRadarrMarksRequestsReadyWithoutAMovieLibrary(t *testing.T) {
	a, s, owner, f, id, _, remote := searchRequestSetup(t, "radarr")
	checkRequests(t, a)
	if status, _ := requestStatus(t, s, id); status != "processing" {
		t.Fatal(status)
	}
	if arr := requestArr(t, a, owner, id).(map[string]any); arr["kind"] != "radarr" || arr["ready"] != false {
		t.Fatal(arr)
	}
	f.set(func(f *arrLibraryFixture) { f.titles[remote]["hasFile"] = true })
	checkRequests(t, a)
	if status, _ := requestStatus(t, s, id); status != "completed" {
		t.Fatal("a downloaded movie with no movie library to watch it in wasn't marked ready", status)
	}
	if countRows(t, s, "SELECT count(*) FROM admin_notifications WHERE notification_type='REQUEST_AVAILABLE'") != 1 {
		t.Fatal("the requester wasn't told")
	}
}

func TestMediaServerDecidesWhenItHasALibrary(t *testing.T) {
	a, s, owner, f, id, _, remote := searchRequestSetup(t, "radarr")
	catalogueTitle(t, s, "movie", 13, nil) // a movie library holding another movie
	f.set(func(f *arrLibraryFixture) { f.titles[remote]["hasFile"] = true })
	checkRequests(t, a)
	if status, _ := requestStatus(t, s, id); status != "processing" {
		t.Fatal("Radarr completed a request a media server should decide", status)
	}
	if arr := requestArr(t, a, owner, id).(map[string]any); arr["ready"] != true {
		t.Fatal("administrators don't see Radarr has it", arr)
	}
	member := apiRequest(a, "GET", "/api/requests", mustSession(t, s, id), nil, nil)
	if strings.Contains(member.Body.String(), `"arr"`) {
		t.Fatal("a member sees the Radarr status", member.Body.String())
	}
}

// mustSession signs in the person who made a request.
func mustSession(t *testing.T, s *Store, id float64) string {
	t.Helper()
	var user string
	if err := s.reader.QueryRow("SELECT requested_by FROM media_requests WHERE id=?", int64(id)).Scan(&user); err != nil {
		t.Fatal(err)
	}
	session, err := s.issueSession(t.Context(), user, false)
	if err != nil {
		t.Fatal(err)
	}
	return session.Access
}

func TestSonarrMarksShowsReadyWhenEveryRequestedSeasonHasFiles(t *testing.T) {
	a, s, _, f, id, _, remote := searchRequestSetup(t, "sonarr")
	rows, err := s.reader.Query("SELECT season_number FROM media_request_seasons WHERE request_id=?", int64(id))
	if err != nil {
		t.Fatal(err)
	}
	var requested []int
	for rows.Next() {
		var n int
		rows.Scan(&n)
		requested = append(requested, n)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()
	seasons := func(missing int) []any {
		out := []any{map[string]any{"seasonNumber": 99, "monitored": true, "statistics": map[string]any{"episodeCount": 10, "episodeFileCount": 0}}}
		for _, n := range requested {
			files := 10
			if n == missing {
				files = 3
			}
			out = append(out, map[string]any{"seasonNumber": n, "monitored": true, "statistics": map[string]any{"episodeCount": 10, "episodeFileCount": files}})
		}
		return out
	}
	f.set(func(f *arrLibraryFixture) { f.titles[remote]["seasons"] = seasons(requested[0]) })
	checkRequests(t, a)
	if status, _ := requestStatus(t, s, id); status != "processing" {
		t.Fatal("a show missing a requested season was marked ready", status)
	}
	// Every requested season on disk; an unrequested one doesn't matter.
	f.set(func(f *arrLibraryFixture) { f.titles[remote]["seasons"] = seasons(-1) })
	checkRequests(t, a)
	if status, _ := requestStatus(t, s, id); status != "completed" {
		t.Fatal(status)
	}
}

func TestArrCheckLeavesRequestsAloneWhenUnreachable(t *testing.T) {
	a, s, owner, f, id, _, remote := searchRequestSetup(t, "radarr")
	f.set(func(f *arrLibraryFixture) { f.titles[remote]["hasFile"] = true })
	checkRequests(t, a)
	// Radarr reported it; then the title is removed there: the record is cleared.
	f.set(func(f *arrLibraryFixture) { delete(f.titles, remote) })
	activityExec(t, s, "UPDATE media_requests SET status='processing',completed_at=NULL")
	activityExec(t, s, "UPDATE request_handoffs SET arr_ready_at=NULL")
	checkRequests(t, a)
	if status, code := requestStatus(t, s, id); status != "processing" || code != "" {
		t.Fatal("a title gone from Radarr changed the request", status, code)
	}
	f.Close()
	checkRequests(t, a)
	if status, _ := requestStatus(t, s, id); status != "processing" {
		t.Fatal(status)
	}
	if arr := requestArr(t, a, owner, id).(map[string]any); arr["ready"] != false {
		t.Fatal(arr)
	}
}

func TestSilentRadarrDoesNotHoldUpCompletion(t *testing.T) {
	a, s, _, _, id := handoffSetup(t, "radarr")
	runHandoff(t, a)
	// A second sent movie on the same Radarr.
	activityExec(t, s, "INSERT INTO request_titles(media_type,tmdb_id,title,created_at,updated_at) VALUES('movie',604,'Reloaded','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')")
	activityExec(t, s, "INSERT INTO media_requests(title_id,media_type,requested_by,status,created_at,updated_at) SELECT id,'movie',(SELECT requested_by FROM media_requests LIMIT 1),'processing','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z' FROM request_titles WHERE tmdb_id=604")
	activityExec(t, s, `INSERT INTO request_handoffs(request_id,kind,app_id,stage,remote_id,created_at,updated_at)
	 SELECT r.id,'radarr',(SELECT app_id FROM request_handoffs LIMIT 1),'done',999,'2026-01-01T00:00:00Z','2026-01-01T00:00:00Z' FROM media_requests r JOIN request_titles t ON t.id=r.title_id WHERE t.tmdb_id=604`)
	// Radarr stops answering: requests hang instead of being refused.
	var hits atomic.Int32
	silent := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		<-r.Context().Done()
	}))
	t.Cleanup(silent.Close)
	activityExec(t, s, "UPDATE arr_apps SET url=?", silent.URL)
	catalogueTitle(t, s, "movie", 603, nil)

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if _, err := a.checkRequests(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	if status, _ := requestStatus(t, s, id); status != "completed" {
		t.Fatal("a silent Radarr kept a movie in a library from completing", status)
	}
	if n := hits.Load(); n != 1 {
		t.Fatal("kept asking a Radarr that didn't answer", n)
	}
}
