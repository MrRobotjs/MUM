// Package radarr is what only Radarr does: its movies, and adding and
// monitoring them for requests.
package radarr

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"

	"app/server/arrapps/arrapp"
)

var Definition = arrapp.Definition{
	ID: "radarr", Name: "Radarr", MinimumMajor: 5, APIPath: "/api/v3", MediaType: "movie",
	QueueInclude: url.Values{"includeMovie": {"true"}},
	WantedSort:   "movieMetadata.inCinemas",
	ReadWanted:   readWanted,
}

type App struct{ *arrapp.Client }

func New(cfg arrapp.Config) (*App, error) {
	client, err := arrapp.NewClient(Definition, cfg)
	if err != nil {
		return nil, err
	}
	return &App{client}, nil
}

func movieSearch(title string, id int64) arrapp.Search {
	return arrapp.Search{Key: "m" + strconv.FormatInt(id, 10), Title: arrapp.ShortTitle(title),
		Command: map[string]any{"name": "MoviesSearch", "movieIds": []int64{id}}, Items: []int64{id}, Order: id}
}

func readWanted(record json.RawMessage) (arrapp.Title, error) {
	var m struct {
		ID              int64   `json:"id"`
		Title           string  `json:"title"`
		Monitored       bool    `json:"monitored"`
		Tags            []int64 `json:"tags"`
		IsAvailable     bool    `json:"isAvailable"`
		InCinemas       *string `json:"inCinemas"`
		PhysicalRelease *string `json:"physicalRelease"`
		DigitalRelease  *string `json:"digitalRelease"`
	}
	if json.Unmarshal(record, &m) != nil || m.ID < 1 || len(m.Title) > 2000 || len(m.Tags) > 100 {
		return arrapp.Title{}, arrapp.ErrMalformed
	}
	// The first release for the home counts, else the one in cinemas.
	released, dated := arrapp.Date(m.DigitalRelease)
	if physical, ok := arrapp.Date(m.PhysicalRelease); ok && (!dated || physical.Before(released)) {
		released, dated = physical, true
	}
	if !dated {
		released, dated = arrapp.Date(m.InCinemas)
	}
	return arrapp.Title{ID: m.ID, Alone: movieSearch(m.Title, m.ID), Monitored: m.Monitored, Tags: m.Tags,
		Released: released, Dated: dated, Unavailable: !m.IsAvailable}, nil
}

// Upgrades reads the library and returns the monitored movies that have a
// file and meet their cutoff.
func (a *App) Upgrades(ctx context.Context) ([]arrapp.Title, error) {
	titles := []arrapp.Title{}
	err := a.List(ctx, "/movie", func(decode func(any) error) error {
		var m struct {
			ID        int64   `json:"id"`
			Title     string  `json:"title"`
			Monitored bool    `json:"monitored"`
			HasFile   bool    `json:"hasFile"`
			Tags      []int64 `json:"tags"`
			MovieFile *struct {
				QualityCutoffNotMet *bool `json:"qualityCutoffNotMet"`
			} `json:"movieFile"`
		}
		if err := decode(&m); err != nil || m.ID < 1 || len(m.Title) > 500 || len(m.Tags) > 100 {
			return arrapp.ErrMalformed
		}
		if m.Monitored && m.HasFile && m.MovieFile != nil && m.MovieFile.QualityCutoffNotMet != nil && !*m.MovieFile.QualityCutoffNotMet {
			titles = append(titles, arrapp.Title{ID: m.ID, Alone: movieSearch(m.Title, m.ID), Monitored: true, Tags: m.Tags, Upgradable: true})
		}
		return nil
	})
	return titles, err
}

// Lookup searches for movies by name, or by ID with a term like "tmdb:603".
func (a *App) Lookup(ctx context.Context, term string) ([]arrapp.LookupTitle, error) {
	var movies []arrapp.LookupTitle
	err := a.Get(ctx, "/movie/lookup", url.Values{"term": {term}}, &movies)
	return movies, err
}

// Find looks the movie up in the library; nil means the app doesn't have it.
func (a *App) Find(ctx context.Context, want arrapp.Request) (arrapp.Record, error) {
	var found []arrapp.Record
	if err := a.Get(ctx, "/movie", url.Values{"tmdbId": {strconv.FormatInt(want.TMDBID, 10)}}, &found); err != nil {
		return nil, err
	}
	for _, movie := range found {
		if movie.ID() > 0 {
			return movie, nil
		}
	}
	return nil, nil
}

// Page is a movie's page, named by its TMDB ID.
func (a *App) Page(movie arrapp.Record) (section, name string) {
	return "movie", movie.Text("titleSlug")
}

// Describe reads a movie the library doesn't have, as the base of an add; nil
// means Radarr doesn't know it.
func (a *App) Describe(ctx context.Context, want arrapp.Request) (arrapp.Record, error) {
	var movie arrapp.Record
	if err := a.Get(ctx, "/movie/lookup/tmdb", url.Values{"tmdbId": {strconv.FormatInt(want.TMDBID, 10)}}, &movie); err != nil {
		return nil, err
	}
	if !movie.NumberIs("tmdbId", want.TMDBID) {
		return nil, nil
	}
	return movie, nil
}

// Prepare fills in a described movie so it can be added.
func (a *App) Prepare(movie arrapp.Record, want arrapp.Request) error {
	movie.Fill(want)
	movie["minimumAvailability"] = want.MinimumAvailability
	movie["addOptions"] = map[string]any{"searchForMovie": want.SearchOnAdd}
	return nil
}

// Add adds a prepared movie and returns its ID.
func (a *App) Add(ctx context.Context, movie arrapp.Record) (int64, error) {
	var added arrapp.Record
	err := a.Send(ctx, http.MethodPost, "/movie", movie, &added)
	return added.ID(), err
}

// Watching reports whether a movie in the library is already monitored, so
// nothing about it has to change, and searches for it if it should be.
func (a *App) Watching(ctx context.Context, movie arrapp.Record, want arrapp.Request) bool {
	if !movie.Flag("monitored") {
		return false
	}
	a.searchMissing(ctx, movie, want)
	return true
}

// searchMissing starts a search for a movie without a file when the app is
// set to search on add. A failed search doesn't undo the request.
func (a *App) searchMissing(ctx context.Context, movie arrapp.Record, want arrapp.Request) {
	if want.SearchOnAdd && !movie.Flag("hasFile") {
		_ = a.Search(ctx, movieSearch("", movie.ID()))
	}
}

// Monitor makes sure a movie in the library is monitored and searched for.
// Doing it again is harmless.
func (a *App) Monitor(ctx context.Context, id int64, want arrapp.Request) error {
	path := "/movie/" + strconv.FormatInt(id, 10)
	var movie arrapp.Record
	if err := a.Get(ctx, path, nil, &movie); err != nil {
		return err
	}
	if movie.ID() != id {
		return arrapp.ErrMalformed
	}
	movie["monitored"] = true
	if err := a.Send(ctx, http.MethodPut, path, movie, nil); err != nil {
		return err
	}
	a.searchMissing(ctx, movie, want)
	return nil
}

// RemoveRequestedMedia removes a movie from the library without deleting
// files or preventing a later import.
func (a *App) RemoveRequestedMedia(ctx context.Context, id int64, want arrapp.Request, beforeWrite func() error) error {
	if beforeWrite == nil {
		return arrapp.ErrRemovalUnsafe
	}
	if id <= 0 || want.TMDBID <= 0 || len(want.Seasons) != 0 {
		return arrapp.ErrRemovalUnsafe
	}
	path := "/movie/" + strconv.FormatInt(id, 10)
	var movie struct {
		ID          int64     `json:"id"`
		TMDBID      int64     `json:"tmdbId"`
		HasFile     *bool     `json:"hasFile"`
		MovieFileID int64     `json:"movieFileId"`
		MovieFile   *struct{} `json:"movieFile"`
		Size        int64     `json:"sizeOnDisk"`
	}
	if err := a.Get(ctx, path, nil, &movie); err != nil {
		return err
	}
	if movie.ID != id || movie.TMDBID != want.TMDBID || movie.HasFile == nil || *movie.HasFile ||
		movie.MovieFileID != 0 || movie.MovieFile != nil || movie.Size != 0 {
		return arrapp.ErrRemovalUnsafe
	}
	options := url.Values{"deleteFiles": {"false"}, "addImportExclusion": {"false"}}
	if err := beforeWrite(); err != nil {
		return err
	}
	return a.SendRemoval(ctx, http.MethodDelete, path, options, nil)
}

type movieState struct {
	Monitored   bool `json:"monitored"`
	HasFile     bool `json:"hasFile"`
	IsAvailable bool `json:"isAvailable"`
}

func (a *App) state(ctx context.Context, id int64) (movieState, error) {
	var movie movieState
	err := a.Get(ctx, "/movie/"+strconv.FormatInt(id, 10), nil, &movie)
	return movie, err
}

// HasFiles reports whether the movie's file is there.
func (a *App) HasFiles(ctx context.Context, id int64, _ []int) (bool, error) {
	movie, err := a.state(ctx, id)
	return movie.HasFile, err
}

// Missing returns the search for a monitored movie that is out and has no
// file, if it is one.
func (a *App) Missing(ctx context.Context, id int64, title string, _ []int) ([]arrapp.Search, error) {
	movie, err := a.state(ctx, id)
	if err != nil || !movie.Monitored || movie.HasFile || !movie.IsAvailable {
		return nil, err
	}
	return []arrapp.Search{movieSearch(title, id)}, nil
}
