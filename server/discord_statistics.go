package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"app/server/discordbot"
)

// The statistics behind the live message's Statistics button: what was played
// on the chosen servers, without saying who played it. Someone who linked
// their Discord account can also see their own.

const (
	discordBlue       = 0x5865f2
	discordTopTitles  = 3
	discordChartCells = 12
)

// discordPeriods are the periods to choose from, in days.
var discordPeriods = []int{7, 30, 90}

const discordPeriod = 30

type discordTitle struct {
	Name  string
	Plays int64
}

type discordStatistics struct {
	Plays, Seconds, People int64
	Top                    []discordTitle
	Weekdays               [7]int64 // Sunday first, as time.Weekday counts
}

// discordPlaysSQL are the plays since a time on a JSON list of servers, from
// both kinds of server that report activity. A play's title is its show or
// album when it has one.
var discordPlaysSQL = `(SELECT p.owner_uuid,p.service_uuid,p.at,p.seconds,CASE WHEN lower(p.media_type) IN ('episode','track','audio') THEN coalesce(p.parent_title,p.title) ELSE p.title END AS name
 FROM (SELECT h.server_id,h.owner_uuid,h.service_uuid,h.media_type,h.title,h.parent_title,h.first_seen_at AS at,` + mumWatchedSeconds + ` AS seconds FROM ` + recordedAndImportedPlays() + ` h
  UNION ALL SELECT im.server_id,(SELECT l.user_uuid FROM service_links l WHERE l.service_uuid=sa.uuid AND l.link_kind='owner'),coalesce(sa.uuid,'import:'||im.server_id||':'||im.account_id),
   im.media_type,im.title,NULL,im.viewed_at,coalesce(im.listened_seconds,0)
   FROM history_imports im JOIN media_servers s ON s.id=im.server_id LEFT JOIN service_accounts sa ON sa.server_id=im.server_id AND sa.external_user_id=im.account_id
   WHERE s.service_type IN (` + sqlList(importedActivity()) + `)) p
 WHERE p.at>=? AND p.server_id IN (SELECT value FROM json_each(?)))`

// readDiscordStatistics counts the plays on the servers, or only one person's
// own.
func readDiscordStatistics(ctx context.Context, tx *sql.Tx, servers []liveServer, person string, since time.Time, zone *time.Location) (discordStatistics, error) {
	var out discordStatistics
	ids := []int64{}
	for _, server := range servers {
		ids = append(ids, server.ID)
	}
	chosen, err := json.Marshal(ids)
	if err != nil {
		return out, err
	}
	from, args := ` FROM `+discordPlaysSQL+` h WHERE 1=1`, []any{utcTimestamp(since), string(chosen)}
	if person != "" {
		from += ` AND ` + activityOwnHistory
		args = append(args, person, person)
	}
	if err := tx.QueryRowContext(ctx, `SELECT count(*),coalesce(sum(h.seconds),0),count(DISTINCT coalesce(h.owner_uuid,h.service_uuid))`+from, args...).Scan(&out.Plays, &out.Seconds, &out.People); err != nil {
		return out, err
	}
	titles, err := tx.QueryContext(ctx, `SELECT min(h.name),count(*)`+from+` AND coalesce(h.name,'')<>'' GROUP BY lower(h.name) ORDER BY 2 DESC,1 LIMIT `+strconv.Itoa(discordTopTitles), args...)
	if err != nil {
		return out, err
	}
	defer titles.Close()
	for titles.Next() {
		var title discordTitle
		if err := titles.Scan(&title.Name, &title.Plays); err != nil {
			return out, err
		}
		out.Top = append(out.Top, title)
	}
	if err := titles.Err(); err != nil {
		return out, err
	}
	times, err := tx.QueryContext(ctx, `SELECT `+zoneQuarterColumns("h.at")+`,count(*)`+from+` GROUP BY 1,2`, args...)
	if err != nil {
		return out, err
	}
	defer times.Close()
	for times.Next() {
		var hour string
		var quarter, plays int64
		if err := times.Scan(&hour, &quarter, &plays); err != nil {
			return out, err
		}
		at, err := zoneQuarter(hour, quarter, zone)
		if err != nil {
			return out, err
		}
		out.Weekdays[at.Weekday()] += plays
	}
	return out, times.Err()
}

func discordPlayedTime(seconds int64) string {
	if seconds < 3600 {
		return livePlural(seconds/60, "minute", "minutes")
	}
	return livePlural((seconds+1800)/3600, "hour", "hours")
}

func discordWeekdayChart(plays [7]int64) string {
	most := max(plays[0], plays[1], plays[2], plays[3], plays[4], plays[5], plays[6])
	lines := []string{}
	for i := range 7 {
		day := time.Weekday((i + 1) % 7) // Monday first
		cells := 0
		if plays[day] > 0 {
			cells = int(max(plays[day]*discordChartCells/most, 1))
		}
		lines = append(lines, fmt.Sprintf("%s %s %s", day.String()[:3], strings.Repeat("▓", cells)+strings.Repeat("░", discordChartCells-cells), liveCount(plays[day])))
	}
	return liveBlock(lines...)
}

func discordStatisticsEmbed(statistics discordStatistics, days int, own bool) *discordbot.Embed {
	embed := &discordbot.Embed{Title: fmt.Sprintf("Last %d days", days), Color: discordBlue}
	if own {
		embed.Title = fmt.Sprintf("Your last %d days", days)
	}
	if statistics.Plays == 0 {
		embed.Description = "Nothing was played."
		return embed
	}
	embed.Fields = append(embed.Fields, discordbot.Field{Name: "Plays", Value: liveCount(statistics.Plays), Inline: true}, discordbot.Field{Name: "Time played", Value: discordPlayedTime(statistics.Seconds), Inline: true})
	if !own {
		embed.Fields = append(embed.Fields, discordbot.Field{Name: "People", Value: liveCount(statistics.People), Inline: true})
	}
	lines := []string{}
	for i, title := range statistics.Top {
		lines = append(lines, fmt.Sprintf("%d. %s, %s", i+1, liveText(title.Name), livePlural(title.Plays, "play", "plays")))
	}
	if len(lines) > 0 {
		embed.Fields = append(embed.Fields, discordbot.Field{Name: "Most played", Value: liveLines(lines)})
	}
	embed.Fields = append(embed.Fields, discordbot.Field{Name: "Plays by weekday", Value: discordWeekdayChart(statistics.Weekdays)})
	return embed
}

// discordStatisticsButtons switch the period, and between everyone's plays and
// one's own.
func discordStatisticsButtons(days int, own bool) []discordbot.Button {
	action, other, label := pressStatistics, pressOwnStatistics, "My statistics"
	if own {
		action, other, label = pressOwnStatistics, pressStatistics, "Everyone"
	}
	buttons := []discordbot.Button{}
	for _, period := range discordPeriods {
		style := discordbot.ButtonSecondary
		if period == days {
			style = discordbot.ButtonPrimary
		}
		buttons = append(buttons, discordbot.Button{ID: pressID(action, int64(period)), Label: fmt.Sprintf("%d days", period), Style: style})
	}
	return append(buttons, discordbot.Button{ID: pressID(other, int64(days)), Label: label, Style: discordbot.ButtonSecondary})
}
