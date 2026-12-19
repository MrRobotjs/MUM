package main

import (
	"sort"
	"strings"
	"testing"
	"time"
)

func linkSuggestionPairs(t *testing.T, a *App, token string) []string {
	t.Helper()
	w := apiRequest(a, "GET", "/api/users/link-suggestions", token, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var out []string
	for _, item := range responseData(t, w)["suggestions"].([]any) {
		s := item.(map[string]any)
		pair := s["service_uuid"].(string) + ">" + s["user_uuid"].(string)
		if s["dismissed"].(bool) {
			pair += " dismissed"
		}
		out = append(out, pair)
	}
	sort.Strings(out)
	return out
}

// A server account sitting on a MUM account sync made and nobody used is
// suggested for the person with the same email. Nothing is linked until an
// administrator accepts. A suggestion they turn down stays listed as
// dismissed, so it can be restored or linked later.
func TestLinkSuggestionsMatchSameEmail(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	owner, _ := s.Authenticate(t.Context(), token)
	server := seedServer(t, s)
	account := func(external, email string) string {
		service := seedExternalService(t, s, server, external)
		activityExec(t, s, "UPDATE service_accounts SET external_email=? WHERE uuid=?", email, service)
		return service
	}
	used := func(person, email string) {
		activityExec(t, s, "UPDATE user_accounts SET email=? WHERE uuid=?", email, person)
	}

	// The person's own email.
	pat := newPerson(t, s)
	used(pat, "Pat@Example.com")
	patServer := account("p1", " pat@example.com")
	patHolder := newPerson(t, s, patServer)
	// The email of a server account the person already has.
	quinn := newPerson(t, s, account("q0", "quinn@example.com"))
	used(quinn, "quinn.mum@example.com")
	quinnServer := account("q1", "QUINN@example.com")
	newPerson(t, s, quinnServer)
	// Two auto-created MUM accounts join the older one.
	joOlder, joNewer := account("j1", "jo@example.com"), account("j2", "jo@example.com")
	older := newPerson(t, s, joOlder)
	newPerson(t, s, joNewer)
	activityExec(t, s, "UPDATE user_accounts SET created_at=? WHERE uuid=?", utcTimestamp(time.Now().Add(-time.Hour)), older)
	// Two people already use the email: no guess.
	for _, external := range []string{"d0", "d1"} {
		used(newPerson(t, s, account(external, "dup@example.com")), "dup-"+external+"@example.com")
	}
	newPerson(t, s, account("d2", "dup@example.com"))
	// Never suggested onto the owner.
	used(owner.UUID, "owner@example.com")
	newPerson(t, s, account("o1", "owner@example.com"))
	// Removed accounts and accounts without an email are left alone.
	removed := account("r1", "pat@example.com")
	newPerson(t, s, removed)
	activityExec(t, s, "UPDATE service_accounts SET is_active=0,removed_at=? WHERE uuid=?", utcTimestamp(time.Now()), removed)
	newPerson(t, s, account("n1", ""))

	want := []string{patServer + ">" + pat, quinnServer + ">" + quinn, joNewer + ">" + older}
	sort.Strings(want)
	if got := linkSuggestionPairs(t, a, token); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("suggestions\n got %v\nwant %v", got, want)
	}
	if ownerOf(t, s, patServer) != patHolder {
		t.Fatal("a suggestion linked an account on its own")
	}

	w := apiRequest(a, "POST", "/api/users/link-suggestions/dismiss", token, map[string]any{"service_uuid": quinnServer, "user_uuid": quinn}, nil)
	if w.Code != 200 {
		t.Fatal("dismiss", w.Code, w.Body.String())
	}
	dismissed := []string{patServer + ">" + pat, quinnServer + ">" + quinn + " dismissed", joNewer + ">" + older}
	sort.Strings(dismissed)
	if got := linkSuggestionPairs(t, a, token); strings.Join(got, ",") != strings.Join(dismissed, ",") {
		t.Fatal("after dismiss", got)
	}
	w = apiRequest(a, "POST", "/api/users/link-suggestions/restore", token, map[string]any{"service_uuid": quinnServer, "user_uuid": quinn}, nil)
	if w.Code != 200 {
		t.Fatal("restore", w.Code, w.Body.String())
	}
	if got := linkSuggestionPairs(t, a, token); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatal("after restore", got)
	}
	w = apiRequest(a, "POST", "/api/users/link-suggestions/accept", token, map[string]any{"service_uuid": patServer, "user_uuid": quinn}, nil)
	if w.Code != 409 {
		t.Fatal("a pairing nobody suggested was accepted", w.Code, w.Body.String())
	}
	w = apiRequest(a, "POST", "/api/users/link-suggestions/accept", token, map[string]any{"service_uuid": patServer, "user_uuid": pat}, nil)
	if w.Code != 200 {
		t.Fatal("accept", w.Code, w.Body.String())
	}
	if ownerOf(t, s, patServer) != pat {
		t.Fatal("the accepted account did not move")
	}
	if countRows(t, s, "SELECT count(*) FROM user_accounts WHERE uuid=? AND deleted_at IS NOT NULL", patHolder) != 1 {
		t.Fatal("the emptied MUM account was kept")
	}
	left := []string{quinnServer + ">" + quinn, joNewer + ">" + older}
	sort.Strings(left)
	if got := linkSuggestionPairs(t, a, token); strings.Join(got, ",") != strings.Join(left, ",") {
		t.Fatal("left after accept", got)
	}
	if countRows(t, s, "SELECT count(*) FROM audit_events WHERE action IN ('account.link_suggestion.dismissed','account.link_suggestion.restored')") != 2 {
		t.Fatal("dismiss and restore not audited")
	}
}
