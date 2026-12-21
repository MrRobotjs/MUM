package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"
)

// Approved requests are handed to the default standard Radarr (movies) or
// Sonarr (shows) server by a background worker. Each step that changes the remote
// server is recorded first, so a reply lost to a timeout or a restart is
// settled by looking the title up again rather than by sending the add twice.

const (
	handoffLease       = 3 * time.Minute
	handoffRunTimeout  = 2 * time.Minute
	handoffMaxAttempts = 6
)

// handoffBackoff is the wait before attempt n+1 after a server could not be
// reached on attempt n.
var handoffBackoff = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour, 3 * time.Hour}

// Failure codes stored on a request. They are fixed values; remote replies
// are never stored or shown.
const (
	handoffNoServer       = "ARR_SERVER_MISSING"
	handoffUnreachable    = "ARR_UNREACHABLE"
	handoffUnauthorized   = "ARR_UNAUTHORIZED"
	handoffRejected       = "ARR_REJECTED"
	handoffUnexpected     = "ARR_UNEXPECTED_RESPONSE"
	handoffNotFound       = "ARR_TITLE_NOT_FOUND"
	handoffAddUnconfirmed = "ARR_ADD_UNCONFIRMED"
	handoffNoTVDB         = "SONARR_NO_TVDB_ID"
	handoffNoSeasons      = "SONARR_SEASONS_NOT_FOUND"
)

type handoffJob struct {
	RequestID                       int64
	Kind                            string
	ServerID                        int64
	URL, Key                        string
	Stage                           string
	RemoteID                        int64
	Attempts                        int
	TMDBID                          int64
	TVDBID                          int64
	Seasons                         []int
	Profile                         int64
	RootFolder                      string
	Tags                            []int64
	MinimumAvailability, SeriesType string
	SeasonFolders, SearchOnAdd      bool
	// RequesterTag is the tag label naming who asked, when the server tags
	// requests; empty otherwise.
	RequesterTag string
}

// handoffOutcome is what an attempt ended with: done, retry (the server
// could not be reached) or failed. Stage is the stage to keep.
type handoffOutcome struct {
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

// handoffError sorts a remote failure: a server that can't be reached or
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
	if errors.Is(err, errArrMalformed) {
		return handoffFailed(stage, handoffUnexpected)
	}
	return handoffOutcome{Result: "retry", Stage: stage, Code: handoffUnreachable}
}

// rejected reports whether the server answered a write with a client error,
// so the write did not happen.
func rejected(err error) bool {
	status, ok := errors.AsType[*providerHTTPError](err)
	return ok && status.StatusCode >= 400 && status.StatusCode < 500 && status.StatusCode != 408 && status.StatusCode != 429
}

var errHandoffLost = errors.New("hand-off no longer held")

// queueHandoff records an approved request for the worker.
func queueHandoff(ctx context.Context, tx *sql.Tx, request int64, now time.Time) error {
	stamp := utcTimestamp(now)
	// The request's chosen server settings go with it while that server is
	// still on and of the request's kind and quality; otherwise (deleted,
	// turned off or changed) the default server's own settings apply.
	_, err := tx.ExecContext(ctx, `INSERT INTO request_handoffs(request_id,kind,server_id,quality_profile_id,root_folder,tags,next_attempt_at,created_at,updated_at)
	 SELECT m.id,CASE m.media_type WHEN 'movie' THEN 'radarr' ELSE 'sonarr' END,s.id,
	  CASE WHEN s.id IS NOT NULL THEN m.quality_profile_id END,CASE WHEN s.id IS NOT NULL THEN m.root_folder END,CASE WHEN s.id IS NOT NULL THEN m.tags END,
	  ?,?,? FROM media_requests m
	 LEFT JOIN arr_servers s ON s.id=m.server_id AND s.enabled=1 AND s.is_4k=m.is_4k AND s.kind=CASE m.media_type WHEN 'movie' THEN 'radarr' ELSE 'sonarr' END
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

// handoffServerWait is how often a request with no server to go to looks
// for one again.
const handoffServerWait = time.Minute

// claimHandoff takes the most overdue hand-off of an approved request, or one
// whose runner stopped holding it, and reads everything the attempt needs.
// A request with no default server waits; one whose chosen server is gone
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
		err := tx.QueryRowContext(ctx, `SELECT h.request_id,h.kind,h.server_id,h.stage,coalesce(h.remote_id,0),h.attempts,t.tmdb_id,t.tvdb_id,r.requested_by,coalesce(`+humanNameSQL("u")+`,''),
		 r.is_4k,h.quality_profile_id,h.root_folder,h.tags
		 FROM request_handoffs h JOIN media_requests r ON r.id=h.request_id JOIN request_titles t ON t.id=r.title_id LEFT JOIN user_accounts u ON u.uuid=r.requested_by
		 WHERE r.status='approved' AND h.stage<>'done' AND (h.runner_id IS NULL AND h.next_attempt_at<=? OR h.runner_id IS NOT NULL AND h.lease_until<?)
		 ORDER BY h.next_attempt_at,h.request_id LIMIT 1`, stamp, stamp).
			Scan(&j.RequestID, &j.Kind, &server, &j.Stage, &j.RemoteID, &j.Attempts, &j.TMDBID, &tvdb, &asker, &askerName, &fourK, &profile, &folder, &chosenTags)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		ran = true
		j.TVDBID = tvdb.Int64
		// The server is chosen once: the one picked at approval, or the kind's
		// default of the request's quality when the hand-off starts.
		query := "SELECT id,url,api_key,quality_profile_id,root_folder,tags,coalesce(minimum_availability,''),coalesce(series_type,''),coalesce(season_folders,0),search_on_add,tag_requests FROM arr_servers WHERE enabled=1 AND "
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
		err = tx.QueryRowContext(ctx, query, args...).Scan(&j.ServerID, &j.URL, &j.Key, &j.Profile, &j.RootFolder, &tags, &j.MinimumAvailability, &j.SeriesType, &j.SeasonFolders, &j.SearchOnAdd, &tagRequests)
		if errors.Is(err, sql.ErrNoRows) && !server.Valid {
			// No default server yet: the request waits until one is connected.
			_, err := tx.ExecContext(ctx, "UPDATE request_handoffs SET next_attempt_at=? WHERE request_id=?", utcTimestamp(now.Add(handoffServerWait)), j.RequestID)
			ran = false
			return err
		}
		if errors.Is(err, sql.ErrNoRows) {
			return failHandoff(ctx, tx, j.RequestID, j.Stage, handoffNoServer, now)
		}
		if err != nil {
			return err
		}
		// Choices made at approval replace the server's own.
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
			j.RequesterTag = requesterTagLabel(askerName, asker)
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
		if _, err := tx.ExecContext(ctx, "UPDATE request_handoffs SET server_id=?,runner_id=?,lease_until=?,attempts=?,updated_at=? WHERE request_id=?",
			j.ServerID, a.scheduler.runner, utcTimestamp(now.Add(handoffLease)), j.Attempts, stamp, j.RequestID); err != nil {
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
			if _, err := tx.ExecContext(ctx, "UPDATE request_handoffs SET stage='done',remote_id=?,runner_id=NULL,lease_until=NULL,next_attempt_at=NULL,sent_at=?,searches=0,last_searched_at=NULL,updated_at=? WHERE request_id=?", out.RemoteID, stamp, stamp, job.RequestID); err != nil {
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

// arrRecord is a movie or series as Radarr or Sonarr return it. It is kept
// whole so a PUT sends back every field the server gave.
type arrRecord map[string]any

func (r arrRecord) id() int64 {
	n, _ := r["id"].(float64)
	if n < 1 || n > 1<<53 {
		return 0
	}
	return int64(n)
}

func (r arrRecord) flag(name string) bool {
	b, _ := r[name].(bool)
	return b
}

// find looks a title up in the server's library by its TMDB (Radarr) or
// TVDB (Sonarr) ID; nil means the server doesn't have it.
func (c *arrClient) find(ctx context.Context, id int64) (arrRecord, error) {
	path := "/api/v3/movie?tmdbId=" + strconv.FormatInt(id, 10)
	if c.kind == "sonarr" {
		path = "/api/v3/series?tvdbId=" + strconv.FormatInt(id, 10)
	}
	var found []arrRecord
	if err := c.get(ctx, path, &found); err != nil {
		return nil, err
	}
	for _, r := range found {
		if r.id() > 0 {
			return r, nil
		}
	}
	return nil, nil
}

// lookup reads a title the server doesn't have yet, as the base of an add.
func (c *arrClient) lookup(ctx context.Context, id int64) (arrRecord, error) {
	if c.kind == "radarr" {
		var movie arrRecord
		if err := c.get(ctx, "/api/v3/movie/lookup/tmdb?tmdbId="+strconv.FormatInt(id, 10), &movie); err != nil {
			return nil, err
		}
		if tmdb, _ := movie["tmdbId"].(float64); int64(tmdb) != id {
			return nil, nil
		}
		return movie, nil
	}
	var series []arrRecord
	if err := c.get(ctx, "/api/v3/series/lookup?term="+url.QueryEscape("tvdb:"+strconv.FormatInt(id, 10)), &series); err != nil {
		return nil, err
	}
	for _, s := range series {
		if tvdb, _ := s["tvdbId"].(float64); int64(tvdb) == id {
			return s, nil
		}
	}
	return nil, nil
}

// markSeasons sets the requested seasons of a Sonarr record to monitored and,
// for a new series, every other season to unmonitored. It reports whether
// any requested season exists.
func markSeasons(record arrRecord, requested []int, others bool) bool {
	seasons, _ := record["seasons"].([]any)
	found := false
	for _, raw := range seasons {
		season, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		number, _ := season["seasonNumber"].(float64)
		if slices.Contains(requested, int(number)) {
			season["monitored"] = true
			found = true
		} else if others {
			season["monitored"] = false
		}
	}
	return found
}

// executeHandoff does the remote part of one attempt.
func (a *App) executeHandoff(ctx context.Context, job *handoffJob) handoffOutcome {
	client, err := newArrClient(job.Kind, job.URL, job.Key, a.ProviderHTTP)
	if err != nil {
		return handoffFailed(job.Stage, handoffNoServer)
	}
	id := job.TMDBID
	if job.Kind == "sonarr" {
		if job.TVDBID == 0 {
			return handoffFailed(job.Stage, handoffNoTVDB)
		}
		id = job.TVDBID
	}
	record, err := client.find(ctx, id)
	if err != nil {
		return handoffError(job.Stage, err)
	}
	if record == nil {
		if job.Stage == "adding" {
			// An earlier add's reply was lost and the title isn't there: an
			// administrator decides whether to send it again.
			return handoffFailed("queued", handoffAddUnconfirmed)
		}
		return a.addTitle(ctx, client, job, id)
	}
	return a.monitorTitle(ctx, client, job, record)
}

// addTitle sends a title the server doesn't have, recording the add first.
func (a *App) addTitle(ctx context.Context, client *arrClient, job *handoffJob, id int64) handoffOutcome {
	body, err := client.lookup(ctx, id)
	if err != nil {
		return handoffError("queued", err)
	}
	if body == nil {
		return handoffFailed("queued", handoffNotFound)
	}
	tags := slices.Clone(job.Tags)
	if job.RequesterTag != "" {
		// Looking the tag up before creating it makes a repeat harmless.
		tag, err := client.requesterTag(ctx, job.RequesterTag)
		if err != nil {
			return handoffError("queued", err)
		}
		if !slices.Contains(tags, tag) {
			tags = append(tags, tag)
		}
	}
	delete(body, "id")
	body["qualityProfileId"], body["rootFolderPath"], body["monitored"], body["tags"] = job.Profile, job.RootFolder, true, tags
	path := "/api/v3/movie"
	if job.Kind == "radarr" {
		body["minimumAvailability"] = job.MinimumAvailability
		body["addOptions"] = map[string]any{"searchForMovie": job.SearchOnAdd}
	} else {
		path = "/api/v3/series"
		if !markSeasons(body, job.Seasons, true) {
			return handoffFailed("queued", handoffNoSeasons)
		}
		body["seriesType"], body["seasonFolder"], body["monitorNewItems"] = job.SeriesType, job.SeasonFolders, "none"
		body["addOptions"] = map[string]any{"ignoreEpisodesWithFiles": true, "searchForMissingEpisodes": job.SearchOnAdd}
	}
	if err := a.checkpointHandoff(ctx, job, "adding", 0); err != nil {
		return handoffOutcome{Result: "lost"}
	}
	var added arrRecord
	sendErr := client.send(ctx, http.MethodPost, path, body, &added)
	if sendErr == nil && added.id() > 0 {
		return handoffDone(added.id())
	}
	// The add may or may not have happened: look again.
	again, findErr := client.find(ctx, id)
	switch {
	case findErr == nil && again != nil:
		return handoffDone(again.id())
	case findErr != nil:
		return handoffError("adding", findErr)
	case sendErr != nil && rejected(sendErr):
		return handoffError("queued", sendErr)
	}
	return handoffFailed("queued", handoffAddUnconfirmed)
}

// monitorTitle makes sure a title the server already has is monitored, with
// the requested seasons for a show, and starts a search when the server is
// set to search on add. Setting monitored again is harmless, so a restart
// in this step simply repeats it.
func (a *App) monitorTitle(ctx context.Context, client *arrClient, job *handoffJob, record arrRecord) handoffOutcome {
	remote := record.id()
	if job.Kind == "radarr" {
		if record.flag("monitored") {
			if job.SearchOnAdd && !record.flag("hasFile") {
				_ = client.post(ctx, "/api/v3/command", map[string]any{"name": "MoviesSearch", "movieIds": []int64{remote}})
			}
			return handoffDone(remote)
		}
	}
	if err := a.checkpointHandoff(ctx, job, "monitoring", remote); err != nil {
		return handoffOutcome{Result: "lost"}
	}
	path := "/api/v3/movie/" + strconv.FormatInt(remote, 10)
	if job.Kind == "sonarr" {
		path = "/api/v3/series/" + strconv.FormatInt(remote, 10)
	}
	var full arrRecord
	if err := client.get(ctx, path, &full); err != nil {
		return handoffError("monitoring", err)
	}
	if full.id() != remote {
		return handoffFailed("monitoring", handoffUnexpected)
	}
	full["monitored"] = true
	if job.Kind == "sonarr" && !markSeasons(full, job.Seasons, false) {
		return handoffFailed("monitoring", handoffNoSeasons)
	}
	if err := client.send(ctx, http.MethodPut, path, full, nil); err != nil {
		return handoffError("monitoring", err)
	}
	if job.Kind == "radarr" {
		if job.SearchOnAdd && !full.flag("hasFile") {
			_ = client.post(ctx, "/api/v3/command", map[string]any{"name": "MoviesSearch", "movieIds": []int64{remote}})
		}
		return handoffDone(remote)
	}
	// Episodes of a requested season may still be unmonitored on their own.
	var episodes []struct {
		ID        int64 `json:"id"`
		Season    int   `json:"seasonNumber"`
		Monitored bool  `json:"monitored"`
	}
	if err := client.get(ctx, "/api/v3/episode?seriesId="+strconv.FormatInt(remote, 10), &episodes); err != nil {
		return handoffError("monitoring", err)
	}
	ids := []int64{}
	for _, e := range episodes {
		if e.ID > 0 && !e.Monitored && slices.Contains(job.Seasons, e.Season) {
			ids = append(ids, e.ID)
		}
	}
	if len(ids) > 0 {
		if err := client.send(ctx, http.MethodPut, "/api/v3/episode/monitor", map[string]any{"episodeIds": ids, "monitored": true}, nil); err != nil {
			return handoffError("monitoring", err)
		}
	}
	if job.SearchOnAdd {
		for _, season := range job.Seasons {
			if client.post(ctx, "/api/v3/command", map[string]any{"name": "SeasonSearch", "seriesId": remote, "seasonNumber": season}) != nil {
				break
			}
		}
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

// retryRequest serves POST /api/admin-requests/{request}/retry: a failed
// request is approved again and its hand-off starts from the recorded stage.
func (a *App) retryRequest(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "manage_requests")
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
		if err := requireHandoffServer(r.Context(), tx, id, kind); err != nil {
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
	handoffNoServer:       "No enabled default server to send it to",
	handoffUnreachable:    "The server could not be reached",
	handoffUnauthorized:   "The server refused MUM's API key",
	handoffRejected:       "The server refused the request",
	handoffUnexpected:     "The server gave an unexpected answer",
	handoffNotFound:       "The server couldn't find this title",
	handoffAddUnconfirmed: "The add couldn't be confirmed and the title isn't on the server; retry to send it again",
	handoffNoTVDB:         "The show has no TVDB ID, which Sonarr needs",
	handoffNoSeasons:      "Sonarr doesn't list the requested seasons",
}

func handoffFailureMessage(code string) string {
	if text, ok := handoffFailureText[code]; ok {
		return text
	}
	return "The hand-off failed"
}
