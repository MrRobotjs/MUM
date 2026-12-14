package main

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Uptime history: each health check is kept with its result and response
// time, and added to an hourly summary that the Uptime page groups into days.
// Activity reads that prove a server is reachable stand in for a check at
// most once a minute.

const (
	checkSourceProbe    = "check"
	checkSourceActivity = "activity"
)

// activityCheckSpacing is how close an activity read may come to the last
// recorded check before it is not recorded again.
const activityCheckSpacing = 55 * time.Second

// uptimeHourKey is the UTC hour a moment belongs to, as stored.
func uptimeHourKey(at time.Time) string {
	return at.UTC().Truncate(time.Hour).Format("2006-01-02T15:04:05Z")
}

// recordServerCheck keeps one check result and adds it to its hour. An
// offline check, or one whose time wasn't measured, has no response time.
func recordServerCheck(ctx context.Context, tx *sql.Tx, server int64, at time.Time, online bool, responseMS *int64, source string) error {
	var ms any
	if online && responseMS != nil {
		ms = max(*responseMS, 0)
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO server_checks(server_id,checked_at,online,response_ms,source) VALUES(?,?,?,?,?)", server, utcTimestamp(at), online, ms, source); err != nil {
		return err
	}
	counted := 0
	if ms != nil {
		counted = 1
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO server_uptime_hours(server_id,hour,checks,up,response_count,response_sum,response_max) VALUES(?,?,1,?,?,coalesce(?,0),coalesce(?,0))
	 ON CONFLICT(server_id,hour) DO UPDATE SET checks=checks+1,up=up+excluded.up,response_count=response_count+excluded.response_count,
	 response_sum=response_sum+excluded.response_sum,response_max=max(response_max,excluded.response_max)`,
		server, uptimeHourKey(at), online, counted, ms, ms)
	return err
}

// recordActivityCheck records a successful activity read as a check unless
// one was recorded for the server within the last minute.
func recordActivityCheck(ctx context.Context, tx *sql.Tx, server int64, at time.Time) error {
	var recent bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM server_checks WHERE server_id=? AND checked_at>?)", server, utcTimestamp(at.Add(-activityCheckSpacing))).Scan(&recent); err != nil || recent {
		return err
	}
	return recordServerCheck(ctx, tx, server, at, true, nil, checkSourceActivity)
}

// WebSocket states as kept: connected, disconnected while MUM is running, or
// stopped (MUM or the worker not running, so not observed).
const (
	socketConnected    = "connected"
	socketDisconnected = "disconnected"
	socketStopped      = "stopped"
)

// recordSocketEvent keeps a change in a server's WebSocket state. It uses its
// own short deadline so the stop at shutdown is still kept; a failure is
// logged and never holds up the connection.
func (a *App) recordSocketEvent(server int64, state, code string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var codeValue any
	if code != "" {
		codeValue = code
	}
	err := a.store.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "INSERT INTO server_socket_events(server_id,at,state,code) VALUES(?,?,?,?)", server, utcTimestamp(time.Now()), state, codeValue)
		return err
	})
	if err != nil {
		a.logger.Warn("Could not record WebSocket state", "server_id", server, "state", state, "code", consoleErrorCode(err))
	}
}

// closeDanglingSocket ends a state left open when MUM last stopped without
// recording it: the time since is not observed, so it is closed at the last
// moment MUM is known to have been running for this server.
func (a *App) closeDanglingSocket(server int64) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := a.store.write(ctx, func(tx *sql.Tx) error {
		var state, at string
		err := tx.QueryRowContext(ctx, "SELECT state,at FROM server_socket_events WHERE server_id=? ORDER BY at DESC,rowid DESC LIMIT 1", server).Scan(&state, &at)
		if errors.Is(err, sql.ErrNoRows) || err == nil && state == socketStopped {
			return nil
		} else if err != nil {
			return err
		}
		var lastCheck sql.NullString
		if err := tx.QueryRowContext(ctx, "SELECT max(checked_at) FROM server_checks WHERE server_id=?", server).Scan(&lastCheck); err != nil {
			return err
		}
		end := at
		if lastCheck.Valid && lastCheck.String > end {
			end = lastCheck.String
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO server_socket_events(server_id,at,state) VALUES(?,?,?)", server, end, socketStopped)
		return err
	})
	if err != nil {
		a.logger.Warn("Could not close the previous WebSocket state", "server_id", server, "code", consoleErrorCode(err))
	}
}

// Uptime history kept: checks for 30 days, hourly summaries and WebSocket
// events for 90 days. Integration summaries cover the dashboard window.
const (
	uptimeCheckRetention   = 30 * 24 * time.Hour
	uptimeSummaryRetention = 90 * 24 * time.Hour
	uptimePruneBatch       = 5000
	uptimePruneInterval    = time.Hour
)

// pruneUptime removes history past its retention in small batches, each in
// its own short write.
func (a *App) pruneUptime(ctx context.Context, now time.Time) error {
	for _, target := range []struct {
		table, column, before string
	}{
		{"server_checks", "checked_at", utcTimestamp(now.Add(-uptimeCheckRetention))},
		{"server_uptime_hours", "hour", uptimeHourKey(now.Add(-uptimeSummaryRetention))},
		{"arr_uptime_hours", "hour", uptimeHourKey(now.Add(-uptimeSummaryHours * time.Hour))},
		{"server_socket_events", "at", utcTimestamp(now.Add(-uptimeSummaryRetention))},
	} {
		query := "DELETE FROM " + target.table + " WHERE rowid IN (SELECT rowid FROM " + target.table + " WHERE " + target.column + "<? LIMIT ?)"
		for {
			var removed int64
			err := a.store.write(ctx, func(tx *sql.Tx) error {
				result, err := tx.ExecContext(ctx, query, target.before, uptimePruneBatch)
				if err != nil {
					return err
				}
				removed, err = result.RowsAffected()
				return err
			})
			if err != nil {
				return err
			}
			if removed < uptimePruneBatch {
				break
			}
		}
	}
	return nil
}
