package discordbot

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func answering(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return &Client{Base: server.URL, Token: "fixture-token", HTTP: server.Client()}
}

func TestPostNamesItsNonceAndPingsNobody(t *testing.T) {
	var sent map[string]any
	c := answering(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/channels/7/messages" || r.Header.Get("Authorization") != "Bot fixture-token" || r.Header.Get("User-Agent") != userAgent {
			t.Error(r.Method, r.URL.Path, r.Header)
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &sent)
		_, _ = w.Write([]byte(`{"id":"9"}`))
	})
	id, err := c.Post(t.Context(), "7", "once", Message{Embed: &Embed{Title: "Home"}})
	if err != nil || id != "9" {
		t.Fatal(id, err)
	}
	parse, listed := sent["allowed_mentions"].(map[string]any)["parse"].([]any)
	if sent["nonce"] != "once" || sent["enforce_nonce"] != true || !listed || len(parse) != 0 {
		t.Fatal(sent)
	}
}

func TestCallsTellRefusalsApart(t *testing.T) {
	status, body := 0, ""
	c := answering(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	})
	call := func(s int, b string) error {
		status, body = s, b
		return c.Edit(t.Context(), "7", "9", Message{})
	}
	if err := call(401, `{"code":0}`); !errors.Is(err, ErrToken) {
		t.Fatal(err)
	}
	if err := call(503, "down"); !errors.Is(err, ErrUnreachable) {
		t.Fatal(err)
	}
	refused, ok := errors.AsType[*Refused](call(404, `{"code":10008,"message":"private detail"}`))
	if !ok || refused.Status != 404 || refused.Code != UnknownMessage || refused.Wait != 0 || strings.Contains(refused.Error(), "private") {
		t.Fatal(refused)
	}
	for retry, want := range map[string]time.Duration{"2.5": 2500 * time.Millisecond, "0": time.Second, "99999": maxRetryWait} {
		if refused, ok = errors.AsType[*Refused](call(429, `{"retry_after":`+retry+`}`)); !ok || refused.Wait != want {
			t.Fatal(retry, refused)
		}
	}
	if _, err := c.Application(t.Context()); err == nil {
		t.Fatal("a refused read must fail")
	}
}

func TestChannelsAreThoseItCanPostInInDiscordsOrder(t *testing.T) {
	c := answering(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"id":"1","type":4,"position":1,"name":"Late"},{"id":"2","type":4,"position":0,"name":"Early"},
		 {"id":"3","type":0,"position":0,"name":"late-text","parent_id":"1"},{"id":"4","type":5,"position":1,"name":"early-news","parent_id":"2"},
		 {"id":"5","type":0,"position":0,"name":"early-text","parent_id":"2"},{"id":"6","type":2,"position":0,"name":"voice"},{"id":"7","type":0,"position":9,"name":"loose","parent_id":null}]`))
	})
	channels, err := c.Channels(t.Context(), "1")
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, channel := range channels {
		names = append(names, channel.Name)
	}
	if got := strings.Join(names, ","); got != "loose,early-text,early-news,late-text" {
		t.Fatal(got)
	}
}
