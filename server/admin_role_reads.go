package main

import (
	"context"
	"database/sql"
	"net/http"
)

type adminPermissionRecord struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Implemented bool    `json:"implemented"`
}

type adminRoleRecord struct {
	CanReorder       bool                    `json:"can_reorder"`
	ReorderMaximum   *int                    `json:"reorder_max_position"`
	CanUpdate        bool                    `json:"can_update"`
	CanDelete        bool                    `json:"can_delete"`
	MemberChanges    bool                    `json:"member_changes_available"`
	MemberAssignment bool                    `json:"member_assignment_available"`
	ID               string                  `json:"id"`
	Name             string                  `json:"name"`
	Description      *string                 `json:"description"`
	Position         int                     `json:"position"`
	Color            *string                 `json:"color"`
	Icon             *string                 `json:"icon"`
	BadgeStyle       string                  `json:"badge_style"`
	Auto             bool                    `json:"is_auto_managed"`
	Protected        bool                    `json:"is_protected"`
	Permissions      []adminPermissionRecord `json:"permissions"`
	UserCount        int                     `json:"user_count"`
}

type adminRoleMemberRecord struct {
	Character     int     `json:"avatar_character"`
	Color         string  `json:"avatar_color"`
	CanAssign     bool    `json:"can_assign"`
	CanRemove     bool    `json:"can_remove"`
	UUID          string  `json:"uuid"`
	Username      string  `json:"username"`
	Kind          string  `json:"user_type"`
	Email         *string `json:"email"`
	Active        bool    `json:"is_active"`
	Revision      int64   `json:"profile_revision"`
	ServiceType   *string `json:"service_type"`
	Server        *string `json:"server_nickname"`
	NeedsPassword bool    `json:"needs_password"`
}

type adminRoleReadMeta struct {
	Revision  int64   `json:"snapshot_revision"`
	Actor     string  `json:"actor_uuid"`
	Mutations bool    `json:"mutations_available"`
	NextAfter *string `json:"next_after,omitempty"`
	Role      string  `json:"role_id,omitempty"`
	Total     *int    `json:"total,omitempty"`
}

func validAdminRoleID(value string) bool {
	if len(value) < 1 || len(value) > 128 {
		return false
	}
	for _, c := range value {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

func validAdminMemberCursor(value string) bool {
	if len(value) != 36 {
		return false
	}
	for i, c := range value {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// Authorization and all DTO reads use one coherent query-only snapshot. Role
// names, display settings and service ownership are never authorization inputs.
func (a *App) beginAdminRoleRead(ctx context.Context, actor, access string) (*sql.Tx, error) {
	return a.beginPermittedRead(ctx, actor, access, "administrator")
}

// beginPermittedRead opens a read for a current session that holds at least one
// of the permissions.
func (a *App) beginPermittedRead(ctx context.Context, actor, access string, names ...string) (*sql.Tx, error) {
	tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	if err = sessionPermission(ctx, tx, actor, access, names...); err != nil {
		tx.Rollback()
		return nil, err
	}
	return tx, nil
}

func readAdminPermissions(ctx context.Context, tx *sql.Tx, role string) ([]adminPermissionRecord, error) {
	query := "SELECT p.id,p.name,p.description FROM admin_permissions p"
	args := []any{}
	if role != "" {
		query += " JOIN admin_role_permissions rp ON rp.permission_id=p.id WHERE rp.role_id=?"
		args = append(args, role)
	}
	query += " ORDER BY p.id LIMIT 257"
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []adminPermissionRecord{}
	for rows.Next() {
		var p adminPermissionRecord
		if err := rows.Scan(&p.ID, &p.Name, &p.Description); err != nil {
			return nil, err
		}
		p.Implemented = permissionImplemented(p.ID, p.Name)
		result = append(result, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(result) > 256 {
		return nil, ErrConflict
	}
	return result, nil
}

func readAdminRoles(ctx context.Context, tx *sql.Tx, id string) ([]adminRoleRecord, error) {
	query := `SELECT r.id,r.name,r.description,r.position,r.color,r.icon,r.badge_style,r.is_auto_managed,r.is_auto_managed=1,(SELECT count(*) FROM admin_privileges a WHERE a.role_id=r.id)+(SELECT count(*) FROM service_account_roles w WHERE w.role_id=r.id) FROM admin_roles r`
	args := []any{}
	if id != "" {
		query += " WHERE r.id=?"
		args = append(args, id)
	}
	query += " ORDER BY r.position,r.id LIMIT 1001"
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	result := []adminRoleRecord{}
	for rows.Next() {
		var role adminRoleRecord
		if err := rows.Scan(&role.ID, &role.Name, &role.Description, &role.Position, &role.Color, &role.Icon, &role.BadgeStyle, &role.Auto, &role.Protected, &role.UserCount); err != nil {
			rows.Close()
			return nil, err
		}
		result = append(result, role)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if len(result) > 1000 {
		return nil, ErrConflict
	}
	// Close the role cursor before further queries on this single transaction.
	for i := range result {
		result[i].Permissions, err = readAdminPermissions(ctx, tx, result[i].ID)
		if err != nil {
			return nil, err
		}
	}
	return result, nil
}

// adminRoleReaches is what an account may do with roles: each part has the
// reach of its own permission.
type adminRoleReaches struct {
	Create, Edit, Delete, Assign adminRoleHierarchyActor
}

func readAdminRoleReaches(ctx context.Context, tx *sql.Tx, actor string) (adminRoleReaches, error) {
	var out adminRoleReaches
	for _, part := range []struct {
		name string
		to   *adminRoleHierarchyActor
	}{{"create_roles", &out.Create}, {"edit_roles", &out.Edit}, {"delete_roles", &out.Delete}, {"assign_roles", &out.Assign}} {
		reach, err := readAdminRoleReach(ctx, tx, actor, part.name)
		if err != nil {
			return out, err
		}
		*part.to = reach
	}
	return out, nil
}

func projectAdminRoleCapabilities(ctx context.Context, tx *sql.Tx, roles []adminRoleRecord, reach adminRoleReaches) error {
	blocked := map[string]bool{}
	if !reach.Edit.Owner {
		// A role can't be edited while someone who has it is out of reach.
		rows, err := tx.QueryContext(ctx, `SELECT DISTINCT g.role_id FROM admin_privileges g JOIN user_accounts u ON u.uuid=g.user_uuid
		 WHERE u.uuid=?1 OR u.kind<>'local' OR coalesce((SELECT max(r.position) FROM admin_privileges other JOIN admin_roles r ON r.id=other.role_id WHERE other.user_uuid=u.uuid),-1)>=?2
		 OR (NOT ?3 AND EXISTS(SELECT 1 FROM admin_privileges other JOIN admin_role_permissions p ON p.role_id=other.role_id WHERE other.user_uuid=u.uuid AND p.permission_id='admin'))`,
			reach.Edit.UUID, reach.Edit.Ceiling, reach.Edit.holds("admin"))
		if err != nil {
			return err
		}
		for rows.Next() {
			var id string
			if err = rows.Scan(&id); err != nil {
				break
			}
			blocked[id] = true
		}
		if err == nil {
			err = rows.Err()
		}
		rows.Close()
		if err != nil {
			return err
		}
	}
	for i := range roles {
		role := &roles[i]
		supported, givable := true, true
		for _, permission := range role.Permissions {
			supported = supported && permission.Implemented
			givable = givable && reach.Assign.checkGiving(permission.ID) == nil
		}
		below := func(a adminRoleHierarchyActor) bool {
			return !role.Protected && (a.Owner || role.Position < a.Ceiling)
		}
		role.MemberChanges = below(reach.Assign)
		// Only what the caller has can be given to someone, and Administrator
		// only by the owner. Taking a role away needs only the rank.
		role.MemberAssignment = role.MemberChanges && supported && givable
		role.CanUpdate = supported && below(reach.Edit) && (reach.Edit.Owner || !blocked[role.ID] && role.UserCount <= 10000)
		role.CanDelete = below(reach.Delete) && (reach.Delete.Owner || role.UserCount == 0 && supported)
		role.CanReorder = !role.Protected && (reach.Edit.Owner || role.CanUpdate)
		if role.CanReorder {
			maximum := 1000000
			if !reach.Edit.Owner && reach.Edit.Ceiling-1 < maximum {
				maximum = reach.Edit.Ceiling - 1
			}
			role.ReorderMaximum = &maximum
		}
	}
	return nil
}

func roleReorderAvailable(roles []adminRoleRecord) bool {
	if len(roles) < 2 {
		return false
	}
	for _, role := range roles {
		if role.CanReorder {
			return true
		}
	}
	return false
}

type adminRoleCreationCapability struct {
	Available bool `json:"available"`
	Maximum   *int `json:"max_position"`
}

func roleCreationCapability(hierarchy adminRoleHierarchyActor, count int) adminRoleCreationCapability {
	capability := adminRoleCreationCapability{}
	if count >= 1000 || !hierarchy.Owner && hierarchy.Ceiling <= 0 {
		return capability
	}
	maximum := 1000000
	if !hierarchy.Owner && hierarchy.Ceiling-1 < maximum {
		maximum = hierarchy.Ceiling - 1
	}
	capability.Available = true
	capability.Maximum = &maximum
	return capability
}

func (a *App) adminRolesRead(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "view_roles")
	if !ok {
		return
	}
	id := r.PathValue("role")
	if len(r.URL.Query()) != 0 || id != "" && !validAdminRoleID(id) {
		fail(w, 400, "INVALID_ROLE_QUERY", "Use the current role ID without query options")
		return
	}
	tx, err := a.beginPermittedRead(r.Context(), actor.UUID, bearer(r), "view_roles")
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	roles, err := readAdminRoles(r.Context(), tx, id)
	var reach adminRoleReaches
	if err == nil {
		reach, err = readAdminRoleReaches(r.Context(), tx, actor.UUID)
		if err == nil {
			err = projectAdminRoleCapabilities(r.Context(), tx, roles, reach)
		}
	}
	var revision int64
	if err == nil {
		err = tx.QueryRowContext(r.Context(), "SELECT revision FROM admin_role_state WHERE singleton=1").Scan(&revision)
	}
	if err == nil && id != "" && len(roles) == 0 {
		err = ErrNotFound
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		domainError(w, err)
		return
	}
	meta := adminRoleReadMeta{Actor: actor.UUID, Revision: revision}
	if id != "" {
		respond(w, 200, map[string]any{"role": roles[0], "actor_uuid": meta.Actor, "snapshot_revision": meta.Revision, "mutations_available": actor.Kind == "owner"})
		return
	}
	respond(w, 200, map[string]any{"roles": roles, "actor_uuid": meta.Actor, "snapshot_revision": meta.Revision, "mutations_available": actor.Kind == "owner", "creation": roleCreationCapability(reach.Create, len(roles)), "reorder_available": roleReorderAvailable(roles)})
}

func (a *App) adminPermissionsRead(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "view_roles")
	if !ok {
		return
	}
	if len(r.URL.Query()) != 0 {
		fail(w, 400, "INVALID_ROLE_QUERY", "Permission reads take no query options")
		return
	}
	tx, err := a.beginPermittedRead(r.Context(), actor.UUID, bearer(r), "view_roles")
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	permissions, err := readAdminPermissions(r.Context(), tx, "")
	var available bool
	if err == nil {
		err = tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM arr_apps WHERE enabled=1 AND request_deletion IN ('both','ask'))").Scan(&available)
	}
	var revision int64
	if err == nil {
		err = tx.QueryRowContext(r.Context(), "SELECT revision FROM admin_role_state WHERE singleton=1").Scan(&revision)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"permissions": permissions, "request_media_removal_available": available, "actor_uuid": actor.UUID, "snapshot_revision": revision, "mutations_available": actor.Kind == "owner"})
}

func (a *App) adminRoleMembersRead(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "view_roles")
	if !ok {
		return
	}
	id, after := r.PathValue("role"), r.URL.Query().Get("after")
	valid := validAdminRoleID(id)
	for key, values := range r.URL.Query() {
		if key != "after" || len(values) != 1 || !validAdminMemberCursor(values[0]) {
			valid = false
		}
	}
	if !valid {
		fail(w, 400, "INVALID_ROLE_QUERY", "Use a current role ID and optional UUID after cursor")
		return
	}
	tx, err := a.beginPermittedRead(r.Context(), actor.UUID, bearer(r), "view_roles")
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	reach, err := readAdminRoleReaches(r.Context(), tx, actor.UUID)
	if err != nil {
		domainError(w, err)
		return
	}
	roles, err := readAdminRoles(r.Context(), tx, id)
	if err != nil {
		domainError(w, err)
		return
	}
	if len(roles) != 1 {
		domainError(w, ErrNotFound)
		return
	}
	if err := projectAdminRoleCapabilities(r.Context(), tx, roles, reach); err != nil {
		domainError(w, err)
		return
	}
	memberChanges := roles[0].MemberChanges
	var total int
	var revision int64
	if err = tx.QueryRowContext(r.Context(), "SELECT revision FROM admin_role_state WHERE singleton=1").Scan(&revision); err != nil {
		domainError(w, err)
		return
	}
	held := ` FROM identities i ` + rolePersonJoins + ` WHERE i.uuid IN (SELECT user_uuid FROM admin_privileges WHERE role_id=? UNION SELECT service_uuid FROM service_account_roles WHERE role_id=?)`
	if err = tx.QueryRowContext(r.Context(), "SELECT count(*)"+held, id, id).Scan(&total); err != nil {
		domainError(w, err)
		return
	}
	rows, err := tx.QueryContext(r.Context(), `SELECT `+rolePersonColumns+`,(? AND (? OR (i.kind<>'owner' AND i.uuid<>? AND `+rolePersonRankSQL+`<? AND (? OR NOT `+rolePersonAdministratorSQL+`))))`+held+` AND i.uuid>? ORDER BY i.uuid LIMIT 101`, memberChanges, reach.Assign.Owner, actor.UUID, reach.Assign.Ceiling, reach.Assign.holds("admin"), id, id, after)
	if err != nil {
		domainError(w, err)
		return
	}
	members := []adminRoleMemberRecord{}
	for rows.Next() {
		var p adminRoleMemberRecord
		if err = rows.Scan(&p.UUID, &p.Username, &p.Kind, &p.Email, &p.Active, &p.Revision, &p.Character, &p.Color, &p.ServiceType, &p.Server, &p.NeedsPassword, &p.CanRemove); err != nil {
			break
		}
		members = append(members, p)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	meta := adminRoleReadMeta{Actor: actor.UUID, Revision: revision, Role: id, Total: &total}
	if len(members) > 100 {
		members = members[:100]
		last := members[99].UUID
		meta.NextAfter = &last
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		domainError(w, err)
		return
	}
	// Keep a null terminal cursor explicit, including for an empty role.
	respond(w, 200, map[string]any{"members": members, "actor_uuid": meta.Actor, "snapshot_revision": meta.Revision, "mutations_available": actor.Kind == "owner", "role_id": id, "member_changes_available": memberChanges, "total": total, "next_after": meta.NextAfter})
}
