package main

import (
	"context"
	"errors"
	"net/url"
	"strconv"
)

// arrTitleRecord is a Radarr movie or Sonarr series lookup result with the
// facts a title page shows.
type arrTitleRecord struct {
	arrLookupRecord
	Runtime int      `json:"runtime"`
	Genres  []string `json:"genres"`
	Status  string   `json:"status"`
	Network string   `json:"network"`
	Studio  string   `json:"studio"`
	IMDBID  string   `json:"imdbId"`
	Seasons []struct {
		Number     int `json:"seasonNumber"`
		Statistics *struct {
			Episodes int `json:"totalEpisodeCount"`
		} `json:"statistics"`
	} `json:"seasons"`
}

// defaultArr returns the default enabled Radarr or Sonarr server.
func (a *App) defaultArr(ctx context.Context, kind string) (*arrClient, error) {
	var address, key string
	err := a.store.reader.QueryRowContext(ctx, "SELECT url,api_key FROM arr_servers WHERE kind=? AND enabled=1 AND is_default=1 AND is_4k=0", kind).Scan(&address, &key)
	if err != nil {
		return nil, errSearchUnavailable
	}
	return newArrClient(kind, address, key, a.ProviderHTTP)
}

// arrTitleDetails reads a title from the default Radarr (by TMDB ID) or
// Sonarr (by TVDB ID) server when TMDB can't be used. A show is accepted
// only when Sonarr reports the same TMDB ID, so a mismatched pair is never
// stored under the wrong title.
func (a *App) arrTitleDetails(ctx context.Context, kind string, tmdb int64, tvdb *int64) (discoverDetails, error) {
	arrKind, term := "radarr", "tmdb:"+strconv.FormatInt(tmdb, 10)
	if kind == "tv" {
		if tvdb == nil {
			return discoverDetails{}, errSearchUnavailable
		}
		arrKind, term = "sonarr", "tvdb:"+strconv.FormatInt(*tvdb, 10)
	}
	client, err := a.defaultArr(ctx, arrKind)
	if err != nil {
		return discoverDetails{}, err
	}
	path := "/api/v3/movie/lookup?term="
	if arrKind == "sonarr" {
		path = "/api/v3/series/lookup?term="
	}
	var records []arrTitleRecord
	if err := client.get(ctx, path+url.QueryEscape(term), &records); err != nil {
		return discoverDetails{}, err
	}
	for _, r := range records {
		if r.TMDBID != tmdb || kind == "tv" && r.TVDBID != *tvdb || clip(r.Title, 300) == "" {
			continue
		}
		return detailsFromArr(kind, r), nil
	}
	return discoverDetails{}, errTMDBNotFound
}

func detailsFromArr(kind string, r arrTitleRecord) discoverDetails {
	v := discoverDetails{MediaType: kind, TMDBID: r.TMDBID, Title: clip(r.Title, 300), Overview: clip(r.Overview, 2000), Status: clip(r.Status, 60),
		Genres: []string{}, Cast: []discoverCast{}, Seasons: []discoverSeason{}, Crew: []discoverCrew{}, Studios: []string{}, Recommendations: []*discoverTitle{}}
	if r.Year >= 1870 && r.Year <= 2200 {
		year := r.Year
		v.Year = &year
	}
	if r.Runtime > 0 && r.Runtime < 2000 {
		runtime := r.Runtime
		v.Runtime = &runtime
	}
	for _, g := range r.Genres {
		if name := clip(g, 60); name != "" && len(v.Genres) < 20 {
			v.Genres = append(v.Genres, name)
		}
	}
	for _, name := range []string{r.Studio, r.Network} {
		if name = clip(name, 120); name != "" {
			v.Studios = append(v.Studios, name)
		}
	}
	if imdbID.MatchString(r.IMDBID) {
		id := r.IMDBID
		v.IMDBID = &id
	}
	for _, image := range r.Images {
		switch image.CoverType {
		case "poster":
			if v.poster == "" {
				v.poster = remoteImage(image.RemoteURL, "w342")
			}
		case "fanart":
			if v.backdrop == "" {
				v.backdrop = remoteImage(image.RemoteURL, "w1280")
			}
		}
	}
	if kind == "tv" {
		if r.TVDBID > 0 && r.TVDBID <= 2147483648 {
			id := r.TVDBID
			v.TVDBID = &id
		}
		// Sonarr gives episode counts only for series it already has; without
		// one a season is never treated as complete.
		for _, s := range r.Seasons {
			if s.Number < 0 || s.Number > 1000 || len(v.Seasons) >= 100 {
				continue
			}
			season := discoverSeason{Number: s.Number, Name: "Season " + strconv.Itoa(s.Number)}
			if s.Number == 0 {
				season.Name = "Specials"
			}
			if s.Statistics != nil && s.Statistics.Episodes > 0 && s.Statistics.Episodes <= 10000 {
				season.Episodes = s.Statistics.Episodes
			}
			v.Seasons = append(v.Seasons, season)
		}
	}
	return v
}

// titleDetails reads a title from TMDB, or from Radarr or Sonarr when TMDB
// isn't set up or can't be reached. It reports which one answered.
func (a *App) titleDetails(ctx context.Context, kind string, tmdb int64, tvdb *int64) (discoverDetails, string, error) {
	v, err := a.tmdbTitleDetails(ctx, kind, tmdb)
	if err == nil || errors.Is(err, errTMDBNotFound) {
		return v, "tmdb", err
	}
	fallback, ferr := a.arrTitleDetails(ctx, kind, tmdb, tvdb)
	switch {
	case ferr == nil:
		return fallback, "arr", nil
	case errors.Is(ferr, errTMDBNotFound):
		return discoverDetails{}, "arr", ferr
	}
	return discoverDetails{}, "", err
}
