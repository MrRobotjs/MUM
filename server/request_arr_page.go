package main

import (
	"context"
	"database/sql"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"app/server/arrapps/arrapp"
)

// requestArrPage is where a requested title is in its Arr app. URL is null
// when the app doesn't have the title any more.
type requestArrPage struct {
	Kind    string  `json:"kind"`
	AppName string  `json:"app_name"`
	URL     *string `json:"url"`
}

// requestArrPageLink serves GET /api/admin-requests/{request}/arr-page: the
// address of a sent request's title in its Arr app. Only administrators
// manage Arr apps, so nobody else learns their addresses.
func (a *App) requestArrPageLink(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r, "administrator"); !ok || !a.discoverAvailable(w, r) {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("request"), 10, 64)
	if err != nil || id < 1 {
		domainError(w, ErrNotFound)
		return
	}
	var page requestArrPage
	var want arrapp.Request
	var address, link, key string
	err = a.store.reader.QueryRowContext(r.Context(), `SELECT a.kind,a.name,a.url,a.link_url,a.api_key,
 coalesce(t.tmdb_id,0),coalesce(t.tvdb_id,0),coalesce(t.album_id,'')
 FROM media_requests r JOIN request_titles t ON t.id=r.title_id
 JOIN request_handoffs h ON h.request_id=r.id AND h.stage='done'
 JOIN arr_apps a ON a.id=h.app_id AND a.kind=h.kind AND a.enabled=1 WHERE r.id=?`, id).
		Scan(&page.Kind, &page.AppName, &address, &link, &key, &want.TMDBID, &want.TVDBID, &want.AlbumID)
	if err == sql.ErrNoRows {
		domainError(w, ErrNotFound)
		return
	}
	if err != nil {
		domainError(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	app, err := newArrRequests(page.Kind, address, key, a.ProviderHTTP)
	var title arrapp.Record
	if err == nil {
		title, err = app.Find(ctx, want)
	}
	if err != nil {
		fail(w, 502, "ARR_UNAVAILABLE", arrMessage(page.Kind, err))
		return
	}
	if link == "" {
		link = address
	}
	if title != nil {
		if section, name := app.Page(title); name != "" {
			full := strings.TrimRight(link, "/") + "/" + section + "/" + url.PathEscape(name)
			page.URL = &full
		}
	}
	respond(w, 200, page)
}
