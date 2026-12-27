package main

import (
	"database/sql"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strconv"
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

// destinationList reads the settings page's destinations, checking no token is returned.
func destinationList(t *testing.T, a *App, token string) []any {
	t.Helper()
	w := apiRequest(a, "GET", "/api/settings/destinations", token, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), webhookToken) {
		t.Fatal("the webhook token was returned", w.Body.String())
	}
	return responseData(t, w)["destinations"].([]any)
}

// destinationBody is a valid new destination; changes override its fields.
func destinationBody(changes map[string]any) map[string]any {
	body := map[string]any{"type": "discord", "name": "Requests", "enabled": true, "match_all": true, "webhook_url": webhookURL, "username": "", "avatar_url": "",
		"colour": 0x3b82f6, "triggers": []map[string]any{{"trigger": noticeRequestPending}}, "conditions": []map[string]any{},
		"all_servers": true, "servers": []int64{}, "poster": "small", "summary": false, "title_link": "info"}
	maps.Copy(body, changes)
	return body
}

func createDestination(t *testing.T, a *App, token string, changes map[string]any) int64 {
	t.Helper()
	w := apiRequest(a, "POST", "/api/settings/destinations", token, destinationBody(changes), nil)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	return int64(responseData(t, w)["id"].(float64))
}

func runDelivery(t *testing.T, a *App) bool {
	t.Helper()
	ran, err := a.runDueDelivery(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return ran
}

func lastDelivery(t *testing.T, s *Store, destination int64) string {
	t.Helper()
	var code string
	if err := s.reader.QueryRow("SELECT coalesce(last_delivery_code,'') FROM notification_destinations WHERE id=?", destination).Scan(&code); err != nil {
		t.Fatal(err)
	}
	return code
}

func TestNotificationDestinationSettings(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies")
	if len(destinationList(t, a, owner)) != 0 {
		t.Fatal("a new install has no destinations")
	}
	if w := apiRequest(a, "GET", "/api/settings/destinations", member, nil, nil); w.Code != 403 {
		t.Fatal("a member read the notification settings", w.Code)
	}
	if w := apiRequest(a, "POST", "/api/settings/destinations", member, destinationBody(nil), nil); w.Code != 403 {
		t.Fatal("a member added an destination", w.Code)
	}
	for name, changes := range map[string]map[string]any{
		"no webhook":        {"webhook_url": ""},
		"other host":        {"webhook_url": "https://example.com/api/webhooks/" + webhookID + "/" + webhookToken},
		"plain http":        {"webhook_url": "http://discord.com/api/webhooks/" + webhookID + "/" + webhookToken},
		"unknown trigger":   {"triggers": []map[string]any{{"trigger": "ACCOUNT_DELETED"}}},
		"repeated trigger":  {"triggers": []map[string]any{{"trigger": noticeRequestPending}, {"trigger": noticeRequestPending}}},
		"reserved name":     {"username": "Discord bot"},
		"no name":           {"name": " "},
		"unknown type":      {"type": "email"},
		"bad parameter":     {"triggers": []map[string]any{{"trigger": triggerServerDown, "title": "{server} down for {user}"}}},
		"bad condition":     {"conditions": []map[string]any{{"field": "server", "operator": "contains", "value": "1"}}},
		"bad colour":        {"colour": 0x1000000},
		"plain http avatar": {"avatar_url": "http://example.com/a.png"},
	} {
		if w := apiRequest(a, "POST", "/api/settings/destinations", owner, destinationBody(changes), nil); w.Code != 400 {
			t.Fatal(name, "accepted", w.Code, w.Body.String())
		}
	}
	if w := apiRequest(a, "POST", "/api/settings/destinations", owner, destinationBody(map[string]any{"triggers": []map[string]any{{"trigger": triggerServerDown, "message": "{usr}"}}}), nil); !strings.Contains(w.Body.String(), "Server Down") || !strings.Contains(w.Body.String(), "{usr}") {
		t.Fatal("the message names the trigger and parameter", w.Body.String())
	}

	id := createDestination(t, a, owner, map[string]any{"name": " Now playing ", "username": "MUM", "avatar_url": "https://example.com/a.png",
		"triggers":   []map[string]any{{"trigger": triggerServerUp}, {"trigger": triggerPlaybackStart, "title": "{user} is watching", "message": nil}},
		"conditions": []map[string]any{{"field": "media_type", "operator": "is", "value": "movie"}}, "match_all": false})
	destinations := destinationList(t, a, owner)
	destination := destinations[0].(map[string]any)
	if len(destinations) != 1 || destination["name"] != "Now playing" || destination["has_webhook"] != true || destination["revision"] != float64(1) || destination["match_all"] != false || destination["avatar_url"] != "https://example.com/a.png" {
		t.Fatal(destination)
	}
	triggers := destination["triggers"].([]any)
	if len(triggers) != 2 || triggers[0].(map[string]any)["trigger"] != triggerPlaybackStart || triggers[0].(map[string]any)["title"] != "{user} is watching" || triggers[0].(map[string]any)["message"] != nil || triggers[1].(map[string]any)["trigger"] != triggerServerUp {
		t.Fatal("triggers in the settings order, unchanged text kept as the default", triggers)
	}
	if len(destination["conditions"].([]any)) != 1 {
		t.Fatal(destination["conditions"])
	}

	path := "/api/settings/destinations/" + strconv.FormatInt(id, 10)
	update := destinationBody(map[string]any{"revision": 1, "webhook_url": "", "name": "Renamed"})
	if w := apiRequest(a, "PUT", path, owner, update, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	destination = destinationList(t, a, owner)[0].(map[string]any)
	if destination["name"] != "Renamed" || destination["has_webhook"] != true || destination["revision"] != float64(2) || len(destination["conditions"].([]any)) != 0 {
		t.Fatal("a blank webhook keeps the saved one; the rest is replaced", destination)
	}
	if w := apiRequest(a, "PUT", path, owner, update, nil); w.Code != 409 {
		t.Fatal("a stale save was accepted", w.Code)
	}
	if w := apiRequest(a, "PUT", path+"/enabled", owner, map[string]any{"revision": 2, "enabled": false}, nil); w.Code != 200 || destinationList(t, a, owner)[0].(map[string]any)["enabled"] != false {
		t.Fatal(w.Code, w.Body.String())
	}
	if n := countRows(t, s, "SELECT count(*) FROM audit_events WHERE action LIKE 'settings.destinations.%' AND details NOT LIKE ?", "%"+webhookToken+"%"); n != 3 {
		t.Fatal("changes are audited without the token", n)
	}
	if w := apiRequest(a, "PUT", "/api/settings/destinations/999", owner, update, nil); w.Code != 404 {
		t.Fatal(w.Code)
	}

	s.writer.Exec("INSERT INTO notification_deliveries(destination_id,trigger,body,next_attempt_at,created_at) VALUES(?,'SERVER_UP','{}','2999-01-01T00:00:00Z','2000-01-01T00:00:00Z')", id)
	if w := apiRequest(a, "DELETE", path+"?revision=1", owner, nil, nil); w.Code != 409 {
		t.Fatal("a stale delete was accepted", w.Code)
	}
	if w := apiRequest(a, "DELETE", path+"?revision=3", owner, nil, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if len(destinationList(t, a, owner)) != 0 || countRows(t, s, "SELECT count(*) FROM notification_deliveries") != 0 {
		t.Fatal("deleting an destination drops it and its waiting messages")
	}
}

func TestRequestNoticesReachMatchingDestinations(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	f := newWebhookFixture(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies")
	movies := createDestination(t, a, owner, map[string]any{"username": "MUM Requests", "avatar_url": "https://example.com/a.png", "colour": 0x22c55e,
		"triggers": []map[string]any{{"trigger": noticeRequestPending}, {"trigger": noticeRequestDeclined}}})
	shows := createDestination(t, a, owner, map[string]any{"name": "Shows", "conditions": []map[string]any{{"field": "media_type", "operator": "is", "value": "tv"}}})
	approvals := createDestination(t, a, owner, map[string]any{"name": "Approvals", "triggers": []map[string]any{{"trigger": noticeRequestApproved}}})

	request(a, member, movieRequest)
	if countRows(t, s, "SELECT count(*) FROM notification_deliveries") != 1 || countRows(t, s, "SELECT count(*) FROM notification_deliveries WHERE destination_id=?", movies) != 1 || len(f.received()) != 0 {
		t.Fatal("only the destination with the trigger whose conditions pass gets the message, queued for the worker")
	}
	if !runDelivery(t, a) || runDelivery(t, a) {
		t.Fatal("expected exactly one delivery")
	}
	messages := f.received()
	if len(messages) != 1 || f.paths[0] != "/webhooks/"+webhookID+"/"+webhookToken {
		t.Fatal(messages, f.paths)
	}
	embed := messages[0]["embeds"].([]any)[0].(map[string]any)
	if messages[0]["username"] != "MUM Requests" || messages[0]["avatar_url"] != "https://example.com/a.png" || embed["color"] != float64(0x22c55e) ||
		embed["title"] != "New request" || embed["description"] != "member asked for The Matrix (1999)." {
		t.Fatal(messages[0])
	}
	if mentions := messages[0]["allowed_mentions"].(map[string]any)["parse"].([]any); len(mentions) != 0 {
		t.Fatal("mentions are not switched off", mentions)
	}
	if lastDelivery(t, s, movies) != deliverySent || lastDelivery(t, s, shows) != "" || countRows(t, s, "SELECT count(*) FROM notification_deliveries") != 0 {
		t.Fatal("the delivery wasn't recorded on its destination")
	}

	// The decline's reason is shown as typed.
	view := reviewList(t, a, owner, "pending")[0].(map[string]any)
	decide(a, owner, view["id"], "decline", map[string]any{"revision": view["revision"], "reason": "Not **this** month @everyone"})
	runDelivery(t, a)
	messages = f.received()
	if len(messages) != 2 || messages[1]["embeds"].([]any)[0].(map[string]any)["description"] != `The Matrix (1999) was declined. Not \*\*this\*\* month @everyone` {
		t.Fatal(messages[len(messages)-1])
	}
	_ = approvals

	// Turned off, nothing is queued and what's waiting is dropped unsent.
	s.writer.Exec("INSERT INTO notification_deliveries(destination_id,trigger,body,next_attempt_at,created_at) VALUES(?,'REQUEST_PENDING','{}','2000-01-01T00:00:00Z','2000-01-01T00:00:00Z')", movies)
	if w := apiRequest(a, "PUT", "/api/settings/destinations/"+strconv.FormatInt(movies, 10)+"/enabled", owner, map[string]any{"revision": 1, "enabled": false}, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	request(a, member, movieRequest)
	runDelivery(t, a)
	if len(f.received()) != 2 || countRows(t, s, "SELECT count(*) FROM notification_deliveries") != 0 {
		t.Fatal("a message was sent or kept while the destination was off")
	}
}

func TestDiscordDeliveryRetriesOnlyWhatCanBeRetried(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	f := newWebhookFixture(t, a)
	destination := createDestination(t, a, owner, nil)
	queue := func(attempts int) {
		t.Helper()
		s.writer.Exec("DELETE FROM notification_deliveries")
		if _, err := s.writer.Exec(`INSERT INTO notification_deliveries(destination_id,trigger,body,attempts,next_attempt_at,created_at) VALUES(?,'REQUEST_PENDING',?,?,'2000-01-01T00:00:00Z','2000-01-01T00:00:00Z')`,
			destination, `{"embeds":[{"title":"New request"}],"allowed_mentions":{"parse":[]}}`, attempts); err != nil {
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
	if attempts, wait := waiting(); attempts != 1 || wait < 20*time.Second || wait > time.Minute || lastDelivery(t, s, destination) != deliveryServerError {
		t.Fatal(attempts, wait, lastDelivery(t, s, destination))
	}
	// Slowed down, the wait is Discord's.
	f.answer(429, "120")
	queue(1)
	runDelivery(t, a)
	if attempts, wait := waiting(); attempts != 2 || wait < 110*time.Second || wait > 130*time.Second || lastDelivery(t, s, destination) != deliveryRateLimited {
		t.Fatal(attempts, wait, lastDelivery(t, s, destination))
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
	if lastDelivery(t, s, destination) != deliveryRejected {
		t.Fatal(lastDelivery(t, s, destination))
	}
	// A message left mid-send by a stopped worker may have arrived: it is
	// dropped, not sent twice.
	sent := len(f.received())
	queue(1)
	s.writer.Exec("UPDATE notification_deliveries SET runner_id='gone',lease_until='2000-01-01T00:00:00Z'")
	if !runDelivery(t, a) || len(f.received()) != sent || countRows(t, s, "SELECT count(*) FROM notification_deliveries") != 0 || lastDelivery(t, s, destination) != deliveryUnconfirmed {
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
	 INSERT INTO notification_deliveries(destination_id,trigger,body,next_attempt_at,created_at) SELECT ?,'REQUEST_PENDING','{}','2999-01-01T00:00:00Z','2000-01-01T00:00:00Z' FROM n`, deliveryQueueLimit, destination); err != nil {
		t.Fatal(err)
	}
	newTMDBFixture(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies")
	if w := request(a, member, movieRequest); w.Code != 201 {
		t.Fatal("a full queue blocked the request", w.Code)
	}
	if countRows(t, s, "SELECT count(*) FROM notification_deliveries") != deliveryQueueLimit || lastDelivery(t, s, destination) != deliveryQueueFull {
		t.Fatal("the queue grew past its limit")
	}
}

func TestDiscordTestMessage(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	f := newWebhookFixture(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies")
	test := func(token string, body map[string]any) *httptest.ResponseRecorder {
		return apiRequest(a, "POST", "/api/settings/destinations/test", token, body, nil)
	}
	sample := func(changes map[string]any) map[string]any {
		body := map[string]any{"webhook_url": webhookURL, "username": "", "avatar_url": "", "colour": 0x3b82f6, "trigger": triggerPlaybackStart, "title": "{user} is watching", "message": nil, "poster": "small", "summary": false, "title_link": "info"}
		maps.Copy(body, changes)
		return body
	}

	if w := test(owner, sample(map[string]any{"webhook_url": ""})); w.Code != 400 {
		t.Fatal("tested with no webhook", w.Code)
	}
	if w := test(member, sample(nil)); w.Code != 403 || len(f.received()) != 0 {
		t.Fatal("a member sent a test", w.Code)
	}
	if w := test(owner, sample(map[string]any{"title": "{usr}"})); w.Code != 400 {
		t.Fatal("tested text with an unknown parameter", w.Code)
	}
	// A webhook typed in but not saved can be tried first, with sample values
	// in the text and the trigger's default where the text is blank.
	if w := test(owner, sample(map[string]any{"username": "MUM"})); w.Code != 200 || len(f.received()) != 1 || f.received()[0]["username"] != "MUM" {
		t.Fatal(w.Code, w.Body.String())
	}
	embed := f.received()[0]["embeds"].([]any)[0].(map[string]any)
	if !strings.HasSuffix(embed["title"].(string), " is watching") || strings.Contains(embed["title"].(string), "{") || embed["description"] == "" {
		t.Fatal(embed)
	}
	if w := test(owner, sample(nil)); w.Code != 429 {
		t.Fatal("tests are not rate limited", w.Code)
	}
	if countRows(t, s, "SELECT count(*) FROM notification_destinations") != 0 {
		t.Fatal("a test saved an destination")
	}
	// A saved destination's webhook is used when none is typed.
	id := createDestination(t, a, owner, nil)
	testGate.Lock()
	testGate.last = time.Time{}
	testGate.Unlock()
	if w := test(owner, sample(map[string]any{"webhook_url": "", "destination_id": id})); w.Code != 200 || len(f.received()) != 2 {
		t.Fatal(w.Code, w.Body.String())
	}
	// Discord's answer comes back as a fixed message, never Discord's text.
	testGate.Lock()
	testGate.last = time.Time{}
	testGate.Unlock()
	f.answer(404, "")
	if w := test(owner, sample(nil)); w.Code != 502 || !strings.Contains(w.Body.String(), "DISCORD_WEBHOOK_INVALID") {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestDiscordPreviewIsTheTestMessageUnsent(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	f := newWebhookFixture(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies")
	preview := func(token string, body map[string]any) *httptest.ResponseRecorder {
		return apiRequest(a, "POST", "/api/settings/destinations/preview", token, body, nil)
	}
	body := map[string]any{"webhook_url": "", "username": "MUM", "avatar_url": "", "colour": 0x3b82f6, "trigger": triggerPlaybackStart, "title": "{user} is watching", "message": nil, "poster": "small", "summary": false, "title_link": "info"}

	if w := preview(member, body); w.Code != 403 {
		t.Fatal("a member previewed a message", w.Code)
	}
	bad := maps.Clone(body)
	bad["title"] = "{usr}"
	if w := preview(owner, bad); w.Code != 400 {
		t.Fatal("previewed text with an unknown parameter", w.Code)
	}
	// No webhook is needed, nothing is sent, and previews aren't rate limited.
	var shown map[string]any
	for range 3 {
		w := preview(owner, body)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		shown = responseData(t, w)
	}
	if len(f.received()) != 0 || countRows(t, s, "SELECT count(*) FROM audit_events WHERE action LIKE 'settings.destinations%'") != 0 {
		t.Fatal("a preview sent or recorded something")
	}
	// The preview is the message a test sends, apart from the time.
	withHook := maps.Clone(body)
	withHook["webhook_url"] = webhookURL
	testGate.Lock()
	testGate.last = time.Time{}
	testGate.Unlock()
	if w := apiRequest(a, "POST", "/api/settings/destinations/test", owner, withHook, nil); w.Code != 200 || len(f.received()) != 1 {
		t.Fatal(w.Code, w.Body.String())
	}
	sent := f.received()[0]
	sentEmbed, shownEmbed := sent["embeds"].([]any)[0].(map[string]any), shown["embeds"].([]any)[0].(map[string]any)
	for _, key := range []string{"title", "description", "color"} {
		if sentEmbed[key] != shownEmbed[key] {
			t.Fatal(key, sentEmbed[key], shownEmbed[key])
		}
	}
	if shown["username"] != "MUM" || sent["username"] != "MUM" {
		t.Fatal(shown)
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

func TestTextOfTriggersThatAreOffIsKeptButNeverPosts(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newWebhookFixture(t, a)
	pending := func(extra map[string]any) map[string]any {
		entry := map[string]any{"trigger": noticeRequestPending}
		maps.Copy(entry, extra)
		return entry
	}
	for name, bad := range map[string]map[string]any{
		"unknown trigger": {"saved_texts": []map[string]any{{"trigger": "ACCOUNT_DELETED", "title": "x"}}},
		"on and off":      {"saved_texts": []map[string]any{pending(map[string]any{"title": "x"})}},
		"bad parameter":   {"saved_texts": []map[string]any{{"trigger": triggerServerDown, "title": "{user}"}}},
		"too long":        {"saved_texts": []map[string]any{{"trigger": triggerServerDown, "title": strings.Repeat("x", 257)}}},
	} {
		if w := apiRequest(a, "POST", "/api/settings/destinations", owner, destinationBody(bad), nil); w.Code != 400 {
			t.Fatal(name, w.Code, w.Body.String())
		}
	}
	// Text that is only the default isn't worth keeping.
	id := createDestination(t, a, owner, map[string]any{"triggers": []map[string]any{{"trigger": noticeRequestApproved}}, "saved_texts": []map[string]any{
		pending(map[string]any{"title": "Wanted", "message": nil}), {"trigger": triggerServerDown, "title": "{server} is down", "message": nil}}})
	got := destinationList(t, a, owner)[0].(map[string]any)
	texts := got["saved_texts"].([]any)
	if len(got["triggers"].([]any)) != 1 || len(texts) != 1 || texts[0].(map[string]any)["trigger"] != noticeRequestPending || texts[0].(map[string]any)["title"] != "Wanted" {
		t.Fatal(got["triggers"], texts)
	}
	waiting := func() int { return countRows(t, s, "SELECT count(*) FROM notification_deliveries") }
	post := func() {
		t.Helper()
		if err := s.write(t.Context(), func(tx *sql.Tx) error {
			return queueNotification(t.Context(), tx, notificationEvent{Trigger: noticeRequestPending, Values: map[string]string{"title": "Film"}})
		}); err != nil {
			t.Fatal(err)
		}
	}
	if post(); waiting() != 0 {
		t.Fatal("a trigger that is off posted")
	}
	update := destinationBody(map[string]any{"triggers": []map[string]any{pending(map[string]any{"title": "Wanted"})}, "revision": 1})
	if w := apiRequest(a, "PUT", "/api/settings/destinations/"+strconv.FormatInt(id, 10), owner, update, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if post(); waiting() != 1 || countRows(t, s, "SELECT count(*) FROM notification_deliveries WHERE json_extract(body,'$.embeds[0].title')='Wanted'") != 1 {
		t.Fatal("the kept text wasn't used once the trigger was on")
	}
	if texts := destinationList(t, a, owner)[0].(map[string]any)["saved_texts"].([]any); len(texts) != 0 {
		t.Fatal(texts)
	}
}

func TestPreviewShowsTextLeftBlank(t *testing.T) {
	a, _ := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	body := map[string]any{"webhook_url": "", "username": "", "avatar_url": "", "colour": 1, "trigger": triggerServerDown, "title": "", "message": nil, "poster": "off", "summary": false, "title_link": "none"}
	w := apiRequest(a, "POST", "/api/settings/destinations/preview", owner, body, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	embed := responseData(t, w)["embeds"].([]any)[0].(map[string]any)
	if embed["title"] != "" || embed["description"] != "MUM can't reach Sample Server." {
		t.Fatal(embed)
	}
}

func TestDestinationSettingsListTheParameters(t *testing.T) {
	a, _ := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	w := apiRequest(a, "GET", "/api/settings/destinations", owner, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	list := responseData(t, w)["parameters"].([]any)
	first := list[0].(map[string]any)
	if len(list) != len(notificationParameters) || first["name"] != "server" || first["group"] != "General" || first["description"] == "" {
		t.Fatal(first)
	}
}
