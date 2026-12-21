package main

import (
	"database/sql"
	"net/http"
	"strconv"
	"time"
)

type accountLinkAccount struct {
	UUID     string `json:"uuid"`
	Username string `json:"external_username"`
	Email    string `json:"external_email"`
	Provider string `json:"service_type"`
	Server   string `json:"server_name"`
	Color    string `json:"server_color"`
	// A signed link to the account's picture, when it has one (account_avatars.go).
	AvatarURL string `json:"avatar_url,omitempty"`
	// OwnerUUID and OwnerName name the MUM account that owns an available
	// account; CanMove reports that the caller may move it to the target.
	OwnerUUID string `json:"owner_uuid,omitempty"`
	OwnerName string `json:"owner_name,omitempty"`
	CanMove   bool   `json:"can_move"`
}

type accountLinkAccountsRecord struct {
	Actor           string               `json:"actor_uuid"`
	Target          string               `json:"user_uuid"`
	RoleRevision    string               `json:"role_revision"`
	LinkRevision    string               `json:"link_revision"`
	ProfileRevision string               `json:"profile_revision"`
	CanLink         bool                 `json:"can_link"`
	CanUnlink       bool                 `json:"can_unlink"`
	Linked          []accountLinkAccount `json:"linked_accounts"`
	Available       []accountLinkAccount `json:"available_accounts"`
}

// Both lists and their authority/revisions come from one query-only snapshot.
// Oversized selectors fail rather than presenting a silently truncated list.
func (a *App) accountLinkAccounts(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "administrator")
	if !ok {
		return
	}
	target := r.PathValue("user")
	if !validAdminMemberCursor(target) || r.URL.RawQuery != "" {
		fail(w, 400, "INVALID_SELECTION", "Select one current human profile")
		return
	}
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	if err = accountPreferenceAuthority(r.Context(), tx, actor.UUID, bearer(r)); err == nil {
		err = accountLinkTargetAuthority(r.Context(), tx, actor.UUID, target)
	}
	if err != nil {
		domainError(w, err)
		return
	}
	out := accountLinkAccountsRecord{Actor: actor.UUID, Target: target, CanUnlink: true, Linked: []accountLinkAccount{}, Available: []accountLinkAccount{}}
	var role, link, profile int64
	var active bool
	var expires sql.NullString
	if err = tx.QueryRowContext(r.Context(), "SELECT profile_revision,is_active,access_expires_at FROM user_accounts WHERE uuid=?", target).Scan(&profile, &active, &expires); err == nil {
		err = tx.QueryRowContext(r.Context(), "SELECT revision FROM admin_role_state WHERE singleton=1").Scan(&role)
	}
	if err == nil {
		err = tx.QueryRowContext(r.Context(), "SELECT revision FROM account_link_state WHERE singleton=1").Scan(&link)
	}
	if err != nil {
		domainError(w, err)
		return
	}
	out.CanLink = active
	if expires.Valid {
		deadline, e := time.Parse(time.RFC3339Nano, expires.String)
		out.CanLink = out.CanLink && e == nil && deadline.After(time.Now())
	}
	out.RoleRevision = strconv.FormatInt(role, 10)
	out.LinkRevision = strconv.FormatInt(link, 10)
	out.ProfileRevision = strconv.FormatInt(profile, 10)
	// Available accounts are the ones nobody owns and, so they can be moved,
	// the ones another current MUM account owns.
	rows, err := tx.QueryContext(r.Context(), `SELECT a.uuid,coalesce(a.external_username,''),coalesce(a.external_email,''),s.service_type,s.server_nickname,s.color,
 EXISTS(SELECT 1 FROM service_links l WHERE l.service_uuid=a.uuid AND l.user_uuid=? AND l.link_kind='owner'),i.id,coalesce(a.external_user_id,''),coalesce(a.external_avatar_url,''),
 coalesce(o.user_uuid,''),coalesce(`+humanNameSQL("u")+`,'')
 FROM service_accounts a JOIN media_servers s ON s.id=a.server_id JOIN identities i ON i.uuid=a.uuid
 LEFT JOIN service_links o ON o.service_uuid=a.uuid AND o.link_kind='owner' LEFT JOIN user_accounts u ON u.uuid=o.user_uuid
 WHERE o.user_uuid=?
 OR (? AND a.is_active=1 AND NOT EXISTS(SELECT 1 FROM service_links l WHERE l.service_uuid=a.uuid AND (l.link_kind='delegate' OR l.user_uuid=?))
  AND (o.user_uuid IS NULL OR u.deleted_at IS NULL))
 ORDER BY a.uuid LIMIT 1001`, target, target, out.CanLink, target)
	if err != nil {
		domainError(w, err)
		return
	}
	session, sessionErr := a.requestSession(r.Context(), r)
	now := time.Now()
	for rows.Next() {
		var account accountLinkAccount
		var linked bool
		var identity int64
		var external, avatar, owner, ownerName string
		if err = rows.Scan(&account.UUID, &account.Username, &account.Email, &account.Provider, &account.Server, &account.Color, &linked, &identity, &external, &avatar, &owner, &ownerName); err != nil {
			break
		}
		if linked && sessionErr == nil && serviceHasAvatar(account.Provider, external, avatar) {
			account.AvatarURL = a.serviceAvatarURL(session, identity, now)
		}
		if linked {
			out.Linked = append(out.Linked, account)
		} else {
			account.OwnerUUID, account.OwnerName = owner, ownerName
			out.Available = append(out.Available, account)
		}
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err == nil && len(out.Linked)+len(out.Available) > 1000 {
		err = ErrConflict
	}
	// Whether each owned account can move is decided by the rules the move
	// itself rechecks.
	for i := range out.Available {
		if err != nil || out.Available[i].OwnerUUID == "" {
			continue
		}
		var check moveCheck
		check, err = readMoveCheck(r.Context(), tx, actor.UUID, out.Available[i].OwnerUUID, out.Available[i].UUID)
		out.Available[i].CanMove = check.allowed
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, out)
}

// accountLeftover describes a MUM account after a move took its server
// accounts, for the offer to delete it: what it still owns and what deleting
// it would also delete.
type accountLeftover struct {
	Target    string `json:"user_uuid"`
	Name      string `json:"name"`
	Owned     int    `json:"owned_accounts"`
	Requests  int    `json:"requests"`
	Issues    int    `json:"issues"`
	CanDelete bool   `json:"can_delete"`
}

func (a *App) accountLinkLeftover(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "administrator")
	if !ok {
		return
	}
	target := r.PathValue("user")
	if !validAdminMemberCursor(target) || r.URL.RawQuery != "" {
		fail(w, 400, "INVALID_SELECTION", "Select one current human profile")
		return
	}
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	out := accountLeftover{Target: target}
	if err = accountPreferenceAuthority(r.Context(), tx, actor.UUID, bearer(r)); err == nil {
		err = accountLinkTargetAuthority(r.Context(), tx, actor.UUID, target)
	}
	if err == nil {
		err = tx.QueryRowContext(r.Context(), `SELECT coalesce(`+humanNameSQL("u")+`,''),
		 (SELECT count(*) FROM service_links WHERE user_uuid=u.uuid AND link_kind='owner'),
		 (SELECT count(*) FROM media_requests WHERE requested_by=u.uuid),
		 (SELECT count(*) FROM media_issues WHERE reported_by=u.uuid)
		 FROM user_accounts u WHERE uuid=?`, target).Scan(&out.Name, &out.Owned, &out.Requests, &out.Issues)
	}
	var reason string
	if err == nil && requirePermission(r.Context(), tx, actor.UUID, "administrator") == nil {
		reason, _, err = localDeleteBlock(r.Context(), tx, actor.UUID, target)
		out.CanDelete = err == nil && reason == ""
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, out)
}
