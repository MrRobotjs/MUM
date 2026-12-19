package main

import (
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type yourAccount struct {
	service   string
	verified  bool
	dismissed bool
}

func yourAccounts(t *testing.T, a *App, token string) []yourAccount {
	t.Helper()
	w := apiRequest(a, "GET", "/api/users/your-accounts", token, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var out []yourAccount
	for _, item := range responseData(t, w)["accounts"].([]any) {
		v := item.(map[string]any)
		out = append(out, yourAccount{v["service_uuid"].(string), v["verified"].(bool), v["dismissed"].(bool)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].service < out[j].service })
	return out
}

// The MUM owner is asked about each server's owner account, or the account
// MUM's key belongs to; where a service tells neither (Jellyfin, Emby), about
// its administrators. A Plex owner account is checked in advance when its
// Plex ID is the one the MUM owner signed in to Plex with. Nothing links
// until the owner accepts, a dismissed account stays listed to be restored,
// and administrators never see the list.
func TestYourAccountsAreServerOwnersAndKeyHolders(t *testing.T) {
	a, s, token, adminToken, _ := roleReadFixture(t)
	owner, _ := s.Authenticate(t.Context(), token)
	server := func(kind string) int64 {
		result, err := s.writer.Exec(`INSERT INTO media_servers(server_nickname,service_type,url,api_key) VALUES(?,?,'http://fixture.invalid','fixture-secret')`, kind+"-"+newUUID()[:6], kind)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := result.LastInsertId()
		return id
	}
	account := func(server int64, external, standing string) string {
		service := seedExternalService(t, s, server, external)
		activityExec(t, s, "UPDATE service_accounts SET server_standing=nullif(?,'') WHERE uuid=?", standing, service)
		return service
	}
	jellyfin, komga, plexServer := server("jellyfin"), server("komga"), server("plex")
	admin1, admin2 := account(jellyfin, "j1", "admin"), account(jellyfin, "j2", "admin")
	account(jellyfin, "j3", "")
	keyHolder := account(komga, "k1", "key")
	account(komga, "k2", "admin") // the key holder is known, so other admins are not asked about
	plexOwner := account(plexServer, plexOwnerAccountID, "owner")
	activityExec(t, s, "UPDATE service_accounts SET external_account_id='9001' WHERE uuid=?", plexOwner)
	now := utcTimestamp(time.Now())
	activityExec(t, s, `INSERT INTO plex_authorizations(id,owner_uuid,browser_hash,status,account_id,expires_at,poll_after,created_at,updated_at) VALUES(?,?,'fixture','consumed','9001',?,?,?,?)`, newUUID(), owner.UUID, now, now, now, now)
	holder := newPerson(t, s, keyHolder)
	removed := account(jellyfin, "j4", "admin")
	activityExec(t, s, "UPDATE service_accounts SET is_active=0,removed_at=? WHERE uuid=?", now, removed)
	mine := account(komga, "k3", "admin")
	if err := s.LinkServiceAccounts(t.Context(), owner.UUID, owner.UUID, []string{mine}); err != nil {
		t.Fatal(err)
	}

	want := []yourAccount{{admin1, false, false}, {admin2, false, false}, {keyHolder, false, false}, {plexOwner, true, false}}
	sort.Slice(want, func(i, j int) bool { return want[i].service < want[j].service })
	if got := yourAccounts(t, a, token); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("listed\n got %v\nwant %v", got, want)
	}
	if w := apiRequest(a, "GET", "/api/users/your-accounts", adminToken, nil, nil); w.Code != 403 {
		t.Fatal("an administrator read the owner's accounts", w.Code)
	}
	if w := apiRequest(a, "POST", "/api/users/your-accounts/link", adminToken, map[string]any{"service_uuid": keyHolder}, nil); w.Code != 403 {
		t.Fatal("an administrator linked an account to the owner", w.Code)
	}

	post := func(action, service string, code int) {
		t.Helper()
		if w := apiRequest(a, "POST", "/api/users/your-accounts/"+action, token, map[string]any{"service_uuid": service}, nil); w.Code != code {
			t.Fatal(action, w.Code, w.Body.String())
		}
	}
	post("dismiss", admin2, 200)
	post("link", keyHolder, 200)
	if ownerOf(t, s, keyHolder) != owner.UUID {
		t.Fatal("the linked account is not the owner's")
	}
	if countRows(t, s, "SELECT count(*) FROM user_accounts WHERE uuid=? AND deleted_at IS NOT NULL", holder) != 1 {
		t.Fatal("the emptied MUM account was kept")
	}
	post("link", mine, 409)    // already the owner's
	post("link", removed, 409) // not on its server
	got := yourAccounts(t, a, token)
	if fmt.Sprint(got) != fmt.Sprint(func() []yourAccount {
		w := []yourAccount{{admin1, false, false}, {admin2, false, true}, {plexOwner, true, false}}
		sort.Slice(w, func(i, j int) bool { return w[i].service < w[j].service })
		return w
	}()) {
		t.Fatal("after link and dismiss", got)
	}
	post("restore", admin2, 200)
	for _, item := range yourAccounts(t, a, token) {
		if item.dismissed {
			t.Fatal("restored account still dismissed", item)
		}
	}
	if n := countRows(t, s, "SELECT count(*) FROM audit_events WHERE action IN ('account.your_accounts.dismissed','account.your_accounts.restored')"); n != 2 {
		t.Fatal("dismiss and restore audits", n)
	}
	if strings.Contains(fmt.Sprint(got), "fixture-secret") {
		t.Fatal("leaked a server key")
	}
}

// Sync records how each account stands on its server and clears it when the
// server stops reporting it.
func TestSyncRecordsServerStanding(t *testing.T) {
	var users atomic.Value
	users.Store(`[{"Id":"a1","Name":"Boss","Policy":{"IsAdministrator":true,"IsDisabled":false,"EnableAllFolders":true}},
	 {"Id":"b2","Name":"Reader","Policy":{"IsAdministrator":false,"IsDisabled":false,"EnableAllFolders":true}}]`)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/System/Info":
			fmt.Fprint(w, `{"ServerName":"Fixture","Version":"1"}`)
		case "/Library/VirtualFolders":
			fmt.Fprint(w, `[{"ItemId":"movies","Name":"Movies"}]`)
		case "/Users":
			fmt.Fprint(w, users.Load().(string))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(upstream.Close)
	a, s := testApp(t)
	a.ProviderHTTP = upstream.Client()
	token, _ := bootstrapOwner(t, a)
	id := createManagedServer(t, a, token, "jellyfin", upstream.URL)
	standing := func(external string) string {
		t.Helper()
		var v sql.NullString
		if err := s.reader.QueryRow("SELECT server_standing FROM service_accounts WHERE server_id=? AND external_user_id=?", id, external).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v.String
	}
	sync := func() {
		t.Helper()
		if w := apiRequest(a, "POST", fmt.Sprintf("/api/servers/%d/sync", id), token, nil, nil); w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	sync()
	if standing("a1") != "admin" || standing("b2") != "" {
		t.Fatal("standing", standing("a1"), standing("b2"))
	}
	users.Store(`[{"Id":"a1","Name":"Boss","Policy":{"IsAdministrator":false,"IsDisabled":false,"EnableAllFolders":true}},
	 {"Id":"b2","Name":"Reader","Policy":{"IsAdministrator":false,"IsDisabled":false,"EnableAllFolders":true}}]`)
	sync()
	if standing("a1") != "" {
		t.Fatal("a demoted administrator kept their standing")
	}
}
