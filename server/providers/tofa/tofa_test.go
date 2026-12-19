package tofa

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"app/server/providers/provider"
)

func TestUsersRequireCompleteAuthorizedSnapshot(t *testing.T) {
	body := `[ {"id":"01234567-89ab-4cde-8fab-0123456789ab","username":"Alice","disabled":false,"preferences":{}}, {"id":"11234567-89ab-4cde-8fab-0123456789ab","username":"Bob","disabled":true,"preferences":{}} ]`
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/proxy/api/v1/sharing" {
			fmt.Fprint(w, `{"grants":[],"invites":[],"total":0}`)
			return
		}
		if r.URL.Path == "/proxy/api/v1/users/me" { // whose key MUM uses
			fmt.Fprint(w, `{"id":"01234567-89ab-4cde-8fab-0123456789ab"}`)
			return
		}
		if r.URL.Path != "/proxy/api/v1/users" || r.Header.Get("Authorization") != "Bearer fixture-key" {
			t.Errorf("unexpected request")
		}
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}))
	defer srv.Close()
	s := New(provider.Config{URL: srv.URL + "/proxy", APIKey: "fixture-key", Transport: provider.Transport{Client: srv.Client()}})
	users, err := s.Users(context.Background())
	if err != nil || len(users) != 2 || users[0].Name != "Alice" || !users[0].Active || users[1].Active {
		t.Fatal(users, err)
	}
	for _, invalid := range []string{`null`, `{}`, `[{"id":"x","username":"A","preferences":{}}]`, `[{"id":"x","username":"A","disabled":false,"preferences":{}}]`, `[{"id":"01234567-89ab-4cde-8fab-0123456789ab","username":"A","disabled":false,"preferences":{}},{"id":"01234567-89ab-4cde-8fab-0123456789ab","username":"B","disabled":false,"preferences":{}}]`} {
		body = invalid
		if _, err = s.Users(context.Background()); err == nil {
			t.Fatalf("accepted invalid snapshot %s", invalid)
		}
	}
	status = http.StatusForbidden
	body = `[]`
	if _, err = s.Users(context.Background()); err == nil {
		t.Fatal("accepted forbidden response")
	}
}

func TestConnectionRequiresAdminUserRead(t *testing.T) {
	allow := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fixture-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/v1/system/info":
			fmt.Fprint(w, `{"version":"0.14.0"}`)
		case "/api/v1/users":
			if !allow {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			fmt.Fprint(w, `[]`)
		case "/api/v1/sharing":
			fmt.Fprint(w, `{"grants":[],"invites":[],"total":0}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	s := New(provider.Config{URL: srv.URL, APIKey: "fixture-key", Transport: provider.Transport{Client: srv.Client()}})
	if info, err := s.Health(context.Background()); err != nil || info.Version != "0.14.0" {
		t.Fatal("health should not require the user list", info, err)
	}
	if _, err := s.Test(context.Background()); err == nil {
		t.Fatal("accepted credential without user-list authority")
	}
	allow = true
	info, err := s.Test(context.Background())
	if err != nil || info.Version != "0.14.0" {
		t.Fatal(info, err)
	}
}

func TestLibrariesRequireCompleteServerWideSnapshot(t *testing.T) {
	body := `[{"id":"01234567-89ab-4cde-8fab-0123456789ab","name":"Films","media_type":"movie"},{"id":"11234567-89ab-4cde-8fab-0123456789ab","name":"Shows","media_type":"tv"}]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/libraries" || r.URL.Query().Get("all") != "true" || r.Header.Get("Authorization") != "Bearer key" {
			t.Error("incorrect library request")
		}
		fmt.Fprint(w, body)
	}))
	defer srv.Close()
	s := New(provider.Config{URL: srv.URL, APIKey: "key", Transport: provider.Transport{Client: srv.Client()}})
	rows, err := s.Libraries(context.Background())
	if err != nil || len(rows) != 2 || rows[0].Name != "Films" || rows[1].Type != "show" {
		t.Fatal(rows, err)
	}
	for _, bad := range []string{`null`, `{}`, `[{"id":"x","name":"Films","media_type":"movie"}]`, `[{"id":"01234567-89ab-4cde-8fab-0123456789ab","name":"Films"}]`, `[{"id":"01234567-89ab-4cde-8fab-0123456789ab","name":"Films","media_type":"movie"},{"id":"01234567-89ab-4cde-8fab-0123456789ab","name":"Other","media_type":"tv"}]`} {
		body = bad
		if _, err = s.Libraries(context.Background()); err == nil {
			t.Fatal("accepted invalid library snapshot", bad)
		}
	}
}

// Access to a Tofa server is the sharing grant: a server user with an email
// and no active grant (just after Revoke access, before Tofa marks them
// removed) is not active; an administrator needs no grant. An incomplete
// sharing list is refused.
func TestUsersFollowSharingGrants(t *testing.T) {
	users := `[{"id":"01234567-89ab-4cde-8fab-0123456789ab","username":"Granted","email":"granted@example.invalid","disabled":false,"preferences":{}},
	 {"id":"11234567-89ab-4cde-8fab-0123456789ab","username":"Revoked","email":"revoked@example.invalid","disabled":false,"preferences":{}},
	 {"id":"21234567-89ab-4cde-8fab-0123456789ab","username":"Admin","email":"admin@example.invalid","is_admin":true,"disabled":false,"preferences":{}}]`
	sharing := `{"grants":[{"id":"31234567-89ab-4cde-8fab-0123456789ab","email":"GRANTED@example.invalid","status":"active","role":"guest","unrestricted_libraries":true,"library_ids":[]}],"invites":[],"total":1}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/sharing" {
			fmt.Fprint(w, sharing)
			return
		}
		if r.URL.Path == "/api/v1/onboarding/invites" {
			fmt.Fprint(w, `[]`)
			return
		}
		fmt.Fprint(w, users)
	}))
	defer srv.Close()
	s := New(provider.Config{URL: srv.URL, APIKey: "fixture-key", Transport: provider.Transport{Client: srv.Client()}})
	list, err := s.Users(context.Background())
	if err != nil || len(list) != 3 || !list[0].Active || list[1].Active || !list[2].Active {
		t.Fatal(list, err)
	}
	access, err := s.AccountAccess(context.Background(), "01234567-89ab-4cde-8fab-0123456789ab")
	if err != nil || access.Grant == nil || access.Grant.ID != "31234567-89ab-4cde-8fab-0123456789ab" || !access.Grant.Unrestricted {
		t.Fatal(access, err)
	}
	sharing = `{"grants":[],"invites":[],"total":5}`
	if _, err := s.Users(context.Background()); err == nil {
		t.Fatal("accepted an incomplete sharing list")
	}
}

// Each person's libraries come from their grant, matched by a unique email:
// all libraries, a list, or none without a grant. Administrators see every
// library; an email shared by two users leaves the libraries unknown.
func TestUsersTakeLibrariesFromGrants(t *testing.T) {
	users := `[{"id":"01234567-89ab-4cde-8fab-0123456789ab","username":"Listed","email":"listed@example.invalid","disabled":false,"preferences":{}},
	 {"id":"11234567-89ab-4cde-8fab-0123456789ab","username":"Everything","email":"all@example.invalid","disabled":false,"preferences":{}},
	 {"id":"21234567-89ab-4cde-8fab-0123456789ab","username":"None","email":"none@example.invalid","disabled":false,"preferences":{}},
	 {"id":"31234567-89ab-4cde-8fab-0123456789ab","username":"Admin","email":"admin@example.invalid","is_admin":true,"disabled":false,"preferences":{}},
	 {"id":"41234567-89ab-4cde-8fab-0123456789ab","username":"TwinA","email":"twin@example.invalid","disabled":false,"preferences":{}},
	 {"id":"51234567-89ab-4cde-8fab-0123456789ab","username":"TwinB","email":"TWIN@example.invalid","disabled":false,"preferences":{}}]`
	sharing := `{"grants":[
	 {"id":"61234567-89ab-4cde-8fab-0123456789ab","email":"listed@example.invalid","status":"active","role":"guest","unrestricted_libraries":false,"library_ids":["AAAAAAAA-89ab-4cde-8fab-0123456789ab","bbbbbbbb-89ab-4cde-8fab-0123456789ab"]},
	 {"id":"71234567-89ab-4cde-8fab-0123456789ab","email":"all@example.invalid","status":"active","role":"guest","unrestricted_libraries":true,"library_ids":[]},
	 {"id":"81234567-89ab-4cde-8fab-0123456789ab","email":"twin@example.invalid","status":"active","role":"guest","unrestricted_libraries":true,"library_ids":[]}],"invites":[],"total":3}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/sharing" {
			fmt.Fprint(w, sharing)
			return
		}
		fmt.Fprint(w, users)
	}))
	defer srv.Close()
	s := New(provider.Config{URL: srv.URL, APIKey: "fixture-key", Transport: provider.Transport{Client: srv.Client()}})
	list, err := s.Users(context.Background())
	if err != nil || len(list) != 6 {
		t.Fatal(list, err)
	}
	listed, all, none, admin, twin := list[0], list[1], list[2], list[3], list[4]
	if !listed.Access.LibrariesKnown || listed.AllLibraries || len(listed.LibraryIDs) != 2 || listed.LibraryIDs[0] != "aaaaaaaa-89ab-4cde-8fab-0123456789ab" {
		t.Fatal("listed libraries", listed)
	}
	if !all.Access.LibrariesKnown || !all.AllLibraries {
		t.Fatal("all libraries", all)
	}
	if !none.Access.LibrariesKnown || none.AllLibraries || len(none.LibraryIDs) != 0 || none.Active {
		t.Fatal("no grant", none)
	}
	if !admin.Access.LibrariesKnown || !admin.AllLibraries {
		t.Fatal("administrator", admin)
	}
	if twin.Access.LibrariesKnown || twin.AllLibraries {
		t.Fatal("a shared email was matched", twin)
	}
}
