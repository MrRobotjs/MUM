package kavita

import (
	"context"
	"slices"

	"app/server/providers/provider"
)

// Downloads for the Features edit: Kavita's Download role. Kavita has no
// Live TV.

func (s *Server) SupportsDownloads() bool { return true }
func (s *Server) SupportsLiveTV() bool    { return false }

// AccessSettings reads the Download role; administrators can always download.
func (s *Server) AccessSettings(user provider.Account) provider.AccessSettings {
	o := observed(user)
	if o == nil {
		return provider.AccessSettings{}
	}
	return provider.AccessSettings{DownloadsKnown: true, AllowDownloads: slices.Contains(o.Roles, "Download") || slices.Contains(o.Roles, "Admin")}
}

// WriteFeatures adds or removes the Download role and writes every other
// observed role, the libraries and the age limit back unchanged.
func (s *Server) WriteFeatures(ctx context.Context, user provider.Account, downloads, liveTV *bool) error {
	o := observed(user)
	if o == nil || liveTV != nil {
		return provider.ErrConflict
	}
	wanted := slices.DeleteFunc(slices.Clone(o.Roles), func(role string) bool { return role == "Download" })
	if downloads != nil && *downloads || downloads == nil && slices.Contains(o.Roles, "Download") {
		wanted = append(wanted, "Download")
	}
	return s.update(ctx, *o, wanted, o.Libraries)
}

// StateWithoutSettings is the observed state minus the Download role when it
// is being changed. Kavita does not keep roles in order, so they are sorted.
func (s *Server) StateWithoutSettings(user provider.Account, downloads, _ bool) any {
	o := observed(user)
	if o == nil {
		return nil
	}
	v := *o
	v.Roles = slices.Clone(v.Roles)
	if downloads {
		v.Roles = slices.DeleteFunc(v.Roles, func(role string) bool { return role == "Download" })
	}
	slices.Sort(v.Roles)
	v.Libraries = slices.Sorted(slices.Values(v.Libraries))
	return &v
}
