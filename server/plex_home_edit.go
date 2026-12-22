package main

import (
	"context"

	"app/server/providers/provider"
)

// The Plex Home edit (set_plex_home) invites a friend who shares this server
// into the owner's Plex Home, or removes a member from it. An invitation is
// sent once: a lost response is resolved by reading the sent invitations,
// never by sending again. The person joins only when they accept it, so the
// result is "invited", not "in Home". Leaving Home must keep their share of
// this server; if Plex drops it, the edit says so.

type editPlexHomeState struct {
	Owner, Recipient string
	Friend           bool
	Share            plexSharePreflight
	Member, Invited  bool
}

// readPlexHome reads the friend's share of this server, Home membership and
// waiting Home invitation. A friend who is gone is reported, not an error.
func (p *serverConnection) readPlexHome(ctx context.Context, r editProviderRequest) (editPlexHomeState, error) {
	state := editPlexHomeState{Recipient: r.ID}
	owner, err := p.plexServer().Account(ctx)
	if err != nil {
		return state, err
	}
	if !plexNumericID(owner.ID) || !plexNumericID(r.ID) || owner.ID == r.ID {
		return state, &provider.AccessRefusal{Reason: "server_owner"}
	}
	state.Owner = owner.ID
	friends, err := p.plexServer().Friends(ctx)
	if err != nil {
		return state, err
	}
	if !completePlexList(friends.Size, friends.Offset, friends.Total, len(friends.Users)) {
		return state, ErrConflict
	}
	for _, u := range friends.Users {
		if u.Attr("id") != r.ID {
			continue
		}
		if state.Friend || u.Attr("username") != r.Name && u.Attr("title") != r.Name {
			return state, ErrConflict
		}
		// A managed user exists only inside the Home; taking them out of it
		// would delete them.
		if restricted := u.Attr("restricted"); restricted != "" && restricted != "0" && restricted != "false" {
			return state, &provider.AccessRefusal{Reason: "plex_managed_user"}
		}
		state.Friend = true
	}
	if state.Friend {
		if state.Share, err = p.inspectPlexShare(ctx, r.ID, InvitationGrant{AllLibraries: true}); err != nil {
			return state, err
		}
	}
	home, err := p.plexServer().HomeUsers(ctx)
	if err != nil {
		return state, err
	}
	for _, u := range home.Users {
		state.Member = state.Member || u.ID == r.ID
	}
	sent, err := p.plexSentInvitations(ctx)
	if err != nil {
		return state, err
	}
	state.Invited = hasPlexSentHomeInvite(sent, r.ID)
	return state, nil
}

func (p *serverConnection) prepareEditPlexHome(ctx context.Context, r editProviderRequest) (editProviderSnapshot, error) {
	if !sharesServer(p.config.Type) || r.PlexHome == nil {
		return editProviderSnapshot{}, errEditSettingUnsupported
	}
	state, err := p.readPlexHome(ctx, r)
	if err != nil {
		return editProviderSnapshot{}, err
	}
	// Only a friend who has accepted this server's share is edited here, and
	// plex.tv's two views of Home membership must agree.
	if !state.Friend || state.Share.State != "accepted" || state.Share.ShareID == "" || state.Share.Home != state.Member {
		return editProviderSnapshot{}, ErrConflict
	}
	if !*r.PlexHome && state.Invited && !state.Member {
		return editProviderSnapshot{}, &provider.AccessRefusal{Reason: "plex_home_invite_pending"}
	}
	s := editProviderSnapshot{PlexOwner: state.Owner, PlexRecipient: r.ID, Group: editHash([]string{"plex", state.Owner, r.ID}), home: &state}
	s.Revision = editHash(state)
	return s, nil
}

func reconcileEditPlexHome(r editProviderRequest, s editProviderSnapshot) editProviderResult {
	h := s.home
	switch {
	case h == nil || r.PlexHome == nil:
	case *r.PlexHome && h.Member:
		return editProviderResult{"updated", "PLEX_HOME_MEMBER"}
	case *r.PlexHome && h.Invited:
		return editProviderResult{"updated", "PLEX_HOME_INVITED"}
	case !*r.PlexHome && !h.Member && !h.Invited:
		// Leaving Home is done only while their share of this server remains.
		if !h.Friend || h.Share.State != "accepted" || h.Share.ShareID == "" {
			return editProviderResult{"unknown", "PLEX_SHARE_LOST"}
		}
		return editProviderResult{"updated", "PLEX_HOME_REMOVED"}
	}
	return editProviderResult{"unknown", "REMOTE_UNVERIFIED"}
}

func (p *serverConnection) executeEditPlexHome(ctx context.Context, r editProviderRequest, s editProviderSnapshot, checkpoint func(string) error) (editProviderResult, error) {
	if match := reconcileEditPlexHome(r, s); match.Outcome == "updated" {
		return editProviderResult{"unchanged", match.Code}, nil
	}
	if checkpoint == nil || s.home == nil {
		return editProviderResult{"failed", "CHECKPOINT_REQUIRED"}, ErrConflict
	}
	before := *s.home
	stage := "plex_home_inviting"
	if !*r.PlexHome {
		stage = "plex_home_removing"
	}
	// Durable intent before the request, so an interrupted one is inspected
	// rather than repeated.
	if err := checkpoint(stage); err != nil {
		return editProviderResult{"failed", "CHECKPOINT_FAILED"}, err
	}
	var writeErr error
	if *r.PlexHome {
		writeErr = p.plexServer().InviteToHome(ctx, r.Name)
	} else {
		writeErr = p.plexServer().RemoveHomeUser(ctx, r.ID)
	}
	after, err := p.readPlexHome(ctx, r)
	if err != nil {
		return editProviderResult{"unknown", "REMOTE_UNVERIFIED"}, nil
	}
	if !*r.PlexHome && !after.Member {
		share := after.Share
		if !after.Friend || share.State != "accepted" || share.ShareID != before.Share.ShareID || share.AllLibraries != before.Share.AllLibraries || !editIDsEqual(share.LibraryIDs, before.Share.LibraryIDs) {
			return editProviderResult{"unknown", "PLEX_SHARE_LOST"}, nil
		}
	}
	if result := reconcileEditPlexHome(r, editProviderSnapshot{home: &after}); result.Outcome == "updated" {
		return result, nil
	}
	if writeErr != nil {
		return editProviderResult{"unknown", "REMOTE_UNVERIFIED"}, nil
	}
	return editProviderResult{"failed", "REMOTE_NOT_APPLIED"}, nil
}

func (p *serverConnection) reconcileEditPlexHomeNow(ctx context.Context, r editProviderRequest) (editProviderResult, error) {
	state, err := p.readPlexHome(ctx, r)
	if err != nil {
		return editProviderResult{"unknown", "REMOTE_INSPECTION_FAILED"}, err
	}
	return reconcileEditPlexHome(r, editProviderSnapshot{home: &state}), nil
}
