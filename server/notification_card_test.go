package main

import (
	"encoding/json"
	"maps"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

const setPublicAddress = "INSERT INTO settings(key,value) VALUES('APP_BASE_URL','https://mum.example') ON CONFLICT(key) DO UPDATE SET value=excluded.value"

// infoCard is the Info card part of a destination's form.
func infoCard(poster string, summary bool, titleLink string) map[string]any {
	return map[string]any{"poster": poster, "summary": summary, "title_link": titleLink}
}

// sentEmbeds sends every waiting message and returns each one's embed.
func sentEmbeds(t *testing.T, a *App, f *webhookFixture) []map[string]any {
	t.Helper()
	before := len(f.received())
	for runDelivery(t, a) {
	}
	var out []map[string]any
	for _, message := range f.received()[before:] {
		out = append(out, message["embeds"].([]any)[0].(map[string]any))
	}
	return out
}

func imageOf(embed map[string]any, kind string) any {
	image, ok := embed[kind].(map[string]any)
	if !ok {
		return nil
	}
	return image["url"]
}

func TestSavedDestinationsStartWithTheFullCard(t *testing.T) {
	s := storeBefore(t, "093", `INSERT INTO notification_destinations(id,type,name,enabled,poster,summary,link_to_mum,created_at,updated_at) VALUES
 (3,'discord','Old',0,'small',0,1,'2026','2026'),(4,'discord','Chosen',0,'off',0,0,'2026','2026');
INSERT INTO notification_destination_triggers(destination_id,trigger,title,message) VALUES(3,'REQUEST_PENDING',NULL,'{title} {link}'),(3,'REQUEST_FAILED','{title}',NULL);`)
	for id, want := range map[int64]infoCardSettings{3: {Poster: "large", Summary: true, TitleLink: "info"}, 4: {Poster: "off", TitleLink: "info"}} {
		destination, err := readNotificationDestination(t.Context(), s.reader, id)
		if err != nil || destination.infoCardSettings != want {
			t.Fatalf("%d %+v %v", id, destination.infoCardSettings, err)
		}
		if id == 3 && (*destination.Triggers[0].Message != "{title} " || destination.Triggers[0].Title != nil || *destination.Triggers[1].Title != "{title}" || destination.Triggers[1].Message != nil) {
			t.Fatalf("%+v", destination.Triggers)
		}
	}
}

func TestInfoCardSettingsAreSavedAndChecked(t *testing.T) {
	a, _ := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	for _, bad := range []map[string]any{{"poster": "huge"}, {"poster": ""}, {"title_link": "plex"}, {"title_link": ""}} {
		if w := apiRequest(a, "POST", "/api/settings/destinations", owner, destinationBody(bad), nil); w.Code != 400 || !strings.Contains(w.Body.String(), "INVALID_INFO_CARD") {
			t.Fatal(bad, w.Code, w.Body.String())
		}
	}
	id := createDestination(t, a, owner, infoCard("large", true, "none"))
	check := func(want map[string]any) {
		t.Helper()
		got := destinationList(t, a, owner)[0].(map[string]any)
		for key, value := range want {
			if got[key] != value {
				t.Fatal(key, got[key], value)
			}
		}
	}
	check(infoCard("large", true, "none"))
	update := destinationBody(infoCard("off", false, "info"))
	update["revision"] = 1
	if w := apiRequest(a, "PUT", "/api/settings/destinations/"+strconv.FormatInt(id, 10), owner, update, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	check(infoCard("off", false, "info"))
}

// playbackCards plays one item and returns the start messages, one for each
// destination in the order they were added.
func playbackCards(t *testing.T, f activityViewFixture, hook *webhookFixture, item map[string]any, cards ...map[string]any) []map[string]any {
	t.Helper()
	activityExec(t, f.store, "DELETE FROM notification_destinations")
	for _, card := range cards {
		changes := map[string]any{"triggers": []map[string]any{{"trigger": triggerPlaybackStart}}}
		maps.Copy(changes, card)
		createDestination(t, f.app, f.ownerToken, changes)
	}
	row := activityFixtureRow()
	row["Id"], row["UserId"] = newUUID(), f.service
	item["RunTimeTicks"] = int64(100000000)
	row["NowPlayingItem"] = item
	applyDeviceSnapshot(t, f, row)
	embeds := sentEmbeds(t, f.app, hook)
	if len(embeds) != len(cards) {
		t.Fatal("messages", len(embeds))
	}
	return embeds
}

func TestPlaybackCardsShowPublicArtworkAndLinks(t *testing.T) {
	f := activityReadFixture(t)
	tmdb := newTMDBFixture(t, f.app)
	hook := newWebhookFixture(t, f.app)
	activityExec(t, f.store, setPublicAddress)
	activityExec(t, f.store, "INSERT INTO media_libraries(id,server_id,external_id,name) VALUES(90,?,'lib','Library')", f.server)
	activityExec(t, f.store, `INSERT INTO media_items(library_id,server_id,external_id,parent_id,title,item_type,summary,tmdb_id,musicbrainz_ref) VALUES
	 (90,?1,'film',NULL,'The Matrix','movie','A *hacker*'||char(10)||'learns the truth.',603,NULL),
	 (90,?1,'unknown',NULL,'Not on TMDB','movie',NULL,999999,NULL),
	 (90,?1,'series',NULL,'Thrones','series','The show.',1399,NULL),
	 (90,?1,'episode','series','Pilot','episode','The first one.',NULL,NULL),
	 (90,?1,'album',NULL,'Record','album','An album.',NULL,'release-group/f5093c06-23e3-404f-aeaa-40f72885ee3a')`, f.server)

	film := map[string]any{"Id": "film", "Name": "The Matrix", "Type": "Movie"}
	embeds := playbackCards(t, f, hook, film, infoCard("small", false, "info"), infoCard("large", true, "none"), infoCard("off", false, "none"))
	small, large, off := embeds[0], embeds[1], embeds[2]
	const poster, page = "https://image.tmdb.org/t/p/w342/poster.jpg", "https://www.themoviedb.org/movie/603"
	if imageOf(small, "thumbnail") != poster || small["image"] != nil || small["url"] != page || small["fields"] != nil || strings.Contains(small["description"].(string), "hacker") {
		t.Fatal(small)
	}
	if imageOf(large, "image") != poster || large["thumbnail"] != nil || large["url"] != nil || !strings.HasSuffix(large["description"].(string), "\n\nA \\*hacker\\* learns the truth.") {
		t.Fatal(large)
	}
	field := large["fields"].([]any)[0].(map[string]any)
	if field["value"] != "[The Movie Database]("+page+")" || field["name"] != "View Details" {
		t.Fatal(field)
	}
	if off["thumbnail"] != nil || off["image"] != nil || off["url"] != nil || off["fields"] != nil {
		t.Fatal(off)
	}

	episode := map[string]any{"Id": "episode", "Name": "Pilot", "Type": "Episode", "SeriesId": "series", "SeriesName": "Thrones"}
	shown := playbackCards(t, f, hook, episode, infoCard("small", true, "info"))[0]
	if shown["url"] != "https://www.themoviedb.org/tv/1399" || !strings.HasSuffix(shown["description"].(string), "\n\nThe first one.") {
		t.Fatal(shown)
	}

	track := map[string]any{"Id": "track", "Name": "Song", "Type": "Audio", "AlbumId": "album", "Album": "Record"}
	albums := playbackCards(t, f, hook, track, infoCard("small", true, "info"), infoCard("large", false, "info"))
	const art = "https://coverartarchive.org/release-group/f5093c06-23e3-404f-aeaa-40f72885ee3a/front-"
	if imageOf(albums[0], "thumbnail") != art+"250" || imageOf(albums[1], "image") != art+"500" || albums[0]["fields"].([]any)[0].(map[string]any)["value"] != "[MusicBrainz](https://musicbrainz.org/release-group/f5093c06-23e3-404f-aeaa-40f72885ee3a)" || albums[1]["fields"] != nil ||
		albums[0]["url"] != "https://musicbrainz.org/release-group/f5093c06-23e3-404f-aeaa-40f72885ee3a" || !strings.HasSuffix(albums[0]["description"].(string), "\n\nAn album.") {
		t.Fatal(albums)
	}

	// A title TMDB doesn't have, or one MUM hasn't synced, is still posted.
	missing := playbackCards(t, f, hook, map[string]any{"Id": "unknown", "Name": "Not on TMDB", "Type": "Movie"}, infoCard("small", true, "info"))[0]
	if missing["thumbnail"] != nil || missing["description"] == "" {
		t.Fatal(missing)
	}
	fresh := playbackCards(t, f, hook, map[string]any{"Id": "new", "Name": "New film", "Type": "Movie"}, infoCard("small", true, "info"))[0]
	if fresh["thumbnail"] != nil || fresh["url"] != nil || fresh["fields"] != nil {
		t.Fatal(fresh)
	}
	if tmdb.hits("/movie/603") != 1 {
		t.Fatal("a title is looked up once, not for each message", tmdb.hits("/movie/603"))
	}
}

func TestMUMsAddressNeverReachesTheChannel(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	f := newWebhookFixture(t, a)
	activityExec(t, s, setPublicAddress)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies")
	triggers := map[string]any{"triggers": []map[string]any{{"trigger": noticeRequestPending}, {"trigger": noticeIssueOpened}}}
	full := infoCard("large", true, "info")
	maps.Copy(full, triggers)
	createDestination(t, a, owner, full)
	if w := apiRequest(a, "POST", "/api/settings/destinations", owner, destinationBody(map[string]any{"triggers": []map[string]any{{"trigger": noticeRequestPending, "message": "{link}"}}}), nil); w.Code != 400 {
		t.Fatal("a link to MUM was accepted in the text", w.Code)
	}

	request(a, member, movieRequest)
	requested := sentEmbeds(t, a, f)
	if len(requested) != 1 || !strings.HasSuffix(requested[0]["description"].(string), "\n\nA hacker learns the truth.") || requested[0]["fields"] == nil || imageOf(requested[0], "image") == nil {
		t.Fatal(requested)
	}
	// A private issue shows nothing about its title.
	catalogueTitle(t, s, "movie", 603, nil)
	if code, out := reportIssue(a, member, map[string]any{"subject": "No sound", "media_type": "movie", "tmdb_id": 603, "kind": "audio", "message": "No sound", "visibility": "private"}); code != 201 {
		t.Fatal(code, out)
	}
	private := sentEmbeds(t, a, f)
	if len(private) != 1 || private[0]["url"] != nil || private[0]["image"] != nil || private[0]["fields"] != nil || private[0]["description"] != "A private issue was reported." {
		t.Fatal(private)
	}
	if sent, _ := json.Marshal(f.received()); strings.Contains(string(sent), "mum.example") {
		t.Fatal(string(sent))
	}
}

func TestPreviewShowsTheInfoCard(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	activityExec(t, s, setPublicAddress)
	preview := func(trigger string, card map[string]any) map[string]any {
		t.Helper()
		body := map[string]any{"webhook_url": "", "username": "", "avatar_url": "", "colour": 0, "trigger": trigger, "title": nil, "message": nil}
		maps.Copy(body, card)
		var w *httptest.ResponseRecorder = apiRequest(a, "POST", "/api/settings/destinations/preview", owner, body, nil)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		return responseData(t, w)["embeds"].([]any)[0].(map[string]any)
	}
	for _, trigger := range []string{triggerPlaybackStart, noticeRequestPending, noticeIssueOpened} {
		embed := preview(trigger, infoCard("large", true, "info"))
		if imageOf(embed, "image") != "https://image.tmdb.org/t/p/w342/bunny.jpg" || embed["url"] != "https://www.themoviedb.org/movie/10378" ||
			!strings.HasSuffix(embed["description"].(string), "\n\nA giant rabbit.") || embed["fields"].([]any)[0].(map[string]any)["value"] != "[The Movie Database](https://www.themoviedb.org/movie/10378)" {
			t.Fatal(trigger, embed)
		}
	}
	// With parameters the text shows their names and the card stays.
	names := infoCard("large", true, "info")
	names["show_parameters"] = true
	names["message"] = "{play_method} on {server}"
	if embed := preview(triggerPlaybackStart, names); embed["title"] != "{user} started playing" || embed["description"] != "{play\\_method} on {server}\n\nA giant rabbit." || imageOf(embed, "image") == nil {
		t.Fatal(embed)
	}
	down := preview(triggerServerDown, infoCard("large", true, "info"))
	if down["image"] != nil || down["url"] != nil || down["fields"] != nil {
		t.Fatal("a server message has no title to show", down)
	}
}

func TestSummariesAreKeptShort(t *testing.T) {
	if got := cardSummary("  Two\n lines  "); got != "Two lines" {
		t.Fatal(got)
	}
	if got := []rune(cardSummary(strings.Repeat("é", 900))); len(got) != 500 || got[499] != '…' {
		t.Fatal(len(got))
	}
	embed := map[string]any{"description": strings.Repeat("x", 4090)}
	addSummary(embed, "A summary that doesn't fit")
	if len(embed["description"].(string)) != 4090 {
		t.Fatal("the message was pushed past Discord's limit")
	}
}
