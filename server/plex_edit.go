package main

import (
	"context"
	"encoding/xml"
	"errors"
	"log/slog"
	"slices"
	"strconv"

	"app/server/providers/plex"
	"app/server/providers/provider"
)

type editPlexState struct {
	Owner, Recipient string
	Friend           bool
	Username         string
	Plan             plexSharePreflight
	Attributes       []xml.Attr
}

func (p *serverConnection) prepareEditPlex(ctx context.Context, r editProviderRequest) (editProviderSnapshot, error) {
	s := editProviderSnapshot{}
	friend, err := p.plexServer().FriendState(ctx, r.ID, r.Name)
	if err != nil {
		return s, err
	}
	state := editPlexState{Owner: friend.Owner, Recipient: r.ID, Friend: friend.Friend, Username: friend.Username, Attributes: friend.Attributes}
	if r.Action == "delete_users" && !state.Friend {
		identity, err := p.plexIdentity(ctx)
		if err != nil {
			return s, err
		}
		shares, err := p.plexServer().SharedServers(ctx, identity.Machine)
		if err != nil {
			return s, err
		}
		if !completePlexList(shares.Size, shares.Offset, shares.Total, len(shares.Shares)) {
			return s, ErrConflict
		}
		ids := map[string]bool{}
		for _, share := range shares.Shares {
			if !plexNumericID(share.ID) || !plexNumericID(share.UserID) || ids[share.ID] || share.UserID == r.ID {
				return s, ErrConflict
			}
			ids[share.ID] = true
		}
		invites, err := p.plexSentInvitations(ctx)
		if err != nil {
			return s, err
		}
		for _, invite := range invites {
			// Plex can retain a friend request after the recipient declines
			// the share. Only ignore an explicit friend-only request here,
			// after confirming both the friendship and share are absent.
			friendOnly := invite.Friend && !invite.Server && !invite.Home && len(invite.Shares) == 0
			if invite.Account == r.ID && !friendOnly {
				return s, ErrConflict
			}
		}
	}
	if r.Action == "update_libraries" {
		if !r.AllLibraries && len(r.LibraryIDs) == 0 {
			return s, ErrConflict
		}
		plan, err := p.inspectPlexShare(ctx, r.ID, InvitationGrant{AllLibraries: r.AllLibraries, LibraryIDs: r.LibraryIDs})
		if err != nil {
			return s, err
		}
		if !state.Friend || plan.State != "accepted" || plan.ShareID == "" {
			return s, ErrConflict
		}
		if r.AllLibraries && !plan.AllLibraries {
			return s, errEditPlexDynamicAll
		}
		state.Plan = plan
	}
	if r.Action == "update_features" {
		// The settings belong to the friend, so the friend must share this
		// server for the edit to be about it.
		plan, err := p.inspectPlexShare(ctx, r.ID, InvitationGrant{AllLibraries: true})
		if err != nil {
			return s, err
		}
		if !state.Friend || plan.State != "accepted" || plan.ShareID == "" {
			return s, ErrConflict
		}
		if r.AllowDownloads == nil && r.AllowLiveTV == nil {
			return s, errEditSettingUnsupported
		}
		settings := plexFriendSettings(state.Attributes)
		if r.AllowDownloads != nil && !settings.DownloadsKnown || r.AllowLiveTV != nil && !settings.LiveTVKnown {
			return s, errEditSettingUnknown
		}
		// The write sends every setting back, so all of them must be readable.
		if _, ok := plex.ReadSharingSettings(state.Attributes); !ok || state.Username == "" {
			return s, errEditSettingUnknown
		}
		state.Plan = plan
	}
	s.PlexOwner = friend.Owner
	s.PlexRecipient = r.ID
	s.Group = editHash([]string{"plex", friend.Owner, r.ID})
	s.Absent = !state.Friend
	s.plex = &state
	s.Revision = editHash(state)
	return s, nil
}
func (p *serverConnection) reconcileEditPlex(r editProviderRequest, s editProviderSnapshot) editProviderResult {
	if r.Action == "delete_users" && s.Absent {
		return editProviderResult{"deleted", "PLEX_FRIEND_ABSENT"}
	}
	if r.Action == "update_libraries" && s.plex != nil && s.plex.Plan.AllLibraries == r.AllLibraries && (r.AllLibraries || editIDsEqual(s.plex.Plan.LibraryIDs, r.LibraryIDs)) {
		return editProviderResult{"updated", "GRANT_VERIFIED"}
	}
	if r.Action == "update_features" && s.plex != nil && s.plex.Friend {
		current := plexFriendSettings(s.plex.Attributes)
		if settingsMatch(current, r.AllowDownloads, r.AllowLiveTV) {
			return editProviderResult{"updated", "SETTINGS_VERIFIED"}
		}
		if settingsNotApplied(current, r.AllowDownloads, r.AllowLiveTV) {
			return editProviderResult{"failed", "REMOTE_NOT_APPLIED"}
		}
	}
	return editProviderResult{"unknown", "REMOTE_UNVERIFIED"}
}
func (p *serverConnection) executeEditPlex(ctx context.Context, r editProviderRequest, s editProviderSnapshot, checkpoint func(string) error) (editProviderResult, error) {
	match := p.reconcileEditPlex(r, s)
	if match.Outcome == "deleted" {
		return match, nil
	}
	if match.Outcome == "updated" {
		return editProviderResult{"unchanged", "GRANT_UNCHANGED"}, nil
	}
	if checkpoint == nil {
		return editProviderResult{"failed", "CHECKPOINT_REQUIRED"}, ErrConflict
	}
	// A features edit sends every setting: the read values with the changed
	// ones replaced.
	var settings plex.SharingSettings
	if r.Action == "update_features" {
		var ok bool
		if settings, ok = plex.ReadSharingSettings(s.plex.Attributes); !ok || s.plex.Username == "" {
			return editProviderResult{"failed", "SETTINGS_UNKNOWN"}, nil
		}
		if r.AllowDownloads != nil {
			settings.AllowSync = *r.AllowDownloads
		}
		if r.AllowLiveTV != nil {
			settings.AllowTuners = 0
			if *r.AllowLiveTV {
				settings.AllowTuners = 1
			}
		}
	}
	stage := "grant_dispatched"
	if r.Action == "delete_users" {
		stage = "delete_dispatched"
	}
	if err := checkpoint(stage); err != nil {
		return editProviderResult{"failed", "CHECKPOINT_FAILED"}, err
	}
	var writeErr error
	switch r.Action {
	case "delete_users":
		writeErr = p.plexServer().RemoveFriend(ctx, r.ID)
	case "update_features":
		writeErr = p.plexServer().UpdateSharingSettings(ctx, s.plex.Username, settings)
	default:
		plan := s.plex.Plan
		ids := []int64{}
		for _, section := range plan.Sections {
			n, e := strconv.ParseInt(section.CloudID, 10, 64)
			if e != nil {
				return editProviderResult{"failed", "INVALID_LIBRARY_MAPPING"}, e
			}
			ids = append(ids, n)
		}
		body := map[string]any{"server_id": plan.Machine, "shared_server": map[string]any{"library_section_ids": ids}}
		writeErr = p.plexServer().UpdateShare(ctx, plan.Machine, plan.ShareID, body)
	}
	if writeErr != nil {
		slog.Warn("Plex edit request failed", "action", r.Action, "error", writeErr)
	}
	after, err := p.prepareEditPlex(ctx, r)
	if err != nil {
		slog.Warn("Plex edit readback failed", "action", r.Action, "error", err)
		return editProviderResult{"unknown", "REMOTE_UNVERIFIED"}, nil
	}
	if r.Action == "update_libraries" && editPlexProtection(s.plex) != editPlexProtection(after.plex) {
		return editProviderResult{"unknown", "REMOTE_POLICY_CHANGED"}, nil
	}
	if r.Action == "update_features" && editPlexSettingsProtection(s.plex, r) != editPlexSettingsProtection(after.plex, r) {
		return editProviderResult{"unknown", "REMOTE_POLICY_CHANGED"}, nil
	}
	result := p.reconcileEditPlex(r, after)
	if result.Outcome == "updated" || result.Outcome == "deleted" {
		return result, nil
	}
	if writeErr != nil {
		return editProviderResult{"unknown", "REMOTE_UNVERIFIED"}, nil
	}
	return editProviderResult{"failed", "REMOTE_NOT_APPLIED"}, nil
}

func editPlexProtection(s *editPlexState) string {
	if s == nil {
		return ""
	}
	return editHash(struct {
		Owner, Recipient, Machine, Share, State string
		Friend, Known, Downloads                bool
		Attrs                                   []xml.Attr
	}{s.Owner, s.Recipient, s.Plan.Machine, s.Plan.ShareID, s.Plan.State, s.Friend, s.Plan.DownloadsKnown, s.Plan.AllowDownloads, s.Attributes})
}

// editPlexSettingsProtection is the friend and share minus the settings a
// Features edit changes.
func editPlexSettingsProtection(s *editPlexState, r editProviderRequest) string {
	if s == nil {
		return ""
	}
	attrs := slices.DeleteFunc(slices.Clone(s.Attributes), func(a xml.Attr) bool {
		return r.AllowDownloads != nil && a.Name.Local == "allowSync" || r.AllowLiveTV != nil && a.Name.Local == "allowTuners"
	})
	return editHash(struct {
		Owner, Recipient, Machine, Share, State string
		Friend, All                             bool
		Libraries                               []string
		Attrs                                   []xml.Attr
	}{s.Owner, s.Recipient, s.Plan.Machine, s.Plan.ShareID, s.Plan.State, s.Friend, s.Plan.AllLibraries, s.Plan.LibraryIDs, attrs})
}

// plexFriendSettings reads a friend's downloads (allowSync) and Live TV
// (allowTuners) settings.
func plexFriendSettings(attrs []xml.Attr) provider.AccessSettings {
	var out provider.AccessSettings
	for _, a := range attrs {
		switch a.Name.Local {
		case "allowSync":
			out.AllowDownloads, out.DownloadsKnown = plex.ExplicitBool(a.Value)
		case "allowTuners":
			out.AllowLiveTV, out.LiveTVKnown = plex.ExplicitBool(a.Value)
		}
	}
	return out
}

func plexFlag(on bool) string {
	if on {
		return "1"
	}
	return "0"
}

var errEditPlexDynamicAll = errors.New("PLEX_DYNAMIC_ALL_UNSUPPORTED")
