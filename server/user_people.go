package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

// maxPersonServers is how many server accounts a person's card lists; the
// card counts the rest from linked_service_count.
const maxPersonServers = 20

// personServerSQL reads the server accounts people own, oldest link first.
// Removed accounts are left out. The newest play is the later of MUM's own
// plays and those imported from the server's history (fixed-width UTC text).
var personServerSQL = `SELECT l.user_uuid,a.uuid,a.server_id,ms.server_nickname,ms.service_type,coalesce(a.external_username,''),coalesce(a.external_email,''),
 coalesce(a.service_join_date,''),a.access_expires_at,coalesce(a.allowed_library_ids,'[]'),` + accountSettingsSQL + `,` + accountBadgesSQL("a.uuid") + `,
 (SELECT max(seen) FROM (SELECT max(h.last_seen_at) seen FROM media_activity_history h WHERE h.service_uuid=a.uuid
  UNION ALL SELECT max(p.viewed_at) FROM history_imports p WHERE p.server_id=a.server_id AND p.account_id=a.external_user_id)),
 i.id,` + serverAccessStateSQL + `,coalesce(a.external_account_id,a.external_user_id,''),coalesce(a.external_avatar_url,''),
 coalesce(a.is_active=1 AND ms.service_type IN (` + sqlList(avatarKinds()) + `) AND ms.is_active=1 AND EXISTS(SELECT 1 FROM provider_settings p WHERE p.provider_id=ms.service_type AND p.enabled=1),0)
 FROM service_links l JOIN service_accounts a ON a.uuid=l.service_uuid JOIN identities i ON i.uuid=a.uuid JOIN media_servers ms ON ms.id=a.server_id
 WHERE l.link_kind='owner' AND a.removed_at IS NULL AND l.user_uuid IN (%s) ORDER BY l.user_uuid,l.created_at,l.rowid`

// readPersonServers lists each person's server accounts for their card:
// server, username, dates, library names and badges. names caches each
// server's libraries and is shared with the caller. The accounts with a
// picture are returned too, with their identity as "id", for the caller to
// sign a picture link for this session.
func readPersonServers(ctx context.Context, tx *sql.Tx, people []string, names map[int64][]userLibraryName) (map[string][]map[string]any, []map[string]any, error) {
	result := map[string][]map[string]any{}
	var pictures []map[string]any
	if len(people) == 0 {
		return result, nil, nil
	}
	args := make([]any, len(people))
	for i, uuid := range people {
		args[i] = uuid
	}
	query := strings.Replace(personServerSQL, "%s", strings.TrimSuffix(strings.Repeat("?,", len(people)), ","), 1)
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, nil, err
	}
	type pending struct {
		item   map[string]any
		server int64
		ids    []string
		all    bool
	}
	var list []pending
	for rows.Next() {
		var person, uuid, nickname, kind, username, email, joined, libraries, settings, badgesJSON, external, avatar string
		var server, identity int64
		var expires, seen, accessState sql.NullString
		var served bool
		if err := rows.Scan(&person, &uuid, &server, &nickname, &kind, &username, &email, &joined, &expires, &libraries, &settings, &badgesJSON, &seen, &identity, &accessState, &external, &avatar, &served); err != nil {
			rows.Close()
			return nil, nil, err
		}
		if len(result[person]) >= maxPersonServers {
			continue
		}
		var ids []string
		var policy map[string]any
		var badges []map[string]any
		if json.Unmarshal([]byte(libraries), &ids) != nil || json.Unmarshal([]byte(settings), &policy) != nil || json.Unmarshal([]byte(badgesJSON), &badges) != nil {
			rows.Close()
			return nil, nil, errors.New("could not read server account metadata")
		}
		all := policy["all_libraries"] == true
		item := map[string]any{"uuid": uuid, "server_id": server, "server_nickname": nickname, "service_type": kind, "username": username,
			"access_state": nullableString(accessState), "email": nullableText(email), "service_join_date": nullableText(joined), "access_expires_at": nullableString(expires),
			"last_streamed_at": nullableString(seen), "libraries": []string{}, "has_all_libraries": all, "badges": badges, "avatar_url": nil}
		result[person] = append(result[person], item)
		if served && serviceHasAvatar(kind, external, avatar) {
			item["id"] = identity
			pictures = append(pictures, item)
		}
		list = append(list, pending{item: item, server: server, ids: ids, all: all})
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, nil, err
	}
	for _, row := range list {
		if _, loaded := names[row.server]; !loaded {
			libraries, err := readUserLibraryNames(ctx, tx, row.server)
			if err != nil {
				return nil, nil, err
			}
			names[row.server] = libraries
		}
		row.item["libraries"] = userLibraryDisplayNames(names[row.server], row.ids, row.all)
	}
	return result, pictures, nil
}
