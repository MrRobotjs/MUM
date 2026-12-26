package main

import (
	"fmt"
	"maps"
	"strings"
	"testing"
)

func planBody(server int64, extra map[string]any) map[string]any {
	body := map[string]any{"name": "VIP", "description": "Everything", "shown": true,
		"price": map[string]any{"amount": 500, "currency": "USD", "every": "month"}, "length_days": nil, "trial_days": 7, "max_members": nil,
		"servers":             []map[string]any{{"server_id": server, "all_libraries": false, "library_ids": []string{"movies"}, "allow_downloads": true, "allow_4k_transcode": true, "allow_live_tv": false}},
		"request_permissions": []string{"request_movies", "auto_approve_movies"},
		"request_limits":      map[string]any{"movie_limit": nil, "movie_days": 7, "season_limit": nil, "season_days": 7, "album_limit": nil, "album_days": 7}}
	maps.Copy(body, extra)
	return body
}

func addPlanServer(t *testing.T, s *Store, name, kind string) int64 {
	t.Helper()
	activityExec(t, s, "INSERT INTO media_servers(server_nickname,service_type,url,api_key,is_active) VALUES(?,?,?,'fixture-secret',1)", name, kind, "http://"+strings.ToLower(name)+".invalid")
	id := int64(countRows(t, s, "SELECT id FROM media_servers WHERE server_nickname=?", name))
	activityExec(t, s, "INSERT INTO media_libraries(server_id,external_id,name,library_type) VALUES(?,'movies','Movies','movie'),(?,'shows','Shows','show')", id, id)
	activityExec(t, s, "UPDATE provider_settings SET enabled=1 WHERE provider_id=?", kind)
	return id
}

func createPlan(t *testing.T, a *App, token string, body map[string]any) map[string]any {
	t.Helper()
	w := apiRequest(a, "POST", "/api/plans", token, body, nil)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	return responseData(t, w)
}

func planPath(plan map[string]any, more string) string {
	return fmt.Sprintf("/api/plans/%d%s", int64(plan["id"].(float64)), more)
}

func TestSubscriptionsStartOffAndCanBeTurnedOn(t *testing.T) {
	a, _ := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	if sessionFlags(t, a, owner)["subscriptions"] != false {
		t.Fatal("subscriptions start on")
	}
	v := responseData(t, apiRequest(a, "GET", "/api/settings/subscriptions", owner, nil, nil))
	if v["enabled"] != false || v["revision"] != float64(1) {
		t.Fatal(v)
	}
	save := func(body map[string]any) int {
		return apiRequest(a, "PUT", "/api/settings/subscriptions", owner, body, nil).Code
	}
	if code := save(map[string]any{"revision": 1}); code != 400 {
		t.Fatal("a missing switch was saved", code)
	}
	if code := save(map[string]any{"revision": 1, "enabled": true, "grace_days": 3, "remove_from_plex": true}); code != 200 {
		t.Fatal(code)
	}
	if code := save(map[string]any{"revision": 1, "enabled": false, "grace_days": 3, "remove_from_plex": true}); code != 409 {
		t.Fatal("an old page overwrote newer settings", code)
	}
	if sessionFlags(t, a, owner)["subscriptions"] != true {
		t.Fatal("the session doesn't know")
	}
}

func TestPlansAreForAdministrators(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	plan := createPlan(t, a, owner, planBody(addPlanServer(t, s, "Jelly", "jellyfin"), nil))
	member, _ := requestMember(t, a, s, owner, "member", "review_requests")
	for _, r := range [][2]string{{"GET", "/api/plans"}, {"POST", "/api/plans"}, {"GET", planPath(plan, "")}, {"PUT", planPath(plan, "")}, {"POST", planPath(plan, "/archive")},
		{"POST", planPath(plan, "/restore")}, {"GET", "/api/settings/subscriptions"}, {"PUT", "/api/settings/subscriptions"}} {
		if w := apiRequest(a, r[0], r[1], member, map[string]any{}, nil); w.Code != 403 {
			t.Error(r, w.Code)
		}
	}
}

func TestPlanIsCreatedEditedArchivedAndRestored(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	server := addPlanServer(t, s, "Jelly", "jellyfin")
	plan := createPlan(t, a, owner, planBody(server, map[string]any{"name": "  VIP "}))
	if plan["name"] != "VIP" || plan["revision"] != float64(1) || plan["trial_days"] != float64(7) || plan["archived_at"] != nil ||
		plan["price"].(map[string]any)["amount"] != float64(500) || len(plan["servers"].([]any)) != 1 {
		t.Fatal(plan)
	}
	if w := apiRequest(a, "POST", "/api/plans", owner, planBody(server, map[string]any{"name": "vip"}), nil); w.Code != 409 || !strings.Contains(w.Body.String(), "PLAN_NAME_TAKEN") {
		t.Fatal(w.Code, w.Body.String())
	}
	// Free for a week instead.
	free := planBody(server, map[string]any{"revision": 1, "price": nil, "trial_days": nil, "length_days": 7, "max_members": 20, "request_permissions": []string{}})
	w := apiRequest(a, "PUT", planPath(plan, ""), owner, free, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	saved := responseData(t, w)
	if saved["price"] != nil || saved["length_days"] != float64(7) || saved["max_members"] != float64(20) || saved["revision"] != float64(2) || len(saved["request_permissions"].([]any)) != 0 {
		t.Fatal(saved)
	}
	if w := apiRequest(a, "PUT", planPath(plan, ""), owner, free, nil); w.Code != 409 || !strings.Contains(w.Body.String(), "PLAN_CHANGED") {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := apiRequest(a, "POST", planPath(plan, "/archive"), owner, map[string]any{"revision": 2}, nil); w.Code != 200 || responseData(t, w)["archived_at"] == nil {
		t.Fatal(w.Code, w.Body.String())
	}
	free["revision"] = 3
	if w := apiRequest(a, "PUT", planPath(plan, ""), owner, free, nil); w.Code != 409 || !strings.Contains(w.Body.String(), "PLAN_ARCHIVED") {
		t.Fatal("an archived plan was edited", w.Code, w.Body.String())
	}
	// Its name is free again until it comes back.
	other := createPlan(t, a, owner, planBody(server, nil))
	if w := apiRequest(a, "POST", planPath(plan, "/restore"), owner, map[string]any{"revision": 3}, nil); w.Code != 409 || !strings.Contains(w.Body.String(), "PLAN_NAME_TAKEN") {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := apiRequest(a, "POST", planPath(other, "/archive"), owner, map[string]any{"revision": 1}, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := apiRequest(a, "POST", planPath(plan, "/restore"), owner, map[string]any{"revision": 3}, nil); w.Code != 200 || responseData(t, w)["archived_at"] != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	list := apiRequest(a, "GET", "/api/plans", owner, nil, nil)
	if list.Code != 200 || strings.Count(list.Body.String(), `"revision"`) != 2 {
		t.Fatal(list.Code, list.Body.String())
	}
	if w := apiRequest(a, "GET", "/api/plans/999", owner, nil, nil); w.Code != 404 {
		t.Fatal(w.Code)
	}
	if n := countRows(t, s, "SELECT count(*) FROM audit_events WHERE action LIKE 'plan.%'"); n != 6 {
		t.Fatal("changes missing from the log of changes", n)
	}
}

func TestPlanValuesAreChecked(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	server := addPlanServer(t, s, "Jelly", "jellyfin")
	one := func(extra map[string]any) []map[string]any {
		v := map[string]any{"server_id": server, "all_libraries": true, "library_ids": []string{}, "allow_downloads": false, "allow_4k_transcode": true, "allow_live_tv": false}
		maps.Copy(v, extra)
		return []map[string]any{v}
	}
	for name, extra := range map[string]map[string]any{
		"no name":                     {"name": "  "},
		"a long name":                 {"name": strings.Repeat("é", 41)},
		"a line break in the name":    {"name": "VIP\nplan"},
		"a long description":          {"description": strings.Repeat("a", 301)},
		"no switch":                   {"shown": nil},
		"a price of nothing":          {"price": map[string]any{"amount": 0, "currency": "USD", "every": "month"}},
		"an unknown currency":         {"price": map[string]any{"amount": 500, "currency": "usd", "every": "month"}},
		"an unknown period":           {"price": map[string]any{"amount": 500, "currency": "USD", "every": "week"}},
		"a paid plan with a length":   {"length_days": 30},
		"a free plan with a trial":    {"price": nil},
		"a long trial":                {"trial_days": 91},
		"no places":                   {"max_members": 0},
		"no servers":                  {"servers": []any{}},
		"a permission to review":      {"request_permissions": []string{"review_requests"}},
		"administrator":               {"request_permissions": []string{"administrator"}},
		"a permission twice":          {"request_permissions": []string{"request_movies", "request_movies"}},
		"approval without requesting": {"request_permissions": []string{"auto_approve_movies"}},
		"no limits":                   {"request_limits": nil},
		"a limit of nothing":          {"request_limits": map[string]any{"movie_limit": 0, "movie_days": 7, "season_limit": nil, "season_days": 7, "album_limit": nil, "album_days": 7}},
	} {
		if w := apiRequest(a, "POST", "/api/plans", owner, planBody(server, extra), nil); w.Code != 400 || !strings.Contains(w.Body.String(), "INVALID_PLAN") {
			t.Error(name, w.Code, w.Body.String())
		}
	}
	for name, servers := range map[string]any{
		"an unknown server":  one(map[string]any{"server_id": 999}),
		"a server twice":     append(one(nil), one(nil)...),
		"no libraries":       one(map[string]any{"all_libraries": false}),
		"an unknown library": one(map[string]any{"all_libraries": false, "library_ids": []string{"gone"}}),
	} {
		if w := apiRequest(a, "POST", "/api/plans", owner, planBody(server, map[string]any{"servers": servers}), nil); w.Code != 409 || !strings.Contains(w.Body.String(), "PLAN_SERVER_UNAVAILABLE") {
			t.Error(name, w.Code, w.Body.String())
		}
	}
	if n := countRows(t, s, "SELECT count(*) FROM plans"); n != 0 {
		t.Fatal("a refused plan was stored", n)
	}
}

func TestChargingForPlexNeedsTheWarningAcceptedOnce(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	jelly, plex := addPlanServer(t, s, "Jelly", "jellyfin"), addPlanServer(t, s, "Plex", "plex")
	free := planBody(plex, map[string]any{"price": nil, "trial_days": nil})
	plan := createPlan(t, a, owner, free)
	if plan["plex_terms_accepted_at"] != nil {
		t.Fatal("a free plan accepted something", plan)
	}
	paid := planBody(plex, map[string]any{"revision": 1})
	if w := apiRequest(a, "PUT", planPath(plan, ""), owner, paid, nil); w.Code != 409 || !strings.Contains(w.Body.String(), "PLEX_TERMS_NOT_ACCEPTED") {
		t.Fatal(w.Code, w.Body.String())
	}
	paid["accept_plex_terms"] = true
	w := apiRequest(a, "PUT", planPath(plan, ""), owner, paid, nil)
	if w.Code != 200 || responseData(t, w)["plex_terms_accepted_at"] == nil {
		t.Fatal(w.Code, w.Body.String())
	}
	if n := countRows(t, s, "SELECT count(*) FROM plans WHERE plex_terms_accepted_by=(SELECT uuid FROM user_accounts WHERE local_username='owner')"); n != 1 {
		t.Fatal("who accepted wasn't kept")
	}
	delete(paid, "accept_plex_terms")
	paid["revision"] = 2
	if w := apiRequest(a, "PUT", planPath(plan, ""), owner, paid, nil); w.Code != 200 {
		t.Fatal("asked again", w.Code, w.Body.String())
	}
	// Accepting is only kept where it was needed.
	other := createPlan(t, a, owner, planBody(jelly, map[string]any{"name": "Jelly only", "accept_plex_terms": true}))
	if other["plex_terms_accepted_at"] != nil {
		t.Fatal(other)
	}
}

func TestPlanKeepsAServerThatIsOffWhileTheRestIsEdited(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	server := addPlanServer(t, s, "Jelly", "jellyfin")
	plan := createPlan(t, a, owner, planBody(server, nil))
	activityExec(t, s, "UPDATE media_servers SET is_active=0 WHERE id=?", server)
	if w := apiRequest(a, "PUT", planPath(plan, ""), owner, planBody(server, map[string]any{"revision": 1, "name": "Gold"}), nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	changed := planBody(server, map[string]any{"revision": 2})
	changed["servers"].([]map[string]any)[0]["allow_downloads"] = false
	if w := apiRequest(a, "PUT", planPath(plan, ""), owner, changed, nil); w.Code != 409 || !strings.Contains(w.Body.String(), "PLAN_SERVER_UNAVAILABLE") {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestServerInAPlanCannotBeDeleted(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	server := addPlanServer(t, s, "Jelly", "jellyfin")
	plan := createPlan(t, a, owner, planBody(server, nil))
	activityExec(t, s, "DELETE FROM media_libraries WHERE server_id=?", server)
	path := fmt.Sprintf("/api/servers/%d", server)
	if w := apiRequest(a, "DELETE", path, owner, nil, nil); w.Code != 409 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := apiRequest(a, "POST", planPath(plan, "/archive"), owner, map[string]any{"revision": 1}, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := apiRequest(a, "DELETE", path, owner, nil, nil); w.Code != 200 {
		t.Fatal("an archived plan keeps its server", w.Code, w.Body.String())
	}
}

// The examples about plans have the fields of real answers, at every depth.
func TestAPIPlanExamplesMatchRealAnswers(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	server := addPlanServer(t, s, "Jelly", "jellyfin")
	plan := checkAPIExample(t, "POST /api/plans", apiRequest(a, "POST", "/api/plans", owner, planBody(server, nil), nil))
	checkAPIExample(t, "GET /api/plans", apiRequest(a, "GET", "/api/plans", owner, nil, nil))
	checkAPIExample(t, "GET /api/plans/{plan}", apiRequest(a, "GET", planPath(plan, ""), owner, nil, nil))
	checkAPIExample(t, "PUT /api/plans/{plan}", apiRequest(a, "PUT", planPath(plan, ""), owner, planBody(server, map[string]any{"revision": 1}), nil))
	checkAPIExample(t, "POST /api/plans/{plan}/archive", apiRequest(a, "POST", planPath(plan, "/archive"), owner, map[string]any{"revision": 2}, nil))
	checkAPIExample(t, "POST /api/plans/{plan}/restore", apiRequest(a, "POST", planPath(plan, "/restore"), owner, map[string]any{"revision": 3}, nil))
	checkAPIExample(t, "GET /api/settings/subscriptions", apiRequest(a, "GET", "/api/settings/subscriptions", owner, nil, nil))
	checkAPIExample(t, "PUT /api/settings/subscriptions", apiRequest(a, "PUT", "/api/settings/subscriptions", owner, map[string]any{"revision": 1, "enabled": true, "grace_days": 3, "remove_from_plex": true}, nil))
}
