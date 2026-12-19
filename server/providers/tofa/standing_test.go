package tofa

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"app/server/providers/provider"
)

// Tofa administrators are reported and the user MUM's key belongs to holds
// the key.
func TestUsersReportStanding(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/users":
			fmt.Fprint(w, `[{"id":"01234567-89ab-4cde-8fab-0123456789ab","username":"Admin","email":"admin@example.invalid","is_admin":true,"disabled":false,"preferences":{}},
			 {"id":"11234567-89ab-4cde-8fab-0123456789ab","username":"Owner","email":"owner@example.invalid","is_admin":true,"disabled":false,"preferences":{}},
			 {"id":"21234567-89ab-4cde-8fab-0123456789ab","username":"Guest","email":"","disabled":false,"preferences":{}}]`)
		case "/api/v1/users/me":
			fmt.Fprint(w, `{"id":"11234567-89AB-4cde-8fab-0123456789ab","username":"Owner"}`)
		case "/api/v1/sharing":
			fmt.Fprint(w, `{"grants":[],"invites":[],"total":0}`)
		case "/api/v1/onboarding/invites":
			fmt.Fprint(w, `[]`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	s := New(provider.Config{URL: srv.URL, APIKey: "fixture-key", Transport: provider.Transport{Client: srv.Client()}})
	users, err := s.Users(t.Context())
	if err != nil || users[0].Standing != provider.StandingAdministrator || users[1].Standing != provider.StandingKeyHolder || users[2].Standing != "" {
		t.Fatal(users, err)
	}
}
