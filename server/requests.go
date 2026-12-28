package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Requests: a signed-in account with Request Movies, Request Series or Request
// Music asks for a title. A title already on a media server is refused, and so
// is a movie, season or album someone already asked for. Anyone who could request it may follow an
// open request instead: they get its notices and see it with their own
// requests, but it stays the maker's. Members only ever see their own
// requests, never who else asked.

const requestAccountLimit = 30 // new requests per account per hour

var requestPermissionFor = map[string]string{"movie": "request_movies", "tv": "request_series", "album": "request_music"}

// request4KPermissionFor is the extra permission a 4K request needs; albums
// have no 4K.
var request4KPermissionFor = map[string]string{"movie": "request_4k_movies", "tv": "request_4k_series"}

// openRequestStatuses are the states that still block a duplicate.
const openRequestStatuses = `('pending','approved','processing')`

var (
	errAlreadyAvailable = errors.New("title already available")
	errUnknownSeason    = errors.New("season not listed by TMDB")
	errNo4KApp          = errors.New("no default 4K app")
)

// shownPermissions leaves out request permissions for kinds of request
// Discover doesn't take now, so members aren't offered what they can't use.
func shownPermissions(ctx context.Context, db queryRower, held []string) ([]string, error) {
	if len(held) == 0 {
		return []string{}, nil
	}
	feature, err := readDiscoverSettings(ctx, db)
	if err != nil {
		return nil, err
	}
	shown := []string{}
	for _, name := range held {
		offered := true
		switch name {
		case "request_movies", "auto_approve_movies":
			offered = feature.allows("movie")
		case "request_series", "auto_approve_series":
			offered = feature.allows("tv")
		case "request_music", "auto_approve_music":
			offered = feature.allows("album")
		case "request_4k_movies", "auto_approve_4k_movies":
			offered = feature.allows4K("movie")
		case "request_4k_series", "auto_approve_4k_series":
			offered = feature.allows4K("tv")
		case "request_for_others", "advanced_requests":
			offered = feature.allows("movie") || feature.allows("tv") || feature.allows("album")
		case "manage_requests", "view_requests", "review_requests", "delete_requests", "remove_requested_media":
			offered = feature.reviewable()
		}
		if offered {
			shown = append(shown, name)
		}
	}
	return shown, nil
}

// requireRequestPermission checks, from current grants (its roles' and
// @everyone's), that an active account may request this kind of title. Media
// server sign-ins without a MUM password count; Administrator counts only with
// a password, as everywhere else. A 4K request also needs the kind's 4K
// permission and a default 4K server (errNo4KApp).
func requireRequestPermission(ctx context.Context, db queryRower, user, kind string, fourK bool) error {
	feature, err := readDiscoverSettings(ctx, db)
	if err != nil {
		return err
	}
	if !feature.allows(kind) {
		return ErrForbidden
	}
	if fourK && !feature.allows4K(kind) {
		return errNo4KApp
	}
	if err := requirePermission(ctx, db, user, requestPermissionFor[kind]); err != nil || !fourK {
		return err
	}
	return requirePermission(ctx, db, user, request4KPermissionFor[kind])
}

// catalogueSeasons counts the episodes each season of a show has across the
// catalogue, matched by TMDB or TVDB ID. An episode's parent_id is its show's
// external ID in the same library. With fourK only 4K episodes count.
func (a *App) catalogueSeasons(ctx context.Context, tmdb int64, tvdb *int64, fourK bool) (map[int]int, error) {
	var tvdbID any
	if tvdb != nil {
		tvdbID = *tvdb
	}
	rows, err := a.store.reader.QueryContext(ctx, `SELECT e.season_number,count(DISTINCT e.episode_number) FROM media_items e
	 JOIN media_items show ON show.library_id=e.library_id AND show.external_id=e.parent_id AND show.parent_id IS NULL JOIN media_libraries l ON l.id=e.library_id JOIN media_servers s ON s.id=l.server_id
	 JOIN provider_settings p ON p.provider_id=s.service_type
	 WHERE e.item_type='episode' AND e.season_number IS NOT NULL AND show.item_type IN ('show','series') AND (show.tmdb_id=? OR show.tvdb_id=?)
	  AND l.is_available=1 AND s.is_active=1 AND p.enabled=1 AND (?=0 OR `+is4KSQL("e")+`)
	 GROUP BY e.season_number`, tmdb, tvdbID, fourK)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seasons := map[int]int{}
	for rows.Next() {
		var season, episodes int
		if err := rows.Scan(&season, &episodes); err != nil {
			return nil, err
		}
		seasons[season] = episodes
	}
	return seasons, rows.Err()
}

// seasonAvailable reports whether the catalogue has every episode TMDB lists.
func seasonAvailable(have map[int]int, season discoverSeason) bool {
	return season.Episodes > 0 && have[season.Number] >= season.Episodes
}

type mediaRequestView struct {
	ID            int64   `json:"id"`
	MediaType     string  `json:"media_type"`
	TMDBID        *int64  `json:"tmdb_id"`  // movies and shows
	AlbumID       *string `json:"album_id"` // albums: the MusicBrainz ID
	Title         string  `json:"title"`
	Artist        *string `json:"artist"` // albums
	Year          *int    `json:"year"`
	PosterURL     *string `json:"poster_url"`
	Seasons       []int   `json:"seasons"`
	Is4K          bool    `json:"is_4k"`
	Status        string  `json:"status"`
	DeclineReason *string `json:"decline_reason"`
	// Mine is true for the account that made the request; Following for
	// accounts that asked for the same title later.
	Mine      bool   `json:"mine"`
	Following bool   `json:"following"`
	Followers int    `json:"followers"`
	Revision  int64  `json:"revision"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
	// Download is what its Arr app is downloading for a sent request,
	// when it said so in the last few minutes.
	Download *requestDownloadView `json:"download"`
	// DownloadStage is how far the Arr app is: downloading, downloaded but in
	// no library yet, or neither.
	DownloadStage *string `json:"download_stage"`
}

// readRequests returns up to limit requests matching where, by when they were
// made: newest first, or the other way around.
func (a *App) readRequests(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, viewer, session string, limit int, f requestFilters) ([]mediaRequestView, error) {
	order := "DESC"
	if f.oldest {
		order = "ASC"
	}
	since := downloadStageSince(time.Now())
	rows, err := q.QueryContext(ctx, `SELECT r.id,t.media_type,t.tmdb_id,t.album_id,t.artist,t.title,t.year,coalesce(t.poster,''),r.status,r.decline_reason,r.requested_by=?,
	 EXISTS(SELECT 1 FROM media_request_followers f WHERE f.request_id=r.id AND f.user_uuid=?),
	 (SELECT count(*) FROM media_request_followers f WHERE f.request_id=r.id),
	 coalesce((SELECT group_concat(season_number) FROM (SELECT season_number FROM media_request_seasons s WHERE s.request_id=r.id ORDER BY season_number)),''),
	 r.revision,r.created_at,r.updated_at,r.is_4k,d.size,d.size_left,d.downloads,d.state,d.eta,`+downloadStageSQL+`
	 FROM media_requests r JOIN request_titles t ON t.id=r.title_id
	 LEFT JOIN request_downloads d ON d.request_id=r.id AND r.status='processing' AND d.seen_at>?
	 WHERE `+f.where+` ORDER BY r.created_at `+order+`,r.id `+order+` LIMIT ?`, append(append([]any{viewer, viewer, since, since}, f.args...), limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := time.Now()
	views := []mediaRequestView{}
	for rows.Next() {
		var v mediaRequestView
		var year sql.NullInt64
		var poster, seasons, stage string
		var reason sql.NullString
		var size, sizeLeft, downloads sql.NullInt64
		var state, eta sql.NullString
		if err := rows.Scan(&v.ID, &v.MediaType, &v.TMDBID, &v.AlbumID, &v.Artist, &v.Title, &year, &poster, &v.Status, &reason, &v.Mine, &v.Following, &v.Followers, &seasons, &v.Revision, &v.CreatedAt, &v.UpdatedAt, &v.Is4K,
			&size, &sizeLeft, &downloads, &state, &eta, &stage); err != nil {
			return nil, err
		}
		v.Download = downloadView(size, sizeLeft, downloads, state, eta)
		v.DownloadStage = stageView(stage)
		if year.Valid {
			y := int(year.Int64)
			v.Year = &y
		}
		if reason.Valid {
			v.DeclineReason = &reason.String
		}
		if validImageRef(poster) {
			v.PosterURL = a.discoverImageURL(session, poster, now)
		}
		v.Seasons = []int{}
		for part := range strings.SplitSeq(seasons, ",") {
			if n, err := strconv.Atoi(part); err == nil {
				v.Seasons = append(v.Seasons, n)
			}
		}
		views = append(views, v)
	}
	return views, rows.Err()
}

type requestInput struct {
	titleRef
	Seasons    []int `json:"seasons"`
	AllSeasons bool  `json:"all_seasons"`
	// TVDBID lets Sonarr describe a show when TMDB can't.
	TVDBID *int64 `json:"tvdb_id"`
	// Is4K asks for the title in 4K, from the default 4K server.
	Is4K bool `json:"is_4k"`
	// OnBehalfOf requests for someone else, with the request_for_others
	// permission, for a person who could request the title themselves: the
	// request is that person's, and the audit says who made it.
	OnBehalfOf *string `json:"on_behalf_of"`
	// IgnoreLimit lets an administrator go past the person's request limit.
	IgnoreLimit bool `json:"ignore_limit"`
	// Options, with advanced_requests, choose the server and how it adds the
	// title; approving starts from them.
	Options *approvalOptions `json:"options"`
}

// autoApprovePermissionFor lets a person's requests of a kind skip review.
var autoApprovePermissionFor = map[string]string{"movie": "auto_approve_movies", "tv": "auto_approve_series", "album": "auto_approve_music"}

// autoApprove4KPermissionFor does the same for 4K requests.
var autoApprove4KPermissionFor = map[string]string{"movie": "auto_approve_4k_movies", "tv": "auto_approve_4k_series"}

// autoApproves reports, inside the write, whether a new request by actor is
// approved straight away: they hold the kind's auto-approve permission and
// there's an Arr app to send it to (the chosen one, or the default).
func autoApproves(ctx context.Context, tx *sql.Tx, actor string, in requestInput) (bool, error) {
	permission := autoApprovePermissionFor[in.MediaType]
	if in.Is4K {
		permission = autoApprove4KPermissionFor[in.MediaType]
	}
	switch err := requirePermission(ctx, tx, actor, permission); {
	case errors.Is(err, ErrForbidden):
		return false, nil
	case err != nil:
		return false, err
	}
	if in.Options != nil {
		return true, nil // the chosen server was checked in this transaction
	}
	switch err := requireArrReady(ctx, tx, in.MediaType, in.Is4K); {
	case errors.Is(err, errArrNotSetUp):
		return false, nil
	case err != nil:
		return false, err
	}
	return true, nil
}

func (in requestInput) valid() bool {
	if in.OnBehalfOf != nil && !uuidPattern.MatchString(*in.OnBehalfOf) || in.Options != nil && !in.Options.valid() {
		return false
	}
	if !in.titleRef.valid() || in.TVDBID != nil && (in.MediaType != "tv" || !validTMDBID(*in.TVDBID)) {
		return false
	}
	switch in.MediaType {
	case "movie":
		return len(in.Seasons) == 0 && !in.AllSeasons
	case "album":
		return len(in.Seasons) == 0 && !in.AllSeasons && !in.Is4K
	case "tv":
		if len(in.Seasons) > 100 || in.AllSeasons == (len(in.Seasons) > 0) {
			return false
		}
		for i, n := range in.Seasons {
			if n < 0 || n > 1000 || slices.Contains(in.Seasons[:i], n) {
				return false
			}
		}
		return true
	}
	return false
}

// wantedSeasons picks the seasons to request: the chosen ones, or every
// regular season for the whole show, leaving out seasons already available.
// It returns errAlreadyAvailable when nothing is left.
func wantedSeasons(in requestInput, details discoverDetails, have map[int]int) ([]int, error) {
	known := map[int]discoverSeason{}
	for _, s := range details.Seasons {
		known[s.Number] = s
	}
	var chosen []int
	if in.AllSeasons {
		for _, s := range details.Seasons {
			if s.Number > 0 {
				chosen = append(chosen, s.Number)
			}
		}
	} else {
		for _, n := range in.Seasons {
			if _, ok := known[n]; !ok {
				return nil, errUnknownSeason
			}
			chosen = append(chosen, n)
		}
	}
	wanted := []int{}
	for _, n := range chosen {
		if !seasonAvailable(have, known[n]) {
			wanted = append(wanted, n)
		}
	}
	if len(wanted) == 0 {
		return nil, errAlreadyAvailable
	}
	slices.Sort(wanted)
	return wanted, nil
}

// wantedTitle describes the movie or show asked for, with the seasons no media
// server has. It answers itself when there is nothing to request.
func (a *App) wantedTitle(w http.ResponseWriter, r *http.Request, actor Principal, session string, in requestInput) (requestTitle, []int, bool) {
	none := requestTitle{}
	details, _, err := a.titleDetails(r.Context(), in.MediaType, in.TMDBID, in.TVDBID)
	switch {
	case errors.Is(err, errTMDBNotFound):
		fail(w, 404, "TITLE_NOT_FOUND", "No such title")
		return none, nil, false
	case err != nil:
		fail(w, 503, "TMDB_UNAVAILABLE", "Requests need TMDB or an Arr app that takes requests, and neither can be reached right now")
		return none, nil, false
	}
	titles := []*discoverTitle{&details.discoverTitle}
	if err := a.fillAvailability(r.Context(), actor, session, titles); err != nil {
		domainError(w, err)
		return none, nil, false
	}
	if details.Blocked {
		titleBlocked(w)
		return none, nil, false
	}
	title := details.requestTitle(in.MediaType)
	if in.MediaType == "movie" {
		// A 4K request is refused only by a 4K copy; any copy refuses a standard one.
		if i := slices.IndexFunc(details.Availability, func(v discoverAvailability) bool { return !in.Is4K || v.Is4K }); i >= 0 {
			alreadyAvailable(w, details.Availability[i])
			return none, nil, false
		}
		return title, nil, true
	}
	have, err := a.catalogueSeasons(r.Context(), details.TMDBID, details.TVDBID, in.Is4K)
	if err != nil {
		domainError(w, err)
		return none, nil, false
	}
	seasons, err := wantedSeasons(in, details, have)
	switch {
	case errors.Is(err, errAlreadyAvailable):
		fail(w, 409, "ALREADY_AVAILABLE", "Those seasons are already on a media server")
		return none, nil, false
	case err != nil:
		fail(w, 400, "INVALID_REQUEST", "TMDB doesn't list one of those seasons")
		return none, nil, false
	}
	return title, seasons, true
}

// wantedAlbum describes the album asked for, unless a media server has it. An
// ID MusicBrainz has merged into another album's becomes that album's.
func (a *App) wantedAlbum(w http.ResponseWriter, r *http.Request, actor Principal, session string, in requestInput) (requestTitle, bool) {
	details, ok := a.albumOrFail(w, r, in.AlbumID)
	if !ok {
		return requestTitle{}, false
	}
	found, err := a.discoverAlbums(r.Context(), actor, session, []catalogueAlbum{details.catalogueAlbum})
	if err != nil {
		domainError(w, err)
		return requestTitle{}, false
	}
	if found[0].Blocked {
		titleBlocked(w)
		return requestTitle{}, false
	}
	if len(found[0].Availability) > 0 {
		alreadyAvailable(w, found[0].Availability[0])
		return requestTitle{}, false
	}
	return details.requestTitle(), true
}

var errTitleBlocked = errors.New("title blocked from requests")

func titleBlocked(w http.ResponseWriter) {
	fail(w, 409, "TITLE_BLOCKED", "This title can't be requested")
}

func alreadyAvailable(w http.ResponseWriter, place discoverAvailability) {
	fail(w, 409, "ALREADY_AVAILABLE", "Already in "+place.Library+" on "+place.Server)
}

// createRequest serves POST /api/requests.
func (a *App) createRequest(w http.ResponseWriter, r *http.Request) {
	actor, session, ok := a.discoverPrincipal(w, r)
	if !ok {
		return
	}
	var in requestInput
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if !in.valid() {
		fail(w, 400, "INVALID_REQUEST", "Choose a movie, an album, or a show with its seasons or the whole show")
		return
	}
	// Refuse early, before TMDB, MusicBrainz or an Arr app is asked; the write checks again.
	requester := actor.UUID
	if in.OnBehalfOf != nil && *in.OnBehalfOf != actor.UUID {
		if err := requirePermission(r.Context(), a.store.reader, actor.UUID, "request_for_others"); err != nil {
			fail(w, 403, "REQUEST_NOT_ALLOWED", "You can't request for someone else")
			return
		}
		if err := requireActiveAccount(r.Context(), a.store.reader, *in.OnBehalfOf); err != nil {
			requestAccountError(w, err)
			return
		}
		requester = *in.OnBehalfOf
	}
	if in.IgnoreLimit && !actor.Admin {
		fail(w, 403, "REQUEST_NOT_ALLOWED", "Only administrators can go past a request limit")
		return
	}
	// The person the request is for must be able to ask for it themselves.
	if err := requireRequestPermission(r.Context(), a.store.reader, requester, in.MediaType, in.Is4K); err != nil {
		who := "You"
		if requester != actor.UUID {
			who = "They"
		}
		switch {
		case errors.Is(err, errNo4KApp):
			fail(w, 409, "NO_4K_APP", map[string]string{"movie": "4K movies can't be requested; there's no default 4K Radarr app", "tv": "4K shows can't be requested; there's no default 4K Sonarr app"}[in.MediaType])
		case in.Is4K:
			fail(w, 403, "REQUEST_NOT_ALLOWED", who+" can't request "+mediaTypeWords[in.MediaType].Many+" in 4K")
		default:
			fail(w, 403, "REQUEST_NOT_ALLOWED", who+" can't request "+mediaTypeWords[in.MediaType].Many)
		}
		return
	}
	if in.Options != nil {
		if err := requirePermission(r.Context(), a.store.reader, actor.UUID, "advanced_requests"); err != nil {
			fail(w, 403, "REQUEST_NOT_ALLOWED", "You can't choose the app or how it adds the title")
			return
		}
	}
	// The hourly limit comes before anything outside MUM is asked.
	if !a.requestLimits.allow(actor.UUID, time.Now()) {
		w.Header().Set("Retry-After", "3600")
		fail(w, 429, "REQUEST_RATE_LIMITED", "Too many requests this hour; try again later")
		return
	}
	if in.Options != nil && !a.optionsOffered(w, r, in.MediaType, in.Is4K, *in.Options) {
		return
	}
	// What is already on a media server is read before the write; a library
	// sync in between only means a title that just arrived is still requested.
	var title requestTitle
	var seasons []int
	if in.MediaType == "album" {
		title, ok = a.wantedAlbum(w, r, actor, session, in)
	} else {
		title, seasons, ok = a.wantedTitle(w, r, actor, session, in)
	}
	if !ok {
		return
	}

	var created int64
	var autoApproved, takenByOthers bool
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		autoApproved, takenByOthers = false, false
		if err := accountPreferenceAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
			return err
		}
		if err := requireRequestPermission(r.Context(), tx, requester, in.MediaType, in.Is4K); err != nil {
			return err
		}
		var optionTags any
		if o := in.Options; o != nil {
			if err := requirePermission(r.Context(), tx, actor.UUID, "advanced_requests"); err != nil {
				return err
			}
			var fits bool
			if err := tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM arr_apps WHERE id=? AND enabled=1 AND kind=? AND is_4k=? AND "+arrCanAddSQL+")", o.AppID, arrKindFor(in.MediaType), in.Is4K).Scan(&fits); err != nil {
				return err
			}
			if !fits {
				return errApprovalApp
			}
			tags, err := json.Marshal(o.Tags)
			if err != nil {
				return err
			}
			optionTags = string(tags)
		}
		if requester != actor.UUID {
			if err := requirePermission(r.Context(), tx, actor.UUID, "request_for_others"); err != nil {
				return err
			}
			if err := requireActiveAccount(r.Context(), tx, requester); err != nil {
				return err
			}
		}
		if in.IgnoreLimit {
			if err := requestAdminAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
				return err
			}
		}
		now := utcTimestamp(time.Now())
		titleID, err := saveRequestTitle(r.Context(), tx, title, now)
		if err != nil {
			return err
		}
		// It may have been blocked since it was looked up.
		var blocked bool
		if err := tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM request_blocklist WHERE title_id=?)", titleID).Scan(&blocked); err != nil {
			return err
		}
		if blocked {
			return errTitleBlocked
		}
		// The seasons (-1 for a movie or album) open requests of the same quality
		// already cover, and whether the person asked for each.
		rows, err := tx.QueryContext(r.Context(), `SELECT r.requested_by=?,coalesce(s.season_number,-1)
		 FROM media_requests r LEFT JOIN media_request_seasons s ON s.request_id=r.id WHERE r.title_id=? AND r.is_4k=? AND r.status IN `+openRequestStatuses, requester, titleID, in.Is4K)
		if err != nil {
			return err
		}
		covered := map[int]bool{} // season → asked for by the person
		for rows.Next() {
			var mine bool
			var season int
			if err := rows.Scan(&mine, &season); err != nil {
				rows.Close()
				return err
			}
			covered[season] = covered[season] || mine
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		wanted := seasons
		if in.MediaType != "tv" {
			wanted = []int{-1}
		}
		// Only what nobody asked for yet is requested; the rest is left alone.
		var fresh []int
		for _, season := range wanted {
			mine, open := covered[season]
			switch {
			case !open:
				fresh = append(fresh, season)
			case !mine:
				takenByOthers = true
			}
		}
		if len(fresh) == 0 {
			return ErrConflict
		}
		// The limit is the person's the request is for, whoever makes it;
		// administrators have none and may let a request past someone's.
		if !in.IgnoreLimit {
			exempt, err := hasPermission(r.Context(), tx, requester, "administrator")
			if err != nil {
				return err
			}
			if !exempt {
				if err := checkRequestLimit(r.Context(), tx, requester, in.MediaType, len(fresh), time.Now()); err != nil {
					return err
				}
			}
		}
		{
			approves, err := autoApproves(r.Context(), tx, actor.UUID, in)
			if err != nil {
				return err
			}
			autoApproved = approves
			status, decidedBy, decidedAt := "pending", any(nil), any(nil)
			if autoApproved {
				status, decidedBy, decidedAt = "approved", actor.UUID, now
			}
			var server, profile, folder any
			if o := in.Options; o != nil {
				server, profile, folder = o.AppID, o.QualityProfileID, o.RootFolder
			}
			if err := tx.QueryRowContext(r.Context(), `INSERT INTO media_requests(id,title_id,media_type,requested_by,created_at,updated_at,is_4k,status,decided_by,decided_at,app_id,quality_profile_id,root_folder,tags)
			 VALUES((SELECT last_id+1 FROM request_sequence),?,?,?,?,?,?,?,?,?,?,?,?,?) RETURNING id`, titleID, in.MediaType, requester, now, now, in.Is4K, status, decidedBy, decidedAt, server, profile, folder, optionTags).Scan(&created); err != nil {
				return err
			}
			if in.MediaType == "tv" {
				for _, season := range fresh {
					if _, err := tx.ExecContext(r.Context(), "INSERT INTO media_request_seasons(request_id,season_number) VALUES(?,?)", created, season); err != nil {
						return err
					}
				}
			}
			if autoApproved {
				if err := queueHandoff(r.Context(), tx, created, time.Now()); err != nil {
					return err
				}
				if err := notifyRequesters(r.Context(), tx, created, noticeRequestApproved); err != nil {
					return err
				}
			} else if err := notifyAdministrators(r.Context(), tx, created, noticeRequestPending); err != nil {
				return err
			}
		}
		audit := title.describe(map[string]any{"title": title.Title, "request_id": created, "seasons": fresh, "is_4k": in.Is4K})
		if autoApproved {
			audit["auto_approved"] = true
		}
		if in.Options != nil {
			audit["options"] = in.Options
		}
		if requester != actor.UUID {
			audit["on_behalf_of"] = requester
		}
		return auditDetails(r.Context(), tx, actor.UUID, "request.create", audit)
	})
	switch {
	case errors.Is(err, ErrConflict) && takenByOthers:
		fail(w, 409, "ALREADY_REQUESTED", "Someone has already requested this")
		return
	case errors.Is(err, ErrConflict) && requester != actor.UUID:
		fail(w, 409, "ALREADY_REQUESTED", "They've already requested this")
		return
	case errors.Is(err, ErrConflict):
		fail(w, 409, "ALREADY_REQUESTED", "You've already requested this")
		return
	case errors.Is(err, errTitleBlocked):
		titleBlocked(w)
		return
	case errors.Is(err, errNoRequestAccount):
		requestAccountError(w, err)
		return
	case errors.As(err, new(errRequestLimit)):
		fail(w, 429, "REQUEST_LIMIT", err.Error())
		return
	case errors.Is(err, ErrForbidden):
		fail(w, 403, "REQUEST_NOT_ALLOWED", "You can't make this request")
		return
	case errors.Is(err, errNo4KApp):
		fail(w, 409, "NO_4K_APP", "4K requests need a default 4K app")
		return
	case errors.Is(err, errApprovalApp):
		approvalServerMismatch(w)
		return
	case err != nil:
		domainError(w, err)
		return
	}
	if autoApproved {
		a.wakeHandoffs()
	}
	views, err := a.readRequests(r.Context(), a.store.reader, actor.UUID, session, 1, requestFilters{where: "r.id=?", args: []any{created}})
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 201, map[string]any{"requests": views})
}

var errNoRequestAccount = errors.New("no such active account")

// requireActiveAccount checks that a request can be made for this account:
// it exists and is active.
func requireActiveAccount(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, user string) error {
	var active bool
	err := q.QueryRowContext(ctx, "SELECT is_active FROM user_accounts WHERE uuid=?", user).Scan(&active)
	switch {
	case errors.Is(err, sql.ErrNoRows) || err == nil && !active:
		return errNoRequestAccount
	case err != nil:
		return err
	}
	return nil
}

func requestAccountError(w http.ResponseWriter, err error) {
	if errors.Is(err, errNoRequestAccount) {
		fail(w, 404, "USER_NOT_FOUND", "That account doesn't exist or is deactivated")
		return
	}
	domainError(w, err)
}

// listRequests serves GET /api/requests?scope=mine: the caller's own requests
// and the ones they follow, 25 at a time, searched by title and artist,
// filtered and sorted as requestFiltersFrom reads them.
func (a *App) listRequests(w http.ResponseWriter, r *http.Request) {
	actor, session, ok := a.discoverPrincipal(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	if scope := query.Get("scope"); scope != "" && scope != "mine" {
		fail(w, 400, "INVALID_SCOPE", "Only your own requests can be listed here")
		return
	}
	filters, ok := requestFiltersFrom(w, query, requestTitleText)
	if !ok {
		return
	}
	filters.and("(r.requested_by=? OR EXISTS(SELECT 1 FROM media_request_followers f WHERE f.request_id=r.id AND f.user_uuid=?))", actor.UUID, actor.UUID)
	const page = 25
	views, err := a.readRequests(r.Context(), a.store.reader, actor.UUID, session, page+1, filters)
	if err != nil {
		domainError(w, err)
		return
	}
	var next any
	if len(views) > page {
		views = views[:page]
		next = views[page-1].ID
	}
	respond(w, 200, map[string]any{"requests": views, "next_before": next})
}

// cancelRequest serves DELETE /api/requests/{id}. The account that made a
// pending request cancels it, which ends it for its followers too: following
// never makes a request anyone's but the maker's. A follower stops following.
// Anyone else gets 404, so request IDs reveal nothing.
func (a *App) cancelRequest(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	if !a.discoverAvailable(w, r) {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("request"), 10, 64)
	if err != nil || id < 1 {
		fail(w, 404, "NOT_FOUND", "No such request")
		return
	}
	var outcome string
	err = a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := accountPreferenceAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
			return err
		}
		var owner, status string
		if err := tx.QueryRowContext(r.Context(), "SELECT requested_by,status FROM media_requests WHERE id=?", id).Scan(&owner, &status); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if owner != actor.UUID {
			result, err := tx.ExecContext(r.Context(), "DELETE FROM media_request_followers WHERE request_id=? AND user_uuid=?", id, actor.UUID)
			if err != nil {
				return err
			}
			if n, _ := result.RowsAffected(); n != 1 {
				return ErrNotFound
			}
			outcome = "unfollowed"
		} else {
			if status != "pending" {
				return ErrConflict
			}
			if _, err := tx.ExecContext(r.Context(), "DELETE FROM media_requests WHERE id=?", id); err != nil {
				return err
			}
			outcome = "cancelled"
		}
		return auditDetails(r.Context(), tx, actor.UUID, "request.cancel", map[string]any{"request_id": id, "outcome": outcome})
	})
	switch {
	case errors.Is(err, ErrNotFound):
		fail(w, 404, "NOT_FOUND", "No such request")
	case errors.Is(err, ErrConflict):
		fail(w, 409, "REQUEST_NOT_PENDING", "Only a pending request can be cancelled")
	case err != nil:
		domainError(w, err)
	default:
		respond(w, 200, map[string]any{"outcome": outcome})
	}
}
