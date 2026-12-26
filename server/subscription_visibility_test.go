package main

import (
	"slices"
	"testing"
	"time"
)

func setShown(t *testing.T, a *App, owner string, shown bool, users ...string) map[string]any {
	t.Helper()
	w := apiRequest(a, "PUT", "/api/users/subscriptions/shown", owner, map[string]any{"user_uuids": users, "shown": shown}, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	return responseData(t, w)
}

func seesSubscriptions(t *testing.T, a *App, session string) bool {
	t.Helper()
	return sessionFlags(t, a, session)["subscriptions"].(bool)
}

func TestInvitationKeepsFriendsAwayFromSubscriptions(t *testing.T) {
	a, s, owner, plan, _, f := invitedPlanSetup(t, map[string]any{"price": nil, "trial_days": nil})
	server := plan["servers"].([]any)[0].(map[string]any)["server_id"]
	grants := []map[string]any{{"server_id": server, "all_libraries": false, "library_ids": []string{"movies"}}}
	for name, show := range map[string]bool{"Friend": false, "Guest": true} {
		created := responseData(t, apiRequest(a, "POST", "/api/invitations", owner, map[string]any{"grants": grants, "show_subscriptions": show}, nil))
		if created["show_subscriptions"] != show {
			t.Fatal(created)
		}
		if w := apiRequest(a, "POST", "/api/public/invitations/"+created["token"].(string)+"/redeem", "", redeemBody(name, newUUID()), nil); w.Code != 201 {
			t.Fatal(w.Code, w.Body.String())
		}
		var user string
		if err := s.reader.QueryRow("SELECT user_uuid FROM provisioning_jobs WHERE requested_username=?", name).Scan(&user); err != nil {
			t.Fatal(err)
		}
		me := ownSession(t, s, user)
		if got := seesSubscriptions(t, a, me); got != show {
			t.Fatal(name, got)
		}
		page := ownPage(t, a, me)
		if page["enabled"] != show || (len(page["plans"].([]any)) > 0) != show {
			t.Fatal(name, page)
		}
		if code, body := startPlan(a, me, plan); show != (code/100 == 2) || !show && errorCode(t, body) != "SUBSCRIPTIONS_OFF" {
			t.Fatal(name, code, body)
		}
		// The test server makes the same account for the next person.
		a.provisionWG.Wait()
		activityExec(t, s, "DELETE FROM service_links")
		activityExec(t, s, "DELETE FROM service_accounts")
		f.mu.Lock()
		f.policies = 0
		f.mu.Unlock()
	}
}

func TestAdministratorShowsAndHidesSubscriptions(t *testing.T) {
	a, s, owner, user, _, _ := planMemberSetup(t)
	plan := memberPlan(t, a, s, owner, nil, nil)
	me := ownSession(t, s, user)
	var admin string
	if err := s.reader.QueryRow("SELECT uuid FROM user_accounts WHERE kind='owner'").Scan(&admin); err != nil {
		t.Fatal(err)
	}
	out := setShown(t, a, owner, false, user, admin)
	if !slices.Equal(out["changed"].([]any), []any{user}) || out["kept"].([]any)[0].(map[string]any)["reason"] != shownStaff || seesSubscriptions(t, a, me) || !seesSubscriptions(t, a, owner) {
		t.Fatal(out)
	}
	view := responseData(t, apiRequest(a, "GET", "/api/plan-members?user="+user, owner, nil, nil))
	if view["shown"] != false {
		t.Fatal(view)
	}
	if w := apiRequest(a, "PUT", "/api/users/subscriptions/shown", me, map[string]any{"user_uuids": []string{user}, "shown": true}, nil); w.Code != 403 {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, body := range []map[string]any{{"user_uuids": []string{}, "shown": true}, {"user_uuids": []string{user}}, {"user_uuids": []string{user, user}, "shown": true}} {
		if w := apiRequest(a, "PUT", "/api/users/subscriptions/shown", owner, body, nil); w.Code != 400 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	// Someone without a MUM account is left out, and the others still change.
	stranger := "9f1c2e4a-7b3d-4c58-8a6e-0d5f2b7c1e93"
	for _, shown := range []bool{true, false} {
		out = setShown(t, a, owner, shown, stranger, user)
		if !slices.Equal(out["changed"].([]any), []any{user}) || out["kept"].([]any)[0].(map[string]any)["reason"] != shownNoAccount || seesSubscriptions(t, a, me) != shown {
			t.Fatal(out)
		}
	}
	// Being put on a plan shows it, and it stays shown while they are on it.
	addMember(t, a, owner, user, plan)
	waitMember(t, a, owner, user)
	if !seesSubscriptions(t, a, me) {
		t.Fatal("a member doesn't see their plan")
	}
	if out = setShown(t, a, owner, false, user); len(out["changed"].([]any)) != 0 || out["kept"].([]any)[0].(map[string]any)["reason"] != shownOnPlan || !seesSubscriptions(t, a, me) {
		t.Fatal(out)
	}
}

func TestPlanDecidesTheEndInsteadOfAnOldEndDate(t *testing.T) {
	a, s, owner, user, service, _ := planMemberSetup(t)
	plan := memberPlan(t, a, s, owner, nil, nil)
	past := utcTimestamp(time.Now().Add(-time.Hour))
	activityExec(t, s, "UPDATE user_accounts SET access_expires_at=? WHERE uuid=?", past, user)
	activityExec(t, s, "UPDATE service_accounts SET access_expires_at=? WHERE uuid=?", past, service)
	dates := func() int {
		return countRows(t, s, "SELECT (SELECT count(*) FROM user_accounts WHERE access_expires_at IS NOT NULL)+(SELECT count(*) FROM service_accounts WHERE access_expires_at IS NOT NULL)")
	}
	addMember(t, a, owner, user, plan)
	m := waitMember(t, a, owner, user)
	if dates() != 0 {
		t.Fatal("the old end date still counts")
	}
	if own := ownPage(t, a, ownSession(t, s, user)); own["member"] == nil {
		t.Fatal(own)
	}
	changeMember(t, a, owner, m, "/end", nil)
	if dates() != 2 || countRows(t, s, "SELECT count(*) FROM plan_paused_end_dates") != 0 {
		t.Fatal("the end dates didn't come back")
	}
}
