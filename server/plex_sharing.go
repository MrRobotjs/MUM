package main

import (
	"context"

	"app/server/providers/plex"
)

// Plex share reads live in server/providers/plex (share_state.go,
// sent_invitations.go); these are the names the core's invitation, edit and
// cancellation workflows use for them.

var errPlexShare = plex.ErrShare

type (
	plexShareError     = plex.ShareError
	plexShareSection   = plex.ShareSection
	plexSharePreflight = plex.ShareState
	plexSentInvitation = plex.SentInvitation
)

func plexNumericID(value string) bool { return plex.NumericID(value) }

func plexShareInvalid(reason string) error { return plex.ShareInvalid(reason) }

func plexShareFailure(err error) error { return plex.ShareFailure(err) }

func completePlexList(size, offset, total string, count int) bool {
	return plex.CompleteList(size, offset, total, count)
}

func plexShareMatches(result plexSharePreflight, grant InvitationGrant) bool {
	return plex.ShareMatches(result, grant)
}

func noPlexSentInviteForAccount(invites []plexSentInvitation, account string) bool {
	return plex.NoSentInvitationFor(invites, account)
}

func hasPlexSentInviteForServer(invites []plexSentInvitation, account, machine string) bool {
	return plex.HasSentInvitationForServer(invites, account, machine)
}

// inspectPlexShare reads the account's share of this Plex server.
func (p *serverConnection) inspectPlexShare(ctx context.Context, account string, grant InvitationGrant) (plexSharePreflight, error) {
	if p.config.Type != "plex" {
		return plexSharePreflight{Account: account, State: "unobserved", Sections: []plexShareSection{}, LibraryIDs: []string{}}, plexShareInvalid("INPUT")
	}
	return p.plexServer().ShareState(ctx, account, grant)
}

// plexSentInvitations reads the owner's pending invitations.
func (p *serverConnection) plexSentInvitations(ctx context.Context) ([]plexSentInvitation, error) {
	if p.config.Type != "plex" {
		return nil, plexShareInvalid("SENT_INPUT")
	}
	return p.plexServer().SentInvitationList(ctx)
}
