package mediabrowser

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"app/server/providers/provider"
)

// Users reports Live TV only when the policy says.
func TestUsersReportLiveTV(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[{"Id":"a","Name":"a","Policy":{"IsDisabled":false,"EnableAllFolders":true,"EnableLiveTvAccess":true}},
		 {"Id":"b","Name":"b","Policy":{"IsDisabled":false,"EnableAllFolders":true}}]`)
	}))
	defer srv.Close()
	s := New(provider.Config{URL: srv.URL, APIKey: "fixture-key", Transport: provider.Transport{Client: srv.Client()}}, false)
	users, err := s.Users(t.Context())
	if err != nil || !users[0].Access.LiveTVKnown || !users[0].Access.AllowLiveTV || users[1].Access.LiveTVKnown {
		t.Fatal(users, err)
	}
}
