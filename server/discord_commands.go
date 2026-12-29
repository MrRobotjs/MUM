package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"app/server/discordbot"
)

// The bot's commands in Discord. They offer only the kinds of titles that can
// be requested now, so they change along with MUM's settings.

type discordKeptCommand struct {
	name, id, guild string
	// offers is the command as Discord got it.
	offers string
}

func readDiscordCommands(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}) ([]discordKeptCommand, error) {
	rows, err := q.QueryContext(ctx, "SELECT name,command_id,guild_id,offers FROM discord_commands ORDER BY name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	commands := []discordKeptCommand{}
	for rows.Next() {
		var c discordKeptCommand
		if err := rows.Scan(&c.name, &c.id, &c.guild, &c.offers); err != nil {
			return nil, err
		}
		commands = append(commands, c)
	}
	return commands, rows.Err()
}

// discordCommands are the commands there should be now.
func discordCommands(s discordBotSettings, feature discoverSettings) []discordbot.Command {
	request := discordbot.Command{Name: discordRequestCommand, About: "Ask for a movie, a show or an album"}
	issue := discordbot.Command{Name: discordIssueCommand, About: "Report a problem with a movie, a show or an album"}
	for _, one := range discordWords {
		word := discordbot.CommandWord{Name: one.word, Option: one.option, OptionFor: one.about, Longest: discordTextLongest}
		if feature.allows(one.mediaType) {
			word.About = "Ask for " + discordArticle(one.mediaType)
			request.Words = append(request.Words, word)
		}
		if feature.Enabled && s.IssuesEnabled {
			word.About = "Report a problem with " + discordArticle(one.mediaType)
			issue.Words = append(issue.Words, word)
		}
	}
	commands := []discordbot.Command{}
	for _, command := range []discordbot.Command{request, issue} {
		if len(command.Words) > 0 {
			commands = append(commands, command)
		}
	}
	return commands
}

// discordArticle is one title of a kind, as in a movie or an album.
func discordArticle(mediaType string) string {
	if mediaType == "album" {
		return "an album"
	}
	return "a " + mediaTypeWords[mediaType].One
}

// keepDiscordCommands adds the commands that are missing or changed and takes
// away the others. With check it also asks Discord whether they are there.
func (a *App) keepDiscordCommands(ctx context.Context, client *discordbot.Client, s discordBotSettings, check bool) error {
	feature, err := readDiscoverSettings(ctx, a.store.reader)
	if err != nil {
		return err
	}
	kept, err := readDiscordCommands(ctx, a.store.reader)
	if err != nil {
		return err
	}
	wanted, there := map[string]string{}, map[string]bool{}
	commands := discordCommands(s, feature)
	for _, command := range commands {
		offers, err := json.Marshal(command)
		if err != nil {
			return err
		}
		wanted[command.Name] = string(offers)
	}
	for _, one := range kept {
		if wanted[one.name] == "" || one.guild != s.RequestsGuildID {
			if err := client.RemoveCommand(ctx, s.ApplicationID, one.guild, one.id); discordStops(err) {
				return err
			}
			if err := a.store.forgetDiscordCommand(ctx, one.name); err != nil {
				return err
			}
			continue
		}
		if one.offers != wanted[one.name] {
			continue
		}
		there[one.name] = true
		if check {
			err := client.CheckCommand(ctx, s.ApplicationID, one.guild, one.id)
			if refused, ok := errors.AsType[*discordbot.Refused](err); ok && refused.Status == 404 {
				there[one.name] = false
			} else if err != nil {
				return err
			}
		}
	}
	for _, command := range commands {
		if there[command.Name] {
			continue
		}
		// This also replaces a command of the same name.
		id, err := client.AddCommand(ctx, s.ApplicationID, s.RequestsGuildID, command)
		if err != nil {
			return err
		}
		if err := a.store.write(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, "INSERT INTO discord_commands(name,command_id,guild_id,offers) VALUES(?,?,?,?) ON CONFLICT(name) DO UPDATE SET command_id=excluded.command_id,guild_id=excluded.guild_id,offers=excluded.offers",
				command.Name, id, s.RequestsGuildID, wanted[command.Name])
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) forgetDiscordCommand(ctx context.Context, name string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "DELETE FROM discord_commands WHERE name=?", name)
		return err
	})
}
