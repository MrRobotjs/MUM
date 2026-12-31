// Package discordbot talks to Discord as a bot: a few calls of its HTTP API and
// the gateway connection that keeps the bot online.
package discordbot

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"time"
)

const (
	userAgent    = "DiscordBot (self-hosted, 1)"
	maxAnswer    = 4 << 20
	maxRetryWait = time.Hour
)

// Error codes of Discord's API that MUM tells apart.
const (
	UnknownChannel     = 10003
	UnknownGuild       = 10004
	UnknownMessage     = 10008
	MissingAccess      = 50001
	MissingPermissions = 50013
)

var (
	// ErrToken means Discord doesn't accept the token.
	ErrToken = errors.New("Discord doesn't accept the bot token")
	// ErrUnreachable means Discord gave no usable answer.
	ErrUnreachable = errors.New("Discord can't be reached")
)

// Refused is an answer other than success.
type Refused struct {
	Status, Code int
	// Wait is how long Discord asks to wait before the next call.
	Wait time.Duration
}

func (e *Refused) Error() string {
	return fmt.Sprintf("Discord answered HTTP %d (code %d)", e.Status, e.Code)
}

// Client makes calls with one bot's token. HTTP must not follow redirects.
type Client struct {
	Base, Token string
	HTTP        *http.Client
}

// Application is the bot's application. Its ID is in the link that adds the
// bot to a server.
type Application struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Guild struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Permissions is what the bot may do there. Only Guilds reads it.
	Permissions string `json:"permissions"`
}

type Channel struct {
	ID       string `json:"id"`
	GuildID  string `json:"guild_id"`
	Name     string `json:"name"`
	Type     int    `json:"type"`
	Position int    `json:"position"`
	ParentID string `json:"parent_id"`

	Overwrites []Overwrite `json:"permission_overwrites"`
}

// Channel types a message can be posted in, and the category around them.
const (
	textChannel         = 0
	category            = 4
	announcementChannel = 5
)

// Postable reports whether it is a text or announcement channel.
func (c Channel) Postable() bool { return c.Type == textChannel || c.Type == announcementChannel }

type Field struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline,omitempty"`
}

type Footer struct {
	Text string `json:"text"`
}

type Image struct {
	URL string `json:"url"`
}

type Embed struct {
	Title       string  `json:"title,omitempty"`
	URL         string  `json:"url,omitempty"` // where the title leads
	Description string  `json:"description,omitempty"`
	Color       int     `json:"color,omitempty"`
	Fields      []Field `json:"fields,omitempty"`
	Thumbnail   *Image  `json:"thumbnail,omitempty"`
	Footer      *Footer `json:"footer,omitempty"`
	Timestamp   string  `json:"timestamp,omitempty"`
}

// Message is what a message says. Each menu has a row to itself, and the
// buttons follow in rows of five. Discord allows five rows.
type Message struct {
	Text  string
	Embed *Embed
	// Embeds follow Embed, one below the other. Discord allows ten in all.
	Embeds  []Embed
	Menus   []Menu
	Buttons []Button
}

type message struct {
	Text   string  `json:"content"`
	Embeds []Embed `json:"embeds"`
	Rows   []row   `json:"components"`
	// Mentions stays empty, so no text can ping anyone.
	Mentions struct {
		Parse []string `json:"parse"`
	} `json:"allowed_mentions"`
	Nonce        string `json:"nonce,omitempty"`
	EnforceNonce bool   `json:"enforce_nonce,omitempty"`
}

// newMessage names every part, also the empty ones, so an edit leaves nothing
// of what was there before.
func newMessage(m Message) message {
	out := message{Text: m.Text, Embeds: []Embed{}, Rows: newRows(m.Menus, m.Buttons)}
	if m.Embed != nil {
		out.Embeds = append(out.Embeds, *m.Embed)
	}
	out.Embeds = append(out.Embeds, m.Embeds...)
	out.Mentions.Parse = []string{}
	return out
}

func (c *Client) call(ctx context.Context, method, path string, body, out any) error {
	return c.send(ctx, method, path, "Bot "+c.Token, body, out)
}

// callOpen is call for answers to a press, whose own token is in the path.
func (c *Client) callOpen(ctx context.Context, method, path string, body any) error {
	return c.send(ctx, method, path, "", body, nil)
}

func (c *Client) send(ctx context.Context, method, path, authorization string, body, out any) error {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Base+path, reader)
	if err != nil {
		return err
	}
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	req.Header.Set("User-Agent", userAgent)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	response, err := c.HTTP.Do(req)
	if err != nil {
		return errors.Join(ErrUnreachable, ctx.Err())
	}
	defer response.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(response.Body, maxAnswer+1))
	if err != nil || len(answer) > maxAnswer {
		return ErrUnreachable
	}
	switch status := response.StatusCode; {
	case status >= 200 && status < 300:
		if out != nil && json.Unmarshal(answer, out) != nil {
			return ErrUnreachable
		}
		return nil
	case status == http.StatusUnauthorized:
		return ErrToken
	case status >= 500:
		return ErrUnreachable
	}
	refused := &Refused{Status: response.StatusCode}
	var detail struct {
		Code       int     `json:"code"`
		RetryAfter float64 `json:"retry_after"`
	}
	_ = json.Unmarshal(answer, &detail)
	refused.Code = detail.Code
	if refused.Status == http.StatusTooManyRequests {
		seconds := detail.RetryAfter
		if seconds <= 0 {
			seconds, _ = strconv.ParseFloat(response.Header.Get("Retry-After"), 64)
		}
		refused.Wait = min(max(time.Duration(seconds*float64(time.Second)), time.Second), maxRetryWait)
	}
	return refused
}

// Application reads which application the token belongs to.
func (c *Client) Application(ctx context.Context) (Application, error) {
	var app Application
	err := c.call(ctx, http.MethodGet, "/applications/@me", nil, &app)
	return app, err
}

// Guilds reads the servers the bot is in.
func (c *Client) Guilds(ctx context.Context) ([]Guild, error) {
	guilds := []Guild{}
	err := c.call(ctx, http.MethodGet, "/users/@me/guilds", nil, &guilds)
	return guilds, err
}

func (c *Client) Guild(ctx context.Context, id string) (Guild, error) {
	var g Guild
	err := c.call(ctx, http.MethodGet, "/guilds/"+id, nil, &g)
	return g, err
}

// AddMember adds someone to a server with the access token they gave the bot's
// application. Discord answers success for someone who is there already.
func (c *Client) AddMember(ctx context.Context, guild, user, accessToken string) error {
	body := struct {
		AccessToken string `json:"access_token"`
	}{accessToken}
	return c.call(ctx, http.MethodPut, "/guilds/"+guild+"/members/"+user, body, nil)
}

func (c *Client) Channel(ctx context.Context, id string) (Channel, error) {
	var channel Channel
	err := c.call(ctx, http.MethodGet, "/channels/"+id, nil, &channel)
	return channel, err
}

// Channels reads the channels a message can be posted in, in the order Discord
// shows them: those without a category first.
func (c *Client) Channels(ctx context.Context, guild string) ([]Channel, error) {
	all, err := c.AllChannels(ctx, guild)
	if err != nil {
		return nil, err
	}
	place := map[string]int{"": -1}
	for _, channel := range all {
		if channel.Type == category {
			place[channel.ID] = channel.Position
		}
	}
	all = slices.DeleteFunc(all, func(channel Channel) bool { return !channel.Postable() })
	slices.SortFunc(all, func(a, b Channel) int {
		return cmp.Or(cmp.Compare(place[a.ParentID], place[b.ParentID]), cmp.Compare(a.ParentID, b.ParentID), cmp.Compare(a.Position, b.Position), cmp.Compare(a.ID, b.ID))
	})
	return all, nil
}

// Post sends a message and answers its ID. Sending again with the same nonce
// within a few minutes answers the first message instead of adding another.
func (c *Client) Post(ctx context.Context, channel, nonce string, content Message) (string, error) {
	m := newMessage(content)
	m.Nonce, m.EnforceNonce = nonce, true
	var posted struct {
		ID string `json:"id"`
	}
	if err := c.call(ctx, http.MethodPost, "/channels/"+channel+"/messages", m, &posted); err != nil {
		return "", err
	}
	if posted.ID == "" {
		return "", ErrUnreachable
	}
	return posted.ID, nil
}

func (c *Client) Edit(ctx context.Context, channel, id string, m Message) error {
	return c.call(ctx, http.MethodPatch, "/channels/"+channel+"/messages/"+id, newMessage(m), nil)
}

func (c *Client) Delete(ctx context.Context, channel, id string) error {
	return c.call(ctx, http.MethodDelete, "/channels/"+channel+"/messages/"+id, nil, nil)
}
