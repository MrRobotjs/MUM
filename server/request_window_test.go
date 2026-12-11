package main

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

// windowSetup has one Radarr the tests can reach, called Main.
func windowSetup(t *testing.T) (*App, *Store, string, *arrLibraryFixture, int64) {
	t.Helper()
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	radarr := newArrLibraryFixture(t, "Radarr")
	body := radarrBody("Main", radarr.URL, arrFixtureKey, 0, true)
	body["root_folder"] = "/media"
	if w := apiRequest(a, "POST", "/api/arr-servers", owner, body, nil); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	var id int64
	s.reader.QueryRow("SELECT id FROM arr_servers WHERE name='Main'").Scan(&id)
	return a, s, owner, radarr, id
}

func withOptions(body map[string]any, options map[string]any) map[string]any {
	out := maps.Clone(body)
	out["options"] = options
	return out
}

func TestRequestWindowPermissions(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	names := []string{"request_advanced", "auto_approve_movies", "auto_approve_series", "auto_approve_4k_movies", "auto_approve_4k_series"}
	for _, name := range names {
		if !permissionImplemented(name, name) {
			t.Fatal(name, "isn't a role permission")
		}
	}
	trusted, _ := requestMember(t, a, s, owner, "trusted", names...)
	perms := sessionPermissions(t, a, trusted)
	for _, name := range []string{"request_advanced", "auto_approve_movies", "auto_approve_series"} {
		if !slices.Contains(perms, any(name)) {
			t.Fatal("the session doesn't list", name, perms)
		}
	}
}

func TestRequestOptionsNeedThePermission(t *testing.T) {
	a, s, owner, _, server := windowSetup(t)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies")
	advanced, _ := requestMember(t, a, s, owner, "advanced", "request_movies", "request_advanced")
	options := map[string]any{"server_id": server, "quality_profile_id": 4, "root_folder": "/media", "tags": []int64{2}}
	if w := request(a, member, withOptions(movieRequest, options)); w.Code != 403 {
		t.Fatal("a member chose options", w.Code, w.Body.String())
	}
	if w := request(a, advanced, withOptions(movieRequest, options)); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	var stored int64
	var profile int64
	var folder, tags string
	if err := s.reader.QueryRow("SELECT server_id,quality_profile_id,root_folder,tags FROM media_requests").Scan(&stored, &profile, &folder, &tags); err != nil {
		t.Fatal(err)
	}
	if stored != server || profile != 4 || folder != "/media" || tags != "[2]" {
		t.Fatal(stored, profile, folder, tags)
	}
}

func TestOptionsMustFitTheRequest(t *testing.T) {
	a, s, owner, _, server := windowSetup(t)
	advanced, _ := requestMember(t, a, s, owner, "advanced", "request_movies", "request_advanced")
	if w := request(a, advanced, withOptions(movieRequest, map[string]any{"server_id": server, "quality_profile_id": 99, "root_folder": "/media", "tags": []int64{}})); w.Code != 409 {
		t.Fatal("a profile the server doesn't have", w.Code, w.Body.String())
	}
	standIn4K(t, s, "radarr")
	fourK, _ := requestMember(t, a, s, owner, "fourk", "request_movies", "request_4k_movies", "request_advanced")
	body := withOptions(movieRequest, map[string]any{"server_id": server, "quality_profile_id": 4, "root_folder": "/media", "tags": []int64{}})
	body["is_4k"] = true
	if w := request(a, fourK, body); w.Code != 400 {
		t.Fatal("a standard server for a 4K request", w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM media_requests") != 0 {
		t.Fatal("a refused request was stored")
	}
}

func TestApprovedRequestUsesRequestedOptions(t *testing.T) {
	a, s, owner, radarr, server := windowSetup(t)
	advanced, _ := requestMember(t, a, s, owner, "advanced", "request_movies", "request_advanced")
	if w := request(a, advanced, withOptions(movieRequest, map[string]any{"server_id": server, "quality_profile_id": 4, "root_folder": "/media", "tags": []int64{}})); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	pending := reviewList(t, a, owner, "pending")[0].(map[string]any)
	if options := pending["options"].(map[string]any); options["server_id"] != float64(server) || options["root_folder"] != "/media" {
		t.Fatal("the approver doesn't see the requested options", pending)
	}
	if w := decide(a, owner, pending["id"], "approve", map[string]any{"revision": pending["revision"]}); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var handoffServer, profile int64
	var folder string
	if err := s.reader.QueryRow("SELECT server_id,quality_profile_id,root_folder FROM request_handoffs").Scan(&handoffServer, &profile, &folder); err != nil {
		t.Fatal(err)
	}
	if handoffServer != server || profile != 4 || folder != "/media" {
		t.Fatal(handoffServer, profile, folder)
	}
	runHandoff(t, a)
	if writes, bodies := radarr.sent(); len(writes) != 1 || bodies[0]["rootFolderPath"] != "/media" {
		t.Fatal(writes, bodies)
	}
}

func TestDeletedServerDropsRequestedOptions(t *testing.T) {
	a, s, owner, _, server := windowSetup(t)
	advanced, _ := requestMember(t, a, s, owner, "advanced", "request_movies", "request_advanced")
	if w := request(a, advanced, withOptions(movieRequest, map[string]any{"server_id": server, "quality_profile_id": 4, "root_folder": "/media", "tags": []int64{}})); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	// Another default takes over and the chosen server goes.
	activityExec(t, s, "UPDATE arr_servers SET is_default=0 WHERE id=?", server)
	activityExec(t, s, `INSERT INTO arr_servers(kind,name,url,api_key,is_default,enabled,quality_profile_id,root_folder,minimum_availability,version,created_at,updated_at)
	 VALUES('radarr','Other','http://127.0.0.1:9','k',1,1,1,'/other','released','5.0.0','2000-01-01T00:00:00Z','2000-01-01T00:00:00Z')`)
	activityExec(t, s, "DELETE FROM arr_servers WHERE id=?", server)
	pending := reviewList(t, a, owner, "pending")[0].(map[string]any)
	if w := decide(a, owner, pending["id"], "approve", map[string]any{"revision": pending["revision"]}); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM request_handoffs WHERE server_id IS NULL AND quality_profile_id IS NULL AND root_folder IS NULL") != 1 {
		t.Fatal("a stale profile or folder outlived its server")
	}
}

func TestChangedServerDropsRequestedOptions(t *testing.T) {
	for name, change := range map[string]string{
		"disabled":     "UPDATE arr_servers SET enabled=0 WHERE id=?",
		"made 4K only": "UPDATE arr_servers SET is_4k=1 WHERE id=?",
	} {
		t.Run(name, func(t *testing.T) {
			a, s, owner, _, server := windowSetup(t)
			advanced, _ := requestMember(t, a, s, owner, "advanced", "request_movies", "request_advanced")
			if w := request(a, advanced, withOptions(movieRequest, map[string]any{"server_id": server, "quality_profile_id": 4, "root_folder": "/media", "tags": []int64{}})); w.Code != 201 {
				t.Fatal(w.Code, w.Body.String())
			}
			activityExec(t, s, "UPDATE arr_servers SET is_default=0 WHERE id=?", server)
			activityExec(t, s, `INSERT INTO arr_servers(kind,name,url,api_key,is_default,enabled,quality_profile_id,root_folder,minimum_availability,version,created_at,updated_at)
			 VALUES('radarr','Other','http://127.0.0.1:9','k',1,1,1,'/other','released','5.0.0','2000-01-01T00:00:00Z','2000-01-01T00:00:00Z')`)
			activityExec(t, s, change, server)
			pending := reviewList(t, a, owner, "pending")[0].(map[string]any)
			if w := decide(a, owner, pending["id"], "approve", map[string]any{"revision": pending["revision"]}); w.Code != 200 {
				t.Fatal(w.Code, w.Body.String())
			}
			if countRows(t, s, "SELECT count(*) FROM request_handoffs WHERE server_id IS NULL AND quality_profile_id IS NULL AND root_folder IS NULL") != 1 {
				t.Fatal("the hand-off kept a server that no longer fits the request")
			}
		})
	}
}

func TestAutoApproveSkipsReview(t *testing.T) {
	a, s, owner, _, _ := windowSetup(t)
	standInArr(t, s, "sonarr")
	trusted, trustedID := requestMember(t, a, s, owner, "trusted", "request_movies", "request_series", "auto_approve_movies")
	w := request(a, trusted, movieRequest)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	var status, decidedBy string
	if err := s.reader.QueryRow("SELECT status,coalesce(decided_by,'') FROM media_requests WHERE media_type='movie'").Scan(&status, &decidedBy); err != nil {
		t.Fatal(err)
	}
	if status != "approved" || decidedBy != trustedID {
		t.Fatal(status, decidedBy)
	}
	if countRows(t, s, "SELECT count(*) FROM request_handoffs") != 1 || countRows(t, s, "SELECT count(*) FROM admin_notifications WHERE notification_type='REQUEST_PENDING'") != 0 {
		t.Fatal("an auto-approved request wasn't queued, or asked for review")
	}
	// Auto-approve is per kind.
	if w := request(a, trusted, map[string]any{"media_type": "tv", "tmdb_id": 1399, "seasons": []int{1}}); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM media_requests WHERE media_type='tv' AND status='pending'") != 1 {
		t.Fatal("a show was approved without auto_approve_series")
	}
}

func TestAutoApproveDoesNotApproveFollowedRequests(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies")
	trusted, _ := requestMember(t, a, s, owner, "trusted", "request_movies", "auto_approve_movies")
	if w := request(a, member, movieRequest); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	// Following someone's pending request leaves it for review.
	if w := request(a, trusted, movieRequest); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM media_requests WHERE status='pending'") != 1 || countRows(t, s, "SELECT count(*) FROM request_handoffs") != 0 {
		t.Fatal("following a request approved it")
	}
}

func TestRequestOptionsList(t *testing.T) {
	a, s, owner, _, server := windowSetup(t)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies")
	advanced, _ := requestMember(t, a, s, owner, "advanced", "request_movies", "request_advanced")
	if w := apiRequest(a, "GET", "/api/requests/options?media_type=movie", member, nil, nil); w.Code != 403 {
		t.Fatal("a member listed options", w.Code)
	}
	if w := apiRequest(a, "GET", "/api/requests/options?media_type=book", advanced, nil, nil); w.Code != 400 {
		t.Fatal(w.Code)
	}
	w := apiRequest(a, "GET", "/api/requests/options?media_type=movie&is_4k=0", advanced, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	servers := responseData(t, w)["servers"].([]any)
	if len(servers) != 1 {
		t.Fatal(servers)
	}
	main := servers[0].(map[string]any)
	if main["id"] != float64(server) || main["name"] != "Main" || main["is_default"] != true || main["quality_profile_id"] != float64(4) ||
		len(main["quality_profiles"].([]any)) != 1 || len(main["root_folders"].([]any)) != 1 || len(main["tags"].([]any)) != 1 {
		t.Fatal(main)
	}
	if _, leaked := main["url"]; leaked {
		t.Fatal("the server's address was shown", main)
	}
}

func TestRequestOptionsNeedTheRequestPermission(t *testing.T) {
	a, s, owner, _, _ := windowSetup(t)
	standIn4K(t, s, "radarr")
	noMovies, _ := requestMember(t, a, s, owner, "nomovies", "request_series", "request_advanced")
	no4K, _ := requestMember(t, a, s, owner, "no4k", "request_movies", "request_advanced")
	if w := apiRequest(a, "GET", "/api/requests/options?media_type=movie&is_4k=0", noMovies, nil, nil); w.Code != 403 {
		t.Fatal("someone who can't request movies listed movie servers", w.Code)
	}
	if w := apiRequest(a, "GET", "/api/requests/options?media_type=movie&is_4k=1", no4K, nil, nil); w.Code != 403 {
		t.Fatal("someone who can't request 4K movies listed 4K servers", w.Code)
	}
}

func TestRequestOptionsAskServersTogether(t *testing.T) {
	a, s, owner, _, server := windowSetup(t)
	advanced, _ := requestMember(t, a, s, owner, "advanced", "request_movies", "request_advanced")
	hung := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	t.Cleanup(hung.Close)
	for _, name := range []string{"Hung A", "Hung B", "Hung C"} {
		activityExec(t, s, `INSERT INTO arr_servers(kind,name,url,api_key,is_default,enabled,quality_profile_id,root_folder,minimum_availability,version,created_at,updated_at)
		 VALUES('radarr',?,?,'k',0,1,1,'/media','released','5.0.0','2000-01-01T00:00:00Z','2000-01-01T00:00:00Z')`, name, hung.URL)
	}
	previous := requestOptionsWait
	requestOptionsWait = 300 * time.Millisecond
	t.Cleanup(func() { requestOptionsWait = previous })
	started := time.Now()
	w := apiRequest(a, "GET", "/api/requests/options?media_type=movie&is_4k=0", advanced, nil, nil)
	if elapsed := time.Since(started); elapsed > 800*time.Millisecond {
		t.Fatal("servers were asked one after another", elapsed)
	}
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	servers := responseData(t, w)["servers"].([]any)
	if len(servers) != 1 || servers[0].(map[string]any)["id"] != float64(server) {
		t.Fatal("unreachable servers weren't left out", servers)
	}
}

func TestApprovalOptionsAreSavedOnTheRequest(t *testing.T) {
	a, s, owner, _, server := windowSetup(t)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies")
	if w := request(a, member, movieRequest); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	pending := reviewList(t, a, owner, "pending")[0].(map[string]any)
	if pending["options"] != nil {
		t.Fatal("a request without options shows some", pending)
	}
	options := map[string]any{"server_id": server, "quality_profile_id": 4, "root_folder": "/media", "tags": []int64{2}}
	if w := decide(a, owner, pending["id"], "approve", map[string]any{"revision": pending["revision"], "options": options}); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	// The list shows what was sent, not what was asked for.
	approved := reviewList(t, a, owner, "all")[0].(map[string]any)
	sent, ok := approved["options"].(map[string]any)
	if !ok || sent["server_id"] != float64(server) || sent["quality_profile_id"] != float64(4) || len(sent["tags"].([]any)) != 1 {
		t.Fatal("the approval's options weren't saved on the request", approved)
	}
}
