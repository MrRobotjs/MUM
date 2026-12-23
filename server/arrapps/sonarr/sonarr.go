// Package sonarr is what only Sonarr does: its series and episodes, and adding
// and monitoring seasons for requests.
package sonarr

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strconv"

	"app/server/arrapps/arrapp"
)

var Definition = arrapp.Definition{
	ID: "sonarr", Name: "Sonarr", MinimumMajor: 4, APIPath: "/api/v3", MediaType: "tv",
	QueueInclude:  url.Values{"includeSeries": {"true"}, "includeEpisode": {"true"}},
	WantedInclude: url.Values{"includeSeries": {"true"}},
	WantedSort:    "airDateUtc",
	ReadWanted:    readWanted,
}

type App struct{ *arrapp.Client }

func New(cfg arrapp.Config) (*App, error) {
	client, err := arrapp.NewClient(Definition, cfg)
	if err != nil {
		return nil, err
	}
	return &App{client}, nil
}

// maxEpisodes bounds one series' episode list.
const maxEpisodes = 200_000

func episodeSearch(series string, id int64, season, number int) arrapp.Search {
	return arrapp.Search{Key: "e" + strconv.FormatInt(id, 10), Title: arrapp.ShortTitle(fmt.Sprintf("%s S%02dE%02d", series, season, number)),
		Command: map[string]any{"name": "EpisodeSearch", "episodeIds": []int64{id}}, Items: []int64{id}, Order: id}
}

// seasonSearch searches a season for the episodes named.
func seasonSearch(series string, id int64, season int, episodes ...int64) arrapp.Search {
	s := arrapp.Search{Key: fmt.Sprintf("s%d:%d", id, season), Title: arrapp.ShortTitle(fmt.Sprintf("%s S%02d", series, season)),
		Command: map[string]any{"name": "SeasonSearch", "seriesId": id, "seasonNumber": season}, Items: episodes}
	if len(episodes) > 0 {
		s.Order = episodes[0]
	}
	return s
}

// Series is one series in the library.
type Series struct {
	ID        int64   `json:"id"`
	Title     string  `json:"title"`
	Monitored bool    `json:"monitored"`
	Tags      []int64 `json:"tags"`
}

func readWanted(record json.RawMessage) (arrapp.Title, error) {
	var e struct {
		ID         int64   `json:"id"`
		Title      string  `json:"title"`
		Monitored  bool    `json:"monitored"`
		SeriesID   int64   `json:"seriesId"`
		Season     int     `json:"seasonNumber"`
		Number     int     `json:"episodeNumber"`
		AirDateUTC *string `json:"airDateUtc"`
		Series     *Series `json:"series"`
	}
	if json.Unmarshal(record, &e) != nil || e.ID < 1 || len(e.Title) > 2000 || e.SeriesID < 1 || e.Series == nil || e.Series.ID != e.SeriesID || len(e.Series.Tags) > 100 {
		return arrapp.Title{}, arrapp.ErrMalformed
	}
	aired, dated := arrapp.Date(e.AirDateUTC)
	return arrapp.Title{ID: e.ID, Alone: episodeSearch(e.Series.Title, e.ID, e.Season, e.Number), Together: seasonSearch(e.Series.Title, e.SeriesID, e.Season, e.ID),
		Monitored: e.Monitored && e.Series.Monitored, Tags: e.Series.Tags, Released: aired, Dated: dated}, nil
}

// MonitoredSeries reads every monitored series, by ID.
func (a *App) MonitoredSeries(ctx context.Context) ([]Series, error) {
	series := []Series{}
	err := a.List(ctx, "/series", func(decode func(any) error) error {
		var s Series
		if err := decode(&s); err != nil || s.ID < 1 || len(s.Title) > 500 || len(s.Tags) > 100 {
			return arrapp.ErrMalformed
		}
		if s.Monitored {
			series = append(series, s)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(series, func(x, y Series) int { return cmp.Compare(x.ID, y.ID) })
	return series, nil
}

// Episodes reads a series' episodes. Those monitored, with a file that meets
// the cutoff, are upgradable.
func (a *App) Episodes(ctx context.Context, series Series) ([]arrapp.Title, error) {
	var episodes []struct {
		ID          int64 `json:"id"`
		SeriesID    int64 `json:"seriesId"`
		Season      int   `json:"seasonNumber"`
		Number      int   `json:"episodeNumber"`
		Monitored   bool  `json:"monitored"`
		HasFile     bool  `json:"hasFile"`
		EpisodeFile *struct {
			QualityCutoffNotMet *bool `json:"qualityCutoffNotMet"`
		} `json:"episodeFile"`
	}
	if err := a.Get(ctx, "/episode", url.Values{"seriesId": {strconv.FormatInt(series.ID, 10)}, "includeEpisodeFile": {"true"}}, &episodes); err != nil {
		return nil, err
	}
	if episodes == nil || len(episodes) > maxEpisodes {
		return nil, arrapp.ErrMalformed
	}
	titles := make([]arrapp.Title, 0, len(episodes))
	for _, e := range episodes {
		if e.ID < 1 || e.SeriesID != series.ID {
			return nil, arrapp.ErrMalformed
		}
		titles = append(titles, arrapp.Title{ID: e.ID, Alone: episodeSearch(series.Title, e.ID, e.Season, e.Number), Together: seasonSearch(series.Title, series.ID, e.Season, e.ID),
			Monitored: e.Monitored && series.Monitored, Tags: series.Tags,
			Upgradable: e.Monitored && e.HasFile && e.EpisodeFile != nil && e.EpisodeFile.QualityCutoffNotMet != nil && !*e.EpisodeFile.QualityCutoffNotMet})
	}
	return titles, nil
}
