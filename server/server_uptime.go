package main

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"
)

// The Uptime page of a server: 90 days of hourly summaries and WebSocket
// states for the daily bars, and for the chosen range the chart points,
// summary numbers and downtimes. Time with no checks or a stopped WebSocket is
// no data, never downtime. Administrators only; nothing is read from the
// server itself.

var uptimeRanges = map[string]time.Duration{"24h": 24 * time.Hour, "7d": 7 * 24 * time.Hour, "30d": 30 * 24 * time.Hour}

const (
	// uptimeCheckGap is the longest gap between checks that still joins
	// failed checks into one downtime; a longer gap means MUM wasn't checking.
	uptimeCheckGap = 5 * time.Minute
	// uptimeCheckSpan is how long one failed check counts for when a
	// downtime ends at a gap.
	uptimeCheckSpan = time.Minute
	// uptimeShortDisconnect is the shortest WebSocket disconnection listed
	// as a downtime; reconnects are counted in its uptime all the same.
	uptimeShortDisconnect = 30 * time.Second
	uptimeDowntimeLimit   = 50
	uptimeBarDays         = 90
)

type uptimeHourRow struct {
	Hour   string `json:"hour"`
	Checks int64  `json:"checks"`
	Up     int64  `json:"up"`
	Avg    *int64 `json:"response_avg_ms"`
	Max    *int64 `json:"response_max_ms"`
	sum    int64
	count  int64
	max    int64
}

type uptimeSocketInterval struct {
	State string  `json:"state"`
	From  string  `json:"from"`
	To    *string `json:"to"`
	code  string
}

type uptimeDowntime struct {
	Kind    string  `json:"kind"`
	Started string  `json:"started_at"`
	Ended   *string `json:"ended_at"`
	Seconds int64   `json:"seconds"`
}

type uptimeCheck struct {
	at     time.Time
	online bool
	ms     sql.NullInt64
}

func (a *App) serverUptime(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r, "view_media_servers"); !ok {
		return
	}
	id, ok := pathID(w, r, "server")
	if !ok {
		return
	}
	rangeName := r.URL.Query().Get("range")
	if rangeName == "" {
		rangeName = "24h"
	}
	span, ok := uptimeRanges[rangeName]
	if !ok {
		fail(w, 400, "INVALID_RANGE", "Choose 24h, 7d or 30d")
		return
	}
	body, err := a.readServerUptime(r.Context(), id, rangeName, span, time.Now().UTC())
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, body)
}

func (a *App) readServerUptime(ctx context.Context, id int64, rangeName string, span time.Duration, now time.Time) (map[string]any, error) {
	tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var kind string
	var monitored bool
	var status sql.NullBool
	var checked sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT s.service_type,(s.is_active=1 AND coalesce(p.enabled,0)=1),s.last_status,s.last_status_check
	 FROM media_servers s LEFT JOIN provider_settings p ON p.provider_id=s.service_type WHERE s.id=?`, id).Scan(&kind, &monitored, &status, &checked)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	_, live := moduleRules(kind).(liveConnector)
	barsFrom := now.Add(-uptimeBarDays * 24 * time.Hour)
	from := now.Add(-span)

	hours, err := readUptimeHourRows(ctx, tx, id, uptimeHourKey(barsFrom))
	if err != nil {
		return nil, err
	}
	socket := []uptimeSocketInterval{}
	if live {
		if socket, err = readUptimeSocket(ctx, tx, id, barsFrom); err != nil {
			return nil, err
		}
	}
	checks, err := readUptimeChecks(ctx, tx, id, from)
	if err != nil {
		return nil, err
	}
	var first sql.NullString
	if err := tx.QueryRowContext(ctx, "SELECT coalesce((SELECT min(hour) FROM server_uptime_hours WHERE server_id=?),(SELECT min(checked_at) FROM server_checks WHERE server_id=?))", id, id).Scan(&first); err != nil {
		return nil, err
	}

	// Summary over the range's hours.
	rangeHours := slices.DeleteFunc(slices.Clone(hours), func(h uptimeHourRow) bool { return h.Hour < uptimeHourKey(from) })
	var total, up, sum, count int64
	for _, h := range rangeHours {
		total, up, sum, count = total+h.Checks, up+h.Up, sum+h.sum, count+h.count
	}
	serverDowntimes := uptimeCheckRuns(checks, now)
	var downtimeSeconds int64
	for _, d := range serverDowntimes {
		downtimeSeconds += d.Seconds
	}
	downtimes := append([]uptimeDowntime{}, serverDowntimes...)
	var socketUptime *float64
	if live {
		connected, observed := uptimeSocketSeconds(socket, from, now)
		if observed > 0 {
			socketUptime = uptimePercent(connected, observed)
		}
		downtimes = append(downtimes, uptimeSocketDowntimes(socket, from, now)...)
	}
	slices.SortFunc(downtimes, func(x, y uptimeDowntime) int { return strings.Compare(y.Started, x.Started) })
	if len(downtimes) > uptimeDowntimeLimit {
		downtimes = downtimes[:uptimeDowntimeLimit]
	}

	var currentOnline, currentChecked, socketState any
	if status.Valid {
		currentOnline = status.Bool
	}
	if checked.Valid {
		currentChecked = checked.String
	}
	if len(socket) > 0 {
		socketState = socket[len(socket)-1].State
	}
	var firstValue any
	if first.Valid {
		firstValue = first.String
	}
	return map[string]any{
		"server_id": id, "generated_at": utcTimestamp(now), "range": rangeName, "monitored": monitored, "live_connection": live,
		"first_check_at": firstValue,
		"current":        map[string]any{"online": currentOnline, "checked_at": currentChecked, "socket_state": socketState},
		"hours":          hours,
		"socket":         socket,
		"points":         uptimePoints(rangeName, checks, rangeHours),
		"summary": map[string]any{"availability": uptimePercent(up, total), "response_avg_ms": uptimeAverage(sum, count), "downtimes": len(serverDowntimes),
			"downtime_seconds": downtimeSeconds, "socket_uptime": socketUptime},
		"downtimes": downtimes,
	}, nil
}

func uptimePercent(part, whole int64) *float64 {
	if whole <= 0 {
		return nil
	}
	value := math.Round(float64(part)*10000/float64(whole)) / 100
	return &value
}

func uptimeAverage(sum, count int64) *int64 {
	if count <= 0 {
		return nil
	}
	value := int64(math.Round(float64(sum) / float64(count)))
	return &value
}

func readUptimeHourRows(ctx context.Context, tx *sql.Tx, id int64, from string) ([]uptimeHourRow, error) {
	rows, err := tx.QueryContext(ctx, "SELECT hour,checks,up,response_count,response_sum,response_max FROM server_uptime_hours WHERE server_id=? AND hour>=? ORDER BY hour", id, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []uptimeHourRow{}
	for rows.Next() {
		var h uptimeHourRow
		if err := rows.Scan(&h.Hour, &h.Checks, &h.Up, &h.count, &h.sum, &h.max); err != nil {
			return nil, err
		}
		h.Avg = uptimeAverage(h.sum, h.count)
		if h.count > 0 {
			value := h.max
			h.Max = &value
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// readUptimeSocket returns the WebSocket's states from the window's start,
// beginning with the state it was already in, consecutive equal states merged.
func readUptimeSocket(ctx context.Context, tx *sql.Tx, id int64, from time.Time) ([]uptimeSocketInterval, error) {
	start := utcTimestamp(from)
	rows, err := tx.QueryContext(ctx, `SELECT at,state,coalesce(code,'') FROM (
	  SELECT at,state,code,rowid FROM (SELECT at,state,code,rowid FROM server_socket_events WHERE server_id=? AND at<? ORDER BY at DESC,rowid DESC LIMIT 1)
	  UNION ALL SELECT at,state,code,rowid FROM server_socket_events WHERE server_id=? AND at>=?) ORDER BY at,rowid`, id, start, id, start)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []uptimeSocketInterval{}
	for rows.Next() {
		var at, state, code string
		if err := rows.Scan(&at, &state, &code); err != nil {
			return nil, err
		}
		if at < start {
			at = start
		}
		if n := len(out); n > 0 {
			if out[n-1].State == state {
				continue
			}
			end := at
			out[n-1].To = &end
		}
		out = append(out, uptimeSocketInterval{State: state, From: at, code: code})
	}
	return out, rows.Err()
}

func readUptimeChecks(ctx context.Context, tx *sql.Tx, id int64, from time.Time) ([]uptimeCheck, error) {
	rows, err := tx.QueryContext(ctx, "SELECT checked_at,online,response_ms FROM server_checks WHERE server_id=? AND checked_at>=? ORDER BY checked_at", id, utcTimestamp(from))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []uptimeCheck
	for rows.Next() {
		var at string
		var c uptimeCheck
		if err := rows.Scan(&at, &c.online, &c.ms); err != nil {
			return nil, err
		}
		if c.at, err = time.Parse(time.RFC3339Nano, at); err != nil {
			continue
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// uptimeCheckRuns finds downtimes: runs of failed checks. A run ends at the
// next passed check, or after the last failed check when a gap follows (MUM
// wasn't checking); a run still failing at the latest check is ongoing.
func uptimeCheckRuns(checks []uptimeCheck, now time.Time) []uptimeDowntime {
	var out []uptimeDowntime
	var start, lastFailed time.Time
	open := false
	closeRun := func(end time.Time) {
		ended := utcTimestamp(end)
		out = append(out, uptimeDowntime{Kind: "server", Started: utcTimestamp(start), Ended: &ended, Seconds: int64(end.Sub(start).Seconds())})
		open = false
	}
	for i, c := range checks {
		gap := i > 0 && c.at.Sub(checks[i-1].at) > uptimeCheckGap
		if open && gap {
			closeRun(lastFailed.Add(uptimeCheckSpan))
		}
		switch {
		case !c.online && !open:
			start, lastFailed, open = c.at, c.at, true
		case !c.online:
			lastFailed = c.at
		case open:
			closeRun(c.at)
		}
	}
	if open {
		out = append(out, uptimeDowntime{Kind: "server", Started: utcTimestamp(start), Seconds: int64(now.Sub(start).Seconds())})
	}
	return out
}

// uptimeSocketSeconds is how long the WebSocket was connected, and how long
// it was observed (connected or disconnected), within [from, now].
func uptimeSocketSeconds(socket []uptimeSocketInterval, from, now time.Time) (connected, observed int64) {
	for _, s := range socket {
		start, end, ok := uptimeClip(s, from, now)
		if !ok || s.State == socketStopped {
			continue
		}
		seconds := int64(end.Sub(start).Seconds())
		observed += seconds
		if s.State == socketConnected {
			connected += seconds
		}
	}
	return connected, observed
}

func uptimeSocketDowntimes(socket []uptimeSocketInterval, from, now time.Time) []uptimeDowntime {
	var out []uptimeDowntime
	for _, s := range socket {
		start, end, ok := uptimeClip(s, from, now)
		if !ok || s.State != socketDisconnected || end.Sub(start) < uptimeShortDisconnect {
			continue
		}
		d := uptimeDowntime{Kind: "websocket", Started: utcTimestamp(start), Seconds: int64(end.Sub(start).Seconds())}
		if s.To != nil {
			ended := utcTimestamp(end)
			d.Ended = &ended
		}
		out = append(out, d)
	}
	return out
}

func uptimeClip(s uptimeSocketInterval, from, now time.Time) (time.Time, time.Time, bool) {
	start, err := time.Parse(time.RFC3339Nano, s.From)
	if err != nil {
		return start, start, false
	}
	end := now
	if s.To != nil {
		if end, err = time.Parse(time.RFC3339Nano, *s.To); err != nil {
			return start, start, false
		}
	}
	start, end = maxTime(start, from), minTime(end, now)
	return start, end, end.After(start)
}

func minTime(x, y time.Time) time.Time {
	if x.Before(y) {
		return x
	}
	return y
}

// uptimePoints are the chart's points: each check over 24 hours, hourly
// summaries over 7 days, six-hour summaries over 30 days.
func uptimePoints(rangeName string, checks []uptimeCheck, hours []uptimeHourRow) []map[string]any {
	out := []map[string]any{}
	switch rangeName {
	case "24h":
		for _, c := range checks {
			var ms any
			if c.ms.Valid {
				ms = c.ms.Int64
			}
			up := 0
			if c.online {
				up = 1
			}
			out = append(out, map[string]any{"at": utcTimestamp(c.at), "checks": 1, "up": up, "response_avg_ms": ms, "response_max_ms": ms})
		}
		return out
	case "7d":
		for _, h := range hours {
			out = append(out, map[string]any{"at": h.Hour, "checks": h.Checks, "up": h.Up, "response_avg_ms": h.Avg, "response_max_ms": h.Max})
		}
		return out
	}
	type bucket struct {
		at                     string
		checks, up, sum, count int64
		max                    int64
	}
	var buckets []bucket
	for _, h := range hours {
		at, err := time.Parse(time.RFC3339, h.Hour)
		if err != nil {
			continue
		}
		key := at.Truncate(6 * time.Hour).Format("2006-01-02T15:04:05Z")
		if n := len(buckets); n == 0 || buckets[n-1].at != key {
			buckets = append(buckets, bucket{at: key})
		}
		b := &buckets[len(buckets)-1]
		b.checks, b.up, b.sum, b.count, b.max = b.checks+h.Checks, b.up+h.Up, b.sum+h.sum, b.count+h.count, max(b.max, h.max)
	}
	for _, b := range buckets {
		var maxValue any
		if b.count > 0 {
			maxValue = b.max
		}
		out = append(out, map[string]any{"at": b.at, "checks": b.checks, "up": b.up, "response_avg_ms": uptimeAverage(b.sum, b.count), "response_max_ms": maxValue})
	}
	return out
}

// uptimeSummaryHours is how far back the dashboard's mini uptime bars go.
const uptimeSummaryHours = 24

// serversUptimeSummary returns every server's hourly checks for the last day,
// for the dashboard's mini uptime bars, in one read.
func (a *App) serversUptimeSummary(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r, "view_media_servers"); !ok {
		return
	}
	now := time.Now().UTC()
	rows, err := a.store.reader.QueryContext(r.Context(), "SELECT server_id,hour,checks,up FROM server_uptime_hours WHERE hour>=? ORDER BY server_id,hour",
		uptimeHourKey(now.Add(-uptimeSummaryHours*time.Hour)))
	if err != nil {
		domainError(w, err)
		return
	}
	defer rows.Close()
	type hour struct {
		Hour   string `json:"hour"`
		Checks int64  `json:"checks"`
		Up     int64  `json:"up"`
	}
	type server struct {
		ServerID int64  `json:"server_id"`
		Hours    []hour `json:"hours"`
	}
	servers := []*server{}
	for rows.Next() {
		var id int64
		var h hour
		if err := rows.Scan(&id, &h.Hour, &h.Checks, &h.Up); err != nil {
			domainError(w, err)
			return
		}
		if len(servers) == 0 || servers[len(servers)-1].ServerID != id {
			servers = append(servers, &server{ServerID: id})
		}
		servers[len(servers)-1].Hours = append(servers[len(servers)-1].Hours, h)
	}
	if err := rows.Err(); err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"generated_at": utcTimestamp(now), "hours": uptimeSummaryHours, "servers": servers})
}
