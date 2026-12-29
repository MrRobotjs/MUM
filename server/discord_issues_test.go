package main

import (
	"encoding/json"
	"strings"
	"testing"

	"app/server/discordbot"
)

func (f botFixture) allowIssues(t *testing.T, permissions ...string) string {
	t.Helper()
	_, user := f.allowRequests(t, "", permissions...)
	catalogueTitle(t, f.store, "movie", 603, nil)
	catalogueTitle(t, f.store, "show", 1399, nil)
	f.saveRequests(t, map[string]any{"enabled": true, "discord_server_id": botGuild, "channel_id": botChannel, "issues": true}, 200)
	return user
}

func reportPress(button string) discordbot.Press {
	return discordbot.Press{ID: "1", Token: "press-token", Application: discordFixtureClient, Guild: botGuild, Channel: botChannel, User: botPresser, Button: button, Private: true}
}

// opened presses a button that opens a form and returns the form.
func (f botFixture) opened(t *testing.T, button string) string {
	t.Helper()
	f.discord.set(func() { f.discord.answers = nil })
	f.app.answerDiscordPress(t.Context(), f.app.discordBotClient(botFixtureToken), reportPress(button))
	f.discord.mu.Lock()
	defer f.discord.mu.Unlock()
	if len(f.discord.answers) != 1 {
		t.Fatal(f.discord.answers)
	}
	form, ok := strings.CutPrefix(f.discord.answers[0], "POST /interactions/1/press-token/callback ")
	if !ok {
		t.Fatal(f.discord.answers)
	}
	return form
}

func (f botFixture) sent(t *testing.T, form string, fields map[string]string) string {
	t.Helper()
	p := reportPress(form)
	p.Form = fields
	return f.pressed(t, p)
}

func TestProblemsAreReportedFromDiscord(t *testing.T) {
	f := newBotFixture(t)
	user := f.allowIssues(t, "report_issues")
	found := f.words(t, "issue", "movie", "matrix")
	has(t, found, `"custom_id":"report:movie:603:1:matrix"`, "Choose what has the problem")
	// Only what is on a media server can have a problem.
	if strings.Contains(found, "10378") {
		t.Fatal(found)
	}
	form := f.opened(t, "report:movie:603:1:matrix")
	var parsed struct {
		Type int `json:"type"`
		Data struct {
			ID     string `json:"custom_id"`
			Title  string `json:"title"`
			Fields []struct {
				Label string `json:"label"`
				Field struct {
					ID   string `json:"custom_id"`
					Hint string `json:"placeholder"`
				} `json:"component"`
			} `json:"components"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(form), &parsed); err != nil || parsed.Type != 9 || parsed.Data.ID != "problem:movie:603" || len(parsed.Data.Fields) != 3 {
		t.Fatal(form, err)
	}
	has(t, form, `"value":"subtitles"`, `"max_length":2000`, `"value":"private"`)
	json.Unmarshal([]byte(f.opened(t, "report:tv:1399:1:thrones")), &parsed)
	if len(parsed.Data.Fields) != 5 {
		t.Fatal(parsed)
	}
	for _, field := range parsed.Data.Fields {
		if len(field.Label) > discordbot.FormTitle || len(field.Field.Hint) > 100 {
			t.Fatal("Discord refuses this field", field)
		}
	}

	has(t, f.sent(t, "problem:movie:603", map[string]string{"kind": "audio", "message": " No sound ", "visibility": "public"}), "issue #1", `"embeds":[]`, `"components":[]`)
	has(t, f.sent(t, "problem:tv:1399", map[string]string{"kind": "other", "season": "1", "episode": "3", "message": "Wrong episode", "visibility": "private"}), "issue #2")
	issue := func(id int) (subject, kind, visibility, by, body string) {
		t.Helper()
		if err := f.store.reader.QueryRow("SELECT i.subject,i.kind,i.visibility,i.reported_by,p.body FROM media_issues i JOIN media_issue_posts p ON p.issue_id=i.id WHERE i.id=?", id).Scan(&subject, &kind, &visibility, &by, &body); err != nil {
			t.Fatal(err)
		}
		return
	}
	if subject, kind, visibility, by, body := issue(1); subject != "Audio problem with The Matrix (1999)" || kind != "audio" || visibility != "public" || by != user || body != "No sound" {
		t.Fatal(subject, kind, visibility, by, body)
	}
	if subject, _, visibility, _, _ := issue(2); subject != "Problem with Thrones (2011), season 1 episode 3" || visibility != "private" {
		t.Fatal(subject, visibility)
	}
}

func TestDiscordReportsAreChecked(t *testing.T) {
	f := newBotFixture(t)
	user := f.allowIssues(t, "report_issues")
	good := func(more ...string) map[string]string {
		fields := map[string]string{"kind": "audio", "message": "No *sound*", "visibility": "public"}
		for i := 0; i < len(more); i += 2 {
			fields[more[i]] = more[i+1]
		}
		return fields
	}
	has(t, f.sent(t, "problem:tv:1399", good("season", "one")), "as numbers", `No \\*sound\\*`)
	has(t, f.sent(t, "problem:tv:1399", good("episode", "3")), "needs its season")
	has(t, f.sent(t, "problem:movie:603", good("kind", "playback")), "isn't complete")
	has(t, f.sent(t, "problem:movie:603", good("message", " ")), "isn't complete", `"embeds":[]`)
	has(t, f.sent(t, "problem:movie:10378", good()), "only for titles on a media server", "Nothing was reported")
	for _, button := range []string{"problem:movie:603", "problem:x", "found:movie:0:x", "found:x:1:x", "report:x"} {
		has(t, f.chose(t, button), "no longer does anything")
	}
	has(t, f.words(t, "issue", "movie", "tmdb:10378"), "is on a media server")
	has(t, f.words(t, "issue", "movie", "nowhere"), "Nothing found")

	elsewhere := reportPress("report:movie:603")
	elsewhere.Channel = botOtherChannel
	has(t, f.pressed(t, elsewhere), "only works in")
	// The form doesn't open, or count, for someone who lost the permission.
	activityExec(t, f.store, "DELETE FROM admin_privileges WHERE user_uuid=?", user)
	activityExec(t, f.store, "DELETE FROM everyone_permissions WHERE permission_id='report_issues'")
	for _, answer := range []string{f.words(t, "issue", "movie", "matrix"), f.chose(t, "report:movie:603:1:matrix"), f.sent(t, "problem:movie:603", good())} {
		has(t, answer, "can't report problems")
	}
	activityExec(t, f.store, "UPDATE user_accounts SET discord_user_id=NULL")
	has(t, f.chose(t, "report:movie:603:1:matrix"), "Link your Discord account")
	f.saveRequests(t, map[string]any{"enabled": true, "discord_server_id": botGuild}, 200)
	has(t, f.sent(t, "problem:movie:603", good()), "no longer does anything")
	if n := countRows(t, f.store, "SELECT count(*) FROM media_issues"); n != 0 {
		t.Fatal(n)
	}
}
