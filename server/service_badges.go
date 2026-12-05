package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// accountBadgesSQL lists the badges of a listed account as JSON: a server
// account's own, or for a MUM account those of the server accounts it owns. A
// badge without its own colour takes its server's colour, else null (the
// service's colour).
func accountBadgesSQL(identity string) string {
	return `(SELECT json_group_array(json_object('service_type',x.service_type,'badge',x.badge,'name',x.name,'description',x.description,'color',x.color,'icon',x.icon,'badge_style',x.badge_style,'server_nickname',x.server_nickname)) FROM (
  SELECT ms.service_type,b.badge,l.name,l.description,coalesce(l.color,nullif(ms.color,'')) color,l.icon,l.badge_style,ms.server_nickname
  FROM service_accounts sa JOIN media_servers ms ON ms.id=sa.server_id JOIN service_account_badges b ON b.service_uuid=sa.uuid
  JOIN service_badges l ON l.service_type=ms.service_type AND l.badge=b.badge
  WHERE sa.uuid=` + identity + ` OR (sa.removed_at IS NULL AND sa.uuid IN (SELECT service_uuid FROM service_links WHERE user_uuid=` + identity + ` AND link_kind='owner'))
  ORDER BY ms.id,` + sqlBadgeOrder("b.badge") + `) x)`
}

// sqlBadgeOrder lists badges in the same order on every screen.
func sqlBadgeOrder(column string) string {
	return `CASE ` + column + ` WHEN 'server_owner' THEN 0 WHEN 'home_user' THEN 1 WHEN 'shares_back' THEN 2 ELSE 3 END`
}

type serviceBadgeLook struct {
	Badge       string  `json:"badge"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Color       *string `json:"color"`
	Icon        *string `json:"icon"`
	Style       string  `json:"badge_style"`
}

type serviceBadgeGroup struct {
	ServiceType string             `json:"service_type"`
	Badges      []serviceBadgeLook `json:"badges"`
}

type serviceBadgeCatalog struct {
	Revision string              `json:"revision"`
	CanEdit  bool                `json:"can_edit"`
	Services []serviceBadgeGroup `json:"services"`
}

// readServiceBadges lists the badge looks of every service type that has a
// server, in the order servers were added.
func readServiceBadges(ctx context.Context, tx *sql.Tx, actor string) (serviceBadgeCatalog, error) {
	out := serviceBadgeCatalog{Services: []serviceBadgeGroup{}}
	hierarchy, err := readAdminRoleHierarchyActor(ctx, tx, actor)
	if err != nil {
		return out, err
	}
	out.CanEdit = hierarchy.Owner
	var revision int64
	if err = tx.QueryRowContext(ctx, "SELECT revision FROM service_badge_state WHERE singleton=1").Scan(&revision); err != nil {
		return out, err
	}
	out.Revision = strconv.FormatInt(revision, 10)
	rows, err := tx.QueryContext(ctx, `SELECT l.service_type,l.badge,l.name,l.description,l.color,l.icon,l.badge_style FROM service_badges l
 JOIN (SELECT service_type,min(id) first FROM media_servers GROUP BY service_type) s ON s.service_type=l.service_type
 ORDER BY s.first,`+sqlBadgeOrder("l.badge"))
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var service string
		var look serviceBadgeLook
		if err = rows.Scan(&service, &look.Badge, &look.Name, &look.Description, &look.Color, &look.Icon, &look.Style); err != nil {
			return out, err
		}
		if n := len(out.Services); n == 0 || out.Services[n-1].ServiceType != service {
			out.Services = append(out.Services, serviceBadgeGroup{ServiceType: service})
		}
		group := &out.Services[len(out.Services)-1]
		group.Badges = append(group.Badges, look)
	}
	return out, rows.Err()
}

func (a *App) serviceBadges(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r, true)
	if !ok {
		return
	}
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	out, err := readServiceBadges(r.Context(), tx, actor.UUID)
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, out)
}

// changeServiceBadge changes how one service's badge looks. Who has a badge
// is never changed here: only server sync gives or removes badges.
func (a *App) changeServiceBadge(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r, true)
	if !ok {
		return
	}
	var input struct {
		Revision    string  `json:"expected_revision"`
		Name        string  `json:"name"`
		Description *string `json:"description"`
		Color       *string `json:"color"`
		Icon        *string `json:"icon"`
		Style       string  `json:"badge_style"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if !validAdminRoleValues(adminRoleValues{Name: input.Name, Description: input.Description, Color: input.Color, Icon: input.Icon, Badge: input.Style, Permissions: []string{}}) {
		fail(w, 400, "INVALID_BADGE", "Provide a valid badge name, colour, icon and style")
		return
	}
	service, badge := r.PathValue("service"), r.PathValue("badge")
	var out serviceBadgeCatalog
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := accountPreferenceAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
			return err
		}
		current, err := readServiceBadges(r.Context(), tx, actor.UUID)
		if err != nil {
			return err
		}
		if !current.CanEdit {
			return ErrForbidden
		}
		var before serviceBadgeLook
		err = tx.QueryRowContext(r.Context(), "SELECT badge,name,description,color,icon,badge_style FROM service_badges WHERE service_type=? AND badge=?", service, badge).Scan(&before.Badge, &before.Name, &before.Description, &before.Color, &before.Icon, &before.Style)
		if err != nil {
			return err
		}
		if input.Revision != current.Revision {
			return ErrConflict
		}
		after := serviceBadgeLook{Badge: badge, Name: input.Name, Description: input.Description, Color: input.Color, Icon: input.Icon, Style: input.Style}
		beforeJSON, _ := json.Marshal(before)
		afterJSON, _ := json.Marshal(after)
		if string(beforeJSON) == string(afterJSON) {
			return ErrConflict
		}
		if _, err = tx.ExecContext(r.Context(), "UPDATE service_badges SET name=?,description=?,color=?,icon=?,badge_style=? WHERE service_type=? AND badge=?", input.Name, input.Description, input.Color, input.Icon, input.Style, service, badge); err != nil {
			return err
		}
		details, err := json.Marshal(struct {
			Service string           `json:"service_type"`
			Before  serviceBadgeLook `json:"before"`
			After   serviceBadgeLook `json:"after"`
		}{service, before, after})
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(r.Context(), "INSERT INTO audit_events(actor_uuid,action,details,occurred_at) VALUES(?,'service_badge.change',?,?)", actor.UUID, string(details), utcTimestamp(time.Now())); err != nil {
			return err
		}
		out, err = readServiceBadges(r.Context(), tx, actor.UUID)
		return err
	})
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, out)
}

// validBadgeFilter reads a "service.badge" filter.
func validBadgeFilter(value string) (string, string, bool) {
	service, badge, ok := strings.Cut(value, ".")
	_, known := findMediaModule(service)
	return service, badge, ok && known && slices.Contains(serviceBadgeKinds, badge)
}
