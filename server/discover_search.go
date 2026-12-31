package main

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// TMDB's search takes no filters, but its results carry what these filters
// need, so MUM leaves titles out itself. Filters that would need every
// title's details, such as its running time, only work without a search.

const (
	animationGenre = 16
	animeLanguage  = "ja"
	animeKeyword   = 210024

	// A filtered page reads on until it has enough titles, but no further
	// than this many of TMDB's pages. A search with few pages is read to its
	// end.
	filteredSearchPages  = 3
	shortSearchPages     = 5
	filteredSearchEnough = 10
)

var (
	errInvalidSearchFilter = errors.New("invalid search filter")
	errFiltersNeedTMDB     = errors.New("filters need tmdb")
)

// searchFilterNames are the filters a search takes, named as on browse.
var searchFilterNames = []string{"genres", "genre_match", "exclude_genres", "anime", "from", "to", "language", "score_min", "score_max", "votes_min", "votes_max"}

// numberRange is a range whose ends may be missing.
type numberRange struct{ low, high *float64 }

func (r numberRange) holds(n float64) bool {
	return (r.low == nil || n >= *r.low) && (r.high == nil || n <= *r.high)
}

// titleFilter leaves out search results by what TMDB says about each.
type titleFilter struct {
	genres, withoutGenres []int64
	anyGenre              bool
	anime                 string
	from, to              string
	languages             []string
	score, votes          numberRange
}

// searchFilter reads a search's filters, nil when there are none. They are
// checked like the browse page's; genres differ between movies and shows, so
// filters need one kind.
func searchFilter(kind string, q url.Values) (*titleFilter, error) {
	picked := url.Values{}
	for _, name := range searchFilterNames {
		if raw := q.Get(name); raw != "" {
			picked.Set(name, raw)
		}
	}
	if len(picked) == 0 {
		return nil, nil
	}
	if kind == "" || browseFilters(kind, picked, url.Values{}) != nil {
		return nil, errInvalidSearchFilter
	}
	number := func(raw string) *float64 {
		n, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return nil
		}
		return &n
	}
	f := &titleFilter{genres: filterIDs(picked.Get("genres")), withoutGenres: filterIDs(picked.Get("exclude_genres")), anyGenre: picked.Get("genre_match") == "any", anime: picked.Get("anime"),
		from: picked.Get("from"), to: picked.Get("to"), score: numberRange{number(picked.Get("score_min")), number(picked.Get("score_max"))}, votes: numberRange{number(picked.Get("votes_min")), number(picked.Get("votes_max"))}}
	if raw := picked.Get("language"); raw != "" {
		f.languages = strings.Split(raw, ",")
	}
	return f, nil
}

// filterIDs reads IDs that were checked before.
func filterIDs(raw string) []int64 {
	ids := []int64{}
	for part := range strings.SplitSeq(raw, ",") {
		if id, err := strconv.ParseInt(part, 10, 64); err == nil {
			ids = append(ids, id)
		}
	}
	return ids
}

// keeps reports whether a title passes every filter. One without a date fails
// any date filter.
func (f *titleFilter) keeps(r tmdbSearchResult) bool {
	if f == nil {
		return true
	}
	has := func(genre int64) bool { return slices.Contains(r.GenreIDs, genre) }
	date := r.ReleaseDate
	if r.MediaType == "tv" {
		date = r.FirstAirDate
	}
	anime := has(animationGenre) && r.OriginalLanguage == animeLanguage
	switch {
	case f.anyGenre && len(f.genres) > 0 && !slices.ContainsFunc(f.genres, has):
		return false
	case !f.anyGenre && slices.ContainsFunc(f.genres, func(genre int64) bool { return !has(genre) }), slices.ContainsFunc(f.withoutGenres, has):
		return false
	case f.anime == "only" && !anime, f.anime == "hide" && anime:
		return false
	case (f.from != "" || f.to != "") && date == "", f.from != "" && date < f.from, f.to != "" && date > f.to:
		return false
	case len(f.languages) > 0 && !slices.Contains(f.languages, r.OriginalLanguage):
		return false
	}
	return f.score.holds(r.VoteAverage) && f.votes.holds(float64(r.VoteCount))
}

// searchFiltered searches TMDB from a page on for titles that pass the filter
// and returns the last page it read, from which the next search goes on.
func (a *App) searchFiltered(ctx context.Context, query, kind string, page int, filter *titleFilter) (titles []*discoverTitle, last, pages int, err error) {
	titles = []*discoverTitle{}
	for last = page; ; last++ {
		var found []*discoverTitle
		found, pages, err = a.searchTMDB(ctx, query, kind, last, filter)
		if err != nil {
			// What was found before the failure is still good.
			if len(titles) > 0 {
				return titles, last - 1, max(pages, last), nil
			}
			return nil, 0, 0, err
		}
		titles = append(titles, found...)
		if len(titles) >= filteredSearchEnough || last >= pages || pages > shortSearchPages && last-page+1 >= filteredSearchPages {
			return titles, last, pages, nil
		}
	}
}
