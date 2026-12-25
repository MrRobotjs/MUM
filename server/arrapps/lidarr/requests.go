package lidarr

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"app/server/arrapps/arrapp"
)

// Find looks the album up in the library by its MusicBrainz ID; nil means the
// app doesn't have it.
func (a *App) Find(ctx context.Context, want arrapp.Request) (arrapp.Record, error) {
	var found []arrapp.Record
	if err := a.Get(ctx, "/album", url.Values{"foreignAlbumId": {want.AlbumID}}, &found); err != nil {
		return nil, err
	}
	for _, album := range found {
		if album.ID() > 0 && album["foreignAlbumId"] == want.AlbumID {
			return album, nil
		}
	}
	return nil, nil
}

// Page is an album's page, named by its MusicBrainz ID.
func (a *App) Page(album arrapp.Record) (section, name string) {
	return "album", album.Text("foreignAlbumId")
}

// Describe reads an album the library doesn't have, as the base of an add; nil
// means Lidarr doesn't know it.
func (a *App) Describe(ctx context.Context, want arrapp.Request) (arrapp.Record, error) {
	var albums []arrapp.Record
	if err := a.Get(ctx, "/album/lookup", url.Values{"term": {"lidarr:" + want.AlbumID}}, &albums); err != nil {
		return nil, err
	}
	for _, album := range albums {
		if album["foreignAlbumId"] == want.AlbumID {
			return album, nil
		}
	}
	return nil, nil
}

func artistOf(album arrapp.Record) arrapp.Record {
	artist, _ := album["artist"].(map[string]any)
	return artist
}

// unmonitors reports whether Lidarr is still adding the artist and will
// unmonitor this album when it has.
func (a artist) unmonitors(albumID string) bool {
	o := a.AddOptions
	return o != nil && !slices.Contains(o.AlbumsToMonitor, albumID) && (len(o.AlbumsToMonitor) > 0 || o.Monitor != "" && o.Monitor != "unknown")
}

// Prepare fills in a described album so it can be added with its artist. A new
// artist gets only this album: the others are left unmonitored, and so are
// later ones. Lidarr leaves an artist it already has as it is.
func (a *App) Prepare(album arrapp.Record, want arrapp.Request) error {
	artist := artistOf(album)
	if artist == nil {
		return arrapp.ErrMalformed
	}
	if artist.ID() == 0 {
		if want.MetadataProfile < 1 {
			return arrapp.ErrNoMetadataProfile
		}
		artist.Fill(want)
		delete(artist, "path")
		artist["metadataProfileId"], artist["monitorNewItems"] = want.MetadataProfile, "none"
		artist["addOptions"] = map[string]any{"albumsToMonitor": []string{want.AlbumID}, "monitored": true, "searchForMissingAlbums": false}
	}
	delete(album, "id")
	album["monitored"], album["anyReleaseOk"] = true, true
	album["addOptions"] = map[string]any{"searchForNewAlbum": want.SearchOnAdd}
	return nil
}

// Add adds a prepared album and returns its ID. An artist the library has is
// monitored first, or Lidarr wouldn't look for the album.
func (a *App) Add(ctx context.Context, album arrapp.Record) (int64, error) {
	if record := artistOf(album); record.ID() > 0 {
		albumID, _ := album["foreignAlbumId"].(string)
		if err := a.monitorArtist(ctx, record.ID(), albumID); err != nil {
			return 0, fmt.Errorf("%w: %w", arrapp.ErrNotSent, err)
		}
		record["monitored"] = true
	}
	var added arrapp.Record
	err := a.Send(ctx, http.MethodPost, "/album", album, &added)
	return added.ID(), err
}

// monitorArtist makes sure an artist in the library is monitored and ready to
// have this album monitored.
func (a *App) monitorArtist(ctx context.Context, id int64, albumID string) error {
	path := "/artist/" + strconv.FormatInt(id, 10)
	var raw json.RawMessage
	if err := a.Get(ctx, path, nil, &raw); err != nil {
		return err
	}
	var current artist
	var record arrapp.Record
	if json.Unmarshal(raw, &current) != nil || json.Unmarshal(raw, &record) != nil || current.ID != id {
		return arrapp.ErrMalformed
	}
	if current.unmonitors(albumID) {
		return arrapp.ErrAdding
	}
	if current.Monitored {
		return nil
	}
	record["monitored"] = true
	return a.Send(ctx, http.MethodPut, path, record, nil)
}

// Watching reports whether an album in the library is monitored along with its
// artist, so nothing about it has to change, and searches for it if it should
// be.
func (a *App) Watching(ctx context.Context, album arrapp.Record, want arrapp.Request) bool {
	item, err := a.state(ctx, album.ID())
	if err != nil || !item.Monitored || !item.Artist.Monitored || item.Artist.unmonitors(want.AlbumID) {
		return false
	}
	a.searchMissing(ctx, item, want)
	return true
}

// searchMissing starts a search for an album without all its files when the
// app is set to search on add. A failed search doesn't undo the request.
func (a *App) searchMissing(ctx context.Context, item album, want arrapp.Request) {
	if want.SearchOnAdd && !item.complete() {
		_ = a.Search(ctx, item.title().Alone)
	}
}

// Monitor makes sure an album in the library and its artist are monitored, and
// searches for the album. Doing it again is harmless.
func (a *App) Monitor(ctx context.Context, id int64, want arrapp.Request) error {
	item, err := a.state(ctx, id)
	if err != nil {
		return err
	}
	if err := a.monitorArtist(ctx, item.ArtistID, want.AlbumID); err != nil {
		return err
	}
	if err := a.Send(ctx, http.MethodPut, "/album/monitor", map[string]any{"albumIds": []int64{id}, "monitored": true}, nil); err != nil {
		return err
	}
	a.searchMissing(ctx, item, want)
	return nil
}

// RemoveRequestedMedia stops monitoring only this album, leaving the artist alone.
func (a *App) RemoveRequestedMedia(ctx context.Context, id int64, want arrapp.Request, beforeWrite func() error) error {
	if beforeWrite == nil {
		return arrapp.ErrRemovalUnsafe
	}
	if id <= 0 || want.AlbumID == "" || len(want.Seasons) != 0 {
		return arrapp.ErrRemovalUnsafe
	}
	var item struct {
		ID         int64   `json:"id"`
		AlbumID    string  `json:"foreignAlbumId"`
		Monitored  *bool   `json:"monitored"`
		Artist     *artist `json:"artist"`
		Statistics struct {
			Files *int  `json:"trackFileCount"`
			Size  int64 `json:"sizeOnDisk"`
		} `json:"statistics"`
	}
	if err := a.Get(ctx, "/album/"+strconv.FormatInt(id, 10), nil, &item); err != nil {
		return err
	}
	if item.ID != id || item.AlbumID != want.AlbumID || item.Monitored == nil ||
		item.Statistics.Files == nil || *item.Statistics.Files != 0 || item.Statistics.Size != 0 {
		return arrapp.ErrRemovalUnsafe
	}
	if item.Artist != nil && item.Artist.AddOptions != nil {
		return arrapp.ErrAdding
	}
	if !*item.Monitored {
		return nil
	}
	body := map[string]any{"albumIds": []int64{id}, "monitored": false}
	if err := beforeWrite(); err != nil {
		return err
	}
	return a.SendRemoval(ctx, http.MethodPut, "/album/monitor", nil, body)
}

func (a *App) state(ctx context.Context, id int64) (album, error) {
	var item album
	if err := a.Get(ctx, "/album/"+strconv.FormatInt(id, 10), nil, &item); err != nil {
		return album{}, err
	}
	if !item.valid() || item.ID != id {
		return album{}, arrapp.ErrMalformed
	}
	return item, nil
}

// complete reports whether every track has a file. A new album has no tracks
// until Lidarr has read them.
func (a album) complete() bool {
	return a.Statistics.Total > 0 && a.Statistics.TrackFiles >= a.Statistics.Total
}

// HasFiles reports whether every track of the album is there.
func (a *App) HasFiles(ctx context.Context, id int64, _ []int) (bool, error) {
	item, err := a.state(ctx, id)
	return err == nil && item.complete(), err
}

// Missing returns the search for a monitored album that is out and lacks
// files, if it is one.
func (a *App) Missing(ctx context.Context, id int64, _ string, _ []int) ([]arrapp.Search, error) {
	item, err := a.state(ctx, id)
	if err != nil || item.complete() {
		return nil, err
	}
	title := item.title()
	if !title.Monitored || title.Dated && title.Released.After(time.Now()) {
		return nil, nil
	}
	return []arrapp.Search{title.Alone}, nil
}
