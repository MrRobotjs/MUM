package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func decide(a *App, token string, id any, decision string, body map[string]any) *httptest.ResponseRecorder {
	return apiRequest(a, "POST", "/api/admin-requests/"+itoa(int64(id.(float64)))+"/"+decision, token, body, nil)
}

func reviewList(t *testing.T, a *App, token, status string) []any {
	t.Helper()
	return responseData(t, apiRequest(a, "GET", "/api/admin-requests?status="+status, token, nil, nil))["requests"].([]any)
}

func TestAdministratorsApproveAndDeclineRequests(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	member, memberUUID := requestMember(t, a, s, owner, "member", "request_movies", "request_series")
	request(a, member, movieRequest)
	request(a, member, map[string]any{"media_type": "tv", "tmdb_id": 1399, "all_seasons": true})

	for _, path := range []string{"/api/admin-requests", "/api/admin-requests/summary"} {
		if w := apiRequest(a, "GET", path, member, nil, nil); w.Code != 403 {
			t.Fatal("a member read", path, w.Code)
		}
	}
	if pending := responseData(t, apiRequest(a, "GET", "/api/admin-requests/summary", owner, nil, nil))["pending"]; pending != float64(2) {
		t.Fatal(pending)
	}
	queue := reviewList(t, a, owner, "pending")
	if len(queue) != 2 {
		t.Fatal(queue)
	}
	movie := queue[1].(map[string]any)
	if by := movie["requested_by"].(map[string]any); by["uuid"] != memberUUID || by["name"] != "member" || movie["decided_by"] != nil {
		t.Fatal("administrators see who asked", movie)
	}
	if w := decide(a, member, movie["id"], "approve", map[string]any{"revision": movie["revision"]}); w.Code != 403 {
		t.Fatal("a member approved", w.Code)
	}
	if w := decide(a, owner, movie["id"], "approve", map[string]any{"revision": movie["revision"], "reason": "no"}); w.Code != 400 {
		t.Fatal("an approval with a reason", w.Code)
	}
	if w := decide(a, owner, movie["id"], "approve", map[string]any{"revision": float64(99)}); w.Code != 409 || !strings.Contains(w.Body.String(), "REQUEST_CHANGED") {
		t.Fatal("stale revision", w.Code, w.Body.String())
	}
	if w := decide(a, owner, movie["id"], "approve", map[string]any{"revision": movie["revision"]}); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := decide(a, owner, movie["id"], "decline", map[string]any{"revision": movie["revision"].(float64) + 1}); w.Code != 409 || !strings.Contains(w.Body.String(), "REQUEST_NOT_PENDING") {
		t.Fatal("deciding twice", w.Code)
	}
	approved := reviewList(t, a, owner, "approved")[0].(map[string]any)
	if approved["status"] != "approved" || approved["decided_by"].(map[string]any)["name"] == "" || approved["decided_at"] == nil {
		t.Fatal(approved)
	}

	show := queue[0].(map[string]any)
	if w := decide(a, owner, show["id"], "decline", map[string]any{"revision": show["revision"], "reason": strings.Repeat("x", 501)}); w.Code != 400 {
		t.Fatal("long reason", w.Code)
	}
	if w := decide(a, owner, show["id"], "decline", map[string]any{"revision": show["revision"], "reason": "  Not on any of our services yet. "}); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	mine := myRequests(t, a, member)
	if mine[0].(map[string]any)["status"] != "declined" || mine[0].(map[string]any)["decline_reason"] != "Not on any of our services yet." {
		t.Fatal("the requester sees the reason", mine)
	}
	if _, ok := mine[0].(map[string]any)["decided_by"]; ok {
		t.Fatal("members never see who decided")
	}
	if countRows(t, s, "SELECT count(*) FROM audit_events WHERE action IN ('request.approve','request.decline')") != 2 {
		t.Fatal("decisions not audited")
	}
	if len(reviewList(t, a, owner, "pending")) != 0 || len(reviewList(t, a, owner, "all")) != 2 {
		t.Fatal("filters")
	}
	for _, path := range []string{"/api/admin-requests?status=lost", "/api/admin-requests?before=x"} {
		if w := apiRequest(a, "GET", path, owner, nil, nil); w.Code != 400 {
			t.Fatal(path, w.Code)
		}
	}
	if w := apiRequest(a, "POST", "/api/admin-requests/999/approve", owner, map[string]any{"revision": 1}, nil); w.Code != 404 {
		t.Fatal("unknown request", w.Code)
	}
}
