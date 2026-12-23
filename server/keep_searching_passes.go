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
// lists a page at a time; the upgrade pass reads the library (Radarr and
// Lidarr) or a window of series (Sonarr) and searches titles that already meet their
// cutoff. Every pass skips titles in their cooldown and titles already in
// the download queue.

// keepSearchingCandidate is one search to send: the key it is remembered by, a
// title for the run log, the command and, for a request, its ID. Released is
// when the title came out (zero when unknown); Items are the movies, episodes
// or albums the search covers, to compare with the download queue.
type keepSearchingCandidate struct {
	Key      string
	Title    string
	Command  map[string]any
	Request  int64
	Released time.Time
	Items    []int64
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
		Command: map[string]any{"name": "EpisodeSearch", "episodeIds": []int64{id}}, Items: []int64{id}, order: id}
}

func seasonCandidate(seriesTitle string, series int64, season int) keepSearchingCandidate {
	return keepSearchingCandidate{Key: fmt.Sprintf("s%d:%d", series, season), Title: arrLogTitle(fmt.Sprintf("%s S%02d", seriesTitle, season)),
		Command: map[string]any{"name": "SeasonSearch", "seriesId": series, "seasonNumber": season}}
}

func movieCandidate(title string, id int64) keepSearchingCandidate {
	return keepSearchingCandidate{Key: "m" + strconv.FormatInt(id, 10), Title: arrLogTitle(title),
		Command: map[string]any{"name": "MoviesSearch", "movieIds": []int64{id}}, Items: []int64{id}, order: id}
}

func albumCandidate(artist, title string, id int64) keepSearchingCandidate {
	return keepSearchingCandidate{Key: "a" + strconv.FormatInt(id, 10), Title: arrLogTitle(albumTitle(artist, title)),
		Command: map[string]any{"name": "AlbumSearch", "albumIds": []int64{id}}, Items: []int64{id}, order: id}
}

// artistCandidate searches all of an artist's monitored albums, for album.
func artistCandidate(artist *arrArtist, album int64) keepSearchingCandidate {
	return keepSearchingCandidate{Key: "r" + strconv.FormatInt(artist.ID, 10), Title: arrLogTitle(artist.Name),
		Command: map[string]any{"name": "ArtistSearch", "artistId": artist.ID}, Items: []int64{album}, order: album}
}

// albumTitle names an album with its artist; either may be unknown.
func albumTitle(artist, title string) string {
	if artist == "" || title == "" {
		return artist + title
	}
	return artist + " - " + title
}

// addCandidate appends c, or, for a season or artist already listed, adds
// c's episodes or albums to it.
func addCandidate(result []keepSearchingCandidate, c keepSearchingCandidate) []keepSearchingCandidate {
	if i := slices.IndexFunc(result, func(p keepSearchingCandidate) bool { return p.Key == c.Key }); i >= 0 {
		result[i].Items = append(result[i].Items, c.Items...)
		return result
	}
	return append(result, c)
}

// judgeWanted decides about one title on a Wanted list: when it came out
// (zero when unknown), whether the pass may search it, and, when it may not,
// whether that is because it isn't out yet. Only monitored titles count, and a
// title waits until its release is older than the grace period. Movies and
// episodes without a date wait too; many albums never get one, so those are
// searched.
func judgeWanted(kind, pass string, s keepSearchingSettings, r arrWantedRecord, now time.Time) (released time.Time, search, waiting bool) {
	tags, monitored := r.Tags, r.Monitored
	var dated bool
	switch kind {
	case "radarr":
		released, dated = arrParseTime(r.DigitalRelease)
		if physical, ok := arrParseTime(r.PhysicalRelease); ok && (!dated || physical.Before(released)) {
			released, dated = physical, true
		}
		if !dated {
			released, dated = arrParseTime(r.InCinemas)
		}
		if !r.IsAvailable {
			return released, false, true
		}
	case "lidarr":
		tags, monitored = r.Artist.Tags, r.Monitored && r.Artist.Monitored
		released, dated = arrParseTime(r.ReleaseDate)
	default:
		tags, monitored = r.Series.Tags, r.Monitored && r.Series.Monitored
		released, dated = arrParseTime(r.AirDateUTC)
	}
	if !monitored || !tagsAllowed(s, pass, tags) {
		return released, false, false
	}
	grace := time.Duration(s.PostReleaseGraceHrs) * time.Hour
	if !dated && kind != "lidarr" || dated && released.Add(grace).After(now) {
		return released, false, true
	}
	return released, true, false
}

// arrCandidates turns a wanted page into searches for the missing or cutoff
// pass: one per movie on Radarr, per episode or season on Sonarr (cutoff is
// always per episode) and per album or artist on Lidarr (cutoff is always per
// album). It also counts the titles left because they aren't out yet.
func arrCandidates(kind, pass string, s keepSearchingSettings, records []arrWantedRecord, now time.Time) (result []keepSearchingCandidate, unreleased int) {
	result = []keepSearchingCandidate{}
	for _, r := range records {
		released, search, waiting := judgeWanted(kind, pass, s, r, now)
		if waiting {
			unreleased++
		}
		if !search {
			continue
		}
		var c keepSearchingCandidate
		switch {
		case kind == "radarr":
			c = movieCandidate(r.Title, r.ID)
		case kind == "lidarr" && (pass == "cutoff" || s.LidarrSearchMode == "album"):
			c = albumCandidate(r.Artist.Name, r.Title, r.ID)
		case kind == "lidarr":
			c = artistCandidate(r.Artist, r.ID)
		case pass == "cutoff" || s.SonarrSearchMode == "episode":
			c = episodeCandidate(r.Series.Title, r.ID, r.SeasonNumber, r.EpisodeNumber)
		default:
			c = seasonCandidate(r.Series.Title, r.SeriesID, r.SeasonNumber)
			c.Items = []int64{r.ID}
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
	queued      map[int64]bool // movie, episode or album IDs
	queuedSkips int
	notes       []string
	// What the run saw, for the overview: each list's size (missing,
	// cutoff, upgrade) and the missing titles not out yet.
	seen       map[string]int
	unreleased int
	sawMissing bool // the whole missing list was read
	// upgradeSeen is which titles the upgrade pass looked at are in its
	// pool, by key; upgradeWhole is set when it looked at the whole library.
	upgradeSeen  map[string]bool
	upgradeWhole bool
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
			for _, id := range []int64{r.MovieID, r.EpisodeID, r.AlbumID} {
				if id > 0 {
					p.queued[id] = true
				}
			}
		}
	}
	if p.queueFailed {
		return false
	}
	return len(c.Items) > 0 && !slices.ContainsFunc(c.Items, func(id int64) bool { return !p.queued[id] })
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
	for i, number := range order {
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
			p.sawMissing = i+1 == pages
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
// that are monitored, have a file and meet their cutoff; on Lidarr monitored
// albums with every track that aren't on its cutoff list; on Sonarr the same
// as Radarr for episodes of the next window of monitored series, which moves
// on by the window every run.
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
				pool = append(pool, movieCandidate(m.Title, m.ID))
			}
		}
		return pool, nil
	}
	if p.job.Kind == "lidarr" {
		return p.albumUpgradePool(ctx)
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
			// Not in the pool unless found to be, below.
			for _, key := range []string{episodeCandidate("", e.ID, 0, 0).Key, seasonCandidate("", series.ID, e.SeasonNumber).Key} {
				p.upgradeSeen[key] = false
			}
			if !e.Monitored || !e.HasFile || e.EpisodeFile == nil || e.EpisodeFile.QualityCutoffNotMet == nil || *e.EpisodeFile.QualityCutoffNotMet {
				continue
			}
			c := episodeCandidate(series.Title, e.ID, e.SeasonNumber, e.EpisodeNumber)
			if s.UpgradeSonarrSearchMode == "season_context" {
				season := seasonCandidate(series.Title, series.ID, e.SeasonNumber)
				season.Items, season.order = c.Items, c.order
				c = season
			}
			pool = addCandidate(pool, c)
		}
	}
	return pool, nil
}

// albumUpgradePool is upgradePool on Lidarr. An album doesn't say whether it
// is below its cutoff, so both lists are read; without the cutoff list the
// pass fails rather than search albums the cutoff pass covers. Albums
// missing some tracks belong to the missing pass.
func (p *keepSearchingPass) albumUpgradePool(ctx context.Context) ([]keepSearchingCandidate, error) {
	s := p.job.Settings
	albums, err := p.client.albums(ctx)
	if err != nil {
		return nil, err
	}
	below, err := p.client.albumsBelowCutoff(ctx)
	if err != nil {
		return nil, err
	}
	pool := []keepSearchingCandidate{}
	artists := map[int64]int{} // artist ID → place in pool
	for _, album := range albums {
		complete := album.Statistics.Tracks > 0 && album.Statistics.TrackFiles >= album.Statistics.Tracks
		if !album.Monitored || !album.Artist.Monitored || !complete || below[album.ID] || !tagsAllowed(s, "upgrade", album.Artist.Tags) {
			continue
		}
		if s.UpgradeLidarrSearchMode == "album" {
			pool = append(pool, albumCandidate(album.Artist.Name, album.Title, album.ID))
			continue
		}
		if i, listed := artists[album.ArtistID]; listed {
			pool[i].Items = append(pool[i].Items, album.ID)
			continue
		}
		artists[album.ArtistID] = len(pool)
		pool = append(pool, artistCandidate(album.Artist, album.ID))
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
	seen := map[string]bool{}
	p.upgradeSeen = seen
	pool, err := p.upgradePool(ctx, offsets)
	if err != nil {
		p.upgradeSeen = nil
		return picked, err
	}
	for _, c := range pool {
		seen[c.Key] = true
	}
	p.upgradeWhole = p.job.Kind != "sonarr"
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
