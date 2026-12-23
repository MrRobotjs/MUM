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

type keepSearchingDashboardRow struct {
	AppID        int64   `json:"app_id"`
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
	// The hourly figures are the missing search's: its cap and what it sent in
	// the last hour.
	rows, err := tx.QueryContext(r.Context(), `SELECT a.id,a.kind,a.name,a.enabled,coalesce(s.enabled,0),coalesce(s.run_state,'idle'),s.next_run_at,coalesce(s.hourly_cap,?),
	 (SELECT count(*) FROM keep_searching_sends c WHERE c.app_id=a.id AND c.pass='missing' AND c.sent_at>?),t.missing_total,t.upgrade_total,t.revision,t.since_at
	 FROM arr_apps a JOIN keep_searching_totals t ON t.app_id=a.id LEFT JOIN keep_searching_settings s ON s.app_id=a.id ORDER BY a.kind,a.name COLLATE NOCASE,a.id LIMIT 1001`,
		defaultKeepSearchingSettings().HourlyCap, utcTimestamp(time.Now().Add(-time.Hour)))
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
		if err := rows.Scan(&row.AppID, &row.Kind, &row.Name, &serverOn, &searchOn, &run, &row.NextRunAt, &row.HourlyCap, &row.HourlyUsed, &row.MissingTotal, &row.UpgradeTotal, &row.Revision, &row.SinceAt); err != nil {
			domainError(w, err)
			return
		}
		row.ResetAllowed = run != "running"
		switch {
		case run == "running":
			row.State = "running"
		case !searchOn:
			row.State = "off"
			row.NextRunAt = nil
		case !serverOn:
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
	respond(w, 200, map[string]any{"apps": result})
}

func (a *App) resetKeepSearchingTotals(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "administrator")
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
		if err := arrWriteAuthority(r.Context(), tx, actor, bearer(r)); err != nil {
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
