package main

import "testing"

func TestDeleteIssueRequiresAdministratorAndCurrentRevision(t *testing.T) {
	a, s, owner, member, id := issueSetup(t)
	duplicate := newIssue(t, a, member, connectionIssue)
	if got := closeAsDuplicate(a, owner, duplicate, id, 1); got != 200 {
		t.Fatalf("close duplicate: %d", got)
	}
	if got := apiRequest(a, "DELETE", issuePath(id), member, map[string]any{"revision": 1}, nil).Code; got != 403 {
		t.Fatalf("member deletion: %d", got)
	}
	if got := apiRequest(a, "DELETE", issuePath(id), owner, map[string]any{"revision": 2}, nil).Code; got != 409 {
		t.Fatalf("stale deletion: %d", got)
	}
	if got := apiRequest(a, "DELETE", issuePath(id), owner, map[string]any{"revision": 1}, nil).Code; got != 200 {
		t.Fatalf("administrator deletion: %d", got)
	}
	if countRows(t, s, "SELECT count(*) FROM media_issues WHERE id=?", id) != 0 || countRows(t, s, "SELECT count(*) FROM media_issue_posts WHERE issue_id=?", id) != 0 {
		t.Fatal("issue or posts remain")
	}
	if countRows(t, s, "SELECT count(*) FROM media_issues WHERE id=? AND state='closed' AND closure_reason='duplicate' AND duplicate_of IS NULL AND revision=3", duplicate) != 1 {
		t.Fatal("duplicate was not retained and revised")
	}
	if got := apiRequest(a, "GET", issuePath(id), owner, nil, nil).Code; got != 404 {
		t.Fatalf("deleted issue: %d", got)
	}
	if got := apiRequest(a, "DELETE", issuePath(duplicate), owner, map[string]any{"revision": 3}, nil).Code; got != 200 {
		t.Fatalf("delete latest issue: %d", got)
	}
	if next := newIssue(t, a, member, connectionIssue); next <= duplicate {
		t.Fatalf("deleted issue number reused: %d", next)
	}
}

func TestDuplicateTimelineShowsAccessibleCurrentTarget(t *testing.T) {
	a, s, owner, member, _ := issueSetup(t)
	other, _ := requestMember(t, a, s, owner, "other")
	original := newIssue(t, a, member, map[string]any{"subject": "Private target", "kind": "account", "message": "Locked out"})
	duplicate := newIssue(t, a, member, connectionIssue)
	if got := closeAsDuplicate(a, owner, duplicate, original, 1); got != 200 {
		t.Fatalf("duplicate: %d", got)
	}
	activityExec(t, s, "INSERT INTO media_issue_followers(issue_id,user_uuid,created_at) SELECT ?,uuid,'2026' FROM user_accounts WHERE local_username='other'", duplicate)
	post := issueThread(t, a, other, duplicate)["posts"].([]any)[1].(map[string]any)
	if post["duplicate_subject"] != nil || post["duplicate_private"] != true || post["duplicate_status"] != "open" || post["duplicate_progress"] != "backlog" {
		t.Fatalf("redacted private target: %v", post)
	}
	post = issueThread(t, a, owner, duplicate)["posts"].([]any)[1].(map[string]any)
	if post["duplicate_subject"] != "Private target" || post["duplicate_status"] != "open" || post["duplicate_progress"] != "backlog" {
		t.Fatalf("target details: %v", post)
	}
	if got := setIssueStatus(a, owner, original, "fixed", 1); got != 200 {
		t.Fatalf("close target: %d", got)
	}
	post = issueThread(t, a, owner, duplicate)["posts"].([]any)[1].(map[string]any)
	if post["duplicate_status"] != "fixed" {
		t.Fatalf("target status not current: %v", post)
	}
}
