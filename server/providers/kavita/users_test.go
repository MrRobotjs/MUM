package kavita

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"app/server/providers/provider"
)

func usersFixture(t *testing.T, libraries string) *Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/Users":
			fmt.Fprintf(w, `[{"id":2,"username":"b","email":"","isPending":false,"roles":["Login"],"libraries":%s}]`, libraries)
		case "/api/Account":
			fmt.Fprint(w, `{"id":1,"username":"a"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return New(provider.Config{URL: srv.URL, APIKey: "fixture-key", Transport: provider.Transport{Client: srv.Client()}})
}

// Each account's libraries are read by their Kavita IDs.
func TestUsersReadLibraryIDs(t *testing.T) {
	users, err := usersFixture(t, `[{"id":2,"name":"Books"},{"id":1,"name":"Comics"}]`).Users(t.Context())
	if err != nil || len(users) != 1 || !slices.Equal(users[0].LibraryIDs, []string{"2", "1"}) {
		t.Fatal(users, err)
	}
}

// A library without a real ID (missing, zero, negative, too large or listed
// twice) fails the read: storing it would make the account look as if it had
// no access to that library, and a later edit could remove its real access.
func TestUsersRejectLibrariesWithoutARealID(t *testing.T) {
	for name, libraries := range map[string]string{
		"zero":      `[{"id":0,"name":"Comics"}]`,
		"missing":   `[{"name":"Comics"}]`,
		"negative":  `[{"id":-1,"name":"Comics"}]`,
		"too large": `[{"id":2147483648,"name":"Comics"}]`,
		"twice":     `[{"id":1,"name":"Comics"},{"id":1,"name":"Comics"}]`,
		"null":      `[null]`,
	} {
		t.Run(name, func(t *testing.T) {
			if users, err := usersFixture(t, libraries).Users(t.Context()); err == nil {
				t.Fatal("accepted", users)
			}
		})
	}
}
