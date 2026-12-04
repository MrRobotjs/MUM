package main

import (
	"database/sql"
	"testing"
	"time"
)

type uptimeHour struct {
	checks, up, responses, sum int64
}

func readUptimeHours(t *testing.T, s *Store, id int64) uptimeHour {
	t.Helper()
	var h uptimeHour
	if err := s.reader.QueryRow("SELECT coalesce(sum(checks),0),coalesce(sum(up),0),coalesce(sum(response_count),0),coalesce(sum(response_sum),0) FROM server_uptime_hours WHERE server_id=?", id).Scan(&h.checks, &h.up, &h.responses, &h.sum); err != nil {
		t.Fatal(err)
	}
	return h
}

func clearUptime(t *testing.T, s *Store) {
	t.Helper()
	activityExec(t, s, "DELETE FROM server_checks")
	activityExec(t, s, "DELETE FROM server_uptime_hours")
	activityExec(t, s, "DELETE FROM server_socket_events")
}

// Each health check is kept with its result and how long it took, and is
// added to the hour's summary; an offline check has no response time.
func TestHealthCheckRecordsCheckAndHour(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	upstream, mode := providerFixture(t, "jellyfin")
	id := createManagedServer(t, a, token, "jellyfin", upstream.URL)
	clearUptime(t, s)

	if written, _, err := a.checkServerHealth(t.Context(), id); err != nil || !written {
		t.Fatal("online check", written, err)
	}
	var online int
	var source string
	var ms sql.NullInt64
	if err := s.reader.QueryRow("SELECT online,source,response_ms FROM server_checks WHERE server_id=?", id).Scan(&online, &source, &ms); err != nil {
		t.Fatal(err)
	}
	if online != 1 || source != "check" || !ms.Valid || ms.Int64 < 0 {
		t.Fatal("online check row", online, source, ms)
	}
	if h := readUptimeHours(t, s, id); h.checks != 1 || h.up != 1 || h.responses != 1 {
		t.Fatalf("hour after online check %+v", h)
	}

	mode.Store(4)
	if written, _, err := a.checkServerHealth(t.Context(), id); err != nil || !written {
		t.Fatal("offline check", written, err)
	}
	if n := countRows(t, s, "SELECT count(*) FROM server_checks WHERE server_id=? AND online=0 AND response_ms IS NULL", id); n != 1 {
		t.Fatal("offline check rows", n)
	}
	if h := readUptimeHours(t, s, id); h.checks != 2 || h.up != 1 || h.responses != 1 {
		t.Fatalf("hour after offline check %+v", h)
	}
}

// Activity reads can come every few seconds; they stand in for at most one
// check per server per minute, with no response time.
func TestActivityReadsRecordOneCheckPerMinute(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	upstream, _ := providerFixture(t, "jellyfin")
	id := createManagedServer(t, a, token, "jellyfin", upstream.URL)
	clearUptime(t, s)
	activityExec(t, s, "UPDATE media_servers SET last_status=0,last_status_check=NULL WHERE id=?", id)

	for range 5 {
		if _, err := a.markServerReachable(t.Context(), id); err != nil {
			t.Fatal(err)
		}
		// Make the stored check old enough to be saved again: only the
		// per-minute rule should hold the rows back.
		activityExec(t, s, "UPDATE media_servers SET last_status_check=? WHERE id=?", utcTimestamp(time.Now().Add(-time.Minute)), id)
	}
	if n := countRows(t, s, "SELECT count(*) FROM server_checks WHERE server_id=? AND source='activity' AND online=1 AND response_ms IS NULL", id); n != 1 {
		t.Fatal("activity rows", n)
	}
	if h := readUptimeHours(t, s, id); h.checks != 1 || h.up != 1 || h.responses != 0 {
		t.Fatalf("hour after activity reads %+v", h)
	}
}

// Deleting a server deletes its uptime history.
func TestUptimeRowsFollowServerDeletion(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	upstream, _ := providerFixture(t, "jellyfin")
	id := createManagedServer(t, a, token, "jellyfin", upstream.URL)
	now := utcTimestamp(time.Now())
	activityExec(t, s, "INSERT INTO server_checks(server_id,checked_at,online,response_ms,source) VALUES(?,?,1,5,'check')", id, now)
	activityExec(t, s, "INSERT INTO server_uptime_hours(server_id,hour,checks,up) VALUES(?,?,1,1)", id, uptimeHourKey(time.Now()))
	activityExec(t, s, "INSERT INTO server_socket_events(server_id,at,state) VALUES(?,?,'connected')", id, now)
	activityExec(t, s, "DELETE FROM media_servers WHERE id=?", id)
	for _, table := range []string{"server_checks", "server_uptime_hours", "server_socket_events"} {
		if n := countRows(t, s, "SELECT count(*) FROM "+table+" WHERE server_id=?", id); n != 0 {
			t.Fatal(table, "kept", n)
		}
	}
}

// Pruning keeps checks for 30 days and hourly summaries and WebSocket events
// for 90 days.
func TestPruneUptimeKeepsRetention(t *testing.T) {
	a, s := testApp(t)
	server := seedServer(t, s)
	now := time.Now().UTC()
	day := 24 * time.Hour
	for _, age := range []time.Duration{31 * day, 29 * day} {
		activityExec(t, s, "INSERT INTO server_checks(server_id,checked_at,online,source) VALUES(?,?,1,'check')", server, utcTimestamp(now.Add(-age)))
	}
	for _, age := range []time.Duration{91 * day, 89 * day} {
		activityExec(t, s, "INSERT INTO server_uptime_hours(server_id,hour,checks,up) VALUES(?,?,1,1)", server, uptimeHourKey(now.Add(-age)))
		activityExec(t, s, "INSERT INTO server_socket_events(server_id,at,state) VALUES(?,?,'connected')", server, utcTimestamp(now.Add(-age)))
	}
	if err := a.pruneUptime(t.Context(), now); err != nil {
		t.Fatal(err)
	}
	for table, want := range map[string]int{"server_checks": 1, "server_uptime_hours": 1, "server_socket_events": 1} {
		if n := countRows(t, s, "SELECT count(*) FROM "+table+" WHERE server_id=?", server); n != want {
			t.Fatal(table, n)
		}
	}
	if n := countRows(t, s, "SELECT count(*) FROM server_checks WHERE checked_at<?", utcTimestamp(now.Add(-30*day))); n != 0 {
		t.Fatal("old check kept", n)
	}
}

// A server whose activity reads keep it marked online still gets its timed
// check each minute, so its response time is recorded.
func TestActivityReadServerStillGetsTimedChecks(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	upstream, _ := providerFixture(t, "jellyfin")
	id := createManagedServer(t, a, token, "jellyfin", upstream.URL)
	clearUptime(t, s)
	activityExec(t, s, "UPDATE media_servers SET last_status=1,last_status_check=? WHERE id=?", utcTimestamp(time.Now()), id)
	if checked, err := a.sweepServerHealth(t.Context()); err != nil || checked != 1 {
		t.Fatal("sweep", checked, err)
	}
	if n := countRows(t, s, "SELECT count(*) FROM server_checks WHERE server_id=? AND source='check' AND response_ms IS NOT NULL", id); n != 1 {
		t.Fatal("timed checks", n)
	}
}
