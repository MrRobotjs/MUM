package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"slices"
	"strconv"
	"time"
)

// Keep searching asks Radarr and Sonarr to search for missing and
// below-cutoff titles in small batches, within an hourly cap, because they
// only grab what their RSS feeds announce after a title is added. Each run
// reads a random page of the wanted list, skips titles searched within the
// forget period, sends search commands one at a time and records what it
// searched. Database writes are short and never wrap a remote call.

type arrSearchSettings struct {
	Enabled          bool                    `json:"enabled"`
	MissingPerRun    int                     `json:"missing_per_run"`
	UpgradesPerRun   int                     `json:"upgrades_per_run"`
	IntervalMinutes  int                     `json:"interval_minutes"`
	HourlyCap        int                     `json:"hourly_cap"`
	MonitoredOnly    bool                    `json:"monitored_only"`
	SkipUnreleased   bool                    `json:"skip_unreleased"`
	ReleaseDelayDays int                     `json:"release_delay_days"`
	ForgetHours      int                     `json:"forget_hours"`
	QueueLimit       *int                    `json:"queue_limit"`
	SkipTags         []int64                 `json:"skip_tags"`
	SearchBy         string                  `json:"search_by"`
	Schedule         []arrSearchScheduleRule `json:"schedule"`
}

func defaultArrSearchSettings() arrSearchSettings {
	return arrSearchSettings{MissingPerRun: 1, IntervalMinutes: 15, HourlyCap: 20, MonitoredOnly: true, SkipUnreleased: true, ForgetHours: 72, SkipTags: []int64{}, SearchBy: "season", Schedule: []arrSearchScheduleRule{}}
}

func (s arrSearchSettings) valid(kind string) bool {
	if s.MissingPerRun < 0 || s.MissingPerRun > 50 || s.UpgradesPerRun < 0 || s.UpgradesPerRun > 50 || s.IntervalMinutes < 1 || s.IntervalMinutes > 10080 ||
		s.HourlyCap < 1 || s.HourlyCap > 200 || s.ReleaseDelayDays < 0 || s.ReleaseDelayDays > 365 || s.ForgetHours < 1 || s.ForgetHours > 2160 ||
		s.QueueLimit != nil && (*s.QueueLimit < 0 || *s.QueueLimit > 10000) || s.SkipTags == nil || len(s.SkipTags) > 20 {
		return false
	}
	for i, tag := range s.SkipTags {
		if tag < 1 || slices.Contains(s.SkipTags[:i], tag) {
			return false
		}
	}
	if len(s.Schedule) > 24 {
		return false
	}
	for i, rule := range s.Schedule {
		if rule.Minute < 0 || rule.Minute >= 1440 || !slices.Contains([]string{"enable", "disable", "limit"}, rule.Action) || (rule.Action == "limit" && (rule.Limit < 1 || rule.Limit > 200)) || (rule.Action != "limit" && rule.Limit != 0) {
			return false
		}
		for _, previous := range s.Schedule[:i] {
			if previous.Minute == rule.Minute && ((previous.Action == "limit") == (rule.Action == "limit")) {
				return false
			}
		}
	}
	if kind == "radarr" {
		return s.SearchBy == "season"
	}
	return slices.Contains([]string{"season", "show", "episode"}, s.SearchBy)
}

type arrSearchRunView struct {
	StartedAt  string   `json:"started_at"`
	FinishedAt string   `json:"finished_at"`
	Missing    int      `json:"missing_searched"`
	Upgrades   int      `json:"upgrades_searched"`
	Code       string   `json:"code"`
	Message    string   `json:"message"`
	Titles     []string `json:"titles"`
}

// arrSearchView is one server's Keep searching settings and activity.
// Revision 0 means the settings were never saved and show the defaults.
type arrSearchView struct {
	ServerID int64 `json:"server_id"`
	arrSearchSettings
	Revision    int64              `json:"revision"`
	State       string             `json:"state"`
	NextRunAt   *string            `json:"next_run_at"`
	LastRunAt   *string            `json:"last_finished_at"`
	Searches24h int                `json:"searches_24h"`
	Runs        []arrSearchRunView `json:"runs"`
}

const arrSearchSettingsColumns = `s.enabled,s.missing_per_run,s.upgrades_per_run,s.interval_minutes,s.hourly_cap,s.monitored_only,s.skip_unreleased,s.release_delay_days,s.forget_hours,s.queue_limit,s.skip_tags,s.search_by`

func scanArrSearchSettings(dest *arrSearchSettings, tags *string) []any {
	return []any{&dest.Enabled, &dest.MissingPerRun, &dest.UpgradesPerRun, &dest.IntervalMinutes, &dest.HourlyCap, &dest.MonitoredOnly, &dest.SkipUnreleased, &dest.ReleaseDelayDays, &dest.ForgetHours, &dest.QueueLimit, tags, &dest.SearchBy}
}

func arrHour(t time.Time) string { return t.UTC().Format("2006-01-02T15") }

func (a *App) listKeepSearching(w http.ResponseWriter, r *http.Request) {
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
	views, err := readKeepSearching(r.Context(), tx, time.Now())
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"servers": views})
}

func readKeepSearching(ctx context.Context, tx *sql.Tx, now time.Time) ([]arrSearchView, error) {
	rows, err := tx.QueryContext(ctx, `SELECT a.id,a.enabled,s.server_id IS NOT NULL,coalesce(s.revision,0),coalesce(s.run_state,'idle'),s.next_run_at,s.last_finished_at,`+arrSearchSettingsColumns+`,coalesce(s.schedule,'[]')
	 FROM arr_servers a LEFT JOIN arr_search_settings s ON s.server_id=a.id ORDER BY a.id LIMIT 1001`)
	if err != nil {
		return nil, err
	}
	views := []arrSearchView{}
	for rows.Next() {
		var v arrSearchView
		var serverOn, saved bool
		var runState string
		var tags sql.NullString
		var schedule string
		var settings struct {
			Enabled, MonitoredOnly, SkipUnreleased                                                   sql.NullBool
			MissingPerRun, UpgradesPerRun, IntervalMinutes, HourlyCap, ReleaseDelayDays, ForgetHours sql.NullInt64
			QueueLimit                                                                               sql.NullInt64
			SearchBy                                                                                 sql.NullString
		}
		if err := rows.Scan(&v.ServerID, &serverOn, &saved, &v.Revision, &runState, &v.NextRunAt, &v.LastRunAt, &settings.Enabled, &settings.MissingPerRun, &settings.UpgradesPerRun, &settings.IntervalMinutes, &settings.HourlyCap, &settings.MonitoredOnly, &settings.SkipUnreleased, &settings.ReleaseDelayDays, &settings.ForgetHours, &settings.QueueLimit, &tags, &settings.SearchBy, &schedule); err != nil {
			rows.Close()
			return nil, err
		}
		v.arrSearchSettings = defaultArrSearchSettings()
		if err := json.Unmarshal([]byte(schedule), &v.Schedule); err != nil || v.Schedule == nil {
			rows.Close()
			return nil, errors.New("invalid search schedule")
		}
		if saved {
			s := &v.arrSearchSettings
			s.Enabled, s.MonitoredOnly, s.SkipUnreleased = settings.Enabled.Bool, settings.MonitoredOnly.Bool, settings.SkipUnreleased.Bool
			s.MissingPerRun, s.UpgradesPerRun, s.IntervalMinutes = int(settings.MissingPerRun.Int64), int(settings.UpgradesPerRun.Int64), int(settings.IntervalMinutes.Int64)
			s.HourlyCap, s.ReleaseDelayDays, s.ForgetHours, s.SearchBy = int(settings.HourlyCap.Int64), int(settings.ReleaseDelayDays.Int64), int(settings.ForgetHours.Int64), settings.SearchBy.String
			if settings.QueueLimit.Valid {
				limit := int(settings.QueueLimit.Int64)
				s.QueueLimit = &limit
			}
			if json.Unmarshal([]byte(tags.String), &s.SkipTags) != nil || s.SkipTags == nil {
				s.SkipTags = []int64{}
			}
		}
		allowed, _ := scheduledArrValues(v.Schedule, now.Local(), true, v.HourlyCap)
		switch {
		case !v.Enabled:
			v.State, v.NextRunAt = "off", nil
		case runState == "running":
			v.State = "running"
		case !serverOn || !allowed:
			v.State, v.NextRunAt = "paused", nil
		default:
			v.State = "scheduled"
		}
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
	since := arrHour(now.Add(-23 * time.Hour))
	for i := range views {
		v := &views[i]
		if err := tx.QueryRowContext(ctx, "SELECT coalesce(sum(searches),0) FROM arr_search_counts WHERE server_id=? AND hour>=?", v.ServerID, since).Scan(&v.Searches24h); err != nil {
			return nil, err
		}
		runs, err := tx.QueryContext(ctx, "SELECT started_at,finished_at,missing_searched,upgrades_searched,code,message,titles FROM arr_search_runs WHERE server_id=? ORDER BY id DESC LIMIT 10", v.ServerID)
		if err != nil {
			return nil, err
		}
		v.Runs = []arrSearchRunView{}
		for runs.Next() {
			var run arrSearchRunView
			var titles string
			if err := runs.Scan(&run.StartedAt, &run.FinishedAt, &run.Missing, &run.Upgrades, &run.Code, &run.Message, &titles); err != nil {
				runs.Close()
				return nil, err
			}
			if json.Unmarshal([]byte(titles), &run.Titles) != nil || run.Titles == nil {
				run.Titles = []string{}
			}
			v.Runs = append(v.Runs, run)
		}
		if err := runs.Err(); err != nil {
			runs.Close()
			return nil, err
		}
		if err := runs.Close(); err != nil {
			return nil, err
		}
	}
	return views, nil
}

func arrPathServer(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("server"), 10, 64)
	if err != nil || id < 1 {
		fail(w, 404, "NOT_FOUND", "Resource not found")
		return 0, false
	}
	return id, true
}

func (a *App) saveKeepSearching(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "administrator")
	if !ok {
		return
	}
	id, ok := arrPathServer(w, r)
	if !ok {
		return
	}
	var input struct {
		Revision *int64 `json:"revision"`
		arrSearchSettings
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if input.Revision == nil || *input.Revision < 0 {
		fail(w, 400, "INVALID_KEEP_SEARCHING", "Provide the settings revision")
		return
	}
	now := utcTimestamp(time.Now())
	invalid := false
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := arrWriteAuthority(r.Context(), tx, actor, bearer(r)); err != nil {
			return err
		}
		var kind string
		if err := tx.QueryRowContext(r.Context(), "SELECT kind FROM arr_servers WHERE id=?", id).Scan(&kind); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if !input.valid(kind) {
			invalid = true
			return ErrConflict
		}
		s := input.arrSearchSettings
		tags, _ := json.Marshal(s.SkipTags)
		if s.Schedule == nil {
			s.Schedule = []arrSearchScheduleRule{}
		}
		schedule, _ := json.Marshal(s.Schedule)
		var result sql.Result
		var err error
		if *input.Revision == 0 {
			var next any
			if s.Enabled {
				next = now
			}
			result, err = tx.ExecContext(r.Context(), `INSERT INTO arr_search_settings(server_id,enabled,missing_per_run,upgrades_per_run,interval_minutes,hourly_cap,monitored_only,skip_unreleased,release_delay_days,forget_hours,queue_limit,skip_tags,search_by,next_run_at,updated_at)
			 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(server_id) DO NOTHING`,
				id, s.Enabled, s.MissingPerRun, s.UpgradesPerRun, s.IntervalMinutes, s.HourlyCap, s.MonitoredOnly, s.SkipUnreleased, s.ReleaseDelayDays, s.ForgetHours, s.QueueLimit, string(tags), s.SearchBy, next, now)
		} else {
			// Turning it on runs soon; turning it off clears the next run; a running
			// search finishes and then follows the new settings.
			result, err = tx.ExecContext(r.Context(), `UPDATE arr_search_settings SET enabled=?,missing_per_run=?,upgrades_per_run=?,interval_minutes=?,hourly_cap=?,monitored_only=?,skip_unreleased=?,release_delay_days=?,forget_hours=?,queue_limit=?,skip_tags=?,search_by=?,
			 next_run_at=CASE WHEN ?=0 THEN NULL WHEN enabled=0 OR next_run_at IS NULL THEN ? ELSE next_run_at END,revision=revision+1,updated_at=? WHERE server_id=? AND revision=?`,
				s.Enabled, s.MissingPerRun, s.UpgradesPerRun, s.IntervalMinutes, s.HourlyCap, s.MonitoredOnly, s.SkipUnreleased, s.ReleaseDelayDays, s.ForgetHours, s.QueueLimit, string(tags), s.SearchBy, s.Enabled, now, now, id, *input.Revision)
		}
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return errors.Join(err, ErrConflict)
		}
		if _, err := tx.ExecContext(r.Context(), "UPDATE arr_search_settings SET schedule=? WHERE server_id=?", string(schedule), id); err != nil {
			return err
		}
		return auditDetails(r.Context(), tx, actor.UUID, "arr.keep_searching.update", map[string]any{"server_id": id, "enabled": s.Enabled, "missing_per_run": s.MissingPerRun, "upgrades_per_run": s.UpgradesPerRun, "interval_minutes": s.IntervalMinutes, "hourly_cap": s.HourlyCap})
	})
	if invalid {
		fail(w, 400, "INVALID_KEEP_SEARCHING", "Use values within the allowed ranges")
		return
	}
	if err != nil {
		domainError(w, err)
		return
	}
	a.announceKeepSearching()
	respond(w, 200, map[string]any{"saved": true})
}

// runKeepSearchingNow moves the next run of an enabled, idle server to now.
func (a *App) runKeepSearchingNow(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "administrator")
	if !ok {
		return
	}
	id, ok := arrPathServer(w, r)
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
		result, err := tx.ExecContext(r.Context(), "UPDATE arr_search_settings SET next_run_at=? WHERE server_id=? AND enabled=1 AND run_state='idle' AND server_id IN (SELECT id FROM arr_servers WHERE enabled=1)", utcTimestamp(time.Now()), id)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return errors.Join(err, ErrConflict)
		}
		return auditDetails(r.Context(), tx, actor.UUID, "arr.keep_searching.run", map[string]any{"server_id": id})
	})
	if err != nil {
		domainError(w, err)
		return
	}
	a.announceKeepSearching()
	respond(w, 200, map[string]any{"queued": true})
}

// arrSearchCandidate is one search to send: the key it is remembered by, a
// title for the run log, the command and, for a request, its ID.
type arrSearchCandidate struct {
	Key     string
	Title   string
	Command map[string]any
	Request int64
}

// arrLogTitle shortens a title for the run log.
func arrLogTitle(title string) string {
	if runes := []rune(title); len(runes) > 120 {
		return string(runes[:120])
	}
	return title
}

func arrParseTime(value *string) (time.Time, bool) {
	if value == nil || *value == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, *value)
	return t, err == nil
}

// arrCandidates filters a wanted page by the settings and turns it into
// searches: one per movie on Radarr, and per season, show or episode on
// Sonarr. Titles without a release date are skipped while unreleased titles
// are skipped.
func arrCandidates(kind string, s arrSearchSettings, records []arrWantedRecord, now time.Time) []arrSearchCandidate {
	result := []arrSearchCandidate{}
	seen := map[string]bool{}
	delay := time.Duration(s.ReleaseDelayDays) * 24 * time.Hour
	for _, r := range records {
		tags, monitored := r.Tags, r.Monitored
		var released time.Time
		var dated bool
		if kind == "radarr" {
			released, dated = arrParseTime(r.DigitalRelease)
			if physical, ok := arrParseTime(r.PhysicalRelease); ok && (!dated || physical.Before(released)) {
				released, dated = physical, true
			}
			if !dated {
				released, dated = arrParseTime(r.InCinemas)
			}
			if s.SkipUnreleased && !r.IsAvailable {
				continue
			}
		} else {
			tags, monitored = r.Series.Tags, r.Monitored && r.Series.Monitored
			released, dated = arrParseTime(r.AirDateUTC)
		}
		if s.MonitoredOnly && !monitored || slices.ContainsFunc(tags, func(t int64) bool { return slices.Contains(s.SkipTags, t) }) ||
			s.SkipUnreleased && (!dated || released.Add(delay).After(now)) {
			continue
		}
		var c arrSearchCandidate
		switch {
		case kind == "radarr":
			c = arrSearchCandidate{Key: "m" + strconv.FormatInt(r.ID, 10), Title: r.Title, Command: map[string]any{"name": "MoviesSearch", "movieIds": []int64{r.ID}}}
		case s.SearchBy == "show":
			c = arrSearchCandidate{Key: "t" + strconv.FormatInt(r.SeriesID, 10), Title: r.Series.Title, Command: map[string]any{"name": "SeriesSearch", "seriesId": r.SeriesID}}
		case s.SearchBy == "episode":
			c = arrSearchCandidate{Key: "e" + strconv.FormatInt(r.ID, 10), Title: fmt.Sprintf("%s S%02dE%02d", r.Series.Title, r.SeasonNumber, r.EpisodeNumber), Command: map[string]any{"name": "EpisodeSearch", "episodeIds": []int64{r.ID}}}
		default:
			c = arrSearchCandidate{Key: fmt.Sprintf("s%d:%d", r.SeriesID, r.SeasonNumber), Title: fmt.Sprintf("%s S%02d", r.Series.Title, r.SeasonNumber), Command: map[string]any{"name": "SeasonSearch", "seriesId": r.SeriesID, "seasonNumber": r.SeasonNumber}}
		}
		c.Title = arrLogTitle(c.Title)
		if !seen[c.Key] {
			seen[c.Key] = true
			result = append(result, c)
		}
	}
	return result
}

// arrSearchJob is a claimed run: the server's connection, its settings and
// what it may still search.
type arrSearchJob struct {
	ServerID  int64
	Kind      string
	URL, Key  string
	Settings  arrSearchSettings
	Searched  map[string]bool // "list:key" searched within the forget period
	Requests  []requestSearch // sent requests due for a search
	Budget    int
	StartedAt time.Time
}

type arrSearchOutcome struct {
	Code     string
	Message  string
	Missing  []arrSearchCandidate
	Upgrades []arrSearchCandidate
}

// claimArrSearch takes the most overdue enabled, idle server and marks it
// running under this runner, reading everything the run needs in the same
// transaction.
func (a *App) claimArrSearch(ctx context.Context, now time.Time) (*arrSearchJob, error) {
	var job *arrSearchJob
	err := a.store.write(ctx, func(tx *sql.Tx) error {
		var j arrSearchJob
		var tags, schedule string
		args := append([]any{&j.ServerID, &j.Kind, &j.URL, &j.Key}, scanArrSearchSettings(&j.Settings, &tags)...)
		args = append(args, &schedule)
		err := tx.QueryRowContext(ctx, `SELECT a.id,a.kind,a.url,a.api_key,`+arrSearchSettingsColumns+`,s.schedule FROM arr_search_settings s JOIN arr_servers a ON a.id=s.server_id
		 WHERE s.enabled=1 AND a.enabled=1 AND s.run_state='idle' AND s.next_run_at IS NOT NULL AND s.next_run_at<=? ORDER BY s.next_run_at LIMIT 1`, utcTimestamp(now)).Scan(args...)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(schedule), &j.Settings.Schedule); err != nil || j.Settings.Schedule == nil {
			return errors.New("invalid search schedule")
		}
		allowed, cap := scheduledArrValues(j.Settings.Schedule, now.Local(), true, j.Settings.HourlyCap)
		if !allowed {
			_, err := tx.ExecContext(ctx, "UPDATE arr_search_settings SET next_run_at=? WHERE server_id=?", utcTimestamp(now.Add(time.Minute)), j.ServerID)
			return err
		}
		j.Settings.HourlyCap = cap
		if json.Unmarshal([]byte(tags), &j.Settings.SkipTags) != nil {
			j.Settings.SkipTags = []int64{}
		}
		if _, err := tx.ExecContext(ctx, "UPDATE arr_search_settings SET run_state='running',runner_id=?,last_started_at=? WHERE server_id=?", a.scheduler.runner, utcTimestamp(now), j.ServerID); err != nil {
			return err
		}
		var used int
		if err := tx.QueryRowContext(ctx, "SELECT coalesce(sum(searches),0) FROM arr_search_counts WHERE server_id=? AND hour=?", j.ServerID, arrHour(now)).Scan(&used); err != nil {
			return err
		}
		j.Budget = max(j.Settings.HourlyCap-used, 0)
		j.Searched = map[string]bool{}
		rows, err := tx.QueryContext(ctx, "SELECT list,remote_key FROM arr_search_state WHERE server_id=? AND searched_at>?", j.ServerID, utcTimestamp(now.Add(-time.Duration(j.Settings.ForgetHours)*time.Hour)))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var list, key string
			if err := rows.Scan(&list, &key); err != nil {
				return err
			}
			j.Searched[list+":"+key] = true
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if j.Requests, err = loadRequestSearches(ctx, tx, j.ServerID, now); err != nil {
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

// pickArrCandidates reads up to three random pages of a wanted list and
// returns up to want searches not searched within the forget period.
func pickArrCandidates(ctx context.Context, client *arrClient, job *arrSearchJob, list string, want int, now time.Time) ([]arrSearchCandidate, error) {
	picked := []arrSearchCandidate{}
	if want <= 0 {
		return picked, nil
	}
	first, err := client.wanted(ctx, list, 1, job.Settings.MonitoredOnly)
	if err != nil {
		return nil, err
	}
	pages := max((first.TotalRecords+arrWantedPageSize-1)/arrWantedPageSize, 1)
	order := rand.Perm(pages)
	for _, index := range order[:min(3, pages)] {
		page := first
		if index != 0 {
			if page, err = client.wanted(ctx, list, index+1, job.Settings.MonitoredOnly); err != nil {
				return nil, err
			}
		}
		for _, c := range arrCandidates(job.Kind, job.Settings, page.Records, now) {
			if len(picked) == want {
				return picked, nil
			}
			if !job.Searched[list+":"+c.Key] && !slices.ContainsFunc(picked, func(p arrSearchCandidate) bool { return p.Key == c.Key }) {
				picked = append(picked, c)
			}
		}
	}
	return picked, nil
}

// executeArrSearch does the remote part of a run. Searches that were sent
// before a failure still count and are recorded.
func (a *App) executeArrSearch(ctx context.Context, job *arrSearchJob) arrSearchOutcome {
	out := arrSearchOutcome{Code: "nothing_to_search"}
	client, err := newArrClient(job.Kind, job.URL, job.Key, a.ProviderHTTP)
	if err != nil {
		return arrSearchOutcome{Code: "failed", Message: arrMessage(job.Kind, err)}
	}
	if job.Budget == 0 {
		return arrSearchOutcome{Code: "cap_reached", Message: "The hourly search limit is used up"}
	}
	if job.Settings.QueueLimit != nil {
		size, err := client.queueSize(ctx)
		if err != nil {
			return a.arrSearchFailure(ctx, job.Kind, err, out)
		}
		if size > *job.Settings.QueueLimit {
			return arrSearchOutcome{Code: "queue_full", Message: fmt.Sprintf("%d downloads queued; the limit is %d", size, *job.Settings.QueueLimit)}
		}
	}
	// Requests come first and use the run's missing searches.
	requested, err := requestCandidates(ctx, client, job, min(job.Settings.MissingPerRun, job.Budget))
	if err != nil {
		return a.arrSearchFailure(ctx, job.Kind, err, out)
	}
	sent := 0
	for _, c := range requested {
		if err := client.post(ctx, "/api/v3/command", c.Command); err != nil {
			return a.arrSearchFailure(ctx, job.Kind, err, out)
		}
		sent++
		job.Searched["missing:"+c.Key] = true
		out.Missing = append(out.Missing, c)
		out.Code = "searched"
	}
	for _, list := range []string{"missing", "upgrade"} {
		want := job.Settings.MissingPerRun - len(out.Missing)
		if list == "upgrade" {
			want = job.Settings.UpgradesPerRun
		}
		want = min(want, job.Budget-sent)
		candidates, err := pickArrCandidates(ctx, client, job, list, want, job.StartedAt)
		if err != nil {
			return a.arrSearchFailure(ctx, job.Kind, err, out)
		}
		for _, c := range candidates {
			if err := client.post(ctx, "/api/v3/command", c.Command); err != nil {
				return a.arrSearchFailure(ctx, job.Kind, err, out)
			}
			sent++
			if list == "missing" {
				out.Missing = append(out.Missing, c)
			} else {
				out.Upgrades = append(out.Upgrades, c)
			}
			out.Code = "searched"
		}
	}
	return out
}

func (a *App) arrSearchFailure(ctx context.Context, kind string, err error, out arrSearchOutcome) arrSearchOutcome {
	out.Code, out.Message = "failed", arrMessage(kind, err)
	if ctx.Err() != nil {
		out.Code, out.Message = "stopped", "MUM stopped during the run"
	}
	return out
}

// finishArrSearch records the run, remembers what was searched, counts it
// against the hour and schedules the next run from the current settings.
// It only applies while this runner still holds the run.
func (a *App) finishArrSearch(ctx context.Context, job *arrSearchJob, out arrSearchOutcome, now time.Time) error {
	err := a.store.write(ctx, func(tx *sql.Tx) error {
		var interval, forget int
		var enabled bool
		err := tx.QueryRowContext(ctx, "SELECT enabled,interval_minutes,forget_hours FROM arr_search_settings WHERE server_id=? AND run_state='running' AND runner_id=?", job.ServerID, a.scheduler.runner).Scan(&enabled, &interval, &forget)
		if errors.Is(err, sql.ErrNoRows) {
			return nil // the server was removed, or recovery reset the run
		}
		if err != nil {
			return err
		}
		stamp := utcTimestamp(now)
		titles := []string{}
		for list, items := range map[string][]arrSearchCandidate{"missing": out.Missing, "upgrade": out.Upgrades} {
			for _, c := range items {
				if _, err := tx.ExecContext(ctx, "INSERT INTO arr_search_state(server_id,list,remote_key,searched_at) VALUES(?,?,?,?) ON CONFLICT(server_id,list,remote_key) DO UPDATE SET searched_at=excluded.searched_at", job.ServerID, list, c.Key, stamp); err != nil {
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
				if _, err := tx.ExecContext(ctx, "UPDATE request_handoffs SET searches=searches+1,last_searched_at=? WHERE request_id=? AND server_id=?", stamp, c.Request, job.ServerID); err != nil {
					return err
				}
			}
		}
		for _, c := range out.Upgrades {
			titles = append(titles, c.Title+" (upgrade)")
		}
		sent := len(out.Missing) + len(out.Upgrades)
		if sent > 0 {
			if _, err := tx.ExecContext(ctx, "INSERT INTO arr_search_counts(server_id,hour,searches) VALUES(?,?,?) ON CONFLICT(server_id,hour) DO UPDATE SET searches=searches+excluded.searches", job.ServerID, arrHour(job.StartedAt), sent); err != nil {
				return err
			}
			result, err := tx.ExecContext(ctx, "UPDATE arr_search_totals SET missing_total=missing_total+?,upgrade_total=upgrade_total+?,revision=revision+1 WHERE server_id=?", len(out.Missing), len(out.Upgrades), job.ServerID)
			if err != nil {
				return err
			}
			if count, err := result.RowsAffected(); err != nil || count != 1 {
				return errors.Join(err, ErrConflict)
			}
		}
		encoded, _ := json.Marshal(titles)
		if _, err := tx.ExecContext(ctx, "INSERT INTO arr_search_runs(server_id,started_at,finished_at,missing_searched,upgrades_searched,code,message,titles) VALUES(?,?,?,?,?,?,?,?)", job.ServerID, utcTimestamp(job.StartedAt), stamp, len(out.Missing), len(out.Upgrades), out.Code, out.Message, string(encoded)); err != nil {
			return err
		}
		for _, q := range []struct {
			sql  string
			args []any
		}{
			{"DELETE FROM arr_search_runs WHERE server_id=? AND id NOT IN (SELECT id FROM arr_search_runs WHERE server_id=? ORDER BY id DESC LIMIT 50)", []any{job.ServerID, job.ServerID}},
			{"DELETE FROM arr_search_counts WHERE server_id=? AND hour<?", []any{job.ServerID, arrHour(now.Add(-48 * time.Hour))}},
			{"DELETE FROM arr_search_state WHERE server_id=? AND searched_at<=?", []any{job.ServerID, utcTimestamp(now.Add(-time.Duration(forget) * time.Hour))}},
		} {
			if _, err := tx.ExecContext(ctx, q.sql, q.args...); err != nil {
				return err
			}
		}
		var next any
		if enabled {
			next = utcTimestamp(now.Add(time.Duration(interval) * time.Minute))
		}
		_, err = tx.ExecContext(ctx, "UPDATE arr_search_settings SET run_state='idle',runner_id=NULL,next_run_at=?,last_finished_at=? WHERE server_id=?", next, stamp, job.ServerID)
		return err
	})
	if err == nil {
		a.announceKeepSearching()
	}
	return err
}

// runDueArrSearch runs at most one due server. It reports whether one ran.
func (a *App) runDueArrSearch(ctx context.Context) (bool, error) {
	job, err := a.claimArrSearch(ctx, time.Now())
	if err != nil || job == nil {
		return false, err
	}
	runCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	out := a.executeArrSearch(runCtx, job)
	cancel()
	// The outcome is recorded even while MUM is stopping.
	finishCtx, finishCancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer finishCancel()
	if err := a.finishArrSearch(finishCtx, job, out, time.Now()); err != nil {
		return true, err
	}
	if a.logger != nil && (out.Code == "searched" || out.Code == "failed") {
		a.logger.Info("Keep searching run finished", "arr_server_id", job.ServerID, "kind", job.Kind, "code", out.Code, "searched", len(out.Missing)+len(out.Upgrades))
	}
	return true, nil
}

// recoverArrSearch resets runs left running by an earlier process. Search
// commands are safe to send again, so the server simply runs again soon.
func (a *App) recoverArrSearch(ctx context.Context) error {
	return a.store.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE arr_search_settings SET run_state='idle',runner_id=NULL,next_run_at=CASE WHEN enabled=1 THEN ? ELSE NULL END WHERE run_state='running' AND runner_id IS NOT ?", utcTimestamp(time.Now()), a.scheduler.runner)
		return err
	})
}

// runArrSearchLoop is the scheduler's Radarr/Sonarr worker: Keep searching
// and Stuck downloads runs.
func (a *App) runArrSearchLoop(ctx context.Context) {
	for ctx.Err() == nil {
		if err := errors.Join(a.recoverArrSearch(ctx), a.recoverStuckRuns(ctx)); err == nil {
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
	for {
		for _, run := range []func(context.Context) (bool, error){a.runDueArrSearch, a.runDueStuck} {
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
