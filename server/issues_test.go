package main

import (
	"encoding/json"
	"maps"
	"strconv"
	"strings"
	"testing"
)

var audioIssue = map[string]any{"subject": "No sound", "media_type": "movie", "tmdb_id": 603, "kind": "audio", "message": "No sound after the first scene"}

var connectionIssue = map[string]any{"subject": "Can't reach the server", "kind": "connection", "message": "The app says the server is offline"}

func reportIssue(a *App, token string, body map[string]any) (int, map[string]any) {
	w := apiRequest(a, "POST", "/api/issues", token, body, nil)
	var out map[string]any
	json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func reportedID(t *testing.T, code int, out map[string]any) int64 {
	t.Helper()
	if code != 201 {
		t.Fatal(code, out)
	}
	return int64(out["data"].(map[string]any)["id"].(float64))
}

func newIssue(t *testing.T, a *App, token string, body map[string]any) int64 {
	t.Helper()
	code, out := reportIssue(a, token, body)
	return reportedID(t, code, out)
}

// issueSetup gives a member with only @everyone's permissions, a title on a
// media server, and the member's open audio issue.
func issueSetup(t *testing.T) (*App, *Store, string, string, int64) {
	t.Helper()
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	member, _ := requestMember(t, a, s, owner, "member")
	catalogueTitle(t, s, "movie", 603, nil)
	code, out := reportIssue(a, member, audioIssue)
	return a, s, owner, member, reportedID(t, code, out)
}

func issuePath(id int64) string { return "/api/issues/" + strconv.FormatInt(id, 10) }

func issueThread(t *testing.T, a *App, token string, id int64) map[string]any {
	t.Helper()
	w := apiRequest(a, "GET", issuePath(id), token, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	return responseData(t, w)
}

func issueList(t *testing.T, a *App, token, query string) []any {
	t.Helper()
	w := apiRequest(a, "GET", "/api/issues"+query, token, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	return responseData(t, w)["issues"].([]any)
}

func TestIssueListSearchAndCountsRespectVisibility(t *testing.T) {
	a, s, owner, _, _ := issueSetup(t)
	reporter, _ := requestMember(t, a, s, owner, "reporter")
	viewer, _ := requestMember(t, a, s, owner, "viewer")
	makeIssue := func(title, visibility string, anonymous bool) int64 {
		return newIssue(t, a, reporter, map[string]any{
			"subject": title, "message": "Details", "kind": "connection", "visibility": visibility, "anonymous": anonymous,
		})
	}
	first := makeIssue("Matching anonymous", "public", true)
	second := makeIssue("Matching public", "public", false)
	makeIssue("Matching private", "private", false)
	if got := setIssueStatus(a, owner, second, "fixed", 1); got != 200 {
		t.Fatalf("close issue: %d", got)
	}
	w := apiRequest(a, "GET", "/api/issues/counts?q=matching", viewer, nil, nil)
	if w.Code != 200 {
		t.Fatalf("counts: %d", w.Code)
	}
	counts := responseData(t, w)
	if counts["open"] != float64(1) || counts["closed"] != float64(1) || counts["active"] != float64(0) || counts["mine"] != float64(0) {
		t.Fatalf("member counts: %v", counts)
	}
	w = apiRequest(a, "GET", "/api/issues/counts?q=matching", reporter, nil, nil)
	if counts := responseData(t, w); counts["mine"] != float64(3) {
		t.Fatalf("reporter counts: %v", counts)
	}
	items := issueList(t, a, viewer, "?q=matching&sort=oldest")
	if len(items) != 2 || items[0].(map[string]any)["id"] != float64(first) || items[1].(map[string]any)["id"] != float64(second) {
		t.Fatalf("search order: %v", items)
	}
	if got := apiRequest(a, "PUT", issuePath(first)+"/progress", owner, map[string]any{"revision": 1, "progress": "in_review"}, nil).Code; got != 200 {
		t.Fatalf("change progress: %d", got)
	}
	w = apiRequest(a, "GET", "/api/issues/counts?q=matching", viewer, nil, nil)
	if counts := responseData(t, w); counts["active"] != float64(1) || counts["open"] != float64(1) {
		t.Fatalf("active count: %v", counts)
	}
	items = issueList(t, a, viewer, "?q=matching&status=active")
	if len(items) != 1 || items[0].(map[string]any)["id"] != float64(first) {
		t.Fatalf("active issues: %v", items)
	}
}

func postKinds(thread map[string]any) string {
	var kinds []string
	for _, p := range thread["posts"].([]any) {
		kinds = append(kinds, p.(map[string]any)["kind"].(string))
	}
	return strings.Join(kinds, ",")
}

func setIssueStatus(a *App, token string, id int64, status string, revision any) int {
	return apiRequest(a, "PUT", issuePath(id)+"/status", token, map[string]any{"status": status, "revision": revision}, nil).Code
}

func setIssueVisibility(a *App, token string, id int64, visibility string, revision any) int {
	return apiRequest(a, "PUT", issuePath(id)+"/visibility", token, map[string]any{"visibility": visibility, "revision": revision}, nil).Code
}

func reply(a *App, token string, id int64, message string) int {
	return apiRequest(a, "POST", issuePath(id)+"/posts", token, map[string]any{"message": message}, nil).Code
}

// linkServer gives the account a server account on the server.
func linkServer(t *testing.T, s *Store, user string, server int64) {
	t.Helper()
	service := "5e7a1c00-0000-4000-8000-" + strings.Repeat("0", 12-len(strconv.FormatInt(server, 10))) + strconv.FormatInt(server, 10)
	activityExec(t, s, "INSERT INTO identities(uuid,kind) VALUES(?,'service')", service)
	activityExec(t, s, "INSERT INTO service_accounts(uuid,server_id,external_user_id,created_at,updated_at) VALUES(?,?,?,'2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')", service, server, service)
	activityExec(t, s, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'owner','2026-01-01T00:00:00Z')", user, service)
}

func serverID(t *testing.T, s *Store, name string) int64 {
	t.Helper()
	var id int64
	if err := s.reader.QueryRow("SELECT id FROM media_servers WHERE server_nickname=?", name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestReportingAnIssueStartsAThread(t *testing.T) {
	a, s, owner, member, id := issueSetup(t)
	thread := issueThread(t, a, member, id)
	issue := thread["issue"].(map[string]any)
	if issue["status"] != "open" || issue["subject"] != "No sound" || issue["kind"] != "audio" || issue["title"] != "The Matrix" || issue["visibility"] != "public" ||
		issue["anonymous"] != false || issue["mine"] != true || postKinds(thread) != "message" {
		t.Fatal(thread)
	}
	if first := thread["posts"].([]any)[0].(map[string]any); first["body"] != audioIssue["message"] || first["mine"] != true {
		t.Fatal(first)
	}
	if n := countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='issue.create'"); n != 1 {
		t.Fatal("the report isn't audited", n)
	}
	if summary := responseData(t, apiRequest(a, "GET", "/api/issues/summary", owner, nil, nil)); summary["open"] != float64(1) {
		t.Fatal(summary)
	}
	// The same problem can be reported again; nothing is blocked.
	other, _ := requestMember(t, a, s, owner, "other")
	newIssue(t, a, other, audioIssue)
}

func TestGeneralIssuesNeedNoTitle(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	member, memberUUID := requestMember(t, a, s, owner, "member")
	catalogueTitle(t, s, "movie", 603, nil)
	activityExec(t, s, `INSERT INTO media_servers(server_nickname,service_type,url,api_key,is_active) VALUES('Jellyfin Away','jellyfin','http://127.0.0.1:2','fixture-secret',1)`)
	home, away := serverID(t, s, "Plex Home"), serverID(t, s, "Jellyfin Away")
	linkServer(t, s, memberUUID, home)
	// Issues don't need Discover.
	activityExec(t, s, "UPDATE discover_settings SET enabled=0")

	// The server picker lists only the servers the person uses; administrators see them all.
	servers := responseData(t, apiRequest(a, "GET", "/api/issues/servers", member, nil, nil))["servers"].([]any)
	if len(servers) != 1 || servers[0].(map[string]any)["name"] != "Plex Home" {
		t.Fatal(servers)
	}
	if all := responseData(t, apiRequest(a, "GET", "/api/issues/servers", owner, nil, nil))["servers"].([]any); len(all) != 2 {
		t.Fatal(all)
	}

	body := maps.Clone(connectionIssue)
	body["server_id"] = home
	id := newIssue(t, a, member, body)
	issue := issueThread(t, a, member, id)["issue"].(map[string]any)
	if issue["title"] != nil || issue["media_type"] != nil || issue["server"] != "Plex Home" || issue["kind"] != "connection" {
		t.Fatal(issue)
	}
	body["server_id"] = away
	if code, out := reportIssue(a, member, body); code != 400 || out["error"].(map[string]any)["code"] != "INVALID_ISSUE_SERVER" {
		t.Fatal("a member named a server they don't use", code, out)
	}
	// A title's problems need a title, and a title's issue uses a title's kinds.
	for _, change := range []map[string]any{{"kind": "audio"}, {"season": 1}, {"subject": ""}, {"subject": strings.Repeat("x", 121)}, {"message": ""},
		{"message": strings.Repeat("x", 2001)}, {"kind": "smell"}, {"visibility": "everyone"}} {
		bad := maps.Clone(connectionIssue)
		maps.Copy(bad, change)
		if code, out := reportIssue(a, member, bad); code != 400 {
			t.Fatal(change, code, out)
		}
	}
	titled := maps.Clone(audioIssue)
	titled["kind"] = "connection"
	if code, _ := reportIssue(a, member, titled); code != 400 {
		t.Fatal("a title's issue took a general kind", code)
	}
	if n := countRows(t, s, "SELECT count(*) FROM media_issues"); n != 1 {
		t.Fatal("a refused issue was saved", n)
	}
}

func TestReportingNeedsThePermission(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	activityExec(t, s, "DELETE FROM everyone_permissions WHERE permission_id='report_issues'")
	member, _ := requestMember(t, a, s, owner, "member")
	// The session says what the account may do with issues.
	if perms := responseData(t, apiRequest(a, "GET", "/api/auth/session", member, nil, nil))["permissions"].([]any); len(perms) != 1 || perms[0] != "view_issues" {
		t.Fatal(perms)
	}
	if code, _ := reportIssue(a, member, connectionIssue); code != 403 {
		t.Fatal("someone without Report issues reported one", code)
	}
	reporter, _ := requestMember(t, a, s, owner, "reporter", "report_issues")
	newIssue(t, a, reporter, connectionIssue)
}

func TestShowIssuesNameTheEpisode(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	member, _ := requestMember(t, a, s, owner, "member")
	catalogueTitle(t, s, "show", 1399, nil)
	body := map[string]any{"subject": "Subtitles drift", "media_type": "tv", "tmdb_id": 1399, "kind": "subtitles", "season": 1, "episode": 3, "message": "Subtitles are out of sync"}
	id := newIssue(t, a, member, body)
	issue := issueThread(t, a, member, id)["issue"].(map[string]any)
	if issue["season"] != float64(1) || issue["episode"] != float64(3) {
		t.Fatal(issue)
	}
	delete(body, "season")
	if code, _ := reportIssue(a, member, body); code != 400 {
		t.Fatal("an episode without a season was accepted", code)
	}
	// Titles must be on a media server.
	body["season"], body["tmdb_id"] = 1, 1400
	if code, out := reportIssue(a, member, body); code == 201 {
		t.Fatal("an issue was reported for a title nobody has", out)
	}
}

func TestPublicIssuesNeedViewIssues(t *testing.T) {
	a, s, owner, member, public := issueSetup(t)
	private := maps.Clone(connectionIssue)
	private["visibility"] = "private"
	hidden := newIssue(t, a, member, private)
	other, _ := requestMember(t, a, s, owner, "other")

	// @everyone may view issues: the public one shows, the private one doesn't.
	if list := issueList(t, a, other, ""); len(list) != 1 || list[0].(map[string]any)["id"] != float64(public) || list[0].(map[string]any)["reporter"] != "member" {
		t.Fatal(list)
	}
	issueThread(t, a, other, public)
	if w := apiRequest(a, "GET", issuePath(hidden), other, nil, nil); w.Code != 404 {
		t.Fatal("someone else read a private issue", w.Code)
	}
	// Reading isn't replying: only the reporter and administrators post.
	if code := reply(a, other, public, "me too"); code != 403 {
		t.Fatal("someone else replied", code)
	}
	if code := setIssueStatus(a, other, public, "fixed", 1); code != 403 {
		t.Fatal("someone else closed it", code)
	}
	if mine := issueList(t, a, other, "?scope=mine"); len(mine) != 0 {
		t.Fatal(mine)
	}
	if all := issueList(t, a, owner, "?status=open"); len(all) != 2 {
		t.Fatal("administrators don't see every issue", all)
	}

	// Without View issues only one's own issues show.
	activityExec(t, s, "DELETE FROM everyone_permissions WHERE permission_id='view_issues'")
	if list := issueList(t, a, other, ""); len(list) != 0 {
		t.Fatal(list)
	}
	if w := apiRequest(a, "GET", issuePath(public), other, nil, nil); w.Code != 404 {
		t.Fatal(w.Code)
	}
	if list := issueList(t, a, member, ""); len(list) != 2 {
		t.Fatal("the reporter lost their own issues", list)
	}
	// A role can give it back to chosen people.
	viewer, _ := requestMember(t, a, s, owner, "viewer", "view_issues")
	if list := issueList(t, a, viewer, ""); len(list) != 1 {
		t.Fatal(list)
	}
	// The title page asks for the issues on one title.
	if list := issueList(t, a, member, "?media_type=movie&tmdb_id=603"); len(list) != 1 {
		t.Fatal(list)
	}
	if list := issueList(t, a, member, "?media_type=movie&tmdb_id=604"); len(list) != 0 {
		t.Fatal(list)
	}
}

func TestAnonymousIssuesHideTheReporterFromMembers(t *testing.T) {
	a, s, _, owner, member, _, _ := avatarSetup(t)
	other, _ := requestMember(t, a, s, owner, "other")
	newIssue(t, a, owner, connectionIssue)
	body := maps.Clone(connectionIssue)
	body["anonymous"] = true
	id := newIssue(t, a, member, body)
	if code := reply(a, member, id, "It happens every evening"); code != 201 {
		t.Fatalf("anonymous reporter reply: %d", code)
	}

	thread := issueThread(t, a, other, id)
	if thread["issue"].(map[string]any)["reporter"] != "Anonymous" {
		t.Fatal(thread)
	}
	for _, p := range thread["posts"].([]any) {
		if p := p.(map[string]any); p["author"] != "Anonymous" || p["author_avatar_url"] != nil {
			t.Fatal("a post names the anonymous reporter", p)
		}
	}
	if people := thread["participants"].([]any); len(people) != 1 || people[0].(map[string]any)["name"] != "Anonymous" || people[0].(map[string]any)["avatar_url"] != nil {
		t.Fatal("anonymous participants", people)
	}
	reply(a, owner, id, "Checking")
	reply(a, owner, id, "Thanks for the report")
	if strings.Contains(apiRequest(a, "GET", "/api/issues", other, nil, nil).Body.String(), "viewer") {
		t.Fatal("the list names the anonymous reporter")
	}
	for _, token := range []string{owner, member} {
		thread := issueThread(t, a, token, id)
		issue := thread["issue"].(map[string]any)
		if issue["reporter"] != "viewer" || issue["anonymous"] != true || issue["mine"] != (token == member) {
			t.Fatal(issue)
		}
		people := thread["participants"].([]any)
		if len(people) != 2 || people[0].(map[string]any)["name"] != "viewer" || people[1].(map[string]any)["name"] != "owner" {
			t.Fatal("participant identities", people)
		}
		avatar, _ := people[0].(map[string]any)["avatar_url"].(string)
		if !strings.HasPrefix(avatar, "/api/service-avatars/") {
			t.Fatal("reporter avatar missing", people[0])
		}
		if image := apiRequest(a, "GET", avatar, "", nil, nil); image.Code != 200 || image.Header().Get("Content-Type") != "image/png" {
			t.Fatalf("authorized reporter avatar: %d", image.Code)
		}
		for _, item := range thread["posts"].([]any)[:2] {
			p := item.(map[string]any)
			if p["author"] != "viewer" || p["reporter"] != true || p["mine"] != (token == member) || p["author_avatar_url"] != avatar {
				t.Fatal("reporter post identity", p)
			}
		}
	}
}

func TestIssueVisibilityChanges(t *testing.T) {
	a, s, owner, member, id := issueSetup(t)
	other, _ := requestMember(t, a, s, owner, "other")
	if code := setIssueVisibility(a, other, id, "private", 1); code != 403 {
		t.Fatal("someone else changed the visibility", code)
	}
	if code := setIssueVisibility(a, member, id, "private", 1); code != 200 {
		t.Fatal(code)
	}
	if code := setIssueVisibility(a, member, id, "public", 1); code != 409 {
		t.Fatal("a stale change went through", code)
	}
	if w := apiRequest(a, "GET", issuePath(id), other, nil, nil); w.Code != 404 {
		t.Fatal("a private issue is still readable", w.Code)
	}
	if code := setIssueVisibility(a, owner, id, "public", 2); code != 200 {
		t.Fatal(code)
	}
	if n := countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='issue.visibility'"); n != 2 {
		t.Fatal("visibility changes aren't audited", n)
	}

	// Account issues are always private.
	account := maps.Clone(connectionIssue)
	account["kind"], account["visibility"] = "account", "public"
	private := newIssue(t, a, member, account)
	if v := issueThread(t, a, member, private)["issue"].(map[string]any)["visibility"]; v != "private" {
		t.Fatal("an account issue is public", v)
	}
	if code := setIssueVisibility(a, member, private, "public", 1); code != 400 {
		t.Fatal("an account issue was made public", code)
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
	if code := setIssueStatus(a, owner, id, "not_planned", 1); code != 409 {
		t.Fatal("a stale status change went through", code)
	}
	thread := issueThread(t, a, member, id)
	if thread["issue"].(map[string]any)["status"] != "fixed" || postKinds(thread) != "message,message,fixed" {
		t.Fatal(thread)
	}
	if author := thread["posts"].([]any)[2].(map[string]any); author["author"] == nil || author["staff"] != true || author["mine"] != false {
		t.Fatal("the status line doesn't say an administrator changed it", author)
	}

	// The reporter can reply while the issue stays closed.
	if code := reply(a, member, id, "Still no sound"); code != 201 {
		t.Fatal(code)
	}
	thread = issueThread(t, a, member, id)
	if thread["issue"].(map[string]any)["status"] != "fixed" || postKinds(thread) != "message,message,fixed,message" {
		t.Fatal(thread)
	}

	// Only administrators can change the issue status.
	revision := thread["issue"].(map[string]any)["revision"]
	if code := setIssueStatus(a, member, id, "not_planned", revision); code != 403 {
		t.Fatal("the reporter marked their issue not planned", code)
	}
	if code := setIssueStatus(a, member, id, "open", revision); code != 403 {
		t.Fatal("the reporter reopened a closed issue", code)
	}
	if n := countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='issue.status'"); n != 1 {
		t.Fatal("status changes aren't audited", n)
	}
	// Setting the status it already has changes nothing.
	if code := setIssueStatus(a, owner, id, "fixed", issueThread(t, a, owner, id)["issue"].(map[string]any)["revision"]); code != 409 {
		t.Fatal(code)
	}
	if code := setIssueStatus(a, owner, id, "open", issueThread(t, a, owner, id)["issue"].(map[string]any)["revision"]); code != 200 {
		t.Fatal("an administrator couldn't reopen it", code)
	}
}

func TestIssuesPageMigrationKeepsThreads(t *testing.T) {
	s := storeBefore(t, "048", `
INSERT INTO identities(uuid,kind) VALUES('owner-1','owner');
INSERT INTO user_accounts(uuid,kind,local_username,password_hash,created_at,updated_at) VALUES('owner-1','owner','owner','h','2026','2026');
INSERT INTO request_titles(id,media_type,tmdb_id,title,created_at,updated_at) VALUES(1,'movie',603,'The Matrix','2026','2026');
INSERT INTO media_issues(id,title_id,reported_by,kind,created_at,updated_at) VALUES(4,1,'owner-1','audio','2026','2026');
INSERT INTO media_issue_posts(issue_id,author_uuid,kind,body,created_at) VALUES(4,'owner-1','message','No sound','2026');
INSERT INTO admin_notifications(id,notification_type,audience,issue_id) VALUES(9,'ISSUE_OPENED','administrators',4);
INSERT INTO admin_notification_receipts(user_uuid,notification_id,is_read) VALUES('owner-1',9,1);`)
	if countRows(t, s, "SELECT count(*) FROM media_issues WHERE id=4 AND subject='Audio problem' AND visibility='private' AND anonymous=0 AND title_id=1") != 1 {
		t.Fatal("the issue wasn't carried over as private")
	}
	if countRows(t, s, "SELECT count(*) FROM media_issue_posts WHERE issue_id=4") != 1 {
		t.Fatal("posts were lost")
	}
	if countRows(t, s, "SELECT count(*) FROM admin_notification_receipts r JOIN admin_notifications n ON n.id=r.notification_id WHERE n.id=9 AND n.issue_id=4 AND r.is_read=1") != 1 {
		t.Fatal("notices or receipts were lost")
	}
	if countRows(t, s, "SELECT count(*) FROM everyone_permissions WHERE permission_id IN ('view_issues','report_issues')") != 2 {
		t.Fatal("@everyone can't view and report issues")
	}
	// @everyone can hold the 4K permissions too.
	activityExec(t, s, "INSERT INTO everyone_permissions(permission_id) VALUES('request_4k_movies')")
	if countRows(t, s, "SELECT count(*) FROM sqlite_master WHERE type='trigger' AND name LIKE 'everyone_permissions_%'") != 2 {
		t.Fatal("triggers missing")
	}
	if countRows(t, s, "SELECT count(*) FROM sqlite_master WHERE name LIKE '%_kept'") != 0 {
		t.Fatal("kept tables were left behind")
	}
}
