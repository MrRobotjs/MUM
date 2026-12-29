package discordbot

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// fakeGateway hands each connection to the test, which plays Discord's side.
type fakeGateway struct {
	*Client
	conns   chan *fakeConn
	online  chan bool
	presses chan Press
}

type fakeConn struct {
	t *testing.T
	*websocket.Conn
	query string
	done  chan struct{}
}

func newFakeGateway(t *testing.T) *fakeGateway {
	t.Helper()
	f := &fakeGateway{conns: make(chan *fakeConn, 4), online: make(chan bool, 16), presses: make(chan Press, 4)}
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	mux.HandleFunc("/gateway/bot", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"url":"ws` + strings.TrimPrefix(server.URL, "http") + `"}`))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		c := &fakeConn{t, conn, r.URL.RawQuery, make(chan struct{})}
		f.conns <- c
		<-c.done
	})
	t.Cleanup(server.Close)
	f.Client = &Client{Base: server.URL, Token: "fixture-token", HTTP: &http.Client{Timeout: 5 * time.Second}}
	return f
}

func within[T any](t *testing.T, c <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-c:
		return v
	case <-time.After(10 * time.Second):
		t.Fatal("no " + what)
		panic("unreachable")
	}
}

func (f *fakeGateway) run(t *testing.T) (*Gateway, context.CancelFunc, <-chan error) {
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	g := NewGateway(f.Client, func(online bool) { f.online <- online }, func(p Press) { f.presses <- p })
	ended := make(chan error, 1)
	go func() { ended <- g.Run(ctx) }()
	return g, cancel, ended
}

func (f *fakeGateway) next(t *testing.T) *fakeConn {
	t.Helper()
	c := within(t, f.conns, "connection")
	t.Cleanup(c.hangUp)
	return c
}

// hangUp drops the connection without a goodbye.
func (c *fakeConn) hangUp() {
	_ = c.CloseNow()
	select {
	case <-c.done:
	default:
		close(c.done)
	}
}

func (c *fakeConn) say(text string) {
	c.t.Helper()
	if err := c.Write(c.t.Context(), websocket.MessageText, []byte(text)); err != nil {
		c.t.Fatal(err)
	}
}

// hear reads until a message with this opcode, past any heartbeats.
func (c *fakeConn) hear(op int) map[string]any {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(c.t.Context(), 10*time.Second)
	defer cancel()
	for {
		_, frame, err := c.Read(ctx)
		if err != nil {
			c.t.Fatal("waiting for", op, err)
		}
		var m struct {
			Op   int `json:"op"`
			Data any `json:"d"`
		}
		_ = json.Unmarshal(frame, &m)
		if m.Op == op {
			data, _ := m.Data.(map[string]any)
			return data
		}
	}
}

const hello = `{"op":10,"d":{"heartbeat_interval":45000}}`

func (c *fakeConn) ready() {
	c.t.Helper()
	c.say(hello)
	if d := c.hear(opIdentify); d["token"] != "fixture-token" || d["intents"] != float64(0) {
		c.t.Fatal(d)
	}
	c.say(`{"op":0,"t":"READY","s":1,"d":{"session_id":"session-1"}}`)
	c.hear(opPresence)
}

func TestGatewayShowsWhatItWatchesAndSaysGoodbye(t *testing.T) {
	t.Parallel()
	f := newFakeGateway(t)
	g, stop, ended := f.run(t)
	c := f.next(t)
	if c.query != "v=10&encoding=json" {
		t.Fatal(c.query)
	}
	c.ready()
	if !within(t, f.online, "online") {
		t.Fatal("not online")
	}
	g.Watch(t.Context(), "2 streams")
	watched := c.hear(opPresence)["activities"].([]any)[0].(map[string]any)
	if watched["name"] != "2 streams" || watched["type"] != float64(watchingActivity) {
		t.Fatal(watched)
	}
	go stop()
	if _, _, err := c.Read(t.Context()); websocket.CloseStatus(err) != websocket.StatusNormalClosure {
		t.Fatal("no goodbye", err)
	}
	if err := within(t, ended, "end"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestGatewayGoesOnWithADroppedSession(t *testing.T) {
	t.Parallel()
	f := newFakeGateway(t)
	f.run(t)
	c := f.next(t)
	c.ready()
	c.say(`{"op":0,"t":"SOMETHING","s":5,"d":{}}`)
	c.say(`{"op":1,"d":null}`)
	c.hear(opHeartbeat)
	c.hangUp()
	if !within(t, f.online, "online") || within(t, f.online, "offline") {
		t.Fatal("the drop wasn't told")
	}
	c = f.next(t)
	c.say(hello)
	if d := c.hear(opResume); d["session_id"] != "session-1" || d["seq"] != float64(5) || d["token"] != "fixture-token" {
		t.Fatal(d)
	}
	c.say(`{"op":0,"t":"RESUMED","s":6,"d":{}}`)
	if !within(t, f.online, "online again") {
		t.Fatal("not online again")
	}
	// Discord has no use for the session any more, so a new one starts.
	c.say(`{"op":9,"d":false}`)
	c = f.next(t)
	c.say(hello)
	c.hear(opIdentify)
}

func TestGatewayHangsUpWhenDiscordStopsAnswering(t *testing.T) {
	t.Parallel()
	f := newFakeGateway(t)
	f.run(t)
	c := f.next(t)
	c.say(`{"op":10,"d":{"heartbeat_interval":50}}`)
	c.hear(opIdentify)
	c.hear(opHeartbeat)
	// Nothing acknowledges the heartbeat.
	for {
		if _, _, err := c.Read(t.Context()); err != nil {
			break
		}
	}
	f.next(t)
}

func TestGatewayStopsWhenDiscordRefusesForGood(t *testing.T) {
	t.Parallel()
	for code, want := range map[websocket.StatusCode]error{4004: ErrToken, 4013: ErrGateway} {
		f := newFakeGateway(t)
		_, _, ended := f.run(t)
		c := f.next(t)
		c.say(hello)
		c.hear(opIdentify)
		go func() { _ = c.Close(code, "") }()
		if err := within(t, ended, "end"); !errors.Is(err, want) {
			t.Fatal(code, err)
		}
	}
}

// The token goes over the gateway, so an unencrypted one is never used when
// the API is encrypted.
func TestGatewayRefusesAnUnencryptedAddress(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"url":"ws://gateway.example"}`))
	}))
	defer server.Close()
	g := NewGateway(&Client{Base: server.URL, HTTP: server.Client()}, func(bool) {}, func(Press) {})
	if address, err := g.address(t.Context()); !errors.Is(err, ErrUnreachable) {
		t.Fatal(address, err)
	}
}
