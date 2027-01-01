package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	blondeAlbum   = "0da340a0-6ad7-4fc2-a272-6f94393a7831"
	blondeEdition = "08f54f68-7c89-4e22-8a0f-ac2b06e48568"
	frankOcean    = "e520459c-dff4-491d-a6e4-c97be35e0044"
	okComputer    = "b1392450-e666-3926-a536-22c65f834433"
	someEdition   = "cd99ad0a-aea4-4714-971e-70c255b8d363"
)

// albumNumber makes a well-formed MusicBrainz ID from a number.
func albumNumber(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

// musicFixture is a fake MusicBrainz (/mb) and ListenBrainz (/lb).
type musicFixture struct {
	*httptest.Server
	mu    sync.Mutex
	calls map[string]int
	query map[string]url.Values
	// busy is how many MusicBrainz requests are still turned away.
	busy int
	// down makes ListenBrainz's extras (plays and album facts) fail.
	down bool
	// drops is how many ListenBrainz connections are still cut off.
	drops int
	// cut ends the next answer about albums before its text.
	cut bool
	// unknown makes ListenBrainz not know any album's details, and trackless
	// only their tracks.
	unknown, trackless bool
	// memberless makes MusicBrainz not know any artist.
	memberless bool
	// chart is how many albums the charts rank.
	chart int
	// rock are albums made rock, by ID, with their release date.
	rock map[string]string
}

func newMusicFixture(t *testing.T, a *App) *musicFixture {
	t.Helper()
	activityExec(t, a.store, "UPDATE discover_settings SET enabled=1 WHERE singleton=1")
	f := &musicFixture{calls: map[string]int{}, query: map[string]url.Values{}, chart: 130}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.Close)
	a.music.musicBrainz, a.music.listenBrainz = f.URL+"/mb", f.URL+"/lb"
	a.music.brainzTurns.gap, a.music.listenTurns.gap = 0, 0
	a.music.pause = 0
	return f
}

func (f *musicFixture) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls[r.URL.Path]++
	f.query[r.URL.Path] = r.URL.Query()
	send := func(v any) { json.NewEncoder(w).Encode(v) }
	if r.Header.Get("User-Agent") != "MUM/"+version+" ( https://github.com/MrRobotjs/MUM )" {
		w.WriteHeader(403)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/mb/") && f.busy > 0 {
		f.busy--
		w.WriteHeader(503)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/lb/") && f.drops > 0 {
		f.drops--
		panic(http.ErrAbortHandler)
	}
	switch r.URL.Path {
	case "/lb/stats/sitewide/release-groups":
		var offset, count int
		fmt.Sscan(r.URL.Query().Get("offset"), &offset)
		fmt.Sscan(r.URL.Query().Get("count"), &count)
		list := []map[string]any{}
		for n := offset; n < min(offset+count, f.chart); n++ {
			entry := map[string]any{"release_group_mbid": albumNumber(n), "release_group_name": fmt.Sprint("Album ", n), "artist_name": "Artist"}
			switch n {
			case 0:
				entry["release_group_mbid"], entry["release_group_name"], entry["artist_name"] = blondeAlbum, "Blonde", "Frank Ocean"
			case 1: // the same album again, under another edition's cover
				entry["release_group_mbid"] = blondeAlbum
			case 2: // not matched to MusicBrainz
				entry["release_group_mbid"] = nil
			}
			list = append(list, entry)
		}
		send(map[string]any{"payload": map[string]any{"release_groups": list}})
	case "/lb/metadata/release_group/":
		// The real service answers 502 when the address gets too long.
		if strings.Count(r.URL.Query().Get("release_group_mbids"), ",") >= 50 {
			w.WriteHeader(502)
			return
		}
		if f.cut {
			f.cut = false
			w.Header().Set("Content-Length", "100")
			return
		}
		if f.down {
			w.WriteHeader(500)
			return
		}
		if r.URL.Query().Get("inc") != "tag" {
			f.sendDetails(send, r.URL.Query().Get("release_group_mbids"))
			return
		}
		out := map[string]any{}
		for id := range strings.SplitSeq(r.URL.Query().Get("release_group_mbids"), ",") {
			group := map[string]any{"type": "Album", "date": "2016-08-20", "caa_release_mbid": blondeEdition, "caa_id": 123}
			if id == albumNumber(3) {
				group["type"] = "Single"
			}
			// The tags of a few: an album's own, an artist's, and one that is no genre.
			tags := map[string]any{}
			switch id {
			case blondeAlbum:
				tags["release_group"] = []map[string]any{{"tag": "Alternative R&B", "genre_mbid": someEdition}, {"tag": "favourites"}}
				tags["artist"] = []map[string]any{{"tag": "pop", "genre_mbid": someEdition}}
			case okComputer, albumNumber(120):
				tags["artist"] = []map[string]any{{"tag": "alternative rock", "genre_mbid": someEdition}}
			case albumNumber(5):
				tags["release_group"] = []map[string]any{{"tag": "k-pop", "genre_mbid": someEdition}, {"tag": "rock"}}
				group["type"] = "EP"
			}
			if date := f.rock[id]; date != "" {
				group["date"], tags["release_group"] = date, []map[string]any{{"tag": "rock", "genre_mbid": someEdition}}
			}
			out[id] = map[string]any{"release_group": group, "tag": tags}
		}
		send(out)
	case "/lb/popularity/top-release-groups-for-artist/" + frankOcean:
		album := func(id, name, kind string) map[string]any {
			return map[string]any{"release_group_mbid": id, "artist": map[string]any{"name": "Frank Ocean", "artists": []map[string]any{{"artist_mbid": albumNumber(70)}, {"artist_mbid": frankOcean}}}, "release_group": map[string]any{"name": name, "type": kind, "date": "2012-07-10", "caa_release_mbid": someEdition, "caa_id": 9}}
		}
		guest, unnamed := album(albumNumber(53), "Flower Boy", "Album"), album(albumNumber(54), "Unnamed", "Album")
		guest["artist"] = map[string]any{"name": "Tyler", "artists": []map[string]any{{"artist_mbid": albumNumber(70)}}}
		unnamed["artist"] = map[string]any{"name": "Tyler", "artists": []any{}}
		send([]map[string]any{album(blondeAlbum, "Blonde", "Album"), guest, unnamed, album(albumNumber(50), "Channel Orange", "Album"), album(albumNumber(51), "Chanel", "Single"), album(albumNumber(52), "Unreleased", "EP")})
	case "/mb/artist/" + frankOcean:
		if f.memberless {
			w.WriteHeader(503)
			return
		}
		member := func(kind, direction string, n int, name string, ended bool, plays ...string) map[string]any {
			return map[string]any{"type": kind, "direction": direction, "ended": ended, "attributes": plays, "artist": map[string]any{"id": albumNumber(n), "name": name}}
		}
		send(map[string]any{"type": "Group", "relations": []map[string]any{
			member("member of band", "backward", 60, "Old Drummer", true, "drums"), member("member of band", "backward", 61, "The Singer", true, "original", "lead vocals"),
			member("member of band", "backward", 61, "The Singer", false, "guitar", "lead vocals"), member("member of band", "forward", 62, "Another Band", false), member("collaboration", "backward", 63, "A Friend", false)}})
	case "/mb/genre/all":
		fmt.Fprint(w, "hip hop\nrock\n\nodd, name\ntrip hop\n")
	case "/lb/popularity/release-group":
		if f.down || r.Method != "POST" {
			w.WriteHeader(500)
			return
		}
		send([]map[string]any{{"release_group_mbid": okComputer, "total_listen_count": 900}, {"release_group_mbid": blondeAlbum, "total_listen_count": nil}})
	case "/lb/explore/fresh-releases/":
		entry := func(n int, kind, second, date string, picture any) map[string]any {
			return map[string]any{"release_tags": []string{fmt.Sprint("genre ", n)}, "release_group_mbid": albumNumber(n), "release_name": fmt.Sprint("New ", n), "artist_credit_name": "Artist", "release_group_primary_type": kind, "release_group_secondary_type": second,
				"release_date": date, "caa_release_mbid": someEdition, "caa_id": picture}
		}
		send(map[string]any{"payload": map[string]any{"releases": []map[string]any{
			entry(1, "Album", "", "2026-12-01", 5), entry(2, "Single", "", "2026-12-02", 5), entry(3, "EP", "", "2026-12-03", 5),
			entry(4, "Album", "Audiobook", "2026-12-04", 5), entry(5, "Album", "", "2026-12-05", nil), entry(1, "Album", "", "2026-12-06", 5)}}})
	case "/mb/release-group":
		if strings.HasPrefix(r.URL.Query().Get("query"), "reid:") {
			send(map[string]any{"release-groups": []map[string]any{{"id": blondeAlbum, "releases": []map[string]any{{"id": blondeEdition}, {"id": someEdition}}}}})
			return
		}
		send(map[string]any{"release-groups": []map[string]any{
			{"id": blondeAlbum, "title": "Blonde", "primary-type": "Album", "first-release-date": "2016-08-20", "artist-credit": []map[string]any{{"name": "Frank Ocean"}}},
			{"id": okComputer, "title": "OK Computer", "primary-type": "Album", "first-release-date": "1997-05-21", "artist-credit": []map[string]any{{"name": "Radiohead", "joinphrase": " & "}, {"name": "Friends"}}},
			{"id": "../evil", "title": "Bad"}}})
	case "/mb/release-group/" + blondeAlbum:
		edition := func(id, status, date string, tracks int) map[string]any {
			return map[string]any{"id": id, "status": status, "date": date, "media": []map[string]any{{"track-count": tracks}}}
		}
		send(map[string]any{"id": blondeAlbum, "title": "Blonde", "primary-type": "Album", "secondary-types": []string{"Live"}, "first-release-date": "2016-08-20", "artist-credit": []map[string]any{{"name": "Frank Ocean"}},
			"genres": []map[string]any{{"name": "soul", "count": 2}, {"name": "r&b", "count": 9}},
			// A longer first pressing and a bootleg don't stand for the album.
			"releases": []map[string]any{edition(albumNumber(1), "Official", "2015-01-01", 19), edition(albumNumber(2), "Bootleg", "2014", 17), edition(someEdition, "Official", "2016-11-25", 17), edition(blondeEdition, "Official", "2016-08-20", 17)}})
	case "/mb/release/" + blondeEdition:
		send(map[string]any{"label-info": []map[string]any{{"label": nil}, {"label": map[string]any{"name": "Boys Don't Cry"}}}, "media": []map[string]any{
			{"position": 1, "tracks": []map[string]any{
				{"position": 1, "title": "Nikes", "length": 314000, "artist-credit": []map[string]any{{"name": "Frank Ocean"}}},
				{"position": 2, "title": "Ivy", "length": nil, "artist-credit": []map[string]any{{"name": "Someone Else"}}}}},
			{"position": 2, "tracks": []map[string]any{{"position": 1, "title": "Pink + White", "length": -1, "artist-credit": []map[string]any{{"name": "Frank Ocean"}}}}}}})
	default:
		w.WriteHeader(404)
	}
}

// sendDetails answers with all ListenBrainz knows about an album.
func (f *musicFixture) sendDetails(send func(any), id string) {
	if f.unknown || id != blondeAlbum {
		send(map[string]any{})
		return
	}
	by := func(name, join string) map[string]any {
		return map[string]any{"artist_credit_name": name, "join_phrase": join}
	}
	discs := []map[string]any{
		{"position": 1, "tracks": []map[string]any{
			{"position": 1, "name": "Nikes", "length": 314000, "artists": []any{by("Frank Ocean", "")}},
			{"position": 2, "name": "Ivy", "length": nil, "artists": []any{by("Someone", " & "), by("Else", "")}},
			{"position": 3, "name": "", "length": 1000, "artists": []any{}}}},
		{"position": 2, "tracks": []map[string]any{{"position": 1, "name": "Pink + White", "length": -1, "artists": []any{by("Frank Ocean", "")}}}}}
	if f.trackless {
		discs = nil
	}
	send(map[string]any{id: map[string]any{
		"artist":        map[string]any{"name": "Frank Ocean", "artists": []map[string]any{{"artist_mbid": frankOcean, "name": "Frank Ocean", "type": "Person"}, {"artist_mbid": "x", "name": "Bad"}}},
		"release_group": map[string]any{"name": "Blonde", "type": "Album", "date": "2016-08-20", "caa_release_mbid": blondeEdition, "caa_id": 123},
		"tag":           map[string]any{"release_group": []map[string]any{{"tag": "seen live", "count": 50}, {"tag": "soul", "count": 2, "genre_mbid": someEdition}, {"tag": "r&b", "count": 9, "genre_mbid": someEdition}}},
		"recording":     map[string]any{"mediums": discs}}})
}

func (f *musicFixture) hits(path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[path]
}

func (f *musicFixture) sent(path string) url.Values {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.query[path]
}

func musicPage(t *testing.T, a *App, token, query string) ([]map[string]any, float64) {
	t.Helper()
	w := apiRequest(a, "GET", "/api/discover/music?"+query, token, nil, nil)
	if w.Code != 200 {
		t.Fatal(query, w.Code, w.Body.String())
	}
	data := responseData(t, w)
	albums := []map[string]any{}
	for _, v := range data["results"].([]any) {
		albums = append(albums, v.(map[string]any))
	}
	return albums, data["total_pages"].(float64)
}

// catalogueAlbumItem puts an album on a server's music library.
func catalogueAlbumItem(t *testing.T, s *Store, external, ref string) {
	t.Helper()
	catalogueTitle(t, s, "movie", nil, nil)
	activityExec(t, s, "INSERT OR IGNORE INTO media_libraries(server_id,external_id,name) SELECT id,'music','Music' FROM media_servers")
	activityExec(t, s, "INSERT INTO media_items(library_id,server_id,external_id,title,item_type,musicbrainz_ref) SELECT id,server_id,?,'Album','album',? FROM media_libraries WHERE external_id='music'", external, ref)
}

func TestMusicChart(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	f := newMusicFixture(t, a)
	member := discoverMember(t, s, owner)
	catalogueAlbumItem(t, s, "blonde", "release-group/"+blondeAlbum)

	albums, pages := musicPage(t, a, member, "")
	first := albums[0]
	if len(albums) != 20 || pages != 2 || first["title"] != "Blonde" || first["artist"] != "Frank Ocean" || first["type"] != "Album" || first["year"] != float64(2016) {
		t.Fatal("the week's most played albums, twenty at a time", len(albums), pages, first)
	}
	if !strings.Contains(first["cover_url"].(string), url.QueryEscape("covers/release/"+blondeEdition+"/123.jpg")) {
		t.Fatal("cover", first["cover_url"])
	}
	// The repeat, the entry MusicBrainz doesn't know and the single are left out.
	if albums[1]["title"] != "Album 4" {
		t.Fatal(albums[1])
	}
	if got := first["availability"].([]any); len(got) != 1 || got[0].(map[string]any)["library"] != "Music" || got[0].(map[string]any)["link"] != nil {
		t.Fatal("where it is, without an administrator's link", got)
	}
	if f.sent("/lb/stats/sitewide/release-groups").Get("range") != "this_week" || f.hits("/lb/stats/sitewide/release-groups") != 1 {
		t.Fatal("one block is enough for the first page")
	}
	// 130 ranked, less three left out: six full pages and one of seven.
	last, pages := musicPage(t, a, member, "sort=popular-week&page=7")
	if len(last) != 7 || pages != 7 || last[6]["title"] != "Album 129" {
		t.Fatal("the chart ends", len(last), pages)
	}
	musicPage(t, a, member, "sort=popular-all")
	if f.sent("/lb/stats/sitewide/release-groups").Get("range") != "all_time" {
		t.Fatal("range")
	}
	if admin, _ := musicPage(t, a, owner, ""); admin[0]["availability"].([]any)[0].(map[string]any)["link"] == nil {
		t.Fatal("an administrator can open the item")
	}
}

func TestMusicNewAlbums(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	f := newMusicFixture(t, a)
	member := discoverMember(t, s, owner)
	newest, pages := musicPage(t, a, member, "sort=release-desc")
	if len(newest) != 2 || pages != 1 || newest[0]["title"] != "New 3" || newest[1]["title"] != "New 1" {
		t.Fatal("albums and EPs with a cover, once each, newest first", newest)
	}
	oldest, _ := musicPage(t, a, member, "sort=release-asc")
	again, _ := musicPage(t, a, member, "sort=release-desc")
	if oldest[0]["title"] != "New 1" || again[0]["title"] != "New 3" || f.hits("/lb/explore/fresh-releases/") != 1 {
		t.Fatal("turning the list around leaves the shared one alone", oldest, again)
	}
}

func TestMusicSurvivesDroppedConnections(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	f := newMusicFixture(t, a)
	member := discoverMember(t, s, owner)
	drop := func(n int) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.drops = n
	}
	drop(9)
	f.cut = true
	if albums, _ := musicPage(t, a, member, ""); len(albums) != 20 {
		t.Fatal("nine dropped connections in a row and an answer cut short", albums)
	}
	// The list gets old while ListenBrainz is away: it is still shown.
	a.music.mu.Lock()
	for _, got := range a.music.answers {
		got.expires = time.Now().Add(-time.Second)
	}
	a.music.mu.Unlock()
	// It is shown right away, and only one replacement is fetched behind it.
	before := f.hits("/lb/stats/sitewide/release-groups")
	musicPage(t, a, member, "")
	musicPage(t, a, member, "")
	waitForMusic(t, a, func() bool { return f.hits("/lb/stats/sitewide/release-groups") == before+1 })
	a.music.mu.Lock()
	for _, got := range a.music.answers {
		got.expires = time.Now().Add(-time.Second)
	}
	a.music.mu.Unlock()
	drop(1000)
	if albums, _ := musicPage(t, a, member, ""); len(albums) != 20 || albums[0]["title"] != "Blonde" {
		t.Fatal("the last good list", albums)
	}
	if w := apiRequest(a, "GET", "/api/discover/music?sort=popular-year", member, nil, nil); w.Code != 503 {
		t.Fatal("a list never read can't be shown", w.Code)
	}
}

// waitForMusic waits until nothing is being renewed and reached is true.
func waitForMusic(t *testing.T, a *App, reached func() bool) {
	t.Helper()
	for range 500 {
		a.music.mu.Lock()
		renewing := false
		for _, got := range a.music.answers {
			renewing = renewing || got.renewing
		}
		a.music.mu.Unlock()
		if !renewing && reached() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the lists were not renewed")
}

func TestMusicOldListsAreRenewedBehindTheScenes(t *testing.T) {
	c := newMusicCatalogue()
	next, fail, asked := "first", error(nil), make(chan struct{}, 10)
	hold := make(chan struct{}, 10)
	read := func(key string, keep musicKeep) string {
		t.Helper()
		got, err := c.answer(t.Context(), key, keep, func(_ context.Context, out *musicAnswer) error {
			asked <- struct{}{}
			<-hold
			out.albums = []catalogueAlbum{{Title: next}}
			return fail
		})
		if err != nil {
			t.Fatal(err)
		}
		return got.albums[0].Title
	}
	expire := func() {
		c.mu.Lock()
		c.answers["list"].expires = time.Now().Add(-time.Second)
		c.mu.Unlock()
	}
	renewed := func() {
		for {
			c.mu.Lock()
			done := !c.answers["list"].renewing
			c.mu.Unlock()
			if done {
				return
			}
			time.Sleep(time.Millisecond)
		}
	}
	hold <- struct{}{}
	read("list", keepList)
	<-asked
	expire()
	next = "second"
	// Nothing lets the fetch finish yet, and still the old list is there.
	for range 2 {
		if read("list", keepList) != "first" {
			t.Fatal("the old list shows meanwhile")
		}
	}
	<-asked
	hold <- struct{}{}
	renewed()
	if read("list", keepList) != "second" || len(asked) != 0 {
		t.Fatal("one fetch renews the list")
	}
	expire()
	next, fail = "broken", errMusicUnavailable
	read("list", keepList)
	<-asked
	hold <- struct{}{}
	renewed()
	if read("list", keepList) != "second" || len(asked) != 0 {
		t.Fatal("a failure keeps the old list, and isn't tried again at once")
	}
	// Searches never push a list out.
	fail = nil
	expire()
	c.forgetOld(time.Now())
	if c.answers["list"] == nil {
		t.Fatal("an old list stays")
	}
}

func TestMusicSearch(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	f := newMusicFixture(t, a)
	member := discoverMember(t, s, owner)
	// Being busy is told at once, so whoever searches can see it and ask again.
	f.busy = 2
	search := "query=" + url.QueryEscape(`ok "OR" \computer`)
	for range 2 {
		w := apiRequest(a, "GET", "/api/discover/music?"+search, member, nil, nil)
		if w.Code != 503 || w.Header().Get("Retry-After") != "1" || !strings.Contains(w.Body.String(), `"MUSIC_BUSY"`) {
			t.Fatal("busy", w.Code, w.Header(), w.Body.String())
		}
	}
	albums, _ := musicPage(t, a, member, search)
	if len(albums) != 2 || albums[0]["title"] != "OK Computer" || albums[0]["artist"] != "Radiohead & Friends" || albums[1]["title"] != "Blonde" {
		t.Fatal("most played first, after MusicBrainz was busy twice", albums)
	}
	want := `(releasegroup:"ok" OR artist:"ok") AND (releasegroup:"OR" OR artist:"OR") AND (releasegroup:"computer" OR artist:"computer") AND primarytype:(album OR ep) AND status:official`
	if got := f.sent("/mb/release-group").Get("query"); got != want {
		t.Fatal("typed quotes are never syntax", got)
	}
	// Plays and covers are extras: without them the results still come.
	f.mu.Lock()
	f.down = true
	f.mu.Unlock()
	asked := f.hits("/lb/metadata/release_group/")
	albums, _ = musicPage(t, a, member, "query=blonde")
	if tries := f.hits("/lb/metadata/release_group/") - asked; tries != musicTries {
		t.Fatal("a service that answers with an error isn't pressed as often as a dropped connection", tries)
	}
	if len(albums) != 2 || albums[0]["title"] != "Blonde" || !strings.Contains(albums[0]["cover_url"].(string), url.QueryEscape("release-group/"+blondeAlbum+"/front.jpg")) {
		t.Fatal(albums)
	}
	if none, _ := musicPage(t, a, member, "query="+url.QueryEscape(`"`)); len(none) != 0 {
		t.Fatal("nothing left to search for", none)
	}
}

func TestMusicAlbumPage(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	f := newMusicFixture(t, a)
	member := discoverMember(t, s, owner)
	page := func(second string) map[string]any {
		t.Helper()
		clear(a.music.answers)
		w := apiRequest(a, "GET", "/api/discover/music/"+blondeAlbum, member, nil, nil)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		album := responseData(t, w)["album"].(map[string]any)
		tracks := album["tracks"].([]any)
		if album["title"] != "Blonde" || album["artist"] != "Frank Ocean" || album["type"] != "Album" || album["release_date"] != "2016-08-20" || fmt.Sprint(album["genres"]) != "[r&b soul]" {
			t.Fatal(album)
		}
		if second == "" {
			return album
		}
		if len(tracks) != 3 {
			t.Fatal(tracks)
		}
		one, two, three := tracks[0].(map[string]any), tracks[1].(map[string]any), tracks[2].(map[string]any)
		if one["title"] != "Nikes" || one["duration_ms"] != float64(314000) || one["artist"] != "" || two["artist"] != second || two["duration_ms"] != nil || three["disc"] != float64(2) || three["duration_ms"] != nil {
			t.Fatal(tracks)
		}
		return album
	}
	set := func(change func()) {
		f.mu.Lock()
		defer f.mu.Unlock()
		change()
	}
	album := page("Someone & Else")
	if album["label"] != "" || len(album["kinds"].([]any)) != 0 || !strings.Contains(album["cover_url"].(string), url.QueryEscape("covers/release/"+blondeEdition+"/123.jpg")) || f.hits("/mb/release-group/"+blondeAlbum) != 0 {
		t.Fatal("ListenBrainz alone describes the album", album)
	}
	// MusicBrainz stands in when ListenBrainz doesn't know the album, has no
	// tracks for it or can't be reached.
	for n, change := range []func(){func() { f.unknown = true }, func() { f.unknown, f.trackless = false, true }, func() { f.trackless, f.down = false, true }} {
		set(change)
		if album := page("Someone Else"); album["label"] != "Boys Don't Cry" || fmt.Sprint(album["kinds"]) != "[Live]" || f.hits("/mb/release-group/"+blondeAlbum) != n+1 {
			t.Fatal("MusicBrainz stands in", n, album)
		}
	}
	set(func() { f.down, f.trackless, f.busy = false, true, 100 })
	if album := page(""); len(album["tracks"].([]any)) != 0 {
		t.Fatal("an album without tracks is better than none", album)
	}
	set(func() { f.trackless, f.busy = false, 0 })
	for _, id := range []string{okComputer, "603", strings.ToUpper(blondeAlbum)} {
		if w := apiRequest(a, "GET", "/api/discover/music/"+id, member, nil, nil); w.Code != 404 {
			t.Fatal(id, w.Code)
		}
	}
}

func TestMusicFailuresAndValidation(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	f := newMusicFixture(t, a)
	member := discoverMember(t, s, owner)
	for _, query := range []string{"sort=rating-desc", "page=0", "page=x", "query=" + strings.Repeat("a", 201)} {
		if w := apiRequest(a, "GET", "/api/discover/music?"+query, member, nil, nil); w.Code != 400 {
			t.Fatal(query, w.Code)
		}
	}
	if w := apiRequest(a, "GET", "/api/discover/music", "", nil, nil); w.Code != 401 {
		t.Fatal("signed out", w.Code)
	}
	f.mu.Lock()
	f.down, f.busy = true, 100
	f.mu.Unlock()
	for _, path := range []string{"", "?query=blonde", "/" + blondeAlbum} {
		if w := apiRequest(a, "GET", "/api/discover/music"+path, member, nil, nil); w.Code != 503 {
			t.Fatal(path, w.Code, w.Body.String())
		}
	}
	f.mu.Lock()
	f.down, f.busy = false, 0
	f.mu.Unlock()
	if albums, _ := musicPage(t, a, member, ""); len(albums) != 20 {
		t.Fatal("a failure isn't remembered")
	}
	activityExec(t, s, "UPDATE discover_settings SET enabled=0 WHERE singleton=1")
	if w := apiRequest(a, "GET", "/api/discover/music", member, nil, nil); w.Code != 404 {
		t.Fatal("Discover is off", w.Code)
	}
}

func TestAlbumEditionsAreMatched(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	f := newMusicFixture(t, a)
	unknown := albumNumber(77)
	catalogueAlbumItem(t, s, "one", "release/"+blondeEdition)
	catalogueAlbumItem(t, s, "two", "release/"+someEdition)
	catalogueAlbumItem(t, s, "three", "release/"+unknown)
	if albums, _ := musicPage(t, a, owner, ""); len(albums[0]["availability"].([]any)) != 0 {
		t.Fatal("an edition alone doesn't name its album")
	}
	now := time.Now()
	match := func(at time.Time) bool {
		t.Helper()
		ran, err := a.matchAlbumEditions(context.Background(), at)
		if err != nil {
			t.Fatal(err)
		}
		return ran
	}
	if !match(now) || match(now) {
		t.Fatal("each edition is asked about once")
	}
	if albums, _ := musicPage(t, a, owner, ""); len(albums[0]["availability"].([]any)) != 1 {
		t.Fatal("two editions in one library are one place", albums[0])
	}
	if countRows(t, s, "SELECT count(*) FROM album_editions WHERE release_group_id IS NULL AND release_id=?", unknown) != 1 {
		t.Fatal("an unknown edition is remembered as unknown")
	}
	if !match(now.Add(albumEditionRetry + time.Hour)) {
		t.Fatal("an unknown edition is asked about again later")
	}
	if got := f.sent("/mb/release-group").Get("query"); got != "reid:("+unknown+")" {
		t.Fatal("only the unknown one", got)
	}
	activityExec(t, s, "UPDATE discover_settings SET enabled=0 WHERE singleton=1")
	if match(now.Add(10 * albumEditionRetry)) {
		t.Fatal("nothing is looked up while Discover is off")
	}
}

func TestMusicServicesAreAskedOneAtATime(t *testing.T) {
	c := newMusicCatalogue()
	turns := &c.listenTurns
	turns.gap = 30 * time.Millisecond
	started := time.Now()
	var all sync.WaitGroup
	for range 4 {
		all.Go(func() {
			if err := c.waitTurn(t.Context(), turns); err != nil {
				t.Error(err)
			}
		})
	}
	all.Wait()
	if took := time.Since(started); took < 90*time.Millisecond {
		t.Fatal("four requests are three gaps apart", took)
	}
	turns.gap = time.Hour
	_ = c.waitTurn(t.Context(), turns)
	short, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	before := turns.next
	if c.waitTurn(short, turns) == nil || turns.next != before {
		t.Fatal("a turn too late to use isn't taken")
	}
	if err := c.waitTurn(short, &c.brainzTurns); err != nil {
		t.Fatal("the services have turns of their own", err)
	}
	for said, atMost := range map[string]time.Duration{"7": 7 * time.Second, "9000000000": musicHoldMax, "soon": 0, "-4": 0} {
		held := musicTurns{}
		c.holdOff(&held, said)
		if wait := time.Until(held.next); wait > atMost || atMost > 0 && wait < atMost-time.Second {
			t.Fatal(said, wait)
		}
	}
}

func TestMusicAnswersAreShared(t *testing.T) {
	c := newMusicCatalogue()
	calls := 0
	release := make(chan struct{})
	fetch := func(_ context.Context, out *musicAnswer) error {
		calls++
		<-release
		out.albums = []catalogueAlbum{{ID: blondeAlbum}}
		return nil
	}
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.answer(gone, "k", keepSearch, fetch); err == nil {
		t.Fatal("a caller that left gets nothing")
	}
	var all sync.WaitGroup
	for range 5 {
		all.Go(func() {
			if got, err := c.answer(t.Context(), "k", keepSearch, fetch); err != nil || len(got.albums) != 1 {
				t.Error(got, err)
			}
		})
	}
	close(release)
	all.Wait()
	if calls != 1 {
		t.Fatal("one fetch serves everyone", calls)
	}
	for n := range musicAnswerLimit + 20 {
		c.answer(t.Context(), albumNumber(n), keepSearch, func(context.Context, *musicAnswer) error { return nil })
	}
	if len(c.answers) > musicAnswerLimit {
		t.Fatal("answers are limited", len(c.answers))
	}
}
