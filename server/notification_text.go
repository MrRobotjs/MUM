package main

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Triggers are the events an agent can post. Each lists the parameters its
// title and message may use, the condition fields that apply to it, and the
// text used until the administrator writes their own.

const (
	triggerPlaybackStart  = "PLAYBACK_START"
	triggerPlaybackStop   = "PLAYBACK_STOP"
	triggerPlaybackPause  = "PLAYBACK_PAUSE"
	triggerPlaybackResume = "PLAYBACK_RESUME"
	triggerServerDown     = "SERVER_DOWN"
	triggerServerUp       = "SERVER_UP"
	triggerInvitationUsed = "INVITATION_USED"
)

type notificationTrigger struct {
	ID         string   `json:"id"`
	Group      string   `json:"group"`
	Label      string   `json:"label"`
	Note       string   `json:"note,omitempty"`
	Parameters []string `json:"parameters"`
	Fields     []string `json:"fields"`
	// Servers says which servers can send it: "playback" (those that report
	// playback), "any", or "" when it isn't tied to a server.
	Servers string `json:"servers"`
	Title   string `json:"default_title"`
	Message string `json:"default_message"`
}

var (
	playbackParameters   = []string{"user", "server", "full_title", "title", "show", "media_type", "library", "player", "platform", "play_method", "quality", "datetime"}
	playbackFields       = []string{"user", "media_type", "library", "play_method"}
	requestParameters    = []string{"full_title", "title", "year", "media_type", "requester", "reason", "seasons", "datetime"}
	serverParameters     = []string{"server", "datetime"}
	invitationParameters = []string{"user", "invitation", "servers", "datetime"}
	issueParameters      = []string{"number", "subject", "full_title", "title", "year", "media_type", "reporter", "problem", "message", "datetime"}
)

// notificationParameter is a name in {braces} that a message's text can use.
type notificationParameter struct {
	Name        string `json:"name"`
	Group       string `json:"group"`
	Description string `json:"description"`
	Note        string `json:"note,omitempty"` // possible values or an example
}

// notificationParameters is every trigger's parameters, grouped in the order
// the settings show them.
var notificationParameters = []notificationParameter{
	{Name: "server", Group: "General", Description: "The media server's name."},
	{Name: "datetime", Group: "General", Description: "The date and time it happened.", Note: "UTC, such as 2026-01-31 18:30 UTC"},
	{Name: "user", Group: "General", Description: "The person's name."},
	{Name: "full_title", Group: "Title", Description: "The full title.", Note: "with the show for an episode, or the year for a request or issue"},
	{Name: "title", Group: "Title", Description: "The title on its own.", Note: "the episode's name for an episode"},
	{Name: "show", Group: "Title", Description: "The show an episode belongs to.", Note: "or the album or series, when the server gives one"},
	{Name: "year", Group: "Title", Description: "The year the title came out."},
	{Name: "media_type", Group: "Title", Description: "The kind of media.", Note: "such as Movie, Episode or Track"},
	{Name: "library", Group: "Title", Description: "The library the title is in."},
	{Name: "player", Group: "Playback", Description: "The device or app it's playing on."},
	{Name: "platform", Group: "Playback", Description: "The player's platform.", Note: "such as Android"},
	{Name: "play_method", Group: "Playback", Description: "How it's being played.", Note: "Direct play, Direct stream or Transcode"},
	{Name: "quality", Group: "Playback", Description: "The video resolution.", Note: "such as 1080p"},
	{Name: "requester", Group: "Request", Description: "The person who asked for the title."},
	{Name: "reason", Group: "Request", Description: "Why the request was declined.", Note: "blank when no reason was given"},
	{Name: "seasons", Group: "Request", Description: "The requested seasons.", Note: "blank for a movie"},
	{Name: "number", Group: "Issue", Description: "The issue's number.", Note: "such as #12"},
	{Name: "subject", Group: "Issue", Description: "The issue's subject."},
	{Name: "reporter", Group: "Issue", Description: "The person who reported the issue."},
	{Name: "problem", Group: "Issue", Description: "The kind of problem and what it's about."},
	{Name: "message", Group: "Issue", Description: "What the person wrote."},
	{Name: "invitation", Group: "Invitation", Description: "The invitation's custom link name or number."},
	{Name: "servers", Group: "Invitation", Description: "The servers the person can now use."},
}

// notificationTriggers in the order the settings show them.
var notificationTriggers = []notificationTrigger{
	{ID: triggerPlaybackStart, Group: "Playback", Label: "Playback Start", Parameters: playbackParameters, Fields: playbackFields, Servers: "playback",
		Title: "{user} started playing", Message: "{full_title} on {server}\n{player} · {play_method}"},
	{ID: triggerPlaybackStop, Group: "Playback", Label: "Playback Stop", Parameters: playbackParameters, Fields: playbackFields, Servers: "playback",
		Title: "{user} stopped playing", Message: "{full_title} on {server}"},
	{ID: triggerPlaybackPause, Group: "Playback", Label: "Playback Pause", Parameters: playbackParameters, Fields: playbackFields, Servers: "playback",
		Note: "Seen when MUM next reads the server's activity.", Title: "{user} paused", Message: "{full_title} on {server}"},
	{ID: triggerPlaybackResume, Group: "Playback", Label: "Playback Resume", Parameters: playbackParameters, Fields: playbackFields, Servers: "playback",
		Note: "Seen when MUM next reads the server's activity.", Title: "{user} resumed", Message: "{full_title} on {server}"},
	{ID: triggerServerDown, Group: "Media server", Label: "Server Down", Parameters: serverParameters, Fields: []string{}, Servers: "any",
		Title: "{server} is down", Message: "MUM can't reach {server}."},
	{ID: triggerServerUp, Group: "Media server", Label: "Server Back Up", Parameters: serverParameters, Fields: []string{}, Servers: "any",
		Title: "{server} is back up", Message: "MUM can reach {server} again."},
	{ID: noticeRequestPending, Group: "Requests", Label: "Request Pending", Parameters: requestParameters, Fields: []string{"user", "media_type"},
		Title: "New request", Message: "{requester} asked for {full_title}."},
	{ID: noticeRequestApproved, Group: "Requests", Label: "Request Approved", Parameters: requestParameters, Fields: []string{"user", "media_type"},
		Title: "Request approved", Message: "{full_title} was approved and is on its way."},
	{ID: noticeRequestDeclined, Group: "Requests", Label: "Request Declined", Parameters: requestParameters, Fields: []string{"user", "media_type"},
		Title: "Request declined", Message: "{full_title} was declined. {reason}"},
	{ID: noticeRequestAvailable, Group: "Requests", Label: "Request Available", Parameters: requestParameters, Fields: []string{"user", "media_type"},
		Title: "Now available", Message: "{full_title} is ready to watch."},
	{ID: noticeRequestFailed, Group: "Requests", Label: "Request Failed", Parameters: requestParameters, Fields: []string{"user", "media_type"},
		Title: "Request failed", Message: "{full_title} ran into a problem with its Arr app. Retry or decline it on Requests."},
	{ID: noticeIssueOpened, Group: "Issues", Label: "Issue Reported", Parameters: issueParameters, Fields: []string{"user", "media_type"},
		Note: "Private issues include only their issue number.", Title: "Issue {number}: {subject}", Message: "{reporter} reported a problem: {problem}\n{message}"},
	{ID: triggerInvitationUsed, Group: "Invitations", Label: "Invitation Used", Parameters: invitationParameters, Fields: []string{"user"},
		Title: "{user} joined", Message: "{user} used the invitation {invitation} and can now use {servers}."},
}

func findTrigger(id string) (notificationTrigger, bool) {
	i := slices.IndexFunc(notificationTriggers, func(t notificationTrigger) bool { return t.ID == id })
	if i < 0 {
		return notificationTrigger{}, false
	}
	return notificationTriggers[i], true
}

// triggerOrder is a trigger's place in the settings list; unknown ones last.
func triggerOrder(id string) int {
	if i := slices.IndexFunc(notificationTriggers, func(t notificationTrigger) bool { return t.ID == id }); i >= 0 {
		return i
	}
	return len(notificationTriggers)
}

var parameterPattern = regexp.MustCompile(`\{([a-z_]+)\}`)

// templateParameterErrors lists the parameters in text that the trigger
// doesn't have, in the order they appear, each once.
func templateParameterErrors(trigger, text string) []string {
	known, _ := findTrigger(trigger)
	var bad []string
	for _, m := range parameterPattern.FindAllStringSubmatch(text, -1) {
		if !slices.Contains(known.Parameters, m[1]) && !slices.Contains(bad, m[1]) {
			bad = append(bad, m[1])
		}
	}
	return bad
}

// discordEscaper keeps a value's text as typed: characters Discord reads as
// formatting are escaped.
var discordEscaper = strings.NewReplacer(`\`, `\\`, `*`, `\*`, `_`, `\_`, `~`, `\~`, "`", "\\`", `|`, `\|`, `>`, `\>`, `[`, `\[`, `]`, `\]`)

// renderNotificationText fills the parameters in one pass, so a value is
// never read as a parameter itself, and cuts the result to limit
// characters.
func renderNotificationText(text string, values map[string]string, limit int) string {
	out := parameterPattern.ReplaceAllStringFunc(text, func(m string) string {
		return discordEscaper.Replace(values[m[1:len(m)-1]])
	})
	out = strings.TrimSpace(out)
	if utf8.RuneCountInString(out) > limit {
		runes := []rune(out)
		out = string(runes[:limit-1]) + "…"
	}
	return out
}
