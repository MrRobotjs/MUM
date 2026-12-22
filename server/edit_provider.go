package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"app/server/providers/provider"
)

// A Features edit is refused for a setting the server cannot change, and for
// one whose current value the server did not report.
var (
	errEditSettingUnsupported = errors.New("EDIT_SETTING_UNSUPPORTED")
	errEditSettingUnknown     = errors.New("EDIT_SETTING_UNKNOWN")
)

type editProviderRequest struct {
	Action, ID, Name string
	AllLibraries     bool
	LibraryIDs       []string
	// Access is the access a Re-enable restores (the snapshot a Disable
	// saved), or that a Disable is about to remove.
	Access json.RawMessage
	// Key identifies the account's state when the operation was prepared,
	// for idempotency keys sent to the server.
	Key string
	// AllowDownloads and AllowLiveTV are an update_features edit's settings
	// (nil leaves one as it is); PlexHome is a set_plex_home edit's choice.
	AllowDownloads, AllowLiveTV, PlexHome *bool
}
type editProviderSnapshot struct {
	Revision, Group, PlexOwner, PlexRecipient string
	Absent                                    bool
	// Access is the account's current access for a Disable, nil when it has
	// none.
	Access json.RawMessage
	user   remoteReview
	plex   *editPlexState
	home   *editPlexHomeState
}
type editProviderResult struct{ Outcome, Code string }

func editHash(v any) string { b, _ := json.Marshal(v); return fmt.Sprintf("%x", sha256.Sum256(b)) }
func (p *serverConnection) prepareEditUser(ctx context.Context, r editProviderRequest) (editProviderSnapshot, error) {
	if editAccessAction(r.Action) {
		return p.prepareEditAccess(ctx, r)
	}
	if r.Action == "set_plex_home" {
		return p.prepareEditPlexHome(ctx, r)
	}
	if r.Action != "delete_users" && r.Action != "update_libraries" && r.Action != "update_features" {
		return editProviderSnapshot{}, ErrConflict
	}
	if r.Action == "update_features" && !sharesServer(p.config.Type) {
		editor, ok := p.module().(accessSettingsEditor)
		if !ok || r.AllowDownloads == nil && r.AllowLiveTV == nil || r.AllowDownloads != nil && !editor.SupportsDownloads() || r.AllowLiveTV != nil && !editor.SupportsLiveTV() {
			return editProviderSnapshot{}, errEditSettingUnsupported
		}
	}
	if r.Action == "update_libraries" {
		// A module that cannot edit library access cannot take part. Plex edit
		// edits use the core's sharing workflow (prepareEditPlex).
		if m := p.module(); m != nil && !sharesServer(p.config.Type) {
			if _, edits := m.(libraryAccessEditor); !edits {
				return editProviderSnapshot{}, fmt.Errorf("EDIT_LIBRARY_UNSUPPORTED")
			}
		}
		if r.AllLibraries && len(r.LibraryIDs) > 0 {
			return editProviderSnapshot{}, ErrConflict
		}
		libs, err := p.Libraries(ctx)
		if err != nil {
			return editProviderSnapshot{}, err
		}
		seen := map[string]bool{}
		available := map[string]bool{}
		for _, l := range libs {
			available[l.ID] = true
		}
		for _, id := range r.LibraryIDs {
			if !available[id] || seen[id] {
				return editProviderSnapshot{}, ErrConflict
			}
			seen[id] = true
		}
	}
	if sharesServer(p.config.Type) {
		return p.prepareEditPlex(ctx, r)
	}
	u, err := p.inspectProvisionedUser(ctx, r.ID, r.Name)
	if err != nil {
		return editProviderSnapshot{}, err
	}
	if r.Action == "update_features" && !u.Absent {
		settings := p.module().(accessSettingsEditor).AccessSettings(u)
		if r.AllowDownloads != nil && !settings.DownloadsKnown || r.AllowLiveTV != nil && !settings.LiveTVKnown {
			return editProviderSnapshot{}, errEditSettingUnknown
		}
	}
	s := editProviderSnapshot{Group: editHash([]string{p.config.Type, p.config.URL, r.ID}), Absent: u.Absent, user: u}
	s.Revision = editHash(u)
	return s, nil
}

// editSettingsMatch reports whether the account already has every setting
// the Features edit sets; a setting left nil always matches.
func (p *serverConnection) editSettingsMatch(r editProviderRequest, u remoteReview) bool {
	editor, ok := p.module().(accessSettingsEditor)
	if !ok {
		return false
	}
	return settingsMatch(editor.AccessSettings(u), r.AllowDownloads, r.AllowLiveTV)
}

func settingsMatch(s provider.AccessSettings, downloads, liveTV *bool) bool {
	return (downloads == nil || s.DownloadsKnown && s.AllowDownloads == *downloads) && (liveTV == nil || s.LiveTVKnown && s.AllowLiveTV == *liveTV)
}

// settingsNotApplied reports that the server still shows the old value of
// every setting the edit changes. Settings are safe to send again, so such an
// edit ends as not applied instead of waiting for review.
func settingsNotApplied(s provider.AccessSettings, downloads, liveTV *bool) bool {
	return (downloads != nil || liveTV != nil) && (downloads == nil || s.DownloadsKnown && s.AllowDownloads != *downloads) && (liveTV == nil || s.LiveTVKnown && s.AllowLiveTV != *liveTV)
}
func (p *serverConnection) editGrantMatches(ctx context.Context, r editProviderRequest, u remoteReview) bool {
	if m, ok := p.module().(libraryGrantMatcher); ok {
		return m.LibraryGrantMatches(ctx, u, r.AllLibraries, r.LibraryIDs)
	}
	if m, ok := p.module().(libraryAccessEditor); ok {
		all, ids, known := m.LibraryAccess(u)
		return known && all == r.AllLibraries && (all || editIDsEqual(ids, r.LibraryIDs))
	}
	return false
}
func editIDsEqual(a, b []string) bool {
	a = slices.Clone(a)
	b = slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}
func (p *serverConnection) editWriteGrant(ctx context.Context, r editProviderRequest, u remoteReview) error {
	ids := slices.Clone(r.LibraryIDs)
	if ids == nil {
		ids = []string{}
	}
	if r.Action == "update_features" {
		if m, ok := p.module().(accessSettingsEditor); ok {
			return m.WriteFeatures(ctx, u, r.AllowDownloads, r.AllowLiveTV)
		}
		return ErrConflict
	}
	if m, ok := p.module().(libraryAccessEditor); ok {
		return m.WriteLibraryAccess(ctx, u, r.AllLibraries, ids)
	}
	return ErrConflict
}
func (p *serverConnection) executeEditUser(ctx context.Context, r editProviderRequest, s editProviderSnapshot, checkpoint func(string) error) (editProviderResult, error) {
	fresh, err := p.prepareEditUser(ctx, r)
	if err != nil {
		return editProviderResult{"failed", "REMOTE_INSPECTION_FAILED"}, err
	}
	if fresh.Revision != s.Revision {
		return editProviderResult{"failed", "REMOTE_CHANGED"}, ErrConflict
	}
	if editAccessAction(r.Action) {
		return p.executeEditAccess(ctx, r, fresh, checkpoint)
	}
	if r.Action == "set_plex_home" {
		return p.executeEditPlexHome(ctx, r, fresh, checkpoint)
	}
	if sharesServer(p.config.Type) {
		return p.executeEditPlex(ctx, r, fresh, checkpoint)
	}
	if fresh.Absent {
		if r.Action == "delete_users" {
			return editProviderResult{"deleted", "REMOTE_ABSENT"}, nil
		}
		return editProviderResult{"failed", "REMOTE_ABSENT"}, nil
	}
	if r.Action == "update_libraries" && p.editGrantMatches(ctx, r, fresh.user) {
		return editProviderResult{"unchanged", "GRANT_UNCHANGED"}, nil
	}
	if r.Action == "update_features" && p.editSettingsMatch(r, fresh.user) {
		return editProviderResult{"unchanged", "SETTINGS_UNCHANGED"}, nil
	}
	if checkpoint == nil {
		return editProviderResult{"failed", "CHECKPOINT_REQUIRED"}, ErrConflict
	}
	if r.Action == "delete_users" && !fresh.user.Disabled {
		if err = checkpoint("disable_dispatched"); err != nil {
			return editProviderResult{"failed", "CHECKPOINT_FAILED"}, err
		}
		_ = p.disableProvisionedUser(ctx, fresh.user)
		u, e := p.inspectProvisionedUser(ctx, r.ID, r.Name)
		if e != nil || (!u.Absent && !u.Disabled) {
			return editProviderResult{"unknown", "DISABLE_UNVERIFIED"}, nil
		}
		fresh.user = u
		if u.Absent {
			return editProviderResult{"deleted", "REMOTE_ABSENT"}, nil
		}
	}
	stage := "grant_dispatched"
	if r.Action == "delete_users" {
		stage = "delete_dispatched"
	}
	if err = checkpoint(stage); err != nil {
		return editProviderResult{"failed", "CHECKPOINT_FAILED"}, err
	}
	if r.Action == "delete_users" {
		if m, ok := p.module().(nameDeleter); ok {
			checked, e := p.prepareEditUser(ctx, r)
			u := checked.user
			if e != nil || u.Absent || !u.Disabled {
				return editProviderResult{"failed", "REMOTE_CHANGED"}, ErrConflict
			}
			err = m.DeleteVerifiedByName(ctx, u)
		} else {
			err = p.deleteRecordedUser(ctx, fresh.user)
		}
	} else {
		err = p.editWriteGrant(ctx, r, fresh.user)
	}
	if r.Action == "update_libraries" || r.Action == "update_features" {
		observed, inspectErr := p.inspectProvisionedUser(ctx, r.ID, r.Name)
		if inspectErr != nil {
			return editProviderResult{"unknown", "REMOTE_UNVERIFIED"}, nil
		}
		protect := p.editGrantProtection
		if r.Action == "update_features" {
			protect = func(u remoteReview) string { return p.editSettingsProtection(r, u) }
		}
		if observed.Absent || protect(observed) != protect(fresh.user) {
			return editProviderResult{"unknown", "REMOTE_POLICY_CHANGED"}, nil
		}
	}
	result, readErr := p.reconcileEditUser(ctx, r)
	if readErr != nil {
		return editProviderResult{"unknown", "REMOTE_UNVERIFIED"}, nil
	}
	if result.Outcome == "updated" || result.Outcome == "deleted" {
		return result, nil
	}
	if err != nil {
		return editProviderResult{"unknown", "REMOTE_UNVERIFIED"}, nil
	}
	return editProviderResult{"failed", "REMOTE_NOT_APPLIED"}, nil
}
func (p *serverConnection) reconcileEditUser(ctx context.Context, r editProviderRequest) (editProviderResult, error) {
	if editAccessAction(r.Action) {
		return p.reconcileEditAccess(ctx, r)
	}
	if r.Action == "set_plex_home" {
		return p.reconcileEditPlexHomeNow(ctx, r)
	}
	s, err := p.prepareEditUser(ctx, r)
	if err != nil {
		return editProviderResult{"unknown", "REMOTE_INSPECTION_FAILED"}, err
	}
	if sharesServer(p.config.Type) {
		return p.reconcileEditPlex(r, s), nil
	}
	if r.Action == "delete_users" && s.Absent {
		return editProviderResult{"deleted", "REMOTE_ABSENT"}, nil
	}
	if r.Action == "update_libraries" && !s.Absent && p.editGrantMatches(ctx, r, s.user) {
		return editProviderResult{"updated", "GRANT_VERIFIED"}, nil
	}
	if r.Action == "update_features" && !s.Absent {
		if p.editSettingsMatch(r, s.user) {
			return editProviderResult{"updated", "SETTINGS_VERIFIED"}, nil
		}
		if editor, ok := p.module().(accessSettingsEditor); ok && settingsNotApplied(editor.AccessSettings(s.user), r.AllowDownloads, r.AllowLiveTV) {
			return editProviderResult{"failed", "REMOTE_NOT_APPLIED"}, nil
		}
	}
	return editProviderResult{"unknown", "REMOTE_UNVERIFIED"}, nil
}

// editSettingsProtection excludes only the settings a Features edit changes
// from the observed state.
func (p *serverConnection) editSettingsProtection(r editProviderRequest, u remoteReview) string {
	if m, ok := p.module().(accessSettingsEditor); ok {
		u.Detail = m.StateWithoutSettings(u, r.AllowDownloads != nil, r.AllowLiveTV != nil)
	}
	return editHash(u)
}

// editGrantProtection excludes only the intended grant from the exact observed
// identity/policy. Readback must preserve every other observed restriction.
func (p *serverConnection) editGrantProtection(u remoteReview) string {
	if m, ok := p.module().(libraryAccessEditor); ok {
		u.Detail = m.StateWithoutLibraryAccess(u)
	}
	return editHash(u)
}
