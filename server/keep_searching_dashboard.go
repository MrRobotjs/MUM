package main

import (
	"database/sql"
	"encoding/json"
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

type keepSearchingDashboardRow struct {
	ServerID     int64   `json:"server_id"`
	Kind         string  `json:"kind"`
	Name         string  `json:"name"`
	State        string  `json:"state"`
	NextRunAt    *string `json:"next_run_at"`
	HourlyUsed   int64   `json:"hourly_used"`
	HourlyCap    int64   `json:"hourly_cap"`
	MissingTotal int64   `json:"missing_total"`
	UpgradeTotal int64   `json:"upgrade_total"`
	Revision     int64   `json:"revision"`
	SinceAt      string  `json:"since_at"`
	ResetAllowed bool    `json:"reset_allowed"`
}

func (a *App) keepSearchingDashboard(w http.ResponseWriter, r *http.Request) {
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
	rows, err := tx.QueryContext(r.Context(), `SELECT a.id,a.kind,a.name,a.enabled,coalesce(s.enabled,0),coalesce(s.run_state,'idle'),s.next_run_at,coalesce(s.hourly_cap,20),coalesce(c.searches,0),t.missing_total,t.upgrade_total,t.revision,t.since_at,coalesce(s.schedule,'[]')
	 FROM arr_servers a JOIN arr_search_totals t ON t.server_id=a.id LEFT JOIN arr_search_settings s ON s.server_id=a.id LEFT JOIN arr_search_counts c ON c.server_id=a.id AND c.hour=? ORDER BY a.kind,a.name COLLATE NOCASE,a.id LIMIT 1001`, arrHour(time.Now()))
	if err != nil {
		domainError(w, err)
		return
	}
	defer rows.Close()
	result := []keepSearchingDashboardRow{}
	for rows.Next() {
		var row keepSearchingDashboardRow
		var serverOn, searchOn bool
		var run string
		var schedule string
		if err := rows.Scan(&row.ServerID, &row.Kind, &row.Name, &serverOn, &searchOn, &run, &row.NextRunAt, &row.HourlyCap, &row.HourlyUsed, &row.MissingTotal, &row.UpgradeTotal, &row.Revision, &row.SinceAt, &schedule); err != nil {
			domainError(w, err)
			return
		}
		var rules []arrSearchScheduleRule
		if err := json.Unmarshal([]byte(schedule), &rules); err != nil || rules == nil {
			domainError(w, errors.New("invalid search schedule"))
			return
		}
		allowed, cap := scheduledArrValues(rules, time.Now().Local(), true, int(row.HourlyCap))
		row.HourlyCap = int64(cap)
		row.ResetAllowed = run != "running"
		switch {
		case run == "running":
			row.State = "running"
		case !searchOn:
			row.State = "off"
			row.NextRunAt = nil
		case !serverOn || !allowed:
			row.State = "paused"
			row.NextRunAt = nil
		default:
			row.State = "scheduled"
		}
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
	respond(w, 200, map[string]any{"servers": result})
}

func (a *App) resetKeepSearchingTotals(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "administrator")
	if !ok {
		return
	}
	id, ok := arrPathServer(w, r)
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
		if err := arrWriteAuthority(r.Context(), tx, actor, bearer(r)); err != nil {
			return err
		}
		var running bool
		if err := tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM arr_search_settings WHERE server_id=? AND run_state='running')", id).Scan(&running); err != nil {
			return err
		}
		if running {
			return ErrConflict
		}
		result, err := tx.ExecContext(r.Context(), "UPDATE arr_search_totals SET missing_total=0,upgrade_total=0,since_at=?,revision=revision+1 WHERE server_id=? AND revision=?", utcTimestamp(time.Now()), id, input.Revision)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return errors.Join(err, ErrConflict)
		}
		return auditDetails(r.Context(), tx, actor.UUID, "arr.keep_searching.reset_totals", map[string]any{"server_id": id})
	})
	if err != nil {
		domainError(w, err)
		return
	}
	a.announceKeepSearching()
	respond(w, 200, map[string]any{"reset": true})
}
