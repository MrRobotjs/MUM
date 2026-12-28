package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
)

// errPermissionNotHeld refuses to give or take a permission the caller
// doesn't have.
var errPermissionNotHeld = errors.New("permission not held by the caller")

// A hierarchy value is transaction-local authority, never a client claim or a
// cached capability: what one permission reaches. Larger positions rank
// higher; ties do not grant authority.
type adminRoleHierarchyActor struct {
	UUID    string
	Owner   bool
	Ceiling int
	held    []string
}

// holds reports whether the actor has a permission, given by its ID.
func (a adminRoleHierarchyActor) holds(id string) bool {
	return a.Owner || slices.ContainsFunc(permissionCatalogue, func(p permission) bool { return p.ID == id && slices.Contains(a.held, p.Name) })
}

// checkGiving refuses to give a permission, by its ID, that the actor doesn't
// have. Administrator is given only by the owner.
func (a adminRoleHierarchyActor) checkGiving(id string) error {
	switch {
	case a.Owner:
		return nil
	case id == "admin":
		return ErrForbidden
	case !a.holds(id):
		return errPermissionNotHeld
	}
	return nil
}

// readAdminRoleHierarchyActor reads what an account may reach with one
// permission. The highest role that gives the permission decides, so a role
// without it never raises the account's reach.
func readAdminRoleHierarchyActor(ctx context.Context, tx *sql.Tx, actor, name string) (adminRoleHierarchyActor, error) {
	a := adminRoleHierarchyActor{UUID: actor, Ceiling: -1}
	p, err := loadPrincipal(ctx, tx, actor)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return a, ErrForbidden
		}
		return a, err
	}
	a.held = p.held
	if p.Kind == "owner" {
		a.Owner = true
		return a, nil
	}
	if p.Kind != "local" || !p.can(name) {
		return a, ErrForbidden
	}
	givers := []string{"admin"}
	for _, c := range permissionCatalogue {
		if c.Name == name || slices.Contains(c.Includes, name) {
			givers = append(givers, c.ID)
		}
	}
	encoded, err := json.Marshal(givers)
	if err != nil {
		return a, err
	}
	err = tx.QueryRowContext(ctx, `SELECT coalesce(max(r.position),-1)
	 FROM admin_privileges a JOIN admin_roles r ON r.id=a.role_id
	 JOIN admin_role_permissions rp ON rp.role_id=r.id
	 WHERE a.user_uuid=? AND rp.permission_id IN (SELECT value FROM json_each(?))`, actor, string(encoded)).Scan(&a.Ceiling)
	if err == nil && a.Ceiling < 0 {
		err = ErrForbidden
	}
	return a, err
}

// readAdminRoleReach is readAdminRoleHierarchyActor for showing what an
// account may do: without the permission it reaches nothing.
func readAdminRoleReach(ctx context.Context, tx *sql.Tx, actor, name string) (adminRoleHierarchyActor, error) {
	a, err := readAdminRoleHierarchyActor(ctx, tx, actor, name)
	if errors.Is(err, ErrForbidden) {
		a.Ceiling, err = -1, nil
	}
	return a, err
}

// readAdminRoleHierarchySession is readAdminRoleHierarchyActor for a change to
// roles: the session must be current and the roles as the caller read them.
func readAdminRoleHierarchySession(ctx context.Context, tx *sql.Tx, actor, access, name string, expectedRevision int64) (adminRoleHierarchyActor, error) {
	if err := accountPreferenceAuthority(ctx, tx, actor, access); err != nil {
		return adminRoleHierarchyActor{}, err
	}
	a, err := readAdminRoleHierarchyActor(ctx, tx, actor, name)
	if err != nil {
		return a, err
	}
	var revision int64
	if err := tx.QueryRowContext(ctx, "SELECT revision FROM admin_role_state WHERE singleton=1").Scan(&revision); err != nil {
		return a, err
	}
	if expectedRevision < 1 || revision != expectedRevision {
		return a, ErrConflict
	}
	return a, nil
}

func checkAdminRoleHierarchyRole(ctx context.Context, tx *sql.Tx, a adminRoleHierarchyActor, role string, proposedPosition int) error {
	var position int
	var protected bool
	if err := tx.QueryRowContext(ctx, `SELECT r.position,r.is_auto_managed=1 FROM admin_roles r WHERE r.id=?`, role).Scan(&position, &protected); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if protected || !a.Owner && (position >= a.Ceiling || proposedPosition >= a.Ceiling) {
		return ErrForbidden
	}
	return nil
}

func checkAdminRoleHierarchyTarget(ctx context.Context, tx *sql.Tx, a adminRoleHierarchyActor, target string) error {
	var kind string
	var position int
	var administrator bool
	if err := tx.QueryRowContext(ctx, `SELECT i.kind,coalesce((SELECT max(r.position) FROM admin_roles r WHERE r.id IN (`+roleIDsSQL("i.uuid")+`)),-1),
	 EXISTS(SELECT 1 FROM admin_role_permissions rp WHERE rp.permission_id='admin' AND rp.role_id IN (`+roleIDsSQL("i.uuid")+`))
	 FROM identities i WHERE i.uuid=?`, target).Scan(&kind, &position, &administrator); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	// All of a target's roles protect them, including label roles and roles on
	// an inactive account. Only the owner reaches the owner or themselves, and
	// nobody below an administrator reaches one, wherever that role ranks.
	if !a.Owner && (kind == "owner" || target == a.UUID || position >= a.Ceiling || administrator && !a.holds("admin")) {
		return ErrForbidden
	}
	return nil
}

// Metadata/permission/position changes affect every assigned human account.
// Membership changes instead check only the explicit targets they alter.
func checkAdminRoleHierarchyMembers(ctx context.Context, tx *sql.Tx, a adminRoleHierarchyActor, role string) error {
	rows, err := tx.QueryContext(ctx, "SELECT user_uuid FROM admin_privileges WHERE role_id=? ORDER BY user_uuid LIMIT 10001", role)
	if err != nil {
		return err
	}
	users := []string{}
	for rows.Next() {
		var user string
		if err = rows.Scan(&user); err != nil {
			break
		}
		users = append(users, user)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return err
	}
	if len(users) > 10000 {
		return ErrConflict
	}
	for _, user := range users {
		if err := checkAdminRoleHierarchyTarget(ctx, tx, a, user); err != nil {
			return err
		}
	}
	return nil
}

// checkPermissionChange refuses to give or take permissions the actor doesn't
// have. Both lists hold permission IDs.
func checkPermissionChange(a adminRoleHierarchyActor, before, after []string) error {
	for _, id := range after {
		if !slices.Contains(before, id) {
			if err := a.checkGiving(id); err != nil {
				return err
			}
		}
	}
	for _, id := range before {
		if !slices.Contains(after, id) && !a.holds(id) {
			return errPermissionNotHeld
		}
	}
	return nil
}

// checkRolesHeld refuses when the roles of a person, or waiting on a server
// account, give something the actor doesn't have. Linking an account lets
// whoever uses it act as that person, so it must not reach further than the
// actor does.
func checkRolesHeld(ctx context.Context, tx *sql.Tx, a adminRoleHierarchyActor, identity string) error {
	if a.holds("admin") {
		return nil
	}
	var encoded string
	if err := tx.QueryRowContext(ctx, `SELECT json_group_array(DISTINCT rp.permission_id) FROM (SELECT ? AS uuid) i JOIN admin_role_permissions rp ON rp.role_id IN (`+roleIDsSQL("i.uuid")+`)`, identity).Scan(&encoded); err != nil {
		return err
	}
	var given []string
	if err := json.Unmarshal([]byte(encoded), &given); err != nil {
		return err
	}
	if slices.ContainsFunc(given, func(id string) bool { return !a.holds(id) }) {
		return ErrForbidden
	}
	return nil
}
