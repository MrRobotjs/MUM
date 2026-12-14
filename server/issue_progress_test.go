package main

import "testing"

func TestIssueProgressTransitions(t *testing.T) {
	a, _, owner, member, id := issueSetup(t)
	issue := issueThread(t, a, member, id)["issue"].(map[string]any)
	if issue["progress"] != "backlog" {
		t.Fatalf("new issue progress: %v", issue["progress"])
	}
	if got := setIssueStatus(a, owner, id, "wont_fix", issue["revision"]); got != 400 {
		t.Fatalf("obsolete status accepted: %d", got)
	}
	body := map[string]any{"progress": "in_progress", "revision": issue["revision"]}
	if got := apiRequest(a, "PUT", issuePath(id)+"/progress", member, body, nil).Code; got != 403 {
		t.Fatalf("member progress: %d", got)
	}
	if got := apiRequest(a, "PUT", issuePath(id)+"/progress", owner, body, nil).Code; got != 200 {
		t.Fatalf("owner progress: %d", got)
	}
	progressNotices := notices(t, a, member, noticeIssueUpdated)
	if len(progressNotices) != 0 {
		t.Fatalf("progress should not notify: %v", progressNotices)
	}
	thread := issueThread(t, a, member, id)
	if postKinds(thread) != "message" {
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
	if issue["progress"] != "backlog" {
		t.Fatalf("reopen did not default to backlog: %v", issue["progress"])
	}
	if got := setIssueStatus(a, owner, id, "fixed", issue["revision"]); got != 200 {
		t.Fatalf("close again: %d", got)
	}
	issue = issueThread(t, a, owner, id)["issue"].(map[string]any)
	if got := apiRequest(a, "PUT", issuePath(id)+"/status", owner, map[string]any{"status": "open", "progress": "open", "revision": issue["revision"]}, nil).Code; got != 400 {
		t.Fatalf("invalid progress: %d", got)
	}
	if got := apiRequest(a, "PUT", issuePath(id)+"/status", owner, map[string]any{"status": "open", "progress": "todo", "revision": 1}, nil).Code; got != 409 {
		t.Fatalf("stale reopen: %d", got)
	}
	if got := apiRequest(a, "PUT", issuePath(id)+"/status", owner, map[string]any{"status": "open", "progress": "in_review", "revision": issue["revision"]}, nil).Code; got != 200 {
		t.Fatalf("reopen selected stage: %d", got)
	}
	issue = issueThread(t, a, owner, id)["issue"].(map[string]any)
	if issue["progress"] != "in_review" {
		t.Fatalf("selected reopen progress: %v", issue["progress"])
	}
	if kinds := postKinds(issueThread(t, a, owner, id)); kinds != "message,fixed,reopened,fixed,reopened" {
		t.Fatalf("reopen history: %s", kinds)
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
func TestReplyPreservesClosedIssueProgress(t *testing.T) {
	a, _, owner, member, id := issueSetup(t)
	issue := issueThread(t, a, owner, id)["issue"].(map[string]any)
	if got := apiRequest(a, "PUT", issuePath(id)+"/progress", owner, map[string]any{"progress": "todo", "revision": issue["revision"]}, nil).Code; got != 200 {
		t.Fatalf("progress: %d", got)
	}
	issue = issueThread(t, a, owner, id)["issue"].(map[string]any)
	if got := setIssueStatus(a, owner, id, "fixed", issue["revision"]); got != 200 {
		t.Fatalf("close: %d", got)
	}
	if got := reply(a, member, id, "Still broken"); got != 201 {
		t.Fatalf("reply: %d", got)
	}
	issue = issueThread(t, a, member, id)["issue"].(map[string]any)
	if issue["status"] != "fixed" || issue["progress"] != "todo" {
		t.Fatalf("reply changed the lifecycle: %v", issue)
	}
}

func TestIssueBacklogMigrationKeepsHistory(t *testing.T) {
	s := storeBefore(t, "063", `
INSERT INTO identities(uuid,kind) VALUES('owner-1','owner');
INSERT INTO user_accounts(uuid,kind,local_username,password_hash,created_at,updated_at) VALUES('owner-1','owner','owner','h','2026','2026');
INSERT INTO media_issues(id,subject,reported_by,kind,state,progress,created_at,updated_at) VALUES(4,'One','owner-1','playback','open','open','2026','2026'),(5,'Two','owner-1','playback','open','todo','2026','2026');
INSERT INTO media_issue_followers(issue_id,user_uuid,created_at) VALUES(4,'owner-1','2026');
INSERT INTO media_issue_posts(id,issue_id,author_uuid,kind,body,created_at) VALUES(7,4,'owner-1','progress','open','2026');
INSERT INTO admin_notifications(id,notification_type,audience,issue_id) VALUES(9,'ISSUE_OPENED','administrators',4);
INSERT INTO admin_notification_receipts(user_uuid,notification_id,is_read) VALUES('owner-1',9,1);`)
	if countRows(t, s, "SELECT count(*) FROM media_issues WHERE (id=4 AND progress='backlog') OR (id=5 AND progress='todo')") != 2 {
		t.Fatal("progress stages not migrated")
	}
	if countRows(t, s, "SELECT count(*) FROM media_issue_posts WHERE id=7 AND kind='progress' AND body='open'") != 1 {
		t.Fatal("history not preserved")
	}
	if countRows(t, s, "SELECT count(*) FROM media_issue_followers WHERE issue_id=4") != 1 || countRows(t, s, "SELECT count(*) FROM admin_notification_receipts WHERE notification_id=9") != 1 {
		t.Fatal("relationships not preserved")
	}
}
func TestIssueClosedResolutionChanges(t *testing.T) {
	a, s, owner, member, original := issueSetup(t)
	id := newIssue(t, a, member, connectionIssue)
	if got := setIssueStatus(a, owner, id, "fixed", 1); got != 200 {
		t.Fatalf("close: %d", got)
	}
	issue := issueOf(t, a, owner, id)
	if got := setIssueStatus(a, member, id, "not_planned", issue["revision"]); got != 403 {
		t.Fatalf("member changed resolution: %d", got)
	}
	if got := setIssueStatus(a, owner, id, "not_planned", 1); got != 409 {
		t.Fatalf("stale change: %d", got)
	}
	if got := setIssueStatus(a, owner, id, "not_planned", issue["revision"]); got != 200 {
		t.Fatalf("not planned: %d", got)
	}
	issue = issueOf(t, a, owner, id)
	if issue["status"] != "not_planned" || countRows(t, s, "SELECT count(*) FROM media_issues WHERE state='closed' AND id=?", id) != 1 {
		t.Fatalf("issue reopened: %v", issue)
	}
	if got := setIssueStatus(a, member, id, "fixed", issue["revision"]); got != 403 {
		t.Fatalf("member changed closed resolution: %d", got)
	}
	if got := closeAsDuplicate(a, owner, id, original, issue["revision"]); got != 200 {
		t.Fatalf("duplicate: %d", got)
	}
	issue = issueOf(t, a, owner, id)
	if issue["status"] != "duplicate" || issue["duplicate_of"] != float64(original) {
		t.Fatalf("duplicate issue: %v", issue)
	}
	if got := setIssueStatus(a, owner, id, "fixed", issue["revision"]); got != 200 {
		t.Fatalf("done: %d", got)
	}
	issue = issueOf(t, a, owner, id)
	if issue["status"] != "fixed" || issue["duplicate_of"] != nil {
		t.Fatalf("duplicate link not cleared: %v", issue)
	}
	if kinds := postKinds(issueThread(t, a, owner, id)); kinds != "message,fixed,not_planned,duplicate,fixed" {
		t.Fatalf("resolution history: %s", kinds)
	}
	if kinds := postKinds(issueThread(t, a, owner, original)); kinds != "message,marked_duplicate,unmarked_duplicate" {
		t.Fatalf("original after closed resolution change: %s", kinds)
	}
}
func TestIssueNotPlannedMigration(t *testing.T) {
	s := storeBefore(t, "064", `
INSERT INTO identities(uuid,kind) VALUES('owner-1','owner');
INSERT INTO user_accounts(uuid,kind,local_username,password_hash,created_at,updated_at) VALUES('owner-1','owner','owner','h','2026','2026');
INSERT INTO media_issues(id,subject,reported_by,kind,state,closure_reason,progress,created_at,updated_at) VALUES(4,'One','owner-1','playback','closed','not_planned','backlog','2026','2026');
INSERT INTO media_issue_posts(id,issue_id,author_uuid,kind,body,created_at) VALUES(7,4,'owner-1','wont_fix',NULL,'2026'),(8,4,'owner-1','message','Details','2026');`)
	if countRows(t, s, "SELECT count(*) FROM media_issue_posts WHERE id=7 AND kind='not_planned'") != 1 {
		t.Fatal("resolution history not renamed")
	}
	if countRows(t, s, "SELECT count(*) FROM media_issue_posts WHERE id=8 AND body='Details'") != 1 {
		t.Fatal("comment not preserved")
	}
}
func TestIssueDuplicateTargetChange(t *testing.T) {
	a, _, owner, member, first := issueSetup(t)
	second := newIssue(t, a, member, connectionIssue)
	id := newIssue(t, a, member, connectionIssue)
	if got := closeAsDuplicate(a, owner, id, first, 1); got != 200 {
		t.Fatalf("first duplicate: %d", got)
	}
	issue := issueOf(t, a, owner, id)
	if got := closeAsDuplicate(a, owner, id, first, issue["revision"]); got != 409 {
		t.Fatalf("unchanged target: %d", got)
	}
	if got := closeAsDuplicate(a, owner, id, second, issue["revision"]); got != 200 {
		t.Fatalf("change target: %d", got)
	}
	thread := issueThread(t, a, owner, id)
	issue = thread["issue"].(map[string]any)
	if issue["status"] != "duplicate" || issue["duplicate_of"] != float64(second) || postKinds(thread) != "message,duplicate,duplicate" {
		t.Fatalf("duplicate history: %v", thread)
	}
	if kinds := postKinds(issueThread(t, a, owner, first)); kinds != "message,marked_duplicate,unmarked_duplicate" {
		t.Fatalf("previous original after retargeting: %s", kinds)
	}
	if kinds := postKinds(issueThread(t, a, owner, second)); kinds != "message,marked_duplicate" {
		t.Fatalf("new original after retargeting: %s", kinds)
	}
}
func TestIssueThreadActorRuns(t *testing.T) {
	a, s, owner, _, id := issueSetup(t)
	var ownerID, memberID string
	if err := s.reader.QueryRow("SELECT uuid FROM user_accounts WHERE kind='owner'").Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	if err := s.reader.QueryRow("SELECT uuid FROM user_accounts WHERE local_username='member'").Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	activityExec(t, s, "INSERT INTO media_issue_posts(issue_id,author_uuid,kind,created_at) VALUES(?,?,'fixed','2026'),(?,?,'reopened','2026'),(?,?,'fixed','2026'),(?,NULL,'reopened','2026')", id, ownerID, id, ownerID, id, memberID, id)
	thread := issueThread(t, a, owner, id)
	posts := thread["posts"].([]any)
	first := posts[1].(map[string]any)
	second := posts[2].(map[string]any)
	third := posts[3].(map[string]any)
	deleted := posts[4].(map[string]any)
	if first["actor_run"] == nil || first["actor_run"] != second["actor_run"] || first["actor_run"] == third["actor_run"] || deleted["actor_run"] != nil {
		t.Fatalf("actor groups: %v", posts)
	}
	activityExec(t, s, "UPDATE media_issues SET anonymous=1 WHERE id=?", id)
	other, _ := requestMember(t, a, s, owner, "other")
	masked := issueThread(t, a, other, id)["posts"].([]any)
	if masked[0].(map[string]any)["author"] != "Anonymous" || masked[3].(map[string]any)["author"] != "Anonymous" {
		t.Fatalf("anonymous actor exposed: %v", masked)
	}
	for _, entry := range masked {
		if _, ok := entry.(map[string]any)["author_uuid"]; ok {
			t.Fatal("actor identity exposed")
		}
	}
}
