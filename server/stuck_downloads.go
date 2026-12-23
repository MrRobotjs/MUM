package main

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"app/server/arrapps/arrapp"
	"app/server/arrapps/lidarr"
)

// Stuck downloads keeps Arr apps from waiting forever on a release
// that never finishes. Each run reads an app's download queue; a download
// that has run longer than the maximum download time and is stalled, or has
// not moved since the last run, gets a strike, and one that moves loses its
// strikes. At the strike limit MUM asks the app to remove it from the
// queue and the download client and blocklist the release, so the next
// search picks another. Delayed, queued, paused and completed downloads,
// usenet downloads still waiting at 0% and downloads above the size limit
// are never struck. Downloads the app couldn't import are listed, and
// removed only when that switch is on. Dry run reports what would be removed
// and removes nothing. Removals act for the administrator who turned them on
// and are audited under that account.

const (
	stuckRemovalsPerRun = 10                 // the most downloads one run removes
	stuckReturnWindow   = 7 * 24 * time.Hour // a removed release that comes back is removed again at once
)

type stuckSettings struct {
	Enabled             bool `json:"enabled"`
	DryRun              bool `json:"dry_run"`
	Strikes             int  `json:"strikes"`
	MaxSizeGB           int  `json:"max_size_gb"`
	MaxDownloadMinutes  int  `json:"max_download_minutes"`
	SearchAgain         bool `json:"search_again"`
	RemoveFailedImports bool `json:"remove_failed_imports"`
	IntervalMinutes     int  `json:"interval_minutes"`
}

func defaultStuckSettings() stuckSettings {
	return stuckSettings{DryRun: true, Strikes: 3, MaxSizeGB: 25, MaxDownloadMinutes: 120, SearchAgain: true, IntervalMinutes: 10}
}

func (s stuckSettings) valid() bool {
	return s.Strikes >= 1 && s.Strikes <= 10 && s.MaxSizeGB >= 1 && s.MaxSizeGB <= 1000 && s.MaxDownloadMinutes >= 0 && s.MaxDownloadMinutes <= 10080 &&
		s.IntervalMinutes >= 5 && s.IntervalMinutes <= 1440
}

const stuckSettingsColumns = `s.enabled,s.dry_run,s.strikes,s.max_size_gb,s.max_download_minutes,s.search_again,s.remove_failed_imports,s.interval_minutes`

func scanStuckSettings(dest *stuckSettings) []any {
	return []any{&dest.Enabled, &dest.DryRun, &dest.Strikes, &dest.MaxSizeGB, &dest.MaxDownloadMinutes, &dest.SearchAgain, &dest.RemoveFailedImports, &dest.IntervalMinutes}
}

// stuckMemory is what the last run saw of one download.
type stuckMemory struct {
	SizeLeft  int64
	Strikes   int
	FirstSeen time.Time
	SeenAt    time.Time
}

// stuckCheckGap is the least time between two looks at a download for the
// second to count. Arr apps refresh download sizes from the client
// about once a minute, so a quicker check would see no progress where there
// was some.
const stuckCheckGap = 5 * time.Minute

// stuckMedia is the movie, series or album a download is for: its name
// (an album's with its artist), the year or episode (S03E04, or S03 for a
// season), and a poster or cover reference on one of
// the fixed image hosts. Empty fields are unknown.
type stuckMedia struct {
	Name, Detail, Poster string
}

func stuckMediaOf(rec arrapp.QueueRecord) stuckMedia {
	title := cmp.Or(rec.Movie, rec.Series, rec.Album)
	if title == nil {
		title = &arrapp.QueueTitle{}
	}
	name := title.Title
	if rec.Artist != nil {
		name = lidarr.AlbumTitle(rec.Artist.Name, name)
	}
	m := stuckMedia{Name: strings.TrimSpace(stuckTitle(name))}
	released, dated := arrapp.Date(title.ReleaseDate)
	switch {
	case rec.Series != nil && rec.Episode != nil && rec.Episode.SeasonNumber >= 0 && rec.Episode.SeasonNumber < 1000 && rec.Episode.EpisodeNumber > 0 && rec.Episode.EpisodeNumber < 10000:
		m.Detail = fmt.Sprintf("S%02dE%02d", rec.Episode.SeasonNumber, rec.Episode.EpisodeNumber)
	case rec.Series != nil && rec.SeasonNumber != nil && *rec.SeasonNumber >= 0 && *rec.SeasonNumber < 1000:
		m.Detail = fmt.Sprintf("S%02d", *rec.SeasonNumber)
	case rec.Movie != nil && title.Year >= 1800 && title.Year <= 9999:
		m.Detail = strconv.Itoa(title.Year)
	case rec.Album != nil && dated && released.Year() >= 1000 && released.Year() <= 9999:
		m.Detail = strconv.Itoa(released.Year())
	}
	for _, image := range title.Images {
		if image.CoverType == "poster" || rec.Album != nil && image.CoverType == "cover" {
			if ref := remoteImage(image.RemoteURL, "w342"); ref != "" && len(ref) <= 300 {
				m.Poster = ref
				break
			}
		}
	}
	if m.Name == "" {
		m.Detail = ""
	}
	return m
}

// stuckDecision is what a run does with one download.
type stuckDecision struct {
	Key, Title   string
	Media        stuckMedia
	QueueID      int64
	SizeLeft     int64
	Strikes      int       // after this run
	SeenAt       time.Time // the look the next run compares with
	FailedImport bool
	Struck       bool
	Remove       bool
	Reason       string // why it is removed: stalled, no_progress, failed_import or returned
	Note         string // what the app said about it, if anything
}

func stuckKey(rec arrapp.QueueRecord) string {
	if id := strings.TrimSpace(rec.DownloadID); id != "" && len(id) <= 200 {
		return id
	}
	return "queue:" + strconv.FormatInt(rec.ID, 10)
}

// stuckNoteParts is how many different import messages a note keeps.
const stuckNoteParts = 2

// stuckNote is what the app said about a download: its first
// different import messages, else the download client's message, with spaces
// tidied and cut to 300 characters.
func stuckNote(rec arrapp.QueueRecord) string {
	var parts []string
	for _, status := range rec.StatusMessages {
		for _, message := range status.Messages {
			message = strings.Join(strings.Fields(message), " ")
			if message != "" && !slices.Contains(parts, message) && len(parts) < stuckNoteParts {
				parts = append(parts, message)
			}
		}
	}
	note := strings.Join(parts, "; ")
	if note == "" {
		note = strings.Join(strings.Fields(rec.ErrorMessage), " ")
	}
	return stuckTitle(note)
}

func stuckTitle(title string) string {
	if runes := []rune(title); len(runes) > 300 {
		return string(runes[:300])
	}
	return title
}

// stuckDecide applies the rules to one download. prev is nil for a download
// the last run didn't see; returned is true for a release removed within
// the last 7 days.
func stuckDecide(rec arrapp.QueueRecord, prev *stuckMemory, returned bool, s stuckSettings, now time.Time) stuckDecision {
	d := stuckDecision{Key: stuckKey(rec), Title: stuckTitle(rec.Title), Media: stuckMediaOf(rec), Note: stuckNote(rec), QueueID: rec.ID, SizeLeft: int64(max(rec.SizeLeft, 0)), SeenAt: now}
	if prev != nil {
		d.Strikes = prev.Strikes
	}
	if returned {
		d.Remove, d.Reason = true, "returned"
		return d
	}
	status, state := strings.ToLower(rec.Status), strings.ToLower(rec.TrackedDownloadState)
	tracked := strings.ToLower(rec.TrackedDownloadStatus)
	d.FailedImport = state == "importblocked" || state == "importfailed" || state == "importpending" && (tracked == "warning" || tracked == "error")
	strike := func(reason string) stuckDecision {
		d.Strikes++
		d.Struck = true
		if d.Strikes >= s.Strikes {
			d.Remove, d.Reason = true, reason
		}
		return d
	}
	if d.FailedImport {
		if !s.RemoveFailedImports {
			d.Strikes = 0
			return d
		}
		return strike("failed_import")
	}
	switch {
	case status == "completed" || state == "importpending" || state == "importing" || state == "imported":
		// Finished downloads wait for import; a new download never fixes that.
		d.Strikes = 0
		return d
	case status == "delay" || status == "queued" || status == "paused" || status == "downloadclientunavailable":
		return d
	case rec.Size > float64(s.MaxSizeGB)*(1<<30):
		d.Strikes = 0
		return d
	case strings.EqualFold(rec.Protocol, "usenet") && rec.Size > 0 && rec.SizeLeft >= rec.Size:
		// Waiting its turn in the usenet client's queue.
		return d
	}
	started := now
	if prev != nil {
		started = prev.FirstSeen
	}
	if added, ok := arrapp.Date(rec.Added); ok {
		started = added
	}
	if now.Sub(started) < time.Duration(s.MaxDownloadMinutes)*time.Minute {
		return d
	}
	if prev != nil && now.Sub(prev.SeenAt) < stuckCheckGap {
		d.SizeLeft, d.SeenAt = prev.SizeLeft, prev.SeenAt
		return d
	}
	message := strings.ToLower(rec.ErrorMessage)
	switch {
	case status == "stalled" || strings.Contains(message, "stalled"):
		return strike("stalled")
	case prev != nil && d.SizeLeft > 0 && d.SizeLeft >= prev.SizeLeft:
		return strike("no_progress")
	}
	d.Strikes = 0
	return d
}

type stuckRunView struct {
	StartedAt     string `json:"started_at"`
	FinishedAt    string `json:"finished_at"`
	Checked       int    `json:"checked"`
	Struck        int    `json:"struck"`
	Removed       int    `json:"removed"`
	FailedImports int    `json:"failed_imports"`
	Code          string `json:"code"`
	Message       string `json:"message"`
}

// stuckTitleView is the title a download is for, when the app reported it: Name and Detail are empty, and PosterURL nil, otherwise.
type stuckTitleView struct {
	Name      string  `json:"name"`
	Detail    string  `json:"detail"`
	PosterURL *string `json:"poster_url"`
	poster    string
}

type stuckItemView struct {
	Title        string `json:"title"`
	Strikes      int    `json:"strikes"`
	FailedImport bool   `json:"failed_import"`
	Note         string `json:"note"`
	FirstSeenAt  string `json:"first_seen_at"`
	CheckedAt    string `json:"checked_at"`
	stuckTitleView
}

type stuckRemovalView struct {
	Title      string `json:"title"`
	Reason     string `json:"reason"`
	Outcome    string `json:"outcome"`
	Strikes    int    `json:"strikes"`
	OccurredAt string `json:"occurred_at"`
	Note       string `json:"note"`
	stuckTitleView
}

// stuckView is one app's Stuck downloads settings and activity. Revision 0
// means the settings were never saved and show the defaults.
type stuckView struct {
	AppID int64 `json:"app_id"`
	stuckSettings
	kind      string
	Revision  int64              `json:"revision"`
	State     string             `json:"state"`
	NextRunAt *string            `json:"next_run_at"`
	LastRunAt *string            `json:"last_finished_at"`
	Runs      []stuckRunView     `json:"runs"`
	Items     []stuckItemView    `json:"items"`
	Removals  []stuckRemovalView `json:"removals"`
}

func (a *App) listStuckDownloads(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "administrator")
	if !ok {
		return
	}
	tx, err := a.beginAdminRoleRead(r.Context(), actor.UUID, bearer(r))
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	views, err := readStuckDownloads(r.Context(), tx)
	if err != nil {
		domainError(w, err)
		return
	}
	// The read ends before TMDB is asked about titles the apps didn't
	// describe.
	tx.Rollback()
	a.matchStuckTitles(r.Context(), views)
	// Posters are signed for this session, as on the Discover pages.
	session, err := a.sessionID(r)
	if err != nil {
		fail(w, 401, "UNAUTHENTICATED", "Sign in required")
		return
	}
	now := time.Now()
	for i := range views {
		for j := range views[i].Items {
			views[i].Items[j].PosterURL = a.discoverImageURL(session, views[i].Items[j].poster, now)
		}
		for j := range views[i].Removals {
			views[i].Removals[j].PosterURL = a.discoverImageURL(session, views[i].Removals[j].poster, now)
		}
	}
	respond(w, 200, map[string]any{"apps": views})
}

func readStuckDownloads(ctx context.Context, tx *sql.Tx) ([]stuckView, error) {
	rows, err := tx.QueryContext(ctx, `SELECT a.id,a.kind,a.enabled,s.app_id IS NOT NULL,coalesce(s.revision,0),coalesce(s.run_state,'idle'),s.next_run_at,s.last_finished_at,
	 coalesce(s.enabled,0),coalesce(s.dry_run,1),coalesce(s.strikes,3),coalesce(s.max_size_gb,25),coalesce(s.max_download_minutes,120),coalesce(s.search_again,1),coalesce(s.remove_failed_imports,0),coalesce(s.interval_minutes,10)
	 FROM arr_apps a LEFT JOIN stuck_downloads_settings s ON s.app_id=a.id ORDER BY a.id LIMIT 1001`)
	if err != nil {
		return nil, err
	}
	views := []stuckView{}
	for rows.Next() {
		var v stuckView
		var serverOn, saved bool
		var runState string
		if err := rows.Scan(append([]any{&v.AppID, &v.kind, &serverOn, &saved, &v.Revision, &runState, &v.NextRunAt, &v.LastRunAt}, scanStuckSettings(&v.stuckSettings)...)...); err != nil {
			rows.Close()
			return nil, err
		}
		switch {
		case !v.Enabled:
			v.State, v.NextRunAt = "off", nil
		case runState == "running":
			v.State = "running"
		case !serverOn:
			v.State, v.NextRunAt = "paused", nil
		default:
			v.State = "scheduled"
		}
		views = append(views, v)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	if len(views) > 1000 {
		return nil, ErrConflict
	}
	for i := range views {
		v := &views[i]
		v.Runs, v.Items, v.Removals = []stuckRunView{}, []stuckItemView{}, []stuckRemovalView{}
		runs, err := tx.QueryContext(ctx, "SELECT started_at,finished_at,checked,struck,removed,failed_imports,code,message FROM stuck_downloads_runs WHERE app_id=? ORDER BY id DESC LIMIT 10", v.AppID)
		if err != nil {
			return nil, err
		}
		for runs.Next() {
			var run stuckRunView
			if err := runs.Scan(&run.StartedAt, &run.FinishedAt, &run.Checked, &run.Struck, &run.Removed, &run.FailedImports, &run.Code, &run.Message); err != nil {
				runs.Close()
				return nil, err
			}
			v.Runs = append(v.Runs, run)
		}
		if err := errors.Join(runs.Err(), runs.Close()); err != nil {
			return nil, err
		}
		items, err := tx.QueryContext(ctx, "SELECT title,strikes,failed_import,coalesce(note,''),first_seen_at,seen_at,coalesce(media_name,''),coalesce(media_detail,''),coalesce(poster,'') FROM stuck_downloads_items WHERE app_id=? AND (strikes>0 OR failed_import=1) ORDER BY failed_import,strikes DESC,title LIMIT 50", v.AppID)
		if err != nil {
			return nil, err
		}
		for items.Next() {
			var item stuckItemView
			if err := items.Scan(&item.Title, &item.Strikes, &item.FailedImport, &item.Note, &item.FirstSeenAt, &item.CheckedAt, &item.Name, &item.Detail, &item.poster); err != nil {
				items.Close()
				return nil, err
			}
			v.Items = append(v.Items, item)
		}
		if err := errors.Join(items.Err(), items.Close()); err != nil {
			return nil, err
		}
		removals, err := tx.QueryContext(ctx, "SELECT title,reason,outcome,strikes,occurred_at,coalesce(note,''),coalesce(media_name,''),coalesce(media_detail,''),coalesce(poster,'') FROM stuck_downloads_removals WHERE app_id=? ORDER BY id DESC LIMIT 20", v.AppID)
		if err != nil {
			return nil, err
		}
		for removals.Next() {
			var removal stuckRemovalView
			if err := removals.Scan(&removal.Title, &removal.Reason, &removal.Outcome, &removal.Strikes, &removal.OccurredAt, &removal.Note, &removal.Name, &removal.Detail, &removal.poster); err != nil {
				removals.Close()
				return nil, err
			}
			v.Removals = append(v.Removals, removal)
		}
		if err := errors.Join(removals.Err(), removals.Close()); err != nil {
			return nil, err
		}
	}
	return views, nil
}

// saveStuckDownloads serves PUT /api/arr-apps/{app}/stuck-downloads.
// Saving with removal on (enabled and not a dry run) makes the saving
// administrator the account removals act for.
func (a *App) saveStuckDownloads(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "administrator")
	if !ok {
		return
	}
	id, ok := arrPathApp(w, r)
	if !ok {
		return
	}
	var input struct {
		Revision *int64 `json:"revision"`
		stuckSettings
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if input.Revision == nil || *input.Revision < 0 || !input.valid() {
		fail(w, 400, "INVALID_STUCK_DOWNLOADS", "Use values within the allowed ranges and provide the settings revision")
		return
	}
	s := input.stuckSettings
	now := utcTimestamp(time.Now())
	var authorizer any
	if s.Enabled && !s.DryRun {
		authorizer = actor.UUID
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := arrWriteAuthority(r.Context(), tx, actor, bearer(r)); err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM arr_apps WHERE id=?)", id).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		var result sql.Result
		var err error
		if *input.Revision == 0 {
			var next any
			if s.Enabled {
				next = now
			}
			result, err = tx.ExecContext(r.Context(), `INSERT INTO stuck_downloads_settings(app_id,enabled,dry_run,strikes,max_size_gb,max_download_minutes,search_again,remove_failed_imports,interval_minutes,authorized_by,next_run_at,updated_at)
			 VALUES(?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(app_id) DO NOTHING`,
				id, s.Enabled, s.DryRun, s.Strikes, s.MaxSizeGB, s.MaxDownloadMinutes, s.SearchAgain, s.RemoveFailedImports, s.IntervalMinutes, authorizer, next, now)
		} else {
			result, err = tx.ExecContext(r.Context(), `UPDATE stuck_downloads_settings SET enabled=?,dry_run=?,strikes=?,max_size_gb=?,max_download_minutes=?,search_again=?,remove_failed_imports=?,interval_minutes=?,
			 authorized_by=coalesce(?,authorized_by),next_run_at=CASE WHEN ?=0 THEN NULL WHEN enabled=0 OR next_run_at IS NULL THEN ? ELSE next_run_at END,revision=revision+1,updated_at=? WHERE app_id=? AND revision=?`,
				s.Enabled, s.DryRun, s.Strikes, s.MaxSizeGB, s.MaxDownloadMinutes, s.SearchAgain, s.RemoveFailedImports, s.IntervalMinutes, authorizer, s.Enabled, now, now, id, *input.Revision)
		}
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return errors.Join(err, ErrConflict)
		}
		return auditDetails(r.Context(), tx, actor.UUID, "arr.stuck_downloads.update", map[string]any{"app_id": id, "enabled": s.Enabled, "dry_run": s.DryRun, "strikes": s.Strikes,
			"max_size_gb": s.MaxSizeGB, "max_download_minutes": s.MaxDownloadMinutes, "search_again": s.SearchAgain, "remove_failed_imports": s.RemoveFailedImports, "interval_minutes": s.IntervalMinutes})
	})
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"saved": true})
}

// runStuckDownloadsNow moves the next run of an enabled, idle app to now.
func (a *App) runStuckDownloadsNow(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "administrator")
	if !ok {
		return
	}
	id, ok := arrPathApp(w, r)
	if !ok {
		return
	}
	var input struct{}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := arrWriteAuthority(r.Context(), tx, actor, bearer(r)); err != nil {
			return err
		}
		result, err := tx.ExecContext(r.Context(), "UPDATE stuck_downloads_settings SET next_run_at=? WHERE app_id=? AND enabled=1 AND run_state='idle' AND app_id IN (SELECT id FROM arr_apps WHERE enabled=1)", utcTimestamp(time.Now()), id)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return errors.Join(err, ErrConflict)
		}
		return auditDetails(r.Context(), tx, actor.UUID, "arr.stuck_downloads.run", map[string]any{"app_id": id})
	})
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"queued": true})
}

// stuckJob is a claimed run: the app's connection, its settings, what the
// last run saw and the releases removed lately.
type stuckJob struct {
	AppID     int64
	Kind      string
	URL, Key  string
	Settings  stuckSettings
	Revision  int64
	Memory    map[string]stuckMemory
	Returned  map[string]bool
	StartedAt time.Time
}

type stuckOutcome struct {
	Code      string
	Message   string
	Checked   bool // the queue was read, so the memory is replaced
	Decisions []stuckDecision
	Outcomes  map[string]string // download key → removed, would_remove, gone, failed or unconfirmed
	Actor     string
}

func (a *App) claimStuckRun(ctx context.Context, now time.Time) (*stuckJob, error) {
	var job *stuckJob
	err := a.store.write(ctx, func(tx *sql.Tx) error {
		j := stuckJob{Memory: map[string]stuckMemory{}, Returned: map[string]bool{}, StartedAt: now}
		err := tx.QueryRowContext(ctx, `SELECT a.id,a.kind,a.url,a.api_key,s.revision,`+stuckSettingsColumns+` FROM stuck_downloads_settings s JOIN arr_apps a ON a.id=s.app_id
		 WHERE s.enabled=1 AND a.enabled=1 AND s.run_state='idle' AND s.next_run_at IS NOT NULL AND s.next_run_at<=? ORDER BY s.next_run_at LIMIT 1`, utcTimestamp(now)).
			Scan(append([]any{&j.AppID, &j.Kind, &j.URL, &j.Key, &j.Revision}, scanStuckSettings(&j.Settings)...)...)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE stuck_downloads_settings SET run_state='running',runner_id=?,last_started_at=? WHERE app_id=?", a.scheduler.runner, utcTimestamp(now), j.AppID); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, "SELECT download_key,size_left,strikes,first_seen_at,seen_at FROM stuck_downloads_items WHERE app_id=?", j.AppID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var key, first, seen string
			var m stuckMemory
			if err := rows.Scan(&key, &m.SizeLeft, &m.Strikes, &first, &seen); err != nil {
				rows.Close()
				return err
			}
			if m.FirstSeen, err = time.Parse(time.RFC3339Nano, first); err != nil {
				m.FirstSeen = now
			}
			if m.SeenAt, err = time.Parse(time.RFC3339Nano, seen); err != nil {
				m.SeenAt = time.Time{}
			}
			j.Memory[key] = m
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return err
		}
		returned, err := tx.QueryContext(ctx, "SELECT DISTINCT download_key FROM stuck_downloads_removals WHERE app_id=? AND outcome='removed' AND occurred_at>?", j.AppID, utcTimestamp(now.Add(-stuckReturnWindow)))
		if err != nil {
			return err
		}
		for returned.Next() {
			var key string
			if err := returned.Scan(&key); err != nil {
				returned.Close()
				return err
			}
			j.Returned[key] = true
		}
		if err := errors.Join(returned.Err(), returned.Close()); err != nil {
			return err
		}
		job = &j
		return nil
	})
	return job, err
}

// removalAuthorized checks, just before anything is removed, that this runner
// still holds the run, the settings are the ones the run started with,
// removal is still on and the administrator it acts for still is one. It
// returns that account, or a message saying why nothing is removed.
func (a *App) removalAuthorized(ctx context.Context, job *stuckJob) (string, string, error) {
	var actor, message string
	err := a.store.write(ctx, func(tx *sql.Tx) error {
		var revision int64
		var enabled, dryRun bool
		var by sql.NullString
		err := tx.QueryRowContext(ctx, "SELECT s.revision,s.enabled AND a.enabled,s.dry_run,s.authorized_by FROM stuck_downloads_settings s JOIN arr_apps a ON a.id=s.app_id WHERE s.app_id=? AND s.run_state='running' AND s.runner_id=?",
			job.AppID, a.scheduler.runner).Scan(&revision, &enabled, &dryRun, &by)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			message = "The run was taken over; nothing removed"
			return nil
		case err != nil:
			return err
		case revision != job.Revision || !enabled || dryRun:
			message = "The settings changed during the run; nothing removed"
			return nil
		case !by.Valid:
			message = "Removal needs an administrator to save the settings again"
			return nil
		}
		p, err := loadPrincipal(ctx, tx, by.String)
		if errors.Is(err, sql.ErrNoRows) || err == nil && (!p.Admin || !p.Active) {
			message = "The administrator who turned on removal no longer has access; save the settings again"
			return nil
		}
		if err != nil {
			return err
		}
		actor = by.String
		return nil
	})
	return actor, message, err
}

// executeStuckRun reads the queue, decides each download and removes those at
// the strike limit, at most ten a run.
func (a *App) executeStuckRun(ctx context.Context, job *stuckJob) stuckOutcome {
	out := stuckOutcome{Code: "checked", Outcomes: map[string]string{}}
	client, err := newArrClient(job.Kind, job.URL, job.Key, a.ProviderHTTP)
	if err != nil {
		return stuckOutcome{Code: "failed", Message: arrMessage(job.Kind, err)}
	}
	records, more, err := client.Queue(ctx)
	if err != nil {
		return a.stuckFailure(ctx, job.Kind, err, out)
	}
	out.Checked = true
	if more {
		out.Message = "Only the first 1,000 downloads were checked"
	}
	seen := map[string]bool{}
	removals := 0
	for _, rec := range records {
		key := stuckKey(rec)
		if seen[key] || rec.ID < 1 {
			continue
		}
		seen[key] = true
		var prev *stuckMemory
		if m, ok := job.Memory[key]; ok {
			prev = &m
		}
		d := stuckDecide(rec, prev, job.Returned[key], job.Settings, job.StartedAt)
		if d.Remove {
			if removals == stuckRemovalsPerRun {
				d.Remove = false // the next run takes it
			} else {
				removals++
			}
		}
		out.Decisions = append(out.Decisions, d)
	}
	if removals == 0 {
		return out
	}
	if job.Settings.DryRun {
		for _, d := range out.Decisions {
			if d.Remove {
				out.Outcomes[d.Key] = "would_remove"
			}
		}
		return out
	}
	actor, message, err := a.removalAuthorized(ctx, job)
	if err != nil {
		return a.stuckFailure(ctx, job.Kind, err, out)
	}
	if actor == "" {
		out.Message = message
		for i := range out.Decisions {
			out.Decisions[i].Remove = false
		}
		return out
	}
	out.Actor = actor
	for _, d := range out.Decisions {
		if !d.Remove {
			continue
		}
		if ctx.Err() != nil {
			out.Code, out.Message = "stopped", "MUM stopped during the run"
			break
		}
		err := client.RemoveDownload(ctx, d.QueueID, job.Settings.SearchAgain)
		switch {
		case err == nil:
			out.Outcomes[d.Key] = "removed"
			out.Code = "removed"
		case arrapp.Gone(err):
			out.Outcomes[d.Key] = "gone"
		case errors.Is(err, arrapp.ErrUnreachable):
			// The request may have arrived; it is not sent again.
			out.Outcomes[d.Key] = "unconfirmed"
		default:
			out.Outcomes[d.Key] = "failed"
			out.Message = arrMessage(job.Kind, err)
		}
	}
	return out
}

func (a *App) stuckFailure(ctx context.Context, kind string, err error, out stuckOutcome) stuckOutcome {
	out.Code, out.Message = "failed", arrMessage(kind, err)
	if ctx.Err() != nil {
		out.Code, out.Message = "stopped", "MUM stopped during the run"
	}
	return out
}

// finishStuckRun records what the run saw and did and schedules the next run.
// It only applies while this runner still holds the run.
func (a *App) finishStuckRun(ctx context.Context, job *stuckJob, out stuckOutcome, now time.Time) error {
	return a.store.write(ctx, func(tx *sql.Tx) error {
		var interval int
		var enabled bool
		err := tx.QueryRowContext(ctx, "SELECT enabled,interval_minutes FROM stuck_downloads_settings WHERE app_id=? AND run_state='running' AND runner_id=?", job.AppID, a.scheduler.runner).Scan(&enabled, &interval)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		stamp := utcTimestamp(now)
		struck, removed, failedImports := 0, 0, 0
		if out.Checked {
			if _, err := tx.ExecContext(ctx, "DELETE FROM stuck_downloads_items WHERE app_id=?", job.AppID); err != nil {
				return err
			}
		}
		for _, d := range out.Decisions {
			if d.Struck {
				struck++
			}
			if d.FailedImport {
				failedImports++
			}
			outcome := out.Outcomes[d.Key]
			if outcome != "" {
				if outcome == "removed" {
					removed++
				}
				if _, err := tx.ExecContext(ctx, "INSERT INTO stuck_downloads_removals(app_id,download_key,title,reason,outcome,strikes,occurred_at,note,media_name,media_detail,poster) VALUES(?,?,?,?,?,?,?,nullif(?,''),nullif(?,''),nullif(?,''),nullif(?,''))",
					job.AppID, d.Key, d.Title, d.Reason, outcome, d.Strikes, stamp, d.Note, d.Media.Name, d.Media.Detail, d.Media.Poster); err != nil {
					return err
				}
				if outcome != "would_remove" {
					if err := auditDetails(ctx, tx, out.Actor, "arr.stuck_downloads.remove", map[string]any{"app_id": job.AppID, "title": d.Title, "reason": d.Reason, "outcome": outcome, "strikes": d.Strikes}); err != nil {
						return err
					}
				}
			}
			if outcome == "removed" || outcome == "gone" {
				continue // no longer in the queue
			}
			strikes := d.Strikes
			if outcome == "would_remove" {
				strikes = 0 // a dry run reports it again after another round of strikes
			}
			first := d.SeenAt // a new download was first seen at this check
			if m, ok := job.Memory[d.Key]; ok {
				first = m.FirstSeen
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO stuck_downloads_items(app_id,download_key,title,size_left,strikes,failed_import,first_seen_at,seen_at,note,media_name,media_detail,poster) VALUES(?,?,?,?,?,?,?,?,nullif(?,''),nullif(?,''),nullif(?,''),nullif(?,''))
			 ON CONFLICT(app_id,download_key) DO UPDATE SET title=excluded.title,size_left=excluded.size_left,strikes=excluded.strikes,failed_import=excluded.failed_import,seen_at=excluded.seen_at,
			 note=excluded.note,media_name=excluded.media_name,media_detail=excluded.media_detail,poster=excluded.poster`,
				job.AppID, d.Key, d.Title, d.SizeLeft, strikes, d.FailedImport, utcTimestamp(first), utcTimestamp(d.SeenAt), d.Note, d.Media.Name, d.Media.Detail, d.Media.Poster); err != nil {
				return err
			}
		}
		code := out.Code
		if code == "removed" && removed == 0 {
			code = "checked"
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO stuck_downloads_runs(app_id,started_at,finished_at,checked,struck,removed,failed_imports,code,message) VALUES(?,?,?,?,?,?,?,?,?)",
			job.AppID, utcTimestamp(job.StartedAt), stamp, len(out.Decisions), struck, removed, failedImports, code, out.Message); err != nil {
			return err
		}
		for _, q := range []struct {
			sql  string
			args []any
		}{
			{"DELETE FROM stuck_downloads_runs WHERE app_id=? AND id NOT IN (SELECT id FROM stuck_downloads_runs WHERE app_id=? ORDER BY id DESC LIMIT 50)", []any{job.AppID, job.AppID}},
			{"DELETE FROM stuck_downloads_removals WHERE app_id=? AND occurred_at<? AND id NOT IN (SELECT id FROM stuck_downloads_removals WHERE app_id=? ORDER BY id DESC LIMIT 50)", []any{job.AppID, utcTimestamp(now.Add(-30 * 24 * time.Hour)), job.AppID}},
		} {
			if _, err := tx.ExecContext(ctx, q.sql, q.args...); err != nil {
				return err
			}
		}
		var next any
		if enabled {
			next = utcTimestamp(now.Add(time.Duration(interval) * time.Minute))
		}
		_, err = tx.ExecContext(ctx, "UPDATE stuck_downloads_settings SET run_state='idle',runner_id=NULL,next_run_at=?,last_finished_at=? WHERE app_id=?", next, stamp, job.AppID)
		return err
	})
}

// runDueStuck runs at most one due app. It reports whether one ran.
func (a *App) runDueStuck(ctx context.Context) (bool, error) {
	job, err := a.claimStuckRun(ctx, time.Now())
	if err != nil || job == nil {
		return false, err
	}
	runCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	out := a.executeStuckRun(runCtx, job)
	cancel()
	finishCtx, finishCancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer finishCancel()
	if err := a.finishStuckRun(finishCtx, job, out, time.Now()); err != nil {
		return true, err
	}
	if a.logger != nil && out.Code != "checked" {
		a.logger.Info("Stuck downloads run finished", "arr_app_id", job.AppID, "kind", job.Kind, "code", out.Code, "message", out.Message)
	}
	return true, nil
}

// recoverStuckRuns resets runs left running by an earlier process. A removal
// whose reply was lost is not sent again: the next run reads the queue anew.
func (a *App) recoverStuckRuns(ctx context.Context) error {
	return a.store.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE stuck_downloads_settings SET run_state='idle',runner_id=NULL,next_run_at=CASE WHEN enabled=1 THEN ? ELSE NULL END WHERE run_state='running' AND runner_id IS NOT ?", utcTimestamp(time.Now()), a.scheduler.runner)
		return err
	})
}
