package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
)

// createUser adds a MUM account that signs in with a username and password,
// for someone who has no account on any media server. Roles are optional and
// are assigned in the same transaction, so a refused role never leaves a
// half-made account behind. The same hierarchy rules as role memberships
// apply: only roles below the actor's rank, only implemented permissions, and
// only the owner hands out Administrator.
func (a *App) createUser(w http.ResponseWriter, r *http.Request) {
	p, ok := a.principal(w, r, true)
	if !ok {
		return
	}
	var input struct {
		Username string   `json:"username"`
		Password string   `json:"password"`
		Roles    []string `json:"role_ids"`
		Revision int64    `json:"snapshot_revision"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	username := strings.TrimSpace(input.Username)
	if username == "" || len(username) > 255 {
		fail(w, 400, "INVALID_USERNAME", "Enter a username of up to 255 characters")
		return
	}
	if input.Roles == nil {
		input.Roles = []string{}
	}
	roles, unique := uniqueRoleIDs(input.Roles)
	if !unique || len(roles) > 0 && input.Revision < 1 {
		fail(w, 400, "INVALID_ROLES", "Provide unique role IDs with the current role snapshot revision")
		return
	}
	if !a.passwordAdmission(w, r) {
		return
	}
	defer func() { <-a.passwordSlots }()
	hash, err := hashPassword(input.Password)
	if err != nil {
		fail(w, 400, "INVALID_PASSWORD", err.Error())
		return
	}
	uuid := newUUID()
	err = a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := accountPreferenceAuthority(r.Context(), tx, p.UUID, bearer(r)); err != nil {
			return err
		}
		if err := requirePermission(r.Context(), tx, p.UUID, "administrator"); err != nil {
			return err
		}
		var duplicate bool
		if err := tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM user_accounts WHERE local_username=?)", username).Scan(&duplicate); err != nil {
			return err
		}
		if duplicate {
			return errUsernameTaken
		}
		if len(roles) > 0 {
			hierarchy, err := readAdminRoleHierarchyActor(r.Context(), tx, p.UUID)
			if err != nil {
				return err
			}
			var snapshot int64
			if err := tx.QueryRowContext(r.Context(), "SELECT revision FROM admin_role_state WHERE singleton=1").Scan(&snapshot); err != nil {
				return err
			}
			if snapshot != input.Revision {
				return ErrConflict
			}
			if err := checkAssignableRoles(r.Context(), tx, hierarchy, roles); err != nil {
				return err
			}
		}
		now := utcTimestamp(time.Now())
		if _, err := tx.ExecContext(r.Context(), "INSERT INTO identities(uuid,kind) VALUES(?,'local')", uuid); err != nil {
			return err
		}
		if _, err := tx.ExecContext(r.Context(), "INSERT INTO user_accounts(uuid,kind,local_username,password_hash,created_at,updated_at) VALUES(?,'local',?,?,?,?)", uuid, username, hash, now, now); err != nil {
			return err
		}
		for _, role := range roles {
			if _, err := tx.ExecContext(r.Context(), "INSERT INTO admin_privileges(user_uuid,role_id) VALUES(?,?)", uuid, role); err != nil {
				return err
			}
		}
		return auditDetails(r.Context(), tx, p.UUID, "account.create", map[string]any{"target_uuid": uuid, "role_ids": roles})
	})
	if errors.Is(err, errUsernameTaken) {
		fail(w, 409, "USERNAME_TAKEN", "That username is already in use")
		return
	}
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 201, map[string]any{"uuid": uuid, "username": username, "role_ids": roles})
}

var errUsernameTaken = errors.New("username already in use")

// checkAssignableRoles applies the membership rules to each requested role:
// hierarchy (not protected/auto-managed, below a delegate's ceiling) and only
// implemented permissions.
func checkAssignableRoles(ctx context.Context, tx *sql.Tx, hierarchy adminRoleHierarchyActor, roles []string) error {
	for _, role := range roles {
		if err := checkAdminRoleHierarchyRole(ctx, tx, hierarchy, role, -1); err != nil {
			return err
		}
		var unimplemented bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM admin_role_permissions rp JOIN admin_permissions p ON p.id=rp.permission_id WHERE rp.role_id=? AND p.name<>'administrator')", role).Scan(&unimplemented); err != nil {
			return err
		}
		if unimplemented {
			return ErrConflict
		}
		// Only the owner gives out the Administrator permission.
		var administrator bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM admin_role_permissions WHERE role_id=? AND permission_id='admin')", role).Scan(&administrator); err != nil {
			return err
		}
		if administrator && !hierarchy.Owner {
			return ErrForbidden
		}
	}
	return nil
}

func uniqueRoleIDs(roles []string) ([]string, bool) {
	out := slices.Clone(roles)
	slices.Sort(out)
	out = slices.Compact(out)
	if len(out) != len(roles) || len(out) > 50 {
		return nil, false
	}
	for _, role := range out {
		if role == "" || len(role) > 128 {
			return nil, false
		}
	}
	return out, true
}

// auditDetails records an audit event with structured details.
func auditDetails(ctx context.Context, tx *sql.Tx, actor, action string, details map[string]any) error {
	encoded, err := json.Marshal(details)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO audit_events(actor_uuid,action,details,occurred_at) VALUES(?,?,?,?)", actor, action, string(encoded), utcTimestamp(time.Now()))
	return err
}
