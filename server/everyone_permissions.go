package main

import (
	"context"
	"database/sql"
	"net/http"
	"slices"
	"time"
)

// everyonePermissionIDs are the permissions @everyone can hold: every role
// permission except Administrator, which only the owner gives to a role, and
// those over people and roles, which need a role's rank.
var everyonePermissionIDs = func() []string {
	ids := make([]string, 0, len(permissionCatalogue))
	for _, p := range permissionCatalogue {
		if p.ID != "admin" && !p.RolesOnly {
			ids = append(ids, p.ID)
		}
	}
	return ids
}()

type everyonePermissionsView struct {
	Permissions []string `json:"permission_ids"`
	Revision    int64    `json:"snapshot_revision"`
}

func readEveryonePermissions(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}) (everyonePermissionsView, error) {
	v := everyonePermissionsView{Permissions: []string{}}
	rows, err := q.QueryContext(ctx, "SELECT permission_id FROM everyone_permissions ORDER BY permission_id")
	if err != nil {
		return v, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return v, err
		}
		v.Permissions = append(v.Permissions, id)
	}
	if err := rows.Err(); err != nil {
		return v, err
	}
	return v, q.QueryRowContext(ctx, "SELECT revision FROM admin_role_state WHERE singleton=1").Scan(&v.Revision)
}

// everyonePermissionsRead serves GET /api/admin-roles/everyone.
func (a *App) everyonePermissionsRead(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r, "view_roles"); !ok {
		return
	}
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	v, err := readEveryonePermissions(r.Context(), tx)
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, v)
}

// changeEveryonePermissions serves PUT /api/admin-roles/everyone.
// Whoever may edit @everyone changes only permissions they have; the role
// revision guards against saving over someone else's change.
func (a *App) changeEveryonePermissions(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "edit_everyone")
	if !ok {
		return
	}
	var input struct {
		Actor       string    `json:"expected_actor_uuid"`
		Revision    int64     `json:"snapshot_revision"`
		Permissions *[]string `json:"permission_ids"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if input.Actor != actor.UUID {
		domainError(w, ErrForbidden)
		return
	}
	valid := input.Revision > 0 && input.Permissions != nil && len(*input.Permissions) <= len(everyonePermissionIDs)
	wanted := []string{}
	if valid {
		for _, id := range *input.Permissions {
			if !slices.Contains(everyonePermissionIDs, id) || slices.Contains(wanted, id) {
				valid = false
				break
			}
			wanted = append(wanted, id)
		}
	}
	if !valid {
		fail(w, 400, "INVALID_EVERYONE_PERMISSIONS", "Give the current revision and only permissions everyone can have: not Administrator, and none about users or roles")
		return
	}
	slices.Sort(wanted)
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	var result everyonePermissionsView
	err := a.store.write(ctx, func(tx *sql.Tx) error {
		hierarchy, err := readAdminRoleHierarchySession(ctx, tx, actor.UUID, bearer(r), "edit_everyone", input.Revision)
		if err != nil {
			return err
		}
		current, err := readEveryonePermissions(ctx, tx)
		if err != nil {
			return err
		}
		if slices.Equal(current.Permissions, wanted) {
			return ErrConflict
		}
		if err := checkPermissionChange(hierarchy, current.Permissions, wanted); err != nil {
			return err
		}
		// Keep unchanged grants and their password requirements intact.
		for _, id := range current.Permissions {
			if !slices.Contains(wanted, id) {
				if _, err := tx.ExecContext(ctx, "DELETE FROM everyone_permissions WHERE permission_id=?", id); err != nil {
					return err
				}
			}
		}
		for _, id := range wanted {
			if slices.Contains(current.Permissions, id) {
				continue
			}
			if _, err := tx.ExecContext(ctx, "INSERT INTO everyone_permissions(permission_id) VALUES(?)", id); err != nil {
				return err
			}
		}
		if err := auditDetails(ctx, tx, actor.UUID, "role.everyone.update", map[string]any{"before": current.Permissions, "after": wanted}); err != nil {
			return err
		}
		result, err = readEveryonePermissions(ctx, tx)
		return err
	})
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, result)
}
