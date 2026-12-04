package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

type uptimeResponse struct {
	Monitored      bool    `json:"monitored"`
	LiveConnection bool    `json:"live_connection"`
	FirstCheckAt   *string `json:"first_check_at"`
	Current        struct {
		Online      *bool   `json:"online"`
		SocketState *string `json:"socket_state"`
	} `json:"current"`
	Hours []struct {
		Hour   string `json:"hour"`
		Checks int    `json:"checks"`
		Up     int    `json:"up"`
		Avg    *int64 `json:"response_avg_ms"`
	} `json:"hours"`
	Socket []struct {
		State string  `json:"state"`
		From  string  `json:"from"`
		To    *string `json:"to"`
	} `json:"socket"`
	Points  []map[string]any `json:"points"`
	Summary struct {
		Availability    *float64 `json:"availability"`
		ResponseAvg     *int64   `json:"response_avg_ms"`
		Downtimes       int      `json:"downtimes"`
		DowntimeSeconds int64    `json:"downtime_seconds"`
		SocketUptime    *float64 `json:"socket_uptime"`
	} `json:"summary"`
	Downtimes []struct {
		Kind    string  `json:"kind"`
		Started string  `json:"started_at"`
		Ended   *string `json:"ended_at"`
		Seconds int64   `json:"seconds"`
	} `json:"downtimes"`
}

func readUptime(t *testing.T, a *App, token string, server int64, query string) (int, uptimeResponse) {
	t.Helper()
	w := apiRequest(a, "GET", fmt.Sprintf("/api/servers/%d/uptime%s", server, query), token, nil, nil)
	var out struct {
		Data uptimeResponse `json:"data"`
	}
	if w.Code == 200 {
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
	}
	return w.Code, out.Data
}

// seedCheck stores one check and adds it to its hour, as the health check does.
func seedCheck(t *testing.T, s *Store, server int64, at time.Time, online bool, ms int64) {
	t.Helper()
	if err := s.write(t.Context(), func(tx *sql.Tx) error {
		return recordServerCheck(t.Context(), tx, server, at, online, &ms, checkSourceProbe)
	}); err != nil {
		t.Fatal(err)
	}
}

// The Uptime page's history: summary numbers, downtimes from runs of failed
// checks and WebSocket disconnections, chart points and hourly summaries.
func TestUptimeReportsHistory(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	upstream, _ := providerFixture(t, "jellyfin")
	server := createManagedServer(t, a, token, "jellyfin", upstream.URL)
	clearUptime(t, s)
	now := time.Now().UTC()
	start := now.Add(-60 * time.Minute)
	// 60 checks a minute apart: minutes 10, 11 and 12 offline.
	for i := range 60 {
		online := i < 10 || i > 12
		seedCheck(t, s, server, start.Add(time.Duration(i)*time.Minute), online, 100)
	}
	connected := now.Add(-50 * time.Minute)
	activityExec(t, s, "INSERT INTO server_socket_events(server_id,at,state) VALUES(?,?,'connected'),(?,?,'disconnected'),(?,?,'connected')", server,
		utcTimestamp(connected), server, utcTimestamp(connected.Add(10*time.Minute)), server, utcTimestamp(connected.Add(15*time.Minute)))

	code, got := readUptime(t, a, token, server, "?range=24h")
	if code != 200 {
		t.Fatal(code)
	}
	if !got.Monitored || !got.LiveConnection || got.FirstCheckAt == nil || got.Current.SocketState == nil || *got.Current.SocketState != "connected" {
		t.Fatalf("state %+v", got)
	}
	if got.Summary.Availability == nil || *got.Summary.Availability != 95 || got.Summary.ResponseAvg == nil || *got.Summary.ResponseAvg != 100 {
		t.Fatalf("summary %+v", got.Summary)
	}
	if got.Summary.Downtimes != 1 || got.Summary.DowntimeSeconds != 180 {
		t.Fatalf("server downtime %+v", got.Summary)
	}
	if got.Summary.SocketUptime == nil || *got.Summary.SocketUptime != 90 {
		t.Fatalf("socket uptime %+v", got.Summary.SocketUptime)
	}
	kinds := map[string]int64{}
	for _, d := range got.Downtimes {
		kinds[d.Kind] = d.Seconds
	}
	if kinds["server"] != 180 || kinds["websocket"] != 300 {
		t.Fatalf("downtimes %+v", got.Downtimes)
	}
	if len(got.Points) != 60 {
		t.Fatal("points", len(got.Points))
	}
	total := 0
	for i, h := range got.Hours {
		total += h.Checks
		if i > 0 && h.Hour <= got.Hours[i-1].Hour {
			t.Fatal("hours out of order")
		}
	}
	if total != 60 || len(got.Socket) != 3 || got.Socket[2].To != nil {
		t.Fatalf("hours %d socket %+v", total, got.Socket)
	}
	if code, got := readUptime(t, a, token, server, "?range=7d"); code != 200 || len(got.Points) != len(got.Hours) {
		t.Fatal("7d points", code, len(got.Points), len(got.Hours))
	}
}

// A gap with no checks (MUM not running) is no data, not downtime.
func TestUptimeGapIsNoData(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	upstream, _ := providerFixture(t, "jellyfin")
	server := createManagedServer(t, a, token, "jellyfin", upstream.URL)
	clearUptime(t, s)
	now := time.Now().UTC()
	seedCheck(t, s, server, now.Add(-4*time.Hour), true, 50)
	seedCheck(t, s, server, now.Add(-time.Hour), true, 50)
	_, got := readUptime(t, a, token, server, "")
	if got.Summary.Availability == nil || *got.Summary.Availability != 100 || got.Summary.Downtimes != 0 || len(got.Downtimes) != 0 {
		t.Fatalf("gap counted as downtime %+v", got.Summary)
	}
	// Two failed checks around a gap end the run at the last failed check.
	seedCheck(t, s, server, now.Add(-50*time.Minute), false, 0)
	seedCheck(t, s, server, now.Add(-20*time.Minute), true, 50)
	_, got = readUptime(t, a, token, server, "")
	if got.Summary.Downtimes != 1 || got.Summary.DowntimeSeconds != 60 {
		t.Fatalf("run across a gap %+v", got.Summary)
	}
}

// A turned-off server isn't checked; it reads as not monitored, never down.
func TestUptimeInactiveServerIsNotDown(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	upstream, _ := providerFixture(t, "kavita")
	server := createManagedServer(t, a, token, "kavita", upstream.URL)
	clearUptime(t, s)
	seedCheck(t, s, server, time.Now().Add(-2*time.Hour), true, 40)
	activityExec(t, s, "UPDATE media_servers SET is_active=0 WHERE id=?", server)
	code, got := readUptime(t, a, token, server, "?range=24h")
	if code != 200 || got.Monitored || got.LiveConnection || got.Summary.Downtimes != 0 || got.Summary.SocketUptime != nil {
		t.Fatalf("inactive server %d %+v", code, got)
	}
}

// Only administrators read uptime; unknown servers and ranges are refused.
func TestUptimeIsAdminOnly(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	owner, err := s.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	upstream, _ := providerFixture(t, "jellyfin")
	server := createManagedServer(t, a, token, "jellyfin", upstream.URL)
	member, err := s.CreateAccount(t.Context(), owner.UUID, "uptime-member", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	memberToken := issueOriginSession(t, s, member, sessionOrigin{Kind: "password"}).Access
	if code, _ := readUptime(t, a, memberToken, server, ""); code != 403 {
		t.Fatal("member read uptime", code)
	}
	if code, _ := readUptime(t, a, token, server+999, ""); code != 404 {
		t.Fatal("unknown server", code)
	}
	if code, _ := readUptime(t, a, token, server, "?range=1y"); code != 400 {
		t.Fatal("bad range", code)
	}
}

// The dashboard reads every server's hourly uptime for the last day in one
// request; older hours are left out. Administrators only.
func TestUptimeSummaryForDashboard(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	upstream, _ := providerFixture(t, "jellyfin")
	server := createManagedServer(t, a, token, "jellyfin", upstream.URL)
	clearUptime(t, s)
	now := time.Now().UTC()
	seedCheck(t, s, server, now.Add(-time.Hour), true, 10)
	seedCheck(t, s, server, now.Add(-time.Hour+time.Minute), false, 0)
	seedCheck(t, s, server, now.Add(-30*time.Hour), true, 10)
	w := apiRequest(a, "GET", "/api/servers/uptime-summary", token, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var out struct {
		Data struct {
			Servers []struct {
				ServerID int64 `json:"server_id"`
				Hours    []struct {
					Checks int `json:"checks"`
					Up     int `json:"up"`
				} `json:"hours"`
			} `json:"servers"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	checks, up := 0, 0
	for _, srv := range out.Data.Servers {
		if srv.ServerID != server {
			continue
		}
		for _, h := range srv.Hours {
			checks, up = checks+h.Checks, up+h.Up
		}
	}
	if checks != 2 || up != 1 {
		t.Fatal("last day's hours", checks, up, w.Body.String())
	}
	member, err := s.CreateAccount(t.Context(), mustOwner(t, s, token), "summary-member", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	if w := apiRequest(a, "GET", "/api/servers/uptime-summary", issueOriginSession(t, s, member, sessionOrigin{Kind: "password"}).Access, nil, nil); w.Code != 403 {
		t.Fatal("member read the summary", w.Code)
	}
}

func mustOwner(t *testing.T, s *Store, token string) string {
	t.Helper()
	owner, err := s.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	return owner.UUID
}
