package main

import (
	"database/sql"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Browser IDs are random per invite and never serve as sign-up credentials.
func inviteVisitorHash(id int64, visitor string) string {
	if !uuidPattern.MatchString(visitor) {
		return ""
	}
	return tokenHash("invite-view:" + strconv.FormatInt(id, 10) + ":" + visitor)
}

func (a *App) recordInviteView(w http.ResponseWriter, r *http.Request) {
	ip, _ := remoteIP(r.RemoteAddr)
	if !a.inviteViewLimits.allow(tokenHash(ip.String()), time.Now()) {
		w.Header().Set("Retry-After", "60")
		fail(w, 429, "INVITATION_RATE_LIMIT", "Too many invitation views. Try again in a minute.")
		return
	}
	var input struct {
		Visitor string `json:"visitor_id"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if !uuidPattern.MatchString(input.Visitor) {
		fail(w, 400, "INVALID_VISITOR", "Provide a random visitor ID for this invite.")
		return
	}
	ua := strings.ToLower(r.UserAgent())
	for _, marker := range []string{"bot", "crawler", "spider", "preview", "unfurl", "facebookexternalhit", "slurp"} {
		if strings.Contains(ua, marker) {
			respond(w, 200, map[string]bool{"recorded": false})
			return
		}
	}
	ctx := r.Context()
	key := tokenHash(r.PathValue("token"))
	var id int64
	if err := a.store.reader.QueryRowContext(ctx, "SELECT id FROM invites WHERE token=?", key).Scan(&id); err != nil {
		domainError(w, err)
		return
	}
	visitor := inviteVisitorHash(id, input.Visitor)
	// A view never reserves a place. Recheck the link in the same statement as the count.
	err := a.store.write(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `INSERT INTO invite_views(invite_id,quarter,visitor_hash,views)
 SELECT i.id,?,?,1 FROM invites i WHERE i.id=? AND i.token=? AND i.is_active=1 AND i.archived_at IS NULL
 AND (i.expires_at IS NULL OR julianday(i.expires_at)>julianday('now'))
 AND (i.max_uses IS NULL OR i.current_uses+(SELECT count(*) FROM provisioning_jobs j WHERE j.invite_id=i.id AND j.reservation_held=1)<i.max_uses)
 ON CONFLICT(invite_id,quarter,visitor_hash) DO UPDATE SET views=views+1`, time.Now().Truncate(15*time.Minute).Unix(), visitor, id, key)
		if err != nil {
			return err
		}
		if n, _ := result.RowsAffected(); n == 0 {
			return ErrConflict
		}
		return nil
	})
	if errors.Is(err, ErrConflict) {
		fail(w, 410, "INVITATION_UNAVAILABLE", "Invitation is expired, revoked or fully reserved")
		return
	}
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]bool{"recorded": true})
}

type inviteTrafficPoint struct {
	Start     string `json:"period_start"`
	Views     int    `json:"page_views"`
	Visitors  int    `json:"unique_visitors"`
	Started   int    `json:"sign_ups_started"`
	Completed int    `json:"sign_ups_completed"`
}

type inviteTrafficReport struct {
	Interval  string               `json:"traffic_interval"`
	Visitors  int                  `json:"unique_visitors"`
	Returning int                  `json:"returning_visitors"`
	Converted int                  `json:"converted_visitors"`
	Points    []inviteTrafficPoint `json:"traffic"`
}

// Use elapsed hours across clock changes and local calendar boundaries for longer ranges.
func invitePeriods(period string, now, created time.Time, zone *time.Location) (string, []int64) {
	today := zoneToday(now, zone)
	var starts []int64
	if period == "24h" {
		local := now.In(zone)
		hour := now.Add(-time.Duration(local.Minute()) * time.Minute).Truncate(time.Minute)
		for i := 23; i >= 0; i-- {
			starts = append(starts, hour.Add(-time.Duration(i)*time.Hour).Unix())
		}
		return "hour", starts
	}
	day := today.AddDate(0, 0, -6)
	if period == "30d" {
		day = today.AddDate(0, 0, -29)
	}
	if period == "all" {
		day = zoneToday(created, zone)
		if day.After(today) {
			day = today
		}
		if day.Before(today.AddDate(0, 0, -30)) {
			day = day.AddDate(0, 0, 1-day.Day())
			for !day.After(today) {
				starts = append(starts, zoneMidnight(day, zone).Unix())
				day = day.AddDate(0, 1, 0)
			}
			return "month", starts
		}
	}
	for !day.After(today) {
		starts = append(starts, zoneMidnight(day, zone).Unix())
		day = day.AddDate(0, 0, 1)
	}
	return "day", starts
}

func (a *App) inviteTraffic(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r, "view_invites"); !ok {
		return
	}
	id, ok := pathID(w, r, "invitation")
	if !ok {
		return
	}
	q := r.URL.Query()
	period := q.Get("period")
	if period == "" {
		period = "7d"
	}
	zone := time.UTC
	var err error
	if q.Get("tz") != "" {
		zone, err = loadViewerZone(q.Get("tz"))
	}
	if err != nil || (period != "24h" && period != "7d" && period != "30d" && period != "all") {
		fail(w, 400, "INVALID_TRAFFIC_PERIOD", "Choose a traffic period and a valid time zone.")
		return
	}
	ctx := r.Context()
	tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	var raw string
	if err = tx.QueryRowContext(ctx, "SELECT created_at FROM invites WHERE id=? AND (archived_at IS NULL OR ?)", id, includeArchivedInvitations(r)).Scan(&raw); err != nil {
		domainError(w, err)
		return
	}
	created, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		domainError(w, err)
		return
	}
	interval, starts := invitePeriods(period, time.Now(), created, zone)
	report := inviteTrafficReport{Interval: interval, Points: make([]inviteTrafficPoint, len(starts))}
	for i, start := range starts {
		report.Points[i].Start = time.Unix(start, 0).UTC().Format(time.RFC3339)
	}
	// Order by browser then time so repeat views can be counted once per bucket
	// and once overall, without keeping a set of every visitor in memory.
	rows, err := tx.QueryContext(ctx, `SELECT visitor_hash,quarter,views,0 FROM invite_views WHERE invite_id=? AND quarter>=?
 UNION ALL SELECT coalesce(invite_visitor_hash,''),unixepoch(created_at),0,status='completed' FROM provisioning_jobs WHERE invite_id=? AND request_hash IS NOT NULL AND created_at>=?
 ORDER BY 1,2`, id, starts[0], id, utcTimestamp(time.Unix(starts[0], 0)))
	if err != nil {
		domainError(w, err)
		return
	}
	defer rows.Close()
	var previous string
	lastView := -1
	converted, counted := false, false
	var firstView int64
	returned := false
	for rows.Next() {
		var visitor string
		var at int64
		var views, complete int
		if err = rows.Scan(&visitor, &at, &views, &complete); err != nil {
			domainError(w, err)
			return
		}
		if visitor != previous {
			lastView = -1
			returned = false
			converted = false
			counted = false
			previous = visitor
		}
		index := sort.Search(len(starts), func(i int) bool { return starts[i] > at }) - 1
		if index < 0 {
			continue
		}
		point := &report.Points[index]
		if views > 0 {
			point.Views += views
			if lastView != index {
				point.Visitors++
			}
			if lastView < 0 {
				report.Visitors++
				firstView = at
			} else if !returned && at-firstView >= 1800 {
				report.Returning++
				returned = true
			}
			lastView = index
		} else {
			point.Started++
			point.Completed += complete
			if complete == 1 {
				converted = true
			}
		}
		if converted && !counted && lastView >= 0 {
			report.Converted++
			counted = true
		}
	}
	if err = rows.Err(); err == nil {
		err = tx.Commit()
	}
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, report)
}
