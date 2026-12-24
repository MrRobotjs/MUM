package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

// The lists on an Arr app's own pages: what is in cooldown, what was searched
// for and removed in the last 30 days, and the runs and checks behind them.

const (
	arrHistoryWindow = 30 * 24 * time.Hour
	// searchHistoryLimit bounds an app's search history whatever its age.
	searchHistoryLimit = 5000
)

// beginArrAppRead starts an administrator's read of one app's pages and says
// what kind of app it is. It has answered the request when ok is false.
func (a *App) beginArrAppRead(w http.ResponseWriter, r *http.Request) (tx *sql.Tx, id int64, kind string, ok bool) {
	actor, ok := a.require(w, r, "administrator")
	if !ok {
		return nil, 0, "", false
	}
	id, ok = arrPathApp(w, r)
	if !ok {
		return nil, 0, "", false
	}
	tx, err := a.beginAdminRoleRead(r.Context(), actor.UUID, bearer(r))
	if err == nil {
		err = tx.QueryRowContext(r.Context(), "SELECT kind FROM arr_apps WHERE id=?", id).Scan(&kind)
		if errors.Is(err, sql.ErrNoRows) {
			err = ErrNotFound
		}
		if err != nil {
			tx.Rollback()
		}
	}
	if err != nil {
		domainError(w, err)
		return nil, 0, "", false
	}
	return tx, id, kind, true
}

func pageOf(page, size, total int) map[string]int {
	return map[string]int{"page": page, "page_size": size, "total_items": total, "total_pages": (total + size - 1) / size}
}

type cooldownTitleView struct {
	Title      string `json:"title"`
	Pass       string `json:"pass"`
	SearchedAt string `json:"searched_at"`
	ReadyAt    string `json:"ready_at"`
}

// keepSearchingCooldowns answers GET /api/arr-apps/{app}/keep-searching/cooldowns:
// the wanted titles waiting to be searched again, the soonest first.
func (a *App) keepSearchingCooldowns(w http.ResponseWriter, r *http.Request) {
	page, size, ok := activityPage(w, r)
	if !ok {
		return
	}
	pass := r.URL.Query().Get("pass")
	switch pass {
	case "", "missing", "cutoff", "upgrade":
	default:
		fail(w, 400, "INVALID_PASS", "Choose missing, cutoff or upgrade")
		return
	}
	tx, id, _, ok := a.beginArrAppRead(w, r)
	if !ok {
		return
	}
	defer tx.Rollback()
	items, total, err := readCooldowns(r.Context(), tx, id, pass, page, size, time.Now())
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"items": items, "pagination": pageOf(page, size, total)})
}

func readCooldowns(ctx context.Context, tx *sql.Tx, app int64, pass string, page, size int, now time.Time) ([]cooldownTitleView, int, error) {
	s := defaultKeepSearchingSettings()
	err := tx.QueryRowContext(ctx, "SELECT cooldown_days,cutoff_cooldown_days,upgrade_cooldown_days FROM keep_searching_settings WHERE app_id=?", app).Scan(&s.CooldownDays, &s.CutoffCooldownDays, &s.UpgradeCooldownDays)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, 0, err
	}
	s = s.clamped()
	before := func(days int) string { return utcTimestamp(now.Add(-time.Duration(days) * 24 * time.Hour)) }
	const match = ` FROM keep_searching_state WHERE app_id=?1 AND wanted=1 AND (?2='' OR list=?2)
	 AND searched_at>CASE list WHEN 'missing' THEN ?3 WHEN 'cutoff' THEN ?4 ELSE ?5 END`
	args := []any{app, pass, before(s.CooldownDays), before(s.CutoffCooldownDays), before(s.UpgradeCooldownDays)}
	var total int
	if err := tx.QueryRowContext(ctx, "SELECT count(*)"+match, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT title,list,searched_at,CASE list WHEN 'missing' THEN ?6 WHEN 'cutoff' THEN ?7 ELSE ?8 END AS days`+match+`
	 ORDER BY unixepoch(searched_at)+days*86400,title,remote_key LIMIT ?9 OFFSET ?10`,
		append(args, s.CooldownDays, s.CutoffCooldownDays, s.UpgradeCooldownDays, size, (page-1)*size)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := []cooldownTitleView{}
	for rows.Next() {
		var v cooldownTitleView
		var days int
		if err := rows.Scan(&v.Title, &v.Pass, &v.SearchedAt, &days); err != nil {
			return nil, 0, err
		}
		searched, err := time.Parse(time.RFC3339Nano, v.SearchedAt)
		if err != nil {
			return nil, 0, err
		}
		v.ReadyAt = utcTimestamp(searched.Add(time.Duration(days) * 24 * time.Hour))
		items = append(items, v)
	}
	return items, total, rows.Err()
}

type searchedTitleView struct {
	Title      string `json:"title"`
	Pass       string `json:"pass"`
	SearchedAt string `json:"searched_at"`
}

// keepSearchingHistory answers GET /api/arr-apps/{app}/keep-searching/history:
// the titles searched for in the last 30 days, the newest first.
func (a *App) keepSearchingHistory(w http.ResponseWriter, r *http.Request) {
	page, size, ok := activityPage(w, r)
	if !ok {
		return
	}
	tx, id, _, ok := a.beginArrAppRead(w, r)
	if !ok {
		return
	}
	defer tx.Rollback()
	since := utcTimestamp(time.Now().Add(-arrHistoryWindow))
	var total int
	if err := tx.QueryRowContext(r.Context(), "SELECT count(*) FROM keep_searching_history WHERE app_id=? AND searched_at>?", id, since).Scan(&total); err != nil {
		domainError(w, err)
		return
	}
	rows, err := tx.QueryContext(r.Context(), "SELECT title,pass,searched_at FROM keep_searching_history WHERE app_id=? AND searched_at>? ORDER BY searched_at DESC,id LIMIT ? OFFSET ?", id, since, size, (page-1)*size)
	if err != nil {
		domainError(w, err)
		return
	}
	defer rows.Close()
	items := []searchedTitleView{}
	for rows.Next() {
		var v searchedTitleView
		if err := rows.Scan(&v.Title, &v.Pass, &v.SearchedAt); err != nil {
			domainError(w, err)
			return
		}
		items = append(items, v)
	}
	if err := rows.Err(); err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"items": items, "pagination": pageOf(page, size, total)})
}

// keepSearchingRuns answers GET /api/arr-apps/{app}/keep-searching/runs.
func (a *App) keepSearchingRuns(w http.ResponseWriter, r *http.Request) {
	tx, id, _, ok := a.beginArrAppRead(w, r)
	if !ok {
		return
	}
	defer tx.Rollback()
	runs, err := readKeepSearchingRuns(r.Context(), tx, id, 50)
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"runs": runs})
}

// readKeepSearchingRuns reads an app's latest runs, newest first.
func readKeepSearchingRuns(ctx context.Context, tx *sql.Tx, app int64, limit int) ([]keepSearchingRunView, error) {
	rows, err := tx.QueryContext(ctx, "SELECT started_at,finished_at,missing_searched,upgrades_searched,code,message,titles FROM keep_searching_runs WHERE app_id=? ORDER BY id DESC LIMIT ?", app, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	runs := []keepSearchingRunView{}
	for rows.Next() {
		var run keepSearchingRunView
		var titles string
		if err := rows.Scan(&run.StartedAt, &run.FinishedAt, &run.Missing, &run.Upgrades, &run.Code, &run.Message, &titles); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(titles), &run.Titles); err != nil {
			return nil, err
		}
		if run.Titles == nil {
			run.Titles = []string{}
		}
		runs = append(runs, run)
	}
	return runs, rows.Err()
}

// stuckDownloadRemovals answers GET /api/arr-apps/{app}/stuck-downloads/removals:
// what was removed, or would have been, in the last 30 days, the newest first.
func (a *App) stuckDownloadRemovals(w http.ResponseWriter, r *http.Request) {
	page, size, ok := activityPage(w, r)
	if !ok {
		return
	}
	tx, id, kind, ok := a.beginArrAppRead(w, r)
	if !ok {
		return
	}
	defer tx.Rollback()
	now := time.Now()
	since := utcTimestamp(now.Add(-arrHistoryWindow))
	var total int
	if err := tx.QueryRowContext(r.Context(), "SELECT count(*) FROM stuck_downloads_removals WHERE app_id=? AND occurred_at>?", id, since).Scan(&total); err != nil {
		domainError(w, err)
		return
	}
	removals, err := readStuckRemovals(r.Context(), tx, id, since, size, (page-1)*size)
	if err != nil {
		domainError(w, err)
		return
	}
	// The read ends before TMDB is asked about titles the app didn't describe.
	tx.Rollback()
	views := []stuckView{{kind: kind, Removals: removals}}
	if !a.showStuckTitles(w, r, views, now) {
		return
	}
	respond(w, 200, map[string]any{"items": removals, "pagination": pageOf(page, size, total)})
}

// stuckDownloadRuns answers GET /api/arr-apps/{app}/stuck-downloads/runs.
func (a *App) stuckDownloadRuns(w http.ResponseWriter, r *http.Request) {
	tx, id, _, ok := a.beginArrAppRead(w, r)
	if !ok {
		return
	}
	defer tx.Rollback()
	runs, err := readStuckRuns(r.Context(), tx, id, 50)
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"runs": runs})
}

// readStuckRuns reads an app's latest checks, newest first.
func readStuckRuns(ctx context.Context, tx *sql.Tx, app int64, limit int) ([]stuckRunView, error) {
	rows, err := tx.QueryContext(ctx, "SELECT started_at,finished_at,checked,struck,removed,failed_imports,code,message FROM stuck_downloads_runs WHERE app_id=? ORDER BY id DESC LIMIT ?", app, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	runs := []stuckRunView{}
	for rows.Next() {
		var run stuckRunView
		if err := rows.Scan(&run.StartedAt, &run.FinishedAt, &run.Checked, &run.Struck, &run.Removed, &run.FailedImports, &run.Code, &run.Message); err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	return runs, rows.Err()
}

// readStuckRemovals reads an app's removals since a time, newest first.
func readStuckRemovals(ctx context.Context, tx *sql.Tx, app int64, since string, limit, offset int) ([]stuckRemovalView, error) {
	rows, err := tx.QueryContext(ctx, `SELECT title,reason,outcome,strikes,occurred_at,coalesce(note,''),coalesce(media_name,''),coalesce(media_detail,''),coalesce(poster,'')
	 FROM stuck_downloads_removals WHERE app_id=? AND occurred_at>? ORDER BY id DESC LIMIT ? OFFSET ?`, app, since, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	removals := []stuckRemovalView{}
	for rows.Next() {
		var v stuckRemovalView
		if err := rows.Scan(&v.Title, &v.Reason, &v.Outcome, &v.Strikes, &v.OccurredAt, &v.Note, &v.Name, &v.Detail, &v.poster); err != nil {
			return nil, err
		}
		removals = append(removals, v)
	}
	return removals, rows.Err()
}

// showStuckTitles names what the apps didn't describe and signs the posters
// for this session, as on the Discover pages. It has answered the request
// when it reports false.
func (a *App) showStuckTitles(w http.ResponseWriter, r *http.Request, views []stuckView, now time.Time) bool {
	a.matchStuckTitles(r.Context(), views)
	session, err := a.sessionID(r)
	if err != nil {
		fail(w, 401, "UNAUTHENTICATED", "Sign in required")
		return false
	}
	for i := range views {
		for j := range views[i].Items {
			views[i].Items[j].PosterURL = a.discoverImageURL(session, views[i].Items[j].poster, now)
		}
		for j := range views[i].Removals {
			views[i].Removals[j].PosterURL = a.discoverImageURL(session, views[i].Removals[j].poster, now)
		}
	}
	return true
}
