package main

import (
	"net/http/httptest"
	"testing"
)

func TestCreateUserAddsAccountsWithRolesAtomically(t *testing.T) {
	a, s, owner, delegate, user := roleReadFixture(t)
	activityExec(t, s, "INSERT INTO admin_roles(id,name,position) VALUES('mod','Moderator',5),('unimplemented','Unimplemented',4)")
	activityExec(t, s, "INSERT INTO admin_permissions(id,name) VALUES('perm-other','not_implemented')")
	activityExec(t, s, "INSERT INTO admin_role_permissions VALUES('low','admin'),('unimplemented','perm-other')")
	create := func(token string, body map[string]any) *httptest.ResponseRecorder {
		return apiRequest(a, "POST", "/api/users", token, body, nil)
	}
	accounts := func() int {
		var n int
		if err := s.reader.QueryRow("SELECT count(*) FROM user_accounts").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	var snapshot int64
	if err := s.reader.QueryRow("SELECT revision FROM admin_role_state WHERE singleton=1").Scan(&snapshot); err != nil {
		t.Fatal(err)
	}
	before := accounts()
	for name, tc := range map[string]struct {
		body map[string]any
		code int
	}{
		"stale snapshot":         {map[string]any{"username": "stale", "password": invitationPassword, "role_ids": []string{"mod"}, "snapshot_revision": snapshot + 1}, 409},
		"roles without snapshot": {map[string]any{"username": "nosnap", "password": invitationPassword, "role_ids": []string{"mod"}}, 400},
		"repeated role":          {map[string]any{"username": "twice", "password": invitationPassword, "role_ids": []string{"mod", "mod"}, "snapshot_revision": snapshot}, 400},
		"unimplemented":          {map[string]any{"username": "bad-perm", "password": invitationPassword, "role_ids": []string{"mod", "unimplemented"}, "snapshot_revision": snapshot}, 409},
		"missing role":           {map[string]any{"username": "missing", "password": invitationPassword, "role_ids": []string{"mod", "nope"}, "snapshot_revision": snapshot}, 404},
		"taken username":         {map[string]any{"username": "role-reader", "password": invitationPassword}, 409},
		"short password":         {map[string]any{"username": "short", "password": "too-short"}, 400},
		"blank username":         {map[string]any{"username": "  ", "password": invitationPassword}, 400},
		"unknown field":          {map[string]any{"username": "extra", "password": invitationPassword, "is_owner": true}, 400},
	} {
		if w := create(owner, tc.body); w.Code != tc.code {
			t.Fatal(name, w.Code, w.Body.String())
		}
	}
	// A delegate (ceiling 50) cannot grant its own rank, and only the owner
	// gives out Administrator.
	if w := create(delegate, map[string]any{"username": "peer", "password": invitationPassword, "role_ids": []string{"mod", "high"}, "snapshot_revision": snapshot}); w.Code != 403 {
		t.Fatal("delegate granted its own rank", w.Code)
	}
	if w := create(delegate, map[string]any{"username": "junior", "password": invitationPassword, "role_ids": []string{"low"}, "snapshot_revision": snapshot}); w.Code != 403 {
		t.Fatal("delegate granted Administrator", w.Code)
	}
	if accounts() != before {
		t.Fatal("refused creation left an account")
	}

	// Without roles: a plain MUM account that can sign in.
	if w := create(delegate, map[string]any{"username": "  helper  ", "password": invitationPassword}); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := apiRequest(a, "POST", "/api/auth/login", "", map[string]any{"username": "helper", "password": invitationPassword}, nil); w.Code != 200 {
		t.Fatal("created account cannot sign in", w.Code, w.Body.String())
	}
	// With roles: a delegate may hand out a role below its rank. Account
	// changes move the role snapshot, so read it again.
	if err := s.reader.QueryRow("SELECT revision FROM admin_role_state WHERE singleton=1").Scan(&snapshot); err != nil {
		t.Fatal(err)
	}
	if w := create(delegate, map[string]any{"username": "moderator", "password": invitationPassword, "role_ids": []string{"mod"}, "snapshot_revision": snapshot}); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	var roles, audits int
	if err := s.reader.QueryRow(`SELECT (SELECT count(*) FROM admin_privileges g JOIN user_accounts u ON u.uuid=g.user_uuid WHERE u.local_username='moderator' AND g.role_id='mod'),
	 (SELECT count(*) FROM audit_events WHERE action='account.create' AND details LIKE '%target_uuid%')`).Scan(&roles, &audits); err != nil {
		t.Fatal(err)
	}
	if roles != 1 || audits != 2 {
		t.Fatal("role or audit missing", roles, audits)
	}

	// Someone without Administrator cannot create accounts.
	activityExec(t, s, "DELETE FROM admin_privileges WHERE user_uuid=?", user)
	if w := create(delegate, map[string]any{"username": "nobody", "password": invitationPassword}); w.Code != 403 {
		t.Fatal("non-administrator created an account", w.Code)
	}
	// The old administrator endpoints are gone.
	if w := apiRequest(a, "GET", "/api/admins", owner, nil, nil); w.Code != 404 {
		t.Fatal("admin list still served", w.Code)
	}
}
