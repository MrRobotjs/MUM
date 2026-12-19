package main

import (
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// ownerOf is the MUM account that owns a server account, "" for none.
func ownerOf(t *testing.T, s *Store, service string) string {
	t.Helper()
	var owner string
	err := s.reader.QueryRow("SELECT user_uuid FROM service_links WHERE service_uuid=? AND link_kind='owner'", service).Scan(&owner)
	if err == sql.ErrNoRows {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return owner
}

// A users sync gives every server account a MUM account: passwordless, with no
// username and no roles, so it can only sign in through its server. A later
// sync creates nothing new, and an account removed on the server keeps its
// MUM account and gets it back when it returns.
func TestSyncGivesServerAccountsMUMAccounts(t *testing.T) {
	var users atomic.Value
	users.Store(`[{"Id":"a1b2c3d4e5f6","Name":"Reader","Policy":{"IsDisabled":false,"EnableAllFolders":true}}]`)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if mediaBrowserKey(r) != "fixture-secret" {
			http.Error(w, "refused", 401)
			return
		}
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
	sync := func() {
		t.Helper()
		if w := apiRequest(a, "POST", fmt.Sprintf("/api/servers/%d/sync", id), token, nil, nil); w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	reader := func() string {
		t.Helper()
		var service string
		if err := s.reader.QueryRow("SELECT uuid FROM service_accounts WHERE server_id=? AND external_user_id='a1b2c3d4e5f6'", id).Scan(&service); err != nil {
			t.Fatal(err)
		}
		return service
	}

	sync()
	service := reader()
	person := ownerOf(t, s, service)
	if person == "" {
		t.Fatal("synced account has no MUM account")
	}
	var kind string
	var name, password sql.NullString
	var roles int
	if err := s.reader.QueryRow("SELECT kind,local_username,password_hash,(SELECT count(*) FROM admin_privileges WHERE user_uuid=?) FROM user_accounts WHERE uuid=?", person, person).Scan(&kind, &name, &password, &roles); err != nil {
		t.Fatal(err)
	}
	if kind != "local" || name.Valid || password.Valid || roles != 0 {
		t.Fatalf("new MUM account: kind %s, username %v, password set %v, %d roles", kind, name, password.Valid, roles)
	}
	if countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='account.created.sync'") != 1 {
		t.Fatal("creation not audited")
	}

	people := countRows(t, s, "SELECT count(*) FROM user_accounts")
	sync()
	if countRows(t, s, "SELECT count(*) FROM user_accounts") != people || ownerOf(t, s, service) != person {
		t.Fatal("a second sync changed MUM accounts")
	}

	users.Store(`[]`)
	sync()
	if ownerOf(t, s, service) != person {
		t.Fatal("a removed account lost its MUM account")
	}
	users.Store(`[{"Id":"a1b2c3d4e5f6","Name":"Reader","Policy":{"IsDisabled":false,"EnableAllFolders":true}}]`)
	sync()
	if reader() != service || ownerOf(t, s, service) != person || countRows(t, s, "SELECT count(*) FROM user_accounts") != people {
		t.Fatal("a returning account did not get its MUM account back")
	}
	if countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='account.access.regained'") != 1 {
		t.Fatal("regained access not recorded")
	}
}

// plexPeopleFixture: three Plex servers and a helper that adds a Plex account
// (by plex.tv ID) to one of them.
func plexPeopleFixture(t *testing.T) (*Store, [3]int64, func(server int64, plexID string) string) {
	t.Helper()
	s := testStore(t)
	var servers [3]int64
	for i := range servers {
		servers[i] = seedServer(t, s)
		if _, err := s.writer.Exec("UPDATE media_servers SET service_type='plex',server_nickname=? WHERE id=?", fmt.Sprintf("Plex %d", i), servers[i]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.writer.Exec("UPDATE provider_settings SET enabled=1 WHERE provider_id='plex'"); err != nil {
		t.Fatal(err)
	}
	return s, servers, func(server int64, plexID string) string { return seedExternalService(t, s, server, plexID) }
}

func adopt(t *testing.T, s *Store, server int64) int {
	t.Helper()
	var created int
	err := s.write(t.Context(), func(tx *sql.Tx) error {
		var err error
		created, err = adoptServerAccounts(t.Context(), tx, "", server, utcTimestamp(time.Now()))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return created
}

func newPerson(t *testing.T, s *Store, services ...string) string {
	t.Helper()
	person := newUUID()
	now := utcTimestamp(time.Now())
	for _, statement := range []string{"INSERT INTO identities(uuid,kind) VALUES(?1,'local')", "INSERT INTO user_accounts(uuid,kind,created_at,updated_at) VALUES(?1,'local',?2,?2)"} {
		if _, err := s.writer.Exec(statement, person, now); err != nil {
			t.Fatal(err)
		}
	}
	for _, service := range services {
		if _, err := s.writer.Exec("INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'owner',?)", person, service, now); err != nil {
			t.Fatal(err)
		}
	}
	return person
}

// Plex gives a person one ID on every Plex server, so their Plex accounts
// share one MUM account. Two different owners of one ID are never merged.
func TestAdoptGroupsPlexAccountsByPlexID(t *testing.T) {
	s, servers, add := plexPeopleFixture(t)
	// Already a person on server 0: their server 1 account joins them.
	known := add(servers[0], "500")
	person := newPerson(t, s, known)
	joining := add(servers[1], "500")
	// New on servers 1 and 2: one MUM account for both.
	fresh1, fresh2 := add(servers[1], "600"), add(servers[2], "600")
	// Owned by two different people elsewhere: gets its own account.
	split0, split2 := add(servers[0], "700"), add(servers[2], "700")
	first, second := newPerson(t, s, split0), newPerson(t, s, split2)
	contested := add(servers[1], "700")
	// The server owner's own record carries their real Plex ID separately and
	// joins that person; a pending invitation is left alone.
	ownerRecord := add(servers[1], plexOwnerAccountID)
	ownerAccount := func(service, plexID string) {
		if _, err := s.writer.Exec("UPDATE service_accounts SET external_account_id=? WHERE uuid=?", plexID, service); err != nil {
			t.Fatal(err)
		}
	}
	ownerAccount(ownerRecord, "500")
	// Server 2's owner is a friend on server 0; server 0's owner record has no
	// Plex ID and must not join other owners by the shared local ID.
	owner2, friendOf2 := add(servers[2], plexOwnerAccountID), add(servers[0], "650")
	ownerAccount(owner2, "650")
	owner0 := add(servers[0], plexOwnerAccountID)
	invited := add(servers[1], "800")
	if _, err := s.writer.Exec(`UPDATE service_accounts SET service_settings='{"invitation_pending":1}' WHERE uuid=?`, invited); err != nil {
		t.Fatal(err)
	}

	if created := adopt(t, s, servers[1]); created != 2 {
		t.Fatalf("created %d MUM accounts, want 2", created)
	}
	if ownerOf(t, s, joining) != person {
		t.Fatal("a Plex account did not join its person")
	}
	if owner := ownerOf(t, s, fresh1); owner == "" || ownerOf(t, s, fresh2) != owner {
		t.Fatal("one Plex ID got different MUM accounts", owner, ownerOf(t, s, fresh2))
	}
	if owner := ownerOf(t, s, contested); owner == "" || owner == first || owner == second {
		t.Fatal("a contested Plex ID was merged", owner)
	}
	if ownerOf(t, s, ownerRecord) != person {
		t.Fatal("the owner record did not join the person with its Plex ID", ownerOf(t, s, ownerRecord))
	}
	if ownerOf(t, s, invited) != "" {
		t.Fatal("a pending invitation got a MUM account")
	}
	if created := adopt(t, s, servers[2]); created != 1 {
		t.Fatalf("server 2 created %d MUM accounts, want 1 for its owner", created)
	}
	if owner := ownerOf(t, s, owner2); owner == "" || ownerOf(t, s, friendOf2) != owner {
		t.Fatal("an owner record and its Plex ID elsewhere got different MUM accounts", owner, ownerOf(t, s, friendOf2))
	}
	if created := adopt(t, s, servers[0]); created != 1 {
		t.Fatalf("server 0 created %d MUM accounts, want 1 for its owner", created)
	}
	if owner := ownerOf(t, s, owner0); owner == "" || owner == ownerOf(t, s, owner2) || owner == person {
		t.Fatal("an owner record without a Plex ID joined another owner", owner)
	}
}

// A removed account never gets a new MUM account, and nothing is adopted
// while an account change is underway on the server.
func TestAdoptSkipsRemovedAndBusyServers(t *testing.T) {
	s, servers, add := plexPeopleFixture(t)
	removed := add(servers[0], "900")
	if _, err := s.writer.Exec("UPDATE service_accounts SET is_active=0,removed_at=? WHERE uuid=?", utcTimestamp(time.Now()), removed); err != nil {
		t.Fatal(err)
	}
	waiting := add(servers[1], "901")
	for _, statement := range []string{"PRAGMA foreign_keys=OFF", fmt.Sprintf("INSERT INTO edit_source_locks(server_id,operation_id,operation_token) VALUES(%d,'busy','token')", servers[1]), "PRAGMA foreign_keys=ON"} {
		if _, err := s.writer.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	if adopt(t, s, servers[0]) != 0 || ownerOf(t, s, removed) != "" {
		t.Fatal("a removed account got a MUM account")
	}
	if adopt(t, s, servers[1]) != 0 || ownerOf(t, s, waiting) != "" {
		t.Fatal("adopted while an account change was underway")
	}
}

// Moving the only server account off a MUM account sync created and nobody
// used retires that empty placeholder; a MUM account someone used is kept,
// and only a used account warns about losing its last sign-in.
func TestMoveRetiresEmptyPlaceholder(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	owner, err := s.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	server := seedServer(t, s)
	keeper := newPerson(t, s)
	placeholderAccount, usedAccount := seedExternalService(t, s, server, "p1"), seedExternalService(t, s, server, "u1")
	placeholder, used := newPerson(t, s, placeholderAccount), newPerson(t, s, usedAccount)
	activityExec(t, s, "UPDATE user_accounts SET notes='Met at work' WHERE uuid=?", used)
	err = s.write(t.Context(), func(tx *sql.Tx) error {
		for _, pair := range [][2]string{{placeholderAccount, placeholder}, {usedAccount, used}} {
			check, err := readMoveCheck(t.Context(), tx, owner.UUID, pair[1], pair[0])
			if err != nil {
				return err
			}
			if check.lastSignIn != (pair[1] == used) {
				t.Errorf("last sign-in warning for %s: %v", pair[1], check.lastSignIn)
			}
			if err := moveServiceOwner(t.Context(), tx, owner.UUID, pair[0], pair[1], keeper); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if countRows(t, s, "SELECT count(*) FROM user_accounts WHERE uuid=? AND deleted_at IS NOT NULL", placeholder) != 1 {
		t.Fatal("empty placeholder kept")
	}
	if countRows(t, s, "SELECT count(*) FROM user_accounts WHERE uuid=? AND deleted_at IS NULL", used) != 1 {
		t.Fatal("a used MUM account was retired")
	}
}
