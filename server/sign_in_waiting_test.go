package main

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"
)

// A media server says who signs in, so one whose address or key a helper
// changed says nothing until an administrator allows it: its answers could
// name anyone.
func TestAChangedServerSignsNobodyInUntilAllowed(t *testing.T) {
	f := newServiceLoginFixture(t)
	setSignInSwitches(t, f.s, true, true)
	alice := seedExternalService(t, f.s, f.server, "5f0e6c4b3c1d4a559f3a0123456789ab")
	activityExec(t, f.s, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'owner',?)", f.ownerID, alice, utcTimestamp(time.Now()))
	helper, _ := requestMember(t, f.a, f.s, f.owner, "helper", "edit_media_servers")
	path := fmt.Sprintf("/api/servers/%d", f.server)
	signedIn := func() bool { return serviceSignIn(f.a, f.server, "alice", serviceFixturePassword).Code == 200 }
	change := func(token string, body map[string]any, want int) map[string]any {
		t.Helper()
		w := apiRequest(f.a, "PATCH", path, token, body, nil)
		if w.Code != want {
			t.Fatal(body, w.Code, w.Body.String())
		}
		if want != 200 {
			return nil
		}
		return responseData(t, w)
	}

	if saved := change(helper, map[string]any{"server_nickname": "House", "url": f.up.server.URL, "api_key": "fixture-secret"}, 200); saved["sign_in_waiting"] != false || !signedIn() {
		t.Fatal("a new name holds sign-in back", saved)
	}
	// The helper's own server answers with the owner's ID there.
	fake := newServiceLoginUpstream(t, map[string]string{"alice": "5f0e6c4b3c1d4a559f3a0123456789ab"})
	saved := change(helper, map[string]any{"url": fake.server.URL, "api_key": "anything"}, 200)
	if saved["sign_in_waiting"] != true {
		t.Error("the server isn't waiting", saved)
	}
	if signedIn() || fake.logins.Load() != 0 {
		t.Error("the changed server signed someone in, or was sent a password", fake.logins.Load())
	}
	if w := apiRequest(f.a, "GET", "/api/auth/methods", "", nil, nil); strings.Contains(w.Body.String(), "House") {
		t.Error("the sign-in page offers the waiting server", w.Body.String())
	}
	change(helper, map[string]any{"allow_sign_in": true, "revision": saved["revision"]}, 403)
	change(f.owner, map[string]any{"allow_sign_in": true}, 400)
	change(f.owner, map[string]any{"allow_sign_in": true, "revision": 1}, 409)
	if saved = change(f.owner, map[string]any{"color": "#112233"}, 200); saved["sign_in_waiting"] != true {
		t.Error("saving a colour allowed sign-in", saved)
	}
	if saved = change(f.owner, map[string]any{"allow_sign_in": true, "revision": saved["revision"]}, 200); saved["sign_in_waiting"] != false || !signedIn() {
		t.Error("allowed server doesn't sign in", saved)
	}
	change(helper, map[string]any{"api_key": "anything else"}, 200)
	if signedIn() {
		t.Error("signed in with a key a helper changed")
	}
	if saved = change(f.owner, map[string]any{"url": f.up.server.URL, "api_key": "fixture-secret"}, 200); saved["sign_in_waiting"] != false || !signedIn() {
		t.Error("an administrator's own change waits", saved)
	}

	for token, waits := range map[string]bool{helper: true, f.owner: false} {
		w := apiRequest(f.a, "POST", "/api/servers", token, map[string]any{"server_nickname": fmt.Sprint("New ", waits), "service_type": "jellyfin", "url": f.up.server.URL, "api_key": "k"}, nil)
		if w.Code != 201 || responseData(t, w)["sign_in_waiting"] != waits {
			t.Error("added server", waits, w.Code, w.Body.String())
		}
	}
}

// A server changed while a sign-in is underway can't finish it.
func TestAServerChangedDuringASignInDoesNotFinishIt(t *testing.T) {
	f := newServiceLoginFixture(t)
	seedExternalService(t, f.s, f.server, "5f0e6c4b3c1d4a559f3a0123456789ab")
	f.up.before = func() { activityExec(t, f.s, "UPDATE media_servers SET sign_in_waiting=1 WHERE id=?", f.server) }
	if w := serviceSignIn(f.a, f.server, "alice", serviceFixturePassword); w.Code == 200 {
		t.Fatal(w.Body.String())
	}
}

// A Plex server says whose Plex account owns it, so while it waits that proves
// nothing, and what it said is forgotten once it is allowed.
func TestAWaitingPlexServerProvesNoOwner(t *testing.T) {
	a, s, owner, _ := plexLoginFixture(t, "")
	ownerPrincipal, _ := s.Authenticate(t.Context(), owner)
	server, record := plexShareServer(t, s, "Plex", plexOwnerAccountID)
	activityExec(t, s, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'owner',?)", ownerPrincipal.UUID, record, utcTimestamp(time.Now()))
	activityExec(t, s, "UPDATE service_accounts SET external_account_id='2' WHERE uuid=?", record)
	activityExec(t, s, "UPDATE media_servers SET sign_in_waiting=1 WHERE id=?", server)
	setSignInSwitches(t, s, true, true)
	if w := plexSignInNow(t, a); w.Code == 200 {
		t.Fatal("signed in through a waiting server", w.Body.String())
	}
	_, member := plexMemberToken(t, a, s, owner)
	if _, err := s.writer.Exec("UPDATE service_links SET user_uuid=? WHERE service_uuid=?", member, record); err != nil {
		t.Fatal(err)
	}
	if err := s.write(t.Context(), func(tx *sql.Tx) error {
		if n, err := claimPlexShares(t.Context(), tx, member, "2", nil); err == nil {
			t.Error("claimed accounts of a waiting server", n)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var revision int64
	if err := s.reader.QueryRow("SELECT revision FROM media_servers WHERE id=?", server).Scan(&revision); err != nil {
		t.Fatal(err)
	}
	if w := apiRequest(a, "PATCH", fmt.Sprintf("/api/servers/%d", server), owner, map[string]any{"allow_sign_in": true, "revision": revision}, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM service_accounts WHERE uuid=? AND external_account_id IS NOT NULL", record) != 0 {
		t.Error("kept who the waiting server said its owner is")
	}
}

// Discord says who signs in through the application in Settings, so one a
// helper entered isn't used until an administrator allows it.
func TestAChangedDiscordApplicationWaits(t *testing.T) {
	a, s, _, owner, member, token := discordSignInApp(t, true, true)
	discordRoundTrip(t, a, "/api/account/discord", token, "good-code")
	helper, _ := requestMember(t, a, s, owner, "helper", "integrations_destinations", "sign_in_settings")
	save := func(token string, extra map[string]any, want int) map[string]any {
		t.Helper()
		body := map[string]any{"enable_oauth": true, "sign_in_enabled": true, "sign_in_admins": false}
		for k, v := range extra {
			body[k] = v
		}
		w := apiRequest(a, "PATCH", "/api/settings/discord", token, discordBody(discordRead(t, a, owner)["revision"], body), nil)
		if w.Code != want {
			t.Fatal(extra, w.Code, w.Body.String())
		}
		if want != 200 {
			return nil
		}
		return responseData(t, w)
	}
	refused := func(when string) {
		t.Helper()
		if code := apiRequest(a, "POST", "/api/auth/discord", "", map[string]any{"remember": false}, nil).Code; code != 409 {
			t.Error(when, "sign-in starts", code)
		}
		if code := apiRequest(a, "POST", "/api/account/discord", token, map[string]any{}, nil).Code; code != 409 {
			t.Error(when, "linking starts", code)
		}
	}
	// How people with admin roles sign in is for administrators.
	save(helper, map[string]any{"sign_in_admins": false}, 403)
	if save(owner, map[string]any{"sign_in_admins": false}, 200)["sign_in_waiting"] != false {
		t.Error("a switch holds Discord back")
	}
	save(helper, map[string]any{"sign_in_admins": true}, 403)
	redirect := map[string]any{"redirect_uri_invite": "https://elsewhere.example/callback"}
	if saved := save(helper, redirect, 200); saved["sign_in_waiting"] != true || saved["invite_ready"] != false {
		t.Error("the new address isn't waiting", saved)
	}
	refused("new address:")
	// Turning Discord off and on again doesn't allow it.
	save(helper, map[string]any{"enable_oauth": false, "sign_in_enabled": false, "sign_in_admins": false}, 200)
	save(helper, nil, 200)
	refused("switched off and on:")
	save(helper, map[string]any{"allow_sign_in": true}, 403)
	if save(owner, nil, 200)["sign_in_waiting"] != true {
		t.Error("an unrelated save allowed it")
	}
	if save(owner, map[string]any{"allow_sign_in": true}, 200)["sign_in_waiting"] != false {
		t.Error("still waiting")
	}
	if where, _ := discordRoundTrip(t, a, "/api/auth/discord", "", "good-code"); where != "/login?discord=signed_in" {
		t.Error("allowed application doesn't sign in", where, member)
	}
}
