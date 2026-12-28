package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"app/server/arrapps/arrapp"
)

// Approved requests are handed to the default standard Radarr (movies), Sonarr
// (shows) or Lidarr (albums) app by a background worker. Each step that changes the remote
// app is recorded first, so a reply lost to a timeout or a restart is
// settled by looking the title up again rather than by sending the add twice.

const (
	handoffLease       = 3 * time.Minute
	handoffRunTimeout  = 2 * time.Minute
	handoffMaxAttempts = 6
)

// handoffBackoff is the wait before attempt n+1 after an app could not be
// reached on attempt n.
var handoffBackoff = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour, 3 * time.Hour}

// Failure codes stored on a request. They are fixed values; remote replies
// are never stored or shown.
const (
	handoffNoApp          = "ARR_APP_MISSING"
	handoffUnreachable    = "ARR_UNREACHABLE"
	handoffUnauthorized   = "ARR_UNAUTHORIZED"
	handoffRejected       = "ARR_REJECTED"
	handoffUnexpected     = "ARR_UNEXPECTED_RESPONSE"
	handoffNotFound       = "ARR_TITLE_NOT_FOUND"
	handoffAddUnconfirmed = "ARR_ADD_UNCONFIRMED"
	handoffNoTVDB         = "SONARR_NO_TVDB_ID"
	handoffNoSeasons      = "SONARR_SEASONS_NOT_FOUND"
	handoffNoMetadata     = "LIDARR_NO_METADATA_PROFILE"
	handoffAdding         = "LIDARR_ADDING_ARTIST"
	handoffRemoved        = "ARR_TITLE_REMOVED"
	handoffNotInApp       = "ARR_TITLE_NOT_IN_APP" // approved in Seerr, before MUM
)

type handoffJob struct {
	RequestID                       int64
	Kind                            string
	AppID                           int64
	URL, Key                        string
	Stage                           string
	RemoteID                        int64
	Attempts                        int
	TMDBID                          int64
	TVDBID                          int64
	AlbumID                         string
	Seasons                         []int
	Profile, MetadataProfile        int64
	RootFolder                      string
	Tags                            []int64
	MinimumAvailability, SeriesType string
	SeasonFolders, SearchOnAdd      bool
	// RequesterTag is the tag label naming who asked, when the app tags
	// requests; empty otherwise.
	RequesterTag string
}

// handoffOutcome is what an attempt ended with: done, retry (the app
// could not be reached) or failed. Stage is the stage to keep.
type handoffOutcome struct {
	Added    bool
	Result   string
	Stage    string
	RemoteID int64
	Code     string
}

func handoffDone(id int64) handoffOutcome {
	return handoffOutcome{Result: "done", Stage: "done", RemoteID: id}
}

func handoffFailed(stage, code string) handoffOutcome {
	return handoffOutcome{Result: "failed", Stage: stage, Code: code}
}

// handoffError sorts a remote failure: an app that can't be reached or
// answers with a server error is tried again later; anything else fails.
func handoffError(stage string, err error) handoffOutcome {
	if status, ok := errors.AsType[*providerHTTPError](err); ok {
		switch {
		case status.StatusCode == 401 || status.StatusCode == 403:
			return handoffFailed(stage, handoffUnauthorized)
		case status.StatusCode == 429 || status.StatusCode >= 500:
			return handoffOutcome{Result: "retry", Stage: stage, Code: handoffUnreachable}
		}
		return handoffFailed(stage, handoffRejected)
	}
	switch {
	case errors.Is(err, arrapp.ErrNoTVDB):
		return handoffFailed(stage, handoffNoTVDB)
	case errors.Is(err, arrapp.ErrNoSeasons):
		return handoffFailed(stage, handoffNoSeasons)
	case errors.Is(err, arrapp.ErrNoMetadataProfile):
		return handoffFailed(stage, handoffNoMetadata)
	case errors.Is(err, arrapp.ErrAdding):
		return handoffOutcome{Result: "retry", Stage: stage, Code: handoffAdding}
	case errors.Is(err, arrapp.ErrMalformed):
		return handoffFailed(stage, handoffUnexpected)
	}
	return handoffOutcome{Result: "retry", Stage: stage, Code: handoffUnreachable}
}

// rejected reports whether the write did not happen: it was never sent, or the
// app answered it with a client error.
func rejected(err error) bool {
	if errors.Is(err, arrapp.ErrNotSent) {
		return true
	}
	status, ok := errors.AsType[*providerHTTPError](err)
	return ok && status.StatusCode >= 400 && status.StatusCode < 500 && status.StatusCode != 408 && status.StatusCode != 429
}

var errHandoffLost = errors.New("hand-off no longer held")

// queueHandoff records an approved request for the worker.
func queueHandoff(ctx context.Context, tx *sql.Tx, request int64, now time.Time) error {
	stamp := utcTimestamp(now)
	// The request's chosen app settings go with it while that app is
	// still on and of the request's kind and quality; otherwise (deleted,
	// turned off or changed) the default app's own settings apply.
	_, err := tx.ExecContext(ctx, `INSERT INTO request_handoffs(request_id,kind,app_id,quality_profile_id,root_folder,tags,next_attempt_at,created_at,updated_at)
	 SELECT m.id,`+arrKindSQL("m.media_type")+`,s.id,
	  CASE WHEN s.id IS NOT NULL THEN m.quality_profile_id END,CASE WHEN s.id IS NOT NULL THEN m.root_folder END,CASE WHEN s.id IS NOT NULL THEN m.tags END,
	  ?,?,? FROM media_requests m
	 LEFT JOIN arr_apps s ON s.id=m.app_id AND s.enabled=1 AND s.is_4k=m.is_4k AND s.kind=`+arrKindSQL("m.media_type")+` AND `+arrCanAddSQL+`
	 WHERE m.id=?
	 ON CONFLICT(request_id) DO UPDATE SET attempts=0,next_attempt_at=excluded.next_attempt_at,runner_id=NULL,lease_until=NULL,updated_at=excluded.updated_at`,
		stamp, stamp, stamp, request)
	return err
}

// wakeHandoffs lets the worker start on new work without waiting for its tick.
func (a *App) wakeHandoffs() {
	select {
	case a.scheduler.handoffWake <- struct{}{}:
	default:
	}
}

// handoffAppWait is how often a request with no app to go to looks
// for one again.
const handoffAppWait = time.Minute

// claimHandoff takes the most overdue hand-off of an approved request, or one
// whose runner stopped holding it, and reads everything the attempt needs.
// A request with no default app waits; one whose chosen app is gone
// fails here.
func (a *App) claimHandoff(ctx context.Context, now time.Time) (*handoffJob, bool, error) {
	var job *handoffJob
	ran := false
	err := a.store.write(ctx, func(tx *sql.Tx) error {
		// While Discover is off, approved requests wait here.
		if feature, err := readDiscoverSettings(ctx, tx); err != nil || !feature.Enabled {
			return err
		}
		var j handoffJob
		var server sql.NullInt64
		var tvdb sql.NullInt64
		var asker, askerName string
		var fourK bool
		var profile sql.NullInt64
		var folder, chosenTags sql.NullString
		stamp := utcTimestamp(now)
		err := tx.QueryRowContext(ctx, `SELECT h.request_id,h.kind,h.app_id,h.stage,coalesce(h.remote_id,0),h.attempts,coalesce(t.tmdb_id,0),t.tvdb_id,coalesce(t.album_id,''),r.requested_by,coalesce(`+humanNameSQL("u")+`,''),
		 r.is_4k,h.quality_profile_id,h.root_folder,h.tags
		 FROM request_handoffs h JOIN media_requests r ON r.id=h.request_id JOIN request_titles t ON t.id=r.title_id LEFT JOIN user_accounts u ON u.uuid=r.requested_by
		 WHERE r.status='approved' AND h.stage<>'done' AND (h.runner_id IS NULL AND h.next_attempt_at<=? OR h.runner_id IS NOT NULL AND h.lease_until<?)
		 ORDER BY h.next_attempt_at,h.request_id LIMIT 1`, stamp, stamp).
			Scan(&j.RequestID, &j.Kind, &server, &j.Stage, &j.RemoteID, &j.Attempts, &j.TMDBID, &tvdb, &j.AlbumID, &asker, &askerName, &fourK, &profile, &folder, &chosenTags)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		ran = true
		j.TVDBID = tvdb.Int64
		// The app is chosen once: the one picked at approval, or the kind's
		// default of the request's quality when the hand-off starts.
		query := "SELECT id,url,api_key,coalesce(quality_profile_id,0),coalesce(metadata_profile_id,0),coalesce(root_folder,''),tags,coalesce(minimum_availability,''),coalesce(series_type,''),coalesce(season_folders,0),search_on_add,tag_requests FROM arr_apps WHERE enabled=1 AND "
		args := []any{}
		if server.Valid {
			query += "id=?"
			args = append(args, server.Int64)
		} else {
			query += "kind=? AND is_default=1 AND is_4k=?"
			args = append(args, j.Kind, fourK)
		}
		var tags string
		var tagRequests bool
		err = tx.QueryRowContext(ctx, query, args...).Scan(&j.AppID, &j.URL, &j.Key, &j.Profile, &j.MetadataProfile, &j.RootFolder, &tags, &j.MinimumAvailability, &j.SeriesType, &j.SeasonFolders, &j.SearchOnAdd, &tagRequests)
		if errors.Is(err, sql.ErrNoRows) && !server.Valid {
			// No default app yet: the request waits until one is connected.
			_, err := tx.ExecContext(ctx, "UPDATE request_handoffs SET next_attempt_at=? WHERE request_id=?", utcTimestamp(now.Add(handoffAppWait)), j.RequestID)
			ran = false
			return err
		}
		if errors.Is(err, sql.ErrNoRows) {
			return failHandoff(ctx, tx, j.RequestID, j.Stage, handoffNoApp, now)
		}
		if err != nil {
			return err
		}
		// Choices made at approval replace the app's own.
		if chosenTags.Valid {
			tags = chosenTags.String
		}
		if json.Unmarshal([]byte(tags), &j.Tags) != nil {
			j.Tags = []int64{}
		}
		if profile.Valid {
			j.Profile = profile.Int64
		}
		if folder.Valid {
			j.RootFolder = folder.String
		}
		if tagRequests {
			j.RequesterTag = arrapp.RequesterTagLabel(askerName, asker)
		}
		rows, err := tx.QueryContext(ctx, "SELECT season_number FROM media_request_seasons WHERE request_id=? ORDER BY season_number", j.RequestID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var n int
			if err := rows.Scan(&n); err != nil {
				return err
			}
			j.Seasons = append(j.Seasons, n)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		j.Attempts++
		if _, err := tx.ExecContext(ctx, "UPDATE request_handoffs SET app_id=?,runner_id=?,lease_until=?,attempts=?,updated_at=? WHERE request_id=?",
			j.AppID, a.scheduler.runner, utcTimestamp(now.Add(handoffLease)), j.Attempts, stamp, j.RequestID); err != nil {
			return err
		}
		job = &j
		return nil
	})
	return job, ran, err
}

// failHandoff marks the request failed with a fixed code; an administrator
// can retry it.
func failHandoff(ctx context.Context, tx *sql.Tx, request int64, stage, code string, now time.Time) error {
	stamp := utcTimestamp(now)
	if _, err := tx.ExecContext(ctx, "UPDATE request_handoffs SET stage=?,runner_id=NULL,lease_until=NULL,next_attempt_at=NULL,updated_at=? WHERE request_id=?", stage, stamp, request); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, "UPDATE media_requests SET status='failed',failure_code=?,revision=revision+1,updated_at=? WHERE id=? AND status='approved'", code, stamp, request)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return err
	}
	return notifyAdministrators(ctx, tx, request, noticeRequestFailed)
}

// checkpointHandoff records the step about to be sent. It only applies while
// this runner holds the hand-off and the request is still approved.
func (a *App) checkpointHandoff(ctx context.Context, job *handoffJob, stage string, remote int64) error {
	return a.store.write(ctx, func(tx *sql.Tx) error {
		var id any
		if remote > 0 {
			id = remote
		}
		now := time.Now()
		result, err := tx.ExecContext(ctx, `UPDATE request_handoffs SET stage=?,remote_id=coalesce(?,remote_id),lease_until=?,updated_at=?
		 WHERE request_id=? AND runner_id=? AND EXISTS(SELECT 1 FROM media_requests WHERE id=? AND status='approved')`,
			stage, id, utcTimestamp(now.Add(handoffLease)), utcTimestamp(now), job.RequestID, a.scheduler.runner, job.RequestID)
		if err != nil {
			return err
		}
		if n, _ := result.RowsAffected(); n != 1 {
			return errHandoffLost
		}
		job.Stage = stage
		return nil
	})
}

// finishHandoff records an attempt's outcome while this runner still holds
// the hand-off.
func (a *App) finishHandoff(ctx context.Context, job *handoffJob, out handoffOutcome, now time.Time) error {
	return a.store.write(ctx, func(tx *sql.Tx) error {
		var held bool
		err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM request_handoffs WHERE request_id=? AND runner_id=?)", job.RequestID, a.scheduler.runner).Scan(&held)
		if err != nil || !held {
			return err
		}
		stamp := utcTimestamp(now)
		if out.Result == "retry" && job.Attempts >= handoffMaxAttempts {
			out.Result = "failed"
		}
		switch out.Result {
		case "done":
			if _, err := tx.ExecContext(ctx, "UPDATE request_handoffs SET stage='done',remote_id=?,added_by_request=? AND EXISTS(SELECT 1 FROM arr_apps WHERE id=? AND url=? AND api_key=?),runner_id=NULL,lease_until=NULL,next_attempt_at=NULL,sent_at=?,searches=0,last_searched_at=NULL,updated_at=? WHERE request_id=?", out.RemoteID, out.Added, job.AppID, job.URL, job.Key, stamp, stamp, job.RequestID); err != nil {
				return err
			}
			_, err = tx.ExecContext(ctx, "UPDATE media_requests SET status='processing',failure_code=NULL,revision=revision+1,updated_at=? WHERE id=? AND status='approved'", stamp, job.RequestID)
			return err
		case "retry":
			wait := handoffBackoff[min(job.Attempts, len(handoffBackoff))-1]
			_, err = tx.ExecContext(ctx, "UPDATE request_handoffs SET stage=?,runner_id=NULL,lease_until=NULL,next_attempt_at=?,updated_at=? WHERE request_id=?", out.Stage, utcTimestamp(now.Add(wait)), stamp, job.RequestID)
			return err
		}
		return failHandoff(ctx, tx, job.RequestID, out.Stage, out.Code, now)
	})
}

// request is what the app is asked for.
func (j *handoffJob) request() arrapp.Request {
	return arrapp.Request{TMDBID: j.TMDBID, TVDBID: j.TVDBID, AlbumID: j.AlbumID, Seasons: j.Seasons, QualityProfile: j.Profile, MetadataProfile: j.MetadataProfile, RootFolder: j.RootFolder, Tags: slices.Clone(j.Tags),
		SearchOnAdd: j.SearchOnAdd, MinimumAvailability: j.MinimumAvailability, SeriesType: j.SeriesType, SeasonFolders: j.SeasonFolders}
}

// executeHandoff does the remote part of one attempt.
func (a *App) executeHandoff(ctx context.Context, job *handoffJob) handoffOutcome {
	client, err := newArrRequests(job.Kind, job.URL, job.Key, a.ProviderHTTP)
	if err != nil {
		return handoffFailed(job.Stage, handoffNoApp)
	}
	want := job.request()
	title, err := client.Find(ctx, want)
	if err != nil {
		return handoffError(job.Stage, err)
	}
	if title == nil {
		if job.Stage == "adding" {
			// An earlier add's reply was lost and the title isn't there: an
			// administrator decides whether to send it again.
			return handoffFailed("queued", handoffAddUnconfirmed)
		}
		return a.addTitle(ctx, client, job, want)
	}
	return a.monitorTitle(ctx, client, job, want, title)
}

// addTitle sends a title the app doesn't have, recording the add first.
func (a *App) addTitle(ctx context.Context, client arrRequests, job *handoffJob, want arrapp.Request) handoffOutcome {
	title, err := client.Describe(ctx, want)
	if err != nil {
		return handoffError("queued", err)
	}
	if title == nil {
		return handoffFailed("queued", handoffNotFound)
	}
	if job.RequesterTag != "" {
		// Looking the tag up before creating it makes a repeat harmless.
		tag, err := client.RequesterTag(ctx, job.RequesterTag)
		if err != nil {
			return handoffError("queued", err)
		}
		if !slices.Contains(want.Tags, tag) {
			want.Tags = append(want.Tags, tag)
		}
	}
	if err := client.Prepare(title, want); err != nil {
		return handoffError("queued", err)
	}
	if err := a.checkpointHandoff(ctx, job, "adding", 0); err != nil {
		return handoffOutcome{Result: "lost"}
	}
	added, sendErr := client.Add(ctx, title)
	if sendErr == nil && added > 0 {
		return handoffOutcome{Result: "done", Stage: "done", RemoteID: added, Added: true}
	}
	// The add may or may not have happened: look again.
	again, findErr := client.Find(ctx, want)
	switch {
	case findErr == nil && again != nil:
		return handoffDone(again.ID())
	case findErr != nil:
		return handoffError("adding", findErr)
	case sendErr != nil && rejected(sendErr):
		return handoffError("queued", sendErr)
	}
	return handoffFailed("queued", handoffAddUnconfirmed)
}

// monitorTitle makes sure a title the app already has is monitored, with
// the requested seasons for a show, and starts a search when the app is
// set to search on add. Setting monitored again is harmless, so a restart
// in this step simply repeats it.
func (a *App) monitorTitle(ctx context.Context, client arrRequests, job *handoffJob, want arrapp.Request, title arrapp.Record) handoffOutcome {
	remote := title.ID()
	if client.Watching(ctx, title, want) {
		return handoffDone(remote)
	}
	if err := a.checkpointHandoff(ctx, job, "monitoring", remote); err != nil {
		return handoffOutcome{Result: "lost"}
	}
	if err := client.Monitor(ctx, remote, want); err != nil {
		return handoffError("monitoring", err)
	}
	return handoffDone(remote)
}

// runDueHandoff runs at most one hand-off attempt. It reports whether there
// was one.
func (a *App) runDueHandoff(ctx context.Context) (bool, error) {
	job, ran, err := a.claimHandoff(ctx, time.Now())
	if err != nil || job == nil {
		return ran, err
	}
	runCtx, cancel := context.WithTimeout(ctx, handoffRunTimeout)
	out := a.executeHandoff(runCtx, job)
	cancel()
	// Stopping, or the hand-off was taken over: the recorded stage stays and
	// the next process picks it up from there.
	if out.Result == "lost" || ctx.Err() != nil && out.Result != "done" {
		return true, nil
	}
	finishCtx, finishCancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer finishCancel()
	if err := a.finishHandoff(finishCtx, job, out, time.Now()); err != nil {
		return true, err
	}
	if a.logger != nil {
		a.logger.Info("Request hand-off attempt finished", "request_id", job.RequestID, "kind", job.Kind, "result", out.Result, "code", out.Code)
	}
	return true, nil
}

// recoverHandoffs releases hand-offs an earlier process was working on. Their
// recorded stage decides the next step: an unconfirmed add is looked up
// before anything is sent.
func (a *App) recoverHandoffs(ctx context.Context) error {
	return a.store.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE request_handoffs SET runner_id=NULL,lease_until=NULL,next_attempt_at=? WHERE runner_id IS NOT NULL AND runner_id IS NOT ?", utcTimestamp(time.Now()), a.scheduler.runner)
		return err
	})
}

// runHandoffLoop is the scheduler's requests worker: hand-off attempts one at
// a time, download progress, and the check that completes requests whose
// titles have arrived.
func (a *App) runHandoffLoop(ctx context.Context) {
	for ctx.Err() == nil {
		if err := a.recoverHandoffs(ctx); err == nil {
			break
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	var lastCheck time.Time
	checkDue, downloadsDue := time.Now(), time.Now()
	for {
		if now := time.Now(); !now.Before(downloadsDue) {
			downloadsDue = now.Add(requestDownloadsEvery)
			if err := a.runRequestDownloads(ctx); err != nil {
				a.scheduler.mu.Lock()
				a.scheduler.checkpointErr = err
				a.scheduler.mu.Unlock()
			}
		}
		if now := time.Now(); !now.Before(checkDue) {
			lastCheck, checkDue = now, now.Add(requestCheckEvery)
			if err := a.runRequestCheck(ctx); err != nil {
				a.scheduler.mu.Lock()
				a.scheduler.checkpointErr = err
				a.scheduler.mu.Unlock()
			}
		}
		for range 20 {
			ran, err := a.runDueHandoff(ctx)
			if err != nil && ctx.Err() == nil {
				a.scheduler.mu.Lock()
				a.scheduler.checkpointErr = err
				a.scheduler.mu.Unlock()
			}
			if !ran || ctx.Err() != nil {
				break
			}
		}
		// Channel messages, a few per tick so a slow Discord can't hold
		// up hand-offs for long.
		for range 5 {
			ran, err := a.runDueDelivery(ctx)
			if err != nil && ctx.Err() == nil {
				a.scheduler.mu.Lock()
				a.scheduler.checkpointErr = err
				a.scheduler.mu.Unlock()
			}
			if !ran || ctx.Err() != nil {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-a.scheduler.handoffWake:
		case <-a.scheduler.requestCheckWake:
			if soon := lastCheck.Add(requestCheckSpacing); soon.Before(checkDue) {
				checkDue = soon
			}
		}
	}
}

// requestedAgainSQL is the status of another open request that already covers
// the title of request r in the same quality, a pending one first; null when
// there is none. A show's request is covered only when each of its seasons is.
const requestedAgainSQL = `(SELECT o.status FROM media_requests o
 WHERE o.title_id=r.title_id AND o.is_4k=r.is_4k AND o.id<>r.id AND o.status IN ` + openRequestStatuses + `
 AND (r.media_type<>'tv' OR EXISTS(SELECT 1 FROM media_request_seasons s JOIN media_request_seasons os ON os.season_number=s.season_number WHERE s.request_id=r.id AND os.request_id=o.id)
  AND NOT EXISTS(SELECT 1 FROM media_request_seasons s WHERE s.request_id=r.id AND s.season_number NOT IN (
   SELECT os.season_number FROM media_request_seasons os JOIN media_requests c ON c.id=os.request_id
   WHERE c.title_id=r.title_id AND c.is_4k=r.is_4k AND c.id<>r.id AND c.status IN ` + openRequestStatuses + `)))
 ORDER BY o.status<>'pending',o.id LIMIT 1)`

// errRequestedAgain stops a retry of what another open request, in this
// status, already covers.
type errRequestedAgain string

func (e errRequestedAgain) Error() string {
	if e == "pending" {
		return "This was requested again, and that request is waiting in Pending. Approve that one, or decline this one."
	}
	return "This was requested again, and that request is already approved. Decline this one."
}

// retryRequest serves POST /api/admin-requests/{request}/retry: a failed
// request is approved again and its hand-off starts from the recorded stage.
func (a *App) retryRequest(w http.ResponseWriter, r *http.Request) {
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
		Revision int64 `json:"revision"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if input.Revision < 1 {
		fail(w, 400, "INVALID_DECISION", "Give the request's revision")
		return
	}
	var kind string
	err = a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := requestReviewAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
			return err
		}
		var status string
		var revision int64
		if err := tx.QueryRowContext(r.Context(), "SELECT status,revision,media_type FROM media_requests WHERE id=?", id).Scan(&status, &revision, &kind); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if revision != input.Revision {
			return errRequestChanged
		}
		if status != "failed" {
			return ErrConflict
		}
		var again sql.NullString
		if err := tx.QueryRowContext(r.Context(), "SELECT "+requestedAgainSQL+" FROM media_requests r WHERE r.id=?", id).Scan(&again); err != nil {
			return err
		}
		if again.Valid {
			return errRequestedAgain(again.String)
		}
		if err := requireHandoffApp(r.Context(), tx, id, kind); err != nil {
			return err
		}
		now := time.Now()
		if _, err := tx.ExecContext(r.Context(), "UPDATE media_requests SET status='approved',failure_code=NULL,revision=revision+1,updated_at=? WHERE id=?", utcTimestamp(now), id); err != nil {
			return err
		}
		if err := queueHandoff(r.Context(), tx, id, now); err != nil {
			return err
		}
		if err := resolveRequestNotices(r.Context(), tx, id, noticeRequestFailed); err != nil {
			return err
		}
		return auditDetails(r.Context(), tx, actor.UUID, "request.retry", map[string]any{"request_id": id})
	})
	switch {
	case errors.Is(err, ErrNotFound):
		fail(w, 404, "NOT_FOUND", "No such request")
	case errors.Is(err, errRequestChanged):
		fail(w, 409, "REQUEST_CHANGED", "This request changed since you opened it; reload and try again")
	case errors.As(err, new(errRequestedAgain)):
		fail(w, 409, "ALREADY_REQUESTED", err.Error())
	case errors.Is(err, errArrNotSetUp):
		arrNotSetUp(w, kind)
	case errors.Is(err, ErrConflict):
		fail(w, 409, "REQUEST_NOT_FAILED", "Only a failed request can be sent again")
	case err != nil:
		domainError(w, err)
	default:
		a.wakeHandoffs()
		respond(w, 200, map[string]any{"id": id, "status": "approved"})
	}
}

// handoffFailureText describes a failure code for administrators.
var handoffFailureText = map[string]string{
	handoffNoApp:          "No Arr app that takes requests is on to send it to",
	handoffUnreachable:    "The app could not be reached",
	handoffUnauthorized:   "The app refused MUM's API key",
	handoffRejected:       "The app refused the request",
	handoffUnexpected:     "The app gave an unexpected answer",
	handoffNotFound:       "The app couldn't find this title",
	handoffAddUnconfirmed: "The add couldn't be confirmed and the title isn't in the app; retry to send it again",
	handoffNoTVDB:         "The show has no TVDB ID, which Sonarr needs",
	handoffNoSeasons:      "Sonarr doesn't list the requested seasons",
	handoffNoMetadata:     "Lidarr needs a metadata profile to add the artist; choose one in its request settings",
	handoffAdding:         "Lidarr was still adding the artist; retry to send it again",
	handoffRemoved:        "The title was removed from the app; retry to add it again",
	handoffNotInApp:       "It was approved in Seerr but isn't in your Arr app; retry to send it",
}

// handoffAppBack replaces handoffNoApp's text once the app a retry would go to
// is on.
const handoffAppBack = "No Arr app was on to send it to at the time; one is on now"

func handoffFailureMessage(code string) string {
	if text, ok := handoffFailureText[code]; ok {
		return text
	}
	return "The hand-off failed"
}
