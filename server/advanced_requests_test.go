package main

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

// advancedRequestsSetup has one Radarr the tests can reach, called Main.
func advancedRequestsSetup(t *testing.T) (*App, *Store, string, *arrLibraryFixture, int64) {
	t.Helper()
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	radarr := newArrLibraryFixture(t, "Radarr")
	body := radarrBody("Main", radarr.URL, arrFixtureKey, 0, true)
	body["root_folder"] = "/media"
	if w := apiRequest(a, "POST", "/api/arr-apps", owner, body, nil); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	var id int64
	s.reader.QueryRow("SELECT id FROM arr_apps WHERE name='Main'").Scan(&id)
	return a, s, owner, radarr, id
}

func withOptions(body map[string]any, options map[string]any) map[string]any {
	out := maps.Clone(body)
	out["options"] = options
	return out
}

func TestAdvancedRequestsMigrationKeepsGrants(t *testing.T) {
	s := storeBefore(t, "101", `
		INSERT INTO admin_roles(id,name) VALUES ('trusted','Trusted'),('member','Member');
		INSERT INTO admin_role_permissions(role_id,permission_id) VALUES ('trusted','request_advanced'),('member','request_movies');
		INSERT INTO everyone_permissions(permission_id) VALUES ('request_advanced');`)
	var trusted, everyone, other, old int
	err := s.reader.QueryRowContext(t.Context(), `SELECT
		(SELECT count(*) FROM admin_role_permissions WHERE role_id='trusted' AND permission_id='advanced_requests'),
		(SELECT count(*) FROM everyone_permissions WHERE permission_id='advanced_requests'),
		(SELECT count(*) FROM admin_role_permissions WHERE role_id='member' AND permission_id='advanced_requests'),
		(SELECT count(*) FROM admin_permissions WHERE id='request_advanced' OR name='request_advanced')`).Scan(&trusted, &everyone, &other, &old)
	if err != nil || trusted != 1 || everyone != 1 || other != 0 || old != 0 {
		t.Fatalf("trusted=%d everyone=%d other=%d old=%d err=%v", trusted, everyone, other, old, err)
	}
}

func TestAdvancedRequestsPermissions(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	names := []string{"advanced_requests", "auto_approve_movies", "auto_approve_series", "auto_approve_4k_movies", "auto_approve_4k_series"}
	for _, name := range names {
		if !permissionImplemented(name, name) {
			t.Fatal(name, "isn't a role permission")
		}
	}
	trusted, _ := requestMember(t, a, s, owner, "trusted", names...)
	perms := sessionPermissions(t, a, trusted)
	for _, name := range []string{"advanced_requests", "auto_approve_movies", "auto_approve_series"} {
		if !slices.Contains(perms, any(name)) {
			t.Fatal("the session doesn't list", name, perms)
		}
	}
}

func TestAdvancedRequestsNeedThePermission(t *testing.T) {
	a, s, owner, _, server := advancedRequestsSetup(t)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies")
	advanced, _ := requestMember(t, a, s, owner, "advanced", "request_movies", "advanced_requests")
	options := map[string]any{"app_id": server, "quality_profile_id": 4, "root_folder": "/media", "tags": []int64{2}}
	if w := request(a, member, withOptions(movieRequest, options)); w.Code != 403 {
		t.Fatal("a member chose options", w.Code, w.Body.String())
	}
	if w := request(a, advanced, withOptions(movieRequest, options)); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	var stored int64
	var profile int64
	var folder, tags string
	if err := s.reader.QueryRow("SELECT app_id,quality_profile_id,root_folder,tags FROM media_requests").Scan(&stored, &profile, &folder, &tags); err != nil {
		t.Fatal(err)
	}
	if stored != server || profile != 4 || folder != "/media" || tags != "[2]" {
		t.Fatal(stored, profile, folder, tags)
	}
}

func TestOptionsMustFitTheRequest(t *testing.T) {
	a, s, owner, _, server := advancedRequestsSetup(t)
	advanced, _ := requestMember(t, a, s, owner, "advanced", "request_movies", "advanced_requests")
	if w := request(a, advanced, withOptions(movieRequest, map[string]any{"app_id": server, "quality_profile_id": 99, "root_folder": "/media", "tags": []int64{}})); w.Code != 409 {
		t.Fatal("a profile the server doesn't have", w.Code, w.Body.String())
	}
	standIn4K(t, s, "radarr")
	fourK, _ := requestMember(t, a, s, owner, "fourk", "request_movies", "request_4k_movies", "advanced_requests")
	body := withOptions(movieRequest, map[string]any{"app_id": server, "quality_profile_id": 4, "root_folder": "/media", "tags": []int64{}})
	body["is_4k"] = true
	if w := request(a, fourK, body); w.Code != 400 {
		t.Fatal("a standard server for a 4K request", w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM media_requests") != 0 {
		t.Fatal("a refused request was stored")
	}
}

func TestApprovedRequestUsesRequestedOptions(t *testing.T) {
	a, s, owner, radarr, server := advancedRequestsSetup(t)
	advanced, _ := requestMember(t, a, s, owner, "advanced", "request_movies", "advanced_requests")
	if w := request(a, advanced, withOptions(movieRequest, map[string]any{"app_id": server, "quality_profile_id": 4, "root_folder": "/media", "tags": []int64{}})); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	pending := reviewList(t, a, owner, "pending")[0].(map[string]any)
	if options := pending["options"].(map[string]any); options["app_id"] != float64(server) || options["root_folder"] != "/media" {
		t.Fatal("the approver doesn't see the requested options", pending)
	}
	if w := decide(a, owner, pending["id"], "approve", map[string]any{"revision": pending["revision"]}); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var handoffServer, profile int64
	var folder string
	if err := s.reader.QueryRow("SELECT app_id,quality_profile_id,root_folder FROM request_handoffs").Scan(&handoffServer, &profile, &folder); err != nil {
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
	a, s, owner, _, server := advancedRequestsSetup(t)
	advanced, _ := requestMember(t, a, s, owner, "advanced", "request_movies", "advanced_requests")
	if w := request(a, advanced, withOptions(movieRequest, map[string]any{"app_id": server, "quality_profile_id": 4, "root_folder": "/media", "tags": []int64{}})); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	// Another default takes over and the chosen server goes.
	activityExec(t, s, "UPDATE arr_apps SET is_default=0 WHERE id=?", server)
	activityExec(t, s, `INSERT INTO arr_apps(kind,name,url,api_key,is_default,enabled,quality_profile_id,root_folder,minimum_availability,version,created_at,updated_at)
	 VALUES('radarr','Other','http://127.0.0.1:9','k',1,1,1,'/other','released','5.0.0','2000-01-01T00:00:00Z','2000-01-01T00:00:00Z')`)
	activityExec(t, s, "DELETE FROM arr_apps WHERE id=?", server)
	pending := reviewList(t, a, owner, "pending")[0].(map[string]any)
	if w := decide(a, owner, pending["id"], "approve", map[string]any{"revision": pending["revision"]}); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM request_handoffs WHERE app_id IS NULL AND quality_profile_id IS NULL AND root_folder IS NULL") != 1 {
		t.Fatal("a stale profile or folder outlived its server")
	}
}

func TestChangedServerDropsRequestedOptions(t *testing.T) {
	for name, change := range map[string]string{
		"disabled":     "UPDATE arr_apps SET enabled=0 WHERE id=?",
		"made 4K only": "UPDATE arr_apps SET is_4k=1 WHERE id=?",
	} {
		t.Run(name, func(t *testing.T) {
			a, s, owner, _, server := advancedRequestsSetup(t)
			advanced, _ := requestMember(t, a, s, owner, "advanced", "request_movies", "advanced_requests")
			if w := request(a, advanced, withOptions(movieRequest, map[string]any{"app_id": server, "quality_profile_id": 4, "root_folder": "/media", "tags": []int64{}})); w.Code != 201 {
				t.Fatal(w.Code, w.Body.String())
			}
			activityExec(t, s, "UPDATE arr_apps SET is_default=0 WHERE id=?", server)
			activityExec(t, s, `INSERT INTO arr_apps(kind,name,url,api_key,is_default,enabled,quality_profile_id,root_folder,minimum_availability,version,created_at,updated_at)
			 VALUES('radarr','Other','http://127.0.0.1:9','k',1,1,1,'/other','released','5.0.0','2000-01-01T00:00:00Z','2000-01-01T00:00:00Z')`)
			activityExec(t, s, change, server)
			pending := reviewList(t, a, owner, "pending")[0].(map[string]any)
			if w := decide(a, owner, pending["id"], "approve", map[string]any{"revision": pending["revision"]}); w.Code != 200 {
				t.Fatal(w.Code, w.Body.String())
			}
			if countRows(t, s, "SELECT count(*) FROM request_handoffs WHERE app_id IS NULL AND quality_profile_id IS NULL AND root_folder IS NULL") != 1 {
				t.Fatal("the hand-off kept a server that no longer fits the request")
			}
		})
	}
}

func TestAutoApproveSkipsReview(t *testing.T) {
	a, s, owner, _, _ := advancedRequestsSetup(t)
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
	if w := follow(a, trusted, movieRequest); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM media_requests WHERE status='pending'") != 1 || countRows(t, s, "SELECT count(*) FROM request_handoffs") != 0 {
		t.Fatal("following a request approved it")
	}
}

func TestAdvancedRequestsList(t *testing.T) {
	a, s, owner, _, server := advancedRequestsSetup(t)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies")
	advanced, _ := requestMember(t, a, s, owner, "advanced", "request_movies", "advanced_requests")
	if w := apiRequest(a, "GET", "/api/requests/advanced?media_type=movie", member, nil, nil); w.Code != 403 {
		t.Fatal("a member listed options", w.Code)
	}
	if w := apiRequest(a, "GET", "/api/requests/advanced?media_type=book", advanced, nil, nil); w.Code != 400 {
		t.Fatal(w.Code)
	}
	w := apiRequest(a, "GET", "/api/requests/advanced?media_type=movie&is_4k=0", advanced, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	servers := responseData(t, w)["apps"].([]any)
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

func TestAdvancedRequestsNeedTheRequestPermission(t *testing.T) {
	a, s, owner, _, _ := advancedRequestsSetup(t)
	standIn4K(t, s, "radarr")
	noMovies, _ := requestMember(t, a, s, owner, "nomovies", "request_series", "advanced_requests")
	no4K, _ := requestMember(t, a, s, owner, "no4k", "request_movies", "advanced_requests")
	if w := apiRequest(a, "GET", "/api/requests/advanced?media_type=movie&is_4k=0", noMovies, nil, nil); w.Code != 403 {
		t.Fatal("someone who can't request movies listed movie servers", w.Code)
	}
	if w := apiRequest(a, "GET", "/api/requests/advanced?media_type=movie&is_4k=1", no4K, nil, nil); w.Code != 403 {
		t.Fatal("someone who can't request 4K movies listed 4K servers", w.Code)
	}
}

func TestAdvancedRequestsAskServersTogether(t *testing.T) {
	a, s, owner, _, server := advancedRequestsSetup(t)
	advanced, _ := requestMember(t, a, s, owner, "advanced", "request_movies", "advanced_requests")
	hung := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	t.Cleanup(hung.Close)
	for _, name := range []string{"Hung A", "Hung B", "Hung C"} {
		activityExec(t, s, `INSERT INTO arr_apps(kind,name,url,api_key,is_default,enabled,quality_profile_id,root_folder,minimum_availability,version,created_at,updated_at)
		 VALUES('radarr',?,?,'k',0,1,1,'/media','released','5.0.0','2000-01-01T00:00:00Z','2000-01-01T00:00:00Z')`, name, hung.URL)
	}
	previous := advancedRequestsWait
	advancedRequestsWait = 300 * time.Millisecond
	t.Cleanup(func() { advancedRequestsWait = previous })
	started := time.Now()
	w := apiRequest(a, "GET", "/api/requests/advanced?media_type=movie&is_4k=0", advanced, nil, nil)
	if elapsed := time.Since(started); elapsed > 800*time.Millisecond {
		t.Fatal("servers were asked one after another", elapsed)
	}
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	servers := responseData(t, w)["apps"].([]any)
	if len(servers) != 1 || servers[0].(map[string]any)["id"] != float64(server) {
		t.Fatal("unreachable servers weren't left out", servers)
	}
}

func TestApprovalOptionsAreSavedOnTheRequest(t *testing.T) {
	a, s, owner, _, server := advancedRequestsSetup(t)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies")
	if w := request(a, member, movieRequest); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	pending := reviewList(t, a, owner, "pending")[0].(map[string]any)
	if pending["options"] != nil {
		t.Fatal("a request without options shows some", pending)
	}
	options := map[string]any{"app_id": server, "quality_profile_id": 4, "root_folder": "/media", "tags": []int64{2}}
	if w := decide(a, owner, pending["id"], "approve", map[string]any{"revision": pending["revision"], "options": options}); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	// The list shows what was sent, not what was asked for.
	approved := reviewList(t, a, owner, "all")[0].(map[string]any)
	sent, ok := approved["options"].(map[string]any)
	if !ok || sent["app_id"] != float64(server) || sent["quality_profile_id"] != float64(4) || len(sent["tags"].([]any)) != 1 {
		t.Fatal("the approval's options weren't saved on the request", approved)
	}
}
