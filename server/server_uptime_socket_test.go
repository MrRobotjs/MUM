package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

type socketEvent struct{ at, state, code string }

func readSocketEvents(t *testing.T, s *Store, server int64) []socketEvent {
	t.Helper()
	rows, err := s.reader.Query("SELECT at,state,coalesce(code,'') FROM server_socket_events WHERE server_id=? ORDER BY at,rowid", server)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []socketEvent
	for rows.Next() {
		var e socketEvent
		if err := rows.Scan(&e.at, &e.state, &e.code); err != nil {
			t.Fatal(err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func socketStates(events []socketEvent) []string {
	out := make([]string, 0, len(events))
	for _, e := range events {
		out = append(out, e.state+":"+e.code)
	}
	return out
}

func stopSocketWorker(t *testing.T, cancel context.CancelFunc, w *providerSocketWorker) {
	t.Helper()
	cancel()
	select {
	case <-w.done:
	case <-time.After(3 * time.Second):
		t.Fatal("worker did not stop")
	}
}

// The WebSocket's connects, drops and the worker stopping are kept as events,
// so its uptime is measured from them.
func TestSocketEventsFollowConnection(t *testing.T) {
	a, s := testApp(t)
	server := seedServer(t, s)
	drop := make(chan struct{})
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		var start any
		if wsjson.Read(r.Context(), c, &start) != nil {
			return
		}
		select {
		case <-drop:
		case <-r.Context().Done():
		}
	}))
	defer fixture.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	w := &providerSocketWorker{done: make(chan struct{}), state: "connecting"}
	go a.runProviderSocket(ctx, w, ManagedServer{ID: server, Type: "jellyfin", URL: fixture.URL, apiKey: "fixture-secret"})
	waitProviderSocket(t, func() bool {
		return countRows(t, s, "SELECT count(*) FROM server_socket_events WHERE server_id=? AND state='connected'", server) == 1
	})
	close(drop)
	waitProviderSocket(t, func() bool {
		return countRows(t, s, "SELECT count(*) FROM server_socket_events WHERE server_id=? AND state='disconnected' AND code='TRANSPORT_FAILED'", server) == 1
	})
	stopSocketWorker(t, cancel, w)
	got := socketStates(readSocketEvents(t, s, server))
	if len(got) < 4 || got[0] != "disconnected:STARTING" || got[1] != "connected:" || got[2] != "disconnected:TRANSPORT_FAILED" || got[len(got)-1] != "stopped:" {
		t.Fatal("events", got)
	}
}

// A connection left open by a crash is closed at the last moment MUM is known
// to have been running, so the time it was off is not counted as connected.
func TestSocketEventsCloseDanglingConnection(t *testing.T) {
	a, s := testApp(t)
	server := seedServer(t, s)
	connectedAt := time.Now().Add(-10 * time.Minute).UTC()
	lastCheck := connectedAt.Add(2 * time.Minute)
	activityExec(t, s, "INSERT INTO server_socket_events(server_id,at,state) VALUES(?,?,'connected')", server, utcTimestamp(connectedAt))
	activityExec(t, s, "INSERT INTO server_checks(server_id,checked_at,online,response_ms,source) VALUES(?,?,1,5,'check')", server, utcTimestamp(lastCheck))
	refused := httptest.NewServer(http.NotFoundHandler())
	defer refused.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	w := &providerSocketWorker{done: make(chan struct{}), state: "connecting"}
	go a.runProviderSocket(ctx, w, ManagedServer{ID: server, Type: "jellyfin", URL: refused.URL, apiKey: "fixture-secret"})
	waitProviderSocket(t, func() bool {
		return countRows(t, s, "SELECT count(*) FROM server_socket_events WHERE server_id=? AND code='STARTING'", server) == 1
	})
	stopSocketWorker(t, cancel, w)
	events := readSocketEvents(t, s, server)
	if len(events) < 3 || events[1].state != "stopped" || events[1].at != utcTimestamp(lastCheck) || events[2].code != "STARTING" {
		t.Fatal("dangling connection not closed at the last check", socketStates(events), events)
	}
}
