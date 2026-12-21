package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"
)

// moveCheck reports whether the actor may move service from owner to target,
// and whether that takes away the owner's last way to sign in. Target
// eligibility and delegate association are checked by the caller.
type moveCheck struct {
	allowed    bool
	lastSignIn bool
}

func readMoveCheck(ctx context.Context, tx *sql.Tx, actor, owner, service string) (moveCheck, error) {
	var out moveCheck
	if err := accountLinkTargetAuthority(ctx, tx, actor, owner); err != nil {
		if errors.Is(err, ErrForbidden) || errors.Is(err, ErrNotFound) {
			return out, nil
		}
		return out, err
	}
	other, err := otherSignInMethod(ctx, tx, owner, []string{service})
	if err != nil {
		return out, err
	}
	// A placeholder never signed in, so it has no sign-in to lose.
	placeholder, err := isPlaceholderPerson(ctx, tx, owner)
	if err != nil {
		return out, err
	}
	out.allowed = true
	out.lastSignIn = !other && !placeholder
	return out, nil
}

// moveServiceOwner hands one server account from one MUM account to another:
// the owner link and the plays recorded under the old owner. An unused
// placeholder left with no server accounts is retired. Signing in with
// the account (Plex included) follows the owner link. Requests, issues and
// roles stay with the MUM account.
func moveServiceOwner(ctx context.Context, tx *sql.Tx, actor, service, from, to string) error {
	now := utcTimestamp(time.Now())
	result, err := tx.ExecContext(ctx, "UPDATE service_links SET user_uuid=?,created_by=?,created_at=? WHERE service_uuid=? AND user_uuid=? AND link_kind='owner'", to, actor, now, service, from)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return ErrConflict
	}
	if _, err := tx.ExecContext(ctx, "UPDATE media_activity_history SET owner_uuid=? WHERE service_uuid=? AND owner_uuid=?", to, service, from); err != nil {
		return err
	}
	if err := auditDetails(ctx, tx, actor, "service.move", map[string]any{"service_uuid": service, "from": from, "to": to}); err != nil {
		return err
	}
	return retireEmptyPlaceholder(ctx, tx, actor, from, now)
}

func (a *App) moveAccountLink(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "administrator")
	if !ok {
		return
	}
	var input struct {
		Actor       string `json:"expected_actor_uuid"`
		Target      string `json:"expected_user_uuid"`
		Service     string `json:"expected_service_uuid"`
		Owner       string `json:"expected_owner_uuid"`
		Role        string `json:"role_revision"`
		Link        string `json:"link_revision"`
		Profile     string `json:"profile_revision"`
		Acknowledge bool   `json:"acknowledge_last_sign_in,omitempty"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	var out accountLinkRecord
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		var server int64
		if err := tx.QueryRowContext(r.Context(), "SELECT server_id FROM service_accounts WHERE uuid=?", r.PathValue("service")).Scan(&server); err != nil {
			return err
		}
		if busy, err := editSourceBusy(r.Context(), tx, server, ""); err != nil {
			return err
		} else if busy {
			return ErrConflict
		}
		current, err := readAccountLink(r.Context(), tx, actor.UUID, bearer(r), r.PathValue("user"), r.PathValue("service"))
		if err != nil {
			return err
		}
		if input.Actor != actor.UUID {
			return ErrForbidden
		}
		if input.Target != current.Target || input.Service != current.Service || input.Owner == "" || input.Owner != current.Owner {
			return ErrConflict
		}
		if input.Role != current.RoleRevision || input.Link != current.LinkRevision || input.Profile != current.ProfileRevision {
			return ErrConflict
		}
		if !current.CanMove {
			return ErrConflict
		}
		if current.MoveLastSignIn && !input.Acknowledge {
			return errLastSignInAcknowledgement
		}
		if err = moveServiceOwner(r.Context(), tx, actor.UUID, current.Service, current.Owner, current.Target); err != nil {
			return err
		}
		out, err = readAccountLink(r.Context(), tx, actor.UUID, bearer(r), current.Target, current.Service)
		return err
	})
	if errors.Is(err, errLastSignInAcknowledgement) {
		fail(w, 409, "LAST_SIGN_IN_ACKNOWLEDGEMENT_REQUIRED", "This is the only way the current owner signs in. Confirm that they will not be able to sign in until they get another way.")
		return
	}
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, out)
}
