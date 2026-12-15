package main

import (
	"net/http"
	"strings"
	"testing"
)

func TestIssueDetailsHistoryRespectsVisibilityAndAnonymity(t *testing.T) {
	a, s, _, owner, author, _, _ := avatarSetup(t)
	reader, _ := requestMember(t, a, s, owner, "history-reader")
	id := newIssue(t, a, author, map[string]any{"subject": "Original", "kind": "connection", "message": "Initial report", "anonymous": true})
	path := issuePath(id)
	history := func(token string) []any {
		t.Helper()
		w := apiRequest(a, "GET", path+"/edits", token, nil, nil)
		if w.Code != http.StatusOK {
			t.Fatal(w.Code, w.Body.String())
		}
		return responseData(t, w)["edits"].([]any)
	}
	if len(history(reader)) != 0 {
		t.Fatal("new issue has edit history")
	}
	for i, change := range []struct{ subject, kind string }{{"Original", "connection"}, {"Updated", "requests"}, {"Private details", "account"}} {
		revision := issueThread(t, a, author, id)["issue"].(map[string]any)["revision"]
		w := apiRequest(a, "PATCH", path, author, map[string]any{"subject": change.subject, "kind": change.kind, "revision": revision}, nil)
		if w.Code != http.StatusOK {
			t.Fatal(w.Code, w.Body.String())
		}
		if i == 0 && len(history(reader)) != 0 {
			t.Fatal("unchanged edit was recorded")
		}
		if i == 1 {
			edits := history(reader)
			if len(edits) != 1 {
				t.Fatal(edits)
			}
			edit := edits[0].(map[string]any)
			if edit["editor"] != "Anonymous" || edit["avatar_url"] != nil || edit["before"].(map[string]any)["subject"] != "Original" || edit["after"].(map[string]any)["subject"] != "Updated" {
				t.Fatal(edit)
			}
			for _, token := range []string{owner, author} {
				entry := history(token)[0].(map[string]any)
				avatar, _ := entry["avatar_url"].(string)
				if entry["editor"] != "viewer" || !strings.HasPrefix(avatar, "/api/service-avatars/") {
					t.Fatal("reporter identity is missing from an authorized view")
				}
			}
		}
	}
	if w := apiRequest(a, "GET", path+"/edits", reader, nil, nil); w.Code != http.StatusNotFound {
		t.Fatal(w.Code, w.Body.String())
	}
	if len(history(owner)) != 2 {
		t.Fatal("administrator cannot see private edit")
	}
	revision := issueThread(t, a, author, id)["issue"].(map[string]any)["revision"]
	if w := apiRequest(a, "PATCH", path, author, map[string]any{"subject": "Public title", "kind": "connection", "revision": revision}, nil); w.Code != http.StatusOK {
		t.Fatal(w.Code, w.Body.String())
	}
	revision = issueThread(t, a, author, id)["issue"].(map[string]any)["revision"]
	if w := apiRequest(a, "PUT", path+"/visibility", author, map[string]any{"visibility": "public", "revision": revision}, nil); w.Code != http.StatusOK {
		t.Fatal(w.Code, w.Body.String())
	}
	if edits := history(reader); len(edits) != 1 || edits[0].(map[string]any)["revision"] != float64(2) {
		t.Fatal("making the issue public exposed private history", edits)
	}
}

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
	history := apiRequest(a, "GET", path+"/edits", author, nil, nil)
	if history.Code != http.StatusOK {
		t.Fatal(history.Code, history.Body.String())
	}
	latest := responseData(t, history)["edits"].([]any)[0].(map[string]any)
	if latest["before"].(map[string]any)["title"] != "The Matrix" || latest["after"].(map[string]any)["title"] != "Thrones" {
		t.Fatal(latest)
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
