package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"app/server/discordbot"

	"github.com/coder/websocket"
)

const botReviewChannel = botOtherChannel

// allowRequests turns requests on, with a member who may use them and has
// linked the Discord account that presses. It returns the member.
func (f botFixture) allowRequests(t *testing.T, review string, permissions ...string) (token, user string) {
	t.Helper()
	newTMDBFixture(t, f.app)
	token, user = requestMember(t, f.app, f.store, f.ownerToken, "june", permissions...)
	f.setToken(t)
	f.saveRequests(t, map[string]any{"enabled": true, "discord_server_id": botGuild, "channel_id": botChannel, "review_channel_id": review}, 200)
	f.link(t, user)
	return token, user
}

func (f botFixture) saveRequests(t *testing.T, requests map[string]any, want int) map[string]any {
	t.Helper()
	return f.call(t, "PUT", "", map[string]any{"revision": f.revision(t), "enabled": true, "requests": requests}, want)
}

// requestRound does what the worker does for requests.
func (f botFixture) requestRound(t *testing.T, want string) {
	t.Helper()
	s, err := readDiscordBotSettings(t.Context(), f.store.reader)
	if err != nil {
		t.Fatal(err)
	}
	f.app.refreshDiscordRequests(t.Context(), f.app.discordBotClient(botFixtureToken), s, time.Now(), true)
	if problem := f.app.discordBot.requestsStatus(); problem != want {
		t.Fatal(problem)
	}
}

func (f botFixture) typed(t *testing.T, text string) string {
	t.Helper()
	return f.pressed(t, discordbot.Press{ID: "1", Token: "press-token", Application: discordFixtureClient, Guild: botGuild, Channel: botChannel, User: botPresser, Command: "request", Word: "movie", Text: text})
}

// words gives a command with the word after it.
func (f botFixture) words(t *testing.T, command, word, text string) string {
	t.Helper()
	return f.pressed(t, discordbot.Press{ID: "1", Token: "press-token", Application: discordFixtureClient, Guild: botGuild, Channel: botChannel, User: botPresser, Command: command, Word: word, Text: text})
}

// offers are the words of a command in Discord, or nothing without it.
func (f botFixture) offers(t *testing.T, command string) string {
	t.Helper()
	f.discord.mu.Lock()
	defer f.discord.mu.Unlock()
	words := []string{}
	for _, one := range f.discord.commands {
		if one["name"] == command {
			for _, option := range one["options"].([]any) {
				words = append(words, option.(map[string]any)["name"].(string))
			}
		}
	}
	return strings.Join(words, " ")
}

func (f botFixture) chose(t *testing.T, button string, values ...string) string {
	t.Helper()
	return f.pressed(t, discordbot.Press{ID: "1", Token: "press-token", Application: discordFixtureClient, Guild: botGuild, Channel: botChannel, User: botPresser, Button: button, Values: values, Private: true})
}

// decides presses a button of the only message in the helpers' channel.
func (f botFixture) decides(t *testing.T, button string) string {
	t.Helper()
	var message string
	if err := f.store.reader.QueryRow("SELECT message_id FROM discord_review_messages").Scan(&message); err != nil {
		t.Fatal(err)
	}
	return f.pressed(t, discordbot.Press{ID: "1", Token: "press-token", Application: discordFixtureClient, Guild: botGuild, Channel: botReviewChannel, User: botPresser, Button: button, Message: message})
}

func requestStatuses(t *testing.T, s *Store) string {
	t.Helper()
	var status string
	if err := s.reader.QueryRow("SELECT coalesce(group_concat(status),'') FROM media_requests").Scan(&status); err != nil {
		t.Fatal(err)
	}
	return status
}

func has(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(text, part) {
			t.Fatalf("no %q in %s", part, text)
		}
	}
}

func TestDiscordBotSaysWhetherAccountsCanBeLinked(t *testing.T) {
	f := newBotFixture(t)
	ready := func() any { return f.call(t, "GET", "", nil, 200)["requests"].(map[string]any)["linking_ready"] }
	if ready() != false {
		t.Fatal("Discord isn't set up yet")
	}
	activityExec(t, f.store, `UPDATE discord_settings SET client_id='123456789012345678',client_secret='x',verified_at='2026-12-28T10:00:00Z',oauth_enabled=1,redirect_uri_invite='https://mum.example/api/discord/callback'`)
	if ready() != true {
		t.Fatal("accounts can be linked")
	}
	activityExec(t, f.store, "UPDATE discord_settings SET sign_in_waiting=1")
	if ready() != false {
		t.Fatal("an administrator hasn't allowed it yet")
	}
	activityExec(t, f.store, "UPDATE discord_settings SET sign_in_waiting=0,redirect_uri_invite=NULL")
	if ready() != false {
		t.Fatal("Discord has no address to send people back to")
	}
}

func TestDiscordRequestSettingsAreChecked(t *testing.T) {
	f := newBotFixture(t)
	f.setToken(t)
	view := f.saveRequests(t, map[string]any{"enabled": true, "discord_server_id": botGuild}, 200)["requests"].(map[string]any)
	// Discover is off here, so there is nothing to request.
	if view["enabled"] != true || view["channel"] != nil || view["review_channel"] != nil || view["discord_server"].(map[string]any)["id"] != botGuild || view["problem"] != "requests_off" {
		t.Fatal(view)
	}
	for code, requests := range map[string]map[string]any{
		"DISCORD_SERVER_REQUIRED":  {"enabled": true},
		"INVALID_DISCORD_REQUESTS": {"enabled": true, "discord_server_id": botGuild, "channel_id": botChannel, "review_channel_id": botChannel},
	} {
		if e := f.saveRequests(t, requests, 400); e["code"] != code {
			t.Fatal(e)
		}
	}
	for _, requests := range []map[string]any{{"discord_server_id": "x"}, {"channel_id": botChannel}} {
		if e := f.saveRequests(t, requests, 400); e["code"] != "INVALID_DISCORD_REQUESTS" {
			t.Fatal(e)
		}
	}
	if e := f.saveRequests(t, map[string]any{"enabled": true, "discord_server_id": botGuild, "channel_id": botVoiceChannel}, 422); e["code"] != "DISCORD_CHANNEL_UNKNOWN" {
		t.Fatal(e)
	}
}

func TestRequestingFromDiscordFollowsMUM(t *testing.T) {
	f := newBotFixture(t)
	_, user := f.allowRequests(t, "", "request_movies")
	answer := f.typed(t, "  the   matrix ")
	has(t, answer, "The Matrix \\\\(1999\\\\)", "A hacker learns the truth", "Not requested", `"label":"The Matrix (1999)"`, `"custom_id":"title:movie:603:1:the matrix"`, `"custom_id":"title:movie:10378:1:the matrix"`, "https://image.tmdb.org/", "https://www.themoviedb.org/movie/603")
	if strings.Contains(answer, "ask:") || strings.Contains(answer, "Next page") {
		t.Fatal(answer)
	}
	has(t, f.chose(t, "title:movie:603:1:the matrix"), `"custom_id":"ask:movie:603"`, `"custom_id":"titles:movie:1:the matrix"`, "March 31, 1999", "2 h 16 min", "8.2 of 10", "Action")
	has(t, f.chose(t, "titles:movie:1:the matrix"), `"custom_id":"title:movie:603:1:the matrix"`)
	for _, answer := range []string{f.words(t, "request", "show", "Thrones"), f.chose(t, "title:tv:1399:1:the matrix"), f.chose(t, "ask:tv:1399")} {
		has(t, answer, "can't request shows")
	}
	has(t, f.words(t, "request", "music", "blonde"), "no requests for albums")
	for _, word := range []string{"", "tv", "album"} {
		has(t, f.words(t, "request", word, "matrix"), "no longer does anything")
	}
	has(t, f.words(t, "issue", "movie", "matrix"), "no longer does anything")

	press := discordbot.Press{ID: "1", Token: "press-token", Application: discordFixtureClient, Guild: botGuild, Channel: botChannel, User: botPresser, Command: "request", Word: "movie", Text: "matrix"}
	elsewhere, other, stranger := press, press, press
	elsewhere.Channel, other.Guild, stranger.User = botOtherChannel, "1", "423456789012345670"
	has(t, f.pressed(t, elsewhere), "only works in ", "#"+botChannel)
	has(t, f.pressed(t, other), "no longer does anything")
	has(t, f.pressed(t, stranger), "Link your Discord account")
	for _, button := range []string{"ask:movie:0", "ask:album:1", "ask:movie:603:1", "ask:x", "titles:x", "titles:movie:0:x", "titles:movie:1:", "titles:1:matrix", "follow:movie:603", "follow:x", "title:movie:603:x", "title:album:1", "seasons:tv:1399", "approve:1"} {
		if answer := f.chose(t, button); strings.Contains(answer, "Requested") {
			t.Fatal(button, answer)
		}
	}
	if status := requestStatuses(t, f.store); status != "" {
		t.Fatal(status)
	}

	has(t, f.chose(t, "ask:movie:603"), "✅ Requested", "Pending", `"components":[]`)
	var by, told string
	if err := f.store.reader.QueryRow("SELECT r.requested_by,p.told FROM media_requests r JOIN discord_request_people p ON p.request_id=r.id WHERE r.status='pending'").Scan(&by, &told); err != nil || by != user || told != "pending" {
		t.Fatal(by, told, err)
	}
	has(t, f.chose(t, "ask:movie:603"), "already requested this")
	if answer := f.chose(t, "title:movie:603"); strings.Contains(answer, "ask:movie") {
		t.Fatal(answer)
	}
	// Nobody else can do anything with it once the account is closed.
	activityExec(t, f.store, "UPDATE user_accounts SET is_active=0 WHERE uuid=?", user)
	has(t, f.typed(t, "matrix"), "Link your Discord account")
}

func TestRequestLimitsCountInDiscord(t *testing.T) {
	f := newBotFixture(t)
	f.allowRequests(t, "", "request_movies", "request_series")
	activityExec(t, f.store, "UPDATE request_limit_defaults SET movie_limit=1,movie_days=7,season_limit=1,season_days=7")
	has(t, f.chose(t, "title:movie:603"), "1 of 1 movie in 7 days")
	has(t, f.chose(t, "ask:movie:603"), "✅ Requested", "0 of 1 movie")
	has(t, f.chose(t, "ask:movie:10378"), "limited to 1 movie")
	if status := requestStatuses(t, f.store); status != "pending" {
		t.Fatal(status)
	}
}

func TestSeasonsAreChosenInDiscord(t *testing.T) {
	f := newBotFixture(t)
	f.allowRequests(t, "", "request_series")
	show := f.chose(t, "title:tv:1399:1:thrones")
	has(t, show, `"custom_id":"seasons:tv:1399:1:thrones"`, "Request every season", `"label":"Season 1"`)
	picked := f.chose(t, "seasons:tv:1399:1:thrones", "1")
	has(t, picked, `"custom_id":"titles:tv:1:thrones"`, `"custom_id":"ask:tv:1399:1"`, "Request 1 season", "Chosen")
	has(t, f.chose(t, "ask:tv:1399:1"), "✅ Requested")
	var seasons string
	if err := f.store.reader.QueryRow("SELECT group_concat(season_number) FROM media_request_seasons").Scan(&seasons); err != nil || seasons != "1" {
		t.Fatal(seasons, err)
	}
	if again := f.chose(t, "seasons:tv:1399", "1"); strings.Contains(again, "ask:tv:1399:1") {
		t.Fatal(again)
	}
}

func TestHelpersDecideInDiscord(t *testing.T) {
	f := newBotFixture(t)
	token, user := f.allowRequests(t, botReviewChannel, "request_movies", "request_series")
	f.requestRound(t, "")
	if len(f.discord.commands) != 1 || len(f.discord.shown()) != 0 {
		t.Fatal(f.discord.commands, f.discord.shown())
	}
	f.chose(t, "ask:movie:603")
	f.requestRound(t, "")
	f.requestRound(t, "")
	posted := f.discord.shownIn(botReviewChannel)
	if len(posted) != 1 || len(f.discord.commands) != 1 {
		t.Fatal(posted, f.discord.commands)
	}
	has(t, posted[0], "Movie, requested by june", "Pending", "Stand-in", `"custom_id":"approve:1"`, `"custom_id":"decline:1"`)

	// Seeing the channel isn't enough.
	has(t, f.decides(t, "approve:1"), "Review Requests")
	has(t, f.chose(t, "approve:1"), "already decided")
	if status := requestStatuses(t, f.store); status != "pending" {
		t.Fatal(status)
	}
	_, robin := requestMember(t, f.app, f.store, f.ownerToken, "robin", "review_requests")
	f.link(t, robin)
	// What changed since it was posted is shown first.
	activityExec(t, f.store, "UPDATE media_requests SET revision=revision+1")
	has(t, f.decides(t, "approve:1"), "just changed")
	f.requestRound(t, "")
	has(t, f.decides(t, "approve:1"), "was approved")
	has(t, f.decides(t, "decline:1"), "just changed")
	var actor string
	if err := f.store.reader.QueryRow("SELECT actor_uuid FROM audit_events WHERE action='request.approve'").Scan(&actor); err != nil || actor != robin {
		t.Fatal(actor, err)
	}

	// The person who asked hears it from the bot, and only them.
	activityExec(t, f.store, "UPDATE user_accounts SET discord_user_id=NULL WHERE uuid=?", robin)
	f.link(t, user)
	f.requestRound(t, "")
	f.requestRound(t, "")
	posted, direct := f.discord.shownIn(botReviewChannel), f.discord.shownIn("direct-"+botPresser)
	if len(posted) != 1 || len(direct) != 1 {
		t.Fatal(posted, direct)
	}
	has(t, posted[0], "Approved by robin", `"components":[]`)
	has(t, direct[0], "The Matrix", "was approved")
	activityExec(t, f.store, "UPDATE media_requests SET status='completed',revision=revision+1")
	f.requestRound(t, "")
	f.requestRound(t, "")
	if direct = f.discord.shownIn("direct-" + botPresser); len(direct) != 2 || !strings.Contains(direct[1], "ready to watch") {
		t.Fatal(direct)
	}

	// A request made in MUM is posted too, and goes when it is cancelled.
	if w := request(f.app, token, map[string]any{"media_type": "tv", "tmdb_id": 1399, "seasons": []int{1}}); w.Code != 201 {
		t.Fatal(w.Body)
	}
	f.requestRound(t, "")
	if posted = f.discord.shownIn(botReviewChannel); len(posted) != 2 || !strings.Contains(posted[1], "TV show, requested by june") {
		t.Fatal(posted)
	}
	if w := apiRequest(f.app, "DELETE", "/api/requests/2", token, nil, nil); w.Code >= 300 {
		t.Fatal(w.Body)
	}
	f.requestRound(t, "")
	if posted = f.discord.shownIn(botReviewChannel); len(posted) != 1 {
		t.Fatal(posted)
	}
	if direct = f.discord.shownIn("direct-" + botPresser); len(direct) != 2 {
		t.Fatal(direct)
	}
}

func TestDeclinedInMUMIsToldInDiscord(t *testing.T) {
	f := newBotFixture(t)
	f.allowRequests(t, botReviewChannel, "request_movies")
	f.chose(t, "ask:movie:603")
	f.requestRound(t, "")
	if w := apiRequest(f.app, "POST", "/api/admin-requests/1/decline", f.ownerToken, map[string]any{"revision": 1, "reason": "Not *this* one"}, nil); w.Code != 200 {
		t.Fatal(w.Body)
	}
	f.requestRound(t, "")
	has(t, f.discord.shownIn(botReviewChannel)[0], "Declined by", `"components":[]`)
	has(t, f.discord.shownIn("direct-" + botPresser)[0], `was declined: Not \\*this\\* one`)
	var left int
	if err := f.store.reader.QueryRow("SELECT (SELECT count(*) FROM discord_request_people)+(SELECT count(*) FROM discord_review_messages)").Scan(&left); err != nil || left != 0 {
		t.Fatal(left, err)
	}
	// Whoever takes no messages is left alone, and nothing is reported broken.
	f.discord.set(func() { f.discord.noDirect = true })
	has(t, f.chose(t, "ask:movie:603"), "✅ Requested")
	activityExec(t, f.store, "UPDATE media_requests SET status='approved' WHERE status='pending'")
	f.requestRound(t, "")
	if err := f.store.reader.QueryRow("SELECT count(*) FROM discord_request_people").Scan(&left); err != nil || left != 0 {
		t.Fatal(left, err)
	}
}

func TestDiscordRequestsAreTakenAway(t *testing.T) {
	f := newBotFixture(t)
	token, _ := f.allowRequests(t, "", "request_movies", "request_series")
	// Requests from before stay in MUM.
	if w := request(f.app, token, movieRequest); w.Code != 201 {
		t.Fatal(w.Body)
	}
	f.saveRequests(t, map[string]any{"enabled": true, "discord_server_id": botGuild, "review_channel_id": botReviewChannel}, 200)
	f.requestRound(t, "")
	if shown := f.discord.shown(); len(shown) != 0 {
		t.Fatal(shown)
	}
	f.chose(t, "ask:tv:1399:1")
	f.requestRound(t, "")
	if shown := f.discord.shownIn(botReviewChannel); len(shown) != 1 {
		t.Fatal(shown)
	}
	// Someone deleted the command; it comes back.
	f.discord.set(func() { clear(f.discord.commands) })
	f.requestRound(t, "")
	if len(f.discord.commands) != 1 {
		t.Fatal(f.discord.commands)
	}
	f.saveRequests(t, map[string]any{"discord_server_id": botGuild, "review_channel_id": botReviewChannel}, 200)
	has(t, f.typed(t, "matrix"), "no longer does anything")
	for range 2 {
		f.app.removeDiscordRequests(t.Context(), f.app.discordBotClient(botFixtureToken), discordFixtureClient)
	}
	if len(f.discord.commands) != 0 || len(f.discord.shown()) != 0 || f.offers(t, "request") != "" || requestStatuses(t, f.store) != "pending,pending" {
		t.Fatal(f.discord.commands, f.discord.shown())
	}
	calls := len(f.discord.calls)
	f.app.removeDiscordRequests(t.Context(), f.app.discordBotClient(botFixtureToken), discordFixtureClient)
	if len(f.discord.calls) != calls {
		t.Fatal(f.discord.calls[calls:])
	}
}

func TestAChannelTheBotCannotUseIsReported(t *testing.T) {
	f := newBotFixture(t)
	f.allowRequests(t, botReviewChannel, "request_movies")
	f.chose(t, "ask:movie:603")
	f.discord.set(func() { f.discord.refuse = 403 })
	f.requestRound(t, "no_access")
	f.discord.set(func() { f.discord.refuse = 0 })
	f.requestRound(t, "")
	if !slices.ContainsFunc(f.discord.shown(), func(m string) bool { return strings.Contains(m, "The Matrix") }) {
		t.Fatal(f.discord.shown())
	}
}

func TestRequestsAreAnsweredWhileTheBotRuns(t *testing.T) {
	f := newBotFixture(t)
	f.allowRequests(t, botReviewChannel, "request_movies")
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); f.app.runDiscordBotLoop(ctx) }()
	defer func() { stop(); <-done }()
	waitUntil(t, "connected with a command", func() bool {
		state, _, _, _ := f.app.discordBot.status()
		f.discord.mu.Lock()
		defer f.discord.mu.Unlock()
		return state == discordBotConnected && len(f.discord.commands) == 1
	})
	f.discord.mu.Lock()
	conn, before := f.discord.conn, len(f.discord.answers)
	f.discord.mu.Unlock()
	send := func(sequence, kind int, data, message map[string]any) {
		t.Helper()
		event := map[string]any{"id": "7", "application_id": discordFixtureClient, "type": kind, "token": "t", "guild_id": botGuild, "channel_id": botChannel,
			"member": map[string]any{"user": map[string]any{"id": botPresser}}, "data": data}
		if message != nil {
			event["message"] = message
		}
		raw, _ := json.Marshal(map[string]any{"op": 0, "t": "INTERACTION_CREATE", "s": sequence, "d": event})
		if err := conn.Write(t.Context(), websocket.MessageText, raw); err != nil {
			t.Fatal(err)
		}
	}
	answered := func(text string) func() bool {
		return func() bool {
			f.discord.mu.Lock()
			defer f.discord.mu.Unlock()
			return len(f.discord.answers) > before && strings.Contains(strings.Join(f.discord.answers[before:], "\n"), text)
		}
	}
	send(2, 2, map[string]any{"name": "request", "options": []map[string]any{{"name": "movie", "type": 1, "options": []map[string]any{{"name": "title", "type": 3, "value": "matrix"}}}}}, nil)
	waitUntil(t, "the title", answered(`"custom_id":"title:movie:603:1:matrix"`))
	send(3, 3, map[string]any{"custom_id": "ask:movie:603", "component_type": 2}, map[string]any{"id": "8", "flags": 64})
	waitUntil(t, "the request", answered("✅ Requested"))
	// The helpers see it right away instead of at the next minute.
	waitUntil(t, "the message for helpers", func() bool { return len(f.discord.shownIn(botReviewChannel)) == 1 })
}

func TestSearchResultsHavePages(t *testing.T) {
	f := newBotFixture(t)
	f.allowRequests(t, "", "request_movies")
	results := []map[string]any{{"media_type": "movie", "id": 1, "title": "Alien 1"}}
	for id := range 12 {
		results = append(results, map[string]any{"media_type": "movie", "id": id + 1, "title": "Alien " + strconv.Itoa(id+1), "release_date": "1979-05-25", "overview": strings.Repeat("*long* ", 200)})
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		found := results
		if r.URL.Query().Get("query") == "only" {
			found = results[2:3]
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"page": 1, "total_pages": 1, "results": found})
	}))
	defer server.Close()
	f.app.tmdb.base = server.URL
	query := strings.Repeat("alien ", 20)
	page := func(answer string) (text string, titles, buttons int) {
		t.Helper()
		var m struct {
			Content    string
			Embeds     []struct{ Title, Description string }
			Components []struct {
				Components []struct {
					ID string `json:"custom_id"`
				}
			}
		}
		_, body, _ := strings.Cut(answer, "@original ")
		if err := json.Unmarshal([]byte(body), &m); err != nil {
			t.Fatal(err, answer)
		}
		seen, length := map[string]bool{}, liveLength(m.Content)
		for _, row := range m.Components {
			for _, button := range row.Components {
				if len(button.ID) > 100 || seen[button.ID] {
					t.Fatal("Discord refuses this button", button.ID)
				}
				seen[button.ID] = true
			}
		}
		for _, embed := range m.Embeds {
			length += liveLength(embed.Title) + liveLength(embed.Description)
		}
		if length > liveEmbedLimit || len(m.Components) > 5 {
			t.Fatal("too much for one message", length)
		}
		return m.Content, len(m.Embeds), len(seen)
	}
	for number, want := range map[int][2]int{1: {5, 6}, 2: {5, 7}, 3: {2, 3}, 99: {2, 3}} {
		answer := f.chose(t, "titles:movie:"+strconv.Itoa(number)+":"+discordQuery("movie", query))
		text, titles, buttons := page(answer)
		if titles != want[0] || buttons != want[1] || !strings.Contains(text, "page "+strconv.Itoa(min(number, 3))+" of 3") {
			t.Fatal(number, text, titles, buttons)
		}
	}
	if text, titles, _ := page(f.typed(t, query)); titles != 5 || !strings.Contains(text, "page 1 of 3") {
		t.Fatal(text, titles)
	}
}
