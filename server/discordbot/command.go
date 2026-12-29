package discordbot

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
)

// Slash commands, the menus under an answer, and direct messages.

const (
	textCommand  = 1
	oneOfCommand = 1 // the kind of option one of a command's choices is
	textOption   = 3
	commandGiven = 2 // the kind of interaction a command is
	selectMenu   = 3
)

// What Discord allows in a menu.
const (
	MenuChoices = 25
	MenuText    = 100
)

// Command is a command people type a second word after, such as /request
// movie. Each of those words takes one text.
type Command struct {
	Name, About string
	Words       []CommandWord
}

type CommandWord struct {
	Name, About       string
	Option, OptionFor string
	// Longest is how many characters the text may have.
	Longest int
}

func (c Command) MarshalJSON() ([]byte, error) {
	words := []any{}
	for _, word := range c.Words {
		words = append(words, map[string]any{"type": oneOfCommand, "name": word.Name, "description": word.About,
			"options": []any{map[string]any{"type": textOption, "name": word.Option, "description": word.OptionFor, "required": true, "max_length": word.Longest}}})
	}
	return json.Marshal(map[string]any{"name": c.Name, "description": c.About, "type": textCommand, "options": words})
}

func guildCommands(application, guild string) string {
	return "/applications/" + url.PathEscape(application) + "/guilds/" + url.PathEscape(guild) + "/commands"
}

// AddCommand makes a command in a Discord server and answers its ID. One with
// the same name is replaced.
func (c *Client) AddCommand(ctx context.Context, application, guild string, command Command) (string, error) {
	var made struct {
		ID string `json:"id"`
	}
	err := c.call(ctx, http.MethodPost, guildCommands(application, guild), command, &made)
	if err == nil && made.ID == "" {
		err = ErrUnreachable
	}
	return made.ID, err
}

// CheckCommand asks whether a command is still there.
func (c *Client) CheckCommand(ctx context.Context, application, guild, id string) error {
	return c.call(ctx, http.MethodGet, guildCommands(application, guild)+"/"+url.PathEscape(id), nil, nil)
}

func (c *Client) RemoveCommand(ctx context.Context, application, guild, id string) error {
	return c.call(ctx, http.MethodDelete, guildCommands(application, guild)+"/"+url.PathEscape(id), nil, nil)
}

// DirectChannel is the channel of the bot's direct messages with someone.
func (c *Client) DirectChannel(ctx context.Context, user string) (string, error) {
	var channel struct {
		ID string `json:"id"`
	}
	err := c.call(ctx, http.MethodPost, "/users/@me/channels", map[string]string{"recipient_id": user}, &channel)
	if err == nil && channel.ID == "" {
		err = ErrUnreachable
	}
	return channel.ID, err
}

type Choice struct {
	Label string `json:"label"`
	Value string `json:"value"`
	About string `json:"description,omitempty"`
	// Chosen is for the choice a menu in a form starts with.
	Chosen bool `json:"default,omitempty"`
}

// Menu is a list to choose from. ID comes back with the chosen values.
type Menu struct {
	ID, Hint string
	// Most is how many can be chosen, or 0 for one.
	Most    int
	Choices []Choice
}

func (m Menu) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Type    int      `json:"type"`
		ID      string   `json:"custom_id"`
		Hint    string   `json:"placeholder,omitempty"`
		Least   int      `json:"min_values"`
		Most    int      `json:"max_values"`
		Choices []Choice `json:"options"`
	}{selectMenu, m.ID, m.Hint, 1, max(m.Most, 1), m.Choices})
}
