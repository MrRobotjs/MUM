package main

import (
	"context"
	"database/sql"
	"net/url"
	"strconv"
)

// titleRef names a title that can be requested: a movie or show by its TMDB
// ID, an album by its MusicBrainz ID.
type titleRef struct {
	MediaType string `json:"media_type"`
	TMDBID    int64  `json:"tmdb_id"`
	AlbumID   string `json:"album_id"`
}

func (t titleRef) valid() bool {
	switch t.MediaType {
	case "movie", "tv":
		return validTMDBID(t.TMDBID) && t.AlbumID == ""
	case "album":
		return musicBrainzID.MatchString(t.AlbumID) && t.TMDBID == 0
	}
	return false
}

// titleRefFrom reads a title from a query's media_type and tmdb_id or
// album_id; false when they don't name one.
func titleRefFrom(query url.Values) (titleRef, bool) {
	t := titleRef{MediaType: query.Get("media_type"), AlbumID: query.Get("album_id")}
	if raw := query.Get("tmdb_id"); raw != "" {
		var err error
		if t.TMDBID, err = strconv.ParseInt(raw, 10, 64); err != nil {
			return t, false
		}
	}
	return t, t.valid()
}

// titleRefSQL matches a request_titles row t to a title, with args.
const titleRefSQL = "t.media_type=? AND t.tmdb_id IS nullif(?,0) AND t.album_id IS nullif(?,'')"

func (t titleRef) args() []any { return []any{t.MediaType, t.TMDBID, t.AlbumID} }

// describe adds the title to an audit entry's details.
func (t titleRef) describe(details map[string]any) map[string]any {
	details["media_type"] = t.MediaType
	if t.AlbumID != "" {
		details["album_id"] = t.AlbumID
	} else {
		details["tmdb_id"] = t.TMDBID
	}
	return details
}

// mediaTypeWords names each type of request in sentences.
var mediaTypeWords = map[string]struct{ One, Many string }{
	"movie": {"movie", "movies"}, "tv": {"show", "shows"}, "album": {"album", "albums"},
}

// requestTitle is what is stored about a requested or reported title.
type requestTitle struct {
	titleRef
	TVDBID        *int64
	IMDBID        *string
	Title, Artist string
	Year          *int
	poster        string
}

func (d discoverDetails) requestTitle(mediaType string) requestTitle {
	return requestTitle{MediaType: mediaType, TMDBID: d.TMDBID, TVDBID: d.TVDBID, IMDBID: d.IMDBID, Title: d.Title, Year: d.Year, poster: d.poster}
}

func (d albumDetails) requestTitle() requestTitle {
	return requestTitle{MediaType: "album", AlbumID: d.ID, Title: clip(d.Title, 300), Artist: clip(d.Artist, 300), Year: releaseYear(d.Date), poster: d.cover}
}

// saveRequestTitle records a title as it is described now, for requests, issue
// reports and blocked titles, and returns its row.
func saveRequestTitle(ctx context.Context, tx *sql.Tx, t requestTitle, now string) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `INSERT INTO request_titles(media_type,tmdb_id,album_id,tvdb_id,imdb_id,title,artist,year,poster,created_at,updated_at)
	 VALUES(?,nullif(?,0),nullif(?,''),?,?,?,nullif(?,''),?,nullif(?,''),?,?)
	 ON CONFLICT DO UPDATE SET tvdb_id=excluded.tvdb_id,imdb_id=excluded.imdb_id,title=excluded.title,artist=excluded.artist,year=excluded.year,poster=excluded.poster,updated_at=excluded.updated_at
	 RETURNING id`, t.MediaType, t.TMDBID, t.AlbumID, t.TVDBID, t.IMDBID, t.Title, t.Artist, t.Year, t.poster, now, now).Scan(&id)
	return id, err
}
