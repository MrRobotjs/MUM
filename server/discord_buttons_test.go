package main

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"app/server/discordbot"
)

const botPresser = "423456789012345678"

// press presses a button as someone in the channel and returns the answer.
func (f botFixture) press(t *testing.T, button string, private bool) string {
	t.Helper()
	s, err := readDiscordBotSettings(t.Context(), f.store.reader)
	if err != nil {
		t.Fatal(err)
	}
	p := discordbot.Press{ID: "1", Token: "press-token", Application: s.ApplicationID, Guild: botGuild, Channel: botChannel, User: botPresser, Button: button, Message: s.messageID, Private: private}
	return f.pressed(t, p)
}

func (f botFixture) pressed(t *testing.T, p discordbot.Press) string {
	t.Helper()
	f.discord.set(func() { f.discord.answers = nil })
	f.app.answerDiscordPress(t.Context(), f.app.discordBotClient(botFixtureToken), p)
	f.discord.mu.Lock()
	defer f.discord.mu.Unlock()
	if len(f.discord.answers) != 2 {
		t.Fatal(f.discord.answers)
	}
	first, answer := f.discord.answers[0], f.discord.answers[1]
	want := `{"data":{"flags":64},"type":5}`
	if p.Private {
		want = `{"type":6}`
	}
	if first != "POST /interactions/1/press-token/callback "+want || !strings.HasPrefix(answer, "PATCH /webhooks/"+p.Application+"/press-token/messages/@original ") {
		t.Fatal(f.discord.answers)
	}
	return answer
}

func (f botFixture) link(t *testing.T, user string) {
	t.Helper()
	activityExec(t, f.store, "UPDATE user_accounts SET discord_user_id=NULL")
	activityExec(t, f.store, "UPDATE user_accounts SET discord_user_id=?,discord_username='someone' WHERE uuid=?", botPresser, user)
}

// playing puts a film on the chosen server and returns its button's number.
func (f botFixture) playing(t *testing.T) string {
	t.Helper()
	row := activityFixtureRow()
	row["UserId"], row["Client"], row["DeviceName"], row["RemoteEndPoint"] = f.service, "Swiftfin", "Sam's iPhone", "203.0.113.9"
	row["PlayState"].(map[string]any)["PlayMethod"] = "DirectPlay"
	row["NowPlayingItem"].(map[string]any)["RunTimeTicks"] = int64(70200000000)
	row["PlayState"].(map[string]any)["PositionTicks"] = int64(38120000000)
	applyDeviceSnapshot(t, f.activityViewFixture, row)
	var id string
	if err := f.store.reader.QueryRow("SELECT CAST(history_id AS TEXT) FROM media_activity_current").Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestLiveMessageHasButtonsOnlyForWhatWasChosen(t *testing.T) {
	f := newBotFixture(t)
	f.setToken(t)
	id := f.playing(t)
	f.call(t, "PUT", "", f.body(t, false, []int64{f.server}, nil, "status"), 200)
	if m := f.message(t); !strings.Contains(m, `"components":[]`) {
		t.Fatal(m)
	}
	for _, button := range []string{"statistics:30", "own_statistics:30", "stream:" + id, "ask_stop:" + id, "stop:" + id, "", "stream:-1", "other:1"} {
		if answer := f.press(t, button, false); !strings.Contains(answer, "no longer does anything") || strings.Contains(answer, "film") {
			t.Fatal(button, answer)
		}
	}
	f.call(t, "PUT", "", f.body(t, false, []int64{f.server}, nil, "streams", "statistics"), 200)
	m := f.message(t)
	if !strings.Contains(m, `"custom_id":"statistics:30"`) || !strings.Contains(m, `"custom_id":"stream:`+id+`"`) || !strings.Contains(m, "Stream 1") {
		t.Fatal(m)
	}
	// Presses from elsewhere, or for another bot, get nothing.
	s, _ := readDiscordBotSettings(t.Context(), f.store.reader)
	good := discordbot.Press{ID: "1", Token: "press-token", Application: s.ApplicationID, Guild: botGuild, Channel: botChannel, User: botPresser, Button: "stream:" + id, Message: s.messageID}
	if answer := f.pressed(t, good); !strings.Contains(answer, "A film") {
		t.Fatal(answer)
	}
	for _, change := range []func(*discordbot.Press){
		func(p *discordbot.Press) { p.Channel = botOtherChannel }, func(p *discordbot.Press) { p.Guild = "1" },
		func(p *discordbot.Press) { p.Application = "1" }, func(p *discordbot.Press) { p.Message = "1" },
	} {
		p := good
		change(&p)
		if answer := f.pressed(t, p); strings.Contains(answer, "A film") {
			t.Fatal(answer)
		}
	}
	// A server that is no longer chosen takes its streams along.
	f.call(t, "PUT", "", f.body(t, false, nil, nil, "streams", "statistics"), 200)
	if answer := f.press(t, "stream:"+id, true); !strings.Contains(answer, "has ended") {
		t.Fatal(answer)
	}
}

func TestDiscordStreamDetailsStayPrivate(t *testing.T) {
	f := newBotFixture(t)
	f.setToken(t)
	id := f.playing(t)
	activityExec(t, f.store, "UPDATE user_accounts SET local_username='sam@example.com' WHERE uuid=?", f.user)
	f.call(t, "PUT", "", f.body(t, false, []int64{f.server}, nil, "streams"), 200)
	answer := f.press(t, "stream:"+id, true)
	for _, want := range []string{"🎬 A film", "54%", "1:03:32 of 1:57:00", "Direct Play", "Swiftfin", `"name":"Server"`, `"parse":[]`} {
		if !strings.Contains(answer, want) {
			t.Error(want, answer)
		}
	}
	for _, private := range []string{"sam", "iPhone", "203.0.113.9", "Mbps", "Person", "Stop"} {
		if strings.Contains(answer, private) {
			t.Error(private, answer)
		}
	}
	f.call(t, "PUT", "", f.body(t, true, []int64{f.server}, nil, "streams"), 200)
	if answer := f.press(t, "stream:"+id, true); !strings.Contains(answer, `"value":"sam"`) || strings.Contains(answer, "example.com") {
		t.Fatal(answer)
	}
}

func TestDiscordStatisticsCountOnlyChosenServers(t *testing.T) {
	f := newBotFixture(t)
	f.setToken(t)
	activityExec(t, f.store, "DELETE FROM media_activity_current")
	activityExec(t, f.store, "DELETE FROM media_activity_history")
	activityExec(t, f.store, "INSERT INTO media_servers(id,server_nickname,service_type,url) VALUES(901,'Secret box','jellyfin','http://hidden.invalid'),(902,'Shelf','audiobookshelf','http://shelf.invalid')")
	hidden := seedExternalService(t, f.store, 901, "h")
	seedExternalService(t, f.store, 902, "l")
	play := func(server int64, service string, owner any, kind, title, parent string, at time.Time, minutes int) {
		t.Helper()
		activityExec(t, f.store, `INSERT INTO media_activity_history(server_id,external_session_id,service_uuid,owner_uuid,item_id,media_type,title,parent_title,parent_item_id,first_seen_at,last_seen_at,paused) VALUES(?,?,?,?,?,?,?,nullif(?,''),nullif(?,''),?,?,0)`,
			server, newUUID(), service, owner, title, kind, title, parent, parent, utcTimestamp(at), utcTimestamp(at.Add(time.Duration(minutes)*time.Minute)))
	}
	recent := time.Now().Add(-26 * time.Hour)
	play(f.server, f.service, f.user, "episode", "One", "Harbour *Lights*", recent, 60)
	play(f.server, f.service, f.user, "episode", "Two", "Harbour *Lights*", recent, 60)
	play(f.server, seedExternalService(t, f.store, f.server, "other"), nil, "movie", "Paper Moons", "", recent, 90)
	play(f.server, f.service, f.user, "movie", "Long ago", "", time.Now().AddDate(0, 0, -40), 60)
	play(901, hidden, nil, "movie", "Private film", "", recent, 60)
	activityExec(t, f.store, `INSERT INTO history_imports(server_id,entry_key,account_id,viewed_at,media_type,item_id,title,imported_at,listened_seconds) VALUES(902,'k','l',?,'audiobook','b','A long book',?,7200)`, utcTimestamp(recent), utcTimestamp(recent))

	f.call(t, "PUT", "", f.body(t, true, []int64{f.server, 902}, nil, "statistics"), 200)
	activityExec(t, f.store, "UPDATE provider_settings SET enabled=1")
	f.message(t)
	answer := f.press(t, "statistics:30", false)
	day := recent.In(time.Local).Weekday().String()[:3]
	for _, want := range []string{`"title":"Last 30 days"`, `"name":"Plays","value":"4"`, `"value":"6 hours"`, `"name":"People","value":"3"`, `1. Harbour \\*Lights\\*, 2 plays`, "Paper Moons, 1 play", "A long book", day + " ▓▓▓▓▓▓▓▓▓▓▓▓ 4", "My statistics"} {
		if !strings.Contains(answer, want) {
			t.Error(want, answer)
		}
	}
	for _, private := range []string{"Private film", "Secret", "Long ago", "role-reader", "synced"} {
		if strings.Contains(answer, private) {
			t.Error(private, answer)
		}
	}
	if answer := f.press(t, "statistics:90", true); !strings.Contains(answer, `"name":"Plays","value":"5"`) || !strings.Contains(answer, `{"type":2,"style":1,"label":"90 days"`) {
		t.Fatal(answer)
	}
	if answer := f.press(t, "statistics:3650", true); !strings.Contains(answer, "no longer does anything") {
		t.Fatal(answer)
	}
	// One's own need a linked account that can still be used.
	if answer := f.press(t, "own_statistics:30", true); !strings.Contains(answer, "link your Discord account") || strings.Contains(answer, "Harbour") {
		t.Fatal(answer)
	}
	f.link(t, f.user)
	if answer := f.press(t, "own_statistics:30", true); !strings.Contains(answer, "Your last 30 days") || !strings.Contains(answer, `"name":"Plays","value":"2"`) || strings.Contains(answer, "Paper Moons") || strings.Contains(answer, "People") {
		t.Fatal(answer)
	}
	activityExec(t, f.store, "UPDATE user_accounts SET is_active=0 WHERE uuid=?", f.user)
	if answer := f.press(t, "own_statistics:30", true); strings.Contains(answer, "Harbour") {
		t.Fatal(answer)
	}
}

func TestDiscordStatisticsWithoutPlays(t *testing.T) {
	f := newBotFixture(t)
	f.setToken(t)
	f.call(t, "PUT", "", f.body(t, false, []int64{f.server}, nil, "statistics"), 200)
	f.message(t)
	activityExec(t, f.store, "DELETE FROM media_activity_current")
	activityExec(t, f.store, "DELETE FROM media_activity_history")
	if answer := f.press(t, "statistics:7", false); !strings.Contains(answer, "Nothing was played") || !strings.Contains(answer, "90 days") {
		t.Fatal(answer)
	}
}

// Stopping takes a linked account, Stop Streams now and reach over the viewer.
func TestStoppingAStreamFromDiscord(t *testing.T) {
	up := newTerminateUpstream(t)
	f := newBotFixture(t)
	f.setToken(t)
	// The fake Discord and the fake server both use plain local HTTP.
	f.app.ProviderHTTP = up.server.Client()
	activityExec(t, f.store, "UPDATE media_servers SET url=?,api_key='fixture-secret' WHERE id=?", up.server.URL, f.server)
	id := f.playing(t)
	f.call(t, "PUT", "", f.body(t, false, []int64{f.server}, nil, "streams"), 200)
	f.message(t)
	owner, _ := f.store.Authenticate(t.Context(), f.ownerToken)
	helper, err := f.store.CreateAccount(t.Context(), owner.UUID, "helper", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	activityExec(t, f.store, "INSERT INTO admin_role_permissions VALUES('low','stop_streams')")
	if err := f.store.AssignAdminRole(t.Context(), owner.UUID, helper, "low"); err != nil {
		t.Fatal(err)
	}
	refused := func(why string) {
		t.Helper()
		if answer := f.press(t, "stream:"+id, true); !strings.Contains(answer, "A film") || strings.Contains(answer, "Stop stream") {
			t.Fatal(why, answer)
		}
		for _, button := range []string{"ask_stop:", "stop:"} {
			if answer := f.press(t, button+id, true); !strings.Contains(answer, "You can't stop this stream") {
				t.Fatal(why, answer)
			}
		}
		if calls := up.seen(); len(calls) != 0 {
			t.Fatal(why, calls)
		}
	}
	refused("not linked")
	f.link(t, helper)
	refused("the viewer ranks above them")
	f.link(t, f.user)
	activityExec(t, f.store, "INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", authenticatorRequiredSetting, requiredForEveryone)
	refused("has to set up an authenticator app first")
	activityExec(t, f.store, "DELETE FROM settings WHERE key=?", authenticatorRequiredSetting)
	activityExec(t, f.store, "UPDATE user_accounts SET is_active=0 WHERE uuid=?", f.user)
	refused("inactive")
	activityExec(t, f.store, "UPDATE user_accounts SET is_active=1 WHERE uuid=?", f.user)
	f.link(t, owner.UUID)
	if answer := f.press(t, "stream:"+id, true); !strings.Contains(answer, `"custom_id":"ask_stop:`+id) {
		t.Fatal(answer)
	}
	if answer := f.press(t, "ask_stop:"+id, true); !strings.Contains(answer, "Stop **A film**?") || !strings.Contains(answer, "message on their screen") || !strings.Contains(answer, `"custom_id":"stop:`+id) || len(up.seen()) != 0 {
		t.Fatal(answer, up.seen())
	}
	// A press Discord no longer waits for does nothing.
	f.discord.set(func() { f.discord.refuse = 404 })
	s, _ := readDiscordBotSettings(t.Context(), f.store.reader)
	f.app.answerDiscordPress(t.Context(), f.app.discordBotClient(botFixtureToken), discordbot.Press{ID: "1", Token: "old", Application: s.ApplicationID, Guild: botGuild, Channel: botChannel, User: botPresser, Button: "stop:" + id, Private: true})
	f.discord.set(func() { f.discord.refuse = 0 })
	if calls := up.seen(); len(calls) != 0 {
		t.Fatal(calls)
	}
	if answer := f.press(t, "stop:"+id, true); !strings.Contains(answer, "The stream was stopped") || !strings.Contains(answer, `"components":[]`) {
		t.Fatal(answer)
	}
	var actor, details string
	if err := f.store.reader.QueryRow("SELECT actor_uuid,details FROM audit_events WHERE action='stream.terminate'").Scan(&actor, &details); err != nil || actor != owner.UUID || !strings.Contains(details, `"from":"discord"`) || !strings.Contains(details, `"outcome":"terminated"`) {
		t.Fatal(err, actor, details)
	}
	if len(up.seen()) != 2 || up.text != "MUM: "+discordStopped {
		t.Fatal(up.seen(), up.text)
	}
}

func TestDiscordBotAnswersPressesWhileItRuns(t *testing.T) {
	f := newBotFixture(t)
	f.setToken(t)
	f.call(t, "PUT", "", f.body(t, false, []int64{f.server}, nil, "statistics"), 200)
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); f.app.runDiscordBotLoop(ctx) }()
	defer func() { stop(); <-done }()
	s := discordBotSettings{}
	waitUntil(t, "connected with a message", func() bool {
		s, _ = readDiscordBotSettings(t.Context(), f.store.reader)
		state, _, _, _ := f.app.discordBot.status()
		return state == discordBotConnected && s.messageID != ""
	})
	event, _ := json.Marshal(map[string]any{"op": 0, "t": "INTERACTION_CREATE", "s": 2, "d": map[string]any{"id": "7", "application_id": s.ApplicationID, "type": 3, "token": "t", "guild_id": botGuild, "channel_id": botChannel,
		"member": map[string]any{"user": map[string]any{"id": botPresser}}, "message": map[string]any{"id": s.messageID, "flags": 0}, "data": map[string]any{"custom_id": "statistics:" + strconv.Itoa(discordPeriod)}}})
	f.discord.mu.Lock()
	conn := f.discord.conn
	f.discord.mu.Unlock()
	if err := conn.Write(t.Context(), websocket.MessageText, event); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "an answer", func() bool {
		f.discord.mu.Lock()
		defer f.discord.mu.Unlock()
		return len(f.discord.answers) == 2 && strings.Contains(f.discord.answers[1], "Last 30 days")
	})
}
