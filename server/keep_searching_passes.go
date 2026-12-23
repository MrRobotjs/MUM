package main

import (
	"cmp"
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"time"
)

// The three Keep searching passes. Missing and cutoff read the app's Wanted
// lists a page at a time; the upgrade pass reads the library (Radarr) or a
// window of series (Sonarr) and searches titles that already meet their
// cutoff. Every pass skips titles in their cooldown and titles already in
// the download queue.

// keepSearchingCandidate is one search to send: the key it is remembered by, a
// title for the run log, the command and, for a request, its ID. Released is
// when the title came out (zero when unknown); Movie and Episodes are what the
// search covers, to compare with the download queue.
type keepSearchingCandidate struct {
	Key      string
	Title    string
	Command  map[string]any
	Request  int64
	Released time.Time
	Movie    int64
	Episodes []int64
	order    int64 // sort key for chronological upgrades
}

// keepSearchingOffsets are where chronological order carries on: the next
// Wanted page of each list, and the upgrade pass's place in its pool and in
// the series list.
type keepSearchingOffsets struct {
	MissingPage, CutoffPage, UpgradeItem, UpgradeSeries int
}

// arrLogTitle shortens a title for the run log.
func arrLogTitle(title string) string {
	if runes := []rune(title); len(runes) > 120 {
		return string(runes[:120])
	}
	return title
}

func arrParseTime(value *string) (time.Time, bool) {
	if value == nil || *value == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, *value)
	return t, err == nil
}

// passExclude is the tags a pass leaves out: the shared exclude plus its own.
func passExclude(s keepSearchingSettings, pass string) []int64 {
	own := map[string][]int64{"missing": s.TagFilterMissingExclude, "cutoff": s.TagFilterCutoffExclude, "upgrade": s.TagFilterUpgradeExclude}[pass]
	return slices.Concat(s.TagFilterExclude, own)
}

// tagsAllowed applies Include (blank means every title) and the pass's
// exclude list.
func tagsAllowed(s keepSearchingSettings, pass string, tags []int64) bool {
	tagged := func(filter []int64) bool {
		return slices.ContainsFunc(tags, func(t int64) bool { return slices.Contains(filter, t) })
	}
	return !tagged(passExclude(s, pass)) && (len(s.TagFilterInclude) == 0 || tagged(s.TagFilterInclude))
}

func episodeCandidate(seriesTitle string, id int64, season, number int) keepSearchingCandidate {
	return keepSearchingCandidate{Key: "e" + strconv.FormatInt(id, 10), Title: arrLogTitle(fmt.Sprintf("%s S%02dE%02d", seriesTitle, season, number)),
		Command: map[string]any{"name": "EpisodeSearch", "episodeIds": []int64{id}}, Episodes: []int64{id}, order: id}
}

func seasonCandidate(seriesTitle string, series int64, season int) keepSearchingCandidate {
	return keepSearchingCandidate{Key: fmt.Sprintf("s%d:%d", series, season), Title: arrLogTitle(fmt.Sprintf("%s S%02d", seriesTitle, season)),
		Command: map[string]any{"name": "SeasonSearch", "seriesId": series, "seasonNumber": season}}
}

// addCandidate appends c, or, for a season already listed, adds c's
// episodes to it.
func addCandidate(result []keepSearchingCandidate, c keepSearchingCandidate) []keepSearchingCandidate {
	if i := slices.IndexFunc(result, func(p keepSearchingCandidate) bool { return p.Key == c.Key }); i >= 0 {
		result[i].Episodes = append(result[i].Episodes, c.Episodes...)
		return result
	}
	return append(result, c)
}

// arrCandidates filters a wanted page by the settings and turns it into
// searches for the missing or cutoff pass: one per movie on Radarr, and per
// episode or season on Sonarr (cutoff is always per episode). Only monitored
// titles count, and a title is left until its release is older than the
// grace period (titles without a date are left). It also counts the titles
// left because they aren't out yet.
func arrCandidates(kind, pass string, s keepSearchingSettings, records []arrWantedRecord, now time.Time) (result []keepSearchingCandidate, unreleased int) {
	result = []keepSearchingCandidate{}
	grace := time.Duration(s.PostReleaseGraceHrs) * time.Hour
	for _, r := range records {
		tags, monitored := r.Tags, r.Monitored
		var released time.Time
		var dated bool
		if kind == "radarr" {
			released, dated = arrParseTime(r.DigitalRelease)
			if physical, ok := arrParseTime(r.PhysicalRelease); ok && (!dated || physical.Before(released)) {
				released, dated = physical, true
			}
			if !dated {
				released, dated = arrParseTime(r.InCinemas)
			}
			if !r.IsAvailable {
				unreleased++
				continue
			}
		} else {
			tags, monitored = r.Series.Tags, r.Monitored && r.Series.Monitored
			released, dated = arrParseTime(r.AirDateUTC)
		}
		if !monitored || !tagsAllowed(s, pass, tags) {
			continue
		}
		if !dated || released.Add(grace).After(now) {
			unreleased++
			continue
		}
		var c keepSearchingCandidate
		switch {
		case kind == "radarr":
			c = keepSearchingCandidate{Key: "m" + strconv.FormatInt(r.ID, 10), Title: arrLogTitle(r.Title), Command: map[string]any{"name": "MoviesSearch", "movieIds": []int64{r.ID}}, Movie: r.ID}
		case pass == "cutoff" || s.SonarrSearchMode == "episode":
			c = episodeCandidate(r.Series.Title, r.ID, r.SeasonNumber, r.EpisodeNumber)
		default:
			c = seasonCandidate(r.Series.Title, r.SeriesID, r.SeasonNumber)
			c.Episodes = []int64{r.ID}
		}
		c.Released = released
		result = addCandidate(result, c)
	}
	return result, unreleased
}

// keepSearchingPass is one run's remote work: the client, the claimed job,
// the download queue (read once, when something is first about to be
// searched) and notes for the run log.
type keepSearchingPass struct {
	client      *arrClient
	job         *keepSearchingJob
	now         time.Time
	queueRead   bool
	queueFailed bool
	queued      map[int64]bool // movie IDs (Radarr) or episode IDs (Sonarr)
	queuedSkips int
	notes       []string
	// What the run saw, for the overview: each list's size (missing,
	// cutoff, upgrade) and the missing titles not out yet.
	seen       map[string]int
	unreleased int
	sawMissing bool
}

func (p *keepSearchingPass) note(text string) {
	if !slices.Contains(p.notes, text) {
		p.notes = append(p.notes, text)
	}
}

// inQueue reports whether everything the search covers is already in the
// download queue. An unreadable queue counts nothing as queued.
func (p *keepSearchingPass) inQueue(ctx context.Context, c keepSearchingCandidate) bool {
	if !p.queueRead {
		p.queueRead = true
		records, _, err := p.client.queue(ctx)
		if err != nil {
			p.queueFailed = true
			p.note("download queue check (fetch failed)")
		}
		p.queued = map[int64]bool{}
		for _, r := range records {
			if p.job.Kind == "radarr" {
				p.queued[r.MovieID] = true
			} else if r.EpisodeID > 0 {
				p.queued[r.EpisodeID] = true
			}
		}
	}
	if p.queueFailed {
		return false
	}
	if p.job.Kind == "radarr" {
		return c.Movie > 0 && p.queued[c.Movie]
	}
	return len(c.Episodes) > 0 && !slices.ContainsFunc(c.Episodes, func(id int64) bool { return !p.queued[id] })
}

// take reports whether c can be searched now; a queued title is skipped and
// counted.
func (p *keepSearchingPass) take(ctx context.Context, pass string, c keepSearchingCandidate, picked []keepSearchingCandidate) bool {
	if p.job.resting(pass, c, p.now) || slices.ContainsFunc(picked, func(q keepSearchingCandidate) bool { return q.Key == c.Key }) {
		return false
	}
	if p.inQueue(ctx, c) {
		p.queuedSkips++
		return false
	}
	return true
}

// wantedPages is how many pages one pass reads at most in a run.
const wantedPages = 3

// pickWanted returns up to want searches from a Wanted list. Random order
// reads random pages and shuffles each; chronological order reads oldest
// first from the stored page and returns the page to carry on from.
func (p *keepSearchingPass) pickWanted(ctx context.Context, list string, want, offset int) ([]keepSearchingCandidate, int, error) {
	picked := []keepSearchingCandidate{}
	if want <= 0 {
		return picked, offset, nil
	}
	chronological := p.job.Settings.SearchOrder == "chronological"
	start := 1
	if chronological {
		start = max(offset, 1)
	}
	first, err := p.client.wanted(ctx, list, start, true, chronological)
	if err != nil {
		return nil, offset, err
	}
	pages := max((first.TotalRecords+arrWantedPageSize-1)/arrWantedPageSize, 1)
	p.seen[list] = first.TotalRecords
	order := []int{}
	if chronological {
		if start > pages {
			start = 1
			if first, err = p.client.wanted(ctx, list, 1, true, true); err != nil {
				return nil, offset, err
			}
		}
		for i := range min(wantedPages, pages) {
			order = append(order, (start-1+i)%pages+1)
		}
	} else {
		for _, index := range rand.Perm(pages)[:min(wantedPages, pages)] {
			order = append(order, index+1)
		}
	}
	next := offset
	for _, number := range order {
		page := first
		if number != start {
			if page, err = p.client.wanted(ctx, list, number, true, chronological); err != nil {
				return nil, offset, err
			}
		}
		records := page.Records
		if !chronological {
			records = slices.Clone(records)
			rand.Shuffle(len(records), func(i, j int) { records[i], records[j] = records[j], records[i] })
		}
		candidates, unreleased := arrCandidates(p.job.Kind, list, p.job.Settings, records, p.now)
		if list == "missing" {
			p.unreleased += unreleased
			p.sawMissing = true
		}
		for _, c := range candidates {
			if len(picked) == want {
				break
			}
			if p.take(ctx, list, c, picked) {
				picked = append(picked, c)
			}
		}
		if len(picked) == want {
			// The page may hold more, so the next run starts on it again.
			return picked, number, nil
		}
		next = number%pages + 1
	}
	if !chronological {
		next = offset
	}
	return picked, next, nil
}

// upgradePool lists the titles the upgrade pass may search: Radarr movies
// that are monitored, have a file and meet their cutoff; on Sonarr the same
// for episodes of the next window of monitored series, which moves on by
// the window every run.
func (p *keepSearchingPass) upgradePool(ctx context.Context, offsets *keepSearchingOffsets) ([]keepSearchingCandidate, error) {
	s := p.job.Settings
	pool := []keepSearchingCandidate{}
	if p.job.Kind == "radarr" {
		movies, err := p.client.library(ctx)
		if err != nil {
			return nil, err
		}
		for _, m := range movies {
			if m.Monitored && m.HasFile && m.MovieFile != nil && m.MovieFile.QualityCutoffNotMet != nil && !*m.MovieFile.QualityCutoffNotMet && tagsAllowed(s, "upgrade", m.Tags) {
				pool = append(pool, keepSearchingCandidate{Key: "m" + strconv.FormatInt(m.ID, 10), Title: arrLogTitle(m.Title), Movie: m.ID, order: m.ID,
					Command: map[string]any{"name": "MoviesSearch", "movieIds": []int64{m.ID}}})
			}
		}
		return pool, nil
	}
	all, err := p.client.allSeries(ctx)
	if err != nil {
		return nil, err
	}
	monitored := slices.DeleteFunc(all, func(series arrSeries) bool { return !series.Monitored })
	slices.SortFunc(monitored, func(a, b arrSeries) int { return cmp.Compare(a.ID, b.ID) })
	window := max(s.UpgradeSeriesWindowSize, 1)
	offsets.UpgradeSeries += window
	if len(monitored) == 0 {
		return pool, nil
	}
	start := (offsets.UpgradeSeries - window) % len(monitored)
	for i := range min(window, len(monitored)) {
		series := monitored[(start+i)%len(monitored)]
		if !tagsAllowed(s, "upgrade", series.Tags) {
			continue
		}
		episodes, err := p.client.episodes(ctx, series.ID)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			// One series that can't be read doesn't hold up the rest.
			p.note("episode list check (fetch failed)")
			continue
		}
		for _, e := range episodes {
			if !e.Monitored || !e.HasFile || e.EpisodeFile == nil || e.EpisodeFile.QualityCutoffNotMet == nil || *e.EpisodeFile.QualityCutoffNotMet {
				continue
			}
			c := episodeCandidate(series.Title, e.ID, e.SeasonNumber, e.EpisodeNumber)
			if s.UpgradeSonarrSearchMode == "season_context" {
				season := seasonCandidate(series.Title, series.ID, e.SeasonNumber)
				season.Episodes, season.order = c.Episodes, c.order
				c = season
			}
			pool = addCandidate(pool, c)
		}
	}
	return pool, nil
}

// pickUpgrades returns up to want upgrade searches. Random order shuffles
// the pool; chronological order goes by ID from the stored place and moves
// it on by what was looked at.
func (p *keepSearchingPass) pickUpgrades(ctx context.Context, want int, offsets *keepSearchingOffsets) ([]keepSearchingCandidate, error) {
	picked := []keepSearchingCandidate{}
	if want <= 0 {
		return picked, nil
	}
	pool, err := p.upgradePool(ctx, offsets)
	if err != nil {
		return picked, err
	}
	p.seen["upgrade"] = len(pool)
	if len(pool) == 0 {
		return picked, nil
	}
	start := 0
	if p.job.Settings.SearchOrder == "chronological" {
		slices.SortFunc(pool, func(a, b keepSearchingCandidate) int { return cmp.Compare(a.order, b.order) })
		start = offsets.UpgradeItem % len(pool)
		pool = slices.Concat(pool[start:], pool[:start])
	} else {
		rand.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	}
	scanned := 0
	for _, c := range pool {
		if len(picked) == want {
			break
		}
		scanned++
		if p.take(ctx, "upgrade", c, picked) {
			picked = append(picked, c)
		}
	}
	if p.job.Settings.SearchOrder == "chronological" {
		offsets.UpgradeItem = start + scanned
	}
	return picked, nil
}
