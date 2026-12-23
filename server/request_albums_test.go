package main

import (
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

var albumRequest = map[string]any{"media_type": "album", "album_id": blondeAlbum}

// albumFixture is a fake Lidarr with a library of artists and albums. It
// records every write.
type albumFixture struct {
	*httptest.Server
	mu      sync.Mutex
	artists map[int64]map[string]any
	albums  map[int64]map[string]any
	queue   []map[string]any
	writes  []string
	bodies  []map[string]any
}

func newAlbumFixture(t *testing.T) *albumFixture {
	t.Helper()
	f := &albumFixture{artists: map[int64]map[string]any{}, albums: map[int64]map[string]any{}, queue: []map[string]any{}}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.Close)
	return f
}

func (f *albumFixture) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("X-Api-Key") != arrFixtureKey {
		w.WriteHeader(401)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/v1")
	var body map[string]any
	if r.Method != "GET" {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		f.writes = append(f.writes, r.Method+" "+path)
		f.bodies = append(f.bodies, body)
	}
	send := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	album := func(id int64) map[string]any {
		out := maps.Clone(f.albums[id])
		out["artist"] = f.artists[out["artistId"].(int64)]
		return out
	}
	last := func() int64 { id, _ := strconv.ParseInt(path[strings.LastIndex(path, "/")+1:], 10, 64); return id }
	switch {
	case path == "/system/status":
		send(map[string]any{"appName": "Lidarr", "version": "3.1.0.4875"})
	case path == "/qualityprofile":
		send([]map[string]any{{"id": 3, "name": "Lossless"}})
	case path == "/metadataprofile":
		send([]map[string]any{{"id": 5, "name": "Standard"}})
	case path == "/rootfolder":
		send([]map[string]any{{"path": "/music", "accessible": true, "freeSpace": 1}})
	case path == "/tag":
		send([]map[string]any{{"id": 2, "label": "mum"}})
	case path == "/album" && r.Method == "GET":
		out := []map[string]any{}
		for id, a := range f.albums {
			if a["foreignAlbumId"] == r.URL.Query().Get("foreignAlbumId") {
				out = append(out, album(id))
			}
		}
		send(out)
	case path == "/album/lookup":
		if r.URL.Query().Get("term") != "lidarr:"+blondeAlbum {
			send([]any{})
			return
		}
		artist := map[string]any{"id": 0, "artistName": "Frank Ocean", "foreignArtistId": albumNumber(77), "monitored": false}
		for _, known := range f.artists {
			artist = known
		}
		send([]map[string]any{{"id": 0, "title": "Blonde", "foreignAlbumId": blondeAlbum, "monitored": false, "artist": artist}})
	case path == "/album" && r.Method == "POST":
		artist := body["artist"].(map[string]any)
		if id, _ := artist["id"].(float64); id == 0 {
			artist["id"] = 9
			f.artists[9] = artist
		}
		f.add(41, body["foreignAlbumId"].(string), true)
		w.WriteHeader(201)
		send(album(41))
	case path == "/album/monitor":
		for _, id := range body["albumIds"].([]any) {
			f.albums[int64(id.(float64))]["monitored"] = body["monitored"]
		}
		w.WriteHeader(202)
		send([]any{})
	case strings.HasPrefix(path, "/album/"):
		if f.albums[last()] == nil {
			w.WriteHeader(404)
			return
		}
		send(album(last()))
	case strings.HasPrefix(path, "/artist/"):
		if r.Method == "PUT" {
			f.artists[last()] = body
		}
		send(f.artists[last()])
	case path == "/queue":
		send(map[string]any{"page": 1, "pageSize": 200, "totalRecords": len(f.queue), "records": f.queue})
	case path == "/wanted/missing" || path == "/wanted/cutoff":
		send(map[string]any{"page": 1, "pageSize": 50, "totalRecords": 0, "records": []any{}})
	case path == "/command":
		w.WriteHeader(201)
		send(map[string]any{"id": 1})
	default:
		w.WriteHeader(404)
	}
}

// add puts an album by the one artist in the library.
func (f *albumFixture) add(id int64, albumID string, monitored bool) {
	f.albums[id] = map[string]any{"id": id, "artistId": int64(9), "title": "Blonde", "foreignAlbumId": albumID, "monitored": monitored,
		"releaseDate": "2016-08-20T00:00:00Z", "statistics": map[string]any{"trackCount": 17, "totalTrackCount": 17, "trackFileCount": 0}}
}

func (f *albumFixture) addArtist(monitored bool) {
	f.artists[9] = map[string]any{"id": 9, "artistName": "Frank Ocean", "foreignArtistId": albumNumber(77), "monitored": monitored, "qualityProfileId": 1, "path": "/other/Frank Ocean"}
}

func (f *albumFixture) set(change func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change()
}

func (f *albumFixture) sent() ([]string, []map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.writes), slices.Clone(f.bodies)
}

func lidarrRequestsBody(address string, revision int64) map[string]any {
	body := lidarrBody("Music", address, arrFixtureKey, revision)
	body["is_default"], body["quality_profile_id"], body["metadata_profile_id"], body["root_folder"], body["tags"] = true, 3, 5, "/music", []int64{2}
	return body
}

// albumSetup has a Lidarr that takes requests and a member who may ask for
// albums and nothing else.
func albumSetup(t *testing.T) (*App, *Store, string, string, *albumFixture) {
	t.Helper()
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newMusicFixture(t, a)
	f := newAlbumFixture(t)
	if w := apiRequest(a, "POST", "/api/arr-apps", owner, lidarrRequestsBody(f.URL, 0), nil); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	member, _ := requestMember(t, a, s, owner, "listener", "request_music")
	return a, s, owner, member, f
}

// approvedAlbum is albumSetup with an approved request for Blonde.
func approvedAlbum(t *testing.T) (*App, *Store, string, *albumFixture, float64) {
	t.Helper()
	a, s, owner, member, f := albumSetup(t)
	if w := request(a, member, albumRequest); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	pending := reviewList(t, a, owner, "pending")[0].(map[string]any)
	if w := decide(a, owner, pending["id"], "approve", map[string]any{"revision": pending["revision"]}); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	return a, s, owner, f, pending["id"].(float64)
}

func TestAlbumsAreRequestedAndListed(t *testing.T) {
	a, s, owner, member, _ := albumSetup(t)
	if f := sessionFlags(t, a, member); f["request_music"] != true || f["request_movies"] != true {
		t.Fatal(f)
	}
	if w := request(a, member, movieRequest); w.Code != 403 {
		t.Fatal("Request Music let someone ask for a movie", w.Code)
	}
	movies, _ := requestMember(t, a, s, owner, "watcher", "request_movies", "request_series")
	if w := request(a, movies, albumRequest); w.Code != 403 {
		t.Fatal("an album was requested without Request Music", w.Code)
	}
	for name, body := range map[string]map[string]any{
		"no ID":       {"media_type": "album"},
		"bad ID":      {"media_type": "album", "album_id": "../evil"},
		"a TMDB ID":   {"media_type": "album", "album_id": blondeAlbum, "tmdb_id": 603},
		"4K":          {"media_type": "album", "album_id": blondeAlbum, "is_4k": true},
		"seasons":     {"media_type": "album", "album_id": blondeAlbum, "seasons": []int{1}},
		"movie by it": {"media_type": "movie", "tmdb_id": 603, "album_id": blondeAlbum},
	} {
		if w := request(a, member, body); w.Code != 400 {
			t.Fatal(name, w.Code, w.Body.String())
		}
	}
	if w := request(a, member, albumRequest); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request(a, member, albumRequest); w.Code != 409 {
		t.Fatal("asked twice", w.Code, w.Body.String())
	}
	mine := myRequests(t, a, member)[0].(map[string]any)
	if mine["media_type"] != "album" || mine["album_id"] != blondeAlbum || mine["tmdb_id"] != nil || mine["title"] != "Blonde" || mine["artist"] != "Frank Ocean" ||
		mine["year"] != float64(2016) || mine["status"] != "pending" {
		t.Fatal(mine)
	}
	album := responseData(t, apiRequest(a, "GET", "/api/discover/music/"+blondeAlbum, member, nil, nil))
	if !strings.Contains(mustJSON(t, album), `"status":"pending"`) {
		t.Fatal("the album page doesn't show the request", album)
	}
	w := apiRequest(a, "GET", "/api/admin-requests?status=all&media_type=album&album_id="+blondeAlbum, owner, nil, nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"artist":"Frank Ocean"`) {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := apiRequest(a, "GET", "/api/admin-requests?status=all&media_type=album&album_id=x", owner, nil, nil); w.Code != 400 {
		t.Fatal(w.Code)
	}
	if countRows(t, s, "SELECT count(*) FROM admin_notifications WHERE notification_type='REQUEST_PENDING'") == 0 {
		t.Fatal("nobody was told")
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestAutoApproveMusicSendsAlbumsStraightAway(t *testing.T) {
	a, s, owner, _, _ := albumSetup(t)
	trusted, _ := requestMember(t, a, s, owner, "trusted", "request_music", "auto_approve_music")
	if w := request(a, trusted, albumRequest); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM request_handoffs WHERE kind='lidarr'") != 1 {
		t.Fatal("the album wasn't queued for Lidarr")
	}
}

func TestAlbumRequestsCanBeFollowed(t *testing.T) {
	a, s, owner, member, _ := albumSetup(t)
	if w := request(a, member, albumRequest); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	other, _ := requestMember(t, a, s, owner, "other", "request_music")
	if w := follow(a, other, albumRequest); w.Code != 200 || countRows(t, s, "SELECT count(*) FROM media_request_followers") != 1 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := follow(a, other, map[string]any{"media_type": "album", "album_id": blondeAlbum, "is_4k": true}); w.Code != 400 {
		t.Fatal(w.Code)
	}
	if w := unfollow(a, other, albumRequest); w.Code != 200 || countRows(t, s, "SELECT count(*) FROM media_request_followers") != 0 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestAlbumsCountTowardsTheirOwnLimit(t *testing.T) {
	a, _, owner, member, _ := albumSetup(t)
	saveDefaultLimits(t, a, owner, map[string]any{"album_limit": 1, "movie_limit": 5})
	if left := allowance(t, a, member)["albums"].(map[string]any); left["limit"] != 1.0 || left["used"] != 0.0 {
		t.Fatal(left)
	}
	if w := request(a, member, albumRequest); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	view := allowance(t, a, member)
	if view["albums"].(map[string]any)["used"] != 1.0 || view["movies"].(map[string]any)["used"] != 0.0 {
		t.Fatal(view)
	}
	if w := request(a, member, map[string]any{"media_type": "album", "album_id": okComputer}); w.Code == 201 {
		t.Fatal("went over the limit")
	}
}

func TestApprovedAlbumsAreAddedWithTheirArtist(t *testing.T) {
	a, s, _, f, id := approvedAlbum(t)
	runHandoff(t, a)
	writes, bodies := f.sent()
	if len(writes) != 1 || writes[0] != "POST /album" {
		status, code := requestStatus(t, s, id)
		t.Fatal(writes, status, code)
	}
	add := bodies[0]
	artist, options := add["artist"].(map[string]any), add["addOptions"].(map[string]any)
	if add["foreignAlbumId"] != blondeAlbum || add["monitored"] != true || options["searchForNewAlbum"] != true {
		t.Fatal(add)
	}
	if artist["qualityProfileId"] != 3.0 || artist["metadataProfileId"] != 5.0 || artist["rootFolderPath"] != "/music" || artist["monitored"] != true ||
		artist["monitorNewItems"] != "none" || !strings.Contains(mustJSON(t, artist["addOptions"]), blondeAlbum) {
		t.Fatal("the artist wasn't added with the app's settings and only this album", artist)
	}
	if status, _ := requestStatus(t, s, id); status != "processing" {
		t.Fatal(status)
	}
}

func TestAlbumsAlreadyInLidarrAreMonitoredAndSearched(t *testing.T) {
	for name, c := range map[string]struct {
		artist, album bool
		want          []string
	}{
		"both monitored":     {true, true, []string{"POST /command"}},
		"artist unmonitored": {false, true, []string{"PUT /artist/9", "PUT /album/monitor", "POST /command"}},
		"album unmonitored":  {true, false, []string{"PUT /album/monitor", "POST /command"}},
	} {
		a, s, _, f, id := approvedAlbum(t)
		f.set(func() { f.addArtist(c.artist); f.add(41, blondeAlbum, c.album) })
		runHandoff(t, a)
		writes, bodies := f.sent()
		if !slices.Equal(writes, c.want) {
			t.Fatal(name, writes)
		}
		if search := bodies[len(bodies)-1]; search["name"] != "AlbumSearch" || mustJSON(t, search["albumIds"]) != "[41]" {
			t.Fatal(name, search)
		}
		if status, _ := requestStatus(t, s, id); status != "processing" {
			t.Fatal(name, status)
		}
	}
}

func TestNewAlbumOfAKnownArtistKeepsTheArtistsSettings(t *testing.T) {
	a, _, _, f, _ := approvedAlbum(t)
	f.set(func() { f.addArtist(false) })
	runHandoff(t, a)
	writes, bodies := f.sent()
	if !slices.Equal(writes, []string{"PUT /artist/9", "POST /album"}) || bodies[0]["monitored"] != true || bodies[0]["qualityProfileId"] != 1.0 || bodies[0]["path"] != "/other/Frank Ocean" {
		t.Fatal(writes, bodies)
	}
}

// While Lidarr is still adding an artist it unmonitors every album it wasn't
// told about, so another one waits.
func TestAlbumsWaitWhileLidarrAddsTheArtist(t *testing.T) {
	a, s, _, f, id := approvedAlbum(t)
	f.set(func() {
		f.addArtist(true)
		f.artists[9]["addOptions"] = map[string]any{"monitor": "unknown", "albumsToMonitor": []string{okComputer}}
	})
	runHandoff(t, a)
	if writes, _ := f.sent(); len(writes) != 0 || handoffStage(t, s, id) != "queued" {
		t.Fatal(writes)
	}
	if status, _ := requestStatus(t, s, id); status != "approved" {
		t.Fatal(status)
	}
	activityExec(t, s, "UPDATE request_handoffs SET next_attempt_at='2000-01-01T00:00:00Z'")
	f.set(func() { delete(f.artists[9], "addOptions") })
	runHandoff(t, a)
	if status, _ := requestStatus(t, s, id); status != "processing" {
		t.Fatal(status)
	}
}

func albumInLibrary(t *testing.T, s *Store, ref string) {
	t.Helper()
	catalogueTitle(t, s, "movie", 13, nil)
	activityExec(t, s, "UPDATE media_items SET item_type='album',tmdb_id=NULL,musicbrainz_ref=? WHERE tmdb_id=13", ref)
}

func TestAlbumRequestsCompleteFromAMediaServer(t *testing.T) {
	for name, ref := range map[string]string{"by album": "release-group/" + blondeAlbum, "by edition": "release/" + blondeEdition} {
		a, s, _, _, id := approvedAlbum(t)
		runHandoff(t, a)
		if n := checkRequests(t, a); n != 0 {
			t.Fatal(name, "completed early")
		}
		activityExec(t, s, "INSERT OR IGNORE INTO album_editions(release_id,release_group_id,checked_at) VALUES(?,?,'2026-01-01T00:00:00Z')", blondeEdition, blondeAlbum)
		albumInLibrary(t, s, ref)
		checkRequests(t, a)
		if status, _ := requestStatus(t, s, id); status != "completed" {
			t.Fatal(name, status)
		}
		if countRows(t, s, "SELECT count(*) FROM admin_notifications WHERE notification_type='REQUEST_AVAILABLE'") != 1 {
			t.Fatal(name, "the listener wasn't told")
		}
	}
}

func TestAlbumRequestsCompleteFromLidarr(t *testing.T) {
	has := func(f *albumFixture) {
		f.set(func() {
			f.albums[41]["statistics"] = map[string]any{"trackCount": 17, "totalTrackCount": 17, "trackFileCount": 17}
		})
	}
	t.Run("without a music library", func(t *testing.T) {
		a, s, _, f, id := approvedAlbum(t)
		runHandoff(t, a)
		checkRequests(t, a)
		if status, _ := requestStatus(t, s, id); status != "processing" {
			t.Fatal(status)
		}
		has(f)
		checkRequests(t, a)
		if status, _ := requestStatus(t, s, id); status != "completed" {
			t.Fatal(status)
		}
	})
	t.Run("a day later when the library doesn't recognise it", func(t *testing.T) {
		a, s, _, f, id := approvedAlbum(t)
		albumInLibrary(t, s, "release-group/"+okComputer)
		runHandoff(t, a)
		has(f)
		checkRequests(t, a)
		if status, _ := requestStatus(t, s, id); status != "processing" {
			t.Fatal("Lidarr decided before the media server had time", status)
		}
		activityExec(t, s, "UPDATE request_handoffs SET arr_ready_at=?", utcTimestamp(time.Now().Add(-25*time.Hour)))
		checkRequests(t, a)
		if status, _ := requestStatus(t, s, id); status != "completed" {
			t.Fatal(status)
		}
	})
}

func TestAlbumDownloadsShowOnTheRequest(t *testing.T) {
	a, s, owner, f, id := approvedAlbum(t)
	runHandoff(t, a)
	f.set(func() { f.queue = []map[string]any{queueRecord(map[string]any{"albumId": 41, "artistId": 9})} })
	refreshDownloads(t, a)
	if admin, _ := requestDownload(t, a, s, owner, id); admin == nil || admin.(map[string]any)["percent"] != 75.0 {
		t.Fatal(admin)
	}
}

func TestLidarrNeedsItsRequestSettingsToTakeRequests(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newMusicFixture(t, a)
	f := newAlbumFixture(t)
	w := apiRequest(a, "POST", "/api/arr-apps", owner, lidarrBody("Music", f.URL, arrFixtureKey, 0), nil)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	path := "/api/arr-apps/" + itoa(int64(arrAppFromResponse(t, w)["id"].(float64)))
	if w := apiRequest(a, "PUT", path+"/requests", owner, map[string]any{"revision": 1, "takes_requests": true}, nil); w.Code != 409 || !strings.Contains(w.Body.String(), "ARR_REQUEST_SETTINGS_NEEDED") {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, missing := range []string{"quality_profile_id", "metadata_profile_id", "root_folder"} {
		body := lidarrRequestsBody(f.URL, 1)
		body[missing] = lidarrBody("", "", "", 0)[missing]
		if w := apiRequest(a, "PUT", path, owner, body, nil); w.Code != 400 {
			t.Fatal("saved without", missing, w.Code)
		}
	}
	body := lidarrRequestsBody(f.URL, 1)
	body["metadata_profile_id"] = 99
	if w := apiRequest(a, "PUT", path, owner, body, nil); w.Code == 200 {
		t.Fatal("saved a metadata profile Lidarr doesn't have")
	}
	body = lidarrRequestsBody(f.URL, 1)
	body["is_default"] = false
	if w := apiRequest(a, "PUT", path, owner, body, nil); w.Code != 200 || arrAppFromResponse(t, w)["metadata_profile_id"] != 5.0 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := apiRequest(a, "PUT", path+"/requests", owner, map[string]any{"revision": 2, "takes_requests": true}, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM arr_apps WHERE kind='lidarr' AND is_default=1") != 1 {
		t.Fatal("Lidarr doesn't take requests")
	}
}

func TestAlbumNotices(t *testing.T) {
	year := int64(2016)
	notice := requestNotice{Kind: noticeRequestAvailable, MediaType: "album", Title: "Blonde", Artist: "Frank Ocean", Year: &year}
	if _, text := notice.text(); text != `"Blonde" by Frank Ocean (2016) is ready to listen to.` {
		t.Fatal(text)
	}
	if got := publicPoster("covers/release/" + blondeEdition + "/123.jpg"); got != "" {
		t.Fatal("a cover was given a TMDB address", got)
	}
}

// A requested title that is already downloading isn't searched for again.
func TestRequestSearchesSkipWhatIsAlreadyDownloading(t *testing.T) {
	for _, kind := range []string{"radarr", "sonarr"} {
		a, s, _, f, id, server, remote := searchRequestSetup(t, kind)
		activityExec(t, s, "UPDATE request_handoffs SET sent_at=? WHERE request_id=?", utcTimestamp(time.Now().Add(-2*time.Hour)), int64(id))
		f.set(func(f *arrLibraryFixture) {
			f.titles[remote]["isAvailable"] = true
			f.queue = []map[string]any{queueRecord(map[string]any{"movieId": remote})}
			if kind == "sonarr" {
				f.queue = []map[string]any{queueRecord(map[string]any{"seriesId": remote, "episodeId": 11, "seasonNumber": 1})}
				f.titles[remote]["seasons"] = []any{map[string]any{"seasonNumber": 1, "monitored": true, "statistics": map[string]any{"episodeCount": 1, "episodeFileCount": 0}}}
				f.episodes = []map[string]any{{"id": 11, "seriesId": remote, "seasonNumber": 1, "episodeNumber": 1, "monitored": true, "hasFile": false, "airDateUtc": "2011-04-17T00:00:00Z"}}
			}
		})
		if commands := searchRun(t, a, s, f, server); len(commands) != 0 {
			t.Fatal(kind, "searched a title that is downloading", commands)
		}
		f.set(func(f *arrLibraryFixture) { f.queue = nil })
		if commands := searchRun(t, a, s, f, server); len(commands) != 1 {
			t.Fatal(kind, "didn't search once the download was gone", commands)
		}
	}
}

// Taking album requests rebuilds the request tables: every request and
// everything that points at one stays.
func TestAlbumMigrationKeepsRequests(t *testing.T) {
	s := storeBefore(t, "100", `INSERT INTO identities(uuid,kind) VALUES('00000000-0000-4000-8000-000000000001','local'),('00000000-0000-4000-8000-000000000002','local');
	 INSERT INTO user_accounts(uuid,kind,local_username,password_hash,created_at,updated_at) VALUES('00000000-0000-4000-8000-000000000001','local','asker','hash','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z'),('00000000-0000-4000-8000-000000000002','local','fan','hash','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z');
	 INSERT INTO request_titles(id,media_type,tmdb_id,title,year,created_at,updated_at) VALUES(3,'tv',1399,'Thrones',2011,'x','y');
	 INSERT INTO media_requests(id,title_id,media_type,requested_by,status,revision,created_at,updated_at,is_4k) VALUES(8,3,'tv','00000000-0000-4000-8000-000000000001','processing',4,'x','y',1);
	 INSERT INTO media_request_seasons(request_id,season_number) VALUES(8,2);
	 INSERT INTO media_request_followers(request_id,user_uuid,created_at) VALUES(8,'00000000-0000-4000-8000-000000000002','x');
	 INSERT INTO request_handoffs(request_id,kind,stage,remote_id,searches,created_at,updated_at,sent_at) VALUES(8,'sonarr','done',70,2,'x','y','z');`)
	for _, query := range []string{
		"SELECT count(*) FROM request_titles WHERE id=3 AND tmdb_id=1399 AND year=2011 AND album_id IS NULL",
		"SELECT count(*) FROM media_requests WHERE id=8 AND title_id=3 AND status='processing' AND revision=4 AND is_4k=1",
		"SELECT count(*) FROM media_request_seasons WHERE request_id=8 AND season_number=2",
		"SELECT count(*) FROM media_request_followers WHERE request_id=8",
		"SELECT count(*) FROM request_handoffs WHERE request_id=8 AND remote_id=70 AND searches=2 AND sent_at='z'",
		"SELECT count(*) FROM request_limit_defaults WHERE album_limit IS NULL AND album_days=7",
	} {
		if countRows(t, s, query) != 1 {
			t.Fatal(query)
		}
	}
	if countRows(t, s, "SELECT count(*) FROM admin_role_permissions WHERE permission_id IN ('request_music','auto_approve_music')") != 0 {
		t.Fatal("a role was given the new permissions")
	}
	if err := s.CheckIntegrity(t.Context()); err != nil {
		t.Fatal(err)
	}
}
