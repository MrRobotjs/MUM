package main

import (
	"database/sql"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestTofaLinkRejectsConflictingOwners(t *testing.T) {
	f := newServiceLoginFixture(t)
	activityExec(t, f.s, "UPDATE provider_settings SET enabled=1 WHERE provider_id='tofa'")
	row, err := f.s.writer.Exec("INSERT INTO media_servers(server_nickname,service_type,url,api_key) VALUES('Tofa','tofa','http://tofa.invalid','secret')")
	if err != nil {
		t.Fatal(err)
	}
	server, _ := row.LastInsertId()
	service := seedExternalService(t, f.s, server, "11234567-89ab-4cde-8fab-0123456789ab")
	_, first := passwordMember(t, f, "tofa-first")
	_, second := passwordMember(t, f, "tofa-second")
	activityExec(t, f.s, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'owner',?)", first, service, utcTimestamp(time.Now()))
	var revision int64
	if err := f.s.reader.QueryRow("SELECT config_revision FROM media_servers WHERE id=?", server).Scan(&revision); err != nil {
		t.Fatal(err)
	}
	err = f.s.write(t.Context(), func(tx *sql.Tx) error {
		return claimTofaAccounts(t.Context(), tx, []tofaVerifiedAccount{{server: server, id: "11234567-89ab-4cde-8fab-0123456789ab", revision: revision}}, second)
	})
	if err != errServiceAccountClaimed {
		t.Fatalf("expected conflict, got %v", err)
	}
	if countRows(t, f.s, "SELECT count(*) FROM service_links WHERE user_uuid=? AND service_uuid=?", first, service) != 1 {
		t.Fatal("ownership changed")
	}
}

type tofaLoginRoundTrip func(*http.Request) (*http.Response, error)

func (f tofaLoginRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestTofaLinkWithoutSignIn(t *testing.T) {
	f := newServiceLoginFixture(t)
	activityExec(t, f.s, "UPDATE provider_settings SET enabled=1 WHERE provider_id='tofa'")
	row, err := f.s.writer.Exec("INSERT INTO media_servers(server_nickname,service_type,url,api_key) VALUES('Tofa','tofa','http://tofa.invalid','secret')")
	if err != nil {
		t.Fatal(err)
	}
	server, _ := row.LastInsertId()
	token, member := passwordMember(t, f, "tofa-link-member")
	setSignInSwitches(t, f.s, false, false)
	listing := apiRequest(f.a, "GET", "/api/account/service-links", token, nil, nil)
	if listing.Code != 200 || !strings.Contains(listing.Body.String(), `"type":"tofa"`) {
		t.Fatal("Tofa linking was not offered", listing.Code, listing.Body.String())
	}
	if w := apiRequest(f.a, "POST", "/api/auth/tofa", "", map[string]any{"link": true}, nil); w.Code != 401 {
		t.Fatalf("anonymous account linking: %d", w.Code)
	}
	f.a.ProviderHTTP = &http.Client{Transport: tofaLoginRoundTrip(func(r *http.Request) (*http.Response, error) {
		body := `{}`
		switch r.URL.Host + r.URL.Path {
		case "api.tofa.tv/device/code":
			body = `{"device_code":"private-device-code","user_code":"ABCD-EFGH","verification_uri":"https://app.tofa.tv/link","verification_uri_complete":"https://app.tofa.tv/link?code=ABCDEFGH","expires_in":600,"interval":5}`
		case "api.tofa.tv/device/token":
			body = `{"access_token":"cloud-token","refresh_token":"cloud-refresh","token_type":"Bearer","expires_in":900}`
		case "api.tofa.tv/servers":
			body = `{"items":[{"id":"01234567-89ab-4cde-8fab-0123456789ab","name":"Server"}],"total":1,"limit":100,"offset":0}`
		case "api.tofa.tv/servers/01234567-89ab-4cde-8fab-0123456789ab/server-session":
			body = `{"access_token":"scoped-token","refresh_token":"scoped-refresh","token_type":"Bearer","expires_in":3600}`
		case "tofa.invalid/api/v1/auth/status":
			body = `{"claimed":true,"server_id":"01234567-89ab-4cde-8fab-0123456789ab"}`
		case "tofa.invalid/api/v1/users/me":
			body = `{"id":"11234567-89ab-4cde-8fab-0123456789ab","username":"reader","disabled":false}`
		case "tofa.invalid/api/v1/users":
			body = `[{"id":"11234567-89ab-4cde-8fab-0123456789ab","username":"reader","disabled":false,"is_admin":true,"preferences":{}}]`
		case "tofa.invalid/api/v1/sharing":
			body = `{"grants":[],"invites":[],"total":0}`
		default:
			t.Errorf("unexpected request %s", r.URL)
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}
	start := apiRequest(f.a, "POST", "/api/auth/tofa", token, map[string]any{"link": true}, nil)
	if start.Code != 201 {
		t.Fatal(start.Code, start.Body.String())
	}
	id := responseData(t, start)["id"].(string)
	cookie := start.Result().Cookies()[0]
	f.a.tofaLogin.mu.Lock()
	f.a.tofaLogin.items[id].pollAfter = time.Now().Add(-time.Second)
	f.a.tofaLogin.mu.Unlock()
	if w := apiRequest(f.a, "POST", "/api/auth/tofa/"+id+"/poll", token, map[string]any{}, cookie); w.Code != 200 || responseData(t, w)["status"] != "linked" || strings.Contains(w.Body.String(), "access_token") {
		t.Fatal(w.Code, w.Body.String())
	}
	if countRows(t, f.s, "SELECT count(*) FROM service_links l JOIN service_accounts sa ON sa.uuid=l.service_uuid WHERE l.user_uuid=? AND sa.server_id=? AND sa.external_user_id=?", member, server, "11234567-89ab-4cde-8fab-0123456789ab") != 1 {
		t.Fatal("Tofa account was not linked")
	}
	if w := apiRequest(f.a, "POST", "/api/auth/tofa", "", map[string]any{"remember": false}, nil); w.Code == 201 {
		t.Fatal("Tofa sign-in was allowed while disabled")
	}
}

func TestTofaLoginAccountFirst(t *testing.T) {
	f := newServiceLoginFixture(t)
	if _, err := f.s.writer.Exec("UPDATE provider_settings SET enabled=1 WHERE provider_id='tofa'"); err != nil {
		t.Fatal(err)
	}
	row, err := f.s.writer.Exec("INSERT INTO media_servers(server_nickname,service_type,url,api_key) VALUES('Tofa','tofa','http://tofa.invalid','secret')")
	if err != nil {
		t.Fatal(err)
	}
	serverID, _ := row.LastInsertId()
	service := seedExternalService(t, f.s, serverID, "11234567-89ab-4cde-8fab-0123456789ab")
	var calls []string
	var blockStatus bool
	started, release := make(chan struct{}), make(chan struct{})
	f.a.ProviderHTTP = &http.Client{Transport: tofaLoginRoundTrip(func(r *http.Request) (*http.Response, error) {
		calls = append(calls, r.URL.Host+r.URL.Path)
		body := ""
		switch r.URL.Host + r.URL.Path {
		case "api.tofa.tv/device/code":
			body = `{"device_code":"private-device-code","user_code":"ABCD-EFGH","verification_uri":"https://app.tofa.tv/link","verification_uri_complete":"https://app.tofa.tv/link?code=ABCDEFGH","expires_in":600,"interval":5}`
		case "api.tofa.tv/device/token":
			body = `{"access_token":"cloud-token","refresh_token":"cloud-refresh","token_type":"Bearer","expires_in":900}`
		case "api.tofa.tv/servers":
			body = `{"items":[{"id":"01234567-89ab-4cde-8fab-0123456789ab","name":"Server"}],"total":1,"limit":100,"offset":0}`
		case "api.tofa.tv/servers/01234567-89ab-4cde-8fab-0123456789ab/server-session":
			body = `{"access_token":"scoped-token","refresh_token":"scoped-refresh","token_type":"Bearer","expires_in":3600}`
		case "tofa.invalid/api/v1/auth/status":
			if blockStatus {
				close(started)
				<-release
			}
			body = `{"claimed":true,"server_id":"01234567-89ab-4cde-8fab-0123456789ab"}`
		case "tofa.invalid/api/v1/users/me":
			if r.Header.Get("Authorization") != "Bearer scoped-token" {
				t.Error("missing scoped token")
			}
			body = `{"id":"11234567-89ab-4cde-8fab-0123456789ab","username":"reader","disabled":false}`
		default:
			t.Errorf("unexpected request %s", r.URL)
			body = `{}`
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}
	start := apiRequest(f.a, "POST", "/api/auth/tofa", "", map[string]any{"remember": false}, nil)
	if start.Code != 201 {
		t.Fatal(start.Code, start.Body.String())
	}
	if strings.Contains(start.Body.String(), "private-device-code") {
		t.Fatal("device code leaked")
	}
	id := responseData(t, start)["id"].(string)
	var cookie *http.Cookie
	for _, c := range start.Result().Cookies() {
		if c.Name == tofaLoginCookieName(id) {
			cookie = c
		}
	}
	if cookie == nil || !cookie.HttpOnly {
		t.Fatal("missing browser binding")
	}
	if w := apiRequest(f.a, "POST", "/api/auth/tofa/"+id+"/poll", "", map[string]any{}, nil); w.Code != 403 {
		t.Fatal("unbound browser", w.Code)
	}
	f.a.tofaLogin.mu.Lock()
	f.a.tofaLogin.items[id].pollAfter = time.Now().Add(-time.Second)
	f.a.tofaLogin.mu.Unlock()
	w := apiRequest(f.a, "POST", "/api/auth/tofa/"+id+"/poll", "", map[string]any{}, cookie)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String(), calls)
	}
	if strings.Contains(w.Body.String(), "scoped-token") || strings.Contains(w.Body.String(), "cloud-token") {
		t.Fatal("provider credential leaked")
	}
	access := responseData(t, w)["access_token"].(string)
	password := apiRequest(f.a, "POST", "/api/account/initial-credentials", access, map[string]any{"username": "tofa-user", "password": "a-strong-local-password"}, nil)
	if password.Code != http.StatusOK {
		t.Fatal("fresh Tofa sign-in cannot set credentials", password.Code, password.Body.String())
	}
	var owner string
	if err := f.s.reader.QueryRow("SELECT user_uuid FROM service_links WHERE service_uuid=? AND link_kind='owner'", service).Scan(&owner); err != nil || owner == "" {
		t.Fatal("missing account link", err)
	}
	if replay := apiRequest(f.a, "POST", "/api/auth/tofa/"+id+"/poll", "", map[string]any{}, cookie); replay.Code == 200 {
		t.Fatal("replayed authorization")
	}
	if cancel := apiRequest(f.a, "POST", "/api/auth/tofa/"+id+"/cancel", "", map[string]any{}, cookie); cancel.Code != http.StatusNoContent {
		t.Fatal("completed attempt could not be cancelled", cancel.Code)
	}
	if _, err := f.s.Authenticate(t.Context(), access); err == nil {
		t.Fatal("cancelled completed session remains active")
	}
	second := apiRequest(f.a, "POST", "/api/auth/tofa", "", map[string]any{"remember": false}, nil)
	if second.Code != 201 {
		t.Fatal(second.Code, second.Body.String())
	}
	secondID := responseData(t, second)["id"].(string)
	var secondCookie *http.Cookie
	for _, c := range second.Result().Cookies() {
		if c.Name == tofaLoginCookieName(secondID) {
			secondCookie = c
		}
	}
	if secondCookie == nil {
		t.Fatal("missing second browser binding")
	}
	f.a.tofaLogin.mu.Lock()
	f.a.tofaLogin.items[secondID].pollAfter = time.Now().Add(-time.Second)
	f.a.tofaLogin.mu.Unlock()
	blockStatus = true
	finished := make(chan int, 1)
	go func() {
		finished <- apiRequest(f.a, "POST", "/api/auth/tofa/"+secondID+"/poll", "", map[string]any{}, secondCookie).Code
	}()
	<-started
	cancel := apiRequest(f.a, "POST", "/api/auth/tofa/"+secondID+"/cancel", "", map[string]any{}, secondCookie)
	if cancel.Code != http.StatusNoContent {
		t.Fatal("cancel failed", cancel.Code)
	}
	close(release)
	if code := <-finished; code == http.StatusOK {
		t.Fatal("cancelled sign-in issued a session")
	}
}

func TestTofaLoginCancelAndExpiryPreventCompletion(t *testing.T) {
	for _, mode := range []string{"cancel", "expired"} {
		t.Run(mode, func(t *testing.T) {
			var attempts tofaLoginAttempts
			browser := randomToken()
			now := time.Now()
			if err := attempts.add("attempt", tofaLoginAttempt{browser: tokenHash(browser), expires: now.Add(time.Minute), interval: time.Second}, now); err != nil {
				t.Fatal(err)
			}
			if _, err := attempts.claim("attempt", browser, now); err != nil {
				t.Fatal(err)
			}
			if mode == "cancel" {
				if err := attempts.cancel("attempt", browser, func(string) error { return nil }); err != nil {
					t.Fatal(err)
				}
			} else {
				attempts.mu.Lock()
				attempts.items["attempt"].expires = now.Add(-time.Second)
				attempts.mu.Unlock()
			}
			committed := false
			if err := attempts.finish("attempt", browser, func() (string, error) { committed = true; return "session", nil }); err == nil || committed {
				t.Fatal("cancelled or expired attempt committed")
			}
			attempts.remove("attempt")
		})
	}
}
