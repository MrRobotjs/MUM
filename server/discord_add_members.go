package main

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"app/server/discordbot"
)

// Why people can't be added to the Discord server.
const (
	discordAddNoBot        = "no_bot"
	discordAddOtherApp     = "other_app"
	discordAddNotInServer  = "not_in_server"
	discordAddNoPermission = "no_permission"
)

// discordAddPause is how long invites send people through the invite link after
// Discord didn't let the bot add someone.
const discordAddPause = 10 * time.Minute

// Create Invite is what Discord wants for adding someone. Administrator has it.
const (
	discordCreateInvite  = 1 << 0
	discordAdministrator = 1 << 3
)

func (r *discordBotRuntime) pauseAdding() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.addingPausedUntil = time.Now().Add(discordAddPause)
}

func (r *discordBotRuntime) resumeAdding() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.addingPausedUntil = time.Time{}
}

func (r *discordBotRuntime) canAdd() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.state != discordBotStopped && time.Now().After(r.addingPausedUntil)
}

// addsDiscordMembers reports whether someone who connects Discord on an invite
// is added to the Discord server. It asks nothing of Discord.
func (a *App) addsDiscordMembers(s discordSettings, bot discordBotSettings) bool {
	return s.AddMembers && s.GuildID != "" && bot.Enabled && bot.sealed != nil && bot.ApplicationID == s.ClientID && a.discordBot.canAdd()
}

// addToDiscordServer adds the person whose one-time access token this is.
// Someone who is there already counts as added.
func (a *App) addToDiscordServer(ctx context.Context, s discordSettings, person, accessToken string) error {
	bot, err := readDiscordBotSettings(ctx, a.store.reader)
	if err != nil {
		return err
	}
	if !a.addsDiscordMembers(s, bot) {
		return errDiscordNotAdded
	}
	token, err := a.store.openSecret(discordBotSecret, bot.sealed)
	if err != nil {
		return err
	}
	err = a.discordBotClient(token).AddMember(ctx, s.GuildID, person, accessToken)
	if err == nil {
		return nil
	}
	refused, isRefused := errors.AsType[*discordbot.Refused](err)
	botRefused := isRefused && slices.Contains([]int{discordbot.UnknownGuild, discordbot.MissingAccess, discordbot.MissingPermissions}, refused.Code)
	if botRefused || errors.Is(err, discordbot.ErrToken) {
		a.discordBot.pauseAdding()
	}
	return errors.Join(errDiscordNotAdded, err)
}

var errDiscordNotAdded = errors.New("Discord didn't let the bot add this person")

type discordAddMembersView struct {
	Problem   *string `json:"problem"`
	InviteURL *string `json:"invite_url"`
}

// discordAddMembers serves GET /api/settings/discord/add-members: whether the
// bot can add people to the saved Discord server, asked of Discord now.
func (a *App) discordAddMembers(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r, "integrations_destinations"); !ok {
		return
	}
	s, err := readDiscordSettings(r.Context(), a.store.reader)
	if err != nil {
		domainError(w, err)
		return
	}
	bot, err := readDiscordBotSettings(r.Context(), a.store.reader)
	if err != nil {
		domainError(w, err)
		return
	}
	answer := func(problem, link string) {
		view := discordAddMembersView{}
		if problem != "" {
			view.Problem = &problem
		}
		if link != "" {
			view.InviteURL = &link
		}
		respond(w, 200, view)
	}
	switch {
	case s.GuildID == "":
		fail(w, 409, "DISCORD_GUILD_REQUIRED", "Save your Discord server's invite link first")
		return
	case !bot.Enabled || bot.sealed == nil:
		answer(discordAddNoBot, "")
		return
	case bot.ApplicationID != s.ClientID:
		answer(discordAddOtherApp, "")
		return
	}
	client, ok := a.savedDiscordBot(w, bot)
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
	link := discordBotInvite(bot.ApplicationID, bot.ChannelsEnabled, true) + "&guild_id=" + s.GuildID
	i := slices.IndexFunc(guilds, func(g discordbot.Guild) bool { return g.ID == s.GuildID })
	if i < 0 {
		answer(discordAddNotInServer, link)
		return
	}
	permissions, _ := strconv.ParseUint(guilds[i].Permissions, 10, 64)
	if permissions&(discordCreateInvite|discordAdministrator) == 0 {
		answer(discordAddNoPermission, link)
		return
	}
	a.discordBot.resumeAdding()
	answer("", "")
}
