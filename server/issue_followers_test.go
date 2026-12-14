package main

import (
	"net/url"
	"strconv"
	"strings"
	"testing"
)

func followIssue(a *App, token string, id int64) int {
	return apiRequest(a, "POST", issuePath(id)+"/follow", token, map[string]any{}, nil).Code
}

func unfollowIssue(a *App, token string, id int64) int {
	return apiRequest(a, "DELETE", issuePath(id)+"/follow", token, nil, nil).Code
}

func issueOf(t *testing.T, a *App, token string, id int64) map[string]any {
	t.Helper()
	return issueThread(t, a, token, id)["issue"].(map[string]any)
}

func closeAsDuplicate(a *App, token string, id, of int64, revision any) int {
	return apiRequest(a, "PUT", issuePath(id)+"/status", token, map[string]any{"status": "duplicate", "duplicate_of": of, "revision": revision}, nil).Code
}

func similarIssues(t *testing.T, a *App, token string, query url.Values) []string {
	t.Helper()
	w := apiRequest(a, "GET", "/api/issues/similar?"+query.Encode(), token, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var subjects []string
	for _, issue := range responseData(t, w)["issues"].([]any) {
		subjects = append(subjects, issue.(map[string]any)["subject"].(string))
	}
	return subjects
}

func TestMeTooFollowsAnIssue(t *testing.T) {
	a, s, owner, member, id := issueSetup(t)
	other, _ := requestMember(t, a, s, owner, "other")

	issue := issueOf(t, a, other, id)
	if issue["followers"] != float64(0) || issue["following"] != false || issue["can_follow"] != true || issue["can_post"] != false {
		t.Fatal(issue)
	}
	if code := followIssue(a, other, id); code != 200 {
		t.Fatal(code)
	}
	// Saying it twice changes nothing.
	if code := followIssue(a, other, id); code != 200 {
		t.Fatal(code)
	}
	issue = issueOf(t, a, other, id)
	if issue["followers"] != float64(1) || issue["following"] != true || issue["can_follow"] != false || issue["can_post"] != true {
		t.Fatal(issue)
	}
	if mine := issueOf(t, a, member, id); mine["followers"] != float64(1) || mine["can_follow"] != false {
		t.Fatal("the reporter can follow their own issue", mine)
	}
	if listed := issueList(t, a, member, "")[0].(map[string]any); listed["followers"] != float64(1) {
		t.Fatal(listed)
	}

	// The reporter and administrators can't say "me too".
	if code := followIssue(a, member, id); code != 409 {
		t.Fatal("the reporter followed their own issue", code)
	}
	if code := followIssue(a, owner, id); code != 409 {
		t.Fatal("an administrator followed an issue", code)
	}

	// A follower may reply but not change the issue.
	if code := reply(a, other, id, "Same here on the TV app"); code != 201 {
		t.Fatal(code)
	}
	revision := issueOf(t, a, other, id)["revision"]
	if code := setIssueStatus(a, other, id, "fixed", revision); code != 403 {
		t.Fatal("a follower closed the issue", code)
	}
	if code := setIssueVisibility(a, other, id, "private", revision); code != 403 {
		t.Fatal("a follower made the issue private", code)
	}
	// Followers can still reply while the issue is closed.
	if code := setIssueStatus(a, owner, id, "fixed", revision); code != 200 {
		t.Fatal(code)
	}
	if code := reply(a, other, id, "Works now, thanks"); code != 201 {
		t.Fatal(code)
	}
	if status := issueOf(t, a, other, id)["status"]; status != "fixed" {
		t.Fatal("a follower's reply reopened the issue", status)
	}
	// A closed issue can't be followed.
	third, _ := requestMember(t, a, s, owner, "third")
	if code := followIssue(a, third, id); code != 409 {
		t.Fatal("a closed issue was followed", code)
	}

	if code := unfollowIssue(a, other, id); code != 200 {
		t.Fatal(code)
	}
	if issue := issueOf(t, a, other, id); issue["followers"] != float64(0) || issue["following"] != false || issue["can_post"] != false {
		t.Fatal(issue)
	}
	if code := reply(a, other, id, "Hello?"); code != 403 {
		t.Fatal("someone who stopped following still replied", code)
	}
}

func TestFollowingNeedsAPublicIssueAndReportIssues(t *testing.T) {
	a, s, owner, member, id := issueSetup(t)
	other, _ := requestMember(t, a, s, owner, "other")

	activityExec(t, s, "DELETE FROM everyone_permissions WHERE permission_id='report_issues'")
	if issueOf(t, a, other, id)["can_follow"] != false {
		t.Fatal("someone who can't report issues is offered Me too")
	}
	if code := followIssue(a, other, id); code != 403 {
		t.Fatal("someone who can't report issues followed one", code)
	}
	activityExec(t, s, "INSERT INTO everyone_permissions(permission_id) VALUES('report_issues')")
	if code := followIssue(a, other, id); code != 200 {
		t.Fatal(code)
	}

	// Once the issue is private, followers lose it like everyone else.
	if code := setIssueVisibility(a, member, id, "private", issueOf(t, a, member, id)["revision"]); code != 200 {
		t.Fatal(code)
	}
	if code := apiRequest(a, "GET", issuePath(id), other, nil, nil).Code; code != 404 {
		t.Fatal("a follower read a private issue", code)
	}
	if code := reply(a, other, id, "Still here"); code != 404 {
		t.Fatal("a follower replied to a private issue", code)
	}
	private := newIssue(t, a, member, map[string]any{"subject": "Locked out", "kind": "account", "message": "My password stopped working"})
	if code := followIssue(a, other, private); code != 404 {
		t.Fatal("someone followed a private issue", code)
	}
}

func TestFollowersHearAboutTheIssue(t *testing.T) {
	a, s, owner, member, id := issueSetup(t)
	other, _ := requestMember(t, a, s, owner, "other")
	followIssue(a, other, id)

	reply(a, owner, id, "Looking at it")
	updated := notices(t, a, other, noticeIssueUpdated)
	if len(updated) != 1 || !strings.Contains(updated[0]["message"].(string), `An administrator replied about "The Matrix" (1999).`) {
		t.Fatal(updated)
	}
	if mine := notices(t, a, member, noticeIssueUpdated); len(mine) != 1 || !strings.Contains(mine[0]["message"].(string), "your report") {
		t.Fatal(mine)
	}

	// A follower's reply reaches administrators under the follower's name.
	reply(a, other, id, "Same here")
	if replies := notices(t, a, owner, noticeIssueReply); len(replies) != 1 || !strings.Contains(replies[0]["message"].(string), `other replied about "The Matrix" (1999).`) {
		t.Fatal(replies)
	}

	// An administrator closing it tells followers and the reporter.
	activityExec(t, s, "DELETE FROM admin_notifications WHERE audience='recipient'")
	setIssueStatus(a, owner, id, "fixed", issueOf(t, a, member, id)["revision"])
	if updated := notices(t, a, other, noticeIssueUpdated); len(updated) != 1 || !strings.Contains(updated[0]["message"].(string), `"The Matrix" (1999) was closed as completed.`) {
		t.Fatal(updated)
	}
	if mine := notices(t, a, member, noticeIssueUpdated); len(mine) != 1 {
		t.Fatal("the reporter was not told about the closure", mine)
	}

	// Followers who turned request notices off hear nothing.
	activityExec(t, s, "DELETE FROM admin_notifications WHERE audience='recipient'")
	activityExec(t, s, "UPDATE user_accounts SET request_notifications=0 WHERE local_username='other'")
	setIssueStatus(a, owner, id, "open", issueOf(t, a, owner, id)["revision"])
	if n := countRows(t, s, "SELECT count(*) FROM admin_notifications n JOIN user_accounts u ON u.uuid=n.recipient_uuid WHERE u.local_username='other'"); n != 0 {
		t.Fatal("a notice went to a follower who turned them off", n)
	}
}

func TestDuplicateIssues(t *testing.T) {
	a, s, owner, member, original := issueSetup(t)
	other, _ := requestMember(t, a, s, owner, "other")
	third, _ := requestMember(t, a, s, owner, "third")
	dupe := newIssue(t, a, other, audioIssue)
	followIssue(a, third, dupe)
	revision := issueOf(t, a, owner, dupe)["revision"]

	if code := closeAsDuplicate(a, member, dupe, original, revision); code != 403 {
		t.Fatal("a member closed an issue as a duplicate", code)
	}
	for _, of := range []int64{dupe, 999} {
		if code := closeAsDuplicate(a, owner, dupe, of, revision); code != 400 {
			t.Fatal("closed as a duplicate of", of, code)
		}
	}
	if code := apiRequest(a, "PUT", issuePath(dupe)+"/status", owner, map[string]any{"status": "duplicate", "revision": revision}, nil).Code; code != 400 {
		t.Fatal("closed as a duplicate of nothing", code)
	}
	if code := apiRequest(a, "PUT", issuePath(dupe)+"/status", owner, map[string]any{"status": "fixed", "duplicate_of": original, "revision": revision}, nil).Code; code != 400 {
		t.Fatal("a duplicate target came with another status", code)
	}

	if code := closeAsDuplicate(a, owner, dupe, original, revision); code != 200 {
		t.Fatal(code)
	}
	thread := issueThread(t, a, other, dupe)
	issue := thread["issue"].(map[string]any)
	if issue["status"] != "duplicate" || issue["duplicate_of"] != float64(original) || postKinds(thread) != "message,duplicate" {
		t.Fatal(thread)
	}
	if post := thread["posts"].([]any)[1].(map[string]any); post["duplicate_of"] != float64(original) || post["staff"] != true {
		t.Fatal(post)
	}
	// The duplicate's reporter and followers now follow the original.
	if issue := issueOf(t, a, other, original); issue["followers"] != float64(2) || issue["following"] != true || issue["can_post"] != true {
		t.Fatal(issue)
	}
	if updated := notices(t, a, other, noticeIssueUpdated); len(updated) != 1 ||
		!strings.Contains(updated[0]["message"].(string), `Your report on "The Matrix" (1999) was closed as a duplicate of #`+strconv.FormatInt(original, 10)+".") {
		t.Fatal(updated)
	}
	if closed := issueList(t, a, owner, "?status=closed"); len(closed) != 1 {
		t.Fatal("a duplicate isn't listed as closed", closed)
	}
	if n := countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='issue.status'"); n != 1 {
		t.Fatal("closing as a duplicate isn't audited", n)
	}

	// A duplicate can't be the original of another, and a private issue can't
	// take someone else's report.
	if code := closeAsDuplicate(a, owner, original, dupe, issueOf(t, a, owner, original)["revision"]); code != 400 {
		t.Fatal("closed as a duplicate of a duplicate", code)
	}
	locked := newIssue(t, a, member, map[string]any{"subject": "Locked out", "kind": "account", "message": "My password stopped working"})
	elsewhere := newIssue(t, a, third, map[string]any{"subject": "Can't sign in", "kind": "account", "message": "Sign in fails"})
	if code := closeAsDuplicate(a, owner, elsewhere, locked, issueOf(t, a, owner, elsewhere)["revision"]); code != 400 {
		t.Fatal("someone else's report was merged into a private issue", code)
	}

	// Reopening a duplicate makes it an issue of its own again.
	if code := setIssueStatus(a, owner, dupe, "open", issueOf(t, a, owner, dupe)["revision"]); code != 200 {
		t.Fatal(code)
	}
	if issue := issueOf(t, a, owner, dupe); issue["status"] != "open" || issue["duplicate_of"] != nil {
		t.Fatal(issue)
	}
}

func TestSimilarIssuesWhileTyping(t *testing.T) {
	a, s, owner, member, matrix := issueSetup(t)
	other, _ := requestMember(t, a, s, owner, "other")
	newIssue(t, a, member, map[string]any{"subject": "Buffering every evening", "kind": "playback", "message": "It stops every few minutes"})
	newIssue(t, a, member, map[string]any{"subject": "Buffering on my account", "kind": "account", "message": "Private one"})
	closed := newIssue(t, a, member, map[string]any{"subject": "Buffering on the TV app", "kind": "playback", "message": "Stops on the TV"})
	setIssueStatus(a, owner, closed, "fixed", 1)

	// Public issues match by subject words, open ones first; private ones stay hidden.
	got := similarIssues(t, a, other, url.Values{"subject": {"buffering TV"}})
	if strings.Join(got, "|") != "Buffering every evening|Buffering on the TV app" {
		t.Fatal(got)
	}
	// Short and common words match nothing.
	if got := similarIssues(t, a, other, url.Values{"subject": {"on the"}}); len(got) != 0 {
		t.Fatal(got)
	}
	if got := similarIssues(t, a, other, url.Values{}); len(got) != 0 {
		t.Fatal(got)
	}
	// A chosen title brings up that title's issues whatever their subject.
	if got := similarIssues(t, a, other, url.Values{"subject": {"Picture freezes"}, "media_type": {"movie"}, "tmdb_id": {"603"}}); strings.Join(got, "|") != "No sound" {
		t.Fatal(got)
	}
	// Words also match the name of the title an issue is about.
	if got := similarIssues(t, a, other, url.Values{"subject": {"matrix keeps stopping"}}); strings.Join(got, "|") != "No sound" {
		t.Fatal(got)
	}
	// The reporter sees their own private issue too.
	if got := similarIssues(t, a, member, url.Values{"subject": {"buffering"}}); len(got) != 3 {
		t.Fatal(got)
	}
	// The selected title also respects visibility and the viewer's issue grants.
	newIssue(t, a, member, map[string]any{
		"subject": "Private video report", "kind": "video", "message": "Private details",
		"visibility": "private", "media_type": "movie", "tmdb_id": 603,
	})
	titleQuery := url.Values{"media_type": {"movie"}, "tmdb_id": {"603"}}
	if got := similarIssues(t, a, other, titleQuery); strings.Join(got, "|") != "No sound" {
		t.Fatal(got)
	}
	for _, authorized := range []string{member, owner} {
		if got := similarIssues(t, a, authorized, titleQuery); strings.Join(got, "|") != "Private video report|No sound" {
			t.Fatal(got)
		}
	}

	// Duplicates are left out.
	dupe := newIssue(t, a, other, map[string]any{"subject": "Buffering at night", "kind": "playback", "message": "Same"})
	closeAsDuplicate(a, owner, dupe, matrix, 1)
	if got := similarIssues(t, a, other, url.Values{"subject": {"buffering night"}}); strings.Contains(strings.Join(got, "|"), "at night") {
		t.Fatal(got)
	}
	// No more than five.
	for i := range 6 {
		newIssue(t, a, other, map[string]any{"subject": "Stutter " + strconv.Itoa(i), "kind": "playback", "message": "Stutters"})
	}
	if got := similarIssues(t, a, member, url.Values{"subject": {"stutter"}}); len(got) != 5 {
		t.Fatal(got)
	}
	if code := apiRequest(a, "GET", "/api/issues/similar?subject="+strings.Repeat("x", 121), other, nil, nil).Code; code != 400 {
		t.Fatal(code)
	}
}

func TestIssueFollowersMigrationKeepsThreads(t *testing.T) {
	s := storeBefore(t, "049", `
INSERT INTO identities(uuid,kind) VALUES('owner-1','owner');
INSERT INTO user_accounts(uuid,kind,local_username,password_hash,created_at,updated_at) VALUES('owner-1','owner','owner','h','2026','2026');
INSERT INTO media_issues(id,subject,reported_by,kind,status,created_at,updated_at) VALUES(4,'Buffering','owner-1','playback','fixed','2026','2026');
INSERT INTO media_issue_posts(id,issue_id,author_uuid,kind,body,created_at) VALUES(7,4,'owner-1','message','It stops','2026'),(8,4,'owner-1','fixed',NULL,'2026');
INSERT INTO admin_notifications(id,notification_type,audience,issue_id) VALUES(9,'ISSUE_OPENED','administrators',4);
INSERT INTO admin_notification_receipts(user_uuid,notification_id,is_read) VALUES('owner-1',9,1);`)
	if countRows(t, s, "SELECT count(*) FROM media_issues WHERE id=4 AND subject='Buffering' AND state='closed' AND closure_reason='done' AND duplicate_of IS NULL") != 1 {
		t.Fatal("the issue wasn't carried over")
	}
	if countRows(t, s, "SELECT count(*) FROM media_issue_posts WHERE issue_id=4 AND id IN (7,8)") != 2 {
		t.Fatal("posts were lost")
	}
	if countRows(t, s, "SELECT count(*) FROM admin_notification_receipts r JOIN admin_notifications n ON n.id=r.notification_id WHERE n.id=9 AND n.issue_id=4") != 1 {
		t.Fatal("notices or receipts were lost")
	}
	if countRows(t, s, "SELECT count(*) FROM sqlite_master WHERE name LIKE '%_kept'") != 0 {
		t.Fatal("kept tables were left behind")
	}
}
