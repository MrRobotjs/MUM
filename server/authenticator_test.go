package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const authenticatorPath = "/api/account/authenticator"

// The test values of RFC 6238, cut to six digits.
func TestAuthenticatorCodesFollowTheStandard(t *testing.T) {
	secret := []byte("12345678901234567890")
	for unix, want := range map[int64]string{59: "287082", 1111111109: "081804", 1111111111: "050471", 1234567890: "005924", 2000000000: "279037", 20000000000: "353130"} {
		if got := authenticatorCode(secret, unix/authenticatorStep); got != want {
			t.Error(unix, got, want)
		}
	}
	now := time.Unix(1111111111, 0)
	step := now.Unix() / authenticatorStep
	for offset, accepted := range map[int64]bool{-2: false, -1: true, 0: true, 1: true, 2: false} {
		found, ok := matchAuthenticatorCode(secret, authenticatorCode(secret, step+offset), 0, now)
		if ok != accepted || (ok && found != step+offset) {
			t.Error("step", offset, found, ok)
		}
	}
	if _, ok := matchAuthenticatorCode(secret, authenticatorCode(secret, step), step, now); ok {
		t.Error("a used code was accepted again")
	}
}

func TestAuthenticatorAddress(t *testing.T) {
	got := authenticatorAddress("My: App", "jo hn&x", []byte("12345678901234567890"))
	if got != "otpauth://totp/My%20%20App:jo%20hn&x?secret=GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ&issuer=My%20%20App" && got != "otpauth://totp/My%20%20App:jo%20hn%26x?secret=GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ&issuer=My%20%20App" {
		t.Fatal(got)
	}
}

// testAuthenticator is an authenticator app: it makes codes nobody used yet.
type testAuthenticator struct {
	secret   []byte
	step     int64
	recovery []string
}

// next is a code that was not used before. MUM takes the codes of three steps,
// so earlier use is forgotten when a test needs more of them.
func (p *testAuthenticator) next(t *testing.T, s *Store) string {
	t.Helper()
	now := time.Now().Unix() / authenticatorStep
	p.step = max(p.step+1, now)
	if p.step > now+1 {
		activityExec(t, s, "UPDATE account_authenticators SET last_step=0")
		p.step = now
	}
	return authenticatorCode(p.secret, p.step)
}

// wrong is a code none of the accepted steps has.
func (p *testAuthenticator) wrong() string {
	now := time.Now().Unix() / authenticatorStep
	for n := 0; ; n++ {
		code := strings.Repeat(strconv.Itoa(n%10), 5) + strconv.Itoa(n/10)
		taken := false
		for step := now - 2; step <= now+3; step++ {
			taken = taken || authenticatorCode(p.secret, step) == code
		}
		if !taken {
			return code
		}
	}
}

func setUpAuthenticatorForTest(t *testing.T, a *App, s *Store, token string, confirm map[string]any) *testAuthenticator {
	t.Helper()
	w := apiRequest(a, "POST", authenticatorPath+"/set-up", token, confirm, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	data := responseData(t, w)
	if !strings.Contains(data["address"].(string), "secret="+data["secret"].(string)) {
		t.Fatal(data)
	}
	secret, err := authenticatorEncoding.DecodeString(data["secret"].(string))
	if err != nil || len(secret) != authenticatorSecretSize {
		t.Fatal(err, len(secret))
	}
	p := &testAuthenticator{secret: secret}
	w = apiRequest(a, "POST", authenticatorPath+"/turn-on", token, map[string]any{"code": p.next(t, s)}, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, code := range responseData(t, w)["recovery_codes"].([]any) {
		p.recovery = append(p.recovery, code.(string))
	}
	if len(p.recovery) != recoveryCodeCount {
		t.Fatal(p.recovery)
	}
	return p
}

var ownerPassword = map[string]any{"current_password": "a-strong-new-password"}

func passwordSignIn(a *App) *httptest.ResponseRecorder {
	return apiRequest(a, "POST", "/api/auth/login", "", map[string]any{"username": "owner", "password": "a-strong-new-password", "remember": true}, nil)
}

// heldSignIn checks that a sign-in waits for a code and gave nothing away, and
// returns the cookie the code goes with.
func heldSignIn(t *testing.T, s *Store, w *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	data := responseData(t, w)
	if data["code_required"] != true || data["access_token"] != nil || data["user"] != nil || data["code_expires_at"] == nil {
		t.Fatal("not held", w.Body.String())
	}
	return codeCookie(t, w.Result().Cookies())
}

func codeCookie(t *testing.T, cookies []*http.Cookie) *http.Cookie {
	t.Helper()
	var found *http.Cookie
	for _, c := range cookies {
		if c.Name == "mum_refresh" {
			t.Fatal("a held sign-in set the refresh cookie")
		}
		if c.Name == codeCheckCookie {
			found = c
		}
	}
	if found == nil || !found.HttpOnly || found.SameSite != http.SameSiteStrictMode || found.Path != "/api/auth/code" || found.MaxAge != 600 {
		t.Fatal("code cookie", found)
	}
	return found
}

func enterCode(a *App, cookie *http.Cookie, code string) *httptest.ResponseRecorder {
	return apiRequest(a, "POST", "/api/auth/code", "", map[string]any{"code": code}, cookie)
}

func expectCode(t *testing.T, w *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if w.Code != status || errorCode(t, w.Body.String()) != code {
		t.Fatalf("got %d %s, want %d %s", w.Code, w.Body.String(), status, code)
	}
}

func TestAuthenticatorSetUpAndSignIn(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	other := responseData(t, passwordSignIn(a))["access_token"].(string)
	expectCode(t, apiRequest(a, "POST", authenticatorPath+"/set-up", token, map[string]any{"current_password": "not-the-right-password"}, nil), 403, "CURRENT_PASSWORD_INVALID")
	expectCode(t, apiRequest(a, "POST", authenticatorPath+"/set-up", token, map[string]any{}, nil), 403, "CURRENT_PASSWORD_INVALID")
	expectCode(t, apiRequest(a, "POST", authenticatorPath+"/turn-on", token, map[string]any{"code": "123456"}, nil), 409, "AUTHENTICATOR_SETUP_ENDED")
	expectCode(t, apiRequest(a, "POST", authenticatorPath+"/turn-off", token, map[string]any{"code": "123456"}, nil), 409, "AUTHENTICATOR_OFF")

	// Starting a setup changes nothing yet, and only the session that started
	// it can finish it.
	w := apiRequest(a, "POST", authenticatorPath+"/set-up", token, ownerPassword, nil)
	secret, _ := authenticatorEncoding.DecodeString(responseData(t, w)["secret"].(string))
	code := authenticatorCode(secret, time.Now().Unix()/authenticatorStep)
	expectCode(t, apiRequest(a, "POST", authenticatorPath+"/turn-on", other, map[string]any{"code": code}, nil), 409, "AUTHENTICATOR_SETUP_ENDED")
	if data := responseData(t, passwordSignIn(a)); data["access_token"] == nil {
		t.Fatal("an unfinished setup asks for codes", data)
	}

	p := setUpAuthenticatorForTest(t, a, s, token, ownerPassword)
	if w := apiRequest(a, "GET", "/api/auth/session", other, nil, nil); w.Code != 401 {
		t.Fatal("another device stayed signed in", w.Code)
	}
	if w := apiRequest(a, "GET", "/api/auth/session", token, nil, nil); w.Code != 200 {
		t.Fatal("the device that set it up was signed out", w.Code)
	}
	expectCode(t, apiRequest(a, "POST", authenticatorPath+"/set-up", token, ownerPassword, nil), 409, "AUTHENTICATOR_ON")
	state := responseData(t, apiRequest(a, "GET", authenticatorPath, token, nil, nil))
	if state["enabled"] != true || state["recovery_codes_left"] != 10.0 || state["enabled_at"] == nil {
		t.Fatal(state)
	}
	if len(notices(t, a, token, noticeAuthenticatorOn)) != 1 {
		t.Fatal("no notice")
	}

	sessions := countRows(t, s, "SELECT count(*) FROM app_sessions")
	cookie := heldSignIn(t, s, passwordSignIn(a))
	if countRows(t, s, "SELECT count(*) FROM app_sessions") != sessions {
		t.Fatal("a session exists before the code")
	}
	// What the browser holds is no session and no refresh key.
	if w := apiRequest(a, "GET", "/api/auth/session", cookie.Value, nil, nil); w.Code != 401 {
		t.Fatal(w.Code)
	}
	if w := apiRequest(a, "POST", "/api/auth/refresh", "", nil, &http.Cookie{Name: "mum_refresh", Value: cookie.Value}); w.Code != 401 {
		t.Fatal(w.Code)
	}
	good := p.next(t, s)
	expectCode(t, enterCode(a, nil, good), 401, "CODE_CHECK_ENDED")
	expectCode(t, enterCode(a, &http.Cookie{Name: codeCheckCookie, Value: strings.Repeat("A", 43)}, good), 401, "CODE_CHECK_ENDED")
	expectCode(t, enterCode(a, cookie, p.wrong()), 403, "CODE_INVALID")
	w = enterCode(a, cookie, good)
	if w.Code != 200 || len(responseData(t, w)["access_token"].(string)) != 43 {
		t.Fatal(w.Code, w.Body.String())
	}
	refresh, cleared := false, false
	for _, c := range w.Result().Cookies() {
		refresh = refresh || c.Name == "mum_refresh" && c.MaxAge > 0
		cleared = cleared || c.Name == codeCheckCookie && c.MaxAge < 0
	}
	if !refresh || !cleared {
		t.Fatal(w.Result().Cookies())
	}
	if countRows(t, s, "SELECT count(*) FROM app_sessions WHERE remember_device=1") == 0 {
		t.Fatal("staying signed in was forgotten")
	}
	// The held sign-in and the code are both used up.
	expectCode(t, enterCode(a, cookie, good), 401, "CODE_CHECK_ENDED")
	cookie = heldSignIn(t, s, passwordSignIn(a))
	expectCode(t, enterCode(a, cookie, good), 403, "CODE_INVALID")
}

func TestRecoveryCodesWorkOnce(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	p := setUpAuthenticatorForTest(t, a, s, token, ownerPassword)
	for _, code := range p.recovery {
		if countRows(t, s, "SELECT count(*) FROM account_recovery_codes WHERE code_hash LIKE '%'||?||'%'", strings.ReplaceAll(code, "-", "")) != 0 {
			t.Fatal("recovery code stored readable")
		}
	}
	typed := " " + strings.ToUpper(strings.ReplaceAll(p.recovery[0], "-", " "))
	if w := enterCode(a, heldSignIn(t, s, passwordSignIn(a)), typed); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	expectCode(t, enterCode(a, heldSignIn(t, s, passwordSignIn(a)), p.recovery[0]), 403, "CODE_INVALID")
	if len(notices(t, a, token, noticeRecoveryCodeUsed)) != 1 {
		t.Fatal("no notice about the used code")
	}
	expectCode(t, apiRequest(a, "POST", authenticatorPath+"/recovery-codes", token, map[string]any{"code": p.wrong()}, nil), 403, "CODE_INVALID")
	w := apiRequest(a, "POST", authenticatorPath+"/recovery-codes", token, map[string]any{"code": p.next(t, s)}, nil)
	if w.Code != 200 || len(responseData(t, w)["recovery_codes"].([]any)) != 10 {
		t.Fatal(w.Code, w.Body.String())
	}
	fresh := responseData(t, w)["recovery_codes"].([]any)[0].(string)
	expectCode(t, enterCode(a, heldSignIn(t, s, passwordSignIn(a)), p.recovery[1]), 403, "CODE_INVALID")
	// A recovery code turns it off too, for a lost phone.
	if w := apiRequest(a, "POST", authenticatorPath+"/turn-off", token, map[string]any{"code": fresh}, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if responseData(t, passwordSignIn(a))["access_token"] == nil || countRows(t, s, "SELECT count(*) FROM account_recovery_codes") != 0 {
		t.Fatal("still on")
	}
}

func TestWrongCodesWait(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	p := setUpAuthenticatorForTest(t, a, s, token, ownerPassword)
	wrong := p.wrong()
	// Starting over, or guessing from inside a session, counts on.
	for range 2 {
		expectCode(t, enterCode(a, heldSignIn(t, s, passwordSignIn(a)), wrong), 403, "CODE_INVALID")
		expectCode(t, apiRequest(a, "POST", authenticatorPath+"/turn-off", token, map[string]any{"code": wrong}, nil), 403, "CODE_INVALID")
	}
	cookie := heldSignIn(t, s, passwordSignIn(a))
	w := enterCode(a, cookie, wrong)
	expectCode(t, w, 429, "CODES_WAITING")
	if seconds, _ := strconv.Atoi(w.Header().Get("Retry-After")); seconds < 890 || seconds > 900 {
		t.Fatal(w.Header().Get("Retry-After"))
	}
	if len(notices(t, a, token, noticeWrongCodes)) != 1 {
		t.Fatal("no notice about the wrong codes")
	}
	// Right codes and recovery codes wait as well, and signing out other
	// devices doesn't reset anything.
	if w := apiRequest(a, "POST", "/api/account/sessions/sign-out-others", token, map[string]any{}, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	expectCode(t, enterCode(a, cookie, p.next(t, s)), 401, "CODE_CHECK_ENDED")
	cookie = heldSignIn(t, s, passwordSignIn(a))
	expectCode(t, enterCode(a, cookie, p.next(t, s)), 429, "CODES_WAITING")
	expectCode(t, enterCode(a, cookie, p.recovery[0]), 429, "CODES_WAITING")

	// Each further five wrong codes wait twice as long, up to a day.
	for i, hours := range []float64{0.5, 1, 2, 4, 8, 16, 24, 24} {
		activityExec(t, s, "UPDATE account_authenticators SET locked_until=NULL,wrong_codes=?", (i+2)*5-1)
		w := enterCode(a, cookie, wrong)
		expectCode(t, w, 429, "CODES_WAITING")
		if seconds, _ := strconv.Atoi(w.Header().Get("Retry-After")); float64(seconds) > hours*3600 || float64(seconds) < hours*3600-10 {
			t.Fatal(i, seconds, hours)
		}
	}
	activityExec(t, s, "UPDATE account_authenticators SET locked_until='2020-01-01T00:00:00.000000000Z'")
	if w := enterCode(a, cookie, p.next(t, s)); w.Code != 200 || countRows(t, s, "SELECT wrong_codes FROM account_authenticators") != 0 {
		t.Fatal(w.Code, w.Body.String())
	}
}

// A held sign-in ends with its time, the account and its way of signing in.
func TestHeldSignInIsCheckedAgain(t *testing.T) {
	f := newServiceLoginFixture(t)
	account := seedExternalService(t, f.s, f.server, aliceJellyfinID)
	token := responseData(t, serviceSignIn(f.a, f.server, "alice", serviceFixturePassword))["access_token"].(string)
	alice, _ := f.s.Authenticate(t.Context(), token)

	// Without a MUM password, a sign-in within five minutes is enough.
	if state := responseData(t, apiRequest(f.a, "GET", authenticatorPath, token, nil, nil)); state["confirm_with"] != confirmNothingMore {
		t.Fatal(state)
	}
	activityExec(t, f.s, "UPDATE app_sessions SET created_at='2020-01-01T00:00:00.000000000Z'")
	if state := responseData(t, apiRequest(f.a, "GET", authenticatorPath, token, nil, nil)); state["confirm_with"] != confirmWithSignIn {
		t.Fatal(state)
	}
	expectCode(t, apiRequest(f.a, "POST", authenticatorPath+"/set-up", token, map[string]any{}, nil), 403, "VERIFICATION_REQUIRED")
	// Someone else's media server login doesn't confirm this account.
	bob := seedExternalService(t, f.s, f.server, "b0b")
	expectCode(t, apiRequest(f.a, "POST", authenticatorPath+"/set-up", token, map[string]any{"verification": map[string]any{"server_id": f.server, "username": "bob", "password": serviceFixturePassword}}, nil), 403, "VERIFICATION_REQUIRED")
	if countRows(t, f.s, "SELECT count(*) FROM service_links WHERE service_uuid=?", bob) != 0 {
		t.Fatal("confirming linked an account")
	}
	p := setUpAuthenticatorForTest(t, f.a, f.s, token, map[string]any{"verification": map[string]any{"server_id": f.server, "username": "alice", "password": serviceFixturePassword}})

	hold := func() *http.Cookie {
		activityExec(t, f.s, "DELETE FROM service_login_attempts")
		return heldSignIn(t, f.s, serviceSignIn(f.a, f.server, "alice", serviceFixturePassword))
	}
	audits := countRows(t, f.s, "SELECT count(*) FROM audit_events WHERE action='auth.login.service'")
	cookie := hold()
	if countRows(t, f.s, "SELECT count(*) FROM audit_events WHERE action='auth.login.service'") != audits {
		t.Fatal("recorded as signed in before the code")
	}
	activityExec(t, f.s, "UPDATE sign_in_code_checks SET expires_at='2020-01-01T00:00:00.000000000Z'")
	expectCode(t, enterCode(f.a, cookie, p.next(t, f.s)), 401, "CODE_CHECK_ENDED")

	cookie = hold()
	if w := enterCode(f.a, cookie, p.next(t, f.s)); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if countRows(t, f.s, "SELECT count(*) FROM audit_events WHERE action='auth.login.service'") != audits+1 ||
		countRows(t, f.s, "SELECT count(*) FROM app_sessions WHERE user_uuid=? AND sign_in_origin='service' AND via_service_uuid=?", alice.UUID, account) != 2 {
		t.Fatal("the session lost how it was signed in")
	}

	cookie = hold()
	setSignInSwitches(t, f.s, false, false)
	expectCode(t, enterCode(f.a, cookie, p.next(t, f.s)), 401, "CODE_CHECK_ENDED")
	setSignInSwitches(t, f.s, true, false)
	cookie = hold()
	activityExec(t, f.s, "UPDATE user_accounts SET is_active=0 WHERE uuid=?", alice.UUID)
	expectCode(t, enterCode(f.a, cookie, p.next(t, f.s)), 401, "CODE_CHECK_ENDED")
}

func TestPlexSignInWaitsForTheCode(t *testing.T) {
	a, s, owner, _ := plexLoginFixture(t, "")
	token, member := plexMemberToken(t, a, s, owner)
	_, share := plexShareServer(t, s, "Plex", "2")
	activityExec(t, s, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'owner',?)", member, share, utcTimestamp(time.Now()))
	p := setUpAuthenticatorForTest(t, a, s, token, map[string]any{"current_password": "a-strong-member-password"})
	id, cookie := startPlexLoginForTest(t, a, true)
	w := apiRequest(a, "POST", "/api/auth/plex/"+id+"/poll", "", map[string]any{}, cookie)
	held := heldSignIn(t, s, w)
	if data := responseData(t, w); data["status"] != "code_required" || data["id"] != id {
		t.Fatal(data)
	}
	if countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='auth.login.plex'") != 0 {
		t.Fatal("recorded before the code")
	}
	if w := enterCode(a, held, p.next(t, s)); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='auth.login.plex'") != 1 {
		t.Fatal("not recorded")
	}
}

func TestQuickConnectWaitsForTheCode(t *testing.T) {
	f := newQuickConnectFixture(t)
	f.up.approved.Store(true)
	id, cookie, _ := startQuickConnectForTest(t, f.a, f.server)
	token := responseData(t, pollQuickConnectNow(f.a, id, cookie))["access_token"].(string)
	p := setUpAuthenticatorForTest(t, f.a, f.s, token, map[string]any{})
	id, cookie, _ = startQuickConnectForTest(t, f.a, f.server)
	w := pollQuickConnectNow(f.a, id, cookie)
	held := heldSignIn(t, f.s, w)
	if responseData(t, w)["status"] != "code_required" {
		t.Fatal(w.Body.String())
	}
	if w := pollQuickConnectNow(f.a, id, cookie); w.Code != 403 {
		t.Fatal("finished attempt replayed", w.Code)
	}
	if w := enterCode(f.a, held, p.next(t, f.s)); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestDiscordSignInWaitsForTheCode(t *testing.T) {
	a, s, _, _, member, token := discordSignInApp(t, true, false)
	discordRoundTrip(t, a, "/api/account/discord", token, "good-code")
	if discordLinked(t, s, member) == "" {
		t.Fatal("not linked")
	}
	activityExec(t, s, "UPDATE user_accounts SET password_hash=NULL WHERE uuid=?", member)
	p := setUpAuthenticatorForTest(t, a, s, token, map[string]any{})
	where, cookies := discordRoundTrip(t, a, "/api/auth/discord", "", "good-code")
	if !strings.Contains(where, "code_required") {
		t.Fatal(where)
	}
	held := codeCookie(t, cookies)
	if countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='auth.discord_sign_in'") != 0 {
		t.Fatal("recorded before the code")
	}
	if w := enterCode(a, held, p.next(t, s)); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestOwnerTurnsOffSomeonesAuthenticator(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	member, id := requestMember(t, a, s, owner, "june")
	admin, adminID := requestMember(t, a, s, owner, "administrator", "admin")
	path := "/api/users/" + id + "/authenticator"
	password := map[string]any{"current_owner_password": "a-strong-new-password"}
	expectCode(t, apiRequest(a, "POST", path+"/turn-off", owner, password, nil), 409, "AUTHENTICATOR_OFF")
	hash, err := hashPassword("a-strong-member-password")
	if err != nil {
		t.Fatal(err)
	}
	activityExec(t, s, "UPDATE user_accounts SET password_hash=? WHERE uuid IN (?,?)", hash, id, adminID)
	setUpAuthenticatorForTest(t, a, s, member, map[string]any{"current_password": "a-strong-member-password"})
	if data := responseData(t, apiRequest(a, "GET", path, owner, nil, nil)); data["enabled"] != true || data["enabled_at"] == nil || len(data) != 2 {
		t.Fatal(data)
	}
	// Only the owner, never an administrator, and never for themselves here.
	if w := apiRequest(a, "GET", path, admin, nil, nil); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if w := apiRequest(a, "POST", path+"/turn-off", admin, map[string]any{"current_owner_password": "a-strong-member-password"}, nil); w.Code != 403 {
		t.Fatal(w.Code)
	}
	self, _ := s.Authenticate(t.Context(), owner)
	if w := apiRequest(a, "POST", "/api/users/"+self.UUID+"/authenticator/turn-off", owner, password, nil); w.Code != 403 {
		t.Fatal(w.Code)
	}
	expectCode(t, apiRequest(a, "POST", path+"/turn-off", owner, map[string]any{"current_owner_password": "not-the-right-password"}, nil), 403, "CURRENT_PASSWORD_INVALID")
	if w := apiRequest(a, "POST", path+"/turn-off", owner, password, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := apiRequest(a, "GET", "/api/auth/session", member, nil, nil); w.Code != 401 {
		t.Fatal("still signed in", w.Code)
	}
	session, err := s.issueSession(t.Context(), id, false)
	if err != nil || session.Access == "" {
		t.Fatal("still asked for a code", err)
	}
	if len(notices(t, a, session.Access, noticeAuthenticatorRemoved)) != 1 {
		t.Fatal("not told")
	}
}

func TestOwnerRecoveryTurnsOffTheAuthenticator(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	setUpAuthenticatorForTest(t, a, s, owner, ownerPassword)
	expected, err := ownerRecoverySnapshot(t.Context(), s)
	if err != nil {
		t.Fatal(err)
	}
	hash, _ := hashPassword("recovered-owner-fixture-password")
	if err := commitOwnerRecovery(t.Context(), s, expected, hash); err != nil {
		t.Fatal(err)
	}
	w := apiRequest(a, "POST", "/api/auth/login", "", map[string]any{"username": "owner", "password": "recovered-owner-fixture-password"}, nil)
	if w.Code != 200 || responseData(t, w)["access_token"] == nil {
		t.Fatal(w.Code, w.Body.String())
	}
}

// Without the key nobody gets past the code, and no new key hides the loss.
func TestLostAuthenticatorKeyLetsNobodyIn(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	p := setUpAuthenticatorForTest(t, a, s, owner, ownerPassword)
	path := filepath.Join(s.dataDir, "authenticator.key")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	cookie := heldSignIn(t, s, passwordSignIn(a))
	expectCode(t, enterCode(a, cookie, p.next(t, s)), 503, "AUTHENTICATOR_KEY_MISSING")
	expectCode(t, enterCode(a, cookie, p.recovery[0]), 503, "AUTHENTICATOR_KEY_MISSING")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("the lost key was replaced")
	}
	if err := os.WriteFile(path, []byte(strings.Repeat("x", 32)), 0600); err != nil {
		t.Fatal(err)
	}
	expectCode(t, enterCode(a, cookie, p.next(t, s)), 503, "AUTHENTICATOR_KEY_MISSING")
}

// The new kinds of notice keep earlier notices with everything about them.
func TestAuthenticatorMigrationKeepsNotices(t *testing.T) {
	s := storeBefore(t, "128", `
INSERT INTO identities(uuid,kind) VALUES('owner-1','owner');
INSERT INTO user_accounts(uuid,kind,local_username,password_hash,created_at,updated_at) VALUES('owner-1','owner','owner','h','2026','2026');
INSERT INTO admin_notifications(id,notification_type,audience,recipient_uuid,subject_uuid,occurred_at) VALUES(41,'ADMIN_ACCESS_STARTED','recipient','owner-1','owner-1','2026-12-01T00:00:00Z');
INSERT INTO admin_notification_receipts(notification_id,user_uuid,is_read) VALUES(41,'owner-1',1);
`)
	if countRows(t, s, "SELECT count(*) FROM admin_notifications WHERE id=41 AND recipient_uuid='owner-1' AND occurred_at='2026-12-01T00:00:00Z'") != 1 ||
		countRows(t, s, "SELECT count(*) FROM admin_notification_receipts WHERE notification_id=41 AND is_read=1") != 1 {
		t.Fatal("a notice was lost")
	}
	activityExec(t, s, "INSERT INTO admin_notifications(notification_type,audience,recipient_uuid) VALUES('AUTHENTICATOR_ON','recipient','owner-1')")
	if err := s.CheckIntegrity(t.Context()); err != nil {
		t.Fatal(err)
	}
}
