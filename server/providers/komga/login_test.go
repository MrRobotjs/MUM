package komga

import (
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"app/server/providers/provider"
)

func TestVerifyLogin(t *testing.T) {
	status := http.StatusOK
	body := `{"id":"user-123","email":"alice@example.org"}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v2/users/me" || r.Header.Get("Authorization") != "Basic "+base64.StdEncoding.EncodeToString([]byte("alice@example.org:secret")) || r.Header.Get("X-API-Key") != "" {
			t.Error("unexpected authentication request")
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	s := New(provider.Config{URL: server.URL, APIKey: "admin-secret", Transport: provider.Transport{Client: server.Client()}})
	login, err := s.VerifyLogin(t.Context(), "alice@example.org", "secret")
	if err != nil || login.ID != "user-123" || login.Name != "alice@example.org" {
		t.Fatal(login, err)
	}
	status = http.StatusUnauthorized
	if _, err := s.VerifyLogin(t.Context(), "alice@example.org", "secret"); !errors.Is(err, provider.ErrInvalidLogin) {
		t.Fatal(err)
	}
	status, body = http.StatusOK, `{"email":"alice@example.org"}`
	if _, err := s.VerifyLogin(t.Context(), "alice@example.org", "secret"); err == nil {
		t.Fatal("accepted missing identity")
	}
}
