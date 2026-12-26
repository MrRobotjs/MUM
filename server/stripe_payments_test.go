package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const testStripeKey = "rk_live_0123456789abcdefABCDEF"

// stripeFixture stands in for Stripe.
type stripeFixture struct {
	mu            sync.Mutex
	down          bool
	loseAnswers   bool
	refuseKey     bool
	refusePortal  bool
	pages         map[string]map[string]any // by session ID
	byKey         map[string]string         // idempotency key to session ID
	forms         []url.Values
	subscriptions map[string]map[string]any
	cancelled     []string
	// credited are the cancelled ones whose unused time is credited.
	credited []string
	portals  []url.Values
}

func (f *stripeFixture) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	answer := func(status int, v any) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	if f.down {
		answer(503, map[string]any{})
		return
	}
	if f.refuseKey || r.Header.Get("Authorization") != "Bearer "+testStripeKey && !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer rk_test_") {
		answer(401, map[string]any{})
		return
	}
	_ = r.ParseForm()
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	last := parts[len(parts)-1]
	switch route := r.Method + " " + strings.Join(parts[1:], "/"); {
	case route == "GET checkout/sessions" || route == "GET subscriptions":
		answer(200, map[string]any{"data": []any{}})
	case route == "POST billing_portal/configurations":
		if f.refusePortal {
			answer(403, map[string]any{})
			return
		}
		answer(200, map[string]any{"id": "bpc_1"})
	case route == "POST billing_portal/sessions":
		f.portals = append(f.portals, r.PostForm)
		answer(200, map[string]any{"url": "https://billing.stripe.example/p"})
	case route == "POST checkout/sessions" && r.PostForm.Has("payment_method_types[0]"):
		answer(400, map[string]any{"error": map[string]any{"param": "payment_method_types"}})
	case route == "POST checkout/sessions":
		key := r.Header.Get("Idempotency-Key")
		id, known := f.byKey[key]
		if !known {
			id = fmt.Sprintf("cs_live_%d", len(f.pages)+1)
			f.byKey[key], f.pages[id] = id, map[string]any{"id": id, "url": "https://checkout.stripe.example/" + id, "status": "open"}
			f.forms = append(f.forms, r.PostForm)
		}
		if f.loseAnswers {
			answer(500, map[string]any{})
			return
		}
		answer(200, f.pages[id])
	case r.Method == "POST" && last == "expire":
		page := f.pages[parts[3]]
		if page["status"] != "open" {
			answer(400, map[string]any{"error": map[string]any{"code": "checkout_not_open"}})
			return
		}
		page["status"] = "expired"
		answer(200, page)
	case r.Method == "GET" && parts[1] == "checkout" && f.pages[last] != nil:
		answer(200, f.pages[last])
	case parts[1] == "subscriptions" && f.subscriptions[last] != nil:
		s := f.subscriptions[last]
		if r.Method == "DELETE" {
			if s["status"] == "canceled" {
				answer(404, map[string]any{"error": map[string]any{"code": "resource_missing"}})
				return
			}
			s["status"] = "canceled"
			f.cancelled = append(f.cancelled, last)
			if q := r.URL.Query(); q.Get("prorate") == "true" && q.Get("invoice_now") == "true" {
				f.credited = append(f.credited, last)
			}
		}
		if r.Method == "POST" {
			delete(s, "cancel_at")
			if r.PostForm.Get("cancel_at_period_end") == "true" {
				s["cancel_at"] = s["items"].(map[string]any)["data"].([]any)[0].(map[string]any)["current_period_end"]
			}
		}
		answer(200, s)
	default:
		answer(404, map[string]any{"error": map[string]any{"code": "resource_missing"}})
	}
}

// set changes the fixture the way Stripe would on its own.
func (f *stripeFixture) set(change func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change()
}

// pay completes the newest page and returns the subscription's ID.
func (f *stripeFixture) pay(status string, until time.Time) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	session := fmt.Sprintf("cs_live_%d", len(f.pages))
	id := fmt.Sprintf("sub_%d", len(f.subscriptions)+1)
	f.pages[session]["status"], f.pages[session]["subscription"], f.pages[session]["customer"] = "complete", id, "cus_1"
	f.subscriptions[id] = map[string]any{"id": id, "customer": "cus_1", "status": status, "items": map[string]any{"data": []any{map[string]any{"current_period_end": until.Unix()}}}}
	return id
}

func (f *stripeFixture) change(id, status string, until time.Time) {
	f.set(func() {
		f.subscriptions[id]["status"] = status
		f.subscriptions[id]["items"] = map[string]any{"data": []any{map[string]any{"current_period_end": until.Unix()}}}
	})
}

func startStripe(t *testing.T, a *App) *stripeFixture {
	t.Helper()
	f := &stripeFixture{pages: map[string]map[string]any{}, byKey: map[string]string{}, subscriptions: map[string]map[string]any{}}
	server := httptest.NewServer(f)
	t.Cleanup(server.Close)
	a.StripeAPI = server.URL
	return f
}

func connectStripe(t *testing.T, a *App, owner, key string, test bool) (int, string) {
	t.Helper()
	settings := responseData(t, apiRequest(a, "GET", "/api/settings/subscriptions/stripe", owner, nil, nil))
	w := apiRequest(a, "PUT", "/api/settings/subscriptions/stripe", owner, map[string]any{"revision": settings["revision"], "api_key": key, "test_payments": test}, nil)
	return w.Code, w.Body.String()
}

// stripeSetup is planMemberSetup with Stripe connected and a plan to pay for.
func stripeSetup(t *testing.T) (a *App, s *Store, owner, user, me string, f *jellyfinAccessFixture, stripe *stripeFixture, plan map[string]any) {
	t.Helper()
	a, s, owner, user, _, f = planMemberSetup(t)
	stripe = startStripe(t, a)
	if code, body := connectStripe(t, a, owner, testStripeKey, false); code != 200 {
		t.Fatal(code, body)
	}
	return a, s, owner, user, ownSession(t, s, user), f, stripe, memberPlan(t, a, s, owner, nil, paidPlan)
}

func openPayPage(t *testing.T, a *App, session string, plan map[string]any) (int, string) {
	t.Helper()
	w := apiRequest(a, "POST", "/api/account/subscription/checkout", session, map[string]any{"plan_id": plan["id"], "plan_revision": plan["revision"]}, nil)
	return w.Code, w.Body.String()
}

func mustOpenPayPage(t *testing.T, a *App, session string, plan map[string]any) string {
	t.Helper()
	code, body := openPayPage(t, a, session, plan)
	var out struct{ Data struct{ URL string } }
	if err := json.Unmarshal([]byte(body), &out); code != 200 || err != nil || out.Data.URL == "" {
		t.Fatal(code, body)
	}
	return out.Data.URL
}

// followPayments reads everything at Stripe again, whether it is due or not.
func followPayments(t *testing.T, a *App, s *Store) {
	t.Helper()
	activityExec(t, s, "UPDATE stripe_subscriptions SET try_at=NULL")
	activityExec(t, s, "UPDATE stripe_checkouts SET read_at=NULL")
	if err := a.checkStripe(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func payForPlan(t *testing.T, a *App, s *Store, stripe *stripeFixture, owner, user, me string, plan map[string]any) (map[string]any, string) {
	t.Helper()
	mustOpenPayPage(t, a, me, plan)
	id := stripe.pay("active", time.Now().AddDate(0, 1, 0))
	followPayments(t, a, s)
	return waitMember(t, a, owner, user), id
}

func TestPayingPutsSomeoneOnThePlanAndRenewsIt(t *testing.T) {
	a, s, owner, user, me, f, stripe, plan := stripeSetup(t)
	if card := offered(t, ownPage(t, a, me), "VIP"); card["start"] != "pay" || card["blocked"] != nil {
		t.Fatal(card)
	}
	if code, body := startPlan(a, me, plan); code != 409 || errorCode(t, body) != "PAYMENT_NEEDED" {
		t.Fatal("started without paying", code, body)
	}
	address := mustOpenPayPage(t, a, me, plan)
	if again := mustOpenPayPage(t, a, me, plan); again != address || len(stripe.forms) != 1 {
		t.Fatal("a second page", again, len(stripe.forms))
	}
	form := stripe.forms[0]
	if form.Get("line_items[0][price_data][unit_amount]") != "500" || form.Get("line_items[0][price_data][currency]") != "usd" || form.Get("line_items[0][price_data][recurring][interval]") != "month" ||
		form.Get("subscription_data[trial_end]") != "" || !strings.HasSuffix(form.Get("success_url"), "/account?tab=subscription&payment=done") {
		t.Fatal(form)
	}
	if countRows(t, s, "SELECT count(*) FROM plan_members") != 0 || f.writes != 0 {
		t.Fatal("on the plan before paying")
	}
	w := apiRequest(a, "POST", "/api/account/subscription/checkout/check", me, map[string]any{}, nil)
	if w.Code != 200 || responseData(t, w)["payment"].(map[string]any)["returned"] != true {
		t.Fatal(w.Code, w.Body)
	}
	until := time.Now().AddDate(0, 1, 0).Truncate(time.Second)
	id := stripe.pay("active", until)
	followPayments(t, a, s)
	m := waitMember(t, a, owner, user)
	if m["status"] != "active" || m["by_stripe"] != true || m["ends_at"] != utcTimestamp(until) || memberServer(m)["state"] != "given" || m["stripe_url"] != "https://dashboard.stripe.com/subscriptions/"+id {
		t.Fatal(m)
	}
	if !slices.Equal(strings1(f.read("EnabledFolders")), []string{"movies", "shows"}) || countNotices(t, s, noticeSubscriptionStarted, "administrators") != 1 {
		t.Fatal(f.policy)
	}
	mine := ownPage(t, a, me)
	if own := mine["member"].(map[string]any); own["by_stripe"] != true || len(own["pay_every"].([]any)) != 0 || mine["payment"] != nil {
		t.Fatal(mine)
	}
	if code, body := openPayPage(t, a, me, plan); errorCode(t, body) != "PAYS_WITH_STRIPE" {
		t.Fatal("can pay twice", code, body)
	}
	revision := m["revision"]
	followPayments(t, a, s)
	if m = waitMember(t, a, owner, user); m["revision"] != revision {
		t.Fatal("reading the same again changed the member")
	}
	until = until.AddDate(0, 1, 0)
	stripe.change(id, "active", until)
	followPayments(t, a, s)
	if m = waitMember(t, a, owner, user); m["ends_at"] != utcTimestamp(until) {
		t.Fatal("not renewed", m)
	}
	if w := apiRequest(a, "POST", memberPath(m, "/renew"), owner, map[string]any{"revision": m["revision"]}, nil); errorCode(t, w.Body.String()) != "PAYS_WITH_STRIPE" {
		t.Fatal(w.Code, w.Body)
	}
}

func TestNobodyLosesAccessWhileStripeIsAway(t *testing.T) {
	a, s, owner, user, me, f, stripe, plan := stripeSetup(t)
	_, id := payForPlan(t, a, s, stripe, owner, user, me, plan)
	stripe.set(func() { stripe.down = true })
	runOut(t, a, s)
	followPayments(t, a, s)
	checkEndings(t, a)
	m := waitMember(t, a, owner, user)
	if m["status"] != "active" || !slices.Contains(strings1(f.read("EnabledFolders")), "shows") {
		t.Fatal("lost access while Stripe was away", m)
	}
	// Not even after an unpaid month: Stripe has to confirm the end.
	stripe.set(func() { stripe.down = false })
	stripe.change(id, "past_due", time.Now().AddDate(0, 1, 0))
	followPayments(t, a, s)
	stripe.set(func() { stripe.down = true })
	activityExec(t, s, "UPDATE plan_members SET grace_ends_at='2026-01-02T00:00:00Z'")
	checkEndings(t, a)
	followPayments(t, a, s)
	checkEndings(t, a)
	if m = waitMember(t, a, owner, user); m["status"] != "payment_due" || !slices.Contains(strings1(f.read("EnabledFolders")), "shows") {
		t.Fatal(m)
	}
	// A subscription Stripe doesn't know ends nobody either.
	stripe.set(func() { stripe.down = false; delete(stripe.subscriptions, id) })
	followPayments(t, a, s)
	checkEndings(t, a)
	if m = waitMember(t, a, owner, user); m["status"] != "payment_due" || m["stripe_missing"] != true || !slices.Contains(strings1(f.read("EnabledFolders")), "shows") {
		t.Fatal(m)
	}
}

func TestMissedPaymentEndsAfterTheGracePeriodOnceStripeCancelled(t *testing.T) {
	a, s, owner, user, me, f, stripe, plan := stripeSetup(t)
	_, id := payForPlan(t, a, s, stripe, owner, user, me, plan)
	stripe.change(id, "past_due", time.Now().AddDate(0, 1, 0))
	followPayments(t, a, s)
	followPayments(t, a, s)
	m := waitMember(t, a, owner, user)
	if m["status"] != "payment_due" || countNotices(t, s, noticeSubscriptionDue, "recipient") != 1 || countNotices(t, s, noticeSubscriptionDue, "administrators") != 1 {
		t.Fatal(m)
	}
	// Paying in time keeps the plan.
	stripe.change(id, "active", time.Now().AddDate(0, 1, 0))
	followPayments(t, a, s)
	if m = waitMember(t, a, owner, user); m["status"] != "active" || countRows(t, s, "SELECT count(*) FROM admin_notifications WHERE notification_type='SUBSCRIPTION_DUE' AND resolved=0") != 0 {
		t.Fatal(m)
	}
	// Even at the very end, before it is cancelled.
	stripe.change(id, "past_due", time.Now().AddDate(0, 1, 0))
	followPayments(t, a, s)
	activityExec(t, s, "UPDATE plan_members SET grace_ends_at='2026-01-02T00:00:00Z'")
	checkEndings(t, a)
	stripe.change(id, "active", time.Now().AddDate(0, 1, 0))
	followPayments(t, a, s)
	checkEndings(t, a)
	if m = waitMember(t, a, owner, user); m["status"] != "active" || len(stripe.cancelled) != 0 || countRows(t, s, "SELECT count(*) FROM plan_members WHERE ending_at IS NOT NULL") != 0 {
		t.Fatal(m, stripe.cancelled)
	}
	stripe.change(id, "past_due", time.Now().AddDate(0, 1, 0))
	followPayments(t, a, s)
	activityExec(t, s, "UPDATE plan_members SET grace_ends_at='2026-01-02T00:00:00Z'")
	checkEndings(t, a)
	if m = waitMember(t, a, owner, user); m["status"] != "payment_due" || !slices.Contains(strings1(f.read("EnabledFolders")), "shows") {
		t.Fatal("ended before Stripe cancelled", m)
	}
	followPayments(t, a, s)
	if !slices.Equal(stripe.cancelled, []string{id}) {
		t.Fatal(stripe.cancelled)
	}
	checkEndings(t, a)
	if m = waitMember(t, a, owner, user); m["status"] != "ended" || m["by_stripe"] != false || !slices.Equal(strings1(f.read("EnabledFolders")), []string{"movies"}) {
		t.Fatal(m, f.policy)
	}
	// They can pay again themselves, and get the same back.
	if own := ownPage(t, a, me)["member"].(map[string]any); !slices.Equal(strings1(own["pay_every"]), []string{"month"}) {
		t.Fatal(own)
	}
	if m, _ = payForPlan(t, a, s, stripe, owner, user, me, plan); m["status"] != "active" || !slices.Contains(strings1(f.read("EnabledFolders")), "shows") {
		t.Fatal(m)
	}
}

func TestCancellingKeepsThePaidTimeWithoutAGracePeriod(t *testing.T) {
	a, s, owner, user, me, f, stripe, plan := stripeSetup(t)
	_, id := payForPlan(t, a, s, stripe, owner, user, me, plan)
	w := apiRequest(a, "POST", "/api/account/subscription/portal", me, map[string]any{}, nil)
	if w.Code != 200 || stripe.portals[0].Get("customer") != "cus_1" || stripe.portals[0].Get("configuration") != "bpc_1" {
		t.Fatal(w.Code, w.Body, stripe.portals)
	}
	until := time.Now().AddDate(0, 1, 0).Truncate(time.Second)
	stripe.set(func() { stripe.subscriptions[id]["cancel_at"] = until.Unix() })
	followPayments(t, a, s)
	if m := waitMember(t, a, owner, user); m["status"] != "active" || m["cancels_at"] != utcTimestamp(until) {
		t.Fatal(m)
	}
	stripe.change(id, "canceled", until)
	followPayments(t, a, s)
	checkEndings(t, a)
	if m := waitMember(t, a, owner, user); m["status"] != "active" || m["by_stripe"] != false || !slices.Contains(strings1(f.read("EnabledFolders")), "shows") {
		t.Fatal("paid time was cut", m)
	}
	activityExec(t, s, "UPDATE plan_members SET ends_at='2026-01-02T00:00:00Z',grace_ends_at='2026-01-02T00:00:00Z'")
	checkEndings(t, a)
	if m := waitMember(t, a, owner, user); m["status"] != "ended" || countNotices(t, s, noticeSubscriptionDue, "recipient") != 0 {
		t.Fatal(m)
	}
}

func TestComingBackFromManagingPaymentsShowsTheChange(t *testing.T) {
	a, s, owner, user, me, _, stripe, plan := stripeSetup(t)
	check := func() *httptest.ResponseRecorder {
		return apiRequest(a, "POST", "/api/account/subscription/portal/check", me, map[string]any{}, nil)
	}
	if w := check(); w.Code != 200 || responseData(t, w)["member"] != nil {
		t.Fatal("without a plan", w.Code, w.Body)
	}
	_, id := payForPlan(t, a, s, stripe, owner, user, me, plan)
	if w := apiRequest(a, "POST", "/api/account/subscription/portal", me, map[string]any{}, nil); w.Code != 200 || !strings.HasSuffix(stripe.portals[0].Get("return_url"), "/account?tab=subscription&payment=changed") {
		t.Fatal(w.Code, w.Body, stripe.portals)
	}
	until := time.Now().AddDate(0, 1, 0).Truncate(time.Second)
	stripe.set(func() { stripe.subscriptions[id]["cancel_at"] = until.Unix() })
	w := check()
	if w.Code != 200 || responseData(t, w)["member"].(map[string]any)["cancels_at"] != utcTimestamp(until) {
		t.Fatal("cancelling isn't shown", w.Code, w.Body)
	}
	stripe.set(func() { stripe.subscriptions[id]["cancel_at"] = nil })
	if w = check(); w.Code != 200 || responseData(t, w)["member"].(map[string]any)["cancels_at"] != nil {
		t.Fatal("taking it back isn't shown", w.Code, w.Body)
	}
	stripe.set(func() { stripe.down = true })
	if w = check(); w.Code == 200 {
		t.Fatal("Stripe was away", w.Code, w.Body)
	}
	if countRows(t, s, "SELECT count(*) FROM stripe_subscriptions WHERE closed_at IS NULL AND missing=0") != 1 {
		t.Fatal("lost the subscription")
	}
}

func TestPaidPlanIsGivenOnceTheServerIsBack(t *testing.T) {
	a, s, owner, user, me, f, stripe, plan := stripeSetup(t)
	reachable := func(yes bool) { f.mu.Lock(); f.failRead = !yes; f.mu.Unlock() }
	reachable(false)
	if m, _ := payForPlan(t, a, s, stripe, owner, user, me, plan); m["status"] != "active" || memberServer(m)["code"] != "server_unavailable" {
		t.Fatal(m)
	}
	reachable(true)
	activityExec(t, s, "UPDATE plan_members SET try_end_at='2026-01-01T00:00:00Z' WHERE try_end_at IS NOT NULL")
	checkEndings(t, a)
	if m := waitMember(t, a, owner, user); memberServer(m)["state"] != "given" || !slices.Contains(strings1(f.read("EnabledFolders")), "shows") {
		t.Fatal("paid without access", m)
	}
	if countRows(t, s, "SELECT count(*) FROM plan_members WHERE try_end_at IS NOT NULL OR changed=1") != 0 {
		t.Fatal("still trying")
	}
}

func TestStoppedWorkIsTriedAgainSoon(t *testing.T) {
	a, s, owner, user, me, _, stripe, plan := stripeSetup(t)
	m, _ := payForPlan(t, a, s, stripe, owner, user, me, plan)
	activityExec(t, s, "UPDATE plan_access SET state='attention',code='interrupted'")
	if err := s.write(t.Context(), func(tx *sql.Tx) error { return settleChange(t.Context(), tx, int64(m["id"].(float64))) }); err != nil {
		t.Fatal(err)
	}
	if countRows(t, s, "SELECT count(*) FROM plan_members WHERE julianday(try_end_at)<=julianday('now','+2 minutes')") != 1 {
		t.Fatal("not tried again soon")
	}
}

func TestPayingDuringATrialStartsWhenItEnds(t *testing.T) {
	a, s, owner, user, me, _, stripe, _ := stripeSetup(t)
	plan := memberPlan(t, a, s, owner, nil, map[string]any{"name": "Trial", "price": monthly["price"], "trial_days": 7})
	if code, body := startPlan(a, me, plan); code != 201 {
		t.Fatal(code, body)
	}
	m := waitMember(t, a, owner, user)
	mustOpenPayPage(t, a, me, plan)
	ends, _ := time.Parse(time.RFC3339, m["ends_at"].(string))
	if got := stripe.forms[0].Get("subscription_data[trial_end]"); got != fmt.Sprint(ends.Unix()) {
		t.Fatal("first payment", got)
	}
	id := stripe.pay("trialing", ends)
	followPayments(t, a, s)
	if m = waitMember(t, a, owner, user); m["status"] != "trial" || m["by_stripe"] != true {
		t.Fatal(m)
	}
	stripe.change(id, "active", ends.AddDate(0, 1, 0))
	followPayments(t, a, s)
	if m = waitMember(t, a, owner, user); m["status"] != "active" {
		t.Fatal(m)
	}
}

func TestLostAnswerOpensTheSamePage(t *testing.T) {
	a, s, _, _, me, _, stripe, plan := stripeSetup(t)
	stripe.set(func() { stripe.loseAnswers = true })
	if code, body := openPayPage(t, a, me, plan); code != 502 || errorCode(t, body) != "STRIPE_UNAVAILABLE" {
		t.Fatal(code, body)
	}
	stripe.set(func() { stripe.loseAnswers = false })
	mustOpenPayPage(t, a, me, plan)
	if len(stripe.pages) != 1 || countRows(t, s, "SELECT count(*) FROM stripe_checkouts") != 1 {
		t.Fatal("two pages", len(stripe.pages))
	}
}

func TestAnotherPlanClosesTheOpenPage(t *testing.T) {
	a, s, owner, _, me, _, stripe, plan := stripeSetup(t)
	other := memberPlan(t, a, s, owner, nil, map[string]any{"name": "Other", "price": monthly["price"]})
	mustOpenPayPage(t, a, me, plan)
	mustOpenPayPage(t, a, me, other)
	if stripe.pages["cs_live_1"]["status"] != "expired" || countRows(t, s, "SELECT count(*) FROM stripe_checkouts WHERE state='open'") != 1 {
		t.Fatal(stripe.pages)
	}
	// Someone who paid can't open another one before MUM has seen it.
	stripe.pay("active", time.Now().AddDate(0, 1, 0))
	if code, body := openPayPage(t, a, me, plan); code != 409 || errorCode(t, body) != "PAYMENT_CONFIRMING" {
		t.Fatal(code, body)
	}
	if countRows(t, s, "SELECT count(*) FROM plan_members WHERE by_stripe=1") != 1 {
		t.Fatal("the payment wasn't seen")
	}
}

func TestOpenPageHoldsTheLastPlace(t *testing.T) {
	a, s, owner, _, me, _, _, _ := stripeSetup(t)
	plan := memberPlan(t, a, s, owner, nil, map[string]any{"name": "Small", "price": monthly["price"], "max_members": 1})
	mustOpenPayPage(t, a, me, plan)
	actor, _ := s.Authenticate(t.Context(), owner)
	other, err := s.CreateAccount(t.Context(), actor.UUID, "second", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	if code, body := openPayPage(t, a, ownSession(t, s, other), plan); errorCode(t, body) != "PLAN_FULL" {
		t.Fatal(code, body)
	}
	activityExec(t, s, "UPDATE stripe_checkouts SET state='expired'")
	mustOpenPayPage(t, a, ownSession(t, s, other), plan)
}

func TestPaymentWithoutAPlaceIsCancelledAndReported(t *testing.T) {
	a, s, owner, user, me, f, stripe, plan := stripeSetup(t)
	other := memberPlan(t, a, s, owner, nil, map[string]any{"name": "Other", "price": monthly["price"]})
	mustOpenPayPage(t, a, me, plan)
	w := apiRequest(a, "POST", "/api/plan-members", owner, map[string]any{"user_uuid": user, "plan_id": other["id"], "plan_revision": other["revision"]}, nil)
	if errorCode(t, w.Body.String()) != "PERSON_PAYING" {
		t.Fatal(w.Code, w.Body)
	}
	activityExec(t, s, "INSERT INTO plan_members(plan_id,user_uuid,started_at,updated_at) VALUES(?,?,'2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')", other["id"], user)
	id := stripe.pay("active", time.Now().AddDate(0, 1, 0))
	followPayments(t, a, s)
	followPayments(t, a, s)
	if !slices.Equal(stripe.cancelled, []string{id}) || f.writes != 0 || countRows(t, s, "SELECT count(*) FROM stripe_subscriptions WHERE closed_at IS NULL") != 0 {
		t.Fatal(stripe.cancelled, f.writes)
	}
	if countNotices(t, s, noticePaidWrong, "administrators") != 1 {
		t.Fatal("administrators weren't told")
	}
	inbox := apiRequest(a, "GET", "/api/notifications", owner, nil, nil).Body.String()
	if !strings.Contains(inbox, "reader paid for VIP but can't be on that plan") {
		t.Fatal(inbox)
	}
}

func TestAdministratorEndingStopsThePaymentsFirst(t *testing.T) {
	for _, action := range []string{"/end", "/remove"} {
		t.Run(action, func(t *testing.T) {
			a, s, owner, user, me, f, stripe, plan := stripeSetup(t)
			m, id := payForPlan(t, a, s, stripe, owner, user, me, plan)
			actor, _ := s.Authenticate(t.Context(), owner)
			if err := s.write(t.Context(), func(tx *sql.Tx) error {
				request, _ := http.NewRequestWithContext(t.Context(), "POST", "/", nil)
				result, err := editDeleteOne(request, tx, actor.UUID, user, utcTimestamp(time.Now()))
				if err == nil && result.Reason != "pays_with_stripe" {
					t.Error("deleted while paying", result)
				}
				return err
			}); err != nil {
				t.Fatal(err)
			}
			stripe.set(func() { stripe.down = true })
			if w := apiRequest(a, "POST", memberPath(m, action), owner, map[string]any{"revision": m["revision"]}, nil); w.Code != 502 || errorCode(t, w.Body.String()) != "STRIPE_UNAVAILABLE" {
				t.Fatal(w.Code, w.Body)
			}
			if again := waitMember(t, a, owner, user); again["status"] != "active" || !slices.Contains(strings1(f.read("EnabledFolders")), "shows") {
				t.Fatal("ended although Stripe didn't answer", again)
			}
			stripe.set(func() { stripe.down = false })
			if w := apiRequest(a, "POST", memberPath(m, action), owner, map[string]any{"revision": m["revision"]}, nil); w.Code/100 != 2 {
				t.Fatal(w.Code, w.Body)
			}
			if !slices.Equal(stripe.cancelled, []string{id}) || countRows(t, s, "SELECT count(*) FROM stripe_subscriptions WHERE closed_at IS NULL") != 0 {
				t.Fatal(stripe.cancelled)
			}
			if action == "/end" {
				waitMember(t, a, owner, user)
			}
			// They can't pay their way back in.
			if code, body := openPayPage(t, a, me, plan); errorCode(t, body) != "ASK_ADMINISTRATOR" {
				t.Fatal(code, body)
			}
		})
	}
}

func TestStripeKeyIsCheckedAndNeverShown(t *testing.T) {
	a, s, owner, user, _, _ := planMemberSetup(t)
	stripe := startStripe(t, a)
	me := ownSession(t, s, user)
	plan := memberPlan(t, a, s, owner, nil, paidPlan)
	if card := offered(t, ownPage(t, a, me), "VIP"); card["blocked"] != planStartPaid {
		t.Fatal(card)
	}
	if code, body := openPayPage(t, a, me, plan); errorCode(t, body) != "PAYMENTS_CLOSED" {
		t.Fatal(code, body)
	}
	for key, want := range map[string]string{"pk_live_0123456789abcdef": "INVALID_STRIPE_KEY", "rk_live_wrong0123456789": "STRIPE_KEY_REFUSED"} {
		if _, body := connectStripe(t, a, owner, key, false); errorCode(t, body) != want || strings.Contains(body, key) {
			t.Fatal(key, body)
		}
	}
	stripe.set(func() { stripe.refusePortal = true })
	if _, body := connectStripe(t, a, owner, testStripeKey, false); errorCode(t, body) != "STRIPE_KEY_PERMISSION" {
		t.Fatal(body)
	}
	stripe.set(func() { stripe.refusePortal = false })
	// With a test key nobody can pay until that is allowed.
	const testKey = "rk_test_0123456789abcdefABCDEF"
	if code, body := connectStripe(t, a, owner, testKey, false); code != 200 || strings.Contains(body, testKey) || !strings.Contains(body, `"live":false`) {
		t.Fatal(code, body)
	}
	if code, body := openPayPage(t, a, me, plan); errorCode(t, body) != "PAYMENTS_CLOSED" {
		t.Fatal("a test card gets in", code, body)
	}
	if code, body := connectStripe(t, a, owner, "", true); code != 200 {
		t.Fatal(code, body)
	}
	var sealed []byte
	if err := s.reader.QueryRow("SELECT api_key FROM stripe_settings").Scan(&sealed); err != nil || strings.Contains(string(sealed), testKey) {
		t.Fatal("the key isn't sealed", err)
	}
	if w := apiRequest(a, "GET", "/api/settings/subscriptions/stripe", owner, nil, nil); strings.Contains(w.Body.String(), "rk_test") {
		t.Fatal(w.Body)
	}
	if w := apiRequest(a, "GET", "/api/settings/subscriptions/stripe", me, nil, nil); w.Code != 403 {
		t.Fatal(w.Code)
	}
	m, _ := payForPlan(t, a, s, stripe, owner, user, me, plan)
	if m["by_stripe"] != true {
		t.Fatal(m)
	}
	settings := responseData(t, apiRequest(a, "GET", "/api/settings/subscriptions/stripe", owner, nil, nil))
	if w := apiRequest(a, "POST", "/api/settings/subscriptions/stripe/disconnect", owner, map[string]any{"revision": settings["revision"]}, nil); errorCode(t, w.Body.String()) != "STRIPE_IN_USE" {
		t.Fatal(w.Body)
	}
	general := responseData(t, apiRequest(a, "GET", "/api/settings/subscriptions", owner, nil, nil))
	if w := apiRequest(a, "PUT", "/api/settings/subscriptions", owner, map[string]any{"revision": general["revision"], "enabled": false, "grace_days": 3, "remove_from_plex": true}, nil); errorCode(t, w.Body.String()) != "STRIPE_IN_USE" {
		t.Fatal("turned off while someone pays", w.Body)
	}
	// Stripe turning the key down later shows in the settings and closes payments.
	stripe.set(func() { stripe.refuseKey = true })
	followPayments(t, a, s)
	settings = responseData(t, apiRequest(a, "GET", "/api/settings/subscriptions/stripe", owner, nil, nil))
	if settings["problem"] != "refused" || waitMember(t, a, owner, user)["status"] != "active" {
		t.Fatal(settings)
	}
	stripe.set(func() { stripe.refuseKey = false })
	followPayments(t, a, s)
	if settings = responseData(t, apiRequest(a, "GET", "/api/settings/subscriptions/stripe", owner, nil, nil)); settings["problem"] != nil {
		t.Fatal(settings)
	}
	m = waitMember(t, a, owner, user)
	if w := apiRequest(a, "POST", memberPath(m, "/remove"), owner, map[string]any{"revision": m["revision"]}, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	if w := apiRequest(a, "POST", "/api/settings/subscriptions/stripe/disconnect", owner, map[string]any{"revision": settings["revision"]}, nil); w.Code != 200 || responseData(t, w)["connected"] != false {
		t.Fatal(w.Code, w.Body)
	}
}

func TestStaffCannotPayForAPlan(t *testing.T) {
	a, _, owner, _, _, _, _, plan := stripeSetup(t)
	if code, body := openPayPage(t, a, owner, plan); errorCode(t, body) != "MEMBER_NOT_ALLOWED" {
		t.Fatal(code, body)
	}
}

func TestInvitationToAPlanToPayForGivesDaysToPay(t *testing.T) {
	a, s, owner, _, path, _ := invitedPlanSetup(t, map[string]any{"trial_days": nil})
	startStripe(t, a)
	if code, body := connectStripe(t, a, owner, testStripeKey, false); code != 200 {
		t.Fatal(code, body)
	}
	days := func() any {
		return responseData(t, apiRequest(a, "GET", path, "", nil, nil))["plan"].(map[string]any)["pay_within_days"]
	}
	// Someone who can't sign in to MUM couldn't pay.
	activityExec(t, s, "DELETE FROM settings WHERE key='SERVICE_SIGN_IN'")
	if got := days(); got != nil {
		t.Fatal(got)
	}
	activityExec(t, s, "INSERT INTO settings(key,value) VALUES('SERVICE_SIGN_IN','true')")
	if got := days(); got != 3.0 {
		t.Fatal(got)
	}
	if w := apiRequest(a, "POST", path+"/redeem", "", redeemBody("Newcomer", newUUID()), nil); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	m := responseData(t, apiRequest(a, "GET", "/api/plan-members", owner, nil, nil))["members"].([]any)[0].(map[string]any)
	ends, err := time.Parse(time.RFC3339, m["access_ends_at"].(string))
	if left := time.Until(ends); m["status"] != "payment_due" || err != nil || left < 71*time.Hour || left > 73*time.Hour || countNotices(t, s, noticeSubscriptionDue, "recipient") != 1 {
		t.Fatal(m, err)
	}
	checkEndings(t, a)
	if own := ownPage(t, a, ownSession(t, s, m["user_uuid"].(string)))["member"].(map[string]any); !slices.Equal(strings1(own["pay_every"]), []string{"month"}) {
		t.Fatal(own)
	}
}
