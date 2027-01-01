package main

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// The Music page's filters. The catalogues can't filter their lists, so MUM
// picks from them by the type and genres each album comes with.

const (
	// albumGenresMax is how many genres of an album are kept.
	albumGenresMax = 10
	genreFilterMax = 10
	// musicPicturesMax is how many genres pictures can be asked for at once.
	musicPicturesMax = 20
	genreNameMax     = 60
	musicGenreLimit  = 5000
)

// albumTypes are the types that can be asked for, by their name in the query.
var albumTypes = map[string]string{"album": "Album", "ep": "EP"}

// albumYears is "1990-1999"; either end can be left out.
var albumYears = regexp.MustCompile(`^(\d{4})?-(\d{4})?$`)

// albumFilter leaves albums of one of the types and with one of the genres,
// and none with a genre in without; an empty list leaves all. from and to are
// the years of release, 0 for no limit.
type albumFilter struct {
	types, genres, without []string
	from, to               int
}

// albumFilterFrom reads ?types=, ?genres= and ?exclude_genres=, each
// separated by commas, and ?years=.
func albumFilterFrom(query url.Values) (albumFilter, bool) {
	var f albumFilter
	if raw := query.Get("types"); raw != "" {
		for name := range strings.SplitSeq(raw, ",") {
			known, ok := albumTypes[name]
			if !ok || slices.Contains(f.types, known) {
				return f, false
			}
			f.types = append(f.types, known)
		}
	}
	genres, ok := genreNames(query.Get("genres"), genreFilterMax)
	without, withoutOK := genreNames(query.Get("exclude_genres"), genreFilterMax)
	f.genres, f.without = genres, without
	if raw := query.Get("years"); raw != "" {
		ends := albumYears.FindStringSubmatch(raw)
		if ends == nil || ends[1] == "" && ends[2] == "" {
			return f, false
		}
		for i, end := range []*int{&f.from, &f.to} {
			if ends[i+1] == "" {
				continue
			}
			year := releaseYear(ends[i+1])
			if year == nil {
				return f, false
			}
			*end = *year
		}
		if f.to > 0 && f.from > f.to {
			return f, false
		}
	}
	return f, ok && withoutOK
}

func validGenreName(name string) bool {
	return name != "" && utf8.ValidString(name) && utf8.RuneCountInString(name) <= genreNameMax
}

func (f albumFilter) on() bool { return len(f.types)+len(f.genres)+len(f.without)+f.from+f.to > 0 }

// pick returns the albums that pass, leaving the list it is given alone.
func (f albumFilter) pick(albums []catalogueAlbum) []catalogueAlbum {
	if !f.on() {
		return albums
	}
	picked := []catalogueAlbum{}
	for _, album := range albums {
		if (len(f.types) == 0 || slices.Contains(f.types, album.Type)) && (len(f.genres) == 0 || slices.ContainsFunc(f.genres, album.isGenre)) && !slices.ContainsFunc(f.without, album.isGenre) && f.inYears(album.Date) {
			picked = append(picked, album)
		}
	}
	return picked
}

// inYears is whether a release date is within the filter's years. An album
// without a year only passes when there is no limit.
func (f albumFilter) inYears(date string) bool {
	if f.from+f.to == 0 {
		return true
	}
	year := releaseYear(date)
	return year != nil && *year >= f.from && (f.to == 0 || *year <= f.to)
}

// isGenre is whether the album has the genre or a kind of it: "indie rock" and
// "rock" are both rock, "k-pop" isn't pop.
func (a catalogueAlbum) isGenre(genre string) bool {
	return slices.ContainsFunc(a.genres, func(has string) bool { return isKindOf(has, genre) })
}

func isKindOf(has, genre string) bool { return strings.Contains(" "+has+" ", " "+genre+" ") }

// appendGenre adds a genre once, in lower case.
func appendGenre(genres []string, name string) []string {
	name = strings.ToLower(clip(name, genreNameMax))
	if name == "" || len(genres) >= albumGenresMax || slices.Contains(genres, name) {
		return genres
	}
	return append(genres, name)
}

// genres returns the name of every genre MusicBrainz has, in its order.
func (c *musicCatalogue) genres(ctx context.Context) ([]string, error) {
	got, err := c.answer(ctx, "genres", keepGenres, func(ctx context.Context, out *musicAnswer) error {
		var text string
		if err := c.askMusicBrainz(ctx, "/genre/all", url.Values{"fmt": {"txt"}}, musicTries, &text); err != nil {
			return err
		}
		for line := range strings.Lines(text) {
			// A comma separates the genres in a filter.
			if name := strings.TrimSpace(line); utf8.ValidString(name) && name != "" && utf8.RuneCountInString(name) <= genreNameMax && !strings.Contains(name, ",") && len(out.genres) < musicGenreLimit {
				out.genres = append(out.genres, name)
			}
		}
		if len(out.genres) == 0 {
			return errMusicUnavailable
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return got.genres, nil
}

// discoverMusicGenres serves GET /api/discover/music/genres.
func (a *App) discoverMusicGenres(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := a.discoverPrincipal(w, r); !ok {
		return
	}
	genres, err := a.music.genres(r.Context())
	if err != nil {
		if r.Context().Err() == nil {
			a.musicUnavailable(w, true)
		}
		return
	}
	respond(w, 200, map[string]any{"genres": genres})
}
