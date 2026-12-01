package tofa

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"app/server/providers/provider"
)

func TestSignInCurrentUser(t *testing.T) {
	body := `{"id":"01234567-89ab-4cde-8fab-0123456789ab","username":"reader","disabled":false}`
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/users/me" || r.Header.Get("Authorization") != "Bearer user-token" {
			t.Error("unexpected current-user request")
		}
		_, _ = w.Write([]byte(body))
	}))
	defer upstream.Close()
	s := New(provider.Config{URL: upstream.URL, APIKey: "admin-token", Transport: provider.Transport{Client: upstream.Client()}})
	user, err := s.SignInCurrentUser(t.Context(), "user-token")
	if err != nil || user.ID != "01234567-89ab-4cde-8fab-0123456789ab" {
		t.Fatal(user, err)
	}
	for _, invalid := range []string{`{"username":"reader","disabled":false}`, `{"id":"01234567-89ab-4cde-8fab-0123456789ab","username":"reader","disabled":true}`, `{"id":"01234567-89ab-4cde-8fab-0123456789ab","username":"reader"}`} {
		body = invalid
		if _, err := s.SignInCurrentUser(t.Context(), "user-token"); err == nil {
			t.Fatal("accepted invalid user", invalid)
		}
	}
}

func TestSignInServerID(t *testing.T) {
	body := `{"claimed":true,"server_id":"01234567-89AB-4CDE-8FAB-0123456789AB"}`
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/auth/status" || r.Header.Get("Authorization") != "" {
			t.Error("unexpected status request")
		}
		_, _ = w.Write([]byte(body))
	}))
	defer upstream.Close()
	s := New(provider.Config{URL: upstream.URL, APIKey: "admin-token", Transport: provider.Transport{Client: upstream.Client()}})
	id, err := s.SignInServerID(t.Context())
	if err != nil || id != "01234567-89ab-4cde-8fab-0123456789ab" {
		t.Fatal(id, err)
	}
	body = `{"claimed":false,"server_id":"01234567-89ab-4cde-8fab-0123456789ab"}`
	if _, err := s.SignInServerID(t.Context()); err == nil {
		t.Fatal("unclaimed server accepted")
	}
}
