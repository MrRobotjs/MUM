package main

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"slices"
	"strconv"
	"time"

	"app/server/discordbot"
)

// Statistics channels are locked channels in Discord's sidebar whose names
// carry a number, such as "Streams: 2". MUM makes them, renames them when the
// number changes and removes them when they are no longer wanted. It only
// touches channels it made itself. Everyone in the Discord server can read
// them, so they never say who or what is playing.

const (
	layoutOneCategory = "one_category"
	layoutPerServer   = "per_server"

	// Discord allows a channel two new names in ten minutes.
	channelRenameEvery = 10 * time.Minute
	// channelCheckEvery is how often MUM looks whether someone deleted one.
	channelCheckEvery = 10 * time.Minute
	// categoryChannels is how many channels Discord allows in a category.
	categoryChannels = 50
	// channelPatience is the longest wait Discord may ask for within a round.
	channelPatience = 5 * time.Second
)

type statisticsChannelShows struct {
	Status        bool `json:"status"`
	Streams       bool `json:"streams"`
	Transcoding   bool `json:"transcoding"`
	Bandwidth     bool `json:"bandwidth"`
	LibraryTotals bool `json:"library_totals"`
}

// asLive is what has to be read for them.
func (s statisticsChannelShows) asLive() liveMessageShows {
	return liveMessageShows{Status: s.Status, Streams: s.Streams, Transcoding: s.Transcoding, Bandwidth: s.Bandwidth, LibraryTotals: s.LibraryTotals}
}

// statisticsPlace is one channel or category there should be. Its key stays
// the same whatever the number is.
type statisticsPlace struct {
	Key, Name string
	// Category is the key of the category it is in; empty for a category.
	Category string
	Position int
}

// statisticsPlaces lists every category followed by its channels.
func statisticsPlaces(layout string, shows statisticsChannelShows, snapshot liveSnapshot) []statisticsPlace {
	places := []statisticsPlace{}
	add := func(key, name string, servers []liveServer, streams []liveStream) {
		channels := []statisticsPlace{}
		channel := func(part, name string) {
			channels = append(channels, statisticsPlace{Key: key + "/" + part, Name: name, Category: key, Position: len(channels)})
		}
		if shows.Status {
			for _, server := range servers {
				label := "Status"
				if layout == layoutOneCategory {
					label = liveClean(server.Name)
				}
				icon, state := "🔴", "Offline"
				if server.Maintenance {
					icon, state = maintenanceIcon, "Maintenance"
				} else if !server.Online.Valid {
					icon, state = "⚪", "Not checked yet"
				} else if server.Online.Bool {
					icon, state = "🟢", "Online"
				}
				channel("status/"+strconv.FormatInt(server.ID, 10), icon+" "+label+": "+state)
			}
		}
		var transcoding, bits int64
		for _, stream := range streams {
			if stream.Transcoding {
				transcoding++
			}
			bits += stream.Bitrate
		}
		if shows.Streams {
			channel("streams", "▶️ Streams: "+liveCount(int64(len(streams))))
		}
		if shows.Transcoding {
			channel("transcoding", "🔄 Transcoding: "+liveCount(transcoding))
		}
		if shows.Bandwidth {
			channel("bandwidth", "📶 Bandwidth: "+liveCount((bits+500_000)/1_000_000)+" Mbps")
		}
		if shows.LibraryTotals {
			for _, server := range servers {
				for _, library := range server.Libraries {
					channel("library/"+strconv.FormatInt(library.ID, 10), liveKindIcon(library.Kind)+" "+liveClean(library.Name)+": "+liveCount(library.Items))
				}
			}
		}
		if len(channels) > 0 {
			places = append(places, statisticsPlace{Key: key, Name: name})
			places = append(places, channels[:min(len(channels), categoryChannels)]...)
		}
	}
	if layout == layoutOneCategory {
		if len(snapshot.Servers) > 0 {
			add("all", "📊 Media servers", snapshot.Servers, snapshot.Streams)
		}
		return places
	}
	for _, server := range snapshot.Servers {
		streams := slices.DeleteFunc(slices.Clone(snapshot.Streams), func(s liveStream) bool { return s.serverID != server.ID })
		add("server/"+strconv.FormatInt(server.ID, 10), "📊 "+liveClean(server.Name), []liveServer{server}, streams)
	}
	return places
}

// madeChannel is a channel or category MUM made.
type madeChannel struct {
	Place, Guild, ID, Name string
	Category               bool
	Renamed                time.Time
}

func (s *Store) madeChannels(ctx context.Context) ([]madeChannel, error) {
	// Channels come before their categories, the order to delete them in.
	rows, err := s.reader.QueryContext(ctx, "SELECT place,guild_id,channel_id,is_category,name,renamed_at FROM discord_statistics_channels ORDER BY is_category,place")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	made := []madeChannel{}
	for rows.Next() {
		var one madeChannel
		var renamed string
		if err := rows.Scan(&one.Place, &one.Guild, &one.ID, &one.Category, &one.Name, &renamed); err != nil {
			return nil, err
		}
		one.Renamed, _ = time.Parse(time.RFC3339Nano, renamed)
		made = append(made, one)
	}
	return made, rows.Err()
}

func (s *Store) keepMadeChannel(ctx context.Context, m madeChannel) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO discord_statistics_channels(place,guild_id,channel_id,is_category,name,renamed_at) VALUES(?,?,?,?,?,?)
		 ON CONFLICT(place) DO UPDATE SET guild_id=excluded.guild_id,channel_id=excluded.channel_id,name=excluded.name,renamed_at=excluded.renamed_at`, m.Place, m.Guild, m.ID, m.Category, m.Name, utcTimestamp(m.Renamed))
		return err
	})
}

func (s *Store) forgetMadeChannel(ctx context.Context, id string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "DELETE FROM discord_statistics_channels WHERE channel_id=?", id)
		return err
	})
}

// patiently makes a call again when Discord only asks to wait a moment.
func patiently(ctx context.Context, call func() error) error {
	for {
		err := call()
		refused, ok := errors.AsType[*discordbot.Refused](err)
		if !ok || refused.Wait == 0 || refused.Wait > channelPatience {
			return err
		}
		timer := time.NewTimer(refused.Wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return err
		case <-timer.C:
		}
	}
}

func channelGone(err error) bool {
	refused, ok := errors.AsType[*discordbot.Refused](err)
	return ok && refused.Status == 404 && refused.Code == discordbot.UnknownChannel
}

// updateStatisticsChannels makes the channels match what is chosen. With check
// it also replaces those someone deleted in Discord.
func (a *App) updateStatisticsChannels(ctx context.Context, client *discordbot.Client, s discordBotSettings, now time.Time, check bool) error {
	places := []statisticsPlace{}
	if s.Enabled && s.ChannelsEnabled {
		snapshot, err := a.readLiveSnapshot(ctx, statisticsChannelChoices, s.ChannelShows.asLive(), false, now)
		if err != nil {
			return err
		}
		places = statisticsPlaces(s.ChannelsLayout, s.ChannelShows, snapshot)
	}
	made, err := a.store.madeChannels(ctx)
	if err != nil {
		return err
	}
	have := map[string]madeChannel{}
	for _, one := range made {
		if one.Guild == s.ChannelsGuildID && slices.ContainsFunc(places, func(p statisticsPlace) bool { return p.Key == one.Place }) {
			have[one.Place] = one
			continue
		}
		if err := patiently(ctx, func() error { return client.DeleteChannel(ctx, one.ID) }); err != nil && !channelGone(err) {
			return err
		}
		if err := a.store.forgetMadeChannel(ctx, one.ID); err != nil {
			return err
		}
	}
	if len(places) == 0 {
		return nil
	}
	var there []discordbot.Channel
	if check || slices.ContainsFunc(places, func(p statisticsPlace) bool { return have[p.Key].ID == "" }) {
		if err := patiently(ctx, func() (err error) { there, err = client.AllChannels(ctx, s.ChannelsGuildID); return err }); err != nil {
			return err
		}
		for place, one := range have {
			if !slices.ContainsFunc(there, func(c discordbot.Channel) bool { return c.ID == one.ID }) {
				if err := a.store.forgetMadeChannel(ctx, one.ID); err != nil {
					return err
				}
				delete(have, place)
			}
		}
	}
	bot := ""
	newCategories := map[string]bool{}
	for _, place := range places {
		one, exists := have[place.Key]
		if !exists {
			if bot == "" {
				if err := patiently(ctx, func() (err error) { bot, err = client.Me(ctx); return err }); err != nil {
					return err
				}
			}
			one, err = a.makeStatisticsChannel(ctx, client, s.ChannelsGuildID, bot, place, have, there)
			if err != nil {
				return err
			}
			have[place.Key] = one
			newCategories[place.Key] = place.Category == ""
			continue
		}
		if newCategories[place.Category] {
			// The category was deleted in Discord, which leaves its channels loose.
			if err := patiently(ctx, func() error { return client.MoveChannel(ctx, one.ID, have[place.Category].ID) }); err != nil && !channelGone(err) {
				return err
			}
		}
		if one.Name == place.Name || now.Sub(one.Renamed) < channelRenameEvery {
			continue
		}
		err := client.RenameChannel(ctx, one.ID, place.Name)
		if channelGone(err) {
			if err := a.store.forgetMadeChannel(ctx, one.ID); err != nil {
				return err
			}
			continue // made again next time
		}
		if refused, ok := errors.AsType[*discordbot.Refused](err); ok && refused.Wait > 0 {
			// Only this channel has had its new names; it keeps the old one.
			err = nil
		} else if err == nil {
			one.Name = place.Name
		}
		if err != nil {
			return err
		}
		one.Renamed = now
		if err := a.store.keepMadeChannel(ctx, one); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) makeStatisticsChannel(ctx context.Context, client *discordbot.Client, guild, bot string, place statisticsPlace, have map[string]madeChannel, there []discordbot.Channel) (madeChannel, error) {
	made := madeChannel{Place: place.Key, Guild: guild, Name: place.Name, Category: place.Category == ""}
	wanted := discordbot.NewChannel{Name: place.Name, Category: made.Category, Parent: have[place.Category].ID, Position: place.Position, Overwrites: discordbot.Locked(guild, bot)}
	for _, channel := range there {
		if channel.ID == wanted.Parent && !made.Category {
			// Whoever may see the category now may see the new channel too.
			wanted.Overwrites = channel.Overwrites
		}
		ours := slices.ContainsFunc(slices.Collect(maps.Values(have)), func(m madeChannel) bool { return m.ID == channel.ID })
		if !made.Category && !ours && channel.ParentID == wanted.Parent && channel.Name == place.Name {
			// An answer that got lost: the channel is there already.
			made.ID = channel.ID
		}
	}
	if made.ID == "" {
		err := patiently(ctx, func() (err error) { made.ID, err = client.CreateChannel(ctx, guild, wanted); return err })
		if err != nil {
			return made, err
		}
	}
	// It is noted even when MUM is stopping, or it would stay in Discord.
	return made, a.store.keepMadeChannel(context.WithoutCancel(ctx), made)
}

// refreshStatisticsChannels does one round and notes how it went. It answers
// when the next round may be, zero for any time.
func (a *App) refreshStatisticsChannels(ctx context.Context, client *discordbot.Client, s discordBotSettings, now time.Time, check bool) time.Time {
	ctx, cancel := context.WithTimeout(ctx, liveMessageTimeout)
	defer cancel()
	err := a.updateStatisticsChannels(ctx, client, s, now, check)
	if refused, ok := errors.AsType[*discordbot.Refused](err); ok && refused.Wait > 0 {
		return now.Add(refused.Wait)
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return time.Time{} // it goes on where it was next time
	}
	problem := discordProblem(err)
	if problem == discordChannelGone {
		problem = discordNoAccess
	}
	if before := a.discordBot.channelsResult(problem); problem != "" && problem != before {
		a.logger.Warn("Could not update the Discord statistics channels", "problem", problem, "error", err)
	}
	return time.Time{}
}

// removeStatisticsChannels takes down every channel MUM made. Discord may
// refuse the bot for good; then someone has to delete them there.
func (a *App) removeStatisticsChannels(ctx context.Context, client *discordbot.Client) {
	made, err := a.store.madeChannels(ctx)
	if err != nil || len(made) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, liveMessageTimeout)
	defer cancel()
	err = a.updateStatisticsChannels(ctx, client, discordBotSettings{}, time.Now(), false)
	if err == nil {
		return
	}
	refused, isRefused := errors.AsType[*discordbot.Refused](err)
	if errors.Is(err, discordbot.ErrToken) || isRefused && refused.Wait == 0 {
		a.logger.Warn("Could not remove the Discord statistics channels. Delete them in Discord.", "problem", discordProblem(err))
		for _, one := range made {
			if err := a.store.forgetMadeChannel(ctx, one.ID); err != nil {
				return
			}
		}
	}
}
