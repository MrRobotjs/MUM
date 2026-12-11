package main

import (
	"encoding/json"
	"strings"
	"testing"
)

type moveFixture struct {
	a       *App
	s       *Store
	token   string
	from    string
	to      string
	server  int64
	service string
}

func newMoveFixture(t *testing.T) moveFixture {
	t.Helper()
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	owner, _ := s.Authenticate(t.Context(), token)
	from, err := s.CreateAccount(t.Context(), owner.UUID, "move-from", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	to, err := s.CreateAccount(t.Context(), owner.UUID, "move-to", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	server := seedServer(t, s)
	service := seedService(t, s, server)
	activityExec(t, s, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'owner','2026-01-01T00:00:00Z')", from, service)
	return moveFixture{a: a, s: s, token: token, from: from, to: to, server: server, service: service}
}

func (f moveFixture) path(user string) string {
	return "/api/account-links/" + user + "/" + f.service
}

func (f moveFixture) read(t *testing.T, token string) map[string]any {
	t.Helper()
	return responseData(t, apiRequest(f.a, "GET", f.path(f.to), token, nil, nil))
}

func moveBody(record map[string]any) map[string]any {
	body := accountLinkBody(record)
	body["expected_owner_uuid"] = record["owner_uuid"]
	return body
}

func (f moveFixture) owner(t *testing.T) string {
	t.Helper()
	var owner string
	if err := f.s.reader.QueryRow("SELECT user_uuid FROM service_links WHERE service_uuid=? AND link_kind='owner'", f.service).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	return owner
}

func TestMoveServerAccountBetweenMUMAccounts(t *testing.T) {
	f := newMoveFixture(t)
	other := seedService(t, f.s, f.server)
	activityExec(t, f.s, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'owner','2026-01-01T00:00:00Z')", f.from, other)
	for i, service := range []string{f.service, f.service, other} {
		activityExec(t, f.s, `INSERT INTO media_activity_history(server_id,external_session_id,service_uuid,owner_uuid,item_id,media_type,title,first_seen_at,last_seen_at,ended_at,end_reason,paused) VALUES(?,?,?,?,'item','movie','Movie','2026','2026','2026','not_observed',0)`, f.server, "s"+string(rune('a'+i)), service, f.from)
	}
	record := f.read(t, f.token)
	if record["can_move"] != true || record["owner_uuid"] != f.from || record["can_link"] != false {
		t.Fatal(record)
	}
	w := apiRequest(f.a, "POST", f.path(f.to)+"/move", f.token, moveBody(record), nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	after := responseData(t, w)
	if after["can_unlink"] != true || after["link_revision"] == record["link_revision"] {
		t.Fatal(after)
	}
	if got := f.owner(t); got != f.to {
		t.Fatal("owner", got)
	}
	var moved, kept, audits int
	if err := f.s.reader.QueryRow("SELECT count(*) FROM media_activity_history WHERE service_uuid=? AND owner_uuid=?", f.service, f.to).Scan(&moved); err != nil {
		t.Fatal(err)
	}
	if err := f.s.reader.QueryRow("SELECT count(*) FROM media_activity_history WHERE service_uuid=? AND owner_uuid=?", other, f.from).Scan(&kept); err != nil {
		t.Fatal(err)
	}
	if err := f.s.reader.QueryRow("SELECT count(*) FROM audit_events WHERE action='service.move'").Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if moved != 2 || kept != 1 || audits != 1 {
		t.Fatal(moved, kept, audits)
	}
	// The audit entry says which server account moved and between whom.
	var details string
	if err := f.s.reader.QueryRow("SELECT details FROM audit_events WHERE action='service.move'").Scan(&details); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(details), &got); err != nil || got["service_uuid"] != f.service || got["from"] != f.from || got["to"] != f.to || len(got) != 3 {
		t.Fatal("audit details", details, err)
	}
}

func TestMoveRefusesStaleOwnerAndRevisions(t *testing.T) {
	f := newMoveFixture(t)
	record := f.read(t, f.token)
	wrong := moveBody(record)
	wrong["expected_owner_uuid"] = f.to
	if w := apiRequest(f.a, "POST", f.path(f.to)+"/move", f.token, wrong, nil); w.Code != 409 {
		t.Fatal("wrong owner", w.Code, w.Body.String())
	}
	if w := apiRequest(f.a, "POST", f.path(f.to)+"/move", f.token, moveBody(record), nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := apiRequest(f.a, "POST", f.path(f.to)+"/move", f.token, moveBody(record), nil); w.Code != 409 {
		t.Fatal("replayed move", w.Code, w.Body.String())
	}
}

func TestMoveRefusesDelegateTarget(t *testing.T) {
	f := newMoveFixture(t)
	activityExec(t, f.s, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'delegate','2026-01-01T00:00:00Z')", f.to, f.service)
	record := f.read(t, f.token)
	if record["can_move"] != false {
		t.Fatal(record)
	}
	if w := apiRequest(f.a, "POST", f.path(f.to)+"/move", f.token, moveBody(record), nil); w.Code != 409 {
		t.Fatal(w.Code, w.Body.String())
	}
	if f.owner(t) != f.from {
		t.Fatal("owner changed")
	}
}

func TestMoveNeedsAuthorityOverBothAccounts(t *testing.T) {
	a, s, ownerToken, token, actor := roleReadFixture(t)
	owner, _ := s.Authenticate(t.Context(), ownerToken)
	member, err := s.CreateAccount(t.Context(), owner.UUID, "move-member", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	peer, err := s.CreateAccount(t.Context(), owner.UUID, "move-peer", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.AssignAdminRole(t.Context(), owner.UUID, peer, "high"); err != nil {
		t.Fatal(err)
	}
	server := seedServer(t, s)
	for _, from := range []string{owner.UUID, peer, actor} {
		service := seedService(t, s, server)
		activityExec(t, s, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'owner','2026-01-01T00:00:00Z')", from, service)
		path := "/api/account-links/" + member + "/" + service
		record := responseData(t, apiRequest(a, "GET", path, token, nil, nil))
		if record["can_move"] != false {
			t.Fatal("protected source offered", from, record)
		}
		body := moveBody(record)
		body["expected_owner_uuid"] = from
		if w := apiRequest(a, "POST", path+"/move", token, body, nil); w.Code != 409 && w.Code != 403 {
			t.Fatal("protected source moved", from, w.Code, w.Body.String())
		}
	}
	// A protected target is refused even though the source is an ordinary member.
	service := seedService(t, s, server)
	activityExec(t, s, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'owner','2026-01-01T00:00:00Z')", member, service)
	if w := apiRequest(a, "GET", "/api/account-links/"+peer+"/"+service, token, nil, nil); w.Code != 403 {
		t.Fatal("protected target", w.Code)
	}
	// Between two ordinary members the delegated administrator may move.
	other, err := s.CreateAccount(t.Context(), owner.UUID, "move-other", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/account-links/" + other + "/" + service
	record := responseData(t, apiRequest(a, "GET", path, token, nil, nil))
	if record["can_move"] != true {
		t.Fatal(record)
	}
	if w := apiRequest(a, "POST", path+"/move", token, moveBody(record), nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestMoveAsksBeforeRemovingLastSignIn(t *testing.T) {
	f := newMoveFixture(t)
	activityExec(t, f.s, "UPDATE user_accounts SET password_hash=NULL WHERE uuid=?", f.from)
	record := f.read(t, f.token)
	if record["move_last_sign_in"] != true || record["can_move"] != true {
		t.Fatal(record)
	}
	w := apiRequest(f.a, "POST", f.path(f.to)+"/move", f.token, moveBody(record), nil)
	if w.Code != 409 || !strings.Contains(w.Body.String(), "LAST_SIGN_IN_ACKNOWLEDGEMENT_REQUIRED") {
		t.Fatal(w.Code, w.Body.String())
	}
	body := moveBody(record)
	body["acknowledge_last_sign_in"] = true
	if w := apiRequest(f.a, "POST", f.path(f.to)+"/move", f.token, body, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestMoveKeepsPlayInProgressWhole(t *testing.T) {
	f := newMoveFixture(t)
	activityExec(t, f.s, `INSERT INTO media_activity_history(id,server_id,external_session_id,service_uuid,owner_uuid,item_id,media_type,title,first_seen_at,last_seen_at,paused) VALUES(77,?,'live',?,?,'item','movie','Movie','2026','2026',0)`, f.server, f.service, f.from)
	activityExec(t, f.s, `INSERT INTO media_activity_current(server_id,external_session_id,history_id) VALUES(?,'live',77)`, f.server)
	record := f.read(t, f.token)
	if w := apiRequest(f.a, "POST", f.path(f.to)+"/move", f.token, moveBody(record), nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var owner string
	var ended bool
	if err := f.s.reader.QueryRow("SELECT owner_uuid,ended_at IS NOT NULL FROM media_activity_history WHERE id=77").Scan(&owner, &ended); err != nil || owner != f.to || ended {
		t.Fatal(owner, ended, err)
	}
}
