package main

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// allowMusic also lets albums be requested, by a member with the permissions.
func (f botFixture) allowMusic(t *testing.T, permissions ...string) (music *musicFixture, user string) {
	t.Helper()
	music = newMusicFixture(t, f.app)
	standInArr(t, f.store, "lidarr")
	_, user = f.allowRequests(t, "", permissions...)
	return music, user
}

func TestCommandsOfferOnlyWhatCanBeRequested(t *testing.T) {
	f := newBotFixture(t)
	f.allowRequests(t, "", "request_movies")
	// The command from before it had words is replaced.
	activityExec(t, f.store, "INSERT INTO discord_commands(name,command_id,guild_id,offers) VALUES('request','old',?,'')", botGuild)
	f.discord.set(func() { f.discord.commands["old"] = map[string]any{"name": "request", "options": []any{}} })
	f.requestRound(t, "")
	if offers := f.offers(t, "request"); offers != "movie show" || len(f.discord.commands) != 1 {
		t.Fatal(offers, f.discord.commands)
	}
	made := len(f.discord.calls)
	f.requestRound(t, "")
	if calls := strings.Join(f.discord.calls[made:], " "); strings.Contains(calls, "POST") {
		t.Fatal(calls)
	}
	standInArr(t, f.store, "lidarr")
	f.requestRound(t, "")
	if offers := f.offers(t, "request"); offers != "movie show music" {
		t.Fatal(offers)
	}
	f.saveRequests(t, map[string]any{"enabled": true, "discord_server_id": botGuild, "issues": true}, 200)
	f.requestRound(t, "")
	if offers := f.offers(t, "issue"); offers != "movie show music" || len(f.discord.commands) != 2 {
		t.Fatal(offers, f.discord.commands)
	}
	// Without requests in MUM only problems are left, and without Discover nothing.
	activityExec(t, f.store, "UPDATE discover_settings SET requests_enabled=0")
	f.requestRound(t, "")
	if f.offers(t, "request") != "" || f.offers(t, "issue") == "" {
		t.Fatal(f.discord.commands)
	}
	activityExec(t, f.store, "UPDATE discover_settings SET enabled=0")
	f.requestRound(t, "")
	if len(f.discord.commands) != 0 {
		t.Fatal(f.discord.commands)
	}
}

func TestAlbumsAreRequestedInDiscord(t *testing.T) {
	f := newBotFixture(t)
	_, user := f.allowMusic(t, "request_music")
	activityExec(t, f.store, "UPDATE request_limit_defaults SET album_limit=2,album_days=7")
	found := f.words(t, "request", "music", "frank blonde")
	has(t, found, "Frank Ocean – Blonde", "https://musicbrainz.org/release-group/"+blondeAlbum, "https://coverartarchive.org/release-group/"+blondeAlbum+"/front-250", `"custom_id":"title:album:`+blondeAlbum+`:1:frank blonde"`)
	card := f.chose(t, "title:album:"+blondeAlbum+":1:frank blonde")
	has(t, card, `"custom_id":"ask:album:`+blondeAlbum+`"`, `"custom_id":"titles:album:1:frank blonde"`, "August 20, 2016", "2 of 2 albums in 7 days", "Tracks")
	has(t, f.chose(t, "ask:album:"+blondeAlbum), "✅ Requested", "Pending", "1 of 2 albums")
	var by string
	if err := f.store.reader.QueryRow("SELECT requested_by FROM media_requests WHERE media_type='album'").Scan(&by); err != nil || by != user {
		t.Fatal(by, err)
	}
	has(t, f.chose(t, "ask:album:"+blondeAlbum), "already requested this")
	has(t, f.typed(t, "matrix"), "can't request movies")
	activityExec(t, f.store, "UPDATE media_requests SET status='completed'")
	f.requestRound(t, "")
	has(t, f.discord.shownIn("direct-" + botPresser)[0], "Frank Ocean – Blonde", "ready to listen to")
}

func TestTitlesAreFoundByNumber(t *testing.T) {
	f := newBotFixture(t)
	music, _ := f.allowMusic(t, "request_movies", "request_series", "request_music")
	for _, text := range []string{"tt0133093", "imdb:tt0133093", "https://www.imdb.com/title/tt0133093/?ref_=x", "tmdb:603", "TMDB 603", "https://www.themoviedb.org/movie/603-the-matrix"} {
		has(t, f.words(t, "request", "movie", text), `"custom_id":"ask:movie:603"`)
	}
	for _, text := range []string{"tvdb:121361", "tmdb 1399", "themoviedb.org/tv/1399-thrones?language=en"} {
		has(t, f.words(t, "request", "show", text), `"custom_id":"ask:tv:1399"`)
	}
	for _, text := range []string{blondeAlbum, strings.ToUpper(blondeAlbum), "https://musicbrainz.org/release-group/" + blondeAlbum, "https://listenbrainz.org/album/" + blondeAlbum + "/", "https://musicbrainz.org/release/" + blondeEdition, someEdition} {
		has(t, f.words(t, "request", "music", text), `"custom_id":"ask:album:`+blondeAlbum+`"`)
	}
	// A show's number or address doesn't become a movie.
	for _, text := range []string{"tvdb:121361", "https://www.themoviedb.org/tv/1399", "tmdb:5", "tt9999999"} {
		has(t, f.words(t, "request", "movie", text), "Nothing found", "it belongs to a movie")
	}
	if music.hits("/lb/popularity/release-group") != 0 {
		t.Fatal("a number was searched as text")
	}
}

func TestOnlyClearNumbersAreNumbers(t *testing.T) {
	for _, text := range []string{"1917", "300", "tt123", "tmdb", "tmdb:0", "tvdb:99999999999", "tmdb:603 matrix", "https://example.com/title/tt0133093", "evil.com/https://www.imdb.com/title/tt0133093", "https://www.themoviedb.org/person/6384"} {
		if n, ok := readTitleNumber(text); ok {
			t.Fatal(text, n)
		}
	}
	for _, text := range []string{"blonde", blondeAlbum + "0", "https://example.com/release/" + blondeAlbum, "https://musicbrainz.org/artist/" + frankOcean} {
		if id, _, ok := readAlbumNumber(text); ok {
			t.Fatal(text, id)
		}
	}
}

func TestDiscoverFindsNumbersToo(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	tmdb := newTMDBFixture(t, a)
	for query, want := range map[string]string{"query=tt0133093": "The Matrix", "query=tvdb:121361&type=tv": "Thrones", "query=tvdb:121361&type=movie": "", "query=tt0133093&page=2": ""} {
		w := apiRequest(a, "GET", "/api/discover/search?"+query, owner, nil, nil)
		if w.Code != 200 {
			t.Fatal(query, w.Code, w.Body)
		}
		data := responseData(t, w)
		results := data["results"].([]any)
		if data["total_pages"] != float64(1) || want == "" && len(results) != 0 || want != "" && (len(results) != 1 || results[0].(map[string]any)["title"] != want) {
			t.Fatal(query, data)
		}
	}
	if tmdb.hits("/search/multi") != 0 {
		t.Fatal("a number was searched as text")
	}
	newMusicFixture(t, a)
	if albums, pages := musicPage(t, a, discoverMember(t, s, owner), "query="+someEdition); len(albums) != 1 || pages != 1 || albums[0]["title"] != "Blonde" {
		t.Fatal(albums, pages)
	}
}

func TestLongSearchesFitInButtons(t *testing.T) {
	long := strings.Repeat("lift your skinny fists ", 9)
	for _, kind := range []string{"movie", "tv", "album"} {
		query := discordQuery(kind, long)
		title := titleRef{MediaType: kind, TMDBID: 2147483648}
		if kind == "album" {
			title = titleRef{MediaType: kind, AlbumID: blondeAlbum}
		}
		for _, id := range []string{pressTitle, pressReport} {
			id += ":" + discordTitleID(title, nil) + ":" + discordSearch{8, query}.id()
			if utf8.RuneCountInString(id) > 100 {
				t.Fatal(id)
			}
			if got, back, ok := readDiscordResult(strings.SplitN(id, ":", 2)[1]); !ok || got != title || back.query != query || back.page != 8 {
				t.Fatal(got, back, ok)
			}
		}
		if last := query[strings.LastIndex(query, " ")+1:]; !strings.Contains(" lift your skinny fists ", " "+last+" ") {
			t.Fatal("ends within a word", query)
		}
	}
}

func TestNotifyMeFollowsAnothersRequest(t *testing.T) {
	f := newBotFixture(t)
	token, _ := f.allowRequests(t, "", "request_movies")
	if w := request(f.app, token, movieRequest); w.Code != 201 {
		t.Fatal(w.Body)
	}
	_, robin := requestMember(t, f.app, f.store, f.ownerToken, "robin", "request_movies")
	f.link(t, robin)
	card := f.chose(t, "title:movie:603:1:matrix")
	has(t, card, `"custom_id":"follow:movie:603"`, "Notify me", "Pending")
	if strings.Contains(card, "ask:movie") || strings.Contains(card, "june") {
		t.Fatal(card)
	}
	done := f.chose(t, "follow:movie:603")
	has(t, done, "You get a message from this bot", `"components":[]`)
	var follower string
	if err := f.store.reader.QueryRow("SELECT user_uuid FROM media_request_followers").Scan(&follower); err != nil || follower != robin {
		t.Fatal(follower, err)
	}
	again := f.chose(t, "title:movie:603")
	has(t, again, "You're following this request")
	if strings.Contains(again, "follow:movie") {
		t.Fatal(again)
	}
	// Someone else who follows hears it as well.
	activityExec(t, f.store, "INSERT INTO discord_request_people(request_id,discord_user_id,told) VALUES(1,'523456789012345678','pending')")
	activityExec(t, f.store, "UPDATE user_accounts SET discord_user_id='523456789012345678' WHERE local_username='june'")
	activityExec(t, f.store, "UPDATE media_requests SET status='approved'")
	f.requestRound(t, "")
	f.requestRound(t, "")
	for _, person := range []string{botPresser, "523456789012345678"} {
		if told := f.discord.shownIn("direct-" + person); len(told) != 1 || !strings.Contains(told[0], "was approved") {
			t.Fatal(person, told)
		}
	}
	// Whoever stops following in MUM hears nothing more.
	activityExec(t, f.store, "DELETE FROM media_request_followers")
	activityExec(t, f.store, "UPDATE media_requests SET status='completed'")
	f.requestRound(t, "")
	if told := f.discord.shownIn("direct-" + botPresser); len(told) != 1 {
		t.Fatal(told)
	}
	if told := f.discord.shownIn("direct-523456789012345678"); len(told) != 2 {
		t.Fatal(told)
	}
	has(t, f.chose(t, "follow:movie:603"), "no request of someone else's")
}

func TestCommandsAndPeopleSurviveTheMigration(t *testing.T) {
	s := storeBefore(t, "137", `UPDATE discord_bot_settings SET command_id='77',command_guild_id='8',requests_guild_id='8',requests_enabled=1 WHERE singleton=1;
		INSERT INTO identities(uuid,kind) VALUES('u','local');
		INSERT INTO user_accounts(uuid,kind,local_username,created_at,updated_at) VALUES('u','local','june','now','now');
		INSERT INTO request_titles(id,media_type,tmdb_id,title,created_at,updated_at) VALUES(1,'movie',603,'The Matrix','now','now');
		INSERT INTO media_requests(id,title_id,media_type,requested_by,created_at,updated_at) VALUES(5,1,'movie','u','now','now');
		INSERT INTO discord_request_people(request_id,discord_user_id,told) VALUES(5,'42','approved');`)
	commands, err := readDiscordCommands(t.Context(), s.reader)
	if err != nil || len(commands) != 1 || commands[0] != (discordKeptCommand{"request", "77", "8", ""}) {
		t.Fatal(commands, err)
	}
	settings, err := readDiscordBotSettings(t.Context(), s.reader)
	if err != nil || !settings.RequestsEnabled || settings.IssuesEnabled {
		t.Fatal(settings.RequestsEnabled, settings.IssuesEnabled, err)
	}
	if countRows(t, s, "SELECT count(*) FROM discord_request_people WHERE request_id=5 AND discord_user_id='42' AND told='approved'") != 1 {
		t.Fatal("who asked was lost")
	}
	activityExec(t, s, "DELETE FROM media_requests")
	if countRows(t, s, "SELECT count(*) FROM discord_request_people") != 0 {
		t.Fatal("someone still waits for a request that is gone")
	}
}
