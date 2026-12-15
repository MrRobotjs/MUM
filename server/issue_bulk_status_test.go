package main

import (
	"fmt"
	"net/http"
	"testing"
)

func TestBulkMarkOpenMovesActiveIssuesToBacklog(t *testing.T) {
	a, s, owner, _, backlog := issueSetup(t)
	issues := []map[string]any{{"id": backlog, "revision": 1}}
	for _, stage := range []string{"todo", "in_progress", "in_review"} {
		id := newIssue(t, a, owner, connectionIssue)
		w := apiRequest(a, "PUT", fmt.Sprintf("/api/issues/%d/progress", id), owner, map[string]any{"progress": stage, "revision": 1}, nil)
		if w.Code != http.StatusOK {
			t.Fatal(w.Code, w.Body.String())
		}
		issues = append(issues, map[string]any{"id": id, "revision": 2})
	}
	w := apiRequest(a, "POST", "/api/issues/bulk-status", owner, map[string]any{"status": "open", "issues": issues}, nil)
	if w.Code != http.StatusOK || responseData(t, w)["changed"] != float64(3) {
		t.Fatalf("mark open returned %d: %s", w.Code, w.Body)
	}
	for _, item := range issues {
		thread := issueThread(t, a, owner, item["id"].(int64))
		issue := thread["issue"].(map[string]any)
		if issue["progress"] != "backlog" || issue["status"] != "open" || len(thread["posts"].([]any)) != 1 {
			t.Fatal(thread)
		}
	}
	if n := countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='issue.progress'"); n != 6 {
		t.Fatalf("expected progress changes to be audited, got %d", n)
	}
}

func TestBulkMarkIssuesRequiresAdministratorAndAppliesAtomically(t *testing.T) {
	a, _, owner, member, first := issueSetup(t)
	second := newIssue(t, a, owner, connectionIssue)
	const path = "/api/issues/bulk-status"
	input := func(status string, secondRevision int) map[string]any {
		return map[string]any{"status": status, "issues": []map[string]any{
			{"id": first, "revision": 1},
			{"id": second, "revision": secondRevision},
		}}
	}
	for _, tc := range []struct {
		token string
		body  map[string]any
		want  int
	}{
		{member, input("fixed", 1), http.StatusForbidden},
		{owner, input("duplicate", 1), http.StatusBadRequest},
		{owner, input("fixed", 2), http.StatusConflict},
	} {
		if got := apiRequest(a, "POST", path, tc.token, tc.body, nil); got.Code != tc.want {
			t.Fatalf("mark returned %d, want %d: %s", got.Code, tc.want, got.Body)
		}
	}
	assertStatus := func(id int64, status string, posts int) {
		t.Helper()
		thread := issueThread(t, a, owner, id)
		if thread["issue"].(map[string]any)["status"] != status || len(thread["posts"].([]any)) != posts {
			t.Fatal(thread)
		}
	}
	assertStatus(first, "open", 1)
	assertStatus(second, "open", 1)
	got := apiRequest(a, "POST", path, owner, input("fixed", 1), nil)
	if got.Code != http.StatusOK || responseData(t, got)["changed"] != float64(2) {
		t.Fatalf("mark returned %d: %s", got.Code, got.Body)
	}
	assertStatus(first, "fixed", 2)
	assertStatus(second, "fixed", 2)
	noChange := map[string]any{"status": "fixed", "issues": []map[string]any{{"id": first, "revision": 2}}}
	got = apiRequest(a, "POST", path, owner, noChange, nil)
	if got.Code != http.StatusOK || responseData(t, got)["changed"] != float64(0) {
		t.Fatalf("no-op returned %d: %s", got.Code, got.Body)
	}
	assertStatus(first, "fixed", 2)
	reopen := map[string]any{"status": "open", "issues": []map[string]any{{"id": first, "revision": 2}}}
	got = apiRequest(a, "POST", path, owner, reopen, nil)
	if got.Code != http.StatusOK || responseData(t, got)["changed"] != float64(1) {
		t.Fatalf("reopen returned %d: %s", got.Code, got.Body)
	}
	assertStatus(first, "open", 3)
	assertStatus(second, "fixed", 2)
}
