package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
)

var (
	trialPlan = map[string]any{"price": monthly["price"], "trial_days": 7}
	paidPlan  = map[string]any{"price": monthly["price"], "trial_days": nil}
)

func ownSession(t *testing.T, s *Store, user string) string {
	t.Helper()
	session, err := s.issueSession(t.Context(), user, false)
	if err != nil {
		t.Fatal(err)
	}
	return session.Access
}

func ownPage(t *testing.T, a *App, session string) map[string]any {
	t.Helper()
	w := apiRequest(a, "GET", "/api/account/subscription", session, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	return responseData(t, w)
}

// offered finds a plan by name among the ones someone sees on their page.
func offered(t *testing.T, page map[string]any, name string) map[string]any {
	t.Helper()
	for _, p := range page["plans"].([]any) {
		if p := p.(map[string]any); p["name"] == name {
			return p
		}
	}
	return nil
}

func startPlan(a *App, session string, plan map[string]any) (int, string) {
	w := apiRequest(a, "POST", "/api/account/subscription", session, map[string]any{"plan_id": plan["id"], "plan_revision": plan["revision"]}, nil)
	return w.Code, w.Body.String()
}

func TestPersonStartsAFreePlanThemselves(t *testing.T) {
	a, s, owner, user, _, f := planMemberSetup(t)
	plan := memberPlan(t, a, s, owner, nil, map[string]any{"name": "Free"})
	me := ownSession(t, s, user)
	page := ownPage(t, a, me)
	card := offered(t, page, "Free")
	if page["enabled"] != true || page["member"] != nil || card["start"] != "free" || card["blocked"] != nil {
		t.Fatal(page)
	}
	server := card["servers"].([]any)[0].(map[string]any)
	if !slices.Equal(strings1(server["libraries"]), []string{"Shows"}) || server["server_name"] == "" {
		t.Fatal("library names", server)
	}
	if code, body := startPlan(a, me, plan); code != 201 {
		t.Fatal(code, body)
	}
	m := waitMember(t, a, owner, user)
	if m["status"] != "lifetime" || memberServer(m)["state"] != "given" || !slices.Equal(strings1(f.read("EnabledFolders")), []string{"movies", "shows"}) {
		t.Fatal(m, f.policy)
	}
	if countRows(t, s, "SELECT count(*) FROM plan_members WHERE run_token IS NOT NULL OR run_key IS NOT NULL") != 0 {
		t.Fatal("the key outlived the run")
	}
	if countNotices(t, s, noticeSubscriptionStarted, "administrators") != 1 || countNotices(t, s, noticeSubscriptionStarted, "recipient") != 0 {
		t.Fatal("administrators weren't told")
	}
	page = ownPage(t, a, me)
	mine := page["member"].(map[string]any)
	if mine["status"] != "lifetime" || mine["plan"].(map[string]any)["name"] != "Free" || len(page["plans"].([]any)) != 0 {
		t.Fatal(page)
	}
	if code, body := startPlan(a, me, plan); code != 409 || errorCode(t, body) != "ALREADY_MEMBER" {
		t.Fatal(code, body)
	}
}

func TestFreeTrialEndsWithoutAGracePeriodAndHappensOnce(t *testing.T) {
	a, s, owner, user, _, f := planMemberSetup(t)
	first := memberPlan(t, a, s, owner, nil, trialPlan)
	second := memberPlan(t, a, s, owner, nil, map[string]any{"name": "Other", "price": monthly["price"], "trial_days": 7})
	me := ownSession(t, s, user)
	if card := offered(t, ownPage(t, a, me), "VIP"); card["start"] != "trial" {
		t.Fatal(card)
	}
	if code, body := startPlan(a, me, first); code != 201 {
		t.Fatal(code, body)
	}
	checkAPIExample(t, "GET /api/account/subscription", apiRequest(a, "GET", "/api/account/subscription", me, nil, nil))
	m := waitMember(t, a, owner, user)
	ends, err := time.Parse(time.RFC3339, m["ends_at"].(string))
	if left := time.Until(ends); m["status"] != "trial" || err != nil || left < 167*time.Hour || left > 169*time.Hour {
		t.Fatal(m, err)
	}
	runOut(t, a, s)
	if m = waitMember(t, a, owner, user); m["status"] != "ended" || !slices.Equal(strings1(f.read("EnabledFolders")), []string{"movies"}) {
		t.Fatal("a free trial got a grace period", m, f.policy)
	}
	if countNotices(t, s, "SUBSCRIPTION_DUE", "recipient") != 0 {
		t.Fatal("asked to pay for a free trial")
	}
	for session, link := range map[string]string{me: "/account?tab=subscription", owner: "/admin/subscriptions"} {
		var inbox struct {
			Data struct{ Notifications []adminNotification }
		}
		w := apiRequest(a, "GET", "/api/notifications", session, nil, nil)
		if err := json.Unmarshal(w.Body.Bytes(), &inbox); err != nil {
			t.Fatal(err, w.Body)
		}
		found := 0
		for _, notice := range inbox.Data.Notifications {
			if strings.HasPrefix(notice.Kind, "SUBSCRIPTION_") {
				found++
				if notice.Link == nil || *notice.Link != link {
					t.Fatal(notice.Kind, "opens the wrong page", w.Body)
				}
			}
		}
		if found == 0 {
			t.Fatal("no notice about the subscription", w.Body)
		}
	}
	page := ownPage(t, a, me)
	if card := offered(t, page, "Other"); card["start"] != nil || card["blocked"] != planStartHadTrial {
		t.Fatal(card)
	}
	if page["member"].(map[string]any)["status"] != "ended" {
		t.Fatal(page["member"])
	}
	if code, body := startPlan(a, me, second); errorCode(t, body) != "TRIAL_USED" {
		t.Fatal(code, body)
	}
	if code, body := startPlan(a, me, first); errorCode(t, body) != "ASK_ADMINISTRATOR" {
		t.Fatal("started the same plan again", code, body)
	}
	// An administrator marks it as paid, and it becomes an ordinary month.
	if m = changeMember(t, a, owner, m, "/renew", nil); m["status"] != "active" {
		t.Fatal(m)
	}
}

func TestPlansSomeoneCantStartThemselves(t *testing.T) {
	a, s, owner, user, _, f := planMemberSetup(t)
	paid := memberPlan(t, a, s, owner, nil, map[string]any{"name": "Paid", "price": paidPlan["price"]})
	hidden := memberPlan(t, a, s, owner, nil, map[string]any{"name": "Hidden", "shown": false})
	full := memberPlan(t, a, s, owner, nil, map[string]any{"name": "Full", "max_members": 1})
	me := ownSession(t, s, user)
	now := utcTimestamp(time.Now())
	activityExec(t, s, `INSERT INTO invites(token,created_at,updated_at,is_active) VALUES('held',?,?,1)`, now, now)
	activityExec(t, s, `INSERT INTO provisioning_jobs(id,invite_id,user_uuid,status,created_at,updated_at,request_hash,reservation_held,plan_id) SELECT ?,i.id,u.uuid,'running',?,?,?,1,? FROM invites i,user_accounts u WHERE i.token='held' AND u.kind='owner'`, newUUID(), now, now, tokenHash("held"), full["id"])
	page := ownPage(t, a, me)
	if offered(t, page, "Hidden") != nil || offered(t, page, "Paid")["blocked"] != planStartPaid || offered(t, page, "Full")["blocked"] != planStartFull {
		t.Fatal(page)
	}
	writes := f.writes
	for _, c := range []struct {
		plan map[string]any
		code string
	}{{paid, "ASK_ADMINISTRATOR"}, {full, "PLAN_FULL"}, {hidden, "RESOURCE_NOT_FOUND"}} {
		if code, body := startPlan(a, me, c.plan); code/100 != 4 || c.code != "RESOURCE_NOT_FOUND" && errorCode(t, body) != c.code || c.code == "RESOURCE_NOT_FOUND" && code != 404 {
			t.Fatal(c.code, code, body)
		}
	}
	if code, body := startPlan(a, owner, paid); errorCode(t, body) != "MEMBER_NOT_ALLOWED" {
		t.Fatal(code, body)
	}
	activityExec(t, s, "UPDATE subscription_settings SET enabled=0")
	if page := ownPage(t, a, me); page["enabled"] != false || len(page["plans"].([]any)) != 0 {
		t.Fatal(page)
	}
	if code, body := startPlan(a, me, full); errorCode(t, body) != "SUBSCRIPTIONS_OFF" {
		t.Fatal(code, body)
	}
	if w := apiRequest(a, "GET", "/api/account/subscription", "", nil, nil); w.Code != 401 {
		t.Fatal(w.Code)
	}
	if countRows(t, s, "SELECT count(*) FROM plan_members") != 0 || f.writes != writes {
		t.Fatal("something was given")
	}
}

func TestPersonRetriesTheirOwnAccessOnceAMinute(t *testing.T) {
	a, s, owner, user, _, f := planMemberSetup(t)
	plan := memberPlan(t, a, s, owner, nil, map[string]any{"name": "Free"})
	me := ownSession(t, s, user)
	retry := func() (int, string) {
		w := apiRequest(a, "POST", "/api/account/subscription/access", me, nil, nil)
		return w.Code, w.Body.String()
	}
	if code, body := retry(); code != 404 {
		t.Fatal(code, body)
	}
	url := f.server.URL
	activityExec(t, s, "UPDATE media_servers SET url='http://127.0.0.1:1'")
	if code, body := startPlan(a, me, plan); code != 201 {
		t.Fatal(code, body)
	}
	if got := memberServer(waitMember(t, a, owner, user)); got["state"] != "attention" {
		t.Fatal(got)
	}
	activityExec(t, s, "UPDATE media_servers SET url=?", url)
	if code, body := retry(); errorCode(t, body) != "MEMBER_BUSY" {
		t.Fatal(code, body)
	}
	activityExec(t, s, "UPDATE plan_members SET updated_at='2026-01-01T00:00:00Z'")
	if code, body := retry(); code != 202 {
		t.Fatal(code, body)
	}
	if got := memberServer(waitMember(t, a, owner, user)); got["state"] != "given" {
		t.Fatal(got)
	}
}

func TestAdministratorAddsSomeoneWithAFreeTrial(t *testing.T) {
	a, s, owner, user, _, _ := planMemberSetup(t)
	free := memberPlan(t, a, s, owner, nil, map[string]any{"name": "Free"})
	plan := memberPlan(t, a, s, owner, nil, trialPlan)
	add := func(plan map[string]any, life bool) string {
		return apiRequest(a, "POST", "/api/plan-members", owner, map[string]any{"user_uuid": user, "plan_id": plan["id"], "plan_revision": plan["revision"], "for_life": life, "trial": true}, nil).Body.String()
	}
	if body := add(free, false); errorCode(t, body) != "NO_TRIAL" {
		t.Fatal(body)
	}
	if body := add(plan, true); errorCode(t, body) != "INVALID_PLAN_MEMBER" {
		t.Fatal(body)
	}
	if m := joinPlan(t, a, owner, user, plan, map[string]any{"trial": true}); m["status"] != "trial" {
		t.Fatal(m)
	}
}

// invitedPlanSetup is a plan on one server where nobody has an account yet,
// and an invitation to it.
func invitedPlanSetup(t *testing.T, extra map[string]any) (*App, *Store, string, map[string]any, string, *provisioningFixture) {
	t.Helper()
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	f := newProvisioningFixture(t, "")
	_, _, servers := prepareInvitation(t, a, owner, f)
	activityExec(t, s, "UPDATE subscription_settings SET enabled=1")
	body := planBody(servers[0], map[string]any{"servers": []map[string]any{{"server_id": servers[0], "all_libraries": false, "library_ids": []string{"movies"}, "allow_downloads": false, "allow_4k_transcode": true, "allow_live_tv": false}}})
	maps.Copy(body, extra)
	plan := createPlan(t, a, owner, body)
	w := apiRequest(a, "POST", "/api/invitations", owner, map[string]any{"plan_ids": []any{plan["id"]}, "grants": []any{}}, nil)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	data := responseData(t, w)
	if data["plan_ids"].([]any)[0] != plan["id"] || data["show_subscriptions"] != true || len(data["grants"].([]any)) != 1 {
		t.Fatal(data)
	}
	return a, s, owner, plan, "/api/public/invitations/" + data["token"].(string), f
}

func TestInvitationPutsSomeoneOnItsPlan(t *testing.T) {
	a, s, owner, plan, path, _ := invitedPlanSetup(t, map[string]any{"max_members": 1})
	public := responseData(t, apiRequest(a, "GET", path, "", nil, nil))
	if public["plan_id"] != plan["id"] || public["plans"].([]any)[0].(map[string]any)["name"] != "VIP" || public["plans"].([]any)[0].(map[string]any)["trial_days"] != float64(7) {
		t.Fatal(public)
	}
	w := apiRequest(a, "POST", path+"/redeem", "", redeemBody("Newcomer", newUUID()), nil)
	if w.Code != 201 || responseData(t, w)["status"] != "completed" {
		t.Fatal(w.Code, w.Body.String())
	}
	list := responseData(t, apiRequest(a, "GET", "/api/plan-members", owner, nil, nil))["members"].([]any)
	if len(list) != 1 {
		t.Fatal(list)
	}
	m := list[0].(map[string]any)
	if got := memberServer(m); m["plan_id"] != plan["id"] || m["status"] != "trial" || m["ends_all_access"] != true || got["state"] != "given" || !slices.Equal(strings1(got["given"].(map[string]any)["library_ids"]), []string{"movies"}) {
		t.Fatal(m)
	}
	if held, _ := hasPermission(t.Context(), s.reader, m["user_uuid"].(string), "request_movies"); !held {
		t.Fatal("the plan's permissions are missing")
	}
	// The only place is taken now.
	w = apiRequest(a, "GET", path, "", nil, nil)
	if w.Code != 409 || errorCode(t, w.Body.String()) != "PLAN_FULL" {
		t.Fatal(w.Code, w.Body.String())
	}
	if w = apiRequest(a, "POST", path+"/redeem", "", redeemBody("Late", newUUID()), nil); errorCode(t, w.Body.String()) != "PLAN_FULL" {
		t.Fatal(w.Body.String())
	}
}

func TestInvitationToAPaidPlanGivesTheFirstMonth(t *testing.T) {
	a, _, owner, _, path, _ := invitedPlanSetup(t, map[string]any{"trial_days": nil})
	if w := apiRequest(a, "POST", path+"/redeem", "", redeemBody("Newcomer", newUUID()), nil); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	m := responseData(t, apiRequest(a, "GET", "/api/plan-members", owner, nil, nil))["members"].([]any)[0].(map[string]any)
	if m["status"] != "active" || m["ends_at"] == nil {
		t.Fatal(m)
	}
}

func TestInvitationFollowsItsPlan(t *testing.T) {
	a, s, owner, plan, path, f := invitedPlanSetup(t, nil)
	server := int64(plan["servers"].([]any)[0].(map[string]any)["server_id"].(float64))
	saved := planBody(server, map[string]any{"revision": plan["revision"], "servers": []map[string]any{{"server_id": server, "all_libraries": true, "library_ids": []string{}, "allow_downloads": true, "allow_4k_transcode": true, "allow_live_tv": false}}})
	w := apiRequest(a, "PUT", planPath(plan, ""), owner, saved, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM invitation_grants g JOIN invites i ON i.id=g.invite_id WHERE EXISTS(SELECT 1 FROM invitation_plans ip WHERE ip.invite_id=i.id) AND g.all_libraries=1 AND g.allow_downloads=1 AND i.revision=2") != 1 {
		t.Fatal("the invitation still gives what the plan had")
	}
	if countRows(t, s, "SELECT count(*) FROM invitation_grants g JOIN invites i ON i.id=g.invite_id WHERE NOT EXISTS(SELECT 1 FROM invitation_plans ip WHERE ip.invite_id=i.id) AND g.all_libraries=0") != 1 {
		t.Fatal("another invitation changed")
	}
	for _, off := range []string{"UPDATE subscription_settings SET enabled=0", "UPDATE plans SET archived_at='2026-01-01T00:00:00Z'"} {
		activityExec(t, s, off)
		if w := apiRequest(a, "GET", path, "", nil, nil); w.Code != 410 {
			t.Fatal(w.Code, w.Body.String())
		}
		if w := apiRequest(a, "POST", path+"/redeem", "", redeemBody("Newcomer", newUUID()), nil); w.Code != 410 {
			t.Fatal(w.Code, w.Body.String())
		}
		activityExec(t, s, "UPDATE subscription_settings SET enabled=1")
	}
	if f.creates.Load() != 0 {
		t.Fatal("an account was made")
	}
	if w := apiRequest(a, "POST", "/api/invitations", owner, map[string]any{"plan_ids": []any{plan["id"]}, "grants": []any{}}, nil); errorCode(t, w.Body.String()) != "PLAN_ARCHIVED" {
		t.Fatal(w.Body.String())
	}
}

func TestInvitationGivesAPlanOrServersNotBoth(t *testing.T) {
	a, s, owner, plan, _, _ := invitedPlanSetup(t, nil)
	server := plan["servers"].([]any)[0].(map[string]any)["server_id"]
	grants := []map[string]any{{"server_id": server, "all_libraries": true, "library_ids": []string{}}}
	for _, body := range []map[string]any{{"plan_ids": []any{plan["id"]}, "grants": grants}, {"plan_ids": []any{plan["id"]}, "membership_duration_days": 30}, {"plan_ids": []any{0}}, {"plan_ids": []any{plan["id"], plan["id"]}}, {"grants": []any{}}} {
		if w := apiRequest(a, "POST", "/api/invitations", owner, body, nil); w.Code != 400 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	// Saving an invitation can move it from its plan to servers and back.
	id := countRows(t, s, "SELECT invite_id FROM invitation_plans")
	save := func(revision int, more map[string]any) {
		body := map[string]any{"revision": revision, "is_active": true, "grants": []any{}}
		maps.Copy(body, more)
		if w := apiRequest(a, "PATCH", fmt.Sprintf("/api/invitations/%d", id), owner, body, nil); w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	save(1, map[string]any{"grants": grants})
	if countRows(t, s, "SELECT count(*) FROM invitation_plans") != 0 {
		t.Fatal("still carries the plan")
	}
	save(2, map[string]any{"plan_ids": []any{plan["id"]}})
	w := apiRequest(a, "GET", "/api/invitations", owner, nil, nil)
	if !strings.Contains(w.Body.String(), `"name":"VIP"}]`) {
		t.Fatal(w.Body.String())
	}
}
