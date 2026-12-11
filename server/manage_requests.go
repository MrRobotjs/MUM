package main

import (
	"context"
	"net/http"
	"slices"
)

// manageRequestsIncludes are the permissions Manage Requests holders have too.
var manageRequestsIncludes = []string{"request_advanced", "auto_approve_movies", "auto_approve_series", "auto_approve_4k_movies", "auto_approve_4k_series"}

// requestManagerSQL is true when the account whose uuid column is given may
// manage requests: the owner, an administrator, or a holder of Manage Requests
// (through a role or @everyone) with a MUM password, since permissions that
// manage MUM work only with one.
func requestManagerSQL(uuid string) string {
	return `(EXISTS(SELECT 1 FROM user_accounts mo WHERE mo.uuid=` + uuid + ` AND mo.kind='owner') OR ` + administratorAccountSQL(uuid) + `
	 OR (coalesce((SELECT password_hash FROM user_accounts mw WHERE mw.uuid=` + uuid + `),'')<>'' AND EXISTS(SELECT 1 FROM admin_permissions mp WHERE mp.name='manage_requests'
	  AND (EXISTS(SELECT 1 FROM everyone_permissions me WHERE me.permission_id=mp.id)
	   OR EXISTS(SELECT 1 FROM admin_privileges ma JOIN admin_role_permissions mr ON mr.role_id=ma.role_id WHERE ma.user_uuid=` + uuid + ` AND mr.permission_id=mp.id)))))`
}

// isRequestManager reads, from current grants, whether an active account may
// manage requests.
func isRequestManager(ctx context.Context, db queryRower, user string) (bool, error) {
	var manager bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM user_accounts u WHERE u.uuid=? AND u.is_active=1
	 AND (u.access_expires_at IS NULL OR julianday(u.access_expires_at)>julianday('now')) AND `+requestManagerSQL("u.uuid")+`)`, user).Scan(&manager)
	return manager, err
}

// requestManager admits administrators and Manage Requests holders.
func (a *App) requestManager(w http.ResponseWriter, r *http.Request) (Principal, bool) {
	p, ok := a.principal(w, r, false)
	if !ok || p.Admin {
		return p, ok
	}
	manager, err := isRequestManager(r.Context(), a.store.reader, p.UUID)
	if err != nil {
		domainError(w, err)
		return p, false
	}
	if !manager {
		fail(w, 403, "FORBIDDEN", "Manage Requests permission required")
		return p, false
	}
	return p, true
}

// includedByManageRequests reports whether Manage Requests grants permission.
func includedByManageRequests(permission string) bool {
	return slices.Contains(manageRequestsIncludes, permission)
}
