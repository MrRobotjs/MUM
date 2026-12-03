package main

import (
	"net/http/httptest"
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

// confirmPlexLink signs in to Plex as account 2 from the account page and
// asks to link it, returning the confirmation's response.
func confirmPlexLink(t *testing.T, a *App, token string) *httptest.ResponseRecorder {
	t.Helper()
	id, cookie := startPlexForTest(t, a, token)
	verifyPlexForTest(t, a, token, id, cookie)
	return apiRequest(a, "POST", "/api/plex/authorizations/"+id+"/confirm", token, map[string]any{"expected_account_id": "2"}, cookie)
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

// A Plex account on a server whose user list MUM saved recently links
// without asking Plex again.
func TestPlexLinkUsesARecentSavedList(t *testing.T) {
	a, s, owner, f := plexLoginFixture(t, "")
	plexShareServer(t, s, "Plex", "2")
	token, member := plexMemberToken(t, a, s, owner)
	if w := confirmPlexLink(t, a, token); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	if plexMemberReads(f) != 0 {
		t.Fatal("asked Plex although the saved list was recent")
	}
	if countRows(t, s, "SELECT count(*) FROM plex_connections WHERE owner_uuid=? AND status='active'", member) != 1 {
		t.Fatal("not linked")
	}
}

// When the saved list is old, missing or from older settings, MUM asks Plex
// as the server owner and links on its answer.
func TestPlexLinkAsksPlexWhenTheSavedListIsOld(t *testing.T) {
	for _, c := range []struct {
		name    string
		observe func(t *testing.T, s *Store, server int64)
	}{
		{"never saved", func(*testing.T, *Store, int64) {}},
		{"saved too long ago", func(t *testing.T, s *Store, server int64) {
			observePlexUsers(t, s, server, time.Now().Add(-3*time.Hour))
		}},
		{"saved with older settings", func(t *testing.T, s *Store, server int64) {
			observePlexUsers(t, s, server, time.Now())
			activityExec(t, s, "UPDATE media_servers SET config_revision=config_revision+1 WHERE id=?", server)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			a, s, owner, f := plexLoginFixture(t, "")
			server := plexMemberServerForTest(t, s)
			// The saved list does not have the account, which only an
			// old list may get wrong.
			c.observe(t, s, server)
			token, _ := plexMemberToken(t, a, s, owner)
			if w := confirmPlexLink(t, a, token); w.Code != 201 {
				t.Fatal(w.Code, w.Body.String())
			}
			if plexMemberReads(f) == 0 {
				t.Fatal("linked without asking Plex")
			}
		})
	}
}

// Without access to any of MUM's Plex servers there is no link: a pending
// invitation, a Plex account that is not on the server, and a share MUM saw
// pending in a recent list are all refused, and the sign-in can still be
// used once access is accepted.
func TestPlexLinkRefusesAccountsWithoutAccess(t *testing.T) {
	for _, c := range []struct {
		name  string
		setup func(t *testing.T, s *Store, f *plexAuthFixture)
	}{
		{"pending invitation", func(t *testing.T, s *Store, f *plexAuthFixture) {
			plexMemberServerForTest(t, s)
			setPlexMemberResponse(f, "https://plex.tv/api/users/", `<MediaContainer><User id="2" username="reader" allowSync="0"><Server id="800" machineIdentifier="machine-member" pending="1"/></User></MediaContainer>`)
			setPlexMemberResponse(f, "https://plex.tv/api/servers/machine-member/shared_servers", `<MediaContainer/>`)
		}},
		{"not on the server", func(t *testing.T, s *Store, f *plexAuthFixture) {
			plexMemberServerForTest(t, s)
			setPlexMemberResponse(f, "https://plex.tv/api/users/", `<MediaContainer/>`)
			setPlexMemberResponse(f, "https://plex.tv/api/servers/machine-member/shared_servers", `<MediaContainer/>`)
		}},
		{"pending in a recent saved list", func(t *testing.T, s *Store, f *plexAuthFixture) {
			_, service := plexShareServer(t, s, "Plex", "2")
			activityExec(t, s, "UPDATE service_accounts SET is_active=0 WHERE uuid=?", service)
		}},
		{"only on a turned-off server", func(t *testing.T, s *Store, f *plexAuthFixture) {
			server, _ := plexShareServer(t, s, "Plex", "2")
			activityExec(t, s, "UPDATE media_servers SET is_active=0 WHERE id=?", server)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			a, s, owner, f := plexLoginFixture(t, "")
			c.setup(t, s, f)
			token, _ := plexMemberToken(t, a, s, owner)
			id, cookie := startPlexForTest(t, a, token)
			verifyPlexForTest(t, a, token, id, cookie)
			path := "/api/plex/authorizations/" + id + "/confirm"
			w := apiRequest(a, "POST", path, token, map[string]any{"expected_account_id": "2"}, cookie)
			if w.Code != 403 || !strings.Contains(w.Body.String(), "PLEX_NOT_A_MEMBER") {
				t.Fatal(w.Code, w.Body.String())
			}
			if countRows(t, s, "SELECT count(*) FROM plex_connections") != 0 || countRows(t, s, "SELECT count(*) FROM service_links") != 0 {
				t.Fatal("linked without access")
			}
			if countRows(t, s, "SELECT count(*) FROM plex_authorizations WHERE id=? AND status='verified'", id) != 1 {
				t.Fatal("the Plex sign-in was used up by a refusal")
			}
		})
	}
}

// The account that owns a Plex server links as its owner, matched by its
// plex.tv account ID, both from a saved list and from Plex.
func TestPlexLinkAcceptsTheServerOwner(t *testing.T) {
	t.Run("saved list", func(t *testing.T) {
		a, s, owner, f := plexLoginFixture(t, "")
		_, service := plexShareServer(t, s, "Plex", plexOwnerAccountID)
		activityExec(t, s, "UPDATE service_accounts SET external_account_id='2' WHERE uuid=?", service)
		if w := confirmPlexLink(t, a, owner); w.Code != 201 {
			t.Fatal(w.Code, w.Body.String())
		}
		if plexMemberReads(f) != 0 {
			t.Fatal("asked Plex although the saved list was recent")
		}
	})
	t.Run("live", func(t *testing.T) {
		a, s, owner, f := plexLoginFixture(t, "")
		plexMemberServerForTest(t, s)
		setPlexMemberResponse(f, "https://plex.tv/api/users/", `<MediaContainer/>`)
		setPlexMemberResponse(f, "https://plex.tv/api/servers/machine-member/shared_servers", `<MediaContainer/>`)
		setPlexMemberResponse(f, "https://plex.tv/users/account", `<user id="2" username="reader"/>`)
		if w := confirmPlexLink(t, a, owner); w.Code != 201 {
			t.Fatal(w.Code, w.Body.String())
		}
	})
}

// The server-local owner ID never matches a Plex account: a saved owner
// record with another plex.tv account does not link account 2.
func TestPlexLinkNeverMatchesTheLocalOwnerID(t *testing.T) {
	a, s, owner, _ := plexLoginFixture(t, "")
	_, service := plexShareServer(t, s, "Plex", plexOwnerAccountID)
	activityExec(t, s, "UPDATE service_accounts SET external_account_id='9001' WHERE uuid=?", service)
	if w := confirmPlexLink(t, a, owner); w.Code != 403 || !strings.Contains(w.Body.String(), "PLEX_NOT_A_MEMBER") {
		t.Fatal(w.Code, w.Body.String())
	}
}

// One server confirming the account is enough. With no confirmation, a
// server that could not be read makes the answer unknown rather than "no":
// MUM asks to try again and links nothing.
func TestPlexLinkAcrossServers(t *testing.T) {
	t.Run("one of two servers confirms", func(t *testing.T) {
		a, s, owner, _ := plexLoginFixture(t, "")
		plexShareServer(t, s, "Plex One", "77")
		plexMemberServerForTest(t, s)
		token, _ := plexMemberToken(t, a, s, owner)
		if w := confirmPlexLink(t, a, token); w.Code != 201 {
			t.Fatal(w.Code, w.Body.String())
		}
	})
	t.Run("a server cannot be read", func(t *testing.T) {
		a, s, owner, f := plexLoginFixture(t, "")
		plexShareServer(t, s, "Plex One", "77")
		plexMemberServerForTest(t, s)
		setPlexMemberResponse(f, "https://plex.tv/api/users/", "FAIL")
		token, _ := plexMemberToken(t, a, s, owner)
		w := confirmPlexLink(t, a, token)
		if w.Code != 503 || !strings.Contains(w.Body.String(), "PLEX_MEMBERSHIP_UNKNOWN") || strings.Contains(w.Body.String(), "private-upstream-error") {
			t.Fatal(w.Code, w.Body.String())
		}
		if countRows(t, s, "SELECT count(*) FROM plex_connections") != 0 {
			t.Fatal("linked on an unknown answer")
		}
	})
	t.Run("an incomplete answer", func(t *testing.T) {
		a, s, owner, f := plexLoginFixture(t, "")
		plexMemberServerForTest(t, s)
		// A friend listed as accepted with no matching share is an
		// incomplete answer, not a member.
		setPlexMemberResponse(f, "https://plex.tv/api/servers/machine-member/shared_servers", `<MediaContainer/>`)
		token, _ := plexMemberToken(t, a, s, owner)
		if w := confirmPlexLink(t, a, token); w.Code != 503 || !strings.Contains(w.Body.String(), "PLEX_MEMBERSHIP_UNKNOWN") {
			t.Fatal(w.Code, w.Body.String())
		}
	})
}

// The server that confirmed the account is checked again when the link is
// saved: a server turned off while Plex was being asked confirms nothing.
func TestPlexLinkRechecksTheServerWhenSaving(t *testing.T) {
	a, s, owner, f := plexLoginFixture(t, "")
	server := plexMemberServerForTest(t, s)
	token, _ := plexMemberToken(t, a, s, owner)
	id, cookie := startPlexForTest(t, a, token)
	verifyPlexForTest(t, a, token, id, cookie)
	f.mu.Lock()
	f.onMemberRead = func() { activityExec(t, s, "UPDATE media_servers SET is_active=0 WHERE id=?", server) }
	f.mu.Unlock()
	w := apiRequest(a, "POST", "/api/plex/authorizations/"+id+"/confirm", token, map[string]any{"expected_account_id": "2"}, cookie)
	if w.Code < 400 || countRows(t, s, "SELECT count(*) FROM plex_connections") != 0 {
		t.Fatal("linked through a server turned off meanwhile", w.Code, w.Body.String())
	}
}

// Losing access after linking does not undo the link: the linked Plex
// account keeps signing in to its MUM account.
func TestPlexSignInSurvivesLosingServerAccess(t *testing.T) {
	a, s, owner, f := plexLoginFixture(t, "")
	token, member := plexMemberToken(t, a, s, owner)
	linkPlexForTest(t, a, token)
	setPlexMemberResponse(f, "https://plex.tv/api/users/", `<MediaContainer/>`)
	setPlexMemberResponse(f, "https://plex.tv/api/servers/machine-member/shared_servers", `<MediaContainer/>`)
	activityExec(t, s, "UPDATE media_servers SET is_active=0 WHERE service_type='plex'")
	w := plexSignInNow(t, a)
	if w.Code != 200 || responseData(t, w)["user"].(map[string]any)["uuid"] != member {
		t.Fatal("a linked Plex account lost its sign-in with its server access", w.Code, w.Body.String())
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
		if w := plexSignInNow(t, a); w.Code != 403 || !strings.Contains(w.Body.String(), "PLEX_ACCOUNT_NOT_LINKED") {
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
