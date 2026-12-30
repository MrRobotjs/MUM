package main

import (
	"strings"
	"testing"
)

// MUM accepts a Plex invitation as the invitee only with the token from that
// invitee's own sign-in, only when plex.tv says the token is the invited
// account, and only for an invitation from this server's owner that shares
// this server (and joins a Plex Home only when the grant does). Anything else
// leaves the share pending, to be accepted from Plex's email.
func TestPlexInvitationAcceptedOnlyAsTheInvitedAccount(t *testing.T) {
	cases := []struct {
		name, received, account, grant string
	}{
		{name: "the sign-in belongs to another account", account: "3"},
		{name: "the invitation is from someone else", received: `<MediaContainer size="1"><Invite id="9" friend="0" home="0" server="1"><Server machineIdentifier="fixture-machine"/></Invite></MediaContainer>`},
		{name: "only the server name and count are available", received: `<MediaContainer size="1"><Invite id="1" friend="1" home="0" server="1"><Server name="Family" numLibraries="6"/></Invite></MediaContainer>`},
		{name: "another server is unidentified", received: `<MediaContainer size="1"><Invite id="1" friend="1" home="0" server="1"><Server machineIdentifier="fixture-machine"/><Server name="Family" numLibraries="6"/></Invite></MediaContainer>`},
		{name: "the invitation shares another server", received: `<MediaContainer size="1"><Invite id="1" friend="0" home="0" server="1"><Server machineIdentifier="other-machine"/></Invite></MediaContainer>`},
		{name: "the invitation joins a Plex Home the grant doesn't", received: `<MediaContainer size="1"><Invite id="1" friend="0" home="1" server="1"><Server machineIdentifier="fixture-machine"/></Invite></MediaContainer>`},
		{name: "a part of the invitation is unclear", received: `<MediaContainer size="1"><Invite id="1" friend="maybe" home="0" server="1"><Server machineIdentifier="fixture-machine"/></Invite></MediaContainer>`},
		{name: "two invitations from the owner", received: `<MediaContainer size="2"><Invite id="1" friend="0" home="0" server="1"><Server machineIdentifier="fixture-machine"/></Invite><Invite id="1" friend="0" home="0" server="1"><Server machineIdentifier="fixture-machine"/></Invite></MediaContainer>`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, s, token, proof, cookie, server, f := plexInviteSetup(t, "new", c.grant)
			f.received, f.inviteeAccount = c.received, c.account
			if receipt := redeemPlexInvite(t, a, token, proof, cookie, "careful-reader"); receipt["status"] != "completed" {
				t.Fatal("the invitation itself should still complete", receipt)
			}
			if len(f.accepts) != 0 {
				t.Fatal("accepted when it should not have", f.accepts)
			}
			if _, active, _, _ := plexAccountState(t, s, server); active {
				t.Fatal("the share should stay pending")
			}
			var details string
			s.reader.QueryRow("SELECT coalesce(group_concat(details),'') FROM audit_events").Scan(&details)
			if strings.Contains(details, plexFixtureToken) {
				t.Fatal("the invitee's token reached the audit log")
			}
		})
	}
}

// A sealed Plex sign-in opens only as the sign-in it came from: two people
// using the same invitation each have their own, and neither opens as the
// other's.
func TestPlexInviteeKeyOpensOnlyForItsOwnSignIn(t *testing.T) {
	a, s := testApp(t)
	admin, _ := bootstrapOwner(t, a)
	a.ProviderHTTP = newPlexAuthFixture(t, "").client
	token, invite, _ := seedPlexProofInvitation(t, a, admin)
	activityExec(t, s, "UPDATE invites SET max_uses=10 WHERE id=?", invite)
	first, firstCookie := startInvitationProof(t, a, token)
	confirmInvitationProof(t, a, token, first, firstCookie)
	second, secondCookie := startInvitationProof(t, a, token)
	confirmInvitationProof(t, a, token, second, secondCookie)
	read := func(id string) plexInvitationAuthorization {
		row, err := scanPlexInvitationAuthorization(s.reader.QueryRow(plexInvitationSelect, id, tokenHash(token)))
		if err != nil {
			t.Fatal(err)
		}
		return row
	}
	one, two := read(first), read(second)
	if one.Browser == two.Browser {
		t.Fatal("two sign-ins share a browser binding")
	}
	if secret, err := a.store.openPlexCredential(t.Context(), plexInvitationPurpose(one), one.Secret); err != nil || secret.AccountID != one.AccountID || secret.Token != plexFixtureToken {
		t.Fatal("a sign-in's own token did not open", err)
	}
	if _, err := a.store.openPlexCredential(t.Context(), plexInvitationPurpose(two), one.Secret); err == nil {
		t.Fatal("one person's sealed token opened as another person's sign-in")
	}
	// Redeeming with one person's sign-in and another's browser is refused
	// before anything is sent to Plex.
	w := apiRequest(a, "POST", "/api/public/invitations/"+token+"/redeem", "", plexReservationBody(first, "mixed-reader", newUUID()), secondCookie)
	if w.Code < 400 {
		t.Fatal("redeemed with another browser's sign-in", w.Code, w.Body.String())
	}
}

// A Plex-only invitation needs no login at all: the invitee signs in with
// Plex, and their MUM account has no MUM username or password, owned by the
// Plex account the invitation set up.
func TestPlexOnlyInvitationNeedsNoLogin(t *testing.T) {
	a, s, token, proof, cookie, server, _ := plexInviteSetup(t, "new", "")
	body := map[string]any{"request_id": newUUID(), "plex_authorization_id": proof, "invitation_revision": 1}
	w := apiRequest(a, "POST", "/api/public/invitations/"+token+"/redeem", "", body, cookie)
	if w.Code != 201 || responseData(t, w)["status"] != "completed" {
		t.Fatal(w.Code, w.Body.String())
	}
	if n := countRows(t, s, `SELECT count(*) FROM user_accounts u JOIN service_links l ON l.user_uuid=u.uuid AND l.link_kind='owner' JOIN service_accounts a ON a.uuid=l.service_uuid
	 WHERE a.server_id=? AND a.external_user_id='2' AND u.local_username IS NULL AND u.password_hash IS NULL AND u.is_active=1`, server); n != 1 {
		t.Fatal("the invitation did not create one active account with no MUM login, owning the Plex account")
	}
	if n := countRows(t, s, "SELECT count(*) FROM provisioning_jobs WHERE requested_username='reader'"); n != 1 {
		t.Fatal("the attempt is not listed under the Plex username")
	}
}
