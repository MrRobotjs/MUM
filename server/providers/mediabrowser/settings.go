package mediabrowser

import (
	"context"
	"maps"

	"app/server/providers/provider"
)

// Downloads and Live TV for the Features edit.

func (s *Server) SupportsDownloads() bool { return true }
func (s *Server) SupportsLiveTV() bool    { return true }

// AccessSettings reads the policy's download and Live TV switches.
func (s *Server) AccessSettings(user provider.Account) provider.AccessSettings {
	policy := PolicyOf(user)
	var out provider.AccessSettings
	out.AllowDownloads, out.DownloadsKnown = policy["EnableContentDownloading"].(bool)
	out.AllowLiveTV, out.LiveTVKnown = policy["EnableLiveTvAccess"].(bool)
	return out
}

// WriteFeatures sets the non-nil settings and writes every other observed
// policy field back unchanged.
func (s *Server) WriteFeatures(ctx context.Context, user provider.Account, downloads, liveTV *bool) error {
	policy := maps.Clone(PolicyOf(user))
	if policy == nil {
		return provider.ErrConflict
	}
	if downloads != nil {
		policy["EnableContentDownloading"] = *downloads
	}
	if liveTV != nil {
		policy["EnableLiveTvAccess"] = *liveTV
	}
	return s.SetPolicy(ctx, user.ID, policy)
}

// StateWithoutSettings is the observed policy minus the settings being
// changed.
func (s *Server) StateWithoutSettings(user provider.Account, downloads, liveTV bool) any {
	policy := maps.Clone(PolicyOf(user))
	if policy == nil {
		return nil
	}
	if downloads {
		delete(policy, "EnableContentDownloading")
	}
	if liveTV {
		delete(policy, "EnableLiveTvAccess")
	}
	return &Observed{policy}
}
