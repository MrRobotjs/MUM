package main

import (
	"cmp"
	"context"
	"math/rand/v2"
	"slices"
	"time"

	"app/server/arrapps/arrapp"
)

// The three Keep searching passes. Missing and cutoff read the app's Wanted
// lists a page at a time; the upgrade pass reads the library (Radarr and
// Lidarr) or a window of series (Sonarr) and searches titles that already meet their
// cutoff. Every pass skips titles in their cooldown and titles already in
// the download queue.

// keepSearchingCandidate is one search to send and, for a request, its ID.
// Released is when the title came out (zero when unknown).
type keepSearchingCandidate struct {
	arrapp.Search
	Request  int64
	Released time.Time
}

// keepSearchingOffsets are where chronological order carries on: the next
// Wanted page of each list, and the upgrade pass's place in its pool and in
// the series list.
type keepSearchingOffsets struct {
	MissingPage, CutoffPage, UpgradeItem, UpgradeSeries int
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

// together reports whether a pass searches a title with the rest of its
// season or artist. Cutoff searches are always for the title alone, and so is
// every search for a movie.
func (s keepSearchingSettings) together(kind, pass string) bool {
	switch {
	case kind == "sonarr" && pass == "missing":
		return s.SonarrSearchMode != "episode"
	case kind == "sonarr" && pass == "upgrade":
		return s.UpgradeSonarrSearchMode == "season_context"
	case kind == "lidarr" && pass == "missing":
		return s.LidarrSearchMode != "album"
	case kind == "lidarr" && pass == "upgrade":
		return s.UpgradeLidarrSearchMode != "album"
	}
	return false
}

// candidateList collects searches. A season or artist is listed once, for all
// of its episodes or albums.
type candidateList struct {
	items []keepSearchingCandidate
	place map[string]int // key → place in items
}

func newCandidateList() *candidateList {
	return &candidateList{items: []keepSearchingCandidate{}, place: map[string]int{}}
}

// add lists a title's search, alone or with the rest of its season or artist.
func (l *candidateList) add(t arrapp.Title, together bool, released time.Time) {
	search := t.Alone
	if together {
		search = t.Together
	}
	if i, listed := l.place[search.Key]; listed {
		l.items[i].Items = append(l.items[i].Items, search.Items...)
		return
	}
	l.place[search.Key] = len(l.items)
	l.items = append(l.items, keepSearchingCandidate{Search: search, Released: released})
}

// judgeWanted decides about one title on a Wanted list: whether the pass may
// search it and, when it may not, whether that is because it isn't out yet.
// Only monitored titles count, and a title waits until its release is older
// than the grace period. One without a date waits too, unless its kind often
// has none.
func judgeWanted(pass string, s keepSearchingSettings, t arrapp.Title, now time.Time) (search, waiting bool) {
	if t.Unavailable {
		return false, true
	}
	if !t.Monitored || !tagsAllowed(s, pass, t.Tags) {
		return false, false
	}
	grace := time.Duration(s.PostReleaseGraceHrs) * time.Hour
	if !t.Dated && !t.DateOptional || t.Dated && t.Released.Add(grace).After(now) {
		return false, true
	}
	return true, false
}

// wantedCandidates turns a Wanted page into searches for the missing or
// cutoff pass. It also counts the titles left because they aren't out yet.
func wantedCandidates(kind, pass string, s keepSearchingSettings, titles []arrapp.Title, now time.Time) (result []keepSearchingCandidate, unreleased int) {
	list, together := newCandidateList(), s.together(kind, pass)
	for _, t := range titles {
		search, waiting := judgeWanted(pass, s, t, now)
		if waiting {
			unreleased++
		}
		if search {
			list.add(t, together, t.Released)
		}
	}
	return list.items, unreleased
}

// keepSearchingPass is one run's remote work: the client, the claimed job,
// the download queue (read once, when something is first about to be
// searched) and notes for the run log.
type keepSearchingPass struct {
	client      arrClient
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
		records, _, err := p.client.Queue(ctx)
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
	first, err := p.client.Wanted(ctx, list, start, chronological)
	if err != nil {
		return nil, offset, err
	}
	pages := max((first.Total+arrapp.WantedPageSize-1)/arrapp.WantedPageSize, 1)
	p.seen[list] = first.Total
	order := []int{}
	if chronological {
		if start > pages {
			start = 1
			if first, err = p.client.Wanted(ctx, list, 1, true); err != nil {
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
			if page, err = p.client.Wanted(ctx, list, number, chronological); err != nil {
				return nil, offset, err
			}
		}
		titles := page.Titles
		if !chronological {
			titles = slices.Clone(titles)
			rand.Shuffle(len(titles), func(i, j int) { titles[i], titles[j] = titles[j], titles[i] })
		}
		candidates, unreleased := wantedCandidates(p.job.Kind, list, p.job.Settings, titles, p.now)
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

// upgradePool lists the titles the upgrade pass may search: those that are
// monitored, have every file and meet their cutoff. Sonarr is read a window of
// monitored series at a time, which moves on by the window every run; other
// apps' libraries are read whole.
func (p *keepSearchingPass) upgradePool(ctx context.Context, offsets *keepSearchingOffsets) ([]keepSearchingCandidate, error) {
	s := p.job.Settings
	pool, together := newCandidateList(), s.together(p.job.Kind, "upgrade")
	if app, ok := p.client.(libraryUpgrades); ok {
		titles, err := app.Upgrades(ctx)
		if err != nil {
			return nil, err
		}
		for _, t := range titles {
			if tagsAllowed(s, "upgrade", t.Tags) {
				pool.add(t, together, time.Time{})
			}
		}
		return pool.items, nil
	}
	app, ok := p.client.(seriesUpgrades)
	if !ok {
		return pool.items, nil
	}
	monitored, err := app.MonitoredSeries(ctx)
	if err != nil {
		return nil, err
	}
	window := max(s.UpgradeSeriesWindowSize, 1)
	offsets.UpgradeSeries += window
	if len(monitored) == 0 {
		return pool.items, nil
	}
	start := (offsets.UpgradeSeries - window) % len(monitored)
	for i := range min(window, len(monitored)) {
		series := monitored[(start+i)%len(monitored)]
		if !tagsAllowed(s, "upgrade", series.Tags) {
			continue
		}
		episodes, err := app.Episodes(ctx, series)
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
			p.upgradeSeen[e.Alone.Key], p.upgradeSeen[e.Together.Key] = false, false
			if e.Upgradable {
				pool.add(e, together, time.Time{})
			}
		}
	}
	return pool.items, nil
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
	_, p.upgradeWhole = p.client.(libraryUpgrades)
	p.seen["upgrade"] = len(pool)
	if len(pool) == 0 {
		return picked, nil
	}
	start := 0
	if p.job.Settings.SearchOrder == "chronological" {
		slices.SortFunc(pool, func(a, b keepSearchingCandidate) int { return cmp.Compare(a.Order, b.Order) })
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
