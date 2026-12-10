package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	webhookID    = "123456789012345678"
	webhookToken = "Fixture_webhook-token_0123456789abcdefABCDEF"
	webhookURL   = "https://discord.com/api/webhooks/" + webhookID + "/" + webhookToken
)

// webhookFixture stands in for Discord's webhook endpoint. status is what it
// answers next; every message it receives is kept.
type webhookFixture struct {
	mu       sync.Mutex
	status   int
	retry    string
	messages []map[string]any
	paths    []string
}

func newWebhookFixture(t *testing.T, a *App) *webhookFixture {
	t.Helper()
	f := &webhookFixture{status: 204}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		body, _ := io.ReadAll(r.Body)
		var message map[string]any
		if r.Method != http.MethodPost || json.Unmarshal(body, &message) != nil {
			t.Error("unexpected webhook request", r.Method, r.URL.Path)
		}
		f.messages = append(f.messages, message)
		f.paths = append(f.paths, r.URL.Path)
		if f.retry != "" {
			w.Header().Set("Retry-After", f.retry)
		}
		w.WriteHeader(f.status)
	}))
	t.Cleanup(server.Close)
	a.DiscordAPI = server.URL
	testGate.Lock()
	testGate.last = time.Time{}
	testGate.Unlock()
	return f
}

func (f *webhookFixture) received() []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]map[string]any(nil), f.messages...)
}

func (f *webhookFixture) answer(status int, retry string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status, f.retry = status, retry
}

func agentSettings(t *testing.T, a *App, token string) map[string]any {
	t.Helper()
	w := apiRequest(a, "GET", "/api/settings/notifications", token, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), webhookToken) {
		t.Fatal("the webhook token was returned", w.Body.String())
	}
	return responseData(t, w)["discord"].(map[string]any)
}

func saveAgent(a *App, token string, body map[string]any) *httptest.ResponseRecorder {
	return apiRequest(a, "PUT", "/api/settings/notifications/discord", token, body, nil)
}

func runDelivery(t *testing.T, a *App) bool {
	t.Helper()
	ran, err := a.runDueDelivery(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return ran
}

func lastDelivery(t *testing.T, s *Store) string {
	t.Helper()
	var code string
	if err := s.reader.QueryRow("SELECT coalesce(last_delivery_code,'') FROM discord_notifications").Scan(&code); err != nil {
		t.Fatal(err)
	}
	return code
}

func TestDiscordChannelPostsChosenRequestNotices(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	f := newWebhookFixture(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies")

	agent := agentSettings(t, a, owner)
	if agent["enabled"] != false || agent["has_webhook"] != false || agent["revision"] != float64(1) {
		t.Fatal(agent)
	}
	for _, token := range []string{member} {
		if w := apiRequest(a, "GET", "/api/settings/notifications", token, nil, nil); w.Code != 403 {
			t.Fatal("a member read the notification settings", w.Code)
		}
		if w := saveAgent(a, token, map[string]any{"revision": 1, "enabled": true, "webhook_url": webhookURL, "username": "", "events": []string{}}); w.Code != 403 {
			t.Fatal("a member changed the notification settings", w.Code)
		}
	}
	for name, body := range map[string]map[string]any{
		"no webhook":       {"revision": 1, "enabled": true, "webhook_url": "", "username": "", "events": []string{}},
		"other host":       {"revision": 1, "enabled": true, "webhook_url": "https://example.com/api/webhooks/" + webhookID + "/" + webhookToken, "username": "", "events": []string{}},
		"plain http":       {"revision": 1, "enabled": true, "webhook_url": "http://discord.com/api/webhooks/" + webhookID + "/" + webhookToken, "username": "", "events": []string{}},
		"unknown event":    {"revision": 1, "enabled": true, "webhook_url": webhookURL, "username": "", "events": []string{"ACCOUNT_DELETED"}},
		"reserved name":    {"revision": 1, "enabled": true, "webhook_url": webhookURL, "username": "Discord bot", "events": []string{}},
		"missing revision": {"enabled": true, "webhook_url": webhookURL, "username": "", "events": []string{}},
	} {
		if w := saveAgent(a, owner, body); w.Code != 400 {
			t.Fatal(name, "accepted", w.Code, w.Body.String())
		}
	}
	if w := saveAgent(a, owner, map[string]any{"revision": 1, "enabled": true, "webhook_url": webhookURL, "username": "MUM Requests",
		"events": []string{noticeRequestDeclined, noticeRequestPending, noticeRequestPending}}); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	agent = agentSettings(t, a, owner)
	if agent["enabled"] != true || agent["has_webhook"] != true || agent["username"] != "MUM Requests" || agent["revision"] != float64(2) {
		t.Fatal(agent)
	}
	if events := agent["events"].([]any); len(events) != 2 || events[0] != noticeRequestPending || events[1] != noticeRequestDeclined {
		t.Fatal("events not kept in order without repeats", events)
	}
	if w := saveAgent(a, owner, map[string]any{"revision": 1, "enabled": false, "webhook_url": "", "username": "", "events": []string{}}); w.Code != 409 {
		t.Fatal("a stale save was accepted", w.Code)
	}
	if n := countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='settings.notifications.discord' AND details NOT LIKE ?", "%"+webhookToken+"%"); n != 1 {
		t.Fatal("the save is not audited without the token", n)
	}

	// A new request reaches the channel, worded like the inbox notice.
	request(a, member, movieRequest)
	if countRows(t, s, "SELECT count(*) FROM notification_deliveries") != 1 || len(f.received()) != 0 {
		t.Fatal("the message is not queued for the worker")
	}
	if !runDelivery(t, a) || runDelivery(t, a) {
		t.Fatal("expected exactly one delivery")
	}
	messages := f.received()
	if len(messages) != 1 || f.paths[0] != "/webhooks/"+webhookID+"/"+webhookToken {
		t.Fatal(messages, f.paths)
	}
	embed := messages[0]["embeds"].([]any)[0].(map[string]any)
	if messages[0]["username"] != "MUM Requests" || !strings.Contains(embed["description"].(string), `member asked for "The Matrix" (1999)`) {
		t.Fatal(messages[0])
	}
	if mentions := messages[0]["allowed_mentions"].(map[string]any)["parse"].([]any); len(mentions) != 0 {
		t.Fatal("mentions are not switched off", mentions)
	}
	if lastDelivery(t, s) != deliverySent || countRows(t, s, "SELECT count(*) FROM notification_deliveries") != 0 {
		t.Fatal("the delivery wasn't recorded")
	}

	// Approval isn't chosen; a decline is, with its reason.
	view := reviewList(t, a, owner, "pending")[0].(map[string]any)
	decide(a, owner, view["id"], "decline", map[string]any{"revision": view["revision"], "reason": "Not this month @everyone"})
	runDelivery(t, a)
	messages = f.received()
	if len(messages) != 2 || !strings.Contains(messages[1]["embeds"].([]any)[0].(map[string]any)["description"].(string), "Not this month @everyone") {
		t.Fatal(messages)
	}

	// Turned off, nothing is queued and what's waiting is dropped unsent.
	s.writer.Exec("INSERT INTO notification_deliveries(agent,event,payload,next_attempt_at,created_at) VALUES('discord','REQUEST_PENDING','{}','2000-01-01T00:00:00Z','2000-01-01T00:00:00Z')")
	if w := saveAgent(a, owner, map[string]any{"revision": 2, "enabled": false, "webhook_url": "", "username": "MUM Requests", "events": []string{noticeRequestPending}}); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	request(a, member, movieRequest)
	runDelivery(t, a)
	if len(f.received()) != 2 || countRows(t, s, "SELECT count(*) FROM notification_deliveries") != 0 {
		t.Fatal("a message was sent or kept while Discord notifications were off")
	}
	if agentSettings(t, a, owner)["has_webhook"] != true {
		t.Fatal("saving with a blank webhook field dropped the saved webhook")
	}
}

func TestDiscordDeliveryRetriesOnlyWhatCanBeRetried(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	f := newWebhookFixture(t, a)
	if w := saveAgent(a, owner, map[string]any{"revision": 1, "enabled": true, "webhook_url": webhookURL, "username": "", "events": []string{noticeRequestPending}}); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	queue := func(attempts int) {
		t.Helper()
		s.writer.Exec("DELETE FROM notification_deliveries")
		if _, err := s.writer.Exec(`INSERT INTO notification_deliveries(agent,event,payload,attempts,next_attempt_at,created_at) VALUES('discord','REQUEST_PENDING',?,?,'2000-01-01T00:00:00Z','2000-01-01T00:00:00Z')`,
			`{"event":"REQUEST_PENDING","media_type":"movie","tmdb_id":603,"title":"The Matrix","year":1999,"poster":"","requester":"member","reason":"","seasons":null}`, attempts); err != nil {
			t.Fatal(err)
		}
	}
	waiting := func() (int, time.Duration) {
		t.Helper()
		var attempts int
		var next string
		if err := s.reader.QueryRow("SELECT attempts,next_attempt_at FROM notification_deliveries WHERE runner_id IS NULL").Scan(&attempts, &next); err != nil {
			t.Fatal("the message is not waiting for another try:", err)
		}
		at, _ := time.Parse(time.RFC3339Nano, next)
		return attempts, time.Until(at)
	}

	// Discord's server errors wait and try again, longer each time.
	f.answer(500, "")
	queue(0)
	runDelivery(t, a)
	if attempts, wait := waiting(); attempts != 1 || wait < 20*time.Second || wait > time.Minute || lastDelivery(t, s) != deliveryServerError {
		t.Fatal(attempts, wait, lastDelivery(t, s))
	}
	// Slowed down, the wait is Discord's.
	f.answer(429, "120")
	queue(1)
	runDelivery(t, a)
	if attempts, wait := waiting(); attempts != 2 || wait < 110*time.Second || wait > 130*time.Second || lastDelivery(t, s) != deliveryRateLimited {
		t.Fatal(attempts, wait, lastDelivery(t, s))
	}
	// Give up after the last attempt.
	f.answer(500, "")
	queue(deliveryMaxAttempts - 1)
	runDelivery(t, a)
	if countRows(t, s, "SELECT count(*) FROM notification_deliveries") != 0 {
		t.Fatal("kept trying after the last attempt")
	}
	// A deleted webhook is not tried again.
	for _, status := range []int{404, 401, 400} {
		f.answer(status, "")
		queue(0)
		runDelivery(t, a)
		if countRows(t, s, "SELECT count(*) FROM notification_deliveries") != 0 {
			t.Fatal(status, "was retried")
		}
	}
	if lastDelivery(t, s) != deliveryRejected {
		t.Fatal(lastDelivery(t, s))
	}
	// A message left mid-send by a stopped worker may have arrived: it is
	// dropped, not sent twice.
	sent := len(f.received())
	queue(1)
	s.writer.Exec("UPDATE notification_deliveries SET runner_id='gone',lease_until='2000-01-01T00:00:00Z'")
	if !runDelivery(t, a) || len(f.received()) != sent || countRows(t, s, "SELECT count(*) FROM notification_deliveries") != 0 || lastDelivery(t, s) != deliveryUnconfirmed {
		t.Fatal("an unconfirmed message was sent again")
	}
	// One held by a running worker is left alone.
	queue(1)
	s.writer.Exec("UPDATE notification_deliveries SET runner_id='other',lease_until='2999-01-01T00:00:00Z'")
	if runDelivery(t, a) || len(f.received()) != sent {
		t.Fatal("took a message another worker holds")
	}

	// A full queue skips new messages and says so.
	s.writer.Exec("DELETE FROM notification_deliveries")
	if _, err := s.writer.Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<?)
	 INSERT INTO notification_deliveries(agent,event,payload,next_attempt_at,created_at) SELECT 'discord','REQUEST_PENDING','{}','2999-01-01T00:00:00Z','2000-01-01T00:00:00Z' FROM n`, deliveryQueueLimit); err != nil {
		t.Fatal(err)
	}
	newTMDBFixture(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies")
	if w := request(a, member, movieRequest); w.Code != 201 {
		t.Fatal("a full queue blocked the request", w.Code)
	}
	if countRows(t, s, "SELECT count(*) FROM notification_deliveries") != deliveryQueueLimit || lastDelivery(t, s) != deliveryQueueFull {
		t.Fatal("the queue grew past its limit")
	}
}

func TestDiscordTestMessage(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	f := newWebhookFixture(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies")
	test := func(token string, body map[string]any) *httptest.ResponseRecorder {
		return apiRequest(a, "POST", "/api/settings/notifications/discord/test", token, body, nil)
	}

	if w := test(owner, map[string]any{"webhook_url": "", "username": ""}); w.Code != 400 {
		t.Fatal("tested with no webhook", w.Code)
	}
	if w := test(member, map[string]any{"webhook_url": webhookURL, "username": ""}); w.Code != 403 || len(f.received()) != 0 {
		t.Fatal("a member sent a test", w.Code)
	}
	// A webhook typed in but not saved can be tried first.
	if w := test(owner, map[string]any{"webhook_url": webhookURL, "username": "MUM"}); w.Code != 200 || len(f.received()) != 1 || f.received()[0]["username"] != "MUM" {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := test(owner, map[string]any{"webhook_url": webhookURL, "username": ""}); w.Code != 429 {
		t.Fatal("tests are not rate limited", w.Code)
	}
	if countRows(t, s, "SELECT count(*) FROM discord_notifications WHERE webhook_id IS NULL") != 1 {
		t.Fatal("a test saved the webhook")
	}
	// Discord's answer comes back as a fixed message, never Discord's text.
	testGate.Lock()
	testGate.last = time.Time{}
	testGate.Unlock()
	f.answer(404, "")
	if w := test(owner, map[string]any{"webhook_url": webhookURL, "username": ""}); w.Code != 502 || !strings.Contains(w.Body.String(), "DISCORD_WEBHOOK_INVALID") {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestDiscordWebhookAddresses(t *testing.T) {
	for raw, want := range map[string]bool{
		webhookURL: true,
		"https://discordapp.com/api/webhooks/" + webhookID + "/" + webhookToken:         true,
		"https://canary.discord.com/api/v10/webhooks/" + webhookID + "/" + webhookToken: true,
		"  " + webhookURL + "/  ": true,
		"https://discord.com.example/api/webhooks/" + webhookID + "/" + webhookToken:     false,
		"https://discord.com/api/webhooks/" + webhookID + "/" + webhookToken + "?wait=1": false,
		"https://discord.com/api/webhooks/12/" + webhookToken:                            false,
		"https://user@discord.com/api/webhooks/" + webhookID + "/" + webhookToken:        false,
	} {
		if id, token, ok := parseDiscordWebhook(raw); ok != want || ok && (id != webhookID || token != webhookToken) {
			t.Error(raw, ok, id, token)
		}
	}
}
