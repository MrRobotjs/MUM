package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func blockTitle(a *App, token string, body map[string]any) (int, map[string]any) {
	w := apiRequest(a, "PUT", "/api/admin-requests/blocklist", token, body, nil)
	var out struct {
		Data map[string]any `json:"data"`
	}
	json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out.Data
}

func blockedTitles(t *testing.T, a *App, token string) []any {
	t.Helper()
	w := apiRequest(a, "GET", "/api/admin-requests/blocklist", token, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	return responseData(t, w)["titles"].([]any)
}

func titleNames(results []any) string {
	var names []string
	for _, r := range results {
		names = append(names, r.(map[string]any)["title"].(string))
	}
	return strings.Join(names, "|")
}

func TestBlockedTitlesCantBeRequested(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies", "request_series")
	other, _ := requestMember(t, a, s, owner, "other", "request_movies", "request_series")
	if w := request(a, member, movieRequest); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	// An approved request for the same title is left alone.
	if w := request(a, other, map[string]any{"media_type": "tv", "tmdb_id": 1399, "seasons": []int{1}}); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	activityExec(t, s, "UPDATE media_requests SET status='approved' WHERE media_type='tv'")

	if code, _ := blockTitle(a, member, map[string]any{"media_type": "movie", "tmdb_id": 603}); code != 403 {
		t.Fatal("a member blocked a title", code)
	}
	for _, bad := range []map[string]any{{"media_type": "book", "tmdb_id": 603}, {"media_type": "movie", "tmdb_id": 0}, {"media_type": "movie", "tmdb_id": 603, "reason": strings.Repeat("x", 201)}} {
		if code, _ := blockTitle(a, owner, bad); code != 400 {
			t.Fatal("blocked", bad, code)
		}
	}
	code, out := blockTitle(a, owner, map[string]any{"media_type": "movie", "tmdb_id": 603, "reason": " Not on this server "})
	if code != 200 || out["declined"] != float64(1) {
		t.Fatal(code, out)
	}
	// The pending request was declined and its requester told.
	mine := myRequests(t, a, member)[0].(map[string]any)
	if mine["status"] != "declined" || mine["decline_reason"] != "Blocked: Not on this server" {
		t.Fatal(mine)
	}
	if n := countRows(t, s, "SELECT count(*) FROM admin_notifications WHERE notification_type='REQUEST_DECLINED'"); n != 1 {
		t.Fatal("the requester wasn't told", n)
	}
	if n := countRows(t, s, "SELECT count(*) FROM media_requests WHERE media_type='tv' AND status='approved'"); n != 1 {
		t.Fatal("an approved request changed")
	}
	if n := countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='request.block'"); n != 1 {
		t.Fatal("blocking isn't audited", n)
	}

	listed := blockedTitles(t, a, owner)
	if len(listed) != 1 {
		t.Fatal(listed)
	}
	if entry := listed[0].(map[string]any); entry["title"] != "The Matrix" || entry["reason"] != "Not on this server" || entry["blocked_by"] == nil || entry["media_type"] != "movie" {
		t.Fatal(entry)
	}
	if w := apiRequest(a, "GET", "/api/admin-requests/blocklist", member, nil, nil); w.Code != 403 {
		t.Fatal("a member read the blocklist", w.Code)
	}

	// Nobody can request it, administrators included.
	for _, token := range []string{member, owner} {
		if w := request(a, token, movieRequest); w.Code != 409 || !strings.Contains(w.Body.String(), "TITLE_BLOCKED") {
			t.Fatal(w.Code, w.Body.String())
		}
	}

	// Blocking again changes the reason only.
	if code, out := blockTitle(a, owner, map[string]any{"media_type": "movie", "tmdb_id": 603}); code != 200 || out["declined"] != float64(0) {
		t.Fatal(code, out)
	}
	if entry := blockedTitles(t, a, owner)[0].(map[string]any); entry["reason"] != nil {
		t.Fatal(entry)
	}

	if w := apiRequest(a, "DELETE", "/api/admin-requests/blocklist/movie/603", member, nil, nil); w.Code != 403 {
		t.Fatal("a member unblocked a title", w.Code)
	}
	if w := apiRequest(a, "DELETE", "/api/admin-requests/blocklist/movie/603", owner, nil, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if len(blockedTitles(t, a, owner)) != 0 {
		t.Fatal("the title is still blocked")
	}
	if n := countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='request.unblock'"); n != 1 {
		t.Fatal("unblocking isn't audited", n)
	}
	if w := request(a, member, movieRequest); w.Code != 201 {
		t.Fatal("an unblocked title can't be requested", w.Code, w.Body.String())
	}
}

func TestBlockedTitlesAreHiddenFromMembers(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies", "request_series")
	if code, _ := blockTitle(a, owner, map[string]any{"media_type": "movie", "tmdb_id": 603, "reason": "No"}); code != 200 {
		t.Fatal(code)
	}

	if got := titleNames(search(t, a, member, "matrix")["results"].([]any)); got != "Thrones" {
		t.Fatal("a member found a blocked title", got)
	}
	trending := responseData(t, apiRequest(a, "GET", "/api/discover/lists/trending", member, nil, nil))["results"].([]any)
	if got := titleNames(trending); got != "Thrones" {
		t.Fatal(got)
	}
	if w := apiRequest(a, "GET", "/api/discover/movie/603", member, nil, nil); w.Code != 404 {
		t.Fatal("a member opened a blocked title", w.Code)
	}

	// Administrators still see it, marked.
	results := search(t, a, owner, "matrix")["results"].([]any)
	if titleNames(results) != "The Matrix|Thrones" || results[0].(map[string]any)["blocked"] != true || results[1].(map[string]any)["blocked"] != false {
		t.Fatal(results)
	}
	w := apiRequest(a, "GET", "/api/discover/movie/603", owner, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	if details := responseData(t, w)["title"].(map[string]any); details["blocked"] != true || details["blocked_reason"] != "No" {
		t.Fatal(details["blocked"], details["blocked_reason"])
	}
}
