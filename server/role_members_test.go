package main

import (
	"testing"
)

// Roles go to anyone: a MUM account without a password, or a server account
// without a MUM account, which keeps the role until it gets one.
func TestRolesGoToAnyone(t *testing.T) {
	a, s, owner, _, _ := roleReadFixture(t)
	p, _ := s.Authenticate(t.Context(), owner)
	passwordless, err := s.CreateAccount(t.Context(), p.UUID, "no-password", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	activityExec(t, s, "UPDATE user_accounts SET password_hash=NULL WHERE uuid=?", passwordless)
	service := seedService(t, s, seedServer(t, s))
	candidates := responseData(t, apiRequest(a, "GET", "/api/admin-roles/low/candidates", owner, nil, nil))
	found := map[string]map[string]any{}
	for _, value := range candidates["candidates"].([]any) {
		c := value.(map[string]any)
		found[c["uuid"].(string)] = c
	}
	if found[passwordless] == nil || found[passwordless]["has_password"] != false {
		t.Fatal("passwordless account not offered", candidates)
	}
	if found[service] == nil || found[service]["service_type"] == nil || found[service]["server_nickname"] == nil {
		t.Fatal("server account not offered", candidates)
	}
	if found[p.UUID] == nil {
		t.Fatal("owner not offered a role without permissions")
	}
	body := membershipBody(p.UUID, roleRevision(t, s), "assign", adminRoleTarget{passwordless, 1}, adminRoleTarget{service, 1})
	if w := apiRequest(a, "POST", "/api/admin-roles/low/memberships", owner, body, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	members := responseData(t, apiRequest(a, "GET", "/api/admin-roles/low/users", owner, nil, nil))
	if members["total"].(float64) != 2 {
		t.Fatal(members)
	}
	// The owner is never offered a role with permissions.
	high := responseData(t, apiRequest(a, "GET", "/api/admin-roles/high/candidates", owner, nil, nil))
	for _, value := range high["candidates"].([]any) {
		if value.(map[string]any)["uuid"] == p.UUID {
			t.Fatal("owner offered an administrator role")
		}
	}
	if err := s.LinkServiceAccounts(t.Context(), p.UUID, passwordless, []string{service}); err != nil {
		t.Fatal(err)
	}
	var waiting int
	if err := s.reader.QueryRow("SELECT count(*) FROM service_account_roles").Scan(&waiting); err != nil || waiting != 0 {
		t.Fatal("role stayed on the linked server account", waiting, err)
	}
}
