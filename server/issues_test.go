package main

import (
	"encoding/json"
	"maps"
	"strconv"
	"strings"
	"testing"
)

var audioIssue = map[string]any{"media_type": "movie", "tmdb_id": 603, "kind": "audio", "message": "No sound after the first scene"}

func reportIssue(a *App, token string, body map[string]any) (int, map[string]any) {
	w := apiRequest(a, "POST", "/api/issues", token, body, nil)
	var out map[string]any
	json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

// issueSetup gives a member who may request movies, a title on a media
// server, and the member's open audio issue.
func issueSetup(t *testing.T) (*App, *Store, string, string, int64) {
	t.Helper()
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies")
	catalogueTitle(t, s, "movie", 603, nil)
	code, out := reportIssue(a, member, audioIssue)
	if code != 201 {
		t.Fatal(code, out)
	}
	return a, s, owner, member, int64(out["data"].(map[string]any)["id"].(float64))
}

func issueThread(t *testing.T, a *App, token string, id int64) map[string]any {
	t.Helper()
	w := apiRequest(a, "GET", "/api/issues/"+strconv.FormatInt(id, 10), token, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	return responseData(t, w)
}

func postKinds(thread map[string]any) string {
	var kinds []string
	for _, p := range thread["posts"].([]any) {
		kinds = append(kinds, p.(map[string]any)["kind"].(string))
	}
	return strings.Join(kinds, ",")
}

func setIssueStatus(a *App, token string, id int64, status string, revision any) int {
	return apiRequest(a, "PUT", "/api/issues/"+strconv.FormatInt(id, 10)+"/status", token, map[string]any{"status": status, "revision": revision}, nil).Code
}

func reply(a *App, token string, id int64, message string) int {
	return apiRequest(a, "POST", "/api/issues/"+strconv.FormatInt(id, 10)+"/posts", token, map[string]any{"message": message}, nil).Code
}

func TestReportingAnIssueStartsAThread(t *testing.T) {
	a, s, owner, member, id := issueSetup(t)
	thread := issueThread(t, a, member, id)
	issue := thread["issue"].(map[string]any)
	if issue["status"] != "open" || issue["kind"] != "audio" || issue["title"] != "The Matrix" || issue["mine"] != true || postKinds(thread) != "message" {
		t.Fatal(thread)
	}
	if first := thread["posts"].([]any)[0].(map[string]any); first["body"] != audioIssue["message"] || first["mine"] != true {
		t.Fatal(first)
	}
	if n := countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='issue.create'"); n != 1 {
		t.Fatal("the report isn't audited", n)
	}
	// The Requests badge counts open issues with pending requests.
	if summary := responseData(t, apiRequest(a, "GET", "/api/admin-requests/summary", owner, nil, nil)); summary["open_issues"] != float64(1) {
		t.Fatal(summary)
	}

	// The same problem can't be reported twice while it's open. The reporter
	// is pointed at their own issue; someone else only hears it's known.
	code, out := reportIssue(a, member, audioIssue)
	if code != 409 || out["error"].(map[string]any)["details"].(map[string]any)["issue_id"] != float64(id) {
		t.Fatal(code, out)
	}
	other, _ := requestMember(t, a, s, owner, "other", "request_movies")
	code, out = reportIssue(a, other, audioIssue)
	if code != 409 || out["error"].(map[string]any)["details"].(map[string]any)["issue_id"] != nil {
		t.Fatal("another person learns of someone else's issue", code, out)
	}
	// A different kind of problem is a separate issue.
	video := maps.Clone(audioIssue)
	video["kind"] = "video"
	if code, out := reportIssue(a, other, video); code != 201 {
		t.Fatal(code, out)
	}
}

func TestIssuesNeedATitleOnAServerAndPermission(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies")
	if code, out := reportIssue(a, member, audioIssue); code != 409 || out["error"].(map[string]any)["code"] != "NOT_ON_A_SERVER" {
		t.Fatal("an issue was reported for a title nobody has", code, out)
	}
	catalogueTitle(t, s, "movie", 603, nil)
	nobody, _ := requestMember(t, a, s, owner, "nobody")
	if code, _ := reportIssue(a, nobody, audioIssue); code != 403 {
		t.Fatal("someone who can't request movies reported a movie issue", code)
	}
	for _, change := range []map[string]any{
		{"kind": "smell"}, {"message": ""}, {"message": strings.Repeat("x", 2001)},
		{"season": 1}, {"episode": 2}, {"tmdb_id": 0}, {"media_type": "book"},
	} {
		body := maps.Clone(audioIssue)
		maps.Copy(body, change)
		if code, out := reportIssue(a, member, body); code != 400 {
			t.Fatal(change, code, out)
		}
	}
	if n := countRows(t, s, "SELECT count(*) FROM media_issues"); n != 0 {
		t.Fatal("a refused issue was saved", n)
	}
}

func TestShowIssuesNameTheEpisode(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_series")
	catalogueTitle(t, s, "show", 1399, nil)
	body := map[string]any{"media_type": "tv", "tmdb_id": 1399, "kind": "subtitles", "season": 1, "episode": 3, "message": "Subtitles are out of sync"}
	code, out := reportIssue(a, member, body)
	if code != 201 {
		t.Fatal(code, out)
	}
	// Episode 3 and episode 4 are different problems.
	body["episode"] = 4
	if code, out := reportIssue(a, member, body); code != 201 {
		t.Fatal(code, out)
	}
	issue := issueThread(t, a, member, int64(out["data"].(map[string]any)["id"].(float64)))["issue"].(map[string]any)
	if issue["season"] != float64(1) || issue["episode"] != float64(3) {
		t.Fatal(issue)
	}
	delete(body, "season")
	if code, _ := reportIssue(a, member, body); code != 400 {
		t.Fatal("an episode without a season was accepted", code)
	}
}

func TestIssueThreadsArePrivateToTheReporterAndAdministrators(t *testing.T) {
	a, s, owner, member, id := issueSetup(t)
	other, _ := requestMember(t, a, s, owner, "other", "request_movies")
	if w := apiRequest(a, "GET", "/api/issues/"+strconv.FormatInt(id, 10), other, nil, nil); w.Code != 404 {
		t.Fatal("someone else read the thread", w.Code)
	}
	if code := reply(a, other, id, "me too"); code != 404 {
		t.Fatal("someone else replied", code)
	}
	if w := apiRequest(a, "GET", "/api/issues?scope=all", member, nil, nil); w.Code != 403 {
		t.Fatal("a member listed every issue", w.Code)
	}
	if mine := responseData(t, apiRequest(a, "GET", "/api/issues", other, nil, nil))["issues"].([]any); len(mine) != 0 {
		t.Fatal("another member's list shows the issue", mine)
	}
	all := responseData(t, apiRequest(a, "GET", "/api/issues?scope=all&status=open", owner, nil, nil))["issues"].([]any)
	if len(all) != 1 || all[0].(map[string]any)["reporter"] != "member" || all[0].(map[string]any)["posts"] != float64(1) {
		t.Fatal(all)
	}
	// The title page asks for the issues on one title.
	if list := responseData(t, apiRequest(a, "GET", "/api/issues?media_type=movie&tmdb_id=603", member, nil, nil))["issues"].([]any); len(list) != 1 {
		t.Fatal(list)
	}
	if list := responseData(t, apiRequest(a, "GET", "/api/issues?media_type=movie&tmdb_id=604", member, nil, nil))["issues"].([]any); len(list) != 0 {
		t.Fatal(list)
	}
}

func TestIssueStatusChangesAppearInTheThread(t *testing.T) {
	a, s, owner, member, id := issueSetup(t)
	if code := reply(a, owner, id, "Replaced the file, try again"); code != 201 {
		t.Fatal(code)
	}
	if code := setIssueStatus(a, owner, id, "fixed", 1); code != 200 {
		t.Fatal(code)
	}
	// A status change against an old revision is refused.
	if code := setIssueStatus(a, owner, id, "wont_fix", 1); code != 409 {
		t.Fatal("a stale status change went through", code)
	}
	thread := issueThread(t, a, member, id)
	if thread["issue"].(map[string]any)["status"] != "fixed" || postKinds(thread) != "message,message,fixed" {
		t.Fatal(thread)
	}
	if author := thread["posts"].([]any)[2].(map[string]any); author["author"] == nil || author["staff"] != true || author["mine"] != false {
		t.Fatal("the status line doesn't say an administrator changed it", author)
	}

	// The reporter replying to a fixed issue reopens it.
	if code := reply(a, member, id, "Still no sound"); code != 201 {
		t.Fatal(code)
	}
	thread = issueThread(t, a, member, id)
	if thread["issue"].(map[string]any)["status"] != "open" || postKinds(thread) != "message,message,fixed,reopened,message" {
		t.Fatal(thread)
	}

	// The reporter may close their own issue as fixed, but not as won't fix.
	revision := thread["issue"].(map[string]any)["revision"]
	if code := setIssueStatus(a, member, id, "wont_fix", revision); code != 403 {
		t.Fatal("the reporter marked their issue won't fix", code)
	}
	if code := setIssueStatus(a, member, id, "fixed", revision); code != 200 {
		t.Fatal(code)
	}
	if n := countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='issue.status'"); n != 2 {
		t.Fatal("status changes aren't audited", n)
	}
	// Setting the status it already has changes nothing.
	if code := setIssueStatus(a, owner, id, "fixed", issueThread(t, a, owner, id)["issue"].(map[string]any)["revision"]); code != 409 {
		t.Fatal(code)
	}
}

func TestAReplyDoesNotReopenWhileANewerReportIsOpen(t *testing.T) {
	a, s, owner, member, id := issueSetup(t)
	if code := setIssueStatus(a, owner, id, "fixed", 1); code != 200 {
		t.Fatal(code)
	}
	// Someone reports the same problem again once it's closed.
	other, _ := requestMember(t, a, s, owner, "other", "request_movies")
	if code, out := reportIssue(a, other, audioIssue); code != 201 {
		t.Fatal(code, out)
	}
	// The first reporter's reply is kept, but the newer report stays the open one.
	if code := reply(a, member, id, "Still broken"); code != 201 {
		t.Fatal(code)
	}
	thread := issueThread(t, a, member, id)
	if thread["issue"].(map[string]any)["status"] != "fixed" || postKinds(thread) != "message,fixed,message" {
		t.Fatal(thread)
	}
	if n := countRows(t, s, "SELECT count(*) FROM media_issues WHERE status='open'"); n != 1 {
		t.Fatal("two open issues for the same problem", n)
	}
	// An administrator can't reopen it either while the newer one is open.
	if code := setIssueStatus(a, owner, id, "open", thread["issue"].(map[string]any)["revision"]); code != 409 {
		t.Fatal(code)
	}
}
