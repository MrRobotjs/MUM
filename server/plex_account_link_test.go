package main

import (
	"strings"
	"testing"
	"time"
)

func TestPlexLinkFindsUnsyncedMember(t *testing.T) {
	a, s, owner, _ := plexLoginFixture(t, "")
	server := plexMemberServerForTest(t, s)
	observePlexUsers(t, s, server, time.Now())
	token, member := plexMemberToken(t, a, s, owner)
	if _, code, body := confirmPlexLink(t, a, token); code != 200 {
		t.Fatalf("link refused: %d %s", code, body)
	}
	if countRows(t, s, `SELECT count(*) FROM service_links l JOIN service_accounts sa ON sa.uuid=l.service_uuid WHERE l.user_uuid=? AND sa.server_id=? AND sa.external_user_id='2'`, member, server) != 1 {
		t.Fatal("verified account not linked")
	}
}

func TestPlexLinkDoesNotRestoreDisabledAccess(t *testing.T) {
	a, s, owner, _ := plexLoginFixture(t, "")
	server := plexMemberServerForTest(t, s)
	share := seedExternalService(t, s, server, "2")
	suspendForTest(t, s, share, "disabled", accessShareRemoved)
	activityExec(t, s, "UPDATE service_accounts SET is_active=0 WHERE uuid=?", share)
	token, _ := plexMemberToken(t, a, s, owner)
	if _, code, _ := confirmPlexLink(t, a, token); code == 200 {
		t.Fatal("linked an administrator-disabled account")
	}
	if countRows(t, s, "SELECT count(*) FROM service_accounts WHERE uuid=? AND is_active=0", share) != 1 {
		t.Fatal("restored administrator-disabled access")
	}
}

// confirmPlexLink proves Plex account 2 on the account page and asks to link
// it, returning the response.
func confirmPlexLink(t *testing.T, a *App, token string) (string, int, string) {
	t.Helper()
	id, cookie := startPlexForTest(t, a, token)
	verifyPlexForTest(t, a, token, id, cookie)
	w := apiRequest(a, "POST", "/api/plex/authorizations/"+id+"/confirm", token, map[string]any{"expected_account_id": "2"}, cookie)
	return id, w.Code, w.Body.String()
}

// Linking a Plex account links the Plex server owner record whose plex.tv ID
// it is, and never one with another ID or one someone else owns.
func TestPlexLinkClaimsMatchingServerOwner(t *testing.T) {
	a, s, owner, _ := plexLoginFixture(t, "")
	_, serverOwner := plexShareServer(t, s, "Owned Plex", plexOwnerAccountID)
	activityExec(t, s, "UPDATE service_accounts SET external_account_id='2' WHERE uuid=?", serverOwner)
	_, differentOwner := plexShareServer(t, s, "Different Plex", plexOwnerAccountID)
	activityExec(t, s, "UPDATE service_accounts SET external_account_id='9' WHERE uuid=?", differentOwner)
	_, unknownOwner := plexShareServer(t, s, "Unknown Plex", plexOwnerAccountID)
	activityExec(t, s, "UPDATE media_servers SET is_active=0 WHERE id IN (SELECT server_id FROM service_accounts WHERE uuid IN (?,?))", differentOwner, unknownOwner)
	_, takenOwner := plexShareServer(t, s, "Taken Plex", plexOwnerAccountID)
	activityExec(t, s, "UPDATE service_accounts SET external_account_id='2' WHERE uuid=?", takenOwner)
	activityExec(t, s, "UPDATE media_servers SET is_active=0 WHERE id=(SELECT server_id FROM service_accounts WHERE uuid=?)", takenOwner)
	principal, _ := s.Authenticate(t.Context(), owner)
	other, err := s.CreateAccount(t.Context(), principal.UUID, "other-owner", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	activityExec(t, s, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'owner','2026-11-15T00:00:00Z')", other, takenOwner)
	token, member := plexMemberToken(t, a, s, owner)
	linkPlexForTest(t, a, token)
	if countRows(t, s, "SELECT count(*) FROM service_links WHERE user_uuid=? AND service_uuid=?", member, serverOwner) != 1 {
		t.Fatal("verified Plex owner was not linked")
	}
	if countRows(t, s, "SELECT count(*) FROM service_links WHERE service_uuid IN (?,?)", differentOwner, unknownOwner) != 0 {
		t.Fatal("another Plex owner record was linked")
	}
	if countRows(t, s, "SELECT count(*) FROM service_links WHERE user_uuid=? AND service_uuid=?", other, takenOwner) != 1 {
		t.Fatal("existing ownership was overwritten")
	}
}

// Linking a Plex account links its unowned shares, so the Users list shows
// them together. Shares owned by someone else stay theirs.
func TestPlexLinkClaimsUnownedShares(t *testing.T) {
	a, s, owner, _ := plexLoginFixture(t, "")
	_, mine := plexShareServer(t, s, "Plex A", "2")
	serverB, _ := plexShareServer(t, s, "Plex B", "9")
	taken := seedExternalService(t, s, serverB, "2")
	activityExec(t, s, "UPDATE media_servers SET is_active=0 WHERE id=?", serverB)
	ownerPrincipal, _ := s.Authenticate(t.Context(), owner)
	other, err := s.CreateAccount(t.Context(), ownerPrincipal.UUID, "someone-else", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	activityExec(t, s, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'owner','2026-11-15T00:00:00Z')", other, taken)
	token, member := plexMemberToken(t, a, s, owner)
	linkPlexForTest(t, a, token)
	if countRows(t, s, "SELECT count(*) FROM service_links WHERE user_uuid=? AND service_uuid=? AND link_kind='owner'", member, mine) != 1 {
		t.Fatal("unowned share not linked")
	}
	if countRows(t, s, "SELECT count(*) FROM service_links WHERE user_uuid=? AND service_uuid=?", other, taken) != 1 || countRows(t, s, "SELECT count(*) FROM service_links WHERE user_uuid=?", member) != 1 {
		t.Fatal("another account's share changed hands")
	}
	if countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='account.link.plex' AND actor_uuid=?", member) != 1 {
		t.Fatal("link not audited")
	}
}

// A plex.tv account on none of MUM's Plex servers cannot be linked, and is
// told so; the refusal does not use up the Plex proof.
func TestPlexLinkRefusesAPlexAccountOnNoServer(t *testing.T) {
	for _, c := range []struct {
		name  string
		setup func(t *testing.T, s *Store)
	}{
		{"no account on any server", func(t *testing.T, s *Store) { plexMemberServerForTest(t, s) }},
		{"removed from the server", func(t *testing.T, s *Store) {
			_, share := plexShareServer(t, s, "Plex", "2")
			activityExec(t, s, "UPDATE service_accounts SET removed_at='2026-11-15T00:00:00Z' WHERE uuid=?", share)
		}},
		{"a server owner with another plex.tv account", func(t *testing.T, s *Store) {
			_, record := plexShareServer(t, s, "Plex", plexOwnerAccountID)
			activityExec(t, s, "UPDATE service_accounts SET external_account_id='9001' WHERE uuid=?", record)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			a, s, owner, fixture := plexLoginFixture(t, "")
			c.setup(t, s)
			plexShareGone(fixture)
			activityExec(t, s, "UPDATE media_servers SET url=?,api_key=? WHERE service_type='plex'", "http://"+plexMemberHost, plexMemberKey)
			token, _ := plexMemberToken(t, a, s, owner)
			id, code, body := confirmPlexLink(t, a, token)
			if code != 403 || !strings.Contains(body, "PLEX_ACCOUNT_NOT_ON_SERVER") || !strings.Contains(body, "isn't on any of this site's Plex servers") {
				t.Fatal(code, body)
			}
			if countRows(t, s, "SELECT count(*) FROM service_links") != 0 {
				t.Fatal("linked a Plex account on no server")
			}
			if countRows(t, s, "SELECT count(*) FROM plex_authorizations WHERE id=? AND status='verified'", id) != 1 {
				t.Fatal("the Plex proof was used up by a refusal")
			}
		})
	}
}

// When every account of the Plex account belongs to someone else, linking is
// refused rather than taking them.
func TestPlexLinkRefusesAccountsSomeoneElseOwns(t *testing.T) {
	a, s, owner, _ := plexLoginFixture(t, "")
	_, share := plexShareServer(t, s, "Plex", "2")
	ownerPrincipal, _ := s.Authenticate(t.Context(), owner)
	other, err := s.CreateAccount(t.Context(), ownerPrincipal.UUID, "first-owner", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	activityExec(t, s, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'owner','2026-11-15T00:00:00Z')", other, share)
	token, _ := plexMemberToken(t, a, s, owner)
	if _, code, body := confirmPlexLink(t, a, token); code != 409 || !strings.Contains(body, "SERVICE_ACCOUNT_CLAIMED") {
		t.Fatal(code, body)
	}
	if countRows(t, s, "SELECT count(*) FROM service_links WHERE service_uuid=? AND user_uuid=?", share, other) != 1 {
		t.Fatal("ownership changed")
	}
}

func TestPlexLinkRejectsMixedOwnershipWithoutPartialClaim(t *testing.T) {
	a, s, owner, _ := plexLoginFixture(t, "")
	_, available := plexShareServer(t, s, "Available", "2")
	_, taken := plexShareServer(t, s, "Taken", "2")
	principal, _ := s.Authenticate(t.Context(), owner)
	other, err := s.CreateAccount(t.Context(), principal.UUID, "other-link-owner", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	activityExec(t, s, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'owner',?)", other, taken, utcTimestamp(time.Now()))
	token, _ := plexMemberToken(t, a, s, owner)
	if _, code, _ := confirmPlexLink(t, a, token); code != 409 {
		t.Fatalf("expected ownership conflict, got %d", code)
	}
	if countRows(t, s, "SELECT count(*) FROM service_links WHERE service_uuid=?", available) != 0 {
		t.Fatal("claimed an account despite conflicting ownership")
	}
}

// Linking follows the media server sign-in switches, as for every other server.
func TestPlexLinkDoesNotRequireSignInSwitch(t *testing.T) {
	a, s, owner, _ := plexLoginFixture(t, "")
	setSignInSwitches(t, s, false, false)
	_, share := plexShareServer(t, s, "Plex A", "2")
	token, _ := plexMemberToken(t, a, s, owner)
	if _, code, body := confirmPlexLink(t, a, token); code != 200 {
		t.Fatal(code, body)
	}
	if countRows(t, s, "SELECT count(*) FROM service_links WHERE service_uuid=?", share) != 1 {
		t.Fatal("failed to link with the switch off")
	}
}

func TestOwnerCanLinkPlexWhileAdminSignInDisabled(t *testing.T) {
	a, s, token, _ := plexLoginFixture(t, "")
	_, share := plexShareServer(t, s, "Owner Plex", plexOwnerAccountID)
	activityExec(t, s, "UPDATE service_accounts SET external_account_id='2' WHERE uuid=?", share)
	setSignInSwitches(t, s, true, false)
	if _, code, body := confirmPlexLink(t, a, token); code != 200 {
		t.Fatalf("owner link: %d %s", code, body)
	}
	if w := plexSignInNow(t, a); w.Code == 200 {
		t.Fatal("admin sign-in succeeded with the switch off")
	}
}
