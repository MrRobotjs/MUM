package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

const arrFixtureKey = "fixture-arr-key-0123456789"

// arrFixture is a fake Arr app; Lidarr answers at /api/v1, the others at /api/v3. It counts every request so tests
// can prove MUM made none.
type arrFixture struct {
	*httptest.Server
	hits    atomic.Int64
	app     string
	version string
}

func newArrFixture(t *testing.T, app, version string) *arrFixture {
	t.Helper()
	f := &arrFixture{app: app, version: version}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.hits.Add(1)
		if r.Header.Get("X-Api-Key") != arrFixtureKey {
			w.WriteHeader(401)
			w.Write([]byte(`{"message":"secret upstream detail"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		api := "/api/v3"
		if app == "Lidarr" {
			api = "/api/v1"
		}
		switch r.URL.Path {
		case api + "/system/status":
			w.Write([]byte(`{"appName":"` + f.app + `","version":"` + f.version + `"}`))
		case api + "/qualityprofile":
			w.Write([]byte(`[{"id":4,"name":"HD-1080p"},{"id":7,"name":"Ultra-HD"}]`))
		case api + "/metadataprofile":
			w.Write([]byte(`[{"id":5,"name":"Standard"}]`))
		case api + "/rootfolder":
			w.Write([]byte(`[{"path":"/media/movies","accessible":true,"freeSpace":1000},{"path":"/offline","accessible":false,"freeSpace":0}]`))
		case api + "/tag":
			w.Write([]byte(`[{"id":2,"label":"mum"}]`))
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(f.Close)
	return f
}

func radarrBody(name, address, key string, revision int64, def bool) map[string]any {
	body := map[string]any{"kind": "radarr", "name": name, "url": address, "api_key": key, "is_default": def, "enabled": true,
		"quality_profile_id": 4, "root_folder": "/media/movies", "tags": []int64{2}, "minimum_availability": "released", "search_on_add": true}
	if revision > 0 {
		body["revision"] = revision
	}
	return body
}

func arrAppFromResponse(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	if strings.Contains(w.Body.String(), arrFixtureKey) {
		t.Fatal("API key returned", w.Body.String())
	}
	return responseData(t, w)["app"].(map[string]any)
}

func TestArrAppsLifecycleKeepsKeysOnTheServer(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	radarr := newArrFixture(t, "Radarr", "5.14.0.9383")

	w := apiRequest(a, "POST", "/api/arr-apps/test", token, map[string]any{"kind": "radarr", "url": radarr.URL + "/", "api_key": arrFixtureKey}, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	inspection := responseData(t, w)
	if inspection["version"] != "5.14.0.9383" || len(inspection["quality_profiles"].([]any)) != 2 || len(inspection["root_folders"].([]any)) != 1 || len(inspection["tags"].([]any)) != 1 {
		t.Fatal("unreachable folders must be left out", inspection)
	}

	w = apiRequest(a, "POST", "/api/arr-apps", token, radarrBody("Movies", radarr.URL, arrFixtureKey, 0, true), nil)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	first := arrAppFromResponse(t, w)
	if first["is_default"] != true || first["key_set"] != true || first["url"] != radarr.URL || first["version"] != "5.14.0.9383" {
		t.Fatal("the first app doesn't take requests", first)
	}
	firstID := int64(first["id"].(float64))

	w = apiRequest(a, "POST", "/api/arr-apps", token, radarrBody("Movies 2", radarr.URL, arrFixtureKey, 0, true), nil)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	second := arrAppFromResponse(t, w)
	secondID := int64(second["id"].(float64))
	if second["is_default"] != true || countRows(t, s, "SELECT count(*) FROM arr_apps WHERE is_default=1") != 1 {
		t.Fatal("default did not move", second)
	}
	if w := apiRequest(a, "POST", "/api/arr-apps", token, radarrBody("Movies", radarr.URL, arrFixtureKey, 0, false), nil); w.Code != 409 {
		t.Fatal("duplicate name", w.Code)
	}

	list := apiRequest(a, "GET", "/api/arr-apps", token, nil, nil)
	if list.Code != 200 || strings.Contains(list.Body.String(), arrFixtureKey) || len(responseData(t, list)["apps"].([]any)) != 2 {
		t.Fatal(list.Code, list.Body.String())
	}

	// Saving without a key reuses the stored one at the same address.
	revision := int64(second["revision"].(float64))
	w = apiRequest(a, "PUT", "/api/arr-apps/"+itoa(secondID), token, radarrBody("Movies 4K-ready", radarr.URL, "", revision, true), nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	updated := arrAppFromResponse(t, w)
	if updated["name"] != "Movies 4K-ready" || int64(updated["revision"].(float64)) <= revision {
		t.Fatal(updated)
	}
	if w := apiRequest(a, "PUT", "/api/arr-apps/"+itoa(secondID), token, radarrBody("Stale", radarr.URL, "", revision, true), nil); w.Code != 409 {
		t.Fatal("stale revision saved", w.Code)
	}

	// A stored key is never sent to a different address.
	elsewhere := newArrFixture(t, "Radarr", "5.14.0.9383")
	revision = int64(updated["revision"].(float64))
	for _, path := range []string{"/api/arr-apps/test", "/api/arr-apps/" + itoa(secondID)} {
		body := radarrBody("Moved", elsewhere.URL, "", revision, true)
		method := "PUT"
		if strings.HasSuffix(path, "/test") {
			body = map[string]any{"kind": "radarr", "app_id": secondID, "url": elsewhere.URL, "api_key": ""}
			method = "POST"
		}
		if w := apiRequest(a, method, path, token, body, nil); w.Code != 400 || !strings.Contains(w.Body.String(), "API_KEY_REQUIRED") {
			t.Fatal(path, w.Code, w.Body.String())
		}
	}
	if elsewhere.hits.Load() != 0 {
		t.Fatal("stored key was sent to a new address")
	}

	// Deleting the app that takes requests leaves none taking them: requests
	// never move to another app on their own.
	w = apiRequest(a, "DELETE", "/api/arr-apps/"+itoa(secondID), token, map[string]any{"revision": revision}, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM arr_apps WHERE is_default=1") != 0 || countRows(t, s, "SELECT count(*) FROM arr_apps WHERE id=?", firstID) != 1 {
		t.Fatal("another app took requests after a delete")
	}

	var audits, leaked int
	s.reader.QueryRow("SELECT count(*),sum(instr(details,?)>0) FROM audit_events WHERE action LIKE 'arr.app.%'", arrFixtureKey).Scan(&audits, &leaked)
	if audits != 4 || leaked != 0 {
		t.Fatal("audit", audits, leaked)
	}
}

func TestArrAppsRefuseWrongServersAndNonAdmins(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	owner, _ := s.Authenticate(t.Context(), token)

	for name, c := range map[string]struct {
		app, version, key, want string
	}{
		"sonarr at a radarr address": {"Sonarr", "4.0.10.2544", arrFixtureKey, "not a Radarr app"},
		"old radarr":                 {"Radarr", "4.7.5.7809", arrFixtureKey, "not supported"},
		"wrong key":                  {"Radarr", "5.14.0.9383", "wrong-key", "Invalid Radarr API key"},
	} {
		f := newArrFixture(t, c.app, c.version)
		w := apiRequest(a, "POST", "/api/arr-apps/test", token, map[string]any{"kind": "radarr", "url": f.URL, "api_key": c.key}, nil)
		if w.Code != 502 || !strings.Contains(w.Body.String(), c.want) || strings.Contains(w.Body.String(), "secret upstream detail") {
			t.Fatal(name, w.Code, w.Body.String())
		}
	}

	radarr := newArrFixture(t, "Radarr", "5.14.0.9383")
	body := radarrBody("Movies", radarr.URL, arrFixtureKey, 0, true)
	body["quality_profile_id"] = 99
	if w := apiRequest(a, "POST", "/api/arr-apps", token, body, nil); w.Code != 409 || countRows(t, s, "SELECT count(*) FROM arr_apps") != 0 {
		t.Fatal("profile the server does not offer was saved", w.Code, w.Body.String())
	}
	for name, change := range map[string]func(map[string]any){
		"credentials in url": func(b map[string]any) { b["url"] = "http://user:pass@example.invalid" },
		"query in url":       func(b map[string]any) { b["url"] = radarr.URL + "?x=1" },
		"series type":        func(b map[string]any) { b["series_type"] = "standard" },
		"repeated tag":       func(b map[string]any) { b["tags"] = []int64{2, 2} },
		"no key":             func(b map[string]any) { b["api_key"] = "" },
		"missing switch":     func(b map[string]any) { delete(b, "enabled") },
	} {
		b := radarrBody("Movies", radarr.URL, arrFixtureKey, 0, true)
		change(b)
		if w := apiRequest(a, "POST", "/api/arr-apps", token, b, nil); w.Code != 400 {
			t.Fatal(name, w.Code, w.Body.String())
		}
	}

	// Redirects are refused, so the key never reaches the redirect target.
	target := newArrFixture(t, "Radarr", "5.14.0.9383")
	redirect := httptest.NewServer(http.RedirectHandler(target.URL+"/api/v3/system/status", http.StatusFound))
	t.Cleanup(redirect.Close)
	if w := apiRequest(a, "POST", "/api/arr-apps/test", token, map[string]any{"kind": "radarr", "url": redirect.URL, "api_key": arrFixtureKey}, nil); w.Code != 502 || target.hits.Load() != 0 {
		t.Fatal("redirect followed", w.Code, target.hits.Load())
	}

	// A signed-in member without Administrator cannot make MUM call out.
	member, err := s.CreateAccount(t.Context(), owner.UUID, "member", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	session, err := s.issueSession(t.Context(), member, false)
	if err != nil {
		t.Fatal(err)
	}
	before := radarr.hits.Load()
	for _, c := range []struct{ method, path string }{{"GET", "/api/arr-apps"}, {"POST", "/api/arr-apps/test"}, {"POST", "/api/arr-apps"}} {
		var b any
		if c.method == "POST" {
			b = radarrBody("Movies", radarr.URL, arrFixtureKey, 0, true)
			if strings.HasSuffix(c.path, "/test") {
				b = map[string]any{"kind": "radarr", "url": radarr.URL, "api_key": arrFixtureKey}
			}
		}
		if w := apiRequest(a, c.method, c.path, session.Access, b, nil); w.Code != 403 {
			t.Fatal(c.path, w.Code, w.Body.String())
		}
	}
	if radarr.hits.Load() != before {
		t.Fatal("a member made MUM contact Radarr")
	}
}
