package romm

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
	body := `{"id":42,"username":"alice","enabled":true}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/users/me" || r.Header.Get("Authorization") != "Basic "+base64.StdEncoding.EncodeToString([]byte("alice:secret")) {
			t.Error("unexpected authentication request")
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	s := New(provider.Config{URL: server.URL, APIKey: "admin-secret", Transport: provider.Transport{Client: server.Client()}})
	login, err := s.VerifyLogin(t.Context(), "alice", "secret")
	if err != nil || login.ID != "42" || login.Name != "alice" {
		t.Fatal(login, err)
	}
	status = http.StatusUnauthorized
	if _, err := s.VerifyLogin(t.Context(), "alice", "secret"); !errors.Is(err, provider.ErrInvalidLogin) {
		t.Fatal(err)
	}
	status, body = http.StatusOK, `{"id":0,"username":"alice","enabled":true}`
	if _, err := s.VerifyLogin(t.Context(), "alice", "secret"); err == nil {
		t.Fatal("accepted missing identity")
	}
	status, body = http.StatusOK, `{"id":42,"username":"alice","enabled":false}`
	if _, err := s.VerifyLogin(t.Context(), "alice", "secret"); err == nil {
		t.Fatal("accepted disabled user")
	}
}
