package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// humanNameSQL is the name a MUM account is shown by: its MUM username, or,
// for an account without one (created by media server sign-in), the name of
// the earliest server account it owns. alias is the user_accounts alias.
func humanNameSQL(alias string) string {
	return `(SELECT coalesce(` + alias + `.local_username,(SELECT sa.external_username FROM service_links l JOIN service_accounts sa ON sa.uuid=l.service_uuid
 WHERE l.user_uuid=` + alias + `.uuid AND l.link_kind='owner' AND coalesce(sa.external_username,'')<>'' ORDER BY sa.removed_at IS NOT NULL,l.created_at,sa.uuid LIMIT 1)))`
}

// humanEmailSQL is the address a MUM account without its own shows: that of
// the earliest server account it owns. It is for display only.
func humanEmailSQL(alias string) string {
	return `(SELECT sa.external_email FROM service_links l JOIN service_accounts sa ON sa.uuid=l.service_uuid
 WHERE l.user_uuid=` + alias + `.uuid AND l.link_kind='owner' AND coalesce(sa.external_email,'')<>'' ORDER BY sa.removed_at IS NOT NULL,l.created_at,sa.uuid LIMIT 1)`
}

// lastSignInSQL is when the MUM account alias last signed in.
func lastSignInSQL(alias string) string {
	return alias + `.last_login_at`
}

// signInOnlySQL matches a MUM account created by media server sign-in that
// still has no MUM username. Its server accounts stand for it in the Users
// list, so its own card is left out unless asked for.
const signInOnlySQL = `(i.kind='local' AND u.local_username IS NULL AND EXISTS(SELECT 1 FROM service_links l JOIN service_accounts sa ON sa.uuid=l.service_uuid
 WHERE l.user_uuid=i.uuid AND l.link_kind='owner' AND sa.removed_at IS NULL))`

// lastStreamSQL is a listed account's newest play from any history MUM has,
// as "<time> <source>": MUM's own plays ("mum") and plays imported from a
// server's own history (the server's type, such as "plex" or "jellyfin"). A
// server account counts its own plays; a local user counts plays MUM tied to
// them and imported plays of the server accounts they own. Times are fixed-width
// UTC, so the text sorts by time; NULL when the account never streamed.
const lastStreamSQL = `(SELECT seen||' '||source FROM (
  SELECT max(h.last_seen_at) seen,'mum' source FROM media_activity_history h WHERE h.service_uuid=i.uuid
  UNION ALL SELECT max(h.last_seen_at),'mum' FROM media_activity_history h WHERE h.owner_uuid=i.uuid
  UNION ALL SELECT (SELECT max(p.viewed_at) FROM history_imports p WHERE p.server_id=a.server_id AND p.account_id=a.external_user_id),s.service_type
  UNION ALL SELECT max(p.viewed_at),ms.service_type FROM service_links l JOIN service_accounts sa ON sa.uuid=l.service_uuid JOIN media_servers ms ON ms.id=sa.server_id
   JOIN history_imports p ON p.server_id=sa.server_id AND p.account_id=sa.external_user_id WHERE l.user_uuid=i.uuid AND l.link_kind='owner' GROUP BY ms.service_type
 ) WHERE seen IS NOT NULL ORDER BY seen DESC LIMIT 1)`

// userDisplayNameSQL is how a listed account is named.
var userDisplayNameSQL = `coalesce(` + humanNameSQL("u") + `,a.external_username,'')`

var userProjection = `SELECT i.id,i.uuid,i.kind,coalesce(u.local_username,a.external_username,''),` + userDisplayNameSQL + `,
 coalesce(u.email,a.external_email,''),coalesce(u.email,` + humanEmailSQL("u") + `,a.external_email,''),coalesce(u.is_active,a.is_active),coalesce(u.created_at,a.created_at),
 coalesce(u.notes,a.notes,''),a.server_id,coalesce(s.server_nickname,''),coalesce(s.service_type,''),
 (SELECT count(*) FROM service_links l WHERE l.user_uuid=i.uuid AND l.link_kind='owner'),
 ` + accountRolesSQL("i.uuid") + `,
 ` + accountBadgesSQL("i.uuid") + `,
 coalesce(a.allowed_library_ids,'[]'),` + accountSettingsSQL + `,coalesce(parent.uuid,''),coalesce(parent.local_username,''),coalesce(` + humanNameSQL("parent") + `,''),coalesce(u.access_expires_at,a.access_expires_at),
 coalesce(u.avatar_character,0),coalesce(u.avatar_color,''),coalesce(a.external_avatar_url,''),coalesce(a.service_join_date,''),
 CASE WHEN i.kind='service' THEN ` + lastSignInSQL("parent") + ` ELSE ` + lastSignInSQL("u") + ` END,
 (SELECT json_group_array(json_object('uuid',x.uuid,'service_type',x.service_type,'server_nickname',x.server_nickname,'username',x.external_username)) FROM (
  SELECT sa.uuid,ms.service_type,ms.server_nickname,coalesce(sa.external_username,'') external_username FROM service_links l JOIN service_accounts sa ON sa.uuid=l.service_uuid JOIN media_servers ms ON ms.id=sa.server_id
  WHERE l.user_uuid=owner.user_uuid AND l.link_kind='owner' AND sa.uuid<>a.uuid AND sa.removed_at IS NULL ORDER BY l.created_at,sa.uuid LIMIT 20) x),
 coalesce(a.is_active=1 AND s.service_type IN (` + sqlList(avatarKinds()) + `) AND s.is_active=1 AND EXISTS(SELECT 1 FROM provider_settings p WHERE p.provider_id=s.service_type AND p.enabled=1),0),
 ` + lastStreamSQL + ` AS last_stream,
 CASE WHEN s.service_type IN (` + sqlList(transcodePolicyKinds()) + `) THEN a.allow_4k_transcode END,
 CASE WHEN json_extract(a.service_settings,'$.download_policy_known')=1 THEN a.allow_downloads END,
 a.is_purge_whitelisted,coalesce(u.discord_user_id,''),coalesce(u.discord_username,''),coalesce(a.external_account_id,a.external_user_id,''),coalesce(a.external_user_alt_id,''),
 coalesce(u.kind='local' AND NOT ` + managingCountsSQL("u") + ` AND ` + holdsAdministratorSQL("u.uuid") + `,0)
 FROM identities i LEFT JOIN user_accounts u ON u.uuid=i.uuid LEFT JOIN service_accounts a ON a.uuid=i.uuid
 LEFT JOIN media_servers s ON s.id=a.server_id LEFT JOIN service_links owner ON owner.service_uuid=a.uuid AND owner.link_kind='owner'
 LEFT JOIN user_accounts parent ON parent.uuid=owner.user_uuid`

func (a *App) listUsers(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "view_users")
	if !ok {
		return
	}
	page, size := 1, 50
	var err error
	if raw := r.URL.Query().Get("page"); raw != "" {
		page, err = strconv.Atoi(raw)
		if err != nil || page < 1 || page > 1000000 {
			fail(w, 400, "INVALID_PAGE", "Invalid page")
			return
		}
	}
	if raw := r.URL.Query().Get("page_size"); raw != "" {
		size, err = strconv.Atoi(raw)
		if err != nil || size < 1 || size > 100 {
			fail(w, 400, "INVALID_PAGE_SIZE", "Page size must be 1 to 100")
			return
		}
	}
	var where strings.Builder
	where.WriteString(" WHERE 1=1")
	args := []any{}
	if uuid := r.PathValue("user"); uuid != "" {
		where.WriteString(" AND i.uuid=?")
		args = append(args, uuid)
	}
	// Accounts removed from their provider stay reachable by direct link (for
	// their history) but are not listed.
	if r.PathValue("user") == "" {
		where.WriteString(" AND a.removed_at IS NULL AND u.deleted_at IS NULL")
	}
	// Without a type or role filter, accounts created by media server sign-in
	// are shown through their server accounts. Roles are held by the account,
	// so a role filter lists the account itself.
	query := r.URL.Query()
	// The people view lists each person once: MUM accounts, including those
	// made by media server sign-in, with their server accounts inside, and
	// server accounts on their own only while nobody has linked them.
	people := query.Get("people") == "true"
	if people {
		where.WriteString(" AND NOT (i.kind='service' AND owner.user_uuid IS NOT NULL)")
	} else if r.PathValue("user") == "" && query.Get("user_type") == "" && !query.Has("role_id") {
		where.WriteString(" AND NOT " + signInOnlySQL)
	}
	if r.URL.Query().Get("unlinked") == "true" {
		where.WriteString(" AND i.kind='service' AND owner.user_uuid IS NULL")
	}
	if parent := r.URL.Query().Get("linked_to"); parent != "" {
		where.WriteString(" AND owner.user_uuid=?")
		args = append(args, parent)
	}
	if kind := r.URL.Query().Get("user_type"); kind != "" {
		switch kind {
		case "mum":
			// Everyone with a MUM account, the owner included.
			where.WriteString(" AND i.kind<>'service'")
		case "owner", "local", "service":
			where.WriteString(" AND i.kind=?")
			args = append(args, kind)
		default:
			fail(w, 400, "INVALID_USER_TYPE", "Invalid user type")
			return
		}
	}
	// These three are about MUM accounts, so none of them lists a server
	// account on its own.
	mumOnly := func(condition string) { fmt.Fprintf(&where, " AND i.kind<>'service' AND %s", condition) }
	switch query.Get("account_type") {
	case "":
	case "username":
		mumOnly("u.local_username IS NOT NULL")
	case "server":
		mumOnly("u.local_username IS NULL")
	default:
		fail(w, 400, "INVALID_ACCOUNT_TYPE", "Use the account type username or server")
		return
	}
	switch query.Get("signed_in") {
	case "":
	case "true":
		mumOnly(lastSignInSQL("u") + " IS NOT NULL")
	case "false":
		mumOnly(lastSignInSQL("u") + " IS NULL")
	default:
		fail(w, 400, "INVALID_SIGNED_IN", "Use true or false for signed_in")
		return
	}
	switch query.Get("discord") {
	case "":
	case "linked":
		mumOnly("coalesce(u.discord_user_id,'')<>''")
	case "not_linked":
		mumOnly("coalesce(u.discord_user_id,'')=''")
	default:
		fail(w, 400, "INVALID_DISCORD_FILTER", "Use linked or not_linked for discord")
		return
	}
	if raw := r.URL.Query().Get("server_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			fail(w, 400, "INVALID_ID", "Invalid server ID")
			return
		}
		if people {
			where.WriteString(" AND (a.server_id=? OR EXISTS(SELECT 1 FROM service_links l JOIN service_accounts sa ON sa.uuid=l.service_uuid WHERE l.user_uuid=i.uuid AND l.link_kind='owner' AND sa.removed_at IS NULL AND sa.server_id=?))")
			args = append(args, id, id)
		} else {
			where.WriteString(" AND a.server_id=?")
			args = append(args, id)
		}
	}
	// One search matches the name, email and notes; in the people view also
	// the usernames and emails of a person's server accounts.
	if value := r.URL.Query().Get("search"); value != "" {
		fmt.Fprintf(&where, " AND (instr(lower(%s||' '||coalesce(u.email,a.external_email,'')||' '||coalesce(u.notes,a.notes,'')),lower(?))>0", userDisplayNameSQL)
		args = append(args, value)
		if people {
			where.WriteString(" OR EXISTS(SELECT 1 FROM service_links l JOIN service_accounts sa ON sa.uuid=l.service_uuid WHERE l.user_uuid=i.uuid AND l.link_kind='owner' AND sa.removed_at IS NULL AND instr(lower(coalesce(sa.external_username,'')||' '||coalesce(sa.external_email,'')),lower(?))>0)")
			args = append(args, value)
		}
		where.WriteString(")")
	}
	if value := r.URL.Query().Get("badge"); value != "" {
		service, badge, ok := validBadgeFilter(value)
		if !ok {
			fail(w, 400, "INVALID_BADGE_FILTER", "Select a valid badge")
			return
		}
		where.WriteString(" AND EXISTS(SELECT 1 FROM service_account_badges b JOIN service_accounts sa ON sa.uuid=b.service_uuid JOIN media_servers ms ON ms.id=sa.server_id WHERE b.badge=? AND ms.service_type=? AND (sa.uuid=i.uuid OR (sa.removed_at IS NULL AND sa.uuid IN (SELECT service_uuid FROM service_links WHERE user_uuid=i.uuid AND link_kind='owner'))))")
		args = append(args, badge, service)
	}
	if role := r.URL.Query().Get("role_id"); role != "" {
		if !validAdminRoleID(role) {
			fail(w, 400, "INVALID_ROLE_FILTER", "Select a valid role")
			return
		}
		fmt.Fprintf(&where, " AND ? IN (%s)", roleIDsSQL("i.uuid"))
		args = append(args, role)
	}

	orders := map[string]string{"": "i.id DESC", "created_desc": "coalesce(u.created_at,a.created_at) DESC,i.id DESC", "created_asc": "coalesce(u.created_at,a.created_at),i.id", "username_asc": userDisplayNameSQL + " COLLATE NOCASE,i.id", "username_desc": userDisplayNameSQL + " COLLATE NOCASE DESC,i.id DESC",
		// Users who have never streamed come last either way.
		"last_streamed_desc": "last_stream IS NULL,last_stream DESC,i.id DESC", "last_streamed_asc": "last_stream IS NULL,last_stream ASC,i.id"}
	order, ok := orders[r.URL.Query().Get("sort")]
	if !ok {
		fail(w, 400, "INVALID_SORT", "Invalid sort")
		return
	}
	// A read transaction keeps count and page contents on one WAL snapshot.
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	from := userProjection[strings.Index(userProjection, "\n FROM identities"):]
	var total int
	if err := tx.QueryRowContext(r.Context(), "SELECT count(*) "+from+where.String(), args...).Scan(&total); err != nil {
		domainError(w, err)
		return
	}
	queryArgs := append(append([]any{}, args...), size, (page-1)*size)
	rows, err := tx.QueryContext(r.Context(), userProjection+where.String()+" ORDER BY "+order+" LIMIT ? OFFSET ?", queryArgs...)
	if err != nil {
		domainError(w, err)
		return
	}
	items := []map[string]any{}
	// Library names and avatar links are resolved after the page is read, on
	// the same snapshot; these track which rows need them.
	type pendingLibraries struct {
		item   map[string]any
		server int64
		ids    []string
		all    bool
	}
	var libraryRows []pendingLibraries
	var avatarRows []map[string]any
	for rows.Next() {
		var id, linked int64
		var uuid, kind, name, displayName, email, shownEmail, created, notes, nickname, provider, roles, badgesJSON, libraries, settings, parent, parentName, parentDisplay, avatarTag, joined string
		var active, avatarServed bool
		var server sql.NullInt64
		var expiry, lastSeen, lastSignIn sql.NullString
		var siblings string
		var allow4K, allowDownloads, purgeProtected sql.NullBool
		var discordID, discordName, externalID, externalAltID string
		var adminWaiting bool
		var avatar avatarChoice
		if err := rows.Scan(&id, &uuid, &kind, &name, &displayName, &email, &shownEmail, &active, &created, &notes, &server, &nickname, &provider, &linked, &roles, &badgesJSON, &libraries, &settings, &parent, &parentName, &parentDisplay, &expiry, &avatar.Character, &avatar.Color, &avatarTag, &joined, &lastSignIn, &siblings, &avatarServed, &lastSeen, &allow4K, &allowDownloads, &purgeProtected, &discordID, &discordName, &externalID, &externalAltID, &adminWaiting); err != nil {
			rows.Close()
			domainError(w, err)
			return
		}
		var roleList, badges []map[string]any
		var libraryIDs []string
		var policy map[string]any
		linkedAccounts := []map[string]any{}
		if json.Unmarshal([]byte(siblings), &linkedAccounts) != nil || json.Unmarshal([]byte(roles), &roleList) != nil || json.Unmarshal([]byte(badgesJSON), &badges) != nil || json.Unmarshal([]byte(libraries), &libraryIDs) != nil || json.Unmarshal([]byte(settings), &policy) != nil {
			rows.Close()
			fail(w, 500, "INVALID_STORED_DATA", "Could not read account metadata")
			return
		}
		var parentValue any
		if parent != "" {
			parentValue = map[string]string{"uuid": parent, "username": parentName, "display_name": parentDisplay}
		}
		var serverValue any
		if server.Valid {
			serverValue = server.Int64
		}
		var expiryValue any
		if expiry.Valid {
			expiryValue = expiry.String
		}
		if libraryIDs == nil {
			libraryIDs = []string{}
		}
		// Service accounts report the provider's join date when the provider
		// supplied one; a local account joined MUM when it was created.
		var joinValue any
		if kind != "service" {
			joinValue = created
		} else if joined != "" {
			joinValue = joined
		}
		allLibraries := policy["all_libraries"] == true
		// An unknown address is null, so cards show "No email" rather than an
		// empty value. external_email is what cards show: a MUM account
		// without its own address shows that of a server account it owns.
		var emailValue, shownEmailValue any
		if email != "" {
			emailValue = email
		}
		if shownEmail != "" {
			shownEmailValue = shownEmail
		}
		item := map[string]any{"access_expires_at": expiryValue, "id": id, "uuid": uuid, "user_type": kind, "username": name, "display_name": displayName, "email": emailValue, "external_email": shownEmailValue, "is_active": active, "created_at": created, "notes": notes, "server_id": serverValue, "server_nickname": nickname, "service_type": provider, "linked_service_count": linked, "roles": roleList, "badges": badges, "libraries": []string{}, "allowed_library_ids": libraryIDs, "has_all_libraries": allLibraries, "library_policy_known": policy["library_policy_known"] == true, "linked_local_user": parentValue, "avatar_character": avatar.Character, "avatar_color": avatar.Color, "avatar_url": nil, "service_join_date": joinValue, "last_streamed_at": nil, "last_streamed_source": nil,
			// When the MUM account (a server account's owner) last signed in,
			// and the other server accounts that owner has.
			"mum_last_login_at": nullableString(lastSignIn), "linked_accounts": linkedAccounts,
			// The Discord account a MUM account linked (by invitation or in Account Settings).
			"discord_user_id": nullableText(discordID), "discord_username": nullableText(discordName),
			// A server account's IDs, for troubleshooting: its user ID (for the
			// Plex owner the plex.tv account ID, as Flask MUM showed, rather than
			// the 1 the server uses) and, for Plex, the plex.tv account UUID.
			"external_user_id": nullableText(externalID), "external_user_alt_id": nullableText(externalAltID), "admin_access_waiting": adminWaiting,
			// 4K transcoding for Plex, Jellyfin and Emby server accounts; null elsewhere.
			"allow_4k_transcode": nil,
			// Purge protection of a server account; null for MUM accounts.
			"is_purge_whitelisted": nil,
			// Downloads, Live TV and Plex Home as the server last reported them;
			// null when it did not say, and for MUM accounts.
			"allow_downloads": nil, "allow_live_tv": nil, "plex_home": nil}
		if allowDownloads.Valid {
			item["allow_downloads"] = allowDownloads.Bool
		}
		if kind == "service" && policy["live_tv_known"] == true {
			if value, ok := policy["allow_live_tv"].(bool); ok {
				item["allow_live_tv"] = value
			}
		}
		if value, ok := policy["plex_home"].(bool); ok && kind == "service" {
			item["plex_home"] = value
		}
		if allow4K.Valid {
			item["allow_4k_transcode"] = allow4K.Bool
		}
		if purgeProtected.Valid {
			item["is_purge_whitelisted"] = purgeProtected.Bool
		}
		// Latest observed playback of this account (or of the services it owns).
		if at, source, found := strings.Cut(lastSeen.String, " "); lastSeen.Valid && found {
			item["last_streamed_at"], item["last_streamed_source"] = at, source
		}
		items = append(items, item)
		if server.Valid {
			libraryRows = append(libraryRows, pendingLibraries{item: item, server: server.Int64, ids: libraryIDs, all: allLibraries})
		}
		// The raw provider image address stays server-side; only a signed,
		// session-bound proxy link (rechecked on every fetch) is returned.
		if avatarServed && serviceHasAvatar(provider, externalID, avatarTag) {
			avatarRows = append(avatarRows, item)
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		domainError(w, err)
		return
	}
	names := map[int64][]userLibraryName{}
	for _, row := range libraryRows {
		if _, loaded := names[row.server]; loaded {
			continue
		}
		list, err := readUserLibraryNames(r.Context(), tx, row.server)
		if err != nil {
			domainError(w, err)
			return
		}
		names[row.server] = list
	}
	for _, row := range libraryRows {
		row.item["libraries"] = userLibraryDisplayNames(names[row.server], row.ids, row.all)
	}
	if people {
		var persons []string
		var personItems []map[string]any
		for _, item := range items {
			if kind := item["user_type"]; kind == "owner" || kind == "local" {
				persons = append(persons, item["uuid"].(string))
				personItems = append(personItems, item)
			}
		}
		servers, pictures, err := readPersonServers(r.Context(), tx, persons, names)
		if err != nil {
			domainError(w, err)
			return
		}
		lost, err := peopleWithoutServerAccess(r.Context(), tx, persons)
		if err != nil {
			domainError(w, err)
			return
		}
		if err := addPersonPlays(r.Context(), tx, personItems, servers, actor.can("view_history"), actor.can("see_ip_addresses")); err != nil {
			domainError(w, err)
			return
		}
		for _, item := range personItems {
			list := servers[item["uuid"].(string)]
			if list == nil {
				list = []map[string]any{}
			}
			item["servers"] = list
			item["no_server_access"] = lost[item["uuid"].(string)]
		}
		avatarRows = append(avatarRows, pictures...)
	}
	if len(avatarRows) > 0 {
		session, err := a.requestSession(r.Context(), r)
		if err != nil {
			domainError(w, err)
			return
		}
		now := time.Now()
		for _, item := range avatarRows {
			item["avatar_url"] = a.signedImageURL("user-avatar", "/api/user-avatars", session, item["id"].(int64), now)
		}
	}
	if err := addAccessStates(r.Context(), tx, items); err != nil {
		domainError(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		domainError(w, err)
		return
	}
	if r.PathValue("user") != "" {
		if len(items) == 0 {
			domainError(w, ErrNotFound)
			return
		}
		respond(w, 200, items[0])
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": items, "meta": map[string]any{"pagination": map[string]int{"page": page, "page_size": size, "total_items": total, "total_pages": (total + size - 1) / size}}})
}

func (a *App) syncAllUsers(w http.ResponseWriter, r *http.Request) {
	p, ok := a.require(w, r, "edit_media_servers")
	if !ok {
		return
	}
	if !a.syncRun.TryLock() {
		fail(w, 409, "SYNC_BUSY", "Another synchronization is running")
		return
	}
	defer a.syncRun.Unlock()
	rows, err := a.store.reader.QueryContext(r.Context(), serverSelect+" WHERE s.is_active=1 AND p.enabled=1 ORDER BY s.id")
	if err != nil {
		domainError(w, err)
		return
	}
	servers := []ManagedServer{}
	for rows.Next() {
		s, err := scanServer(rows)
		if err != nil {
			rows.Close()
			domainError(w, err)
			return
		}
		servers = append(servers, s)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		domainError(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	defer a.setSyncProgress(false, p, 0, 0, "")
	results := []map[string]any{}
	summary := map[string]int{"total_servers": len(servers), "successful": 0, "failed": 0, "total_added": 0, "total_updated": 0, "total_removed": 0}
	for index, s := range servers {
		a.setSyncProgress(true, p, index+1, len(servers), s.Name)
		_, libraries := moduleRules(s.Type).(libraryReader)
		counts, err := a.syncServer(ctx, p.UUID, bearer(r), s, libraries && p.can("sync_libraries"), true)
		result := map[string]any{"server_id": s.ID, "server_name": s.Name, "service_type": s.Type, "success": err == nil}
		if err != nil {
			summary["failed"]++
			result["message"] = "Synchronization failed; previous snapshot retained"
		} else {
			summary["successful"]++
			for _, key := range []string{"added", "updated", "removed"} {
				result[key] = counts[key]
				summary["total_"+key] += counts[key]
			}
		}
		results = append(results, result)
	}
	respond(w, 200, map[string]any{"results": results, "summary": summary})
}
