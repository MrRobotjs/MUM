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

// Requests: a signed-in account with Request Movies or Request Series asks for
// a title. A title already on a media server is refused; asking for a movie or
// season someone already asked for follows their request instead of making a
// second one. Members only ever see their own requests, never who else asked.

const requestAccountLimit = 30 // new requests per account per hour

var requestPermissionFor = map[string]string{"movie": "request_movies", "tv": "request_series"}

// request4KPermissionFor is the extra permission a 4K request needs.
var request4KPermissionFor = map[string]string{"movie": "request_4k_movies", "tv": "request_4k_series"}

// openRequestStatuses are the states that still block a duplicate.
const openRequestStatuses = `('pending','approved','processing')`

var (
	errAlreadyAvailable = errors.New("title already available")
	errUnknownSeason    = errors.New("season not listed by TMDB")
	errNo4KServer       = errors.New("no default 4K server")
)

// requestPermissions lists the request permissions an account holds through
// its roles now. Administrators and the owner hold them through full access.
func requestPermissions(ctx context.Context, db queryRower, uuid string) ([]string, error) {
	var names string
	err := db.QueryRowContext(ctx, `SELECT coalesce(group_concat(name),'') FROM (SELECT DISTINCT p.name FROM admin_permissions p
	 WHERE p.name IN ('view_requests','request_for_others','request_advanced','auto_approve_movies','auto_approve_series','auto_approve_4k_movies','auto_approve_4k_series','request_movies','request_series','request_4k_movies','request_4k_series') AND (EXISTS(SELECT 1 FROM everyone_permissions e WHERE e.permission_id=p.id)
	  OR EXISTS(SELECT 1 FROM admin_privileges a JOIN admin_role_permissions rp ON rp.role_id=a.role_id WHERE a.user_uuid=? AND rp.permission_id=p.id))
	 ORDER BY p.name)`, uuid).Scan(&names)
	if err != nil {
		return []string{}, err
	}
	// Manage Requests counts only with a MUM password, and brings the
	// permissions it includes.
	manager, err := isRequestManager(ctx, db, uuid)
	if err != nil {
		return nil, err
	}
	candidates := []string{}
	if names != "" {
		candidates = strings.Split(names, ",")
	}
	if manager {
		candidates = append(candidates, "manage_requests")
		for _, name := range manageRequestsIncludes {
			if !slices.Contains(candidates, name) {
				candidates = append(candidates, name)
			}
		}
	}
	if len(candidates) == 0 {
		return []string{}, nil
	}
	feature, err := readDiscoverSettings(ctx, db)
	if err != nil {
		return nil, err
	}
	held := []string{}
	for _, name := range candidates {
		switch {
		case name == "request_movies" && feature.allows("movie"), name == "request_series" && feature.allows("tv"),
			name == "request_4k_movies" && feature.allows4K("movie"), name == "request_4k_series" && feature.allows4K("tv"),
			name == "auto_approve_movies" && feature.allows("movie"), name == "auto_approve_series" && feature.allows("tv"),
			name == "auto_approve_4k_movies" && feature.allows4K("movie"), name == "auto_approve_4k_series" && feature.allows4K("tv"),
			(name == "request_for_others" || name == "request_advanced" || name == "manage_requests" || name == "view_requests") && (feature.allows("movie") || feature.allows("tv")):
			held = append(held, name)
		}
	}
	return held, nil
}

// requireRequestPermission checks, from current grants (its roles' and
// @everyone's), that an active account may request this kind of title. Media
// server sign-ins without a MUM password count; Administrator counts only with
// a password, as everywhere else. A 4K request also needs the kind's 4K
// permission and a default 4K server (errNo4KServer).
func requireRequestPermission(ctx context.Context, db queryRower, user, kind string, fourK bool) error {
	feature, err := readDiscoverSettings(ctx, db)
	if err != nil {
		return err
	}
	if !feature.allows(kind) {
		return ErrForbidden
	}
	if fourK && !feature.allows4K(kind) {
		return errNo4KServer
	}
	if err := requirePermissionName(ctx, db, user, requestPermissionFor[kind]); err != nil || !fourK {
		return err
	}
	return requirePermissionName(ctx, db, user, request4KPermissionFor[kind])
}

// requirePermissionName checks one request permission for an active account.
// Manage Requests holders have the permissions it includes.
func requirePermissionName(ctx context.Context, db queryRower, user, permission string) error {
	var allowed bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM user_accounts u WHERE u.uuid=? AND u.is_active=1
	 AND (u.access_expires_at IS NULL OR julianday(u.access_expires_at)>julianday('now'))
	 AND (u.kind='owner' OR `+administratorAccountSQL("u.uuid")+` OR (? AND `+requestManagerSQL("u.uuid")+`) OR EXISTS(SELECT 1 FROM admin_permissions p WHERE p.name=?
	  AND (EXISTS(SELECT 1 FROM everyone_permissions e WHERE e.permission_id=p.id)
	   OR EXISTS(SELECT 1 FROM admin_privileges a JOIN admin_role_permissions rp ON rp.role_id=a.role_id WHERE a.user_uuid=u.uuid AND rp.permission_id=p.id)))))`,
		user, includedByManageRequests(permission), permission).Scan(&allowed)
	if err != nil {
		return err
	}
	if !allowed {
		return ErrForbidden
	}
	return nil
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
	TMDBID        int64   `json:"tmdb_id"`
	Title         string  `json:"title"`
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
	// Download is what Radarr or Sonarr is downloading for a sent request,
	// when it said so in the last few minutes.
	Download *requestDownloadView `json:"download"`
}

// readRequests returns up to limit requests matching where, newest first.
func (a *App) readRequests(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, viewer, session string, limit int, where string, args ...any) ([]mediaRequestView, error) {
	rows, err := q.QueryContext(ctx, `SELECT r.id,t.media_type,t.tmdb_id,t.title,t.year,coalesce(t.poster,''),r.status,r.decline_reason,r.requested_by=?,
	 EXISTS(SELECT 1 FROM media_request_followers f WHERE f.request_id=r.id AND f.user_uuid=?),
	 (SELECT count(*) FROM media_request_followers f WHERE f.request_id=r.id),
	 coalesce((SELECT group_concat(season_number) FROM (SELECT season_number FROM media_request_seasons s WHERE s.request_id=r.id ORDER BY season_number)),''),
	 r.revision,r.created_at,r.updated_at,r.is_4k,d.size,d.size_left,d.downloads,d.state,d.eta
	 FROM media_requests r JOIN request_titles t ON t.id=r.title_id
	 LEFT JOIN request_downloads d ON d.request_id=r.id AND r.status='processing' AND d.seen_at>?
	 WHERE `+where+` ORDER BY r.id DESC LIMIT ?`, append(append([]any{viewer, viewer, utcTimestamp(time.Now().Add(-requestDownloadsFresh))}, args...), limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := time.Now()
	views := []mediaRequestView{}
	for rows.Next() {
		var v mediaRequestView
		var year sql.NullInt64
		var poster, seasons string
		var reason sql.NullString
		var size, sizeLeft, downloads sql.NullInt64
		var state, eta sql.NullString
		if err := rows.Scan(&v.ID, &v.MediaType, &v.TMDBID, &v.Title, &year, &poster, &v.Status, &reason, &v.Mine, &v.Following, &v.Followers, &seasons, &v.Revision, &v.CreatedAt, &v.UpdatedAt, &v.Is4K,
			&size, &sizeLeft, &downloads, &state, &eta); err != nil {
			return nil, err
		}
		v.Download = downloadView(size, sizeLeft, downloads, state, eta)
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
	MediaType  string `json:"media_type"`
	TMDBID     int64  `json:"tmdb_id"`
	Seasons    []int  `json:"seasons"`
	AllSeasons bool   `json:"all_seasons"`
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
	// Options, with request_advanced, choose the server and how it adds the
	// title; approving starts from them.
	Options *approvalOptions `json:"options"`
}

// autoApprovePermissionFor lets a person's requests of a kind skip review.
var autoApprovePermissionFor = map[string]string{"movie": "auto_approve_movies", "tv": "auto_approve_series"}

// autoApprove4KPermissionFor does the same for 4K requests.
var autoApprove4KPermissionFor = map[string]string{"movie": "auto_approve_4k_movies", "tv": "auto_approve_4k_series"}

// autoApproves reports, inside the write, whether a new request by actor is
// approved straight away: they hold the kind's auto-approve permission and
// there's a Radarr or Sonarr to send it to (the chosen one, or the default).
func autoApproves(ctx context.Context, tx *sql.Tx, actor string, in requestInput) (bool, error) {
	permission := autoApprovePermissionFor[in.MediaType]
	if in.Is4K {
		permission = autoApprove4KPermissionFor[in.MediaType]
	}
	switch err := requirePermissionName(ctx, tx, actor, permission); {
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
	if in.TMDBID < 1 || in.TMDBID > 2147483648 || in.TVDBID != nil && (in.MediaType != "tv" || *in.TVDBID < 1 || *in.TVDBID > 2147483648) {
		return false
	}
	switch in.MediaType {
	case "movie":
		return len(in.Seasons) == 0 && !in.AllSeasons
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
		fail(w, 400, "INVALID_REQUEST", "Choose a movie, or a show with its seasons or the whole show")
		return
	}
	// Refuse early, before TMDB or Radarr/Sonarr is asked; the write checks again.
	requester := actor.UUID
	if in.OnBehalfOf != nil && *in.OnBehalfOf != actor.UUID {
		if err := requirePermissionName(r.Context(), a.store.reader, actor.UUID, "request_for_others"); err != nil {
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
		case errors.Is(err, errNo4KServer):
			fail(w, 409, "NO_4K_SERVER", map[string]string{"movie": "4K movies can't be requested; there's no default 4K Radarr server", "tv": "4K shows can't be requested; there's no default 4K Sonarr server"}[in.MediaType])
		case in.Is4K:
			fail(w, 403, "REQUEST_NOT_ALLOWED", who+map[string]string{"movie": " can't request movies in 4K", "tv": " can't request shows in 4K"}[in.MediaType])
		default:
			fail(w, 403, "REQUEST_NOT_ALLOWED", who+map[string]string{"movie": " can't request movies", "tv": " can't request shows"}[in.MediaType])
		}
		return
	}
	if in.Options != nil {
		if err := requirePermissionName(r.Context(), a.store.reader, actor.UUID, "request_advanced"); err != nil {
			fail(w, 403, "REQUEST_NOT_ALLOWED", "You can't choose the server or how it adds the title")
			return
		}
	}
	// The hourly limit comes before anything asks Radarr, Sonarr or TMDB.
	if !a.requestLimits.allow(actor.UUID, time.Now()) {
		w.Header().Set("Retry-After", "3600")
		fail(w, 429, "REQUEST_RATE_LIMITED", "Too many requests this hour; try again later")
		return
	}
	if in.Options != nil && !a.optionsOffered(w, r, in.MediaType, in.Is4K, *in.Options) {
		return
	}
	details, _, err := a.titleDetails(r.Context(), in.MediaType, in.TMDBID, in.TVDBID)
	switch {
	case errors.Is(err, errTMDBNotFound):
		fail(w, 404, "TITLE_NOT_FOUND", "No such title")
		return
	case err != nil:
		fail(w, 503, "TMDB_UNAVAILABLE", "Requests need TMDB or a default Radarr or Sonarr server, and neither can be reached right now")
		return
	}
	// Availability is read before the write; a library sync in between only
	// means a title that just arrived is still requested.
	titles := []*discoverTitle{&details.discoverTitle}
	if err := a.fillAvailability(r.Context(), actor, session, titles); err != nil {
		domainError(w, err)
		return
	}
	if details.Blocked {
		fail(w, 409, "TITLE_BLOCKED", "This title can't be requested")
		return
	}
	var seasons []int
	// A 4K request is refused only by a 4K copy; any copy refuses a standard one.
	if in.MediaType == "movie" {
		if i := slices.IndexFunc(details.Availability, func(v discoverAvailability) bool { return !in.Is4K || v.Is4K }); i >= 0 {
			place := details.Availability[i]
			fail(w, 409, "ALREADY_AVAILABLE", "Already in "+place.Library+" on "+place.Server)
			return
		}
	} else {
		have, err := a.catalogueSeasons(r.Context(), details.TMDBID, details.TVDBID, in.Is4K)
		if err != nil {
			domainError(w, err)
			return
		}
		if seasons, err = wantedSeasons(in, details, have); err != nil {
			if errors.Is(err, errAlreadyAvailable) {
				fail(w, 409, "ALREADY_AVAILABLE", "Those seasons are already on a media server")
			} else {
				fail(w, 400, "INVALID_REQUEST", "TMDB doesn't list one of those seasons")
			}
			return
		}
	}

	var created int64
	var joined []int64
	var autoApproved bool
	err = a.store.write(r.Context(), func(tx *sql.Tx) error {
		autoApproved = false
		if err := accountPreferenceAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
			return err
		}
		if err := requireRequestPermission(r.Context(), tx, requester, in.MediaType, in.Is4K); err != nil {
			return err
		}
		var optionTags any
		if o := in.Options; o != nil {
			if err := requirePermissionName(r.Context(), tx, actor.UUID, "request_advanced"); err != nil {
				return err
			}
			var fits bool
			if err := tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM arr_servers WHERE id=? AND enabled=1 AND kind=? AND is_4k=?)", o.ServerID, arrKindFor(in.MediaType), in.Is4K).Scan(&fits); err != nil {
				return err
			}
			if !fits {
				return errApprovalServer
			}
			tags, err := json.Marshal(o.Tags)
			if err != nil {
				return err
			}
			optionTags = string(tags)
		}
		if requester != actor.UUID {
			if err := requirePermissionName(r.Context(), tx, actor.UUID, "request_for_others"); err != nil {
				return err
			}
			if err := requireActiveAccount(r.Context(), tx, requester); err != nil {
				return err
			}
		}
		if in.IgnoreLimit {
			if err := requestReviewAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
				return err
			}
		}
		now := utcTimestamp(time.Now())
		titleID, err := saveRequestTitle(r.Context(), tx, in.MediaType, details, now)
		if err != nil {
			return err
		}
		// Open requests of the same quality for this title, and the seasons
		// each one covers.
		rows, err := tx.QueryContext(r.Context(), `SELECT r.id,r.requested_by=? OR EXISTS(SELECT 1 FROM media_request_followers f WHERE f.request_id=r.id AND f.user_uuid=?),coalesce(s.season_number,-1)
		 FROM media_requests r LEFT JOIN media_request_seasons s ON s.request_id=r.id WHERE r.title_id=? AND r.is_4k=? AND r.status IN `+openRequestStatuses+` ORDER BY r.id`, requester, requester, titleID, in.Is4K)
		if err != nil {
			return err
		}
		type openRequest struct {
			id   int64
			mine bool
		}
		covering := map[int]openRequest{} // season (-1 for a movie) → request
		for rows.Next() {
			var o openRequest
			var season int
			if err := rows.Scan(&o.id, &o.mine, &season); err != nil {
				rows.Close()
				return err
			}
			if _, seen := covering[season]; !seen {
				covering[season] = o
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		wanted := seasons
		if in.MediaType == "movie" {
			wanted = []int{-1}
		}
		var fresh []int
		follow := map[int64]bool{}
		for _, season := range wanted {
			o, open := covering[season]
			switch {
			case !open:
				fresh = append(fresh, season)
			case !o.mine:
				follow[o.id] = true
			}
		}
		if len(fresh) == 0 && len(follow) == 0 {
			return ErrConflict
		}
		for id := range follow {
			if _, err := tx.ExecContext(r.Context(), "INSERT INTO media_request_followers(request_id,user_uuid,created_at) VALUES(?,?,?) ON CONFLICT DO NOTHING", id, requester, now); err != nil {
				return err
			}
			joined = append(joined, id)
		}
		slices.Sort(joined)
		// The limit is the person's the request is for, whoever makes it;
		// administrators have none and may let a request past someone's.
		if len(fresh) > 0 && !in.IgnoreLimit {
			exempt, err := staffAccount(r.Context(), tx, requester)
			if err != nil {
				return err
			}
			count := len(fresh)
			if in.MediaType == "movie" {
				count = 1
			}
			if !exempt {
				if err := checkRequestLimit(r.Context(), tx, requester, in.MediaType, count, time.Now()); err != nil {
					return err
				}
			}
		}
		if len(fresh) > 0 {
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
				server, profile, folder = o.ServerID, o.QualityProfileID, o.RootFolder
			}
			if err := tx.QueryRowContext(r.Context(), `INSERT INTO media_requests(title_id,media_type,requested_by,created_at,updated_at,is_4k,status,decided_by,decided_at,server_id,quality_profile_id,root_folder,tags)
			 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?) RETURNING id`, titleID, in.MediaType, requester, now, now, in.Is4K, status, decidedBy, decidedAt, server, profile, folder, optionTags).Scan(&created); err != nil {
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
		audit := map[string]any{"media_type": in.MediaType, "tmdb_id": in.TMDBID, "title": details.Title, "request_id": created, "followed": joined, "seasons": fresh, "is_4k": in.Is4K}
		if autoApproved {
			audit["auto_approved"] = true
		}
		// Options only apply to a new request; following one keeps its choices.
		if in.Options != nil && created != 0 {
			audit["options"] = in.Options
		}
		if requester != actor.UUID {
			audit["on_behalf_of"] = requester
		}
		return auditDetails(r.Context(), tx, actor.UUID, "request.create", audit)
	})
	switch {
	case errors.Is(err, ErrConflict) && requester != actor.UUID:
		fail(w, 409, "ALREADY_REQUESTED", "They've already requested this")
		return
	case errors.Is(err, ErrConflict):
		fail(w, 409, "ALREADY_REQUESTED", "You've already requested this")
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
	case errors.Is(err, errNo4KServer):
		fail(w, 409, "NO_4K_SERVER", "4K requests need a default 4K server")
		return
	case errors.Is(err, errApprovalServer):
		approvalServerMismatch(w)
		return
	case err != nil:
		domainError(w, err)
		return
	}
	if autoApproved {
		a.wakeHandoffs()
	}
	ids := append([]int64{}, joined...)
	if created > 0 {
		ids = append(ids, created)
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	views, err := a.readRequests(r.Context(), a.store.reader, actor.UUID, session, len(args), "r.id IN ("+placeholders+")", args...)
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 201, map[string]any{"requests": views, "created": created > 0})
}

var errNoRequestAccount = errors.New("no such active account")

// requireActiveAccount checks that a request can be made for this account:
// it exists and is active.
// saveRequestTitle records a title with what TMDB says about it now, for
// requests and issue reports, and returns its row.
func saveRequestTitle(ctx context.Context, tx *sql.Tx, mediaType string, details discoverDetails, now string) (int64, error) {
	var year, tvdb, imdb, poster any
	if details.Year != nil {
		year = *details.Year
	}
	if details.TVDBID != nil {
		tvdb = *details.TVDBID
	}
	if details.IMDBID != nil {
		imdb = *details.IMDBID
	}
	if details.poster != "" {
		poster = details.poster
	}
	var id int64
	err := tx.QueryRowContext(ctx, `INSERT INTO request_titles(media_type,tmdb_id,tvdb_id,imdb_id,title,year,poster,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?)
	 ON CONFLICT(media_type,tmdb_id) DO UPDATE SET tvdb_id=excluded.tvdb_id,imdb_id=excluded.imdb_id,title=excluded.title,year=excluded.year,poster=excluded.poster,updated_at=excluded.updated_at
	 RETURNING id`, mediaType, details.TMDBID, tvdb, imdb, details.Title, year, poster, now, now).Scan(&id)
	return id, err
}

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

// listRequests serves GET /api/requests?scope=mine&before=: the caller's own
// requests and the ones they follow, 25 at a time.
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
	before := int64(1 << 62)
	if raw := query.Get("before"); raw != "" {
		var err error
		if before, err = strconv.ParseInt(raw, 10, 64); err != nil || before < 1 {
			fail(w, 400, "INVALID_CURSOR", "Invalid page")
			return
		}
	}
	const page = 25
	views, err := a.readRequests(r.Context(), a.store.reader, actor.UUID, session, page+1,
		"r.id<? AND (r.requested_by=? OR EXISTS(SELECT 1 FROM media_request_followers f WHERE f.request_id=r.id AND f.user_uuid=?))", before, actor.UUID, actor.UUID)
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
// pending request cancels it; if others follow it, the earliest of them takes
// it over so their request stays. A follower stops following. Anyone else
// gets 404, so request IDs reveal nothing.
func (a *App) cancelRequest(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r, false)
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
		now := utcTimestamp(time.Now())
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
			var next string
			err := tx.QueryRowContext(r.Context(), "SELECT user_uuid FROM media_request_followers WHERE request_id=? ORDER BY created_at,user_uuid LIMIT 1", id).Scan(&next)
			switch {
			case errors.Is(err, sql.ErrNoRows):
				if _, err := tx.ExecContext(r.Context(), "DELETE FROM media_requests WHERE id=?", id); err != nil {
					return err
				}
				outcome = "cancelled"
			case err != nil:
				return err
			default:
				if _, err := tx.ExecContext(r.Context(), "DELETE FROM media_request_followers WHERE request_id=? AND user_uuid=?", id, next); err != nil {
					return err
				}
				if _, err := tx.ExecContext(r.Context(), "UPDATE media_requests SET requested_by=?,revision=revision+1,updated_at=? WHERE id=?", next, now, id); err != nil {
					return err
				}
				outcome = "handed_over"
			}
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
