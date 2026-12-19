package mediabrowser

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"app/server/providers/provider"
)

// MUM connects with a server API key that belongs to no user, so only
// administrators can be reported.
func TestUsersReportAdministrators(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/Users" {
			t.Errorf("unexpected request %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `[{"Id":"a","Name":"a","Policy":{"IsAdministrator":true,"IsDisabled":false,"EnableAllFolders":true}},
		 {"Id":"b","Name":"b","Policy":{"IsAdministrator":false,"IsDisabled":false,"EnableAllFolders":true}}]`)
	}))
	defer srv.Close()
	s := New(provider.Config{URL: srv.URL, APIKey: "fixture-key", Transport: provider.Transport{Client: srv.Client()}}, false)
	users, err := s.Users(t.Context())
	if err != nil || users[0].Standing != provider.StandingAdministrator || users[1].Standing != "" {
		t.Fatal(users, err)
	}
}
