package discordbot

import (
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const pressEvent = `{"op":0,"t":"INTERACTION_CREATE","s":2,"d":{"id":"1","application_id":"2","type":TYPE,"token":"secret/../x","guild_id":"3","channel_id":"4","member":{"user":{"id":"5"}},"message":{"id":"6","flags":64},"data":{"custom_id":"stream:9"}}}`

func TestGatewayPassesOnButtonsAndCommands(t *testing.T) {
	f := newFakeGateway(t)
	f.run(t)
	c := f.next(t)
	c.ready()
	c.say(strings.Replace(pressEvent, "TYPE", "2", 1)) // a command without a name
	c.say(strings.Replace(strings.Replace(pressEvent, "TYPE", "3", 1), `"member"`, `"stranger"`, 1))
	c.say(strings.Replace(pressEvent, "TYPE", "3", 1))
	if p := within(t, f.presses, "press"); !reflect.DeepEqual(p, Press{ID: "1", Token: "secret/../x", Application: "2", Guild: "3", Channel: "4", User: "5", Button: "stream:9", Message: "6", Private: true}) {
		t.Fatal(p)
	}
	c.say(strings.Replace(strings.Replace(pressEvent, "TYPE", "3", 1), `"custom_id":"stream:9"`, `"custom_id":"seasons:1","component_type":3,"values":["1","2"]`, 1))
	if p := within(t, f.presses, "choice"); p.Button != "seasons:1" || !slices.Equal(p.Values, []string{"1", "2"}) {
		t.Fatal(p)
	}
	c.say(strings.Replace(strings.Replace(pressEvent, "TYPE", "2", 1), `"custom_id":"stream:9"`, `"name":"request","options":[{"name":"movie","type":1,"options":[{"name":"title","type":3,"value":"salt"}]}]`, 1))
	if p := within(t, f.presses, "command"); !reflect.DeepEqual(p, Press{ID: "1", Token: "secret/../x", Application: "2", Guild: "3", Channel: "4", User: "5", Command: "request", Word: "movie", Text: "salt"}) {
		t.Fatal(p)
	}
	c.say(strings.Replace(strings.Replace(pressEvent, "TYPE", "5", 1), `"custom_id":"stream:9"`, `"custom_id":"problem:1","components":[{"type":18,"component":{"type":3,"custom_id":"kind","values":["audio"]}},{"type":18,"component":{"type":4,"custom_id":"message","value":"No sound"}}]`, 1))
	if p := within(t, f.presses, "form"); p.Button != "problem:1" || !p.Private || !reflect.DeepEqual(p.Form, map[string]string{"kind": "audio", "message": "No sound"}) {
		t.Fatal(p)
	}
	if len(f.presses) != 0 {
		t.Fatal("something else was passed on")
	}
}

func TestAnswersUseThePressTokenAndNeverTheBots(t *testing.T) {
	var asked []string
	c := answering(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("the bot's token was sent along")
		}
		body, _ := io.ReadAll(r.Body)
		asked = append(asked, r.Method+" "+r.URL.EscapedPath()+" "+string(body))
		w.WriteHeader(204)
	})
	press := Press{ID: "1", Application: "2", Token: "a/b"}
	if err := c.Accept(t.Context(), press); err != nil {
		t.Fatal(err)
	}
	press.Private = true
	if err := c.Accept(t.Context(), press); err != nil {
		t.Fatal(err)
	}
	if err := c.Answer(t.Context(), press, Message{Text: "Done"}); err != nil {
		t.Fatal(err)
	}
	if err := c.OpenForm(t.Context(), press, Form{ID: "problem:1", Title: "Report", Fields: []FormField{{ID: "kind", Label: "Kind", Choices: []Choice{{Label: "Audio", Value: "audio", Chosen: true}}}, {ID: "message", Label: "What", Hint: "Say", Large: true, Longest: 9}}}); err != nil {
		t.Fatal(err)
	}
	want := []string{
		`POST /interactions/1/a%2Fb/callback {"data":{"flags":64},"type":5}`,
		`POST /interactions/1/a%2Fb/callback {"type":6}`,
		`PATCH /webhooks/2/a%2Fb/messages/@original {"content":"Done","embeds":[],"components":[],"allowed_mentions":{"parse":[]}}`,
		`POST /interactions/1/a%2Fb/callback {"data":{"components":[{"component":{"custom_id":"kind","options":[{"label":"Audio","value":"audio","default":true}],"required":true,"type":3},"label":"Kind","type":18},` +
			`{"component":{"custom_id":"message","max_length":9,"placeholder":"Say","required":true,"style":2,"type":4},"label":"What","type":18}],"custom_id":"problem:1","title":"Report"},"type":9}`,
	}
	if strings.Join(asked, "\n") != strings.Join(want, "\n") {
		t.Fatal(strings.Join(asked, "\n"))
	}
}

func TestButtonsGoInRowsOfFive(t *testing.T) {
	buttons := []Button{{ID: "s", Label: "Statistics", Emoji: "📊", Style: ButtonSecondary}}
	for range 6 {
		buttons = append(buttons, Button{ID: "x", Label: "Stream", Style: ButtonPrimary})
	}
	rows := newMessage(Message{Buttons: buttons}).Rows
	if len(rows) != 2 || len(rows[0].Components) != 5 || len(rows[1].Components) != 2 {
		t.Fatal(rows)
	}
	buttons[3].NewRow = true
	if rows := newMessage(Message{Buttons: buttons}).Rows; len(rows) != 2 || len(rows[0].Components) != 3 || len(rows[1].Components) != 4 {
		t.Fatal(rows)
	}
	encoded, _ := json.Marshal(rows[0].Components[0])
	if string(encoded) != `{"type":2,"style":2,"label":"Statistics","emoji":{"name":"📊"},"custom_id":"s"}` {
		t.Fatal(string(encoded))
	}
}

func TestAMenuHasItsOwnRow(t *testing.T) {
	encoded, err := json.Marshal(newMessage(Message{Menus: []Menu{{ID: "seasons:1", Hint: "Choose", Most: 2, Choices: []Choice{{Label: "Season 1", Value: "1", About: "10 episodes"}, {Label: "Season 2", Value: "2"}}}},
		Buttons: []Button{{ID: "x", Label: "Request", Style: ButtonPrimary}}}).Rows)
	want := `[{"type":1,"components":[{"type":3,"custom_id":"seasons:1","placeholder":"Choose","min_values":1,"max_values":2,"options":[{"label":"Season 1","value":"1","description":"10 episodes"},{"label":"Season 2","value":"2"}]}]},` +
		`{"type":1,"components":[{"type":2,"style":1,"label":"Request","custom_id":"x"}]}]`
	if err != nil || string(encoded) != want {
		t.Fatal(string(encoded), err)
	}
}

func TestCommandsAndDirectMessages(t *testing.T) {
	var asked []string
	c := answering(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		asked = append(asked, r.Method+" "+r.URL.Path+" "+string(body))
		_, _ = w.Write([]byte(`{"id":"77"}`))
	})
	id, err := c.AddCommand(t.Context(), "2", "3", Command{Name: "request", About: "Ask", Words: []CommandWord{{Name: "movie", About: "Ask for a movie", Option: "title", OptionFor: "What", Longest: 80}}})
	if err != nil || id != "77" {
		t.Fatal(id, err)
	}
	if err := c.CheckCommand(t.Context(), "2", "3", id); err != nil {
		t.Fatal(err)
	}
	if err := c.RemoveCommand(t.Context(), "2", "3", id); err != nil {
		t.Fatal(err)
	}
	if channel, err := c.DirectChannel(t.Context(), "5"); err != nil || channel != "77" {
		t.Fatal(channel, err)
	}
	want := []string{
		`POST /applications/2/guilds/3/commands {"description":"Ask","name":"request","options":[{"description":"Ask for a movie","name":"movie","options":[{"description":"What","max_length":80,"name":"title","required":true,"type":3}],"type":1}],"type":1}`,
		`GET /applications/2/guilds/3/commands/77 `, `DELETE /applications/2/guilds/3/commands/77 `, `POST /users/@me/channels {"recipient_id":"5"}`,
	}
	if strings.Join(asked, "\n") != strings.Join(want, "\n") {
		t.Fatal(strings.Join(asked, "\n"))
	}
}
