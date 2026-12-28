package main

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
)

// testDevice reads messages the way a browser does.
type testDevice struct {
	key          *ecdh.PrivateKey
	secret       []byte
	public, auth string
}

func newTestDevice(t *testing.T) *testDevice {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	secret := make([]byte, 16)
	rand.Read(secret)
	encode := base64.RawURLEncoding.EncodeToString
	return &testDevice{key, secret, encode(key.PublicKey().Bytes()), encode(secret)}
}

func (d *testDevice) open(t *testing.T, body []byte) deviceMessage {
	t.Helper()
	salt, sender, sealed := body[:16], body[21:86], body[86:]
	public, err := ecdh.P256().NewPublicKey(sender)
	if err != nil {
		t.Fatal(err)
	}
	shared, _ := d.key.ECDH(public)
	ikm, _ := hkdf.Key(sha256.New, shared, d.secret, "WebPush: info\x00"+string(d.key.PublicKey().Bytes())+string(sender), 32)
	key, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, nonce, sealed, nil)
	if err != nil {
		t.Fatal("this device can't read the message", err)
	}
	var m deviceMessage
	if err := json.Unmarshal(bytes.TrimSuffix(plain, []byte{2}), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// testPush stands in for the browser makers' push services.
type testPush struct {
	mu     sync.Mutex
	bodies [][]byte
	answer int
}

func newTestPush(a *App) *testPush {
	p := &testPush{answer: http.StatusCreated}
	a.pushHTTP = &http.Client{Transport: p}
	return p
}

func (p *testPush) RoundTrip(r *http.Request) (*http.Response, error) {
	body, _ := io.ReadAll(r.Body)
	p.mu.Lock()
	defer p.mu.Unlock()
	if r.Header.Get("TTL") == "" || r.Header.Get("Content-Encoding") != "aes128gcm" || !strings.HasPrefix(r.Header.Get("Authorization"), "vapid t=") {
		return &http.Response{StatusCode: 400, Body: http.NoBody}, nil
	}
	p.bodies = append(p.bodies, body)
	return &http.Response{StatusCode: p.answer, Body: http.NoBody}, nil
}

func (p *testPush) take() [][]byte {
	p.mu.Lock()
	defer p.mu.Unlock()
	sent := p.bodies
	p.bodies = nil
	return sent
}

func sendAll(t *testing.T, a *App) {
	t.Helper()
	for range 20 {
		more, err := a.runDeviceNotifications(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if !more {
			return
		}
	}
	t.Fatal("the queue never empties")
}

func TestNoticesReachTheDevicesThatWantThem(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	push := newTestPush(a)
	newTMDBFixture(t, a)
	member, memberUUID := requestMember(t, a, s, owner, "member", "request_movies")
	reviewer, reviewerUUID := requestMember(t, a, s, owner, "reviewer", "review_requests")
	phone, desk := addDevice(t, a, member, "member"), addDevice(t, a, reviewer, "reviewer")

	if w := request(a, member, movieRequest); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	sendAll(t, a)
	sent := push.take()
	if len(sent) != 1 {
		t.Fatal("a new request is for the reviewer's device only", len(sent))
	}
	if got := desk.open(t, sent[0]); got.Title != "New request" || got.URL != "/requests" || !strings.Contains(got.Body, "The Matrix") {
		t.Fatal(got)
	}

	notify := func(kind string) {
		if err := s.write(t.Context(), func(tx *sql.Tx) error { return notifyRequesters(t.Context(), tx, 1, kind) }); err != nil {
			t.Fatal(err)
		}
	}
	// Approved is off for devices unless asked for.
	notify(noticeRequestApproved)
	sendAll(t, a)
	if sent := push.take(); len(sent) != 0 {
		t.Fatal("an unwanted topic was sent", len(sent))
	}
	// A topic hidden from the bell still reaches the phone, without details.
	if code := choose(a, member, "request_available", false, true); code != 200 {
		t.Fatal(code)
	}
	if w := apiRequest(a, "PUT", "/api/account/notification-settings", member, map[string]any{"hide_details": true}, nil); w.Code != 200 || responseData(t, w)["hide_details"] != true {
		t.Fatal(w.Code, w.Body.String())
	}
	notify(noticeRequestAvailable)
	sendAll(t, a)
	sent = push.take()
	if len(sent) != 1 {
		t.Fatal(len(sent))
	}
	if got := phone.open(t, sent[0]); got.Title != "MUM" || strings.Contains(got.Body, "Matrix") || got.URL != "/discover/movie/603" {
		t.Fatal(got)
	}
	if len(notices(t, a, member, noticeRequestAvailable)) != 0 {
		t.Fatal("the bell lists a hidden topic")
	}

	// Losing access or the role stops what is waiting.
	pend := func() {
		if err := s.write(t.Context(), func(tx *sql.Tx) error { return notifyAdministrators(t.Context(), tx, 1, noticeRequestFailed) }); err != nil {
			t.Fatal(err)
		}
		if _, err := a.queueDeviceNotices(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	pend()
	activityExec(t, s, "DELETE FROM admin_privileges WHERE user_uuid=?", reviewerUUID)
	sendAll(t, a)
	if sent := push.take(); len(sent) != 0 {
		t.Fatal("a former reviewer was told")
	}
	activityExec(t, s, "DELETE FROM admin_notifications")
	notify(noticeRequestAvailable)
	activityExec(t, s, "UPDATE user_accounts SET is_active=0 WHERE uuid=?", memberUUID)
	sendAll(t, a)
	if sent := push.take(); len(sent) != 0 {
		t.Fatal("a deactivated account was told")
	}
}

func TestDeviceDeliveryOutcomes(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	push := newTestPush(a)
	server := seedServer(t, s)
	status := func(online bool) {
		if err := s.write(t.Context(), func(tx *sql.Tx) error { return queueServerNotice(t.Context(), tx, server, online) }); err != nil {
			t.Fatal(err)
		}
	}
	// Nothing is noted while nobody has a device.
	status(false)
	if countRows(t, s, "SELECT count(*) FROM device_notices") != 0 {
		t.Fatal("notices queue up without devices")
	}
	d := addDevice(t, a, owner, "phone")

	push.answer = http.StatusServiceUnavailable
	status(false)
	sendAll(t, a)
	push.take()
	if countRows(t, s, "SELECT count(*) FROM device_deliveries WHERE attempts=1") != 1 {
		t.Fatal("a message the service couldn't take isn't tried again")
	}
	// It came back before the next attempt: only that is news.
	push.answer = http.StatusCreated
	status(true)
	activityExec(t, s, "UPDATE device_deliveries SET next_attempt_at='2020-01-01T00:00:00Z'")
	sendAll(t, a)
	sent := push.take()
	if len(sent) != 1 || d.open(t, sent[0]).Title != "Server back up" {
		t.Fatal(len(sent))
	}
	if countRows(t, s, "SELECT count(*) FROM device_deliveries") != 0 {
		t.Fatal("the queue isn't empty")
	}
	// A push service that doesn't know the new address yet will soon.
	push.answer = http.StatusGone
	status(false)
	sendAll(t, a)
	if countRows(t, s, "SELECT count(*) FROM device_deliveries WHERE attempts=1") != 1 || countRows(t, s, "SELECT count(*) FROM notification_devices") != 1 {
		t.Fatal("a new device was dropped")
	}
	// Later the same answer means the device turned notifications off.
	activityExec(t, s, "UPDATE notification_devices SET created_at='2026-01-01T00:00:00Z'")
	activityExec(t, s, "UPDATE device_deliveries SET next_attempt_at='2020-01-01T00:00:00Z'")
	sendAll(t, a)
	if countRows(t, s, "SELECT count(*) FROM notification_devices") != 0 {
		t.Fatal("a device that is gone is kept")
	}
	if countRows(t, s, "SELECT count(*) FROM removed_notification_devices") != 1 {
		t.Fatal("opening MUM there would add it again")
	}
}
