package main

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

// peopleFixture makes a MUM account with server accounts on two servers, an
// account made by media server sign-in with one, and one server account
// nobody has linked.
type peopleFixture struct {
	a                                     *App
	s                                     *Store
	owner                                 string
	person, signedIn                      string
	plexAccount, jellyAccount, signedInSA string
	unlinked                              string
	first, second                         int64
}

func newPeopleFixture(t *testing.T) peopleFixture {
	t.Helper()
	a, s, owner, _, _ := roleReadFixture(t)
	p, _ := s.Authenticate(t.Context(), owner)
	first := seedServer(t, s)
	activityExec(t, s, "UPDATE media_servers SET server_nickname='Media Box' WHERE id=?", first)
	second := seedServer(t, s)
	activityExec(t, s, "UPDATE media_servers SET server_nickname='Second Box' WHERE id=?", second)
	activityExec(t, s, "INSERT INTO media_libraries(server_id,external_id,name) VALUES(?,'lib','Movies')", first)
	f := peopleFixture{a: a, s: s, owner: owner, first: first, second: second}
	var err error
	if f.person, err = s.CreateAccount(t.Context(), p.UUID, "helloworld", "fixture-hash", false); err != nil {
		t.Fatal(err)
	}
	if f.signedIn, err = s.CreateAccount(t.Context(), p.UUID, "signed-in", "fixture-hash", false); err != nil {
		t.Fatal(err)
	}
	activityExec(t, s, "UPDATE user_accounts SET password_hash=NULL,local_username=NULL WHERE uuid=?", f.signedIn)
	f.jellyAccount, f.plexAccount, f.signedInSA, f.unlinked = seedService(t, s, first), seedService(t, s, second), seedService(t, s, first), seedService(t, s, first)
	for uuid, name := range map[string]string{f.jellyAccount: "hello.w", f.plexAccount: "hw_second", f.signedInSA: "signer", f.unlinked: "loner"} {
		activityExec(t, s, "UPDATE service_accounts SET external_username=? WHERE uuid=?", name, uuid)
	}
	activityExec(t, s, `UPDATE service_accounts SET allowed_library_ids='["lib"]' WHERE uuid=?`, f.jellyAccount)
	activityExec(t, s, "INSERT INTO service_account_badges(service_uuid,badge) VALUES(?,'downloads')", f.jellyAccount)
	if err := s.LinkServiceAccounts(t.Context(), p.UUID, f.person, []string{f.jellyAccount, f.plexAccount}); err != nil {
		t.Fatal(err)
	}
	if err := s.LinkServiceAccounts(t.Context(), p.UUID, f.signedIn, []string{f.signedInSA}); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f peopleFixture) list(t *testing.T, query string) (map[string]map[string]any, float64) {
	t.Helper()
	w := apiRequest(f.a, "GET", "/api/users"+query, f.owner, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var body struct {
		Data []map[string]any `json:"data"`
		Meta struct {
			Pagination struct {
				Total float64 `json:"total_items"`
			} `json:"pagination"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	found := map[string]map[string]any{}
	for _, row := range body.Data {
		found[row["uuid"].(string)] = row
	}
	return found, body.Meta.Pagination.Total
}

// The people view lists each person once with their server accounts inside,
// and server accounts on their own only while nobody has linked them.
func TestPendingInvitationOnPeopleServerAndProfile(t *testing.T) {
	f := newPeopleFixture(t)
	activityExec(t, f.s, `UPDATE service_accounts SET is_active=0,service_settings='{"invitation_pending":true}' WHERE uuid=?`, f.plexAccount)
	activityExec(t, f.s, "UPDATE service_accounts SET is_active=0 WHERE uuid=?", f.jellyAccount)
	found, _ := f.list(t, "?people=true&page_size=100")
	states := map[string]any{}
	for _, raw := range found[f.person]["servers"].([]any) {
		item := raw.(map[string]any)
		states[item["uuid"].(string)] = item["access_state"]
	}
	if len(states) != 2 || states[f.plexAccount] != "invitation_pending" || states[f.jellyAccount] != nil || found[f.person]["access_state"] != nil {
		t.Fatal("wrong pending server", states)
	}
	profile := func() map[string]any {
		return responseData(t, apiRequest(f.a, "GET", "/api/users/"+f.plexAccount, f.owner, nil, nil))
	}
	if profile()["access_state"] != "invitation_pending" {
		t.Fatal("missing profile status")
	}
	page := responseData(t, apiRequest(f.a, "GET", "/api/servers/"+strconv.FormatInt(f.second, 10)+"/accounts", f.owner, nil, nil))
	items := page["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["access_state"] != "invitation_pending" {
		t.Fatal("missing server status")
	}
	activityExec(t, f.s, "UPDATE service_accounts SET is_active=1 WHERE uuid=?", f.plexAccount)
	if profile()["access_state"] != nil {
		t.Fatal("accepted account still pending")
	}
}

func TestPeopleViewOneCardPerPerson(t *testing.T) {
	f := newPeopleFixture(t)
	found, total := f.list(t, "?people=true&page_size=100")
	for _, uuid := range []string{f.person, f.signedIn, f.unlinked} {
		if found[uuid] == nil {
			t.Fatal("missing card", uuid, found)
		}
	}
	for _, uuid := range []string{f.jellyAccount, f.plexAccount, f.signedInSA} {
		if found[uuid] != nil {
			t.Fatal("a linked server account has its own card", uuid)
		}
	}
	if int(total) != len(found) {
		t.Fatal("the count should count cards", total, len(found))
	}
	servers, _ := found[f.person]["servers"].([]any)
	if len(servers) != 2 {
		t.Fatal("servers", found[f.person]["servers"])
	}
	first := servers[0].(map[string]any)
	if first["uuid"] != f.jellyAccount || first["server_nickname"] != "Media Box" || first["username"] != "hello.w" || first["service_type"] != "jellyfin" {
		t.Fatal("first server", first)
	}
	if libraries, _ := first["libraries"].([]any); len(libraries) != 1 || libraries[0] != "Movies" {
		t.Fatal("libraries", first["libraries"])
	}
	if badges, _ := first["badges"].([]any); len(badges) != 1 {
		t.Fatal("badges", first["badges"])
	}
	if _, has := found[f.unlinked]["servers"]; has {
		t.Fatal("an unlinked server account has no servers list")
	}
}

// The Server filter and search reach a person's server accounts, but not
// removed ones.
func TestPeopleViewFiltersReachServers(t *testing.T) {
	f := newPeopleFixture(t)
	if found, _ := f.list(t, "?people=true&server_id="+jsonNumber(f.second)); found[f.person] == nil || len(found) != 1 {
		t.Fatal("server filter", found)
	}
	if found, _ := f.list(t, "?people=true&search=hw_second"); found[f.person] == nil {
		t.Fatal("search by a linked username", found)
	}
	activityExec(t, f.s, "UPDATE service_accounts SET removed_at='2026-12-01T00:00:00Z' WHERE uuid=?", f.plexAccount)
	if found, _ := f.list(t, "?people=true&search=hw_second"); len(found) != 0 {
		t.Fatal("a removed account still matched", found)
	}
}

// Without the people view the list is unchanged for the screens that read it.
func TestUsersListUnchangedWithoutPeople(t *testing.T) {
	f := newPeopleFixture(t)
	found, _ := f.list(t, "?page_size=100")
	if found[f.jellyAccount] == nil || found[f.signedIn] != nil {
		t.Fatal("plain list changed", found)
	}
	for _, row := range found {
		if _, has := row["servers"]; has {
			t.Fatal("servers outside the people view")
		}
	}
}

// Roles are MUM's, so they show on the Users page (a linked account under its
// person, an unlinked one on its own) but never on a server's Users list.
func TestRolesShowOnUsersPageNotServerList(t *testing.T) {
	f := newPeopleFixture(t)
	p, _ := f.s.Authenticate(t.Context(), f.owner)
	body := membershipBody(p.UUID, roleRevision(t, f.s), "assign", adminRoleTarget{f.person, 1}, adminRoleTarget{f.unlinked, 1})
	if w := apiRequest(f.a, "POST", "/api/admin-roles/low/memberships", f.owner, body, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	found, _ := f.list(t, "?people=true&page_size=100")
	for _, uuid := range []string{f.person, f.unlinked} {
		roles, _ := found[uuid]["roles"].([]any)
		if len(roles) != 1 || roles[0].(map[string]any)["id"] != "low" {
			t.Fatalf("Users page roles for %s: %v", uuid, found[uuid]["roles"])
		}
	}
	w := apiRequest(f.a, "GET", "/api/servers/"+jsonNumber(f.first)+"/accounts", f.owner, nil, nil)
	var out struct {
		Data struct {
			Items []map[string]any `json:"items"`
		} `json:"data"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || len(out.Data.Items) == 0 {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, item := range out.Data.Items {
		if _, has := item["roles"]; has {
			t.Fatalf("roles on the server's Users list: %v", item)
		}
	}
}

func jsonNumber(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// A person's server accounts carry their picture when the server has one, so
// every place that lists them can show it.
func TestPeopleViewServerPictures(t *testing.T) {
	f := newPeopleFixture(t)
	activityExec(t, f.s, "UPDATE media_servers SET is_active=1 WHERE id IN (?,?)", f.first, f.second)
	activityExec(t, f.s, "UPDATE service_accounts SET external_user_id='j1',external_avatar_url='tag1' WHERE uuid=?", f.jellyAccount)
	found, _ := f.list(t, "?people=true")
	pictures := map[string]any{}
	for _, raw := range found[f.person]["servers"].([]any) {
		server := raw.(map[string]any)
		pictures[server["uuid"].(string)] = server["avatar_url"]
	}
	if url, _ := pictures[f.jellyAccount].(string); !strings.HasPrefix(url, "/api/user-avatars/") {
		t.Fatalf("picture %v", pictures)
	}
	if pictures[f.plexAccount] != nil {
		t.Fatalf("an account without a picture got %v", pictures[f.plexAccount])
	}
}
