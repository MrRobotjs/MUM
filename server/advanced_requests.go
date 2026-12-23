package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"app/server/arrapps/arrapp"
)

// advancedRequestsWait bounds how long the list waits for every app together.
var advancedRequestsWait = 10 * time.Second

// advancedRequestApp is one Arr app someone with Advanced Requests
// can send a request to: what it offers and its own settings, which start the
// choice. Its address and key are never shown.
type advancedRequestApp struct {
	ID               int64               `json:"id"`
	Name             string              `json:"name"`
	IsDefault        bool                `json:"is_default"`
	QualityProfiles  []arrapp.Profile    `json:"quality_profiles"`
	RootFolders      []arrapp.RootFolder `json:"root_folders"`
	Tags             []arrapp.Tag        `json:"tags"`
	QualityProfileID int64               `json:"quality_profile_id"`
	RootFolder       string              `json:"root_folder"`
	DefaultTags      []int64             `json:"default_tags"`
}

// advancedRequests serves GET /api/requests/advanced?media_type=&is_4k= to
// people with advanced_requests who may request that kind and quality, and to
// request managers: the enabled apps of that kind and quality, default
// first, read from every app at once. One that doesn't answer in time is
// left out.
func (a *App) advancedRequests(w http.ResponseWriter, r *http.Request) {
	actor, _, ok := a.discoverPrincipal(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	kind, fourK := query.Get("media_type"), query.Get("is_4k")
	if requestPermissionFor[kind] == "" || !(fourK == "" || fourK == "0" || fourK == "1") {
		fail(w, 400, "INVALID_REQUEST", "Choose movies, shows or albums")
		return
	}
	if err := requirePermission(r.Context(), a.store.reader, actor.UUID, "advanced_requests"); err != nil {
		fail(w, 403, "REQUEST_NOT_ALLOWED", "You can't choose the app or how it adds the title")
		return
	}
	// Request managers approve every kind of request, including ones made
	// before requests of that kind or quality were turned off, so they see
	// every app; others only those for requests they could make.
	manager, err := hasPermission(r.Context(), a.store.reader, actor.UUID, "manage_requests")
	if err != nil {
		domainError(w, err)
		return
	}
	if err := requireRequestPermission(r.Context(), a.store.reader, actor.UUID, kind, fourK == "1"); err != nil && !manager {
		switch {
		case errors.Is(err, errNo4KApp):
			fail(w, 409, "NO_4K_APP", "There's no default 4K app for this kind of request")
		case errors.Is(err, ErrForbidden):
			fail(w, 403, "REQUEST_NOT_ALLOWED", "You can't request this")
		default:
			domainError(w, err)
		}
		return
	}
	type stored struct {
		choice       advancedRequestApp
		url, key     string
		tags         string
		providerKind string
	}
	rows, err := a.store.reader.QueryContext(r.Context(), `SELECT id,name,is_default,url,api_key,quality_profile_id,root_folder,tags,kind FROM arr_apps
	 WHERE enabled=1 AND kind=? AND is_4k=? AND `+arrCanAddSQL+` ORDER BY is_default DESC,lower(name),id`, arrKindFor(kind), fourK == "1")
	if err != nil {
		domainError(w, err)
		return
	}
	var servers []stored
	for rows.Next() {
		var s stored
		if err := rows.Scan(&s.choice.ID, &s.choice.Name, &s.choice.IsDefault, &s.url, &s.key, &s.choice.QualityProfileID, &s.choice.RootFolder, &s.tags, &s.providerKind); err != nil {
			rows.Close()
			domainError(w, err)
			return
		}
		servers = append(servers, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		domainError(w, err)
		return
	}
	// The apps are asked together after the read is finished, never inside
	// it; each answer keeps its place so the default stays first.
	ctx, cancel := context.WithTimeout(r.Context(), advancedRequestsWait)
	defer cancel()
	answers := make([]*advancedRequestApp, len(servers))
	var wg sync.WaitGroup
	for i, s := range servers {
		wg.Go(func() {
			client, err := newArrClient(s.providerKind, s.url, s.key, a.ProviderHTTP)
			if err != nil {
				return
			}
			inspection, err := client.Inspect(ctx)
			if err != nil {
				return
			}
			c := s.choice
			c.QualityProfiles, c.RootFolders, c.Tags = inspection.QualityProfiles, inspection.RootFolders, inspection.Tags
			c.DefaultTags = []int64{}
			if s.tags != "" {
				if err := json.Unmarshal([]byte(s.tags), &c.DefaultTags); err != nil {
					c.DefaultTags = []int64{}
				}
			}
			answers[i] = &c
		})
	}
	wg.Wait()
	out := []advancedRequestApp{}
	for _, c := range answers {
		if c != nil {
			out = append(out, *c)
		}
	}
	respond(w, 200, map[string]any{"apps": out})
}
