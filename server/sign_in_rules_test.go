package main

import (
	"strings"
	"testing"
	"time"
)

// Signing in with Plex through one's own share links Plex, so a share
// removed later (for example by Disable) does not take Plex sign-in away.
func TestPlexShareSignInLinksPlex(t *testing.T) {
	a, s, _, _ := plexLoginFixture(t, "")
	_, share := plexShareServer(t, s, "Plex", "2")
	w := plexSignInNow(t, a)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	user := responseData(t, w)["user"].(map[string]any)["uuid"].(string)
	if countRows(t, s, "SELECT count(*) FROM plex_connections WHERE owner_uuid=? AND account_id='2' AND status='active'", user) != 1 {
		t.Fatal("Plex was not linked")
	}
	var origin string
	s.reader.QueryRow("SELECT sign_in_origin FROM app_sessions WHERE user_uuid=?", user).Scan(&origin)
	if origin != "plex_connection" {
		t.Fatal("the session is not tied to the link", origin)
	}
	activityExec(t, s, "UPDATE service_accounts SET is_active=0 WHERE uuid=?", share)
	if w := plexSignInNow(t, a); w.Code != 200 || responseData(t, w)["user"].(map[string]any)["uuid"] != user {
		t.Fatal("losing the share took Plex sign-in away", w.Code, w.Body.String())
	}
}

// People cannot disconnect their own Plex link while that Plex account is on
// one of MUM's Plex servers, nor when it is their last way to sign in. The
// owner manages their own.
func TestSelfPlexDisconnectRules(t *testing.T) {
	a, s, owner, _ := plexLoginFixture(t, "")
	token, member := plexMemberToken(t, a, s, owner)
	_, share := plexShareServer(t, s, "Plex", "2")
	linkPlexForTest(t, a, token)
	var connection string
	s.reader.QueryRow("SELECT id FROM plex_connections WHERE owner_uuid=? AND status='active'", member).Scan(&connection)
	revoke := func() (int, string) {
		w := apiRequest(a, "POST", "/api/plex/connections/"+connection+"/revoke", token, map[string]any{}, nil)
		return w.Code, w.Body.String()
	}
	if code, body := revoke(); code != 403 || !strings.Contains(body, "LINK_MANAGED_BY_ADMINS") {
		t.Fatal("disconnected a Plex account that is on a server", code, body)
	}
	// Gone from the server, with no password: still the last way in.
	activityExec(t, s, "UPDATE service_accounts SET is_active=0,removed_at=? WHERE uuid=?", utcTimestamp(time.Now()), share)
	activityExec(t, s, "UPDATE user_accounts SET password_hash=NULL WHERE uuid=?", member)
	if code, body := revoke(); code != 409 || !strings.Contains(body, "LAST_SIGN_IN_METHOD") {
		t.Fatal("disconnected the last way to sign in", code, body)
	}
	hash, _ := hashPassword("a-strong-member-password")
	activityExec(t, s, "UPDATE user_accounts SET password_hash=? WHERE uuid=?", hash, member)
	if code, body := revoke(); code != 200 {
		t.Fatal(code, body)
	}
	// The owner disconnects their own link even while it is on a server.
	ownerToken := owner
	activityExec(t, s, "UPDATE service_accounts SET is_active=1,removed_at=NULL WHERE uuid=?", share)
	linkPlexForTest(t, a, ownerToken)
	ownerPrincipal, _ := s.Authenticate(t.Context(), ownerToken)
	s.reader.QueryRow("SELECT id FROM plex_connections WHERE owner_uuid=? AND status='active'", ownerPrincipal.UUID).Scan(&connection)
	if w := apiRequest(a, "POST", "/api/plex/connections/"+connection+"/revoke", ownerToken, map[string]any{}, nil); w.Code != 200 {
		t.Fatal("the owner could not disconnect their own Plex", w.Code, w.Body.String())
	}
}

// Administrators disconnect a person's Plex link; doing so to someone's only
// way to sign in needs an acknowledgement. Afterwards their Plex share no
// longer signs them in or links Plex again, until they link it themselves.
func TestAdminDisconnectsPlex(t *testing.T) {
	a, s, owner, _ := plexLoginFixture(t, "")
	_, share := plexShareServer(t, s, "Plex", "2")
	w := plexSignInNow(t, a)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	user := responseData(t, w)["user"].(map[string]any)["uuid"].(string)
	path := "/api/users/" + user + "/plex-connection"
	view := responseData(t, apiRequest(a, "GET", path, owner, nil, nil))
	link, _ := view["connection"].(map[string]any)
	if link == nil || link["account_id"] != "2" || view["last_sign_in"] != false {
		t.Fatal("the link is not shown, or the share login is not counted as another way in", view)
	}
	// Without the share, Plex is their only way in.
	activityExec(t, s, "UPDATE service_accounts SET is_active=0 WHERE uuid=?", share)
	if view := responseData(t, apiRequest(a, "GET", path, owner, nil, nil)); view["last_sign_in"] != true {
		t.Fatal("not warned about the last way in", view)
	}
	body := map[string]any{"expected_connection_id": link["id"]}
	if w := apiRequest(a, "POST", path+"/disconnect", owner, body, nil); w.Code != 409 || !strings.Contains(w.Body.String(), "LAST_SIGN_IN_ACKNOWLEDGEMENT_REQUIRED") {
		t.Fatal("disconnected the last way in without confirmation", w.Code, w.Body.String())
	}
	activityExec(t, s, "UPDATE service_accounts SET is_active=1 WHERE uuid=?", share)
	if w := apiRequest(a, "POST", path+"/disconnect", owner, body, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM plex_connections WHERE owner_uuid=? AND status='revoked' AND revoked_by IS NOT NULL", user) != 1 {
		t.Fatal("not recorded as an administrator's disconnect")
	}
	if w := plexSignInNow(t, a); w.Code != 403 || !strings.Contains(w.Body.String(), "PLEX_LINK_REMOVED") {
		t.Fatal("the share signed in after an administrator's disconnect", w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM plex_connections WHERE owner_uuid=? AND status='active'", user) != 0 {
		t.Fatal("Plex was linked again automatically")
	}
}

// An administrator removing a server-account link that is someone's only way
// to sign in is warned and must confirm.
func TestAdminUnlinkOfTheLastWayInNeedsConfirmation(t *testing.T) {
	a, s, owner, _ := plexLoginFixture(t, "")
	server := seedServer(t, s)
	service := seedService(t, s, server)
	ownerPrincipal, _ := s.Authenticate(t.Context(), owner)
	person, err := s.CreateAccount(t.Context(), ownerPrincipal.UUID, "linked-only", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	activityExec(t, s, "UPDATE user_accounts SET password_hash=NULL WHERE uuid=?", person)
	activityExec(t, s, "UPDATE service_accounts SET is_active=1 WHERE uuid=?", service)
	activityExec(t, s, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'owner',?)", person, service, utcTimestamp(time.Now()))
	path := "/api/account-links/" + person + "/" + service
	view := responseData(t, apiRequest(a, "GET", path, owner, nil, nil))
	if view["last_sign_in"] != true {
		t.Fatal("not marked as the last way in", view)
	}
	body := map[string]any{"expected_actor_uuid": ownerPrincipal.UUID, "expected_user_uuid": person, "expected_service_uuid": service, "role_revision": view["role_revision"], "link_revision": view["link_revision"], "profile_revision": view["profile_revision"]}
	if w := apiRequest(a, "DELETE", path, owner, body, nil); w.Code != 409 || !strings.Contains(w.Body.String(), "LAST_SIGN_IN_ACKNOWLEDGEMENT_REQUIRED") {
		t.Fatal("unlinked the last way in without confirmation", w.Code, w.Body.String())
	}
	body["acknowledge_last_sign_in"] = true
	if w := apiRequest(a, "DELETE", path, owner, body, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	// With media server sign-in off for them, a server login is no way in.
	setSignInSwitches(t, s, false, false)
	other, _ := otherSignInMethod(t.Context(), s.reader, person, "", false)
	if other {
		t.Fatal("a server login counted while media server sign-in is off")
	}
}
