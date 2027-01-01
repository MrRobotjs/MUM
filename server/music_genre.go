package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// A music genre's page is a few rows picked from ListenBrainz's charts: what
// is played this week, what is new, the most played of all time and the
// decades. Reading the charts for the first time takes a minute or more, so an
// answer has the rows that are ready and says whether some are missing.

const (
	musicRowMax = 20
	// decadeAlbums is how many albums of a genre a decade needs for a row.
	decadeAlbums = 10
	oldestDecade = 1950
	// genreRowsTime is how long an answer waits for more rows.
	genreRowsTime = 6 * time.Second
)

type musicGenreRow struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Browse is the query that lists everything in the row.
	Browse  map[string]string `json:"browse"`
	Results []discoverAlbum   `json:"results"`
	albums  []catalogueAlbum
}

// musicGenreTitle is a genre as it reads in the middle of a name.
func musicGenreTitle(genre string) string {
	switch genre {
	case "r&b":
		return "R&B"
	case "k-pop":
		return "K-pop"
	}
	return genre
}

// top returns the first albums of a chart that pass the filter.
func (c *musicCatalogue) top(ctx context.Context, sort string, filter albumFilter, size int) ([]catalogueAlbum, error) {
	albums := []catalogueAlbum{}
	for block := 0; block < chartBlocks && len(albums) < size; block++ {
		part, err := c.chartPart(ctx, chartRanges[sort], block)
		if err != nil {
			return nil, err
		}
		for _, album := range filter.pick(part.albums) {
			albums = appendAlbum(albums, album)
		}
	}
	return albums[:min(len(albums), size)], nil
}

// decadeRows are the decades with enough of a genre's albums, this one first.
// The albums are in their chart's order.
func decadeRows(genre string, albums []catalogueAlbum) []musicGenreRow {
	rows := []musicGenreRow{}
	for start := time.Now().UTC().Year() / 10 * 10; start >= oldestDecade; start -= 10 {
		found := albumFilter{from: start, to: start + 9}.pick(albums)
		if len(found) < decadeAlbums {
			continue
		}
		name := fmt.Sprintf("%ds", start)
		title := name
		if start < 2000 {
			title = name[2:]
		}
		rows = append(rows, musicGenreRow{ID: name, Title: title + " " + musicGenreTitle(genre), albums: found[:min(len(found), musicRowMax)],
			Browse: map[string]string{"genres": genre, "sort": "popular-all", "years": fmt.Sprintf("%d-%d", start, start+9)}})
	}
	return rows
}

// genreRows reads the rows in the page's order and returns those it got to,
// and whether that is all of them. It fails when there are none because
// ListenBrainz can't be reached.
func (c *musicCatalogue) genreRows(ctx context.Context, genre string) ([]musicGenreRow, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, c.rowsTime)
	defer cancel()
	of := albumFilter{genres: []string{genre}}
	recent := of
	recent.from = time.Now().UTC().Year() - 1
	rows := []musicGenreRow{}
	for _, row := range []struct {
		id, title, sort string
		filter          albumFilter
		size            int
	}{
		{"popular-week", "Popular this week", "popular-week", of, musicRowMax},
		{"new", "New and popular", "popular-year", recent, musicRowMax},
		{"all-time", "All-time favourites", "popular-all", of, musicRowMax},
		// The decades need the whole chart.
		{"", "", "popular-all", of, chartBlocks * chartBlock},
	} {
		albums, err := c.top(ctx, row.sort, row.filter, row.size)
		switch {
		case errors.Is(err, context.DeadlineExceeded) || err != nil && len(rows) > 0:
			return rows, false, nil
		case err != nil:
			return nil, false, err
		case row.id == "":
			rows = append(rows, decadeRows(genre, albums)...)
		case len(albums) > 0:
			browse := map[string]string{"genres": genre}
			if row.sort != "popular-week" {
				browse["sort"] = row.sort
			}
			if row.filter.from > 0 {
				browse["years"] = strconv.Itoa(row.filter.from) + "-"
			}
			rows = append(rows, musicGenreRow{ID: row.id, Title: row.title, Browse: browse, albums: albums})
		}
	}
	return rows, true, nil
}

// discoverMusicGenre serves GET /api/discover/music/genres/{genre}/rows.
func (a *App) discoverMusicGenre(w http.ResponseWriter, r *http.Request) {
	actor, session, ok := a.discoverPrincipal(w, r)
	if !ok {
		return
	}
	genre := strings.ToLower(strings.TrimSpace(r.PathValue("genre")))
	if !validGenreName(genre) || strings.Contains(genre, ",") {
		fail(w, 404, "GENRE_NOT_FOUND", "No such genre")
		return
	}
	rows, complete, err := a.music.genreRows(r.Context(), genre)
	if r.Context().Err() != nil {
		return
	}
	if err != nil {
		a.musicUnavailable(w, false)
		return
	}
	// An album in several rows is looked up once.
	all := []catalogueAlbum{}
	for _, row := range rows {
		for _, album := range row.albums {
			all = appendAlbum(all, album)
		}
	}
	found, err := a.discoverAlbums(r.Context(), actor, session, all)
	if err != nil {
		domainError(w, err)
		return
	}
	byID := map[string]discoverAlbum{}
	for _, album := range visibleAlbums(actor, found) {
		byID[album.ID] = album
	}
	shown := []musicGenreRow{}
	for _, row := range rows {
		row.Results = []discoverAlbum{}
		for _, album := range row.albums {
			if v, ok := byID[album.ID]; ok {
				row.Results = append(row.Results, v)
			}
		}
		if len(row.Results) > 0 {
			shown = append(shown, row)
		}
	}
	respond(w, 200, map[string]any{"genre": genre, "rows": shown, "complete": complete})
}
