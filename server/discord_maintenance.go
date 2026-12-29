package main

import (
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"app/server/discordbot"
)

// While servers are under maintenance, Discord shows that instead of whether
// they are online, with the reason and when they should be back. It is over
// when someone turns it off or at its end, so a server that is still away
// then shows as offline again.

const (
	maintenanceReasonLimit = 200
	maintenanceLongest     = 366 * 24 * time.Hour
	maintenanceIcon        = "🛠️"
)

type discordMaintenanceView struct {
	Enabled bool    `json:"enabled"`
	Servers []int64 `json:"servers"`
	Reason  string  `json:"reason"`
	EndsAt  *string `json:"ends_at"`
}

type discordMaintenanceInput struct {
	Enabled bool    `json:"enabled"`
	Servers []int64 `json:"servers"`
	Reason  string  `json:"reason"`
	EndsAt  *string `json:"ends_at"`
}

// underMaintenance reports whether maintenance is on and not over yet.
func (s discordBotSettings) underMaintenance(now time.Time) bool {
	return s.Maintenance && (!s.MaintenanceEnds.Valid || s.MaintenanceEnds.Int64 > now.Unix())
}

// checkDiscordMaintenance reads what was sent into the settings to save.
func checkDiscordMaintenance(w http.ResponseWriter, input discordMaintenanceInput, before discordBotSettings, now time.Time) (s discordBotSettings, ok bool) {
	refuse := func(message string) (discordBotSettings, bool) {
		fail(w, 400, "INVALID_DISCORD_MAINTENANCE", message)
		return s, false
	}
	s.Maintenance, s.MaintenanceReason = input.Enabled, strings.Join(strings.Fields(input.Reason), " ")
	if utf8.RuneCountInString(s.MaintenanceReason) > maintenanceReasonLimit || len(input.Servers) > discordBotChoices {
		return refuse("The reason for the maintenance can have up to 200 characters")
	}
	if !input.Enabled {
		return s, true
	}
	if len(input.Servers) == 0 {
		return refuse("Choose which media servers are under maintenance")
	}
	if input.EndsAt == nil {
		return s, true
	}
	end, err := time.Parse(time.RFC3339, *input.EndsAt)
	if err != nil || end.After(now.Add(maintenanceLongest)) {
		return refuse("The end of the maintenance has to be a date within a year")
	}
	if !end.After(now) {
		if before.MaintenanceEnds.Valid && before.MaintenanceEnds.Int64 == end.Unix() {
			// It ended while the page was open.
			s.Maintenance = false
			return s, true
		}
		return refuse("The end of the maintenance has already passed. Choose a later one.")
	}
	s.MaintenanceEnds.Int64, s.MaintenanceEnds.Valid = end.Unix(), true
	return s, true
}

// maintenanceField tells what is going on, or has no value when none of the
// servers is under maintenance.
func maintenanceField(s discordBotSettings, servers []liveServer) discordbot.Field {
	field := discordbot.Field{Name: maintenanceIcon + " Maintenance"}
	names, more := []string{}, 0
	for _, server := range servers {
		switch {
		case !server.Maintenance:
		case len(names) < 5:
			names = append(names, liveText(server.Name))
		default:
			more++
		}
	}
	if len(names) == 0 {
		return field
	}
	field.Value = "**" + strings.Join(names, ", ") + "**"
	if more > 0 {
		field.Value += " and " + strconv.Itoa(more) + " more"
	}
	if s.MaintenanceReason != "" {
		field.Value += "\n" + liveMarkdown.Replace(s.MaintenanceReason)
	}
	if s.MaintenanceEnds.Valid {
		// Everyone sees this in their own time zone.
		at := strconv.FormatInt(s.MaintenanceEnds.Int64, 10)
		field.Value += "\nExpected back <t:" + at + ":R>, <t:" + at + ":f>"
	}
	return field
}
