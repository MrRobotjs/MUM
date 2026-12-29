package main

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"app/server/discordbot"
)

// What the live message's buttons do. Every answer is private to who pressed
// the button and holds only what the message itself may show. Settings and
// permissions are read again at every press. Nothing in Discord proves who
// someone is in MUM except the Discord account they linked themselves.

const (
	pressStatistics    = "statistics"
	pressOwnStatistics = "own_statistics"
	pressStream        = "stream"
	pressAskStop       = "ask_stop"
	pressStop          = "stop"
)

const (
	discordPressTimeout = 45 * time.Second
	// discordPresses is how many presses are answered at a time. Discord tells
	// the people beyond that that it didn't work.
	discordPresses = 16
	discordStopped = "The people who run this server stopped this stream."
)

func pressID(action string, value int64) string {
	return action + ":" + strconv.FormatInt(value, 10)
}

func readPressID(id string) (action string, value int64, ok bool) {
	action, text, _ := strings.Cut(id, ":")
	value, err := strconv.ParseInt(text, 10, 64)
	return action, value, err == nil && value > 0
}

// liveButtons go under the live message, one for each stream it shows.
func liveButtons(s discordBotSettings, snapshot liveSnapshot, streams int) []discordbot.Button {
	buttons := []discordbot.Button{}
	if s.Shows.Statistics && len(snapshot.Servers) > 0 {
		buttons = append(buttons, discordbot.Button{ID: pressID(pressStatistics, discordPeriod), Label: "Statistics", Emoji: "📊", Style: discordbot.ButtonSecondary})
	}
	for i, stream := range snapshot.Streams[:streams] {
		buttons = append(buttons, discordbot.Button{ID: pressID(pressStream, stream.ID), Label: "Stream " + strconv.Itoa(i+1), Emoji: liveKindIcon(stream.Kind), Style: discordbot.ButtonPrimary})
	}
	return buttons
}

// answerDiscordPress answers one press or command.
func (a *App) answerDiscordPress(ctx context.Context, client *discordbot.Client, press discordbot.Press) {
	ctx, cancel := context.WithTimeout(ctx, discordPressTimeout)
	defer cancel()
	// A form can only be the first answer.
	if form, ok := a.discordForm(ctx, press); ok {
		if err := client.OpenForm(ctx, press, form); err != nil && ctx.Err() == nil {
			a.logger.Warn("Could not open a form in Discord", "problem", discordProblem(err))
		}
		return
	}
	// Without this first answer Discord shows a failure, and drops whatever
	// comes later. So nothing is done for a press that is old or comes twice.
	if err := client.Accept(ctx, press); err != nil {
		if ctx.Err() == nil {
			a.logger.Warn("Could not answer a button in Discord", "problem", discordProblem(err))
		}
		return
	}
	answer, err := a.discordPressAnswer(ctx, press)
	if err != nil {
		if ctx.Err() == nil {
			a.logger.Warn("Could not work out the answer to a button in Discord", "code", consoleErrorCode(err))
		}
		answer = discordbot.Message{Text: "That didn't work. Try again in a moment."}
	}
	// What was done is told even when the time for doing it ran out.
	tell, done := context.WithTimeout(context.WithoutCancel(ctx), discordGoodbye)
	defer done()
	if err := client.Answer(tell, press, answer); err != nil {
		a.logger.Warn("Could not answer a button in Discord", "problem", discordProblem(err))
	}
}

func (a *App) discordPressAnswer(ctx context.Context, press discordbot.Press) (discordbot.Message, error) {
	gone := discordbot.Message{Text: "This button no longer does anything. Use the ones under the newest message."}
	action, value, ok := readPressID(press.Button)
	s, err := readDiscordBotSettings(ctx, a.store.reader)
	if err != nil {
		return gone, err
	}
	if !s.Enabled || press.Application != s.ApplicationID {
		return gone, nil
	}
	asks, reports := isRequestPress(press), isIssuePress(press)
	if asks || reports || press.Command != "" {
		switch {
		case !s.RequestsEnabled || press.Guild != s.RequestsGuildID:
		case asks:
			return a.discordRequestAnswer(ctx, s, press)
		case reports && s.IssuesEnabled:
			return a.discordIssueAnswer(ctx, s, press)
		}
		return discordCommandGone, nil
	}
	if !ok || !s.LiveEnabled || press.Guild != s.GuildID || press.Channel != s.ChannelID || !press.Private && press.Message != s.messageID {
		return gone, nil
	}
	switch {
	case (action == pressStatistics || action == pressOwnStatistics) && s.Shows.Statistics && slices.Contains(discordPeriods, int(value)):
		return a.discordStatisticsAnswer(ctx, press.User, int(value), action == pressOwnStatistics)
	case action == pressStream && s.Shows.Streams:
		return a.discordStreamAnswer(ctx, s, press.User, value)
	case (action == pressAskStop || action == pressStop) && s.Shows.Streams:
		return a.discordStopAnswer(ctx, s, press.User, value, action == pressStop)
	}
	return gone, nil
}

// linkedDiscordPerson is the MUM account that linked this Discord account, or
// empty when there is none that may be used now.
func linkedDiscordPerson(ctx context.Context, tx *sql.Tx, discordID string) (string, error) {
	var user string
	err := tx.QueryRowContext(ctx, `SELECT uuid FROM user_accounts WHERE discord_user_id=? AND deleted_at IS NULL AND is_active=1
	 AND (access_expires_at IS NULL OR julianday(access_expires_at)>julianday('now'))`, discordID).Scan(&user)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return user, err
}

func (a *App) discordStatisticsAnswer(ctx context.Context, discordID string, days int, own bool) (discordbot.Message, error) {
	// Anyone in the channel can press this, so the counting goes one by one
	// and leaves the database to MUM.
	select {
	case a.discordBot.counting <- struct{}{}:
		defer func() { <-a.discordBot.counting }()
	case <-ctx.Done():
		return discordbot.Message{}, ctx.Err()
	}
	tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return discordbot.Message{}, err
	}
	defer tx.Rollback()
	person := ""
	if own {
		if person, err = linkedDiscordPerson(ctx, tx, discordID); err != nil {
			return discordbot.Message{}, err
		}
		if person == "" {
			return discordbot.Message{Text: "To see your own statistics, link your Discord account in MUM: open Account Settings and choose Linked accounts.",
				Buttons: []discordbot.Button{{ID: pressID(pressStatistics, int64(days)), Label: "Back", Style: discordbot.ButtonSecondary}}}, nil
		}
	}
	servers, err := readLiveServers(ctx, tx, liveMessageChoices, time.Now())
	if err != nil {
		return discordbot.Message{}, err
	}
	statistics, err := readDiscordStatistics(ctx, tx, servers, person, time.Now().AddDate(0, 0, -days), time.Local)
	if err != nil {
		return discordbot.Message{}, err
	}
	return discordbot.Message{Embed: discordStatisticsEmbed(statistics, days, own), Buttons: discordStatisticsButtons(days, own)}, nil
}

var discordStreamEnded = discordbot.Message{Text: "This stream has ended."}

// readDiscordStream finds a stream the live message may show. When the person
// behind the Discord account may stop it, it also says who that is.
func (a *App) readDiscordStream(ctx context.Context, s discordBotSettings, discordID string, id int64) (stream liveStream, found bool, stopper string, err error) {
	tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return stream, false, "", err
	}
	defer tx.Rollback()
	servers, err := readLiveServers(ctx, tx, liveMessageChoices, time.Now())
	if err != nil {
		return stream, false, "", err
	}
	streams, err := a.readLiveStreams(ctx, tx, servers, s.ShowPeople, time.Now())
	if err != nil {
		return stream, false, "", err
	}
	i := slices.IndexFunc(streams, func(one liveStream) bool { return one.ID == id })
	if i < 0 {
		return stream, false, "", nil
	}
	person, err := linkedDiscordPerson(ctx, tx, discordID)
	if err != nil || person == "" {
		return streams[i], true, "", err
	}
	err = checkStreamReach(ctx, tx, person, streams[i].viewer)
	if errors.Is(err, ErrForbidden) {
		person, err = "", nil
	}
	return streams[i], true, person, err
}

func (a *App) discordStreamAnswer(ctx context.Context, s discordBotSettings, discordID string, id int64) (discordbot.Message, error) {
	stream, found, stopper, err := a.readDiscordStream(ctx, s, discordID, id)
	if err != nil || !found {
		return discordStreamEnded, err
	}
	answer := discordbot.Message{Embed: discordStreamEmbed(s, stream)}
	if stopper != "" {
		answer.Buttons = []discordbot.Button{{ID: pressID(pressAskStop, id), Label: "Stop stream", Style: discordbot.ButtonDanger}}
	}
	return answer, nil
}

func discordStreamEmbed(s discordBotSettings, stream liveStream) *discordbot.Embed {
	progress := []string{}
	if stream.Percent >= 0 {
		progress = append(progress, liveBar(stream.Percent), liveClock(stream.Position)+" of "+liveClock(stream.Length))
	}
	if stream.Paused {
		progress = append(progress, "Paused")
	}
	embed := &discordbot.Embed{Title: liveKindIcon(stream.Kind) + " " + liveText(stream.Title), Description: strings.Join(progress, "\n"), Color: discordBlue}
	speed := ""
	if s.Shows.Bandwidth && stream.Bitrate > 0 {
		speed = liveMbps(stream.Bitrate)
	}
	for _, field := range []discordbot.Field{{Name: "Server", Value: liveText(stream.Server)}, {Name: "Quality", Value: joinSet(stream.Resolution, stream.Method, speed)},
		{Name: "Player", Value: liveText(stream.Player)}, {Name: "Person", Value: liveText(stream.Person)}} {
		if field.Value != "" {
			field.Inline = true
			embed.Fields = append(embed.Fields, field)
		}
	}
	return embed
}

func (a *App) discordStopAnswer(ctx context.Context, s discordBotSettings, discordID string, id int64, confirmed bool) (discordbot.Message, error) {
	stream, found, stopper, err := a.readDiscordStream(ctx, s, discordID, id)
	if err != nil || !found {
		return discordStreamEnded, err
	}
	if stopper == "" {
		return discordbot.Message{Text: "You can't stop this stream."}, nil
	}
	if !confirmed {
		text := "Stop **" + liveText(stream.Title) + "**?"
		if terminateMessages(stream.service) {
			text += " The person sees a short message on their screen."
		}
		return discordbot.Message{Text: text, Buttons: []discordbot.Button{{ID: pressID(pressStop, id), Label: "Stop stream", Style: discordbot.ButtonDanger}, {ID: pressID(pressStream, id), Label: "Cancel", Style: discordbot.ButtonSecondary}}}, nil
	}
	err = a.stopStream(ctx, stopper, id, streamStop{message: discordStopped, optional: true, from: "discord", authority: func(ctx context.Context) (*sql.Tx, error) {
		tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return nil, err
		}
		person, err := linkedDiscordPerson(ctx, tx, discordID)
		if err == nil && person != stopper {
			err = ErrForbidden
		}
		if err != nil {
			tx.Rollback()
			return nil, err
		}
		return tx, nil
	}})
	if problem, ok := errors.AsType[*streamStopProblem](err); ok {
		return discordbot.Message{Text: problem.message}, nil
	}
	if errors.Is(err, ErrForbidden) {
		return discordbot.Message{Text: "You can't stop this stream."}, nil
	}
	return discordbot.Message{Text: "✅ The stream was stopped."}, err
}
