package main

import (
	"database/sql"
	"fmt"
	"maps"
	"net/http"
	"testing"
)

func TestIssuePostRevisionTextAndPrivateAccess(t *testing.T) {
	a, s, owner, author, issue := issueSetup(t)
	reader, _ := requestMember(t, a, s, owner, "revision-reader")
	opening := issueThread(t, a, author, issue)["posts"].([]any)[0].(map[string]any)
	original := opening["body"].(string)
	path := fmt.Sprintf("/api/issues/%d/posts/%.0f", issue, opening["id"])
	for index, text := range []string{"First edit", "Second edit"} {
		got := apiRequest(a, "PATCH", path, author, map[string]any{"message": text, "revision": index + 1}, nil)
		if got.Code != http.StatusOK {
			t.Fatalf("edit returned %d: %s", got.Code, got.Body)
		}
	}
	assertVersion := func(token string, revision int, body, previous any) {
		t.Helper()
		got := apiRequest(a, "GET", fmt.Sprintf("%s/edits/%d", path, revision), token, nil, nil)
		if got.Code != http.StatusOK {
			t.Fatalf("revision %d returned %d: %s", revision, got.Code, got.Body)
		}
		data := responseData(t, got)
		if data["body"] != body || data["previous_body"] != previous {
			t.Fatalf("unexpected revision %d: %v", revision, data)
		}
	}
	assertVersion(reader, 1, original, nil)
	assertVersion(reader, 2, "First edit", original)
	assertVersion(reader, 3, "Second edit", "First edit")
	if got := apiRequest(a, "GET", path+"/edits/4", reader, nil, nil); got.Code != http.StatusNotFound {
		t.Fatalf("missing revision returned %d", got.Code)
	}

	if err := s.write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.ExecContext(t.Context(), "UPDATE media_issue_post_edits SET previous_body=NULL WHERE post_id=? AND revision=2", opening["id"])
		return err
	}); err != nil {
		t.Fatal(err)
	}
	assertVersion(reader, 1, nil, nil)
	assertVersion(reader, 2, "First edit", nil)
	thread := issueThread(t, a, owner, issue)
	revision := thread["issue"].(map[string]any)["revision"]
	got := apiRequest(a, "PUT", fmt.Sprintf("/api/issues/%d/visibility", issue), owner, map[string]any{"visibility": "private", "revision": revision}, nil)
	if got.Code != http.StatusOK {
		t.Fatalf("visibility returned %d: %s", got.Code, got.Body)
	}
	if got := apiRequest(a, "GET", path+"/edits/2", reader, nil, nil); got.Code != http.StatusNotFound {
		t.Fatalf("private version returned %d", got.Code)
	}
	assertVersion(owner, 3, "Second edit", "First edit")
}

func TestIssuePostEditsRespectOwnershipAndAnonymity(t *testing.T) {
	a, s, _, owner, author, _, _ := avatarSetup(t)
	reader, _ := requestMember(t, a, s, owner, "reader")
	input := maps.Clone(connectionIssue)
	input["anonymous"] = true
	issue := newIssue(t, a, author, input)
	otherIssue := newIssue(t, a, owner, connectionIssue)
	if status := reply(a, author, issue, "My comment"); status != 201 {
		t.Fatal(status)
	}
	if status := reply(a, owner, issue, "Admin comment"); status != 201 {
		t.Fatal(status)
	}
	posts := issueThread(t, a, owner, issue)["posts"].([]any)
	postPath := func(index int) string {
		return fmt.Sprintf("/api/issues/%d/posts/%.0f", issue, posts[index].(map[string]any)["id"])
	}
	edit := func(path, token string, revision int, message string, expected int) {
		t.Helper()
		got := apiRequest(a, "PATCH", path, token, map[string]any{"message": message, "revision": revision}, nil)
		if got.Code != expected {
			t.Fatalf("edit returned %d, want %d: %s", got.Code, expected, got.Body)
		}
	}
	history := func(token, path string, expected int) []any {
		t.Helper()
		got := apiRequest(a, "GET", path+"/edits", token, nil, nil)
		if got.Code != expected {
			t.Fatalf("history returned %d, want %d: %s", got.Code, expected, got.Body)
		}
		if expected == 200 {
			return responseData(t, got)["edits"].([]any)
		}
		return nil
	}
	edit(postPath(0), reader, 1, "Unauthorized", http.StatusForbidden)
	edit(postPath(2), author, 1, "Not my comment", http.StatusForbidden)
	edit(fmt.Sprintf("/api/issues/%d/posts/%.0f", otherIssue, posts[0].(map[string]any)["id"]), owner, 1, "Wrong thread", http.StatusNotFound)
	edit(postPath(0), author, 1, "Edited opening report", http.StatusOK)
	edit(postPath(0), owner, 1, "Stale draft", http.StatusConflict)
	edit(postPath(0), owner, 2, "Admin edited opening report", http.StatusOK)
	edit(postPath(0), owner, 3, "Admin edited opening report", http.StatusOK)
	edit(postPath(1), author, 1, fmt.Sprintf("Edited comment references #%d", otherIssue), http.StatusOK)

	visible := issueThread(t, a, reader, issue)["posts"].([]any)
	if post := visible[0].(map[string]any); post["body"] != "Admin edited opening report" || post["revision"] != float64(3) || post["can_edit"] != nil || post["last_editor"] != "owner" {
		t.Fatal(post)
	}
	if post := visible[1].(map[string]any); len(post["mentioned_issues"].([]any)) != 1 || post["last_editor"] != "Anonymous" {
		t.Fatal(post)
	}
	for _, token := range []string{owner, author} {
		if post := issueThread(t, a, token, issue)["posts"].([]any)[1].(map[string]any); post["last_editor"] != "viewer" {
			t.Fatal(post)
		}
	}
	edit(postPath(1), author, 2, "Edited comment without a reference", http.StatusOK)
	if post := issueThread(t, a, reader, issue)["posts"].([]any)[1].(map[string]any); post["mentioned_issues"] != nil {
		t.Fatal(post)
	}
	for token, editor := range map[string]string{reader: "Anonymous", author: "viewer", owner: "viewer"} {
		edits := history(token, postPath(0), http.StatusOK)
		if len(edits) != 2 || edits[0].(map[string]any)["editor"] != "owner" || edits[1].(map[string]any)["editor"] != editor {
			t.Fatal(edits)
		}
	}
	thread := issueThread(t, a, owner, issue)
	revision := thread["issue"].(map[string]any)["revision"]
	got := apiRequest(a, "PUT", fmt.Sprintf("/api/issues/%d/conversation-lock", issue), owner, map[string]any{"locked": true, "revision": revision}, nil)
	if got.Code != http.StatusOK {
		t.Fatalf("lock returned %d: %s", got.Code, got.Body)
	}
	edit(postPath(0), author, 3, "Locked edit", http.StatusForbidden)
	edit(postPath(0), owner, 3, "Admin can edit locked messages", http.StatusOK)
	thread = issueThread(t, a, owner, issue)
	revision = thread["issue"].(map[string]any)["revision"]
	got = apiRequest(a, "PUT", fmt.Sprintf("/api/issues/%d/visibility", issue), owner, map[string]any{"visibility": "private", "revision": revision}, nil)
	if got.Code != http.StatusOK {
		t.Fatalf("visibility returned %d: %s", got.Code, got.Body)
	}
	history(reader, postPath(0), http.StatusNotFound)
	history(owner, postPath(0), http.StatusOK)
}

func TestIssuePostEditHistoryPagesByRevision(t *testing.T) {
	a, _, owner, author, issue := issueSetup(t)
	opening := issueThread(t, a, author, issue)["posts"].([]any)[0].(map[string]any)
	path := fmt.Sprintf("/api/issues/%d/posts/%.0f", issue, opening["id"])
	for revision := 1; revision <= 22; revision++ {
		got := apiRequest(a, "PATCH", path, author, map[string]any{"message": fmt.Sprintf("Revision %d", revision+1), "revision": revision}, nil)
		if got.Code != http.StatusOK {
			t.Fatalf("edit %d returned %d: %s", revision, got.Code, got.Body)
		}
	}
	first := responseData(t, apiRequest(a, "GET", path+"/edits", owner, nil, nil))
	edits := first["edits"].([]any)
	if len(edits) != 20 || first["next_before"] != float64(4) || edits[0].(map[string]any)["revision"] != float64(23) {
		t.Fatal(first)
	}
	second := responseData(t, apiRequest(a, "GET", path+"/edits?before=4", owner, nil, nil))
	edits = second["edits"].([]any)
	if len(edits) != 2 || second["next_before"] != nil || edits[0].(map[string]any)["revision"] != float64(3) || edits[1].(map[string]any)["revision"] != float64(2) {
		t.Fatal(second)
	}
	if len(edits[0].(map[string]any)) != 3 {
		t.Fatal("history must expose only the revision, editor and timestamp", edits)
	}
}
