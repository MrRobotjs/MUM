package main

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Triggers are the events an agent can post. Each lists the placeholders its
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
	ID           string   `json:"id"`
	Group        string   `json:"group"`
	Label        string   `json:"label"`
	Note         string   `json:"note,omitempty"`
	Placeholders []string `json:"placeholders"`
	Fields       []string `json:"fields"`
	// Servers says which servers can send it: "playback" (those that report
	// playback), "any", or "" when it isn't tied to a server.
	Servers string `json:"servers"`
	Title   string `json:"default_title"`
	Message string `json:"default_message"`
}

var (
	playbackPlaceholders   = []string{"user", "server", "full_title", "title", "show", "media_type", "library", "player", "platform", "play_method", "quality", "datetime"}
	playbackFields         = []string{"user", "media_type", "library", "play_method"}
	requestPlaceholders    = []string{"full_title", "title", "year", "media_type", "requester", "reason", "seasons", "link", "datetime"}
	serverPlaceholders     = []string{"server", "datetime"}
	invitationPlaceholders = []string{"user", "invitation", "servers", "datetime"}
	issuePlaceholders      = []string{"number", "subject", "full_title", "title", "year", "media_type", "reporter", "problem", "message", "link", "datetime"}
)

// notificationTriggers in the order the settings show them.
var notificationTriggers = []notificationTrigger{
	{ID: triggerPlaybackStart, Group: "Playback", Label: "Playback Start", Placeholders: playbackPlaceholders, Fields: playbackFields, Servers: "playback",
		Title: "{user} started playing", Message: "{full_title} on {server}\n{player} · {play_method}"},
	{ID: triggerPlaybackStop, Group: "Playback", Label: "Playback Stop", Placeholders: playbackPlaceholders, Fields: playbackFields, Servers: "playback",
		Title: "{user} stopped playing", Message: "{full_title} on {server}"},
	{ID: triggerPlaybackPause, Group: "Playback", Label: "Playback Pause", Placeholders: playbackPlaceholders, Fields: playbackFields, Servers: "playback",
		Note: "Seen when MUM next reads the server's activity.", Title: "{user} paused", Message: "{full_title} on {server}"},
	{ID: triggerPlaybackResume, Group: "Playback", Label: "Playback Resume", Placeholders: playbackPlaceholders, Fields: playbackFields, Servers: "playback",
		Note: "Seen when MUM next reads the server's activity.", Title: "{user} resumed", Message: "{full_title} on {server}"},
	{ID: triggerServerDown, Group: "Media server", Label: "Server Down", Placeholders: serverPlaceholders, Fields: []string{}, Servers: "any",
		Title: "{server} is down", Message: "MUM can't reach {server}."},
	{ID: triggerServerUp, Group: "Media server", Label: "Server Back Up", Placeholders: serverPlaceholders, Fields: []string{}, Servers: "any",
		Title: "{server} is back up", Message: "MUM can reach {server} again."},
	{ID: noticeRequestPending, Group: "Requests", Label: "Request Pending", Placeholders: requestPlaceholders, Fields: []string{"user", "media_type"},
		Title: "New request", Message: "{requester} asked for {full_title}."},
	{ID: noticeRequestApproved, Group: "Requests", Label: "Request Approved", Placeholders: requestPlaceholders, Fields: []string{"user", "media_type"},
		Title: "Request approved", Message: "{full_title} was approved and is on its way."},
	{ID: noticeRequestDeclined, Group: "Requests", Label: "Request Declined", Placeholders: requestPlaceholders, Fields: []string{"user", "media_type"},
		Title: "Request declined", Message: "{full_title} was declined. {reason}"},
	{ID: noticeRequestAvailable, Group: "Requests", Label: "Request Available", Placeholders: requestPlaceholders, Fields: []string{"user", "media_type"},
		Title: "Now available", Message: "{full_title} is ready to watch."},
	{ID: noticeRequestFailed, Group: "Requests", Label: "Request Failed", Placeholders: requestPlaceholders, Fields: []string{"user", "media_type"},
		Title: "Request not sent", Message: "{full_title} couldn't be sent to Radarr or Sonarr. Retry or decline it on Requests."},
	{ID: noticeIssueOpened, Group: "Issues", Label: "Issue Reported", Placeholders: issuePlaceholders, Fields: []string{"user", "media_type"},
		Note: "Private issues include only their issue number and a link when configured.", Title: "Issue {number}: {subject}", Message: "{reporter} reported a problem: {problem}\n{message}"},
	{ID: triggerInvitationUsed, Group: "Invitations", Label: "Invitation Used", Placeholders: invitationPlaceholders, Fields: []string{"user"},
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

var placeholderPattern = regexp.MustCompile(`\{([a-z_]+)\}`)

// templatePlaceholderErrors lists the placeholders in text that the trigger
// doesn't have, in the order they appear, each once.
func templatePlaceholderErrors(trigger, text string) []string {
	known, _ := findTrigger(trigger)
	var bad []string
	for _, m := range placeholderPattern.FindAllStringSubmatch(text, -1) {
		if !slices.Contains(known.Placeholders, m[1]) && !slices.Contains(bad, m[1]) {
			bad = append(bad, m[1])
		}
	}
	return bad
}

// discordEscaper keeps a value's text as typed: characters Discord reads as
// formatting are escaped.
var discordEscaper = strings.NewReplacer(`\`, `\\`, `*`, `\*`, `_`, `\_`, `~`, `\~`, "`", "\\`", `|`, `\|`, `>`, `\>`, `[`, `\[`, `]`, `\]`)

// renderNotificationText fills the placeholders in one pass, so a value is
// never read as a placeholder itself, and cuts the result to limit
// characters.
func renderNotificationText(text string, values map[string]string, limit int) string {
	out := placeholderPattern.ReplaceAllStringFunc(text, func(m string) string {
		return discordEscaper.Replace(values[m[1:len(m)-1]])
	})
	out = strings.TrimSpace(out)
	if utf8.RuneCountInString(out) > limit {
		runes := []rune(out)
		out = string(runes[:limit-1]) + "…"
	}
	return out
}
