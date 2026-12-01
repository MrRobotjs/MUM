package tofa

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type cloudRoundTrip func(*http.Request) (*http.Response, error)

func (f cloudRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestCloudDeviceFlow(t *testing.T) {
	calls := 0
	c := NewCloudClient(&http.Client{Transport: cloudRoundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Scheme != "https" || r.URL.Host != "api.tofa.tv" {
			t.Fatal("wrong cloud origin")
		}
		body := `{}`
		status := 200
		switch r.URL.Path {
		case "/device/code":
			body = `{"device_code":"secret","user_code":"ABCD-EFGH","verification_uri":"https://app.tofa.tv/link","verification_uri_complete":"https://app.tofa.tv/link?code=ABCD","expires_in":600,"interval":5}`
		case "/device/token":
			if r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
				t.Fatal("wrong form type")
			}
			status = 400
			body = `{"error":"slow_down","error_description":"secret"}`
		case "/servers":
			body = `{"items":[{"id":"12345678-1234-1234-1234-123456789abc","name":"Home","role":"owner","online":true,"connection_type":"direct","connect_url":"https://home.example"}],"total":1,"limit":100,"offset":0}`
		case "/servers/12345678-1234-1234-1234-123456789abc/server-session":
			body = `{"access_token":"access","refresh_token":"refresh","token_type":"Bearer","expires_in":100}`
		default:
			t.Fatal("unexpected path", r.URL.Path)
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: r}, nil
	})})
	d, err := c.Begin(context.Background())
	if err != nil || d.DeviceCode != "secret" {
		t.Fatalf("begin: %v", err)
	}
	_, state, err := c.Poll(context.Background(), d.DeviceCode)
	if err != nil || state != CloudPollSlowDown {
		t.Fatalf("poll: %v %v", state, err)
	}
	servers, err := c.Servers(context.Background(), "cloud-token")
	if err != nil || len(servers) != 1 {
		t.Fatalf("servers: %v", err)
	}
	token, err := c.ServerSession(context.Background(), "cloud-token", servers[0].ID)
	if err != nil || token.AccessToken != "access" {
		t.Fatalf("session: %v", err)
	}
	if calls != 4 {
		t.Fatal(calls)
	}
}

func TestCloudRejectsRedirectsAndDoesNotLeakErrors(t *testing.T) {
	calls := 0
	c := NewCloudClient(&http.Client{Transport: cloudRoundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: http.StatusFound, Header: http.Header{"Location": []string{"https://evil.example/secret"}}, Body: io.NopCloser(strings.NewReader("secret")), Request: r}, nil
	})})
	_, err := c.Begin(context.Background())
	if err == nil || strings.Contains(err.Error(), "secret") || calls != 1 {
		t.Fatalf("redirect result: %v, calls %d", err, calls)
	}
}

func TestCloudServerPaginationAndIncompletePage(t *testing.T) {
	incomplete := false
	c := NewCloudClient(&http.Client{Transport: cloudRoundTrip(func(r *http.Request) (*http.Response, error) {
		body := `{"items":[{"id":"12345678-1234-1234-1234-123456789abc","name":"One"}],"total":2,"limit":100,"offset":0}`
		if r.URL.Query().Get("offset") == "1" {
			body = `{"items":[{"id":"12345678-1234-1234-1234-123456789abd","name":"Two"}],"total":2,"limit":100,"offset":1}`
			if incomplete {
				body = `{"items":[],"total":2,"limit":100,"offset":1}`
			}
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: r}, nil
	})})
	rows, err := c.Servers(context.Background(), "secret")
	if err != nil || len(rows) != 2 {
		t.Fatalf("pagination: %v", err)
	}
	incomplete = true
	if _, err = c.Servers(context.Background(), "secret"); err == nil {
		t.Fatal("accepted incomplete list")
	}
}

func TestCloudPollRejectsUnrecognizedErrorWithoutLeakingBody(t *testing.T) {
	c := NewCloudClient(&http.Client{Transport: cloudRoundTrip(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader(`{"error":"invalid_grant","error_description":"secret"}`)), Header: make(http.Header), Request: r}, nil
	})})
	_, _, err := c.Poll(context.Background(), "secret")
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatalf("unsafe error: %v", err)
	}
}
