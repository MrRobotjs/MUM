package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Notification agents send request notices outside MUM. Discord posts them to
// one channel through a channel webhook. A message is queued in the same
// transaction as the notice and sent later by the requests worker, so a slow
// or unreachable Discord never holds the database. A message whose outcome is
// unknown (the connection broke after it was sent, or MUM stopped while
// sending) is not sent again, so the channel never gets it twice.

// channelEvents are the notices a channel can post, in the order shown.
var channelEvents = []string{noticeRequestPending, noticeRequestApproved, noticeRequestDeclined, noticeRequestAvailable, noticeRequestFailed}

const (
	deliveryQueueLimit  = 1000
	deliveryMaxAttempts = 8
	deliveryLease       = time.Minute
	deliveryTimeout     = 15 * time.Second
)

// deliveryBackoff is the wait before attempt n+1 when Discord answered with a
// server error or couldn't be reached at all.
var deliveryBackoff = []time.Duration{30 * time.Second, 2 * time.Minute, 10 * time.Minute, 30 * time.Minute, time.Hour, 3 * time.Hour, 6 * time.Hour}

// Delivery outcomes recorded on the agent; fixed codes, never Discord's text.
const (
	deliverySent        = "SENT"
	deliveryRateLimited = "RATE_LIMITED"
	deliveryUnreachable = "UNREACHABLE"
	deliveryServerError = "DISCORD_ERROR"
	deliveryInvalid     = "WEBHOOK_INVALID"
	deliveryRejected    = "REJECTED"
	deliveryUnconfirmed = "UNCONFIRMED"
	deliveryQueueFull   = "QUEUE_FULL"
)

// discordWebhookURL is a Discord channel webhook address. Only its ID and
// token are kept; messages always go to Discord's fixed API address.
var discordWebhookURL = regexp.MustCompile(`^https://(?:(?:canary|ptb)\.)?discord(?:app)?\.com/api(?:/v[0-9]{1,2})?/webhooks/([0-9]{15,25})/([A-Za-z0-9_-]{30,100})/?$`)

func parseDiscordWebhook(raw string) (string, string, bool) {
	m := discordWebhookURL.FindStringSubmatch(strings.TrimSpace(raw))
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

type discordAgentView struct {
	Enabled          bool     `json:"enabled"`
	HasWebhook       bool     `json:"has_webhook"`
	Username         *string  `json:"username"`
	Events           []string `json:"events"`
	Revision         int64    `json:"revision"`
	LastDeliveryAt   *string  `json:"last_delivery_at"`
	LastDeliveryCode *string  `json:"last_delivery_code"`
	Queued           int      `json:"queued"`
}

type discordAgent struct {
	discordAgentView
	WebhookID, Token string
}

func readDiscordAgent(ctx context.Context, q queryRower) (discordAgent, error) {
	var d discordAgent
	var id, token sql.NullString
	var events string
	err := q.QueryRowContext(ctx, `SELECT enabled,webhook_id,webhook_token,username,events,revision,last_delivery_at,last_delivery_code,(SELECT count(*) FROM notification_deliveries WHERE agent='discord')
	 FROM discord_notifications WHERE singleton=1`).Scan(&d.Enabled, &id, &token, &d.Username, &events, &d.Revision, &d.LastDeliveryAt, &d.LastDeliveryCode, &d.Queued)
	if err != nil {
		return d, err
	}
	d.WebhookID, d.Token, d.HasWebhook = id.String, token.String, id.Valid
	if json.Unmarshal([]byte(events), &d.Events) != nil || d.Events == nil {
		d.Events = []string{}
	}
	return d, nil
}

// queueChannelNotice queues a channel message for a request notice when the
// Discord agent is on and posts that kind of notice.
func queueChannelNotice(ctx context.Context, tx *sql.Tx, request int64, kind string) error {
	agent, err := readDiscordAgent(ctx, tx)
	if err != nil || !agent.Enabled || !slices.Contains(agent.Events, kind) {
		return err
	}
	if agent.Queued >= deliveryQueueLimit {
		_, err := tx.ExecContext(ctx, "UPDATE discord_notifications SET last_delivery_code=? WHERE singleton=1", deliveryQueueFull)
		return err
	}
	var n channelNotice
	var seasons string
	err = tx.QueryRowContext(ctx, `SELECT t.media_type,t.tmdb_id,t.title,t.year,coalesce(t.poster,''),coalesce(`+humanNameSQL("u")+`,'Someone'),coalesce(r.decline_reason,''),
	 coalesce((SELECT group_concat(season_number) FROM (SELECT season_number FROM media_request_seasons WHERE request_id=r.id ORDER BY season_number)),'')
	 FROM media_requests r JOIN request_titles t ON t.id=r.title_id LEFT JOIN user_accounts u ON u.uuid=r.requested_by WHERE r.id=?`, request).
		Scan(&n.MediaType, &n.TMDBID, &n.Title, &n.Year, &n.Poster, &n.Requester, &n.Reason, &seasons)
	if err != nil {
		return err
	}
	n.Event = kind
	for part := range strings.SplitSeq(seasons, ",") {
		if s, err := strconv.Atoi(part); err == nil {
			n.Seasons = append(n.Seasons, s)
		}
	}
	payload, err := json.Marshal(n)
	if err != nil {
		return err
	}
	now := utcTimestamp(time.Now())
	_, err = tx.ExecContext(ctx, "INSERT INTO notification_deliveries(agent,event,payload,next_attempt_at,created_at) VALUES('discord',?,?,?,?)", kind, string(payload), now, now)
	return err
}

// channelNotice is what a channel message says about a request.
type channelNotice struct {
	Event     string `json:"event"`
	MediaType string `json:"media_type"`
	TMDBID    int64  `json:"tmdb_id"`
	Title     string `json:"title"`
	Year      *int64 `json:"year"`
	Poster    string `json:"poster"`
	Requester string `json:"requester"`
	Reason    string `json:"reason"`
	Seasons   []int  `json:"seasons"`
}

var channelColours = map[string]int{
	noticeRequestPending: 0x3b82f6, noticeRequestApproved: 0x6366f1, noticeRequestAvailable: 0x22c55e,
	noticeRequestDeclined: 0xef4444, noticeRequestFailed: 0xef4444,
}

// discordMessage builds the webhook body. Mentions are switched off, so a
// title or reason can never ping anyone. public is MUM's public address, or
// "" when none is set.
func discordMessage(n channelNotice, username, public string) map[string]any {
	title, description := requestNoticeText(n.Event, n.Title, n.Year, n.Requester, n.Reason)
	embed := map[string]any{"title": title, "description": description, "color": channelColours[n.Event]}
	if len(n.Seasons) > 0 {
		names := make([]string, len(n.Seasons))
		for i, s := range n.Seasons {
			names[i] = strconv.Itoa(s)
			if s == 0 {
				names[i] = "Specials"
			}
		}
		embed["fields"] = []map[string]any{{"name": "Seasons", "value": strings.Join(names, ", "), "inline": true}}
	}
	if public != "" {
		link := public + "/discover/" + n.MediaType + "/" + strconv.FormatInt(n.TMDBID, 10)
		if n.Event == noticeRequestPending || n.Event == noticeRequestFailed {
			link = public + "/admin/requests"
		}
		embed["url"] = link
	}
	if validImageRef(n.Poster) {
		source, rest, _ := strings.Cut(n.Poster, "/")
		base := tmdbImages
		if source == "tvdb" {
			base = tvdbImages
		}
		embed["thumbnail"] = map[string]any{"url": base + "/" + rest}
	}
	body := map[string]any{"embeds": []any{embed}, "allowed_mentions": map[string]any{"parse": []string{}}}
	if username != "" {
		body["username"] = username
	}
	return body
}

// deliveryResult is how a send went: sent, try again after Wait, or given up
// with Code.
type deliveryResult struct {
	Code  string
	Retry bool
	Wait  time.Duration
}

// postDiscord sends one webhook message. Only a connection that never opened
// is retried; once a message may have reached Discord it isn't sent again.
func (a *App) postDiscord(ctx context.Context, id, token string, body map[string]any) deliveryResult {
	encoded, err := json.Marshal(body)
	if err != nil {
		return deliveryResult{Code: deliveryRejected}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.discordBase()+"/webhooks/"+id+"/"+token, bytes.NewReader(encoded))
	if err != nil {
		return deliveryResult{Code: deliveryRejected}
	}
	req.Header.Set("Content-Type", "application/json")
	response, err := a.discordHTTP().Do(req)
	if err != nil {
		if opErr, ok := errors.AsType[*net.OpError](err); ok && opErr.Op == "dial" {
			return deliveryResult{Code: deliveryUnreachable, Retry: true}
		}
		return deliveryResult{Code: deliveryUnconfirmed}
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))
	switch status := response.StatusCode; {
	case status >= 200 && status < 300:
		return deliveryResult{Code: deliverySent}
	case status == 429:
		wait := time.Minute
		if seconds, err := strconv.ParseFloat(response.Header.Get("Retry-After"), 64); err == nil && seconds > 0 {
			wait = min(time.Duration(seconds*float64(time.Second)), time.Hour)
		}
		return deliveryResult{Code: deliveryRateLimited, Retry: true, Wait: max(wait, time.Second)}
	case status >= 500:
		return deliveryResult{Code: deliveryServerError, Retry: true}
	case status == 401 || status == 403 || status == 404:
		return deliveryResult{Code: deliveryInvalid}
	}
	return deliveryResult{Code: deliveryRejected}
}

type deliveryJob struct {
	ID       int64
	Payload  string
	Attempts int
	agent    discordAgent
}

// claimDelivery takes the next due message. A message left mid-send by a
// stopped worker is dropped as unconfirmed rather than sent again, and
// messages are dropped while the agent is off.
func (a *App) claimDelivery(ctx context.Context, now time.Time) (*deliveryJob, bool, error) {
	var job *deliveryJob
	ran := false
	err := a.store.write(ctx, func(tx *sql.Tx) error {
		stamp := utcTimestamp(now)
		var j deliveryJob
		var held bool
		err := tx.QueryRowContext(ctx, `SELECT id,payload,attempts,runner_id IS NOT NULL FROM notification_deliveries
		 WHERE agent='discord' AND (runner_id IS NULL AND next_attempt_at<=? OR runner_id IS NOT NULL AND lease_until<?) ORDER BY next_attempt_at,id LIMIT 1`, stamp, stamp).Scan(&j.ID, &j.Payload, &j.Attempts, &held)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		ran = true
		if j.agent, err = readDiscordAgent(ctx, tx); err != nil {
			return err
		}
		if held || !j.agent.Enabled {
			if _, err := tx.ExecContext(ctx, "DELETE FROM notification_deliveries WHERE id=?", j.ID); err != nil {
				return err
			}
			if held {
				_, err = tx.ExecContext(ctx, "UPDATE discord_notifications SET last_delivery_at=?,last_delivery_code=? WHERE singleton=1", stamp, deliveryUnconfirmed)
			}
			return err
		}
		j.Attempts++
		if _, err := tx.ExecContext(ctx, "UPDATE notification_deliveries SET runner_id=?,lease_until=?,attempts=? WHERE id=?", a.scheduler.runner, utcTimestamp(now.Add(deliveryLease)), j.Attempts, j.ID); err != nil {
			return err
		}
		job = &j
		return nil
	})
	return job, ran, err
}

// runDueDelivery sends at most one message. It reports whether there was one.
func (a *App) runDueDelivery(ctx context.Context) (bool, error) {
	job, ran, err := a.claimDelivery(ctx, time.Now())
	if err != nil || job == nil {
		return ran, err
	}
	var notice channelNotice
	result := deliveryResult{Code: deliveryRejected}
	if json.Unmarshal([]byte(job.Payload), &notice) == nil {
		username := ""
		if job.agent.Username != nil {
			username = *job.agent.Username
		}
		sendCtx, cancel := context.WithTimeout(ctx, deliveryTimeout)
		result = a.postDiscord(sendCtx, job.agent.WebhookID, job.agent.Token, discordMessage(notice, username, a.publicAddress(ctx)))
		cancel()
	}
	// Stopping mid-send leaves the message held; the next process drops it
	// as unconfirmed.
	if ctx.Err() != nil && result.Code != deliverySent {
		return true, nil
	}
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	return true, a.store.write(finishCtx, func(tx *sql.Tx) error {
		now := time.Now()
		stamp := utcTimestamp(now)
		var held bool
		if err := tx.QueryRowContext(finishCtx, "SELECT EXISTS(SELECT 1 FROM notification_deliveries WHERE id=? AND runner_id=?)", job.ID, a.scheduler.runner).Scan(&held); err != nil || !held {
			return err
		}
		if result.Retry && job.Attempts < deliveryMaxAttempts {
			wait := result.Wait
			if wait == 0 {
				wait = deliveryBackoff[min(job.Attempts, len(deliveryBackoff))-1]
			}
			if _, err := tx.ExecContext(finishCtx, "UPDATE notification_deliveries SET runner_id=NULL,lease_until=NULL,next_attempt_at=? WHERE id=?", utcTimestamp(now.Add(wait)), job.ID); err != nil {
				return err
			}
		} else if _, err := tx.ExecContext(finishCtx, "DELETE FROM notification_deliveries WHERE id=?", job.ID); err != nil {
			return err
		}
		_, err := tx.ExecContext(finishCtx, "UPDATE discord_notifications SET last_delivery_at=?,last_delivery_code=? WHERE singleton=1", stamp, result.Code)
		return err
	})
}

// notificationAgents serves GET /api/settings/notifications.
func (a *App) notificationAgents(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r, true)
	if !ok {
		return
	}
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	if err := notificationAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
		domainError(w, err)
		return
	}
	agent, err := readDiscordAgent(r.Context(), tx)
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"discord": agent.discordAgentView, "events": channelEvents, "public_address": a.publicAddress(r.Context()) != ""})
}

type discordAgentInput struct {
	Revision int64    `json:"revision"`
	Enabled  bool     `json:"enabled"`
	Webhook  string   `json:"webhook_url"` // empty keeps the saved webhook
	Username string   `json:"username"`
	Events   []string `json:"events"`
}

// validUsername follows Discord's rules for webhook names.
func validUsername(name string) bool {
	lower := strings.ToLower(name)
	return len([]rune(name)) <= 80 && !strings.Contains(lower, "discord") && !strings.Contains(lower, "clyde") && !strings.ContainsAny(name, "@#:`")
}

// saveDiscordAgent serves PUT /api/settings/notifications/discord.
func (a *App) saveDiscordAgent(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r, true)
	if !ok {
		return
	}
	var in discordAgentInput
	if !decodeStrictBody(w, r, &in) {
		return
	}
	in.Username = strings.TrimSpace(in.Username)
	id, token, valid := parseDiscordWebhook(in.Webhook)
	switch {
	case in.Revision < 1:
		fail(w, 400, "INVALID_AGENT", "Give the settings' revision")
		return
	case in.Webhook != "" && !valid:
		fail(w, 400, "INVALID_WEBHOOK", "Paste the webhook URL Discord shows under the channel's Integrations → Webhooks")
		return
	case !validUsername(in.Username):
		fail(w, 400, "INVALID_USERNAME", "Use a name of at most 80 characters without “discord”, “clyde”, @, #, : or `")
		return
	case in.Events == nil || len(in.Events) > len(channelEvents) || slices.ContainsFunc(in.Events, func(e string) bool { return !slices.Contains(channelEvents, e) }):
		fail(w, 400, "INVALID_EVENTS", "Choose notices from the list")
		return
	}
	events := slices.Clone(in.Events)
	slices.SortFunc(events, func(x, y string) int { return slices.Index(channelEvents, x) - slices.Index(channelEvents, y) })
	events = slices.Compact(events)
	missing := false
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := notificationAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
			return err
		}
		current, err := readDiscordAgent(r.Context(), tx)
		if err != nil {
			return err
		}
		if current.Revision != in.Revision {
			return ErrConflict
		}
		if !valid {
			id, token = current.WebhookID, current.Token
		}
		if in.Enabled && id == "" {
			missing = true
			return ErrConflict
		}
		encoded, _ := json.Marshal(events)
		var username any
		if in.Username != "" {
			username = in.Username
		}
		if _, err := tx.ExecContext(r.Context(), `UPDATE discord_notifications SET enabled=?,webhook_id=nullif(?,''),webhook_token=nullif(?,''),username=?,events=?,revision=revision+1,updated_at=? WHERE singleton=1 AND revision=?`,
			in.Enabled, id, token, username, string(encoded), utcTimestamp(time.Now()), in.Revision); err != nil {
			return err
		}
		return auditDetails(r.Context(), tx, actor.UUID, "settings.notifications.discord", map[string]any{"enabled": in.Enabled, "events": events, "webhook_changed": valid})
	})
	switch {
	case missing:
		fail(w, 400, "WEBHOOK_REQUIRED", "Add a webhook URL before turning Discord notifications on")
	case errors.Is(err, ErrConflict):
		fail(w, 409, "AGENT_CHANGED", "These settings changed since you opened them; reload and try again")
	case err != nil:
		domainError(w, err)
	default:
		respond(w, 200, map[string]any{"saved": true})
	}
}

// testGate allows one test message every few seconds across MUM.
var testGate struct {
	sync.Mutex
	last time.Time
}

// testDiscordAgent serves POST /api/settings/notifications/discord/test: a
// test message to the webhook given, or the saved one.
func (a *App) testDiscordAgent(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r, true)
	if !ok {
		return
	}
	var in struct {
		Webhook  string `json:"webhook_url"`
		Username string `json:"username"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	in.Username = strings.TrimSpace(in.Username)
	id, token, valid := parseDiscordWebhook(in.Webhook)
	if in.Webhook != "" && !valid {
		fail(w, 400, "INVALID_WEBHOOK", "Paste the webhook URL Discord shows under the channel's Integrations → Webhooks")
		return
	}
	if !validUsername(in.Username) {
		fail(w, 400, "INVALID_USERNAME", "Use a name of at most 80 characters without “discord”, “clyde”, @, #, : or `")
		return
	}
	// The session and administrator access are checked, and the saved
	// webhook read, before anything is sent.
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	err = notificationAuthority(r.Context(), tx, actor.UUID, bearer(r))
	var agent discordAgent
	if err == nil {
		agent, err = readDiscordAgent(r.Context(), tx)
	}
	tx.Rollback()
	if err != nil {
		domainError(w, err)
		return
	}
	if !valid {
		id, token = agent.WebhookID, agent.Token
	}
	if id == "" {
		fail(w, 400, "WEBHOOK_REQUIRED", "Add a webhook URL to send a test")
		return
	}
	testGate.Lock()
	if time.Since(testGate.last) < 5*time.Second {
		testGate.Unlock()
		w.Header().Set("Retry-After", "5")
		fail(w, 429, "TEST_RATE_LIMITED", "Wait a few seconds before sending another test")
		return
	}
	testGate.last = time.Now()
	testGate.Unlock()
	body := map[string]any{"embeds": []any{map[string]any{"title": "Test notification", "description": "MUM can post request notifications to this channel.", "color": 0x3b82f6}},
		"allowed_mentions": map[string]any{"parse": []string{}}}
	if in.Username != "" {
		body["username"] = in.Username
	}
	ctx, cancel := context.WithTimeout(r.Context(), deliveryTimeout)
	result := a.postDiscord(ctx, id, token, body)
	cancel()
	_ = a.store.write(context.WithoutCancel(r.Context()), func(tx *sql.Tx) error {
		return auditDetails(r.Context(), tx, actor.UUID, "settings.notifications.discord.test", map[string]any{"result": result.Code})
	})
	if result.Code != deliverySent {
		fail(w, 502, "DISCORD_"+result.Code, deliveryMessages[result.Code])
		return
	}
	respond(w, 200, map[string]any{"sent": true})
}

// deliveryMessages describe delivery codes for administrators.
var deliveryMessages = map[string]string{
	deliverySent:        "Sent",
	deliveryRateLimited: "Discord asked MUM to slow down",
	deliveryUnreachable: "Discord couldn't be reached",
	deliveryServerError: "Discord had a problem; MUM will try again",
	deliveryInvalid:     "Discord doesn't recognise this webhook; it may have been deleted",
	deliveryRejected:    "Discord refused the message",
	deliveryUnconfirmed: "The connection broke while sending, so MUM couldn't tell whether it arrived",
	deliveryQueueFull:   "Too many messages are waiting; new ones are skipped until Discord catches up",
}
