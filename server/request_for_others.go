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
	Allowance map[string]any `json:"allowance"`
}

// readAllowance is a person's request limits and what they've used; null for
// no limit, and exempt for staff, who have none.
func readAllowance(ctx context.Context, q queryRower, user string) (map[string]any, error) {
	exempt, err := hasPermission(ctx, q, user, "administrator")
	if err != nil {
		return nil, err
	}
	out := map[string]any{"exempt": exempt, "movies": nil, "seasons": nil, "albums": nil}
	if exempt {
		return out, nil
	}
	l, err := effectiveLimits(ctx, q, user)
	if err != nil {
		return nil, err
	}
	used, err := requestUsage(ctx, q, user, l, time.Now())
	if err != nil {
		return nil, err
	}
	if l.MovieLimit != nil {
		out["movies"] = allowanceView{*l.MovieLimit, l.MovieDays, used.Movies}
	}
	if l.SeasonLimit != nil {
		out["seasons"] = allowanceView{*l.SeasonLimit, l.SeasonDays, used.Seasons}
	}
	if l.AlbumLimit != nil {
		out["albums"] = allowanceView{*l.AlbumLimit, l.AlbumDays, used.Albums}
	}
	return out, nil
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
		fail(w, 400, "INVALID_REQUEST", "Choose movies, shows or albums, and a name of up to 100 characters")
		return
	}
	fourK := query.Get("is_4k") == "1"
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	if err := requirePermission(r.Context(), tx, actor.UUID, "request_for_others"); err != nil {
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
	people := []requesterView{}
	for _, v := range candidates {
		if len(people) == maxRequesters {
			break
		}
		switch err := requireRequestPermission(r.Context(), tx, v.UUID, kind, fourK); {
		case errors.Is(err, ErrForbidden), errors.Is(err, errNo4KApp):
			continue
		case err != nil:
			domainError(w, err)
			return
		}
		if v.Allowance, err = readAllowance(r.Context(), tx, v.UUID); err != nil {
			domainError(w, err)
			return
		}
		people = append(people, v)
	}
	respond(w, 200, map[string]any{"people": people})
}
