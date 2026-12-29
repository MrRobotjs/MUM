package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

const (
	botFixtureToken = "fixture.discord-bot.token-1234567890"
	botChannel      = "323456789012345678"
	botOtherChannel = "323456789012345679"
	botVoiceChannel = "323456789012345680"
	botGuild        = "223456789012345678"
	botUser         = "623456789012345678"
)

// fakeDiscord is Discord as the bot sees it: one server with two text channels
// and one voice channel.
type fakeDiscord struct {
	*httptest.Server
	mu       sync.Mutex
	app      string
	refuse   int // answers posts and edits with this status
	messages map[string]map[string]any
	order    []string
	calls    []string
	watching []string
	answers  []string // to pressed buttons
	conn     *websocket.Conn
	channels []*fakeChannel // made by the bot
	noAccess bool           // to channels
	renames  int            // answers renames with this status
	commands map[string]map[string]any
	places   map[string]string // the channel of each message
	noDirect bool              // nobody takes direct messages
}

type fakeChannel struct {
	ID         string           `json:"id"`
	Type       int              `json:"type"`
	Name       string           `json:"name"`
	Parent     string           `json:"parent_id"`
	Position   int              `json:"position"`
	Overwrites []map[string]any `json:"permission_overwrites"`
}

func newFakeDiscord(t *testing.T, a *App) *fakeDiscord {
	t.Helper()
	f := &fakeDiscord{app: discordFixtureClient, messages: map[string]map[string]any{}, commands: map[string]map[string]any{}, places: map[string]string{}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			f.gateway(w, r)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		// Answers to a button carry the button's own token, never the bot's.
		if strings.HasPrefix(r.URL.Path, "/interactions/") || strings.HasPrefix(r.URL.Path, "/webhooks/") {
			var body bytes.Buffer
			_, _ = body.ReadFrom(r.Body)
			if r.Header.Get("Authorization") != "" || f.refuse != 0 {
				http.Error(w, `{"code":10062}`, 404)
				return
			}
			f.answers = append(f.answers, r.Method+" "+r.URL.Path+" "+body.String())
			w.WriteHeader(204)
			return
		}
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bot "+botFixtureToken) {
			http.Error(w, `{"message":"401: Unauthorized","code":0}`, 401)
			return
		}
		f.calls = append(f.calls, r.Method+" "+r.URL.Path)
		answer := func(body string) { _, _ = w.Write([]byte(body)) }
		channel, message, isMessage := strings.Cut(strings.TrimPrefix(r.URL.Path, "/channels/"), "/messages")
		commands := "/applications/" + f.app + "/guilds/" + botGuild + "/commands"
		switch {
		case r.URL.Path == commands && r.Method == "POST":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			id := "command-" + itoa(int64(len(f.calls)))
			for other, command := range f.commands {
				if command["name"] == body["name"] {
					delete(f.commands, other)
				}
			}
			f.commands[id] = body
			answer(`{"id":"` + id + `"}`)
		case strings.HasPrefix(r.URL.Path, commands+"/"):
			id := strings.TrimPrefix(r.URL.Path, commands+"/")
			if f.commands[id] == nil {
				http.Error(w, `{"message":"Unknown application command","code":10063}`, 404)
				return
			}
			if r.Method == "DELETE" {
				delete(f.commands, id)
			}
			answer(`{}`)
		case r.URL.Path == "/users/@me/channels":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			answer(`{"id":"direct-` + body["recipient_id"] + `"}`)
		case f.noDirect && strings.HasPrefix(channel, "direct-"):
			http.Error(w, `{"message":"Cannot send messages to this user","code":50007}`, 403)
		case r.URL.Path == "/applications/@me":
			answer(`{"id":"` + f.app + `","name":"Home bot"}`)
		case r.URL.Path == "/gateway/bot":
			answer(`{"url":"ws` + strings.TrimPrefix(f.URL, "http") + `"}`)
		case r.URL.Path == "/users/@me/guilds":
			answer(`[{"id":"` + botGuild + `","name":"Movie *Night*"}]`)
		case r.URL.Path == "/guilds/"+botGuild:
			answer(`{"id":"` + botGuild + `","name":"Movie *Night*"}`)
		case r.URL.Path == "/users/@me":
			answer(`{"id":"` + botUser + `"}`)
		case f.noAccess && (r.Method == "POST" && !isMessage || r.Method == "PATCH" && !isMessage):
			http.Error(w, `{"message":"Missing Permissions","code":50013}`, 403)
		case r.URL.Path == "/guilds/"+botGuild+"/channels" && r.Method == "POST":
			made := &fakeChannel{ID: "52345678901234" + itoa(int64(1000+len(f.calls)))}
			_ = json.NewDecoder(r.Body).Decode(made)
			f.channels = append(f.channels, made)
			answer(`{"id":"` + made.ID + `"}`)
		case r.URL.Path == "/guilds/"+botGuild+"/channels" && len(f.channels) > 0:
			_ = json.NewEncoder(w).Encode(f.channels)
		case !isMessage && f.made(channel) != nil && r.Method == "PATCH":
			change := map[string]string{}
			_ = json.NewDecoder(r.Body).Decode(&change)
			if f.renames != 0 && change["name"] != "" {
				http.Error(w, `{"retry_after":400}`, f.renames)
				return
			}
			one := f.made(channel)
			one.Name, one.Parent = cmp.Or(change["name"], one.Name), cmp.Or(change["parent_id"], one.Parent)
			answer(`{}`)
		case !isMessage && f.made(channel) != nil && r.Method == "DELETE":
			f.channels = slices.DeleteFunc(f.channels, func(c *fakeChannel) bool { return c.ID == channel })
			answer(`{}`)
		case r.URL.Path == "/guilds/"+botGuild+"/channels":
			answer(`[{"id":"` + botChannel + `","type":0,"position":0,"name":"media-status"},{"id":"` + botVoiceChannel + `","type":2,"position":1,"name":"Talk"}]`)
		case isMessage && f.refuse != 0 && r.Method != "DELETE":
			http.Error(w, `{"code":50001,"retry_after":120}`, f.refuse)
		case isMessage && r.Method == "POST":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			id := "42345678901234567" + itoa(int64(len(f.order)))
			f.messages[id], f.order, f.places[id] = body, append(f.order, id), channel
			answer(`{"id":"` + id + `"}`)
		case isMessage && f.messages[strings.TrimPrefix(message, "/")] == nil:
			http.Error(w, `{"message":"Unknown Message","code":10008}`, 404)
		case isMessage && r.Method == "PATCH":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			f.messages[strings.TrimPrefix(message, "/")] = body
			answer(`{}`)
		case isMessage && r.Method == "DELETE":
			delete(f.messages, strings.TrimPrefix(message, "/"))
			w.WriteHeader(204)
		case channel == botChannel, channel == botOtherChannel:
			answer(`{"id":"` + channel + `","type":0,"guild_id":"` + botGuild + `","name":"media-status"}`)
		case channel == botVoiceChannel:
			answer(`{"id":"` + channel + `","type":2,"guild_id":"` + botGuild + `","name":"Talk"}`)
		default:
			http.Error(w, `{"message":"Unknown Channel","code":10003}`, 404)
		}
	}))
	t.Cleanup(f.Close)
	a.DiscordAPI = f.URL
	return f
}

func (f *fakeDiscord) made(id string) *fakeChannel {
	if i := slices.IndexFunc(f.channels, func(c *fakeChannel) bool { return c.ID == id }); i >= 0 {
		return f.channels[i]
	}
	return nil
}

func (f *fakeDiscord) gateway(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()
	f.set(func() { f.conn = conn })
	_ = conn.Write(r.Context(), websocket.MessageText, []byte(`{"op":10,"d":{"heartbeat_interval":45000}}`))
	for {
		_, frame, err := conn.Read(r.Context())
		if err != nil {
			return
		}
		var m struct {
			Op   int
			Data struct {
				Activities []struct{ Name string }
			} `json:"d"`
		}
		_ = json.Unmarshal(frame, &m)
		if m.Op == 2 {
			_ = conn.Write(r.Context(), websocket.MessageText, []byte(`{"op":0,"t":"READY","s":1,"d":{"session_id":"s"}}`))
		}
		if m.Op == 3 && len(m.Data.Activities) == 1 {
			f.mu.Lock()
			f.watching = append(f.watching, m.Data.Activities[0].Name)
			f.mu.Unlock()
		}
	}
}

// shown is the text of the messages in the channel now.
func (f *fakeDiscord) shown() []string { return f.shownIn("") }

// shownIn is shown for one channel, or for all of them.
func (f *fakeDiscord) shownIn(channel string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	shown := []string{}
	for _, id := range f.order {
		if m := f.messages[id]; m != nil && (channel == "" || f.places[id] == channel) {
			var text bytes.Buffer
			encoder := json.NewEncoder(&text)
			encoder.SetEscapeHTML(false)
			_ = encoder.Encode(m)
			shown = append(shown, text.String())
		}
	}
	return shown
}

func (f *fakeDiscord) set(change func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change()
}

type botFixture struct {
	activityViewFixture
	discord *fakeDiscord
}

func newBotFixture(t *testing.T) botFixture {
	t.Helper()
	f := activityReadFixture(t)
	return botFixture{f, newFakeDiscord(t, f.app)}
}

func (f botFixture) call(t *testing.T, method, path string, body any, want int) map[string]any {
	t.Helper()
	w := apiRequest(f.app, method, "/api/settings/discord-bot"+path, f.ownerToken, body, nil)
	if w.Code != want || strings.Contains(w.Body.String(), botFixtureToken) {
		t.Fatal(method, path, w.Code, w.Body.String())
	}
	if want != 200 {
		var answer struct{ Error map[string]any }
		_ = json.Unmarshal(w.Body.Bytes(), &answer)
		return answer.Error
	}
	return responseData(t, w)
}

func (f botFixture) revision(t *testing.T) int64 {
	t.Helper()
	s, err := readDiscordBotSettings(t.Context(), f.store.reader)
	if err != nil {
		t.Fatal(err)
	}
	return s.Revision
}

func (f botFixture) setToken(t *testing.T) {
	t.Helper()
	f.call(t, "PUT", "/token", map[string]any{"revision": f.revision(t), "token": " " + botFixtureToken + " "}, 200)
}

func (f botFixture) body(t *testing.T, people bool, servers, libraries []int64, shows ...string) map[string]any {
	chosen := map[string]bool{}
	for _, name := range shows {
		chosen[name] = true
	}
	return map[string]any{"revision": f.revision(t), "enabled": true, "servers": servers, "libraries": libraries,
		"live_message": map[string]any{"enabled": true, "channel_id": botChannel, "show_people": people, "shows": chosen}}
}

// update brings the message up to date once, without the worker.
func (f botFixture) update(t *testing.T) error {
	t.Helper()
	s, err := readDiscordBotSettings(t.Context(), f.store.reader)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.app.updateLiveMessage(t.Context(), f.app.discordBotClient(botFixtureToken), s, time.Now())
	return err
}

func (f botFixture) message(t *testing.T) string {
	t.Helper()
	if err := f.update(t); err != nil {
		t.Fatal(err)
	}
	shown := f.discord.shown()
	if len(shown) != 1 {
		t.Fatal("not one message", shown)
	}
	return shown[0]
}

func TestDiscordBotTokenIsCheckedSealedAndNeverShown(t *testing.T) {
	f := newBotFixture(t)
	var logged bytes.Buffer
	f.app.logger = slog.New(slog.NewTextHandler(&logged, nil))
	start := f.call(t, "GET", "", nil, 200)
	if start["enabled"] != false || start["token_set"] != false || start["state"] != "off" || start["invite_url"] != nil || start["live_message"].(map[string]any)["channel"] != nil {
		t.Fatal(start)
	}
	if e := f.call(t, "PUT", "/token", map[string]any{"revision": 1, "token": "not a token at all, really"}, 400); e["code"] != "INVALID_DISCORD_TOKEN" {
		t.Fatal(e)
	}
	if e := f.call(t, "PUT", "/token", map[string]any{"revision": 1, "token": "another.token.that-discord-refuses"}, 422); e["code"] != "DISCORD_TOKEN_REFUSED" {
		t.Fatal(e)
	}
	saved := f.call(t, "PUT", "/token", map[string]any{"revision": 1, "token": botFixtureToken}, 200)
	if saved["token_set"] != true || saved["bot_name"] != "Home bot" || !strings.Contains(saved["invite_url"].(string), "client_id="+discordFixtureClient) || !strings.Contains(saved["invite_url"].(string), "permissions=19456") {
		t.Fatal(saved)
	}
	f.call(t, "PUT", "/token", map[string]any{"revision": 1, "token": botFixtureToken}, 409)
	s, _ := readDiscordBotSettings(t.Context(), f.store.reader)
	var audits string
	f.store.reader.QueryRow("SELECT group_concat(details) FROM audit_events WHERE action='settings.discord_bot.save'").Scan(&audits)
	if bytes.Contains(s.sealed, []byte("discord-bot")) || audits == "" || strings.Contains(audits+logged.String(), "fixture.discord-bot") {
		t.Fatal("the token can be read", audits, logged.String())
	}
	// Without its key file the token has to be pasted again.
	if err := os.Remove(filepath.Join(f.store.dataDir, "discord.key")); err != nil {
		t.Fatal(err)
	}
	if e := f.call(t, "GET", "/channels", nil, 409); e["code"] != "DISCORD_KEY_LOST" {
		t.Fatal(e)
	}
	f.setToken(t)
	servers := f.call(t, "GET", "/channels", nil, 200)["discord_servers"].([]any)
	channels := servers[0].(map[string]any)["channels"].([]any)
	if len(servers) != 1 || len(channels) != 1 || channels[0].(map[string]any)["id"] != botChannel {
		t.Fatal(servers)
	}
}

func TestDiscordBotSettingsAreChecked(t *testing.T) {
	f := newBotFixture(t)
	if e := f.call(t, "GET", "/channels", nil, 400); e["code"] != "DISCORD_TOKEN_REQUIRED" {
		t.Fatal(e)
	}
	if e := f.call(t, "PUT", "", map[string]any{"revision": 1, "enabled": true}, 400); e["code"] != "DISCORD_TOKEN_REQUIRED" {
		t.Fatal(e)
	}
	f.setToken(t)
	body := f.body(t, false, []int64{f.server}, nil, "status")
	live := body["live_message"].(map[string]any)
	for channel, want := range map[string]struct {
		status int
		code   string
	}{"": {400, "DISCORD_CHANNEL_REQUIRED"}, "general": {400, "INVALID_DISCORD_BOT"}, botVoiceChannel: {422, "DISCORD_CHANNEL_UNKNOWN"}, "999999999999999999": {422, "DISCORD_CHANNEL_UNKNOWN"}} {
		live["channel_id"] = channel
		if e := f.call(t, "PUT", "", body, want.status); e["code"] != want.code {
			t.Fatal(channel, e)
		}
	}
	live["channel_id"] = botChannel
	body["servers"] = []int64{f.server, 9999}
	f.call(t, "PUT", "", body, 409)
	if f.revision(t) != 2 {
		t.Fatal("a refused change was saved")
	}
	body["servers"] = []int64{f.server, f.server}
	saved := f.call(t, "PUT", "", body, 200)
	channel := saved["live_message"].(map[string]any)["channel"].(map[string]any)
	server := saved["servers"].([]any)[0].(map[string]any)
	if saved["enabled"] != true || saved["state"] != "connecting" || channel["name"] != "media-status" || channel["discord_server_name"] != "Movie *Night*" || server["chosen"] != true {
		t.Fatal(saved)
	}
	f.call(t, "PUT", "", body, 409)
	// A server that is removed leaves the choices too.
	activityExec(t, f.store, "INSERT INTO media_libraries(server_id,external_id,name,is_available) VALUES(?,'x','Films',1)", f.server)
	activityExec(t, f.store, "INSERT INTO discord_live_libraries SELECT id FROM media_libraries")
	activityExec(t, f.store, "DELETE FROM media_libraries")
	var left int
	if f.store.reader.QueryRow("SELECT count(*) FROM discord_live_libraries").Scan(&left); left != 0 {
		t.Fatal("a removed library stays chosen")
	}
}

func TestLiveMessageShowsOnlyWhatWasChosen(t *testing.T) {
	f := newBotFixture(t)
	f.setToken(t)
	activityExec(t, f.store, "INSERT INTO media_servers(server_nickname,service_type,url,last_status) VALUES('Secret box','jellyfin','http://hidden.invalid',1)")
	activityExec(t, f.store, "UPDATE media_servers SET last_status=1,server_nickname='Home `x` @everyone' WHERE id=?", f.server)
	activityExec(t, f.store, "INSERT INTO media_libraries(id,server_id,external_id,name,library_type,item_count,is_available) VALUES(71,?,'a','Films','movie',1234,1),(72,?,'b','Private films','movie',9,1)", f.server, f.server)
	activityExec(t, f.store, "UPDATE user_accounts SET local_username='sam@example.com' WHERE uuid=?", f.user)
	row := activityFixtureRow()
	row["UserId"], row["Client"], row["DeviceName"], row["RemoteEndPoint"] = f.service, "Swiftfin", "Sam's iPhone", "203.0.113.9"
	row["NowPlayingItem"].(map[string]any)["Name"] = "A ```film"
	applyDeviceSnapshot(t, f.activityViewFixture, row)

	f.call(t, "PUT", "", f.body(t, false, nil, nil, "status", "streams"), 200)
	if m := f.message(t); !strings.Contains(m, "Nothing is chosen") || strings.Contains(m, "Home") {
		t.Fatal(m)
	}
	f.call(t, "PUT", "", f.body(t, false, []int64{f.server}, []int64{71}, "library_totals"), 200)
	if m := f.message(t); !strings.Contains(m, "Films") || !strings.Contains(m, "1,234") || strings.Contains(m, "Private") || strings.Contains(m, "Home") || strings.Contains(m, "stream") {
		t.Fatal(m)
	}
	f.call(t, "PUT", "", f.body(t, false, []int64{f.server}, nil, "status", "streams", "transcoding", "bandwidth"), 200)
	m := f.message(t)
	for _, want := range []string{"1 stream, 0 transcoding, 0 Mbps", "🟢 Home \\\\`x\\\\` @\u200beveryone", "A '''film", "10%", "Swiftfin", `Movie \\*Night\\*`} {
		if !strings.Contains(m, want) {
			t.Error("missing", want, "in", m)
		}
	}
	for _, hidden := range []string{"Secret box", "iPhone", "203.0.113.9", "sam", "Films", "invalid"} {
		if strings.Contains(m, hidden) {
			t.Error("shows", hidden, m)
		}
	}
	f.call(t, "PUT", "", f.body(t, true, []int64{f.server}, nil, "streams"), 200)
	if m := f.message(t); !strings.Contains(m, ", sam") || strings.Contains(m, "example.com") || strings.Contains(m, "Servers") {
		t.Fatal(m)
	}
	// What a server last reported is not shown once it is out of date.
	activityExec(t, f.store, "UPDATE media_servers SET is_active=0 WHERE id=?", f.server)
	if m := f.message(t); strings.Contains(m, "sam") || strings.Contains(m, "Home") {
		t.Fatal(m)
	}
}

func TestLiveMessageShowsDownloads(t *testing.T) {
	a, s, owner, queue, _ := stuckSetup(t)
	f := botFixture{activityViewFixture{app: a, store: s, ownerToken: owner}, newFakeDiscord(t, a)}
	f.setToken(t)
	queue.set(download(1, "one", map[string]any{"title": "Some.Film.2020.1080p.WEB-DL", "estimatedCompletionTime": time.Now().Add(25 * time.Minute).UTC().Format(time.RFC3339)}))
	f.call(t, "PUT", "", f.body(t, false, nil, nil, "downloads"), 200)
	if m := f.message(t); !strings.Contains(m, "Downloading") || !strings.Contains(m, "Some Film") || !strings.Contains(m, "50%") || !strings.Contains(m, "25 minutes left") {
		t.Fatal(m)
	}
	// An app that doesn't answer is left out.
	queue.Close()
	if m := f.message(t); strings.Contains(m, "Some Film") {
		t.Fatal(m)
	}
}

func TestLiveMessageStaysOneMessage(t *testing.T) {
	f := newBotFixture(t)
	f.setToken(t)
	f.call(t, "PUT", "", f.body(t, false, []int64{f.server}, nil, "status"), 200)
	f.message(t)
	f.message(t)
	if n := len(f.discord.order); n != 1 {
		t.Fatal("posted", n)
	}
	// Someone deletes it in Discord.
	f.discord.set(func() { clear(f.discord.messages) })
	f.message(t)
	// Settings that change while it is posted leave no second message.
	stale, _ := readDiscordBotSettings(t.Context(), f.store.reader)
	f.call(t, "PUT", "", f.body(t, false, []int64{f.server}, nil, "status", "streams"), 200)
	stale.messageID = ""
	if _, err := f.app.updateLiveMessage(t.Context(), f.app.discordBotClient(botFixtureToken), stale, time.Now()); err != nil || len(f.discord.shown()) != 1 {
		t.Fatal(err, f.discord.shown())
	}
	// Another channel, and turning it off, take the old one down.
	moved := f.body(t, false, []int64{f.server}, nil, "status")
	moved["live_message"].(map[string]any)["channel_id"] = botOtherChannel
	f.call(t, "PUT", "", moved, 200)
	if left := f.discord.shown(); len(left) != 0 {
		t.Fatal(left)
	}
	f.message(t)
	off := f.body(t, false, []int64{f.server}, nil, "status")
	off["enabled"] = false
	f.call(t, "PUT", "", off, 200)
	if left := f.discord.shown(); len(left) != 0 {
		t.Fatal(left)
	}
}

func TestLiveEmbedStaysWithinDiscordsLimits(t *testing.T) {
	s := discordBotSettings{GuildName: strings.Repeat("G", 100), ShowPeople: true, Shows: liveMessageShows{true, true, true, true, true, true, true}}
	long := strings.Repeat("_🎬", 80)
	snapshot := liveSnapshot{Now: time.Now()}
	for range 60 {
		snapshot.Servers = append(snapshot.Servers, liveServer{Name: long, OfflineSince: time.Now(), Libraries: []liveLibrary{{1, long, "movie", 1 << 40}}})
		snapshot.Servers[0].Online.Valid = true
		snapshot.Streams = append(snapshot.Streams, liveStream{Kind: "movie", Title: long, Person: long, Percent: 100, Player: long, Resolution: "4K", Bitrate: 1e8})
		snapshot.Downloads = append(snapshot.Downloads, liveDownload{long, 100, 100 * time.Hour})
	}
	message := liveMessage(s, snapshot)
	embed := message.Embed
	// Statistics, and one button for each stream that fits.
	if n := strings.Count(embed.Fields[2].Value, "```") / 2; len(message.Buttons) != n+1 || n < 1 {
		t.Fatal(n, message.Buttons)
	}
	total := liveLength(embed.Title) + liveLength(embed.Description) + liveLength(embed.Footer.Text)
	names := []string{}
	for _, field := range embed.Fields {
		names = append(names, field.Name)
		if liveLength(field.Value) > 1024 || liveLength(field.Name) > 256 || strings.Count(field.Value, "```")%2 != 0 || !strings.Contains(field.Value, " more") {
			t.Error(field.Name, liveLength(field.Value), field.Value)
		}
		total += liveLength(field.Name) + liveLength(field.Value)
	}
	if total > 6000 || liveLength(embed.Title) > 256 || strings.Join(names, ",") != "Servers,Libraries,Playing now,Downloading" || embed.Color != liveAmber {
		t.Fatal(total, names)
	}
}

func waitUntil(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(15 * time.Second); !done(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("never: " + what)
		}
	}
}

func TestDiscordBotRunsWhileItIsOn(t *testing.T) {
	f := newBotFixture(t)
	f.setToken(t)
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); f.app.runDiscordBotLoop(ctx) }()
	defer func() { stop(); <-done }()
	f.call(t, "PUT", "", f.body(t, false, []int64{f.server}, nil, "status", "streams"), 200)
	waitUntil(t, "connected with a message", func() bool {
		view := f.call(t, "GET", "", nil, 200)
		f.discord.mu.Lock()
		watching := strings.Join(f.discord.watching, ",")
		f.discord.mu.Unlock()
		return view["state"] == "connected" && view["live_message"].(map[string]any)["updated_at"] != nil && strings.Contains(watching, "1 stream")
	})
	for status, problem := range map[int]string{403: "no_access", 500: "unreachable", 400: "refused"} {
		f.discord.set(func() { f.discord.refuse = status })
		f.app.discordBot.changed()
		waitUntil(t, problem, func() bool {
			live := f.call(t, "GET", "", nil, 200)["live_message"].(map[string]any)
			return live["problem"] == problem
		})
	}
	f.discord.set(func() { f.discord.refuse = 0 })
	off := f.body(t, false, []int64{f.server}, nil)
	off["enabled"] = false
	f.call(t, "PUT", "", off, 200)
	waitUntil(t, "off", func() bool { state, _, _, _ := f.app.discordBot.status(); return state == discordBotOff })
	if left := f.discord.shown(); len(left) != 0 {
		t.Fatal(left)
	}
	// Turned on with its key gone, it says so instead of trying.
	if err := os.Remove(filepath.Join(f.store.dataDir, "discord.key")); err != nil {
		t.Fatal(err)
	}
	f.call(t, "PUT", "", f.body(t, false, nil, nil), 200)
	waitUntil(t, "key lost", func() bool {
		view := f.call(t, "GET", "", nil, 200)
		return view["state"] == "stopped" && view["problem"] == "key_lost"
	})
}

// A rate limit is waited out and isn't shown as a problem.
func TestLiveMessageWaitsOutARateLimit(t *testing.T) {
	f := newBotFixture(t)
	f.setToken(t)
	f.call(t, "PUT", "", f.body(t, false, []int64{f.server}, nil, "status"), 200)
	f.discord.refuse = 429
	s, _ := readDiscordBotSettings(t.Context(), f.store.reader)
	connection := f.app.openDiscordConnection(t.Context(), botFixtureToken, discordFixtureClient)
	defer connection.stop()
	if wait := f.app.refreshLiveMessage(t.Context(), connection, s); wait != 2*time.Minute {
		t.Fatal(wait)
	}
	if _, _, problem, _ := f.app.discordBot.status(); problem != "" {
		t.Fatal(problem)
	}
}
