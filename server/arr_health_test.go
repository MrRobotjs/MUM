package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIntegrationHealthChecksAndAuthorization(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	upstream := newArrFixture(t, "Radarr", "5.14.0")
	created := apiRequest(a, "POST", "/api/arr-servers", token, radarrBody("Movies", upstream.URL, arrFixtureKey, 0, true), nil)
	if created.Code != 201 {
		t.Fatal(created.Code, created.Body.String())
	}
	if w := apiRequest(a, "GET", "/api/arr-servers/health", "", nil, nil); w.Code != 401 {
		t.Fatal("anonymous read", w.Code)
	}
	owner, err := s.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := hashPassword("a-strong-member-password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAccount(t.Context(), owner.UUID, "health-member", hash, false); err != nil {
		t.Fatal(err)
	}
	login := apiRequest(a, "POST", "/api/auth/login", "", map[string]any{"username": "health-member", "password": "a-strong-member-password"}, nil)
	if login.Code != 200 {
		t.Fatal(login.Code, login.Body.String())
	}
	member := responseData(t, login)["access_token"].(string)
	hits := upstream.hits.Load()
	if w := apiRequest(a, "GET", "/api/arr-servers/health", member, nil, nil); w.Code != 403 {
		t.Fatal("member read", w.Code)
	}
	if w := apiRequest(a, "POST", "/api/arr-servers/health/check", member, map[string]any{}, nil); w.Code != 403 {
		t.Fatal("member probe", w.Code)
	}
	if upstream.hits.Load() != hits {
		t.Fatal("unauthorized probe contacted the integration")
	}
	before := apiRequest(a, "GET", "/api/arr-servers/health", token, nil, nil)
	if before.Code != 200 || !strings.Contains(before.Body.String(), `"status":"unchecked"`) {
		t.Fatal(before.Code, before.Body.String())
	}
	checked := apiRequest(a, "POST", "/api/arr-servers/health/check", token, map[string]any{}, nil)
	if checked.Code != 200 || !strings.Contains(checked.Body.String(), `"status":"online"`) || strings.Contains(checked.Body.String(), arrFixtureKey) || strings.Contains(checked.Body.String(), upstream.URL) {
		t.Fatal(checked.Code, checked.Body.String())
	}
	upstream.Close()
	offline := apiRequest(a, "POST", "/api/arr-servers/health/check", token, map[string]any{}, nil)
	if offline.Code != 200 || !strings.Contains(offline.Body.String(), `"status":"offline"`) {
		t.Fatal(offline.Code, offline.Body.String())
	}
	activityExec(t, s, "UPDATE arr_servers SET enabled=0,revision=revision+1 WHERE name='Movies'")
	disabled := apiRequest(a, "GET", "/api/arr-servers/health", token, nil, nil)
	if disabled.Code != 200 || !strings.Contains(disabled.Body.String(), `"status":"disabled"`) {
		t.Fatal(disabled.Code, disabled.Body.String())
	}
}

func TestIntegrationHealthIgnoresChangedConfiguration(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	started, release := make(chan struct{}), make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
		w.Write([]byte(`{"appName":"Radarr","version":"5.0"}`))
	}))
	defer upstream.Close()
	activityExec(t, s, `INSERT INTO arr_servers(kind,name,url,api_key,is_default,enabled,quality_profile_id,root_folder,tags,minimum_availability,search_on_add,version,created_at,updated_at) VALUES('radarr','Movies',?, ?,1,1,4,'/movies','[]','released',1,'5.0','2026-01-01','2026-01-01')`, upstream.URL, arrFixtureKey)
	done := make(chan error, 1)
	go func() { done <- a.sweepIntegrationHealth(t.Context(), true) }()
	<-started
	activityExec(t, s, "UPDATE arr_servers SET revision=revision+1 WHERE name='Movies'")
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	w := apiRequest(a, "GET", "/api/arr-servers/health", token, nil, nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"status":"unchecked"`) {
		t.Fatal(w.Code, w.Body.String())
	}
}
