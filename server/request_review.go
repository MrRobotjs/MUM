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

// requestPerson names an account on the admin Requests page.
type requestPerson struct {
	UUID      string  `json:"uuid"`
	Name      string  `json:"name"`
	AvatarURL *string `json:"avatar_url"`
}

// reviewRequestView is a request as administrators see it: who asked and who
// decided, which members never see.
type reviewRequestView struct {
	mediaRequestView
	RequestedBy requestPerson  `json:"requested_by"`
	DecidedBy   *requestPerson `json:"decided_by"`
	DecidedAt   *string        `json:"decided_at"`
	// Failure says why a hand-off to Radarr or Sonarr failed, in fixed words.
	Failure *string `json:"failure"`
	// Searching is how Keep searching has looked for a request that was
	// sent and hasn't reached a library yet.
	Searching *requestSearchingView `json:"searching"`
	// Arr is whether Radarr or Sonarr has the files of a request that was
	// sent and hasn't been marked ready yet.
	Arr *requestArrView `json:"arr"`
	// Options are the server settings chosen with the request, where
	// approving with options starts; null when none were chosen or the
	// server is gone.
	Options *approvalOptions `json:"options"`
}

type requestArrView struct {
	Kind  string `json:"kind"`
	Ready bool   `json:"ready"`
}

type requestSearchingView struct {
	SentAt         string  `json:"sent_at"`
	Searches       int     `json:"searches"`
	LastSearchedAt *string `json:"last_searched_at"`
	// KeepSearching is whether Keep searching is on for the server it went to.
	KeepSearching bool `json:"keep_searching"`
	// StillSearching flags a request that hasn't arrived 14 days after it was sent.
	StillSearching bool `json:"still_searching"`
}

var reviewStatuses = map[string]string{
	"pending": "r.status='pending'", "approved": "r.status='approved'", "declined": "r.status='declined'",
	"processing": "r.status='processing'", "failed": "r.status='failed'", "completed": "r.status='completed'", "all": "1=1",
}

// requestReviewAuthority rechecks, inside a transaction, that the session is
// current and its account still manages requests (administrators do).
func requestReviewAuthority(ctx context.Context, tx *sql.Tx, actor, access string) error {
	if err := accountPreferenceAuthority(ctx, tx, actor, access); err != nil {
		return err
	}
	manager, err := isRequestManager(ctx, tx, actor)
	if err != nil {
		return err
	}
	if !manager {
		return ErrForbidden
	}
	return nil
}

// reviewRequests serves GET /api/admin-requests?status=&before= (and
// optionally media_type=&tmdb_id= for one title) to administrators and
// Manage Requests holders, newest first, 25 a page.
func (a *App) reviewRequests(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.requestManager(w, r)
	if !ok || !a.discoverAvailable(w, r) {
		return
	}
	session, err := a.sessionID(r)
	if err != nil {
		fail(w, 401, "UNAUTHENTICATED", "Sign in required")
		return
	}
	query := r.URL.Query()
	status := query.Get("status")
	if status == "" {
		status = "pending"
	}
	filter, known := reviewStatuses[status]
	if !known {
		fail(w, 400, "INVALID_STATUS", "Unknown request status")
		return
	}
	before := int64(1 << 62)
	if raw := query.Get("before"); raw != "" {
		if before, err = strconv.ParseInt(raw, 10, 64); err != nil || before < 1 {
			fail(w, 400, "INVALID_CURSOR", "Invalid page")
			return
		}
	}
	const page = 25
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	// One title's requests, for its Manage panel.
	where, args := "r.id<? AND "+filter, []any{before}
	if kind := query.Get("media_type"); kind != "" || query.Get("tmdb_id") != "" {
		tmdb, err := strconv.ParseInt(query.Get("tmdb_id"), 10, 64)
		if requestPermissionFor[kind] == "" || err != nil || tmdb < 1 {
			fail(w, 400, "INVALID_REQUEST", "Give a movie or show and its TMDB ID")
			return
		}
		where += " AND t.media_type=? AND t.tmdb_id=?"
		args = append(args, kind, tmdb)
	}
	views, err := a.readRequests(r.Context(), tx, actor.UUID, session, page+1, where, args...)
	if err != nil {
		domainError(w, err)
		return
	}
	var next any
	if len(views) > page {
		views = views[:page]
		next = views[page-1].ID
	}
	out := make([]reviewRequestView, len(views))
	avatars := map[string]*string{}
	now := time.Now()
	person := func(uuid, name string) (requestPerson, error) {
		// Pictures come through the administrators' avatar link only.
		if _, seen := avatars[uuid]; !seen && !actor.Admin {
			avatars[uuid] = nil
		}
		if _, seen := avatars[uuid]; !seen {
			link, err := a.activityUserAvatar(r.Context(), tx, uuid, session, now)
			if err != nil {
				return requestPerson{}, err
			}
			avatars[uuid] = nil
			if link != "" {
				avatars[uuid] = &link
			}
		}
		return requestPerson{UUID: uuid, Name: name, AvatarURL: avatars[uuid]}, nil
	}
	for i, v := range views {
		out[i].mediaRequestView = v
		var requester, requesterName string
		var decider, deciderName, decidedAt, failure, sentAt, lastSearched sql.NullString
		var searches int
		var keepSearching, arrReady bool
		var server, profile sql.NullInt64
		var folder, tags sql.NullString
		err := tx.QueryRowContext(r.Context(), `SELECT r.requested_by,coalesce(`+humanNameSQL("u")+`,''),r.decided_by,`+humanNameSQL("d")+`,r.decided_at,r.failure_code,
		 h.sent_at,coalesce(h.searches,0),h.last_searched_at,EXISTS(SELECT 1 FROM arr_search_settings k WHERE k.server_id=h.server_id AND k.enabled=1),h.arr_ready_at IS NOT NULL,
		 r.server_id,r.quality_profile_id,r.root_folder,r.tags
		 FROM media_requests r JOIN user_accounts u ON u.uuid=r.requested_by LEFT JOIN user_accounts d ON d.uuid=r.decided_by
		 LEFT JOIN request_handoffs h ON h.request_id=r.id AND h.stage='done' WHERE r.id=?`, v.ID).
			Scan(&requester, &requesterName, &decider, &deciderName, &decidedAt, &failure, &sentAt, &searches, &lastSearched, &keepSearching, &arrReady, &server, &profile, &folder, &tags)
		if err != nil {
			domainError(w, err)
			return
		}
		if server.Valid && profile.Valid && folder.Valid {
			o := &approvalOptions{ServerID: server.Int64, QualityProfileID: profile.Int64, RootFolder: folder.String, Tags: []int64{}}
			if tags.Valid && json.Unmarshal([]byte(tags.String), &o.Tags) != nil {
				domainError(w, errors.New("could not read a request's chosen tags"))
				return
			}
			out[i].Options = o
		}
		if out[i].RequestedBy, err = person(requester, requesterName); err != nil {
			domainError(w, err)
			return
		}
		if decider.Valid {
			p, err := person(decider.String, deciderName.String)
			if err != nil {
				domainError(w, err)
				return
			}
			out[i].DecidedBy = &p
		}
		if decidedAt.Valid {
			out[i].DecidedAt = &decidedAt.String
		}
		if failure.Valid && v.Status == "failed" {
			text := handoffFailureMessage(failure.String)
			out[i].Failure = &text
		}
		if sentAt.Valid && v.Status == "processing" {
			s := &requestSearchingView{SentAt: sentAt.String, Searches: searches, KeepSearching: keepSearching}
			if lastSearched.Valid {
				s.LastSearchedAt = &lastSearched.String
			}
			sent, err := time.Parse(time.RFC3339Nano, sentAt.String)
			s.StillSearching = err == nil && now.Sub(sent) >= requestStillAfter
			out[i].Searching = s
			kind := "radarr"
			if v.MediaType == "tv" {
				kind = "sonarr"
			}
			out[i].Arr = &requestArrView{Kind: kind, Ready: arrReady}
		}
	}
	respond(w, 200, map[string]any{"requests": out, "next_before": next})
}

// requestReviewSummary serves GET /api/admin-requests/summary: the pending
// count for the sidebar.
func (a *App) requestReviewSummary(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requestManager(w, r); !ok || !a.discoverAvailable(w, r) {
		return
	}
	var pending int
	if err := a.store.reader.QueryRowContext(r.Context(), "SELECT count(*) FROM media_requests WHERE status='pending'").Scan(&pending); err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"pending": pending})
}

// decideRequest serves POST /api/admin-requests/{request}/approve and
// /decline. Only a pending request at the revision the administrator saw
// can be decided; a decline may carry a reason shown to the requester.
func (a *App) decideRequest(decision string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, ok := a.requestManager(w, r)
		if !ok || !a.discoverAvailable(w, r) {
			return
		}
		id, err := strconv.ParseInt(r.PathValue("request"), 10, 64)
		if err != nil || id < 1 {
			fail(w, 404, "NOT_FOUND", "No such request")
			return
		}
		var input struct {
			Revision int64            `json:"revision"`
			Reason   *string          `json:"reason"`
			Options  *approvalOptions `json:"options"`
		}
		if !decodeStrictBody(w, r, &input) {
			return
		}
		if input.Options != nil && (decision != "approved" || !input.Options.valid()) {
			fail(w, 400, "INVALID_DECISION", "Only an approval takes options: a server, a quality profile, a root folder and up to 20 tags")
			return
		}
		var reason any
		if input.Reason != nil {
			text := strings.TrimSpace(*input.Reason)
			if decision != "declined" || len([]rune(text)) > 500 {
				fail(w, 400, "INVALID_DECISION", "Only a decline takes a reason, of at most 500 characters")
				return
			}
			if text != "" {
				reason = text
			}
		}
		if input.Revision < 1 {
			fail(w, 400, "INVALID_DECISION", "Give the request's revision")
			return
		}
		// Chosen options are checked against the server before the write, which
		// checks the server again.
		if input.Options != nil && !a.approvalOffered(w, r, id, *input.Options) {
			return
		}
		var kind string
		err = a.store.write(r.Context(), func(tx *sql.Tx) error {
			if err := requestReviewAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
				return err
			}
			var status string
			var revision int64
			var fourK bool
			if err := tx.QueryRowContext(r.Context(), "SELECT status,revision,media_type,is_4k FROM media_requests WHERE id=?", id).Scan(&status, &revision, &kind, &fourK); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return ErrNotFound
				}
				return err
			}
			if revision != input.Revision {
				return errRequestChanged
			}
			// A failed hand-off can be declined instead of retried.
			if status != "pending" && !(status == "failed" && decision == "declined") {
				return ErrConflict
			}
			// An approval needs a Radarr or Sonarr of the request's quality to
			// send the request to: the chosen one, or the default.
			if decision == "approved" && input.Options != nil {
				var fits bool
				if err := tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM arr_servers WHERE id=? AND enabled=1 AND kind=? AND is_4k=?)",
					input.Options.ServerID, arrKindFor(kind), fourK).Scan(&fits); err != nil {
					return err
				}
				if !fits {
					return errApprovalServer
				}
			} else if decision == "approved" {
				if err := requireArrReady(r.Context(), tx, kind, fourK); err != nil {
					return err
				}
			}
			at := time.Now()
			now := utcTimestamp(at)
			if _, err := tx.ExecContext(r.Context(), `UPDATE media_requests SET status=?,decided_by=?,decided_at=?,decline_reason=?,failure_code=NULL,revision=revision+1,updated_at=? WHERE id=?`,
				decision, actor.UUID, now, reason, now, id); err != nil {
				return err
			}
			if decision == "approved" {
				if err := queueHandoff(r.Context(), tx, id, at); err != nil {
					return err
				}
				if o := input.Options; o != nil {
					tags, err := json.Marshal(o.Tags)
					if err != nil {
						return err
					}
					if _, err := tx.ExecContext(r.Context(), "UPDATE request_handoffs SET server_id=?,quality_profile_id=?,root_folder=?,tags=? WHERE request_id=?",
						o.ServerID, o.QualityProfileID, o.RootFolder, string(tags), id); err != nil {
						return err
					}
					// The request keeps what was sent, so the list shows the approval's choice.
					if _, err := tx.ExecContext(r.Context(), "UPDATE media_requests SET server_id=?,quality_profile_id=?,root_folder=?,tags=? WHERE id=?",
						o.ServerID, o.QualityProfileID, o.RootFolder, string(tags), id); err != nil {
						return err
					}
				}
			} else if _, err := tx.ExecContext(r.Context(), "DELETE FROM request_handoffs WHERE request_id=?", id); err != nil {
				return err
			}
			if err := resolveRequestNotices(r.Context(), tx, id, noticeRequestPending, noticeRequestFailed); err != nil {
				return err
			}
			notice := noticeRequestApproved
			if decision == "declined" {
				notice = noticeRequestDeclined
			}
			if err := notifyRequesters(r.Context(), tx, id, notice); err != nil {
				return err
			}
			details := map[string]any{"request_id": id}
			if reason != nil {
				details["reason"] = reason
			}
			if input.Options != nil {
				details["options"] = input.Options
			}
			return auditDetails(r.Context(), tx, actor.UUID, "request."+strings.TrimSuffix(decision, "d"), details)
		})
		switch {
		case errors.Is(err, ErrNotFound):
			fail(w, 404, "NOT_FOUND", "No such request")
		case errors.Is(err, errRequestChanged):
			fail(w, 409, "REQUEST_CHANGED", "This request changed since you opened it; reload and try again")
		case errors.Is(err, errArrNotSetUp):
			arrNotSetUp(w, kind)
		case errors.Is(err, errApprovalServer):
			approvalServerMismatch(w)
		case errors.Is(err, ErrConflict):
			fail(w, 409, "REQUEST_NOT_PENDING", "Only a pending request can be approved, or a pending or failed one declined")
		case err != nil:
			domainError(w, err)
		default:
			if decision == "approved" {
				a.wakeHandoffs()
			}
			respond(w, 200, map[string]any{"id": id, "status": decision})
		}
	}
}

var (
	errRequestChanged = errors.New("request changed")
	errApprovalServer = errors.New("server doesn't fit the request")
)

// approvalOptions are an administrator's choices when approving: the server
// and how it adds the title, in place of the default server's settings.
type approvalOptions struct {
	ServerID         int64   `json:"server_id"`
	QualityProfileID int64   `json:"quality_profile_id"`
	RootFolder       string  `json:"root_folder"`
	Tags             []int64 `json:"tags"`
}

func (o approvalOptions) valid() bool {
	if o.ServerID < 1 || o.QualityProfileID < 1 || o.RootFolder == "" || len(o.RootFolder) > 1024 || len(o.Tags) > 20 {
		return false
	}
	for i, tag := range o.Tags {
		if tag < 1 || slices.Contains(o.Tags[:i], tag) {
			return false
		}
	}
	return true
}

// arrKindFor names the application that takes requests of a media type.
func arrKindFor(mediaType string) string {
	if mediaType == "tv" {
		return "sonarr"
	}
	return "radarr"
}

func approvalServerMismatch(w http.ResponseWriter) {
	fail(w, 400, "INVALID_SERVER", "Choose an enabled server of the request's kind and quality: a 4K server for a 4K request, a standard one otherwise")
}

// approvalOffered checks that the chosen server fits the request and offers
// the chosen profile, folder and tags. It writes the failure and returns
// false when they don't.
func (a *App) approvalOffered(w http.ResponseWriter, r *http.Request, request int64, o approvalOptions) bool {
	var mediaType string
	var fourK bool
	err := a.store.reader.QueryRowContext(r.Context(), "SELECT media_type,is_4k FROM media_requests WHERE id=?", request).Scan(&mediaType, &fourK)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 404, "NOT_FOUND", "No such request")
		return false
	}
	if err != nil {
		domainError(w, err)
		return false
	}
	return a.optionsOffered(w, r, mediaType, fourK, o)
}

// optionsOffered checks, outside any transaction, that a server fits a
// request of this kind and quality and offers the chosen profile, folder and
// tags, asking the server itself. It writes the failure and returns false
// when they don't.
func (a *App) optionsOffered(w http.ResponseWriter, r *http.Request, mediaType string, fourK bool, o approvalOptions) bool {
	var kind, address, key string
	var serverFourK, enabled bool
	err := a.store.reader.QueryRowContext(r.Context(), "SELECT kind,url,api_key,is_4k,enabled FROM arr_servers WHERE id=?", o.ServerID).Scan(&kind, &address, &key, &serverFourK, &enabled)
	if errors.Is(err, sql.ErrNoRows) || err == nil && (kind != arrKindFor(mediaType) || serverFourK != fourK || !enabled) {
		approvalServerMismatch(w)
		return false
	}
	if err != nil {
		domainError(w, err)
		return false
	}
	client, err := newArrClient(kind, address, key, a.ProviderHTTP)
	if err != nil {
		arrFailure(w, kind, err)
		return false
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	inspection, err := client.inspect(ctx)
	if err != nil {
		arrFailure(w, kind, err)
		return false
	}
	chosen := arrServerInput{QualityProfileID: o.QualityProfileID, RootFolder: o.RootFolder, Tags: o.Tags}
	if !chosen.offeredBy(inspection) {
		fail(w, 409, "OPTION_NOT_OFFERED", "The server no longer offers that quality profile, root folder or tag; test it again and choose")
		return false
	}
	return true
}
