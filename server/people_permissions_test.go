package main

import (
	"slices"
	"strings"
	"testing"
)

type delegateFixture struct {
	a          *App
	s          *Store
	owner      string // the owner's UUID
	ownerToken string
}

func newDelegateFixture(t *testing.T) delegateFixture {
	t.Helper()
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	owner, err := s.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	return delegateFixture{a, s, owner.UUID, token}
}

// role adds a role straight to the database, so a test can set up what the
// rules under test wouldn't allow.
func (f delegateFixture) role(t *testing.T, id string, position int, permissions ...string) string {
	t.Helper()
	activityExec(t, f.s, "INSERT INTO admin_roles(id,name,position) VALUES(?,?,?)", id, id, position)
	for _, p := range permissions {
		activityExec(t, f.s, "INSERT INTO admin_role_permissions VALUES(?,?)", id, p)
	}
	return id
}

func (f delegateFixture) person(t *testing.T, name string, roles ...string) string {
	t.Helper()
	id, err := f.s.CreateAccount(t.Context(), f.owner, name, "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range roles {
		activityExec(t, f.s, "INSERT INTO admin_privileges(user_uuid,role_id) VALUES(?,?)", id, role)
	}
	return id
}

// holder adds a person whose only role has these permissions, at rank 40.
func (f delegateFixture) holder(t *testing.T, name string, permissions ...string) (string, string) {
	t.Helper()
	id := f.person(t, name, f.role(t, "role-"+name, 40, permissions...))
	session, err := f.s.issueSession(t.Context(), id, false)
	if err != nil {
		t.Fatal(err)
	}
	return session.Access, id
}

func (f delegateFixture) call(method, path, token string, body any) (int, string) {
	w := apiRequest(f.a, method, path, token, body, nil)
	return w.Code, w.Body.String()
}

func TestManagePermissionsHoldExactlyTheirParts(t *testing.T) {
	for manage, parts := range map[string][]string{
		"manage_users":         {"view_users", "create_users", "edit_users", "link_accounts", "delete_users"},
		"manage_roles":         {"view_roles", "create_roles", "edit_roles", "delete_roles", "assign_roles", "edit_everyone"},
		"manage_invites":       {"view_invites", "create_invites", "edit_invites", "revoke_invites", "settle_sign_ups"},
		"manage_subscriptions": {"view_subscriptions", "edit_plans", "manage_members", "payment_settings"},
		"manage_streams":       {"view_streams", "stop_streams"},
		"manage_history":       {"view_history", "delete_history", "import_history"},
		"manage_libraries":     {"view_libraries", "sync_libraries"},
		"manage_media_servers": {"view_media_servers", "edit_media_servers", "remove_media_servers", "auto_languages"},
		"manage_arr_apps":      {"view_arr_apps", "edit_arr_apps", "remove_arr_apps", "keep_searching", "stuck_downloads"},
		"manage_settings":      {"general_settings", "sign_in_settings", "discover_settings", "integrations_destinations", "system_settings", "view_logs"},
	} {
		got := slices.Clone(permissionByName(manage).Includes)
		slices.Sort(got)
		slices.Sort(parts)
		if !slices.Equal(got, parts) {
			t.Error(manage, got)
		}
		for _, part := range parts {
			if p := permissionByName(part); !p.RolesOnly || !p.NeedsPassword {
				t.Error(part, "must be given by a role and need a password")
			}
		}
	}
}

func TestRolePermissionsAreGivenOnlyByThoseWhoHaveThem(t *testing.T) {
	f := newDelegateFixture(t)
	f.role(t, "low", 10, "advanced_requests")
	token, actor := f.holder(t, "editor", "manage_roles", "view_requests")
	values := func(position int, permissions ...string) map[string]any {
		return roleChangeBody(actor, roleRevision(t, f.s), roleChangeValues("Changed", position, permissions...))
	}
	for _, c := range []struct {
		name, method, path string
		body               map[string]any
		code               string
	}{
		{"create with one not held", "POST", "/api/admin-roles", values(20, "view_users"), "PERMISSION_NOT_HELD"},
		{"create with Administrator", "POST", "/api/admin-roles", values(20, "admin"), "FORBIDDEN"},
		{"create at the own rank", "POST", "/api/admin-roles", values(40), "FORBIDDEN"},
		{"add one not held", "PUT", "/api/admin-roles/low", values(10, "advanced_requests", "edit_users"), "PERMISSION_NOT_HELD"},
		{"take away one not held", "PUT", "/api/admin-roles/low", values(10), "PERMISSION_NOT_HELD"},
		{"own role", "PUT", "/api/admin-roles/role-editor", values(40, "manage_roles", "view_requests", "view_users"), "FORBIDDEN"},
	} {
		if status, body := f.call(c.method, c.path, token, c.body); status != 403 || !strings.Contains(body, `"`+c.code+`"`) {
			t.Error(c.name, status, body)
		}
	}
	if status, body := f.call("PUT", "/api/admin-roles/low", token, values(10, "advanced_requests", "view_requests")); status != 200 {
		t.Error("keep one not held", status, body)
	}
	if status, body := f.call("POST", "/api/admin-roles", token, roleChangeBody(actor, roleRevision(t, f.s), roleChangeValues("New", 20, "view_requests"))); status != 201 {
		t.Error("create with a held one", status, body)
	}
	everyone := func(permissions ...string) (int, string) {
		return f.call("PUT", "/api/admin-roles/everyone", token, map[string]any{"expected_actor_uuid": actor, "snapshot_revision": roleRevision(t, f.s), "permission_ids": permissions})
	}
	if status, body := everyone("request_movies"); status != 403 || !strings.Contains(body, "PERMISSION_NOT_HELD") {
		t.Error("@everyone with one not held", status, body)
	}
}

func TestOneRolePermissionOpensOnlyItsOwnChange(t *testing.T) {
	f := newDelegateFixture(t)
	f.role(t, "low", 10)
	person := f.person(t, "someone")
	for _, permission := range []string{"view_roles", "create_roles", "edit_roles", "delete_roles", "assign_roles", "edit_everyone"} {
		token, actor := f.holder(t, permission, permission)
		if status, body := f.call("GET", "/api/admin-roles", token, nil); status != 200 {
			t.Error(permission, "can't see roles", status, body)
		}
		changes := []struct {
			needs, method, path string
			body                func() any
		}{
			{"create_roles", "POST", "/api/admin-roles", func() any {
				return roleChangeBody(actor, roleRevision(t, f.s), roleChangeValues("New "+permission, 5))
			}},
			{"edit_roles", "PUT", "/api/admin-roles/low", func() any {
				return roleChangeBody(actor, roleRevision(t, f.s), roleChangeValues("Low "+permission, 11))
			}},
			{"assign_roles", "POST", "/api/admin-roles/low/memberships", func() any {
				return membershipBody(actor, roleRevision(t, f.s), "assign", adminRoleTarget{person, 1})
			}},
			{"edit_everyone", "PUT", "/api/admin-roles/everyone", func() any {
				return map[string]any{"expected_actor_uuid": actor, "snapshot_revision": roleRevision(t, f.s), "permission_ids": []string{}}
			}},
			{"delete_roles", "DELETE", "/api/admin-roles/low", func() any {
				return map[string]any{"expected_actor_uuid": actor, "snapshot_revision": roleRevision(t, f.s), "acknowledge_delete": true}
			}},
		}
		for _, c := range changes {
			if status, body := f.call(c.method, c.path, token, c.body()); (status == 403) == (c.needs == permission) {
				t.Errorf("%s holder: %s %s answered %d %s", permission, c.method, c.path, status, body)
			}
		}
		// Every holder starts with the same roles and people.
		activityExec(t, f.s, "DELETE FROM admin_privileges WHERE user_uuid=?", person)
		activityExec(t, f.s, "INSERT OR IGNORE INTO admin_roles(id,name,position) VALUES('low','low',10)")
	}
}

func TestAssigningARoleNeedsItsPermissionsAndRank(t *testing.T) {
	f := newDelegateFixture(t)
	f.role(t, "held", 10, "view_requests")
	f.role(t, "more", 11, "edit_users")
	f.role(t, "deputy", 12, "admin")
	f.role(t, "above", 60)
	token, actor := f.holder(t, "assigner", "assign_roles", "view_requests")
	plain, ranked, administrator := f.person(t, "plain"), f.person(t, "ranked", "above"), f.person(t, "administrator", "deputy")
	for _, c := range []struct {
		name, role, target string
		status             int
	}{
		{"more than the assigner has", "more", plain, 403},
		{"Administrator", "deputy", plain, 403},
		{"a role above", "above", plain, 403},
		{"someone above", "held", ranked, 403},
		{"an administrator ranked below", "held", administrator, 403},
		{"themselves", "held", actor, 403},
		{"someone below", "held", plain, 200},
	} {
		if status, body := f.call("POST", "/api/admin-roles/"+c.role+"/memberships", token, membershipBody(actor, roleRevision(t, f.s), "assign", adminRoleTarget{c.target, 1})); status != c.status {
			t.Error(c.name, status, body)
		}
	}
	// Creating someone with roles follows the same rule.
	creator, _ := f.holder(t, "creator", "create_users")
	body := map[string]any{"username": "made", "password": "a-long-fixture-password", "role_ids": []string{"held"}, "snapshot_revision": roleRevision(t, f.s)}
	if status, answer := f.call("POST", "/api/users", creator, body); status != 403 {
		t.Error("roles given without Assign Roles", status, answer)
	}
	delete(body, "role_ids")
	if status, answer := f.call("POST", "/api/users", creator, body); status != 201 {
		t.Error("creating without roles", status, answer)
	}
}

func TestLinkingReachesNoFurtherThanTheLinker(t *testing.T) {
	f := newDelegateFixture(t)
	service := seedService(t, f.s, seedServer(t, f.s))
	token, _ := f.holder(t, "linker", "link_accounts")
	f.role(t, "more", 10, "review_requests")
	f.role(t, "waiting", 11, "admin")
	plain, more := f.person(t, "plain"), f.person(t, "more", "more")
	if status, body := f.call("GET", "/api/account-links/"+more+"/"+service, token, nil); status != 403 {
		t.Error("someone who can do more than the linker", status, body)
	}
	path := "/api/account-links/" + plain + "/" + service
	read := func() map[string]any { return responseData(t, apiRequest(f.a, "GET", path, token, nil, nil)) }
	activityExec(t, f.s, "INSERT INTO service_account_roles(service_uuid,role_id) VALUES(?,'waiting')", service)
	before := read()
	if before["can_link"] != false {
		t.Error("waiting roles the linker can't give", before)
	}
	if status, body := f.call("PUT", path, token, accountLinkBody(before)); status < 400 {
		t.Error("linked an account with waiting roles", status, body)
	}
	activityExec(t, f.s, "DELETE FROM service_account_roles WHERE service_uuid=?", service)
	if status, body := f.call("PUT", path, token, accountLinkBody(read())); status != 200 {
		t.Error("link below the linker's rank", status, body)
	}
}

func TestEditActionsNeedTheirOwnPermission(t *testing.T) {
	f := newDelegateFixture(t)
	f.role(t, "above", 60)
	f.role(t, "deputy", 10, "admin")
	plain := f.person(t, "plain")
	viewer, _ := f.holder(t, "viewer", "view_users")
	editor, _ := f.holder(t, "editor", "edit_users")
	remover, _ := f.holder(t, "remover", "delete_users")
	prepare := func(token string, operation map[string]any, users ...string) (int, string) {
		return f.call("POST", "/api/users/edit/prepare", token, map[string]any{"request_id": newUUID(), "user_uuids": users, "operation": operation})
	}
	extend, remove := map[string]any{"action": "extend_access", "days": 30}, map[string]any{"action": "delete_users"}
	for _, c := range []struct {
		name, token string
		operation   map[string]any
		status      int
	}{
		{"viewer extends", viewer, extend, 403},
		{"viewer deletes", viewer, remove, 403},
		{"editor extends", editor, extend, 201},
		{"editor deletes", editor, remove, 403},
		{"remover deletes", remover, remove, 201},
		{"remover extends", remover, extend, 403},
	} {
		if status, body := prepare(c.token, c.operation, plain); status != c.status {
			t.Error(c.name, status, body)
		}
	}
	// People at or above the caller's rank, and administrators, are left alone.
	protected := []string{f.person(t, "ranked", "above"), f.person(t, "administrator", "deputy"), f.owner}
	reasons := editReasons(t, f.a, remover, protected, remove)
	for _, user := range protected {
		if reasons[user] == "" {
			t.Error("prepared to delete someone protected", reasons)
		}
	}
}

func TestEditUsersStaysBelowTheCallersRank(t *testing.T) {
	f := newDelegateFixture(t)
	f.role(t, "above", 60)
	f.role(t, "deputy", 10, "admin")
	f.role(t, "low", 10)
	token, self := f.holder(t, "editor", "edit_users")
	below := f.person(t, "below", "low")
	for name, user := range map[string]string{"above": f.person(t, "ranked", "above"), "administrator": f.person(t, "administrator", "deputy"), "themselves": self, "the owner": f.owner} {
		if status, body := f.call("POST", "/api/users/"+user+"/sessions/sign-out", token, nil); status != 403 {
			t.Error("signed out", name, status, body)
		}
		if status, body := f.call("PUT", "/api/users/"+user+"/request-limits", token, map[string]any{"revision": 1, "custom": false}); status != 403 {
			t.Error("changed limits of", name, status, body)
		}
	}
	if status, body := f.call("POST", "/api/users/"+below+"/sessions/sign-out", token, nil); status != 200 {
		t.Error("someone below", status, body)
	}
	if status, _ := f.call("GET", "/api/users/"+below+"/local-credentials", token, nil); status != 403 {
		t.Error("sign-in details are the owner's", status)
	}
}

func TestUserServersShowNamesAndLibrariesButNoAddresses(t *testing.T) {
	f := newDelegateFixture(t)
	activityExec(t, f.s, "UPDATE provider_settings SET enabled=1 WHERE provider_id='jellyfin'")
	activityExec(t, f.s, "INSERT INTO media_servers(id,server_nickname,service_type,url,api_key,is_active) VALUES(1,'Home','jellyfin','http://192.0.2.9:8096','secret-key',1),(2,'Old','jellyfin','http://192.0.2.8:8096','secret-key',0)")
	activityExec(t, f.s, "INSERT INTO media_libraries(internal_id,server_id,external_id,name,library_type,is_available) VALUES('a',1,'m','Movies','movie',1),('b',1,'g','Gone','movie',0)")
	viewer, _ := f.holder(t, "viewer", "view_users")
	editor, _ := f.holder(t, "editor", "edit_users")
	nobody, _ := f.holder(t, "nobody", "view_requests")

	code, body := f.call("GET", "/api/users/servers", viewer, nil)
	if code != 200 || !strings.Contains(body, `"server_nickname":"Home"`) || !strings.Contains(body, "users.libraries.update") {
		t.Fatal(code, body)
	}
	for _, private := range []string{"192.0.2", "secret-key", "server.test"} {
		if strings.Contains(body, private) {
			t.Error("shows", private)
		}
	}
	if !strings.Contains(body, `"effective_active":false,"capabilities":[]`) {
		t.Error("a server that is off offers changes:", body)
	}
	if code, _ = f.call("GET", "/api/users/servers", nobody, nil); code != 403 {
		t.Error("without View Users:", code)
	}
	if code, body = f.call("GET", "/api/users/servers/1/libraries", editor, nil); code != 200 || !strings.Contains(body, "Movies") || strings.Contains(body, "Gone") {
		t.Error(code, body)
	}
	if code, _ = f.call("GET", "/api/users/servers/1/libraries", viewer, nil); code != 403 {
		t.Error("libraries without Edit Users:", code)
	}
	if code, _ = f.call("GET", "/api/users/servers/9/libraries", editor, nil); code != 404 {
		t.Error("unknown server:", code)
	}
}
