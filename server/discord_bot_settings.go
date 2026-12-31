package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"app/server/discordbot"
)

// The Discord bot's settings: its token, the channel of its live message,
// its statistics channels, what each of them shows, where people request and
// which servers are under maintenance. Nothing is shown until it is chosen, and
// servers and libraries added later start unchosen.

const (
	// What the live message needs in its channel: View Channel, Send Messages
	// and Embed Links.
	discordBotAccess = 1<<10 | 1<<11 | 1<<14
	// Statistics channels also need Manage Channels, and Connect to keep
	// everyone else from joining them.
	discordChannelAccess = 1<<4 | 1<<20
	discordBotServers    = 25
	discordBotChoices    = 5000
	discordCallTimeout   = 20 * time.Second
)

type liveMessageShows struct {
	Status        bool `json:"status"`
	Streams       bool `json:"streams"`
	Transcoding   bool `json:"transcoding"`
	Bandwidth     bool `json:"bandwidth"`
	LibraryTotals bool `json:"library_totals"`
	Downloads     bool `json:"downloads"`
	Statistics    bool `json:"statistics"`
}

func (s liveMessageShows) any() bool { return s != liveMessageShows{} }

type discordBotSettings struct {
	Revision      int64
	Enabled       bool
	sealed        []byte
	ApplicationID string
	BotName       string
	LiveEnabled   bool
	ChannelID     string
	ChannelName   string
	GuildID       string
	GuildName     string
	messageID     string
	ShowPeople    bool
	Shows         liveMessageShows

	ChannelsEnabled   bool
	ChannelsLayout    string
	ChannelsGuildID   string
	ChannelsGuildName string
	ChannelShows      statisticsChannelShows

	RequestsEnabled   bool
	RequestsGuildID   string
	RequestsGuildName string
	RequestsChannelID string // empty for any channel
	RequestsChannel   string
	ReviewChannelID   string // empty for none
	ReviewChannel     string
	reviewAfter       int64
	IssuesEnabled     bool

	Maintenance       bool
	MaintenanceReason string
	MaintenanceEnds   sql.NullInt64 // in seconds since 1970
}

func readDiscordBotSettings(ctx context.Context, q queryRower) (discordBotSettings, error) {
	var s discordBotSettings
	err := q.QueryRowContext(ctx, `SELECT revision,enabled,token,coalesce(application_id,''),coalesce(bot_name,''),live_enabled,coalesce(channel_id,''),coalesce(channel_name,''),coalesce(guild_id,''),coalesce(guild_name,''),coalesce(message_id,''),
	 show_people,show_status,show_streams,show_transcoding,show_bandwidth,show_library_totals,show_downloads,show_statistics,
	 channels_enabled,channels_layout,coalesce(channels_guild_id,''),coalesce(channels_guild_name,''),channels_status,channels_streams,channels_transcoding,channels_bandwidth,channels_library_totals,
	 requests_enabled,coalesce(requests_guild_id,''),coalesce(requests_guild_name,''),coalesce(requests_channel_id,''),coalesce(requests_channel_name,''),coalesce(review_channel_id,''),coalesce(review_channel_name,''),review_after,issues_enabled,
	 maintenance_enabled,maintenance_reason,maintenance_ends_at FROM discord_bot_settings WHERE singleton=1`).
		Scan(&s.Revision, &s.Enabled, &s.sealed, &s.ApplicationID, &s.BotName, &s.LiveEnabled, &s.ChannelID, &s.ChannelName, &s.GuildID, &s.GuildName, &s.messageID,
			&s.ShowPeople, &s.Shows.Status, &s.Shows.Streams, &s.Shows.Transcoding, &s.Shows.Bandwidth, &s.Shows.LibraryTotals, &s.Shows.Downloads, &s.Shows.Statistics,
			&s.ChannelsEnabled, &s.ChannelsLayout, &s.ChannelsGuildID, &s.ChannelsGuildName, &s.ChannelShows.Status, &s.ChannelShows.Streams, &s.ChannelShows.Transcoding, &s.ChannelShows.Bandwidth, &s.ChannelShows.LibraryTotals,
			&s.RequestsEnabled, &s.RequestsGuildID, &s.RequestsGuildName, &s.RequestsChannelID, &s.RequestsChannel, &s.ReviewChannelID, &s.ReviewChannel, &s.reviewAfter, &s.IssuesEnabled,
			&s.Maintenance, &s.MaintenanceReason, &s.MaintenanceEnds)
	return s, err
}

type discordBotChannel struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	ServerID   string `json:"discord_server_id"`
	ServerName string `json:"discord_server_name"`
}

type discordBotLibrary struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Kind   string `json:"library_type"`
	Chosen bool   `json:"chosen"`
}

type discordBotServer struct {
	ID        int64               `json:"id"`
	Name      string              `json:"server_nickname"`
	Type      string              `json:"service_type"`
	Chosen    bool                `json:"chosen"`
	Libraries []discordBotLibrary `json:"libraries"`
}

type liveMessageView struct {
	Enabled    bool               `json:"enabled"`
	Channel    *discordBotChannel `json:"channel"`
	ShowPeople bool               `json:"show_people"`
	Shows      liveMessageShows   `json:"shows"`
	UpdatedAt  *string            `json:"updated_at"`
	Problem    *string            `json:"problem"`
}

type discordServerName struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type statisticsChannelsView struct {
	Enabled   bool                   `json:"enabled"`
	Server    *discordServerName     `json:"discord_server"`
	Layout    string                 `json:"layout"`
	Shows     statisticsChannelShows `json:"shows"`
	Servers   []int64                `json:"servers"`
	Libraries []int64                `json:"libraries"`
	Problem   *string                `json:"problem"`
}

type discordRequestsView struct {
	Enabled bool                `json:"enabled"`
	Server  *discordServerName  `json:"discord_server"`
	Channel *discordChannelName `json:"channel"`
	Review  *discordChannelName `json:"review_channel"`
	Issues  bool                `json:"issues"`
	Linking bool                `json:"linking_ready"`
	Problem *string             `json:"problem"`
}

type discordBotView struct {
	Revision  int64           `json:"revision"`
	Enabled   bool            `json:"enabled"`
	TokenSet  bool            `json:"token_set"`
	BotName   *string         `json:"bot_name"`
	InviteURL *string         `json:"invite_url"`
	State     string          `json:"state"`
	Problem   *string         `json:"problem"`
	Live      liveMessageView `json:"live_message"`

	Channels    statisticsChannelsView `json:"statistics_channels"`
	Requests    discordRequestsView    `json:"requests"`
	Maintenance discordMaintenanceView `json:"maintenance"`
	Servers     []discordBotServer     `json:"servers"`
}

func readDiscordBotChoices(ctx context.Context, tx *sql.Tx) ([]discordBotServer, error) {
	rows, err := tx.QueryContext(ctx, `SELECT s.id,s.server_nickname,s.service_type,EXISTS(SELECT 1 FROM discord_live_servers d WHERE d.server_id=s.id),l.id,l.name,coalesce(l.library_type,''),d.library_id IS NOT NULL
	 FROM media_servers s LEFT JOIN media_libraries l ON l.server_id=s.id AND (l.is_available=1 OR EXISTS(SELECT 1 FROM discord_live_libraries k WHERE k.library_id=l.id) OR EXISTS(SELECT 1 FROM discord_channel_libraries k WHERE k.library_id=l.id))
	 LEFT JOIN discord_live_libraries d ON d.library_id=l.id ORDER BY s.server_nickname COLLATE NOCASE,s.id,l.name COLLATE NOCASE,l.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	servers := []discordBotServer{}
	for rows.Next() {
		server := discordBotServer{Libraries: []discordBotLibrary{}}
		var library sql.NullInt64
		var name sql.NullString
		var kind string
		var chosen bool
		if err := rows.Scan(&server.ID, &server.Name, &server.Type, &server.Chosen, &library, &name, &kind, &chosen); err != nil {
			return nil, err
		}
		if n := len(servers); n == 0 || servers[n-1].ID != server.ID {
			servers = append(servers, server)
		}
		if library.Valid {
			last := &servers[len(servers)-1]
			last.Libraries = append(last.Libraries, discordBotLibrary{library.Int64, name.String, kind, chosen})
		}
	}
	return servers, rows.Err()
}

func readDiscordChosen(ctx context.Context, tx *sql.Tx, table, column string) ([]int64, error) {
	rows, err := tx.QueryContext(ctx, "SELECT "+column+" FROM "+table+" ORDER BY 1")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func discordBotInvite(application string, channels, members bool) string {
	access := discordBotAccess
	if channels {
		access |= discordChannelAccess
	}
	if members {
		access |= discordCreateInvite
	}
	q := url.Values{"client_id": {application}, "scope": {"bot applications.commands"}, "permissions": {strconv.Itoa(access)}}
	return "https://discord.com/oauth2/authorize?" + q.Encode()
}

func (a *App) discordBotAnswer(ctx context.Context, tx *sql.Tx) (discordBotView, error) {
	s, err := readDiscordBotSettings(ctx, tx)
	if err != nil {
		return discordBotView{}, err
	}
	servers, err := readDiscordBotChoices(ctx, tx)
	if err != nil {
		return discordBotView{}, err
	}
	channels := statisticsChannelsView{Enabled: s.ChannelsEnabled, Layout: s.ChannelsLayout, Shows: s.ChannelShows}
	if channels.Servers, err = readDiscordChosen(ctx, tx, "discord_channel_servers", "server_id"); err != nil {
		return discordBotView{}, err
	}
	if channels.Libraries, err = readDiscordChosen(ctx, tx, "discord_channel_libraries", "library_id"); err != nil {
		return discordBotView{}, err
	}
	if s.ChannelsGuildID != "" {
		channels.Server = &discordServerName{s.ChannelsGuildID, s.ChannelsGuildName}
	}
	text := func(value string) *string {
		if value == "" {
			return nil
		}
		return &value
	}
	view := discordBotView{Revision: s.Revision, Enabled: s.Enabled, TokenSet: s.sealed != nil, BotName: text(s.BotName), State: discordBotOff, Servers: servers,
		Live: liveMessageView{Enabled: s.LiveEnabled, ShowPeople: s.ShowPeople, Shows: s.Shows}, Channels: channels}
	view.Maintenance = discordMaintenanceView{Enabled: s.underMaintenance(time.Now()), Reason: s.MaintenanceReason}
	if view.Maintenance.Servers, err = readDiscordChosen(ctx, tx, "discord_maintenance_servers", "server_id"); err != nil {
		return discordBotView{}, err
	}
	if view.Maintenance.Enabled && s.MaintenanceEnds.Valid {
		view.Maintenance.EndsAt = text(utcTimestamp(time.Unix(s.MaintenanceEnds.Int64, 0)))
	}
	view.Requests.Enabled, view.Requests.Issues = s.RequestsEnabled, s.IssuesEnabled
	signIn, err := readDiscordSettings(ctx, tx)
	if err != nil {
		return discordBotView{}, err
	}
	view.Requests.Linking = a.discordLinkable(ctx, signIn)
	if s.RequestsGuildID != "" {
		view.Requests.Server = &discordServerName{s.RequestsGuildID, s.RequestsGuildName}
	}
	if s.RequestsChannelID != "" {
		view.Requests.Channel = &discordChannelName{s.RequestsChannelID, s.RequestsChannel}
	}
	if s.ReviewChannelID != "" {
		view.Requests.Review = &discordChannelName{s.ReviewChannelID, s.ReviewChannel}
	}
	if s.ApplicationID != "" {
		view.InviteURL = text(discordBotInvite(s.ApplicationID, s.ChannelsEnabled, signIn.AddMembers))
	}
	if s.ChannelID != "" {
		view.Live.Channel = &discordBotChannel{s.ChannelID, s.ChannelName, s.GuildID, s.GuildName}
	}
	if s.Enabled {
		state, problem, liveProblem, updated := a.discordBot.status()
		if state == discordBotOff {
			state = discordBotConnecting // the worker takes it up in a moment
		}
		view.State, view.Problem = state, text(problem)
		if s.ChannelsEnabled {
			view.Channels.Problem = text(a.discordBot.channelsStatus())
		}
		if s.RequestsEnabled {
			feature, err := readDiscoverSettings(ctx, tx)
			if err != nil {
				return discordBotView{}, err
			}
			problem := a.discordBot.requestsStatus()
			if problem == "" && !feature.allows("movie") && !feature.allows("tv") && !feature.allows("album") {
				problem = discordRequestsOff
			}
			view.Requests.Problem = text(problem)
		}
		if s.LiveEnabled {
			view.Live.Problem = text(liveProblem)
			if !updated.IsZero() {
				view.Live.UpdatedAt = text(utcTimestamp(updated))
			}
		}
	}
	return view, nil
}

// respondDiscordBot answers with the settings as they are now.
func (a *App) respondDiscordBot(w http.ResponseWriter, r *http.Request, p Principal) {
	tx, err := a.beginPermittedRead(r.Context(), p.UUID, bearer(r), "discord_bot")
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	view, err := a.discordBotAnswer(r.Context(), tx)
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, view)
}

// getDiscordBot serves GET /api/settings/discord-bot.
func (a *App) getDiscordBot(w http.ResponseWriter, r *http.Request) {
	if p, ok := a.require(w, r, "discord_bot"); ok {
		a.respondDiscordBot(w, r, p)
	}
}

// failDiscordCall answers why Discord didn't do what was asked.
func failDiscordCall(w http.ResponseWriter, err error) {
	if errors.Is(err, discordbot.ErrToken) {
		fail(w, 422, "DISCORD_TOKEN_REFUSED", "Discord doesn't accept this bot token. In the Developer Portal, open Bot and choose Reset Token to get a new one.")
		return
	}
	fail(w, 502, "DISCORD_UNREACHABLE", "Discord couldn't be reached. Try again in a moment.")
}

// saveDiscordBot stores a change made in one write, if nobody saved meanwhile.
func (a *App) saveDiscordBot(w http.ResponseWriter, r *http.Request, p Principal, revision int64, details map[string]any, change func(tx *sql.Tx) error) bool {
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := sessionPermission(r.Context(), tx, p.UUID, bearer(r), "discord_bot"); err != nil {
			return err
		}
		result, err := tx.ExecContext(r.Context(), "UPDATE discord_bot_settings SET revision=revision+1,updated_at=? WHERE singleton=1 AND revision=?", utcTimestamp(time.Now()), revision)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return errors.Join(ErrConflict, err)
		}
		if err := change(tx); err != nil {
			return err
		}
		encoded, err := json.Marshal(details)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(r.Context(), "INSERT INTO audit_events(actor_uuid,action,details,occurred_at) VALUES(?,'settings.discord_bot.save',?,?)", p.UUID, string(encoded), utcTimestamp(time.Now()))
		return err
	})
	if err != nil {
		domainError(w, err)
	}
	return err == nil
}

// setDiscordBotToken serves PUT /api/settings/discord-bot/token. Discord is
// asked about the token before it is saved, and it is never shown again.
func (a *App) setDiscordBotToken(w http.ResponseWriter, r *http.Request) {
	p, ok := a.require(w, r, "discord_bot")
	if !ok {
		return
	}
	var input struct {
		Revision *int64 `json:"revision"`
		Token    string `json:"token"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	token := strings.TrimSpace(input.Token)
	if input.Revision == nil || *input.Revision < 1 || len(token) < 20 || len(token) > 200 || strings.ContainsFunc(token, func(c rune) bool { return c <= ' ' || c > '~' }) {
		fail(w, 400, "INVALID_DISCORD_TOKEN", "Paste the whole token from the Bot page in Discord's Developer Portal")
		return
	}
	before, err := readDiscordBotSettings(r.Context(), a.store.reader)
	if err == nil && before.Revision != *input.Revision {
		err = ErrConflict
	}
	if err != nil {
		domainError(w, err)
		return
	}
	ask, cancel := context.WithTimeout(r.Context(), discordCallTimeout)
	defer cancel()
	app, err := a.discordBotClient(token).Application(ask)
	if err == nil && !discordSnowflake.MatchString(app.ID) {
		err = discordbot.ErrUnreachable
	}
	if err != nil {
		failDiscordCall(w, err)
		return
	}
	sealed, err := a.store.sealSecret(discordBotSecret, token)
	if err != nil {
		domainError(w, err)
		return
	}
	otherBot := app.ID != before.ApplicationID
	saved := a.saveDiscordBot(w, r, p, before.Revision, map[string]any{"token_changed": true, "application_id": app.ID}, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(r.Context(), "UPDATE discord_bot_settings SET token=?,application_id=?,bot_name=?,message_id=CASE WHEN ? THEN NULL ELSE message_id END WHERE singleton=1", sealed, app.ID, liveClean(app.Name), otherBot)
		return err
	})
	if !saved {
		return
	}
	if otherBot {
		// Only the bot that posted a message can edit it.
		a.removeLiveMessage(r.Context(), before)
	}
	a.discordBot.resumeAdding()
	a.discordBot.changed()
	a.respondDiscordBot(w, r, p)
}

type discordBotInput struct {
	Revision *int64 `json:"revision"`
	Enabled  bool   `json:"enabled"`
	Live     struct {
		Enabled    bool             `json:"enabled"`
		ChannelID  string           `json:"channel_id"`
		ShowPeople bool             `json:"show_people"`
		Shows      liveMessageShows `json:"shows"`
	} `json:"live_message"`
	Servers   []int64 `json:"servers"`
	Libraries []int64 `json:"libraries"`
	Channels  struct {
		Enabled   bool                   `json:"enabled"`
		ServerID  string                 `json:"discord_server_id"`
		Layout    string                 `json:"layout"`
		Shows     statisticsChannelShows `json:"shows"`
		Servers   []int64                `json:"servers"`
		Libraries []int64                `json:"libraries"`
	} `json:"statistics_channels"`
	Requests struct {
		Enabled   bool   `json:"enabled"`
		ServerID  string `json:"discord_server_id"`
		ChannelID string `json:"channel_id"`
		ReviewID  string `json:"review_channel_id"`
		Issues    bool   `json:"issues"`
	} `json:"requests"`
	Maintenance discordMaintenanceInput `json:"maintenance"`
}

// updateDiscordBot serves PUT /api/settings/discord-bot.
func (a *App) updateDiscordBot(w http.ResponseWriter, r *http.Request) {
	p, ok := a.require(w, r, "discord_bot")
	if !ok {
		return
	}
	var input discordBotInput
	if !decodeStrictBody(w, r, &input) {
		return
	}
	channel, channels, requests := input.Live.ChannelID, input.Channels, input.Requests
	if channels.Layout == "" {
		channels.Layout = layoutOneCategory
	}
	if channels.ServerID != "" && !discordSnowflake.MatchString(channels.ServerID) || channels.Layout != layoutOneCategory && channels.Layout != layoutPerServer ||
		len(channels.Servers) > discordBotChoices || len(channels.Libraries) > discordBotChoices {
		fail(w, 400, "INVALID_STATISTICS_CHANNELS", "The Discord server or the layout isn't valid")
		return
	}
	for _, id := range []string{requests.ServerID, requests.ChannelID, requests.ReviewID} {
		if id != "" && !discordSnowflake.MatchString(id) || id != "" && requests.ServerID == "" {
			fail(w, 400, "INVALID_DISCORD_REQUESTS", "The Discord server or a channel for requests isn't valid")
			return
		}
	}
	if requests.ReviewID != "" && requests.ReviewID == requests.ChannelID {
		fail(w, 400, "INVALID_DISCORD_REQUESTS", "Approve requests in another channel than the one people request in. It shows who asked for what.")
		return
	}
	if input.Revision == nil || *input.Revision < 1 || channel != "" && !discordSnowflake.MatchString(channel) || len(input.Servers) > discordBotChoices || len(input.Libraries) > discordBotChoices {
		fail(w, 400, "INVALID_DISCORD_BOT", "The revision or the channel isn't valid")
		return
	}
	before, err := readDiscordBotSettings(r.Context(), a.store.reader)
	if err == nil && before.Revision != *input.Revision {
		err = ErrConflict
	}
	if err != nil {
		domainError(w, err)
		return
	}
	if input.Enabled && before.sealed == nil {
		fail(w, 400, "DISCORD_TOKEN_REQUIRED", "Save the bot's token before turning it on")
		return
	}
	if input.Live.Enabled && channel == "" {
		fail(w, 400, "DISCORD_CHANNEL_REQUIRED", "Choose a channel for the live message")
		return
	}
	maintenance, ok := checkDiscordMaintenance(w, input.Maintenance, before, time.Now())
	if !ok {
		return
	}
	target := discordBotChannel{channel, before.ChannelName, before.GuildID, before.GuildName}
	if channel == "" {
		target = discordBotChannel{}
	} else if channel != before.ChannelID {
		if target, ok = a.lookUpDiscordChannel(w, r, before, channel); !ok {
			return
		}
	}
	if channels.Enabled && channels.ServerID == "" {
		fail(w, 400, "DISCORD_SERVER_REQUIRED", "Choose a Discord server for the statistics channels")
		return
	}
	guildName := before.ChannelsGuildName
	if channels.ServerID == "" {
		guildName = ""
	} else if channels.ServerID != before.ChannelsGuildID {
		if guildName, ok = a.lookUpDiscordServer(w, r, before, channels.ServerID); !ok {
			return
		}
	}
	if requests.Enabled && requests.ServerID == "" {
		fail(w, 400, "DISCORD_SERVER_REQUIRED", "Choose a Discord server for requests")
		return
	}
	requestsGuild := before.RequestsGuildName
	if requests.ServerID == "" {
		requestsGuild = ""
	} else if requests.ServerID != before.RequestsGuildID {
		if requestsGuild, ok = a.lookUpDiscordServer(w, r, before, requests.ServerID); !ok {
			return
		}
	}
	requestsChannel, ok := a.discordRequestsChannel(w, r, before, requests.ServerID, requests.ChannelID, discordChannelName{before.RequestsChannelID, before.RequestsChannel})
	if !ok {
		return
	}
	reviewChannel, ok := a.discordRequestsChannel(w, r, before, requests.ServerID, requests.ReviewID, discordChannelName{before.ReviewChannelID, before.ReviewChannel})
	if !ok {
		return
	}
	// Requests from before helpers approve in Discord stay in MUM.
	reviews := before.Enabled && before.RequestsEnabled && before.ReviewChannelID != ""
	keeps := input.Enabled && input.Live.Enabled && channel == before.ChannelID
	shows := input.Live.Shows
	details := map[string]any{"enabled": input.Enabled, "live_message": input.Live.Enabled, "channel_id": channel, "show_people": input.Live.ShowPeople, "shows": shows, "servers": input.Servers, "libraries": input.Libraries, "statistics_channels": channels, "requests": requests, "maintenance": input.Maintenance}
	saved := a.saveDiscordBot(w, r, p, before.Revision, details, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(r.Context(), `UPDATE discord_bot_settings SET enabled=?,live_enabled=?,channel_id=nullif(?,''),channel_name=nullif(?,''),guild_id=nullif(?,''),guild_name=nullif(?,''),
		 message_id=CASE WHEN ? THEN message_id END,show_people=?,show_status=?,show_streams=?,show_transcoding=?,show_bandwidth=?,show_library_totals=?,show_downloads=?,show_statistics=?,
		 channels_guild_id=nullif(?,''),channels_guild_name=nullif(?,''),channels_enabled=?,channels_layout=?,channels_status=?,channels_streams=?,channels_transcoding=?,channels_bandwidth=?,channels_library_totals=?,
		 requests_guild_id=nullif(?,''),requests_guild_name=nullif(?,''),requests_enabled=?,issues_enabled=?,requests_channel_id=nullif(?,''),requests_channel_name=nullif(?,''),review_channel_id=nullif(?,''),review_channel_name=nullif(?,''),
		 review_after=CASE WHEN ? THEN review_after ELSE (SELECT last_id FROM request_sequence) END,
		 maintenance_enabled=?,maintenance_reason=?,maintenance_ends_at=? WHERE singleton=1`,
			input.Enabled, input.Live.Enabled, target.ID, target.Name, target.ServerID, target.ServerName, keeps,
			input.Live.ShowPeople, shows.Status, shows.Streams, shows.Transcoding, shows.Bandwidth, shows.LibraryTotals, shows.Downloads, shows.Statistics,
			channels.ServerID, guildName, channels.Enabled, channels.Layout, channels.Shows.Status, channels.Shows.Streams, channels.Shows.Transcoding, channels.Shows.Bandwidth, channels.Shows.LibraryTotals,
			requests.ServerID, requestsGuild, requests.Enabled, requests.Issues, requestsChannel.ID, requestsChannel.Name, reviewChannel.ID, reviewChannel.Name, reviews,
			maintenance.Maintenance, maintenance.MaintenanceReason, maintenance.MaintenanceEnds); err != nil {
			return err
		}
		if err := replaceDiscordChoices(r.Context(), tx, "discord_live_servers", "server_id", "media_servers", input.Servers); err != nil {
			return err
		}
		if err := replaceDiscordChoices(r.Context(), tx, "discord_live_libraries", "library_id", "media_libraries", input.Libraries); err != nil {
			return err
		}
		if err := replaceDiscordChoices(r.Context(), tx, "discord_channel_servers", "server_id", "media_servers", channels.Servers); err != nil {
			return err
		}
		if err := replaceDiscordChoices(r.Context(), tx, "discord_channel_libraries", "library_id", "media_libraries", channels.Libraries); err != nil {
			return err
		}
		return replaceDiscordChoices(r.Context(), tx, "discord_maintenance_servers", "server_id", "media_servers", input.Maintenance.Servers)
	})
	if !saved {
		return
	}
	if !keeps {
		a.removeLiveMessage(r.Context(), before)
	}
	a.discordBot.resumeAdding()
	a.discordBot.changed()
	a.respondDiscordBot(w, r, p)
}

// replaceDiscordChoices saves which rows of a table are chosen. One that was
// removed meanwhile is a conflict, so the page reads the list again.
func replaceDiscordChoices(ctx context.Context, tx *sql.Tx, table, column, source string, ids []int64) error {
	ids = slices.Clone(ids)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	if _, err := tx.ExecContext(ctx, "DELETE FROM "+table); err != nil {
		return err
	}
	for _, id := range ids {
		result, err := tx.ExecContext(ctx, "INSERT INTO "+table+"("+column+") SELECT id FROM "+source+" WHERE id=?", id)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return errors.Join(ErrConflict, err)
		}
	}
	return nil
}

// discordRequestsChannel is a channel for requests: the one it was, or a newly
// chosen one in the same Discord server.
func (a *App) discordRequestsChannel(w http.ResponseWriter, r *http.Request, s discordBotSettings, guild, id string, before discordChannelName) (discordChannelName, bool) {
	if id == "" {
		return discordChannelName{}, true
	}
	if id == before.ID && guild == s.RequestsGuildID {
		return before, true
	}
	channel, ok := a.lookUpDiscordChannel(w, r, s, id)
	if ok && channel.ServerID != guild {
		fail(w, 400, "INVALID_DISCORD_REQUESTS", "The channels for requests have to be in the chosen Discord server")
		return discordChannelName{}, false
	}
	return discordChannelName{channel.ID, channel.Name}, ok
}

// lookUpDiscordChannel asks Discord for a channel and the server it is in.
func (a *App) lookUpDiscordChannel(w http.ResponseWriter, r *http.Request, s discordBotSettings, id string) (discordBotChannel, bool) {
	client, ok := a.savedDiscordBot(w, s)
	if !ok {
		return discordBotChannel{}, false
	}
	ctx, cancel := context.WithTimeout(r.Context(), discordCallTimeout)
	defer cancel()
	channel, err := client.Channel(ctx, id)
	var guild discordbot.Guild
	if err == nil && channel.Postable() && discordSnowflake.MatchString(channel.GuildID) {
		guild, err = client.Guild(ctx, channel.GuildID)
	}
	refused, isRefused := errors.AsType[*discordbot.Refused](err)
	switch {
	case isRefused && refused.Wait == 0 || err == nil && guild.ID == "":
		fail(w, 422, "DISCORD_CHANNEL_UNKNOWN", "The bot can't see this channel. Check that it is in your Discord server and can view the channel.")
		return discordBotChannel{}, false
	case err != nil:
		failDiscordCall(w, err)
		return discordBotChannel{}, false
	}
	return discordBotChannel{channel.ID, channel.Name, guild.ID, guild.Name}, true
}

// lookUpDiscordServer asks Discord for the name of a server the bot is in.
func (a *App) lookUpDiscordServer(w http.ResponseWriter, r *http.Request, s discordBotSettings, id string) (string, bool) {
	client, ok := a.savedDiscordBot(w, s)
	if !ok {
		return "", false
	}
	ctx, cancel := context.WithTimeout(r.Context(), discordCallTimeout)
	defer cancel()
	guild, err := client.Guild(ctx, id)
	refused, isRefused := errors.AsType[*discordbot.Refused](err)
	switch {
	case isRefused && refused.Wait == 0:
		fail(w, 422, "DISCORD_SERVER_UNKNOWN", "The bot isn't in this Discord server. Add it there first.")
		return "", false
	case err != nil:
		failDiscordCall(w, err)
		return "", false
	}
	return guild.Name, true
}

func (a *App) savedDiscordBot(w http.ResponseWriter, s discordBotSettings) (*discordbot.Client, bool) {
	if s.sealed == nil {
		fail(w, 400, "DISCORD_TOKEN_REQUIRED", "Save the bot's token first")
		return nil, false
	}
	token, err := a.store.openSecret(discordBotSecret, s.sealed)
	if errors.Is(err, errSecretKeyLost) {
		fail(w, 409, "DISCORD_KEY_LOST", "The file discord.key is missing or doesn't match, so the saved token can't be read. Paste the token again.")
		return nil, false
	}
	if err != nil {
		domainError(w, err)
		return nil, false
	}
	return a.discordBotClient(token), true
}

type discordServerChannels struct {
	ID       string               `json:"id"`
	Name     string               `json:"name"`
	Channels []discordChannelName `json:"channels"`
}

type discordChannelName struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// discordBotChannels serves GET /api/settings/discord-bot/channels: the
// Discord servers the bot is in, with the channels it could post in.
func (a *App) discordBotChannels(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r, "discord_bot"); !ok {
		return
	}
	s, err := readDiscordBotSettings(r.Context(), a.store.reader)
	if err != nil {
		domainError(w, err)
		return
	}
	client, ok := a.savedDiscordBot(w, s)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), discordCallTimeout)
	defer cancel()
	guilds, err := client.Guilds(ctx)
	if err != nil {
		failDiscordCall(w, err)
		return
	}
	servers := []discordServerChannels{}
	for _, guild := range guilds[:min(len(guilds), discordBotServers)] {
		channels, err := client.Channels(ctx, guild.ID)
		if err != nil {
			failDiscordCall(w, err)
			return
		}
		server := discordServerChannels{ID: guild.ID, Name: guild.Name, Channels: []discordChannelName{}}
		for _, channel := range channels {
			server.Channels = append(server.Channels, discordChannelName{channel.ID, channel.Name})
		}
		servers = append(servers, server)
	}
	respond(w, 200, map[string]any{"discord_servers": servers})
}
