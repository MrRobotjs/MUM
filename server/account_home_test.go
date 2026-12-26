package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// homePosterItem stands for a title and its picture on the server.
const homePosterItem = "0123456789abcdef0123456789abcdef"

// homeStreamFixture has a member with a stream full of private details, and
// somebody else who is signed in too.
func homeStreamFixture(t *testing.T) (activityViewFixture, string, string) {
	t.Helper()
	f := activityReadFixture(t)
	activityExec(t, f.store, "DELETE FROM admin_privileges WHERE user_uuid=?", f.user)
	yes := true
	display, _ := json.Marshal(activityDisplay{ParentTitle: "Season 2", GrandparentTitle: "A Show", Year: "2024", Quality: "Original (6.9 Mbps)", IsTranscode: &yes, PlayerTitle: "Living room",
		IP: "203.0.113.7", Location: "WAN: 203.0.113.7", LocationType: "WAN", MediaPath: "/media/private/file.mkv", RawDataJSON: `{"token":"raw-secret"}`, ProfileName: "hidden-profile", Bandwidth: "9 Mbps", PosterItem: homePosterItem, PosterPath: homePosterItem})
	activityExec(t, f.store, "UPDATE media_activity_current SET display_json=?", string(display))
	owner, err := f.store.Authenticate(t.Context(), f.ownerToken)
	if err != nil {
		t.Fatal(err)
	}
	other, err := f.store.CreateAccount(t.Context(), owner.UUID, "somebody-else", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	return f, other, ownSession(t, f.store, other)
}

func homeStreams(t *testing.T, a *App, session string) []any {
	t.Helper()
	w := apiRequest(a, "GET", "/api/account/watching", session, nil, nil)
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(w.Code, w.Body.String())
	}
	return responseData(t, w)["streams"].([]any)
}

func TestWatchingShowsOnlyYourOwnStreamsAndNothingPrivate(t *testing.T) {
	f, _, stranger := homeStreamFixture(t)
	streams := homeStreams(t, f.app, f.token)
	if len(streams) != 1 {
		t.Fatal(streams)
	}
	stream := streams[0].(map[string]any)
	if stream["title"] != "A film" || stream["parent_title"] != "Season 2" || stream["grandparent_title"] != "A Show" || stream["device"] != "Living room" || stream["transcoding"] != true || stream["quality"] != "Original (6.9 Mbps)" {
		t.Fatal(stream)
	}
	want := []string{"device", "duration_ticks", "grandparent_title", "id", "last_observed_at", "media_type", "parent_title", "paused", "position_ticks", "poster_url", "quality", "server_color", "server_id", "server_name", "service_type", "title", "transcoding", "year"}
	var got []string
	for name := range stream {
		got = append(got, name)
	}
	if slices.Sort(got); !slices.Equal(got, want) {
		t.Fatal("a stream has other fields than the ones a member may see", got)
	}
	encoded, _ := json.Marshal(streams)
	for _, secret := range []string{"203.0.113.7", "/media/private", "raw-secret", "hidden-profile", "9 Mbps\"", "example.invalid", f.service, f.user} {
		if strings.Contains(strings.ReplaceAll(string(encoded), "6.9 Mbps", ""), secret) {
			t.Fatal("leaked", secret)
		}
	}
	// Neither another member nor the owner sees it, and nobody signed out does.
	for _, session := range []string{stranger, f.ownerToken} {
		if others := homeStreams(t, f.app, session); len(others) != 0 {
			t.Fatal("somebody else's stream", others)
		}
	}
	if w := apiRequest(f.app, "GET", "/api/account/watching", "", nil, nil); w.Code != 401 {
		t.Fatal(w.Code)
	}
}

func TestWatchingStopsWhenTheAccountIsNoLongerYours(t *testing.T) {
	for name, change := range map[string]string{
		"unlinked":       "DELETE FROM service_links",
		"only delegated": "UPDATE service_links SET link_kind='delegate'",
		"turned off":     "UPDATE service_accounts SET is_active=0",
		"ended":          "UPDATE service_accounts SET access_expires_at='2000-01-01T00:00:00.000000000Z'",
		"server off":     "UPDATE media_servers SET is_active=0",
		"no news":        "UPDATE media_activity_state SET observed_at='" + utcTimestamp(time.Now().Add(-2*time.Minute)) + "'",
	} {
		t.Run(name, func(t *testing.T) {
			f, _, _ := homeStreamFixture(t)
			activityExec(t, f.store, change)
			if streams := homeStreams(t, f.app, f.token); len(streams) != 0 {
				t.Fatal(streams)
			}
		})
	}
	// Someone who gets the account later doesn't get the stream with it.
	f, other, session := homeStreamFixture(t)
	activityExec(t, f.store, "UPDATE service_links SET user_uuid=?", other)
	if streams := homeStreams(t, f.app, session); len(streams) != 0 {
		t.Fatal(streams)
	}
}

func TestPostersAreForWhoeverPlayedTheTitle(t *testing.T) {
	f, other, _ := homeStreamFixture(t)
	activityExec(t, f.store, "INSERT INTO media_libraries(server_id,external_id,name,library_type) VALUES(?,'lib','Video','movie')", f.server)
	activityExec(t, f.store, `INSERT INTO media_items(library_id,server_id,external_id,title,item_type,thumb_path) SELECT id,server_id,?,'A film','movie',? FROM media_libraries`, homePosterItem, homePosterItem)
	activityExec(t, f.store, `INSERT INTO media_items(library_id,server_id,external_id,title,item_type,thumb_path) SELECT id,server_id,'unplayed','Another film','movie',? FROM media_libraries`, homePosterItem)
	activityExec(t, f.store, "UPDATE service_accounts SET external_user_id='42' WHERE uuid=?", f.service)
	activityExec(t, f.store, `INSERT INTO history_imports(server_id,entry_key,imported_at,account_id,item_id,title,media_type,viewed_at,poster_item,poster_path) VALUES(?,'k','2026-01-02T00:00:00.000000000Z','42',?,'A film','movie','2026-01-01T00:00:00.000000000Z',?,?)`, f.server, homePosterItem, homePosterItem, homePosterItem)
	var play, played, unplayed, imported int64
	for query, into := range map[string]*int64{"SELECT id FROM media_activity_history": &play, "SELECT id FROM media_items WHERE external_id<>'unplayed'": &played, "SELECT id FROM media_items WHERE external_id='unplayed'": &unplayed, "SELECT rowid FROM history_imports": &imported} {
		if err := f.store.reader.QueryRow(query).Scan(into); err != nil {
			t.Fatal(query, err)
		}
	}
	activityExec(t, f.store, "UPDATE media_activity_history SET item_id=?1,poster_item=?1,poster_path=?1", homePosterItem)
	activityExec(t, f.store, "UPDATE media_servers SET api_key='fixture-secret'")
	activityExec(t, f.store, "UPDATE media_activity_state SET observed_mapping_revision=mapping_revision,observed_config_revision=(SELECT config_revision FROM media_servers)")
	sessionOf := func(user string) string {
		var id string
		if err := f.store.reader.QueryRow("SELECT id FROM app_sessions WHERE user_uuid=? LIMIT 1", user).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	mine, theirs := sessionOf(f.user), sessionOf(other)
	owner, _ := f.store.Authenticate(t.Context(), f.ownerToken)
	admin := sessionOf(owner.UUID)
	now := time.Now()
	for _, c := range []struct {
		purpose, path string
		id            int64
		memberSees    bool
	}{
		{"activity-poster", "/api/activity/images", play, true},
		{activityHistoryPosterPurpose, "/api/activity/history-images", play, true},
		{importedHistoryPosterPurpose, "/api/activity/imported-history-images", imported, true},
		{itemImagePurpose, "/api/media/images", played, true},
		{itemImagePurpose, "/api/media/images", unplayed, false},
		{"activity-avatar", "/api/activity/avatars", play, false},
	} {
		get := func(session string) int {
			return apiRequest(f.app, "GET", f.app.signedImageURL(c.purpose, c.path, session, c.id, now), "", nil, nil).Code
		}
		// The fixture's server is offline, so an allowed picture ends in 502.
		want := 403
		if c.memberSees {
			want = 502
		}
		if got := get(mine); got != want {
			t.Errorf("%s %d for the member: %d, want %d", c.path, c.id, got, want)
		}
		if got := get(theirs); got != 403 {
			t.Errorf("%s %d for somebody else: %d", c.path, c.id, got)
		}
		if got := get(admin); got == 403 {
			t.Errorf("%s %d for the owner: %d", c.path, c.id, got)
		}
	}
	// Losing the account takes the pictures away.
	activityExec(t, f.store, "DELETE FROM service_links")
	if w := apiRequest(f.app, "GET", f.app.signedImageURL(activityHistoryPosterPurpose, "/api/activity/history-images", mine, play, now), "", nil, nil); w.Code != 403 {
		t.Fatal(w.Code)
	}
}

func homePage(t *testing.T, a *App, session string) map[string]any {
	t.Helper()
	w := apiRequest(a, "GET", "/api/account/home", session, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "example.invalid") {
		t.Fatal("the address MUM uses for a server was shown", w.Body.String())
	}
	return responseData(t, w)
}

func TestHomeListsYourServers(t *testing.T) {
	f, _, stranger := homeStreamFixture(t)
	activityExec(t, f.store, "UPDATE service_accounts SET external_username='kim' WHERE uuid=?", f.service)
	first := func() map[string]any {
		t.Helper()
		servers := homePage(t, f.app, f.token)["servers"].([]any)
		if len(servers) != 1 {
			t.Fatal(servers)
		}
		return servers[0].(map[string]any)
	}
	if s := first(); s["username"] != "kim" || s["state"] != "ready" || s["url"] != nil || s["access_ends_at"] != nil {
		t.Fatal(s)
	}
	activityExec(t, f.store, "UPDATE media_servers SET public_url='https://media.example.com'")
	if s := first(); s["url"] != "https://media.example.com" {
		t.Fatal(s)
	}
	until := utcTimestamp(time.Now().Add(48 * time.Hour))
	activityExec(t, f.store, "UPDATE service_accounts SET access_expires_at=?", until)
	activityExec(t, f.store, "UPDATE user_accounts SET access_expires_at=? WHERE uuid=?", until, f.user)
	if s := first(); s["access_ends_at"] != until || homePage(t, f.app, f.token)["access_ends_at"] != until {
		t.Fatal(s)
	}
	activityExec(t, f.store, "UPDATE service_accounts SET is_active=0")
	if s := first(); s["state"] != "turned_off" || s["url"] != nil {
		t.Fatal("a server that is turned off opened", s)
	}
	if servers := homePage(t, f.app, stranger)["servers"].([]any); len(servers) != 0 {
		t.Fatal(servers)
	}
	activityExec(t, f.store, "UPDATE media_servers SET is_active=0")
	if servers := homePage(t, f.app, f.token)["servers"].([]any); len(servers) != 0 {
		t.Fatal(servers)
	}
}

func TestHomeOpensPlexWithoutAPublicAddress(t *testing.T) {
	for _, c := range []struct{ kind, public, want string }{{"plex", "", "https://app.plex.tv"}, {"plex", "https://plex.example.com/", "https://plex.example.com/web"}, {"kavita", "", ""}, {"kavita", "https://books.example.com", "https://books.example.com"}} {
		got := homeServerURL(c.kind, c.public)
		if c.want == "" && got != nil || c.want != "" && (got == nil || *got != c.want) {
			t.Fatal(c, got)
		}
	}
}

func TestHomeListsEachWatchedTitleOnce(t *testing.T) {
	f, _, stranger := homeStreamFixture(t)
	if recent := homePage(t, f.app, f.token)["recent_plays"].([]any); len(recent) != 0 {
		t.Fatal("the stream that is still playing was listed", recent)
	}
	activityExec(t, f.store, "DELETE FROM media_activity_current")
	at := time.Now().UTC().Add(-24 * time.Hour)
	for i, title := range []string{"Pilot", "Second", "Third"} {
		seedWatch(t, f, fmt.Sprint("e", i), fmt.Sprint("ep", i), "Episode", title, at.Add(time.Duration(i)*time.Minute), 60)
		activityExec(t, f.store, "UPDATE media_activity_history SET parent_item_id='show',parent_title='A Show' WHERE title=?", title)
	}
	for i := range 8 {
		seedWatch(t, f, fmt.Sprint("m", i), fmt.Sprint("mo", i), "Movie", fmt.Sprint("Movie ", i), at.Add(-time.Duration(i+1)*time.Hour), 60)
	}
	recent := homePage(t, f.app, f.token)["recent_plays"].([]any)
	var titles []string
	for _, play := range recent {
		titles = append(titles, play.(map[string]any)["title"].(string))
	}
	if want := []string{"A film", "Third", "Movie 0", "Movie 1", "Movie 2", "Movie 3"}; !slices.Equal(titles, want) {
		t.Fatal(titles)
	}
	for _, session := range []string{stranger, f.ownerToken} {
		if others := homePage(t, f.app, session)["recent_plays"].([]any); len(others) != 0 {
			t.Fatal("somebody else's plays", others)
		}
	}
	if w := apiRequest(f.app, "GET", "/api/account/home", "", nil, nil); w.Code != 401 {
		t.Fatal(w.Code)
	}
}
