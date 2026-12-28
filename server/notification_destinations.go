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

// Notification destinations post events outside MUM. Each Discord destination posts to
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

// Delivery outcomes recorded on the destination; fixed codes, never Discord's text.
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

// queueNotification queues the event for every destination that is on, has its
// trigger and whose conditions it passes. The message is written in full
// now, inside the event's own transaction; the worker only adds a poster or
// summary that has to come from TMDB, and sends it.
func queueNotification(ctx context.Context, tx *sql.Tx, ev notificationEvent) error {
	trigger, ok := findTrigger(ev.Trigger)
	if !ok {
		return nil
	}
	destinations, err := readNotificationDestinations(ctx, tx)
	if err != nil {
		return err
	}
	now := time.Now()
	if ev.Values == nil {
		ev.Values = map[string]string{}
	}
	ev.Values["datetime"] = now.UTC().Format("2006-01-02 15:04 UTC")
	for _, destination := range destinations {
		i := slices.IndexFunc(destination.Triggers, func(t destinationTrigger) bool { return t.Trigger == ev.Trigger })
		if !destination.Enabled || i < 0 || !conditionsMatch(destination.Conditions, destination.MatchAll, ev) {
			continue
		}
		if trigger.Servers != "" && !destinationHears(destination, ev) {
			continue
		}
		if destination.Queued >= deliveryQueueLimit {
			if _, err := tx.ExecContext(ctx, "UPDATE notification_destinations SET last_delivery_code=? WHERE id=?", deliveryQueueFull, destination.ID); err != nil {
				return err
			}
			continue
		}
		body, err := json.Marshal(webhookMessage(destination, trigger, destination.Triggers[i], ev, now))
		if err != nil {
			return err
		}
		var lookup any
		if look := destination.missingFrom(ev.Card); look != nil {
			encoded, err := json.Marshal(look)
			if err != nil {
				return err
			}
			lookup = string(encoded)
		}
		stamp := utcTimestamp(now)
		if _, err := tx.ExecContext(ctx, "INSERT INTO notification_deliveries(destination_id,trigger,body,next_attempt_at,created_at,issue_id,card_lookup) VALUES(?,?,?,?,?,nullif(?,0),?)", destination.ID, ev.Trigger, string(body), stamp, stamp, ev.IssueID, lookup); err != nil {
			return err
		}
	}
	return nil
}

// webhookMessage is the webhook message for an event. Mentions are switched
// off, so no text can ping anyone.
func webhookMessage(destination notificationDestination, trigger notificationTrigger, text destinationTrigger, ev notificationEvent, at time.Time) map[string]any {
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
	embed := map[string]any{"title": renderNotificationText(title, ev.Values, 256), "description": renderNotificationText(message, ev.Values, discordTextLimit),
		"color": destination.Colour, "timestamp": at.UTC().Format(time.RFC3339)}
	addCard(embed, destination.infoCardSettings, ev)
	body := map[string]any{"embeds": []any{embed}, "allowed_mentions": map[string]any{"parse": []string{}}}
	if destination.Username != nil {
		body["username"] = *destination.Username
	}
	if destination.AvatarURL != nil {
		body["avatar_url"] = *destination.AvatarURL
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

// queueChannelNotice queues a request notice for the destinations that post it.
func queueChannelNotice(ctx context.Context, tx *sql.Tx, request int64, kind string) error {
	var mediaType, album, artist, title, poster, requester, requesterUUID, reason, seasons string
	var tmdbID int64
	var year *int64
	err := tx.QueryRowContext(ctx, `SELECT t.media_type,coalesce(t.tmdb_id,0),coalesce(t.album_id,''),coalesce(t.artist,''),t.title,t.year,coalesce(t.poster,''),coalesce(`+humanNameSQL("u")+`,'Someone'),coalesce(r.requested_by,''),coalesce(r.decline_reason,''),
	 coalesce((SELECT group_concat(season_number) FROM (SELECT season_number FROM media_request_seasons WHERE request_id=r.id ORDER BY season_number)),'')
	 FROM media_requests r JOIN request_titles t ON t.id=r.title_id LEFT JOIN user_accounts u ON u.uuid=r.requested_by WHERE r.id=?`, request).
		Scan(&mediaType, &tmdbID, &album, &artist, &title, &year, &poster, &requester, &requesterUUID, &reason, &seasons)
	if err != nil {
		return err
	}
	full, yearText := channelTitle(title, artist, year)
	ev := notificationEvent{Trigger: kind, Person: requesterUUID, MediaType: mediaType, Values: map[string]string{
		"full_title": full, "title": title, "year": yearText, "media_type": mediaTypeLabels[mediaType],
		"requester": requester, "reason": reason, "seasons": seasonNames(seasons),
	}}
	ev.Card = channelCard(titleRef{MediaType: mediaType, TMDBID: tmdbID, AlbumID: album}, poster)
	return queueNotification(ctx, tx, ev)
}

// channelTitle names a title in a channel message, as The Matrix (1999) or
// Frank Ocean – Blonde (2016), and gives its year as text.
func channelTitle(title, artist string, year *int64) (full, yearText string) {
	full = title
	if artist != "" {
		full = artist + " – " + title
	}
	if year != nil {
		yearText = strconv.FormatInt(*year, 10)
		full += " (" + yearText + ")"
	}
	return full, yearText
}

// channelCard is the card of a requested or reported title.
func channelCard(title titleRef, poster string) titleCard {
	card := titleCard{MediaType: title.MediaType, TMDB: title.TMDBID, Poster: publicPoster(poster)}
	if title.AlbumID != "" {
		card.Album = "release-group/" + title.AlbumID
	}
	return card
}

// publicPoster is the public image address of a stored poster, for channel
// messages; empty when there is none, or for an album's cover, whose address
// comes from its MusicBrainz ID.
func publicPoster(poster string) string {
	if !validImageRef(poster) {
		return ""
	}
	source, rest, _ := strings.Cut(poster, "/")
	switch source {
	case "covers":
		return ""
	case "tvdb":
		return tvdbImages + "/" + rest
	}
	return tmdbImages + "/" + rest
}

// deliveryResult is how a send went: sent, try again after Wait, or given up
// with Code.
type deliveryResult struct {
	Code  string
	Retry bool
	Wait  time.Duration
}

// retryAfter reads how many seconds a service asks MUM to wait: between a
// second and an hour, or a minute when it doesn't say.
func retryAfter(header string) time.Duration {
	seconds, err := strconv.ParseFloat(header, 64)
	if err != nil || !(seconds > 0) {
		return time.Minute
	}
	return max(time.Duration(min(seconds, 3600)*float64(time.Second)), time.Second)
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
		return deliveryResult{Code: deliveryRateLimited, Retry: true, Wait: retryAfter(response.Header.Get("Retry-After"))}
	case status >= 500:
		return deliveryResult{Code: deliveryServerError, Retry: true}
	case status == 401 || status == 403 || status == 404:
		return deliveryResult{Code: deliveryInvalid}
	}
	return deliveryResult{Code: deliveryRejected}
}

type deliveryJob struct {
	IssueID     sql.NullInt64
	ID          int64
	Destination int64
	Body        string
	Attempts    int
	WebhookID   string
	Token       string
	CardLookup  string
}

// claimDelivery takes the next due message. A message left mid-send by a
// stopped worker is dropped as unconfirmed rather than sent again, and an
// destination's messages are dropped while it is off.
func (a *App) claimDelivery(ctx context.Context, now time.Time) (*deliveryJob, bool, error) {
	var job *deliveryJob
	ran := false
	err := a.store.write(ctx, func(tx *sql.Tx) error {
		stamp := utcTimestamp(now)
		var j deliveryJob
		var held, enabled bool
		var id, token sql.NullString
		err := tx.QueryRowContext(ctx, `SELECT d.id,d.destination_id,d.body,d.attempts,d.runner_id IS NOT NULL,a.enabled,a.webhook_id,a.webhook_token,d.issue_id,coalesce(d.card_lookup,'')
		 FROM notification_deliveries d JOIN notification_destinations a ON a.id=d.destination_id
		 WHERE d.runner_id IS NULL AND d.next_attempt_at<=? OR d.runner_id IS NOT NULL AND d.lease_until<? ORDER BY d.next_attempt_at,d.id LIMIT 1`, stamp, stamp).
			Scan(&j.ID, &j.Destination, &j.Body, &j.Attempts, &held, &enabled, &id, &token, &j.IssueID, &j.CardLookup)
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
				_, err = tx.ExecContext(ctx, "UPDATE notification_destinations SET last_delivery_at=?,last_delivery_code=? WHERE id=?", stamp, deliveryUnconfirmed, j.Destination)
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
	body := a.filledDelivery(ctx, job.Body, job.CardLookup)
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
			ev := privateIssueNotification(job.IssueID.Int64)
			var err error
			body, err = json.Marshal(webhookMessage(notificationDestination{}, notificationTrigger{}, destinationTrigger{}, ev, time.Now()))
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
		_, err := tx.ExecContext(finishCtx, "UPDATE notification_destinations SET last_delivery_at=?,last_delivery_code=? WHERE id=?", utcTimestamp(now), result.Code, job.Destination)
		return err
	})
}

// notificationDestinations serves GET /api/settings/destinations: the destinations,
// the triggers they can post and the details conditions can test.
func (a *App) notificationDestinations(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "integrations_destinations")
	if !ok {
		return
	}
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	if err := sessionPermission(r.Context(), tx, actor.UUID, bearer(r), "integrations_destinations"); err != nil {
		domainError(w, err)
		return
	}
	destinations, err := readNotificationDestinations(r.Context(), tx)
	if err != nil {
		domainError(w, err)
		return
	}
	views := make([]notificationDestinationView, len(destinations))
	for i, destination := range destinations {
		views[i] = destination.view()
	}
	servers, err := destinationServerChoices(r.Context(), tx)
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"destinations": views, "triggers": notificationTriggers, "parameters": notificationParameters, "condition_fields": conditionFields, "servers": servers})
}

// destinationServer is a server an destination can be limited to, and whether it
// reports playback.
type destinationServer struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	ServiceType string `json:"service_type"`
	Color       string `json:"color"` // the server's own colour, or empty for its service's
	Playback    bool   `json:"playback"`
}

func destinationServerChoices(ctx context.Context, q destinationReader) ([]destinationServer, error) {
	rows, err := q.QueryContext(ctx, "SELECT id,coalesce(nullif(server_nickname,''),server_name,''),service_type,coalesce(color,'') FROM media_servers ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	servers := []destinationServer{}
	for rows.Next() {
		var s destinationServer
		if err := rows.Scan(&s.ID, &s.Name, &s.ServiceType, &s.Color); err != nil {
			return nil, err
		}
		s.Playback = activitySupported(s.ServiceType)
		servers = append(servers, s)
	}
	return servers, rows.Err()
}

type destinationInput struct {
	Revision  int64  `json:"revision"` // ignored when adding
	Type      string `json:"type"`
	Name      string `json:"name"`
	Enabled   bool   `json:"enabled"`
	MatchAll  bool   `json:"match_all"`
	Webhook   string `json:"webhook_url"` // empty keeps the saved webhook
	Username  string `json:"username"`
	AvatarURL string `json:"avatar_url"`
	Colour    int    `json:"colour"`
	infoCardSettings
	Triggers []destinationTrigger `json:"triggers"`
	// SavedTexts is text for triggers that are off, kept until they are on.
	SavedTexts []destinationTrigger   `json:"saved_texts"`
	Conditions []destinationCondition `json:"conditions"`
	// AllServers, or only Servers, for playback and server events.
	AllServers bool    `json:"all_servers"`
	Servers    []int64 `json:"servers"`
	// ServiceTypes are types whose every server it hears, as well as Servers.
	ServiceTypes []string `json:"service_types"`
	// WebhookFrom, when adding with no webhook URL, copies another destination's
	// saved webhook (Duplicate).
	WebhookFrom int64 `json:"webhook_from"`
}

// maxDestinationServers bounds an destination's server list.
const maxDestinationServers = 100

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

// checkDestinationInput tidies an destination's form and says what's wrong with it, if
// anything. Text equal to the trigger's default is kept as the default.
func checkDestinationInput(in *destinationInput) (id, token string, problem *inputProblem) {
	in.Name, in.Username, in.AvatarURL = strings.TrimSpace(in.Name), strings.TrimSpace(in.Username), strings.TrimSpace(in.AvatarURL)
	id, token, valid := parseDiscordWebhook(in.Webhook)
	switch {
	case in.Type != "discord":
		return "", "", &inputProblem{"INVALID_DESTINATION", "Choose Discord"}
	case in.Name == "" || len([]rune(in.Name)) > 80:
		return "", "", &inputProblem{"INVALID_NAME", "Give the destination a name of at most 80 characters"}
	case in.Webhook != "" && !valid:
		return "", "", &inputProblem{"INVALID_WEBHOOK", "Paste the webhook URL Discord shows under the channel's Integrations → Webhooks"}
	case !validUsername(in.Username):
		return "", "", &inputProblem{"INVALID_USERNAME", "Use a name of at most 80 characters without “discord”, “clyde”, @, #, : or `"}
	case !validAvatar(in.AvatarURL):
		return "", "", &inputProblem{"INVALID_AVATAR", "Use an https:// address for the avatar"}
	case in.Colour < 0 || in.Colour > 0xffffff:
		return "", "", &inputProblem{"INVALID_COLOUR", "Choose a colour such as #3B82F6"}
	case !in.infoCardSettings.valid():
		return "", "", &inputProblem{"INVALID_INFO_CARD", "Choose a poster size and a title link from the lists"}
	case in.Triggers == nil || len(in.Triggers) > len(notificationTriggers):
		return "", "", &inputProblem{"INVALID_TRIGGERS", "Choose triggers from the list"}
	case in.Conditions == nil || validateConditions(in.Conditions) != nil:
		return "", "", &inputProblem{"INVALID_CONDITIONS", "Check the conditions: each needs a detail, an operator and a value from the list"}
	case !in.AllServers && len(in.Servers) == 0 && len(in.ServiceTypes) == 0, len(in.Servers) > maxDestinationServers, len(in.ServiceTypes) > maxDestinationServers,
		len(in.ServiceTypes) != len(slices.Compact(slices.Sorted(slices.Values(in.ServiceTypes)))), slices.ContainsFunc(in.ServiceTypes, func(kind string) bool { return moduleRules(kind) == nil }), slices.ContainsFunc(in.Servers, func(id int64) bool { return id < 1 }),
		len(in.Servers) != len(slices.Compact(slices.Sorted(slices.Values(in.Servers)))):
		return "", "", &inputProblem{"INVALID_SERVERS", "Choose All servers, a server type or at least one server"}
	}
	if in.AllServers {
		in.Servers, in.ServiceTypes = nil, nil
	}
	seen := map[string]bool{}
	for _, list := range [][]destinationTrigger{in.Triggers, in.SavedTexts} {
		for i := range list {
			if seen[list[i].Trigger] {
				return "", "", &inputProblem{"INVALID_TRIGGERS", "Choose triggers from the list"}
			}
			seen[list[i].Trigger] = true
			if problem := checkTriggerText(&list[i]); problem != nil {
				return "", "", problem
			}
		}
	}
	in.SavedTexts = slices.DeleteFunc(in.SavedTexts, func(t destinationTrigger) bool { return t.Title == nil && t.Message == nil })
	return id, token, nil
}

// checkTriggerText checks one trigger's title and message, turning text equal
// to the default into nil.
func checkTriggerText(t *destinationTrigger) *inputProblem {
	trigger, ok := findTrigger(t.Trigger)
	if !ok {
		return &inputProblem{"INVALID_TRIGGERS", "Choose triggers from the list"}
	}
	for _, part := range []struct {
		text  **string
		def   string
		limit int
	}{{&t.Title, trigger.Title, 256}, {&t.Message, trigger.Message, 4096}} {
		if *part.text == nil {
			continue
		}
		if **part.text == part.def {
			*part.text = nil
			continue
		}
		if len([]rune(**part.text)) > part.limit {
			return &inputProblem{"INVALID_TEXT", trigger.Label + ": the text is too long"}
		}
		if bad := templateParameterErrors(t.Trigger, **part.text); len(bad) > 0 {
			return &inputProblem{"INVALID_TEXT", trigger.Label + ": {" + strings.Join(bad, "}, {") + "} isn't a parameter this trigger has"}
		}
	}
	return nil
}

// writeDestinationRules replaces an destination's triggers, conditions and servers.
func writeDestinationRules(ctx context.Context, tx *sql.Tx, destination int64, in destinationInput) error {
	for _, table := range []string{"notification_destination_triggers", "notification_destination_conditions", "notification_destination_servers", "notification_destination_types"} {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE destination_id=?", destination); err != nil {
			return err
		}
	}
	// A list's place here, 0 or 1, says whether its triggers are on.
	for enabled, list := range [][]destinationTrigger{in.SavedTexts, in.Triggers} {
		for _, t := range list {
			if _, err := tx.ExecContext(ctx, "INSERT INTO notification_destination_triggers(destination_id,trigger,title,message,enabled) VALUES(?,?,?,?,?)", destination, t.Trigger, t.Title, t.Message, enabled); err != nil {
				return err
			}
		}
	}
	for i, c := range in.Conditions {
		if _, err := tx.ExecContext(ctx, "INSERT INTO notification_destination_conditions(destination_id,position,field,operator,value) VALUES(?,?,?,?,?)", destination, i, c.Field, c.Operator, c.Value); err != nil {
			return err
		}
	}
	for _, server := range in.Servers {
		if _, err := tx.ExecContext(ctx, "INSERT INTO notification_destination_servers(destination_id,server_id) SELECT ?,id FROM media_servers WHERE id=?", destination, server); err != nil {
			return err
		}
	}
	var saved int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM notification_destination_servers WHERE destination_id=?", destination).Scan(&saved); err != nil {
		return err
	}
	if saved != len(in.Servers) {
		return errUnknownServer
	}
	for _, kind := range in.ServiceTypes {
		if _, err := tx.ExecContext(ctx, "INSERT INTO notification_destination_types(destination_id,service_type) VALUES(?,?)", destination, kind); err != nil {
			return err
		}
	}
	// A server whose whole type is chosen needn't be listed as well.
	_, err := tx.ExecContext(ctx, `DELETE FROM notification_destination_servers WHERE destination_id=? AND server_id IN
	 (SELECT s.id FROM media_servers s JOIN notification_destination_types t ON t.service_type=s.service_type WHERE t.destination_id=?)`, destination, destination)
	return err
}

// destinationHears says whether an destination takes a playback or server event: from
// every server, every server of its chosen types, or the servers it lists.
func destinationHears(destination notificationDestination, ev notificationEvent) bool {
	return destination.AllServers || slices.Contains(destination.ServiceTypes, ev.ServiceType) || slices.Contains(destination.Servers, ev.ServerID)
}

var errUnknownServer = errors.New("unknown server")

func destinationAudit(in destinationInput, webhookChanged bool) map[string]any {
	triggers := make([]string, len(in.Triggers))
	for i, t := range in.Triggers {
		triggers[i] = t.Trigger
	}
	return map[string]any{"name": in.Name, "enabled": in.Enabled, "triggers": triggers, "conditions": len(in.Conditions), "all_servers": in.AllServers, "service_types": in.ServiceTypes, "servers": in.Servers, "webhook_changed": webhookChanged,
		"poster": in.Poster, "summary": in.Summary, "title_link": in.TitleLink}
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// saveNotificationDestination serves POST /api/settings/destinations (add)
// and PUT /api/settings/destinations/{destination} (replace, revision-guarded).
func (a *App) saveNotificationDestination(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "integrations_destinations")
	if !ok {
		return
	}
	adding := r.Method == http.MethodPost
	var destinationID int64
	if !adding {
		var err error
		if destinationID, err = strconv.ParseInt(r.PathValue("destination"), 10, 64); err != nil || destinationID < 1 {
			fail(w, 404, "DESTINATION_NOT_FOUND", "That notification destination doesn't exist")
			return
		}
	}
	var in destinationInput
	if !decodeStrictBody(w, r, &in) {
		return
	}
	id, token, problem := checkDestinationInput(&in)
	if problem == nil && !adding && in.Revision < 1 {
		problem = &inputProblem{"INVALID_DESTINATION", "Give the destination's revision"}
	}
	if problem != nil {
		fail(w, 400, problem.code, problem.message)
		return
	}
	webhookChanged := id != ""
	missing, sourceGone := false, false
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := sessionPermission(r.Context(), tx, actor.UUID, bearer(r), "integrations_destinations"); err != nil {
			return err
		}
		now := utcTimestamp(time.Now())
		if adding {
			if id == "" && in.WebhookFrom > 0 {
				source, err := readNotificationDestination(r.Context(), tx, in.WebhookFrom)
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
			result, err := tx.ExecContext(r.Context(), `INSERT INTO notification_destinations(type,name,enabled,match_all,all_servers,webhook_id,webhook_token,username,avatar_url,colour,poster,summary,title_link,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
				in.Type, in.Name, in.Enabled, in.MatchAll, in.AllServers, nullIfEmpty(id), nullIfEmpty(token), nullIfEmpty(in.Username), nullIfEmpty(in.AvatarURL), in.Colour, in.Poster, in.Summary, in.TitleLink, now, now)
			if err != nil {
				return err
			}
			if destinationID, err = result.LastInsertId(); err != nil {
				return err
			}
		} else {
			current, err := readNotificationDestination(r.Context(), tx, destinationID)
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
			if _, err := tx.ExecContext(r.Context(), `UPDATE notification_destinations SET name=?,enabled=?,match_all=?,all_servers=?,webhook_id=?,webhook_token=?,username=?,avatar_url=?,colour=?,poster=?,summary=?,title_link=?,revision=revision+1,updated_at=? WHERE id=? AND revision=?`,
				in.Name, in.Enabled, in.MatchAll, in.AllServers, nullIfEmpty(id), nullIfEmpty(token), nullIfEmpty(in.Username), nullIfEmpty(in.AvatarURL), in.Colour, in.Poster, in.Summary, in.TitleLink, now, destinationID, in.Revision); err != nil {
				return err
			}
		}
		if err := writeDestinationRules(r.Context(), tx, destinationID, in); err != nil {
			return err
		}
		action := "settings.destinations.update"
		if adding {
			action = "settings.destinations.add"
		}
		return auditDetails(r.Context(), tx, actor.UUID, action, destinationAudit(in, webhookChanged))
	})
	switch {
	case missing:
		fail(w, 400, "WEBHOOK_REQUIRED", "Add a webhook URL before turning the destination on")
	case sourceGone:
		fail(w, 400, "INVALID_WEBHOOK", "The destination this was copied from no longer exists; paste a webhook URL")
	case errors.Is(err, errUnknownServer):
		fail(w, 400, "INVALID_SERVERS", "A chosen server no longer exists; choose again")
	case errors.Is(err, sql.ErrNoRows):
		fail(w, 404, "DESTINATION_NOT_FOUND", "That notification destination doesn't exist")
	case errors.Is(err, ErrConflict):
		fail(w, 409, "DESTINATION_CHANGED", "This destination changed since you opened it; reload and try again")
	case err != nil:
		domainError(w, err)
	case adding:
		respond(w, 201, map[string]any{"id": destinationID})
	default:
		respond(w, 200, map[string]any{"saved": true})
	}
}

// changeNotificationDestination serves PUT .../destinations/{destination}/enabled (switch on or
// off) and DELETE .../destinations/{destination}?revision= (remove with its waiting
// messages).
func (a *App) changeNotificationDestination(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "integrations_destinations")
	if !ok {
		return
	}
	destinationID, err := strconv.ParseInt(r.PathValue("destination"), 10, 64)
	if err != nil || destinationID < 1 {
		fail(w, 404, "DESTINATION_NOT_FOUND", "That notification destination doesn't exist")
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
		fail(w, 400, "INVALID_DESTINATION", "Give the destination's revision")
		return
	}
	missing := false
	err = a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := sessionPermission(r.Context(), tx, actor.UUID, bearer(r), "integrations_destinations"); err != nil {
			return err
		}
		current, err := readNotificationDestination(r.Context(), tx, destinationID)
		if err != nil {
			return err
		}
		if current.Revision != in.Revision {
			return ErrConflict
		}
		details := map[string]any{"name": current.Name}
		action := "settings.destinations.delete"
		if deleting {
			_, err = tx.ExecContext(r.Context(), "DELETE FROM notification_destinations WHERE id=?", destinationID)
		} else {
			if in.Enabled && current.WebhookID == "" {
				missing = true
				return ErrConflict
			}
			action, details["enabled"] = "settings.destinations.enabled", in.Enabled
			_, err = tx.ExecContext(r.Context(), "UPDATE notification_destinations SET enabled=?,revision=revision+1,updated_at=? WHERE id=?", in.Enabled, utcTimestamp(time.Now()), destinationID)
		}
		if err != nil {
			return err
		}
		return auditDetails(r.Context(), tx, actor.UUID, action, details)
	})
	switch {
	case missing:
		fail(w, 400, "WEBHOOK_REQUIRED", "Add a webhook URL before turning the destination on")
	case errors.Is(err, sql.ErrNoRows):
		fail(w, 404, "DESTINATION_NOT_FOUND", "That notification destination doesn't exist")
	case errors.Is(err, ErrConflict):
		fail(w, 409, "DESTINATION_CHANGED", "This destination changed since you opened it; reload and try again")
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

// sampleValues fill a test message's parameters.
var sampleValues = map[string]string{
	"user": "Sample User", "server": "Sample Server", "full_title": "Big Buck Bunny (2008)", "title": "Big Buck Bunny", "show": "", "media_type": "Movie",
	"library": "Movies", "player": "Living Room TV", "platform": "Android", "play_method": "Direct play", "quality": "1080p", "year": "2008",
	"requester": "Sample User", "reason": "", "seasons": "", "invitation": "Friends", "servers": "Sample Server",
	"subject": "No sound", "reporter": "Sample User", "problem": "Audio · Big Buck Bunny (2008)", "message": "No sound after the first scene", "number": "#1",
}

// sampleMessage is what the editor previews and tests: one trigger's text and
// the destination's look, as typed in, before it is saved. Null text is the
// trigger's default.
type sampleMessage struct {
	DestinationID int64  `json:"destination_id"`
	Webhook       string `json:"webhook_url"`
	Username      string `json:"username"`
	AvatarURL     string `json:"avatar_url"`
	Colour        int    `json:"colour"`
	infoCardSettings
	Trigger string  `json:"trigger"`
	Title   *string `json:"title"`
	Message *string `json:"message"`
	// ShowParameters previews the text with its parameters' names in place of
	// sample values.
	ShowParameters bool `json:"show_parameters"`
}

// checked validates the sample as a destination would be, returning the
// typed webhook's ID and token when one is given.
func (in sampleMessage) checked() (destinationInput, string, string, *inputProblem) {
	form := destinationInput{Type: "discord", Name: "Test", AllServers: true, Webhook: in.Webhook, Username: in.Username, AvatarURL: in.AvatarURL, Colour: in.Colour, infoCardSettings: in.infoCardSettings,
		Triggers: []destinationTrigger{{Trigger: in.Trigger, Title: in.Title, Message: in.Message}}, Conditions: []destinationCondition{}}
	id, token, problem := checkDestinationInput(&form)
	return form, id, token, problem
}

// sampleTitle is the film a sample message is about.
var sampleTitle = titleCard{MediaType: "movie", TMDB: 10378}

// sampleBody is the webhook message the sample sends, with sample values in
// its text.
func (a *App) sampleBody(ctx context.Context, in sampleMessage, form destinationInput, now time.Time) map[string]any {
	trigger, _ := findTrigger(in.Trigger)
	destination := notificationDestination{Colour: form.Colour, infoCardSettings: form.infoCardSettings}
	if form.Username != "" {
		destination.Username = &form.Username
	}
	if form.AvatarURL != "" {
		destination.AvatarURL = &form.AvatarURL
	}
	values := maps.Clone(sampleValues)
	values["datetime"] = now.UTC().Format("2006-01-02 15:04 UTC")
	if in.ShowParameters {
		for name := range values {
			values[name] = "{" + name + "}"
		}
	}
	ev := notificationEvent{Trigger: in.Trigger, Values: values}
	if trigger.Group == "Playback" || trigger.Group == "Requests" || trigger.Group == "Issues" {
		ev.Card = sampleTitle
	}
	message := webhookMessage(destination, trigger, form.Triggers[0], ev, now)
	a.fillCard(ctx, message, destination.missingFrom(ev.Card))
	return message
}

// previewNotificationDestination serves POST /api/settings/destinations/preview:
// the message a test would send for the trigger, without sending it.
func (a *App) previewNotificationDestination(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "integrations_destinations")
	if !ok {
		return
	}
	var in sampleMessage
	if !decodeStrictBody(w, r, &in) {
		return
	}
	in.Webhook = "" // the preview needs no webhook, so a half-typed one is no reason to refuse it
	form, _, _, problem := in.checked()
	if problem != nil {
		fail(w, 400, problem.code, problem.message)
		return
	}
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	err = sessionPermission(r.Context(), tx, actor.UUID, bearer(r), "integrations_destinations")
	tx.Rollback()
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, a.sampleBody(r.Context(), in, form, time.Now()))
}

// testNotificationDestination serves POST /api/settings/destinations/test:
// one sample message for a trigger, with the form's text and look, to the
// webhook typed in or the saved destination's.
func (a *App) testNotificationDestination(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "integrations_destinations")
	if !ok {
		return
	}
	var in sampleMessage
	if !decodeStrictBody(w, r, &in) {
		return
	}
	in.ShowParameters = false // a test shows what a real message would
	form, id, token, problem := in.checked()
	if problem != nil {
		fail(w, 400, problem.code, problem.message)
		return
	}
	// The session and the permission are checked, and the saved
	// webhook read, before anything is sent.
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	err = sessionPermission(r.Context(), tx, actor.UUID, bearer(r), "integrations_destinations")
	if err == nil && id == "" && in.DestinationID > 0 {
		var saved notificationDestination
		if saved, err = readNotificationDestination(r.Context(), tx, in.DestinationID); err == nil {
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
	encoded, _ := json.Marshal(a.sampleBody(r.Context(), in, form, time.Now()))
	ctx, cancel := context.WithTimeout(r.Context(), deliveryTimeout)
	result := a.postDiscord(ctx, id, token, encoded)
	cancel()
	_ = a.store.write(context.WithoutCancel(r.Context()), func(tx *sql.Tx) error {
		return auditDetails(r.Context(), tx, actor.UUID, "settings.destinations.test", map[string]any{"trigger": in.Trigger, "result": result.Code})
	})
	if result.Code != deliverySent {
		fail(w, 502, "DISCORD_"+result.Code, deliveryMessages[result.Code])
		return
	}
	respond(w, 200, map[string]any{"sent": true})
}

// deliveryMessages describe delivery codes.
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
