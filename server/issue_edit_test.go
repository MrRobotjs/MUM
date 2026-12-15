package main

import (
	"net/http"
	"testing"
)

func TestEditIssueChangesMetadataAndPreservesIssuePrivacy(t *testing.T) {
	a, s, owner, author, _ := issueSetup(t)
	catalogueTitle(t, s, "show", 1399, nil)
	reader, _ := requestMember(t, a, s, owner, "issue-edit-reader")
	id := newIssue(t, a, author, connectionIssue)
	path := issuePath(id)
	edit := func(token string, body map[string]any, status int) {
		t.Helper()
		w := apiRequest(a, "PATCH", path, token, body, nil)
		if w.Code != status {
			t.Fatalf("edit returned %d, want %d: %s", w.Code, status, w.Body)
		}
	}
	attach := map[string]any{"subject": "Sound is missing", "kind": "audio", "revision": 1,
		"attachment": map[string]any{"media_type": "movie", "tmdb_id": 603}}
	edit(reader, attach, http.StatusForbidden)
	edit(author, attach, http.StatusOK)
	edit(owner, attach, http.StatusConflict)
	thread := issueThread(t, a, author, id)
	issue := thread["issue"].(map[string]any)
	if issue["subject"] != "Sound is missing" || issue["kind"] != "audio" || issue["tmdb_id"] != float64(603) || len(thread["posts"].([]any)) != 1 {
		t.Fatal(thread)
	}
	edit(owner, map[string]any{"subject": "No sound", "kind": "video", "revision": 2}, http.StatusOK)
	issue = issueThread(t, a, author, id)["issue"].(map[string]any)
	if issue["kind"] != "video" || issue["tmdb_id"] != float64(603) {
		t.Fatal(issue)
	}
	edit(author, map[string]any{"subject": "No sound", "kind": "audio", "revision": 3,
		"attachment": map[string]any{"media_type": "tv", "tmdb_id": 1399}}, http.StatusOK)
	issue = issueThread(t, a, author, id)["issue"].(map[string]any)
	if issue["media_type"] != "tv" || issue["tmdb_id"] != float64(1399) {
		t.Fatal(issue)
	}
	edit(author, map[string]any{"subject": "No sound", "kind": "video", "revision": 4, "attachment": map[string]any{}}, http.StatusBadRequest)
	edit(author, map[string]any{"subject": "Account help", "kind": "account", "revision": 4, "attachment": map[string]any{}}, http.StatusOK)
	issue = issueThread(t, a, author, id)["issue"].(map[string]any)
	if issue["subject"] != "Account help" || issue["tmdb_id"] != nil || issue["visibility"] != "private" {
		t.Fatal(issue)
	}
	if w := apiRequest(a, "GET", path, reader, nil, nil); w.Code != http.StatusNotFound {
		t.Fatal(w.Code, w.Body.String())
	}
}
