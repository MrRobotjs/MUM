package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The catalogues have no pictures of genres. A movie or show genre wears the
// wide picture of a well-known title that has it, a music genre the cover of
// a much played album.

// musicPictureCharts are the parts of the charts covers are looked for in.
var musicPictureCharts = []struct {
	sort  string
	block int
}{{"popular-all", 0}, {"popular-year", 0}, {"popular-all", 1}, {"popular-year", 1}, {"popular-all", 2}}

type genrePicture struct {
	ID       int64   `json:"id"`
	ImageURL *string `json:"image_url"`
}

type musicGenrePicture struct {
	Genre    string  `json:"genre"`
	ImageURL *string `json:"image_url"`
}

// genreTitle is a title a genre could take its picture from.
type genreTitle struct {
	Backdrop string  `json:"backdrop_path"`
	Genres   []int64 `json:"genre_ids"`
	Adult    bool    `json:"adult"`
}

// genreTitles returns the titles of a genre, or anime, with the most votes.
func (a *App) genreTitles(ctx context.Context, kind string, genre int64) ([]genreTitle, error) {
	query := url.Values{"with_genres": {strconv.FormatInt(genre, 10)}, "sort_by": {"vote_count.desc"}, "page": {"1"}, "include_adult": {"false"}, "language": {tmdbLanguage}}
	if genre == animeKeyword {
		query.Del("with_genres")
		browseAnime("only", query)
	}
	body, err := a.tmdb.get(ctx, "/discover/"+kind, query, browseLookupTTL)
	if err != nil {
		return nil, err
	}
	var response struct {
		Results []genreTitle `json:"results"`
	}
	if json.Unmarshal(body, &response) != nil {
		return nil, errTMDBUnavailable
	}
	return slices.DeleteFunc(response.Results, func(t genreTitle) bool { return t.Adult || tmdbImage(t.Backdrop, "w780") == "" }), nil
}

// pickBackdrop picks a genre's picture: one no other genre has, from a title
// that is mostly of this genre when there is one.
func pickBackdrop(genre int64, titles []genreTitle, used map[string]bool) string {
	free := slices.DeleteFunc(slices.Clone(titles), func(t genreTitle) bool { return used[t.Backdrop] })
	slices.SortStableFunc(free, func(x, y genreTitle) int { return cmp.Compare(genrePlace(x, genre), genrePlace(y, genre)) })
	switch {
	case len(free) > 0:
		used[free[0].Backdrop] = true
		return free[0].Backdrop
	case len(titles) > 0:
		return titles[0].Backdrop
	}
	return ""
}

// genrePlace is 0 when the genre is the title's first, which TMDB lists as
// its main one, and 1 otherwise.
func genrePlace(t genreTitle, genre int64) int {
	if len(t.Genres) > 0 && t.Genres[0] == genre {
		return 0
	}
	return 1
}

// discoverGenrePictures serves GET /api/discover/genres/{kind}/pictures. A
// genre whose titles can't be read has no picture.
func (a *App) discoverGenrePictures(w http.ResponseWriter, r *http.Request) {
	_, session, ok := a.discoverPrincipal(w, r)
	if !ok {
		return
	}
	kind, ok := browseKind(w, r)
	if !ok {
		return
	}
	a.browseLookup(w, r, session, "/genre/"+kind+"/list", url.Values{"language": {tmdbLanguage}}, browseLookupTTL, "pictures", func(body []byte, _ string) (any, error) {
		genres, err := readChoices(body, "genres", 40)
		if err != nil {
			return nil, err
		}
		// Anime is picked like a genre, so it has a picture too.
		genres = append(genres, browseChoice{ID: animeKeyword, Name: "Anime"})
		titles := make([][]genreTitle, len(genres))
		var wg sync.WaitGroup
		for i, genre := range genres {
			wg.Go(func() { titles[i], _ = a.genreTitles(r.Context(), kind, genre.ID) })
		}
		wg.Wait()
		now, used, pictures := time.Now(), map[string]bool{}, []genrePicture{}
		for i, genre := range genres {
			pictures = append(pictures, genrePicture{ID: genre.ID, ImageURL: a.discoverImageURL(session, tmdbImage(pickBackdrop(genre.ID, titles[i], used), "w780"), now)})
		}
		return pictures, nil
	})
}

// genreCovers finds a cover for each genre among the most played albums, no
// cover twice. What was read by then is used when a chart ends early.
func (c *musicCatalogue) genreCovers(ctx context.Context, genres []string) (map[string]string, error) {
	ctx, cancel := context.WithTimeout(ctx, c.chartTime)
	defer cancel()
	albums := []catalogueAlbum{}
	for _, chart := range musicPictureCharts {
		part, err := c.chartPart(ctx, chartRanges[chart.sort], chart.block)
		switch {
		case err != nil && len(albums) > 0:
			return pickCovers(genres, albums), nil
		case errors.Is(err, context.DeadlineExceeded):
			return nil, errMusicBusy
		case err != nil:
			return nil, err
		}
		albums = append(albums, part.albums...)
	}
	return pickCovers(genres, albums), nil
}

// pickCovers gives each genre the cover of the album that is most of all of
// that genre, the most played one of equals.
func pickCovers(genres []string, albums []catalogueAlbum) map[string]string {
	covers, used := map[string]string{}, map[string]bool{}
	for _, genre := range genres {
		best, place := -1, 0
		for i, album := range albums {
			at := album.genrePlace(genre)
			if at >= 0 && album.cover != "" && !used[album.ID] && (best < 0 || at < place) {
				best, place = i, at
			}
		}
		if best >= 0 {
			covers[genre], used[albums[best].ID] = albums[best].cover, true
		}
	}
	return covers
}

// genrePlace is how far down an album's genres one is, 0 for its main genre;
// a kind of the genre comes just after the genre itself. It is -1 for an album
// that doesn't have it.
func (a catalogueAlbum) genrePlace(genre string) int {
	if i := slices.Index(a.genres, genre); i >= 0 {
		return 2 * i
	}
	if i := slices.IndexFunc(a.genres, func(has string) bool { return isKindOf(has, genre) }); i >= 0 {
		return 2*i + 1
	}
	return -1
}

// discoverMusicGenrePictures serves GET /api/discover/music/genres/pictures?genres=.
func (a *App) discoverMusicGenrePictures(w http.ResponseWriter, r *http.Request) {
	_, session, ok := a.discoverPrincipal(w, r)
	if !ok {
		return
	}
	genres, ok := genreNames(r.URL.Query().Get("genres"), musicPicturesMax)
	if !ok || len(genres) == 0 {
		fail(w, 400, "INVALID_GENRES", "Invalid genres")
		return
	}
	covers, err := a.music.genreCovers(r.Context(), genres)
	switch {
	case err != nil && r.Context().Err() != nil:
		return
	case errors.Is(err, errMusicBusy):
		w.Header().Set("Retry-After", "1")
		fail(w, 503, "MUSIC_BUSY", "This is taking longer than usual. Try again in a moment")
		return
	case err != nil:
		a.musicUnavailable(w, false)
		return
	}
	now, pictures := time.Now(), []musicGenrePicture{}
	for _, genre := range genres {
		pictures = append(pictures, musicGenrePicture{Genre: genre, ImageURL: a.discoverImageURL(session, covers[genre], now)})
	}
	respond(w, 200, map[string]any{"pictures": pictures})
}

// genreNames reads up to limit music genres separated by commas, in lower case.
func genreNames(raw string, limit int) ([]string, bool) {
	var genres []string
	if raw == "" {
		return genres, true
	}
	for name := range strings.SplitSeq(raw, ",") {
		name = strings.ToLower(strings.TrimSpace(name))
		if !validGenreName(name) || len(genres) >= limit {
			return nil, false
		}
		genres = append(genres, name)
	}
	return genres, true
}
