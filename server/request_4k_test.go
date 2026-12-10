package main

import (
	"testing"
)

// standIn4K adds an enabled default 4K server of a kind that is never
// contacted.
func standIn4K(t *testing.T, s *Store, kind string) {
	t.Helper()
	availability, seriesType, folders := any("released"), any(nil), any(nil)
	if kind == "sonarr" {
		availability, seriesType, folders = nil, "standard", 1
	}
	activityExec(t, s, `INSERT INTO arr_servers(kind,name,url,api_key,is_default,enabled,quality_profile_id,root_folder,minimum_availability,series_type,season_folders,version,created_at,updated_at,is_4k)
	 VALUES(?,'Stand-in 4K','http://127.0.0.1:9','stand-in-key',1,1,1,'/media',?,?,?,'5.0.0','2000-01-01T00:00:00Z','2000-01-01T00:00:00Z',1)`, kind, availability, seriesType, folders)
}

var movieRequest4K = map[string]any{"media_type": "movie", "tmdb_id": 603, "is_4k": true}

func TestFourKRequestsNeedTheirPermissionAndA4KServer(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	plain, _ := requestMember(t, a, s, owner, "plain", "request_movies")
	uhd, _ := requestMember(t, a, s, owner, "uhd", "request_movies", "request_4k_movies")

	if w := request(a, uhd, movieRequest4K); w.Code != 409 {
		t.Fatal("a 4K request without a 4K server", w.Code, w.Body.String())
	}
	standIn4K(t, s, "radarr")
	if w := request(a, plain, movieRequest4K); w.Code != 403 {
		t.Fatal("4K needs its own permission", w.Code, w.Body.String())
	}
	if w := request(a, uhd, movieRequest4K); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	// The standard request for the same movie is separate.
	if w := request(a, plain, movieRequest); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request(a, uhd, movieRequest4K); w.Code != 409 {
		t.Fatal("a second 4K request", w.Code)
	}
	if countRows(t, s, "SELECT count(*) FROM media_requests WHERE is_4k=1") != 1 || countRows(t, s, "SELECT count(*) FROM media_requests WHERE is_4k=0") != 1 {
		t.Fatal("one standard and one 4K request")
	}
	mine := myRequests(t, a, uhd)
	if len(mine) != 1 || mine[0].(map[string]any)["is_4k"] != true {
		t.Fatal(mine)
	}

	// The session says 4K can be requested only while a 4K server is ready.
	flags := sessionFlags(t, a, uhd)
	if flags["request_movies_4k"] != true || flags["request_tv_4k"] != false {
		t.Fatal(flags)
	}

	// A 4K request keeps its own state on the title.
	details := responseData(t, apiRequest(a, "GET", "/api/discover/movie/603", uhd, nil, nil))["title"].(map[string]any)
	if details["request_4k"] == nil || details["request"] == nil || details["request_4k"].(map[string]any)["mine"] != true {
		t.Fatal(details["request"], details["request_4k"])
	}
}

func TestHDCopiesDoNotBlockOrComplete4KRequests(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	uhd, _ := requestMember(t, a, s, owner, "uhd", "request_movies", "request_4k_movies")
	standIn4K(t, s, "radarr")
	item := catalogueTitle(t, s, "movie", 603, nil)
	activityExec(t, s, `UPDATE media_items SET media_info='{"video_resolution":"1080p"}' WHERE id=?`, item)

	if w := request(a, uhd, movieRequest); w.Code != 409 {
		t.Fatal("the HD copy is already there", w.Code)
	}
	if w := request(a, uhd, movieRequest4K); w.Code != 201 {
		t.Fatal("an HD copy doesn't stop a 4K request", w.Code, w.Body.String())
	}
	activityExec(t, s, "UPDATE media_requests SET status='processing'")
	if n := checkRequests(t, a); n != 0 {
		t.Fatal("the HD copy completed a 4K request", n)
	}
	activityExec(t, s, `UPDATE media_items SET media_info='{"video_resolution":"4K"}' WHERE id=?`, item)
	if n := checkRequests(t, a); n != 1 {
		t.Fatal("the 4K copy completes it", n)
	}
	if w := request(a, uhd, movieRequest4K); w.Code != 409 {
		t.Fatal("the 4K copy is already there", w.Code)
	}
}

// fourKSetup makes an approved-ready pending 4K request with a real standard
// and 4K Radarr.
func fourKSetup(t *testing.T) (*App, *Store, string, *arrLibraryFixture, *arrLibraryFixture, map[string]any) {
	t.Helper()
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	standard, uhd := newArrLibraryFixture(t, "Radarr"), newArrLibraryFixture(t, "Radarr")
	for name, f := range map[string]*arrLibraryFixture{"Main": standard, "UHD": uhd} {
		body := radarrBody(name, f.URL, arrFixtureKey, 0, true)
		body["root_folder"], body["is_4k"] = "/media", name == "UHD"
		if w := apiRequest(a, "POST", "/api/arr-servers", owner, body, nil); w.Code != 201 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	member, _ := requestMember(t, a, s, owner, "member", "request_movies", "request_4k_movies")
	if w := request(a, member, movieRequest4K); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	return a, s, owner, standard, uhd, reviewList(t, a, owner, "pending")[0].(map[string]any)
}

func TestApproved4KRequestsGoToThe4KServer(t *testing.T) {
	a, _, owner, standard, uhd, pending := fourKSetup(t)
	if pending["is_4k"] != true {
		t.Fatal(pending)
	}
	if w := decide(a, owner, pending["id"], "approve", map[string]any{"revision": pending["revision"]}); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	runHandoff(t, a)
	if writes, _ := standard.sent(); len(writes) != 0 {
		t.Fatal("a 4K request went to the standard server", writes)
	}
	if writes, _ := uhd.sent(); len(writes) != 1 || writes[0] != "POST /api/v3/movie" {
		t.Fatal(writes)
	}
}

func TestApprovalCanChooseTheServerProfileAndFolder(t *testing.T) {
	a, s, owner, standard, uhd, pending := fourKSetup(t)
	var standardID, uhdID int64
	s.reader.QueryRow("SELECT id FROM arr_servers WHERE name='Main'").Scan(&standardID)
	s.reader.QueryRow("SELECT id FROM arr_servers WHERE name='UHD'").Scan(&uhdID)
	approve := func(options map[string]any) int {
		return decide(a, owner, pending["id"], "approve", map[string]any{"revision": pending["revision"], "options": options}).Code
	}
	// A 4K request can't go to a standard server, and the choices must be on the server.
	if code := approve(map[string]any{"server_id": standardID, "quality_profile_id": 4, "root_folder": "/media", "tags": []int64{}}); code != 400 {
		t.Fatal("a standard server for a 4K request", code)
	}
	if code := approve(map[string]any{"server_id": uhdID, "quality_profile_id": 99, "root_folder": "/media", "tags": []int64{}}); code != 409 {
		t.Fatal("a profile the server doesn't have", code)
	}
	if code := approve(map[string]any{"server_id": uhdID, "quality_profile_id": 4, "root_folder": "/media", "tags": []int64{2}}); code != 200 {
		t.Fatal(code)
	}
	runHandoff(t, a)
	writes, bodies := uhd.sent()
	if len(writes) != 1 || bodies[0]["qualityProfileId"] != float64(4) || bodies[0]["rootFolderPath"] != "/media" {
		t.Fatal(writes, bodies)
	}
	if writes, _ := standard.sent(); len(writes) != 0 {
		t.Fatal(writes)
	}
}

func TestFourKRequestsMigrate(t *testing.T) {
	s := storeBefore(t, "042", `INSERT INTO identities(uuid,kind) VALUES('u1','local');
INSERT INTO user_accounts(uuid,kind,created_at,updated_at) VALUES('u1','local','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z');
INSERT INTO request_titles(id,media_type,tmdb_id,title,created_at,updated_at) VALUES(1,'movie',603,'The Matrix','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z');
INSERT INTO media_requests(title_id,media_type,requested_by,created_at,updated_at) VALUES(1,'movie','u1','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z');`)
	if countRows(t, s, "SELECT count(*) FROM media_requests WHERE is_4k=0") != 1 || countRows(t, s, "SELECT count(*) FROM admin_permissions WHERE id IN ('request_4k_movies','request_4k_series')") != 2 {
		t.Fatal("existing requests are standard; the 4K permissions exist")
	}
	activityExec(t, s, "INSERT INTO media_requests(title_id,media_type,requested_by,created_at,updated_at,is_4k) VALUES(1,'movie','u1','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z',1)")
	if _, err := s.writer.Exec("INSERT INTO media_requests(title_id,media_type,requested_by,created_at,updated_at,is_4k) VALUES(1,'movie','u1','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z',1)"); err == nil {
		t.Fatal("two open 4K requests for one movie")
	}
}

func TestFourKShowRequestsCompleteFrom4KEpisodesOnly(t *testing.T) {
	a, s, _, _, id := handoffSetup(t, "sonarr")
	runHandoff(t, a)
	activityExec(t, s, "UPDATE media_requests SET is_4k=1 WHERE id=?", int64(id))
	show := catalogueTitle(t, s, "show", nil, 121361)
	for n := 1; n <= 10; n++ {
		activityExec(t, s, `INSERT INTO media_items(library_id,server_id,external_id,parent_id,title,item_type,season_number,episode_number,media_info)
		 SELECT library_id,server_id,?,external_id,'Episode','episode',1,?,'{"video_resolution":"1080p"}' FROM media_items WHERE id=?`, "ep-1-"+itoa(int64(n)), n, show)
	}
	if n := checkRequests(t, a); n != 0 {
		t.Fatal("HD episodes completed a 4K request", n)
	}
	activityExec(t, s, `UPDATE media_items SET media_info='{"video_resolution":"2160p"}' WHERE item_type='episode'`)
	if n := checkRequests(t, a); n != 1 {
		t.Fatal("4K episodes complete it", n)
	}
}
