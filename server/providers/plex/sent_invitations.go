package plex

import (
	"context"
	"slices"
	"strings"

	"app/server/providers/provider"
)

// SentShare is one server shared by a pending invitation.
type SentShare struct {
	Machine, ID    string
	Pending, Owned bool
	Known          bool
	name           string
}

// SentInvitation is one invitation the owner has sent and that is not yet
// accepted.
type SentInvitation struct {
	Account              string
	Friend, Home, Server bool
	Machines             []string
	Shares               []SentShare
}

// HasUnidentifiedServer reports a server entry that Plex described by name alone.
func (invite SentInvitation) HasUnidentifiedServer() bool {
	return slices.ContainsFunc(invite.Shares, func(share SentShare) bool { return share.Machine == "" })
}

// SentInvitationList reads the owner's pending invitations. Account IDs are
// taken only from the invitation's numeric id: email-only invitations cannot
// be adopted as a verified account's. Servers that Plex describes by name
// alone are identified through the owner's pending shares where the two agree.
func (s *Server) SentInvitationList(ctx context.Context) ([]SentInvitation, error) {
	response, err := s.SentInvitations(ctx)
	if err != nil {
		return nil, ShareInvalid("SENT_READ")
	}
	if !CompleteList(response.Size, response.Offset, response.Total, len(response.Invites)) {
		return nil, ShareInvalid("SENT_COUNT")
	}
	result := []SentInvitation{}
	seen := map[string]bool{}
	for _, invite := range response.Invites {
		if invite.ID == "" {
			return nil, ShareInvalid("SENT_INVITE_ID_MISSING")
		}
		if !NumericID(invite.ID) {
			return nil, ShareInvalid("SENT_INVITE_ID_INVALID")
		}
		if seen[invite.ID] {
			return nil, ShareInvalid("SENT_INVITE_ID_DUPLICATE")
		}
		seen[invite.ID] = true
		friend, fok := ExplicitBool(invite.Friend)
		home, hok := ExplicitBool(invite.Home)
		server, sok := ExplicitBool(invite.Server)
		if !fok || !hok || !sok {
			return nil, ShareInvalid("SENT_INVITE_FLAGS")
		}
		item := SentInvitation{Account: invite.ID, Friend: friend, Home: home, Server: server, Machines: []string{}}
		machines := map[string]bool{}
		shareIDs := map[string]bool{}
		for _, s := range invite.Servers {
			// Plex sometimes sends only a display name and library count.
			// Keep the share for account checks. A name cannot identify a server.
			if s.Machine != "" {
				if !provider.ValidID(s.Machine) || machines[s.Machine] {
					return nil, ShareInvalid("SENT_SERVER_MACHINE")
				}
				machines[s.Machine] = true
				item.Machines = append(item.Machines, s.Machine)
			} else if strings.TrimSpace(s.Name) == "" {
				return nil, ShareInvalid("SENT_SERVER_MACHINE")
			}
			pending, pKnown := ExplicitBool(s.Pending)
			owned, oKnown := ExplicitBool(s.Owned)
			if s.ID != "" && (!NumericID(s.ID) || shareIDs[s.ID]) || s.Pending != "" && !pKnown || s.Owned != "" && !oKnown {
				return nil, ShareInvalid("SENT_SHARE_FIELDS")
			}
			if s.ID != "" {
				shareIDs[s.ID] = true
			}
			item.Shares = append(item.Shares, SentShare{Machine: s.Machine, ID: s.ID, Pending: pending, Owned: owned, Known: s.Machine != "" && s.ID != "" && pKnown && oKnown, name: strings.TrimSpace(s.Name)})
		}
		if server != (len(item.Shares) > 0) {
			return nil, ShareInvalid("SENT_SERVER_MISMATCH")
		}
		result = append(result, item)
	}
	if slices.ContainsFunc(result, SentInvitation.HasUnidentifiedServer) {
		// Without the pending shares the servers stay unidentified, and
		// callers that need to know which server it is refuse them.
		if shares, err := s.PendingShares(ctx); err == nil {
			for n := range result {
				if result[n].HasUnidentifiedServer() {
					result[n].identifyServers(shares)
				}
			}
		}
	}
	return result, nil
}

// SentInvitationsForShare requires enough information to check a specific
// account's server access. An unidentified share for that account can prove
// neither that a server was shared nor that its share was removed.
func (s *Server) SentInvitationsForShare(ctx context.Context, account string) ([]SentInvitation, error) {
	invites, err := s.SentInvitationList(ctx)
	if err != nil {
		return nil, err
	}
	for _, invite := range invites {
		if invite.Account == account && invite.HasUnidentifiedServer() {
			return nil, ShareInvalid("SENT_SERVER_MACHINE")
		}
	}
	return invites, nil
}

// NoSentInvitationFor reports that no pending invitation names the account.
func NoSentInvitationFor(invites []SentInvitation, account string) bool {
	for _, invite := range invites {
		if invite.Account == account {
			return false
		}
	}
	return true
}

// HasSentInvitationForServer reports a pending invitation sharing this
// server with the account. It is evidence for this server only: a friendship
// request or another server's invitation does not count.
func HasSentInvitationForServer(invites []SentInvitation, account, machine string) bool {
	if !NumericID(account) || !provider.ValidID(machine) {
		return false
	}
	for _, invite := range invites {
		if invite.Account != account || !invite.Server {
			continue
		}
		if slices.Contains(invite.Machines, machine) {
			return true
		}
	}
	return false
}
