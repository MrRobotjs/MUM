package main

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

func TestIssueConversationLock(t *testing.T) {
	a, s, owner, member, id := issueSetup(t)
	admin, _ := requestMember(t, a, s, owner, "moderator", "admin")
	path := issuePath(id) + "/conversation-lock"
	setLock := func(token string, locked bool, revision any) int {
		return apiRequest(a, "PUT", path, token, map[string]any{"locked": locked, "revision": revision}, nil).Code
	}
	if got := setLock(admin, true, 1); got != http.StatusOK {
		t.Fatalf("administrator lock: %d", got)
	}
	issue := issueOf(t, a, member, id)
	if issue["conversation_locked"] != true || issue["can_post"] != false {
		t.Fatalf("locked conversation: %v", issue)
	}
	if got := reply(a, member, id, "Still having trouble"); got != http.StatusForbidden {
		t.Fatalf("member reply while locked: %d", got)
	}
	if got := reply(a, admin, id, "Checking the connection"); got != http.StatusCreated {
		t.Fatalf("administrator reply while locked: %d", got)
	}
	if got := setLock(admin, false, 1); got != http.StatusConflict {
		t.Fatalf("stale unlock: %d", got)
	}
	if got := setLock(admin, false, issueOf(t, a, admin, id)["revision"]); got != http.StatusOK {
		t.Fatalf("administrator unlock: %d", got)
	}
	if got := setIssueStatus(a, admin, id, "fixed", issueOf(t, a, admin, id)["revision"]); got != http.StatusOK {
		t.Fatalf("administrator close: %d", got)
	}
	if got := reply(a, member, id, "The problem returned"); got != http.StatusCreated {
		t.Fatalf("member reply on closed issue: %d", got)
	}
	if got := issueOf(t, a, member, id)["status"]; got != "fixed" {
		t.Fatalf("status after comment: %v", got)
	}
}

func TestPrivateIssueWebhookUsesGenericNotice(t *testing.T) {
	a, s, owner, member, _ := issueSetup(t)
	newWebhookFixture(t, a)
	destination := createDestination(t, a, owner, map[string]any{"triggers": []map[string]any{
		{"trigger": noticeIssueOpened, "title": "{subject}", "message": "{reporter} {message} {problem}"},
	}})
	newIssue(t, a, member, map[string]any{"subject": "Private support request", "kind": "account", "message": "Private details"})
	var payload string
	if err := s.reader.QueryRow("SELECT body FROM notification_deliveries WHERE destination_id=?", destination).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(payload, "A private issue was reported") || !strings.Contains(payload, "Private issue #") {
		t.Fatal("generic private notice missing")
	}
	for _, value := range []string{"Private support request", "Private details", "member", "Account or sign-in"} {
		if strings.Contains(payload, value) {
			t.Errorf("private detail in webhook: %q", value)
		}
	}
}

func TestPrivateIssueKeepsFollowersInAdministratorView(t *testing.T) {
	a, s, owner, member, id := issueSetup(t)
	follower, _ := requestMember(t, a, s, owner, "follower")
	if got := followIssue(a, follower, id); got != 200 {
		t.Fatalf("follow: %d", got)
	}
	reply(a, owner, id, "Checking the report")
	if n := len(notices(t, a, follower, noticeIssueUpdated)); n != 1 {
		t.Fatalf("public notice count: %d", n)
	}
	if got := setIssueVisibility(a, member, id, "private", issueOf(t, a, member, id)["revision"]); got != 200 {
		t.Fatalf("make private: %d", got)
	}
	if got := apiRequest(a, "GET", issuePath(id), follower, nil, nil).Code; got != 404 {
		t.Fatalf("private thread response: %d", got)
	}
	reply(a, owner, id, "Update on the report")
	if n := inboxSnapshot(t, a, follower)["total"]; n != float64(0) {
		t.Fatalf("private inbox count: %v", n)
	}
	names, _ := issueThread(t, a, owner, id)["follower_names"].([]any)
	if len(names) != 1 || names[0] != "follower" {
		t.Fatalf("administrator follower list: %v", names)
	}
	if names := issueThread(t, a, member, id)["follower_names"]; names != nil {
		t.Fatalf("reporter follower list: %v", names)
	}
}

func TestIssueFollowerAccessUsesCurrentPermissions(t *testing.T) {
	a, s, owner, _, id := issueSetup(t)
	follower, _ := requestMember(t, a, s, owner, "follower")
	if got := followIssue(a, follower, id); got != 200 {
		t.Fatalf("follow: %d", got)
	}
	reply(a, owner, id, "Checking")
	activityExec(t, s, "DELETE FROM everyone_permissions WHERE permission_id='report_issues'")
	if issue := issueOf(t, a, follower, id); issue["can_post"] != false || issue["following"] != true {
		t.Fatalf("read-only follower: %v", issue)
	}
	if got := reply(a, follower, id, "Additional detail"); got != 403 {
		t.Fatalf("read-only follower reply: %d", got)
	}
	activityExec(t, s, "DELETE FROM everyone_permissions WHERE permission_id='view_issues'")
	if got := apiRequest(a, "GET", issuePath(id), follower, nil, nil).Code; got != 404 {
		t.Fatalf("thread without View Issues: %d", got)
	}
	if n := inboxSnapshot(t, a, follower)["total"]; n != float64(0) {
		t.Fatalf("inbox without View Issues: %v", n)
	}
}

func TestRetargetingDuplicatePreservesVoluntaryFollowers(t *testing.T) {
	a, s, owner, member, oldTarget := issueSetup(t)
	reporter, _ := requestMember(t, a, s, owner, "duplicate-reporter")
	voluntary, _ := requestMember(t, a, s, owner, "voluntary-follower")
	source := newIssue(t, a, reporter, connectionIssue)
	otherSource := newIssue(t, a, reporter, connectionIssue)
	newTarget := newIssue(t, a, member, connectionIssue)
	if got := followIssue(a, voluntary, oldTarget); got != 200 {
		t.Fatalf("voluntary follow: %d", got)
	}
	if got := closeAsDuplicate(a, owner, source, oldTarget, 1); got != 200 {
		t.Fatalf("link duplicate: %d", got)
	}
	if got := closeAsDuplicate(a, owner, otherSource, oldTarget, 1); got != 200 {
		t.Fatalf("link other duplicate: %d", got)
	}
	if got := closeAsDuplicate(a, owner, source, newTarget, 2); got != 200 {
		t.Fatalf("retarget duplicate: %d", got)
	}
	if issueOf(t, a, reporter, oldTarget)["following"] != true || issueOf(t, a, reporter, newTarget)["following"] != true {
		t.Fatal("retargeting did not preserve separate duplicate subscriptions")
	}
	if got := setIssueStatus(a, owner, otherSource, "open", 2); got != 200 {
		t.Fatalf("clear other link: %d", got)
	}
	if issueOf(t, a, reporter, oldTarget)["following"] != false || issueOf(t, a, voluntary, oldTarget)["following"] != true {
		t.Fatal("old target retained an inherited follow or lost a voluntary follow")
	}
}

func TestQueuedIssueWebhookUsesCurrentVisibility(t *testing.T) {
	a, s, owner, member, _ := issueSetup(t)
	webhook := newWebhookFixture(t, a)
	createDestination(t, a, owner, map[string]any{"triggers": []map[string]any{{"trigger": noticeIssueOpened}}})
	activityExec(t, s, "INSERT INTO settings(key,value) VALUES('APP_BASE_URL','https://mum.example') ON CONFLICT(key) DO UPDATE SET value=excluded.value")
	id := newIssue(t, a, member, connectionIssue)
	if got := setIssueVisibility(a, member, id, "private", 1); got != 200 {
		t.Fatalf("make private: %d", got)
	}
	if !runDelivery(t, a) {
		t.Fatal("missing webhook delivery")
	}
	messages := webhook.received()
	if len(messages) != 1 {
		t.Fatalf("webhook count: %d", len(messages))
	}
	embed := messages[0]["embeds"].([]any)[0].(map[string]any)
	if embed["title"] != "Private issue #"+strconv.FormatInt(id, 10) || embed["description"] != "A private issue was reported." ||
		embed["url"] != "https://mum.example/issues/"+strconv.FormatInt(id, 10) || embed["thumbnail"] != nil {
		t.Fatalf("private issue webhook: %v", embed)
	}
}

func TestIssueAccessMigrationKeepsDirectFollowsAndOptOuts(t *testing.T) {
	s := storeBefore(t, "066", `
INSERT INTO identities(uuid,kind) VALUES('reporter','local'),('original-reporter','local'),('follower','local'),('unsubscribed','local');
INSERT INTO user_accounts(uuid,local_username,kind,created_at,updated_at) VALUES
 ('reporter','reporter','local','earlier','earlier'),('original-reporter','original-reporter','local','earlier','earlier'),
 ('follower','follower','local','earlier','earlier'),('unsubscribed','unsubscribed','local','earlier','earlier');
INSERT INTO media_issues(id,subject,reported_by,kind,created_at,updated_at) VALUES(11,'Original','original-reporter','connection','earlier','earlier');
INSERT INTO media_issues(id,subject,reported_by,kind,state,closure_reason,duplicate_of,created_at,updated_at)
 VALUES(12,'Duplicate','reporter','connection','closed','duplicate',11,'earlier','linked');
INSERT INTO media_issue_posts(issue_id,author_uuid,kind,duplicate_of,created_at) VALUES(12,'original-reporter','duplicate',11,'linked');
INSERT INTO media_issue_followers(issue_id,user_uuid,created_at) VALUES
 (12,'follower','earlier'),(12,'unsubscribed','earlier'),(11,'follower','earlier'),(11,'reporter','linked');`)
	if n := countRows(t, s, "SELECT count(*) FROM media_issue_followers WHERE issue_id=11 AND user_uuid='follower'"); n != 1 {
		t.Fatal("direct follow was lost")
	}
	if n := countRows(t, s, "SELECT count(*) FROM media_issue_followers WHERE issue_id=11 AND user_uuid='reporter'"); n != 0 {
		t.Fatal("copied follow was kept as a direct follow")
	}
	if n := countRows(t, s, "SELECT count(*) FROM issue_subscriptions WHERE issue_id=11 AND user_uuid='reporter'"); n != 1 {
		t.Fatal("current duplicate reporter subscription was lost")
	}
	if n := countRows(t, s, "SELECT count(*) FROM issue_subscriptions WHERE issue_id=11 AND user_uuid='unsubscribed'"); n != 0 {
		t.Fatal("a former follower was subscribed again")
	}
}

func TestIssueAuthorCanReopenOnlyTheirOwnClosure(t *testing.T) {
	a, s, owner, author, id := issueSetup(t)
	admin, _ := requestMember(t, a, s, owner, "moderator", "admin")
	follower, _ := requestMember(t, a, s, owner, "follower")

	if got := setIssueStatus(a, author, id, "not_planned", 1); got != 403 {
		t.Fatalf("member closure reason: %d", got)
	}
	if got := setIssueStatus(a, author, id, "fixed", 1); got != 200 {
		t.Fatalf("author close: %d", got)
	}
	if thread := issueThread(t, a, author, id); thread["can_reopen"] != true {
		t.Fatalf("author reopen capability: %v", thread["can_reopen"])
	}
	if thread := issueThread(t, a, follower, id); thread["can_reopen"] != false {
		t.Fatalf("other member reopen capability: %v", thread["can_reopen"])
	}
	if got := reply(a, author, id, "The problem came back"); got != 201 {
		t.Fatalf("author reply: %d", got)
	}
	if status := issueOf(t, a, author, id)["status"]; status != "fixed" {
		t.Fatalf("comment changed the issue status: %v", status)
	}
	progress := map[string]any{"status": "open", "progress": "in_review", "revision": 2}
	if got := apiRequest(a, "PUT", issuePath(id)+"/status", author, progress, nil).Code; got != 403 {
		t.Fatalf("author reopen with selected progress: %d", got)
	}
	if got := setIssueStatus(a, author, id, "open", 1); got != 409 {
		t.Fatalf("author reopen with stale revision: %d", got)
	}
	if got := setIssueStatus(a, author, id, "open", 2); got != 200 {
		t.Fatalf("author reopen: %d", got)
	}
	if issue := issueOf(t, a, author, id); issue["status"] != "open" || issue["progress"] != "backlog" {
		t.Fatalf("reopened issue: %v", issue)
	}
	if opened := notices(t, a, admin, noticeIssueOpened); len(opened) != 1 || !strings.Contains(opened[0]["title"].(string), "reopened") {
		t.Fatalf("administrator reopen notice: %v", opened)
	}
	if got := setIssueStatus(a, admin, id, "fixed", 3); got != 200 {
		t.Fatalf("administrator close: %d", got)
	}
	if thread := issueThread(t, a, author, id); thread["can_reopen"] != false {
		t.Fatalf("reopen after administrator closure: %v", thread["can_reopen"])
	}
	if got := setIssueStatus(a, author, id, "open", 4); got != 403 {
		t.Fatalf("author reopened an administrator closure: %d", got)
	}
	if got := reply(a, author, id, "More information"); got != 201 {
		t.Fatalf("reply after administrator closure: %d", got)
	}
	if got := setIssueStatus(a, admin, id, "open", 4); got != 200 {
		t.Fatalf("administrator reopened an administrator closure: %d", got)
	}
	if got := setIssueStatus(a, author, id, "fixed", 5); got != 200 {
		t.Fatalf("author close again: %d", got)
	}
	if got := setIssueStatus(a, admin, id, "open", 6); got != 200 {
		t.Fatalf("administrator reopened an author closure: %d", got)
	}
}

func TestPublicMeTooListMasksPrivateAndAnonymousDuplicateSources(t *testing.T) {
	a, s, owner, viewer, target := issueSetup(t)
	privateAuthor, _ := requestMember(t, a, s, owner, "private-author")
	anonymousAuthor, _ := requestMember(t, a, s, owner, "anonymous-author")
	publicAuthor, _ := requestMember(t, a, s, owner, "public-author")
	publicFollower, _ := requestMember(t, a, s, owner, "public-follower")
	private := newIssue(t, a, privateAuthor, map[string]any{
		"subject": "Private report", "kind": "connection", "message": "Details", "visibility": "private",
	})
	anonymous := newIssue(t, a, anonymousAuthor, map[string]any{
		"subject": "Anonymous report", "kind": "connection", "message": "Details", "anonymous": true,
	})
	intermediate := newIssue(t, a, publicAuthor, connectionIssue)
	if got := followIssue(a, publicFollower, target); got != 200 {
		t.Fatalf("direct follow: %d", got)
	}
	for _, link := range [][2]int64{{private, target}, {anonymous, intermediate}, {intermediate, target}} {
		if got := closeAsDuplicate(a, owner, link[0], link[1], 1); got != 200 {
			t.Fatalf("link duplicate: %d", got)
		}
	}
	publicThread := issueThread(t, a, viewer, target)
	names, _ := publicThread["follower_names"].([]any)
	if len(names) != 2 || names[0] != "public-author" || names[1] != "public-follower" || publicThread["anonymous_followers"] != float64(2) {
		t.Fatalf("public Me too list: names=%v anonymous=%v", names, publicThread["anonymous_followers"])
	}
	if got := publicThread["issue"].(map[string]any)["followers"]; got != float64(4) {
		t.Fatalf("public count: %v", got)
	}
	adminThread := issueThread(t, a, owner, target)
	names, _ = adminThread["follower_names"].([]any)
	if len(names) != 4 || names[0] != "anonymous-author" || names[1] != "private-author" || adminThread["anonymous_followers"] != nil {
		t.Fatalf("administrator Me too list: names=%v anonymous=%v", names, adminThread["anonymous_followers"])
	}
	if got := followIssue(a, privateAuthor, target); got != 200 {
		t.Fatalf("independent direct follow: %d", got)
	}
	publicThread = issueThread(t, a, viewer, target)
	names, _ = publicThread["follower_names"].([]any)
	if len(names) != 3 || names[0] != "private-author" || publicThread["anonymous_followers"] != float64(1) {
		t.Fatalf("Me too list with direct and inherited follow: names=%v anonymous=%v", names, publicThread["anonymous_followers"])
	}
}

func TestIssueFollowerNameMigrationKeepsUnverifiedFollowsAnonymous(t *testing.T) {
	s := storeBefore(t, "067", `
UPDATE schema_migrations SET applied_at='2026-12-01T00:00:00.000000000Z' WHERE version='066_issue_access.sql';
INSERT INTO identities(uuid,kind) VALUES('reporter','local'),('earlier','local'),('later','local');
INSERT INTO user_accounts(uuid,local_username,kind,created_at,updated_at) VALUES
 ('reporter','reporter','local','2026','2026'),('earlier','earlier','local','2026','2026'),
 ('later','later','local','2026','2026');
INSERT INTO media_issues(id,subject,reported_by,kind,created_at,updated_at) VALUES(11,'Original','reporter','connection','2026','2026');
INSERT INTO media_issue_followers(issue_id,user_uuid,created_at) VALUES
 (11,'earlier','2026-11-30T00:00:00.000000000Z'),(11,'later','2026-12-02T00:00:00.000000000Z');`)
	if n := countRows(t, s, "SELECT count(*) FROM issue_subscriptions WHERE issue_id=11 AND user_uuid='earlier' AND name_public=0"); n != 1 {
		t.Fatal("older follow was lost or its name went public")
	}
	if n := countRows(t, s, "SELECT count(*) FROM issue_subscriptions WHERE issue_id=11 AND user_uuid='later' AND name_public=1"); n != 1 {
		t.Fatal("newer direct follow was lost or its name was hidden")
	}
}

func TestOriginalIssueTimelineShowsDuplicateWithViewerPrivacy(t *testing.T) {
	a, s, owner, _, original := issueSetup(t)
	reporter, _ := requestMember(t, a, s, owner, "reporter")
	viewer, _ := requestMember(t, a, s, owner, "viewer")
	duplicate := newIssue(t, a, reporter, map[string]any{
		"subject": "Private report title", "kind": "connection", "message": "Private report body", "visibility": "private",
	})
	if got := closeAsDuplicate(a, owner, duplicate, original, 1); got != 200 {
		t.Fatalf("mark duplicate: %d", got)
	}
	if got := reply(a, owner, original, "Discuss the original issue"); got != 201 {
		t.Fatalf("reply on original: %d", got)
	}
	readEvent := func(token string) map[string]any {
		t.Helper()
		thread := issueThread(t, a, token, original)
		if got := postKinds(thread); got != "message,marked_duplicate,message" {
			t.Fatalf("original timeline: %s", got)
		}
		return thread["posts"].([]any)[1].(map[string]any)
	}
	visible := readEvent(viewer)
	source := visible["duplicate_source"].(map[string]any)
	if source["id"] != float64(duplicate) || source["visibility"] != "private" || source["subject"] != nil ||
		source["status"] != "duplicate" || source["progress"] != "backlog" || visible["body"] != nil || visible["author"] != "owner" {
		t.Fatalf("member duplicate event: %v", visible)
	}
	for _, token := range []string{reporter, owner} {
		event := readEvent(token)
		if source := event["duplicate_source"].(map[string]any); source["subject"] != "Private report title" || source["status"] != "duplicate" {
			t.Fatalf("authorized source: %v", source)
		}
	}
	for _, change := range []struct {
		visibility string
		revision   int64
		subject    any
	}{
		{"public", 2, "Private report title"},
		{"private", 3, nil},
	} {
		if got := setIssueVisibility(a, owner, duplicate, change.visibility, change.revision); got != 200 {
			t.Fatalf("make duplicate %s: %d", change.visibility, got)
		}
		source := readEvent(viewer)["duplicate_source"].(map[string]any)
		if source["visibility"] != change.visibility || source["subject"] != change.subject {
			t.Fatalf("duplicate after visibility change: %v", source)
		}
	}
	moderator, _ := requestMember(t, a, s, owner, "reopening-admin", "admin")
	if got := setIssueStatus(a, moderator, duplicate, "open", 4); got != 200 {
		t.Fatalf("reopen duplicate: %d", got)
	}
	for _, token := range []string{viewer, reporter, moderator} {
		thread := issueThread(t, a, token, original)
		if got := postKinds(thread); got != "message,marked_duplicate,message,unmarked_duplicate" {
			t.Fatalf("original timeline after reopening: %s", got)
		}
		event := thread["posts"].([]any)[3].(map[string]any)
		source := event["duplicate_source"].(map[string]any)
		if event["author"] != "reopening-admin" || source["id"] != float64(duplicate) {
			t.Fatalf("unmarked duplicate event: %v", event)
		}
		if token == viewer {
			if source["subject"] != nil || source["status"] != "open" || source["progress"] != "backlog" {
				t.Fatalf("redacted private duplicate: %v", source)
			}
		} else if source["subject"] != "Private report title" || source["status"] != "open" || source["progress"] != "backlog" {
			t.Fatalf("reopened duplicate status: %v", source)
		}
	}
}

func TestIssueReplyMentionsRespectCurrentAccess(t *testing.T) {
	a, s, owner, targetReporter, target := issueSetup(t)
	reporter, _ := requestMember(t, a, s, owner, "mention-author")
	viewer, _ := requestMember(t, a, s, owner, "mention-viewer")
	source := newIssue(t, a, reporter, map[string]any{
		"subject": "Source title", "kind": "connection", "message": "Details", "visibility": "public", "anonymous": true,
	})
	if code := reply(a, reporter, source, fmt.Sprintf("Check #%d, #%d and #999999", target, target)); code != 201 {
		t.Fatalf("reply: %d", code)
	}
	if kinds := postKinds(issueThread(t, a, viewer, target)); kinds != "message,mentioned" {
		t.Fatalf("mention timeline: %s", kinds)
	}
	event := issueThread(t, a, viewer, target)["posts"].([]any)[1].(map[string]any)
	if event["author"] != anonymousName || event["mention_source"].(map[string]any)["subject"] != "Source title" {
		t.Fatalf("mention event: %v", event)
	}
	sourceThread := issueThread(t, a, viewer, source)
	if kinds := postKinds(sourceThread); kinds != "message,message" {
		t.Fatalf("source timeline: %v (%d stored posts), want opening report and reply", sourceThread["posts"], countRows(t, s, "SELECT count(*) FROM media_issue_posts WHERE issue_id=?", source))
	}
	post := sourceThread["posts"].([]any)[1].(map[string]any)
	if refs := post["mentioned_issues"].([]any); len(refs) != 1 || refs[0] != float64(target) {
		t.Fatalf("reply references: %v", refs)
	}
	if code := setIssueVisibility(a, owner, source, "private", 1); code != 200 {
		t.Fatalf("make source private: %d", code)
	}
	if code := reply(a, owner, source, fmt.Sprintf("Private moderator reply mentioning #%d", target)); code != 201 {
		t.Fatalf("admin reply: %d", code)
	}
	memberThread := issueThread(t, a, viewer, target)
	if kinds := postKinds(memberThread); kinds != "message,mentioned,mentioned" {
		t.Fatalf("redacted member timeline: %s", kinds)
	}
	for _, item := range memberThread["posts"].([]any)[1:] {
		event := item.(map[string]any)
		ref := event["mention_source"].(map[string]any)
		if ref["id"] != float64(source) || ref["visibility"] != "private" || ref["status"] != "open" || ref["progress"] != "backlog" ||
			ref["subject"] != nil || event["author"] != anonymousName || event["body"] != nil || event["mine"] != false {
			t.Fatalf("private mention metadata: %v", event)
		}
	}
	for _, token := range []string{owner, reporter} {
		event := issueThread(t, a, token, target)["posts"].([]any)[2].(map[string]any)
		if event["mention_source"].(map[string]any)["subject"] != "Source title" || event["author"] != "owner" {
			t.Fatalf("authorized mention: %v", event)
		}
	}
	if code := setIssueVisibility(a, owner, target, "private", 1); code != 200 {
		t.Fatalf("make target private: %d", code)
	}
	if kinds := postKinds(issueThread(t, a, targetReporter, target)); kinds != "message" {
		t.Fatalf("private source on private target disclosed: %s", kinds)
	}
	if code := setIssueVisibility(a, owner, source, "public", 2); code != 200 {
		t.Fatalf("make source public: %d", code)
	}
	if posts := issueThread(t, a, viewer, source)["posts"].([]any); posts[1].(map[string]any)["mentioned_issues"] != nil {
		t.Fatalf("private target was still linked: %v", posts[1])
	}
	if code := reply(a, reporter, source, fmt.Sprintf("Another #%d", target)); code != 201 {
		t.Fatalf("reply with inaccessible issue number: %d", code)
	}
	if kinds := postKinds(issueThread(t, a, owner, target)); kinds != "message,mentioned,mentioned" {
		t.Fatalf("inaccessible target created a mention: %s", kinds)
	}
}
