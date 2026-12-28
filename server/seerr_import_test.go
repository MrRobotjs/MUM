package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// seerrFixture answers like Seerr with the lists it is given.
type seerrFixture struct {
	*httptest.Server
	mu    sync.Mutex
	lists map[string][]string
	whole map[string]string
	hold  chan struct{} // when set, a page of requests waits for it
}

func (f *seerrFixture) set(path string, entries ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lists[path] = entries
}

func newSeerrFixture(t *testing.T) *seerrFixture {
	t.Helper()
	f := &seerrFixture{lists: map[string][]string{"/user": {
		`{"id":1,"displayName":"boss","userType":1,"plexId":1000}`,
		`{"id":2,"displayName":"Sam","userType":3,"jellyfinUserId":"AB-CD"}`,
		`{"id":3,"displayName":"member","userType":2}`,
		`{"id":4,"displayName":"Stranger","userType":1,"plexId":4000}`,
	}, "/request": nil, "/issue": nil, "/blocklist": nil}, whole: map[string]string{}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error("Seerr was changed:", r.Method, r.URL.Path)
		}
		path := strings.TrimPrefix(r.URL.Path, "/api/v1")
		if path == "/status" {
			w.Write([]byte(`{"version":"3.0.1"}`))
			return
		}
		if r.Header.Get("X-Api-Key") != "right" {
			w.WriteHeader(403)
			return
		}
		f.mu.Lock()
		list, ok := f.lists[path]
		whole, hold := f.whole[path], f.hold
		f.mu.Unlock()
		if path == "/request" && hold != nil {
			select {
			case <-hold:
			case <-r.Context().Done():
				return
			}
		}
		switch {
		case whole != "":
			w.Write([]byte(whole))
		case !ok:
			w.WriteHeader(404)
		default:
			fmt.Fprintf(w, `{"pageInfo":{"results":%d},"results":[%s]}`, len(list), strings.Join(list, ","))
		}
	}))
	t.Cleanup(f.Close)
	return f
}

func seerrMovie(id, by, status, media int, created string, tmdb int) string {
	return fmt.Sprintf(`{"id":%d,"type":"movie","status":%d,"media":{"tmdbId":%d,"status":%d},"requestedBy":{"id":%d},"modifiedBy":{"id":1},"createdAt":"%s","updatedAt":"2024-01-02T00:00:00.000Z"}`, id, status, tmdb, media, by, created)
}

func seerrShow(id, by, status int, created string, seasons ...int) string {
	var list []string
	for _, n := range seasons {
		list = append(list, fmt.Sprintf(`{"seasonNumber":%d}`, n))
	}
	return fmt.Sprintf(`{"id":%d,"type":"tv","status":%d,"media":{"tmdbId":1399,"tvdbId":121361,"status":3},"requestedBy":{"id":%d},"createdAt":"%s","updatedAt":"%s","seasons":[%s]}`, id, status, by, created, created, strings.Join(list, ","))
}

const seerrImportPath = "/api/admin-requests/seerr-import"

// seerrSetup has the owner linked to Plex account 1000, as the owner of a
// server, and sam to a Jellyfin account.
func seerrSetup(t *testing.T) (*App, *Store, string, *seerrFixture, string, string) {
	t.Helper()
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	_, sam := requestMember(t, a, s, owner, "someone", "request_movies", "request_series")
	catalogueTitle(t, s, "movie", 999, nil)
	principal, _ := s.Authenticate(t.Context(), owner)
	activityExec(t, s, "INSERT INTO media_servers(server_nickname,service_type,url,api_key,is_active) VALUES('Jelly','jellyfin','http://127.0.0.1:2','fixture-secret',1)")
	account := func(uuid, server, external, alternative, user string) {
		activityExec(t, s, "INSERT INTO identities(uuid,kind) VALUES(?,'service')", uuid)
		activityExec(t, s, `INSERT INTO service_accounts(uuid,server_id,external_user_id,external_account_id,created_at,updated_at)
		 SELECT ?,id,?,nullif(?,''),'2026-01-01','2026-01-01' FROM media_servers WHERE server_nickname=?`, uuid, external, alternative, server)
		activityExec(t, s, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'owner','2026-01-01')", user, uuid)
	}
	account("svc-plex", "Plex Home", plexOwnerAccountID, "1000", principal.UUID)
	account("svc-jelly", "Jelly", "abcd", "", sam)
	return a, s, owner, newSeerrFixture(t), principal.UUID, sam
}

func seerrState(t *testing.T, a *App, token string) map[string]any {
	t.Helper()
	return responseData(t, apiRequest(a, "GET", seerrImportPath, token, nil, nil))
}

func waitSeerr(t *testing.T, a *App, token, while string) map[string]any {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if got := seerrState(t, a, token); got["state"] != while {
			return got
		}
	}
	t.Fatal("still " + while)
	return nil
}

func checkSeerr(t *testing.T, a *App, token string, f *seerrFixture) map[string]any {
	t.Helper()
	if w := apiRequest(a, "POST", seerrImportPath+"/check", token, map[string]any{"address": f.URL + "/", "api_key": " right "}, nil); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	return waitSeerr(t, a, token, "reading")
}

func importSeerr(t *testing.T, a *App, token string) map[string]any {
	t.Helper()
	if w := apiRequest(a, "POST", seerrImportPath+"/start", token, map[string]any{"requests": true, "issues": true, "blocked_titles": true}, nil); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	got := waitSeerr(t, a, token, "importing")
	if got["state"] != "none" {
		t.Fatal(got)
	}
	return got["last_import"].(map[string]any)
}

func wantCounts(t *testing.T, got any, want map[string]float64) {
	t.Helper()
	for key, n := range want {
		if got.(map[string]any)[key] != n {
			t.Fatalf("%s is not %v in %v", key, n, got)
		}
	}
}

func TestSeerrRequestsKeepTheirPersonDateAndStatus(t *testing.T) {
	a, s, owner, f, ownerID, sam := seerrSetup(t)
	seerrBatch = 2
	t.Cleanup(func() { seerrBatch = 50 })
	catalogueTitle(t, s, "movie", 10378, nil)
	f.set("/request",
		seerrMovie(5, 2, 1, 2, "2023-05-01T10:00:00.000Z", 603),
		seerrMovie(4, 1, 2, 3, "2023-04-01T10:00:00.000Z", 10378), // in a library, though Seerr doesn't say so
		seerrMovie(3, 2, 3, 1, "2023-03-01T10:00:00.000Z", 603),
		seerrShow(2, 2, 5, "2023-02-01T10:00:00.000Z", 1, 2),
		seerrMovie(1, 4, 1, 2, "2023-01-01T10:00:00.000Z", 603),
		seerrMovie(6, 3, 1, 2, "2023-01-02T10:00:00.000Z", 603), // has the name of a MUM account only
		seerrMovie(7, 2, 5, 5, "2023-01-03T10:00:00.000Z", 77777),
	)
	f.whole["/issue/1"] = `{"id":1,"comments":[{"id":1,"user":{"id":2},"message":"No sound\nSince the update","createdAt":"2023-06-01T10:00:00Z"},{"id":2,"user":{"id":4},"message":"Same here","createdAt":"2023-06-02T10:00:00Z"},{"id":3,"user":{"id":1},"message":"Done","createdAt":"2023-06-03T10:00:00Z"}]}`
	f.set("/issue",
		`{"id":1,"issueType":2,"status":2,"problemSeason":1,"problemEpisode":2,"media":{"tmdbId":1399,"mediaType":"tv"},"createdBy":{"id":2},"modifiedBy":{"id":1},"comments":[{},{},{}],"createdAt":"2023-06-01T10:00:00Z","updatedAt":"2023-06-04T10:00:00Z"}`,
		`{"id":2,"issueType":1,"status":1,"problemSeason":0,"problemEpisode":0,"media":{"tmdbId":603,"mediaType":"movie"},"createdBy":{"id":4},"comments":[],"createdAt":"2023-06-01T10:00:00Z","updatedAt":"2023-06-01T10:00:00Z"}`)
	f.set("/blocklist", `{"tmdbId":60999,"mediaType":"movie","user":{"id":1},"createdAt":"2023-07-01T10:00:00Z"}`, `{"tmdbId":603,"mediaType":"movie","user":{"id":1},"createdAt":"2023-07-02T10:00:00Z"}`)

	got := checkSeerr(t, a, owner, f)
	if got["state"] != "ready" || got["error_code"] != nil || got["last_import"] != nil {
		t.Fatal(got)
	}
	summary := got["summary"].(map[string]any)
	wantCounts(t, summary["requests"], map[string]float64{"found": 7, "new": 4, "already": 0, "unlisted": 1, "available": 2, "pending": 1, "declined": 1, "failed": 0, "approved": 0})
	wantCounts(t, summary["issues"], map[string]float64{"found": 2, "new": 1, "open": 0, "fixed": 1})
	wantCounts(t, summary["blocked_titles"], map[string]float64{"found": 2, "new": 1, "unlisted": 1})
	wantCounts(t, summary, map[string]float64{"people": 4})
	people := summary["skipped_people"].([]any)
	if len(people) != 2 || people[0].(map[string]any)["name"] != "Stranger" || people[0].(map[string]any)["reason"] != "plex" || people[1].(map[string]any)["reason"] != "seerr_only" {
		t.Fatal(people)
	}
	if summary["oldest_request"] != "2023-01-01T10:00:00.000000000Z" || countRows(t, s, "SELECT count(*) FROM media_requests") != 0 {
		t.Fatal("a check imports nothing", summary)
	}
	notices := countRows(t, s, "SELECT count(*) FROM admin_notifications")
	wantCounts(t, importSeerr(t, a, owner), map[string]float64{"requests": 4, "issues": 1, "blocked_titles": 1, "people_skipped": 2})

	var list []string
	rows, err := s.reader.Query("SELECT r.id||' '||t.tmdb_id||' '||r.status||' '||(r.requested_by=?)||' '||r.created_at||' '||(coalesce(r.decided_by,'')=?)||' '||(SELECT count(*) FROM media_request_seasons x WHERE x.request_id=r.id) FROM media_requests r JOIN request_titles t ON t.id=r.title_id ORDER BY r.id", sam, ownerID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var line string
		rows.Scan(&line)
		list = append(list, line)
	}
	want := []string{"1 1399 completed 1 2023-02-01T10:00:00.000000000Z 0 2", "2 603 declined 1 2023-03-01T10:00:00.000000000Z 1 0", "3 10378 completed 0 2023-04-01T10:00:00.000000000Z 1 0", "4 603 pending 1 2023-05-01T10:00:00.000000000Z 0 0"}
	if strings.Join(list, "|") != strings.Join(want, "|") {
		t.Fatal(list)
	}
	if countRows(t, s, "SELECT count(*) FROM media_requests WHERE (status='completed')=(completed_at IS NOT NULL)") != 4 {
		t.Fatal("when they were completed")
	}

	issue := issueThread(t, a, owner, 1)
	about := issue["issue"].(map[string]any)
	if about["subject"] != "No sound" || about["status"] != "fixed" || about["kind"] != "audio" || about["visibility"] != "private" || about["season"] != float64(1) || about["episode"] != float64(2) || about["reporter"] != "someone" {
		t.Fatal(about)
	}
	posts := issue["posts"].([]any)
	if len(posts) != 4 || posts[0].(map[string]any)["body"] != "No sound\nSince the update" || posts[1].(map[string]any)["author"] != nil || posts[3].(map[string]any)["kind"] != "fixed" {
		t.Fatal(posts)
	}
	if countRows(t, s, "SELECT count(*) FROM request_blocklist WHERE blocked_by=? AND created_at='2023-07-02T10:00:00.000000000Z'", ownerID) != 1 {
		t.Fatal("blocked titles")
	}
	// Nobody hears of it, now or when MUM looks at the libraries next.
	checkRequests(t, a)
	if countRows(t, s, "SELECT count(*) FROM admin_notifications") != notices || countRows(t, s, "SELECT count(*) FROM request_handoffs") != 0 {
		t.Fatal("an import has no side effects")
	}
	if countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='request.seerr_import'") != 1 {
		t.Fatal("not audited")
	}

	// A second import adds only what is new, and doesn't bring back what was deleted.
	activityExec(t, s, "DELETE FROM media_requests WHERE id=2")
	activityExec(t, s, "DELETE FROM media_issues")
	f.set("/request", append(f.lists["/request"], seerrShow(8, 2, 1, "2023-08-01T10:00:00.000Z", 3))...)
	summary = checkSeerr(t, a, owner, f)["summary"].(map[string]any)
	wantCounts(t, summary["requests"], map[string]float64{"found": 8, "new": 1, "already": 4})
	wantCounts(t, summary["issues"], map[string]float64{"new": 0, "already": 1})
	wantCounts(t, summary["blocked_titles"], map[string]float64{"new": 0, "already": 1})
	wantCounts(t, importSeerr(t, a, owner), map[string]float64{"requests": 1, "issues": 0, "blocked_titles": 0})
	if err := s.CheckIntegrity(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestSeerrImportKeepsWhatMUMHas(t *testing.T) {
	a, s, owner, f, _, sam := seerrSetup(t)
	session, _ := s.issueSession(t.Context(), sam, false)
	if w := request(a, session.Access, map[string]any{"media_type": "tv", "tmdb_id": 1399, "seasons": []int{1}}); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request(a, session.Access, movieRequest); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	f.set("/request",
		seerrMovie(1, 1, 1, 2, "2023-01-01T10:00:00.000Z", 603), // open in MUM, from someone else
		seerrMovie(2, 2, 3, 2, "2023-01-02T10:00:00.000Z", 603), // sam's own
		seerrShow(3, 1, 1, "2023-01-03T10:00:00.000Z", 1, 2),    // season 1 is open in MUM
		seerrShow(4, 1, 1, "2023-01-04T10:00:00.000Z", 2),       // the same as the one before
		seerrMovie(5, 1, 3, 2, "2023-01-05T10:00:00.000Z", 603), // decided, so it's history
	)
	summary := checkSeerr(t, a, owner, f)["summary"].(map[string]any)
	wantCounts(t, summary["requests"], map[string]float64{"new": 2, "already": 3, "pending": 1, "declined": 1})
	wantCounts(t, importSeerr(t, a, owner), map[string]float64{"requests": 2})
	if countRows(t, s, "SELECT count(*) FROM media_request_seasons WHERE request_id=3") != 1 || countRows(t, s, "SELECT count(*) FROM media_requests WHERE id<3 AND requested_by=? AND status='pending'", sam) != 2 {
		t.Fatal("MUM's requests changed")
	}
}

func TestApprovedSeerrRequestsAreFollowedInTheArrApp(t *testing.T) {
	a, s, owner, f, _, _ := seerrSetup(t)
	arr := newArrLibraryFixture(t, "Radarr")
	activityExec(t, s, "UPDATE arr_apps SET url=?,api_key=? WHERE kind='radarr'", arr.URL, arrFixtureKey)
	activityExec(t, s, "UPDATE arr_apps SET enabled=0 WHERE kind='sonarr'")
	arr.titles[100] = map[string]any{"id": float64(100), "tmdbId": float64(603), "title": "The Matrix", "monitored": true, "hasFile": false}
	f.set("/request",
		seerrMovie(1, 1, 2, 3, "2023-01-01T10:00:00.000Z", 603),
		seerrMovie(2, 1, 2, 3, "2023-01-02T10:00:00.000Z", 10378),
		seerrShow(3, 1, 2, "2023-01-03T10:00:00.000Z", 1))
	summary := checkSeerr(t, a, owner, f)["summary"].(map[string]any)
	wantCounts(t, summary["requests"], map[string]float64{"new": 3, "approved": 1, "failed": 2})
	importSeerr(t, a, owner)
	if writes, _ := arr.sent(); len(writes) != 0 {
		t.Fatal("the Arr app was changed", writes)
	}
	if ran := runHandoff(t, a); ran {
		t.Fatal("something was sent to the Arr app")
	}
	for id, want := range map[float64][2]string{1: {"processing", ""}, 2: {"failed", handoffNotInApp}, 3: {"failed", handoffNoApp}} {
		if status, code := requestStatus(t, s, id); status != want[0] || code != want[1] {
			t.Fatal(id, status, code)
		}
	}
	if failure := reviewList(t, a, owner, "failed")[1].(map[string]any)["failure"]; failure != handoffFailureText[handoffNotInApp] {
		t.Fatal(failure)
	}
	checkRequests(t, a)
	if status, _ := requestStatus(t, s, 1); status != "processing" {
		t.Fatal(status)
	}
	// An app that doesn't answer isn't the same as one without the title.
	arr.Close()
	f.set("/request", seerrMovie(9, 1, 4, 3, "2023-01-09T10:00:00.000Z", 10378))
	checkSeerr(t, a, owner, f)
	importSeerr(t, a, owner)
	if status, code := requestStatus(t, s, 4); status != "failed" || code != handoffUnreachable {
		t.Fatal(status, code)
	}
}

func TestSeerrImportIsForAdministratorsAndOneAtATime(t *testing.T) {
	a, s, owner, f, _, sam := seerrSetup(t)
	session, _ := s.issueSession(t.Context(), sam, false)
	connection := map[string]any{"address": f.URL, "api_key": "right"}
	all := map[string]any{"requests": true, "issues": true, "blocked_titles": true}
	for _, call := range []struct {
		method, path string
		body         map[string]any
	}{{"GET", "", nil}, {"DELETE", "", nil}, {"POST", "/check", connection}, {"POST", "/start", all}} {
		if w := apiRequest(a, call.method, seerrImportPath+call.path, session.Access, call.body, nil); w.Code != 403 {
			t.Fatal(call, w.Code)
		}
	}
	post := func(path string, body map[string]any, status int, code string) {
		t.Helper()
		if w := apiRequest(a, "POST", seerrImportPath+path, owner, body, nil); w.Code != status || !strings.Contains(w.Body.String(), code) {
			t.Fatal(path, w.Code, w.Body.String())
		}
	}
	post("/check", map[string]any{"address": "seerr", "api_key": "right"}, 400, "INVALID_SEERR")
	post("/start", all, 409, "SEERR_NOT_CHECKED")
	post("/start", map[string]any{}, 400, "NOTHING_CHOSEN")

	post("/check", map[string]any{"address": f.URL, "api_key": "wrong"}, 202, "reading")
	if got := waitSeerr(t, a, owner, "reading"); got["state"] != "failed" || got["error_code"] != "key_refused" {
		t.Fatal(got)
	}
	f.mu.Lock()
	f.hold = make(chan struct{})
	f.mu.Unlock()
	post("/check", connection, 202, "progress")
	post("/check", connection, 409, "SEERR_BUSY")
	post("/start", all, 409, "SEERR_NOT_CHECKED")
	if w := apiRequest(a, "DELETE", seerrImportPath, owner, nil, nil); w.Code != 200 || responseData(t, w)["state"] != "none" {
		t.Fatal(w.Code, w.Body.String())
	}
	close(f.hold)
	f.mu.Lock()
	f.hold = nil
	f.mu.Unlock()

	// Only what is chosen comes in.
	f.set("/request", seerrMovie(1, 1, 1, 2, "2023-01-01T10:00:00.000Z", 603))
	f.set("/blocklist", `{"tmdbId":10378,"mediaType":"movie","createdAt":"2023-07-01T10:00:00Z"}`)
	checkSeerr(t, a, owner, f)
	post("/start", map[string]any{"blocked_titles": true}, 202, "importing")
	wantCounts(t, waitSeerr(t, a, owner, "importing")["last_import"], map[string]float64{"requests": 0, "blocked_titles": 1})

	// A title nobody can describe stops the check instead of being left out quietly.
	activityExec(t, s, "UPDATE arr_apps SET enabled=0")
	old := seerrTitleWait
	seerrTitleWait = time.Millisecond
	t.Cleanup(func() { seerrTitleWait = old })
	a.tmdb.base = "http://127.0.0.1:1"
	f.set("/request", seerrMovie(2, 1, 1, 2, "2023-01-01T10:00:00.000Z", 60999))
	if got := checkSeerr(t, a, owner, f); got["error_code"] != "titles_unavailable" {
		t.Fatal(got)
	}
}

func TestListsGoByWhenEntriesWereMade(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	_, member := requestMember(t, a, s, owner, "member")
	// 30 made in MUM, then 30 older ones brought in with higher numbers.
	for n := 1; n <= 60; n++ {
		made := fmt.Sprintf("2025-01-01T10:%02d:00.000000000Z", n%60)
		if n > 30 {
			made = fmt.Sprintf("2023-01-01T10:%02d:00.000000000Z", n%60)
		}
		activityExec(t, s, "INSERT INTO request_titles(id,media_type,tmdb_id,title,created_at,updated_at) VALUES(?,'movie',?,'Item',?,?)", n, n, made, made)
		activityExec(t, s, "INSERT INTO media_requests(id,title_id,media_type,requested_by,created_at,updated_at) VALUES(?,?,'movie',?,?,?)", n, n, member, made, made)
		activityExec(t, s, "INSERT INTO media_issues(id,subject,title_id,reported_by,kind,created_at,updated_at) VALUES(?,'Issue',?,?,'video',?,?)", n, n, member, made, made)
	}
	for _, list := range []struct{ path, name string }{{"/api/admin-requests?status=all", "requests"}, {"/api/issues?scope=all", "issues"}} {
		for _, sort := range []string{"newest", "oldest"} {
			var last string
			seen := map[float64]bool{}
			for cursor := ""; ; {
				page := responseData(t, apiRequest(a, "GET", list.path+"&sort="+sort+cursor, owner, nil, nil))
				for _, entry := range page[list.name].([]any) {
					v := entry.(map[string]any)
					made := v["created_at"].(string)
					if last != "" && (sort == "newest" && made > last || sort == "oldest" && made < last) || seen[v["id"].(float64)] {
						t.Fatal(list.name, sort, "out of order at", v["id"], made, last)
					}
					last, seen[v["id"].(float64)] = made, true
				}
				if page["next_before"] == nil {
					break
				}
				cursor = "&before=" + itoa(int64(page["next_before"].(float64)))
			}
			if len(seen) != 60 {
				t.Fatal(list.name, sort, len(seen))
			}
		}
	}
	// The entry a page ended with may be gone by the time the next is read.
	activityExec(t, s, "DELETE FROM media_requests WHERE id=6")
	page := responseData(t, apiRequest(a, "GET", "/api/admin-requests?status=all&before=6", owner, nil, nil))
	if first := page["requests"].([]any)[0].(map[string]any)["id"]; first != float64(5) {
		t.Fatal(first)
	}
}
