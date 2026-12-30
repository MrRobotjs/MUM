package main

import (
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

const (
	plexUnnamedSent     = `<MediaContainer size="1"><Invite id="2" friend="1" home="0" server="1"><Server name="Family" numLibraries="1"/></Invite></MediaContainer>`
	plexUnnamedReceived = `<MediaContainer size="1"><Invite id="1" friend="1" home="0" server="1"><Server name="Family" numLibraries="1"/></Invite></MediaContainer>`
)

// plexPendingShare is one entry of the owner's pending server shares.
func plexPendingShare(account, machine, name string) string {
	return `{"id":900,"name":"` + name + `","invitedId":` + account + `,"machineIdentifier":"` + machine + `","accepted":false,"owned":true,"inviteToken":"fixture-invite-token"}`
}

// When the invitee's invitation gives only the server's name, the owner's
// pending shares show which server it is. MUM accepts only when they hold
// exactly one share for the account, of this server, under the same name.
func TestPlexInvitationWithoutServerIDIsProvenByPendingShares(t *testing.T) {
	ours := plexPendingShare("2", "fixture-machine", "Family")
	homeInvite := strings.Replace(plexUnnamedReceived, `home="0"`, `home="1"`, 1)
	cases := []struct {
		name, received, pending string
		accepted                bool
	}{
		{"this server", plexUnnamedReceived, `[` + ours + `]`, true},
		{"beside another person's share", plexUnnamedReceived, `[` + plexPendingShare("3", "fixture-machine", "Family") + `,` + ours + `]`, true},
		{"beside a share sent to an address alone", plexUnnamedReceived, `[` + plexPendingShare("null", "fixture-machine", "Family") + `,` + ours + `]`, true},
		{"another server", plexUnnamedReceived, `[` + plexPendingShare("2", "other-machine", "Family") + `]`, false},
		{"two servers", plexUnnamedReceived, `[` + ours + `,` + plexPendingShare("2", "other-machine", "Family") + `]`, false},
		{"another name", plexUnnamedReceived, `[` + plexPendingShare("2", "fixture-machine", "Other") + `]`, false},
		{"only another person's share", plexUnnamedReceived, `[` + plexPendingShare("3", "fixture-machine", "Family") + `]`, false},
		{"already accepted", plexUnnamedReceived, `[` + strings.Replace(ours, `"accepted":false`, `"accepted":true`, 1) + `]`, false},
		{"not the owner's", plexUnnamedReceived, `[` + strings.Replace(ours, `"owned":true`, `"owned":false`, 1) + `]`, false},
		{"unclear state", plexUnnamedReceived, `[` + strings.Replace(ours, `"accepted":false,`, ``, 1) + `]`, false},
		{"unreadable", plexUnnamedReceived, `<html/>`, false},
		{"a Plex Home the grant doesn't include", homeInvite, `[` + ours + `]`, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, s, token, proof, cookie, server, f := plexInviteSetup(t, "new", "")
			f.received, f.pendingShares = c.received, c.pending
			if receipt := redeemPlexInvite(t, a, token, proof, cookie, "careful-reader"); receipt["status"] != "completed" {
				t.Fatal("the invitation itself should still complete", receipt)
			}
			want := "[]"
			if c.accepted {
				want = "[" + plexFixtureToken + " 1?friend=1&home=0&server=1]"
			}
			if got := fmt.Sprint(f.accepts); got != want {
				t.Fatalf("accepts %s, want %s", got, want)
			}
			if _, active, _, _ := plexAccountState(t, s, server); active != c.accepted {
				t.Fatal("account active", active, "want", c.accepted)
			}
		})
	}
}

// An invitation already sent to this person is recognised through the
// pending shares, so it is not sent again.
func TestPlexSentInvitationWithoutServerIDIsNotRepeated(t *testing.T) {
	a, _, token, proof, cookie, _, f := plexInviteSetup(t, "new", "")
	f.sent, f.received = plexUnnamedSent, plexUnnamedReceived
	f.pendingShares = `[` + plexPendingShare("2", "fixture-machine", "Family") + `]`
	result := redeemPlexInvite(t, a, token, proof, cookie, "waiting-reader")
	if result["status"] != "completed" || len(f.posts) != 0 || len(f.accepts) != 1 {
		t.Fatal("a waiting invitation should be accepted, not sent again", result, f.posts, f.accepts)
	}
}

// Missing server identifiers are filled in only when the pending shares and
// the invitation agree; otherwise the server stays unidentified.
func TestPlexSentInvitationsIdentifyServersFromPendingShares(t *testing.T) {
	entry := func(servers string) string {
		return `<MediaContainer size="1"><Invite id="2" friend="1" home="0" server="1">` + servers + `</Invite></MediaContainer>`
	}
	const named, family, second = `<Server machineIdentifier="other-machine"/>`, `<Server name="Family"/>`, `<Server name="Second"/>`
	ours, other := plexPendingShare("2", "fixture-machine", "Family"), plexPendingShare("2", "other-machine", "Second")
	cases := []struct {
		name, sent, pending string
		machines            []string
		unidentified        bool
		reads               int
	}{
		{"identifiers present", entry(named), ``, []string{"other-machine"}, false, 0},
		{"one server", entry(family), `[` + ours + `]`, []string{"fixture-machine"}, false, 1},
		{"two servers", entry(second + family), `[` + ours + `,` + other + `]`, []string{"fixture-machine", "other-machine"}, false, 1},
		{"one of two missing", entry(named + family), `[` + ours + `,` + other + `]`, []string{"fixture-machine", "other-machine"}, false, 1},
		{"named server not pending", entry(named + family), `[` + ours + `,` + plexPendingShare("2", "third-machine", "Third") + `]`, []string{"other-machine"}, true, 1},
		{"more shares than servers", entry(family), `[` + ours + `,` + other + `]`, []string{}, true, 1},
		{"no share", entry(family), `[]`, []string{}, true, 1},
		{"another name", entry(family), `[` + other + `]`, []string{}, true, 1},
		{"two servers with one name", entry(family + family), `[` + ours + `,` + plexPendingShare("2", "other-machine", "Family") + `]`, []string{}, true, 1},
		{"repeated identifier", entry(family + second), `[` + ours + `,` + plexPendingShare("2", "fixture-machine", "Second") + `]`, []string{}, true, 1},
		{"unavailable", entry(family), ``, []string{}, true, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			reads := 0
			p, err := newServerConnection(ProviderConfig{"plex", "http://fixture.invalid", "fixture-secret"}, &http.Client{Transport: providerTransport(func(r *http.Request) (*http.Response, error) {
				body, status := c.sent, 200
				if r.URL.Path == "/api/v2/shared_servers/owned/pending" {
					reads++
					if body = c.pending; body == "" {
						status = 404
					}
				}
				return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
			})})
			if err != nil {
				t.Fatal(err)
			}
			invites, err := p.plexSentInvitations(t.Context())
			if err != nil || len(invites) != 1 {
				t.Fatal(invites, err)
			}
			machines := slices.Clone(invites[0].Machines)
			slices.Sort(machines)
			if !slices.Equal(machines, c.machines) || invites[0].HasUnidentifiedServer() != c.unidentified || reads != c.reads {
				t.Fatal(machines, invites[0].HasUnidentifiedServer(), reads)
			}
			for _, share := range invites[0].Shares {
				if share.Known {
					t.Fatal("a share without its own ID must not count as fully known")
				}
			}
		})
	}
}
