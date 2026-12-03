package tofa

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"app/server/providers/provider"
)

// A person's access to a Tofa server is their sharing grant. Removing the
// grant (Tofa's "Revoke access") ends it and Tofa marks the server user
// removed a few seconds later; a new onboarding invitation, once accepted,
// brings the same server user back with a new grant. Grants are tied to
// server users by email only.

// ShareGrant is one entry of the server's sharing list: an accepted grant or
// a pending invitation.
type ShareGrant struct {
	ID           string
	Email        string
	Status       string
	Role         string
	Unrestricted bool
	Libraries    []string
}

// Sharing is the server's complete sharing list.
type Sharing struct {
	Grants, Invites []ShareGrant
}

var errSharingIncomplete = errors.New("invalid or incomplete Tofa sharing list")

// Sharing reads the grants and pending invitations. A list whose total says
// more exist than were returned is refused, never treated as complete.
func (s *Server) Sharing(ctx context.Context) (Sharing, error) {
	type entry struct {
		ID           *string   `json:"id"`
		Email        *string   `json:"email"`
		Status       string    `json:"status"`
		Role         *string   `json:"role"`
		Unrestricted *bool     `json:"unrestricted_libraries"`
		LibraryIDs   *[]string `json:"library_ids"`
	}
	var response struct {
		Grants  *[]entry `json:"grants"`
		Invites *[]entry `json:"invites"`
		Total   *int64   `json:"total"`
	}
	if err := s.get(ctx, "/api/v1/sharing", &response); err != nil {
		return Sharing{}, err
	}
	if response.Grants == nil || response.Invites == nil || len(*response.Grants)+len(*response.Invites) > 10000 ||
		response.Total != nil && *response.Total > int64(len(*response.Grants)+len(*response.Invites)) {
		return Sharing{}, errSharingIncomplete
	}
	convert := func(rows []entry) ([]ShareGrant, error) {
		out := []ShareGrant{}
		seen := map[string]bool{}
		for _, r := range rows {
			if r.ID == nil || *r.ID == "" || len(*r.ID) > 128 || seen[*r.ID] {
				return nil, errSharingIncomplete
			}
			seen[*r.ID] = true
			g := ShareGrant{ID: *r.ID, Status: r.Status, Libraries: []string{}}
			if r.Email != nil {
				g.Email = strings.ToLower(*r.Email)
			}
			if r.Role != nil {
				g.Role = *r.Role
			}
			if r.Unrestricted != nil {
				g.Unrestricted = *r.Unrestricted
			}
			if r.LibraryIDs != nil {
				for _, id := range *r.LibraryIDs {
					id = strings.ToLower(id)
					if !uuid.MatchString(id) {
						return nil, errSharingIncomplete
					}
					g.Libraries = append(g.Libraries, id)
				}
			}
			out = append(out, g)
		}
		return out, nil
	}
	grants, err := convert(*response.Grants)
	if err != nil {
		return Sharing{}, err
	}
	invites, err := convert(*response.Invites)
	if err != nil {
		return Sharing{}, err
	}
	return Sharing{grants, invites}, nil
}

// RevokeGrant removes one grant: Tofa's "Revoke access".
func (s *Server) RevokeGrant(ctx context.Context, id string) error {
	if !uuid.MatchString(strings.ToLower(id)) {
		return provider.ErrConflict
	}
	return s.transport.JSON(ctx, http.MethodDelete, s.url+"/api/v1/sharing/grants/"+id, func(h http.Header) { h.Set("Authorization", "Bearer "+s.key) }, nil, nil)
}

// AccountAccess is one server user's access, read from the complete user and
// sharing lists.
type AccountAccess struct {
	Present, Admin, Removed bool
	Email                   string
	// Grant is the user's active grant, nil when there is none.
	Grant *ShareGrant
	// Invited reports a pending invitation for the user's email: in the
	// sharing list, or an onboarding invitation Tofa has queued, is waiting
	// to send (it holds back a second email to the same address) or sent.
	Invited bool
}

type userRow struct {
	ID       string  `json:"id"`
	Username string  `json:"username"`
	Disabled *bool   `json:"disabled"`
	Removed  bool    `json:"removed"`
	Admin    bool    `json:"is_admin"`
	Email    *string `json:"email"`
}

// AccountAccess reads a server user's grant and invitation. A user without an
// email, or an email shared by two users, two grants or two invitations,
// cannot be matched safely and is a conflict.
func (s *Server) AccountAccess(ctx context.Context, id string) (AccountAccess, error) {
	id = strings.ToLower(id)
	if !uuid.MatchString(id) {
		return AccountAccess{}, provider.ErrConflict
	}
	var rows []userRow
	if err := s.get(ctx, "/api/v1/users", &rows); err != nil {
		return AccountAccess{}, err
	}
	if rows == nil || len(rows) > 10000 {
		return AccountAccess{}, provider.ErrConflict
	}
	sharing, err := s.Sharing(ctx)
	if err != nil {
		return AccountAccess{}, err
	}
	out := AccountAccess{}
	emails := map[string]int{}
	for _, u := range rows {
		email := ""
		if u.Email != nil {
			email = strings.ToLower(*u.Email)
		}
		if email != "" {
			emails[email]++
		}
		if strings.ToLower(u.ID) == id {
			if out.Present {
				return AccountAccess{}, provider.ErrConflict
			}
			out = AccountAccess{Present: true, Admin: u.Admin, Removed: u.Removed, Email: email}
		}
	}
	if !out.Present {
		return out, nil
	}
	if out.Email == "" || emails[out.Email] != 1 {
		return AccountAccess{}, provider.ErrConflict
	}
	for i, g := range sharing.Grants {
		if g.Email != out.Email || g.Status != "active" {
			continue
		}
		if out.Grant != nil {
			return AccountAccess{}, provider.ErrConflict
		}
		out.Grant = &sharing.Grants[i]
	}
	for _, g := range sharing.Invites {
		if g.Email == out.Email {
			out.Invited = true
		}
	}
	var onboarding []OnboardingInvite
	if err := s.get(ctx, "/api/v1/onboarding/invites", &onboarding); err != nil {
		return AccountAccess{}, err
	}
	if onboarding == nil || len(onboarding) > 10000 {
		return AccountAccess{}, provider.ErrConflict
	}
	for _, invite := range onboarding {
		if strings.EqualFold(invite.Email, out.Email) && (invite.State == "queued" || invite.State == "waiting" || invite.State == "invited") {
			out.Invited = true
		}
	}
	return out, nil
}
