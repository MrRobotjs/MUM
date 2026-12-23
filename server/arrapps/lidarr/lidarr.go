// Package lidarr is what only Lidarr does: its artists and albums, and adding
// and monitoring albums for requests.
package lidarr

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"

	"app/server/arrapps/arrapp"
)

var Definition = arrapp.Definition{
	ID: "lidarr", Name: "Lidarr", MinimumMajor: 3, APIPath: "/api/v1", MediaType: "album", MetadataProfiles: true,
	QueueInclude:  url.Values{"includeArtist": {"true"}, "includeAlbum": {"true"}},
	WantedInclude: url.Values{"includeArtist": {"true"}},
	WantedSort:    "releaseDate",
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

type artist struct {
	ID        int64   `json:"id"`
	Name      string  `json:"artistName"`
	Monitored bool    `json:"monitored"`
	Tags      []int64 `json:"tags"`
	// AddOptions are there until Lidarr has finished adding the artist. It then
	// monitors the albums they name and no others.
	AddOptions *struct {
		Monitor         string   `json:"monitor"`
		AlbumsToMonitor []string `json:"albumsToMonitor"`
	} `json:"addOptions"`
}

// album is an album with its artist; the Wanted lists leave out the counts.
type album struct {
	ID          int64   `json:"id"`
	AlbumID     string  `json:"foreignAlbumId"`
	Title       string  `json:"title"`
	Monitored   bool    `json:"monitored"`
	ArtistID    int64   `json:"artistId"`
	Artist      *artist `json:"artist"`
	ReleaseDate *string `json:"releaseDate"`
	Statistics  struct {
		TrackFiles int `json:"trackFileCount"`
		// Tracks counts those that are monitored and out, or have a file.
		Tracks int `json:"trackCount"`
		Total  int `json:"totalTrackCount"`
	} `json:"statistics"`
}

func (a album) valid() bool {
	return a.ID > 0 && len(a.Title) <= 2000 && a.ArtistID > 0 && a.Artist != nil && a.Artist.ID == a.ArtistID && len(a.Artist.Tags) <= 100
}

// AlbumTitle names an album with its artist; either may be unknown.
func AlbumTitle(artist, title string) string {
	if artist == "" || title == "" {
		return artist + title
	}
	return artist + " - " + title
}

// title describes an album. Many never get a release date, so one isn't
// needed.
func (a album) title() arrapp.Title {
	released, dated := arrapp.Date(a.ReleaseDate)
	return arrapp.Title{ID: a.ID,
		Alone: arrapp.Search{Key: "a" + strconv.FormatInt(a.ID, 10), Title: arrapp.ShortTitle(AlbumTitle(a.Artist.Name, a.Title)),
			Command: map[string]any{"name": "AlbumSearch", "albumIds": []int64{a.ID}}, Items: []int64{a.ID}, Order: a.ID},
		// All of the artist's monitored albums.
		Together: arrapp.Search{Key: "r" + strconv.FormatInt(a.ArtistID, 10), Title: arrapp.ShortTitle(a.Artist.Name),
			Command: map[string]any{"name": "ArtistSearch", "artistId": a.ArtistID}, Items: []int64{a.ID}, Order: a.ID},
		Monitored: a.Monitored && a.Artist.Monitored, Tags: a.Artist.Tags, Released: released, Dated: dated, DateOptional: true}
}

func readWanted(record json.RawMessage) (arrapp.Title, error) {
	var a album
	if json.Unmarshal(record, &a) != nil || !a.valid() {
		return arrapp.Title{}, arrapp.ErrMalformed
	}
	return a.title(), nil
}

// Upgrades reads the library and returns the monitored albums that have every
// track and meet their cutoff. An album doesn't say whether it is below its
// cutoff, so that list is read too; without all of it the read fails rather
// than return albums the cutoff search covers. Albums missing some tracks are
// on the missing list.
func (a *App) Upgrades(ctx context.Context) ([]arrapp.Title, error) {
	complete := []arrapp.Title{}
	err := a.List(ctx, "/album", func(decode func(any) error) error {
		var item album
		if err := decode(&item); err != nil || !item.valid() {
			return arrapp.ErrMalformed
		}
		title := item.title()
		if title.Monitored && item.Statistics.Tracks > 0 && item.Statistics.TrackFiles >= item.Statistics.Tracks {
			title.Upgradable = true
			complete = append(complete, title)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	below, whole, err := a.WantedAll(ctx, "cutoff")
	if err != nil {
		return nil, err
	}
	if !whole {
		return nil, arrapp.ErrMalformed
	}
	unmet := map[int64]bool{}
	for _, title := range below {
		unmet[title.ID] = true
	}
	titles := complete[:0]
	for _, title := range complete {
		if !unmet[title.ID] {
			titles = append(titles, title)
		}
	}
	return titles, nil
}
