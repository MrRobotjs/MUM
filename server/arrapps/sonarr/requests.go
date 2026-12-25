package sonarr

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"app/server/arrapps/arrapp"
)

// Lookup searches for shows by name, or by ID with a term like "tvdb:81189".
func (a *App) Lookup(ctx context.Context, term string) ([]arrapp.LookupTitle, error) {
	var shows []arrapp.LookupTitle
	err := a.Get(ctx, "/series/lookup", url.Values{"term": {term}}, &shows)
	return shows, err
}

// Find looks the show up in the library by its TVDB ID; nil means the app
// doesn't have it.
func (a *App) Find(ctx context.Context, want arrapp.Request) (arrapp.Record, error) {
	if want.TVDBID == 0 {
		return nil, arrapp.ErrNoTVDB
	}
	var found []arrapp.Record
	if err := a.Get(ctx, "/series", url.Values{"tvdbId": {strconv.FormatInt(want.TVDBID, 10)}}, &found); err != nil {
		return nil, err
	}
	for _, show := range found {
		if show.ID() > 0 {
			return show, nil
		}
	}
	return nil, nil
}

// Page is a show's page, named by the words Sonarr made of its title.
func (a *App) Page(show arrapp.Record) (section, name string) {
	return "series", show.Text("titleSlug")
}

// Describe reads a show the library doesn't have, as the base of an add; nil
// means Sonarr doesn't know it.
func (a *App) Describe(ctx context.Context, want arrapp.Request) (arrapp.Record, error) {
	var shows []arrapp.Record
	if err := a.Get(ctx, "/series/lookup", url.Values{"term": {"tvdb:" + strconv.FormatInt(want.TVDBID, 10)}}, &shows); err != nil {
		return nil, err
	}
	for _, show := range shows {
		if show.NumberIs("tvdbId", want.TVDBID) {
			return show, nil
		}
	}
	return nil, nil
}

// markSeasons sets the requested seasons of a show to monitored and, for a
// new one, every other season to unmonitored. It reports whether any
// requested season exists.
func markSeasons(show arrapp.Record, requested []int, others bool) bool {
	seasons, _ := show["seasons"].([]any)
	found := false
	for _, raw := range seasons {
		season, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		number, _ := season["seasonNumber"].(float64)
		if slices.Contains(requested, int(number)) {
			season["monitored"] = true
			found = true
		} else if others {
			season["monitored"] = false
		}
	}
	return found
}

// Prepare fills in a described show so it can be added with only the
// requested seasons monitored.
func (a *App) Prepare(show arrapp.Record, want arrapp.Request) error {
	if !markSeasons(show, want.Seasons, true) {
		return arrapp.ErrNoSeasons
	}
	show.Fill(want)
	show["seriesType"], show["seasonFolder"], show["monitorNewItems"] = want.SeriesType, want.SeasonFolders, "none"
	show["addOptions"] = map[string]any{"ignoreEpisodesWithFiles": true, "searchForMissingEpisodes": want.SearchOnAdd}
	return nil
}

// Add adds a prepared show and returns its ID.
func (a *App) Add(ctx context.Context, show arrapp.Record) (int64, error) {
	var added arrapp.Record
	err := a.Send(ctx, http.MethodPost, "/series", show, &added)
	return added.ID(), err
}

// Watching is always false: a monitored show can still have requested seasons
// or episodes that aren't.
func (a *App) Watching(context.Context, arrapp.Record, arrapp.Request) bool { return false }

// Monitor makes sure the requested seasons of a show in the library are
// monitored with all their episodes, and searches for them when the app is
// set to search on add. Doing it again is harmless.
func (a *App) Monitor(ctx context.Context, id int64, want arrapp.Request) error {
	path := "/series/" + strconv.FormatInt(id, 10)
	var show arrapp.Record
	if err := a.Get(ctx, path, nil, &show); err != nil {
		return err
	}
	if show.ID() != id {
		return arrapp.ErrMalformed
	}
	show["monitored"] = true
	if !markSeasons(show, want.Seasons, false) {
		return arrapp.ErrNoSeasons
	}
	if err := a.Send(ctx, http.MethodPut, path, show, nil); err != nil {
		return err
	}
	// Episodes of a requested season may still be unmonitored on their own.
	episodes, err := a.episodes(ctx, id)
	if err != nil {
		return err
	}
	ids := []int64{}
	for _, e := range episodes {
		if e.ID > 0 && !e.Monitored && slices.Contains(want.Seasons, e.Season) {
			ids = append(ids, e.ID)
		}
	}
	if len(ids) > 0 {
		if err := a.Send(ctx, http.MethodPut, "/episode/monitor", map[string]any{"episodeIds": ids, "monitored": true}, nil); err != nil {
			return err
		}
	}
	if want.SearchOnAdd {
		for _, season := range want.Seasons {
			// A failed search doesn't undo the request.
			if a.Search(ctx, seasonSearch("", id, season)) != nil {
				break
			}
		}
	}
	return nil
}

// RemoveRequestedMedia changes only the requested seasons. Check all of
// them before sending the series back, including seasons with partial files.
func (a *App) RemoveRequestedMedia(ctx context.Context, id int64, want arrapp.Request, beforeWrite func() error) error {
	if beforeWrite == nil {
		return arrapp.ErrRemovalUnsafe
	}
	if id <= 0 || id >= 1<<53 || want.TVDBID <= 0 || want.TVDBID >= 1<<53 || len(want.Seasons) == 0 {
		return arrapp.ErrRemovalUnsafe
	}
	path := "/series/" + strconv.FormatInt(id, 10)
	var show arrapp.Record
	if err := a.Get(ctx, path, nil, &show); err != nil {
		return err
	}
	if show["id"] != float64(id) || show["tvdbId"] != float64(want.TVDBID) {
		return arrapp.ErrRemovalUnsafe
	}
	if tmdb := show["tmdbId"]; want.TMDBID > 0 && tmdb != nil && tmdb != float64(0) && tmdb != float64(want.TMDBID) {
		return arrapp.ErrRemovalUnsafe
	}
	if _, ok := show["monitored"].(bool); !ok {
		return arrapp.ErrMalformed
	}
	seasons, _ := show["seasons"].([]any)
	byNumber := make(map[int]arrapp.Record, len(seasons))
	for _, raw := range seasons {
		season, _ := raw.(map[string]any)
		n, ok := season["seasonNumber"].(float64)
		if !ok || n < 0 || n != float64(int(n)) || byNumber[int(n)] != nil {
			return arrapp.ErrMalformed
		}
		if _, ok := season["monitored"].(bool); !ok {
			return arrapp.ErrMalformed
		}
		byNumber[int(n)] = season
	}
	changed := false
	for _, number := range want.Seasons {
		season := byNumber[number]
		delete(byNumber, number)
		stats, _ := season["statistics"].(map[string]any)
		if stats["episodeFileCount"] != float64(0) || stats["sizeOnDisk"] != nil && stats["sizeOnDisk"] != float64(0) {
			return arrapp.ErrRemovalUnsafe
		}
		if season.Flag("monitored") {
			season["monitored"] = false
			changed = true
		}
	}
	if !changed {
		return nil
	}
	if err := beforeWrite(); err != nil {
		return err
	}
	return a.SendRemoval(ctx, http.MethodPut, path, nil, show)
}

type episode struct {
	ID         int64   `json:"id"`
	Season     int     `json:"seasonNumber"`
	Monitored  bool    `json:"monitored"`
	HasFile    bool    `json:"hasFile"`
	AirDateUTC *string `json:"airDateUtc"`
}

// missing reports whether the episode is monitored, has aired and has no file.
func (e episode) missing(now time.Time) bool {
	aired, dated := arrapp.Date(e.AirDateUTC)
	return e.ID > 0 && e.Monitored && !e.HasFile && dated && !aired.After(now)
}

func (a *App) episodes(ctx context.Context, series int64) ([]episode, error) {
	var episodes []episode
	err := a.Get(ctx, "/episode", url.Values{"seriesId": {strconv.FormatInt(series, 10)}}, &episodes)
	return episodes, err
}

// season has the counts that tell whether it is still missing episodes.
// episodeCount counts monitored episodes that have aired, so a season that
// hasn't started yet has none.
type season struct {
	Number     int  `json:"seasonNumber"`
	Monitored  bool `json:"monitored"`
	Statistics struct {
		Episodes int `json:"episodeCount"`
		Files    int `json:"episodeFileCount"`
	} `json:"statistics"`
}

func (s season) complete() bool { return s.Statistics.Files >= s.Statistics.Episodes }

func (a *App) seasons(ctx context.Context, id int64) (seasons []season, monitored bool, err error) {
	var show struct {
		Monitored bool     `json:"monitored"`
		Seasons   []season `json:"seasons"`
	}
	err = a.Get(ctx, "/series/"+strconv.FormatInt(id, 10), nil, &show)
	return show.Seasons, show.Monitored, err
}

// HasFiles reports whether every aired episode of each season is there.
func (a *App) HasFiles(ctx context.Context, id int64, wanted []int) (bool, error) {
	seasons, _, err := a.seasons(ctx, id)
	if err != nil || len(wanted) == 0 {
		return false, err
	}
	for _, number := range wanted {
		i := slices.IndexFunc(seasons, func(s season) bool { return s.Number == number })
		if i < 0 || seasons[i].Statistics.Episodes == 0 || !seasons[i].complete() {
			return false, nil
		}
	}
	return true, nil
}

// Missing returns a search for each of the seasons that is monitored and
// still missing aired episodes, with those episodes.
func (a *App) Missing(ctx context.Context, id int64, title string, wanted []int) ([]arrapp.Search, error) {
	seasons, monitored, err := a.seasons(ctx, id)
	if err != nil || !monitored {
		return nil, err
	}
	short := []int{}
	for _, s := range seasons {
		if s.Monitored && s.Statistics.Episodes > 0 && !s.complete() && slices.Contains(wanted, s.Number) {
			short = append(short, s.Number)
		}
	}
	if len(short) == 0 {
		return nil, nil
	}
	episodes, err := a.episodes(ctx, id)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	searches := []arrapp.Search{}
	for _, number := range short {
		missing := []int64{}
		for _, e := range episodes {
			if e.Season == number && e.missing(now) {
				missing = append(missing, e.ID)
			}
		}
		searches = append(searches, seasonSearch(title, id, number, missing...))
	}
	return searches, nil
}
