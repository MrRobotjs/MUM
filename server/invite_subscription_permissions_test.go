package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// The parts of Manage Invites open only their own calls, and only people who
// may copy a link see what opens the invite.
func TestInvitePermissionsOpenOnlyTheirOwnPart(t *testing.T) {
	f := newDelegateFixture(t)
	server := addPlanServer(t, f.s, "Home", "jellyfin")
	grants := []map[string]any{{"server_id": server, "all_libraries": false, "library_ids": []string{"movies"}}}
	tokens := map[string]string{}
	for _, name := range []string{"view_invites", "create_invites", "edit_invites", "revoke_invites", "settle_sign_ups", "manage_invites", "view_subscriptions"} {
		tokens[name], _ = f.holder(t, name, name)
	}
	create := map[string]any{"grants": grants, "custom_path": "movie-night"}
	for _, name := range []string{"view_invites", "edit_invites", "revoke_invites", "settle_sign_ups"} {
		if status, body := f.call("POST", "/api/invitations", tokens[name], create); status != 403 {
			t.Error(name, "created an invite", status, body)
		}
	}
	w := apiRequest(f.a, "POST", "/api/invitations", tokens["create_invites"], create, nil)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	made := responseData(t, w)
	id := made["id"]
	path := fmt.Sprintf("/api/invitations/%d", int64(id.(float64)))
	for name, token := range tokens {
		if status, _ := f.call("GET", path+"/traffic", token, nil); (status == 200) != (name != "view_subscriptions") {
			t.Error(name, "invite traffic", status)
		}
		if name == "view_subscriptions" {
			if status, _ := f.call("GET", path, token, nil); status != 403 {
				t.Error("someone without View Invites read an invite", status)
			}
			continue
		}
		copies := name == "create_invites" || name == "manage_invites"
		for _, read := range []string{path, "/api/invitations", "/api/invitations?include_archived=1"} {
			status, body := f.call("GET", read, token, nil)
			if status != 200 || strings.Contains(body, "movie-night") != copies || strings.Contains(body, "token_prefix") != copies {
				t.Error(name, read, status, body)
			}
		}
		if status, _ := f.call("GET", path+"/share-link", token, nil); (status == 200) != copies {
			t.Error(name, "read the link", status)
		}
		if status, _ := f.call("GET", "/api/invitations/options", token, nil); (status == 200) != (copies || name == "edit_invites") {
			t.Error(name, "read what an invite can offer", status)
		}
	}
	revision := 1
	change := func() map[string]any {
		return map[string]any{"revision": revision, "grants": grants, "is_active": true, "max_uses": 3}
	}
	act := func(action string) map[string]any { return map[string]any{"ids": []any{id}, "action": action} }
	for _, c := range []struct {
		name, method, path string
		body               any
		allowed            bool
	}{
		{"create_invites", "PATCH", path, change(), false},
		{"revoke_invites", "PATCH", path, change(), false},
		{"edit_invites", "PATCH", path, change(), true},
		{"view_invites", "POST", "/api/invitations/actions", act("disable"), false},
		{"create_invites", "POST", "/api/invitations/actions", act("disable"), false},
		{"edit_invites", "POST", "/api/invitations/actions", act("disable"), false},
		{"edit_invites", "POST", "/api/invitations/actions", act("archive"), false},
		{"edit_invites", "DELETE", path, nil, false},
		{"revoke_invites", "POST", "/api/invitations/actions", act("disable"), true},
		{"revoke_invites", "POST", "/api/invitations/actions", act("enable"), false},
		{"edit_invites", "POST", "/api/invitations/actions", act("enable"), true},
		{"revoke_invites", "DELETE", path, nil, true},
		{"revoke_invites", "POST", "/api/invitations/actions", act("archive"), true},
		{"edit_invites", "POST", "/api/invitations/actions", act("purge"), false},
		{"revoke_invites", "POST", "/api/invitations/actions", act("purge"), true},
	} {
		status, body := f.call(c.method, c.path, tokens[c.name], c.body)
		if c.allowed && status != 200 || !c.allowed && status != 403 {
			t.Error(c.name, c.method, c.path, c.body, status, body)
		}
	}
}

func TestShareableServersLeaveOutAddresses(t *testing.T) {
	f := newDelegateFixture(t)
	addPlanServer(t, f.s, "Home", "jellyfin")
	for _, name := range []string{"view_invites", "view_subscriptions"} {
		token, _ := f.holder(t, name, name)
		status, body := f.call("GET", "/api/shareable-servers", token, nil)
		if status != 200 || !strings.Contains(body, `"server_nickname":"Home"`) || !strings.Contains(body, `"external_id":"shows"`) || !strings.Contains(body, `"takes_invites":true`) {
			t.Error(name, status, body)
		}
		if strings.Contains(body, "home.invalid") || strings.Contains(body, "fixture-secret") || strings.Contains(body, "url") {
			t.Error("shows where the server is", body)
		}
	}
	token, _ := f.holder(t, "users", "manage_users")
	if status, _ := f.call("GET", "/api/shareable-servers", token, nil); status != 403 {
		t.Error("someone without either permission read the servers", status)
	}
}

func TestSubscriptionPermissionsOpenOnlyTheirOwnPart(t *testing.T) {
	f := newDelegateFixture(t)
	server := addPlanServer(t, f.s, "Home", "jellyfin")
	activityExec(t, f.s, "UPDATE subscription_settings SET enabled=1")
	person := f.person(t, "person")
	plan := createPlan(t, f.a, f.ownerToken, planBody(server, nil))
	calls := map[string]struct {
		method, path string
		body         any
	}{
		"edit_plans":       {"POST", planPath(plan, "/archive"), map[string]any{"revision": 99}},
		"manage_members":   {"POST", "/api/plan-members", map[string]any{"user_uuid": person, "plan_id": plan["id"], "plan_revision": 99}},
		"payment_settings": {"GET", "/api/settings/subscriptions", nil},
	}
	for _, holder := range []string{"view_subscriptions", "edit_plans", "manage_members", "payment_settings", "manage_subscriptions"} {
		token, _ := f.holder(t, holder, holder)
		if status, body := f.call("GET", "/api/plans", token, nil); status != 200 {
			t.Error(holder, "can't see plans", status, body)
		}
		if status, body := f.call("GET", "/api/plan-members", token, nil); status != 200 {
			t.Error(holder, "can't see members", status, body)
		}
		for part, c := range calls {
			status, body := f.call(c.method, c.path, token, c.body)
			if (status != 403) != (holder == part || holder == "manage_subscriptions") {
				t.Error(holder, part, status, body)
			}
		}
	}
}

func TestPlansOnlyGiveWhatTheEditorHas(t *testing.T) {
	f := newDelegateFixture(t)
	server := addPlanServer(t, f.s, "Home", "jellyfin")
	token, _ := f.holder(t, "editor", "edit_plans", "request_series")
	body := func(more map[string]any, permissions ...string) map[string]any {
		b := planBody(server, more)
		b["request_permissions"] = append([]string{}, permissions...)
		return b
	}
	if status, text := f.call("POST", "/api/plans", token, body(nil, "request_music")); status != 403 || !strings.Contains(text, "PERMISSION_NOT_HELD") {
		t.Error("gave a permission not held", status, text)
	}
	if status, text := f.call("POST", "/api/plans", token, body(map[string]any{"name": "Shows"}, "request_series")); status != 201 {
		t.Error("held permission", status, text)
	}
	plan := createPlan(t, f.a, f.ownerToken, body(nil, "request_music"))
	if status, text := f.call("PUT", planPath(plan, ""), token, body(map[string]any{"revision": 1})); status != 403 || !strings.Contains(text, "PERMISSION_NOT_HELD") {
		t.Error("took away a permission not held", status, text)
	}
	if status, text := f.call("PUT", planPath(plan, ""), token, body(map[string]any{"revision": 1}, "request_music", "request_series")); status != 200 {
		t.Error("kept a permission not held", status, text)
	}
}

// Someone with only Manage Members gives people what the plan has, although
// they can't edit accounts themselves.
func TestManageMembersGivesAccessWithoutEditUsers(t *testing.T) {
	a, s, owner, user, _, f := planMemberSetup(t)
	helper, helperID := requestMember(t, a, s, owner, "helper", "manage_members")
	free := memberPlan(t, a, s, owner, nil, map[string]any{"length_days": 30})
	m := addMember(t, a, helper, user, free)
	if got := memberServer(m); got["state"] != "given" || m["can_change"] != true {
		t.Fatal(m)
	}
	hasAccess(t, f, []string{"movies", "shows"}, true, true)
	if countRows(t, s, "SELECT count(*) FROM plan_members WHERE run_key IS NOT NULL AND run_token IS NOT NULL") != 0 {
		t.Fatal("the key outlived its run")
	}
	other := memberPlan(t, a, s, owner, map[string]any{"library_ids": []string{"movies"}, "allow_downloads": false, "allow_live_tv": false}, map[string]any{"name": "Small", "length_days": 30})
	m = changeMember(t, a, helper, m, "/change", map[string]any{"plan_id": other["id"], "plan_revision": other["revision"]})
	hasAccess(t, f, []string{"movies"}, false, false)
	m = changeMember(t, a, helper, m, "/access", nil)
	m = changeMember(t, a, helper, m, "/end", nil)
	if m["status"] != "ended" {
		t.Fatal(m)
	}
	m = changeMember(t, a, helper, m, "/renew", nil)
	if m["status"] != "active" || memberServer(m)["state"] != "given" {
		t.Fatal(m)
	}
	// Nobody puts themselves on a plan with it.
	if w := apiRequest(a, "POST", "/api/plan-members", helper, map[string]any{"user_uuid": helperID, "plan_id": free["id"], "plan_revision": free["revision"], "for_life": true}, nil); w.Code != 403 {
		t.Fatal("a helper took a plan for themselves", w.Code, w.Body.String())
	}
}

func TestManageMembersReachesOnlyPeopleBelow(t *testing.T) {
	a, s, owner, user, _, _ := planMemberSetup(t)
	helper, _ := requestMember(t, a, s, owner, "helper", "manage_members")
	viewer, _ := requestMember(t, a, s, owner, "viewer", "view_subscriptions")
	administrator, _ := requestMember(t, a, s, owner, "administrator", "admin")
	plan := memberPlan(t, a, s, owner, nil, map[string]any{"length_days": 30})
	m := addMember(t, a, owner, user, plan)
	activityExec(t, s, "INSERT INTO admin_roles(id,name,position) VALUES('above','Above',60)")
	activityExec(t, s, "INSERT INTO admin_privileges(user_uuid,role_id) VALUES(?,'above')", user)
	for token, can := range map[string]bool{helper: false, viewer: false, administrator: true, owner: true} {
		if got := waitMember(t, a, token, user)["can_change"]; got != can {
			t.Error("can_change", got, "want", can)
		}
		if got := responseData(t, apiRequest(a, "GET", "/api/plan-members?user="+user, token, nil, nil))["can_manage"]; got != can {
			t.Error("can_manage", got, "want", can)
		}
	}
	held := map[string]any{"members": []any{map[string]any{"id": m["id"], "revision": m["revision"]}}}
	for _, action := range []string{"/access", "/renew", "/end", "/remove"} {
		if w := apiRequest(a, "POST", memberPath(m, action), helper, map[string]any{"revision": m["revision"]}, nil); w.Code != 403 {
			t.Error(action, w.Code, w.Body.String())
		}
	}
	if w := apiRequest(a, "POST", memberPath(m, "/change"), helper, map[string]any{"revision": m["revision"], "plan_id": plan["id"], "plan_revision": plan["revision"]}, nil); w.Code != 403 {
		t.Error("change", w.Code, w.Body.String())
	}
	activityExec(t, s, "UPDATE plan_members SET held_at='2026-12-27T10:00:00Z'")
	if w := apiRequest(a, "POST", "/api/plan-members/end-held", helper, held, nil); w.Code != 403 {
		t.Error("end held", w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM plan_members WHERE end_approved=1") != 0 {
		t.Error("a refused ending was approved")
	}
	kept := setShown(t, a, helper, false, user)["kept"].([]any)
	if len(kept) != 1 || kept[0].(map[string]any)["reason"] != shownRanksAbove {
		t.Error(kept)
	}
}

func TestManageMembersSeesWhoCanBePutOnAPlan(t *testing.T) {
	a, s, owner, user, _, _ := planMemberSetup(t)
	helper, helperID := requestMember(t, a, s, owner, "helper", "manage_members")
	lister, _ := requestMember(t, a, s, owner, "lister", "manage_members", "view_users")
	viewer, _ := requestMember(t, a, s, owner, "viewer", "view_subscriptions")
	_, administratorID := requestMember(t, a, s, owner, "administrator", "admin")
	_, free := requestMember(t, a, s, owner, "free")
	_, above := requestMember(t, a, s, owner, "above")
	activityExec(t, s, "INSERT INTO admin_roles(id,name,position) VALUES('above','Above',60)")
	activityExec(t, s, "INSERT INTO admin_privileges(user_uuid,role_id) VALUES(?,'above')", above)
	activityExec(t, s, "UPDATE user_accounts SET email='free@example.com' WHERE uuid=?", free)
	addMember(t, a, owner, user, memberPlan(t, a, s, owner, nil, map[string]any{"length_days": 30}))
	if w := apiRequest(a, "GET", "/api/plan-members/people", viewer, nil, nil); w.Code != 403 {
		t.Error("someone without Manage Members read the people", w.Code)
	}
	read := func(token string) map[string]any {
		w := apiRequest(a, "GET", "/api/plan-members/people", token, nil, nil)
		var body struct{ Data []map[string]any }
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		emails := map[string]any{}
		for _, p := range body.Data {
			emails[p["user_uuid"].(string)] = p["email"]
		}
		return emails
	}
	for name, token := range map[string]string{"helper": helper, "lister": lister, "owner": owner} {
		people := read(token)
		if _, ok := people[free]; !ok {
			t.Error(name, "can't find someone to add")
		}
		if _, ok := people[above]; ok != (name == "owner") {
			t.Error(name, "someone ranked above is listed:", ok)
		}
		for _, out := range []string{user, administratorID} {
			if _, ok := people[out]; ok {
				t.Error(name, "lists someone who can't be added", out)
			}
		}
		if (people[free] == nil) != (name == "helper") {
			t.Error(name, "email", people[free])
		}
	}
	if _, ok := read(helper)[helperID]; ok {
		t.Error("someone can add themselves")
	}
}

// The key that gives a member their access is good only while Subscriptions
// is on, so someone with Manage Members can't start it otherwise.
func TestManageMembersNeedsSubscriptionsOn(t *testing.T) {
	a, s, owner, user, _, _ := planMemberSetup(t)
	helper, _ := requestMember(t, a, s, owner, "helper", "manage_members")
	m := addMember(t, a, owner, user, memberPlan(t, a, s, owner, nil, nil))
	activityExec(t, s, "UPDATE subscription_settings SET enabled=0")
	if w := apiRequest(a, "POST", memberPath(m, "/access"), helper, map[string]any{"revision": m["revision"]}, nil); w.Code != 409 || !strings.Contains(w.Body.String(), "SUBSCRIPTIONS_OFF") {
		t.Fatal(w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM plan_members WHERE run_token IS NOT NULL") != 0 {
		t.Fatal("a refused run stayed claimed")
	}
}

func TestSubscriptionViewersAlwaysSeeSubscriptions(t *testing.T) {
	f := newDelegateFixture(t)
	activityExec(t, f.s, "UPDATE subscription_settings SET enabled=1")
	viewer, id := f.holder(t, "viewer", "view_subscriptions")
	activityExec(t, f.s, "UPDATE user_accounts SET subscriptions_hidden=1 WHERE uuid=?", id)
	if !seesSubscriptions(t, f.a, viewer) {
		t.Fatal("hidden from someone who may see them")
	}
	kept := setShown(t, f.a, f.ownerToken, false, id)["kept"].([]any)
	if len(kept) != 1 || kept[0].(map[string]any)["reason"] != shownStaff {
		t.Fatal(kept)
	}
}

func TestBlockTitlesSeesAndKeepsTheBlocklist(t *testing.T) {
	a, s, owner, _, _, _ := manageSetup(t)
	blocker, _ := requestMember(t, a, s, owner, "blocker", "block_titles")
	reviewer, _ := requestMember(t, a, s, owner, "reviewer", "review_requests", "delete_requests")
	body := map[string]any{"media_type": "movie", "tmdb_id": 603, "reason": "No"}
	if w := apiRequest(a, "PUT", "/api/admin-requests/blocklist", reviewer, body, nil); w.Code != 403 {
		t.Fatal("blocked without the permission", w.Code)
	}
	if w := apiRequest(a, "PUT", "/api/admin-requests/blocklist", blocker, body, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := apiRequest(a, "GET", "/api/discover/movie/603", blocker, nil, nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"blocked":true`) {
		t.Fatal("can't see what they blocked", w.Code, w.Body.String())
	}
	if w := apiRequest(a, "GET", "/api/discover/movie/603", reviewer, nil, nil); w.Code != 404 {
		t.Fatal("a blocked title is shown", w.Code)
	}
	if w := apiRequest(a, "DELETE", "/api/admin-requests/blocklist/movie/603", blocker, nil, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}

// Whoever had Manage Requests keeps what it gave, and doesn't get Block Titles.
func TestBlockTitlesMigrationGivesNobodyMore(t *testing.T) {
	s := storeBefore(t, "124", `INSERT INTO admin_roles(id,name,position) VALUES('managers','Managers',10),('others','Others',5);
	 INSERT INTO admin_role_permissions VALUES('managers','manage_requests'),('managers','auto_approve_movies'),('others','view_requests');
	 INSERT INTO everyone_permissions VALUES('manage_requests')`)
	parts := `('view_requests','review_requests','delete_requests','remove_requested_media','advanced_requests','auto_approve_movies','auto_approve_series','auto_approve_music','auto_approve_4k_movies','auto_approve_4k_series')`
	for query, want := range map[string]int{
		"SELECT count(*) FROM admin_role_permissions WHERE role_id='managers' AND permission_id IN " + parts:    10,
		"SELECT count(*) FROM admin_role_permissions WHERE role_id='managers'":                                  10,
		"SELECT count(*) FROM admin_role_permissions WHERE role_id='others'":                                    1,
		"SELECT count(*) FROM role_password_grants WHERE role_id='managers'":                                    9,
		"SELECT count(*) FROM role_password_grants WHERE permission_id='auto_approve_movies'":                   0,
		"SELECT count(*) FROM everyone_permissions WHERE permission_id IN " + parts:                             10,
		"SELECT count(*) FROM everyone_password_grants":                                                         10,
		"SELECT count(*) FROM admin_role_permissions WHERE permission_id IN ('manage_requests','block_titles')": 0,
		"SELECT count(*) FROM everyone_permissions WHERE permission_id IN ('manage_requests','block_titles')":   0,
	} {
		if got := countRows(t, s, query); int(got) != want {
			t.Error(query, got, "want", want)
		}
	}
}

// A sign-up that got stuck is settled only with Settle Sign-ups.
func TestSettleSignUpsIsItsOwnPermission(t *testing.T) {
	f := newDelegateFixture(t)
	path := "/api/provisioning-jobs/" + newUUID() + "/cancel"
	body := map[string]any{"revision": 1, "reason": "The server was replaced.", "acknowledge_in_flight_risk": true}
	for name, want := range map[string]int{"view_invites": 403, "revoke_invites": 403, "settle_sign_ups": 409, "manage_invites": 409} {
		token, _ := f.holder(t, name, name)
		if status, text := f.call("POST", path, token, body); status != want {
			t.Error(name, status, text)
		}
	}
}
