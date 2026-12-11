package main

import (
	"encoding/json"
	"maps"
	"net/url"
	"slices"
	"testing"
)

func sessionPermissions(t *testing.T, a *App, token string) []any {
	t.Helper()
	return responseData(t, apiRequest(a, "GET", "/api/auth/session", token, nil, nil))["permissions"].([]any)
}

func requesters(a *App, token, query string) (int, map[string]any) {
	w := apiRequest(a, "GET", "/api/requests/requesters?"+query, token, nil, nil)
	if w.Code != 200 {
		return w.Code, nil
	}
	var out struct {
		Data map[string]any `json:"data"`
	}
	json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out.Data
}

func TestRequestForOthersIsARolePermission(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	if !permissionImplemented("request_for_others", "request_for_others") {
		t.Fatal("request_for_others isn't a role permission")
	}
	helper, _ := requestMember(t, a, s, owner, "helper", "request_for_others")
	if perms := sessionPermissions(t, a, helper); !slices.Contains(perms, any("request_for_others")) {
		t.Fatal("the session doesn't list the permission", perms)
	}
}

func TestHolderRequestsForAMember(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	// The helper can't request for themselves, only for others.
	helper, _ := requestMember(t, a, s, owner, "helper", "request_for_others")
	member, memberID := requestMember(t, a, s, owner, "member", "request_movies")
	if w := request(a, helper, movieRequest); w.Code != 403 {
		t.Fatal("the helper requested for themselves", w.Code, w.Body.String())
	}
	if w := request(a, helper, onBehalf(movieRequest, memberID)); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	if mine := myRequests(t, a, member); len(mine) != 1 || mine[0].(map[string]any)["mine"] != true {
		t.Fatal("the request isn't the member's", mine)
	}
}

func TestRequestForSomeoneWhoCantRequest(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	_, memberID := requestMember(t, a, s, owner, "member", "request_movies")
	show := map[string]any{"media_type": "tv", "tmdb_id": 1399, "seasons": []int{1}}
	// Not even an administrator can ask in someone's name for what they can't ask for.
	if w := request(a, owner, onBehalf(show, memberID)); w.Code != 403 {
		t.Fatal(w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM media_requests") != 0 {
		t.Fatal("a refused request was stored")
	}
}

func TestRequestForOthersNeedsThePermission(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	tmdb := newTMDBFixture(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies")
	_, otherID := requestMember(t, a, s, owner, "other", "request_movies")
	if w := request(a, member, onBehalf(movieRequest, otherID)); w.Code != 403 {
		t.Fatal(w.Code, w.Body.String())
	}
	if tmdb.hits("/movie/603") != 0 || countRows(t, s, "SELECT count(*) FROM media_requests") != 0 {
		t.Fatal("a refused request for someone else went ahead")
	}
}

func TestRequestForOthersCountsTheirLimit(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	helper, _ := requestMember(t, a, s, owner, "helper", "request_for_others")
	member, memberID := requestMember(t, a, s, owner, "member", "request_movies")
	saveDefaultLimits(t, a, owner, map[string]any{"movie_limit": 1})
	if w := request(a, member, movieRequest); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	// Finished, it no longer blocks asking again but still counts.
	activityExec(t, s, "UPDATE media_requests SET status='completed' WHERE requested_by=?", memberID)
	ignoring := func(body map[string]any) map[string]any {
		out := maps.Clone(body)
		out["ignore_limit"] = true
		return out
	}
	if w := request(a, helper, onBehalf(movieRequest, memberID)); w.Code != 429 {
		t.Fatal("the member's limit was skipped", w.Code, w.Body.String())
	}
	if w := request(a, owner, onBehalf(movieRequest, memberID)); w.Code != 429 {
		t.Fatal("an administrator skipped the limit without saying so", w.Code, w.Body.String())
	}
	if w := request(a, helper, ignoring(onBehalf(movieRequest, memberID))); w.Code != 403 {
		t.Fatal("a helper ignored the limit", w.Code, w.Body.String())
	}
	if w := request(a, member, ignoring(movieRequest)); w.Code != 403 {
		t.Fatal("a member ignored their own limit", w.Code, w.Body.String())
	}
	if w := request(a, owner, ignoring(onBehalf(movieRequest, memberID))); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestRequestersListsPeopleWhoCanRequest(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	helper, _ := requestMember(t, a, s, owner, "helper", "request_for_others")
	member, _ := requestMember(t, a, s, owner, "moviefan", "request_movies")
	requestMember(t, a, s, owner, "movieless", "request_series")
	saveDefaultLimits(t, a, owner, map[string]any{"movie_limit": 3})

	if code, _ := requesters(a, member, "media_type=movie"); code != 403 {
		t.Fatal("a member listed requesters", code)
	}
	if code, _ := requesters(a, helper, "media_type=book"); code != 400 {
		t.Fatal(code)
	}
	code, out := requesters(a, helper, "media_type=movie&search="+url.QueryEscape("movie"))
	if code != 200 {
		t.Fatal(code)
	}
	people := out["people"].([]any)
	if len(people) != 1 {
		t.Fatal("expected only the person who can request movies", people)
	}
	person := people[0].(map[string]any)
	if person["name"] != "moviefan" || person["allowance"].(map[string]any)["movies"].(map[string]any)["limit"] != float64(3) {
		t.Fatal(person)
	}
	if _, out := requesters(a, helper, "media_type=tv&search=movie"); len(out["people"].([]any)) != 1 || out["people"].([]any)[0].(map[string]any)["name"] != "movieless" {
		t.Fatal(out)
	}
}
