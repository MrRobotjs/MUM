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

// requestPerson names an account on the Requests page. MUM accounts show
// their own avatar, never a picture from a linked server account.
type requestPerson struct {
	UUID string `json:"uuid"`
	Name string `json:"name"`
}

// reviewRequestView is a request as administrators see it: who asked and who
// decided, which members never see.
type reviewRequestView struct {
	mediaRequestView
	RequestedBy requestPerson  `json:"requested_by"`
	DecidedBy   *requestPerson `json:"decided_by"`
	DecidedAt   *string        `json:"decided_at"`
	// Failure says why a hand-off to an Arr app failed, in fixed words.
	Failure *string `json:"failure"`
	// RequestedAgain is the status of another open request that covers the
	// same as this failed one, which then can't be retried.
	RequestedAgain *string `json:"requested_again"`
	// Searching is how Keep searching has looked for a request that was
	// sent and hasn't reached a library yet.
	Searching *requestSearchingView `json:"searching"`
	// Arr is whether the Arr app has the files of a request that was
	// sent and hasn't been marked ready yet.
	Arr *requestArrView `json:"arr"`
	// Options are the app settings chosen with the request, where
	// approving with options starts; null when none were chosen or the
	// app is gone.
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
	// KeepSearching is whether Keep searching is on for the app it went to.
	KeepSearching bool `json:"keep_searching"`
	// StillSearching flags a request that hasn't arrived 14 days after it was sent.
	StillSearching bool `json:"still_searching"`
}

var reviewStatuses = map[string]string{
	"pending": "r.status='pending'", "approved": "r.status='approved'", "declined": "r.status='declined'",
	"processing": "r.status='processing'", "failed": "r.status='failed'", "completed": "r.status='completed'", "all": "1=1",
	"searching": "r.status='processing' AND " + downloadStageSQL + "=''", "downloading": downloadStageSQL + "='downloading'", "downloaded": downloadStageSQL + "='downloaded'",
}

// requestReviewAuthority rechecks, inside a transaction, that the session is
// current and its account still reviews requests (administrators do).
func requestReviewAuthority(ctx context.Context, tx *sql.Tx, actor, access string) error {
	if err := accountPreferenceAuthority(ctx, tx, actor, access); err != nil {
		return err
	}
	return requirePermission(ctx, tx, actor, "review_requests")
}

// reviewRequests serves GET /api/admin-requests?status= (optionally with
// media_type= and tmdb_id= or album_id= for one title) to administrators and
// View Requests holders, 25 a page, searched by title, artist and requester,
// filtered and sorted as requestFiltersFrom reads them.
func (a *App) reviewRequests(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "view_requests")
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
	filters, ok := requestFiltersFrom(w, query, "("+requestTitleText+"||char(10)||coalesce((SELECT "+humanNameSQL("u")+" FROM user_accounts u WHERE u.uuid=r.requested_by),''))")
	if !ok {
		return
	}
	if strings.Contains(filter, "?") {
		filters.and(filter, downloadStageSince(time.Now()))
	} else {
		filters.and(filter)
	}
	const page = 25
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	// One title's requests, for its Manage panel.
	if query.Has("tmdb_id") || query.Has("album_id") {
		title, ok := titleRefFrom(query)
		if !ok {
			fail(w, 400, "INVALID_REQUEST", "Give a movie or show and its TMDB ID, or an album and its MusicBrainz ID")
			return
		}
		filters.and(titleRefSQL, title.args()...)
	}
	views, err := a.readRequests(r.Context(), tx, actor.UUID, session, page+1, filters)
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
	now := time.Now()
	for i, v := range views {
		out[i].mediaRequestView = v
		var requester, requesterName string
		var decider, deciderName, decidedAt, failure, again, sentAt, lastSearched sql.NullString
		var searches int
		var keepSearching, arrReady bool
		var server, profile sql.NullInt64
		var folder, tags sql.NullString
		err := tx.QueryRowContext(r.Context(), `SELECT r.requested_by,coalesce(`+humanNameSQL("u")+`,''),r.decided_by,`+humanNameSQL("d")+`,r.decided_at,r.failure_code,CASE WHEN r.status='failed' THEN `+requestedAgainSQL+` END,
		 h.sent_at,coalesce(h.searches,0),h.last_searched_at,EXISTS(SELECT 1 FROM keep_searching_settings k WHERE k.app_id=h.app_id AND k.enabled=1),h.arr_ready_at IS NOT NULL,
		 r.app_id,r.quality_profile_id,r.root_folder,r.tags
		 FROM media_requests r JOIN user_accounts u ON u.uuid=r.requested_by LEFT JOIN user_accounts d ON d.uuid=r.decided_by
		 LEFT JOIN request_handoffs h ON h.request_id=r.id AND h.stage='done' WHERE r.id=?`, v.ID).
			Scan(&requester, &requesterName, &decider, &deciderName, &decidedAt, &failure, &again, &sentAt, &searches, &lastSearched, &keepSearching, &arrReady, &server, &profile, &folder, &tags)
		if err != nil {
			domainError(w, err)
			return
		}
		if server.Valid && profile.Valid && folder.Valid {
			o := &approvalOptions{AppID: server.Int64, QualityProfileID: profile.Int64, RootFolder: folder.String, Tags: []int64{}}
			if tags.Valid && json.Unmarshal([]byte(tags.String), &o.Tags) != nil {
				domainError(w, errors.New("could not read a request's chosen tags"))
				return
			}
			out[i].Options = o
		}
		out[i].RequestedBy = requestPerson{UUID: requester, Name: requesterName}
		if decider.Valid {
			out[i].DecidedBy = &requestPerson{UUID: decider.String, Name: deciderName.String}
		}
		if decidedAt.Valid {
			out[i].DecidedAt = &decidedAt.String
		}
		if failure.Valid && v.Status == "failed" {
			text := handoffFailureMessage(failure.String)
			if failure.String == handoffNoApp {
				switch err := requireHandoffApp(r.Context(), tx, v.ID, v.MediaType); {
				case err == nil:
					text = handoffAppBack
				case !errors.Is(err, errArrNotSetUp):
					domainError(w, err)
					return
				}
			}
			out[i].Failure = &text
		}
		if again.Valid {
			out[i].RequestedAgain = &again.String
		}
		if sentAt.Valid && v.Status == "processing" {
			s := &requestSearchingView{SentAt: sentAt.String, Searches: searches, KeepSearching: keepSearching}
			if lastSearched.Valid {
				s.LastSearchedAt = &lastSearched.String
			}
			sent, err := time.Parse(time.RFC3339Nano, sentAt.String)
			s.StillSearching = err == nil && now.Sub(sent) >= requestStillAfter
			out[i].Searching = s
			out[i].Arr = &requestArrView{Kind: arrKindFor(v.MediaType), Ready: arrReady}
		}
	}
	respond(w, 200, map[string]any{"requests": out, "next_before": next})
}

// requestReviewSummary serves GET /api/admin-requests/summary: how many
// requests wait for a decision and how many failed.
func (a *App) requestReviewSummary(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r, "view_requests"); !ok || !a.discoverAvailable(w, r) {
		return
	}
	var pending, failed int
	if err := a.store.reader.QueryRowContext(r.Context(), "SELECT (SELECT count(*) FROM media_requests WHERE status='pending'),(SELECT count(*) FROM media_requests WHERE status='failed')").Scan(&pending, &failed); err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"pending": pending, "failed": failed})
}

// decideRequest serves POST /api/admin-requests/{request}/approve and
// /decline. Only a pending request at the revision the administrator saw
// can be decided; a decline may carry a reason shown to the requester.
func (a *App) decideRequest(decision string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, ok := a.require(w, r, "review_requests")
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
			fail(w, 400, "INVALID_DECISION", "Only an approval takes options: an app, a quality profile, a root folder and up to 20 tags")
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
		// Chosen options are checked against the app before the write, which
		// checks the app again.
		if input.Options != nil && !a.approvalOffered(w, r, id, *input.Options) {
			return
		}
		err = a.saveDecision(r.Context(), requestDecision{actor: actor.UUID, request: id, revision: input.Revision, decision: decision, reason: reason, options: input.Options,
			authority: func(ctx context.Context, tx *sql.Tx) error {
				return accountPreferenceAuthority(ctx, tx, actor.UUID, bearer(r))
			}})
		if err != nil {
			failRequest(w, err)
			return
		}
		respond(w, 200, map[string]any{"id": id, "status": decision})
	}
}

// requestDecision approves or declines the request a person saw.
type requestDecision struct {
	actor             string
	request, revision int64
	decision          string // approved or declined
	reason            any    // text, or nil for none
	options           *approvalOptions
	// authority checks, inside the write, that actor is still signed in.
	authority func(ctx context.Context, tx *sql.Tx) error
}

// saveDecision decides a request, from current grants.
func (a *App) saveDecision(ctx context.Context, d requestDecision) error {
	id, decision := d.request, d.decision
	var kind string
	err := a.store.write(ctx, func(tx *sql.Tx) error {
		if err := d.authority(ctx, tx); err != nil {
			return err
		}
		if err := requirePermission(ctx, tx, d.actor, "review_requests"); err != nil {
			return err
		}
		var status string
		var revision int64
		var fourK bool
		if err := tx.QueryRowContext(ctx, "SELECT status,revision,media_type,is_4k FROM media_requests WHERE id=?", id).Scan(&status, &revision, &kind, &fourK); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if revision != d.revision {
			return errRequestChanged
		}
		// A failed hand-off can be declined instead of retried.
		if status != "pending" && !(status == "failed" && decision == "declined") {
			return ErrConflict
		}
		// An approval needs an Arr app of the request's kind and quality to
		// send it to: the chosen one, or the default.
		if decision == "approved" && d.options != nil {
			var fits bool
			if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM arr_apps WHERE id=? AND enabled=1 AND kind=? AND is_4k=? AND "+arrCanAddSQL+")",
				d.options.AppID, arrKindFor(kind), fourK).Scan(&fits); err != nil {
				return err
			}
			if !fits {
				return errApprovalApp
			}
		} else if decision == "approved" {
			if err := requireArrReady(ctx, tx, kind, fourK); err != nil {
				return err
			}
		}
		at := time.Now()
		now := utcTimestamp(at)
		if _, err := tx.ExecContext(ctx, `UPDATE media_requests SET status=?,decided_by=?,decided_at=?,decline_reason=?,failure_code=NULL,revision=revision+1,updated_at=? WHERE id=?`,
			decision, d.actor, now, d.reason, now, id); err != nil {
			return err
		}
		if decision == "approved" {
			if err := queueHandoff(ctx, tx, id, at); err != nil {
				return err
			}
			if o := d.options; o != nil {
				tags, err := json.Marshal(o.Tags)
				if err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, "UPDATE request_handoffs SET app_id=?,quality_profile_id=?,root_folder=?,tags=? WHERE request_id=?",
					o.AppID, o.QualityProfileID, o.RootFolder, string(tags), id); err != nil {
					return err
				}
				// The request keeps what was sent, so the list shows the approval's choice.
				if _, err := tx.ExecContext(ctx, "UPDATE media_requests SET app_id=?,quality_profile_id=?,root_folder=?,tags=? WHERE id=?",
					o.AppID, o.QualityProfileID, o.RootFolder, string(tags), id); err != nil {
					return err
				}
			}
		} else if _, err := tx.ExecContext(ctx, "DELETE FROM request_handoffs WHERE request_id=?", id); err != nil {
			return err
		}
		if err := resolveRequestNotices(ctx, tx, id, noticeRequestPending, noticeRequestFailed); err != nil {
			return err
		}
		notice := noticeRequestApproved
		if decision == "declined" {
			notice = noticeRequestDeclined
		}
		if err := notifyRequesters(ctx, tx, id, notice); err != nil {
			return err
		}
		details := map[string]any{"request_id": id}
		if d.reason != nil {
			details["reason"] = d.reason
		}
		if d.options != nil {
			details["options"] = d.options
		}
		return auditDetails(ctx, tx, d.actor, "request."+strings.TrimSuffix(decision, "d"), details)
	})
	switch {
	case errors.Is(err, ErrNotFound):
		return &requestProblem{404, "NOT_FOUND", "No such request"}
	case errors.Is(err, errRequestChanged):
		return &requestProblem{409, "REQUEST_CHANGED", "This request changed since you opened it; reload and try again"}
	case errors.Is(err, errArrNotSetUp):
		return &requestProblem{409, "ARR_NOT_SET_UP", arrNotSetUpText(kind)}
	case errors.Is(err, errApprovalApp):
		return wrongApp
	case errors.Is(err, ErrConflict):
		return &requestProblem{409, "REQUEST_NOT_PENDING", "Only a pending request can be approved, or a pending or failed one declined"}
	case err != nil:
		return err
	}
	if decision == "approved" {
		a.wakeHandoffs()
	}
	a.discordBot.requestsChanged()
	return nil
}

var (
	errRequestChanged = errors.New("request changed")
	errApprovalApp    = errors.New("app doesn't fit the request")
)

// approvalOptions are an administrator's choices when approving: the app
// and how it adds the title, in place of the default app's settings.
type approvalOptions struct {
	AppID            int64   `json:"app_id"`
	QualityProfileID int64   `json:"quality_profile_id"`
	RootFolder       string  `json:"root_folder"`
	Tags             []int64 `json:"tags"`
}

func (o approvalOptions) valid() bool {
	if o.AppID < 1 || o.QualityProfileID < 1 || o.RootFolder == "" || len(o.RootFolder) > 1024 || len(o.Tags) > 20 {
		return false
	}
	for i, tag := range o.Tags {
		if tag < 1 || slices.Contains(o.Tags[:i], tag) {
			return false
		}
	}
	return true
}

var wrongApp = &requestProblem{400, "INVALID_APP", "Choose an enabled app of the request's kind and quality: a 4K app for a 4K request, a standard one otherwise"}

// approvalOffered checks that the chosen app fits the request and offers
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

// optionsOffered checks, outside any transaction, that an app fits a
// request of this kind and quality and offers the chosen profile, folder and
// tags, asking the app itself. It writes the failure and returns false
// when they don't.
func (a *App) optionsOffered(w http.ResponseWriter, r *http.Request, mediaType string, fourK bool, o approvalOptions) bool {
	var kind, address, key string
	var serverFourK, enabled bool
	err := a.store.reader.QueryRowContext(r.Context(), "SELECT kind,url,api_key,is_4k,enabled AND "+arrCanAddSQL+" FROM arr_apps WHERE id=?", o.AppID).Scan(&kind, &address, &key, &serverFourK, &enabled)
	if errors.Is(err, sql.ErrNoRows) || err == nil && (kind != arrKindFor(mediaType) || serverFourK != fourK || !enabled) {
		failRequest(w, wrongApp)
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
	inspection, err := client.Inspect(ctx)
	if err != nil {
		arrFailure(w, kind, err)
		return false
	}
	chosen := arrAppInput{Kind: kind, QualityProfileID: o.QualityProfileID, RootFolder: o.RootFolder, Tags: o.Tags}
	if !chosen.offeredBy(inspection) {
		fail(w, 409, "OPTION_NOT_OFFERED", "The app no longer offers that quality profile, root folder or tag; test it again and choose")
		return false
	}
	return true
}
