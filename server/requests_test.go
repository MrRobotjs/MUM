package main

import (
	"database/sql"
	"errors"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// requestMember creates a role with the given request permissions and gives it
// to a new member, returning the member's token and UUID.
func requestMember(t *testing.T, a *App, s *Store, ownerToken, name string, permissions ...string) (string, string) {
	t.Helper()
	// Discover and requests start off; tests that make requests turn them on
	// with a Radarr and Sonarr to send to.
	standInArr(t, s, "radarr")
	standInArr(t, s, "sonarr")
	activityExec(t, s, "UPDATE discover_settings SET enabled=1 WHERE singleton=1 AND revision=1")
	owner, _ := s.Authenticate(t.Context(), ownerToken)
	user, err := s.CreateAccount(t.Context(), owner.UUID, name, "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(permissions) > 0 {
		w := apiRequest(a, "POST", "/api/admin-roles", ownerToken, roleChangeBody(owner.UUID, roleRevision(t, s), roleChangeValues("Requesters "+name, 40, permissions...)), nil)
		if w.Code != 201 {
			t.Fatal(w.Code, w.Body.String())
		}
		if err := s.AssignAdminRole(t.Context(), owner.UUID, user, responseData(t, w)["role_id"].(string)); err != nil {
			t.Fatal(err)
		}
	}
	session, _ := s.issueSession(t.Context(), user, false)
	return session.Access, user
}

func request(a *App, token string, body map[string]any) *httptest.ResponseRecorder {
	return apiRequest(a, "POST", "/api/requests", token, body, nil)
}

var movieRequest = map[string]any{"media_type": "movie", "tmdb_id": 603}

// follow and unfollow follow or leave the open requests for a title.
func follow(a *App, token string, body map[string]any) *httptest.ResponseRecorder {
	return apiRequest(a, "POST", "/api/requests/follow", token, body, nil)
}

func unfollow(a *App, token string, body map[string]any) *httptest.ResponseRecorder {
	return apiRequest(a, "POST", "/api/requests/unfollow", token, body, nil)
}

func myRequests(t *testing.T, a *App, token string) []any {
	t.Helper()
	return responseData(t, apiRequest(a, "GET", "/api/requests?scope=mine", token, nil, nil))["requests"].([]any)
}

func TestRequestsFollowCurrentPermissions(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	tmdb := newTMDBFixture(t, a)

	nobody, _ := requestMember(t, a, s, owner, "nobody")
	for _, body := range []map[string]any{movieRequest, {"media_type": "tv", "tmdb_id": 1399, "all_seasons": true}} {
		if w := request(a, nobody, body); w.Code != 403 {
			t.Fatal("request without permission", w.Code, w.Body.String())
		}
	}
	if tmdb.hits("/movie/603")+tmdb.hits("/tv/1399") != 0 {
		t.Fatal("a refused request reached TMDB")
	}

	movies, user := requestMember(t, a, s, owner, "movie-fan", "request_movies")
	session := responseData(t, apiRequest(a, "GET", "/api/auth/session", movies, nil, nil))
	if permissions, _ := session["user"].(map[string]any)["permissions"].([]any); !slices.Contains(permissions, any("request_movies")) || slices.Contains(permissions, any("request_series")) {
		t.Fatal("the profile reports request permissions", session)
	}
	if w := request(a, movies, map[string]any{"media_type": "tv", "tmdb_id": 1399, "all_seasons": true}); w.Code != 403 {
		t.Fatal("Request Movies does not allow shows", w.Code)
	}
	// An account without a MUM password, such as a media server sign-in, still requests.
	activityExec(t, s, "UPDATE user_accounts SET password_hash=NULL WHERE uuid=?", user)
	w := request(a, movies, movieRequest)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	created := responseData(t, w)
	views := created["requests"].([]any)
	if len(views) != 1 || views[0].(map[string]any)["status"] != "pending" || views[0].(map[string]any)["mine"] != true || views[0].(map[string]any)["title"] != "The Matrix" || views[0].(map[string]any)["poster_url"] == nil {
		t.Fatal(created)
	}
	if countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='request.create'") != 1 {
		t.Fatal("request not audited")
	}
	// Grants are read when the request is made, not at sign-in.
	activityExec(t, s, "DELETE FROM admin_privileges WHERE user_uuid=?", user)
	activityExec(t, s, "DELETE FROM media_requests")
	if w := request(a, movies, movieRequest); w.Code != 403 {
		t.Fatal("removed permission still works", w.Code)
	}
	// Administrators request without a role.
	if w := request(a, owner, movieRequest); w.Code != 201 {
		t.Fatal("owner", w.Code, w.Body.String())
	}
}

func TestRequestsAreNotDuplicatedAndCanBeFollowed(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	first, _ := requestMember(t, a, s, owner, "first", "request_movies")
	second, _ := requestMember(t, a, s, owner, "second", "request_movies")
	third, _ := requestMember(t, a, s, owner, "third", "request_movies")
	showsOnly, _ := requestMember(t, a, s, owner, "shows", "request_series")

	if w := follow(a, second, movieRequest); w.Code != 409 {
		t.Fatal("followed a title nobody requested", w.Code, w.Body.String())
	}
	w := request(a, first, movieRequest)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	id := int64(responseData(t, w)["requests"].([]any)[0].(map[string]any)["id"].(float64))
	if w := request(a, first, movieRequest); w.Code != 409 {
		t.Fatal("asking twice", w.Code)
	}
	// Asking for what someone else asked for is refused, not turned into a follow.
	if w := request(a, second, movieRequest); w.Code != 409 || !strings.Contains(w.Body.String(), "Someone has already requested this") {
		t.Fatal("a second request", w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM media_requests") != 1 || countRows(t, s, "SELECT count(*) FROM media_request_followers") != 0 {
		t.Fatal("a second request was made or followed")
	}
	// Following needs permission to request that kind of title.
	if w := follow(a, showsOnly, movieRequest); w.Code != 403 {
		t.Fatal("followed without permission", w.Code)
	}
	// The maker has nothing to follow.
	if w := follow(a, first, movieRequest); w.Code != 409 {
		t.Fatal("the maker followed their own request", w.Code)
	}
	w = follow(a, second, movieRequest)
	followed := responseData(t, w)["requests"].([]any)
	if w.Code != 200 || len(followed) != 1 || followed[0].(map[string]any)["following"] != true || followed[0].(map[string]any)["mine"] != false || followed[0].(map[string]any)["followers"] != float64(1) {
		t.Fatal("follow", w.Code, w.Body.String())
	}
	if w := follow(a, second, movieRequest); w.Code != 200 || countRows(t, s, "SELECT count(*) FROM media_request_followers") != 1 {
		t.Fatal("following twice", w.Code)
	}
	if countRows(t, s, "SELECT count(*) FROM media_requests WHERE status='pending'") != 1 {
		t.Fatal("following changed the request")
	}
	// Discover tells the maker, a follower and anyone else apart, without saying who asked.
	state := func(token string) map[string]any {
		return search(t, a, token, "matrix")["results"].([]any)[0].(map[string]any)["request"].(map[string]any)
	}
	if v := state(third); v["status"] != "pending" || v["mine"] != false || v["following"] != false {
		t.Fatal(v)
	}
	if v := state(first); v["mine"] != true || v["following"] != false {
		t.Fatal(v)
	}
	if v := state(second); v["mine"] != false || v["following"] != true {
		t.Fatal(v)
	}
	// Leaving stops the follow; there's nothing left to leave after that.
	if w := unfollow(a, second, movieRequest); w.Code != 200 || len(myRequests(t, a, second)) != 0 {
		t.Fatal("unfollow", w.Code, w.Body.String())
	}
	if w := unfollow(a, second, movieRequest); w.Code != 404 {
		t.Fatal("left twice", w.Code)
	}
	follow(a, second, movieRequest)

	path := "/api/requests/" + itoa(id)
	if w := apiRequest(a, "DELETE", path, third, nil, nil); w.Code != 404 {
		t.Fatal("a stranger cancelled a request", w.Code)
	}
	// Once an administrator has acted, the maker can no longer cancel.
	activityExec(t, s, "UPDATE media_requests SET status='approved' WHERE id=?", id)
	if w := apiRequest(a, "DELETE", path, first, nil, nil); w.Code != 409 {
		t.Fatal("cancelled an approved request", w.Code)
	}
	activityExec(t, s, "UPDATE media_requests SET status='pending' WHERE id=?", id)
	// The maker cancels: the request ends for its followers too; nobody takes it over.
	if w := apiRequest(a, "DELETE", path, first, nil, nil); w.Code != 200 || responseData(t, w)["outcome"] != "cancelled" {
		t.Fatal(w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM media_requests") != 0 || len(myRequests(t, a, second)) != 0 {
		t.Fatal("a follower took the request over")
	}
	// A declined request does not block asking again.
	request(a, first, movieRequest)
	activityExec(t, s, "UPDATE media_requests SET status='declined'")
	if w := request(a, second, movieRequest); w.Code != 201 {
		t.Fatal("declined request blocked a new one", w.Code)
	}

	// A movie already on a media server is refused.
	activityExec(t, s, "DELETE FROM media_requests")
	catalogueTitle(t, s, "movie", 603, nil)
	if w := request(a, third, movieRequest); w.Code != 409 || !strings.Contains(w.Body.String(), "Already in Movies on Plex Home") {
		t.Fatal("available movie", w.Code, w.Body.String())
	}
}

func TestShowRequestsCoverMissingSeasons(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	viewer, _ := requestMember(t, a, s, owner, "viewer", "request_series")
	other, _ := requestMember(t, a, s, owner, "other", "request_series")
	show := catalogueTitle(t, s, "show", nil, 121361)
	episodes := func(season, from, to int) {
		for n := from; n <= to; n++ {
			activityExec(t, s, `INSERT INTO media_items(library_id,server_id,external_id,parent_id,title,item_type,season_number,episode_number)
			 SELECT library_id,server_id,?,external_id,'Episode','episode',?,? FROM media_items WHERE id=?`, "ep-"+itoa(int64(season))+"-"+itoa(int64(n)), season, n, show)
		}
	}
	episodes(1, 1, 5) // half of season 1

	for name, body := range map[string]map[string]any{
		"movie with seasons":  {"media_type": "movie", "tmdb_id": 603, "seasons": []int{1}},
		"both choices":        {"media_type": "tv", "tmdb_id": 1399, "seasons": []int{1}, "all_seasons": true},
		"no choice":           {"media_type": "tv", "tmdb_id": 1399},
		"repeated season":     {"media_type": "tv", "tmdb_id": 1399, "seasons": []int{1, 1}},
		"season TMDB lacks":   {"media_type": "tv", "tmdb_id": 1399, "seasons": []int{7}},
		"unknown kind":        {"media_type": "book", "tmdb_id": 1},
		"out of range title":  {"media_type": "movie", "tmdb_id": 0},
		"extra field ignored": {"media_type": "tv", "tmdb_id": 1399, "all_seasons": true, "requested_by": owner},
	} {
		if w := request(a, viewer, body); w.Code != 400 {
			t.Fatal(name, w.Code, w.Body.String())
		}
	}

	// The whole show means every regular season that isn't complete.
	w := request(a, viewer, map[string]any{"media_type": "tv", "tmdb_id": 1399, "all_seasons": true})
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	if seasons := responseData(t, w)["requests"].([]any)[0].(map[string]any)["seasons"].([]any); len(seasons) != 1 || seasons[0] != float64(1) {
		t.Fatal(seasons)
	}
	// Asking for specials and season 1 requests only specials; season 1 is already asked for.
	w = request(a, other, map[string]any{"media_type": "tv", "tmdb_id": 1399, "seasons": []int{0, 1}})
	views := responseData(t, w)["requests"].([]any)
	if w.Code != 201 || len(views) != 1 || views[0].(map[string]any)["mine"] != true || views[0].(map[string]any)["following"] != false {
		t.Fatal(views)
	}
	if countRows(t, s, "SELECT count(*) FROM media_request_followers") != 0 {
		t.Fatal("asking for a requested season followed it")
	}
	// Only requested seasons left: refused.
	if w := request(a, other, map[string]any{"media_type": "tv", "tmdb_id": 1399, "seasons": []int{1}}); w.Code != 409 {
		t.Fatal("asked again for a requested season", w.Code)
	}
	// Following a show follows every open request for it that isn't yours.
	third, _ := requestMember(t, a, s, owner, "third", "request_series")
	if w := follow(a, third, map[string]any{"media_type": "tv", "tmdb_id": 1399}); w.Code != 200 || len(responseData(t, w)["requests"].([]any)) != 2 {
		t.Fatal("follow a show", w.Code, w.Body.String())
	}
	if w := follow(a, other, map[string]any{"media_type": "tv", "tmdb_id": 1399}); w.Code != 200 || len(responseData(t, w)["requests"].([]any)) != 1 {
		t.Fatal("follow the other part of a show", w.Code, w.Body.String())
	}
	if seasons := views[0].(map[string]any)["seasons"].([]any); len(seasons) != 1 || seasons[0] != float64(0) {
		t.Fatal("the new request holds only the season nobody asked for", seasons)
	}
	if state := search(t, a, viewer, "thrones")["results"].([]any)[1].(map[string]any)["request"].(map[string]any); !slices.Equal(state["seasons"].([]any), []any{float64(0), float64(1)}) {
		t.Fatal(state)
	}
	// Complete seasons are not requested again.
	activityExec(t, s, "DELETE FROM media_requests")
	episodes(1, 6, 10)
	if w := request(a, viewer, map[string]any{"media_type": "tv", "tmdb_id": 1399, "seasons": []int{1}}); w.Code != 409 {
		t.Fatal("complete season", w.Code, w.Body.String())
	}
	details := responseData(t, apiRequest(a, "GET", "/api/discover/tv/1399", viewer, nil, nil))["title"].(map[string]any)
	seasons := details["seasons"].([]any)
	if seasons[0].(map[string]any)["available"] != false || seasons[1].(map[string]any)["available"] != true {
		t.Fatal("details mark complete seasons", seasons)
	}
}

func TestRequestsAreLimitedAndListedPerAccount(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	viewer, _ := requestMember(t, a, s, owner, "viewer", "request_movies", "request_series")
	a.requestLimits.limit = 2
	request(a, viewer, movieRequest)
	request(a, viewer, map[string]any{"media_type": "tv", "tmdb_id": 1399, "all_seasons": true})
	if w := request(a, viewer, movieRequest); w.Code != 429 || w.Header().Get("Retry-After") == "" {
		t.Fatal("hourly limit", w.Code)
	}
	list := responseData(t, apiRequest(a, "GET", "/api/requests", viewer, nil, nil))
	if items := list["requests"].([]any); len(items) != 2 || items[0].(map[string]any)["media_type"] != "tv" || list["next_before"] != nil {
		t.Fatal(list)
	}
	if len(myRequests(t, a, owner)) != 0 {
		t.Fatal("another account's requests listed")
	}
	for _, path := range []string{"/api/requests?scope=all", "/api/requests?before=abc"} {
		if w := apiRequest(a, "GET", path, viewer, nil, nil); w.Code != 400 {
			t.Fatal(path, w.Code)
		}
	}
}

func TestEveryoneCanBeGivenRequestPermissions(t *testing.T) {
	a, s := testApp(t)
	ownerToken, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	member, _ := requestMember(t, a, s, ownerToken, "member")
	everyone := func(token string, permissions []string, revision int64) *httptest.ResponseRecorder {
		user, _ := s.Authenticate(t.Context(), token)
		return apiRequest(a, "PUT", "/api/admin-roles/everyone", token, map[string]any{"expected_actor_uuid": user.UUID, "snapshot_revision": revision, "permission_ids": permissions}, nil)
	}

	if w := request(a, member, movieRequest); w.Code != 403 {
		t.Fatal("no grant yet", w.Code)
	}
	if w := apiRequest(a, "GET", "/api/admin-roles/everyone", member, nil, nil); w.Code != 403 {
		t.Fatal("members can't read @everyone", w.Code)
	}
	if w := everyone(member, []string{"request_movies"}, roleRevision(t, s)); w.Code != 403 {
		t.Fatal("a member changed @everyone", w.Code)
	}
	for _, bad := range [][]string{{"administrator"}, {"request_movies", "request_movies"}} {
		if w := everyone(ownerToken, bad, roleRevision(t, s)); w.Code != 400 {
			t.Fatal(bad, w.Code)
		}
	}
	if w := everyone(ownerToken, []string{"request_movies"}, roleRevision(t, s)-1); w.Code != 409 {
		t.Fatal("stale revision", w.Code)
	}
	w := everyone(ownerToken, []string{"request_movies"}, roleRevision(t, s))
	if w.Code != 200 || !slices.Equal(responseData(t, w)["permission_ids"].([]any), []any{"request_movies"}) {
		t.Fatal(w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='role.everyone.update'") != 1 {
		t.Fatal("not audited")
	}
	// Every account now requests movies, and its profile says so; shows still need a role.
	if w := request(a, member, movieRequest); w.Code != 201 {
		t.Fatal("@everyone grant", w.Code, w.Body.String())
	}
	if w := request(a, member, map[string]any{"media_type": "tv", "tmdb_id": 1399, "all_seasons": true}); w.Code != 403 {
		t.Fatal("Request Series was not given", w.Code)
	}
	permissions := responseData(t, apiRequest(a, "GET", "/api/auth/session", member, nil, nil))["user"].(map[string]any)["permissions"].([]any)
	if !slices.Contains(permissions, any("request_movies")) {
		t.Fatal(permissions)
	}
	if w := everyone(ownerToken, []string{"request_movies"}, roleRevision(t, s)); w.Code != 409 {
		t.Fatal("saving nothing new", w.Code)
	}
	// Taking it away applies at once.
	activityExec(t, s, "DELETE FROM media_requests")
	everyone(ownerToken, []string{}, roleRevision(t, s))
	if w := request(a, member, movieRequest); w.Code != 403 {
		t.Fatal("removed grant still works", w.Code)
	}
}

func TestRequestsFallBackToRadarrAndSonarr(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	a.tmdb.builtIn = ""
	viewer, _ := requestMember(t, a, s, owner, "viewer", "request_movies", "request_series")
	if w := request(a, viewer, movieRequest); w.Code != 503 {
		t.Fatal("no source at all", w.Code)
	}

	radarr := newWantedFixture(t, "Radarr")
	radarr.lookup = []map[string]any{{"title": "Other", "tmdbId": 604}, {"title": "The Matrix", "year": 1999, "tmdbId": 603, "runtime": 136, "genres": []string{"Action"},
		"studio": "Warner Bros.", "imdbId": "tt0133093", "images": []map[string]any{{"coverType": "poster", "remoteUrl": "https://image.tmdb.org/t/p/original/poster.jpg"}}}}
	sonarr := newWantedFixture(t, "Sonarr")
	sonarr.lookup = []map[string]any{{"title": "Thrones", "year": 2011, "tmdbId": 1399, "tvdbId": 121361, "network": "HBO",
		"seasons": []map[string]any{{"seasonNumber": 0}, {"seasonNumber": 1, "statistics": map[string]any{"totalEpisodeCount": 10}}, {"seasonNumber": 2}}}}
	addKeepSearchingApp(t, a, owner, radarr, "radarr")
	addKeepSearchingApp(t, a, owner, sonarr, "sonarr")

	// The title page reads Radarr by TMDB ID and Sonarr by TVDB ID.
	movie := responseData(t, apiRequest(a, "GET", "/api/discover/movie/603", viewer, nil, nil))
	if title := movie["title"].(map[string]any); movie["source"] != "arr" || title["title"] != "The Matrix" || title["studios"].([]any)[0] != "Warner Bros." || title["poster_url"] == nil {
		t.Fatal(movie)
	}
	if radarr.terms[len(radarr.terms)-1] != "tmdb:603" {
		t.Fatal(radarr.terms)
	}
	if w := apiRequest(a, "GET", "/api/discover/tv/1399", viewer, nil, nil); w.Code != 503 {
		t.Fatal("a show needs its TVDB ID without TMDB", w.Code)
	}
	show := responseData(t, apiRequest(a, "GET", "/api/discover/tv/1399?tvdb=121361", viewer, nil, nil))["title"].(map[string]any)
	if seasons := show["seasons"].([]any); len(seasons) != 3 || seasons[1].(map[string]any)["episode_count"] != float64(10) || show["tvdb_id"] != float64(121361) {
		t.Fatal(show)
	}
	if sonarr.terms[len(sonarr.terms)-1] != "tvdb:121361" {
		t.Fatal(sonarr.terms)
	}
	for path, code := range map[string]int{"/api/discover/tv/1399?tvdb=0": 400, "/api/discover/movie/603?tvdb=1": 400, "/api/discover/tv/1400?tvdb=121361": 404} {
		if w := apiRequest(a, "GET", path, viewer, nil, nil); w.Code != code {
			t.Fatal(path, w.Code)
		}
	}

	// Requests work the same way and keep the IDs the servers reported.
	if w := request(a, viewer, movieRequest); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request(a, viewer, map[string]any{"media_type": "movie", "tmdb_id": 603, "tvdb_id": 1}); w.Code != 400 {
		t.Fatal("a movie with a TVDB ID", w.Code)
	}
	w := request(a, viewer, map[string]any{"media_type": "tv", "tmdb_id": 1399, "tvdb_id": 121361, "all_seasons": true})
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	if seasons := responseData(t, w)["requests"].([]any)[0].(map[string]any)["seasons"].([]any); !slices.Equal(seasons, []any{float64(1), float64(2)}) {
		t.Fatal("the whole show is every regular season", seasons)
	}
	var tvdb int64
	s.reader.QueryRow("SELECT tvdb_id FROM request_titles WHERE media_type='tv' AND tmdb_id=1399").Scan(&tvdb)
	if tvdb != 121361 {
		t.Fatal("TVDB ID not kept", tvdb)
	}
	// A TVDB ID Sonarr pairs with another TMDB title is refused.
	sonarr.lookup[0]["tmdbId"] = 9999
	if w := request(a, viewer, map[string]any{"media_type": "tv", "tmdb_id": 1399, "tvdb_id": 121361, "seasons": []int{0}}); w.Code != 404 {
		t.Fatal("mismatched pair", w.Code)
	}
}

// @everyone can hold what a role can. Administrator is still the owner's to
// give. A person's highest role decides whom they reach with it, so someone
// without a role reaches nobody.
func TestEveryoneCanHoldEveryPermission(t *testing.T) {
	a, s := testApp(t)
	ownerToken, _ := bootstrapOwner(t, a)
	save := func(token string, ids ...string) *httptest.ResponseRecorder {
		user, _ := s.Authenticate(t.Context(), token)
		return apiRequest(a, "PUT", "/api/admin-roles/everyone", token, map[string]any{"expected_actor_uuid": user.UUID, "snapshot_revision": roleRevision(t, s), "permission_ids": ids}, nil)
	}
	adminToken, _ := requestMember(t, a, s, ownerToken, "boss", "admin")
	memberToken, member := requestMember(t, a, s, ownerToken, "member")
	_, other := requestMember(t, a, s, ownerToken, "other")
	if w := save(adminToken, "admin"); w.Code != 403 {
		t.Fatal("an administrator gave Administrator to @everyone", w.Code, w.Body.String())
	}
	var all []string
	for _, p := range permissionCatalogue {
		if p.ID != "admin" {
			all = append(all, p.ID)
		}
	}
	if w := save(adminToken, all...); w.Code != 200 || len(responseData(t, w)["permission_ids"].([]any)) != len(all) {
		t.Fatal("@everyone can't hold what a role can", w.Code, w.Body.String())
	}
	if w := apiRequest(a, "GET", "/api/users/"+other, memberToken, nil, nil); w.Code != 200 {
		t.Fatal("View Users from @everyone", w.Code, w.Body.String())
	}
	reaches := func() {
		t.Helper()
		err := s.write(t.Context(), func(tx *sql.Tx) error {
			for _, name := range []string{"edit_users", "delete_users", "assign_roles", "edit_roles", "edit_everyone", "link_accounts", "stop_streams", "manage_members"} {
				if _, err := readAdminRoleHierarchyActor(t.Context(), tx, member, name); !errors.Is(err, ErrForbidden) {
					t.Errorf("%s from @everyone reaches people: %v", name, err)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	reaches()
	if w := save(memberToken, "request_movies"); w.Code != 403 {
		t.Fatal("a member without a role changed @everyone", w.Code)
	}
	// With a role that gives nothing, @everyone's permissions reach who is below it.
	activityExec(t, s, "INSERT INTO admin_roles(id,name,position) VALUES('friends','Friends',5),('vip','VIP',6); INSERT INTO admin_privileges VALUES('"+member+"','friends')")
	_, peer := requestMember(t, a, s, ownerToken, "peer")
	_, above := requestMember(t, a, s, ownerToken, "above")
	activityExec(t, s, "INSERT INTO admin_privileges VALUES('"+peer+"','friends'),('"+above+"','vip')")
	if err := s.write(t.Context(), func(tx *sql.Tx) error {
		reach, err := readAdminRoleHierarchyActor(t.Context(), tx, member, "edit_users")
		if err != nil {
			return err
		}
		for target, allowed := range map[string]bool{other: true, peer: false, above: false, member: false} {
			if err := checkAdminRoleHierarchyTarget(t.Context(), tx, reach, target); (err == nil) != allowed {
				t.Error("Edit Users from @everyone", target, allowed, err)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	activityExec(t, s, "DELETE FROM admin_privileges WHERE user_uuid='"+member+"'")
	if w := save(ownerToken, "admin"); w.Code != 200 {
		t.Fatal("the owner can't give Administrator", w.Code, w.Body.String())
	}
	if p, err := loadPrincipal(t.Context(), s.reader, member); err != nil || !p.Admin || p.AdminWaiting {
		t.Fatal("not an administrator", p, err)
	}
	reaches()
}
