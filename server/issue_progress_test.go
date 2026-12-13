package main

import (
	"strings"
	"testing"
)

func TestIssueProgressTransitions(t *testing.T) {
	a, _, owner, member, id := issueSetup(t)
	issue := issueThread(t, a, member, id)["issue"].(map[string]any)
	if issue["progress"] != "open" {
		t.Fatalf("new issue progress: %v", issue["progress"])
	}
	body := map[string]any{"progress": "in_progress", "revision": issue["revision"]}
	if got := apiRequest(a, "PUT", issuePath(id)+"/progress", member, body, nil).Code; got != 403 {
		t.Fatalf("member progress: %d", got)
	}
	if got := apiRequest(a, "PUT", issuePath(id)+"/progress", owner, body, nil).Code; got != 200 {
		t.Fatalf("owner progress: %d", got)
	}
	progressNotices := notices(t, a, member, noticeIssueUpdated)
	if len(progressNotices) != 1 || !strings.Contains(progressNotices[0]["message"].(string), "In progress") {
		t.Fatalf("progress notice: %v", progressNotices)
	}
	thread := issueThread(t, a, member, id)
	if postKinds(thread) != "message,progress" {
		t.Fatalf("progress history: %s", postKinds(thread))
	}
	issue = thread["issue"].(map[string]any)
	if issue["progress"] != "in_progress" || issue["status"] != "open" {
		t.Fatalf("progress changed lifecycle: %v", issue)
	}
	if len(issueList(t, a, owner, "?status=open")) != 1 {
		t.Fatal("progress issue missing from open filter")
	}
	if got := setIssueStatus(a, owner, id, "fixed", issue["revision"]); got != 200 {
		t.Fatalf("close: %d", got)
	}
	issue = issueThread(t, a, owner, id)["issue"].(map[string]any)
	if got := setIssueStatus(a, owner, id, "open", issue["revision"]); got != 200 {
		t.Fatalf("reopen: %d", got)
	}
	issue = issueThread(t, a, owner, id)["issue"].(map[string]any)
	if issue["progress"] != "in_progress" {
		t.Fatalf("progress not restored: %v", issue["progress"])
	}
}
func TestIssueLifecycleMigration(t *testing.T) {
	s := storeBefore(t, "062", `
INSERT INTO identities(uuid,kind) VALUES('owner-1','owner');
INSERT INTO user_accounts(uuid,kind,local_username,password_hash,created_at,updated_at) VALUES('owner-1','owner','owner','h','2026','2026');
INSERT INTO media_issues(id,subject,reported_by,kind,status,progress,created_at,updated_at) VALUES(4,'Buffering','owner-1','playback','fixed','in_progress','2026','2026');
INSERT INTO media_issues(id,subject,reported_by,kind,status,progress,duplicate_of,created_at,updated_at) VALUES(5,'Duplicate','owner-1','playback','duplicate','todo',4,'2026','2026');
INSERT INTO media_issue_followers(issue_id,user_uuid,created_at) VALUES(4,'owner-1','2026');
INSERT INTO media_issue_posts(id,issue_id,author_uuid,kind,body,created_at) VALUES(7,4,'owner-1','message','It stops','2026');
INSERT INTO admin_notifications(id,notification_type,audience,issue_id) VALUES(9,'ISSUE_OPENED','administrators',4);
INSERT INTO admin_notification_receipts(user_uuid,notification_id,is_read) VALUES('owner-1',9,1);`)
	if countRows(t, s, "SELECT count(*) FROM media_issues WHERE id=4 AND state='closed' AND closure_reason='done' AND progress='in_progress'") != 1 {
		t.Fatal("issue lifecycle not preserved")
	}
	if countRows(t, s, "SELECT count(*) FROM media_issues WHERE id=5 AND state='closed' AND closure_reason='duplicate' AND duplicate_of=4") != 1 {
		t.Fatal("duplicate link not preserved")
	}
	if countRows(t, s, "SELECT count(*) FROM media_issue_followers WHERE issue_id=4 AND user_uuid='owner-1'") != 1 {
		t.Fatal("follower not preserved")
	}
	if countRows(t, s, "SELECT count(*) FROM media_issue_posts WHERE id=7 AND issue_id=4") != 1 {
		t.Fatal("issue posts not preserved")
	}
	if countRows(t, s, "SELECT count(*) FROM admin_notification_receipts WHERE notification_id=9") != 1 {
		t.Fatal("issue notice receipts not preserved")
	}
}
