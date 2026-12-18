package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"app/server/providers/provider"

	"github.com/coder/websocket"
)

type providerSocketTarget struct {
	Server, Revision, SourceRevision int64
	Actor                            string
}
type providerSocketWorker struct {
	target      providerSocketTarget
	cancel      context.CancelFunc
	done        chan struct{}
	dirty       atomic.Bool
	lastNudge   time.Time // Supervisor only.
	mu          sync.Mutex
	state, code string
	connectedAt time.Time
}
type providerSocketRuntime struct {
	mu        sync.Mutex
	workers   map[int64]*providerSocketWorker
	done      chan struct{}
	code      string
	dialSlots chan struct{}
}

func (w *providerSocketWorker) status(state, code string) {
	w.mu.Lock()
	w.state = state
	if state == "connected" {
		w.code = ""
		w.connectedAt = time.Now().UTC()
	}
	if code != "" {
		w.code = code
	}
	w.mu.Unlock()
}

func (a *App) runProviderSocket(ctx context.Context, w *providerSocketWorker, server ManagedServer) {
	defer close(w.done)
	defer a.playback.forget(server.ID)
	// The service's module describes its socket and reads its frames; this
	// loop owns dialing, retries, the queue and status.
	var live liveConnector
	var spec provider.LiveConnection
	err := errActivitySnapshot
	if m, ok := findMediaModule(server.Type); ok {
		if live, ok = m.New(provider.Config{URL: server.URL, APIKey: server.apiKey}).(liveConnector); ok {
			spec, err = live.LiveConnection("mum-" + a.scheduler.runner)
		}
	}
	if err != nil {
		w.status("failed", "INVALID_SOURCE")
		return
	}
	a.closeDanglingSocket(server.ID)
	a.recordSocketEvent(server.ID, socketDisconnected, "STARTING")
	client := http.DefaultClient
	if a.ProviderHTTP != nil {
		client = a.ProviderHTTP
	}
	clone := *client
	clone.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	backoff := time.Second
	// dropped: the connection was up and then failed, so its reconnect and
	// its drop each get an immediate health check.
	connected, dropped := false, false
	for ctx.Err() == nil {
		w.status("connecting", "")
		a.logger.Debug("Provider socket connecting", "server_id", server.ID, "provider", server.Type)
		select {
		case a.providerSockets.dialSlots <- struct{}{}:
		case <-ctx.Done():
			return
		}
		dial, cancel := context.WithTimeout(ctx, 5*time.Second)
		conn, response, err := websocket.Dial(dial, spec.URL, &websocket.DialOptions{HTTPClient: &clone, HTTPHeader: spec.Header.Clone()})
		cancel()
		<-a.providerSockets.dialSlots
		if response != nil && response.Body != nil {
			response.Body.Close()
		}
		if err == nil {
			conn.SetReadLimit(provider.MaxLiveFrameBytes)
			heartbeatCtx, stopHeartbeat := context.WithCancel(ctx)
			heartbeatDone := make(chan struct{})
			if spec.PingInterval > 0 {
				go providerSocketHeartbeat(heartbeatCtx, conn, spec.PingInterval, heartbeatDone)
			} else {
				close(heartbeatDone)
			}
			if len(spec.Start) > 0 {
				write, stop := context.WithTimeout(ctx, 2*time.Second)
				err = conn.Write(write, websocket.MessageText, spec.Start)
				a.debugLogs.socketFrame(server, "sent", spec.Start)
				stop()
			}
			if auth, ok := live.(liveAuthenticator); err == nil && ok {
				read, stop := context.WithTimeout(ctx, 5*time.Second)
				kind, frame, readErr := conn.Read(read)
				stop()
				if readErr == nil {
					a.debugLogs.socketFrame(server, "received", frame)
				}
				if readErr != nil {
					err = readErr
				} else if kind != websocket.MessageText {
					err = errActivitySnapshot
				} else {
					err = auth.LiveAuthAccepted(frame)
				}
			}
			if err == nil {
				if liveBarriers(server.Type) {
					a.playback.record(server.ID, []provider.PlaybackEvent{{Barrier: true}}, time.Now().UTC())
				}
				w.status("connected", "")
				a.recordSocketEvent(server.ID, socketConnected, "")
				if dropped {
					a.requestHealthCheck(server.ID)
					dropped = false
				}
				connected = true
				a.logger.Info("Provider socket connected", "server_id", server.ID, "provider", server.Type)
				w.dirty.Store(true)
			}
			for err == nil && ctx.Err() == nil {
				read, stop := ctx, func() {}
				if spec.ReadTimeout > 0 {
					read, stop = context.WithTimeout(ctx, spec.ReadTimeout)
				}
				var kind websocket.MessageType
				var data []byte
				kind, data, err = conn.Read(read)
				stop()
				if err != nil {
					break
				}
				a.debugLogs.socketFrame(server, "received", data)
				if kind != websocket.MessageText && !(spec.Binary && kind == websocket.MessageBinary) {
					err = errActivitySnapshot
					break
				}
				received := time.Now().UTC()
				hint, reply, eventErr := live.LiveEvent(data)
				if err = eventErr; err != nil {
					break
				}
				// Announced library changes are read again shortly; a frame
				// that can't be read only loses that shortcut.
				if reader, ok := live.(libraryChangeReader); ok {
					if changes, changeErr := reader.LiveLibraryChanges(data); changeErr == nil {
						a.noteLibraryChanges(server.ID, changes)
						if server.Type == "plex" {
							a.noteAutoLanguageEpisodes(server.ID, changes)
						}
					}
				}
				// Playback state changes keep their arrival time for the next
				// read. A frame whose states can't be read only loses that
				// precision: the read falls back to its own estimates.
				if reader, ok := live.(playbackEventReader); ok && hint != "" {
					if events, playbackErr := reader.LivePlayback(data); playbackErr == nil {
						a.playback.record(server.ID, events, received)
						if server.Type == "plex" {
							a.noteAutoLanguagePlayback(server.ID, events)
						}
						for _, event := range events {
							if !event.Barrier {
								a.logSocketPlaybackEvent(server.ID, server.Type, event)
							}
						}
					} else {
						if liveBarriers(server.Type) {
							a.playback.record(server.ID, []provider.PlaybackEvent{{Barrier: true}}, received)
						}
						a.logger.Debug("Provider socket playback states unreadable", "server_id", server.ID, "provider", server.Type)
					}
				}
				if len(reply) > 0 {
					write, stop := context.WithTimeout(ctx, 2*time.Second)
					err = conn.Write(write, websocket.MessageText, reply)
					a.debugLogs.socketFrame(server, "sent", reply)
					stop()
					continue
				}
				if hint == "" {
					continue
				}
				payload, _ := json.Marshal(struct {
					Message string `json:"message_type"`
					Bytes   int    `json:"bytes"`
				}{hint, len(data)})
				id := server.ID
				err = a.queue.Enqueue(LogEntry{ServerID: &id, Source: server.Type + ".socket", Type: "provider.activity.hint", Payload: payload})
				if err == nil {
					a.logger.Debug("Provider socket activity hint queued", "server_id", server.ID, "provider", server.Type, "message_type", hint)
					w.dirty.Store(true)
					backoff = time.Second
				} else {
					w.status("backoff", "QUEUE_REJECTED")
				}
			}
			if liveBarriers(server.Type) {
				a.playback.record(server.ID, []provider.PlaybackEvent{{Barrier: true}}, time.Now().UTC())
			}
			conn.CloseNow()
			stopHeartbeat()
			<-heartbeatDone
		}
		if ctx.Err() != nil {
			break
		}
		w.status("backoff", "TRANSPORT_FAILED")
		if connected {
			a.recordSocketEvent(server.ID, socketDisconnected, "TRANSPORT_FAILED")
			a.requestHealthCheck(server.ID)
			connected, dropped = false, true
		}
		a.logger.Warn("Provider socket unavailable; reconnecting", "server_id", server.ID, "provider", server.Type, "retry_seconds", backoff.Seconds())
		if errors.Is(err, ErrQueueFull) || errors.Is(err, ErrQueueClosed) || errors.Is(err, ErrQueueFailed) {
			w.status("backoff", "QUEUE_REJECTED")
		}
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
		case <-timer.C:
		}
		backoff = min(backoff*2, 30*time.Second)
	}
	w.status("stopped", "")
	a.recordSocketEvent(server.ID, socketStopped, "")
	a.logger.Info("Provider socket stopped", "server_id", server.ID, "provider", server.Type)
}

// providerSocketHeartbeat pings the connection every interval and closes it
// when a ping fails.
func providerSocketHeartbeat(ctx context.Context, conn *websocket.Conn, interval time.Duration, done chan struct{}) {
	defer close(done)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			ping, cancel := context.WithTimeout(ctx, 5*time.Second)
			err := conn.Ping(ping)
			cancel()
			if err != nil {
				conn.CloseNow()
				return
			}
		}
	}
}
