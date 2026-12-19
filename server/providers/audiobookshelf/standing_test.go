package audiobookshelf

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"app/server/providers/provider"
)

// The root user owns the server, admin users are administrators, and the user
// MUM's key belongs to holds the key.
func TestUsersReportStanding(t *testing.T) {
	user := func(id, kind string) string {
		return fmt.Sprintf(`{"id":%q,"username":%q,"type":%q,"isActive":true,"isLocked":false,"librariesAccessible":[],"permissions":{"accessAllLibraries":true,"download":true}}`, id, id, kind)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/users":
			fmt.Fprintf(w, `{"users":[%s,%s,%s,%s]}`, user("r", "root"), user("a", "admin"), user("u", "user"), user("k", "user"))
		case "/api/me":
			fmt.Fprint(w, `{"id":"k","username":"k","type":"user"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	s := New(provider.Config{URL: srv.URL, APIKey: "fixture-key", Transport: provider.Transport{Client: srv.Client()}})
	users, err := s.Users(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	got := []string{users[0].Standing, users[1].Standing, users[2].Standing, users[3].Standing}
	if fmt.Sprint(got) != fmt.Sprint([]string{provider.StandingOwner, provider.StandingAdministrator, "", provider.StandingKeyHolder}) {
		t.Fatal(got)
	}
}
