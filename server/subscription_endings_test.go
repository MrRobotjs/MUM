package main

import (
	"maps"
	"slices"
	"testing"
	"time"
)

var monthly = map[string]any{"price": map[string]any{"amount": 500, "currency": "USD", "every": "month"}}

// joinPlan puts the reader on a plan, with more fields in the request.
func joinPlan(t *testing.T, a *App, owner, user string, plan, extra map[string]any) map[string]any {
	t.Helper()
	body := map[string]any{"user_uuid": user, "plan_id": plan["id"], "plan_revision": plan["revision"], "for_life": false}
	maps.Copy(body, extra)
	if w := apiRequest(a, "POST", "/api/plan-members", owner, body, nil); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	return waitMember(t, a, owner, user)
}

// runOut lets everyone's time run out and checks for endings once.
func runOut(t *testing.T, a *App, s *Store) {
	t.Helper()
	activityExec(t, s, "UPDATE plan_members SET ends_at='2026-01-01T00:00:00Z'")
	checkEndings(t, a)
}

func checkEndings(t *testing.T, a *App) {
	t.Helper()
	if err := a.checkPlanEndings(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func changeMember(t *testing.T, a *App, owner string, m map[string]any, action string, extra map[string]any) map[string]any {
	t.Helper()
	body := map[string]any{"revision": m["revision"]}
	maps.Copy(body, extra)
	w := apiRequest(a, "POST", memberPath(m, action), owner, body, nil)
	if w.Code/100 != 2 {
		t.Fatal(action, w.Code, w.Body.String())
	}
	return waitMember(t, a, owner, m["user_uuid"].(string))
}

func countNotices(t *testing.T, s *Store, kind, audience string) int {
	t.Helper()
	return int(countRows(t, s, "SELECT count(*) FROM admin_notifications WHERE notification_type=? AND audience=?", kind, audience))
}

func TestEndingTakesBackExactlyWhatThePlanGave(t *testing.T) {
	a, s, owner, user, service, f := planMemberSetup(t)
	addMember(t, a, owner, user, memberPlan(t, a, s, owner, nil, map[string]any{"length_days": 30}))
	runOut(t, a, s)
	m := waitMember(t, a, owner, user)
	got := memberServer(m)
	if m["status"] != "ended" || got["state"] != "ended" || got["code"] != nil || got["turned_off"] != false || len(got["given"].(map[string]any)["library_ids"].([]any)) != 0 {
		t.Fatal(m)
	}
	if !slices.Equal(strings1(f.read("EnabledFolders")), []string{"movies"}) || f.read("EnableLiveTvAccess") != false || f.read("EnableContentDownloading") != false {
		t.Fatal("on the server", f.policy)
	}
	if countRows(t, s, "SELECT allow_4k_transcode FROM service_accounts WHERE uuid=?", service) != 0 || countRows(t, s, "SELECT count(*) FROM service_access_suspensions") != 0 {
		t.Fatal("more or less than the plan gave was taken")
	}
	if countNotices(t, s, "SUBSCRIPTION_ENDED", "recipient") != 1 || countNotices(t, s, "SUBSCRIPTION_ENDED", "administrators") != 1 {
		t.Fatal("nobody was told")
	}
	writes := f.writes
	checkEndings(t, a)
	waitMember(t, a, owner, user)
	if f.writes != writes || countNotices(t, s, "SUBSCRIPTION_ENDED", "recipient") != 1 {
		t.Fatal("ended twice")
	}
}

func TestEndingGivesBackTheLibrariesFromBeforeAllLibraries(t *testing.T) {
	a, s, owner, user, _, f := planMemberSetup(t)
	addMember(t, a, owner, user, memberPlan(t, a, s, owner, map[string]any{"all_libraries": true, "library_ids": []string{}}, map[string]any{"length_days": 30}))
	runOut(t, a, s)
	waitMember(t, a, owner, user)
	if f.read("EnableAllFolders") != false || !slices.Equal(strings1(f.read("EnabledFolders")), []string{"movies"}) {
		t.Fatal(f.policy)
	}
}

func TestEndingTurnsAccessOffWhenNothingElseIsLeft(t *testing.T) {
	a, s, owner, user, service, f := planMemberSetup(t)
	f.policy["EnabledFolders"] = []any{}
	addMember(t, a, owner, user, memberPlan(t, a, s, owner, nil, map[string]any{"length_days": 30}))
	runOut(t, a, s)
	m := waitMember(t, a, owner, user)
	if got := memberServer(m); got["state"] != "ended" || got["turned_off"] != true || len(strings1(f.read("EnabledFolders"))) != 0 {
		t.Fatal(got, f.policy)
	}
	if countRows(t, s, "SELECT count(*) FROM service_access_suspensions WHERE service_uuid=?", service) != 1 {
		t.Fatal("the account isn't turned off")
	}
	m = changeMember(t, a, owner, m, "/renew", nil)
	if got := memberServer(m); m["status"] != "active" || got["state"] != "given" || got["turned_off"] != false || !slices.Equal(strings1(f.read("EnabledFolders")), []string{"shows"}) {
		t.Fatal("not given back", m, f.policy)
	}
	if countRows(t, s, "SELECT count(*) FROM service_access_suspensions") != 0 {
		t.Fatal("still turned off")
	}
	// The next end takes the same again.
	runOut(t, a, s)
	if got := memberServer(waitMember(t, a, owner, user)); got["turned_off"] != true {
		t.Fatal(got)
	}
}

func TestEndingCanTakeEverythingSomeoneHas(t *testing.T) {
	a, s, owner, user, _, f := planMemberSetup(t)
	f.policy["EnabledFolders"] = []any{"movies", "shows"}
	m := joinPlan(t, a, owner, user, memberPlan(t, a, s, owner, nil, map[string]any{"length_days": 30}), map[string]any{"ends_all_access": true})
	if m["ends_all_access"] != true {
		t.Fatal(m)
	}
	runOut(t, a, s)
	m = waitMember(t, a, owner, user)
	if got := memberServer(m); got["turned_off"] != true || len(strings1(f.read("EnabledFolders"))) != 0 {
		t.Fatal(got, f.policy)
	}
	changeMember(t, a, owner, m, "/renew", nil)
	if !slices.Equal(strings1(f.read("EnabledFolders")), []string{"movies", "shows"}) {
		t.Fatal(f.policy)
	}
}

func TestMissedPaymentHasAGracePeriod(t *testing.T) {
	a, s, owner, user, _, f := planMemberSetup(t)
	addMember(t, a, owner, user, memberPlan(t, a, s, owner, nil, map[string]any{"price": monthly["price"], "request_permissions": []string{"request_4k_movies"}}))
	writes := f.writes
	runOut(t, a, s)
	checkEndings(t, a)
	m := waitMember(t, a, owner, user)
	if m["status"] != "payment_due" || f.writes != writes || countNotices(t, s, "SUBSCRIPTION_DUE", "recipient") != 1 || countNotices(t, s, "SUBSCRIPTION_DUE", "administrators") != 1 {
		t.Fatal(m, f.writes)
	}
	ends, err := time.Parse(time.RFC3339, m["access_ends_at"].(string))
	if left := time.Until(ends); err != nil || left < 71*time.Hour || left > 72*time.Hour {
		t.Fatal("not three days from now", left, err)
	}
	if held, _ := hasPermission(t.Context(), s.reader, user, "request_4k_movies"); !held {
		t.Fatal("what they may request ended with the payment")
	}
	activityExec(t, s, "UPDATE plan_members SET grace_ends_at='2026-01-04T00:00:00Z'")
	checkEndings(t, a)
	if m := waitMember(t, a, owner, user); m["status"] != "ended" || !slices.Equal(strings1(f.read("EnabledFolders")), []string{"movies"}) {
		t.Fatal(m, f.policy)
	}
	if held, _ := hasPermission(t.Context(), s.reader, user, "request_4k_movies"); held {
		t.Fatal("still allowed to request")
	}
}

func TestMarkingAsPaidContinuesFromTheOldEnd(t *testing.T) {
	a, s, owner, user, _, f := planMemberSetup(t)
	addMember(t, a, owner, user, memberPlan(t, a, s, owner, nil, monthly))
	due := time.Now().UTC().Add(-26 * time.Hour)
	activityExec(t, s, "UPDATE plan_members SET ends_at=?", utcTimestamp(due))
	checkEndings(t, a)
	writes := f.writes
	m := changeMember(t, a, owner, waitMember(t, a, owner, user), "/renew", nil)
	if ends, err := time.Parse(time.RFC3339, m["ends_at"].(string)); err != nil || !ends.Equal(addMonths(due, 1)) || m["status"] != "active" || m["access_ends_at"] != m["ends_at"] {
		t.Fatal(m, err)
	}
	checkEndings(t, a)
	waitMember(t, a, owner, user)
	if f.writes != writes || countRows(t, s, "SELECT count(*) FROM admin_notifications WHERE notification_type='SUBSCRIPTION_DUE' AND resolved=0") != 0 {
		t.Fatal("the notices are still open, or access changed")
	}
	if m = changeMember(t, a, owner, m, "/renew", map[string]any{"for_life": true}); m["status"] != "lifetime" {
		t.Fatal(m)
	}
	if w := apiRequest(a, "POST", memberPath(m, "/renew"), owner, map[string]any{"revision": m["revision"]}, nil); errorCode(t, w.Body.String()) != "ALREADY_FOR_LIFE" {
		t.Fatal(w.Body.String())
	}
}

func TestPersonIsRemindedOnceTheDayBefore(t *testing.T) {
	a, s, owner, user, _, _ := planMemberSetup(t)
	addMember(t, a, owner, user, memberPlan(t, a, s, owner, nil, monthly))
	checkEndings(t, a)
	if countNotices(t, s, "SUBSCRIPTION_ENDING", "recipient") != 0 {
		t.Fatal("too early")
	}
	activityExec(t, s, "UPDATE plan_members SET started_at='2026-01-01T00:00:00Z',ends_at=?", utcTimestamp(time.Now().Add(23*time.Hour)))
	checkEndings(t, a)
	checkEndings(t, a)
	if countNotices(t, s, "SUBSCRIPTION_ENDING", "recipient") != 1 || countNotices(t, s, "SUBSCRIPTION_ENDING", "administrators") != 0 {
		t.Fatal("reminders")
	}
	session, err := s.issueSession(t.Context(), user, false)
	if err != nil {
		t.Fatal(err)
	}
	w := apiRequest(a, "GET", "/api/notifications", session.Access, nil, nil)
	list := responseData(t, w)["notifications"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["title"] != "Your VIP plan ends soon" {
		t.Fatal(w.Body.String())
	}
}

func TestNothingEndsWhileSubscriptionsIsOff(t *testing.T) {
	a, s, owner, user, _, f := planMemberSetup(t)
	m := addMember(t, a, owner, user, memberPlan(t, a, s, owner, nil, map[string]any{"length_days": 30}))
	writes := f.writes
	activityExec(t, s, "UPDATE subscription_settings SET enabled=0")
	runOut(t, a, s)
	if got := memberServer(waitMember(t, a, owner, user)); got["state"] != "given" || f.writes != writes {
		t.Fatal(got)
	}
	if w := apiRequest(a, "POST", memberPath(m, "/end"), owner, map[string]any{"revision": m["revision"]}, nil); errorCode(t, w.Body.String()) != "SUBSCRIPTIONS_OFF" {
		t.Fatal(w.Body.String())
	}
}

func TestEndNowEndsALifetimeMembership(t *testing.T) {
	a, s, owner, user, _, f := planMemberSetup(t)
	m := addMember(t, a, owner, user, memberPlan(t, a, s, owner, nil, nil))
	m = changeMember(t, a, owner, m, "/end", nil)
	if m["status"] != "ended" || memberServer(m)["state"] != "ended" || !slices.Equal(strings1(f.read("EnabledFolders")), []string{"movies"}) {
		t.Fatal(m, f.policy)
	}
	if countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='plan_member.end'") != 1 {
		t.Fatal("not in the audit log")
	}
	// The place is free, and joining again starts over.
	addMember(t, a, owner, user, memberPlan(t, a, s, owner, nil, map[string]any{"name": "Again"}))
	if !slices.Equal(strings1(f.read("EnabledFolders")), []string{"movies", "shows"}) {
		t.Fatal(f.policy)
	}
}

func TestEndingWaitsForAServerThatCannotBeReached(t *testing.T) {
	a, s, owner, user, _, f := planMemberSetup(t)
	addMember(t, a, owner, user, memberPlan(t, a, s, owner, nil, map[string]any{"length_days": 30}))
	writes := f.writes
	activityExec(t, s, "UPDATE media_servers SET url='http://127.0.0.1:1'")
	runOut(t, a, s)
	m := waitMember(t, a, owner, user)
	if got := memberServer(m); got["code"] != "server_unavailable" || f.writes != writes || countNotices(t, s, "SUBSCRIPTION_ENDED", "recipient") != 0 {
		t.Fatal(got)
	}
	activityExec(t, s, "UPDATE media_servers SET url=?", f.server.URL)
	checkEndings(t, a)
	if got := memberServer(waitMember(t, a, owner, user)); got["code"] != "server_unavailable" {
		t.Fatal("tried again at once", got)
	}
	activityExec(t, s, "UPDATE plan_members SET try_end_at='2026-01-01T00:00:00Z'")
	checkEndings(t, a)
	if got := memberServer(waitMember(t, a, owner, user)); got["state"] != "ended" || !slices.Equal(strings1(f.read("EnabledFolders")), []string{"movies"}) {
		t.Fatal(got, f.policy)
	}
}

func TestLostAnswerWhileEndingIsLookedUp(t *testing.T) {
	a, s, owner, user, _, f := planMemberSetup(t)
	only := map[string]any{"allow_downloads": false, "allow_live_tv": false, "allow_4k_transcode": false}
	addMember(t, a, owner, user, memberPlan(t, a, s, owner, only, map[string]any{"length_days": 30}))
	writes := f.writes
	f.dropNext = true
	runOut(t, a, s)
	if got := memberServer(waitMember(t, a, owner, user)); got["code"] != "uncertain" || f.writes != writes+1 {
		t.Fatal(got, f.writes)
	}
	f.mu.Lock()
	f.failRead = false
	f.mu.Unlock()
	activityExec(t, s, "UPDATE plan_members SET try_end_at=NULL")
	checkEndings(t, a)
	if got := memberServer(waitMember(t, a, owner, user)); got["state"] != "ended" || f.writes != writes+1 {
		t.Fatal(got, f.writes)
	}
}

func TestRestartFinishesAnEnding(t *testing.T) {
	a, s, owner, user, _, f := planMemberSetup(t)
	addMember(t, a, owner, user, memberPlan(t, a, s, owner, nil, map[string]any{"length_days": 30}))
	activityExec(t, s, "UPDATE plan_members SET ends_at='2026-01-01T00:00:00Z',grace_ends_at='2026-01-01T00:00:00Z',ending_at='2026-01-01T00:00:00Z',run_token='stopped',run_key='old'")
	activityExec(t, s, "UPDATE plan_access SET state='working'")
	if err := a.recoverPlanAccess(t.Context()); err != nil {
		t.Fatal(err)
	}
	if countRows(t, s, "SELECT count(*) FROM plan_members WHERE run_token IS NULL AND run_key IS NULL AND access_ended_at IS NULL") != 1 {
		t.Fatal("not freed")
	}
	checkEndings(t, a)
	if got := memberServer(waitMember(t, a, owner, user)); got["state"] != "ended" || !slices.Equal(strings1(f.read("EnabledFolders")), []string{"movies"}) {
		t.Fatal(got)
	}
}

func TestEndingLeavesProtectedPeopleAlone(t *testing.T) {
	for name, protect := range map[string]func(*testing.T, *App, *Store, string, string){
		"an administrator": func(t *testing.T, a *App, s *Store, owner, user string) {
			actor, _ := s.Authenticate(t.Context(), owner)
			w := apiRequest(a, "POST", "/api/admin-roles", owner, roleChangeBody(actor.UUID, roleRevision(t, s), roleChangeValues("Administrators", 40, "admin")), nil)
			if w.Code != 201 {
				t.Fatal(w.Code, w.Body.String())
			}
			if err := s.AssignAdminRole(t.Context(), actor.UUID, user, responseData(t, w)["role_id"].(string)); err != nil {
				t.Fatal(err)
			}
		},
		"someone kept out of purges": func(t *testing.T, _ *App, s *Store, _, _ string) {
			activityExec(t, s, "UPDATE service_accounts SET is_purge_whitelisted=1")
		},
	} {
		t.Run(name, func(t *testing.T) {
			a, s, owner, user, _, f := planMemberSetup(t)
			addMember(t, a, owner, user, memberPlan(t, a, s, owner, nil, map[string]any{"length_days": 30}))
			writes := f.writes
			protect(t, a, s, owner, user)
			runOut(t, a, s)
			if got := memberServer(waitMember(t, a, owner, user)); got["code"] != "protected" || f.writes != writes {
				t.Fatal(got, f.writes)
			}
		})
	}
}

func TestManyEndingsAtOnceWaitForApproval(t *testing.T) {
	a, s, owner, user, _, f := planMemberSetup(t)
	actor, _ := s.Authenticate(t.Context(), owner)
	plan := memberPlan(t, a, s, owner, nil, map[string]any{"length_days": 30})
	addMember(t, a, owner, user, plan)
	for _, name := range []string{"b", "c", "d", "e", "f"} {
		other, err := s.CreateAccount(t.Context(), actor.UUID, "other-"+name, "fixture-hash", false)
		if err != nil {
			t.Fatal(err)
		}
		addMember(t, a, owner, other, plan)
	}
	writes := f.writes
	runOut(t, a, s)
	checkEndings(t, a)
	m := waitMember(t, a, owner, user)
	if m["held"] != true || f.writes != writes || countNotices(t, s, "SUBSCRIPTION_ENDINGS_HELD", "administrators") != 1 || countNotices(t, s, "SUBSCRIPTION_ENDED", "recipient") != 0 {
		t.Fatal(m, f.writes)
	}
	list := responseData(t, apiRequest(a, "GET", "/api/plan-members", owner, nil, nil))["members"].([]any)
	approve := []map[string]any{}
	for _, row := range list {
		approve = append(approve, map[string]any{"id": row.(map[string]any)["id"], "revision": row.(map[string]any)["revision"]})
	}
	if w := apiRequest(a, "POST", "/api/plan-members/end-held", owner, map[string]any{"members": []map[string]any{{"id": 1, "revision": 99}}}, nil); w.Code != 409 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := apiRequest(a, "POST", "/api/plan-members/end-held", owner, map[string]any{"members": approve}, nil); w.Code != 200 || responseData(t, w)["approved"] != 6.0 {
		t.Fatal(w.Code, w.Body.String())
	}
	checkEndings(t, a)
	if m := waitMember(t, a, owner, user); m["held"] != false || memberServer(m)["state"] != "ended" || !slices.Equal(strings1(f.read("EnabledFolders")), []string{"movies"}) {
		t.Fatal(m)
	}
	if countRows(t, s, "SELECT count(*) FROM admin_notifications WHERE notification_type='SUBSCRIPTION_ENDINGS_HELD' AND resolved=0") != 0 {
		t.Fatal("the notice is still open")
	}
}

// The key a run works with is good only for what that run does.
func TestRunKeyWorksOnlyForItsRun(t *testing.T) {
	a, s, owner, user, _, _ := planMemberSetup(t)
	actor, _ := s.Authenticate(t.Context(), owner)
	addMember(t, a, owner, user, memberPlan(t, a, s, owner, nil, map[string]any{"length_days": 30}))
	key := randomToken()
	allowed := func(actor string) bool {
		t.Helper()
		tx, err := s.reader.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		return editAuthorityTx(t.Context(), tx, actor, key, "edit_users") == nil
	}
	activityExec(t, s, "UPDATE plan_members SET run_token='run',run_key=?,ending_at='2026-01-01T00:00:00Z'", tokenHash(key))
	if allowed(actor.UUID) {
		t.Fatal("their time isn't over")
	}
	activityExec(t, s, "UPDATE plan_members SET ending_at=NULL")
	if !allowed(actor.UUID) || allowed(user) {
		t.Fatal("a current member can't be given their access")
	}
	activityExec(t, s, "UPDATE plan_members SET ends_at='2026-01-01T00:00:00Z',grace_ends_at='2026-01-01T00:00:00Z'")
	if allowed(actor.UUID) {
		t.Fatal("gives access to someone whose time is over")
	}
	activityExec(t, s, "UPDATE plan_members SET ending_at='2026-01-01T00:00:00Z'")
	if !allowed(actor.UUID) || allowed(user) {
		t.Fatal("only the owner's authority may be used")
	}
	if w := apiRequest(a, "GET", "/api/plan-members", key, nil, nil); w.Code != 401 {
		t.Fatal("the key signs in", w.Code)
	}
	for _, stop := range []string{"UPDATE subscription_settings SET enabled=0", "UPDATE plan_members SET run_token=NULL"} {
		activityExec(t, s, "UPDATE subscription_settings SET enabled=1")
		activityExec(t, s, "UPDATE plan_members SET run_token='run'")
		activityExec(t, s, stop)
		if allowed(actor.UUID) {
			t.Fatal("still allowed after", stop)
		}
	}
}

// planPlexSetup is the reader as a Plex friend with library 1, on a plan that
// ends all they have.
func planPlexSetup(t *testing.T) (*App, *Store, string, string, string, map[string]any, *plexAccessFixture) {
	t.Helper()
	a, s, owner, service, f := plexAccessSetup(t)
	server := countRows(t, s, "SELECT server_id FROM service_accounts WHERE uuid=?", service)
	activityExec(t, s, "INSERT INTO media_libraries(server_id,external_id,name,library_type) VALUES(?,'1','Movies','movie'),(?,'2','Shows','show')", server, server)
	activityExec(t, s, "UPDATE subscription_settings SET enabled=1")
	actor, _ := s.Authenticate(t.Context(), owner)
	user, err := s.CreateAccount(t.Context(), actor.UUID, "reader", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	activityExec(t, s, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'owner',?)", user, service, utcTimestamp(time.Now()))
	plan := memberPlan(t, a, s, owner, map[string]any{"library_ids": []string{"1"}, "allow_downloads": false, "allow_live_tv": false, "allow_4k_transcode": false}, map[string]any{"length_days": 30})
	return a, s, owner, user, service, joinPlan(t, a, owner, user, plan, map[string]any{"ends_all_access": true}), f
}

func TestEndingRemovesFromPlexAndKeepsTheHistory(t *testing.T) {
	a, s, owner, user, service, _, f := planPlexSetup(t)
	runOut(t, a, s)
	m := waitMember(t, a, owner, user)
	if got := memberServer(m); got["state"] != "ended" || got["turned_off"] != true || got["removed"] != true {
		t.Fatal(got)
	}
	if friend, shared, _ := f.state(); friend || shared || f.friendRemovals != 1 {
		t.Fatal("still a Plex friend", friend, shared, f.friendRemovals)
	}
	if countRows(t, s, "SELECT count(*) FROM service_accounts WHERE uuid=?", service) != 1 || countRows(t, s, "SELECT count(*) FROM service_links WHERE service_uuid=?", service) != 1 ||
		countRows(t, s, "SELECT count(*) FROM service_access_suspensions WHERE service_uuid=?", service) != 1 || countRows(t, s, "SELECT count(*) FROM edit_removed_identities") != 0 {
		t.Fatal("their record wasn't kept")
	}
	m = changeMember(t, a, owner, m, "/renew", nil)
	if got := memberServer(m); got["code"] != "invited" || got["turned_off"] != false || got["removed"] != false {
		t.Fatal("not invited again", got)
	}
	if _, _, invited := f.state(); !invited {
		t.Fatal("no invitation")
	}
	// Once they accept, a sync turns the account on and nothing is left to do.
	activityExec(t, s, "DELETE FROM service_access_suspensions")
	activityExec(t, s, "UPDATE service_accounts SET is_active=1")
	checkEndings(t, a)
	if got := memberServer(waitMember(t, a, owner, user)); got["state"] != "given" {
		t.Fatal(got)
	}
}

func TestEndingCanKeepThePlexFriendship(t *testing.T) {
	a, s, owner, user, _, _, f := planPlexSetup(t)
	activityExec(t, s, "UPDATE subscription_settings SET remove_from_plex=0")
	runOut(t, a, s)
	got := memberServer(waitMember(t, a, owner, user))
	if friend, shared, _ := f.state(); !friend || shared || f.friendRemovals != 0 || got["state"] != "ended" || got["removed"] != false {
		t.Fatal(friend, shared, got)
	}
}

func TestEndingKeepsThePlexFriendshipAnotherServerNeeds(t *testing.T) {
	a, s, owner, user, _, _, f := planPlexSetup(t)
	r, err := s.writer.Exec(`INSERT INTO media_servers(server_nickname,service_type,url,api_key) VALUES('Second','plex','http://fixture.invalid','fixture-secret')`)
	if err != nil {
		t.Fatal(err)
	}
	server, _ := r.LastInsertId()
	other := seedExternalService(t, s, server, "42")
	activityExec(t, s, "UPDATE service_accounts SET external_username='Reader',is_active=1 WHERE uuid=?", other)
	runOut(t, a, s)
	got := memberServer(waitMember(t, a, owner, user))
	if friend, shared, _ := f.state(); !friend || shared || f.friendRemovals != 0 || got["state"] != "ended" || got["removed"] != false {
		t.Fatal(friend, shared, got)
	}
	if countRows(t, s, "SELECT is_active FROM service_accounts WHERE uuid=?", other) != 1 {
		t.Fatal("the other server's account was changed")
	}
}

func TestSubscriptionSettingsKeepTheEndingChoices(t *testing.T) {
	a, _ := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	got := responseData(t, apiRequest(a, "GET", "/api/settings/subscriptions", owner, nil, nil))
	if got["grace_days"] != 3.0 || got["remove_from_plex"] != true {
		t.Fatal(got)
	}
	save := func(days any) int {
		return apiRequest(a, "PUT", "/api/settings/subscriptions", owner, map[string]any{"revision": got["revision"], "enabled": true, "grace_days": days, "remove_from_plex": false}, nil).Code
	}
	if save(31) != 400 || save(-1) != 400 || save(nil) != 400 || save(0) != 200 {
		t.Fatal("saving")
	}
	got = responseData(t, apiRequest(a, "GET", "/api/settings/subscriptions", owner, nil, nil))
	if got["grace_days"] != 0.0 || got["remove_from_plex"] != false {
		t.Fatal(got)
	}
}

func TestPaymentDueNoticeCountsTheDaysLeft(t *testing.T) {
	for left, want := range map[time.Duration]string{
		72*time.Hour - time.Minute: "3 days",
		25 * time.Hour:             "2 days",
		time.Hour:                  "less than a day",
		-time.Hour:                 "less than a day",
	} {
		notice := subscriptionNotice{Kind: noticeSubscriptionDue, Plan: "VIP", AccessEnds: utcTimestamp(time.Now().Add(left))}
		if _, text := notice.text(); text != "Your VIP plan isn't paid. Your access ends in "+want+"." {
			t.Fatal(left, text)
		}
		notice.Who = "Kim"
		if _, text := notice.text(); text != "Kim hasn't paid for VIP. Their access ends in "+want+" unless you mark it as paid." {
			t.Fatal(left, text)
		}
		notice.ByStripe = true
		if _, text := notice.text(); text != "Kim hasn't paid for VIP. Their access ends in "+want+" unless they pay." {
			t.Fatal(left, text)
		}
	}
}
