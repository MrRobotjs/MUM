package komga

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"app/server/providers/provider"
)

// Administrators are reported, and the account MUM's key belongs to is the
// key holder. When Komga will not say whose key it is, no one is.
func TestUsersReportStanding(t *testing.T) {
	me := `{"id":"c","email":"c@example.org"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/users":
			fmt.Fprint(w, `[{"id":"a","email":"a@example.org","sharedAllLibraries":true,"sharedLibrariesIds":[],"roles":["ADMIN"]},
			 {"id":"b","email":"b@example.org","sharedAllLibraries":true,"sharedLibrariesIds":[],"roles":["PAGE_STREAMING"]},
			 {"id":"c","email":"c@example.org","sharedAllLibraries":true,"sharedLibrariesIds":[],"roles":["ADMIN"]}]`)
		case "/api/v2/users/me":
			if me == "" {
				http.Error(w, "no", http.StatusForbidden)
				return
			}
			fmt.Fprint(w, me)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	s := New(provider.Config{URL: srv.URL, APIKey: "fixture-key", Transport: provider.Transport{Client: srv.Client()}})
	users, err := s.Users(t.Context())
	if err != nil || users[0].Standing != provider.StandingAdministrator || users[1].Standing != "" || users[2].Standing != provider.StandingKeyHolder {
		t.Fatal(users, err)
	}
	me = ""
	users, err = s.Users(t.Context())
	if err != nil || users[2].Standing != provider.StandingAdministrator {
		t.Fatal("an unanswered key holder read must leave the account an administrator", users, err)
	}
}
