package main

import (
	"context"
	"strings"
	"testing"
	"time"
)

func (f botFixture) channelBody(t *testing.T, layout string, servers, libraries []int64, shows ...string) map[string]any {
	chosen := map[string]bool{}
	for _, name := range shows {
		chosen[name] = true
	}
	return map[string]any{"revision": f.revision(t), "enabled": true, "statistics_channels": map[string]any{"enabled": true, "discord_server_id": botGuild, "layout": layout, "shows": chosen, "servers": servers, "libraries": libraries}}
}

func (f botFixture) round(t *testing.T, now time.Time) error {
	t.Helper()
	s, err := readDiscordBotSettings(t.Context(), f.store.reader)
	if err != nil {
		t.Fatal(err)
	}
	return f.app.updateStatisticsChannels(t.Context(), f.app.discordBotClient(botFixtureToken), s, now, true)
}

// sidebar is what Discord shows: categories with their channels indented.
func (f botFixture) sidebar() string {
	f.discord.mu.Lock()
	defer f.discord.mu.Unlock()
	lines := []string{}
	for _, category := range f.discord.channels {
		if category.Type == 4 {
			lines = append(lines, category.Name)
			for _, channel := range f.discord.channels {
				if channel.Parent == category.ID {
					lines = append(lines, " "+channel.Name)
				}
			}
		} else if f.discord.made(category.Parent) == nil {
			lines = append(lines, "loose "+category.Name)
		}
	}
	return strings.Join(lines, "\n")
}

func (f botFixture) shows(t *testing.T, want ...string) {
	t.Helper()
	if got := f.sidebar(); got != strings.Join(want, "\n") {
		t.Fatalf("got\n%s\nwant\n%s", got, strings.Join(want, "\n"))
	}
}

func newChannelFixture(t *testing.T) botFixture {
	t.Helper()
	f := newBotFixture(t)
	f.setToken(t)
	activityExec(t, f.store, "INSERT INTO media_servers(id,server_nickname,service_type,url,last_status) VALUES(901,'Attic','jellyfin','http://attic.invalid',0),(902,'Secret box','jellyfin','http://hidden.invalid',1)")
	activityExec(t, f.store, "UPDATE media_servers SET last_status=1,server_nickname='Home' WHERE id=?", f.server)
	activityExec(t, f.store, "INSERT INTO media_libraries(id,server_id,external_id,name,library_type,item_count,is_available) VALUES(71,?,'a','Films','movie',1234,1),(72,?,'b','Private films','movie',9,1),(73,901,'c','Anime','show',164,1)", f.server, f.server)
	return f
}

func TestStatisticsChannelsShowOnlyWhatWasChosen(t *testing.T) {
	f := newChannelFixture(t)
	now := time.Now()
	f.call(t, "PUT", "", f.channelBody(t, "one_category", nil, nil, "status", "streams"), 200)
	if err := f.round(t, now); err != nil || f.sidebar() != "" {
		t.Fatal(err, f.sidebar())
	}
	f.call(t, "PUT", "", f.channelBody(t, "one_category", []int64{f.server, 901}, []int64{71, 73}, "status", "streams", "transcoding", "bandwidth", "library_totals"), 200)
	if err := f.round(t, now); err != nil {
		t.Fatal(err)
	}
	f.shows(t, "📊 Media servers", " 🔴 Attic: Offline", " 🟢 Home: Online", " ▶️ Streams: 1", " 🔄 Transcoding: 0", " 📶 Bandwidth: 0 Mbps", " 📺 Anime: 164", " 🎬 Films: 1,234")
	for _, channel := range f.discord.channels {
		if len(channel.Overwrites) != 2 || channel.Overwrites[0]["id"] != botGuild || channel.Overwrites[0]["deny"] != "1048576" || channel.Overwrites[1]["id"] != botUser || channel.Overwrites[1]["allow"] != "1049616" {
			t.Fatal("anyone can join, or the bot can't change it", channel)
		}
	}
	// Another layout takes the old channels away and makes new ones.
	f.call(t, "PUT", "", f.channelBody(t, "per_server", []int64{f.server, 901}, []int64{71}, "status", "streams", "library_totals"), 200)
	if err := f.round(t, now); err != nil {
		t.Fatal(err)
	}
	f.shows(t, "📊 Attic", " 🔴 Status: Offline", " ▶️ Streams: 0", "📊 Home", " 🟢 Status: Online", " ▶️ Streams: 1", " 🎬 Films: 1,234")
	off := f.channelBody(t, "per_server", []int64{f.server}, nil, "status")
	off["statistics_channels"].(map[string]any)["enabled"] = false
	f.call(t, "PUT", "", off, 200)
	if err := f.round(t, now); err != nil || f.sidebar() != "" {
		t.Fatal(err, f.sidebar())
	}
	if made, err := f.store.madeChannels(t.Context()); err != nil || len(made) != 0 {
		t.Fatal(made, err)
	}
}

func TestStatisticsChannelsAreRenamedSparingly(t *testing.T) {
	f := newChannelFixture(t)
	now := time.Now()
	f.call(t, "PUT", "", f.channelBody(t, "one_category", []int64{f.server}, []int64{71}, "library_totals"), 200)
	items := func(count int, at time.Time, want string) {
		t.Helper()
		activityExec(t, f.store, "UPDATE media_libraries SET item_count=? WHERE id=71", count)
		if err := f.round(t, at); err != nil {
			t.Fatal(err)
		}
		f.shows(t, "📊 Media servers", " 🎬 Films: "+want)
	}
	items(1, now, "1")
	items(2, now.Add(time.Minute), "2")
	items(3, now.Add(2*time.Minute), "2")
	items(4, now.Add(11*time.Minute), "4")
	f.discord.renames = 429
	items(5, now.Add(22*time.Minute), "4")
	f.discord.renames = 0
	items(6, now.Add(23*time.Minute), "4")
	items(6, now.Add(33*time.Minute), "6")
	if n := len(f.discord.channels); n != 2 {
		t.Fatal(n, "channels")
	}
}

func TestDeletedStatisticsChannelsComeBack(t *testing.T) {
	f := newChannelFixture(t)
	now := time.Now()
	f.call(t, "PUT", "", f.channelBody(t, "one_category", []int64{f.server}, []int64{71}, "streams", "library_totals"), 200)
	want := []string{"📊 Media servers", " ▶️ Streams: 1", " 🎬 Films: 1,234"}
	if err := f.round(t, now); err != nil {
		t.Fatal(err)
	}
	f.shows(t, want...)
	f.discord.channels = f.discord.channels[:2]
	if err := f.round(t, now); err != nil {
		t.Fatal(err)
	}
	f.shows(t, want...)
	// Without its category, the channels move to the new one.
	f.discord.channels = f.discord.channels[1:]
	if err := f.round(t, now); err != nil || len(f.discord.channels) != 3 {
		t.Fatal(err, f.sidebar())
	}
	f.shows(t, want...)
	// One that was made while the answer got lost is taken over, not doubled.
	activityExec(t, f.store, "DELETE FROM discord_statistics_channels WHERE place='all/streams'")
	if err := f.round(t, now); err != nil || len(f.discord.channels) != 3 {
		t.Fatal(err, f.sidebar())
	}
	// Channels someone else made are never touched.
	f.discord.channels = append(f.discord.channels, &fakeChannel{ID: "1", Type: 4, Name: "📊 Media servers"})
	off := f.channelBody(t, "one_category", nil, nil)
	f.call(t, "PUT", "", off, 200)
	if err := f.round(t, now); err != nil {
		t.Fatal(err)
	}
	f.shows(t, "📊 Media servers")
	if f.discord.channels[0].ID != "1" {
		t.Fatal("the wrong one is left")
	}
}

func TestStatisticsChannelSettingsAreChecked(t *testing.T) {
	f := newChannelFixture(t)
	start := f.call(t, "GET", "", nil, 200)
	channels := start["statistics_channels"].(map[string]any)
	if channels["enabled"] != false || channels["layout"] != "one_category" || channels["discord_server"] != nil || strings.Contains(start["invite_url"].(string), "1068048") {
		t.Fatal(start)
	}
	for _, c := range []struct {
		field  string
		value  any
		status int
		code   string
	}{{"layout", "rows", 400, "INVALID_STATISTICS_CHANNELS"}, {"discord_server_id", "home", 400, "INVALID_STATISTICS_CHANNELS"}, {"discord_server_id", "", 400, "DISCORD_SERVER_REQUIRED"},
		{"discord_server_id", "999999999999999999", 422, "DISCORD_SERVER_UNKNOWN"}, {"servers", []int64{4711}, 409, "CONFLICT"}, {"libraries", []int64{4711}, 409, "CONFLICT"}} {
		body := f.channelBody(t, "one_category", nil, nil)
		body["statistics_channels"].(map[string]any)[c.field] = c.value
		if e := f.call(t, "PUT", "", body, c.status); e["code"] != c.code {
			t.Fatal(c, e)
		}
	}
	saved := f.call(t, "PUT", "", f.channelBody(t, "per_server", []int64{901, f.server}, []int64{71}, "status"), 200)
	channels = saved["statistics_channels"].(map[string]any)
	// The link now also asks for what the channels need.
	if channels["discord_server"].(map[string]any)["name"] != "Movie *Night*" || channels["layout"] != "per_server" || len(channels["servers"].([]any)) != 2 || !strings.Contains(saved["invite_url"].(string), "permissions=1068048") {
		t.Fatal(saved)
	}
}

func TestStatisticsChannelsFollowTheBot(t *testing.T) {
	f := newChannelFixture(t)
	f.discord.noAccess = true
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); f.app.runDiscordBotLoop(ctx) }()
	defer func() { stop(); <-done }()
	f.call(t, "PUT", "", f.channelBody(t, "one_category", []int64{f.server}, nil, "status"), 200)
	problem := func() any { return f.call(t, "GET", "", nil, 200)["statistics_channels"].(map[string]any)["problem"] }
	waitUntil(t, "no access", func() bool { return problem() == "no_access" })
	f.discord.set(func() { f.discord.noAccess = false })
	f.app.discordBot.changed()
	waitUntil(t, "channels", func() bool { return f.sidebar() == "📊 Media servers\n 🟢 Home: Online" && problem() == nil })
	// Another bot can't manage them, so the old one takes them away first.
	f.discord.set(func() { f.discord.app = "723456789012345678" })
	f.call(t, "PUT", "/token", map[string]any{"revision": f.revision(t), "token": botFixtureToken + "-other"}, 200)
	waitUntil(t, "removed by the old bot and made by the new", func() bool {
		f.discord.mu.Lock()
		defer f.discord.mu.Unlock()
		deleted := 0
		for _, call := range f.discord.calls {
			if strings.HasPrefix(call, "DELETE /channels/") {
				deleted++
			}
		}
		return deleted == 2 && len(f.discord.channels) == 2
	})
	off := f.channelBody(t, "one_category", []int64{f.server}, nil, "status")
	off["enabled"] = false
	f.call(t, "PUT", "", off, 200)
	waitUntil(t, "removed", func() bool { return f.sidebar() == "" })
}

func TestACategoryHoldsWhatDiscordAllows(t *testing.T) {
	snapshot := liveSnapshot{Servers: []liveServer{{ID: 1, Name: strings.Repeat("N", 200)}}}
	for i := range 80 {
		snapshot.Servers[0].Libraries = append(snapshot.Servers[0].Libraries, liveLibrary{int64(i + 1), strings.Repeat("🎬", 200), "movie", 1 << 40})
	}
	places := statisticsPlaces(layoutPerServer, statisticsChannelShows{true, true, true, true, true}, snapshot)
	if len(places) != 51 {
		t.Fatal(len(places))
	}
	for _, place := range places {
		if n := len([]rune(place.Name)); n < 1 || n > 100 {
			t.Error(n, place.Name)
		}
	}
}
