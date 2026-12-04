package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"app/server/providers/provider"
	"app/server/providers/tofa"
)

// Tofa Disable revokes the person's sharing grant (Tofa's "Revoke access").
// Re-enable sends a new onboarding invitation with the same libraries; the
// account stays disabled, shown as pending, until it is accepted, which
// brings the same server user back with a new grant.

func (p *serverConnection) tofaServer() (*tofa.Server, error) {
	s, ok := p.module().(*tofa.Server)
	if !ok {
		return nil, errEditAccessUnsupported
	}
	return s, nil
}

func (p *serverConnection) prepareEditTofaAccess(ctx context.Context, r editProviderRequest) (editProviderSnapshot, error) {
	server, err := p.tofaServer()
	if err != nil {
		return editProviderSnapshot{}, err
	}
	access, err := server.AccountAccess(ctx, r.ID)
	if err != nil {
		return editProviderSnapshot{}, err
	}
	if access.Admin {
		return editProviderSnapshot{}, &provider.AccessRefusal{Reason: "server_admin"}
	}
	out := editProviderSnapshot{Group: editHash([]string{"tofa", p.config.URL, r.ID}), Absent: !access.Present}
	grant := ""
	if access.Grant != nil {
		grant = access.Grant.ID
	}
	out.Revision = editHash(struct {
		Present, Removed, Invited bool
		Grant                     string
		Grants                    *tofa.ShareGrant
	}{access.Present, access.Removed, access.Invited, grant, access.Grant})
	if r.Action == editDisableAccess && access.Grant != nil {
		if access.Grant.Role == "admin" {
			return editProviderSnapshot{}, &provider.AccessRefusal{Reason: "server_admin"}
		}
		ids := access.Grant.Libraries
		if access.Grant.Unrestricted {
			ids = []string{}
		}
		if out.Access, err = json.Marshal(librarySnapshot{access.Grant.Unrestricted, ids}); err != nil {
			return editProviderSnapshot{}, err
		}
	}
	return out, nil
}

func (p *serverConnection) executeEditTofaAccess(ctx context.Context, r editProviderRequest, checkpoint func(string) error) (editProviderResult, error) {
	server, err := p.tofaServer()
	if err != nil || checkpoint == nil {
		return editProviderResult{"failed", "CHECKPOINT_REQUIRED"}, ErrConflict
	}
	access, err := server.AccountAccess(ctx, r.ID)
	if err != nil {
		return editProviderResult{"failed", "REMOTE_INSPECTION_FAILED"}, err
	}
	if !access.Present {
		return editProviderResult{"failed", "REMOTE_ABSENT"}, nil
	}
	if r.Action == editDisableAccess {
		if access.Grant == nil {
			return editProviderResult{"failed", "NO_ACCESS"}, nil
		}
		if err := checkpoint("grant_revoke_dispatched"); err != nil {
			return editProviderResult{"failed", "CHECKPOINT_FAILED"}, err
		}
		_ = server.RevokeGrant(ctx, access.Grant.ID)
		return p.tofaRevokeResult(ctx, server, r.ID), nil
	}
	switch {
	case access.Grant != nil:
		return editProviderResult{"failed", "ACCESS_CHANGED_ON_SERVER"}, nil
	case access.Invited:
		return editProviderResult{"updated", "REINVITED"}, nil
	}
	var saved librarySnapshot
	if json.Unmarshal(r.Access, &saved) != nil || !saved.AllLibraries && len(saved.Libraries) == 0 {
		return editProviderResult{"failed", "ACCESS_SNAPSHOT_MISSING"}, ErrConflict
	}
	if err := checkpoint("invite_dispatched"); err != nil {
		return editProviderResult{"failed", "CHECKPOINT_FAILED"}, err
	}
	// The key is tied to this disabled state, so a lost response is answered
	// by Tofa with the same invitation rather than a second one.
	_, sendErr := server.CreateOnboardingInvite(ctx, "mum-"+editHash([]string{r.ID, r.Key})[:48], access.Email, saved.AllLibraries, saved.Libraries)
	if status, ok := errors.AsType[*provider.HTTPError](sendErr); ok && status.StatusCode == http.StatusConflict {
		// Tofa refuses an invitation while it is still settling a revoke.
		return editProviderResult{"failed", "INVITE_REFUSED_TRY_AGAIN"}, nil
	}
	result, err := p.reconcileEditTofaAccess(ctx, r)
	if err != nil || result.Outcome != "updated" {
		return editProviderResult{"unknown", "REMOTE_UNVERIFIED"}, nil
	}
	return result, nil
}

// tofaRevokeResult reads back a revoke: no active grant for the account.
func (p *serverConnection) tofaRevokeResult(ctx context.Context, server *tofa.Server, account string) editProviderResult {
	access, err := server.AccountAccess(ctx, account)
	switch {
	case err != nil:
		return editProviderResult{"unknown", "REMOTE_UNVERIFIED"}
	case access.Grant == nil:
		return editProviderResult{"updated", "SHARE_REMOVED"}
	}
	return editProviderResult{"failed", "REMOTE_NOT_APPLIED"}
}

// reconcileEditTofaAccess settles an uncertain Tofa Disable or Re-enable by
// reads only.
func (p *serverConnection) reconcileEditTofaAccess(ctx context.Context, r editProviderRequest) (editProviderResult, error) {
	server, err := p.tofaServer()
	if err != nil {
		return editProviderResult{"unknown", "ACCESS_UNSUPPORTED"}, err
	}
	access, err := server.AccountAccess(ctx, r.ID)
	if err != nil {
		return editProviderResult{"unknown", "REMOTE_INSPECTION_FAILED"}, err
	}
	switch {
	case !access.Present:
		return editProviderResult{"unknown", "REMOTE_UNVERIFIED"}, nil
	case r.Action == editDisableAccess && access.Grant == nil:
		return editProviderResult{"updated", "SHARE_REMOVED"}, nil
	case r.Action == editEnableAccess && access.Grant != nil:
		return editProviderResult{"updated", "ACCESS_RESTORED"}, nil
	case r.Action == editEnableAccess && access.Invited:
		return editProviderResult{"updated", "REINVITED"}, nil
	}
	return editProviderResult{"unknown", "REMOTE_UNVERIFIED"}, nil
}
