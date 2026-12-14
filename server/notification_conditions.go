package main

import (
	"errors"
	"regexp"
	"slices"
	"strings"
)

// notificationEvent is one thing that happened, with what conditions test
// and what the text shows.
type notificationEvent struct {
	IssueID      int64
	PrivateIssue bool
	Trigger      string
	Values       map[string]string // placeholder values
	Person       string            // MUM account UUID, when known
	Account      string            // server account UUID, when known
	ServerID     int64             // media server, for playback and server events
	ServiceType  string            // that server's service type
	MediaType    string
	Library      string
	PlayMethod   string
	URL          string // the embed's link, when there is one
	Thumbnail    string // the embed's picture, when there is one
}

type conditionOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// conditionField is a detail conditions can test. Fields with Options take
// only those values; Text fields take any text and may use "contains".
type conditionField struct {
	ID      string            `json:"id"`
	Label   string            `json:"label"`
	Text    bool              `json:"text,omitempty"`
	Options []conditionOption `json:"options,omitempty"`
}

var conditionFields = []conditionField{
	{ID: "user", Label: "User"},
	{ID: "media_type", Label: "Media type", Options: []conditionOption{
		{"movie", "Movie"}, {"episode", "Episode"}, {"tv", "TV show (request)"}, {"track", "Track"}, {"audiobook", "Audiobook"},
		{"podcast", "Podcast"}, {"book", "Book"}, {"comic", "Comic"}, {"manga", "Manga"}, {"video", "Video"},
	}},
	{ID: "library", Label: "Library", Text: true},
	{ID: "play_method", Label: "Play method", Options: []conditionOption{{"direct_play", "Direct play"}, {"direct_stream", "Direct stream"}, {"transcode", "Transcode"}}},
}

const maxConditions = 20

var (
	errInvalidConditions = errors.New("invalid conditions")
	conditionUser        = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)
)

// validateConditions checks the rows an administrator saved.
func validateConditions(conds []destinationCondition) error {
	if len(conds) > maxConditions {
		return errInvalidConditions
	}
	for _, c := range conds {
		i := slices.IndexFunc(conditionFields, func(f conditionField) bool { return f.ID == c.Field })
		if i < 0 || c.Value == "" || len(c.Value) > 256 || (c.Operator != "is" && c.Operator != "is_not" && c.Operator != "contains") {
			return errInvalidConditions
		}
		field := conditionFields[i]
		if c.Operator == "contains" && !field.Text {
			return errInvalidConditions
		}
		switch {
		case field.Options != nil && !slices.ContainsFunc(field.Options, func(o conditionOption) bool { return o.Value == c.Value }):
			return errInvalidConditions
		case field.ID == "user" && !conditionUser.MatchString(c.Value):
			return errInvalidConditions
		}
	}
	return nil
}

// conditionsMatch says whether an event passes an destination's conditions.
// Conditions on a detail the event's trigger doesn't have are left out; with
// none left, it passes.
func conditionsMatch(conds []destinationCondition, matchAll bool, ev notificationEvent) bool {
	trigger, _ := findTrigger(ev.Trigger)
	applied, passed := 0, 0
	for _, c := range conds {
		if !slices.Contains(trigger.Fields, c.Field) {
			continue
		}
		applied++
		if conditionHolds(c, ev) {
			passed++
		}
	}
	if applied == 0 {
		return true
	}
	if matchAll {
		return passed == applied
	}
	return passed > 0
}

func conditionHolds(c destinationCondition, ev notificationEvent) bool {
	var is bool
	switch c.Field {
	case "user":
		is = c.Value == ev.Person || c.Value == ev.Account
	case "media_type":
		is = c.Value == ev.MediaType
	case "play_method":
		is = c.Value == ev.PlayMethod
	case "library":
		if c.Operator == "contains" {
			return strings.Contains(strings.ToLower(ev.Library), strings.ToLower(c.Value))
		}
		is = strings.EqualFold(c.Value, ev.Library)
	}
	if c.Operator == "is_not" {
		return !is
	}
	return is
}
