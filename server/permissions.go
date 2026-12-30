package main

import (
	"context"
	"database/sql"
	"net/http"
	"slices"
	"strings"
)

// permission is one permission a role or @everyone can hold. ID is what roles
// store and Name what checks ask for. Includes lists the permissions holders
// get with it. ManagesMUM marks permissions that manage MUM: they count only
// for an account that may sign in to manage it (managingCountsSQL) and has the
// authenticator app it needs. Permissions over people and roles reach only who
// ranks below the holder's highest role, whichever role or @everyone gives them.
type permission struct {
	ID, Name, Label string
	Includes        []string
	ManagesMUM      bool
}

// permissionCatalogue is every permission MUM supports, in canonical (ID)
// order. Administrator includes every other permission; only the owner gives
// it to a role.
var permissionCatalogue = []permission{
	{ID: "admin", Name: "administrator", Label: "Administrator", ManagesMUM: true},
	{ID: "advanced_requests", Name: "advanced_requests", Label: "Advanced Requests"},
	{ID: "assign_roles", Name: "assign_roles", Label: "Assign Roles", ManagesMUM: true, Includes: []string{"view_roles"}},
	{ID: "auto_approve_4k_movies", Name: "auto_approve_4k_movies", Label: "Auto-Approve 4K Movies"},
	{ID: "auto_approve_4k_series", Name: "auto_approve_4k_series", Label: "Auto-Approve 4K Series"},
	{ID: "auto_approve_movies", Name: "auto_approve_movies", Label: "Auto-Approve Movies"},
	{ID: "auto_approve_music", Name: "auto_approve_music", Label: "Auto-Approve Music"},
	{ID: "auto_approve_series", Name: "auto_approve_series", Label: "Auto-Approve Series"},
	{ID: "auto_languages", Name: "auto_languages", Label: "Auto Languages", ManagesMUM: true, Includes: []string{"view_media_servers"}},
	{ID: "block_titles", Name: "block_titles", Label: "Block Titles", ManagesMUM: true},
	{ID: "create_invites", Name: "create_invites", Label: "Create Invites", ManagesMUM: true, Includes: []string{"view_invites"}},
	{ID: "create_roles", Name: "create_roles", Label: "Create Roles", ManagesMUM: true, Includes: []string{"view_roles"}},
	{ID: "create_users", Name: "create_users", Label: "Create Users", ManagesMUM: true, Includes: []string{"view_users"}},
	{ID: "delete_history", Name: "delete_history", Label: "Delete History", ManagesMUM: true, Includes: []string{"view_history"}},
	{ID: "delete_issues", Name: "delete_issues", Label: "Delete Issues", ManagesMUM: true, Includes: []string{"view_issues"}},
	{ID: "delete_requests", Name: "delete_requests", Label: "Delete Requests", ManagesMUM: true, Includes: []string{"view_requests"}},
	{ID: "delete_roles", Name: "delete_roles", Label: "Delete Roles", ManagesMUM: true, Includes: []string{"view_roles"}},
	{ID: "delete_users", Name: "delete_users", Label: "Delete Users", ManagesMUM: true, Includes: []string{"view_users"}},
	{ID: "discord_bot", Name: "discord_bot", Label: "Discord Bot", ManagesMUM: true},
	{ID: "discover_settings", Name: "discover_settings", Label: "Discover Settings", ManagesMUM: true},
	{ID: "edit_arr_apps", Name: "edit_arr_apps", Label: "Edit Arr Apps", ManagesMUM: true, Includes: []string{"view_arr_apps"}},
	{ID: "edit_everyone", Name: "edit_everyone", Label: "Edit @everyone", ManagesMUM: true, Includes: []string{"view_roles"}},
	{ID: "edit_invites", Name: "edit_invites", Label: "Edit Invites", ManagesMUM: true, Includes: []string{"view_invites"}},
	{ID: "edit_media_servers", Name: "edit_media_servers", Label: "Edit Media Servers", ManagesMUM: true, Includes: []string{"view_media_servers"}},
	{ID: "edit_plans", Name: "edit_plans", Label: "Edit Plans", ManagesMUM: true, Includes: []string{"view_subscriptions"}},
	{ID: "edit_roles", Name: "edit_roles", Label: "Edit Roles", ManagesMUM: true, Includes: []string{"view_roles"}},
	{ID: "edit_users", Name: "edit_users", Label: "Edit Users", ManagesMUM: true, Includes: []string{"view_users"}},
	{ID: "general_settings", Name: "general_settings", Label: "General Settings", ManagesMUM: true},
	{ID: "import_history", Name: "import_history", Label: "Import History", ManagesMUM: true, Includes: []string{"view_history"}},
	{ID: "integrations_destinations", Name: "integrations_destinations", Label: "Integrations and Destinations", ManagesMUM: true},
	{ID: "keep_searching", Name: "keep_searching", Label: "Keep Searching", ManagesMUM: true, Includes: []string{"view_arr_apps"}},
	{ID: "link_accounts", Name: "link_accounts", Label: "Link Accounts", ManagesMUM: true, Includes: []string{"view_users"}},
	{ID: "make_backups", Name: "make_backups", Label: "Make Backups", ManagesMUM: true},
	{ID: "manage_arr_apps", Name: "manage_arr_apps", Label: "Manage Arr Apps", ManagesMUM: true, Includes: []string{"view_arr_apps", "edit_arr_apps", "remove_arr_apps", "keep_searching", "stuck_downloads"}},
	{ID: "manage_history", Name: "manage_history", Label: "Manage History", ManagesMUM: true, Includes: []string{"view_history", "delete_history", "import_history"}},
	{ID: "manage_invites", Name: "manage_invites", Label: "Manage Invites", ManagesMUM: true, Includes: []string{"view_invites", "create_invites", "edit_invites", "revoke_invites", "settle_sign_ups"}},
	{ID: "manage_issues", Name: "manage_issues", Label: "Manage Issues", ManagesMUM: true, Includes: []string{"view_issues", "report_issues", "review_issues", "delete_issues", "reveal_anonymous_reporters"}},
	{ID: "manage_libraries", Name: "manage_libraries", Label: "Manage Libraries", ManagesMUM: true, Includes: []string{"view_libraries", "sync_libraries"}},
	{ID: "manage_media_servers", Name: "manage_media_servers", Label: "Manage Media Servers", ManagesMUM: true, Includes: []string{"view_media_servers", "edit_media_servers", "remove_media_servers", "auto_languages"}},
	{ID: "manage_members", Name: "manage_members", Label: "Manage Members", ManagesMUM: true, Includes: []string{"view_subscriptions"}},
	{ID: "manage_requests", Name: "manage_requests", Label: "Manage Requests", ManagesMUM: true,
		Includes: []string{"view_requests", "review_requests", "delete_requests", "remove_requested_media", "block_titles", "advanced_requests", "auto_approve_movies", "auto_approve_series", "auto_approve_music", "auto_approve_4k_movies", "auto_approve_4k_series"}},
	{ID: "manage_roles", Name: "manage_roles", Label: "Manage Roles", ManagesMUM: true, Includes: []string{"view_roles", "create_roles", "edit_roles", "delete_roles", "assign_roles", "edit_everyone"}},
	{ID: "manage_settings", Name: "manage_settings", Label: "Manage Settings", ManagesMUM: true, Includes: []string{"general_settings", "sign_in_settings", "discover_settings", "integrations_destinations", "discord_bot", "system_settings", "make_backups", "view_logs"}},
	{ID: "manage_streams", Name: "manage_streams", Label: "Manage Streams", ManagesMUM: true, Includes: []string{"view_streams", "stop_streams"}},
	{ID: "manage_subscriptions", Name: "manage_subscriptions", Label: "Manage Subscriptions", ManagesMUM: true, Includes: []string{"view_subscriptions", "edit_plans", "manage_members", "payment_settings"}},
	{ID: "manage_users", Name: "manage_users", Label: "Manage Users", ManagesMUM: true, Includes: []string{"view_users", "create_users", "edit_users", "link_accounts", "delete_users"}},
	{ID: "payment_settings", Name: "payment_settings", Label: "Payment Settings", ManagesMUM: true, Includes: []string{"view_subscriptions"}},
	{ID: "remove_arr_apps", Name: "remove_arr_apps", Label: "Remove Arr Apps", ManagesMUM: true, Includes: []string{"view_arr_apps"}},
	{ID: "remove_media_servers", Name: "remove_media_servers", Label: "Remove Media Servers", ManagesMUM: true, Includes: []string{"view_media_servers"}},
	{ID: "remove_requested_media", Name: "remove_requested_media", Label: "Remove Requested Media", ManagesMUM: true},
	{ID: "report_issues", Name: "report_issues", Label: "Report Issues"},
	{ID: "request_4k_movies", Name: "request_4k_movies", Label: "Request Movies in 4K"},
	{ID: "request_4k_series", Name: "request_4k_series", Label: "Request Series in 4K"},
	{ID: "request_for_others", Name: "request_for_others", Label: "Request for Others"},
	{ID: "request_movies", Name: "request_movies", Label: "Request Movies"},
	{ID: "request_music", Name: "request_music", Label: "Request Music"},
	{ID: "request_series", Name: "request_series", Label: "Request Series"},
	{ID: "reveal_anonymous_reporters", Name: "reveal_anonymous_reporters", Label: "Reveal Anonymous Reporters", ManagesMUM: true, Includes: []string{"view_issues"}},
	{ID: "review_issues", Name: "review_issues", Label: "Review Issues", ManagesMUM: true, Includes: []string{"view_issues"}},
	{ID: "review_requests", Name: "review_requests", Label: "Review Requests", ManagesMUM: true, Includes: []string{"view_requests"}},
	{ID: "revoke_invites", Name: "revoke_invites", Label: "Revoke Invites", ManagesMUM: true, Includes: []string{"view_invites"}},
	{ID: "see_ip_addresses", Name: "see_ip_addresses", Label: "See IP Addresses", ManagesMUM: true},
	{ID: "settle_sign_ups", Name: "settle_sign_ups", Label: "Settle Sign-ups", ManagesMUM: true, Includes: []string{"view_invites"}},
	{ID: "sign_in_settings", Name: "sign_in_settings", Label: "Sign-in Settings", ManagesMUM: true},
	{ID: "stop_streams", Name: "stop_streams", Label: "Stop Streams", ManagesMUM: true, Includes: []string{"view_streams"}},
	{ID: "stuck_downloads", Name: "stuck_downloads", Label: "Stuck Downloads", ManagesMUM: true, Includes: []string{"view_arr_apps"}},
	{ID: "sync_libraries", Name: "sync_libraries", Label: "Sync Libraries", ManagesMUM: true, Includes: []string{"view_libraries"}},
	{ID: "system_settings", Name: "system_settings", Label: "System Settings", ManagesMUM: true},
	{ID: "view_arr_apps", Name: "view_arr_apps", Label: "View Arr Apps", ManagesMUM: true},
	{ID: "view_history", Name: "view_history", Label: "View History", ManagesMUM: true},
	{ID: "view_invites", Name: "view_invites", Label: "View Invites", ManagesMUM: true},
	{ID: "view_issues", Name: "view_issues", Label: "View Issues"},
	{ID: "view_libraries", Name: "view_libraries", Label: "View Libraries", ManagesMUM: true},
	{ID: "view_logs", Name: "view_logs", Label: "View Logs", ManagesMUM: true},
	{ID: "view_media_servers", Name: "view_media_servers", Label: "View Media Servers", ManagesMUM: true},
	{ID: "view_requests", Name: "view_requests", Label: "View Requests"},
	{ID: "view_roles", Name: "view_roles", Label: "View Roles", ManagesMUM: true},
	{ID: "view_streams", Name: "view_streams", Label: "View Streams", ManagesMUM: true},
	{ID: "view_subscriptions", Name: "view_subscriptions", Label: "View Subscriptions", ManagesMUM: true},
	{ID: "view_users", Name: "view_users", Label: "View Users", ManagesMUM: true},
}

// permissionByName finds a catalogue entry; unknown names are a programming
// error.
func permissionByName(name string) permission {
	i := slices.IndexFunc(permissionCatalogue, func(p permission) bool { return p.Name == name })
	if i < 0 {
		panic("unknown permission " + name)
	}
	return permissionCatalogue[i]
}

// permissionImplemented reports whether MUM supports a stored permission.
// Both the ID and the name must match, so a renamed or unknown row is never
// treated as supported.
func permissionImplemented(id, name string) bool {
	return slices.ContainsFunc(permissionCatalogue, func(p permission) bool { return p.ID == id && p.Name == name })
}

// includesSQL and managingNamesSQL are the catalogue's includes and the names
// of the permissions that manage MUM, in SQL, built once.
var includesSQL, managingNamesSQL = func() (string, string) {
	pairs, names := []string{}, []string{}
	for _, p := range permissionCatalogue {
		for _, child := range p.Includes {
			pairs = append(pairs, "('"+p.Name+"','"+child+"')")
		}
		if p.ManagesMUM {
			names = append(names, "'"+p.Name+"'")
		}
	}
	return "VALUES " + strings.Join(pairs, ","), strings.Join(names, ",")
}()

// holdsPermissionSQL is true when the account in the uuid column holds the
// permission named by the SQL expression name. It is the one rule every check
// uses: the owner holds everything; anyone else must be active and unexpired,
// and holds a permission given to one of their roles or to @everyone, one
// included by a permission they hold, or any permission through
// Administrator. A plan gives its members permissions to request. Permissions
// that manage MUM count only while managingCountsSQL holds and managingPausedSQL
// doesn't.
func holdsPermissionSQL(uuid, name string) string {
	return holdsSQL(uuid, "'"+permissionByName(name).Name+"'")
}

// holdsSQL is holdsPermissionSQL for a permission name given as an SQL
// expression.
func holdsSQL(uuid, name string) string {
	// A separate removal grant works only alongside permission to delete.
	return `(` + grantSQL(uuid, name) + ` AND (` + name + `<>'remove_requested_media' OR ` + grantSQL(uuid, "'delete_requests'") + `))`
}

// managingCountsSQL is true when the permissions that manage MUM can count for
// the user_accounts row in the alias: it has a MUM password, or administrators
// may sign in without one, with a media server login or its linked Discord.
func managingCountsSQL(u string) string {
	return `(coalesce(` + u + `.password_hash,'')<>'' OR EXISTS(SELECT 1 FROM settings WHERE key='SERVICE_SIGN_IN_ADMINS' AND value='true')
	 OR ` + u + `.discord_user_id IS NOT NULL AND EXISTS(SELECT 1 FROM discord_settings WHERE singleton=1 AND oauth_enabled=1 AND sign_in_enabled=1 AND sign_in_admins=1))`
}

// managingPausedSQL is true while the account in the alias has to use an
// authenticator app and has none: what manages MUM waits until it is set up.
// The owner, who alone decides who needs one, is never paused.
func managingPausedSQL(u string) string {
	return `(` + u + `.kind<>'owner' AND NOT EXISTS(SELECT 1 FROM account_authenticators WHERE user_uuid=` + u + `.uuid)
	 AND CASE (SELECT value FROM settings WHERE key='` + authenticatorRequiredSetting + `') WHEN '` + requiredForEveryone + `' THEN 1 WHEN '` + requiredForAdminRoles + `' THEN 1
	  WHEN '` + requiredForAdministrators + `' THEN ` + holdsAdministratorSQL(u+".uuid") + ` ELSE 0 END)`
}

func grantSQL(uuid, name string) string {
	return `EXISTS(SELECT 1 FROM user_accounts hu WHERE hu.uuid=` + uuid + ` AND hu.is_active=1
	 AND (hu.access_expires_at IS NULL OR julianday(hu.access_expires_at)>julianday('now'))
	 AND (hu.kind='owner' OR ` + planPermissionSQL("hu.uuid", name) + ` OR EXISTS(SELECT 1 FROM admin_permissions hp
	  WHERE (hp.name=` + name + ` OR hp.name='administrator' OR hp.name IN (SELECT column1 FROM (` + includesSQL + `) WHERE column2=` + name + `))
	  AND (hp.name NOT IN (` + managingNamesSQL + `) OR ` + managingCountsSQL("hu") + ` AND NOT ` + managingPausedSQL("hu") + `)
	  AND (EXISTS(SELECT 1 FROM everyone_permissions he WHERE he.permission_id=hp.id
        AND (` + managingCountsSQL("hu") + ` OR NOT EXISTS(SELECT 1 FROM everyone_password_grants ep WHERE ep.permission_id=he.permission_id)))
	   OR EXISTS(SELECT 1 FROM admin_privileges ha JOIN admin_role_permissions hr ON hr.role_id=ha.role_id WHERE ha.user_uuid=hu.uuid AND hr.permission_id=hp.id
        AND (` + managingCountsSQL("hu") + ` OR NOT EXISTS(SELECT 1 FROM role_password_grants rp WHERE rp.role_id=hr.role_id AND rp.permission_id=hr.permission_id)))))))`
}

// hasPermission reads, from current grants, whether an account holds a
// permission. Run it inside a mutation's transaction to recheck authority.
func hasPermission(ctx context.Context, db queryRower, user, name string) (bool, error) {
	permissionByName(name)
	var held bool
	err := db.QueryRowContext(ctx, `SELECT `+holdsSQL("x.uid", "x.perm")+` FROM (SELECT ? AS uid, ? AS perm) x`, user, name).Scan(&held)
	return held, err
}

// requirePermission is hasPermission that answers ErrForbidden for a missing
// permission.
func requirePermission(ctx context.Context, db queryRower, user, name string) error {
	held, err := hasPermission(ctx, db, user, name)
	if err == nil && !held {
		return ErrForbidden
	}
	return err
}

// requireAnyPermission is requirePermission for an account that needs only one
// of the permissions.
func requireAnyPermission(ctx context.Context, db queryRower, user string, names ...string) error {
	for _, name := range names {
		if held, err := hasPermission(ctx, db, user, name); err != nil || held {
			return err
		}
	}
	return ErrForbidden
}

// givenPermissionsSQL lists every stored permission, then those given to an
// account itself: everything for the owner, otherwise what its roles, its
// plan and @everyone give it, and whether what manages MUM is paused.
var givenPermissionsSQL = `SELECT coalesce(group_concat(p.name),''),coalesce(group_concat(p.name) FILTER (WHERE hu.kind='owner' OR ` + planPermissionSQL("hu.uuid", "p.name") + `
	 OR (p.name NOT IN (` + managingNamesSQL + `) OR ` + managingCountsSQL("hu") + `)
	 AND (EXISTS(SELECT 1 FROM everyone_permissions he WHERE he.permission_id=p.id
	    AND (` + managingCountsSQL("hu") + ` OR NOT EXISTS(SELECT 1 FROM everyone_password_grants ep WHERE ep.permission_id=he.permission_id)))
	  OR EXISTS(SELECT 1 FROM admin_privileges ha JOIN admin_role_permissions hr ON hr.role_id=ha.role_id WHERE ha.user_uuid=hu.uuid AND hr.permission_id=p.id
	    AND (` + managingCountsSQL("hu") + ` OR NOT EXISTS(SELECT 1 FROM role_password_grants rp WHERE rp.role_id=hr.role_id AND rp.permission_id=hr.permission_id))))),''),` + managingPausedSQL("hu") + `
	 FROM user_accounts hu CROSS JOIN admin_permissions p
	 WHERE hu.uuid=? AND hu.is_active=1 AND (hu.access_expires_at IS NULL OR julianday(hu.access_expires_at)>julianday('now'))`

// heldPermissions lists every permission an account holds now, by name, sorted.
// It is the rule of holdsPermissionSQL worked out for all of them at once:
// accounts are loaded on every request and live update, so it reads the grants
// one time and follows the includes here.
func heldPermissions(ctx context.Context, db queryRower, user string) ([]string, error) {
	held, _, _, err := readGrants(ctx, db, user)
	return held, err
}

// readGrants is heldPermissions that also tells whether anything given to the
// account manages MUM, and whether that is paused until it sets up the
// authenticator app it has to use.
func readGrants(ctx context.Context, db queryRower, user string) (permissions []string, manages, paused bool, err error) {
	var all, given string
	var waits sql.NullBool
	if err := db.QueryRowContext(ctx, givenPermissionsSQL, user).Scan(&all, &given, &waits); err != nil {
		return nil, false, false, err
	}
	stored, direct := strings.Split(all, ","), strings.Split(given, ",")
	managing := func(name string) bool {
		return slices.ContainsFunc(permissionCatalogue, func(p permission) bool { return p.ManagesMUM && p.Name == name })
	}
	if manages = slices.ContainsFunc(direct, managing); manages && waits.Bool {
		paused, direct = true, slices.DeleteFunc(direct, managing)
	}
	everything := slices.Contains(direct, "administrator")
	has := func(name string) bool {
		return everything || slices.Contains(direct, name) || slices.ContainsFunc(permissionCatalogue, func(p permission) bool {
			return slices.Contains(p.Includes, name) && slices.Contains(direct, p.Name)
		})
	}
	held := []string{}
	for _, p := range permissionCatalogue {
		if slices.Contains(stored, p.Name) && has(p.Name) && (p.Name != "remove_requested_media" || has("delete_requests")) {
			held = append(held, p.Name)
		}
	}
	slices.Sort(held)
	return held, manages, paused, nil
}

// can reports whether the signed-in account holds a permission. Principals are
// loaded from current grants on every request.
func (p Principal) can(name string) bool {
	return slices.Contains(p.held, name)
}

// require admits a signed-in account that holds the permission.
func (a *App) require(w http.ResponseWriter, r *http.Request, name string) (Principal, bool) {
	p, ok := a.principal(w, r)
	if ok && !p.can(name) {
		fail(w, 403, "FORBIDDEN", permissionByName(name).Label+" permission required")
		return p, false
	}
	return p, ok
}

// requireAny admits a signed-in account that holds at least one of the
// permissions.
func (a *App) requireAny(w http.ResponseWriter, r *http.Request, names ...string) (Principal, bool) {
	p, ok := a.principal(w, r)
	if ok && !slices.ContainsFunc(names, p.can) {
		labels := []string{}
		for _, name := range names {
			labels = append(labels, permissionByName(name).Label)
		}
		fail(w, 403, "FORBIDDEN", strings.Join(labels, " or ")+" permission required")
		return p, false
	}
	return p, ok
}

// sessionPermission admits, inside a transaction, an account whose session is
// still current and that holds at least one of the permissions now.
func sessionPermission(ctx context.Context, tx *sql.Tx, actor, access string, names ...string) error {
	if err := accountPreferenceAuthority(ctx, tx, actor, access); err != nil {
		return err
	}
	return requireAnyPermission(ctx, tx, actor, names...)
}

// signsInAsStaff reports whether the administrators' sign-in switches apply
// to the account: it was given a permission that manages MUM, whether or not
// that waits for an authenticator app.
func signsInAsStaff(p Principal) bool {
	return p.manages
}
