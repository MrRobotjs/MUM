package main

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Discover lets every signed-in account search for movies and shows and see
// whether a media server already has them. Titles come from TMDB, or from the
// default Radarr and Sonarr servers when MUM has no TMDB key or TMDB fails.

type discoverAvailability struct {
	Server      string `json:"server"`
	ServiceType string `json:"service_type"`
	// Color is the server's own badge colour; empty uses its service's.
	Color   string `json:"color"`
	Library string `json:"library"`
	// Link opens the item's media page; only people who may see libraries get it.
	Link *discoverLink `json:"link"`
	// Is4K is true when a copy there is 4K.
	Is4K bool `json:"is_4k"`
}

type discoverLink struct {
	ServerID  int64 `json:"server_id"`
	LibraryID int64 `json:"library_id"`
	MediaID   int64 `json:"media_id"`
}

type discoverTitle struct {
	MediaType    string                 `json:"media_type"`
	TMDBID       int64                  `json:"tmdb_id"`
	TVDBID       *int64                 `json:"tvdb_id"`
	Title        string                 `json:"title"`
	Year         *int                   `json:"year"`
	Overview     string                 `json:"overview"`
	PosterURL    *string                `json:"poster_url"`
	Availability []discoverAvailability `json:"availability"`
	// Request is the title's open request, if any: its furthest status, the
	// seasons asked for, and whether the viewer made or follows one. It never
	// says who asked.
	Request *discoverRequestState `json:"request"`
	// Request4K is the title's open 4K request; 4K requests are separate
	// from standard ones.
	Request4K *discoverRequestState `json:"request_4k"`
	// Available4K is true when a media server has the movie in 4K.
	Available4K bool `json:"available_4k"`
	// Blocked is true when the title is on the request blocklist; only
	// people with Block Titles see blocked titles.
	Blocked       bool `json:"blocked"`
	blockedReason *string
	poster        string
}

// Mine says the viewer made one of the open requests; Following that they
// follow one someone else made.
type discoverRequestState struct {
	Status string `json:"status"`
	// DownloadStage is how far the Arr app is with an approved request.
	DownloadStage *string `json:"download_stage"`
	Seasons       []int   `json:"seasons"`
	// SeasonStates is where each of a show's requested seasons stands.
	SeasonStates []discoverSeasonState `json:"season_states"`
	Mine         bool                  `json:"mine"`
	Following    bool                  `json:"following"`
}

type discoverSeasonState struct {
	Number        int     `json:"season_number"`
	Status        string  `json:"status"`
	DownloadStage *string `json:"download_stage"`
}

// requestStatusRank orders open requests by how far along they are.
var requestStatusRank = map[string]int{"pending": 1, "approved": 2, "processing": 3}

// downloadStageRank does the same for the stages of requests that were sent.
var downloadStageRank = map[string]int{"downloaded": 1, "downloading": 2}

// furthestRequest is the status and stage of whichever request is further along.
func furthestRequest(status string, stage *string, otherStatus string, otherStage *string) (string, *string) {
	rank := func(status string, stage *string) int {
		if stage == nil {
			return requestStatusRank[status] * 10
		}
		return requestStatusRank[status]*10 + downloadStageRank[*stage]
	}
	if rank(otherStatus, otherStage) > rank(status, stage) {
		return otherStatus, otherStage
	}
	return status, stage
}

// add counts one open request, or one of its seasons (-1 for none), into a
// title's state, which starts empty. The stage is empty when there is none.
func (s *discoverRequestState) add(status, downloadStage string, mine, following bool, season int) *discoverRequestState {
	if s == nil {
		s = &discoverRequestState{Status: status, Seasons: []int{}, SeasonStates: []discoverSeasonState{}}
	}
	stage := stageView(downloadStage)
	s.Status, s.DownloadStage = furthestRequest(s.Status, s.DownloadStage, status, stage)
	s.Mine = s.Mine || mine
	s.Following = s.Following || following
	if season >= 0 && !slices.Contains(s.Seasons, season) {
		s.Seasons = append(s.Seasons, season)
		slices.Sort(s.Seasons)
	}
	if season >= 0 {
		i, found := slices.BinarySearchFunc(s.SeasonStates, season, func(v discoverSeasonState, n int) int { return v.Number - n })
		if found {
			v := &s.SeasonStates[i]
			v.Status, v.DownloadStage = furthestRequest(v.Status, v.DownloadStage, status, stage)
		} else {
			s.SeasonStates = slices.Insert(s.SeasonStates, i, discoverSeasonState{Number: season, Status: status, DownloadStage: stage})
		}
	}
	return s
}

// A person's ID is 0 when the title came from Radarr or Sonarr, which
// don't link people to TMDB.
type discoverCast struct {
	ID         int64   `json:"id"`
	Name       string  `json:"name"`
	Character  string  `json:"character"`
	ProfileURL *string `json:"profile_url"`
	profile    string
}

// discoverCrew is one person's job on a title. Each job is its own entry,
// so two directors are two entries.
type discoverCrew struct {
	ID         int64   `json:"id"`
	Job        string  `json:"job"`
	Department string  `json:"department"`
	Name       string  `json:"name"`
	ProfileURL *string `json:"profile_url"`
	profile    string
}

// crewPriority orders the jobs a title page shows first; everyone else
// follows in TMDB's order.
var crewPriority = []string{"Director", "Creator", "Screenplay", "Writer", "Composer", "Editor", "Director of Photography", "Lyricist"}

const (
	discoverCastLimit = 200
	discoverCrewLimit = 500
)

type discoverSeason struct {
	Number   int     `json:"season_number"`
	Name     string  `json:"name"`
	Episodes int     `json:"episode_count"`
	AirDate  *string `json:"air_date"`
	// Available is true when a media server has every episode of the season;
	// Available4K when it has every episode in 4K.
	Available   bool `json:"available"`
	Available4K bool `json:"available_4k"`
}

type discoverDetails struct {
	discoverTitle
	BackdropURL *string          `json:"backdrop_url"`
	Runtime     *int             `json:"runtime"`
	Rating      *float64         `json:"rating"`
	Status      string           `json:"status"`
	Genres      []string         `json:"genres"`
	Cast        []discoverCast   `json:"cast"`
	TrailerURL  *string          `json:"trailer_url"`
	IMDBID      *string          `json:"imdb_id"`
	Seasons     []discoverSeason `json:"seasons"`
	Tagline     string           `json:"tagline"`
	// ReleaseDate is a movie's release date or a show's first air date.
	ReleaseDate *string        `json:"release_date"`
	Crew        []discoverCrew `json:"crew"`
	// Studios are a movie's production companies or a show's networks.
	Studios         []string         `json:"studios"`
	Budget          *int64           `json:"budget"`
	Revenue         *int64           `json:"revenue"`
	Recommendations []*discoverTitle `json:"recommendations"`
	// BlockedReason is why the title was blocked, if they said.
	BlockedReason *string `json:"blocked_reason"`
	// Keywords are TMDB's tags for the title.
	Keywords []discoverKeyword `json:"keywords"`
	// OriginalLanguage is an ISO 639-1 code such as "en".
	OriginalLanguage string   `json:"original_language"`
	Countries        []string `json:"countries"`
	// Collection is the movie series the title belongs to.
	Collection *discoverCollectionRef `json:"collection"`
	// Streaming lists the subscription services carrying the title in the
	// viewer's region, from TMDB's JustWatch data.
	Streaming []discoverProvider `json:"streaming"`
	backdrop  string
	providers map[string][]discoverProvider
}

type discoverKeyword struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type discoverCollectionRef struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	BackdropURL *string `json:"backdrop_url"`
	backdrop    string
}

type discoverProvider struct {
	Name    string  `json:"name"`
	LogoURL *string `json:"logo_url"`
	logo    string
}

var (
	serverColor   = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
	watchRegion   = regexp.MustCompile(`^[A-Z]{2}$`)
	isoLanguage   = regexp.MustCompile(`^[a-z]{2}$`)
	defaultRegion = "US"
)

const (
	discoverSearchTTL  = 10 * time.Minute
	discoverDetailsTTL = 6 * time.Hour
	// Each account may make this many searches and title reads a minute.
	discoverAccountLimit = 60
)

// accountLimiter counts each account's calls in fixed windows.
type accountLimiter struct {
	limit   int
	window  time.Duration
	mu      sync.Mutex
	windows map[string]accountWindow
}

type accountWindow struct {
	start time.Time
	count int
}

func (l *accountLimiter) allow(account string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.windows == nil || len(l.windows) > 10000 {
		l.windows = map[string]accountWindow{}
	}
	w := l.windows[account]
	if now.Sub(w.start) >= l.window {
		w = accountWindow{start: now}
	}
	if w.count >= l.limit {
		return false
	}
	w.count++
	l.windows[account] = w
	return true
}

// clip keeps at most n characters of upstream text.
func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "")
	}
	if utf8.RuneCountInString(s) > n {
		s = string([]rune(s)[:n])
	}
	return s
}

func releaseYear(date string) *int {
	if len(date) < 4 {
		return nil
	}
	year, err := strconv.Atoi(date[:4])
	if err != nil || year < 1870 || year > 2200 {
		return nil
	}
	return &year
}

// sessionID returns the session of the request's access token, which signed
// picture links are bound to.
func (a *App) sessionID(r *http.Request) (string, error) {
	var session string
	err := a.store.reader.QueryRowContext(r.Context(), "SELECT session_id FROM session_access_tokens WHERE token_hash=?", tokenHash(bearer(r))).Scan(&session)
	return session, err
}

// discoverPrincipal signs the caller in, applies the per-account limit and
// returns the session the image links are signed for.
func (a *App) discoverPrincipal(w http.ResponseWriter, r *http.Request) (Principal, string, bool) {
	actor, ok := a.principal(w, r)
	if !ok || !a.discoverAvailable(w, r) {
		return actor, "", false
	}
	session, err := a.sessionID(r)
	if err != nil {
		fail(w, 401, "UNAUTHENTICATED", "Sign in required")
		return actor, "", false
	}
	if !a.discoverLimits.allow(actor.UUID, time.Now()) {
		w.Header().Set("Retry-After", "60")
		fail(w, 429, "DISCOVER_RATE_LIMITED", "Too many searches; wait a minute and try again")
		return actor, "", false
	}
	return actor, session, true
}

func (a *App) signDiscoverImage(session, ref string, expires int64) string {
	mac := hmac.New(sha256.New, a.imageKey)
	fmt.Fprintf(mac, "discover-image|%s|%s|%d", session, ref, expires)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (a *App) discoverImageURL(session, ref string, now time.Time) *string {
	if ref == "" {
		return nil
	}
	expires := imageLinkExpiry(now)
	link := "/api/discover/images?" + url.Values{"p": {ref}, "s": {session}, "e": {strconv.FormatInt(expires, 10)}, "g": {a.signDiscoverImage(session, ref, expires)}}.Encode()
	return &link
}

// fillAvailability adds where each title already is, from the catalogue's
// TMDB and TVDB IDs, and signs the posters.
func (a *App) fillAvailability(ctx context.Context, actor Principal, session string, titles []*discoverTitle) error {
	now := time.Now()
	movies, shows, tvdb := []any{}, []any{}, []any{}
	for _, t := range titles {
		t.PosterURL = a.discoverImageURL(session, t.poster, now)
		t.Availability = []discoverAvailability{}
		if t.MediaType == "movie" {
			movies = append(movies, t.TMDBID)
		} else {
			shows = append(shows, t.TMDBID)
			if t.TVDBID != nil {
				tvdb = append(tvdb, *t.TVDBID)
			}
		}
	}
	in := func(values []any) string {
		if len(values) == 0 {
			return "NULL"
		}
		return strings.TrimSuffix(strings.Repeat("?,", len(values)), ",")
	}
	args := append(append(append([]any{}, movies...), shows...), tvdb...)
	rows, err := a.store.reader.QueryContext(ctx, `SELECT i.id,s.id,l.id,i.item_type,coalesce(i.tmdb_id,0),coalesce(i.tvdb_id,0),s.server_nickname,s.service_type,coalesce(s.color,''),l.name,`+is4KSQL("i")+`
	 FROM media_items i JOIN media_libraries l ON l.id=i.library_id JOIN media_servers s ON s.id=l.server_id JOIN provider_settings p ON p.provider_id=s.service_type
	 WHERE i.parent_id IS NULL AND l.is_available=1 AND s.is_active=1 AND p.enabled=1 AND (
	  (i.item_type='movie' AND i.tmdb_id IN (`+in(movies)+`)) OR
	  (i.item_type IN ('show','series') AND (i.tmdb_id IN (`+in(shows)+`) OR i.tvdb_id IN (`+in(tvdb)+`))))
	 ORDER BY s.server_nickname,l.name,i.id LIMIT 2000`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var item, serverID, libraryID, tmdb, tvdbID int64
		var kind, server, service, color, library string
		var fourK bool
		if err := rows.Scan(&item, &serverID, &libraryID, &kind, &tmdb, &tvdbID, &server, &service, &color, &library, &fourK); err != nil {
			return err
		}
		if !serverColor.MatchString(color) {
			color = ""
		}
		for _, t := range titles {
			match := t.MediaType == "movie" && kind == "movie" && t.TMDBID == tmdb ||
				t.MediaType == "tv" && kind != "movie" && (t.TMDBID == tmdb || t.TVDBID != nil && *t.TVDBID == tvdbID)
			if !match {
				continue
			}
			t.Available4K = t.Available4K || fourK && kind == "movie"
			if i := slices.IndexFunc(t.Availability, func(v discoverAvailability) bool { return v.Server == server && v.Library == library }); i >= 0 {
				t.Availability[i].Is4K = t.Availability[i].Is4K || fourK
				continue
			}
			entry := discoverAvailability{Server: server, ServiceType: service, Color: color, Library: library, Is4K: fourK}
			if actor.can("view_libraries") {
				entry.Link = &discoverLink{ServerID: serverID, LibraryID: libraryID, MediaID: item}
			}
			t.Availability = append(t.Availability, entry)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := a.fillBlocked(ctx, titles); err != nil {
		return err
	}
	return a.fillRequestState(ctx, actor, titles)
}

// fillRequestState adds each title's open requests.
func (a *App) fillRequestState(ctx context.Context, actor Principal, titles []*discoverTitle) error {
	if len(titles) == 0 {
		return nil
	}
	args := []any{downloadStageSince(time.Now()), actor.UUID, actor.UUID}
	pairs := []string{}
	for _, t := range titles {
		pairs = append(pairs, "(t.media_type=? AND t.tmdb_id=?)")
		args = append(args, t.MediaType, t.TMDBID)
	}
	rows, err := a.store.reader.QueryContext(ctx, `SELECT t.media_type,t.tmdb_id,r.status,`+downloadStageSQL+`,r.is_4k,
	 r.requested_by=?,EXISTS(SELECT 1 FROM media_request_followers f WHERE f.request_id=r.id AND f.user_uuid=?),coalesce(s.season_number,-1)
	 FROM request_titles t JOIN media_requests r ON r.title_id=t.id LEFT JOIN media_request_seasons s ON s.request_id=r.id
	 WHERE r.status IN `+openRequestStatuses+` AND (`+strings.Join(pairs, " OR ")+`) LIMIT 5000`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var kind, status, stage string
		var tmdb int64
		var mine, following, fourK bool
		var season int
		if err := rows.Scan(&kind, &tmdb, &status, &stage, &fourK, &mine, &following, &season); err != nil {
			return err
		}
		for _, t := range titles {
			if t.MediaType != kind || t.TMDBID != tmdb {
				continue
			}
			if fourK {
				t.Request4K = t.Request4K.add(status, stage, mine, following, season)
			} else {
				t.Request = t.Request.add(status, stage, mine, following, season)
			}
		}
	}
	return rows.Err()
}

type tmdbSearchResult struct {
	MediaType    string `json:"media_type"`
	ID           int64  `json:"id"`
	Title        string `json:"title"`
	Name         string `json:"name"`
	ReleaseDate  string `json:"release_date"`
	FirstAirDate string `json:"first_air_date"`
	PosterPath   string `json:"poster_path"`
	Overview     string `json:"overview"`
	Adult        bool   `json:"adult"`
	// What a search is filtered by.
	GenreIDs         []int64 `json:"genre_ids"`
	OriginalLanguage string  `json:"original_language"`
	VoteAverage      float64 `json:"vote_average"`
	VoteCount        int64   `json:"vote_count"`
}

// tmdbTitles reads a TMDB result page. Lists of one kind leave media_type out;
// kind fills it in.
func tmdbTitles(body []byte, kind string) ([]*discoverTitle, int, error) {
	return filteredTitles(body, kind, nil)
}

// filteredTitles reads a TMDB result page, keeping what passes the filter.
func filteredTitles(body []byte, kind string, filter *titleFilter) ([]*discoverTitle, int, error) {
	var response struct {
		TotalPages int                `json:"total_pages"`
		Results    []tmdbSearchResult `json:"results"`
	}
	if json.Unmarshal(body, &response) != nil {
		return nil, 0, errTMDBUnavailable
	}
	titles := []*discoverTitle{}
	for _, r := range response.Results {
		if r.MediaType == "" {
			r.MediaType = kind
		}
		if len(titles) >= 40 {
			break
		}
		if t := titleFromTMDB(r); t != nil && filter.keeps(r) {
			titles = append(titles, t)
		}
	}
	return titles, min(max(response.TotalPages, 1), 500), nil
}

// titleFromTMDB reads one movie or show from a TMDB result; anything else,
// adult titles and titles without a name give nil.
func titleFromTMDB(r tmdbSearchResult) *discoverTitle {
	if r.Adult || !validTMDBID(r.ID) || r.MediaType != "movie" && r.MediaType != "tv" {
		return nil
	}
	t := &discoverTitle{MediaType: r.MediaType, TMDBID: r.ID, Overview: clip(r.Overview, 2000), poster: tmdbImage(r.PosterPath, "w342")}
	if r.MediaType == "movie" {
		t.Title, t.Year = clip(r.Title, 300), releaseYear(r.ReleaseDate)
	} else {
		t.Title, t.Year = clip(r.Name, 300), releaseYear(r.FirstAirDate)
	}
	if t.Title == "" {
		return nil
	}
	return t
}

// validTMDBID reports whether id is in the range MUM accepts for TMDB IDs.
func validTMDBID(id int64) bool { return id >= 1 && id <= 2147483648 }

// searchTMDB searches movies and shows together, or one kind on its own.
func (a *App) searchTMDB(ctx context.Context, query, kind string, page int, filter *titleFilter) ([]*discoverTitle, int, error) {
	path := "/search/multi"
	if kind != "" {
		path = "/search/" + kind
	}
	body, err := a.tmdb.get(ctx, path, url.Values{"query": {query}, "page": {strconv.Itoa(page)}, "include_adult": {"false"}, "language": {tmdbLanguage}}, discoverSearchTTL)
	if err != nil {
		return nil, 0, err
	}
	return filteredTitles(body, kind, filter)
}

// discoverLists are the rows on Discover, each one TMDB list.
var discoverLists = map[string]struct{ path, kind string }{
	"trending":       {"/trending/all/week", ""},
	"popular-movies": {"/movie/popular", "movie"},
	"popular-tv":     {"/tv/popular", "tv"},
	"upcoming":       {"/movie/upcoming", "movie"},
}

const discoverListTTL = time.Hour

// discoverList serves GET /api/discover/lists/{list}. Lists need TMDB; the
// screen hides them without it.
func (a *App) discoverList(w http.ResponseWriter, r *http.Request) {
	actor, session, ok := a.discoverPrincipal(w, r)
	if !ok {
		return
	}
	list, known := discoverLists[r.PathValue("list")]
	if !known {
		fail(w, 404, "LIST_NOT_FOUND", "No such list")
		return
	}
	page, ok := tmdbPage(r.URL.Query().Get("page"))
	if !ok {
		fail(w, 400, "INVALID_LIST_PAGE", "Invalid page")
		return
	}
	body, err := a.tmdb.get(r.Context(), list.path, url.Values{"page": {strconv.Itoa(page)}, "language": {tmdbLanguage}}, discoverListTTL)
	var titles []*discoverTitle
	pages := 1
	if err == nil {
		titles, pages, err = tmdbTitles(body, list.kind)
	}
	switch {
	case errors.Is(err, errTMDBOff):
		fail(w, 503, "TMDB_UNAVAILABLE", "Lists need TMDB, which isn't set up")
		return
	case err != nil:
		fail(w, 503, "TMDB_UNAVAILABLE", "TMDB can't be reached right now")
		return
	}
	if len(titles) > 20 {
		titles = titles[:20]
	}
	if err := a.fillAvailability(r.Context(), actor, session, titles); err != nil {
		domainError(w, err)
		return
	}
	titles = visibleTitles(actor, titles)
	respond(w, 200, map[string]any{"source": "tmdb", "page": page, "total_pages": pages, "results": titles})
}

var errSearchUnavailable = errors.New("no search source")

// searchArr searches the default Radarr and Sonarr servers, or only those
// with one kind of title. Results without a TMDB ID are left out because
// requests are keyed by it.
func (a *App) searchArr(ctx context.Context, query, mediaType string) ([]*discoverTitle, error) {
	rows, err := a.store.reader.QueryContext(ctx, "SELECT kind,url,api_key FROM arr_apps WHERE enabled=1 AND is_default=1 AND is_4k=0 ORDER BY kind")
	if err != nil {
		return nil, err
	}
	type target struct {
		kind string
		app  arrLookup
	}
	targets := []target{}
	for rows.Next() {
		var t struct{ kind, url, key string }
		if err := rows.Scan(&t.kind, &t.url, &t.key); err != nil {
			rows.Close()
			return nil, err
		}
		client, err := newArrClient(t.kind, t.url, t.key, a.ProviderHTTP)
		if err != nil {
			rows.Close()
			return nil, err
		}
		definition := arrDefinition(t.kind)
		if app, ok := client.(arrLookup); ok && (mediaType == "" || definition.MediaType == mediaType) {
			targets = append(targets, target{t.kind, app})
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	if len(targets) == 0 {
		return nil, errSearchUnavailable
	}
	results := make([][]*discoverTitle, len(targets))
	failures := make([]error, len(targets))
	var wg sync.WaitGroup
	for i, t := range targets {
		wg.Go(func() {
			records, err := t.app.Lookup(ctx, query)
			if err != nil {
				failures[i] = err
				return
			}
			for _, r := range records {
				if len(results[i]) >= 20 {
					break
				}
				if r.TMDBID < 1 || r.TMDBID > 2147483648 || clip(r.Title, 300) == "" {
					continue
				}
				title := &discoverTitle{MediaType: arrDefinition(t.kind).MediaType, TMDBID: r.TMDBID, Title: clip(r.Title, 300), Overview: clip(r.Overview, 2000)}
				if r.Year >= 1870 && r.Year <= 2200 {
					year := r.Year
					title.Year = &year
				}
				if title.MediaType == "tv" && r.TVDBID > 0 && r.TVDBID <= 2147483648 {
					id := r.TVDBID
					title.TVDBID = &id
				}
				for _, image := range r.Images {
					if image.CoverType == "poster" && title.poster == "" {
						title.poster = remoteImage(image.RemoteURL, "w342")
					}
				}
				results[i] = append(results[i], title)
			}
		})
	}
	wg.Wait()
	titles := []*discoverTitle{}
	for i := range targets {
		titles = append(titles, results[i]...)
	}
	if len(titles) == 0 && !slices.Contains(failures, nil) {
		return nil, errSearchUnavailable
	}
	return titles, nil
}

func discoverQuery(r *http.Request) (string, int, bool) {
	query := strings.TrimSpace(r.URL.Query().Get("query"))
	page := 1
	if raw := r.URL.Query().Get("page"); raw != "" {
		var err error
		if page, err = strconv.Atoi(raw); err != nil {
			return "", 0, false
		}
	}
	return query, page, query != "" && utf8.ValidString(query) && utf8.RuneCountInString(query) <= 200 && page >= 1 && page <= 500
}

// searchTitles searches TMDB, or Radarr and Sonarr when TMDB doesn't answer.
// The number of a title finds only that one.
func (a *App) searchTitles(ctx context.Context, query, kind string, page int) (titles []*discoverTitle, source string, pages int, err error) {
	number, numbered := readTitleNumber(query)
	if numbered {
		// One number is one title, so there are no more pages.
		if titles, pages = []*discoverTitle{}, 1; page == 1 {
			titles, err = a.titlesByNumber(ctx, number, kind)
		}
		query = number.text()
	} else {
		titles, pages, err = a.searchTMDB(ctx, query, kind, page, nil)
	}
	if err == nil || ctx.Err() != nil {
		return titles, "tmdb", pages, err
	}
	// Radarr and Sonarr have no pages; later pages are empty there.
	if page > 1 {
		return []*discoverTitle{}, "arr", 1, nil
	}
	titles, err = a.searchArr(ctx, query, kind)
	return titles, "arr", 1, err
}

// discoverSearch serves GET /api/discover/search?query=&type=&page= and the
// filters in searchFilterNames. The number of a title finds it whatever the
// filters are.
func (a *App) discoverSearch(w http.ResponseWriter, r *http.Request) {
	actor, session, ok := a.discoverPrincipal(w, r)
	if !ok {
		return
	}
	query, page, valid := discoverQuery(r)
	if !valid {
		fail(w, 400, "INVALID_SEARCH", "Enter up to 200 characters to search for")
		return
	}
	kind := r.URL.Query().Get("type")
	if kind != "" && kind != "movie" && kind != "tv" {
		fail(w, 400, "INVALID_SEARCH", "Search for movies or shows, or leave the type out for both")
		return
	}
	filter, err := searchFilter(kind, r.URL.Query())
	if err != nil {
		fail(w, 400, "INVALID_SEARCH", "One of the filters isn't valid, or there is no type for them")
		return
	}
	var titles []*discoverTitle
	var pages int
	source := "tmdb"
	if _, numbered := readTitleNumber(query); filter == nil || numbered {
		titles, source, pages, err = a.searchTitles(r.Context(), query, kind, page)
	} else if titles, page, pages, err = a.searchFiltered(r.Context(), query, kind, page, filter); err != nil && r.Context().Err() == nil {
		// An Arr app doesn't say enough about a title to filter it.
		err = errFiltersNeedTMDB
	}
	if err != nil {
		switch {
		case errors.Is(err, errFiltersNeedTMDB):
			fail(w, 503, "SEARCH_UNAVAILABLE", "Filters need TMDB, which can't be reached right now")
		case errors.Is(err, errSearchUnavailable):
			fail(w, 503, "SEARCH_UNAVAILABLE", "Search needs TMDB or an Arr app that takes requests and answers")
		case r.Context().Err() != nil:
			fail(w, 503, "SEARCH_UNAVAILABLE", "The search was cancelled")
		default:
			domainError(w, err)
		}
		return
	}
	if err := a.fillAvailability(r.Context(), actor, session, titles); err != nil {
		domainError(w, err)
		return
	}
	titles = visibleTitles(actor, titles)
	respond(w, 200, map[string]any{"source": source, "page": page, "total_pages": pages, "results": titles})
}

type tmdbDetails struct {
	ID           int64   `json:"id"`
	Title        string  `json:"title"`
	Name         string  `json:"name"`
	ReleaseDate  string  `json:"release_date"`
	FirstAirDate string  `json:"first_air_date"`
	Overview     string  `json:"overview"`
	PosterPath   string  `json:"poster_path"`
	BackdropPath string  `json:"backdrop_path"`
	Runtime      int     `json:"runtime"`
	EpisodeTimes []int   `json:"episode_run_time"`
	VoteAverage  float64 `json:"vote_average"`
	Status       string  `json:"status"`
	Adult        bool    `json:"adult"`
	Tagline      string  `json:"tagline"`
	Budget       int64   `json:"budget"`
	Revenue      int64   `json:"revenue"`
	Companies    []struct {
		Name string `json:"name"`
	} `json:"production_companies"`
	Networks []struct {
		Name string `json:"name"`
	} `json:"networks"`
	CreatedBy []struct {
		ID          int64  `json:"id"`
		Name        string `json:"name"`
		ProfilePath string `json:"profile_path"`
	} `json:"created_by"`
	Recommendations  json.RawMessage `json:"recommendations"`
	OriginalLanguage string          `json:"original_language"`
	Countries        []struct {
		Name string `json:"name"`
	} `json:"production_countries"`
	Collection *struct {
		ID           int64  `json:"id"`
		Name         string `json:"name"`
		BackdropPath string `json:"backdrop_path"`
	} `json:"belongs_to_collection"`
	// Movies list keywords under "keywords", shows under "results".
	Keywords struct {
		Keywords []tmdbKeyword `json:"keywords"`
		Results  []tmdbKeyword `json:"results"`
	} `json:"keywords"`
	WatchProviders struct {
		Results map[string]struct {
			Flatrate []tmdbProvider `json:"flatrate"`
		} `json:"results"`
	} `json:"watch/providers"`
	Genres []struct {
		Name string `json:"name"`
	} `json:"genres"`
	ExternalIDs struct {
		IMDBID string `json:"imdb_id"`
		TVDBID int64  `json:"tvdb_id"`
	} `json:"external_ids"`
	Credits struct {
		Cast []struct {
			ID          int64  `json:"id"`
			Name        string `json:"name"`
			Character   string `json:"character"`
			ProfilePath string `json:"profile_path"`
		} `json:"cast"`
		Crew []tmdbCrewCredit `json:"crew"`
	} `json:"credits"`
	Videos struct {
		Results []struct {
			Site     string `json:"site"`
			Type     string `json:"type"`
			Key      string `json:"key"`
			Official bool   `json:"official"`
		} `json:"results"`
	} `json:"videos"`
	Seasons []struct {
		Number   int    `json:"season_number"`
		Name     string `json:"name"`
		Episodes int    `json:"episode_count"`
		AirDate  string `json:"air_date"`
	} `json:"seasons"`
}

type tmdbKeyword struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type tmdbCrewCredit struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Job         string `json:"job"`
	Department  string `json:"department"`
	ProfilePath string `json:"profile_path"`
}

type tmdbProvider struct {
	Name     string `json:"provider_name"`
	Logo     string `json:"logo_path"`
	Priority int    `json:"display_priority"`
}

var (
	youtubeKey = regexp.MustCompile(`^[A-Za-z0-9_-]{6,20}$`)
	imdbID     = regexp.MustCompile(`^tt[0-9]{6,10}$`)
	airDate    = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
)

func detailsFromTMDB(kind string, d tmdbDetails) discoverDetails {
	v := discoverDetails{MediaType: kind, TMDBID: d.ID, Overview: clip(d.Overview, 2000), poster: tmdbImage(d.PosterPath, "w342"),
		Status: clip(d.Status, 60), Genres: []string{}, Cast: []discoverCast{}, Seasons: []discoverSeason{}, backdrop: tmdbImage(d.BackdropPath, "w1280"),
		Tagline: clip(d.Tagline, 300), Crew: []discoverCrew{}, Studios: []string{}, Recommendations: []*discoverTitle{},
		Keywords: []discoverKeyword{}, Countries: []string{}, Streaming: []discoverProvider{}, providers: map[string][]discoverProvider{}}
	released := d.FirstAirDate
	if isoLanguage.MatchString(d.OriginalLanguage) {
		v.OriginalLanguage = d.OriginalLanguage
	}
	for _, c := range d.Countries {
		if name := clip(c.Name, 120); name != "" && len(v.Countries) < 5 {
			v.Countries = append(v.Countries, name)
		}
	}
	for _, k := range append(d.Keywords.Keywords, d.Keywords.Results...) {
		if name := clip(k.Name, 60); name != "" && validTMDBID(k.ID) && len(v.Keywords) < 30 &&
			!slices.ContainsFunc(v.Keywords, func(have discoverKeyword) bool { return have.ID == k.ID }) {
			v.Keywords = append(v.Keywords, discoverKeyword{ID: k.ID, Name: name})
		}
	}
	if c := d.Collection; c != nil && c.ID > 0 && c.ID <= 2147483648 && clip(c.Name, 200) != "" {
		v.Collection = &discoverCollectionRef{ID: c.ID, Name: clip(c.Name, 200), backdrop: tmdbImage(c.BackdropPath, "w780")}
	}
	for region, offers := range d.WatchProviders.Results {
		if !watchRegion.MatchString(region) || len(v.providers) >= 300 {
			continue
		}
		flat := slices.Clone(offers.Flatrate)
		slices.SortStableFunc(flat, func(x, y tmdbProvider) int { return cmp.Compare(x.Priority, y.Priority) })
		list := []discoverProvider{}
		for _, p := range flat {
			if name := clip(p.Name, 80); name != "" && len(list) < 20 {
				list = append(list, discoverProvider{Name: name, logo: tmdbImage(p.Logo, "w92")})
			}
		}
		v.providers[region] = list
	}
	addCrew := func(id int64, job, department, name, profile string) {
		job, department, name = clip(job, 60), clip(department, 60), clip(name, 120)
		if name == "" || job == "" || len(v.Crew) >= discoverCrewLimit ||
			slices.ContainsFunc(v.Crew, func(c discoverCrew) bool { return c.Job == job && c.Name == name }) {
			return
		}
		if !validTMDBID(id) {
			id = 0
		}
		v.Crew = append(v.Crew, discoverCrew{ID: id, Job: job, Department: department, Name: name, profile: tmdbImage(profile, "w185")})
	}
	if kind == "movie" {
		v.Title, v.Year = clip(d.Title, 300), releaseYear(d.ReleaseDate)
		released = d.ReleaseDate
		if d.Budget > 0 {
			v.Budget = &d.Budget
		}
		if d.Revenue > 0 {
			v.Revenue = &d.Revenue
		}
		for _, c := range d.Companies {
			if name := clip(c.Name, 120); name != "" && len(v.Studios) < 5 {
				v.Studios = append(v.Studios, name)
			}
		}
		if d.Runtime > 0 && d.Runtime < 2000 {
			runtime := d.Runtime
			v.Runtime = &runtime
		}
	} else {
		v.Title, v.Year = clip(d.Name, 300), releaseYear(d.FirstAirDate)
		if len(d.EpisodeTimes) > 0 && d.EpisodeTimes[0] > 0 && d.EpisodeTimes[0] < 2000 {
			runtime := d.EpisodeTimes[0]
			v.Runtime = &runtime
		}
		for _, c := range d.CreatedBy {
			addCrew(c.ID, "Creator", "Writing", c.Name, c.ProfilePath)
		}
		for _, n := range d.Networks {
			if name := clip(n.Name, 120); name != "" && len(v.Studios) < 5 {
				v.Studios = append(v.Studios, name)
			}
		}
		if d.ExternalIDs.TVDBID > 0 && d.ExternalIDs.TVDBID <= 2147483648 {
			id := d.ExternalIDs.TVDBID
			v.TVDBID = &id
		}
		for _, s := range d.Seasons {
			if len(v.Seasons) >= 100 || s.Number < 0 || s.Number > 1000 || s.Episodes < 0 || s.Episodes > 10000 {
				continue
			}
			season := discoverSeason{Number: s.Number, Name: clip(s.Name, 120), Episodes: s.Episodes}
			if airDate.MatchString(s.AirDate) {
				date := s.AirDate
				season.AirDate = &date
			}
			v.Seasons = append(v.Seasons, season)
		}
	}
	if airDate.MatchString(released) {
		v.ReleaseDate = &released
	}
	if len(d.Recommendations) > 0 {
		if titles, _, err := tmdbTitles(d.Recommendations, kind); err == nil {
			v.Recommendations = titles[:min(len(titles), 20)]
		}
	}
	if d.VoteAverage > 0 && d.VoteAverage <= 10 {
		rating := float64(int(d.VoteAverage*10+0.5)) / 10
		v.Rating = &rating
	}
	for _, g := range d.Genres {
		if name := clip(g.Name, 60); name != "" && len(v.Genres) < 20 {
			v.Genres = append(v.Genres, name)
		}
	}
	// The jobs a title page shows first, then everyone else in TMDB's order.
	rank := func(job string) int {
		if i := slices.Index(crewPriority, job); i >= 0 {
			return i
		}
		return len(crewPriority)
	}
	crew := slices.Clone(d.Credits.Crew)
	slices.SortStableFunc(crew, func(x, y tmdbCrewCredit) int { return cmp.Compare(rank(x.Job), rank(y.Job)) })
	for _, c := range crew {
		addCrew(c.ID, c.Job, c.Department, c.Name, c.ProfilePath)
	}
	for _, c := range d.Credits.Cast {
		if name := clip(c.Name, 120); name != "" && len(v.Cast) < discoverCastLimit {
			id := c.ID
			if !validTMDBID(id) {
				id = 0
			}
			v.Cast = append(v.Cast, discoverCast{ID: id, Name: name, Character: clip(c.Character, 120), profile: tmdbImage(c.ProfilePath, "w185")})
		}
	}
	for _, video := range d.Videos.Results {
		if video.Site == "YouTube" && video.Type == "Trailer" && youtubeKey.MatchString(video.Key) && (v.TrailerURL == nil || video.Official) {
			link := "https://www.youtube.com/watch?v=" + video.Key
			v.TrailerURL = &link
		}
	}
	if imdbID.MatchString(d.ExternalIDs.IMDBID) {
		id := d.ExternalIDs.IMDBID
		v.IMDBID = &id
	}
	return v
}

// tmdbTitleDetails reads one movie or show from TMDB (cached).
func (a *App) tmdbTitleDetails(ctx context.Context, kind string, id int64) (discoverDetails, error) {
	body, err := a.tmdb.get(ctx, "/"+kind+"/"+strconv.FormatInt(id, 10), url.Values{"append_to_response": {"external_ids,credits,videos,recommendations,keywords,watch/providers"}, "language": {tmdbLanguage}}, discoverDetailsTTL)
	if err != nil {
		return discoverDetails{}, err
	}
	var d tmdbDetails
	if json.Unmarshal(body, &d) != nil || d.ID != id {
		return discoverDetails{}, errTMDBUnavailable
	}
	if d.Adult {
		return discoverDetails{}, errTMDBNotFound
	}
	return detailsFromTMDB(kind, d), nil
}

// discoverDetailsHandler serves GET /api/discover/movie/{tmdb} and
// /api/discover/tv/{tmdb}. Details need TMDB; without it the screen shows
// what the search result already had.
func (a *App) discoverDetailsHandler(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, session, ok := a.discoverPrincipal(w, r)
		if !ok {
			return
		}
		id, err := strconv.ParseInt(r.PathValue("tmdb"), 10, 64)
		if err != nil || id < 1 || id > 2147483648 {
			fail(w, 400, "INVALID_TITLE", "Invalid TMDB ID")
			return
		}
		// A show's TVDB ID lets Sonarr answer when TMDB can't.
		var tvdb *int64
		if raw := r.URL.Query().Get("tvdb"); raw != "" {
			n, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || n < 1 || n > 2147483648 || kind != "tv" {
				fail(w, 400, "INVALID_TITLE", "Invalid TVDB ID")
				return
			}
			tvdb = &n
		}
		// Streaming services differ by country; the page sends the viewer's.
		region := r.URL.Query().Get("region")
		if region == "" {
			region = defaultRegion
		}
		if !watchRegion.MatchString(region) {
			fail(w, 400, "INVALID_REGION", "Invalid region")
			return
		}
		v, source, err := a.titleDetails(r.Context(), kind, id, tvdb)
		switch {
		case errors.Is(err, errTMDBNotFound):
			fail(w, 404, "TITLE_NOT_FOUND", "No such title")
			return
		case errors.Is(err, errTMDBOff):
			fail(w, 503, "TMDB_UNAVAILABLE", "Title details need TMDB, or an Arr app that takes requests")
			return
		case err != nil:
			fail(w, 503, "TMDB_UNAVAILABLE", "TMDB can't be reached right now")
			return
		}
		if err := a.fillAvailability(r.Context(), actor, session, append([]*discoverTitle{&v.discoverTitle}, v.Recommendations...)); err != nil {
			domainError(w, err)
			return
		}
		if v.Blocked && !actor.can("block_titles") {
			fail(w, 404, "TITLE_NOT_FOUND", "No such title")
			return
		}
		v.BlockedReason = v.blockedReason
		v.Recommendations = visibleTitles(actor, slices.Clone(v.Recommendations))
		if kind == "tv" && len(v.Seasons) > 0 {
			have, err := a.catalogueSeasons(r.Context(), v.TMDBID, v.TVDBID, false)
			if err != nil {
				domainError(w, err)
				return
			}
			have4K, err := a.catalogueSeasons(r.Context(), v.TMDBID, v.TVDBID, true)
			if err != nil {
				domainError(w, err)
				return
			}
			// The seasons may be shared with the details cache.
			v.Seasons = slices.Clone(v.Seasons)
			for i := range v.Seasons {
				v.Seasons[i].Available = seasonAvailable(have, v.Seasons[i])
				v.Seasons[i].Available4K = seasonAvailable(have4K, v.Seasons[i])
			}
		}
		now := time.Now()
		v.BackdropURL = a.discoverImageURL(session, v.backdrop, now)
		for i := range v.Cast {
			v.Cast[i].ProfileURL = a.discoverImageURL(session, v.Cast[i].profile, now)
		}
		// The crew may be shared with the details cache.
		v.Crew = slices.Clone(v.Crew)
		for i := range v.Crew {
			v.Crew[i].ProfileURL = a.discoverImageURL(session, v.Crew[i].profile, now)
		}
		v.Streaming = []discoverProvider{}
		for _, p := range v.providers[region] {
			p.LogoURL = a.discoverImageURL(session, p.logo, now)
			v.Streaming = append(v.Streaming, p)
		}
		if v.Collection != nil {
			c := *v.Collection
			c.BackdropURL = a.discoverImageURL(session, c.backdrop, now)
			v.Collection = &c
		}
		// Radarr and Sonarr have no tags or countries.
		if v.Keywords == nil {
			v.Keywords = []discoverKeyword{}
		}
		if v.Countries == nil {
			v.Countries = []string{}
		}
		respond(w, 200, map[string]any{"title": v, "source": source})
	}
}

type discoverCollection struct {
	ID          int64            `json:"id"`
	Name        string           `json:"name"`
	Overview    string           `json:"overview"`
	PosterURL   *string          `json:"poster_url"`
	BackdropURL *string          `json:"backdrop_url"`
	Parts       []*discoverTitle `json:"parts"`
}

// discoverCollectionHandler serves GET /api/discover/collection/{collection}:
// a movie series from TMDB, oldest first, with where each movie already is.
func (a *App) discoverCollectionHandler(w http.ResponseWriter, r *http.Request) {
	actor, session, ok := a.discoverPrincipal(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("collection"), 10, 64)
	if err != nil || id < 1 || id > 2147483648 {
		fail(w, 400, "INVALID_COLLECTION", "Invalid collection ID")
		return
	}
	body, err := a.tmdb.get(r.Context(), "/collection/"+strconv.FormatInt(id, 10), url.Values{"language": {tmdbLanguage}}, discoverDetailsTTL)
	var c struct {
		ID           int64           `json:"id"`
		Name         string          `json:"name"`
		Overview     string          `json:"overview"`
		PosterPath   string          `json:"poster_path"`
		BackdropPath string          `json:"backdrop_path"`
		Parts        json.RawMessage `json:"parts"`
	}
	var parts []*discoverTitle
	if err == nil {
		if json.Unmarshal(body, &c) != nil || c.ID != id || clip(c.Name, 200) == "" {
			err = errTMDBUnavailable
		} else if len(c.Parts) > 0 {
			parts, _, err = tmdbTitles([]byte(`{"results":`+string(c.Parts)+`}`), "movie")
		}
	}
	switch {
	case errors.Is(err, errTMDBNotFound):
		fail(w, 404, "COLLECTION_NOT_FOUND", "No such collection")
		return
	case errors.Is(err, errTMDBOff):
		fail(w, 503, "TMDB_UNAVAILABLE", "Collections need TMDB, which isn't set up")
		return
	case err != nil:
		fail(w, 503, "TMDB_UNAVAILABLE", "TMDB can't be reached right now")
		return
	}
	if parts == nil {
		parts = []*discoverTitle{}
	}
	// Oldest first; unreleased movies without a year go last.
	slices.SortStableFunc(parts, func(x, y *discoverTitle) int {
		if x.Year == nil || y.Year == nil {
			return cmp.Compare(boolRank(x.Year == nil), boolRank(y.Year == nil))
		}
		return cmp.Compare(*x.Year, *y.Year)
	})
	if err := a.fillAvailability(r.Context(), actor, session, parts); err != nil {
		domainError(w, err)
		return
	}
	parts = visibleTitles(actor, parts)
	now := time.Now()
	respond(w, 200, map[string]any{"collection": discoverCollection{ID: c.ID, Name: clip(c.Name, 200), Overview: clip(c.Overview, 2000),
		PosterURL: a.discoverImageURL(session, tmdbImage(c.PosterPath, "w342"), now), BackdropURL: a.discoverImageURL(session, tmdbImage(c.BackdropPath, "w1280"), now), Parts: parts}})
}

// discoverImage serves GET /api/discover/images?p=&s=&e=&g=. The link is
// signed for one session and picture; the session is rechecked on every
// fetch, and only the fixed image hosts are contacted.
func (a *App) discoverImage(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	ref, session, signature := query.Get("p"), query.Get("s"), query.Get("g")
	expires, expErr := strconv.ParseInt(query.Get("e"), 10, 64)
	now := time.Now()
	if !validImageRef(ref) || expErr != nil || session == "" || len(session) > 128 || expires < now.Unix() || expires > now.Add(catalogueImageTTL+imageLinkStep+time.Minute).Unix() ||
		!hmac.Equal([]byte(signature), []byte(a.signDiscoverImage(session, ref, expires))) {
		w.Header().Set("Cache-Control", "no-store")
		fail(w, 403, "IMAGE_LINK_INVALID", "This image link is invalid or expired")
		return
	}
	var active bool
	err := a.store.reader.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM app_sessions s JOIN user_accounts u ON u.uuid=s.user_uuid WHERE s.id=? AND s.refresh_expires_at>? AND u.is_active=1)`, session, utcTimestamp(now)).Scan(&active)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		domainError(w, err)
		return
	}
	if !active {
		w.Header().Set("Cache-Control", "no-store")
		fail(w, 403, "IMAGE_LINK_INVALID", "This image link is invalid or expired")
		return
	}
	catalogue := catalogueOfImage(ref).server
	key := imageCacheKey{server: catalogue, purpose: "discover", external: ref}
	kind, body, hit := a.imageCache.get(key, now)
	if !hit {
		kind, body, err = a.imageCache.coalesce(r.Context(), key, now, func(fetchCtx context.Context) (string, []byte, error) {
			// A catalogue's picture doesn't change at its path, so a copy
			// on disk is served for as long as the cache keeps it.
			var diskVersion uint64
			disk := a.diskImages != nil && a.diskImages.keeps(catalogue)
			if disk {
				if kind, body, ok := a.diskImages.get(key, time.Now()); ok {
					return kind, body, nil
				}
				diskVersion = a.diskImages.generation(catalogue)
			}
			release, slotErr := a.acquireImageSlot(fetchCtx, imageSlotWait)
			if slotErr != nil {
				return "", nil, slotErr
			}
			defer release()
			upstreamCtx, cancel := context.WithTimeout(fetchCtx, 10*time.Second)
			defer cancel()
			kind, body, err := a.fetchDiscoverImage(upstreamCtx, ref)
			if err == nil && disk {
				a.keepDiscoverImage(fetchCtx, key, kind, body, diskVersion)
			}
			return kind, body, err
		})
		if err != nil {
			if r.Context().Err() != nil {
				return
			}
			if errors.Is(err, errImageProxyBusy) {
				w.Header().Set("Retry-After", "1")
				fail(w, 503, "IMAGE_PROXY_BUSY", "Too many image requests are in progress")
				return
			}
			fail(w, 502, "IMAGE_UNAVAILABLE", "The picture couldn't be loaded")
			return
		}
	}
	// Pictures are public artwork; the link itself expires.
	w.Header().Set("Cache-Control", "private, max-age=1800")
	w.Header().Set("Content-Type", kind)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(body)
}

// keepDiscoverImage writes a Discover picture to the disk image cache
// under the current cache limits. A failed write only costs a later fetch.
func (a *App) keepDiscoverImage(ctx context.Context, key imageCacheKey, kind string, body []byte, version uint64) {
	policy, err := a.imageCachePolicy(ctx)
	if err == nil {
		err = a.diskImages.put(key, "", "", kind, body, time.Now(), policy, version)
	}
	if err != nil {
		a.logger.Warn("Image cache write failed", "purpose", "discover", "error", err)
	}
}

func (a *App) fetchDiscoverImage(ctx context.Context, ref string) (string, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.tmdb.imageURL(ref), nil)
	if err != nil {
		return "", nil, err
	}
	response, err := a.tmdb.http.Do(req)
	if err != nil {
		return "", nil, err
	}
	defer response.Body.Close()
	kind, _, _ := strings.Cut(response.Header.Get("Content-Type"), ";")
	kind = strings.ToLower(strings.TrimSpace(kind))
	if response.StatusCode != 200 || kind != "image/jpeg" && kind != "image/png" && kind != "image/webp" {
		return "", nil, errors.New("unexpected image response")
	}
	const limit = 8 << 20
	body, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil || len(body) == 0 || len(body) > limit {
		return "", nil, errors.New("unexpected image body")
	}
	return kind, body, nil
}

type discoverEpisode struct {
	Number   int     `json:"episode_number"`
	Name     string  `json:"name"`
	Overview string  `json:"overview"`
	AirDate  *string `json:"air_date"`
	Runtime  *int    `json:"runtime"`
	StillURL *string `json:"still_url"`
	// Available is true when a media server has the episode.
	Available bool `json:"available"`
}

type discoverSeasonDetails struct {
	Number   int               `json:"season_number"`
	Name     string            `json:"name"`
	Overview string            `json:"overview"`
	AirDate  *string           `json:"air_date"`
	Episodes []discoverEpisode `json:"episodes"`
}

// catalogueEpisodes returns the episode numbers of one season that a media
// server has, matched by the show's TMDB or TVDB ID.
func (a *App) catalogueEpisodes(ctx context.Context, tmdb int64, tvdb *int64, season int) (map[int]bool, error) {
	var tvdbID any
	if tvdb != nil {
		tvdbID = *tvdb
	}
	rows, err := a.store.reader.QueryContext(ctx, `SELECT DISTINCT e.episode_number FROM media_items e
	 JOIN media_items show ON show.library_id=e.library_id AND show.external_id=e.parent_id AND show.parent_id IS NULL JOIN media_libraries l ON l.id=e.library_id JOIN media_servers s ON s.id=l.server_id
	 JOIN provider_settings p ON p.provider_id=s.service_type
	 WHERE e.item_type='episode' AND e.season_number=? AND e.episode_number IS NOT NULL AND show.item_type IN ('show','series') AND (show.tmdb_id=? OR show.tvdb_id=?)
	  AND l.is_available=1 AND s.is_active=1 AND p.enabled=1`, season, tmdb, tvdbID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	have := map[int]bool{}
	for rows.Next() {
		var n int
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		have[n] = true
	}
	return have, rows.Err()
}

// discoverSeasonHandler serves GET /api/discover/tv/{tmdb}/season/{season}:
// one season's episodes from TMDB, each marked when a media server has it.
func (a *App) discoverSeasonHandler(w http.ResponseWriter, r *http.Request) {
	_, session, ok := a.discoverPrincipal(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("tmdb"), 10, 64)
	if err != nil || id < 1 || id > 2147483648 {
		fail(w, 400, "INVALID_TITLE", "Invalid TMDB ID")
		return
	}
	number, err := strconv.Atoi(r.PathValue("season"))
	if err != nil || number < 0 || number > 1000 {
		fail(w, 400, "INVALID_SEASON", "Invalid season")
		return
	}
	var tvdb *int64
	if raw := r.URL.Query().Get("tvdb"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 1 || n > 2147483648 {
			fail(w, 400, "INVALID_TITLE", "Invalid TVDB ID")
			return
		}
		tvdb = &n
	}
	body, err := a.tmdb.get(r.Context(), "/tv/"+strconv.FormatInt(id, 10)+"/season/"+strconv.Itoa(number), url.Values{"language": {tmdbLanguage}}, discoverDetailsTTL)
	var s struct {
		Number   *int   `json:"season_number"`
		Name     string `json:"name"`
		Overview string `json:"overview"`
		AirDate  string `json:"air_date"`
		Episodes []struct {
			Number    int    `json:"episode_number"`
			Name      string `json:"name"`
			Overview  string `json:"overview"`
			AirDate   string `json:"air_date"`
			Runtime   int    `json:"runtime"`
			StillPath string `json:"still_path"`
		} `json:"episodes"`
	}
	if err == nil && (json.Unmarshal(body, &s) != nil || s.Number == nil || *s.Number != number) {
		err = errTMDBUnavailable
	}
	switch {
	case errors.Is(err, errTMDBNotFound):
		fail(w, 404, "SEASON_NOT_FOUND", "No such season")
		return
	case errors.Is(err, errTMDBOff):
		fail(w, 503, "TMDB_UNAVAILABLE", "Episodes need TMDB, which isn't set up")
		return
	case err != nil:
		fail(w, 503, "TMDB_UNAVAILABLE", "TMDB can't be reached right now")
		return
	}
	have, err := a.catalogueEpisodes(r.Context(), id, tvdb, number)
	if err != nil {
		domainError(w, err)
		return
	}
	date := func(raw string) *string {
		if !airDate.MatchString(raw) {
			return nil
		}
		return &raw
	}
	v := discoverSeasonDetails{Number: number, Name: clip(s.Name, 120), Overview: clip(s.Overview, 2000), AirDate: date(s.AirDate), Episodes: []discoverEpisode{}}
	now := time.Now()
	for _, e := range s.Episodes {
		if e.Number < 0 || e.Number > 10000 || len(v.Episodes) >= 500 {
			continue
		}
		episode := discoverEpisode{Number: e.Number, Name: clip(e.Name, 200), Overview: clip(e.Overview, 2000), AirDate: date(e.AirDate), Available: have[e.Number],
			StillURL: a.discoverImageURL(session, tmdbImage(e.StillPath, "w342"), now)}
		if e.Runtime > 0 && e.Runtime < 2000 {
			runtime := e.Runtime
			episode.Runtime = &runtime
		}
		v.Episodes = append(v.Episodes, episode)
	}
	respond(w, 200, map[string]any{"season": v})
}

// discoverKeywordHandler serves GET /api/discover/keyword/{keyword}?type=&page=:
// the movies or shows TMDB tags with one keyword, most popular first.
func (a *App) discoverKeywordHandler(w http.ResponseWriter, r *http.Request) {
	actor, session, ok := a.discoverPrincipal(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("keyword"), 10, 64)
	kind, page := r.URL.Query().Get("type"), 1
	if raw := r.URL.Query().Get("page"); raw != "" && err == nil {
		page, err = strconv.Atoi(raw)
	}
	if err != nil || !validTMDBID(id) || kind != "movie" && kind != "tv" || page < 1 || page > 500 {
		fail(w, 400, "INVALID_KEYWORD", "Invalid tag, type or page")
		return
	}
	idText := strconv.FormatInt(id, 10)
	body, err := a.tmdb.get(r.Context(), "/keyword/"+idText, url.Values{}, discoverDetailsTTL)
	var keyword tmdbKeyword
	if err == nil && (json.Unmarshal(body, &keyword) != nil || keyword.ID != id || clip(keyword.Name, 60) == "") {
		err = errTMDBUnavailable
	}
	var titles []*discoverTitle
	pages := 1
	if err == nil {
		body, err = a.tmdb.get(r.Context(), "/discover/"+kind, url.Values{"with_keywords": {idText}, "page": {strconv.Itoa(page)}, "include_adult": {"false"},
			"sort_by": {"popularity.desc"}, "language": {tmdbLanguage}}, discoverListTTL)
		if err == nil {
			titles, pages, err = tmdbTitles(body, kind)
		}
	}
	switch {
	case errors.Is(err, errTMDBNotFound):
		fail(w, 404, "KEYWORD_NOT_FOUND", "No such tag")
		return
	case errors.Is(err, errTMDBOff):
		fail(w, 503, "TMDB_UNAVAILABLE", "Tags need TMDB, which isn't set up")
		return
	case err != nil:
		fail(w, 503, "TMDB_UNAVAILABLE", "TMDB can't be reached right now")
		return
	}
	if err := a.fillAvailability(r.Context(), actor, session, titles); err != nil {
		domainError(w, err)
		return
	}
	titles = visibleTitles(actor, titles)
	respond(w, 200, map[string]any{"keyword": discoverKeyword{ID: id, Name: clip(keyword.Name, 60)}, "page": page, "total_pages": pages, "results": titles})
}

// discoverPerson is an actor's or crew member's page: who they are and the
// titles they worked on.
type discoverPerson struct {
	ID           int64    `json:"id"`
	Name         string   `json:"name"`
	Biography    string   `json:"biography"`
	Birthday     *string  `json:"birthday"`
	Deathday     *string  `json:"deathday"`
	PlaceOfBirth string   `json:"place_of_birth"`
	KnownFor     string   `json:"known_for_department"`
	AlsoKnownAs  []string `json:"also_known_as"`
	ProfileURL   *string  `json:"profile_url"`
	IMDBID       *string  `json:"imdb_id"`
	// Cast and Crew list each title once, most voted first; Role joins the
	// person's characters or jobs on it.
	Cast []discoverCredit `json:"cast"`
	Crew []discoverCredit `json:"crew"`
	// Backdrops of the titles the page shows first, for its header.
	Backdrops []string `json:"backdrops"`
}

type discoverCredit struct {
	*discoverTitle
	Role     string `json:"role"`
	votes    int
	backdrop string
}

type tmdbPersonCredit struct {
	tmdbSearchResult
	Character    string `json:"character"`
	Job          string `json:"job"`
	VoteCount    int    `json:"vote_count"`
	BackdropPath string `json:"backdrop_path"`
}

// discoverPersonBackdrops is how many backdrops a person's page header fades
// through.
const discoverPersonBackdrops = 6

const discoverPersonCreditLimit = 200

var imdbPerson = regexp.MustCompile(`^nm[0-9]{6,10}$`)

// personCredits lists each movie or show once, joining the roles, most voted
// first.
func personCredits(credits []tmdbPersonCredit, role func(tmdbPersonCredit) string) []discoverCredit {
	list := []discoverCredit{}
	seen := map[string]int{}
	for _, c := range credits {
		t := titleFromTMDB(c.tmdbSearchResult)
		if t == nil {
			continue
		}
		name := clip(role(c), 120)
		key := t.MediaType + ":" + strconv.FormatInt(t.TMDBID, 10)
		if i, ok := seen[key]; ok {
			if name != "" && len(list[i].Role) < 300 && !slices.Contains(strings.Split(list[i].Role, ", "), name) {
				list[i].Role = strings.TrimPrefix(list[i].Role+", "+name, ", ")
			}
			continue
		}
		if len(list) >= discoverPersonCreditLimit {
			continue
		}
		seen[key] = len(list)
		list = append(list, discoverCredit{discoverTitle: t, Role: name, votes: c.VoteCount, backdrop: tmdbImage(c.BackdropPath, "w1280")})
	}
	slices.SortStableFunc(list, func(x, y discoverCredit) int { return cmp.Compare(y.votes, x.votes) })
	return list
}

// discoverPersonHandler serves GET /api/discover/person/{person}.
func (a *App) discoverPersonHandler(w http.ResponseWriter, r *http.Request) {
	actor, session, ok := a.discoverPrincipal(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("person"), 10, 64)
	if err != nil || !validTMDBID(id) {
		fail(w, 400, "INVALID_PERSON", "Invalid person ID")
		return
	}
	body, err := a.tmdb.get(r.Context(), "/person/"+strconv.FormatInt(id, 10), url.Values{"append_to_response": {"combined_credits"}, "language": {tmdbLanguage}}, discoverDetailsTTL)
	var p struct {
		ID           int64    `json:"id"`
		Name         string   `json:"name"`
		Biography    string   `json:"biography"`
		Birthday     string   `json:"birthday"`
		Deathday     string   `json:"deathday"`
		PlaceOfBirth string   `json:"place_of_birth"`
		KnownFor     string   `json:"known_for_department"`
		AlsoKnownAs  []string `json:"also_known_as"`
		ProfilePath  string   `json:"profile_path"`
		IMDBID       string   `json:"imdb_id"`
		Adult        bool     `json:"adult"`
		Credits      struct {
			Cast []tmdbPersonCredit `json:"cast"`
			Crew []tmdbPersonCredit `json:"crew"`
		} `json:"combined_credits"`
	}
	if err == nil && (json.Unmarshal(body, &p) != nil || p.ID != id || clip(p.Name, 120) == "") {
		err = errTMDBUnavailable
	}
	if err == nil && p.Adult {
		err = errTMDBNotFound
	}
	switch {
	case errors.Is(err, errTMDBNotFound):
		fail(w, 404, "PERSON_NOT_FOUND", "No such person")
		return
	case errors.Is(err, errTMDBOff):
		fail(w, 503, "TMDB_UNAVAILABLE", "People need TMDB, which isn't set up")
		return
	case err != nil:
		fail(w, 503, "TMDB_UNAVAILABLE", "TMDB can't be reached right now")
		return
	}
	person := discoverPerson{ID: id, Name: clip(p.Name, 120), Biography: clip(p.Biography, 10000), PlaceOfBirth: clip(p.PlaceOfBirth, 200),
		KnownFor: clip(p.KnownFor, 60), AlsoKnownAs: []string{},
		Cast: personCredits(p.Credits.Cast, func(c tmdbPersonCredit) string { return c.Character }),
		Crew: personCredits(p.Credits.Crew, func(c tmdbPersonCredit) string { return c.Job })}
	for _, date := range []struct {
		raw  string
		into **string
	}{{p.Birthday, &person.Birthday}, {p.Deathday, &person.Deathday}} {
		if airDate.MatchString(date.raw) {
			value := date.raw
			*date.into = &value
		}
	}
	for _, name := range p.AlsoKnownAs {
		if name = clip(name, 120); name != "" && len(person.AlsoKnownAs) < 10 && !slices.Contains(person.AlsoKnownAs, name) {
			person.AlsoKnownAs = append(person.AlsoKnownAs, name)
		}
	}
	if imdbPerson.MatchString(p.IMDBID) {
		value := p.IMDBID
		person.IMDBID = &value
	}
	titles := []*discoverTitle{}
	for _, c := range append(slices.Clone(person.Cast), person.Crew...) {
		titles = append(titles, c.discoverTitle)
	}
	if err := a.fillAvailability(r.Context(), actor, session, titles); err != nil {
		domainError(w, err)
		return
	}
	if !actor.can("block_titles") {
		blocked := func(c discoverCredit) bool { return c.Blocked }
		person.Cast, person.Crew = slices.DeleteFunc(person.Cast, blocked), slices.DeleteFunc(person.Crew, blocked)
	}
	now := time.Now()
	person.ProfileURL = a.discoverImageURL(session, tmdbImage(p.ProfilePath, "w342"), now)
	// The header shows the titles in the page's order: an actor's roles first.
	shown := append(slices.Clone(person.Cast), person.Crew...)
	if person.KnownFor != "Acting" {
		shown = append(slices.Clone(person.Crew), person.Cast...)
	}
	person.Backdrops = []string{}
	seenBackdrops := map[string]bool{}
	for _, c := range shown {
		if c.backdrop == "" || seenBackdrops[c.backdrop] || len(person.Backdrops) >= discoverPersonBackdrops {
			continue
		}
		seenBackdrops[c.backdrop] = true
		if link := a.discoverImageURL(session, c.backdrop, now); link != nil {
			person.Backdrops = append(person.Backdrops, *link)
		}
	}
	respond(w, 200, map[string]any{"person": person})
}
