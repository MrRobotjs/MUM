package main

import (
	"maps"
	"strings"
	"testing"
	"time"
)

func limitsBody(revision int64, extra map[string]any) map[string]any {
	body := map[string]any{"revision": revision, "movie_limit": nil, "movie_days": 7, "season_limit": nil, "season_days": 7, "album_limit": nil, "album_days": 7}
	maps.Copy(body, extra)
	return body
}

func saveDefaultLimits(t *testing.T, a *App, token string, extra map[string]any) {
	t.Helper()
	revision := responseData(t, apiRequest(a, "GET", "/api/settings/request-limits", token, nil, nil))["revision"].(float64)
	if w := apiRequest(a, "PUT", "/api/settings/request-limits", token, limitsBody(int64(revision), extra), nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func allowance(t *testing.T, a *App, token string) map[string]any {
	t.Helper()
	return responseData(t, apiRequest(a, "GET", "/api/requests/allowance", token, nil, nil))
}

var wholeShowRequest = map[string]any{"media_type": "tv", "tmdb_id": 1399, "all_seasons": true}

// pastRequest stores an earlier request of the member's for another title.
func pastRequest(t *testing.T, s *Store, user, kind string, tmdb int, seasons ...int) {
	t.Helper()
	now := utcTimestamp(time.Now())
	activityExec(t, s, "INSERT INTO request_titles(media_type,tmdb_id,title,created_at,updated_at) VALUES(?,?,'Earlier',?,?)", kind, tmdb, now, now)
	activityExec(t, s, "INSERT INTO media_requests(title_id,media_type,requested_by,created_at,updated_at,is_4k) VALUES((SELECT id FROM request_titles WHERE media_type=? AND tmdb_id=?),?,?,?,?,0)", kind, tmdb, kind, user, now, now)
	for _, n := range seasons {
		activityExec(t, s, "INSERT INTO media_request_seasons(request_id,season_number) VALUES((SELECT max(id) FROM media_requests),?)", n)
	}
}

func TestRequestLimitsCountMoviesAndSeasons(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	member, memberID := requestMember(t, a, s, owner, "member", "request_movies", "request_series")
	if v := allowance(t, a, member); v["movies"] != nil || v["seasons"] != nil || v["exempt"] != false {
		t.Fatal("no limits until they're set", v)
	}
	saveDefaultLimits(t, a, owner, map[string]any{"movie_limit": 1, "movie_days": 7, "season_limit": 2, "season_days": 30})
	pastRequest(t, s, memberID, "movie", 999)
	pastRequest(t, s, memberID, "tv", 998, 1, 2)
	v := allowance(t, a, member)
	movies, seasons := v["movies"].(map[string]any), v["seasons"].(map[string]any)
	if movies["limit"] != float64(1) || movies["days"] != float64(7) || movies["used"] != float64(1) || seasons["used"] != float64(2) || seasons["days"] != float64(30) {
		t.Fatal(v)
	}
	w := request(a, member, movieRequest)
	if w.Code != 429 || !strings.Contains(w.Body.String(), "REQUEST_LIMIT") || !strings.Contains(w.Body.String(), "1 movie every 7 days") {
		t.Fatal(w.Code, w.Body.String())
	}
	w = request(a, member, wholeShowRequest)
	if w.Code != 429 || !strings.Contains(w.Body.String(), "2 seasons every 30 days") {
		t.Fatal(w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM media_requests") != 2 {
		t.Fatal("a refused request was stored")
	}
	// With room again, the request goes through.
	saveDefaultLimits(t, a, owner, map[string]any{"movie_limit": 2})
	if w := request(a, member, movieRequest); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestDeclinedAndOldRequestsDontCount(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	member, memberID := requestMember(t, a, s, owner, "member", "request_movies")
	saveDefaultLimits(t, a, owner, map[string]any{"movie_limit": 1})
	if w := request(a, member, movieRequest); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	activityExec(t, s, "UPDATE media_requests SET status='declined' WHERE requested_by=?", memberID)
	if used := allowance(t, a, member)["movies"].(map[string]any)["used"]; used != float64(0) {
		t.Fatal("a declined request uses the allowance", used)
	}
	activityExec(t, s, "UPDATE media_requests SET status='completed',created_at=? WHERE requested_by=?", utcTimestamp(time.Now().Add(-8*24*time.Hour)), memberID)
	if used := allowance(t, a, member)["movies"].(map[string]any)["used"]; used != float64(0) {
		t.Fatal("a request older than the period still counts", used)
	}
}

func TestAdministratorsSkipLimitsAndFollowingIsFree(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	member, memberID := requestMember(t, a, s, owner, "member", "request_movies")
	other, _ := requestMember(t, a, s, owner, "other", "request_movies")
	saveDefaultLimits(t, a, owner, map[string]any{"movie_limit": 1})
	if v := allowance(t, a, owner); v["exempt"] != true {
		t.Fatal(v)
	}
	// Made by an administrator for the member: not stopped, but it counts.
	if w := request(a, owner, onBehalf(movieRequest, memberID)); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	if used := allowance(t, a, member)["movies"].(map[string]any)["used"]; used != float64(1) {
		t.Fatal(used)
	}
	// Following someone's request costs nothing.
	if w := follow(a, other, movieRequest); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if used := allowance(t, a, other)["movies"].(map[string]any)["used"]; used != float64(0) {
		t.Fatal(used)
	}
}

func TestPerUserLimitsReplaceTheDefault(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	member, memberID := requestMember(t, a, s, owner, "member", "request_movies")
	saveDefaultLimits(t, a, owner, map[string]any{"movie_limit": 1})
	path := "/api/users/" + memberID + "/request-limits"
	view := responseData(t, apiRequest(a, "GET", path, owner, nil, nil))
	if view["custom"] != false || view["revision"] != float64(0) || view["defaults"].(map[string]any)["movie_limit"] != float64(1) {
		t.Fatal(view)
	}
	body := limitsBody(0, map[string]any{"custom": true, "movie_limit": nil})
	if w := apiRequest(a, "PUT", path, owner, body, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if v := allowance(t, a, member); v["movies"] != nil {
		t.Fatal("their own setting (no limit) doesn't replace the default", v)
	}
	if w := apiRequest(a, "PUT", path, owner, body, nil); w.Code != 409 {
		t.Fatal("a stale revision", w.Code)
	}
	if w := apiRequest(a, "PUT", path, owner, limitsBody(1, map[string]any{"custom": false}), nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if v := allowance(t, a, member); v["movies"].(map[string]any)["limit"] != float64(1) {
		t.Fatal("back to the default", v)
	}
	if countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='user.request_limits'") != 2 {
		t.Fatal("per-user changes aren't audited")
	}
}

func TestRequestLimitSettingsAreAdminOnlyAndBounded(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	member, memberID := requestMember(t, a, s, owner, "member", "request_movies")
	for _, path := range []string{"/api/settings/request-limits", "/api/users/" + memberID + "/request-limits"} {
		if w := apiRequest(a, "GET", path, member, nil, nil); w.Code != 403 {
			t.Fatal(path, w.Code)
		}
	}
	for _, bad := range []map[string]any{{"movie_limit": 0}, {"movie_limit": 1001}, {"movie_days": 0}, {"season_days": 366}} {
		if w := apiRequest(a, "PUT", "/api/settings/request-limits", owner, limitsBody(1, bad), nil); w.Code != 400 {
			t.Fatal(bad, w.Code, w.Body.String())
		}
	}
	if w := apiRequest(a, "PUT", "/api/users/0123abcd-0123-4abc-8abc-0123456789ab/request-limits", owner, limitsBody(0, map[string]any{"custom": true}), nil); w.Code != 404 {
		t.Fatal(w.Code, w.Body.String())
	}
}
