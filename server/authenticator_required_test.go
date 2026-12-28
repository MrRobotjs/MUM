package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const signInSettingsPath = "/api/settings/sign-in"

func requireAuthenticator(t *testing.T, s *Store, choice string) {
	t.Helper()
	activityExec(t, s, "INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", authenticatorRequiredSetting, choice)
}

// firstCode is the code an app shows for the secret of a setup.
func firstCode(t *testing.T, setup map[string]any) string {
	t.Helper()
	secret, err := authenticatorEncoding.DecodeString(setup["secret"].(string))
	if err != nil {
		t.Fatal(err)
	}
	return authenticatorCode(secret, time.Now().Unix()/authenticatorStep)
}

func requireFor(choice string) map[string]any {
	return map[string]any{"service_sign_in": false, "service_sign_in_admins": false, "authenticator_required_for": choice}
}

func TestRequiringAnAuthenticatorNeedsYourOwn(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	settings := responseData(t, apiRequest(a, "GET", signInSettingsPath, owner, nil, nil))
	if settings["authenticator_required_for"] != requiredForNobody || settings["own_authenticator"] != false {
		t.Fatal(settings)
	}
	expectCode(t, apiRequest(a, "PUT", signInSettingsPath, owner, requireFor(requiredForAdministrators), nil), 409, "AUTHENTICATOR_NEEDED")
	expectCode(t, apiRequest(a, "PUT", signInSettingsPath, owner, requireFor("somebody"), nil), 400, "INVALID_SETTINGS")
	setUpAuthenticatorForTest(t, a, s, owner, ownerPassword)
	settings = responseData(t, apiRequest(a, "PUT", signInSettingsPath, owner, requireFor(requiredForAdministrators), nil))
	if settings["authenticator_required_for"] != requiredForAdministrators || settings["own_authenticator"] != true {
		t.Fatal(settings)
	}
	// Leaving it out keeps it.
	settings = responseData(t, apiRequest(a, "PUT", signInSettingsPath, owner, map[string]any{"service_sign_in": true, "service_sign_in_admins": false}, nil))
	if settings["authenticator_required_for"] != requiredForAdministrators || settings["service_sign_in"] != true {
		t.Fatal(settings)
	}
	if countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='settings.sign_in.save' AND json_extract(details,'$.authenticator_required_for')='administrators'") != 2 {
		t.Fatal("not recorded")
	}
	// Turning the requirement off needs nothing more.
	activityExec(t, s, "DELETE FROM account_authenticators")
	if w := apiRequest(a, "PUT", signInSettingsPath, owner, requireFor(requiredForNobody), nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestWhoHasToUseAnAuthenticator(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	self, _ := s.Authenticate(t.Context(), owner)
	_, admin := requestMember(t, a, s, owner, "admin", "admin")
	_, helper := requestMember(t, a, s, owner, "helper", "view_users")
	_, asker := requestMember(t, a, s, owner, "asker", "request_movies")
	activityExec(t, s, "INSERT OR IGNORE INTO everyone_permissions(permission_id) VALUES('request_movies')")
	people := []string{self.UUID, admin, helper, asker}
	for choice, want := range map[string][]bool{
		requiredForNobody:         {false, false, false, false},
		requiredForAdministrators: {true, true, false, false},
		requiredForAdminRoles:     {true, true, true, false},
		requiredForEveryone:       {true, true, true, true},
	} {
		requireAuthenticator(t, s, choice)
		for i, user := range people {
			if got, err := authenticatorRequired(t.Context(), s.reader, user); err != nil || got != want[i] {
				t.Errorf("%s for person %d: %v %v", choice, i, got, err)
			}
		}
	}
	// With one that manages MUM, @everyone counts as an admin role.
	activityExec(t, s, "INSERT INTO everyone_permissions(permission_id) VALUES('review_requests')")
	requireAuthenticator(t, s, requiredForAdminRoles)
	if got, err := authenticatorRequired(t.Context(), s.reader, asker); err != nil || !got {
		t.Fatal(got, err)
	}
	activityExec(t, s, "DELETE FROM everyone_permissions WHERE permission_id='review_requests'")
	missing := func() map[string]any {
		return responseData(t, apiRequest(a, "GET", signInSettingsPath, owner, nil, nil))["authenticators_missing"].(map[string]any)
	}
	if v := missing(); v["administrators"] != 2.0 || v["admin_roles"] != 3.0 || v["everyone"] != 4.0 {
		t.Fatal(v)
	}
	setUpAuthenticatorForTest(t, a, s, owner, ownerPassword)
	activityExec(t, s, "UPDATE user_accounts SET is_active=0 WHERE uuid=?", asker)
	if v := missing(); v["administrators"] != 1.0 || v["admin_roles"] != 2.0 || v["everyone"] != 2.0 {
		t.Fatal(v)
	}
}

func TestSetUpAtSignIn(t *testing.T) {
	a, s := testApp(t)
	before, _ := bootstrapOwner(t, a)
	requireAuthenticator(t, s, requiredForEveryone)
	// Signed-in devices stay signed in, and are told.
	if w := apiRequest(a, "GET", "/api/auth/session", before, nil, nil); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if data := responseData(t, apiRequest(a, "GET", authenticatorPath, before, nil, nil)); data["required"] != true || data["enabled"] != false {
		t.Fatal(data)
	}
	w := passwordSignIn(a)
	held := heldSignIn(t, s, w)
	if responseData(t, w)["set_up_required"] != true {
		t.Fatal(w.Body.String())
	}
	// Nothing but the setup finishes it.
	expectCode(t, enterCode(a, held, "123456"), 401, "CODE_CHECK_ENDED")
	expectCode(t, apiRequest(a, "POST", "/api/auth/code/approval", "", map[string]any{}, held), 401, "CODE_CHECK_ENDED")
	for _, path := range []string{"/api/auth/code/set-up", "/api/auth/code/set-up/turn-on"} {
		body := map[string]any{}
		if strings.HasSuffix(path, "on") {
			body["code"] = "123456"
		}
		expectCode(t, apiRequest(a, "POST", path, "", body, nil), 401, "CODE_CHECK_ENDED")
		expectCode(t, apiRequest(a, "POST", path, "", body, &http.Cookie{Name: codeCheckCookie, Value: randomToken()}), 401, "CODE_CHECK_ENDED")
	}
	setUp := func() map[string]any {
		return responseData(t, apiRequest(a, "POST", "/api/auth/code/set-up", "", map[string]any{}, held))
	}
	turnOn := func(code string) (int, string) {
		w := apiRequest(a, "POST", "/api/auth/code/set-up/turn-on", "", map[string]any{"code": code}, held)
		return w.Code, w.Body.String()
	}
	first := setUp()
	if second := setUp(); second["secret"] != first["secret"] || first["expires_at"] == nil {
		t.Fatal("another key", first, second)
	}
	if countRows(t, s, "SELECT count(*) FROM sign_in_code_checks WHERE instr(set_up_secret,?)>0", first["secret"]) != 0 {
		t.Fatal("the key is readable")
	}
	wrong := (&testAuthenticator{secret: mustSecret(t, first)}).wrong()
	if status, body := turnOn(wrong); status != 403 || !strings.Contains(body, "CODE_INVALID") {
		t.Fatal(status, body)
	}
	w = apiRequest(a, "POST", "/api/auth/code/set-up/turn-on", "", map[string]any{"code": firstCode(t, first)}, held)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	data := responseData(t, w)
	if len(data["recovery_codes"].([]any)) != recoveryCodeCount {
		t.Fatal(data)
	}
	var refresh bool
	for _, c := range w.Result().Cookies() {
		refresh = refresh || c.Name == "mum_refresh" && c.Value != ""
	}
	access := data["access_token"].(string)
	if !refresh || apiRequest(a, "GET", "/api/auth/session", access, nil, nil).Code != 200 {
		t.Fatal("not signed in")
	}
	// Like any setup it signs the other devices out, and this one can approve.
	if apiRequest(a, "GET", "/api/auth/session", before, nil, nil).Code != 401 {
		t.Fatal("another device stayed signed in")
	}
	if countRows(t, s, "SELECT count(*) FROM app_sessions WHERE passed_code=1") != 1 {
		t.Fatal("the session didn't count as one with a code")
	}
	if status, _ := turnOn(firstCode(t, first)); status != 401 {
		t.Fatal("used twice", status)
	}
	// From now on the code is asked.
	w = passwordSignIn(a)
	heldSignIn(t, s, w)
	if responseData(t, w)["set_up_required"] != nil {
		t.Fatal(w.Body.String())
	}
}

func mustSecret(t *testing.T, setup map[string]any) []byte {
	t.Helper()
	secret, err := authenticatorEncoding.DecodeString(setup["secret"].(string))
	if err != nil {
		t.Fatal(err)
	}
	return secret
}

// A sign-in that waits for a setup ends once the account has an authenticator
// app from elsewhere: nobody replaces it with only a password.
func TestSetUpAtSignInNeverReplacesAnAuthenticator(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	requireAuthenticator(t, s, requiredForEveryone)
	_, june := requestMember(t, a, s, owner, "june")
	password, err := hashPassword("a-strong-member-password")
	if err != nil {
		t.Fatal(err)
	}
	activityExec(t, s, "UPDATE user_accounts SET password_hash=? WHERE uuid=?", password, june)
	held := heldSignIn(t, s, apiRequest(a, "POST", "/api/auth/login", "", map[string]any{"username": "june", "password": "a-strong-member-password"}, nil))
	setup := responseData(t, apiRequest(a, "POST", "/api/auth/code/set-up", "", map[string]any{}, held))
	activityExec(t, s, "INSERT INTO account_authenticators(user_uuid,secret,enabled_at,last_step) SELECT user_uuid,set_up_secret,'2026-12-28T10:00:00Z',0 FROM sign_in_code_checks WHERE user_uuid=? AND set_up_secret IS NOT NULL", june)
	expectCode(t, apiRequest(a, "POST", "/api/auth/code/set-up", "", map[string]any{}, held), 401, "CODE_CHECK_ENDED")
	expectCode(t, apiRequest(a, "POST", "/api/auth/code/set-up/turn-on", "", map[string]any{"code": firstCode(t, setup)}, held), 401, "CODE_CHECK_ENDED")
	activityExec(t, s, "DELETE FROM account_authenticators")
	// An account that was turned off meanwhile gets no session either.
	activityExec(t, s, "UPDATE user_accounts SET is_active=0 WHERE uuid=?", june)
	expectCode(t, apiRequest(a, "POST", "/api/auth/code/set-up/turn-on", "", map[string]any{"code": firstCode(t, setup)}, held), 401, "CODE_CHECK_ENDED")
	if countRows(t, s, "SELECT count(*) FROM account_authenticators") != 0 {
		t.Fatal("turned on")
	}
}

func TestDiscordSignInAsksForTheSetup(t *testing.T) {
	a, s, _, _, member, token := discordSignInApp(t, true, false)
	discordRoundTrip(t, a, "/api/account/discord", token, "good-code")
	requireAuthenticator(t, s, requiredForEveryone)
	where, cookies := discordRoundTrip(t, a, "/api/auth/discord", "", "good-code")
	if !strings.Contains(where, "set_up_required") {
		t.Fatal(where)
	}
	expectCode(t, apiRequest(a, "POST", "/api/auth/code/set-up", "", map[string]any{}, codeCookie(t, cookies)), 403, "PASSWORD_NEEDED")
	// Without a MUM password the login is all there is to ask for.
	activityExec(t, s, "UPDATE user_accounts SET password_hash=NULL WHERE uuid=?", member)
	_, cookies = discordRoundTrip(t, a, "/api/auth/discord", "", "good-code")
	if w := apiRequest(a, "POST", "/api/auth/code/set-up", "", map[string]any{}, codeCookie(t, cookies)); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}

// Turning off a required authenticator app signs out, so it can't be used to
// go on without one.
func TestTurningOffARequiredAuthenticatorSignsOut(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	p := setUpAuthenticatorForTest(t, a, s, owner, ownerPassword)
	requireAuthenticator(t, s, requiredForAdministrators)
	data := responseData(t, apiRequest(a, "POST", authenticatorPath+"/turn-off", owner, map[string]any{"code": p.next(t, s)}, nil))
	if data["enabled"] != false || data["signed_out"] != true {
		t.Fatal(data)
	}
	if apiRequest(a, "GET", "/api/auth/session", owner, nil, nil).Code != 401 {
		t.Fatal("still signed in")
	}
	if w := passwordSignIn(a); responseData(t, w)["set_up_required"] != true {
		t.Fatal(w.Body.String())
	}
}

// A lost key would keep the owner out for good if an app were still required.
func TestOwnerRecoveryWithALostKeyRequiresNoAuthenticator(t *testing.T) {
	for _, lost := range []bool{false, true} {
		a, s := testApp(t)
		owner, _ := bootstrapOwner(t, a)
		setUpAuthenticatorForTest(t, a, s, owner, ownerPassword)
		requireAuthenticator(t, s, requiredForEveryone)
		if lost {
			if err := os.Remove(filepath.Join(s.dataDir, "authenticator.key")); err != nil {
				t.Fatal(err)
			}
		}
		expected, err := ownerRecoverySnapshot(t.Context(), s)
		if err != nil {
			t.Fatal(err)
		}
		hash, _ := hashPassword("recovered-owner-fixture-password")
		if err := commitOwnerRecovery(t.Context(), s, expected, hash); err != nil {
			t.Fatal(err)
		}
		data := responseData(t, apiRequest(a, "POST", "/api/auth/login", "", map[string]any{"username": "owner", "password": "recovered-owner-fixture-password"}, nil))
		if (data["access_token"] != nil) != lost || (data["set_up_required"] == true) == lost {
			t.Fatal(lost, data)
		}
	}
}

// Requiring one pauses what people without one may manage right away, and only
// that. Setting it up brings it back.
func TestRequiringAnAuthenticatorPausesAdminAccess(t *testing.T) {
	a, s := testApp(t)
	ownerToken, _ := bootstrapOwner(t, a)
	helperToken, helper := requestMember(t, a, s, ownerToken, "helper", "view_users", "request_movies")
	adminToken, admin := requestMember(t, a, s, ownerToken, "admin", "admin")
	see := func(token string) int { return apiRequest(a, "GET", "/api/users/"+helper, token, nil, nil).Code }
	state := func(user string) (paused, manages, asks bool) {
		t.Helper()
		p, err := loadPrincipal(t.Context(), s.reader, user)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"view_users", "administrator", "request_movies"} {
			if held, err := hasPermission(t.Context(), s.reader, user, name); err != nil || held != p.can(name) {
				t.Fatal("the two checks differ about", name, held, err)
			}
		}
		if !signsInAsStaff(p) {
			t.Fatal("a paused account signs in like someone without an admin role")
		}
		return p.AdminPaused, p.can("view_users"), p.can("request_movies")
	}
	for choice, want := range map[string][2]bool{requiredForNobody: {}, requiredForAdministrators: {false, true}, requiredForAdminRoles: {true, true}, requiredForEveryone: {true, true}} {
		requireAuthenticator(t, s, choice)
		if paused, manages, asks := state(helper); paused != want[0] || manages == want[0] || !asks {
			t.Error(choice, "helper", paused, manages, asks)
		}
		if paused, manages, _ := state(admin); paused != want[1] || manages == want[1] {
			t.Error(choice, "administrator", paused, manages)
		}
		if (see(helperToken) == 403) != want[0] || (see(adminToken) == 403) != want[1] || see(ownerToken) != 200 {
			t.Error(choice, see(helperToken), see(adminToken), see(ownerToken))
		}
	}
	requireAuthenticator(t, s, requiredForEveryone)
	if data := responseData(t, apiRequest(a, "GET", "/api/auth/session", helperToken, nil, nil)); data["user"].(map[string]any)["admin_access_paused"] != true {
		t.Fatal(data)
	}
	activityExec(t, s, "INSERT INTO account_authenticators(user_uuid,secret,enabled_at,last_step) VALUES(?,x'00','2026-12-28T10:00:00Z',0)", helper)
	if paused, manages, _ := state(helper); paused || !manages {
		t.Fatal("still paused", paused, manages)
	}
}

func TestOnlyTheOwnerRequiresAnAuthenticator(t *testing.T) {
	a, s := testApp(t)
	ownerToken, _ := bootstrapOwner(t, a)
	adminToken, admin := requestMember(t, a, s, ownerToken, "admin", "admin")
	settingsToken, _ := requestMember(t, a, s, ownerToken, "helper", "sign_in_settings")
	activityExec(t, s, "INSERT INTO account_authenticators(user_uuid,secret,enabled_at,last_step) VALUES(?,x'00','2026-12-28T10:00:00Z',0)", admin)
	expectCode(t, apiRequest(a, "PUT", signInSettingsPath, adminToken, requireFor(requiredForEveryone), nil), 403, "OWNER_ONLY")
	requireAuthenticator(t, s, requiredForAdministrators)
	expectCode(t, apiRequest(a, "PUT", signInSettingsPath, adminToken, requireFor(requiredForNobody), nil), 403, "OWNER_ONLY")
	// Sending it unchanged is fine, and so are the other switches.
	body := func(users, admins bool) map[string]any {
		return map[string]any{"service_sign_in": users, "service_sign_in_admins": admins, "authenticator_required_for": requiredForAdministrators}
	}
	if w := apiRequest(a, "PUT", signInSettingsPath, settingsToken, body(true, false), nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	expectCode(t, apiRequest(a, "PUT", signInSettingsPath, settingsToken, body(true, true), nil), 403, "ADMINISTRATOR_ONLY")
	// Each switch stands alone.
	if data := responseData(t, apiRequest(a, "PUT", signInSettingsPath, adminToken, body(false, true), nil)); data["service_sign_in"] != false || data["service_sign_in_admins"] != true {
		t.Fatal(data)
	}
	expectCode(t, apiRequest(a, "PUT", signInSettingsPath, settingsToken, body(false, false), nil), 403, "ADMINISTRATOR_ONLY")
}

// A media server or Discord login alone doesn't decide whose phone an account
// with a MUM password gets its codes from.
func TestSetUpAtSignInAsksForTheMUMPassword(t *testing.T) {
	a, s := testApp(t)
	ownerToken, _ := bootstrapOwner(t, a)
	_, june := requestMember(t, a, s, ownerToken, "june")
	password, err := hashPassword("a-strong-member-password")
	if err != nil {
		t.Fatal(err)
	}
	requireAuthenticator(t, s, requiredForEveryone)
	activityExec(t, s, "UPDATE user_accounts SET password_hash=? WHERE uuid=?", password, june)
	held := heldSignIn(t, s, apiRequest(a, "POST", "/api/auth/login", "", map[string]any{"username": "june", "password": "a-strong-member-password"}, nil))
	setUp := func(password string) *httptest.ResponseRecorder {
		body := map[string]any{}
		if password != "" {
			body["current_password"] = password
		}
		return apiRequest(a, "POST", "/api/auth/code/set-up", "", body, held)
	}
	activityExec(t, s, "UPDATE sign_in_code_checks SET sign_in_origin='service' WHERE user_uuid=?", june)
	expectCode(t, setUp(""), 403, "PASSWORD_NEEDED")
	expectCode(t, setUp("not-the-right-password"), 403, "CURRENT_PASSWORD_INVALID")
	expectCode(t, apiRequest(a, "POST", "/api/auth/code/set-up/turn-on", "", map[string]any{"code": "123456"}, held), 401, "CODE_CHECK_ENDED")
	if w := setUp("a-strong-member-password"); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}
