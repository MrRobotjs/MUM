package kavita

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"app/server/providers/provider"
)

// Kavita's current-user read also returns the user's keys: only the ID is
// used. Admins are reported and the key's user is the key holder.
func TestUsersReportStanding(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/Users":
			fmt.Fprint(w, `[{"id":1,"username":"a","email":"","isPending":false,"roles":["Admin"],"libraries":[]},
			 {"id":2,"username":"b","email":"","isPending":false,"roles":["Login"],"libraries":[]},
			 {"id":3,"username":"c","email":"","isPending":false,"roles":["Admin","Login"],"libraries":[]}]`)
		case "/api/Account":
			if r.Method != http.MethodGet {
				t.Error("the key holder read must be a GET")
			}
			fmt.Fprint(w, `{"id":3,"username":"c","apiKey":"secret-of-c","authKeys":[{"key":"secret-of-c"}]}`)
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
	if strings.Contains(fmt.Sprint(users), "secret-of-c") {
		t.Fatal("the key holder's keys leaked into the user list")
	}
}
