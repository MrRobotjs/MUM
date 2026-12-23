package main

import (
	"strings"
	"testing"
)

func TestKeepSearchingDashboardTotalsAndReset(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	f := newWantedFixture(t, "Radarr")
	f.missing = []map[string]any{movie(1, "Missing", nil)}
	f.cutoff = []map[string]any{movie(2, "Upgrade", nil)}
	id := addKeepSearchingApp(t, a, token, f, "radarr")
	if w := apiRequest(a, "PUT", "/api/arr-apps/"+itoa(id)+"/keep-searching", token, searchSettings(0, map[string]any{"cutoff_enabled": true}), nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if ran, err := a.runDueKeepSearching(t.Context()); !ran || err != nil {
		t.Fatal(ran, err)
	}
	w := apiRequest(a, "GET", "/api/arr-apps/keep-searching/summary", token, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	row := responseData(t, w)["apps"].([]any)[0].(map[string]any)
	if row["missing_total"] != float64(1) || row["upgrade_total"] != float64(1) || row["hourly_used"] != float64(1) {
		// hourly_used is the missing search's own rolling hour, against its cap.
		t.Fatal(row)
	}
	path := "/api/arr-apps/" + itoa(id) + "/keep-searching/reset"
	if w := apiRequest(a, "POST", path, token, map[string]any{"revision": row["revision"]}, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	w = apiRequest(a, "GET", "/api/arr-apps/keep-searching/summary", token, nil, nil)
	row = responseData(t, w)["apps"].([]any)[0].(map[string]any)
	if row["missing_total"] != float64(0) || row["upgrade_total"] != float64(0) || row["hourly_used"] != float64(1) {
		t.Fatal("reset changed safety cap", row)
	}
	if countRows(t, s, "SELECT count(*) FROM keep_searching_runs WHERE app_id=?", id) != 1 {
		t.Fatal("reset removed history")
	}
	if w := apiRequest(a, "POST", path, token, map[string]any{"revision": 1}, nil); w.Code != 409 {
		t.Fatal("accepted stale reset", w.Code, w.Body.String())
	}
	activityExec(t, s, "UPDATE keep_searching_settings SET run_state='running',runner_id=? WHERE app_id=?", a.scheduler.runner, id)
	if w := apiRequest(a, "POST", path, token, map[string]any{"revision": row["revision"]}, nil); w.Code != 409 {
		t.Fatal("reset during run", w.Code, w.Body.String())
	}
	if w := apiRequest(a, "GET", "/api/arr-apps/keep-searching/summary", "", nil, nil); w.Code != 401 {
		t.Fatal("anonymous access", w.Code)
	}
	if strings.Contains(w.Body.String(), arrFixtureKey) {
		t.Fatal("leaked key")
	}
}

func TestKeepSearchingDashboardRequiresAdministrator(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	owner, _ := s.Authenticate(t.Context(), token)
	hash, err := hashPassword("a-strong-member-password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAccount(t.Context(), owner.UUID, "viewer", hash, false); err != nil {
		t.Fatal(err)
	}
	w := apiRequest(a, "POST", "/api/auth/login", "", map[string]any{"username": "viewer", "password": "a-strong-member-password"}, nil)
	memberToken := responseData(t, w)["access_token"].(string)
	viewer, err := s.Authenticate(t.Context(), memberToken)
	if err != nil {
		t.Fatal(err)
	}
	if !a.hub.canSubscribe(t.Context(), owner, keepSearchingChannel) || a.hub.canSubscribe(t.Context(), viewer, keepSearchingChannel) {
		t.Fatal("wrong Keep Searching channel scope")
	}
	for _, tc := range []struct{ method, path string }{
		{"GET", "/api/arr-apps/keep-searching/summary"},
		{"POST", "/api/arr-apps/1/keep-searching/reset"},
	} {
		w := apiRequest(a, tc.method, tc.path, memberToken, map[string]any{"revision": 1}, nil)
		if w.Code != 403 {
			t.Fatalf("%s %s: got %d", tc.method, tc.path, w.Code)
		}
	}
}
