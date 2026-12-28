package main

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

const (
	approvalPath  = "/api/auth/code/approval"
	mySignInsPath = "/api/account/sign-ins/"
)

func startApprovalForTest(t *testing.T, a *App, cookie *http.Cookie) string {
	t.Helper()
	w := apiRequest(a, "POST", approvalPath, "", map[string]any{}, cookie)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	return responseData(t, w)["id"].(string)
}

func checkApproval(a *App, cookie *http.Cookie) *httptest.ResponseRecorder {
	return apiRequest(a, "POST", approvalPath+"/check", "", map[string]any{}, cookie)
}

func expectApproval(t *testing.T, a *App, cookie *http.Cookie, status string) map[string]any {
	t.Helper()
	w := checkApproval(a, cookie)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	data := responseData(t, w)
	left, _ := data["seconds_left"].(float64)
	if open := status == approvalOpened || status == approvalWaiting; open != (left > 0 && left <= approvalLifetime.Seconds()) {
		t.Fatal("seconds left", status, data["seconds_left"])
	}
	if data["status"] != status || (data["number"] != nil) != (status == approvalOpened) {
		t.Fatalf("got %s, want %s", w.Body.String(), status)
	}
	return data
}

// openApproval opens a request on the phone and returns its three numbers.
func openApproval(t *testing.T, a *App, phone, id string) []any {
	t.Helper()
	w := apiRequest(a, "POST", mySignInsPath+id+"/open", phone, map[string]any{}, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	numbers := responseData(t, w)["numbers"].([]any)
	if len(numbers) != 3 || numbers[0] == numbers[1] || numbers[1] == numbers[2] || numbers[0] == numbers[2] {
		t.Fatal(numbers)
	}
	return numbers
}

func pick(a *App, phone, id string, number any) *httptest.ResponseRecorder {
	return apiRequest(a, "POST", mySignInsPath+id+"/approve", phone, map[string]any{"number": number}, nil)
}

func otherNumber(numbers []any, right any) any {
	return numbers[(slices.Index(numbers, right)+1)%3]
}

func waitingCount(t *testing.T, a *App, token string) int {
	t.Helper()
	w := apiRequest(a, "GET", "/api/account/sign-ins", token, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	return len(responseData(t, w)["sign_ins"].([]any))
}

func TestSignInApprovedOnAPhone(t *testing.T) {
	a, s := testApp(t)
	phone, _ := bootstrapOwner(t, a)
	setUpAuthenticatorForTest(t, a, s, phone, ownerPassword)
	if w := apiRequest(a, "POST", approvalPath, "", map[string]any{}, nil); w.Code != 401 {
		t.Fatal("no sign-in", w.Code, w.Body.String())
	}

	computer := heldSignIn(t, s, passwordSignIn(a))
	expectCode(t, checkApproval(a, computer), 401, "CODE_CHECK_ENDED")
	id := startApprovalForTest(t, a, computer)
	if again := startApprovalForTest(t, a, computer); again != id {
		t.Fatal("a second request was made")
	}
	expectApproval(t, a, computer, approvalWaiting)
	if n := waitingCount(t, a, phone); n != 1 {
		t.Fatal(n)
	}
	// Nothing can be picked before the phone opened it.
	expectCode(t, pick(a, phone, id, 10), 404, "APPROVAL_ENDED")

	numbers := openApproval(t, a, phone, id)
	right := expectApproval(t, a, computer, approvalOpened)["number"]
	if !slices.Contains(numbers, right) {
		t.Fatal(numbers, right)
	}
	if w := pick(a, phone, id, right); w.Code != 200 || responseData(t, w)["status"] != approvalApproved {
		t.Fatal(w.Code, w.Body.String())
	}
	expectCode(t, pick(a, phone, id, right), 404, "APPROVAL_ENDED")
	expectCode(t, apiRequest(a, "POST", mySignInsPath+id+"/stop", phone, map[string]any{}, nil), 404, "APPROVAL_ENDED")

	w := checkApproval(a, computer)
	data := responseData(t, w)
	access, _ := data["access_token"].(string)
	if w.Code != 200 || data["status"] != "signed_in" || len(access) != 43 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := apiRequest(a, "GET", "/api/auth/session", access, nil, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	// It works once, and the new session can't approve others: it gave no code.
	expectCode(t, checkApproval(a, computer), 401, "CODE_CHECK_ENDED")
	next := heldSignIn(t, s, passwordSignIn(a))
	id = startApprovalForTest(t, a, next)
	if n := waitingCount(t, a, access); n != 0 {
		t.Fatal(n)
	}
	expectCode(t, apiRequest(a, "POST", mySignInsPath+id+"/open", access, map[string]any{}, nil), 403, "APPROVAL_NEEDS_CODE")
	expectCode(t, apiRequest(a, "POST", mySignInsPath+id+"/stop", access, map[string]any{}, nil), 403, "APPROVAL_NEEDS_CODE")
	expectApproval(t, a, next, approvalWaiting)
}

func TestSessionThatGaveACodeCanApprove(t *testing.T) {
	a, s := testApp(t)
	first, _ := bootstrapOwner(t, a)
	app := setUpAuthenticatorForTest(t, a, s, first, ownerPassword)
	w := enterCode(a, heldSignIn(t, s, passwordSignIn(a)), app.next(t, s))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	second := responseData(t, w)["access_token"].(string)
	computer := heldSignIn(t, s, passwordSignIn(a))
	id := startApprovalForTest(t, a, computer)
	openApproval(t, a, first, id)
	openApproval(t, a, second, id)
	right := expectApproval(t, a, computer, approvalOpened)["number"]
	// The device that opened it last answers it.
	expectCode(t, pick(a, first, id, right), 404, "APPROVAL_ENDED")
	if w := pick(a, second, id, right); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestWrongNumberStopsTheSignIn(t *testing.T) {
	a, s := testApp(t)
	phone, _ := bootstrapOwner(t, a)
	app := setUpAuthenticatorForTest(t, a, s, phone, ownerPassword)
	for range wrongNumbersAllowed {
		computer := heldSignIn(t, s, passwordSignIn(a))
		id := startApprovalForTest(t, a, computer)
		numbers := openApproval(t, a, phone, id)
		right := expectApproval(t, a, computer, approvalOpened)["number"]
		if w := pick(a, phone, id, otherNumber(numbers, right)); w.Code != 200 || responseData(t, w)["status"] != approvalStopped {
			t.Fatal(w.Code, w.Body.String())
		}
		expectCode(t, pick(a, phone, id, right), 404, "APPROVAL_ENDED")
		// Not even the right code finishes a stopped sign-in.
		expectCode(t, enterCode(a, computer, app.next(t, s)), 401, "CODE_CHECK_ENDED")
		expectCode(t, apiRequest(a, "POST", approvalPath, "", map[string]any{}, computer), 401, "CODE_CHECK_ENDED")
		expectApproval(t, a, computer, approvalStopped)
		expectCode(t, checkApproval(a, computer), 401, "CODE_CHECK_ENDED")
	}
	computer := heldSignIn(t, s, passwordSignIn(a))
	expectCode(t, apiRequest(a, "POST", approvalPath, "", map[string]any{}, computer), 409, "APPROVALS_WAIT")
	// The code keeps working.
	if w := enterCode(a, computer, app.next(t, s)); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	activityExec(t, s, "UPDATE account_authenticators SET approvals_wait_until=?", utcTimestamp(time.Now().Add(-time.Second)))
	startApprovalForTest(t, a, heldSignIn(t, s, passwordSignIn(a)))
}

func TestNotMeStopsTheSignIn(t *testing.T) {
	a, s := testApp(t)
	phone, _ := bootstrapOwner(t, a)
	setUpAuthenticatorForTest(t, a, s, phone, ownerPassword)
	computer := heldSignIn(t, s, passwordSignIn(a))
	id := startApprovalForTest(t, a, computer)
	openApproval(t, a, phone, id)
	if w := apiRequest(a, "POST", mySignInsPath+id+"/stop", phone, map[string]any{}, nil); w.Code != 200 || responseData(t, w)["status"] != approvalStopped {
		t.Fatal(w.Code, w.Body.String())
	}
	if waitingCount(t, a, phone) != 0 {
		t.Fatal("still waiting")
	}
	expectApproval(t, a, computer, approvalStopped)
	expectCode(t, apiRequest(a, "POST", approvalPath, "", map[string]any{}, heldSignIn(t, s, passwordSignIn(a))), 409, "APPROVALS_WAIT")
}

func TestApprovalRunsOutAndStartsAgain(t *testing.T) {
	a, s := testApp(t)
	phone, _ := bootstrapOwner(t, a)
	setUpAuthenticatorForTest(t, a, s, phone, ownerPassword)
	computer := heldSignIn(t, s, passwordSignIn(a))
	id := startApprovalForTest(t, a, computer)
	openApproval(t, a, phone, id)
	number := expectApproval(t, a, computer, approvalOpened)["number"]
	activityExec(t, s, "UPDATE sign_in_approvals SET expires_at=?", utcTimestamp(time.Now().Add(-time.Second)))
	expectApproval(t, a, computer, approvalExpired)
	expectCode(t, pick(a, phone, id, number), 404, "APPROVAL_ENDED")
	expectCode(t, apiRequest(a, "POST", mySignInsPath+id+"/open", phone, map[string]any{}, nil), 404, "APPROVAL_ENDED")
	if again := startApprovalForTest(t, a, computer); again == id {
		t.Fatal("the same request came back")
	}
	expectApproval(t, a, computer, approvalWaiting)
	// Someone with the password can only have a few requests waiting.
	for range approvalsAtOnce - 1 {
		startApprovalForTest(t, a, heldSignIn(t, s, passwordSignIn(a)))
	}
	expectCode(t, apiRequest(a, "POST", approvalPath, "", map[string]any{}, heldSignIn(t, s, passwordSignIn(a))), 409, "APPROVALS_WAIT")
}

func TestApprovalBelongsToItsAccount(t *testing.T) {
	a, s, owner, administrator, _ := roleReadFixture(t)
	setUpAuthenticatorForTest(t, a, s, owner, ownerPassword)
	id := startApprovalForTest(t, a, heldSignIn(t, s, passwordSignIn(a)))
	expectCode(t, apiRequest(a, "POST", mySignInsPath+id+"/open", administrator, map[string]any{}, nil), 403, "APPROVAL_OTHER_ACCOUNT")
	for _, answer := range []string{"approve", "stop"} {
		body := map[string]any{}
		if answer == "approve" {
			body["number"] = 10
		}
		if w := apiRequest(a, "POST", mySignInsPath+id+"/"+answer, administrator, body, nil); w.Code != 403 {
			t.Fatal(answer, w.Code, w.Body.String())
		}
	}
	if waitingCount(t, a, administrator) != 0 {
		t.Fatal("shown to someone else")
	}
	p, err := s.Authenticate(t.Context(), administrator)
	if err != nil {
		t.Fatal(err)
	}
	me, err := s.Authenticate(t.Context(), owner)
	if err != nil {
		t.Fatal(err)
	}
	if a.hub.canSubscribe(t.Context(), p, approvalChannel(me.UUID)) || !a.hub.canSubscribe(t.Context(), me, approvalChannel(me.UUID)) {
		t.Fatal("live channel")
	}
}

func TestApprovedSignInIsCheckedAgain(t *testing.T) {
	a, s := testApp(t)
	phone, _ := bootstrapOwner(t, a)
	setUpAuthenticatorForTest(t, a, s, phone, ownerPassword)
	computer := heldSignIn(t, s, passwordSignIn(a))
	id := startApprovalForTest(t, a, computer)
	openApproval(t, a, phone, id)
	number := expectApproval(t, a, computer, approvalOpened)["number"]
	if w := pick(a, phone, id, number); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	// Signing out everywhere also ends sign-ins that were just approved.
	if w := apiRequest(a, "POST", "/api/account/sessions/sign-out-others", phone, map[string]any{}, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	expectCode(t, checkApproval(a, computer), 401, "CODE_CHECK_ENDED")
}

func TestSamePublicNetwork(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"203.0.113.7", "203.0.113.7", true}, {"203.0.113.7", "203.0.113.8", false}, {"172.18.0.1", "172.18.0.1", false}, {"::ffff:192.168.1.4", "::ffff:192.168.1.4", false}, {"127.0.0.1", "127.0.0.1", false}, {"", "", false}, {"2001:db8::1", "2001:db8::1", true}} {
		if samePublicNetwork(c.a, c.b) != c.want {
			t.Error(c)
		}
	}
}

func TestPhoneReach(t *testing.T) {
	a, _, owner, _, _ := roleReadFixture(t)
	const path = "/api/settings/network/phone-test"
	w := apiRequest(a, "POST", path, owner, map[string]any{}, nil)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	id := responseData(t, w)["id"].(string)
	reached := func() any {
		w := apiRequest(a, "GET", path+"/"+id, owner, nil, nil)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		return responseData(t, w)["reached_at"]
	}
	if reached() != nil {
		t.Fatal("reached already")
	}
	if w := apiRequest(a, "GET", path+"/"+id, "", nil, nil); w.Code != 401 {
		t.Fatal(w.Code)
	}
	expectCode(t, apiRequest(a, "POST", "/api/auth/phone-test/"+newUUID(), "", map[string]any{}, nil), 404, "TEST_ENDED")
	if w := apiRequest(a, "POST", "/api/auth/phone-test/"+id, "", map[string]any{}, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if reached() == nil {
		t.Fatal("not reached")
	}
	var tests phoneReachTests
	now := time.Now()
	first := tests.start(now)
	for range phoneReachLimit {
		tests.start(now.Add(time.Second))
	}
	if _, ok := tests.read(first, now, false); ok || len(tests.tests) != phoneReachLimit {
		t.Fatal("the oldest was kept")
	}
}
