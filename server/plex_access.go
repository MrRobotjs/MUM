package main

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"

	"app/server/providers/provider"
)

// Plex Disable removes this server's share only, never the friendship, which
// would also end the person's shares of the owner's other servers.
// Re-enable shares the server again: a friend gets it back at once (Plex adds
// it by account ID); anyone else gets a new invitation and stays disabled,
// shown as pending, until they accept it.

// plexAccessSnapshot is the share a Plex Disable removes.
type plexAccessSnapshot struct {
	AllLibraries   bool     `json:"all_libraries"`
	Libraries      []string `json:"library_ids"`
	AllowDownloads bool     `json:"allow_downloads"`
}

func (p *serverConnection) plexAccessPlan(ctx context.Context, account string) (plexSharePreflight, error) {
	if !plexNumericID(account) || account == plexOwnerAccountID {
		return plexSharePreflight{}, &provider.AccessRefusal{Reason: "server_owner"}
	}
	plan, err := p.inspectPlexShare(ctx, account, InvitationGrant{AllLibraries: true})
	if err != nil {
		return plan, err
	}
	if plan.Home {
		// Plex Home membership is a separate relationship Disable does not end.
		return plan, &provider.AccessRefusal{Reason: "plex_home_member"}
	}
	return plan, nil
}

func (p *serverConnection) prepareEditPlexAccess(ctx context.Context, r editProviderRequest) (editProviderSnapshot, error) {
	owner, err := p.plexServer().Account(ctx)
	if err != nil {
		return editProviderSnapshot{}, err
	}
	if !plexNumericID(owner.ID) || owner.ID == r.ID {
		return editProviderSnapshot{}, &provider.AccessRefusal{Reason: "server_owner"}
	}
	plan, err := p.plexAccessPlan(ctx, r.ID)
	if err != nil {
		return editProviderSnapshot{}, err
	}
	s := editProviderSnapshot{PlexOwner: owner.ID, PlexRecipient: r.ID, Group: editHash([]string{"plex", owner.ID, r.ID}), plex: &editPlexState{Owner: owner.ID, Recipient: r.ID, Friend: plan.Friend, Plan: plan}}
	s.Revision = editHash(struct {
		State, Share, Machine string
		All, Friend, Known    bool
		Downloads             bool
		Libraries             []string
	}{plan.State, plan.ShareID, plan.Machine, plan.AllLibraries, plan.Friend, plan.DownloadsKnown, plan.AllowDownloads, plan.LibraryIDs})
	if r.Action == editDisableAccess {
		switch plan.State {
		case "accepted":
			ids := slices.Clone(plan.LibraryIDs)
			if plan.AllLibraries {
				ids = []string{}
			}
			s.Access, err = json.Marshal(plexAccessSnapshot{plan.AllLibraries, ids, plan.AllowDownloads})
			if err != nil {
				return editProviderSnapshot{}, err
			}
		case "pending":
			return editProviderSnapshot{}, &provider.AccessRefusal{Reason: "share_pending"}
		}
	}
	return s, nil
}

// plexShareSections maps the observed share's libraries to plex.tv section IDs.
func plexShareSections(plan plexSharePreflight) ([]int64, error) {
	ids := []int64{}
	for _, section := range plan.Sections {
		if !plan.AllLibraries && !slices.Contains(plan.LibraryIDs, section.Key) {
			continue
		}
		n, err := strconv.ParseInt(section.CloudID, 10, 64)
		if err != nil {
			return nil, err
		}
		ids = append(ids, n)
	}
	return ids, nil
}

func (p *serverConnection) executeEditPlexAccess(ctx context.Context, r editProviderRequest, fresh editProviderSnapshot, checkpoint func(string) error) (editProviderResult, error) {
	if fresh.plex == nil || checkpoint == nil {
		return editProviderResult{"failed", "CHECKPOINT_REQUIRED"}, ErrConflict
	}
	plan := fresh.plex.Plan
	if r.Action == editDisableAccess {
		if plan.State != "accepted" || plan.ShareID == "" {
			return editProviderResult{"failed", "NO_ACCESS"}, nil
		}
		sections, err := plexShareSections(plan)
		if err != nil || len(sections) == 0 {
			return editProviderResult{"failed", "INVALID_LIBRARY_MAPPING"}, ErrConflict
		}
		if err := checkpoint("share_removal_dispatched"); err != nil {
			return editProviderResult{"failed", "CHECKPOINT_FAILED"}, err
		}
		body := map[string]any{"server_id": plan.Machine, "shared_server": map[string]any{"library_section_ids": sections}}
		_ = p.plexServer().DeleteShare(ctx, plan.Machine, plan.ShareID, body)
		return p.plexShareRemovalResult(ctx, r.ID, plan), nil
	}
	switch plan.State {
	case "accepted":
		return editProviderResult{"failed", "ACCESS_CHANGED_ON_SERVER"}, nil
	case "pending":
		return editProviderResult{"updated", "REINVITED"}, nil
	}
	var saved plexAccessSnapshot
	if json.Unmarshal(r.Access, &saved) != nil {
		return editProviderResult{"failed", "ACCESS_SNAPSHOT_MISSING"}, ErrConflict
	}
	grant := InvitationGrant{AllLibraries: saved.AllLibraries, AllowDownloads: saved.AllowDownloads}
	if !saved.AllLibraries {
		// Libraries deleted since the Disable cannot be shared again.
		for _, section := range plan.Sections {
			if slices.Contains(saved.Libraries, section.Key) {
				grant.LibraryIDs = append(grant.LibraryIDs, section.Key)
			}
		}
		if len(grant.LibraryIDs) == 0 {
			return editProviderResult{"failed", "LIBRARIES_GONE"}, nil
		}
	}
	accepted, err := p.sharePlexInvitation(ctx, r.ID, r.Name, grant, func(stage, _ string) error { return checkpoint(stage) })
	if err != nil {
		return editProviderResult{"unknown", "REMOTE_UNVERIFIED"}, nil
	}
	if accepted {
		return editProviderResult{"updated", "ACCESS_RESTORED"}, nil
	}
	result, err := p.reconcileEditPlexAccess(ctx, r)
	if err != nil || result.Outcome != "updated" {
		return editProviderResult{"unknown", "REMOTE_UNVERIFIED"}, nil
	}
	return result, nil
}

// plexShareRemovalResult reads back a share removal: complete owner lists
// with no share of this server for the account is the only proof.
func (p *serverConnection) plexShareRemovalResult(ctx context.Context, account string, plan plexSharePreflight) editProviderResult {
	proof, err := p.inspectPlexShareAbsence(ctx, plexShareCheckpoint{Machine: plan.Machine, Account: account, Share: plan.ShareID})
	switch {
	case err == nil && proof.verified:
		return editProviderResult{"updated", "SHARE_REMOVED"}
	case errors.Is(err, ErrConflict):
		// The share is still listed: the removal did not happen.
		return editProviderResult{"failed", "REMOTE_NOT_APPLIED"}
	}
	return editProviderResult{"unknown", "REMOTE_UNVERIFIED"}
}

// reconcileEditPlexAccess settles an uncertain Plex Disable or Re-enable by
// reads only.
func (p *serverConnection) reconcileEditPlexAccess(ctx context.Context, r editProviderRequest) (editProviderResult, error) {
	plan, err := p.plexAccessPlan(ctx, r.ID)
	if err != nil {
		return editProviderResult{"unknown", "REMOTE_INSPECTION_FAILED"}, err
	}
	if r.Action == editDisableAccess {
		if plan.State == "unobserved" && plan.ShareID == "" {
			if result := p.plexShareRemovalAbsence(ctx, r.ID, plan.Machine); result.Outcome == "updated" {
				return result, nil
			}
		}
		return editProviderResult{"unknown", "REMOTE_UNVERIFIED"}, nil
	}
	switch plan.State {
	case "accepted":
		return editProviderResult{"updated", "ACCESS_RESTORED"}, nil
	case "pending":
		return editProviderResult{"updated", "REINVITED"}, nil
	}
	sent, err := p.plexSentInvitations(ctx)
	if err != nil {
		return editProviderResult{"unknown", "REMOTE_INSPECTION_FAILED"}, err
	}
	if hasPlexSentInviteForServer(sent, r.ID, plan.Machine) {
		return editProviderResult{"updated", "REINVITED"}, nil
	}
	return editProviderResult{"unknown", "REMOTE_UNVERIFIED"}, nil
}

// plexShareRemovalAbsence proves no share of the server exists for the
// account when the removed share's ID is no longer known.
func (p *serverConnection) plexShareRemovalAbsence(ctx context.Context, account, machine string) editProviderResult {
	shares, err := p.plexServer().SharedServers(ctx, machine)
	if err != nil || !completePlexList(shares.Size, shares.Offset, shares.Total, len(shares.Shares)) {
		return editProviderResult{"unknown", "REMOTE_UNVERIFIED"}
	}
	for _, share := range shares.Shares {
		if share.UserID == account {
			return editProviderResult{"unknown", "REMOTE_UNVERIFIED"}
		}
	}
	sent, err := p.plexServer().SentInvitationsForShare(ctx, account)
	if err != nil || hasPlexSentInviteForServer(sent, account, machine) {
		return editProviderResult{"unknown", "REMOTE_UNVERIFIED"}
	}
	return editProviderResult{"updated", "SHARE_REMOVED"}
}
