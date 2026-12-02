package main

import (
	"fmt"
	"net/http"
	"testing"
)

func TestValidServerColor(t *testing.T) {
	for _, tc := range []struct {
		value string
		valid bool
	}{{"", true}, {"#2dd4bf", true}, {"#ABCDEF", true}, {"red", false}, {"#fff", false}, {"#12345678", false}, {"#12zz56", false}} {
		if got := validServerColor(tc.value); got != tc.valid {
			t.Errorf("validServerColor(%q) = %v, want %v", tc.value, got, tc.valid)
		}
	}
}

func TestServerColorsAreIndependentAndValidated(t *testing.T) {
	a, _ := testApp(t)
	token, _ := bootstrapOwner(t, a)
	first := createManagedServer(t, a, token, "plex", "http://127.0.0.1:1")
	created := apiRequest(a, http.MethodPost, "/api/servers", token, map[string]any{"server_nickname": "Another Plex", "service_type": "plex", "url": "http://127.0.0.1:2", "api_key": "fixture-secret"}, nil)
	if created.Code != http.StatusCreated {
		t.Fatal(created.Code, created.Body.String())
	}
	second := int64(responseData(t, created)["id"].(float64))
	path := fmt.Sprintf("/api/servers/%d", first)
	if w := apiRequest(a, http.MethodPatch, path, token, map[string]any{"color": "#2DD4BF"}, nil); w.Code != http.StatusOK {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := apiRequest(a, http.MethodGet, path, token, nil, nil); responseData(t, w)["color"] != "#2dd4bf" {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := apiRequest(a, http.MethodGet, fmt.Sprintf("/api/servers/%d", second), token, nil, nil); responseData(t, w)["color"] != "" {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := apiRequest(a, http.MethodPatch, path, token, map[string]any{"color": "red"}, nil); w.Code != http.StatusBadRequest {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := apiRequest(a, http.MethodGet, path, token, nil, nil); responseData(t, w)["color"] != "#2dd4bf" {
		t.Fatal("invalid color changed saved value", w.Code, w.Body.String())
	}
	if w := apiRequest(a, http.MethodPatch, path, "", map[string]any{"color": "#123456"}, nil); w.Code != http.StatusUnauthorized {
		t.Fatal("unauthenticated color change was not rejected", w.Code)
	}
	if w := apiRequest(a, http.MethodPatch, path, token, map[string]any{"color": ""}, nil); w.Code != http.StatusOK {
		t.Fatal("default color could not be restored", w.Code, w.Body.String())
	}
	if w := apiRequest(a, http.MethodGet, path, token, nil, nil); responseData(t, w)["color"] != "" {
		t.Fatal("default color was not saved", w.Code, w.Body.String())
	}
}
