package main

import (
	"strings"
	"testing"
)

func TestHomeMessageIsShownToEveryoneSignedIn(t *testing.T) {
	f, _, stranger := homeStreamFixture(t)
	save := func(session string, body any) int {
		return apiRequest(f.app, "PUT", "/api/settings/home-message", session, body, nil).Code
	}
	shown := func(session string) any { return homePage(t, f.app, session)["message"] }
	if got := shown(f.token); got != nil {
		t.Fatal("a message before one was written", got)
	}
	if code := save(f.ownerToken, map[string]any{"title": " Maintenance ", "text": "Down on Saturday.\r\nBack on Sunday. "}); code != 200 {
		t.Fatal(code)
	}
	for _, session := range []string{f.token, stranger, f.ownerToken} {
		if got, _ := shown(session).(map[string]any); got["title"] != "Maintenance" || got["text"] != "Down on Saturday.\nBack on Sunday." {
			t.Fatal(got)
		}
	}
	// Nobody else can change it, and it isn't part of what the sign-in page reads.
	message := map[string]any{"title": "", "text": "Mine"}
	if code := save(f.token, message); code != 403 {
		t.Fatal("a member changed it", code)
	}
	if code := save("", message); code != 401 {
		t.Fatal("somebody signed out changed it", code)
	}
	if w := apiRequest(f.app, "GET", "/api/settings/general", "", nil, nil); strings.Contains(w.Body.String(), "Maintenance") {
		t.Fatal(w.Body.String())
	}
	for name, bad := range map[string]map[string]any{
		"only a title": {"title": "Hello", "text": " "},
		"no title key": {"text": "Hello"},
		"long title":   {"title": strings.Repeat("é", 101), "text": "Hello"},
		"long text":    {"title": "", "text": strings.Repeat("é", 1001)},
		"control":      {"title": "", "text": "Hello\x00"},
		"title lines":  {"title": "Hello\nthere", "text": "Hello"},
		"unknown":      {"title": "", "text": "Hello", "html": true},
	} {
		if code := save(f.ownerToken, bad); code != 400 {
			t.Error(name, code)
		}
	}
	if code := save(f.ownerToken, map[string]any{"title": "", "text": strings.Repeat("é", 1000)}); code != 200 {
		t.Fatal("the longest message", code)
	}
	if code := save(f.ownerToken, map[string]any{"title": "", "text": ""}); code != 200 || shown(f.token) != nil {
		t.Fatal("the message stayed", code, shown(f.token))
	}
	var saved, removed int
	if err := f.store.reader.QueryRow("SELECT count(*) FILTER(WHERE action='settings.home_message.save'),count(*) FILTER(WHERE action='settings.home_message.remove') FROM audit_events").Scan(&saved, &removed); err != nil || saved != 2 || removed != 1 {
		t.Fatal(saved, removed, err)
	}
}
