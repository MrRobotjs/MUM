package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Keep searching asks Arr apps to search for missing and
// below-cutoff titles in small batches, within rolling-hour caps, because they
// only grab what their RSS feeds announce after a title is added. Each run
// reads a random page of the wanted list, skips titles searched within their
// pass's cooldown, sends search commands one at a time and records what it
// searched. Database writes are short and never wrap a remote call.

// keepSearchingSettings are one app's Keep searching settings. The missing
// pass searches titles the app is missing, the cutoff pass titles below their
// quality cutoff and the upgrade pass titles that already meet it. Each pass
// has its own batch, cooldown, rolling-hour cap (0 means no cap) and tag
// filter; tag filters hold the app's tag IDs.
type keepSearchingSettings struct {
	Enabled                    bool    `json:"enabled"`
	MissingEnabled             bool    `json:"missing_enabled"`
	BatchSize                  int     `json:"batch_size"`
	SleepIntervalMins          int     `json:"sleep_interval_mins"`
	HourlyCap                  int     `json:"hourly_cap"`
	CooldownDays               int     `json:"cooldown_days"`
	PostReleaseGraceHrs        int     `json:"post_release_grace_hrs"`
	MissingHotRetryWindowHrs   int     `json:"missing_hot_retry_window_hrs"`
	MissingHotRetryIntervalHrs int     `json:"missing_hot_retry_interval_hrs"`
	QueueLimit                 int     `json:"queue_limit"`
	AllowedTimeWindow          string  `json:"allowed_time_window"`
	SearchOrder                string  `json:"search_order"`
	TagFilterInclude           []int64 `json:"tag_filter_include"`
	TagFilterExclude           []int64 `json:"tag_filter_exclude"`
	TagFilterMissingExclude    []int64 `json:"tag_filter_missing_exclude"`
	SonarrSearchMode           string  `json:"sonarr_search_mode"`
	CutoffEnabled              bool    `json:"cutoff_enabled"`
	CutoffBatchSize            int     `json:"cutoff_batch_size"`
	CutoffCooldownDays         int     `json:"cutoff_cooldown_days"`
	CutoffHourlyCap            int     `json:"cutoff_hourly_cap"`
	TagFilterCutoffExclude     []int64 `json:"tag_filter_cutoff_exclude"`
	UpgradeEnabled             bool    `json:"upgrade_enabled"`
	UpgradeBatchSize           int     `json:"upgrade_batch_size"`
	UpgradeCooldownDays        int     `json:"upgrade_cooldown_days"`
	UpgradeHourlyCap           int     `json:"upgrade_hourly_cap"`
	TagFilterUpgradeExclude    []int64 `json:"tag_filter_upgrade_exclude"`
	UpgradeSonarrSearchMode    string  `json:"upgrade_sonarr_search_mode"`
	UpgradeSeriesWindowSize    int     `json:"upgrade_series_window_size"`
	LidarrSearchMode           string  `json:"lidarr_search_mode"`
	UpgradeLidarrSearchMode    string  `json:"upgrade_lidarr_search_mode"`
}

// The upgrade pass searches titles that already meet their cutoff, so it is
// held to small batches and caps and a long cooldown whatever is saved.
const (
	upgradeMaxBatch       = 5
	upgradeMaxHourlyCap   = 5
	upgradeMinCooldownDay = 7
)

func defaultKeepSearchingSettings() keepSearchingSettings {
	return keepSearchingSettings{MissingEnabled: true, BatchSize: 2, SleepIntervalMins: 30, HourlyCap: 4, CooldownDays: 14, PostReleaseGraceHrs: 6,
		MissingHotRetryIntervalHrs: 2, SearchOrder: "random", TagFilterInclude: []int64{}, TagFilterExclude: []int64{}, TagFilterMissingExclude: []int64{},
		SonarrSearchMode: "episode", CutoffBatchSize: 1, CutoffCooldownDays: 21, CutoffHourlyCap: 1, TagFilterCutoffExclude: []int64{},
		UpgradeBatchSize: 1, UpgradeCooldownDays: 90, UpgradeHourlyCap: 1, TagFilterUpgradeExclude: []int64{}, UpgradeSonarrSearchMode: "episode", UpgradeSeriesWindowSize: 5,
		LidarrSearchMode: "album", UpgradeLidarrSearchMode: "album"}
}

func validTagFilter(tags []int64) bool {
	if tags == nil || len(tags) > 32 {
		return false
	}
	for i, tag := range tags {
		if tag < 1 || slices.Contains(tags[:i], tag) {
			return false
		}
	}
	return true
}

func within(value, low, high int) bool { return value >= low && value <= high }

func (s keepSearchingSettings) valid() bool {
	modes := []string{"episode", "season_context"}
	albumModes := []string{"album", "artist_context"}
	return within(s.BatchSize, 1, 250) && within(s.SleepIntervalMins, 1, 525600) && within(s.HourlyCap, 0, 10000) && within(s.CooldownDays, 0, 3650) &&
		within(s.PostReleaseGraceHrs, 0, 8760) && within(s.MissingHotRetryWindowHrs, 0, 8760) && within(s.MissingHotRetryIntervalHrs, 0, 8760) &&
		within(s.QueueLimit, 0, 10000) && len(s.AllowedTimeWindow) <= 200 && validAllowedWindow(s.AllowedTimeWindow) && slices.Contains([]string{"random", "chronological"}, s.SearchOrder) &&
		validTagFilter(s.TagFilterInclude) && validTagFilter(s.TagFilterExclude) && validTagFilter(s.TagFilterMissingExclude) &&
		validTagFilter(s.TagFilterCutoffExclude) && validTagFilter(s.TagFilterUpgradeExclude) &&
		slices.Contains(modes, s.SonarrSearchMode) && slices.Contains(modes, s.UpgradeSonarrSearchMode) &&
		slices.Contains(albumModes, s.LidarrSearchMode) && slices.Contains(albumModes, s.UpgradeLidarrSearchMode) &&
		within(s.CutoffBatchSize, 1, 250) && within(s.CutoffCooldownDays, 0, 3650) && within(s.CutoffHourlyCap, 0, 10000) &&
		within(s.UpgradeBatchSize, 1, 250) && within(s.UpgradeCooldownDays, 0, 3650) && within(s.UpgradeHourlyCap, 0, 10000) && within(s.UpgradeSeriesWindowSize, 1, 100)
}

// clamped holds the upgrade pass to its limits.
func (s keepSearchingSettings) clamped() keepSearchingSettings {
	s.UpgradeBatchSize = min(s.UpgradeBatchSize, upgradeMaxBatch)
	s.UpgradeHourlyCap = min(s.UpgradeHourlyCap, upgradeMaxHourlyCap)
	s.UpgradeCooldownDays = max(s.UpgradeCooldownDays, upgradeMinCooldownDay)
	return s
}

type keepSearchingRunView struct {
	StartedAt  string   `json:"started_at"`
	FinishedAt string   `json:"finished_at"`
	Missing    int      `json:"missing_searched"`
	Upgrades   int      `json:"upgrades_searched"`
	Code       string   `json:"code"`
	Message    string   `json:"message"`
	Titles     []string `json:"titles"`
}

// keepSearchingView is one app's Keep searching settings and activity.
// Revision 0 means the settings were never saved and show the defaults.
type keepSearchingView struct {
	AppID int64 `json:"app_id"`
	keepSearchingSettings
	Revision    int64                  `json:"revision"`
	State       string                 `json:"state"`
	NextRunAt   *string                `json:"next_run_at"`
	LastRunAt   *string                `json:"last_finished_at"`
	Searches24h int                    `json:"searches_24h"`
	Searches1h  keepSearchingHour      `json:"searches_1h"`
	Runs        []keepSearchingRunView `json:"runs"`
}

// keepSearchingHour is each pass's searches in the last hour, against its
// hourly cap.
type keepSearchingHour struct {
	Missing int `json:"missing"`
	Cutoff  int `json:"cutoff"`
	Upgrade int `json:"upgrade"`
}

// keepSearchingSettingsColumns lists the settings in scanKeepSearchingSettings order.
func (h keepSearchingHour) total() int { return h.Missing + h.Cutoff + h.Upgrade }

const keepSearchingSettingsColumns = `s.enabled,s.missing_enabled,s.batch_size,s.sleep_interval_mins,s.hourly_cap,s.cooldown_days,s.post_release_grace_hrs,s.missing_hot_retry_window_hrs,s.missing_hot_retry_interval_hrs,
 s.queue_limit,s.allowed_time_window,s.search_order,s.tag_filter_include,s.tag_filter_exclude,s.tag_filter_missing_exclude,s.sonarr_search_mode,
 s.cutoff_enabled,s.cutoff_batch_size,s.cutoff_cooldown_days,s.cutoff_hourly_cap,s.tag_filter_cutoff_exclude,
 s.upgrade_enabled,s.upgrade_batch_size,s.upgrade_cooldown_days,s.upgrade_hourly_cap,s.tag_filter_upgrade_exclude,s.upgrade_sonarr_search_mode,s.upgrade_series_window_size,
 s.lidarr_search_mode,s.upgrade_lidarr_search_mode`

// keepSearchingTagColumns are the stored JSON tag filters, read as text.
type keepSearchingTagColumns [5]string

func scanKeepSearchingSettings(s *keepSearchingSettings, tags *keepSearchingTagColumns) []any {
	return []any{&s.Enabled, &s.MissingEnabled, &s.BatchSize, &s.SleepIntervalMins, &s.HourlyCap, &s.CooldownDays, &s.PostReleaseGraceHrs, &s.MissingHotRetryWindowHrs, &s.MissingHotRetryIntervalHrs,
		&s.QueueLimit, &s.AllowedTimeWindow, &s.SearchOrder, &tags[0], &tags[1], &tags[2], &s.SonarrSearchMode,
		&s.CutoffEnabled, &s.CutoffBatchSize, &s.CutoffCooldownDays, &s.CutoffHourlyCap, &tags[3],
		&s.UpgradeEnabled, &s.UpgradeBatchSize, &s.UpgradeCooldownDays, &s.UpgradeHourlyCap, &tags[4], &s.UpgradeSonarrSearchMode, &s.UpgradeSeriesWindowSize,
		&s.LidarrSearchMode, &s.UpgradeLidarrSearchMode}
}

// decodeInto fills the tag filters from their stored JSON.
func (tags keepSearchingTagColumns) decodeInto(s *keepSearchingSettings) error {
	for i, dest := range []*[]int64{&s.TagFilterInclude, &s.TagFilterExclude, &s.TagFilterMissingExclude, &s.TagFilterCutoffExclude, &s.TagFilterUpgradeExclude} {
		if err := json.Unmarshal([]byte(tags[i]), dest); err != nil || *dest == nil {
			return errors.New("invalid Keep searching tag filter")
		}
	}
	return nil
}

func (s keepSearchingSettings) encodedTags() []any {
	out := []any{}
	for _, tags := range [][]int64{s.TagFilterInclude, s.TagFilterExclude, s.TagFilterMissingExclude, s.TagFilterCutoffExclude, s.TagFilterUpgradeExclude} {
		encoded, _ := json.Marshal(tags)
		out = append(out, string(encoded))
	}
	return out
}

func (a *App) listKeepSearching(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "view_arr_apps")
	if !ok {
		return
	}
	tx, err := a.beginPermittedRead(r.Context(), actor.UUID, bearer(r), "view_arr_apps")
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	views, err := readKeepSearching(r.Context(), tx, time.Now())
	if err != nil {
		domainError(w, err)
		return
	}
	for i := range views {
		if views[i].Runs, err = readKeepSearchingRuns(r.Context(), tx, views[i].AppID, 10); err != nil {
			domainError(w, err)
			return
		}
	}
	respond(w, 200, map[string]any{"apps": views})
}

// readKeepSearching reads every app's settings and figures. Runs is left for
// the caller to fill: most of them don't show it.
func readKeepSearching(ctx context.Context, tx *sql.Tx, now time.Time) ([]keepSearchingView, error) {
	rows, err := tx.QueryContext(ctx, `SELECT a.id,a.enabled,coalesce(s.revision,0),coalesce(s.run_state,'idle'),s.next_run_at,s.last_finished_at FROM arr_apps a
	 LEFT JOIN keep_searching_settings s ON s.app_id=a.id ORDER BY a.id LIMIT 1001`)
	if err != nil {
		return nil, err
	}
	views := []keepSearchingView{}
	appOn := map[int64]bool{}
	runStates := map[int64]string{}
	for rows.Next() {
		var v keepSearchingView
		var on bool
		var runState string
		if err := rows.Scan(&v.AppID, &on, &v.Revision, &runState, &v.NextRunAt, &v.LastRunAt); err != nil {
			rows.Close()
			return nil, err
		}
		appOn[v.AppID], runStates[v.AppID] = on, runState
		views = append(views, v)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if len(views) > 1000 {
		return nil, ErrConflict
	}
	since := utcTimestamp(now.Add(-24 * time.Hour))
	for i := range views {
		v := &views[i]
		v.keepSearchingSettings = defaultKeepSearchingSettings()
		if v.Revision > 0 {
			var tags keepSearchingTagColumns
			if err := tx.QueryRowContext(ctx, "SELECT "+keepSearchingSettingsColumns+" FROM keep_searching_settings s WHERE s.app_id=?", v.AppID).Scan(scanKeepSearchingSettings(&v.keepSearchingSettings, &tags)...); err != nil {
				return nil, err
			}
			if err := tags.decodeInto(&v.keepSearchingSettings); err != nil {
				return nil, err
			}
		}
		switch {
		case !v.Enabled:
			v.State, v.NextRunAt = "off", nil
		case runStates[v.AppID] == "running":
			v.State = "running"
		case !appOn[v.AppID]:
			v.State, v.NextRunAt = "paused", nil
		default:
			v.State = "scheduled"
		}
		if err := tx.QueryRowContext(ctx, `SELECT count(*),count(*) FILTER (WHERE pass='missing' AND sent_at>?1),count(*) FILTER (WHERE pass='cutoff' AND sent_at>?1),
		 count(*) FILTER (WHERE pass='upgrade' AND sent_at>?1) FROM keep_searching_sends WHERE app_id=?2 AND sent_at>?3`, utcTimestamp(now.Add(-time.Hour)), v.AppID, since).
			Scan(&v.Searches24h, &v.Searches1h.Missing, &v.Searches1h.Cutoff, &v.Searches1h.Upgrade); err != nil {
			return nil, err
		}
	}
	return views, nil
}

func arrPathApp(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("app"), 10, 64)
	if err != nil || id < 1 {
		fail(w, 404, "NOT_FOUND", "Resource not found")
		return 0, false
	}
	return id, true
}

// keepSearchingWriteColumns are the editable settings in encodedSettings order.
const keepSearchingWriteColumns = `enabled,missing_enabled,batch_size,sleep_interval_mins,hourly_cap,cooldown_days,post_release_grace_hrs,missing_hot_retry_window_hrs,missing_hot_retry_interval_hrs,
 queue_limit,allowed_time_window,search_order,sonarr_search_mode,cutoff_enabled,cutoff_batch_size,cutoff_cooldown_days,cutoff_hourly_cap,
 upgrade_enabled,upgrade_batch_size,upgrade_cooldown_days,upgrade_hourly_cap,upgrade_sonarr_search_mode,upgrade_series_window_size,lidarr_search_mode,upgrade_lidarr_search_mode,
 tag_filter_include,tag_filter_exclude,tag_filter_missing_exclude,tag_filter_cutoff_exclude,tag_filter_upgrade_exclude`

func (s keepSearchingSettings) encodedSettings() []any {
	return append([]any{s.Enabled, s.MissingEnabled, s.BatchSize, s.SleepIntervalMins, s.HourlyCap, s.CooldownDays, s.PostReleaseGraceHrs, s.MissingHotRetryWindowHrs, s.MissingHotRetryIntervalHrs,
		s.QueueLimit, s.AllowedTimeWindow, s.SearchOrder, s.SonarrSearchMode, s.CutoffEnabled, s.CutoffBatchSize, s.CutoffCooldownDays, s.CutoffHourlyCap,
		s.UpgradeEnabled, s.UpgradeBatchSize, s.UpgradeCooldownDays, s.UpgradeHourlyCap, s.UpgradeSonarrSearchMode, s.UpgradeSeriesWindowSize, s.LidarrSearchMode, s.UpgradeLidarrSearchMode}, s.encodedTags()...)
}

func (a *App) saveKeepSearching(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "keep_searching")
	if !ok {
		return
	}
	id, ok := arrPathApp(w, r)
	if !ok {
		return
	}
	var input struct {
		Revision *int64 `json:"revision"`
		keepSearchingSettings
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if input.Revision == nil || *input.Revision < 0 {
		fail(w, 400, "INVALID_KEEP_SEARCHING", "Provide the settings revision")
		return
	}
	if len(input.AllowedTimeWindow) > 200 {
		fail(w, 400, "INVALID_KEEP_SEARCHING", "Keep the search window to 200 characters.")
		return
	}
	if _, err := parseAllowedWindow(input.AllowedTimeWindow); err != nil {
		fail(w, 400, "INVALID_KEEP_SEARCHING", err.Error())
		return
	}
	if !input.valid() {
		fail(w, 400, "INVALID_KEEP_SEARCHING", "Use values within the allowed ranges")
		return
	}
	s := input.clamped()
	now := utcTimestamp(time.Now())
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := sessionPermission(r.Context(), tx, actor.UUID, bearer(r), "keep_searching"); err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM arr_apps WHERE id=?)", id).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		values := s.encodedSettings()
		var result sql.Result
		var err error
		if *input.Revision == 0 {
			var next any
			if s.Enabled {
				next = now
			}
			result, err = tx.ExecContext(r.Context(), `INSERT INTO keep_searching_settings(app_id,`+keepSearchingWriteColumns+`,next_run_at,updated_at)
			 VALUES(?`+strings.Repeat(",?", len(values)+2)+`) ON CONFLICT(app_id) DO NOTHING`, append(append([]any{id}, values...), next, now)...)
		} else {
			// Turning it on runs soon; turning it off clears the next run; a running
			// search finishes and then follows the new settings.
			set := strings.ReplaceAll(strings.ReplaceAll(keepSearchingWriteColumns, "\n ", ""), ",", "=?,") + "=?"
			result, err = tx.ExecContext(r.Context(), `UPDATE keep_searching_settings SET `+set+`,
			 next_run_at=CASE WHEN ?=0 THEN NULL WHEN enabled=0 OR next_run_at IS NULL THEN ? ELSE next_run_at END,revision=revision+1,updated_at=? WHERE app_id=? AND revision=?`,
				append(values, s.Enabled, now, now, id, *input.Revision)...)
		}
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return errors.Join(err, ErrConflict)
		}
		return auditDetails(r.Context(), tx, actor.UUID, "arr.keep_searching.update", map[string]any{"app_id": id, "enabled": s.Enabled,
			"missing_enabled": s.MissingEnabled, "cutoff_enabled": s.CutoffEnabled, "upgrade_enabled": s.UpgradeEnabled, "sleep_interval_mins": s.SleepIntervalMins})
	})
	if err != nil {
		domainError(w, err)
		return
	}
	a.announceKeepSearching()
	respond(w, 200, map[string]any{"saved": true})
}

// runKeepSearchingNow moves the next run of an enabled, idle app to now.
func (a *App) runKeepSearchingNow(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "keep_searching")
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
		if err := sessionPermission(r.Context(), tx, actor.UUID, bearer(r), "keep_searching"); err != nil {
			return err
		}
		result, err := tx.ExecContext(r.Context(), "UPDATE keep_searching_settings SET next_run_at=?,run_now=1 WHERE app_id=? AND enabled=1 AND run_state='idle' AND app_id IN (SELECT id FROM arr_apps WHERE enabled=1)", utcTimestamp(time.Now()), id)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return errors.Join(err, ErrConflict)
		}
		return auditDetails(r.Context(), tx, actor.UUID, "arr.keep_searching.run", map[string]any{"app_id": id})
	})
	if err != nil {
		domainError(w, err)
		return
	}
	a.announceKeepSearching()
	respond(w, 200, map[string]any{"queued": true})
}

// keepSearchingJob is a claimed run: the app's connection, its settings
// (held to the upgrade limits), when each title was last searched, what each
// capped pass may still send this hour and where chronological order carries
// on.
type keepSearchingJob struct {
	AppID     int64
	Kind      string
	URL, Key  string
	Settings  keepSearchingSettings
	Searched  map[string]time.Time // "pass:key" → last searched
	Requests  []requestSearch      // sent requests due for a search
	Budget    map[string]int       // searches each capped pass may still send this hour
	RunNow    bool                 // started with Run now
	Offsets   keepSearchingOffsets
	StartedAt time.Time
}

// budget is what a pass may send now: its batch, held to what is left of
// its hourly cap.
func (j *keepSearchingJob) budget(pass string, batch int) int {
	if left, capped := j.Budget[pass]; capped {
		return min(batch, left)
	}
	return batch
}

func (j *keepSearchingJob) cooldown(pass string) time.Duration {
	days := map[string]int{"missing": j.Settings.CooldownDays, "cutoff": j.Settings.CutoffCooldownDays, "upgrade": j.Settings.UpgradeCooldownDays}[pass]
	return time.Duration(days) * 24 * time.Hour
}

// resting reports whether a title is in its pass's cooldown. A missing title
// still inside its hot retry window (release + grace + window) waits the hot
// retry interval instead, and Run now doesn't wait for that.
func (j *keepSearchingJob) resting(pass string, c keepSearchingCandidate, now time.Time) bool {
	last, ok := j.Searched[pass+":"+c.Key]
	if !ok {
		return false
	}
	s := j.Settings
	if pass == "missing" && s.MissingHotRetryWindowHrs > 0 && !c.Released.IsZero() &&
		now.Before(c.Released.Add(time.Duration(s.PostReleaseGraceHrs+s.MissingHotRetryWindowHrs)*time.Hour)) {
		return last.Equal(j.StartedAt) || !j.RunNow && now.Sub(last) < time.Duration(s.MissingHotRetryIntervalHrs)*time.Hour
	}
	return now.Sub(last) < j.cooldown(pass)
}

type keepSearchingOutcome struct {
	Code    string
	Message string
	Missing []keepSearchingCandidate
	Cutoff  []keepSearchingCandidate
	Upgrade []keepSearchingCandidate
	Offsets keepSearchingOffsets
	// What the run saw of the app; a list it didn't read is missing, and
	// Unreleased is -1 when the missing list wasn't read.
	Seen       map[string]int
	Unreleased int
	// The titles the upgrade search looked at; see keepSearchingPass.
	UpgradeSeen  map[string]bool
	UpgradeWhole bool
}

// claimKeepSearching takes the most overdue enabled, idle app and marks it
// running under this runner, reading everything the run needs in the same
// transaction.
func (a *App) claimKeepSearching(ctx context.Context, now time.Time) (*keepSearchingJob, error) {
	var job *keepSearchingJob
	err := a.store.write(ctx, func(tx *sql.Tx) error {
		var j keepSearchingJob
		var tags keepSearchingTagColumns
		args := append([]any{&j.AppID, &j.Kind, &j.URL, &j.Key, &j.RunNow, &j.Offsets.MissingPage, &j.Offsets.CutoffPage, &j.Offsets.UpgradeItem, &j.Offsets.UpgradeSeries},
			scanKeepSearchingSettings(&j.Settings, &tags)...)
		err := tx.QueryRowContext(ctx, `SELECT a.id,a.kind,a.url,a.api_key,s.run_now,s.missing_page_offset,s.cutoff_page_offset,s.upgrade_item_offset,s.upgrade_series_offset,`+keepSearchingSettingsColumns+`
		 FROM keep_searching_settings s JOIN arr_apps a ON a.id=s.app_id
		 WHERE s.enabled=1 AND a.enabled=1 AND s.run_state='idle' AND s.next_run_at IS NOT NULL AND s.next_run_at<=? ORDER BY s.next_run_at LIMIT 1`, utcTimestamp(now)).Scan(args...)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := tags.decodeInto(&j.Settings); err != nil {
			return err
		}
		j.Settings = j.Settings.clamped()
		if _, err := tx.ExecContext(ctx, "UPDATE keep_searching_settings SET run_state='running',runner_id=?,last_started_at=?,run_now=0 WHERE app_id=?", a.scheduler.runner, utcTimestamp(now), j.AppID); err != nil {
			return err
		}
		j.Budget = map[string]int{}
		hourAgo := utcTimestamp(now.Add(-time.Hour))
		for pass, cap := range map[string]int{"missing": j.Settings.HourlyCap, "cutoff": j.Settings.CutoffHourlyCap, "upgrade": j.Settings.UpgradeHourlyCap} {
			if cap == 0 {
				continue // no cap
			}
			var used int
			if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM keep_searching_sends WHERE app_id=? AND pass=? AND sent_at>?", j.AppID, pass, hourAgo).Scan(&used); err != nil {
				return err
			}
			j.Budget[pass] = max(cap-used, 0)
		}
		j.Searched = map[string]time.Time{}
		rows, err := tx.QueryContext(ctx, "SELECT list,remote_key,searched_at FROM keep_searching_state WHERE app_id=?", j.AppID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var list, key, at string
			if err := rows.Scan(&list, &key, &at); err != nil {
				return err
			}
			searched, err := time.Parse(time.RFC3339Nano, at)
			if err != nil {
				return err
			}
			j.Searched[list+":"+key] = searched
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if j.Requests, err = loadRequestSearches(ctx, tx, j.AppID, now); err != nil {
			return err
		}
		j.StartedAt = now
		job = &j
		return nil
	})
	if err == nil && job != nil {
		a.announceKeepSearching()
	}
	return job, err
}

// capMessage words a pass's used-up hourly cap for the run log.
func capMessage(pass string, cap int) string {
	prefix := map[string]string{"missing": "", "cutoff": "cutoff ", "upgrade": "upgrade "}[pass]
	return fmt.Sprintf("%shourly limit reached (%d/hr)", prefix, cap)
}

// cutMessage holds a run log message to its 200 characters.
func cutMessage(text string) string {
	if runes := []rune(text); len(runes) > 200 {
		return string(runes[:200])
	}
	return text
}

// executeKeepSearching does the remote part of a run: the allowed window
// and queue limit first, then requests, missing, cutoff and upgrade, each
// with its own batch and cap. Searches that were sent before a failure still
// count and are recorded.
func (a *App) executeKeepSearching(ctx context.Context, job *keepSearchingJob) keepSearchingOutcome {
	s := job.Settings
	// A search that is off has nothing to count.
	seen := map[string]int{}
	for pass, on := range map[string]bool{"missing": s.MissingEnabled, "cutoff": s.CutoffEnabled, "upgrade": s.UpgradeEnabled} {
		if !on {
			seen[pass] = 0
		}
	}
	unreleased := -1
	if !s.MissingEnabled {
		unreleased = 0
	}
	out := keepSearchingOutcome{Code: "nothing_to_search", Offsets: job.Offsets, Seen: seen, Unreleased: unreleased}
	if ranges, err := parseAllowedWindow(s.AllowedTimeWindow); err == nil && !inAllowedWindow(ranges, job.StartedAt) {
		out.Code, out.Message = "outside_window", cutMessage("outside allowed search window ("+strings.TrimSpace(s.AllowedTimeWindow)+")")
		return out
	}
	client, err := newArrClient(job.Kind, job.URL, job.Key, a.ProviderHTTP)
	if err != nil {
		out.Code, out.Message = "failed", arrMessage(job.Kind, err)
		return out
	}
	run := &keepSearchingPass{client: client, job: job, now: job.StartedAt, seen: seen}
	finish := func(out keepSearchingOutcome) keepSearchingOutcome {
		if run.sawMissing {
			out.Unreleased = run.unreleased
		}
		out.UpgradeSeen, out.UpgradeWhole = run.upgradeSeen, run.upgradeWhole
		notes := slices.Clone(run.notes)
		if out.Code == "nothing_to_search" && run.queuedSkips > 0 {
			notes = append(notes, "already in download queue")
		}
		if out.Message == "" {
			out.Message = cutMessage(strings.Join(notes, "; "))
		}
		return out
	}
	budgets := map[string]int{}
	capped := []string{}
	for _, pass := range []struct {
		name    string
		enabled bool
		batch   int
		cap     int
	}{{"missing", s.MissingEnabled, s.BatchSize, s.HourlyCap}, {"cutoff", s.CutoffEnabled, s.CutoffBatchSize, s.CutoffHourlyCap}, {"upgrade", s.UpgradeEnabled, s.UpgradeBatchSize, s.UpgradeHourlyCap}} {
		if !pass.enabled {
			continue
		}
		budgets[pass.name] = job.budget(pass.name, pass.batch)
		if budgets[pass.name] == 0 {
			capped = append(capped, capMessage(pass.name, pass.cap))
		}
	}
	if len(budgets) == 0 {
		return out
	}
	if budgets["missing"] == 0 && budgets["cutoff"] == 0 && budgets["upgrade"] == 0 {
		out.Code, out.Message = "cap_reached", cutMessage(strings.Join(capped, "; "))
		return out
	}
	if s.QueueLimit > 0 {
		size, err := client.QueueSize(ctx)
		switch {
		case ctx.Err() != nil:
			return a.keepSearchingFailure(ctx, job.Kind, ctx.Err(), out)
		case err != nil:
			// An unreadable queue lets the run go ahead.
			run.note("download queue check (fetch failed)")
		case size >= s.QueueLimit:
			out.Code, out.Message = "queue_full", fmt.Sprintf("%d downloads queued; the limit is %d", size, s.QueueLimit)
			return out
		}
	}
	send := func(list *[]keepSearchingCandidate, picked []keepSearchingCandidate) error {
		for _, c := range picked {
			if c.Request != 0 {
				var active bool
				if err := a.store.reader.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM media_requests r JOIN request_handoffs h ON h.request_id=r.id WHERE r.id=? AND r.status='processing' AND h.app_id=? AND NOT EXISTS(SELECT 1 FROM request_removals d WHERE d.request_id=r.id))`, c.Request, job.AppID).Scan(&active); err != nil {
					return err
				}
				if !active {
					continue
				}
			}
			if err := client.Search(ctx, c.Search); err != nil {
				return err
			}
			*list = append(*list, c)
			out.Code = "searched"
		}
		return nil
	}
	// Requests come first and use the run's missing searches.
	requested, err := requestCandidates(ctx, client, job, budgets["missing"])
	if err != nil {
		return finish(a.keepSearchingFailure(ctx, job.Kind, err, out))
	}
	requested = slices.DeleteFunc(requested, func(c keepSearchingCandidate) bool {
		if run.inQueue(ctx, c) {
			run.queuedSkips++
			return true
		}
		return false
	})
	if err := send(&out.Missing, requested); err != nil {
		return finish(a.keepSearchingFailure(ctx, job.Kind, err, out))
	}
	for _, c := range requested {
		job.Searched["missing:"+c.Key] = job.StartedAt
	}
	for _, list := range []string{"missing", "cutoff"} {
		want, offset, target := budgets["missing"]-len(out.Missing), &out.Offsets.MissingPage, &out.Missing
		if list == "cutoff" {
			want, offset, target = budgets["cutoff"], &out.Offsets.CutoffPage, &out.Cutoff
		}
		picked, next, err := run.pickWanted(ctx, list, want, *offset)
		if err != nil {
			return finish(a.keepSearchingFailure(ctx, job.Kind, err, out))
		}
		*offset = next
		if err := send(target, picked); err != nil {
			return finish(a.keepSearchingFailure(ctx, job.Kind, err, out))
		}
	}
	picked, err := run.pickUpgrades(ctx, budgets["upgrade"], &out.Offsets)
	if err != nil {
		return finish(a.keepSearchingFailure(ctx, job.Kind, err, out))
	}
	if err := send(&out.Upgrade, picked); err != nil {
		return finish(a.keepSearchingFailure(ctx, job.Kind, err, out))
	}
	if out.Code == "nothing_to_search" && len(capped) > 0 {
		out.Code, out.Message = "cap_reached", cutMessage(strings.Join(capped, "; "))
	}
	return finish(out)
}

func (a *App) keepSearchingFailure(ctx context.Context, kind string, err error, out keepSearchingOutcome) keepSearchingOutcome {
	out.Code, out.Message = "failed", arrMessage(kind, err)
	if ctx.Err() != nil {
		out.Code, out.Message = "stopped", "MUM stopped during the run"
	}
	return out
}

// finishKeepSearching records the run, remembers what was searched, counts it
// against each pass's hour, keeps where chronological order carries on and
// schedules the next run from the current settings. It only applies while
// this runner still holds the run.
func (a *App) finishKeepSearching(ctx context.Context, job *keepSearchingJob, out keepSearchingOutcome, now time.Time) error {
	err := a.store.write(ctx, func(tx *sql.Tx) error {
		var interval int
		var enabled bool
		err := tx.QueryRowContext(ctx, "SELECT enabled,sleep_interval_mins FROM keep_searching_settings WHERE app_id=? AND run_state='running' AND runner_id=?", job.AppID, a.scheduler.runner).Scan(&enabled, &interval)
		if errors.Is(err, sql.ErrNoRows) {
			return nil // the app was removed, or recovery reset the run
		}
		if err != nil {
			return err
		}
		stamp := utcTimestamp(now)
		titles := []string{}
		for _, pass := range []struct {
			list  string
			items []keepSearchingCandidate
		}{{"missing", out.Missing}, {"cutoff", out.Cutoff}, {"upgrade", out.Upgrade}} {
			for _, c := range pass.items {
				if _, err := tx.ExecContext(ctx, "INSERT INTO keep_searching_state(app_id,list,remote_key,searched_at,title) VALUES(?,?,?,?,?) ON CONFLICT(app_id,list,remote_key) DO UPDATE SET searched_at=excluded.searched_at,title=excluded.title,wanted=1", job.AppID, pass.list, c.Key, stamp, c.Title); err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, "INSERT INTO keep_searching_sends(app_id,pass,sent_at) VALUES(?,?,?)", job.AppID, pass.list, stamp); err != nil {
					return err
				}
				from := pass.list
				if c.Request != 0 {
					from = "request"
				}
				if _, err := tx.ExecContext(ctx, "INSERT INTO keep_searching_history(app_id,title,pass,searched_at) VALUES(?,?,?,?)", job.AppID, c.Title, from, stamp); err != nil {
					return err
				}
			}
		}
		requests := map[int64]bool{}
		for _, c := range out.Missing {
			if c.Request == 0 {
				titles = append(titles, c.Title)
				continue
			}
			titles = append(titles, c.Title+" (request)")
			if !requests[c.Request] {
				requests[c.Request] = true
				if _, err := tx.ExecContext(ctx, "UPDATE request_handoffs SET searches=searches+1,last_searched_at=? WHERE request_id=? AND app_id=?", stamp, c.Request, job.AppID); err != nil {
					return err
				}
			}
		}
		for _, c := range out.Cutoff {
			titles = append(titles, c.Title+" (cutoff)")
		}
		for _, c := range out.Upgrade {
			titles = append(titles, c.Title+" (upgrade)")
		}
		better := len(out.Cutoff) + len(out.Upgrade)
		if len(out.Missing)+better > 0 {
			result, err := tx.ExecContext(ctx, "UPDATE keep_searching_totals SET missing_total=missing_total+?,upgrade_total=upgrade_total+?,last_searched_at=?,revision=revision+1 WHERE app_id=?", len(out.Missing), better, stamp, job.AppID)
			if err != nil {
				return err
			}
			if count, err := result.RowsAffected(); err != nil || count != 1 {
				return errors.Join(err, ErrConflict)
			}
		}
		// The run log keeps the first 100 titles; the counts cover them all.
		encoded, _ := json.Marshal(titles[:min(len(titles), 100)])
		if _, err := tx.ExecContext(ctx, "INSERT INTO keep_searching_runs(app_id,started_at,finished_at,missing_searched,upgrades_searched,code,message,titles) VALUES(?,?,?,?,?,?,?,?)", job.AppID, utcTimestamp(job.StartedAt), stamp, len(out.Missing), better, out.Code, out.Message, string(encoded)); err != nil {
			return err
		}
		if err := saveKeepSearchingSnapshot(ctx, tx, job.AppID, out, stamp); err != nil {
			return err
		}
		if out.UpgradeSeen != nil {
			if err := markWanted(ctx, tx, job.AppID, "upgrade", out.UpgradeSeen, out.UpgradeWhole); err != nil {
				return err
			}
		}
		// A missing title is kept for its cooldown or its hot retry interval,
		// whichever is longer.
		missingKeep := max(job.cooldown("missing"), time.Duration(job.Settings.MissingHotRetryIntervalHrs)*time.Hour)
		for _, q := range []struct {
			sql  string
			args []any
		}{
			{"DELETE FROM keep_searching_runs WHERE app_id=? AND id NOT IN (SELECT id FROM keep_searching_runs WHERE app_id=? ORDER BY id DESC LIMIT 50)", []any{job.AppID, job.AppID}},
			{"DELETE FROM keep_searching_history WHERE app_id=? AND (searched_at<=? OR id<=(SELECT id FROM keep_searching_history WHERE app_id=? ORDER BY id DESC LIMIT 1 OFFSET ?))",
				[]any{job.AppID, utcTimestamp(now.Add(-arrHistoryWindow)), job.AppID, searchHistoryLimit}},
			{"DELETE FROM keep_searching_sends WHERE app_id=? AND sent_at<?", []any{job.AppID, utcTimestamp(now.Add(-24 * time.Hour))}},
			{"DELETE FROM keep_searching_state WHERE app_id=? AND (list='missing' AND searched_at<=? OR list='cutoff' AND searched_at<=? OR list='upgrade' AND searched_at<=?)",
				[]any{job.AppID, utcTimestamp(now.Add(-missingKeep)), utcTimestamp(now.Add(-job.cooldown("cutoff"))), utcTimestamp(now.Add(-job.cooldown("upgrade")))}},
			{"UPDATE keep_searching_settings SET missing_page_offset=?,cutoff_page_offset=?,upgrade_item_offset=?,upgrade_series_offset=? WHERE app_id=?",
				[]any{max(out.Offsets.MissingPage, 1), max(out.Offsets.CutoffPage, 1), max(out.Offsets.UpgradeItem, 0), max(out.Offsets.UpgradeSeries, 0), job.AppID}},
		} {
			if _, err := tx.ExecContext(ctx, q.sql, q.args...); err != nil {
				return err
			}
		}
		var next any
		if enabled {
			next = utcTimestamp(now.Add(time.Duration(interval) * time.Minute))
		}
		_, err = tx.ExecContext(ctx, "UPDATE keep_searching_settings SET run_state='idle',runner_id=NULL,next_run_at=?,last_finished_at=? WHERE app_id=?", next, stamp, job.AppID)
		return err
	})
	if err == nil {
		a.announceKeepSearching()
	}
	return err
}

// runDueKeepSearching runs at most one due app. It reports whether one ran.
func (a *App) runDueKeepSearching(ctx context.Context) (bool, error) {
	job, err := a.claimKeepSearching(ctx, time.Now())
	if err != nil || job == nil {
		return false, err
	}
	runCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	out := a.executeKeepSearching(runCtx, job)
	cancel()
	// The outcome is recorded even while MUM is stopping.
	finishCtx, finishCancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer finishCancel()
	if err := a.finishKeepSearching(finishCtx, job, out, time.Now()); err != nil {
		return true, err
	}
	if a.logger != nil && (out.Code == "searched" || out.Code == "failed") {
		a.logger.Info("Keep searching run finished", "arr_app_id", job.AppID, "kind", job.Kind, "code", out.Code, "searched", len(out.Missing)+len(out.Cutoff)+len(out.Upgrade))
	}
	return true, nil
}

// recoverKeepSearching resets runs left running by an earlier process. Search
// commands are safe to send again, so the app simply runs again soon.
func (a *App) recoverKeepSearching(ctx context.Context) error {
	return a.store.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE keep_searching_settings SET run_state='idle',runner_id=NULL,next_run_at=CASE WHEN enabled=1 THEN ? ELSE NULL END WHERE run_state='running' AND runner_id IS NOT ?", utcTimestamp(time.Now()), a.scheduler.runner)
		return err
	})
}

// runKeepSearchingLoop is the scheduler's Arr app worker: Keep searching
// and Stuck downloads runs, and the looks between runs.
func (a *App) runKeepSearchingLoop(ctx context.Context) {
	for ctx.Err() == nil {
		if err := errors.Join(a.recoverKeepSearching(ctx), a.recoverStuckRuns(ctx)); err == nil {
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
	looked := map[int64]time.Time{}
	refresh := func(ctx context.Context) (bool, error) { return a.refreshDueKeepSearching(ctx, looked) }
	for {
		for _, run := range []func(context.Context) (bool, error){a.runDueKeepSearching, a.runDueStuck, refresh} {
			for range 10 {
				ran, err := run(ctx)
				if err != nil && ctx.Err() == nil {
					a.scheduler.mu.Lock()
					a.scheduler.checkpointErr = err
					a.scheduler.mu.Unlock()
				}
				if !ran || ctx.Err() != nil {
					break
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
