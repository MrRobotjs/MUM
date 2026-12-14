package main

import (
	"net/http"
	"testing"
)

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
