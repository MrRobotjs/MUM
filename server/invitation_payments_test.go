package main

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"
)

// signUpToPay is an invitation to a plan that has to be paid for first, by
// someone who can sign in to MUM with their new account.
func signUpToPay(t *testing.T, extra map[string]any) (a *App, s *Store, owner string, plan map[string]any, path string, f *provisioningFixture, stripe *stripeFixture) {
	t.Helper()
	change := map[string]any{"trial_days": nil}
	maps.Copy(change, extra)
	a, s, owner, plan, path, f = invitedPlanSetup(t, change)
	stripe = startStripe(t, a)
	if code, body := connectStripe(t, a, owner, testStripeKey, false); code != 200 {
		t.Fatal(code, body)
	}
	activityExec(t, s, "INSERT INTO settings(key,value) VALUES('SERVICE_SIGN_IN','true') ON CONFLICT(key) DO UPDATE SET value='true'")
	return a, s, owner, plan, path, f, stripe
}

func startSignUpPayment(t *testing.T, a *App, path string) string {
	t.Helper()
	request := newUUID()
	w := apiRequest(a, "POST", path+"/redeem", "", redeemBody("Newcomer", request), nil)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	if data := responseData(t, w); data["status"] != "awaiting_payment" || data["paid"] != false {
		t.Fatal(data)
	}
	return request
}

func openSignUpPage(t *testing.T, a *App, path, request string) string {
	t.Helper()
	w := apiRequest(a, "POST", path+"/payment", "", map[string]any{"request_id": request}, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	return responseData(t, w)["url"].(string)
}

func signUpNow(t *testing.T, a *App, path, request string) map[string]any {
	t.Helper()
	w := apiRequest(a, "POST", path+"/payment/check", "", map[string]any{"request_id": request}, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	return responseData(t, w)
}

// followSignUp reads Stripe and waits for the work that starts.
func followSignUp(t *testing.T, a *App, s *Store) {
	t.Helper()
	followPayments(t, a, s)
	a.provisionWG.Wait()
	followPayments(t, a, s)
	a.provisionWG.Wait()
}

func TestInvitationIsPaidForBeforeAnythingIsSetUp(t *testing.T) {
	a, s, owner, plan, path, f, stripe := signUpToPay(t, map[string]any{"max_members": 1, "year_amount": 5000})
	offer := responseData(t, apiRequest(a, "GET", path, "", nil, nil))["plans"].([]any)[0].(map[string]any)
	if offer["pay_first"] != true || offer["full"] != false {
		t.Fatal(offer)
	}
	if first := responseData(t, apiRequest(a, "GET", "/api/plans", owner, nil, nil))["pay_first"].([]any); !slices.Equal(first, []any{plan["id"]}) {
		t.Fatal(first)
	}
	request := newUUID()
	body := redeemBody("Newcomer", request)
	body["every"] = "year"
	if w := apiRequest(a, "POST", path+"/redeem", "", body, nil); w.Code != 201 || responseData(t, w)["status"] != "awaiting_payment" {
		t.Fatal(w.Code, w.Body.String())
	}
	if f.creates.Load() != 0 || countRows(t, s, "SELECT count(*) FROM user_accounts WHERE is_active=1 AND kind='local'") != 0 {
		t.Fatal("something was set up before the payment")
	}
	var sealed []byte
	if err := s.reader.QueryRow("SELECT sign_up FROM provisioning_jobs WHERE payment='waiting'").Scan(&sealed); err != nil || len(sealed) == 0 || bytes.Contains(sealed, []byte(invitationPassword)) {
		t.Fatal("the details are missing or readable", err)
	}
	// The only place is held, for this plan and for the invitation.
	if w := apiRequest(a, "GET", path, "", nil, nil); errorCode(t, w.Body.String()) != "PLAN_FULL" {
		t.Fatal(w.Body.String())
	}
	first := openSignUpPage(t, a, path, request)
	if again := openSignUpPage(t, a, path, request); again != first || len(stripe.forms) != 1 {
		t.Fatal("a second page was opened", first, again)
	}
	form := stripe.forms[0]
	if form.Get("line_items[0][price_data][unit_amount]") != "5000" || form.Get("line_items[0][price_data][recurring][interval]") != "year" {
		t.Fatal(form)
	}
	if signUpNow(t, a, path, request)["status"] != "awaiting_payment" {
		t.Fatal("paid too early")
	}
	followSignUp(t, a, s)
	if f.creates.Load() != 0 {
		t.Fatal("set up without a payment")
	}
	stripe.pay("active", time.Now().AddDate(1, 0, 0))
	followSignUp(t, a, s)
	if got := signUpNow(t, a, path, request); got["status"] != "completed" || got["paid"] != true || f.creates.Load() != 1 {
		t.Fatal(got)
	}
	m := responseData(t, apiRequest(a, "GET", "/api/plan-members", owner, nil, nil))["members"].([]any)[0].(map[string]any)
	if m["plan_id"] != plan["id"] || m["status"] != "active" || m["by_stripe"] != true || memberServer(m)["state"] != "given" || m["price"].(map[string]any)["amount"] != 5000.0 {
		t.Fatal(m)
	}
	ends, err := time.Parse(time.RFC3339, m["ends_at"].(string))
	if err != nil || time.Until(ends) < 360*24*time.Hour {
		t.Fatal(m["ends_at"], err)
	}
	if countRows(t, s, "SELECT count(*) FROM provisioning_jobs WHERE sign_up IS NOT NULL") != 0 {
		t.Fatal("the details were kept")
	}
	if countNotices(t, s, noticePaidWrong, "administrators") != 0 || countNotices(t, s, noticeSubscriptionStarted, "administrators") != 1 {
		t.Fatal("wrong notices")
	}
}

func TestSignUpNobodyPaidForIsDropped(t *testing.T) {
	a, s, _, _, path, f, stripe := signUpToPay(t, map[string]any{"max_members": 1})
	request := startSignUpPayment(t, a, path)
	openSignUpPage(t, a, path, request)
	past := utcTimestamp(time.Now().Add(-time.Minute))
	activityExec(t, s, "UPDATE provisioning_jobs SET pay_until=?", past)
	// The time running out isn't enough: Stripe has to say the page is closed.
	followSignUp(t, a, s)
	if countRows(t, s, "SELECT count(*) FROM provisioning_jobs WHERE payment='waiting'") != 1 {
		t.Fatal("dropped while it could still be paid")
	}
	stripe.set(func() { stripe.pages["cs_live_1"]["status"] = "expired" })
	followSignUp(t, a, s)
	if countRows(t, s, "SELECT (SELECT count(*) FROM provisioning_jobs WHERE payment IS NOT NULL)+(SELECT count(*) FROM user_accounts WHERE kind='local')+(SELECT count(*) FROM stripe_checkouts)") != 0 {
		t.Fatal("something is left")
	}
	body := map[string]any{"request_id": request, "recover": true}
	if w := apiRequest(a, "POST", path+"/redeem", "", body, nil); w.Code != 404 || errorCode(t, w.Body.String()) != "ATTEMPT_NOT_FOUND" {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := apiRequest(a, "POST", path+"/payment", "", map[string]any{"request_id": request}, nil); w.Code != 404 {
		t.Fatal(w.Code, w.Body.String())
	}
	// The place is free again. Without ever opening the page it is too.
	startSignUpPayment(t, a, path)
	activityExec(t, s, "UPDATE provisioning_jobs SET pay_until=?", past)
	followSignUp(t, a, s)
	if w := apiRequest(a, "GET", path, "", nil, nil); w.Code != 200 || f.creates.Load() != 0 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestSignUpCanBeCancelledUntilItIsPaid(t *testing.T) {
	a, s, _, _, path, _, stripe := signUpToPay(t, map[string]any{"max_members": 1})
	cancel := func(request string) (int, string) {
		w := apiRequest(a, "POST", path+"/payment/cancel", "", map[string]any{"request_id": request}, nil)
		return w.Code, w.Body.String()
	}
	if code, body := cancel(newUUID()); code != 404 {
		t.Fatal(code, body)
	}
	request := startSignUpPayment(t, a, path)
	openSignUpPage(t, a, path, request)
	stripe.set(func() { stripe.down = true })
	if code, body := cancel(request); code != 502 || countRows(t, s, "SELECT count(*) FROM provisioning_jobs WHERE payment='waiting'") != 1 {
		t.Fatal("dropped while the page could still be paid", code, body)
	}
	stripe.set(func() { stripe.down = false })
	if code, body := cancel(request); code != 200 || stripe.pages["cs_live_1"]["status"] != "expired" {
		t.Fatal(code, body)
	}
	request = startSignUpPayment(t, a, path)
	openSignUpPage(t, a, path, request)
	stripe.pay("active", time.Now().AddDate(0, 1, 0))
	if code, body := cancel(request); code != 409 || errorCode(t, body) != "PAYMENT_CONFIRMING" {
		t.Fatal(code, body)
	}
	followSignUp(t, a, s)
	if got := signUpNow(t, a, path, request); got["status"] != "completed" {
		t.Fatal(got)
	}
	if code, body := cancel(request); code != 409 {
		t.Fatal(code, body)
	}
}

func TestPaidSignUpWaitsForItsServer(t *testing.T) {
	a, s, _, _, path, f, stripe := signUpToPay(t, nil)
	request := startSignUpPayment(t, a, path)
	openSignUpPage(t, a, path, request)
	stripe.pay("active", time.Now().AddDate(0, 1, 0))
	address := ""
	if err := s.reader.QueryRow("SELECT url FROM media_servers").Scan(&address); err != nil {
		t.Fatal(err)
	}
	// Turned off after the payment: nothing depends on the invitation any more.
	activityExec(t, s, "UPDATE invites SET is_active=0")
	activityExec(t, s, "UPDATE media_servers SET is_active=0")
	followSignUp(t, a, s)
	if got := signUpNow(t, a, path, request); got["status"] != "running" || got["paid"] != true || got["requires_review"] != false {
		t.Fatal(got)
	}
	if countNotices(t, s, noticePaidWrong, "administrators") != 1 || f.creates.Load() != 0 || len(stripe.cancelled) != 0 {
		t.Fatal("wrong while waiting")
	}
	activityExec(t, s, "UPDATE media_servers SET is_active=1")
	followSignUp(t, a, s)
	if f.creates.Load() != 0 {
		t.Fatal("tried again too soon")
	}
	activityExec(t, s, "UPDATE provisioning_jobs SET try_at=?", utcTimestamp(time.Now().Add(-time.Second)))
	followSignUp(t, a, s)
	if got := signUpNow(t, a, path, request); got["status"] != "completed" || f.creates.Load() != 1 {
		t.Fatal(got)
	}
	if countRows(t, s, "SELECT count(*) FROM admin_notifications WHERE notification_type='SUBSCRIPTION_PAYMENT_PROBLEM' AND resolved=0") != 0 {
		t.Fatal("still says it isn't finished")
	}
}

func TestPaidSignUpThatCannotBeSetUpIsCancelledAfterADay(t *testing.T) {
	a, s, owner, _, path, _, stripe := signUpToPay(t, map[string]any{"max_members": 1})
	request := startSignUpPayment(t, a, path)
	openSignUpPage(t, a, path, request)
	stripe.pay("active", time.Now().AddDate(0, 1, 0))
	activityExec(t, s, "UPDATE media_servers SET is_active=0")
	followSignUp(t, a, s)
	message := func() string {
		list := responseData(t, apiRequest(a, "GET", "/api/notifications", owner, nil, nil))["notifications"].([]any)
		i := slices.IndexFunc(list, func(n any) bool { return n.(map[string]any)["notification_type"] == noticePaidWrong })
		if i < 0 {
			t.Fatal(list)
		}
		return list[i].(map[string]any)["message"].(string)
	}
	if got := message(); got != "Newcomer paid for VIP with an invitation, but MUM couldn't set up their access yet. MUM keeps trying for a day and then cancels the subscription." {
		t.Fatal(got)
	}
	activityExec(t, s, "UPDATE provisioning_jobs SET paid_at=?", utcTimestamp(time.Now().Add(-25*time.Hour)))
	followSignUp(t, a, s)
	followSignUp(t, a, s)
	if len(stripe.cancelled) != 1 {
		t.Fatal("still charged", stripe.cancelled)
	}
	if got := message(); got != "Newcomer paid for VIP but can't be on that plan. MUM cancelled the subscription. Refund them in Stripe if they were charged." {
		t.Fatal(got)
	}
	if countNotices(t, s, noticePaidWrong, "administrators") != 1 || countRows(t, s, "SELECT count(*) FROM provisioning_jobs WHERE sign_up IS NOT NULL OR payment='paid' AND reservation_held=1") != 0 {
		t.Fatal("the place or the details are still held")
	}
	if got := signUpNow(t, a, path, request); got["status"] != "cancelled" {
		t.Fatal(got)
	}
}

func TestPaidSignUpAServerMayHaveStartedNeedsReview(t *testing.T) {
	a, s, _, _, path, f, stripe := signUpToPay(t, nil)
	f.mode = "create"
	request := startSignUpPayment(t, a, path)
	openSignUpPage(t, a, path, request)
	stripe.pay("active", time.Now().AddDate(0, 1, 0))
	followSignUp(t, a, s)
	followSignUp(t, a, s)
	if got := signUpNow(t, a, path, request); got["status"] != "failed" || got["paid"] != true || f.creates.Load() != 1 {
		t.Fatal("an uncertain request was sent again", got)
	}
	if countNotices(t, s, noticePaidWrong, "administrators") != 1 || countRows(t, s, "SELECT count(*) FROM provisioning_jobs WHERE sign_up IS NOT NULL") != 0 || len(stripe.cancelled) != 0 {
		t.Fatal("wrong after an uncertain request")
	}
	activityExec(t, s, "UPDATE provisioning_jobs SET paid_at=?", utcTimestamp(time.Now().Add(-25*time.Hour)))
	followSignUp(t, a, s)
	if len(stripe.cancelled) != 1 || countRows(t, s, "SELECT count(*) FROM provisioning_jobs WHERE payment='paid' AND status='failed' AND resolution IS NULL") != 1 {
		t.Fatal("the review is gone or it is still charged")
	}
}

func TestPaidSignUpGoesOnAfterARestart(t *testing.T) {
	a, s, _, _, path, f, stripe := signUpToPay(t, nil)
	request := startSignUpPayment(t, a, path)
	if err := a.recoverProvisioning(t.Context()); err != nil {
		t.Fatal(err)
	}
	openSignUpPage(t, a, path, request)
	stripe.pay("active", time.Now().AddDate(0, 1, 0))
	activityExec(t, s, "UPDATE provisioning_jobs SET payment='paid',status='running' WHERE payment='waiting'")
	if err := a.recoverProvisioning(t.Context()); err != nil {
		t.Fatal(err)
	}
	followSignUp(t, a, s)
	if got := signUpNow(t, a, path, request); got["status"] != "completed" || f.creates.Load() != 1 {
		t.Fatal(got)
	}
}

func TestInvitationOffersSeveralPlans(t *testing.T) {
	a, s, owner, vip, _, _, _ := signUpToPay(t, nil)
	server := int64(vip["servers"].([]any)[0].(map[string]any)["server_id"].(float64))
	given := map[string]any{"server_id": server, "all_libraries": false, "library_ids": []string{"movies"}, "allow_downloads": false, "allow_4k_transcode": false, "allow_live_tv": false}
	free := createPlan(t, a, owner, planBody(server, map[string]any{"name": "Free", "price": nil, "trial_days": nil, "max_members": 1, "servers": []map[string]any{given}}))
	created := responseData(t, apiRequest(a, "POST", "/api/invitations", owner, map[string]any{"plan_ids": []any{free["id"], vip["id"]}, "grants": []any{}}, nil))
	if grants := created["grants"].([]any); len(grants) != 1 || grants[0].(map[string]any)["allow_4k_transcode"] != true {
		t.Fatal(created)
	}
	path := "/api/public/invitations/" + created["token"].(string)
	public := responseData(t, apiRequest(a, "GET", path, "", nil, nil))
	plans := public["plans"].([]any)
	if public["plan_id"] != nil || len(plans) != 2 || plans[0].(map[string]any)["name"] != "Free" || plans[0].(map[string]any)["pay_first"] != false || plans[1].(map[string]any)["pay_first"] != true {
		t.Fatal(public)
	}
	picked := responseData(t, apiRequest(a, "GET", path+"?plan="+fmt.Sprint(free["id"]), "", nil, nil))
	if picked["plan_id"] != free["id"] || picked["grants"].([]any)[0].(map[string]any)["allow_4k_transcode"] != false {
		t.Fatal(picked)
	}
	for _, wrong := range []any{nil, 999} {
		body := redeemBody("Newcomer", newUUID())
		if wrong != nil {
			body["plan_id"] = wrong
		}
		if w := apiRequest(a, "POST", path+"/redeem", "", body, nil); w.Code != 400 || errorCode(t, w.Body.String()) != "INVALID_PLAN_CHOICE" {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	body := redeemBody("Newcomer", newUUID())
	body["plan_id"] = free["id"]
	if w := apiRequest(a, "POST", path+"/redeem", "", body, nil); w.Code != 201 || responseData(t, w)["status"] != "completed" {
		t.Fatal(w.Code, w.Body.String())
	}
	m := responseData(t, apiRequest(a, "GET", "/api/plan-members", owner, nil, nil))["members"].([]any)[0].(map[string]any)
	if m["plan_id"] != free["id"] || memberServer(m)["given"].(map[string]any)["allow_4k_transcode"] != false {
		t.Fatal(m)
	}
	// Free is full now, but the invitation still works for the other plan.
	public = responseData(t, apiRequest(a, "GET", path, "", nil, nil))
	if plans = public["plans"].([]any); plans[0].(map[string]any)["full"] != true || plans[1].(map[string]any)["full"] != false {
		t.Fatal(plans)
	}
	body["request_id"] = newUUID()
	if w := apiRequest(a, "POST", path+"/redeem", "", body, nil); errorCode(t, w.Body.String()) != "PLAN_FULL" {
		t.Fatal(w.Body.String())
	}
	activityExec(t, s, "UPDATE plans SET archived_at='2026-01-01T00:00:00Z' WHERE id=?", vip["id"])
	if w := apiRequest(a, "GET", path, "", nil, nil); errorCode(t, w.Body.String()) != "PLAN_FULL" {
		t.Fatal(w.Body.String())
	}
}
