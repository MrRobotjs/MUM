package main

import (
	"database/sql"
	"errors"
	"net/http"
	"time"
)

const keepSearchingChannel = "system.keep_searching"

func (a *App) announceKeepSearching() {
	if a.hub != nil {
		a.hub.publish(keepSearchingChannel, "KeepSearching", map[string]any{})
	}
}

// keepSearchingDashboardRow is one app on the dashboard: how Keep searching is
// doing, with what Stuck downloads found beside it.
type keepSearchingDashboardRow struct {
	AppID          int64          `json:"app_id"`
	Kind           string         `json:"kind"`
	Name           string         `json:"name"`
	State          string         `json:"state"`
	NextRunAt      *string        `json:"next_run_at"`
	HourlyUsed     int            `json:"hourly_used"`
	HourlyCap      int            `json:"hourly_cap"`
	MissingTotal   int64          `json:"missing_total"`
	UpgradeTotal   int64          `json:"upgrade_total"`
	Revision       int64          `json:"revision"`
	SinceAt        string         `json:"since_at"`
	ResetAllowed   bool           `json:"reset_allowed"`
	StuckDownloads stuckDashboard `json:"stuck_downloads"`
}

// stuckDashboard is what Stuck downloads found at its last check, and what it
// removed, or would have in a dry run, in the last 30 days.
type stuckDashboard struct {
	State         string  `json:"state"`
	NextRunAt     *string `json:"next_run_at"`
	LastRunAt     *string `json:"last_finished_at"`
	DryRun        bool    `json:"dry_run"`
	Stuck         int     `json:"stuck"`
	FailedImports int     `json:"failed_imports"`
	Removed       int     `json:"removed_30d"`
	WouldRemove   int     `json:"would_remove_30d"`
}

// scheduleState names what a scheduled feature of an Arr app is doing, and
// clears its next run while it is off or paused.
func scheduleState(appOn, on, running bool, next **string) string {
	switch {
	case running:
		return "running"
	case !on:
		*next = nil
		return "off"
	case !appOn:
		*next = nil
		return "paused"
	}
	return "scheduled"
}

func (a *App) keepSearchingDashboard(w http.ResponseWriter, r *http.Request) {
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
	now := time.Now()
	searches, err := readKeepSearching(r.Context(), tx, now)
	if err != nil {
		domainError(w, err)
		return
	}
	hours := map[int64]keepSearchingView{}
	for _, search := range searches {
		hours[search.AppID] = search
	}
	rows, err := tx.QueryContext(r.Context(), `SELECT a.id,a.kind,a.name,a.enabled,coalesce(s.enabled,0),coalesce(s.run_state,'idle')='running',s.next_run_at,
	 t.missing_total,t.upgrade_total,t.revision,t.since_at,
	 coalesce(d.enabled,0),coalesce(d.run_state,'idle')='running',d.next_run_at,d.last_finished_at,coalesce(d.dry_run,1),
	 (SELECT count(*) FROM stuck_downloads_items i WHERE i.app_id=a.id AND i.strikes>0 AND i.failed_import=0),
	 (SELECT count(*) FROM stuck_downloads_items i WHERE i.app_id=a.id AND i.failed_import=1),
	 (SELECT count(*) FROM stuck_downloads_removals m WHERE m.app_id=a.id AND m.outcome='removed' AND m.occurred_at>?1),
	 (SELECT count(*) FROM stuck_downloads_removals m WHERE m.app_id=a.id AND m.outcome='would_remove' AND m.occurred_at>?1)
	 FROM arr_apps a JOIN keep_searching_totals t ON t.app_id=a.id LEFT JOIN keep_searching_settings s ON s.app_id=a.id
	 LEFT JOIN stuck_downloads_settings d ON d.app_id=a.id ORDER BY a.kind,a.name COLLATE NOCASE,a.id LIMIT 1001`,
		utcTimestamp(now.Add(-30*24*time.Hour)))
	if err != nil {
		domainError(w, err)
		return
	}
	defer rows.Close()
	result := []keepSearchingDashboardRow{}
	for rows.Next() {
		var row keepSearchingDashboardRow
		stuck := &row.StuckDownloads
		var appOn, searchOn, searching, stuckOn, checking bool
		if err := rows.Scan(&row.AppID, &row.Kind, &row.Name, &appOn, &searchOn, &searching, &row.NextRunAt, &row.MissingTotal, &row.UpgradeTotal, &row.Revision, &row.SinceAt,
			&stuckOn, &checking, &stuck.NextRunAt, &stuck.LastRunAt, &stuck.DryRun, &stuck.Stuck, &stuck.FailedImports, &stuck.Removed, &stuck.WouldRemove); err != nil {
			domainError(w, err)
			return
		}
		row.ResetAllowed = !searching
		row.State = scheduleState(appOn, searchOn, searching, &row.NextRunAt)
		stuck.State = scheduleState(appOn, stuckOn, checking, &stuck.NextRunAt)
		// The hour counts every search that is on, as on the Overview.
		search := hours[row.AppID]
		row.HourlyUsed, row.HourlyCap = search.Searches1h.total(), overviewBudget(search.keepSearchingSettings)
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		domainError(w, err)
		return
	}
	if len(result) > 1000 {
		domainError(w, ErrConflict)
		return
	}
	respond(w, 200, map[string]any{"apps": result})
}

func (a *App) resetKeepSearchingTotals(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "keep_searching")
	if !ok {
		return
	}
	id, ok := arrPathApp(w, r)
	if !ok {
		return
	}
	var input struct {
		Revision int64 `json:"revision"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if input.Revision < 1 {
		domainError(w, ErrConflict)
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := sessionPermission(r.Context(), tx, actor.UUID, bearer(r), "keep_searching"); err != nil {
			return err
		}
		var running bool
		if err := tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM keep_searching_settings WHERE app_id=? AND run_state='running')", id).Scan(&running); err != nil {
			return err
		}
		if running {
			return ErrConflict
		}
		result, err := tx.ExecContext(r.Context(), "UPDATE keep_searching_totals SET missing_total=0,upgrade_total=0,since_at=?,revision=revision+1 WHERE app_id=? AND revision=?", utcTimestamp(time.Now()), id, input.Revision)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return errors.Join(err, ErrConflict)
		}
		return auditDetails(r.Context(), tx, actor.UUID, "arr.keep_searching.reset_totals", map[string]any{"app_id": id})
	})
	if err != nil {
		domainError(w, err)
		return
	}
	a.announceKeepSearching()
	respond(w, 200, map[string]any{"reset": true})
}
