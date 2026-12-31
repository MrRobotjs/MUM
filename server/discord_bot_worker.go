package main

import (
	"context"
	"crypto/rand"
	"errors"
	"sync"
	"time"

	"app/server/discordbot"
)

// The Discord bot runs inside MUM. It connects out to Discord, so MUM doesn't
// have to be reachable. While it is on, one connection shows it online and the
// live message is brought up to date once a minute.

const (
	liveMessageEvery   = time.Minute
	liveMessageTimeout = 45 * time.Second
	// discordGoodbye bounds removing a message that is no longer wanted.
	discordGoodbye = 10 * time.Second
)

// How the bot is doing, for its settings page.
const (
	discordBotOff        = "off"
	discordBotConnecting = "connecting"
	discordBotConnected  = "connected"
	discordBotStopped    = "stopped"
)

// Why the bot stopped, or why its message can't be updated.
const (
	discordTokenRefused      = "token_refused"
	discordKeyLost           = "key_lost"
	discordConnectionRefused = "connection_refused"
	discordNoAccess          = "no_access"
	discordChannelGone       = "channel_gone"
	discordUnreachable       = "unreachable"
	discordMessageRefused    = "refused"
)

type discordBotRuntime struct {
	wake     chan struct{}
	requests chan struct{} // a request was made or decided
	done     chan struct{} // closed when the worker stops
	// presses are the buttons being answered, counting the one statistic.
	presses  chan struct{}
	counting chan struct{}

	mu          sync.Mutex
	state       string
	problem     string // set with discordBotStopped
	liveProblem string
	// channelsProblem is why the statistics channels can't be updated.
	channelsProblem string
	// requestsProblem is why requests don't work.
	requestsProblem string
	updatedAt       time.Time
	// addingPausedUntil is set when Discord didn't let the bot add someone.
	addingPausedUntil time.Time
	nonceFor          int64
	nonceText         string
}

func newDiscordBotRuntime() *discordBotRuntime {
	return &discordBotRuntime{wake: make(chan struct{}, 1), requests: make(chan struct{}, 1), done: make(chan struct{}), presses: make(chan struct{}, discordPresses), counting: make(chan struct{}, 1), state: discordBotOff}
}

// changed makes the worker read the settings again now.
func (r *discordBotRuntime) changed() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// requestsChanged makes the worker look at the requests again now.
func (r *discordBotRuntime) requestsChanged() {
	select {
	case r.requests <- struct{}{}:
	default:
	}
}

func (r *discordBotRuntime) set(state, problem string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.state, r.problem = state, problem
}

func (r *discordBotRuntime) liveResult(problem string, at time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.liveProblem = problem
	if problem == "" {
		r.updatedAt = at
	}
}

// channelsResult notes how the statistics channels are doing and answers how
// they were.
func (r *discordBotRuntime) channelsResult(problem string) (before string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	before, r.channelsProblem = r.channelsProblem, problem
	return before
}

func (r *discordBotRuntime) channelsStatus() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.channelsProblem
}

// requestsResult notes how requests are doing and answers how they were.
func (r *discordBotRuntime) requestsResult(problem string) (before string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	before, r.requestsProblem = r.requestsProblem, problem
	return before
}

func (r *discordBotRuntime) requestsStatus() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.requestsProblem
}

func (r *discordBotRuntime) status() (state, problem, liveProblem string, updated time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.state, r.problem, r.liveProblem, r.updatedAt
}

// nonce marks one new message. It stays the same until that message is known
// to be posted, so trying again after a lost answer can't leave two.
func (r *discordBotRuntime) nonce(s discordBotSettings) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.nonceText == "" || r.nonceFor != s.Revision {
		r.nonceFor, r.nonceText = s.Revision, rand.Text()[:24]
	}
	return r.nonceText
}

func (r *discordBotRuntime) posted() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nonceText = ""
}

func (a *App) discordBotClient(token string) *discordbot.Client {
	return &discordbot.Client{Base: a.discordBase(), Token: token, HTTP: a.discordHTTP()}
}

// discordConnection is the gateway connection of one token.
type discordConnection struct {
	token, application string
	gateway            *discordbot.Gateway
	cancel             context.CancelFunc
	done               chan struct{}

	// The statistics channels: when MUM last looked for deleted ones and for
	// which settings, and until when Discord asked to wait.
	channelsChecked  time.Time
	channelsRevision int64
	channelsAfter    time.Time

	// For which settings the command was looked at, and until when Discord
	// asked to wait with requests.
	commandRevision int64
	requestsAfter   time.Time
}

func (c *discordConnection) stop() {
	c.cancel()
	<-c.done
}

func (a *App) openDiscordConnection(ctx context.Context, token, application string) *discordConnection {
	ctx, cancel := context.WithCancel(ctx)
	c := &discordConnection{token: token, application: application, cancel: cancel, done: make(chan struct{})}
	a.discordBot.set(discordBotConnecting, "")
	client := a.discordBotClient(token)
	var answering sync.WaitGroup
	c.gateway = discordbot.NewGateway(client, func(online bool) {
		if online {
			a.discordBot.set(discordBotConnected, "")
		} else {
			a.discordBot.set(discordBotConnecting, "")
		}
	}, func(press discordbot.Press) {
		select {
		case a.discordBot.presses <- struct{}{}:
			answering.Go(func() {
				defer func() { <-a.discordBot.presses }()
				a.answerDiscordPress(ctx, client, press)
			})
		default:
		}
	})
	go func() {
		defer close(c.done)
		defer answering.Wait()
		err := c.gateway.Run(ctx)
		problem := ""
		switch {
		case errors.Is(err, discordbot.ErrToken):
			problem = discordTokenRefused
		case errors.Is(err, discordbot.ErrGateway):
			problem = discordConnectionRefused
		default:
			return
		}
		a.logger.Warn("The Discord bot stopped", "problem", problem)
		a.discordBot.set(discordBotStopped, problem)
	}()
	return c
}

// stopped reports whether Discord refused the connection for good.
func (c *discordConnection) stopped() bool {
	select {
	case <-c.done:
		return true
	default:
		return false
	}
}

func (a *App) runDiscordBotLoop(ctx context.Context) {
	var connection *discordConnection
	defer func() {
		if connection != nil {
			connection.stop()
		}
	}()
	revision := int64(0)
	for {
		wait := liveMessageEvery
		s, err := readDiscordBotSettings(ctx, a.store.reader)
		token := ""
		if err == nil && s.Enabled {
			token, err = a.store.openSecret(discordBotSecret, s.sealed)
		}
		// New settings are a new try, also with a token Discord refused before.
		if known := err == nil || errors.Is(err, errSecretKeyLost); known && connection != nil && (token != connection.token || connection.stopped() && s.Revision != revision) {
			connection.stop()
			if err == nil && s.Enabled && connection.application != s.ApplicationID {
				// Another bot can't manage what this one made.
				a.removeStatisticsChannels(ctx, a.discordBotClient(connection.token))
				a.removeDiscordRequests(ctx, a.discordBotClient(connection.token), connection.application)
			}
			connection = nil
		}
		revision = s.Revision
		switch {
		case ctx.Err() != nil:
			return
		case errors.Is(err, errSecretKeyLost):
			a.discordBot.set(discordBotStopped, discordKeyLost)
		case err != nil:
			a.logger.Warn("Could not read the Discord bot's settings", "code", consoleErrorCode(err))
		case !s.Enabled:
			a.discordBot.set(discordBotOff, "")
			a.discordBot.liveResult("", time.Time{})
			a.discordBot.channelsResult("")
			a.discordBot.requestsResult("")
			if old, err := a.store.openSecret(discordBotSecret, s.sealed); s.sealed != nil && err == nil {
				a.removeStatisticsChannels(ctx, a.discordBotClient(old))
				a.removeDiscordRequests(ctx, a.discordBotClient(old), s.ApplicationID)
			}
		default:
			if connection == nil {
				connection = a.openDiscordConnection(ctx, token, s.ApplicationID)
			}
			if !connection.stopped() {
				wait = a.refreshLiveMessage(ctx, connection, s)
				a.refreshConnectionChannels(ctx, connection, s, time.Now())
				a.refreshConnectionRequests(ctx, connection, time.Now())
			}
		}
		timer := time.NewTimer(wait)
		for waiting := true; waiting; {
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-a.discordBot.requests:
				if connection != nil && !connection.stopped() {
					a.refreshConnectionRequests(ctx, connection, time.Now())
				}
			case <-a.discordBot.wake:
				timer.Stop()
				waiting = false
			case <-timer.C:
				waiting = false
			}
		}
	}
}

// refreshConnectionRequests does a round of the requests, with the settings as
// they are now.
func (a *App) refreshConnectionRequests(ctx context.Context, c *discordConnection, now time.Time) {
	client := a.discordBotClient(c.token)
	if now.Before(c.requestsAfter) {
		return
	}
	s, err := readDiscordBotSettings(ctx, a.store.reader)
	if err != nil || !s.Enabled || s.ApplicationID != c.application {
		return
	}
	if !s.RequestsEnabled {
		a.discordBot.requestsResult("")
		a.removeDiscordRequests(ctx, client, c.application)
		return
	}
	check := c.commandRevision != s.Revision
	c.commandRevision = s.Revision
	c.requestsAfter = a.refreshDiscordRequests(ctx, client, s, now, check)
}

// refreshConnectionChannels does a round of the statistics channels when it is
// time for one.
func (a *App) refreshConnectionChannels(ctx context.Context, c *discordConnection, s discordBotSettings, now time.Time) {
	client := a.discordBotClient(c.token)
	if !s.ChannelsEnabled {
		a.discordBot.channelsResult("")
		a.removeStatisticsChannels(ctx, client)
		return
	}
	if now.Before(c.channelsAfter) {
		return
	}
	check := c.channelsRevision != s.Revision || now.Sub(c.channelsChecked) >= channelCheckEvery
	if check {
		c.channelsRevision, c.channelsChecked = s.Revision, now
	}
	c.channelsAfter = a.refreshStatisticsChannels(ctx, client, s, now, check)
}

// refreshLiveMessage updates the message and the bot's status, notes what went
// wrong and answers how long to wait before the next update.
func (a *App) refreshLiveMessage(ctx context.Context, connection *discordConnection, s discordBotSettings) time.Duration {
	if !s.LiveEnabled {
		connection.gateway.Watch(ctx, "")
		a.discordBot.liveResult("", time.Time{})
		return liveMessageEvery
	}
	now := time.Now()
	send, cancel := context.WithTimeout(ctx, liveMessageTimeout)
	defer cancel()
	watching, err := a.updateLiveMessage(send, a.discordBotClient(connection.token), s, now)
	if ctx.Err() != nil {
		return liveMessageEvery
	}
	connection.gateway.Watch(ctx, watching)
	problem := discordProblem(err)
	refused, limited := errors.AsType[*discordbot.Refused](err)
	limited = limited && refused.Wait > 0
	if !limited {
		if _, _, before, _ := a.discordBot.status(); problem != "" && problem != before {
			a.logger.Warn("Could not update the Discord live message", "problem", problem, "error", err)
		}
		a.discordBot.liveResult(problem, now)
		return liveMessageEvery
	}
	return max(liveMessageEvery, refused.Wait)
}

// discordProblem names why a call failed, for the settings page.
func discordProblem(err error) string {
	refused, ok := errors.AsType[*discordbot.Refused](err)
	switch {
	case err == nil:
		return ""
	case errors.Is(err, discordbot.ErrToken):
		return discordTokenRefused
	case !ok:
		return discordUnreachable
	case refused.Status == 403:
		return discordNoAccess
	case refused.Status == 404:
		return discordChannelGone
	}
	return discordMessageRefused
}

// removeLiveMessage takes down a message the settings no longer want. When
// Discord can't do it now, someone has to delete it there.
func (a *App) removeLiveMessage(ctx context.Context, before discordBotSettings) {
	if before.messageID == "" {
		return
	}
	token, err := a.store.openSecret(discordBotSecret, before.sealed)
	if err == nil {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), discordGoodbye)
		defer cancel()
		err = a.discordBotClient(token).Delete(ctx, before.ChannelID, before.messageID)
	}
	if refused, ok := errors.AsType[*discordbot.Refused](err); err != nil && (!ok || refused.Status != 404) {
		a.logger.Warn("Could not remove the old Discord live message", "problem", discordProblem(err))
	}
}
