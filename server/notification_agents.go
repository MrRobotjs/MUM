package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Notification agents post events outside MUM. Each Discord agent posts to
// one channel through a channel webhook, for the triggers it has and the
// events its conditions let through. A message is written in full in the
// same transaction as its event and sent later by the requests worker, so a
// slow or unreachable Discord never holds the database. A message whose
// outcome is unknown (the connection broke after it was sent, or MUM stopped
// while sending) is not sent again, so the channel never gets it twice.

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

// publicAddressTx is MUM's public address read in a transaction, or "".
func publicAddressTx(ctx context.Context, q queryRower) string {
	var value string
	if err := q.QueryRowContext(ctx, "SELECT value FROM settings WHERE key='APP_BASE_URL'").Scan(&value); err != nil {
		return ""
	}
	return strings.TrimRight(value, "/")
}

// queueNotification queues the event for every agent that is on, has its
// trigger and whose conditions it passes. The message is written in full
// now, inside the event's own transaction; the worker only sends it.
func queueNotification(ctx context.Context, tx *sql.Tx, ev notificationEvent) error {
	trigger, ok := findTrigger(ev.Trigger)
	if !ok {
		return nil
	}
	agents, err := readNotificationAgents(ctx, tx)
	if err != nil {
		return err
	}
	now := time.Now()
	if ev.Values == nil {
		ev.Values = map[string]string{}
	}
	ev.Values["datetime"] = now.UTC().Format("2006-01-02 15:04 UTC")
	for _, agent := range agents {
		i := slices.IndexFunc(agent.Triggers, func(t agentTrigger) bool { return t.Trigger == ev.Trigger })
		if !agent.Enabled || i < 0 || !conditionsMatch(agent.Conditions, agent.MatchAll, ev) {
			continue
		}
		if trigger.Servers != "" && !agentHears(agent, ev) {
			continue
		}
		if agent.Queued >= deliveryQueueLimit {
			if _, err := tx.ExecContext(ctx, "UPDATE notification_agents SET last_delivery_code=? WHERE id=?", deliveryQueueFull, agent.ID); err != nil {
				return err
			}
			continue
		}
		body, err := json.Marshal(webhookMessage(agent, trigger, agent.Triggers[i], ev, now))
		if err != nil {
			return err
		}
		stamp := utcTimestamp(now)
		if _, err := tx.ExecContext(ctx, "INSERT INTO notification_deliveries(agent_id,trigger,body,next_attempt_at,created_at,issue_id) VALUES(?,?,?,?,?,nullif(?,0))", agent.ID, ev.Trigger, string(body), stamp, stamp, ev.IssueID); err != nil {
			return err
		}
	}
	return nil
}

// webhookMessage is the webhook message for an event. Mentions are switched
// off, so no text can ping anyone.
func webhookMessage(agent notificationAgent, trigger notificationTrigger, text agentTrigger, ev notificationEvent, at time.Time) map[string]any {
	title, message := trigger.Title, trigger.Message
	if text.Title != nil {
		title = *text.Title
	}
	if text.Message != nil {
		message = *text.Message
	}
	if ev.PrivateIssue {
		title, message = "Private issue {number}", "A private issue was reported."
	}
	embed := map[string]any{"title": renderNotificationText(title, ev.Values, 256), "description": renderNotificationText(message, ev.Values, 4096),
		"color": agent.Colour, "timestamp": at.UTC().Format(time.RFC3339)}
	if ev.URL != "" {
		embed["url"] = ev.URL
	}
	if ev.Thumbnail != "" {
		embed["thumbnail"] = map[string]any{"url": ev.Thumbnail}
	}
	body := map[string]any{"embeds": []any{embed}, "allowed_mentions": map[string]any{"parse": []string{}}}
	if agent.Username != nil {
		body["username"] = *agent.Username
	}
	if agent.AvatarURL != nil {
		body["avatar_url"] = *agent.AvatarURL
	}
	return body
}

// seasonNames turns "0,1,2" into "Specials, 1, 2".
func seasonNames(list string) string {
	var names []string
	for part := range strings.SplitSeq(list, ",") {
		if n, err := strconv.Atoi(part); err == nil {
			if n == 0 {
				names = append(names, "Specials")
			} else {
				names = append(names, strconv.Itoa(n))
			}
		}
	}
	return strings.Join(names, ", ")
}

// queueChannelNotice queues a request notice for the agents that post it.
func queueChannelNotice(ctx context.Context, tx *sql.Tx, request int64, kind string) error {
	var mediaType, title, poster, requester, requesterUUID, reason, seasons string
	var tmdbID int64
	var year *int64
	err := tx.QueryRowContext(ctx, `SELECT t.media_type,t.tmdb_id,t.title,t.year,coalesce(t.poster,''),coalesce(`+humanNameSQL("u")+`,'Someone'),coalesce(r.requested_by,''),coalesce(r.decline_reason,''),
	 coalesce((SELECT group_concat(season_number) FROM (SELECT season_number FROM media_request_seasons WHERE request_id=r.id ORDER BY season_number)),'')
	 FROM media_requests r JOIN request_titles t ON t.id=r.title_id LEFT JOIN user_accounts u ON u.uuid=r.requested_by WHERE r.id=?`, request).
		Scan(&mediaType, &tmdbID, &title, &year, &poster, &requester, &requesterUUID, &reason, &seasons)
	if err != nil {
		return err
	}
	full, yearText := title, ""
	if year != nil {
		yearText = strconv.FormatInt(*year, 10)
		full = title + " (" + yearText + ")"
	}
	ev := notificationEvent{Trigger: kind, Person: requesterUUID, MediaType: mediaType, Values: map[string]string{
		"full_title": full, "title": title, "year": yearText, "media_type": map[string]string{"movie": "Movie", "tv": "TV show"}[mediaType],
		"requester": requester, "reason": reason, "seasons": seasonNames(seasons),
	}}
	if public := publicAddressTx(ctx, tx); public != "" {
		ev.URL = public + "/discover/" + mediaType + "/" + strconv.FormatInt(tmdbID, 10)
		if kind == noticeRequestPending || kind == noticeRequestFailed {
			ev.URL = public + "/admin/requests"
		}
		ev.Values["link"] = ev.URL
	}
	ev.Thumbnail = posterThumbnail(poster)
	return queueNotification(ctx, tx, ev)
}

// posterThumbnail is the public image address of a stored poster, for channel
// messages; empty when there is none.
func posterThumbnail(poster string) string {
	if !validImageRef(poster) {
		return ""
	}
	source, rest, _ := strings.Cut(poster, "/")
	base := tmdbImages
	if source == "tvdb" {
		base = tvdbImages
	}
	return base + "/" + rest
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
func (a *App) postDiscord(ctx context.Context, id, token string, encoded []byte) deliveryResult {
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
	IssueID   sql.NullInt64
	ID        int64
	Agent     int64
	Body      string
	Attempts  int
	WebhookID string
	Token     string
}

// claimDelivery takes the next due message. A message left mid-send by a
// stopped worker is dropped as unconfirmed rather than sent again, and an
// agent's messages are dropped while it is off.
func (a *App) claimDelivery(ctx context.Context, now time.Time) (*deliveryJob, bool, error) {
	var job *deliveryJob
	ran := false
	err := a.store.write(ctx, func(tx *sql.Tx) error {
		stamp := utcTimestamp(now)
		var j deliveryJob
		var held, enabled bool
		var id, token sql.NullString
		err := tx.QueryRowContext(ctx, `SELECT d.id,d.agent_id,d.body,d.attempts,d.runner_id IS NOT NULL,a.enabled,a.webhook_id,a.webhook_token,d.issue_id
		 FROM notification_deliveries d JOIN notification_agents a ON a.id=d.agent_id
		 WHERE d.runner_id IS NULL AND d.next_attempt_at<=? OR d.runner_id IS NOT NULL AND d.lease_until<? ORDER BY d.next_attempt_at,d.id LIMIT 1`, stamp, stamp).
			Scan(&j.ID, &j.Agent, &j.Body, &j.Attempts, &held, &enabled, &id, &token, &j.IssueID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		ran = true
		j.WebhookID, j.Token = id.String, token.String
		if held || !enabled || j.WebhookID == "" {
			if _, err := tx.ExecContext(ctx, "DELETE FROM notification_deliveries WHERE id=?", j.ID); err != nil {
				return err
			}
			if held {
				_, err = tx.ExecContext(ctx, "UPDATE notification_agents SET last_delivery_at=?,last_delivery_code=? WHERE id=?", stamp, deliveryUnconfirmed, j.Agent)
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

func (a *App) sendNotificationDelivery(ctx context.Context, job *deliveryJob) (deliveryResult, error) {
	body := []byte(job.Body)
	if job.IssueID.Valid {
		a.issueWebhookMu.Lock()
		defer a.issueWebhookMu.Unlock()
		var visibility string
		switch err := a.store.reader.QueryRowContext(ctx, "SELECT visibility FROM media_issues WHERE id=?", job.IssueID.Int64).Scan(&visibility); {
		case errors.Is(err, sql.ErrNoRows):
			return deliveryResult{}, nil
		case err != nil:
			return deliveryResult{}, err
		}
		if visibility == "private" {
			url := routedIssueURL(ctx, a.store.reader, job.IssueID.Int64)
			ev := privateIssueNotification(url, job.IssueID.Int64)
			var err error
			body, err = json.Marshal(webhookMessage(notificationAgent{}, notificationTrigger{}, agentTrigger{}, ev, time.Now()))
			if err != nil {
				return deliveryResult{}, err
			}
		}
	}
	return a.postDiscord(ctx, job.WebhookID, job.Token, body), nil
}

// runDueDelivery sends at most one message. It reports whether there was one.
func (a *App) runDueDelivery(ctx context.Context) (bool, error) {
	job, ran, err := a.claimDelivery(ctx, time.Now())
	if err != nil || job == nil {
		return ran, err
	}
	sendCtx, cancel := context.WithTimeout(ctx, deliveryTimeout)
	result, err := a.sendNotificationDelivery(sendCtx, job)
	cancel()
	if err != nil {
		return true, err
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
		_, err := tx.ExecContext(finishCtx, "UPDATE notification_agents SET last_delivery_at=?,last_delivery_code=? WHERE id=?", utcTimestamp(now), result.Code, job.Agent)
		return err
	})
}

// notificationAgents serves GET /api/settings/notifications: the agents,
// the triggers they can post and the details conditions can test.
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
	agents, err := readNotificationAgents(r.Context(), tx)
	if err != nil {
		domainError(w, err)
		return
	}
	views := make([]notificationAgentView, len(agents))
	for i, agent := range agents {
		views[i] = agent.view()
	}
	servers, err := agentServerChoices(r.Context(), tx)
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"agents": views, "triggers": notificationTriggers, "condition_fields": conditionFields, "servers": servers,
		"public_address": publicAddressTx(r.Context(), tx) != ""})
}

// agentServer is a server an agent can be limited to, and whether it
// reports playback.
type agentServer struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	ServiceType string `json:"service_type"`
	Color       string `json:"color"` // the server's own colour, or empty for its service's
	Playback    bool   `json:"playback"`
}

func agentServerChoices(ctx context.Context, q agentReader) ([]agentServer, error) {
	rows, err := q.QueryContext(ctx, "SELECT id,coalesce(nullif(server_nickname,''),server_name,''),service_type,coalesce(color,'') FROM media_servers ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	servers := []agentServer{}
	for rows.Next() {
		var s agentServer
		if err := rows.Scan(&s.ID, &s.Name, &s.ServiceType, &s.Color); err != nil {
			return nil, err
		}
		s.Playback = activitySupported(s.ServiceType)
		servers = append(servers, s)
	}
	return servers, rows.Err()
}

type agentInput struct {
	Revision   int64            `json:"revision"` // ignored when adding
	Type       string           `json:"type"`
	Name       string           `json:"name"`
	Enabled    bool             `json:"enabled"`
	MatchAll   bool             `json:"match_all"`
	Webhook    string           `json:"webhook_url"` // empty keeps the saved webhook
	Username   string           `json:"username"`
	AvatarURL  string           `json:"avatar_url"`
	Colour     int              `json:"colour"`
	Triggers   []agentTrigger   `json:"triggers"`
	Conditions []agentCondition `json:"conditions"`
	// AllServers, or only Servers, for playback and server events.
	AllServers bool    `json:"all_servers"`
	Servers    []int64 `json:"servers"`
	// ServiceTypes are types whose every server it hears, as well as Servers.
	ServiceTypes []string `json:"service_types"`
	// WebhookFrom, when adding with no webhook URL, copies another agent's
	// saved webhook (Duplicate).
	WebhookFrom int64 `json:"webhook_from"`
}

// maxAgentServers bounds an agent's server list.
const maxAgentServers = 100

// validUsername follows Discord's rules for webhook names.
func validUsername(name string) bool {
	lower := strings.ToLower(name)
	return len([]rune(name)) <= 80 && !strings.Contains(lower, "discord") && !strings.Contains(lower, "clyde") && !strings.ContainsAny(name, "@#:`")
}

func validAvatar(raw string) bool {
	u, err := url.Parse(raw)
	return raw == "" || err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && len(raw) <= 2048
}

type inputProblem struct{ code, message string }

// checkAgentInput tidies an agent's form and says what's wrong with it, if
// anything. Text equal to the trigger's default is kept as the default.
func checkAgentInput(in *agentInput) (id, token string, problem *inputProblem) {
	in.Name, in.Username, in.AvatarURL = strings.TrimSpace(in.Name), strings.TrimSpace(in.Username), strings.TrimSpace(in.AvatarURL)
	id, token, valid := parseDiscordWebhook(in.Webhook)
	switch {
	case in.Type != "discord":
		return "", "", &inputProblem{"INVALID_AGENT", "Choose Discord"}
	case in.Name == "" || len([]rune(in.Name)) > 80:
		return "", "", &inputProblem{"INVALID_NAME", "Give the agent a name of at most 80 characters"}
	case in.Webhook != "" && !valid:
		return "", "", &inputProblem{"INVALID_WEBHOOK", "Paste the webhook URL Discord shows under the channel's Integrations → Webhooks"}
	case !validUsername(in.Username):
		return "", "", &inputProblem{"INVALID_USERNAME", "Use a name of at most 80 characters without “discord”, “clyde”, @, #, : or `"}
	case !validAvatar(in.AvatarURL):
		return "", "", &inputProblem{"INVALID_AVATAR", "Use an https:// address for the avatar"}
	case in.Colour < 0 || in.Colour > 0xffffff:
		return "", "", &inputProblem{"INVALID_COLOUR", "Choose a colour such as #3B82F6"}
	case in.Triggers == nil || len(in.Triggers) > len(notificationTriggers):
		return "", "", &inputProblem{"INVALID_TRIGGERS", "Choose triggers from the list"}
	case in.Conditions == nil || validateConditions(in.Conditions) != nil:
		return "", "", &inputProblem{"INVALID_CONDITIONS", "Check the conditions: each needs a detail, an operator and a value from the list"}
	case !in.AllServers && len(in.Servers) == 0 && len(in.ServiceTypes) == 0, len(in.Servers) > maxAgentServers, len(in.ServiceTypes) > maxAgentServers,
		len(in.ServiceTypes) != len(slices.Compact(slices.Sorted(slices.Values(in.ServiceTypes)))), slices.ContainsFunc(in.ServiceTypes, func(kind string) bool { return moduleRules(kind) == nil }), slices.ContainsFunc(in.Servers, func(id int64) bool { return id < 1 }),
		len(in.Servers) != len(slices.Compact(slices.Sorted(slices.Values(in.Servers)))):
		return "", "", &inputProblem{"INVALID_SERVERS", "Choose All servers, a server type or at least one server"}
	}
	if in.AllServers {
		in.Servers, in.ServiceTypes = nil, nil
	}
	seen := map[string]bool{}
	for i, t := range in.Triggers {
		trigger, ok := findTrigger(t.Trigger)
		if !ok || seen[t.Trigger] {
			return "", "", &inputProblem{"INVALID_TRIGGERS", "Choose triggers from the list"}
		}
		seen[t.Trigger] = true
		for _, part := range []struct {
			text  **string
			def   string
			limit int
		}{{&in.Triggers[i].Title, trigger.Title, 256}, {&in.Triggers[i].Message, trigger.Message, 4096}} {
			if *part.text == nil {
				continue
			}
			if **part.text == part.def {
				*part.text = nil
				continue
			}
			if len([]rune(**part.text)) > part.limit {
				return "", "", &inputProblem{"INVALID_TEXT", trigger.Label + ": the text is too long"}
			}
			if bad := templatePlaceholderErrors(t.Trigger, **part.text); len(bad) > 0 {
				return "", "", &inputProblem{"INVALID_TEXT", trigger.Label + ": {" + strings.Join(bad, "}, {") + "} isn't a placeholder this trigger has"}
			}
		}
	}
	return id, token, nil
}

// writeAgentRules replaces an agent's triggers, conditions and servers.
func writeAgentRules(ctx context.Context, tx *sql.Tx, agent int64, in agentInput) error {
	for _, table := range []string{"notification_agent_triggers", "notification_agent_conditions", "notification_agent_servers", "notification_agent_types"} {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE agent_id=?", agent); err != nil {
			return err
		}
	}
	for _, t := range in.Triggers {
		if _, err := tx.ExecContext(ctx, "INSERT INTO notification_agent_triggers(agent_id,trigger,title,message) VALUES(?,?,?,?)", agent, t.Trigger, t.Title, t.Message); err != nil {
			return err
		}
	}
	for i, c := range in.Conditions {
		if _, err := tx.ExecContext(ctx, "INSERT INTO notification_agent_conditions(agent_id,position,field,operator,value) VALUES(?,?,?,?,?)", agent, i, c.Field, c.Operator, c.Value); err != nil {
			return err
		}
	}
	for _, server := range in.Servers {
		if _, err := tx.ExecContext(ctx, "INSERT INTO notification_agent_servers(agent_id,server_id) SELECT ?,id FROM media_servers WHERE id=?", agent, server); err != nil {
			return err
		}
	}
	var saved int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM notification_agent_servers WHERE agent_id=?", agent).Scan(&saved); err != nil {
		return err
	}
	if saved != len(in.Servers) {
		return errUnknownServer
	}
	for _, kind := range in.ServiceTypes {
		if _, err := tx.ExecContext(ctx, "INSERT INTO notification_agent_types(agent_id,service_type) VALUES(?,?)", agent, kind); err != nil {
			return err
		}
	}
	// A server whose whole type is chosen needn't be listed as well.
	_, err := tx.ExecContext(ctx, `DELETE FROM notification_agent_servers WHERE agent_id=? AND server_id IN
	 (SELECT s.id FROM media_servers s JOIN notification_agent_types t ON t.service_type=s.service_type WHERE t.agent_id=?)`, agent, agent)
	return err
}

// agentHears says whether an agent takes a playback or server event: from
// every server, every server of its chosen types, or the servers it lists.
func agentHears(agent notificationAgent, ev notificationEvent) bool {
	return agent.AllServers || slices.Contains(agent.ServiceTypes, ev.ServiceType) || slices.Contains(agent.Servers, ev.ServerID)
}

var errUnknownServer = errors.New("unknown server")

func agentAudit(in agentInput, webhookChanged bool) map[string]any {
	triggers := make([]string, len(in.Triggers))
	for i, t := range in.Triggers {
		triggers[i] = t.Trigger
	}
	return map[string]any{"name": in.Name, "enabled": in.Enabled, "triggers": triggers, "conditions": len(in.Conditions), "all_servers": in.AllServers, "service_types": in.ServiceTypes, "servers": in.Servers, "webhook_changed": webhookChanged}
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// saveNotificationAgent serves POST /api/settings/notifications/agents (add)
// and PUT /api/settings/notifications/agents/{id} (replace, revision-guarded).
func (a *App) saveNotificationAgent(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r, true)
	if !ok {
		return
	}
	adding := r.Method == http.MethodPost
	var agentID int64
	if !adding {
		var err error
		if agentID, err = strconv.ParseInt(r.PathValue("id"), 10, 64); err != nil || agentID < 1 {
			fail(w, 404, "AGENT_NOT_FOUND", "That notification agent doesn't exist")
			return
		}
	}
	var in agentInput
	if !decodeStrictBody(w, r, &in) {
		return
	}
	id, token, problem := checkAgentInput(&in)
	if problem == nil && !adding && in.Revision < 1 {
		problem = &inputProblem{"INVALID_AGENT", "Give the agent's revision"}
	}
	if problem != nil {
		fail(w, 400, problem.code, problem.message)
		return
	}
	webhookChanged := id != ""
	missing, sourceGone := false, false
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := notificationAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
			return err
		}
		now := utcTimestamp(time.Now())
		if adding {
			if id == "" && in.WebhookFrom > 0 {
				source, err := readNotificationAgent(r.Context(), tx, in.WebhookFrom)
				if errors.Is(err, sql.ErrNoRows) {
					sourceGone = true
					return ErrConflict
				} else if err != nil {
					return err
				}
				id, token = source.WebhookID, source.Token
			}
			if in.Enabled && id == "" {
				missing = true
				return ErrConflict
			}
			result, err := tx.ExecContext(r.Context(), `INSERT INTO notification_agents(type,name,enabled,match_all,all_servers,webhook_id,webhook_token,username,avatar_url,colour,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
				in.Type, in.Name, in.Enabled, in.MatchAll, in.AllServers, nullIfEmpty(id), nullIfEmpty(token), nullIfEmpty(in.Username), nullIfEmpty(in.AvatarURL), in.Colour, now, now)
			if err != nil {
				return err
			}
			if agentID, err = result.LastInsertId(); err != nil {
				return err
			}
		} else {
			current, err := readNotificationAgent(r.Context(), tx, agentID)
			if err != nil {
				return err
			}
			if current.Revision != in.Revision {
				return ErrConflict
			}
			if id == "" {
				id, token = current.WebhookID, current.Token
			}
			if in.Enabled && id == "" {
				missing = true
				return ErrConflict
			}
			if _, err := tx.ExecContext(r.Context(), `UPDATE notification_agents SET name=?,enabled=?,match_all=?,all_servers=?,webhook_id=?,webhook_token=?,username=?,avatar_url=?,colour=?,revision=revision+1,updated_at=? WHERE id=? AND revision=?`,
				in.Name, in.Enabled, in.MatchAll, in.AllServers, nullIfEmpty(id), nullIfEmpty(token), nullIfEmpty(in.Username), nullIfEmpty(in.AvatarURL), in.Colour, now, agentID, in.Revision); err != nil {
				return err
			}
		}
		if err := writeAgentRules(r.Context(), tx, agentID, in); err != nil {
			return err
		}
		action := "settings.notifications.agent.update"
		if adding {
			action = "settings.notifications.agent.add"
		}
		return auditDetails(r.Context(), tx, actor.UUID, action, agentAudit(in, webhookChanged))
	})
	switch {
	case missing:
		fail(w, 400, "WEBHOOK_REQUIRED", "Add a webhook URL before turning the agent on")
	case sourceGone:
		fail(w, 400, "INVALID_WEBHOOK", "The agent this was copied from no longer exists; paste a webhook URL")
	case errors.Is(err, errUnknownServer):
		fail(w, 400, "INVALID_SERVERS", "A chosen server no longer exists; choose again")
	case errors.Is(err, sql.ErrNoRows):
		fail(w, 404, "AGENT_NOT_FOUND", "That notification agent doesn't exist")
	case errors.Is(err, ErrConflict):
		fail(w, 409, "AGENT_CHANGED", "This agent changed since you opened it; reload and try again")
	case err != nil:
		domainError(w, err)
	case adding:
		respond(w, 201, map[string]any{"id": agentID})
	default:
		respond(w, 200, map[string]any{"saved": true})
	}
}

// changeNotificationAgent serves PUT .../agents/{id}/enabled (switch on or
// off) and DELETE .../agents/{id}?revision= (remove with its waiting
// messages).
func (a *App) changeNotificationAgent(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r, true)
	if !ok {
		return
	}
	agentID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || agentID < 1 {
		fail(w, 404, "AGENT_NOT_FOUND", "That notification agent doesn't exist")
		return
	}
	deleting := r.Method == http.MethodDelete
	var in struct {
		Revision int64 `json:"revision"`
		Enabled  bool  `json:"enabled"`
	}
	if deleting {
		in.Revision, _ = strconv.ParseInt(r.URL.Query().Get("revision"), 10, 64)
	} else if !decodeStrictBody(w, r, &in) {
		return
	}
	if in.Revision < 1 {
		fail(w, 400, "INVALID_AGENT", "Give the agent's revision")
		return
	}
	missing := false
	err = a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := notificationAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
			return err
		}
		current, err := readNotificationAgent(r.Context(), tx, agentID)
		if err != nil {
			return err
		}
		if current.Revision != in.Revision {
			return ErrConflict
		}
		details := map[string]any{"name": current.Name}
		action := "settings.notifications.agent.delete"
		if deleting {
			_, err = tx.ExecContext(r.Context(), "DELETE FROM notification_agents WHERE id=?", agentID)
		} else {
			if in.Enabled && current.WebhookID == "" {
				missing = true
				return ErrConflict
			}
			action, details["enabled"] = "settings.notifications.agent.enabled", in.Enabled
			_, err = tx.ExecContext(r.Context(), "UPDATE notification_agents SET enabled=?,revision=revision+1,updated_at=? WHERE id=?", in.Enabled, utcTimestamp(time.Now()), agentID)
		}
		if err != nil {
			return err
		}
		return auditDetails(r.Context(), tx, actor.UUID, action, details)
	})
	switch {
	case missing:
		fail(w, 400, "WEBHOOK_REQUIRED", "Add a webhook URL before turning the agent on")
	case errors.Is(err, sql.ErrNoRows):
		fail(w, 404, "AGENT_NOT_FOUND", "That notification agent doesn't exist")
	case errors.Is(err, ErrConflict):
		fail(w, 409, "AGENT_CHANGED", "This agent changed since you opened it; reload and try again")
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

// sampleValues fill a test message's placeholders.
var sampleValues = map[string]string{
	"user": "Sample User", "server": "Sample Server", "full_title": "Big Buck Bunny (2008)", "title": "Big Buck Bunny", "show": "", "media_type": "Movie",
	"library": "Movies", "player": "Living Room TV", "platform": "Android", "play_method": "Direct play", "quality": "1080p", "year": "2008",
	"requester": "Sample User", "reason": "", "seasons": "", "link": "", "invitation": "Friends", "servers": "Sample Server",
	"subject": "No sound", "reporter": "Sample User", "problem": "Audio · The Matrix (1999)", "message": "No sound after the first scene", "number": "#1",
}

// testNotificationAgent serves POST /api/settings/notifications/agents/test:
// one sample message for a trigger, with the form's text and look, to the
// webhook typed in or the saved agent's.
func (a *App) testNotificationAgent(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r, true)
	if !ok {
		return
	}
	var in struct {
		AgentID   int64  `json:"agent_id"`
		Webhook   string `json:"webhook_url"`
		Username  string `json:"username"`
		AvatarURL string `json:"avatar_url"`
		Colour    int    `json:"colour"`
		Trigger   string `json:"trigger"`
		Title     string `json:"title"`
		Message   string `json:"message"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	form := agentInput{Type: "discord", Name: "Test", AllServers: true, Webhook: in.Webhook, Username: in.Username, AvatarURL: in.AvatarURL, Colour: in.Colour,
		Triggers: []agentTrigger{{Trigger: in.Trigger}}, Conditions: []agentCondition{}}
	if in.Title != "" {
		form.Triggers[0].Title = &in.Title
	}
	if in.Message != "" {
		form.Triggers[0].Message = &in.Message
	}
	id, token, problem := checkAgentInput(&form)
	if problem != nil {
		fail(w, 400, problem.code, problem.message)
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
	if err == nil && id == "" && in.AgentID > 0 {
		var saved notificationAgent
		if saved, err = readNotificationAgent(r.Context(), tx, in.AgentID); err == nil {
			id, token = saved.WebhookID, saved.Token
		} else if errors.Is(err, sql.ErrNoRows) {
			err = nil
		}
	}
	tx.Rollback()
	if err != nil {
		domainError(w, err)
		return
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
	trigger, _ := findTrigger(in.Trigger)
	agent := notificationAgent{Colour: form.Colour}
	if form.Username != "" {
		agent.Username = &form.Username
	}
	if form.AvatarURL != "" {
		agent.AvatarURL = &form.AvatarURL
	}
	values := maps.Clone(sampleValues)
	values["datetime"] = time.Now().UTC().Format("2006-01-02 15:04 UTC")
	encoded, _ := json.Marshal(webhookMessage(agent, trigger, form.Triggers[0], notificationEvent{Trigger: in.Trigger, Values: values}, time.Now()))
	ctx, cancel := context.WithTimeout(r.Context(), deliveryTimeout)
	result := a.postDiscord(ctx, id, token, encoded)
	cancel()
	_ = a.store.write(context.WithoutCancel(r.Context()), func(tx *sql.Tx) error {
		return auditDetails(r.Context(), tx, actor.UUID, "settings.notifications.agent.test", map[string]any{"trigger": in.Trigger, "result": result.Code})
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
