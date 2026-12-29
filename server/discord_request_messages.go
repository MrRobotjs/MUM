package main

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"app/server/discordbot"
)

// What the bot does for requests on its own: it keeps the /request command,
// posts new requests where helpers approve, and tells people who asked
// through Discord how it went. Anyone in the helpers' channel can press the
// buttons, but only Review Requests decides.

// discordRequestRound is how many messages of each kind one round sends.
const discordRequestRound = 10

const (
	discordAmber = 0xf0b232
	discordRed   = 0xda373c
	discordGrey  = 0x80848e
)

type discordReviewMessage struct {
	request, revision int64
	channel, message  string
}

func readDiscordReviewMessages(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, where string, args ...any) ([]discordReviewMessage, error) {
	rows, err := q.QueryContext(ctx, "SELECT request_id,revision,channel_id,message_id FROM discord_review_messages"+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	messages := []discordReviewMessage{}
	for rows.Next() {
		var m discordReviewMessage
		if err := rows.Scan(&m.request, &m.revision, &m.channel, &m.message); err != nil {
			return nil, err
		}
		messages = append(messages, m)
	}
	return messages, rows.Err()
}

func (s *Store) forgetReviewMessage(ctx context.Context, request int64) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "DELETE FROM discord_review_messages WHERE request_id=?", request)
		return err
	})
}

// discordReviewAnswer decides a request from its message.
func (a *App) discordReviewAnswer(ctx context.Context, s discordBotSettings, press discordbot.Press, approve bool, id string) (discordbot.Message, error) {
	gone := discordbot.Message{Text: "This request was already decided, or it's gone."}
	request, err := strconv.ParseInt(id, 10, 64)
	if err != nil || s.ReviewChannelID == "" || press.Channel != s.ReviewChannelID {
		return gone, nil
	}
	messages, err := readDiscordReviewMessages(ctx, a.store.reader, " WHERE request_id=? AND channel_id=? AND message_id=?", request, press.Channel, press.Message)
	if err != nil || len(messages) == 0 {
		return gone, err
	}
	feature, person, err := a.discordReviewer(ctx, press.User)
	if err != nil {
		return gone, err
	}
	if !feature.Enabled {
		return discordbot.Message{Text: "Requests are turned off in MUM."}, nil
	}
	if person == "" {
		return discordbot.Message{Text: discordLinkFirst}, nil
	}
	decision, done := "declined", "The request was declined."
	if approve {
		decision, done = "approved", "✅ The request was approved."
	}
	err = a.saveDecision(ctx, requestDecision{actor: person, request: request, revision: messages[0].revision, decision: decision,
		authority: func(ctx context.Context, tx *sql.Tx) error { return stillLinked(ctx, tx, press.User, person) }})
	if errors.Is(err, ErrForbidden) {
		return discordbot.Message{Text: "You can't approve or decline requests. That takes the Review Requests permission in MUM."}, nil
	}
	if problem, ok := errors.AsType[*requestProblem](err); ok {
		switch problem.code {
		case "NOT_FOUND", "REQUEST_NOT_PENDING":
			return gone, nil
		case "REQUEST_CHANGED":
			a.discordBot.requestsChanged()
			return discordbot.Message{Text: "This request just changed. Look at the message again in a moment."}, nil
		}
		return discordbot.Message{Text: liveMarkdown.Replace(problem.message) + "."}, nil
	}
	return discordbot.Message{Text: done}, err
}

func (a *App) discordReviewer(ctx context.Context, discordID string) (feature discoverSettings, person string, err error) {
	tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return feature, "", err
	}
	defer tx.Rollback()
	if feature, err = readDiscoverSettings(ctx, tx); err != nil {
		return feature, "", err
	}
	person, err = linkedDiscordPerson(ctx, tx, discordID)
	return feature, person, err
}

// discordReviewText is a request as helpers see it. Once it is decided it has
// no buttons, and pending is false.
func discordReviewText(ctx context.Context, q queryRower, request int64) (m discordbot.Message, revision int64, pending bool, err error) {
	var kind, title, artist, poster, status, requester, decider, app, seasons string
	var year *int64
	var fourK bool
	err = q.QueryRowContext(ctx, `SELECT r.revision,r.status,r.is_4k,t.media_type,t.title,coalesce(t.artist,''),t.year,coalesce(t.poster,''),coalesce(`+humanNameSQL("u")+`,'Someone'),coalesce(`+humanNameSQL("d")+`,''),
	 coalesce((SELECT name FROM arr_apps WHERE id=r.app_id),(SELECT name FROM arr_apps WHERE enabled=1 AND is_default=1 AND is_4k=r.is_4k AND kind=CASE t.media_type WHEN 'movie' THEN 'radarr' WHEN 'tv' THEN 'sonarr' ELSE 'lidarr' END),''),
	 coalesce((SELECT group_concat(season_number) FROM (SELECT season_number FROM media_request_seasons WHERE request_id=r.id ORDER BY season_number)),'')
	 FROM media_requests r JOIN request_titles t ON t.id=r.title_id LEFT JOIN user_accounts u ON u.uuid=r.requested_by LEFT JOIN user_accounts d ON d.uuid=r.decided_by WHERE r.id=?`, request).
		Scan(&revision, &status, &fourK, &kind, &title, &artist, &year, &poster, &requester, &decider, &app, &seasons)
	if err != nil {
		return m, 0, false, err
	}
	full, _ := channelTitle(title, artist, year)
	icon := discordKind(kind)
	if kind == "album" {
		icon = "music"
	}
	what := mediaTypeLabels[kind]
	if fourK {
		what += " in 4K"
	}
	embed := &discordbot.Embed{Title: liveKindIcon(icon) + " " + liveMarkdown.Replace(clip(full, 150)), Description: what + ", requested by " + liveText(requester), Color: discordAmber}
	if picture := publicPoster(poster); picture != "" {
		embed.Thumbnail = &discordbot.Image{URL: picture}
	}
	state := "Pending"
	if status != "pending" {
		embed.Color, state = discordBlue, "Approved"
		if status == "declined" {
			embed.Color, state = discordRed, "Declined"
		}
		if decider != "" {
			state += " by " + liveText(decider)
		}
	}
	for _, field := range []discordbot.Field{{Name: "Status", Value: state}, {Name: "Seasons", Value: clip(seasonNames(seasons), 200)}, {Name: "Goes to", Value: liveText(app)}} {
		if field.Value != "" {
			field.Inline = true
			embed.Fields = append(embed.Fields, field)
		}
	}
	m = discordbot.Message{Embed: embed}
	if status == "pending" {
		id := strconv.FormatInt(request, 10)
		m.Buttons = []discordbot.Button{{ID: pressApprove + ":" + id, Label: "Approve", Style: discordbot.ButtonPrimary}, {ID: pressDecline + ":" + id, Label: "Decline", Style: discordbot.ButtonDanger}}
	}
	return m, revision, status == "pending", nil
}

// refreshDiscordRequests does a round for requests, notes how it went and
// answers until when Discord asks to wait. With check it also makes sure the
// command is still there.
func (a *App) refreshDiscordRequests(ctx context.Context, client *discordbot.Client, s discordBotSettings, now time.Time, check bool) time.Time {
	round, cancel := context.WithTimeout(ctx, liveMessageTimeout)
	defer cancel()
	err := a.keepDiscordCommand(round, client, s, check)
	var feature discoverSettings
	if stop := discordStops(err); !stop {
		var failed error
		if feature, failed = readDiscoverSettings(round, a.store.reader); failed == nil && feature.Enabled {
			failed = a.tellDiscordPeople(round, client)
		}
		if failed == nil {
			failed = a.updateDiscordReviews(round, client, s, feature.Enabled)
		}
		if err == nil {
			err = failed
		}
	}
	if ctx.Err() != nil {
		return time.Time{}
	}
	if refused, ok := errors.AsType[*discordbot.Refused](err); ok && refused.Wait > 0 {
		return now.Add(refused.Wait)
	}
	problem := discordProblem(err)
	if before := a.discordBot.requestsResult(problem); problem != "" && problem != before {
		a.logger.Warn("Could not keep requests in Discord up to date", "problem", problem, "error", err)
	}
	return time.Time{}
}

// discordStops reports whether nothing else will work either for now.
func discordStops(err error) bool {
	refused, isRefused := errors.AsType[*discordbot.Refused](err)
	return err != nil && (!isRefused || refused.Wait > 0)
}

func (a *App) keepDiscordCommand(ctx context.Context, client *discordbot.Client, s discordBotSettings, check bool) error {
	if s.commandID != "" && s.commandGuildID == s.RequestsGuildID {
		if !check {
			return nil
		}
		err := client.CheckCommand(ctx, s.ApplicationID, s.commandGuildID, s.commandID)
		if refused, ok := errors.AsType[*discordbot.Refused](err); !ok || refused.Status != 404 {
			return err
		}
	} else if s.commandID != "" {
		if err := client.RemoveCommand(ctx, s.ApplicationID, s.commandGuildID, s.commandID); discordStops(err) {
			return err
		}
	}
	id, err := client.AddCommand(ctx, s.ApplicationID, s.RequestsGuildID, discordbot.Command{Name: discordCommand, About: "Ask for a movie or show", Option: "title", OptionFor: "What you are looking for", Longest: discordSearchLimit})
	if err != nil {
		return err
	}
	return a.store.saveDiscordCommand(ctx, id, s.RequestsGuildID)
}

func (s *Store) saveDiscordCommand(ctx context.Context, id, guild string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE discord_bot_settings SET command_id=nullif(?,''),command_guild_id=nullif(?,'') WHERE singleton=1", id, guild)
		return err
	})
}

// updateDiscordReviews posts the requests that wait, and brings the messages
// of the others up to date. A decided one keeps its message without buttons.
func (a *App) updateDiscordReviews(ctx context.Context, client *discordbot.Client, s discordBotSettings, reviewing bool) error {
	messages, err := readDiscordReviewMessages(ctx, a.store.reader, " ORDER BY request_id")
	if err != nil {
		return err
	}
	for _, m := range messages {
		text, revision, pending, err := discordReviewText(ctx, a.store.reader, m.request)
		switch {
		case errors.Is(err, sql.ErrNoRows) || err == nil && pending && m.channel != s.ReviewChannelID:
			// It was cancelled or deleted, or helpers approve somewhere else now.
			err = client.Delete(ctx, m.channel, m.message)
		case err != nil:
			return err
		case revision == m.revision:
			continue
		default:
			err = client.Edit(ctx, m.channel, m.message, text)
			if err == nil && pending {
				if err := a.store.write(ctx, func(tx *sql.Tx) error {
					_, err := tx.ExecContext(ctx, "UPDATE discord_review_messages SET revision=? WHERE request_id=?", revision, m.request)
					return err
				}); err != nil {
					return err
				}
				continue
			}
		}
		if discordStops(err) {
			return err
		}
		// Someone may have deleted the message, or shut the bot out.
		if err := a.store.forgetReviewMessage(ctx, m.request); err != nil {
			return err
		}
	}
	if s.ReviewChannelID == "" || !reviewing {
		return nil
	}
	waiting, err := a.requestsWithoutMessage(ctx, s.reviewAfter)
	if err != nil {
		return err
	}
	for _, request := range waiting {
		text, revision, pending, err := discordReviewText(ctx, a.store.reader, request)
		if errors.Is(err, sql.ErrNoRows) || err == nil && !pending {
			continue
		}
		if err != nil {
			return err
		}
		id, err := client.Post(ctx, s.ReviewChannelID, "request-"+strconv.FormatInt(request, 10), text)
		if err != nil {
			return err
		}
		if err := a.store.write(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, "INSERT INTO discord_review_messages(request_id,channel_id,message_id,revision) VALUES(?,?,?,?)", request, s.ReviewChannelID, id, revision)
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) requestsWithoutMessage(ctx context.Context, after int64) ([]int64, error) {
	rows, err := a.store.reader.QueryContext(ctx, `SELECT id FROM media_requests r WHERE status='pending' AND id>? AND NOT EXISTS(SELECT 1 FROM discord_review_messages m WHERE m.request_id=r.id) ORDER BY id LIMIT ?`, after, discordRequestRound)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	requests := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		requests = append(requests, id)
	}
	return requests, rows.Err()
}

// discordNews is something to tell a person about their request.
type discordNews struct {
	request                                    int64
	user, status, reason, kind, title, message string
	linked                                     bool
}

// done reports whether nothing more is told after this.
func (n discordNews) done() bool { return n.status == "declined" || n.status == "completed" }

func (a *App) readDiscordNews(ctx context.Context) ([]discordNews, error) {
	rows, err := a.store.reader.QueryContext(ctx, `SELECT r.id,p.discord_user_id,r.status,coalesce(r.decline_reason,''),t.media_type,t.title,t.year,
	 EXISTS(SELECT 1 FROM user_accounts u WHERE u.uuid=r.requested_by AND u.discord_user_id=p.discord_user_id AND u.deleted_at IS NULL AND u.is_active=1 AND (u.access_expires_at IS NULL OR julianday(u.access_expires_at)>julianday('now')))
	 FROM discord_request_people p JOIN media_requests r ON r.id=p.request_id JOIN request_titles t ON t.id=r.title_id
	 WHERE r.status IN ('declined','completed') OR p.told='pending' AND r.status IN ('approved','processing') ORDER BY r.updated_at,r.id LIMIT ?`, discordRequestRound)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	news := []discordNews{}
	for rows.Next() {
		var n discordNews
		var year *int64
		if err := rows.Scan(&n.request, &n.user, &n.status, &n.reason, &n.kind, &n.title, &year, &n.linked); err != nil {
			return nil, err
		}
		full, _ := channelTitle(n.title, "", year)
		name := "**" + liveMarkdown.Replace(clip(full, 200)) + "**"
		switch n.status {
		case "declined":
			n.message = name + " was declined."
			if n.reason != "" {
				n.message = name + " was declined: " + liveMarkdown.Replace(strings.Join(strings.Fields(n.reason), " "))
			}
		case "completed":
			n.message = "🎉 " + name + " is ready to watch."
		default:
			n.message = "✅ " + name + " was approved. You get another message when it's ready to watch."
		}
		news = append(news, n)
	}
	return news, rows.Err()
}

// tellDiscordPeople sends the people who asked through Discord what became of
// it. Whoever takes no messages from the bot still sees it in MUM.
func (a *App) tellDiscordPeople(ctx context.Context, client *discordbot.Client) error {
	news, err := a.readDiscordNews(ctx)
	if err != nil {
		return err
	}
	for _, n := range news {
		done := n.done() || !n.linked
		if n.linked {
			channel, err := client.DirectChannel(ctx, n.user)
			if err == nil {
				_, err = client.Post(ctx, channel, "told-"+strconv.FormatInt(n.request, 10)+"-"+n.status[:1], discordbot.Message{Text: n.message})
			}
			if discordStops(err) {
				return err
			}
			done = done || err != nil
		}
		if err := a.store.write(ctx, func(tx *sql.Tx) error {
			query := "UPDATE discord_request_people SET told='approved' WHERE request_id=?"
			if done {
				query = "DELETE FROM discord_request_people WHERE request_id=?"
			}
			_, err := tx.ExecContext(ctx, query, n.request)
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}

// removeDiscordRequests takes the command and the messages that wait for a
// decision away. What Discord refuses, someone has to delete there.
func (a *App) removeDiscordRequests(ctx context.Context, client *discordbot.Client, application string) {
	s, err := readDiscordBotSettings(ctx, a.store.reader)
	if err != nil {
		return
	}
	messages, err := readDiscordReviewMessages(ctx, a.store.reader, "")
	if err != nil {
		return
	}
	var people bool
	if err := a.store.reader.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM discord_request_people)").Scan(&people); err != nil || s.commandID == "" && len(messages) == 0 && !people {
		return
	}
	round, cancel := context.WithTimeout(ctx, liveMessageTimeout)
	defer cancel()
	refused := func(err error) bool { return errors.Is(err, discordbot.ErrToken) || err == nil || !discordStops(err) }
	if s.commandID != "" {
		if err := client.RemoveCommand(round, application, s.commandGuildID, s.commandID); !refused(err) {
			return
		}
		if err := a.store.saveDiscordCommand(ctx, "", ""); err != nil {
			return
		}
	}
	for _, m := range messages {
		if err := client.Delete(round, m.channel, m.message); !refused(err) {
			return
		}
		if err := a.store.forgetReviewMessage(ctx, m.request); err != nil {
			return
		}
	}
	if err := a.store.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "DELETE FROM discord_request_people")
		return err
	}); err != nil {
		a.logger.Warn("Could not clear who asked through Discord", "code", consoleErrorCode(err))
	}
}
