package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"app/server/arrapps/arrapp"
	"app/server/seerr"
)

// What an import from Seerr would add. People are matched by the Plex,
// Jellyfin or Emby account they sign in to Seerr with, never by name. Each
// request gets the status it has in MUM's own terms: available when a library
// holds it, followed in the Arr app that has it, or failed, so it can be sent
// from the Requests page, when none has.

const seerrTitleReaders = 4

// seerrTitleWait is the pause before a title TMDB was too busy for is asked
// for again (tests shorten it).
var seerrTitleWait = 2 * time.Second

var errSeerrTitles = errors.New("titles could not be looked up")

type seerrRequest struct {
	key, by, decidedBy string
	request            seerr.Request
	title              requestTitle
	status, code       string // as MUM stores them
	app, remote        int64  // the Arr app that has it
	ready              bool   // and its files
}

type seerrIssue struct {
	key, by string
	issue   seerr.Issue
	title   requestTitle
}

type seerrBlocked struct {
	by      string
	blocked seerr.Blocked
	title   requestTitle
}

type seerrPlan struct {
	requests []seerrRequest
	issues   []seerrIssue
	blocked  []seerrBlocked
	accounts map[int64]string // Seerr's user IDs to MUM accounts
}

type seerrSkippedPerson struct {
	Name     string `json:"name"`
	Reason   string `json:"reason"`
	Requests int    `json:"requests"`
	Issues   int    `json:"issues"`
}

type seerrRequestCounts struct {
	Found     int `json:"found"`
	New       int `json:"new"`
	Already   int `json:"already"`
	Unlisted  int `json:"unlisted"`
	Available int `json:"available"`
	Approved  int `json:"approved"`
	Pending   int `json:"pending"`
	Declined  int `json:"declined"`
	Failed    int `json:"failed"`
}

type seerrIssueCounts struct {
	Found    int `json:"found"`
	New      int `json:"new"`
	Already  int `json:"already"`
	Unlisted int `json:"unlisted"`
	Open     int `json:"open"`
	Fixed    int `json:"fixed"`
}

type seerrBlockedCounts struct {
	Found    int `json:"found"`
	New      int `json:"new"`
	Already  int `json:"already"`
	Unlisted int `json:"unlisted"`
}

type seerrSummary struct {
	People   int                  `json:"people"`
	Skipped  []seerrSkippedPerson `json:"skipped_people"`
	Oldest   *string              `json:"oldest_request"`
	Newest   *string              `json:"newest_request"`
	Requests seerrRequestCounts   `json:"requests"`
	Issues   seerrIssueCounts     `json:"issues"`
	Blocked  seerrBlockedCounts   `json:"blocked_titles"`
	LeftOut  int                  `json:"left_out"`
}

func seerrKey(id int64, created time.Time) string {
	return strconv.FormatInt(id, 10) + ":" + created.UTC().Format(time.RFC3339)
}

// planSeerr reads everything from Seerr and works out what importing it does.
func (a *App) planSeerr(ctx context.Context, client *seerr.Client, step func(name string, done, total int)) (*seerrPlan, *seerrSummary, error) {
	step("connecting", 0, 0)
	if err := client.Check(ctx); err != nil {
		return nil, nil, err
	}
	users, err := client.Users(ctx)
	if err != nil {
		return nil, nil, err
	}
	at := func(name string) func(done, total int) {
		step(name, 0, 0)
		return func(done, total int) { step(name, done, total) }
	}
	requests, leftOut, err := client.Requests(ctx, at("requests"))
	if err != nil {
		return nil, nil, err
	}
	issues, others, err := client.Issues(ctx, at("issues"))
	if err != nil {
		return nil, nil, err
	}
	blocked, err := client.Blocked(ctx, at("blocked_titles"))
	if err != nil {
		return nil, nil, err
	}
	plan := &seerrPlan{}
	summary := &seerrSummary{Skipped: []seerrSkippedPerson{}, LeftOut: leftOut + others,
		Requests: seerrRequestCounts{Found: len(requests)}, Issues: seerrIssueCounts{Found: len(issues)}, Blocked: seerrBlockedCounts{Found: len(blocked)}}
	// Requests are numbered in the order they were made.
	slices.SortFunc(requests, func(x, y seerr.Request) int {
		if c := x.Created.Compare(y.Created); c != 0 {
			return c
		}
		return int(x.ID - y.ID)
	})
	slices.SortFunc(issues, func(x, y seerr.Issue) int {
		if c := x.Created.Compare(y.Created); c != 0 {
			return c
		}
		return int(x.ID - y.ID)
	})
	if len(requests) > 0 {
		first, last := utcTimestamp(requests[0].Created), utcTimestamp(requests[len(requests)-1].Created)
		summary.Oldest, summary.Newest = &first, &last
	}
	if plan.accounts, err = a.matchSeerrPeople(ctx, users); err != nil {
		return nil, nil, err
	}
	imported, err := a.seerrImported(ctx)
	if err != nil {
		return nil, nil, err
	}

	people, skipped := map[int64]bool{}, map[int64]*seerrSkippedPerson{}
	account := func(id int64) (string, *seerrSkippedPerson) {
		people[id] = true
		if by := plan.accounts[id]; by != "" {
			return by, nil
		}
		if skipped[id] == nil {
			skipped[id] = &seerrSkippedPerson{Name: seerrName(users[id], id), Reason: seerrReason(users[id])}
		}
		return "", skipped[id]
	}
	wanted := map[seerr.Title]bool{}
	var titles []seerr.Title
	want := func(t seerr.Title) {
		if !wanted[t] {
			wanted[t] = true
			titles = append(titles, t)
		}
	}
	for _, r := range requests {
		by, person := account(r.By)
		switch key := seerrKey(r.ID, r.Created); {
		case person != nil:
			person.Requests++
		case imported["request "+key]:
			summary.Requests.Already++
		default:
			plan.requests = append(plan.requests, seerrRequest{key: key, by: by, decidedBy: plan.accounts[r.DecidedBy], request: r})
			want(r.Title)
		}
	}
	for _, i := range issues {
		by, person := account(i.By)
		switch key := seerrKey(i.ID, i.Created); {
		case person != nil:
			person.Issues++
		case imported["issue "+key]:
			summary.Issues.Already++
		default:
			plan.issues = append(plan.issues, seerrIssue{key: key, by: by, issue: i})
			want(i.Title)
		}
	}
	for _, b := range blocked {
		known, err := titleBlockedNow(ctx, a.store.reader, b.Title)
		if err != nil {
			return nil, nil, err
		}
		if known {
			summary.Blocked.Already++
			continue
		}
		plan.blocked = append(plan.blocked, seerrBlocked{by: plan.accounts[b.By], blocked: b})
		want(b.Title)
	}
	summary.People = len(people)
	for _, person := range skipped {
		summary.Skipped = append(summary.Skipped, *person)
	}
	slices.SortFunc(summary.Skipped, func(x, y seerrSkippedPerson) int {
		if c := y.Requests + y.Issues - x.Requests - x.Issues; c != 0 {
			return c
		}
		return strings.Compare(x.Name, y.Name)
	})

	details, err := a.seerrTitles(ctx, titles, at("titles"))
	if err != nil {
		return nil, nil, err
	}
	plan.requests = slices.DeleteFunc(plan.requests, func(r seerrRequest) bool { return details[r.request.Title] == nil })
	plan.issues = slices.DeleteFunc(plan.issues, func(i seerrIssue) bool { return details[i.issue.Title] == nil })
	plan.blocked = slices.DeleteFunc(plan.blocked, func(b seerrBlocked) bool { return details[b.blocked.Title] == nil })
	unlisted := func(found, already, left, skipped int) int { return found - already - left - skipped }
	var skippedRequests, skippedIssues int
	for _, person := range summary.Skipped {
		skippedRequests, skippedIssues = skippedRequests+person.Requests, skippedIssues+person.Issues
	}
	summary.Requests.Unlisted = unlisted(len(requests), summary.Requests.Already, len(plan.requests), skippedRequests)
	summary.Issues.Unlisted = unlisted(len(issues), summary.Issues.Already, len(plan.issues), skippedIssues)
	summary.Blocked.Unlisted = unlisted(len(blocked), summary.Blocked.Already, len(plan.blocked), 0)

	settle, err := a.newSeerrSettler(ctx)
	if err != nil {
		return nil, nil, err
	}
	compared := at("comparing")
	for n := range plan.requests {
		r := &plan.requests[n]
		d := details[r.request.Title]
		r.title = d.requestTitle(r.request.Title.MediaType)
		if err := settle.place(ctx, r, *d); err != nil {
			return nil, nil, err
		}
		compared(n+1, len(plan.requests))
	}
	for n := range plan.issues {
		plan.issues[n].title = details[plan.issues[n].issue.Title].requestTitle(plan.issues[n].issue.Title.MediaType)
	}
	for n := range plan.blocked {
		plan.blocked[n].title = details[plan.blocked[n].blocked.Title].requestTitle(plan.blocked[n].blocked.Title.MediaType)
	}
	return plan, summary, a.countSeerr(ctx, plan, summary)
}

// countSeerr fills in how much of a plan is new, and leaves the rest out of it.
func (a *App) countSeerr(ctx context.Context, plan *seerrPlan, summary *seerrSummary) error {
	open := map[string]map[int]bool{} // what the plan's own open requests cover
	err := a.readOnly(ctx, func(tx *sql.Tx) error {
		var keep []seerrRequest
		for _, r := range plan.requests {
			seasons, err := newSeerrSeasons(ctx, tx, r)
			if err != nil {
				return err
			}
			quality := fmt.Sprint(r.request.Title.MediaType, r.request.Title.TMDBID, r.request.Is4K)
			if r.open() {
				seasons = slices.DeleteFunc(seasons, func(n int) bool { return open[quality][n] })
			}
			if len(seasons) == 0 {
				summary.Requests.Already++
				continue
			}
			if r.open() {
				if open[quality] == nil {
					open[quality] = map[int]bool{}
				}
				for _, n := range seasons {
					open[quality][n] = true
				}
			}
			keep = append(keep, r)
			summary.Requests.New++
			switch r.status {
			case "completed":
				summary.Requests.Available++
			case "processing":
				summary.Requests.Approved++
			case "pending":
				summary.Requests.Pending++
			case "declined":
				summary.Requests.Declined++
			case "failed":
				summary.Requests.Failed++
			}
		}
		plan.requests = keep
		return nil
	})
	for _, i := range plan.issues {
		summary.Issues.New++
		if i.issue.Open {
			summary.Issues.Open++
		} else {
			summary.Issues.Fixed++
		}
	}
	summary.Blocked.New = len(plan.blocked)
	return err
}

func (r seerrRequest) open() bool { return r.status == "pending" || r.status == "processing" }

// newSeerrSeasons returns the seasons (-1 for a movie) of a request that MUM
// doesn't have: neither in a request the same person made in MUM, nor, for a
// request that is still open, in anyone's open one.
func newSeerrSeasons(ctx context.Context, tx *sql.Tx, r seerrRequest) ([]int, error) {
	rows, err := tx.QueryContext(ctx, `SELECT coalesce(s.season_number,-1) FROM media_requests r JOIN request_titles t ON t.id=r.title_id LEFT JOIN media_request_seasons s ON s.request_id=r.id
	 WHERE t.media_type=? AND t.tmdb_id=? AND r.is_4k=? AND (r.requested_by=? AND NOT EXISTS(SELECT 1 FROM seerr_imported i WHERE i.request_id=r.id) OR ? AND r.status IN `+openRequestStatuses+`)`,
		r.request.Title.MediaType, r.request.Title.TMDBID, r.request.Is4K, r.by, r.open())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	covered := map[int]bool{}
	for rows.Next() {
		var season int
		if err := rows.Scan(&season); err != nil {
			return nil, err
		}
		covered[season] = true
	}
	wanted := []int{-1}
	if r.request.Title.MediaType == "tv" {
		wanted = slices.Compact(slices.Sorted(slices.Values(r.request.Seasons)))
	}
	return slices.DeleteFunc(wanted, func(n int) bool { return covered[n] }), rows.Err()
}

// seerrImported are the requests and issues earlier imports brought in, as
// their kind and key.
func (a *App) seerrImported(ctx context.Context) (map[string]bool, error) {
	rows, err := a.store.reader.QueryContext(ctx, "SELECT kind||' '||source_key FROM seerr_imported")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		out[key] = true
	}
	return out, rows.Err()
}

func titleBlockedNow(ctx context.Context, q queryRower, t seerr.Title) (bool, error) {
	var blocked bool
	err := q.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM request_blocklist b JOIN request_titles t ON t.id=b.title_id WHERE t.media_type=? AND t.tmdb_id=?)", t.MediaType, t.TMDBID).Scan(&blocked)
	return blocked, err
}

// matchSeerrPeople finds the MUM account of everyone whose Plex, Jellyfin or
// Emby account is linked to one. Someone whose accounts belong to different
// people in MUM isn't matched.
func (a *App) matchSeerrPeople(ctx context.Context, users map[int64]seerr.User) (map[int64]string, error) {
	rows, err := a.store.reader.QueryContext(ctx, `SELECT CASE WHEN m.service_type='plex' THEN 'plex' ELSE 'jellyfin' END,
	 CASE WHEN m.service_type<>'plex' THEN lower(replace(sa.external_user_id,'-','')) WHEN sa.external_user_id=? THEN coalesce(sa.external_account_id,'') ELSE sa.external_user_id END,l.user_uuid
	 FROM service_accounts sa JOIN media_servers m ON m.id=sa.server_id JOIN service_links l ON l.service_uuid=sa.uuid AND l.link_kind='owner'
	 WHERE m.service_type IN ('plex','jellyfin','emby') AND sa.external_user_id IS NOT NULL`, plexOwnerAccountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	const several = "several"
	linked := map[string]string{}
	add := func(key, user string) {
		if have, ok := linked[key]; ok && have != user {
			user = several
		}
		linked[key] = user
	}
	for rows.Next() {
		var service, id, user string
		if err := rows.Scan(&service, &id, &user); err != nil {
			return nil, err
		}
		if id != "" {
			add(service+" "+id, user)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := map[int64]string{}
	for id, user := range users {
		var plexUser, jellyfinUser string
		if user.PlexID > 1 {
			plexUser = linked["plex "+strconv.FormatInt(user.PlexID, 10)]
		}
		if user.JellyfinID != "" {
			jellyfinUser = linked["jellyfin "+strings.ToLower(strings.ReplaceAll(user.JellyfinID, "-", ""))]
		}
		match := plexUser
		if match == "" {
			match = jellyfinUser
		} else if jellyfinUser != "" && jellyfinUser != plexUser {
			match = several
		}
		if match != "" && match != several {
			out[id] = match
		}
	}
	return out, nil
}

func seerrName(user seerr.User, id int64) string {
	if name := clip(user.Name, 100); name != "" {
		return name
	}
	return "Seerr user " + strconv.FormatInt(id, 10)
}

// seerrReason says which account of a person isn't linked to a MUM account.
func seerrReason(user seerr.User) string {
	switch {
	case user.PlexID > 0:
		return "plex"
	case user.JellyfinID != "" && user.Type == seerr.EmbyUser:
		return "emby"
	case user.JellyfinID != "":
		return "jellyfin"
	}
	return "seerr_only"
}

// seerrTitles describes titles, a few at a time. A title TMDB doesn't list
// any more is left out.
func (a *App) seerrTitles(ctx context.Context, titles []seerr.Title, progress func(done, total int)) (map[seerr.Title]*discoverDetails, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	out := map[seerr.Title]*discoverDetails{}
	queue := make(chan seerr.Title)
	var mu sync.Mutex
	var failed error
	done := 0
	var readers sync.WaitGroup
	for range min(seerrTitleReaders, len(titles)) {
		readers.Go(func() {
			for t := range queue {
				d, err := a.seerrTitle(ctx, t)
				mu.Lock()
				if err != nil && failed == nil {
					failed = err
					cancel()
				}
				if d != nil {
					out[t] = d
				}
				done++
				progress(done, len(titles))
				mu.Unlock()
			}
		})
	}
	for _, t := range titles {
		select {
		case queue <- t:
		case <-ctx.Done():
		}
	}
	close(queue)
	readers.Wait()
	if failed == nil {
		failed = ctx.Err()
	}
	return out, failed
}

// seerrTitle describes one title; nil when it isn't listed any more.
func (a *App) seerrTitle(ctx context.Context, t seerr.Title) (*discoverDetails, error) {
	var tvdb *int64
	if t.TVDBID > 0 {
		tvdb = &t.TVDBID
	}
	for attempt := 1; ; attempt++ {
		d, _, err := a.titleDetails(ctx, t.MediaType, t.TMDBID, tvdb)
		switch {
		case ctx.Err() != nil:
			return nil, ctx.Err()
		case errors.Is(err, errTMDBNotFound) || err == nil && d.Title == "":
			return nil, nil
		case err == nil:
			if d.TVDBID == nil {
				d.TVDBID = tvdb
			}
			// Only what an import needs is kept.
			return &discoverDetails{TMDBID: d.TMDBID, TVDBID: d.TVDBID, IMDBID: d.IMDBID, Title: d.Title, Year: d.Year, poster: d.poster, Seasons: d.Seasons}, nil
		case attempt == 4 || errors.Is(err, errTMDBOff) || errors.Is(err, errTMDBKeyRejected):
			return nil, errSeerrTitles
		}
		select {
		case <-time.After(seerrTitleWait):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

type seerrArrApp struct {
	id     int64
	kind   string
	fourK  bool
	client arrRequests
	silent bool
}

// seerrSettler works out the status a request gets in MUM. Arr apps are only
// asked whether they have a title.
type seerrSettler struct {
	app     *App
	apps    []*seerrArrApp
	holds   map[string]bool // media types a media server has a library of
	seasons map[string]map[int]int
}

func (a *App) newSeerrSettler(ctx context.Context) (*seerrSettler, error) {
	s := &seerrSettler{app: a, holds: map[string]bool{}, seasons: map[string]map[int]int{}}
	for kind, items := range map[string]string{"movie": "'movie'", "tv": "'show','series'"} {
		var holds bool
		if err := a.store.reader.QueryRowContext(ctx, "SELECT "+strings.Replace(libraryHoldsSQL, "%s", items, 1)).Scan(&holds); err != nil {
			return nil, err
		}
		s.holds[kind] = holds
	}
	rows, err := a.store.reader.QueryContext(ctx, "SELECT id,kind,url,api_key,is_4k FROM arr_apps WHERE enabled=1 AND kind IN ('radarr','sonarr') ORDER BY is_default DESC,id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var app seerrArrApp
		var address, key string
		if err := rows.Scan(&app.id, &app.kind, &address, &key, &app.fourK); err != nil {
			return nil, err
		}
		if app.client, err = newArrRequests(app.kind, address, key, a.ProviderHTTP); err == nil {
			s.apps = append(s.apps, &app)
		}
	}
	return s, rows.Err()
}

// place sets the status, and the Arr app that has the title.
func (s *seerrSettler) place(ctx context.Context, r *seerrRequest, d discoverDetails) error {
	switch r.request.Status {
	case seerr.Pending:
		r.status = "pending"
		return nil
	case seerr.Declined:
		r.status = "declined"
		return nil
	}
	arrived := r.request.Available
	if !arrived {
		var err error
		if arrived, err = s.inLibrary(ctx, r.request, d); err != nil {
			return err
		}
	}
	if arrived {
		r.status = "completed"
		return nil
	}
	r.status, r.code = "failed", handoffNoApp
	kind := arrKindFor(r.request.Title.MediaType)
	want := arrapp.Request{TMDBID: d.TMDBID, Seasons: r.request.Seasons}
	if d.TVDBID != nil {
		want.TVDBID = *d.TVDBID
	}
	for _, app := range s.apps {
		if app.kind != kind || app.fourK != r.request.Is4K {
			continue
		}
		if r.code == handoffNoApp {
			r.code = handoffNotInApp
		}
		if app.silent {
			r.code = handoffUnreachable
			continue
		}
		title, err := app.client.Find(ctx, want)
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case errors.Is(err, arrapp.ErrNoTVDB):
			r.code = handoffNoTVDB
		case err != nil:
			app.silent, r.code = true, handoffUnreachable
		case title != nil:
			r.status, r.code, r.app, r.remote = "processing", "", app.id, title.ID()
			if ready, err := app.client.HasFiles(ctx, r.remote, r.request.Seasons); err == nil && ready {
				r.ready = true
				if !s.holds[r.request.Title.MediaType] {
					r.status = "completed" // the Arr app is all there is to go by
				}
			}
			return ctx.Err()
		}
	}
	return nil
}

// inLibrary reports whether a media server has all of what was asked for.
func (s *seerrSettler) inLibrary(ctx context.Context, r seerr.Request, d discoverDetails) (bool, error) {
	if r.Title.MediaType == "movie" {
		var there bool
		err := s.app.store.reader.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM media_items i"+arrivedLibrarySQL+"i.item_type='movie' AND i.parent_id IS NULL AND i.tmdb_id=? AND (?=0 OR "+is4KSQL("i")+"))", r.Title.TMDBID, r.Is4K).Scan(&there)
		return there, err
	}
	key := fmt.Sprint(r.Title.TMDBID, r.Is4K)
	have, ok := s.seasons[key]
	if !ok {
		var err error
		if have, err = s.app.catalogueSeasons(ctx, r.Title.TMDBID, d.TVDBID, r.Is4K); err != nil {
			return false, err
		}
		s.seasons[key] = have
	}
	return !slices.ContainsFunc(r.Seasons, func(n int) bool {
		return !slices.ContainsFunc(d.Seasons, func(season discoverSeason) bool { return season.Number == n && seasonAvailable(have, season) })
	}), nil
}
