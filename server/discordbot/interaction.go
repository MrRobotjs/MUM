package discordbot

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
)

// Buttons, menus and what people do with them. Discord sends a press over the
// gateway and waits three seconds for a first answer. The answer itself can
// follow within 15 minutes.

type ButtonStyle int

const (
	ButtonPrimary   ButtonStyle = 1
	ButtonSecondary ButtonStyle = 2
	ButtonDanger    ButtonStyle = 4
)

// ButtonsInRow is how many buttons Discord allows side by side.
const ButtonsInRow = 5

// ButtonText is how long the words on a button can be.
const ButtonText = 80

const (
	actionRow       = 1
	buttonComponent = 2
	buttonPressed   = 3 // the kind of interaction a press is
	formSent        = 5

	answerLater       = 5
	answerUpdateLater = 6
	answerForm        = 9
	onlyForThem       = 1 << 6
)

type Button struct {
	// ID comes back when the button is pressed.
	ID, Label, Emoji string
	Style            ButtonStyle
	// NewRow puts it below the buttons before it, also when it would still fit.
	NewRow bool
}

func (b Button) MarshalJSON() ([]byte, error) {
	type emoji struct {
		Name string `json:"name"`
	}
	out := struct {
		Type  int         `json:"type"`
		Style ButtonStyle `json:"style"`
		Label string      `json:"label"`
		Emoji *emoji      `json:"emoji,omitempty"`
		ID    string      `json:"custom_id"`
	}{buttonComponent, b.Style, b.Label, nil, b.ID}
	if b.Emoji != "" {
		out.Emoji = &emoji{b.Emoji}
	}
	return json.Marshal(out)
}

// row holds up to five buttons, or one menu.
type row struct {
	Type       int              `json:"type"`
	Components []json.Marshaler `json:"components"`
}

func newRows(menus []Menu, buttons []Button) []row {
	rows := []row{}
	for _, menu := range menus {
		rows = append(rows, row{actionRow, []json.Marshaler{menu}})
	}
	for i, button := range buttons {
		if last := len(rows) - 1; i > 0 && !button.NewRow && len(rows[last].Components) < ButtonsInRow {
			rows[last].Components = append(rows[last].Components, button)
			continue
		}
		rows = append(rows, row{actionRow, []json.Marshaler{button}})
	}
	return rows
}

// Press is someone pressing a button, choosing from a menu, giving a command
// or sending a form.
type Press struct {
	ID, Token, Application string
	Guild, Channel         string
	// User is the Discord ID of who pressed it.
	User string
	// Button is the ID of the button or the menu, and Values is what was chosen
	// from the menu.
	Button string
	Values []string
	// Command is the command's name, Word the word after it and Text what was
	// typed after that. Then there is no button.
	Command, Word, Text string
	// Form is what a form's fields hold, by their IDs. Button is then the ID of
	// the form.
	Form map[string]string
	// Message is the message the button is on. Private means only this person
	// sees it.
	Message string
	Private bool
}

// readPress reads an interaction, if it is a press, a command or a form in a
// server.
func readPress(data json.RawMessage) (Press, bool) {
	var in struct {
		ID          string `json:"id"`
		Application string `json:"application_id"`
		Type        int    `json:"type"`
		Token       string `json:"token"`
		Guild       string `json:"guild_id"`
		Channel     string `json:"channel_id"`
		Member      struct {
			User struct {
				ID string `json:"id"`
			} `json:"user"`
		} `json:"member"`
		Message struct {
			ID    string `json:"id"`
			Flags int    `json:"flags"`
		} `json:"message"`
		Data struct {
			Button  string   `json:"custom_id"`
			Values  []string `json:"values"`
			Name    string   `json:"name"`
			Options []struct {
				Name    string `json:"name"`
				Options []struct {
					Value any `json:"value"`
				} `json:"options"`
			} `json:"options"`
			Fields []struct {
				Field struct {
					ID     string   `json:"custom_id"`
					Value  string   `json:"value"`
					Values []string `json:"values"`
				} `json:"component"`
			} `json:"components"`
		} `json:"data"`
	}
	if json.Unmarshal(data, &in) != nil || in.Type != buttonPressed && in.Type != formSent && (in.Type != commandGiven || in.Data.Name == "") || in.ID == "" || in.Token == "" || in.Application == "" || in.Member.User.ID == "" {
		return Press{}, false
	}
	p := Press{ID: in.ID, Token: in.Token, Application: in.Application, Guild: in.Guild, Channel: in.Channel, User: in.Member.User.ID}
	if in.Type == commandGiven {
		p.Command = in.Data.Name
		if len(in.Data.Options) > 0 {
			word := in.Data.Options[0]
			p.Word = word.Name
			if len(word.Options) > 0 {
				p.Text, _ = word.Options[0].Value.(string)
			}
		}
		return p, true
	}
	p.Button, p.Values, p.Message, p.Private = in.Data.Button, in.Data.Values, in.Message.ID, in.Message.Flags&onlyForThem != 0
	if in.Type == formSent {
		p.Form = map[string]string{}
		for _, one := range in.Data.Fields {
			field := one.Field
			if len(field.Values) > 0 {
				field.Value = field.Values[0]
			}
			p.Form[field.ID] = field.Value
		}
	}
	return p, true
}

// Accept tells Discord that an answer follows. On a private message the
// answer replaces it; on any other, it becomes a new private message.
func (c *Client) Accept(ctx context.Context, p Press) error {
	body := map[string]any{"type": answerUpdateLater}
	if !p.Private {
		body = map[string]any{"type": answerLater, "data": map[string]any{"flags": onlyForThem}}
	}
	return c.callOpen(ctx, http.MethodPost, "/interactions/"+url.PathEscape(p.ID)+"/"+url.PathEscape(p.Token)+"/callback", body)
}

// Answer writes the answer to an accepted press.
func (c *Client) Answer(ctx context.Context, p Press, m Message) error {
	return c.callOpen(ctx, http.MethodPatch, "/webhooks/"+url.PathEscape(p.Application)+"/"+url.PathEscape(p.Token)+"/messages/@original", newMessage(m))
}
