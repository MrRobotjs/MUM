package main

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

// requestServerChoice is one Radarr or Sonarr server a Request Advanced holder
// can send a request to: what it offers and its own settings, which start the
// choice. Its address and key are never shown.
type requestServerChoice struct {
	ID               int64               `json:"id"`
	Name             string              `json:"name"`
	IsDefault        bool                `json:"is_default"`
	QualityProfiles  []arrQualityProfile `json:"quality_profiles"`
	RootFolders      []arrRootFolder     `json:"root_folders"`
	Tags             []arrTag            `json:"tags"`
	QualityProfileID int64               `json:"quality_profile_id"`
	RootFolder       string              `json:"root_folder"`
	DefaultTags      []int64             `json:"default_tags"`
}

// requestOptions serves GET /api/requests/options?media_type=&is_4k= to
// people with request_advanced: the enabled servers of that kind and quality,
// default first, read from each server. One that can't be reached is left out.
func (a *App) requestOptions(w http.ResponseWriter, r *http.Request) {
	actor, _, ok := a.discoverPrincipal(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	kind, fourK := query.Get("media_type"), query.Get("is_4k")
	if requestPermissionFor[kind] == "" || !(fourK == "" || fourK == "0" || fourK == "1") {
		fail(w, 400, "INVALID_REQUEST", "Choose movies or shows")
		return
	}
	if err := requirePermissionName(r.Context(), a.store.reader, actor.UUID, "request_advanced"); err != nil {
		fail(w, 403, "REQUEST_NOT_ALLOWED", "You can't choose the server or how it adds the title")
		return
	}
	type stored struct {
		choice       requestServerChoice
		url, key     string
		tags         string
		providerKind string
	}
	rows, err := a.store.reader.QueryContext(r.Context(), `SELECT id,name,is_default,url,api_key,quality_profile_id,root_folder,tags,kind FROM arr_servers
	 WHERE enabled=1 AND kind=? AND is_4k=? ORDER BY is_default DESC,lower(name),id`, arrKindFor(kind), fourK == "1")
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
	// The servers are asked after the read is finished, never inside it.
	out := []requestServerChoice{}
	for _, s := range servers {
		client, err := newArrClient(s.providerKind, s.url, s.key, a.ProviderHTTP)
		if err != nil {
			continue
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		inspection, err := client.inspect(ctx)
		cancel()
		if err != nil {
			continue
		}
		c := s.choice
		c.QualityProfiles, c.RootFolders, c.Tags = inspection.QualityProfiles, inspection.RootFolders, inspection.Tags
		c.DefaultTags = []int64{}
		if s.tags != "" {
			if err := json.Unmarshal([]byte(s.tags), &c.DefaultTags); err != nil {
				c.DefaultTags = []int64{}
			}
		}
		out = append(out, c)
	}
	respond(w, 200, map[string]any{"servers": out})
}
