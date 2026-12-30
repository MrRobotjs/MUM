package plex

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"app/server/providers/provider"
)

// PendingShare is one server the owner shared that the invited account has
// not accepted yet. Unlike an invitation, it always names the server's
// identifier.
type PendingShare struct {
	Account, Machine, Name string
}

// PendingShares reads the owner's pending server shares. Shares sent to an
// address without a plex.tv account are left out.
func (s *Server) PendingShares(ctx context.Context) ([]PendingShare, error) {
	// The reply also holds an invitation token and the person's details,
	// which are never read.
	var reply []struct {
		Account  *int64 `json:"invitedId"`
		Machine  string `json:"machineIdentifier"`
		Name     string `json:"name"`
		Accepted *bool  `json:"accepted"`
		Owned    *bool  `json:"owned"`
	}
	if err := s.transport.JSON(ctx, http.MethodGet, cloudAPI+"/v2/shared_servers/owned/pending", s.Authorize, nil, &reply); err != nil {
		return nil, ShareInvalid("PENDING_SHARES_READ")
	}
	result := []PendingShare{}
	for _, share := range reply {
		if share.Account == nil {
			continue
		}
		account := strconv.FormatInt(*share.Account, 10)
		if !NumericID(account) || !provider.ValidID(share.Machine) || share.Accepted == nil || *share.Accepted || share.Owned == nil || !*share.Owned {
			return nil, ShareInvalid("PENDING_SHARE_FIELDS")
		}
		result = append(result, PendingShare{Account: account, Machine: share.Machine, Name: strings.TrimSpace(share.Name)})
	}
	return result, nil
}

// OnlyPendingShareIs reports that the account has exactly one pending share
// and that it is of this server (machine), shown under this name.
func OnlyPendingShareIs(shares []PendingShare, account, machine, name string) bool {
	own := pendingSharesOf(shares, account)
	name = strings.TrimSpace(name)
	return len(own) == 1 && name != "" && own[0].Machine == machine && own[0].Name == name
}

func pendingSharesOf(shares []PendingShare, account string) []PendingShare {
	own := []PendingShare{}
	for _, share := range shares {
		if share.Account == account {
			own = append(own, share)
		}
	}
	return own
}

// identifyServers fills in the server identifiers missing from an invitation.
// The pending shares must describe exactly the same servers: as many of them,
// including each one the invitation identifies, with one distinct name for
// each it does not. Otherwise the invitation is left as it was.
func (invite *SentInvitation) identifyServers(shares []PendingShare) {
	left := pendingSharesOf(shares, invite.Account)
	if len(left) != len(invite.Shares) {
		return
	}
	seen := map[string]bool{}
	for _, share := range left {
		if seen[share.Machine] {
			return
		}
		seen[share.Machine] = true
	}
	for _, machine := range invite.Machines {
		at := slices.IndexFunc(left, func(share PendingShare) bool { return share.Machine == machine })
		if at < 0 {
			return
		}
		left = slices.Delete(left, at, at+1)
	}
	byName := map[string]string{}
	for _, share := range left {
		if share.Name == "" || byName[share.Name] != "" {
			return
		}
		byName[share.Name] = share.Machine
	}
	identified := slices.Clone(invite.Shares)
	machines := []string{}
	for n := range identified {
		if identified[n].Machine == "" {
			machine := byName[identified[n].name]
			if machine == "" {
				return
			}
			delete(byName, identified[n].name)
			identified[n].Machine = machine
		}
		machines = append(machines, identified[n].Machine)
	}
	invite.Shares, invite.Machines = identified, machines
}
