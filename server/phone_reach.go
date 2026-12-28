package main

import (
	"net/http"
	"sync"
	"time"
)

// Test with your phone: Network settings shows a QR code, and the page it
// opens tells MUM that a phone got there. Nothing outside MUM is asked.

const (
	phoneReachLifetime = 10 * time.Minute
	phoneReachLimit    = 32
)

type phoneReachTest struct{ started, reached time.Time }

type phoneReachTests struct {
	mu    sync.Mutex
	tests map[string]phoneReachTest
}

func (t *phoneReachTests) start(now time.Time) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	oldest := ""
	for id, test := range t.tests {
		if now.Sub(test.started) > phoneReachLifetime {
			delete(t.tests, id)
		} else if oldest == "" || test.started.Before(t.tests[oldest].started) {
			oldest = id
		}
	}
	if len(t.tests) >= phoneReachLimit {
		delete(t.tests, oldest)
	}
	if t.tests == nil {
		t.tests = map[string]phoneReachTest{}
	}
	id := newUUID()
	t.tests[id] = phoneReachTest{started: now}
	return id
}

// read finds a test that hasn't run out; reached marks it as opened first.
func (t *phoneReachTests) read(id string, now time.Time, reached bool) (phoneReachTest, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	test, ok := t.tests[id]
	if !ok || now.Sub(test.started) > phoneReachLifetime {
		return phoneReachTest{}, false
	}
	if reached {
		test.reached = now
		t.tests[id] = test
	}
	return test, true
}

func (a *App) startPhoneReach(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r, "system_settings"); !ok {
		return
	}
	now := time.Now()
	respond(w, 201, map[string]any{"id": a.phoneReach.start(now), "public_address": a.publicAddress(r.Context()), "expires_at": utcTimestamp(now.Add(phoneReachLifetime))})
}

func (a *App) phoneReachResult(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r, "system_settings"); !ok {
		return
	}
	test, ok := a.phoneReach.read(r.PathValue("test"), time.Now(), false)
	if !ok {
		fail(w, 404, "TEST_ENDED", "This test has run out. Start a new one.")
		return
	}
	var reached any
	if !test.reached.IsZero() {
		reached = utcTimestamp(test.reached)
	}
	respond(w, 200, map[string]any{"reached_at": reached})
}

// phoneReached is called by the page the QR code opens; no sign-in is needed.
func (a *App) phoneReached(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.phoneReach.read(r.PathValue("test"), time.Now(), true); !ok {
		fail(w, 404, "TEST_ENDED", "This test has run out. Start a new one.")
		return
	}
	respond(w, 200, map[string]bool{"success": true})
}
