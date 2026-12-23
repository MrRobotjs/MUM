package main

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// stuckRelease is what a release name says about the movie or episode it
// holds. Name is empty when the name can't be read.
type stuckRelease struct {
	Name            string
	Year            int
	TV              bool
	Season, Episode int
}

var (
	// stuckReleaseTag starts the technical part of a release name.
	stuckReleaseTag     = regexp.MustCompile(`(?i)\b(?:\d{3,4}p|4k|uhd|web(?:[ -]?dl|rip)?|blu[- ]?ray|bdrip|brrip|hdtv|dvdrip|remux|hdr|x26[45]|h ?26[45])\b`)
	stuckReleaseEpisode = regexp.MustCompile(`(?i)^(.+?) S(\d{1,2})(?:E(\d{1,3}))?\b`)
	stuckReleaseYear    = regexp.MustCompile(`\b(?:19|20)\d{2}\b`)
	stuckReleaseEndYear = regexp.MustCompile(`^(.+) ((?:19|20)\d{2})$`)
	stuckReleaseSpaces  = regexp.MustCompile(`[._\s]+`)
	// stuckReleaseSeason is a season written out: "Show Season 2 Complete",
	// "Show / Season: 3 / Episodes: 1-6".
	stuckReleaseSeason = regexp.MustCompile(`(?i)^(.+?)[\s/:|-]+Season:? ?(\d{1,2})\b`)
)

// stuckReleaseEnd is what a title may trail before its year or season:
// separators and an opened bracket.
const stuckReleaseEnd = " /:|([-"

// stuckReleaseGuess reads a release name: the title with its year, or the
// show with its season and episode, the season also written out ("Season 3").
// A show's name may end with its year ("Silo 2023"), which is kept apart.
func stuckReleaseGuess(title string) stuckRelease {
	text := strings.TrimSpace(stuckReleaseSpaces.ReplaceAllString(title, " "))
	if m := stuckReleaseEpisode.FindStringSubmatch(text); m != nil {
		r := stuckRelease{Name: m[1], TV: true}
		r.Season, _ = strconv.Atoi(m[2])
		r.Episode, _ = strconv.Atoi(m[3])
		if y := stuckReleaseEndYear.FindStringSubmatch(r.Name); y != nil {
			r.Name = y[1]
			r.Year, _ = strconv.Atoi(y[2])
		}
		return r
	}
	if m := stuckReleaseSeason.FindStringSubmatch(text); m != nil {
		if name := strings.TrimRight(m[1], stuckReleaseEnd); name != "" {
			r := stuckRelease{Name: name, TV: true}
			r.Season, _ = strconv.Atoi(m[2])
			return r
		}
	}
	head := text
	if tag := stuckReleaseTag.FindStringIndex(text); tag != nil {
		head = text[:tag[0]]
	}
	// The last year with a title before it: "Blade Runner 2049 2017" is from 2017.
	var year []int
	for _, m := range stuckReleaseYear.FindAllStringIndex(head, -1) {
		if m[0] > 0 {
			year = m
		}
	}
	if year == nil {
		return stuckRelease{}
	}
	r := stuckRelease{Name: strings.TrimRight(text[:year[0]], stuckReleaseEnd)}
	r.Year, _ = strconv.Atoi(text[year[0]:year[1]])
	return r
}

// stuckLookupTTL is how long a TMDB match for a release name is kept.
const stuckLookupTTL = 24 * time.Hour

// stuckLookupBudget bounds the TMDB matching one list request waits for;
// searches still running then finish into the cache for the next request.
const stuckLookupBudget = 4 * time.Second

// stuckTMDBMatch finds the movie or show a release name is for on TMDB: its
// name, the year or episode, and its poster. ok is false when the name can't
// be read, TMDB is off or busy, or nothing matches.
func (a *App) stuckTMDBMatch(ctx context.Context, title string) (stuckMedia, bool) {
	r := stuckReleaseGuess(title)
	if r.Name == "" {
		return stuckMedia{}, false
	}
	path, kind := "/search/movie", "movie"
	query := url.Values{"query": {r.Name}, "include_adult": {"false"}, "language": {tmdbLanguage}, "page": {"1"}}
	if r.TV {
		path, kind = "/search/tv", "tv"
		if r.Year > 0 {
			query.Set("first_air_date_year", strconv.Itoa(r.Year))
		}
	} else {
		query.Set("year", strconv.Itoa(r.Year))
	}
	body, err := a.tmdb.get(ctx, path, query, stuckLookupTTL)
	if err != nil {
		return stuckMedia{}, false
	}
	titles, _, err := tmdbTitles(body, kind)
	if err != nil || len(titles) == 0 {
		return stuckMedia{}, false
	}
	t := titles[0]
	m := stuckMedia{Name: t.Title, Poster: t.poster}
	switch {
	case r.TV && r.Episode > 0:
		m.Detail = fmt.Sprintf("S%02dE%02d", r.Season, r.Episode)
	case r.TV:
		m.Detail = fmt.Sprintf("S%02d", r.Season)
	case t.Year != nil:
		m.Detail = strconv.Itoa(*t.Year)
	default:
		m.Detail = strconv.Itoa(r.Year)
	}
	return m, true
}

// matchStuckTitles fills in, from TMDB, the downloads and removals Radarr
// or Sonarr didn't describe. TMDB has no music, so Lidarr's keep their
// release names. It runs outside any transaction and stops waiting after
// stuckLookupBudget.
func (a *App) matchStuckTitles(ctx context.Context, views []stuckView) {
	ctx, cancel := context.WithTimeout(ctx, stuckLookupBudget)
	defer cancel()
	match := func(title string, into *stuckTitleView) {
		if into.Name != "" || ctx.Err() != nil {
			return
		}
		if m, ok := a.stuckTMDBMatch(ctx, title); ok {
			into.Name, into.Detail, into.poster = m.Name, m.Detail, m.Poster
		}
	}
	for i := range views {
		if views[i].kind == "lidarr" {
			continue
		}
		for j := range views[i].Items {
			match(views[i].Items[j].Title, &views[i].Items[j].stuckTitleView)
		}
		for j := range views[i].Removals {
			match(views[i].Removals[j].Title, &views[i].Removals[j].stuckTitleView)
		}
	}
}
