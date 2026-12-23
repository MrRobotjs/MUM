package main

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestIssuePermissionsSeparateReviewDeletionAndIdentity(t *testing.T) {
	a, s, owner, member, _ := issueSetup(t)
	body := maps.Clone(audioIssue)
	body["anonymous"] = true
	id := newIssue(t, a, member, body)
	body["visibility"] = "private"
	privateID := newIssue(t, a, member, body)
	review, _ := requestMember(t, a, s, owner, "reviewer", "review_issues")
	remove, _ := requestMember(t, a, s, owner, "deleter", "delete_issues")
	reveal, _ := requestMember(t, a, s, owner, "identity", "reveal_anonymous_reporters")
	for _, tc := range []struct {
		token                string
		edit, delete, reveal bool
	}{
		{review, true, false, false}, {remove, false, true, false}, {reveal, false, false, true},
	} {
		thread := issueThread(t, a, tc.token, id)
		issue := thread["issue"].(map[string]any)
		can := issue["can"].(map[string]any)
		if can["edit"] != tc.edit || can["lock"] != tc.edit || can["delete"] != tc.delete || can["see_anonymous_reporter"] != tc.reveal {
			t.Fatal(can)
		}
		name := anonymousName
		if tc.reveal {
			name = "member"
		}
		post := thread["posts"].([]any)[0].(map[string]any)
		if issue["reporter"] != name || post["author"] != name {
			t.Fatal(thread)
		}
		if (len(notices(t, a, tc.token, noticeIssueOpened)) > 0) != tc.edit {
			t.Fatal("unexpected issue notices", can)
		}
		if !tc.edit {
			if w := apiRequest(a, "GET", issuePath(privateID), tc.token, nil, nil); w.Code != 404 {
				t.Fatal(w.Code)
			}
			if w := apiRequest(a, "PUT", issuePath(id)+"/progress", tc.token, map[string]any{"progress": "todo", "revision": issue["revision"]}, nil); w.Code != 403 {
				t.Fatal(w.Code)
			}
		}
		if !tc.delete {
			if w := apiRequest(a, "DELETE", issuePath(id), tc.token, map[string]any{"revision": issue["revision"]}, nil); w.Code != 403 {
				t.Fatal(w.Code)
			}
		}
	}
	private := issueOf(t, a, review, privateID)
	if private["reporter"] != anonymousName {
		t.Fatal(private)
	}
	if w := apiRequest(a, "PUT", issuePath(privateID)+"/progress", review, map[string]any{"progress": "todo", "revision": private["revision"]}, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := apiRequest(a, "DELETE", issuePath(privateID), remove, map[string]any{"revision": 1}, nil); w.Code != 404 {
		t.Fatal(w.Code)
	}
	if w := apiRequest(a, "DELETE", issuePath(id), remove, map[string]any{"revision": issueOf(t, a, remove, id)["revision"]}, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestManageIssuesMatchesItsChildren(t *testing.T) {
	a, s, owner, _, id := issueSetup(t)
	manager, _ := requestMember(t, a, s, owner, "manager", "manage_issues")
	combined, uuid := requestMember(t, a, s, owner, "combined", "review_issues", "delete_issues", "reveal_anonymous_reporters", "view_issues", "report_issues")
	if !reflect.DeepEqual(issueCan(t, a, manager, id), issueCan(t, a, combined, id)) {
		t.Fatal("children differ from Manage Issues")
	}
	activityExec(t, s, "UPDATE user_accounts SET password_hash=NULL WHERE uuid=?", uuid)
	can := issueCan(t, a, combined, id)
	for _, flag := range []string{"edit", "lock", "delete", "see_anonymous_reporter"} {
		if can[flag] != false {
			t.Fatal(can)
		}
	}
}

func TestReviewerCannotIdentifyAnonymousReporterThroughNoticesOrMentions(t *testing.T) {
	a, s, owner, _, target := issueSetup(t)
	reviewer, _ := requestMember(t, a, s, owner, "support", "review_issues")
	reporter, _ := requestMember(t, a, s, owner, "hidden-author")
	body := maps.Clone(connectionIssue)
	body["anonymous"] = true
	id := newIssue(t, a, reporter, body)
	if code := reply(a, reporter, id, fmt.Sprintf("Related to #%d", target)); code != 201 {
		t.Fatal(code)
	}
	for _, kind := range []string{noticeIssueOpened, noticeIssueReply} {
		found := false
		for _, n := range notices(t, a, reviewer, kind) {
			if n["link"] == fmt.Sprintf("/issues/%d", id) {
				found = true
				if !strings.HasPrefix(n["message"].(string), anonymousName+" ") {
					t.Fatal(n)
				}
			}
		}
		if !found {
			t.Fatal("missing notice", kind)
		}
	}
	for token, name := range map[string]string{reviewer: anonymousName, owner: "hidden-author"} {
		event := issueThread(t, a, token, target)["posts"].([]any)[1].(map[string]any)
		if event["author"] != name {
			t.Fatal(event)
		}
	}
}

func TestIssuePermissionUpgrade(t *testing.T) {
	s := storeBefore(t, "105", `DELETE FROM everyone_permissions;
 INSERT INTO everyone_permissions(permission_id) VALUES ('view_issues'),('report_issues');
 INSERT INTO identities(uuid,kind) VALUES ('manager','local'),('member','local');
 INSERT INTO user_accounts(uuid,kind,local_username,password_hash,created_at,updated_at) VALUES
 ('manager','local','manager','fixture','now','now'),('member','local','member','fixture','now','now');
 INSERT INTO admin_roles(id,name,position) VALUES('support','Support',10);
 INSERT INTO admin_role_permissions VALUES('support','manage_issues');
 INSERT INTO admin_privileges VALUES('manager','support');`)
	for user, want := range map[string][]string{
		"manager": {"delete_issues", "manage_issues", "report_issues", "reveal_anonymous_reporters", "review_issues", "view_issues"},
		"member":  {"report_issues", "view_issues"},
	} {
		held, err := heldPermissions(t.Context(), s.reader, user)
		if err != nil || !slices.Equal(held, want) {
			t.Fatal(user, held, err)
		}
	}
}
