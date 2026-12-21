package main

import (
	"maps"
	"testing"
)

// moderatorSetup has a member's anonymous issue and a Manage Issues holder.
func moderatorSetup(t *testing.T) (*App, *Store, string, string, string, int64) {
	t.Helper()
	a, s, owner, member, _ := issueSetup(t)
	body := maps.Clone(audioIssue)
	body["anonymous"] = true
	id := newIssue(t, a, member, body)
	moderator, moderatorID := requestMember(t, a, s, owner, "moderator", "manage_issues")
	return a, s, member, moderator, moderatorID, id
}

func TestManageIssuesHoldersLookAfterIssues(t *testing.T) {
	a, _, member, moderator, _, id := moderatorSetup(t)
	if w := apiRequest(a, "GET", "/api/issues/summary", member, nil, nil); w.Code != 403 {
		t.Fatal("a member read the open count", w.Code)
	}
	if w := apiRequest(a, "GET", "/api/issues/summary", moderator, nil, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	issue := issueThread(t, a, moderator, id)["issue"].(map[string]any)
	if issue["reporter"] != "member" {
		t.Fatal("a moderator can't see who reported an anonymous issue", issue)
	}
	if got := apiRequest(a, "PUT", issuePath(id)+"/progress", moderator, map[string]any{"progress": "todo", "revision": issue["revision"]}, nil).Code; got != 200 {
		t.Fatal("a moderator couldn't move an issue along", got)
	}
	issue = issueThread(t, a, moderator, id)["issue"].(map[string]any)
	if got := apiRequest(a, "DELETE", issuePath(id), moderator, map[string]any{"revision": issue["revision"]}, nil).Code; got != 200 {
		t.Fatal("a moderator couldn't delete an issue", got)
	}
}

func TestManageIssuesHoldersGetTheIssueNotices(t *testing.T) {
	a, _, _, moderator, _, _ := moderatorSetup(t)
	if opened := notices(t, a, moderator, noticeIssueOpened); len(opened) != 2 {
		t.Fatal("a moderator didn't get the new-issue notices", opened)
	}
	if pending := notices(t, a, moderator, noticeRequestPending); len(pending) != 0 {
		t.Fatal("a moderator got request notices", pending)
	}
}

func TestManageIssuesNeedsAMUMPassword(t *testing.T) {
	a, s, _, moderator, moderatorID, _ := moderatorSetup(t)
	activityExec(t, s, "UPDATE user_accounts SET password_hash=NULL WHERE uuid=?", moderatorID)
	if w := apiRequest(a, "GET", "/api/issues/summary", moderator, nil, nil); w.Code != 403 {
		t.Fatal("Manage Issues worked without a MUM password", w.Code)
	}
}

func postRole(post any) any {
	role, _ := post.(map[string]any)["role"].(map[string]any)
	if role == nil {
		return nil
	}
	return role["name"]
}

func TestIssuePostsShowTheAuthorsHighestRole(t *testing.T) {
	a, s, owner, member, _ := issueSetup(t)
	moderator, _ := requestMember(t, a, s, owner, "moderator", "manage_issues")
	reporter, _ := requestMember(t, a, s, owner, "reporter", "report_issues")
	body := maps.Clone(audioIssue)
	body["anonymous"] = true
	id := newIssue(t, a, reporter, body)
	if code := reply(a, moderator, id, "Looking at it"); code != 201 {
		t.Fatal(code)
	}
	if code := reply(a, owner, id, "Thanks"); code != 201 {
		t.Fatal(code)
	}
	posts := issueThread(t, a, moderator, id)["posts"].([]any)
	if got := []any{postRole(posts[0]), postRole(posts[1]), postRole(posts[2])}; got[0] != "Requesters reporter" || got[1] != "Requesters moderator" || got[2] != nil {
		t.Fatal("roles on posts", got)
	}
	owned := []any{posts[0].(map[string]any)["owner"], posts[1].(map[string]any)["owner"], posts[2].(map[string]any)["owner"]}
	if owned[0] != false || owned[1] != false || owned[2] != true {
		t.Fatal("the owner's posts should say so", owned)
	}
	if role := postRole(issueThread(t, a, member, id)["posts"].([]any)[0]); role != nil {
		t.Fatal("an anonymous reporter's role gives them away", role)
	}
}
