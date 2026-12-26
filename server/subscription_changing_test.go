package main

import (
	"maps"
	"net/url"
	"slices"
	"testing"
	"time"
)

// Two plans with a price and a free one. Basic gives the shows, VIP gives the
// shows with downloads and Live TV, and Free gives Live TV only.
func changingSetup(t *testing.T) (a *App, s *Store, owner, user, me string, f *jellyfinAccessFixture, stripe *stripeFixture, plans map[string]map[string]any) {
	t.Helper()
	a, s, owner, user, me, f, stripe, vip := stripeSetup(t)
	less := map[string]any{"allow_downloads": false, "allow_live_tv": false}
	basic := memberPlan(t, a, s, owner, less, map[string]any{"name": "Basic", "price": map[string]any{"amount": 200, "currency": "USD", "every": "month"}})
	free := memberPlan(t, a, s, owner, map[string]any{"library_ids": []string{"movies"}, "allow_downloads": false}, map[string]any{"name": "Free"})
	return a, s, owner, user, me, f, stripe, map[string]map[string]any{"VIP": vip, "Basic": basic, "Free": free}
}

func openPayPageEvery(a *App, session string, plan map[string]any, every string) (int, string) {
	w := apiRequest(a, "POST", "/api/account/subscription/checkout", session, map[string]any{"plan_id": plan["id"], "plan_revision": plan["revision"], "every": every}, nil)
	return w.Code, w.Body.String()
}

func lastForm(stripe *stripeFixture) url.Values {
	stripe.mu.Lock()
	defer stripe.mu.Unlock()
	return stripe.forms[len(stripe.forms)-1]
}

func hasAccess(t *testing.T, f *jellyfinAccessFixture, folders []string, downloads, live bool) {
	t.Helper()
	got := slices.Sorted(slices.Values(strings1(f.read("EnabledFolders"))))
	if !slices.Equal(got, folders) || f.read("EnableContentDownloading") != downloads || f.read("EnableLiveTvAccess") != live || f.read("IsDisabled") != false {
		t.Fatal(got, f.read("EnableContentDownloading"), f.read("EnableLiveTvAccess"), f.read("IsDisabled"))
	}
}

func TestChangingToAnotherPaidPlanReplacesTheSubscription(t *testing.T) {
	a, s, owner, user, me, f, stripe, plans := changingSetup(t)
	_, first := payForPlan(t, a, s, stripe, owner, user, me, plans["VIP"])
	hasAccess(t, f, []string{"movies", "shows"}, true, true)
	if card := offered(t, ownPage(t, a, me), "Basic"); card["start"] != "pay" || card["starts_at"] != nil {
		t.Fatal(card)
	}
	mustOpenPayPage(t, a, me, plans["Basic"])
	if form := lastForm(stripe); form.Get("customer") != "cus_1" || form.Get("line_items[0][price_data][unit_amount]") != "200" || form.Get("subscription_data[trial_end]") != "" {
		t.Fatal(form)
	}
	// Until the new plan is paid nothing changes.
	followPayments(t, a, s)
	if m := waitMember(t, a, owner, user); m["plan_name"] != "VIP" || len(stripe.cancelled) != 0 {
		t.Fatal(m, stripe.cancelled)
	}
	second := stripe.pay("active", time.Now().AddDate(0, 1, 0))
	for range 3 {
		followPayments(t, a, s)
	}
	m := waitMember(t, a, owner, user)
	if m["plan_name"] != "Basic" || m["status"] != "active" || m["by_stripe"] != true || m["price"].(map[string]any)["amount"] != float64(200) || memberServer(m)["state"] != "given" {
		t.Fatal(m)
	}
	if !slices.Equal(stripe.cancelled, []string{first}) || !slices.Equal(stripe.credited, []string{first}) || countRows(t, s, "SELECT count(*) FROM stripe_subscriptions WHERE closed_at IS NULL AND id=?", second) != 1 {
		t.Fatal(stripe.cancelled, stripe.credited)
	}
	// The shows are part of both plans; the downloads and Live TV aren't.
	hasAccess(t, f, []string{"movies", "shows"}, false, false)
	if countRows(t, s, "SELECT count(*) FROM plan_members WHERE changed=1") != 0 || countRows(t, s, "SELECT count(*) FROM plan_members WHERE ended_at IS NULL") != 1 {
		t.Fatal("the change isn't finished")
	}
	stripe.change(second, "canceled", time.Now().Add(-time.Hour))
	runOut(t, a, s)
	followPayments(t, a, s)
	checkEndings(t, a)
	waitMember(t, a, owner, user)
	hasAccess(t, f, []string{"movies"}, false, false)
}

func TestTheOldSubscriptionIsCancelledEvenWhenStripeIsAwayFirst(t *testing.T) {
	a, s, owner, user, me, _, stripe, plans := changingSetup(t)
	_, first := payForPlan(t, a, s, stripe, owner, user, me, plans["VIP"])
	mustOpenPayPage(t, a, me, plans["Basic"])
	stripe.pay("active", time.Now().AddDate(0, 1, 0))
	activityExec(t, s, "UPDATE stripe_subscriptions SET try_at='2100-01-01T00:00:00Z'")
	if err := a.checkStripe(t.Context()); err != nil {
		t.Fatal(err)
	}
	stripe.set(func() { stripe.down = true })
	followPayments(t, a, s)
	if m := waitMember(t, a, owner, user); m["plan_name"] != "Basic" {
		t.Fatal(m)
	}
	stripe.set(func() { stripe.down = false })
	followPayments(t, a, s)
	followPayments(t, a, s)
	if !slices.Equal(stripe.cancelled, []string{first}) || !slices.Equal(stripe.credited, []string{first}) {
		t.Fatal(stripe.cancelled, stripe.credited)
	}
}

func TestPayingYearlyInsteadOfMonthly(t *testing.T) {
	a, s, owner, user, me, f, stripe, plans := changingSetup(t)
	body := maps.Clone(paidPlan)
	body["name"], body["year_amount"] = "Both", 5000
	both := memberPlan(t, a, s, owner, nil, body)
	if code, text := openPayPageEvery(a, me, plans["VIP"], "year"); errorCode(t, text) != "PRICE_UNAVAILABLE" {
		t.Fatal(code, text)
	}
	if card := offered(t, ownPage(t, a, me), "Both"); card["year_amount"] != float64(5000) {
		t.Fatal(card)
	}
	_, first := payForPlan(t, a, s, stripe, owner, user, me, both)
	own := ownPage(t, a, me)["member"].(map[string]any)
	if !slices.Equal(strings1(own["pay_every"]), []string{"year"}) || own["price"].(map[string]any)["every"] != "month" {
		t.Fatal(own)
	}
	writes := f.writes
	if code, text := openPayPageEvery(a, me, both, "year"); code != 200 {
		t.Fatal(code, text)
	}
	if form := lastForm(stripe); form.Get("line_items[0][price_data][recurring][interval]") != "year" || form.Get("line_items[0][price_data][unit_amount]") != "5000" || form.Get("customer") != "cus_1" {
		t.Fatal(form)
	}
	until := time.Now().AddDate(1, 0, 0).Truncate(time.Second)
	stripe.pay("active", until)
	followPayments(t, a, s)
	followPayments(t, a, s)
	m := waitMember(t, a, owner, user)
	if price := m["price"].(map[string]any); price["every"] != "year" || price["amount"] != float64(5000) || m["ends_at"] != utcTimestamp(until) || f.writes != writes {
		t.Fatal(m, f.writes-writes)
	}
	if !slices.Equal(stripe.credited, []string{first}) || countRows(t, s, "SELECT count(*) FROM plan_members") != 1 {
		t.Fatal(stripe.credited)
	}
}

func TestMovingToAFreePlanKeepsThePaidTime(t *testing.T) {
	a, s, owner, user, me, f, stripe, plans := changingSetup(t)
	m, id := payForPlan(t, a, s, stripe, owner, user, me, plans["VIP"])
	card := offered(t, ownPage(t, a, me), "Free")
	if card["start"] != "free" || card["starts_at"] != m["ends_at"] {
		t.Fatal(card)
	}
	if code, body := startPlan(a, me, plans["Free"]); code != 200 {
		t.Fatal(code, body)
	}
	page := ownPage(t, a, me)
	own := page["member"].(map[string]any)
	if own["plan"].(map[string]any)["name"] != "VIP" || own["next_plan_name"] != "Free" || own["cancels_at"] == nil || offered(t, page, "Free")["blocked"] != planStartNext || len(stripe.cancelled) != 0 {
		t.Fatal(page)
	}
	hasAccess(t, f, []string{"movies", "shows"}, true, true)
	stripe.change(id, "canceled", time.Now().Add(-time.Minute))
	followPayments(t, a, s)
	activityExec(t, s, "UPDATE plan_members SET grace_ends_at='2026-01-01T00:00:00Z'")
	runOut(t, a, s)
	m = waitMember(t, a, owner, user)
	if m["plan_name"] != "Free" || m["status"] != "lifetime" || m["price"] != nil {
		t.Fatal(m)
	}
	// Live TV is part of the free plan too, and the movies were theirs before.
	hasAccess(t, f, []string{"movies"}, false, true)
	if countNotices(t, s, noticeSubscriptionDue, "recipient") != 0 || countNotices(t, s, noticeSubscriptionEnded, "recipient") != 1 {
		t.Fatal("the wrong notices")
	}
}

func TestPayingAgainKeepsThePaidPlan(t *testing.T) {
	a, s, owner, user, me, _, stripe, plans := changingSetup(t)
	_, id := payForPlan(t, a, s, stripe, owner, user, me, plans["VIP"])
	if code, body := startPlan(a, me, plans["Free"]); code != 200 {
		t.Fatal(code, body)
	}
	// They took the cancelling back on Stripe's own page.
	stripe.set(func() { delete(stripe.subscriptions[id], "cancel_at") })
	followPayments(t, a, s)
	if own := ownPage(t, a, me)["member"].(map[string]any); own["cancels_at"] != nil || countRows(t, s, "SELECT count(*) FROM plan_members WHERE moves_at_end=1") != 0 {
		t.Fatal(own)
	}
	if card := offered(t, ownPage(t, a, me), "Free"); card["start"] != "free" {
		t.Fatal(card)
	}
	if m := waitMember(t, a, owner, user); m["status"] != "active" {
		t.Fatal(m)
	}
}

func TestMissedPaymentMovesToAFreePlanRightAway(t *testing.T) {
	a, s, owner, user, me, f, stripe, plans := changingSetup(t)
	_, id := payForPlan(t, a, s, stripe, owner, user, me, plans["VIP"])
	stripe.change(id, "past_due", time.Now().AddDate(0, 1, 0))
	followPayments(t, a, s)
	stripe.set(func() { stripe.down = true })
	if code, body := startPlan(a, me, plans["Free"]); errorCode(t, body) != "STRIPE_UNAVAILABLE" {
		t.Fatal(code, body)
	}
	if m := waitMember(t, a, owner, user); m["plan_name"] != "VIP" {
		t.Fatal("moved while the payments go on", m)
	}
	stripe.set(func() { stripe.down = false })
	if code, body := startPlan(a, me, plans["Free"]); code != 201 {
		t.Fatal(code, body)
	}
	m := waitMember(t, a, owner, user)
	if m["plan_name"] != "Free" || m["status"] != "lifetime" || !slices.Equal(stripe.cancelled, []string{id}) || len(stripe.credited) != 0 {
		t.Fatal(m, stripe.cancelled)
	}
	hasAccess(t, f, []string{"movies"}, false, true)
}

func TestTrialGoesBackToTheFreePlan(t *testing.T) {
	a, s, owner, user, me, f, _, plans := changingSetup(t)
	try := memberPlan(t, a, s, owner, nil, map[string]any{"name": "Try", "price": monthly["price"], "trial_days": 7})
	if code, body := startPlan(a, me, plans["Free"]); code != 201 {
		t.Fatal(code, body)
	}
	waitMember(t, a, owner, user)
	hasAccess(t, f, []string{"movies"}, false, true)
	if code, body := startPlan(a, me, try); code != 201 {
		t.Fatal(code, body)
	}
	if m := waitMember(t, a, owner, user); m["status"] != "trial" || m["next_plan_name"] != "Free" {
		t.Fatal(m)
	}
	hasAccess(t, f, []string{"movies", "shows"}, true, true)
	runOut(t, a, s)
	if m := waitMember(t, a, owner, user); m["plan_name"] != "Free" || m["status"] != "lifetime" {
		t.Fatal(m)
	}
	hasAccess(t, f, []string{"movies"}, false, true)
	checkEndings(t, a)
	if m := waitMember(t, a, owner, user); m["plan_name"] != "Free" {
		t.Fatal(m)
	}
}

func TestEndNowDoesNotGoBackToTheFreePlan(t *testing.T) {
	a, s, owner, user, me, f, _, plans := changingSetup(t)
	joinPlan(t, a, owner, user, plans["Free"], nil)
	if code, body := startPlan(a, me, memberPlan(t, a, s, owner, nil, map[string]any{"name": "Try", "price": monthly["price"], "trial_days": 7})); code != 201 {
		t.Fatal(code, body)
	}
	m := changeMember(t, a, owner, waitMember(t, a, owner, user), "/end", nil)
	if m["status"] != "ended" || m["next_plan_name"] != nil {
		t.Fatal(m)
	}
	checkEndings(t, a)
	hasAccess(t, f, []string{"movies"}, false, false)
}

func TestChangesSomeoneCantMakeThemselves(t *testing.T) {
	a, s, owner, user, me, _, stripe, plans := changingSetup(t)
	euro := memberPlan(t, a, s, owner, nil, map[string]any{"name": "Euro", "price": map[string]any{"amount": 500, "currency": "EUR", "every": "month"}})
	m := joinPlan(t, a, owner, user, plans["Basic"], nil)
	if card := offered(t, ownPage(t, a, me), "VIP"); card["blocked"] != planStartAhead {
		t.Fatal(card)
	}
	if code, body := openPayPage(t, a, me, plans["VIP"]); errorCode(t, body) != "PAID_AHEAD" {
		t.Fatal(code, body)
	}
	m = changeMember(t, a, owner, m, "/renew", map[string]any{"for_life": true})
	if card := offered(t, ownPage(t, a, me), "Free"); card["blocked"] != planStartForLife {
		t.Fatal(card)
	}
	if code, body := startPlan(a, me, plans["Free"]); errorCode(t, body) != "ALREADY_FOR_LIFE" {
		t.Fatal(code, body)
	}
	w := apiRequest(a, "POST", memberPath(m, "/remove"), owner, map[string]any{"revision": m["revision"]}, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	payForPlan(t, a, s, stripe, owner, user, me, plans["VIP"])
	if card := offered(t, ownPage(t, a, me), "Euro"); card["blocked"] != planStartPaid {
		t.Fatal(card)
	}
	if code, body := openPayPage(t, a, me, euro); errorCode(t, body) != "OTHER_CURRENCY" {
		t.Fatal(code, body)
	}
}

func TestAdministratorChangesThePlan(t *testing.T) {
	a, s, owner, user, me, f, stripe, plans := changingSetup(t)
	m, id := payForPlan(t, a, s, stripe, owner, user, me, plans["VIP"])
	change := func(m, plan, extra map[string]any) (int, string) {
		body := map[string]any{"revision": m["revision"], "plan_id": plan["id"], "plan_revision": plan["revision"]}
		maps.Copy(body, extra)
		w := apiRequest(a, "POST", memberPath(m, "/change"), owner, body, nil)
		return w.Code, w.Body.String()
	}
	for _, c := range []struct {
		plan  string
		extra map[string]any
		code  string
	}{{"VIP", nil, "SAME_PLAN"}, {"Basic", map[string]any{"every": "year"}, "PRICE_UNAVAILABLE"}, {"Basic", map[string]any{"every": "week"}, "INVALID_PLAN_MEMBER"}, {"Basic", map[string]any{"trial": true}, "NO_TRIAL"}, {"Basic", map[string]any{"plan_revision": 99}, "PLAN_CHANGED"}, {"Basic", map[string]any{"revision": 99}, "MEMBER_CHANGED"}} {
		if code, body := change(m, plans[c.plan], c.extra); errorCode(t, body) != c.code {
			t.Fatal(c.code, code, body)
		}
	}
	stripe.set(func() { stripe.down = true })
	if code, body := change(m, plans["Basic"], nil); errorCode(t, body) != "STRIPE_UNAVAILABLE" {
		t.Fatal(code, body)
	}
	stripe.set(func() { stripe.down = false })
	if m = waitMember(t, a, owner, user); m["plan_name"] != "VIP" || len(stripe.cancelled) != 0 {
		t.Fatal("a refused change did something", m, stripe.cancelled)
	}
	if w := apiRequest(a, "POST", memberPath(m, "/change"), me, map[string]any{"revision": m["revision"], "plan_id": 1, "plan_revision": 1}, nil); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if code, body := change(m, plans["Basic"], nil); code != 202 {
		t.Fatal(code, body)
	}
	m = waitMember(t, a, owner, user)
	if m["plan_name"] != "Basic" || m["status"] != "active" || m["by_stripe"] != false || !slices.Equal(stripe.cancelled, []string{id}) {
		t.Fatal(m, stripe.cancelled)
	}
	hasAccess(t, f, []string{"movies", "shows"}, false, false)
	if code, body := change(m, plans["Free"], nil); code != 202 {
		t.Fatal(code, body)
	}
	if m = waitMember(t, a, owner, user); m["status"] != "lifetime" {
		t.Fatal(m)
	}
	hasAccess(t, f, []string{"movies"}, false, true)
}

func TestChangeWaitsForAServerThatCannotBeReached(t *testing.T) {
	a, s, owner, user, _, f, _, plans := changingSetup(t)
	m := joinPlan(t, a, owner, user, plans["VIP"], nil)
	f.mu.Lock()
	f.failRead = true
	f.mu.Unlock()
	m = changeMember(t, a, owner, m, "/change", map[string]any{"plan_id": plans["Free"]["id"], "plan_revision": plans["Free"]["revision"]})
	if m["plan_name"] != "Free" || memberServer(m)["state"] != "attention" || countRows(t, s, "SELECT count(*) FROM plan_members WHERE changed=1") != 1 {
		t.Fatal(m)
	}
	f.mu.Lock()
	f.failRead = false
	f.mu.Unlock()
	hasAccess(t, f, []string{"movies", "shows"}, true, true)
	activityExec(t, s, "UPDATE plan_members SET try_end_at='2026-01-01T00:00:00Z' WHERE changed=1")
	checkEndings(t, a)
	if m = waitMember(t, a, owner, user); memberServer(m)["state"] != "given" || countRows(t, s, "SELECT count(*) FROM plan_members WHERE changed=1") != 0 {
		t.Fatal(m)
	}
	hasAccess(t, f, []string{"movies"}, false, true)
}

func TestLostAnswerWhileTakingBackIsLookedUp(t *testing.T) {
	a, s, owner, user, _, f, _, plans := changingSetup(t)
	m := joinPlan(t, a, owner, user, plans["VIP"], nil)
	f.mu.Lock()
	f.dropNext = true
	f.mu.Unlock()
	m = changeMember(t, a, owner, m, "/change", map[string]any{"plan_id": plans["Basic"]["id"], "plan_revision": plans["Basic"]["revision"]})
	f.mu.Lock()
	f.failRead = false
	f.mu.Unlock()
	for range 3 {
		activityExec(t, s, "UPDATE plan_members SET try_end_at='2026-01-01T00:00:00Z' WHERE changed=1")
		checkEndings(t, a)
		m = waitMember(t, a, owner, user)
	}
	if memberServer(m)["state"] != "given" || countRows(t, s, "SELECT count(*) FROM plan_members WHERE changed=1") != 0 {
		t.Fatal(m)
	}
	hasAccess(t, f, []string{"movies", "shows"}, false, false)
}

func TestChangeTakesBackAServerTheNewPlanLeavesOut(t *testing.T) {
	a, s, owner, user, _, f, _, plans := changingSetup(t)
	other := addPlanServer(t, s, "Other", "emby")
	elsewhere := memberPlan(t, a, s, owner, map[string]any{"server_id": other}, map[string]any{"name": "Elsewhere"})
	m := joinPlan(t, a, owner, user, plans["VIP"], nil)
	m = changeMember(t, a, owner, m, "/change", map[string]any{"plan_id": elsewhere["id"], "plan_revision": elsewhere["revision"]})
	hasAccess(t, f, []string{"movies"}, false, false)
	if servers := m["servers"].([]any); len(servers) != 1 || memberServer(m)["server_id"] != float64(other) {
		t.Fatal(m)
	}
}

func TestChangeFromEveryLibraryToSome(t *testing.T) {
	a, s, owner, user, _, f, _, plans := changingSetup(t)
	all := memberPlan(t, a, s, owner, map[string]any{"all_libraries": true, "library_ids": []string{}}, map[string]any{"name": "All"})
	m := joinPlan(t, a, owner, user, all, nil)
	if f.read("EnableAllFolders") != true {
		t.Fatal(f.policy)
	}
	m = changeMember(t, a, owner, m, "/change", map[string]any{"plan_id": plans["Basic"]["id"], "plan_revision": plans["Basic"]["revision"]})
	if f.read("EnableAllFolders") != false {
		t.Fatal(f.policy)
	}
	hasAccess(t, f, []string{"movies", "shows"}, false, false)
	changeMember(t, a, owner, m, "/end", nil)
	hasAccess(t, f, []string{"movies"}, false, false)
}

func TestYearlyPriceIsChecked(t *testing.T) {
	a, s, owner, user, _, _, _, _ := changingSetup(t)
	server := int64(countRows(t, s, "SELECT server_id FROM service_accounts WHERE external_username='Reader'"))
	for name, body := range map[string]map[string]any{
		"free":        {"name": "A", "price": nil, "trial_days": nil, "year_amount": 500},
		"yearly":      {"name": "A", "price": map[string]any{"amount": 500, "currency": "USD", "every": "year"}, "year_amount": 500},
		"nothing":     {"name": "A", "year_amount": 0},
		"beyond":      {"name": "A", "year_amount": 100000000},
		"below least": {"name": "A", "year_amount": -5},
	} {
		if w := apiRequest(a, "POST", "/api/plans", owner, planBody(server, body), nil); errorCode(t, w.Body.String()) != "INVALID_PLAN" {
			t.Fatal(name, w.Code, w.Body)
		}
	}
	both := memberPlan(t, a, s, owner, nil, map[string]any{"name": "Both", "price": monthly["price"], "year_amount": 5000})
	if both["year_amount"] != float64(5000) {
		t.Fatal(both)
	}
	m := joinPlan(t, a, owner, user, both, map[string]any{"every": "year"})
	ends, _ := time.Parse(time.RFC3339, m["ends_at"].(string))
	if m["price"].(map[string]any)["amount"] != float64(5000) || ends.Before(time.Now().AddDate(1, 0, -1)) {
		t.Fatal(m)
	}
	m = changeMember(t, a, owner, m, "/renew", map[string]any{"every": "month"})
	if again, _ := time.Parse(time.RFC3339, m["ends_at"].(string)); m["price"].(map[string]any)["amount"] != float64(500) || !again.Equal(ends.AddDate(0, 1, 0)) {
		t.Fatal(m)
	}
}
