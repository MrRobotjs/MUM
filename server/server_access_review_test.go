package main

import (
	"fmt"
	"testing"
	"time"
)

// accessReviewNames maps each listed person to "due" or "kept".
func accessReviewNames(t *testing.T, a *App, token string) map[string]string {
	t.Helper()
	w := apiRequest(a, "GET", "/api/users/without-server-access", token, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	out := map[string]string{}
	for _, person := range responseData(t, w)["people"].([]any) {
		p := person.(map[string]any)
		out[p["uuid"].(string)] = map[bool]string{true: "kept", false: "due"}[p["kept"].(bool)]
	}
	return out
}

// Someone removed from every server is listed for a keep-or-delete decision;
// someone still on a server is not. A kept person stays listed as kept, can be
// restored, and is asked about again after regaining access and losing it.
func TestPeopleWithoutServerAccessAreReviewed(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	server := seedServer(t, s)
	gone1, gone2, stays, partly := seedExternalService(t, s, server, "g1"), seedExternalService(t, s, server, "g2"), seedExternalService(t, s, server, "s1"), seedExternalService(t, s, server, "p1")
	partlyKept := seedExternalService(t, s, server, "p2")
	lost, present, half := newPerson(t, s, gone1, gone2), newPerson(t, s, stays), newPerson(t, s, partly, partlyKept)
	removeAt := func(at time.Time, services ...string) {
		for _, service := range services {
			activityExec(t, s, "UPDATE service_accounts SET is_active=0,removed_at=? WHERE uuid=?", utcTimestamp(at), service)
		}
	}
	removeAt(time.Now().Add(-time.Hour), gone1, gone2, partly)

	listed := accessReviewNames(t, a, token)
	if listed[lost] != "due" || listed[present] != "" || listed[half] != "" || len(listed) != 1 {
		t.Fatal("review list", listed)
	}
	found, _ := newPeopleFixtureList(t, a, token)
	if found[lost]["no_server_access"] != true || found[present]["no_server_access"] != false {
		t.Fatal("Users page flag", found[lost]["no_server_access"], found[present]["no_server_access"])
	}

	if w := apiRequest(a, "POST", "/api/users/without-server-access/keep", token, map[string]any{"user_uuids": []string{lost, present}}, nil); w.Code != 200 || responseData(t, w)["kept"] != float64(1) {
		t.Fatal(w.Code, w.Body.String())
	}
	if got := accessReviewNames(t, a, token)[lost]; got != "kept" {
		t.Fatal("a kept person is not listed as kept", got)
	}
	if w := apiRequest(a, "POST", "/api/users/without-server-access/restore", token, map[string]any{"user_uuids": []string{lost}}, nil); w.Code != 200 {
		t.Fatal("restore", w.Code, w.Body.String())
	}
	if got := accessReviewNames(t, a, token)[lost]; got != "due" {
		t.Fatal("a restored person is not waiting again", got)
	}
	if w := apiRequest(a, "POST", "/api/users/without-server-access/keep", token, map[string]any{"user_uuids": []string{lost}}, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	// Back on the server, then removed again: asked about again.
	activityExec(t, s, "UPDATE service_accounts SET is_active=1,removed_at=NULL WHERE uuid=?", gone1)
	removeAt(time.Now().Add(time.Minute), gone1)
	if got := accessReviewNames(t, a, token)[lost]; got != "due" {
		t.Fatal("a person who lost access again is not waiting", got)
	}
	if w := apiRequest(a, "POST", "/api/users/without-server-access/keep", token, map[string]any{"user_uuids": []string{}}, nil); w.Code != 400 {
		t.Fatal("empty keep accepted", w.Code)
	}
}

// newPeopleFixtureList reads the Users page's people view by uuid.
func newPeopleFixtureList(t *testing.T, a *App, token string) (map[string]map[string]any, float64) {
	t.Helper()
	return peopleFixture{a: a, owner: token}.list(t, "?people=true&page_size=100")
}

// A MUM account is never deleted while it keeps server accounts: deleting a
// person must also delete all of their server accounts still on a server.
func TestDeletingPersonRequiresTheirServerAccounts(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	server := seedServer(t, s)
	kept, gone := seedExternalService(t, s, server, "k1"), seedExternalService(t, s, server, "g1")
	holder, emptied := newPerson(t, s, kept), newPerson(t, s, gone)
	activityExec(t, s, "UPDATE service_accounts SET is_active=0,removed_at=? WHERE uuid=?", utcTimestamp(time.Now()), gone)
	reasons := func(uuids ...string) map[string]string {
		t.Helper()
		body := map[string]any{"request_id": newUUID(), "user_uuids": uuids, "operation": map[string]any{"action": "delete_users"}}
		w := apiRequest(a, "POST", "/api/users/edit/prepare", token, body, nil)
		if w.Code != 201 {
			t.Fatal(w.Code, w.Body.String())
		}
		out := map[string]string{}
		for _, result := range responseData(t, w)["results"].([]any) {
			r := result.(map[string]any)
			reason, _ := r["reason"].(string)
			out[r["uuid"].(string)] = r["outcome"].(string) + ":" + reason
		}
		return out
	}
	if got := reasons(holder); got[holder] != "skipped:keeps_server_accounts" {
		t.Fatal("a person keeping a server account was deletable", got)
	}
	if got := reasons(holder, kept); got[holder] == "skipped:keeps_server_accounts" {
		t.Fatal("a person deleted with their server accounts was refused", got)
	}
	if got := reasons(emptied); got[emptied] == "skipped:keeps_server_accounts" {
		t.Fatal("a person without server access was refused", got)
	}

	// Removing a Plex friendship removes that Plex account from every Plex
	// server, so a sibling with the same Plex ID is going away too.
	owner, _ := s.Authenticate(t.Context(), token)
	var plex []string
	for i := range 2 {
		result, err := s.writer.Exec(`INSERT INTO media_servers(server_nickname,service_type,url,api_key) VALUES(?,'plex','http://fixture.invalid','fixture-secret')`, fmt.Sprintf("plex-review-%d", i))
		if err != nil {
			t.Fatal(err)
		}
		id, _ := result.LastInsertId()
		service := seedService(t, s, id)
		activityExec(t, s, "UPDATE service_accounts SET external_user_id='77',external_username='Sibling' WHERE uuid=?", service)
		plex = append(plex, service)
	}
	friend := newPerson(t, s, plex[0])
	if err := s.LinkServiceAccounts(t.Context(), owner.UUID, friend, plex[1:]); err != nil {
		t.Fatal(err)
	}
	if got := reasons(friend, plex[0]); got[friend] == "skipped:keeps_server_accounts" {
		t.Fatal("a Plex sibling that goes with the friendship kept the person", got)
	}
	other := seedExternalService(t, s, server, "o1")
	if err := s.LinkServiceAccounts(t.Context(), owner.UUID, friend, []string{other}); err != nil {
		t.Fatal(err)
	}
	if got := reasons(friend, plex[0]); got[friend] != "skipped:keeps_server_accounts" {
		t.Fatal("an unselected Jellyfin account did not keep the person", got)
	}
}
