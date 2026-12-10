package main

import (
	"maps"
	"strings"
	"testing"
)

func onBehalf(body map[string]any, user string) map[string]any {
	out := maps.Clone(body)
	out["on_behalf_of"] = user
	return out
}

func TestAdministratorsRequestOnBehalfOfSomeone(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	// The person has no request permission of their own; the administrator's
	// authority is what counts.
	member, memberID := requestMember(t, a, s, owner, "member")
	w := request(a, owner, onBehalf(movieRequest, memberID))
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	created := responseData(t, w)["requests"].([]any)[0].(map[string]any)
	if created["mine"] != false {
		t.Fatal("the administrator owns a request made for someone else", created)
	}
	mine := myRequests(t, a, member)
	if len(mine) != 1 || mine[0].(map[string]any)["mine"] != true {
		t.Fatal("the request isn't the person's own", mine)
	}
	var actor, details string
	if err := s.reader.QueryRow("SELECT actor_uuid,details FROM audit_events WHERE action='request.create'").Scan(&actor, &details); err != nil {
		t.Fatal(err)
	}
	owners, _ := s.Authenticate(t.Context(), owner)
	if actor != owners.UUID || !strings.Contains(details, `"on_behalf_of":"`+memberID+`"`) {
		t.Fatal("the audit doesn't say who asked for whom", actor, details)
	}

	// The same title again for the same person is already requested; for
	// another person it's followed.
	if w := request(a, owner, onBehalf(movieRequest, memberID)); w.Code != 409 {
		t.Fatal(w.Code, w.Body.String())
	}
	other, otherID := requestMember(t, a, s, owner, "other")
	if w := request(a, owner, onBehalf(movieRequest, otherID)); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	if mine := myRequests(t, a, other); len(mine) != 1 || mine[0].(map[string]any)["following"] != true {
		t.Fatal(mine)
	}
}

func TestOnlyAdministratorsRequestForOthers(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	tmdb := newTMDBFixture(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies")
	_, otherID := requestMember(t, a, s, owner, "other")
	if w := request(a, member, onBehalf(movieRequest, otherID)); w.Code != 403 {
		t.Fatal(w.Code, w.Body.String())
	}
	if tmdb.hits("/movie/603") != 0 || countRows(t, s, "SELECT count(*) FROM media_requests") != 0 {
		t.Fatal("a refused request for someone else went ahead")
	}
}

func TestOnBehalfNeedsACurrentAccount(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	_, memberID := requestMember(t, a, s, owner, "member")
	for bad, code := range map[any]int{"not-a-uuid": 400, "": 400, 7: 400, "0123abcd-0123-4abc-8abc-0123456789ab": 404} {
		body := maps.Clone(movieRequest)
		body["on_behalf_of"] = bad
		if w := request(a, owner, body); w.Code != code {
			t.Fatal(bad, w.Code, w.Body.String())
		}
	}
	activityExec(t, s, "UPDATE user_accounts SET is_active=0 WHERE uuid=?", memberID)
	if w := request(a, owner, onBehalf(movieRequest, memberID)); w.Code != 404 {
		t.Fatal("a request for a deactivated account", w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM media_requests") != 0 {
		t.Fatal("a refused request was stored")
	}
}
