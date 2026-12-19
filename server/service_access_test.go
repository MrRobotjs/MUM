package main

import (
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

// suspendForTest records that MUM disabled the server account's access.
func suspendForTest(t *testing.T, s *Store, service, state, effect string) {
	t.Helper()
	var owner string
	if err := s.reader.QueryRow("SELECT uuid FROM user_accounts WHERE kind='owner'").Scan(&owner); err != nil {
		t.Fatal(err)
	}
	operation, now := newUUID(), utcTimestamp(time.Now())
	activityExec(t, s, `INSERT INTO edit_operations(id,actor_uuid,access_hash,request_id,request_hash,action,payload,targets,results,warnings,effects,state,role_revision,created_at,updated_at)
	 VALUES(?,?,'fixture',?,'fixture','disable_access','{}','[]','[]','[]','[]','completed',1,?,?)`, operation, owner, operation, now, now)
	review := any(nil)
	if state == "review" {
		review = "ACCESS_CHANGED"
	}
	activityExec(t, s, `INSERT INTO service_access_suspensions(service_uuid,state,effect,before_access,operation_id,disabled_by,disabled_at,updated_at,review_code)
	 VALUES(?,?,?,'{"all_libraries":true}',?,?,?,?,?)`, service, state, effect, operation, owner, now, now, review)
}

// syncPlexUsers runs a users sync of the server as the owner.
func syncPlexUsers(t *testing.T, a *App, token string, server int64) error {
	t.Helper()
	owner, err := a.store.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	s, err := scanServer(a.store.reader.QueryRow(serverSelect+" WHERE s.id=?", server))
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.syncServer(t.Context(), owner.UUID, token, s, false, true)
	return err
}

// memberAccount is the service account of Plex account 2 on the server.
func memberAccount(t *testing.T, s *Store, server int64) string {
	t.Helper()
	var service string
	if err := s.reader.QueryRow("SELECT uuid FROM service_accounts WHERE server_id=? AND external_user_id='2'", server).Scan(&service); err != nil {
		t.Fatal(err)
	}
	return service
}

// plexShareGone answers as a server that no longer shares with account 2.
func plexShareGone(f *plexAuthFixture) {
	setPlexMemberResponse(f, "https://plex.tv/api/users/", `<MediaContainer/>`)
	setPlexMemberResponse(f, "https://plex.tv/api/servers/machine-member/shared_servers", `<MediaContainer/>`)
}

func TestServiceAccessSuspensionRecord(t *testing.T) {
	a, s := testApp(t)
	bootstrapOwner(t, a)
	_, service := plexShareServer(t, s, "Plex", "2")
	suspendForTest(t, s, service, "disabled", accessShareRemoved)
	for name, statement := range map[string]string{
		"an unknown state":              "UPDATE service_access_suspensions SET state='paused'",
		"an unknown effect":             "UPDATE service_access_suspensions SET effect='deleted'",
		"review without a reason":       "UPDATE service_access_suspensions SET state='review'",
		"a reason outside review":       "UPDATE service_access_suspensions SET review_code='X'",
		"a before-state that is a list": "UPDATE service_access_suspensions SET before_access='[]'",
		"a before-state that is text":   "UPDATE service_access_suspensions SET before_access='not json'",
	} {
		if _, err := s.writer.Exec(statement); err == nil {
			t.Fatal("accepted", name)
		}
	}
	activityExec(t, s, "UPDATE service_access_suspensions SET state='review',review_code='ACCESS_CHANGED'")
	// Removed on the server: the record stays with the account.
	activityExec(t, s, "UPDATE service_accounts SET is_active=0,removed_at=? WHERE uuid=?", utcTimestamp(time.Now()), service)
	if countRows(t, s, "SELECT count(*) FROM service_access_suspensions") != 1 {
		t.Fatal("the record went with an account removed on the server")
	}
	// Deleting MUM's record of the account deletes it too.
	activityExec(t, s, "DELETE FROM service_accounts WHERE uuid=?", service)
	if countRows(t, s, "SELECT count(*) FROM service_access_suspensions") != 0 {
		t.Fatal("the record outlived the account")
	}
}

// A disabled Plex account, gone from the server's share list, stays a
// disabled account through syncs and restarts: inactive, not removed, still
// linked. The same person's account on another server is untouched.
func TestDisabledAccountStaysDisabledThroughSync(t *testing.T) {
	a, s, owner, f := plexLoginFixture(t, "")
	server := plexMemberServerForTest(t, s)
	if err := syncPlexUsers(t, a, owner, server); err != nil {
		t.Fatal(err)
	}
	disabled := memberAccount(t, s, server)
	_, other := plexShareServer(t, s, "Plex Two", "2")
	ownerPrincipal, _ := s.Authenticate(t.Context(), owner)
	user, err := s.CreateAccount(t.Context(), ownerPrincipal.UUID, "two-servers", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, service := range []string{disabled, other} {
		activityExec(t, s, "DELETE FROM service_links WHERE service_uuid=?", service)
		activityExec(t, s, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'owner',?)", user, service, utcTimestamp(time.Now()))
	}
	suspendForTest(t, s, disabled, "disabled", accessShareRemoved)
	activityExec(t, s, "UPDATE service_accounts SET is_active=0 WHERE uuid=?", disabled)
	plexShareGone(f)
	check := func(when string) {
		t.Helper()
		if countRows(t, s, "SELECT count(*) FROM service_accounts WHERE uuid=? AND is_active=0 AND removed_at IS NULL", disabled) != 1 {
			t.Fatal(when, ": the disabled account was marked removed or active")
		}
		if countRows(t, s, "SELECT count(*) FROM service_access_suspensions WHERE service_uuid=? AND state='disabled'", disabled) != 1 {
			t.Fatal(when, ": the disabled state was lost")
		}
		if countRows(t, s, "SELECT count(*) FROM service_links WHERE user_uuid=?", user) != 2 {
			t.Fatal(when, ": a link was lost")
		}
		if countRows(t, s, "SELECT count(*) FROM service_accounts WHERE uuid=? AND is_active=1 AND removed_at IS NULL", other) != 1 {
			t.Fatal(when, ": the account on the other server changed")
		}
	}
	for i := range 2 {
		if err := syncPlexUsers(t, a, owner, server); err != nil {
			t.Fatal(err)
		}
		check("sync " + string(rune('1'+i)))
	}
	restarted, err := NewApp(s, a.queue, fstest.MapFS{"index.html": {Data: []byte("dashboard")}})
	if err != nil {
		t.Fatal(err)
	}
	restarted.ProviderHTTP = f.client
	t.Cleanup(func() { restarted.CloseProvisioning(); restarted.CloseRealtime() })
	if err := syncPlexUsers(t, restarted, owner, server); err != nil {
		t.Fatal(err)
	}
	check("after a restart")
}

// Access seen again on the server ends the disabled state: a re-invitation
// once accepted (still pending keeps it), or access restored on the server.
func TestAccessBackOnTheServerEndsTheDisable(t *testing.T) {
	for _, c := range []struct{ state, action string }{
		{"disabled", "service.access.restored"},
		{"review", "service.access.restored"},
		{"reenable_pending", "service.access.reenabled"},
	} {
		t.Run(c.state, func(t *testing.T) {
			a, s, owner, f := plexLoginFixture(t, "")
			server := plexMemberServerForTest(t, s)
			if err := syncPlexUsers(t, a, owner, server); err != nil {
				t.Fatal(err)
			}
			service := memberAccount(t, s, server)
			suspendForTest(t, s, service, c.state, accessShareRemoved)
			// Invited again but not accepted yet: still disabled.
			setPlexMemberResponse(f, "https://plex.tv/api/users/", `<MediaContainer><User id="2" username="reader" allowSync="0"><Server id="801" machineIdentifier="machine-member" pending="1"/></User></MediaContainer>`)
			setPlexMemberResponse(f, "https://plex.tv/api/servers/machine-member/shared_servers", `<MediaContainer/>`)
			if err := syncPlexUsers(t, a, owner, server); err != nil {
				t.Fatal(err)
			}
			if countRows(t, s, "SELECT count(*) FROM service_access_suspensions WHERE service_uuid=?", service) != 1 {
				t.Fatal("a pending invitation ended the disabled state")
			}
			f.mu.Lock()
			f.members = plexMemberResponses()
			f.mu.Unlock()
			if err := syncPlexUsers(t, a, owner, server); err != nil {
				t.Fatal(err)
			}
			if countRows(t, s, "SELECT count(*) FROM service_access_suspensions WHERE service_uuid=?", service) != 0 {
				t.Fatal("accepted access did not end the disabled state")
			}
			if countRows(t, s, "SELECT count(*) FROM audit_events WHERE action=? AND json_extract(details,'$.service_uuid')=?", c.action, service) != 1 {
				t.Fatal("the end of the disabled state was not audited as", c.action)
			}
		})
	}
}

// A user list read before a disable finished cannot undo it: the disable
// changes the server's revision, and the sync that read the old list is
// refused.
func TestStaleSyncCannotUndoADisable(t *testing.T) {
	a, s, owner, f := plexLoginFixture(t, "")
	server := plexMemberServerForTest(t, s)
	if err := syncPlexUsers(t, a, owner, server); err != nil {
		t.Fatal(err)
	}
	service := memberAccount(t, s, server)
	var once sync.Once
	f.mu.Lock()
	f.onMemberRead = func() {
		once.Do(func() {
			// The disable finishes while the sync is reading.
			suspendForTest(t, s, service, "disabled", accessShareRemoved)
			activityExec(t, s, "UPDATE service_accounts SET is_active=0 WHERE uuid=?", service)
			activityExec(t, s, "UPDATE media_servers SET revision=revision+1 WHERE id=?", server)
		})
	}
	f.mu.Unlock()
	if err := syncPlexUsers(t, a, owner, server); err != ErrConflict {
		t.Fatal("a sync that read the list before the disable was saved", err)
	}
	if countRows(t, s, "SELECT count(*) FROM service_access_suspensions WHERE service_uuid=?", service) != 1 || countRows(t, s, "SELECT count(*) FROM service_accounts WHERE uuid=? AND is_active=0", service) != 1 {
		t.Fatal("a stale list undid the disable")
	}
}

// Which answers show the access a disable took away.
func TestAccessRestoredRule(t *testing.T) {
	known := &ProviderUserAccess{LibrariesKnown: true}
	cases := []struct {
		name, effect string
		user         ProviderUser
		restored     bool
	}{
		{"share accepted", accessShareRemoved, ProviderUser{Active: true}, true},
		{"share pending", accessShareRemoved, ProviderUser{Active: false}, false},
		{"a library granted", accessLibrariesRemoved, ProviderUser{Active: true, LibraryIDs: []string{"1"}, Access: known}, true},
		{"all libraries granted", accessLibrariesRemoved, ProviderUser{Active: true, AllLibraries: true, Access: known}, true},
		{"still no libraries", accessLibrariesRemoved, ProviderUser{Active: true, LibraryIDs: []string{}, Access: known}, false},
		{"libraries unknown", accessLibrariesRemoved, ProviderUser{Active: true, AllLibraries: true, Access: &ProviderUserAccess{}}, false},
		{"RomM platforms", accessPlatformsHidden, ProviderUser{Active: true, AllLibraries: true, Access: known}, false},
	}
	for _, c := range cases {
		if got := accessRestored(c.effect, c.user); got != c.restored {
			t.Errorf("%s: restored=%v, want %v", c.name, got, c.restored)
		}
	}
}
