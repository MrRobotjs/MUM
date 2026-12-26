package main

import (
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"
)

// planMemberSetup is an owner with Subscriptions on, a Jellyfin server at the
// fixture and a person whose account there has the Movies library only.
func planMemberSetup(t *testing.T) (*App, *Store, string, string, string, *jellyfinAccessFixture) {
	t.Helper()
	a, s, owner, service, f := jellyfinAccessSetup(t)
	f.policy["EnabledFolders"], f.policy["EnableLiveTvAccess"], f.policy["EnableContentDownloading"] = []any{"movies"}, false, false
	activityExec(t, s, "UPDATE service_accounts SET allow_4k_transcode=0 WHERE uuid=?", service)
	server := countRows(t, s, "SELECT server_id FROM service_accounts WHERE uuid=?", service)
	activityExec(t, s, "INSERT INTO media_libraries(server_id,external_id,name,library_type) VALUES(?,'movies','Movies','movie'),(?,'shows','Shows','show') ON CONFLICT DO NOTHING", server, server)
	activityExec(t, s, "UPDATE provider_settings SET enabled=1 WHERE provider_id='jellyfin'")
	activityExec(t, s, "UPDATE subscription_settings SET enabled=1")
	actor, _ := s.Authenticate(t.Context(), owner)
	user, err := s.CreateAccount(t.Context(), actor.UUID, "reader", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	activityExec(t, s, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'owner',?)", user, service, utcTimestamp(time.Now()))
	return a, s, owner, user, service, f
}

func memberPlan(t *testing.T, a *App, s *Store, owner string, change map[string]any, extra map[string]any) map[string]any {
	t.Helper()
	server := int64(countRows(t, s, "SELECT server_id FROM service_accounts WHERE external_username='Reader'"))
	given := map[string]any{"server_id": server, "all_libraries": false, "library_ids": []string{"shows"}, "allow_downloads": true, "allow_4k_transcode": true, "allow_live_tv": true}
	maps.Copy(given, change)
	body := map[string]any{"price": nil, "trial_days": nil, "servers": []map[string]any{given}}
	maps.Copy(body, extra)
	return createPlan(t, a, owner, planBody(server, body))
}

func addMember(t *testing.T, a *App, owner, user string, plan map[string]any) map[string]any {
	t.Helper()
	w := apiRequest(a, "POST", "/api/plan-members", owner, map[string]any{"user_uuid": user, "plan_id": plan["id"], "plan_revision": plan["revision"], "for_life": false}, nil)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	return waitMember(t, a, owner, user)
}

// waitMember waits until MUM is done giving the member their access.
func waitMember(t *testing.T, a *App, owner, user string) map[string]any {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		w := apiRequest(a, "GET", "/api/plan-members?user="+user, owner, nil, nil)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		if m := responseData(t, w)["members"].([]any); len(m) == 1 && m[0].(map[string]any)["working"] == false {
			return m[0].(map[string]any)
		}
	}
	t.Fatal("still giving access")
	return nil
}

func memberServer(m map[string]any) map[string]any {
	return m["servers"].([]any)[0].(map[string]any)
}

func memberPath(m map[string]any, more string) string {
	return fmt.Sprintf("/api/plan-members/%d%s", int64(m["id"].(float64)), more)
}

func TestMemberGetsWhatThePlanGivesAndKeepsWhatTheyHad(t *testing.T) {
	a, s, owner, user, service, f := planMemberSetup(t)
	m := addMember(t, a, owner, user, memberPlan(t, a, s, owner, nil, nil))
	got := memberServer(m)
	given := got["given"].(map[string]any)
	if m["status"] != "lifetime" || m["ends_at"] != nil || got["state"] != "given" || got["code"] != nil {
		t.Fatal(m)
	}
	if !slices.Equal(strings1(given["library_ids"]), []string{"shows"}) || given["all_libraries"] != false || given["allow_downloads"] != true || given["allow_live_tv"] != true || given["allow_4k_transcode"] != true {
		t.Fatal("recorded", given)
	}
	if !slices.Equal(strings1(f.read("EnabledFolders")), []string{"movies", "shows"}) || f.read("EnableLiveTvAccess") != true || f.read("EnableContentDownloading") != true {
		t.Fatal("on the server", f.policy)
	}
	if countRows(t, s, "SELECT allow_4k_transcode FROM service_accounts WHERE uuid=?", service) != 1 {
		t.Fatal("4K transcoding is still off")
	}
	// Asking again finds nothing missing, so nothing is sent.
	writes := f.writes
	if w := apiRequest(a, "POST", memberPath(m, "/access"), owner, map[string]any{"revision": m["revision"]}, nil); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	again := memberServer(waitMember(t, a, owner, user))
	if f.writes != writes || !slices.Equal(strings1(again["given"].(map[string]any)["library_ids"]), []string{"shows"}) {
		t.Fatal("gave it twice", f.writes, again)
	}
}

func TestPlanNeverTakesAccessAway(t *testing.T) {
	a, s, owner, user, _, f := planMemberSetup(t)
	f.policy["EnabledFolders"], f.policy["EnableLiveTvAccess"], f.policy["EnableContentDownloading"] = []any{"movies", "shows"}, true, true
	plan := memberPlan(t, a, s, owner, map[string]any{"allow_downloads": false, "allow_live_tv": false, "allow_4k_transcode": false}, nil)
	got := memberServer(addMember(t, a, owner, user, plan))
	given := got["given"].(map[string]any)
	if f.writes != 0 || got["state"] != "given" || len(given["library_ids"].([]any)) != 0 || given["allow_downloads"] != false {
		t.Fatal(f.writes, got)
	}
}

func TestPlanCanGiveEveryLibrary(t *testing.T) {
	a, s, owner, user, _, f := planMemberSetup(t)
	got := memberServer(addMember(t, a, owner, user, memberPlan(t, a, s, owner, map[string]any{"all_libraries": true, "library_ids": []string{}}, nil)))
	if f.read("EnableAllFolders") != true || got["given"].(map[string]any)["all_libraries"] != true {
		t.Fatal(f.policy, got)
	}
	var before string
	if err := s.reader.QueryRow("SELECT json_extract(given,'$.libraries_before') FROM plan_access").Scan(&before); err != nil || before != `["movies"]` {
		t.Fatal("what they had before isn't kept", before, err)
	}
}

func TestMemberWithoutAnAccountNeedsAttention(t *testing.T) {
	a, s, owner, user, service, f := planMemberSetup(t)
	plan := memberPlan(t, a, s, owner, nil, nil)
	activityExec(t, s, "DELETE FROM service_links WHERE service_uuid=?", service)
	m := addMember(t, a, owner, user, plan)
	if got := memberServer(m); got["state"] != "attention" || got["code"] != "no_account" || f.writes != 0 {
		t.Fatal(got)
	}
	activityExec(t, s, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'owner',?)", user, service, utcTimestamp(time.Now()))
	if w := apiRequest(a, "POST", memberPath(m, "/access"), owner, map[string]any{"revision": m["revision"]}, nil); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	if got := memberServer(waitMember(t, a, owner, user)); got["state"] != "given" {
		t.Fatal(got)
	}
}

func TestPlanLeavesTurnedOffAndProtectedAccountsAlone(t *testing.T) {
	a, s, owner, user, service, f := planMemberSetup(t)
	plan := memberPlan(t, a, s, owner, nil, nil)
	runAccessEdit(t, a, owner, editDisableAccess, service)
	writes := f.writes
	if got := memberServer(addMember(t, a, owner, user, plan)); got["code"] != "turned_off" || f.writes != writes {
		t.Fatal(got, f.writes)
	}
}

func TestLostAnswerIsLookedUpNotSentAgain(t *testing.T) {
	a, s, owner, user, _, f := planMemberSetup(t)
	plan := memberPlan(t, a, s, owner, map[string]any{"allow_downloads": false, "allow_live_tv": false, "allow_4k_transcode": false}, nil)
	f.dropNext = true
	m := addMember(t, a, owner, user, plan)
	if got := memberServer(m); got["code"] != "uncertain" || len(got["given"].(map[string]any)["library_ids"].([]any)) != 0 || f.writes != 1 {
		t.Fatal(got, f.writes)
	}
	f.mu.Lock()
	f.failRead = false
	f.mu.Unlock()
	if w := apiRequest(a, "POST", memberPath(m, "/access"), owner, map[string]any{"revision": m["revision"]}, nil); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	got := memberServer(waitMember(t, a, owner, user))
	if got["state"] != "given" || !slices.Equal(strings1(got["given"].(map[string]any)["library_ids"]), []string{"shows"}) || f.writes != 1 {
		t.Fatal(got, f.writes)
	}
}

func TestRestartRecordsWhatWasGiven(t *testing.T) {
	a, s, owner, user, _, _ := planMemberSetup(t)
	m := addMember(t, a, owner, user, memberPlan(t, a, s, owner, map[string]any{"allow_downloads": false, "allow_live_tv": false, "allow_4k_transcode": false}, nil))
	// As if MUM stopped after the server answered and before the result was kept.
	activityExec(t, s, "UPDATE plan_members SET run_token='stopped'")
	activityExec(t, s, `UPDATE plan_access SET state='working',given='{}',step='{"library_ids":["shows"]}',operation_id=(SELECT id FROM edit_operations WHERE action='update_libraries')`)
	if err := a.recoverPlanAccess(t.Context()); err != nil {
		t.Fatal(err)
	}
	got := memberServer(waitMember(t, a, owner, user))
	if got["code"] != "interrupted" || !slices.Equal(strings1(got["given"].(map[string]any)["library_ids"]), []string{"shows"}) {
		t.Fatal(m, got)
	}
}

func TestPlanGivesRequestPermissionsAndLimits(t *testing.T) {
	a, s, owner, user, _, _ := planMemberSetup(t)
	limits := map[string]any{"movie_limit": 3, "movie_days": 7, "season_limit": nil, "season_days": 7, "album_limit": nil, "album_days": 7}
	plan := memberPlan(t, a, s, owner, nil, map[string]any{"length_days": 30, "request_permissions": []string{"request_4k_movies"}, "request_limits": limits})
	holds := func(name string) bool {
		t.Helper()
		one, err := hasPermission(t.Context(), s.reader, user, name)
		if err != nil {
			t.Fatal(err)
		}
		all, err := heldPermissions(t.Context(), s.reader, user)
		if err != nil || slices.Contains(all, name) != one {
			t.Fatal("the two checks disagree on", name, one, all, err)
		}
		return one
	}
	if holds("request_4k_movies") {
		t.Fatal("had it before")
	}
	m := addMember(t, a, owner, user, plan)
	if !holds("request_4k_movies") || holds("review_requests") || holds("administrator") {
		t.Fatal("wrong permissions")
	}
	if m["status"] != "active" || m["ends_at"] == nil {
		t.Fatal(m)
	}
	if l, err := effectiveLimits(t.Context(), s.reader, user); err != nil || l.MovieLimit == nil || *l.MovieLimit != 3 {
		t.Fatal(l, err)
	}
	view := responseData(t, apiRequest(a, "GET", "/api/users/"+user+"/request-limits", owner, nil, nil))
	if view["plan"].(map[string]any)["name"] != "VIP" {
		t.Fatal(view)
	}
	// Their own limits come before the plan's.
	activityExec(t, s, "INSERT INTO user_request_limits(user_uuid,movie_limit,movie_days,season_days,revision,updated_at) VALUES(?,9,7,7,1,'2026-12-25T00:00:00Z')", user)
	if l, _ := effectiveLimits(t.Context(), s.reader, user); l.MovieLimit == nil || *l.MovieLimit != 9 {
		t.Fatal(l)
	}
	activityExec(t, s, "DELETE FROM user_request_limits")
	// Once the time is over the plan gives no permissions.
	activityExec(t, s, "UPDATE plan_members SET ends_at='2026-01-01T00:00:00Z'")
	if holds("request_4k_movies") {
		t.Fatal("still allowed after the end")
	}
	if l, _ := effectiveLimits(t.Context(), s.reader, user); l.MovieLimit != nil && *l.MovieLimit == 3 {
		t.Fatal("still limited after the end")
	}
	if m := waitMember(t, a, owner, user); m["status"] != "ended" {
		t.Fatal(m)
	}
}

func TestMembersAreRefusedWhenThePlanCannotTakeThem(t *testing.T) {
	a, s, owner, user, _, _ := planMemberSetup(t)
	actor, _ := s.Authenticate(t.Context(), owner)
	plan := memberPlan(t, a, s, owner, nil, map[string]any{"max_members": 1})
	add := func(user string, change map[string]any) string {
		t.Helper()
		body := map[string]any{"user_uuid": user, "plan_id": plan["id"], "plan_revision": plan["revision"], "for_life": false}
		maps.Copy(body, change)
		w := apiRequest(a, "POST", "/api/plan-members", owner, body, nil)
		if w.Code == 201 {
			return ""
		}
		return errorCode(t, w.Body.String())
	}
	other, _ := s.CreateAccount(t.Context(), actor.UUID, "other", "fixture-hash", false)
	for _, c := range []struct {
		user   string
		change map[string]any
		code   string
	}{
		{"nobody", nil, "INVALID_PLAN_MEMBER"}, {newUUID(), nil, "NOT_FOUND"}, {user, map[string]any{"plan_id": 99}, "NOT_FOUND"}, {user, map[string]any{"plan_revision": 9}, "PLAN_CHANGED"},
		{actor.UUID, nil, "MEMBER_NOT_ALLOWED"}, {user, nil, ""}, {user, nil, "ALREADY_MEMBER"}, {other, nil, "PLAN_FULL"},
	} {
		if got := add(c.user, c.change); got != c.code {
			t.Errorf("%v: %q, not %q", c.change, got, c.code)
		}
	}
	waitMember(t, a, owner, user)
	activityExec(t, s, "UPDATE subscription_settings SET enabled=0")
	if got := add(other, nil); got != "SUBSCRIPTIONS_OFF" {
		t.Error(got)
	}
	member, _ := requestMember(t, a, s, owner, "helper", "review_requests")
	for _, r := range [][2]string{{"GET", "/api/plan-members"}, {"POST", "/api/plan-members"}, {"POST", "/api/plan-members/1/access"}, {"POST", "/api/plan-members/1/remove"}} {
		if w := apiRequest(a, r[0], r[1], member, map[string]any{}, nil); w.Code != 403 {
			t.Error(r, w.Code)
		}
	}
}

func TestRemovingAMemberKeepsTheirServerAccess(t *testing.T) {
	a, s, owner, user, _, f := planMemberSetup(t)
	plan := memberPlan(t, a, s, owner, nil, map[string]any{"request_permissions": []string{"request_4k_movies"}})
	m := addMember(t, a, owner, user, plan)
	writes := f.writes
	remove := func(revision any) int {
		return apiRequest(a, "POST", memberPath(m, "/remove"), owner, map[string]any{"revision": revision}, nil).Code
	}
	if remove(9) != 409 || remove(m["revision"]) != 200 || remove(m["revision"]) != 404 {
		t.Fatal("removing")
	}
	if f.writes != writes || !slices.Equal(strings1(f.read("EnabledFolders")), []string{"movies", "shows"}) {
		t.Fatal("the server was changed")
	}
	if held, _ := hasPermission(t.Context(), s.reader, user, "request_4k_movies"); held {
		t.Fatal("still allowed to request")
	}
	if countRows(t, s, "SELECT count(*) FROM audit_events WHERE action IN ('plan_member.add','plan_member.remove')") != 2 {
		t.Fatal("not in the audit log")
	}
	addMember(t, a, owner, user, plan)
}

func TestPaidPlanRunsForOnePeriodUnlessForLife(t *testing.T) {
	at := time.Date(2027, 1, 31, 12, 0, 0, 0, time.UTC)
	if got := addMonths(at, 1); !got.Equal(time.Date(2027, 2, 28, 12, 0, 0, 0, time.UTC)) {
		t.Error(got)
	}
	if got := addMonths(at, 12); !got.Equal(time.Date(2028, 1, 31, 12, 0, 0, 0, time.UTC)) {
		t.Error(got)
	}
	a, s, owner, user, _, _ := planMemberSetup(t)
	plan := memberPlan(t, a, s, owner, nil, map[string]any{"price": map[string]any{"amount": 500, "currency": "USD", "every": "month"}})
	w := apiRequest(a, "POST", "/api/plan-members", owner, map[string]any{"user_uuid": user, "plan_id": plan["id"], "plan_revision": plan["revision"], "for_life": true}, nil)
	if w.Code != 201 || responseData(t, w)["ends_at"] != nil {
		t.Fatal(w.Body.String())
	}
	m := waitMember(t, a, owner, user)
	apiRequest(a, "POST", memberPath(m, "/remove"), owner, map[string]any{"revision": m["revision"]}, nil)
	if m := addMember(t, a, owner, user, plan); m["status"] != "active" || m["ends_at"] == nil {
		t.Fatal(m)
	}
}

func TestPlanAsksOnlyForWhatAServiceCanDo(t *testing.T) {
	everything := planServer{AllLibraries: true, AllowDownloads: true, AllowLiveTV: true, Allow4KTranscode: true}
	account := planAccount{kind: "plex", held: []string{"1"}, available: []string{"1", "2"}}
	// A Plex friend gets every library there is, by name.
	if step, op := account.missing(everything); op.HasAllLibraries || !slices.Equal(op.AddLibraryIDs, []string{"2"}) || step.AllLibraries {
		t.Fatal(step, op)
	}
	// Kavita has no Live TV and no transcoding to turn on.
	account = planAccount{kind: "kavita", all: true, available: []string{"1"}, downloads: true}
	if step, op := account.missing(everything); op.Action != "" {
		t.Fatal(step, op)
	}
	// A library that is gone from the server can't be given.
	if _, op := (planAccount{kind: "jellyfin", available: []string{"1"}}).missing(planServer{LibraryIDs: []string{"9"}}); op.Action != "" {
		t.Fatal(op)
	}
}

// Some services let MUM choose someone's libraries only when it invites them.
func TestPlanSaysWhenLibrariesCannotBeChanged(t *testing.T) {
	plan := planServer{LibraryIDs: []string{"1", "2"}}
	for _, kind := range []string{"tofa", "romm"} {
		account := planAccount{kind: kind, held: []string{"1"}, available: []string{"1", "2"}}
		if _, op := account.missing(plan); op.Action != "" || account.lacking(plan) != planFixedLibraries {
			t.Fatal(kind, op, account.lacking(plan))
		}
		account.all = true
		if got := account.lacking(plan); got != "" {
			t.Fatal(kind, got)
		}
	}
	account := planAccount{kind: "jellyfin", held: []string{"1"}, available: []string{"1"}}
	if got := account.lacking(plan); got != planNoLibrary {
		t.Fatal(got)
	}
	account.available = []string{"1", "2"}
	if got := account.lacking(plan); got != "" {
		t.Fatal("libraries MUM can change are changed, not reported", got)
	}
}
