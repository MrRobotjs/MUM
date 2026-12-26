// Package tofa implements the read-only account sync for a Tofa server.
package tofa

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"app/server/providers/provider"
)

var Definition = provider.Definition{ID: "tofa", Name: "Tofa", Description: "Synchronize user accounts from a Tofa media server.", TestedVersion: "0.14.0", Access: provider.AccessEmailInvitation}

// LiveBarriers reports that Tofa's live playback events are trusted only
// between barriers: MUM records one when the connection starts, when a frame
// cannot be read and when it ends.
func (s *Server) LiveBarriers() bool { return true }

// TerminateMessages reports that Tofa cannot show a message when MUM stops a
// stream.
func (s *Server) TerminateMessages() bool { return false }

// EmailsIncomplete reports that Tofa's user list may leave an email out; MUM
// keeps the one it has.
func (s *Server) EmailsIncomplete() bool { return true }

var uuid = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func ValidMediaID(id string) bool { return uuid.MatchString(id) }

type Server struct {
	url, key  string
	transport provider.Transport
}

func New(cfg provider.Config) *Server {
	return &Server{strings.TrimRight(cfg.URL, "/"), cfg.APIKey, cfg.Transport}
}
func (s *Server) get(ctx context.Context, path string, out any) error {
	return s.transport.JSON(ctx, http.MethodGet, s.url+path, func(h http.Header) { h.Set("Authorization", "Bearer "+s.key) }, nil, out)
}

func (s *Server) Health(ctx context.Context) (provider.Info, error) {
	var info struct {
		Version string `json:"version"`
	}
	if err := s.get(ctx, "/api/v1/system/info", &info); err != nil {
		return provider.Info{}, err
	}
	if !provider.ValidText(info.Version, 128) {
		return provider.Info{}, errors.New("invalid Tofa server information")
	}
	return provider.Info{Name: "Tofa", Version: info.Version}, nil
}

func (s *Server) Test(ctx context.Context) (provider.Info, error) {
	info, err := s.Health(ctx)
	if err != nil {
		return provider.Info{}, err
	}
	if _, err := s.Users(ctx); err != nil {
		return provider.Info{}, err
	}
	return info, nil
}

// Libraries requests all server libraries rather than the administrator's
// active profile, whose access may be narrower than the server's catalogue.
func (s *Server) Libraries(ctx context.Context) ([]provider.Library, error) {
	var rows []struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		MediaType   string `json:"media_type"`
		LibraryKind string `json:"library_kind"`
	}
	if err := s.get(ctx, "/api/v1/libraries?all=true", &rows); err != nil {
		return nil, err
	}
	if rows == nil || len(rows) > 10000 {
		return nil, errors.New("invalid Tofa library snapshot")
	}
	result := make([]provider.Library, 0, len(rows))
	seen := make(map[string]bool, len(rows))
	for _, row := range rows {
		id := strings.ToLower(row.ID)
		if !uuid.MatchString(row.ID) || !provider.ValidText(row.Name, 255) || seen[id] {
			return nil, errors.New("invalid Tofa library snapshot")
		}
		kind := row.MediaType
		switch kind {
		case "movie", "other":
		case "tv":
			kind = "show"
		default:
			return nil, errors.New("unsupported Tofa library type")
		}
		if row.LibraryKind == "mixed" {
			kind = "mixed"
		}
		seen[id] = true
		result = append(result, provider.Library{ID: id, Name: row.Name, Type: kind})
	}
	return result, nil
}

func (s *Server) Users(ctx context.Context) ([]provider.User, error) {
	var rows []struct {
		ID          string          `json:"id"`
		Username    string          `json:"username"`
		Disabled    *bool           `json:"disabled"`
		Removed     bool            `json:"removed"`
		Admin       bool            `json:"is_admin"`
		Email       *string         `json:"email"`
		CreatedAt   *string         `json:"created_at"`
		Preferences *map[string]any `json:"preferences"`
	}
	if err := s.get(ctx, "/api/v1/users", &rows); err != nil {
		return nil, err
	}
	if rows == nil || len(rows) > 10000 {
		return nil, errors.New("invalid Tofa user snapshot")
	}
	// Access is the sharing grant: a server user who is not an administrator
	// and has no active grant (for example just after "Revoke access", before
	// Tofa marks them removed) has none.
	sharing, err := s.Sharing(ctx)
	if err != nil {
		return nil, err
	}
	// Each person's libraries are those of their grant, matched by email. An
	// email shared by two users or two grants cannot be matched, so those
	// accounts' libraries stay unknown.
	granted := map[string]bool{}
	grants := map[string]ShareGrant{}
	grantCount := map[string]int{}
	for _, g := range sharing.Grants {
		if g.Status == "active" && g.Email != "" {
			granted[g.Email] = true
			grants[g.Email] = g
			grantCount[g.Email]++
		}
	}
	emailCount := map[string]int{}
	for _, u := range rows {
		if u.Email != nil && *u.Email != "" {
			emailCount[strings.ToLower(*u.Email)]++
		}
	}
	result := make([]provider.User, 0, len(rows))
	seen := make(map[string]bool, len(rows))
	for _, u := range rows {
		id := strings.ToLower(u.ID)
		if !uuid.MatchString(u.ID) || !provider.ValidText(u.Username, 255) || u.Disabled == nil || u.Preferences == nil || seen[id] {
			return nil, errors.New("invalid Tofa user snapshot")
		}
		seen[id] = true
		email := ""
		if u.Email != nil {
			email = strings.ToLower(*u.Email)
		}
		active := !*u.Disabled && !u.Removed && (u.Admin || email == "" || granted[email])
		// A grant holds whole libraries; only the profiles people make inside
		// their own account can be limited further.
		item := provider.User{ID: id, Name: u.Username, Active: active, LibraryIDs: []string{}, Access: &provider.UserAccess{LibrariesKnown: false, RestrictionsKnown: true}}
		if u.Admin {
			item.Standing = provider.StandingAdministrator
		}
		switch {
		case u.Admin:
			// Administrators see every library.
			item.AllLibraries, item.Access.LibrariesKnown = true, true
		case email != "" && emailCount[email] == 1 && grantCount[email] <= 1:
			// No grant means no libraries.
			if g, ok := grants[email]; ok {
				item.AllLibraries = g.Unrestricted
				if !g.Unrestricted {
					item.LibraryIDs = append(item.LibraryIDs, g.Libraries...)
				}
			}
			item.Access.LibrariesKnown = true
		}
		if u.Email != nil && provider.ValidText(*u.Email, 255) {
			item.Email = *u.Email
		}
		if u.CreatedAt != nil {
			if when, err := time.Parse(time.RFC3339, *u.CreatedAt); err == nil {
				item.Profile = &provider.UserProfile{JoinDate: when.UTC().Format(time.RFC3339)}
			}
		}
		result = append(result, item)
	}
	var me struct {
		ID string `json:"id"`
	}
	if err := s.get(ctx, "/api/v1/users/me", &me); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		me.ID = ""
	}
	provider.MarkKeyHolder(result, strings.ToLower(me.ID))
	return result, nil
}
