package audiobookshelf

import (
	"context"
	"maps"
	"net/http"
	"net/url"
	"slices"

	"app/server/providers/provider"
)

// Downloads for the Features edit. Audiobookshelf has no Live TV.

func (s *Server) SupportsDownloads() bool { return true }
func (s *Server) SupportsLiveTV() bool    { return false }

// AccessSettings reads the download permission.
func (s *Server) AccessSettings(user provider.Account) provider.AccessSettings {
	o := observed(user)
	if o == nil {
		return provider.AccessSettings{}
	}
	allowed, known := o.Permissions["download"]
	return provider.AccessSettings{DownloadsKnown: known, AllowDownloads: allowed}
}

// WriteFeatures sets the download permission and writes every other observed
// permission and the libraries back unchanged.
func (s *Server) WriteFeatures(ctx context.Context, user provider.Account, downloads, liveTV *bool) error {
	o := observed(user)
	if o == nil || liveTV != nil {
		return provider.ErrConflict
	}
	permissions := maps.Clone(o.Permissions)
	if downloads != nil {
		permissions["download"] = *downloads
	}
	libraries := slices.Clone(o.Libraries)
	if libraries == nil {
		libraries = []string{}
	}
	return s.api(ctx, http.MethodPatch, "/users/"+url.PathEscape(user.ID), map[string]any{"permissions": permissions, "librariesAccessible": libraries}, nil)
}

// StateWithoutSettings is the observed state minus the download permission
// when it is being changed.
func (s *Server) StateWithoutSettings(user provider.Account, downloads, _ bool) any {
	o := observed(user)
	if o == nil {
		return nil
	}
	v := *o
	v.Permissions = maps.Clone(v.Permissions)
	if downloads {
		delete(v.Permissions, "download")
	}
	return &v
}
