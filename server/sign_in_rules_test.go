package main

import (
	"strings"
	"testing"
	"time"
)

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
	other, _ := otherSignInMethod(t.Context(), s.reader, person, nil)
	if other {
		t.Fatal("a server login counted while media server sign-in is off")
	}
}

// A bulk unlink or move that takes every server account someone signs in
// with is warned about, even though each account alone leaves another way in.
func TestBulkChangeOfEveryWayInWarns(t *testing.T) {
	_, s, owner, _ := plexLoginFixture(t, "")
	server := seedServer(t, s)
	first, second := seedService(t, s, server), seedService(t, s, server)
	ownerPrincipal, _ := s.Authenticate(t.Context(), owner)
	person, err := s.CreateAccount(t.Context(), ownerPrincipal.UUID, "two-ways-in", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	activityExec(t, s, "UPDATE user_accounts SET password_hash=NULL WHERE uuid=?", person)
	activityExec(t, s, "UPDATE service_accounts SET is_active=1 WHERE uuid IN (?,?)", first, second)
	activityExec(t, s, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'owner',?),(?,?,'owner',?)", person, first, utcTimestamp(time.Now()), person, second, utcTimestamp(time.Now()))
	group := func(action string, local editLocalSelection) editStored {
		return editStored{Action: action, Results: []editUserResult{{UUID: first, Outcome: "pending"}, {UUID: second, Outcome: "pending"}},
			Targets: []editTarget{{UUID: first, Local: local}, {UUID: second, Local: local}}}
	}
	for _, stored := range []editStored{group("unlink_local", editLocalSelection{Owner: person}), group("move_local", editLocalSelection{Owner: ownerPrincipal.UUID, From: person})} {
		warning, err := editLastSignInWarning(t.Context(), s.reader, stored)
		if err != nil || !strings.Contains(warning, "only way") {
			t.Fatal(stored.Action, "no warning for taking every way in", warning, err)
		}
	}
	// Taking one of the two leaves a way in.
	one := group("unlink_local", editLocalSelection{Owner: person})
	one.Results[1].Outcome = "unchanged"
	if warning, err := editLastSignInWarning(t.Context(), s.reader, one); err != nil || warning != "" {
		t.Fatal("warned while another way in remains", warning, err)
	}
}
