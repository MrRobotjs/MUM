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

// Account type, sign-in and Discord choose among MUM accounts only.
func TestPeopleViewAccountFilters(t *testing.T) {
	f := newPeopleFixture(t)
	activityExec(t, f.s, "UPDATE user_accounts SET last_login_at='2026-12-01T00:00:00Z',discord_user_id='80351110224678912' WHERE uuid=?", f.signedIn)
	for query, want := range map[string]map[string]bool{
		"user_type=mum":         {f.person: true, f.signedIn: true, f.unlinked: false},
		"account_type=username": {f.person: true, f.signedIn: false, f.unlinked: false},
		"account_type=server":   {f.person: false, f.signedIn: true, f.unlinked: false},
		"signed_in=true":        {f.person: false, f.signedIn: true, f.unlinked: false},
		"signed_in=false":       {f.person: true, f.signedIn: false, f.unlinked: false},
		"discord=linked":        {f.person: false, f.signedIn: true, f.unlinked: false},
		"discord=not_linked":    {f.person: true, f.signedIn: false, f.unlinked: false},
	} {
		found, total := f.list(t, "?people=true&page_size=100&"+query)
		for uuid, listed := range want {
			if (found[uuid] != nil) != listed {
				t.Errorf("%s: %s listed %v, want %v", query, uuid, !listed, listed)
			}
		}
		if int(total) != len(found) {
			t.Error(query, "counts", total, "and lists", len(found))
		}
	}
	for query, code := range map[string]string{"account_type=plex": "INVALID_ACCOUNT_TYPE", "signed_in=yes": "INVALID_SIGNED_IN", "discord=yes": "INVALID_DISCORD_FILTER", "user_type=all": "INVALID_USER_TYPE"} {
		if w := apiRequest(f.a, "GET", "/api/users?people=true&"+query, f.owner, nil, nil); w.Code != 400 || !strings.Contains(w.Body.String(), code) {
			t.Error(query, w.Code, w.Body.String())
		}
	}
}

// A person's plays are those MUM saw and those imported for any of their
// accounts; each server account names its own latest title.
func TestPeopleViewPlays(t *testing.T) {
	f := newPeopleFixture(t)
	play := func(server int64, service, title, at, until, ip string) {
		activityExec(t, f.s, `INSERT INTO media_activity_history(server_id,external_session_id,service_uuid,owner_uuid,item_id,media_type,title,parent_title,parent_item_id,first_seen_at,last_seen_at,paused,ip_address) VALUES(?,?,?,?,'item','episode',?,'A Show','show',?,?,0,?)`,
			server, title, service, f.person, title, at, until, ip)
	}
	play(f.first, f.jellyAccount, "Older", "2026-12-01T10:00:00.000000000Z", "2026-12-01T10:10:00.000000000Z", "192.0.2.1")
	play(f.first, f.jellyAccount, "Newer", "2026-12-02T10:00:00.000000000Z", "2026-12-02T10:05:00.000000000Z", "192.0.2.2")
	activityExec(t, f.s, `INSERT INTO history_imports(server_id,entry_key,imported_at,account_id,item_id,title,media_type,viewed_at) SELECT server_id,'k','2026-12-09T00:00:00.000000000Z',external_user_id,'m','A Film','movie','2026-12-03T00:00:00.000000000Z' FROM service_accounts WHERE uuid=?`, f.plexAccount)
	found, _ := f.list(t, "?people=true&page_size=100")
	person := found[f.person]
	last, _ := person["last_played"].(map[string]any)
	if person["plays"] != 3.0 || person["watch_seconds"] != 900.0 || person["last_ip"] != "192.0.2.2" || last["title"] != "A Film" || last["parent_title"] != nil {
		t.Fatal(person["plays"], person["watch_seconds"], person["last_ip"], last)
	}
	titles := map[string]any{}
	for _, raw := range person["servers"].([]any) {
		account := raw.(map[string]any)
		last, _ := account["last_played"].(map[string]any)
		titles[account["uuid"].(string)] = last["title"]
	}
	if titles[f.jellyAccount] != "Newer" || titles[f.plexAccount] != "A Film" {
		t.Fatal(titles)
	}
	if quiet := found[f.signedIn]; quiet["plays"] != 0.0 || quiet["watch_seconds"] != 0.0 || quiet["last_played"] != nil || quiet["last_ip"] != nil {
		t.Fatal(quiet)
	}
}

// Without View History and See IP Addresses the list keeps quiet about what
// people watched and from where.
func TestPeopleViewPlaysNeedPermission(t *testing.T) {
	f := newDelegateFixture(t)
	list := func(token string) map[string]any {
		t.Helper()
		code, body := f.call("GET", "/api/users?people=true&user_type=owner", token, nil)
		var out struct {
			Data []map[string]any `json:"data"`
		}
		if code != 200 || json.Unmarshal([]byte(body), &out) != nil || len(out.Data) != 1 {
			t.Fatal(code, body)
		}
		return out.Data[0]
	}
	server := seedServer(t, f.s)
	service := seedService(t, f.s, server)
	activityExec(t, f.s, `INSERT INTO media_activity_history(server_id,external_session_id,service_uuid,owner_uuid,item_id,media_type,title,first_seen_at,last_seen_at,paused,ip_address)
 SELECT ?,'s',?,uuid,'item','movie','A Film','2026-12-01T10:00:00.000000000Z','2026-12-01T10:10:00.000000000Z',0,'192.0.2.1' FROM user_accounts WHERE kind='owner'`, server, service)
	plain, _ := f.holder(t, "plain", "view_users")
	watcher, _ := f.holder(t, "watcher", "view_users", "view_history")
	locator, _ := f.holder(t, "locator", "view_users", "see_ip_addresses")
	if got := list(plain); got["plays"] != nil || got["watch_seconds"] != nil || got["last_played"] != nil || got["last_ip"] != nil {
		t.Error("View Users alone shows", got["plays"], got["last_played"], got["last_ip"])
	}
	if got := list(watcher); got["plays"] != 1.0 || got["last_played"] == nil || got["last_ip"] != nil {
		t.Error("View History shows", got["plays"], got["last_played"], got["last_ip"])
	}
	if got := list(locator); got["plays"] != nil || got["last_played"] != nil || got["last_ip"] != "192.0.2.1" {
		t.Error("See IP Addresses shows", got["plays"], got["last_played"], got["last_ip"])
	}
}
