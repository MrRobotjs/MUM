package mediabrowser

import (
	"context"
	"encoding/json"
	"maps"
	"slices"

	"app/server/providers/provider"
)

// Access is what disabling an account takes away and re-enabling gives back:
// its libraries, Live TV and channels. Its login and every other policy
// field stay as they are.
type Access struct {
	AllLibraries bool     `json:"all_libraries"`
	Libraries    []string `json:"library_ids"`
	LiveTV       bool     `json:"live_tv"`
	AllChannels  bool     `json:"all_channels"`
	Channels     []string `json:"channel_ids"`
}

var accessKeys = []string{"EnableAllFolders", "EnabledFolders", "EnableLiveTvAccess", "EnableAllChannels", "EnabledChannels"}

func stringList(value any) ([]string, bool) {
	rows, ok := value.([]any)
	if !ok {
		if typed, ok := value.([]string); ok {
			return slices.Clone(typed), true
		}
		return nil, false
	}
	out := []string{}
	for _, row := range rows {
		s, ok := row.(string)
		if !ok || s == "" || slices.Contains(out, s) {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

// accessOf reads the access fields of a policy; every one must be present
// with its expected type.
func accessOf(policy map[string]any) (Access, bool) {
	var a Access
	var ok [5]bool
	a.AllLibraries, ok[0] = policy["EnableAllFolders"].(bool)
	a.Libraries, ok[1] = stringList(policy["EnabledFolders"])
	a.LiveTV, ok[2] = policy["EnableLiveTvAccess"].(bool)
	a.AllChannels, ok[3] = policy["EnableAllChannels"].(bool)
	a.Channels, ok[4] = stringList(policy["EnabledChannels"])
	if slices.Contains(ok[:], false) {
		return Access{}, false
	}
	slices.Sort(a.Libraries)
	slices.Sort(a.Channels)
	return a, true
}

func (a Access) none() bool {
	return !a.AllLibraries && len(a.Libraries) == 0 && !a.LiveTV && !a.AllChannels && len(a.Channels) == 0
}

func (a Access) equal(b Access) bool {
	return a.AllLibraries == b.AllLibraries && slices.Equal(a.Libraries, b.Libraries) && a.LiveTV == b.LiveTV && a.AllChannels == b.AllChannels && slices.Equal(a.Channels, b.Channels)
}

func (a Access) apply(policy map[string]any) {
	policy["EnableAllFolders"] = a.AllLibraries
	policy["EnabledFolders"] = append([]string{}, a.Libraries...)
	policy["EnableLiveTvAccess"] = a.LiveTV
	policy["EnableAllChannels"] = a.AllChannels
	policy["EnabledChannels"] = append([]string{}, a.Channels...)
}

// AccessSnapshot is the account's current access. An account with the older
// blocked-folders setting is refused: the server then ignores the enabled
// libraries, so taking them away would not remove access.
func (s *Server) AccessSnapshot(user provider.Account) ([]byte, error) {
	policy := PolicyOf(user)
	if policy == nil {
		return nil, provider.ErrConflict
	}
	if blocked, present := policy["BlockedMediaFolders"]; present && blocked != nil {
		if list, ok := blocked.([]any); !ok || len(list) > 0 {
			return nil, &provider.AccessRefusal{Reason: "legacy_blocked_folders"}
		}
	}
	access, ok := accessOf(policy)
	if !ok {
		return nil, provider.ErrConflict
	}
	if access.none() {
		return nil, &provider.AccessRefusal{Reason: "no_access"}
	}
	return json.Marshal(access)
}

// SuspendAccess removes every library, Live TV and every channel, writing the
// rest of the observed policy back unchanged.
func (s *Server) SuspendAccess(ctx context.Context, user provider.Account) error {
	policy := maps.Clone(PolicyOf(user))
	if policy == nil {
		return provider.ErrConflict
	}
	Access{}.apply(policy)
	return s.SetPolicy(ctx, user.ID, policy)
}

func (s *Server) AccessSuspended(_ context.Context, user provider.Account) bool {
	access, ok := accessOf(PolicyOf(user))
	return ok && access.none()
}

// RestoreAccess writes the snapshot's access back, keeping every other
// observed policy field.
func (s *Server) RestoreAccess(ctx context.Context, user provider.Account, snapshot []byte) error {
	var access Access
	policy := maps.Clone(PolicyOf(user))
	if policy == nil || json.Unmarshal(snapshot, &access) != nil {
		return provider.ErrConflict
	}
	access.apply(policy)
	return s.SetPolicy(ctx, user.ID, policy)
}

func (s *Server) AccessRestored(_ context.Context, user provider.Account, snapshot []byte) bool {
	var want Access
	if json.Unmarshal(snapshot, &want) != nil {
		return false
	}
	slices.Sort(want.Libraries)
	slices.Sort(want.Channels)
	got, ok := accessOf(PolicyOf(user))
	return ok && got.equal(want)
}

// StateWithoutAccess is the observed policy minus the fields disabling
// changes, so MUM can check that nothing else changed.
func (s *Server) StateWithoutAccess(user provider.Account) any {
	policy := maps.Clone(PolicyOf(user))
	if policy == nil {
		return nil
	}
	for _, key := range accessKeys {
		delete(policy, key)
	}
	return &Observed{policy}
}

// CanonicalAccountID is the form MUM matches user IDs in: Jellyfin and Emby
// write the same ID with or without dashes and in either case.
func (s *Server) CanonicalAccountID(id string) string { return CanonicalUserID(id) }
