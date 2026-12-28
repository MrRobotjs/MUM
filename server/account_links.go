package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"time"
)

// Capabilities are snapshot hints. Every write recomputes them with the current
// session, hierarchy and link state inside the single writer transaction.
type accountLinkRecord struct {
	Actor           string `json:"actor_uuid"`
	Target          string `json:"user_uuid"`
	Service         string `json:"service_uuid"`
	RoleRevision    string `json:"role_revision"`
	LinkRevision    string `json:"link_revision"`
	ProfileRevision string `json:"profile_revision"`
	CanLink         bool   `json:"can_link"`
	CanUnlink       bool   `json:"can_unlink"`
	// LastSignIn reports that unlinking would leave the person no working way
	// to sign in; the unlink must then be acknowledged.
	LastSignIn bool `json:"last_sign_in"`
	// Owner is the MUM account that owns the server account now, when it is
	// not the target. CanMove reports that it can move to the target, and
	// MoveLastSignIn that the move leaves the owner no way to sign in.
	Owner          string `json:"owner_uuid,omitempty"`
	CanMove        bool   `json:"can_move"`
	MoveLastSignIn bool   `json:"move_last_sign_in"`
}

func accountLinkTargetAuthority(ctx context.Context, tx *sql.Tx, actor, target string) error {
	authority, err := readAdminRoleHierarchyActor(ctx, tx, actor, "link_accounts")
	if err != nil {
		return err
	}
	// The owner can maintain their own links. Delegated administrators cannot
	// change the owner's, their own or an equal/higher-ranked principal's links.
	if authority.Owner {
		var exists bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM user_accounts WHERE uuid=?)", target).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		return nil
	}
	if err := checkAdminRoleHierarchyTarget(ctx, tx, authority, target); err != nil {
		return err
	}
	return checkRolesHeld(ctx, tx, authority, target)
}

// waitingRolesGivable reports whether the actor may give the roles waiting on
// a server account: linking it gives them to the person.
func waitingRolesGivable(ctx context.Context, tx *sql.Tx, actor, service string) (bool, error) {
	authority, err := readAdminRoleHierarchyActor(ctx, tx, actor, "link_accounts")
	if err != nil || authority.Owner {
		return err == nil, err
	}
	err = checkAdminRoleHierarchyTarget(ctx, tx, authority, service)
	if err == nil {
		err = checkRolesHeld(ctx, tx, authority, service)
	}
	var administrator bool
	if err == nil {
		// Only the owner gives Administrator.
		err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM service_account_roles s JOIN admin_role_permissions p ON p.role_id=s.role_id WHERE s.service_uuid=? AND p.permission_id='admin')", service).Scan(&administrator)
	}
	if errors.Is(err, ErrForbidden) {
		return false, nil
	}
	return err == nil && !administrator, err
}

func readAccountLink(ctx context.Context, tx *sql.Tx, actor, access, target, service string) (accountLinkRecord, error) {
	out := accountLinkRecord{Actor: actor, Target: target, Service: service}
	if !validAdminMemberCursor(target) || !validAdminMemberCursor(service) {
		return out, ErrNotFound
	}
	if err := accountPreferenceAuthority(ctx, tx, actor, access); err != nil {
		return out, err
	}
	if err := accountLinkTargetAuthority(ctx, tx, actor, target); err != nil {
		return out, err
	}
	var role, link, profile int64
	var active, serviceActive bool
	var expires, serviceExpires sql.NullString
	if err := tx.QueryRowContext(ctx, "SELECT profile_revision,is_active,access_expires_at FROM user_accounts WHERE uuid=?", target).Scan(&profile, &active, &expires); err != nil {
		return out, err
	}
	if err := tx.QueryRowContext(ctx, "SELECT is_active,access_expires_at FROM service_accounts WHERE uuid=?", service).Scan(&serviceActive, &serviceExpires); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			err = ErrNotFound
		}
		return out, err
	}
	var owner sql.NullString
	if err := tx.QueryRowContext(ctx, "SELECT user_uuid FROM service_links WHERE service_uuid=? AND link_kind='owner'", service).Scan(&owner); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return out, err
	}
	var associated bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM service_links WHERE user_uuid=? AND service_uuid=?)", target, service).Scan(&associated); err != nil {
		return out, err
	}
	if err := tx.QueryRowContext(ctx, "SELECT revision FROM admin_role_state WHERE singleton=1").Scan(&role); err != nil {
		return out, err
	}
	if err := tx.QueryRowContext(ctx, "SELECT revision FROM account_link_state WHERE singleton=1").Scan(&link); err != nil {
		return out, err
	}
	eligible := active && serviceActive
	if serviceExpires.Valid {
		deadline, err := time.Parse(time.RFC3339Nano, serviceExpires.String)
		eligible = eligible && err == nil && deadline.After(time.Now())
	}
	if expires.Valid {
		deadline, err := time.Parse(time.RFC3339Nano, expires.String)
		eligible = eligible && err == nil && deadline.After(time.Now())
	}
	out.RoleRevision = strconv.FormatInt(role, 10)
	out.LinkRevision = strconv.FormatInt(link, 10)
	out.ProfileRevision = strconv.FormatInt(profile, 10)
	// A delegate association is not silently promoted to primary ownership.
	out.CanLink = eligible && !owner.Valid && !associated
	if out.CanLink {
		var err error
		if out.CanLink, err = waitingRolesGivable(ctx, tx, actor, service); err != nil {
			return out, err
		}
	}
	out.CanUnlink = owner.Valid && owner.String == target
	if out.CanUnlink {
		other, err := otherSignInMethod(ctx, tx, target, []string{service})
		if err != nil {
			return out, err
		}
		out.LastSignIn = !other
	}
	if owner.Valid && owner.String != target {
		out.Owner = owner.String
		check, err := readMoveCheck(ctx, tx, actor, owner.String, service)
		if err != nil {
			return out, err
		}
		out.CanMove = eligible && !associated && check.allowed
		out.MoveLastSignIn = check.lastSignIn
	}
	return out, nil
}

func (a *App) accountLinkCapabilities(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "link_accounts")
	if !ok {
		return
	}
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	out, err := readAccountLink(r.Context(), tx, actor.UUID, bearer(r), r.PathValue("user"), r.PathValue("service"))
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, out)
}

func (a *App) changeAccountLink(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "link_accounts")
	if !ok {
		return
	}
	var input struct {
		Actor   string `json:"expected_actor_uuid"`
		Target  string `json:"expected_user_uuid"`
		Service string `json:"expected_service_uuid"`
		Role    string `json:"role_revision"`
		Link    string `json:"link_revision"`
		Profile string `json:"profile_revision"`
		// Acknowledge confirms an unlink that removes the person's only way
		// to sign in.
		Acknowledge bool `json:"acknowledge_last_sign_in,omitempty"`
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
		if input.Target != current.Target || input.Service != current.Service {
			return ErrConflict
		}
		if input.Role != current.RoleRevision || input.Link != current.LinkRevision || input.Profile != current.ProfileRevision {
			return ErrConflict
		}
		action := "service.link"
		if r.Method == http.MethodPut {
			if !current.CanLink {
				return ErrConflict
			}
			_, err = tx.ExecContext(r.Context(), "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_by,created_at) VALUES(?,?,'owner',?,?)", current.Target, current.Service, actor.UUID, utcTimestamp(time.Now()))
		} else {
			if !current.CanUnlink {
				return ErrConflict
			}
			if current.LastSignIn && !input.Acknowledge {
				return errLastSignInAcknowledgement
			}
			action = "service.unlink"
			_, err = tx.ExecContext(r.Context(), "DELETE FROM service_links WHERE user_uuid=? AND service_uuid=? AND link_kind='owner'", current.Target, current.Service)
		}
		if err != nil {
			return err
		}
		if err = auditAction(r.Context(), tx, actor.UUID, action); err != nil {
			return err
		}
		out, err = readAccountLink(r.Context(), tx, actor.UUID, bearer(r), current.Target, current.Service)
		return err
	})
	if errors.Is(err, errLastSignInAcknowledgement) {
		fail(w, 409, "LAST_SIGN_IN_ACKNOWLEDGEMENT_REQUIRED", "This is the person's only way to sign in. Confirm that they will not be able to sign in until they get another way.")
		return
	}
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, out)
}
