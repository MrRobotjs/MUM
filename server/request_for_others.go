package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"
)

// Request for others: holders of request_for_others pick who a request is
// for. Only people who could make the request themselves can be picked.

const (
	maxRequesters       = 20  // people listed per search
	requesterCandidates = 200 // matching accounts checked for permission
)

type requesterView struct {
	UUID      string         `json:"uuid"`
	Name      string         `json:"name"`
	AvatarURL *string        `json:"avatar_url"`
	Allowance map[string]any `json:"allowance"`
}

// readAllowance is a person's request limits and what they've used; null for
// no limit, and exempt for staff, who have none.
func readAllowance(ctx context.Context, q queryRower, user string) (map[string]any, error) {
	exempt, err := staffAccount(ctx, q, user)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"exempt": exempt, "movies": nil, "seasons": nil}
	if exempt {
		return out, nil
	}
	l, err := effectiveLimits(ctx, q, user)
	if err != nil {
		return nil, err
	}
	movies, seasons, err := requestUsage(ctx, q, user, l, time.Now())
	if err != nil {
		return nil, err
	}
	if l.MovieLimit != nil {
		out["movies"] = allowanceView{*l.MovieLimit, l.MovieDays, movies}
	}
	if l.SeasonLimit != nil {
		out["seasons"] = allowanceView{*l.SeasonLimit, l.SeasonDays, seasons}
	}
	return out, nil
}

// personAvatar is the identity of the first of a person's own server accounts
// with a picture, or 0.
func personAvatar(ctx context.Context, tx *sql.Tx, user string) (int64, error) {
	rows, err := tx.QueryContext(ctx, `SELECT i.id,s.service_type,coalesce(a.external_user_id,''),coalesce(a.external_avatar_url,'')
	 FROM service_links l JOIN service_accounts a ON a.uuid=l.service_uuid JOIN identities i ON i.uuid=a.uuid JOIN media_servers s ON s.id=a.server_id
	 WHERE l.user_uuid=? AND l.link_kind='owner' AND a.is_active=1 AND s.is_active=1 AND s.service_type IN (`+sqlList(avatarKinds())+`)
	  AND EXISTS(SELECT 1 FROM provider_settings p WHERE p.provider_id=s.service_type AND p.enabled=1)
	 ORDER BY l.created_at,a.uuid`, user)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var kind, external, avatar string
		if err := rows.Scan(&id, &kind, &external, &avatar); err != nil {
			return 0, err
		}
		if serviceHasAvatar(kind, external, avatar) {
			return id, nil
		}
	}
	return 0, rows.Err()
}

// requesters serves GET /api/requests/requesters: people whose name matches
// search who could request this kind of title (in 4K with is_4k=1), each with
// their allowance. Pictures are shown to administrators, who may open them.
func (a *App) requesters(w http.ResponseWriter, r *http.Request) {
	actor, _, ok := a.discoverPrincipal(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	kind, search := query.Get("media_type"), strings.TrimSpace(query.Get("search"))
	if requestPermissionFor[kind] == "" || len(search) > 100 || !(query.Get("is_4k") == "" || query.Get("is_4k") == "0" || query.Get("is_4k") == "1") {
		fail(w, 400, "INVALID_REQUEST", "Choose movies or shows, and a name of up to 100 characters")
		return
	}
	fourK := query.Get("is_4k") == "1"
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	if err := requirePermissionName(r.Context(), tx, actor.UUID, "request_for_others"); err != nil {
		fail(w, 403, "REQUEST_NOT_ALLOWED", "You can't request for someone else")
		return
	}
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.ToLower(search))
	rows, err := tx.QueryContext(r.Context(), `SELECT uuid,name FROM (SELECT u.uuid,coalesce(`+humanNameSQL("u")+`,'') AS name FROM user_accounts u
	 WHERE u.is_active=1 AND (u.access_expires_at IS NULL OR julianday(u.access_expires_at)>julianday('now')))
	 WHERE name<>'' AND lower(name) LIKE ? ESCAPE '\' ORDER BY lower(name),uuid LIMIT ?`, "%"+escaped+"%", requesterCandidates)
	if err != nil {
		domainError(w, err)
		return
	}
	var candidates []requesterView
	for rows.Next() {
		var v requesterView
		if err := rows.Scan(&v.UUID, &v.Name); err != nil {
			rows.Close()
			domainError(w, err)
			return
		}
		candidates = append(candidates, v)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		domainError(w, err)
		return
	}
	var session string
	if actor.Admin {
		if session, err = readCatalogueAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
			domainError(w, err)
			return
		}
	}
	now := time.Now()
	people := []requesterView{}
	for _, v := range candidates {
		if len(people) == maxRequesters {
			break
		}
		switch err := requireRequestPermission(r.Context(), tx, v.UUID, kind, fourK); {
		case errors.Is(err, ErrForbidden), errors.Is(err, errNo4KServer):
			continue
		case err != nil:
			domainError(w, err)
			return
		}
		if v.Allowance, err = readAllowance(r.Context(), tx, v.UUID); err != nil {
			domainError(w, err)
			return
		}
		if session != "" {
			id, err := personAvatar(r.Context(), tx, v.UUID)
			if err != nil {
				domainError(w, err)
				return
			}
			if id > 0 {
				url := a.signedImageURL("user-avatar", "/api/user-avatars", session, id, now)
				v.AvatarURL = &url
			}
		}
		people = append(people, v)
	}
	respond(w, 200, map[string]any{"people": people})
}
