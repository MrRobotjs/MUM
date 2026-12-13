package main

import (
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
	agent := createAgent(t, a, owner, map[string]any{"triggers": []map[string]any{
		{"trigger": noticeIssueOpened, "title": "{subject}", "message": "{reporter} {message} {problem}"},
	}})
	newIssue(t, a, member, map[string]any{"subject": "Private support request", "kind": "account", "message": "Private details"})
	var payload string
	if err := s.reader.QueryRow("SELECT body FROM notification_deliveries WHERE agent_id=?", agent).Scan(&payload); err != nil {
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
	createAgent(t, a, owner, map[string]any{"triggers": []map[string]any{{"trigger": noticeIssueOpened}}})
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
