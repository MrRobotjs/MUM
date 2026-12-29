package discordbot

import (
	"context"
	"net/http"
	"strconv"
)

// Channels the bot makes itself. Nobody can join them: their name is all they
// are for.

const (
	voiceChannel = 2

	viewChannel    = 1 << 10
	manageChannels = 1 << 4
	connect        = 1 << 20

	forRole   = 0
	forMember = 1
)

// Overwrite changes what a role or a member may do in a channel.
type Overwrite struct {
	ID    string `json:"id"`
	Type  int    `json:"type"`
	Allow string `json:"allow"`
	Deny  string `json:"deny"`
}

// Locked lets nobody join, and keeps the bot itself able to change the
// channel: whoever can't join a voice channel can't manage it either. The
// role everyone has carries the ID of the Discord server.
func Locked(guild, bot string) []Overwrite {
	return []Overwrite{
		{guild, forRole, "0", strconv.Itoa(connect)},
		{bot, forMember, strconv.Itoa(viewChannel | manageChannels | connect), "0"},
	}
}

// NewChannel is a voice channel, or a category when Category is set.
type NewChannel struct {
	Name     string
	Category bool
	// Parent is the category to put it in.
	Parent     string
	Position   int
	Overwrites []Overwrite
}

// Me reads the bot's own user ID.
func (c *Client) Me(ctx context.Context) (string, error) {
	var me struct {
		ID string `json:"id"`
	}
	err := c.call(ctx, http.MethodGet, "/users/@me", nil, &me)
	if err == nil && me.ID == "" {
		err = ErrUnreachable
	}
	return me.ID, err
}

// AllChannels reads every channel and category of a Discord server.
func (c *Client) AllChannels(ctx context.Context, guild string) ([]Channel, error) {
	all := []Channel{}
	err := c.call(ctx, http.MethodGet, "/guilds/"+guild+"/channels", nil, &all)
	return all, err
}

// CreateChannel makes a channel and answers its ID.
func (c *Client) CreateChannel(ctx context.Context, guild string, n NewChannel) (string, error) {
	body := map[string]any{"name": n.Name, "type": voiceChannel, "permission_overwrites": n.Overwrites}
	if n.Category {
		body["type"] = category
	} else {
		body["parent_id"], body["position"] = n.Parent, n.Position
	}
	var made Channel
	err := c.call(ctx, http.MethodPost, "/guilds/"+guild+"/channels", body, &made)
	if err == nil && made.ID == "" {
		err = ErrUnreachable
	}
	return made.ID, err
}

func (c *Client) RenameChannel(ctx context.Context, id, name string) error {
	return c.call(ctx, http.MethodPatch, "/channels/"+id, map[string]string{"name": name}, nil)
}

// MoveChannel puts a channel in another category.
func (c *Client) MoveChannel(ctx context.Context, id, parent string) error {
	return c.call(ctx, http.MethodPatch, "/channels/"+id, map[string]string{"parent_id": parent}, nil)
}

func (c *Client) DeleteChannel(ctx context.Context, id string) error {
	return c.call(ctx, http.MethodDelete, "/channels/"+id, nil, nil)
}
