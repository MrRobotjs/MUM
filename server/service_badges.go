package main

import (
	"context"
	"database/sql"
	"net/http"
	"slices"
	"strings"
)

// serviceBadgeDefinition is how one badge kind looks and what it means. The
// look is fixed; the colour is always the colour of the server the account is
// on.
type serviceBadgeDefinition struct {
	Badge       string
	Name        string
	Description string
	Icon        string
	Style       string
}

// serviceBadgeDefinitions lists every badge in the order screens show them.
var serviceBadgeDefinitions = []serviceBadgeDefinition{
	{"server_owner", "Owner", "Owns this Plex server.", "fa-solid fa-crown", "outline"},
	{"home_user", "Home User", "In the server owner's Plex Home.", "fa-solid fa-house", "default"},
	{"shares_back", "Shares Back", "Shares their own Plex server with you.", "fa-solid fa-share", "default"},
	{"downloads", "Downloads", "Allowed to download from this server.", "fa-solid fa-download", "default"},
}

// serviceReportsBadge is true when servers of a service type report a badge.
func serviceReportsBadge(serviceType, badge string) bool {
	switch badge {
	case "downloads":
		return supportsDownloadLabels(serviceType)
	case "server_owner":
		return moduleDefinition(serviceType).OwnerAccountID != ""
	case "home_user", "shares_back":
		return serviceType == "plex"
	}
	return false
}

// badgeFieldSQL picks one fixed field of the badge named by column.
func badgeFieldSQL(column string, field func(serviceBadgeDefinition) string) string {
	var b strings.Builder
	b.WriteString("CASE ")
	b.WriteString(column)
	for _, d := range serviceBadgeDefinitions {
		b.WriteString(" WHEN '")
		b.WriteString(d.Badge)
		b.WriteString("' THEN '")
		b.WriteString(strings.ReplaceAll(field(d), "'", "''"))
		b.WriteString("'")
	}
	b.WriteString(" END")
	return b.String()
}

// accountBadgesSQL lists the badges of a listed account as JSON: a server
// account's own, or for a MUM account those of the server accounts it owns.
// Each badge takes its server's colour, else null (the service's colour).
func accountBadgesSQL(identity string) string {
	return `(SELECT json_group_array(json_object('service_type',x.service_type,'badge',x.badge,'name',x.name,'description',x.description,'color',x.color,'icon',x.icon,'badge_style',x.badge_style,'server_nickname',x.server_nickname)) FROM (
  SELECT ms.service_type,b.badge,` + badgeFieldSQL("b.badge", func(d serviceBadgeDefinition) string { return d.Name }) + ` name,` +
		badgeFieldSQL("b.badge", func(d serviceBadgeDefinition) string { return d.Description }) + ` description,nullif(ms.color,'') color,` +
		badgeFieldSQL("b.badge", func(d serviceBadgeDefinition) string { return d.Icon }) + ` icon,` +
		badgeFieldSQL("b.badge", func(d serviceBadgeDefinition) string { return d.Style }) + ` badge_style,ms.server_nickname
  FROM service_accounts sa JOIN media_servers ms ON ms.id=sa.server_id JOIN service_account_badges b ON b.service_uuid=sa.uuid
  WHERE sa.uuid=` + identity + ` OR (sa.removed_at IS NULL AND sa.uuid IN (SELECT service_uuid FROM service_links WHERE user_uuid=` + identity + ` AND link_kind='owner'))
  ORDER BY ms.id,` + sqlBadgeOrder("b.badge") + `) x)`
}

// sqlBadgeOrder lists badges in the same order on every screen.
func sqlBadgeOrder(column string) string {
	return `CASE ` + column + ` WHEN 'server_owner' THEN 0 WHEN 'home_user' THEN 1 WHEN 'shares_back' THEN 2 ELSE 3 END`
}

type serverBadge struct {
	Badge       string `json:"badge"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Icon        string `json:"icon"`
	Style       string `json:"badge_style"`
	// Accounts on the server that have the badge now.
	Count int `json:"count"`
}

type serverBadges struct {
	ServerID    int64         `json:"server_id"`
	Nickname    string        `json:"server_nickname"`
	ServiceType string        `json:"service_type"`
	Color       *string       `json:"color"`
	Badges      []serverBadge `json:"badges"`
}

// readServerBadges lists, for every server in the order they were added, the
// badges it can report and how many of its accounts have each.
func readServerBadges(ctx context.Context, tx *sql.Tx) ([]serverBadges, error) {
	counts := map[int64]map[string]int{}
	rows, err := tx.QueryContext(ctx, `SELECT sa.server_id,b.badge,count(*) FROM service_account_badges b JOIN service_accounts sa ON sa.uuid=b.service_uuid
 WHERE sa.removed_at IS NULL GROUP BY sa.server_id,b.badge`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var server int64
		var badge string
		var count int
		if err = rows.Scan(&server, &badge, &count); err != nil {
			rows.Close()
			return nil, err
		}
		if counts[server] == nil {
			counts[server] = map[string]int{}
		}
		counts[server][badge] = count
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	rows, err = tx.QueryContext(ctx, "SELECT id,server_nickname,service_type,nullif(color,'') FROM media_servers ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []serverBadges{}
	for rows.Next() {
		var server serverBadges
		if err = rows.Scan(&server.ServerID, &server.Nickname, &server.ServiceType, &server.Color); err != nil {
			return nil, err
		}
		server.Badges = []serverBadge{}
		for _, d := range serviceBadgeDefinitions {
			if serviceReportsBadge(server.ServiceType, d.Badge) {
				server.Badges = append(server.Badges, serverBadge{Badge: d.Badge, Name: d.Name, Description: d.Description, Icon: d.Icon, Style: d.Style, Count: counts[server.ServerID][d.Badge]})
			}
		}
		out = append(out, server)
	}
	return out, rows.Err()
}

// serviceBadges is the Badges page: what each server reports and what it
// means. Badges are given and removed only by server sync.
func (a *App) serviceBadges(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireAny(w, r, "view_users", "general_settings"); !ok {
		return
	}
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	servers, err := readServerBadges(r.Context(), tx)
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"servers": servers})
}

// validBadgeFilter reads a "service.badge" filter.
func validBadgeFilter(value string) (string, string, bool) {
	service, badge, ok := strings.Cut(value, ".")
	_, known := findMediaModule(service)
	return service, badge, ok && known && slices.Contains(serviceBadgeKinds, badge)
}
