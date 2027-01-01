package main

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A genre's page is a few rows of its titles: what is trending, what is new
// and good, a few smaller styles and the best of all time. It is one answer,
// so opening a genre counts once against the caller's limit.

const (
	genreRowMax = 20
	// genreTrendingPages is how much of TMDB's trending list is looked
	// through; the list can't be asked for one genre.
	genreTrendingPages = 10
	genreNewScore      = "6.5"
)

// genreVotes are the fewest votes a title of each kind needs, so that a few
// votes don't decide what is good. Shows get far fewer than movies.
var genreVotes = map[string]struct{ fresh, style, top, topRare string }{
	"movie": {"50", "200", "1000", "200"},
	"tv":    {"20", "30", "500", "100"},
}

type genreRow struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Browse is the query that lists everything in the row, nil for trending.
	Browse  map[string]string `json:"browse"`
	Results []*discoverTitle  `json:"results"`
}

// readGenre reads the genre in the path: one TMDB has for the kind, or anime.
func (a *App) readGenre(ctx context.Context, kind, raw string) (browseChoice, bool, error) {
	body, err := a.tmdb.get(ctx, "/genre/"+kind+"/list", url.Values{"language": {tmdbLanguage}}, browseLookupTTL)
	if err != nil {
		return browseChoice{}, false, err
	}
	genres, err := readChoices(body, "genres", 40)
	if err != nil {
		return browseChoice{}, false, err
	}
	genres = append(genres, browseChoice{ID: animeKeyword, Name: "Anime"})
	i := slices.IndexFunc(genres, func(g browseChoice) bool { return strconv.FormatInt(g.ID, 10) == raw })
	if i < 0 {
		return browseChoice{}, false, nil
	}
	return genres[i], true, nil
}

// genreFilters is the browse query for a genre's titles, with more added.
func genreFilters(genre int64, more url.Values) url.Values {
	q := url.Values{}
	maps.Copy(q, more)
	if genre == animeKeyword {
		q.Set("anime", "only")
		return q
	}
	ids := strconv.FormatInt(genre, 10)
	if others := q.Get("genres"); others != "" {
		ids += "," + others
	}
	q.Set("genres", ids)
	return q
}

// genreRows are the rows of a genre's page that TMDB can list, in order.
func genreRows(kind string, genre int64, today time.Time) []genreRow {
	votes := genreVotes[kind]
	row := func(id, title string, more url.Values) genreRow {
		r := genreRow{ID: id, Title: title, Browse: map[string]string{}}
		filters := genreFilters(genre, more)
		for name := range filters {
			r.Browse[name] = filters.Get(name)
		}
		return r
	}
	rows := []genreRow{row("best-new", "Best new", url.Values{"from": {today.AddDate(-1, 0, 0).Format(time.DateOnly)}, "to": {today.Format(time.DateOnly)}, "score_min": {genreNewScore}, "votes_min": {votes.fresh}})}
	for _, style := range genreStyles[kind][genre] {
		more := url.Values{"votes_min": {votes.style}}
		if style.keyword != 0 {
			more.Set("keywords", strconv.FormatInt(style.keyword, 10))
		} else {
			more.Set("genres", strconv.FormatInt(style.genre, 10))
		}
		rows = append(rows, row(strings.ReplaceAll(strings.ToLower(style.title), " ", "-"), style.title, more))
	}
	top := votes.top
	if slices.Contains(rareGenres[kind], genre) {
		top = votes.topRare
	}
	return append(rows, row("top-rated", "Top rated", url.Values{"sort": {"rating-desc"}, "votes_min": {top}}))
}

// genreTrending picks a genre's titles from the top of TMDB's trending list.
// Pages that can't be read are left out unless none can.
func (a *App) genreTrending(ctx context.Context, kind string, genre int64) ([]*discoverTitle, error) {
	filter, err := searchFilter(kind, genreFilters(genre, nil))
	if err != nil {
		return nil, err
	}
	pages, failures := make([][]*discoverTitle, genreTrendingPages), make([]error, genreTrendingPages)
	var wg sync.WaitGroup
	for i := range pages {
		wg.Go(func() {
			body, err := a.tmdb.get(ctx, "/trending/"+kind+"/week", url.Values{"page": {strconv.Itoa(i + 1)}, "language": {tmdbLanguage}}, discoverListTTL)
			if err == nil {
				pages[i], _, err = filteredTitles(body, kind, filter)
			}
			failures[i] = err
		})
	}
	wg.Wait()
	if !slices.Contains(failures, nil) {
		return nil, failures[0]
	}
	return slices.Concat(pages...), nil
}

// genrePage reads every row at once. A row that can't be read is left out
// unless none can.
func (a *App) genrePage(ctx context.Context, kind string, genre int64, today time.Time) ([]genreRow, error) {
	rows := append([]genreRow{{ID: "trending", Title: "Trending"}}, genreRows(kind, genre, today)...)
	failures := make([]error, len(rows))
	var wg sync.WaitGroup
	for i := range rows {
		wg.Go(func() {
			if rows[i].Browse == nil {
				rows[i].Results, failures[i] = a.genreTrending(ctx, kind, genre)
				return
			}
			asked := url.Values{}
			for name, value := range rows[i].Browse {
				asked.Set(name, value)
			}
			query, err := browseQuery(kind, asked)
			if err == nil {
				var body []byte
				if body, err = a.tmdb.get(ctx, "/discover/"+kind, query, discoverListTTL); err == nil {
					rows[i].Results, _, err = tmdbTitles(body, kind)
				}
			}
			failures[i] = err
		})
	}
	wg.Wait()
	if !slices.Contains(failures, nil) {
		return nil, failures[0]
	}
	return rows, nil
}

// unrepeated leaves each title only in the first row that has it, except in
// the best of all time, a ranking that would have gaps. Every title is one
// pointer wherever it is, and the distinct ones are returned.
func unrepeated(rows []genreRow) []*discoverTitle {
	known, all := map[int64]*discoverTitle{}, []*discoverTitle{}
	for i := range rows {
		here := map[int64]bool{}
		kept := []*discoverTitle{}
		for _, t := range rows[i].Results {
			first := known[t.TMDBID]
			if here[t.TMDBID] || first != nil && rows[i].ID != "top-rated" || len(kept) == genreRowMax {
				continue
			}
			if first == nil {
				first = t
				known[t.TMDBID] = t
				all = append(all, t)
			}
			here[t.TMDBID] = true
			kept = append(kept, first)
		}
		rows[i].Results = kept
	}
	return all
}

// discoverGenre serves GET /api/discover/genres/{kind}/{genre}.
func (a *App) discoverGenre(w http.ResponseWriter, r *http.Request) {
	actor, session, ok := a.discoverPrincipal(w, r)
	if !ok {
		return
	}
	kind, ok := browseKind(w, r)
	if !ok {
		return
	}
	var rows []genreRow
	genre, known, err := a.readGenre(r.Context(), kind, r.PathValue("genre"))
	if err == nil && known {
		rows, err = a.genrePage(r.Context(), kind, genre.ID, time.Now().UTC())
	}
	switch {
	case errors.Is(err, errTMDBOff):
		fail(w, 503, "TMDB_UNAVAILABLE", "Genres need TMDB, which isn't set up")
		return
	case err != nil:
		fail(w, 503, "TMDB_UNAVAILABLE", "TMDB can't be reached right now")
		return
	case !known:
		fail(w, 404, "GENRE_NOT_FOUND", "No such genre")
		return
	}
	if err := a.fillAvailability(r.Context(), actor, session, unrepeated(rows)); err != nil {
		domainError(w, err)
		return
	}
	shown := []genreRow{}
	for _, row := range rows {
		if row.Results = visibleTitles(actor, row.Results); len(row.Results) > 0 {
			shown = append(shown, row)
		}
	}
	respond(w, 200, map[string]any{"genre": genre, "rows": shown})
}
