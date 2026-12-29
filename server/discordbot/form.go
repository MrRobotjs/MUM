package discordbot

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
)

// Forms are small windows with up to five fields. One can only be the first
// answer to a press, so it opens instead of Accept.

const (
	formText     = 4
	formLabel    = 18
	formOneLine  = 1
	formManyRows = 2

	// FormTitle is how long a form's title and its fields' labels can be.
	FormTitle = 45
)

type Form struct {
	// ID comes back when the form is sent.
	ID, Title string
	Fields    []FormField
}

// FormField is a line of text, a larger box, or a list to choose one from.
type FormField struct {
	ID, Label, About, Hint string
	Optional, Large        bool
	Longest                int
	Choices                []Choice
}

func (f FormField) MarshalJSON() ([]byte, error) {
	field := map[string]any{"type": formText, "custom_id": f.ID, "required": !f.Optional}
	if len(f.Choices) > 0 {
		field["type"], field["options"] = selectMenu, f.Choices
	} else {
		field["style"], field["max_length"] = formOneLine, f.Longest
		if f.Large {
			field["style"] = formManyRows
		}
	}
	if f.Hint != "" {
		field["placeholder"] = f.Hint
	}
	label := map[string]any{"type": formLabel, "label": f.Label, "component": field}
	if f.About != "" {
		label["description"] = f.About
	}
	return json.Marshal(label)
}

// OpenForm shows a form to who pressed the button. What they send comes back
// as a Press of its own.
func (c *Client) OpenForm(ctx context.Context, p Press, form Form) error {
	return c.callOpen(ctx, http.MethodPost, "/interactions/"+url.PathEscape(p.ID)+"/"+url.PathEscape(p.Token)+"/callback",
		map[string]any{"type": answerForm, "data": map[string]any{"custom_id": form.ID, "title": form.Title, "components": form.Fields}})
}
