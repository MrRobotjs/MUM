package main

import (
	"strings"
	"testing"
	"time"
)

// plexMemberServerForTest adds an enabled Plex server whose users MUM reads
// live from the fixture's member server, with no saved user list.
func plexMemberServerForTest(t *testing.T, s *Store) int64 {
	t.Helper()
	r, err := s.writer.Exec(`INSERT INTO media_servers(server_nickname,service_type,url,api_key) VALUES('Plex Member','plex','http://`+plexMemberHost+`',?)`, plexMemberKey)
	if err != nil {
		t.Fatal(err)
	}
	server, _ := r.LastInsertId()
	return server
}

// observePlexUsers records that server's complete user list was saved at at,
// with its current settings.
func observePlexUsers(t *testing.T, s *Store, server int64, at time.Time) {
	t.Helper()
	if _, err := s.writer.Exec(`INSERT INTO server_user_observations(server_id,config_revision,observed_at) SELECT id,config_revision,? FROM media_servers WHERE id=?
	 ON CONFLICT(server_id) DO UPDATE SET config_revision=excluded.config_revision,observed_at=excluded.observed_at`, utcTimestamp(at), server); err != nil {
		t.Fatal(err)
	}
}

func plexMemberReads(f *plexAuthFixture) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.memberReads
}

func setPlexMemberResponse(f *plexAuthFixture, url, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.members[url] = body
}

// A saved user list read within twice the users refresh interval, never more
// than 24 hours ago, and with the server's current settings, stands in for
// asking Plex.
func TestPlexMembershipSavedListFreshness(t *testing.T) {
	now := time.Now()
	at := func(age time.Duration) string { return utcTimestamp(now.Add(-age)) }
	cases := []struct {
		name             string
		observed         string
		observedRev, rev int64
		interval         int64
		fresh            bool
	}{
		{"just under twice the hourly interval", at(119 * time.Minute), 1, 1, 3600, true},
		{"just over twice the hourly interval", at(121 * time.Minute), 1, 1, 3600, false},
		{"a daily interval within 24 hours", at(23 * time.Hour), 1, 1, 86400, true},
		{"a daily interval past 24 hours", at(25 * time.Hour), 1, 1, 86400, false},
		{"read with older settings", at(time.Minute), 1, 2, 3600, false},
		{"never read", "", 0, 1, 3600, false},
		{"dated in the future", utcTimestamp(now.Add(time.Hour)), 1, 1, 3600, false},
	}
	for _, c := range cases {
		if got := plexObservationFresh(c.observed, c.observedRev, c.rev, c.interval, now); got != c.fresh {
			t.Errorf("%s: fresh=%v, want %v", c.name, got, c.fresh)
		}
	}
}

// Plex sign-in goes through the Plex server accounts, so it ends when the
// only server they are on is switched off.
func TestPlexSignInEndsWithServerAccess(t *testing.T) {
	a, s, owner, _ := plexLoginFixture(t, "")
	_, member := plexMemberToken(t, a, s, owner)
	_, share := plexShareServer(t, s, "Plex", "2")
	activityExec(t, s, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'owner',?)", member, share, utcTimestamp(time.Now()))
	if w := plexSignInNow(t, a); w.Code != 200 || responseData(t, w)["user"].(map[string]any)["uuid"] != member {
		t.Fatal("Plex sign-in refused while on a server", w.Code, w.Body.String())
	}
	activityExec(t, s, "UPDATE media_servers SET is_active=0 WHERE service_type='plex'")
	if w := plexSignInNow(t, a); w.Code != 403 || !strings.Contains(w.Body.String(), "PLEX_ACCOUNT_NOT_ON_SERVER") {
		t.Fatal("Plex signed in with no server access", w.Code, w.Body.String())
	}
}

func TestPlexSignInRetainsLinkedAccountAfterShareRemoved(t *testing.T) {
	a, s, owner, _ := plexLoginFixture(t, "")
	_, member := plexMemberToken(t, a, s, owner)
	_, share := plexShareServer(t, s, "Plex", "2")
	activityExec(t, s, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'owner',?)", member, share, utcTimestamp(time.Now()))
	activityExec(t, s, "UPDATE service_accounts SET is_active=0,removed_at=? WHERE uuid=?", utcTimestamp(time.Now()), share)
	w := plexSignInNow(t, a)
	if w.Code != 200 {
		t.Fatalf("linked Plex account could not sign in: %d %s", w.Code, w.Body.String())
	}
	token := responseData(t, w)["access_token"].(string)
	if session := apiRequest(a, "GET", "/api/auth/session", token, nil, nil); session.Code != 200 {
		t.Fatalf("session refused: %d %s", session.Code, session.Body.String())
	}
	activityExec(t, s, "DELETE FROM service_links WHERE service_uuid=? AND user_uuid=?", share, member)
	if session := apiRequest(a, "GET", "/api/auth/session", token, nil, nil); session.Code == 200 {
		t.Fatal("session remained valid after the link was removed")
	}
}

func TestPlexSignInFindsUnsyncedMember(t *testing.T) {
	a, s, _, _ := plexLoginFixture(t, "")
	server := plexMemberServerForTest(t, s)
	observePlexUsers(t, s, server, time.Now())
	if w := plexSignInNow(t, a); w.Code != 200 {
		t.Fatalf("unsynced member refused: %d %s", w.Code, w.Body.String())
	}
}

// Signing in with Plex through a synced share that no MUM account owns
// creates an account only when the share is confirmed: from a recent saved
// list, or by asking Plex when the list is old.
func TestPlexSignInConfirmsUnownedShares(t *testing.T) {
	t.Run("old list, Plex confirms", func(t *testing.T) {
		a, s, _, f := plexLoginFixture(t, "")
		server := plexMemberServerForTest(t, s)
		seedExternalService(t, s, server, "2")
		observePlexUsers(t, s, server, time.Now().Add(-3*time.Hour))
		if w := plexSignInNow(t, a); w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		if plexMemberReads(f) == 0 {
			t.Fatal("signed in without asking Plex")
		}
	})
	t.Run("old list, access removed", func(t *testing.T) {
		a, s, _, f := plexLoginFixture(t, "")
		server := plexMemberServerForTest(t, s)
		seedExternalService(t, s, server, "2")
		setPlexMemberResponse(f, "https://plex.tv/api/users/", `<MediaContainer/>`)
		setPlexMemberResponse(f, "https://plex.tv/api/servers/machine-member/shared_servers", `<MediaContainer/>`)
		if w := plexSignInNow(t, a); w.Code != 403 || !strings.Contains(w.Body.String(), "PLEX_ACCOUNT_NOT_ON_SERVER") {
			t.Fatal(w.Code, w.Body.String())
		}
		if countRows(t, s, "SELECT count(*) FROM user_accounts WHERE kind='local'") != 0 || countRows(t, s, "SELECT count(*) FROM service_links") != 0 {
			t.Fatal("an account was created for a Plex account without access")
		}
	})
	t.Run("old list, Plex cannot be read", func(t *testing.T) {
		a, s, _, f := plexLoginFixture(t, "")
		server := plexMemberServerForTest(t, s)
		seedExternalService(t, s, server, "2")
		setPlexMemberResponse(f, "https://plex.tv/api/users/", "FAIL")
		if w := plexSignInNow(t, a); w.Code < 500 {
			t.Fatal(w.Code, w.Body.String())
		}
		if countRows(t, s, "SELECT count(*) FROM user_accounts WHERE kind='local'") != 0 {
			t.Fatal("an account was created on an unknown answer")
		}
	})
}
