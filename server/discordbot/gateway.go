package discordbot

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// The gateway is the connection that shows the bot online. MUM opens it, so
// Discord never has to reach MUM. Without any intents Discord sends little
// more over it than the buttons people press.

const (
	gatewayQuery     = "/?v=10&encoding=json"
	gatewayTimeout   = 15 * time.Second
	maxGatewayFrame  = 4 << 20
	gatewayMaxWait   = 2 * time.Minute
	gatewaySteady    = time.Minute
	watchingActivity = 3
)

const (
	opDispatch       = 0
	opHeartbeat      = 1
	opIdentify       = 2
	opPresence       = 3
	opResume         = 6
	opReconnect      = 7
	opInvalidSession = 9
	opHello          = 10
	opHeartbeatAck   = 11
)

// ErrGateway means Discord refuses the connection and asks not to try again.
var ErrGateway = errors.New("Discord refuses the bot's connection")

type gatewayEvent struct {
	Op   int             `json:"op"`
	Data json.RawMessage `json:"d"`
	Seq  *int64          `json:"s"`
	Type string          `json:"t"`
}

type gatewaySend struct {
	Op   int `json:"op"`
	Data any `json:"d"`
}

type activity struct {
	Name string `json:"name"`
	Type int    `json:"type"`
}

type presence struct {
	Since      *int64     `json:"since"`
	Activities []activity `json:"activities"`
	Status     string     `json:"status"`
	AFK        bool       `json:"afk"`
}

func watching(text string) presence {
	p := presence{Activities: []activity{}, Status: "online"}
	if text != "" {
		p.Activities = append(p.Activities, activity{Name: text, Type: watchingActivity})
	}
	return p
}

// Gateway keeps one bot online.
type Gateway struct {
	client *Client
	// connected is told when the bot comes online and when it drops.
	connected func(bool)
	// pressed is told when someone presses a button. It must not block.
	pressed func(Press)

	mu        sync.Mutex
	conn      *websocket.Conn // set while the bot is online
	watching  string
	session   string
	resumeURL string
	seq       *int64
}

func NewGateway(client *Client, connected func(bool), pressed func(Press)) *Gateway {
	return &Gateway{client: client, connected: connected, pressed: pressed}
}

// Watch sets the text after "Watching" under the bot's name; empty shows none.
func (g *Gateway) Watch(ctx context.Context, text string) {
	g.mu.Lock()
	changed := g.watching != text
	g.watching = text
	conn := g.conn
	g.mu.Unlock()
	if changed && conn != nil {
		_ = send(ctx, conn, opPresence, watching(text))
	}
}

// Run stays connected until ctx ends, or until Discord refuses the token or
// the connection for good.
func (g *Gateway) Run(ctx context.Context) error {
	wait := time.Second
	for {
		started := time.Now()
		err := g.connect(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, ErrToken) || errors.Is(err, ErrGateway) {
			return err
		}
		if time.Since(started) > gatewaySteady {
			wait = time.Second
		}
		if refused, ok := errors.AsType[*Refused](err); ok {
			wait = max(wait, refused.Wait)
		}
		timer := time.NewTimer(wait + rand.N(wait))
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
		wait = min(wait*2, gatewayMaxWait)
	}
}

func send(ctx context.Context, conn *websocket.Conn, op int, data any) error {
	encoded, err := json.Marshal(gatewaySend{op, data})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, gatewayTimeout)
	defer cancel()
	return conn.Write(ctx, websocket.MessageText, encoded)
}

func receive(ctx context.Context, conn *websocket.Conn) (gatewayEvent, error) {
	var event gatewayEvent
	_, frame, err := conn.Read(ctx)
	if err == nil {
		err = json.Unmarshal(frame, &event)
	}
	return event, err
}

func (g *Gateway) forgetSession() {
	g.mu.Lock()
	g.session, g.resumeURL, g.seq = "", "", nil
	g.mu.Unlock()
}

// address is where to connect: back to the session that dropped, or to a new
// one.
func (g *Gateway) address(ctx context.Context) (string, error) {
	g.mu.Lock()
	address := g.resumeURL
	g.mu.Unlock()
	if address == "" {
		var gateway struct {
			URL string `json:"url"`
		}
		if err := g.client.call(ctx, http.MethodGet, "/gateway/bot", nil, &gateway); err != nil {
			return "", err
		}
		address = gateway.URL
	}
	// The token goes over this connection, so it has to be encrypted whenever
	// the API is.
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || u.Scheme != "wss" && strings.HasPrefix(g.client.Base, "https:") {
		g.forgetSession()
		return "", ErrUnreachable
	}
	return u.Scheme + "://" + u.Host + gatewayQuery, nil
}

// connect holds one connection until it drops.
func (g *Gateway) connect(ctx context.Context) error {
	address, err := g.address(ctx)
	if err != nil {
		return err
	}
	client := *g.client.HTTP
	client.Timeout = 0
	dial, cancel := context.WithTimeout(ctx, gatewayTimeout)
	conn, response, err := websocket.Dial(dial, address, &websocket.DialOptions{HTTPClient: &client, HTTPHeader: http.Header{"User-Agent": {userAgent}}})
	cancel()
	if response != nil && response.Body != nil {
		response.Body.Close()
	}
	if err != nil {
		g.forgetSession()
		return errors.Join(ErrUnreachable, ctx.Err())
	}
	defer conn.CloseNow()
	conn.SetReadLimit(maxGatewayFrame)
	// Closing normally when MUM stops shows the bot offline at once. Any other
	// end leaves the session open, so it can go on where it was. Reads and
	// heartbeats run on their own context, so that ctx ending can't cut the
	// connection before the goodbye.
	live, stop := context.WithCancel(context.WithoutCancel(ctx))
	defer stop()
	goodbye := make(chan struct{})
	unwatch := context.AfterFunc(ctx, func() {
		defer close(goodbye)
		_ = conn.Close(websocket.StatusNormalClosure, "")
	})
	defer func() {
		if !unwatch() {
			<-goodbye
		}
	}()

	hello, cancel := context.WithTimeout(live, gatewayTimeout)
	event, err := receive(hello, conn)
	cancel()
	var greeting struct {
		Interval int64 `json:"heartbeat_interval"`
	}
	if err != nil || event.Op != opHello || json.Unmarshal(event.Data, &greeting) != nil || greeting.Interval < 1 {
		return ErrUnreachable
	}
	if err := g.begin(live, conn); err != nil {
		return ErrUnreachable
	}
	beats := make(chan struct{}, 1)
	acks := make(chan struct{}, 1)
	var beating sync.WaitGroup
	beating.Go(func() {
		g.heartbeat(live, conn, time.Duration(greeting.Interval)*time.Millisecond, beats, acks)
	})
	defer beating.Wait()
	defer stop()
	defer g.dropped()
	for {
		event, err := receive(live, conn)
		if err != nil {
			return g.ended(err)
		}
		if event.Seq != nil {
			g.mu.Lock()
			g.seq = event.Seq
			g.mu.Unlock()
		}
		switch event.Op {
		case opHeartbeat:
			signal(beats)
		case opHeartbeatAck:
			signal(acks)
		case opReconnect:
			return nil
		case opInvalidSession:
			var resumable bool
			if json.Unmarshal(event.Data, &resumable) != nil || !resumable {
				g.forgetSession()
			}
			return nil
		case opDispatch:
			if err := g.dispatched(live, conn, event); err != nil {
				return err
			}
		}
	}
}

func signal(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

// begin goes on with the session that dropped, or starts a new one.
func (g *Gateway) begin(ctx context.Context, conn *websocket.Conn) error {
	g.mu.Lock()
	session, seq, text := g.session, g.seq, g.watching
	g.mu.Unlock()
	if session != "" && seq != nil {
		return send(ctx, conn, opResume, map[string]any{"token": g.client.Token, "session_id": session, "seq": *seq})
	}
	return send(ctx, conn, opIdentify, map[string]any{
		"token": g.client.Token, "intents": 0, "presence": watching(text),
		"properties": map[string]string{"os": runtime.GOOS, "browser": "self-hosted", "device": "self-hosted"},
	})
}

func (g *Gateway) dispatched(ctx context.Context, conn *websocket.Conn, event gatewayEvent) error {
	switch event.Type {
	case "READY":
		var ready struct {
			Session   string `json:"session_id"`
			ResumeURL string `json:"resume_gateway_url"`
		}
		if json.Unmarshal(event.Data, &ready) != nil {
			return ErrUnreachable
		}
		g.mu.Lock()
		g.session, g.resumeURL = ready.Session, ready.ResumeURL
		g.mu.Unlock()
	case "RESUMED":
	case "INTERACTION_CREATE":
		if p, ok := readPress(event.Data); ok {
			g.pressed(p)
		}
		return nil
	default:
		return nil
	}
	g.mu.Lock()
	g.conn = conn
	text := g.watching
	g.mu.Unlock()
	g.connected(true)
	// What it watches may have changed since the session began.
	return send(ctx, conn, opPresence, watching(text))
}

func (g *Gateway) dropped() {
	g.mu.Lock()
	was := g.conn != nil
	g.conn = nil
	g.mu.Unlock()
	if was {
		g.connected(false)
	}
}

// heartbeat tells Discord the bot is still there, and hangs up when Discord
// stops answering.
func (g *Gateway) heartbeat(ctx context.Context, conn *websocket.Conn, every time.Duration, now, acks <-chan struct{}) {
	timer := time.NewTimer(rand.N(every))
	defer timer.Stop()
	waiting := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-acks:
			waiting = false
			continue
		case <-now:
		case <-timer.C:
			if waiting {
				_ = conn.CloseNow()
				return
			}
			waiting = true
			timer.Reset(every)
		}
		g.mu.Lock()
		seq := g.seq
		g.mu.Unlock()
		if send(ctx, conn, opHeartbeat, seq) != nil {
			_ = conn.CloseNow()
			return
		}
	}
}

// ended turns why a connection dropped into what to do next. Discord's close
// codes from 4010 to 4014 say that trying again won't help.
func (g *Gateway) ended(err error) error {
	switch code := websocket.CloseStatus(err); {
	case code == 4004:
		return ErrToken
	case code >= 4010 && code <= 4014:
		return ErrGateway
	case code == 4007 || code == 4009 || code == websocket.StatusNormalClosure || code == websocket.StatusGoingAway:
		g.forgetSession()
	}
	return ErrUnreachable
}
