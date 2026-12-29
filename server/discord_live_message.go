package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"

	"app/server/arrapps/arrapp"
	"app/server/discordbot"
)

// What the Discord live message says. It is read by everyone in its channel,
// so it holds only the servers, libraries and statistics that were chosen. It
// never holds addresses, places or the names people gave their devices, and
// MUM names only when that was turned on.

const (
	liveGreen = 0x23a55a
	liveAmber = 0xf0b232
	// Discord allows 25 fields of 1,024 characters and 6,000 in all.
	liveFieldLimit     = 1024
	liveEmbedLimit     = 5800
	liveInlineTotals   = 12
	liveStreamsShown   = 6
	liveDownloadsShown = 5
	liveNameLimit      = 60
	liveBarCells       = 14
	liveQueueBudget    = 20 * time.Second
)

type liveServer struct {
	ID     int64
	Name   string
	Online sql.NullBool
	// OfflineSince is when the checks began to fail.
	OfflineSince time.Time
	// Maintenance is shown instead of whether it is online.
	Maintenance bool
	Libraries   []liveLibrary
}

type liveLibrary struct {
	ID         int64
	Name, Kind string
	Items      int64
}

type liveStream struct {
	ID                  int64
	Server              string
	Kind, Title, Person string
	Paused, Transcoding bool
	Percent             int           // -1 when the length isn't known
	Position, Length    time.Duration // known when Percent is
	Resolution, Player  string
	Method              string
	Bitrate             int64
	serverID            int64
	service, viewer     string // the server's type, and who watches
}

type liveDownload struct {
	Title   string
	Percent int
	Left    time.Duration // 0 when the app gives no time
}

// liveSnapshot is everything one update shows.
type liveSnapshot struct {
	Servers   []liveServer
	Streams   []liveStream
	Downloads []liveDownload
	Now       time.Time
}

// discordChoices are the tables with the servers and libraries chosen for one
// place in Discord.
type discordChoices struct{ servers, libraries string }

var (
	liveMessageChoices       = discordChoices{"discord_live_servers", "discord_live_libraries"}
	statisticsChannelChoices = discordChoices{"discord_channel_servers", "discord_channel_libraries"}
)

// readLiveSnapshot reads what was chosen, in one read of the database.
func (a *App) readLiveSnapshot(ctx context.Context, choices discordChoices, shows liveMessageShows, people bool, now time.Time) (liveSnapshot, error) {
	snapshot := liveSnapshot{Now: now}
	tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return snapshot, err
	}
	defer tx.Rollback()
	if snapshot.Servers, err = readLiveServers(ctx, tx, choices, now); err != nil {
		return snapshot, err
	}
	if shows.LibraryTotals {
		if err := readLiveLibraries(ctx, tx, choices, snapshot.Servers); err != nil {
			return snapshot, err
		}
	}
	if shows.Streams || shows.Transcoding || shows.Bandwidth {
		if snapshot.Streams, err = a.readLiveStreams(ctx, tx, snapshot.Servers, people, now); err != nil {
			return snapshot, err
		}
	}
	return snapshot, tx.Commit()
}

func readLiveServers(ctx context.Context, tx *sql.Tx, choices discordChoices, now time.Time) ([]liveServer, error) {
	rows, err := tx.QueryContext(ctx, `SELECT s.id,s.server_nickname,s.last_status,coalesce((SELECT min(c.checked_at) FROM server_checks c WHERE c.server_id=s.id AND c.online=0
	  AND c.checked_at>coalesce((SELECT max(o.checked_at) FROM server_checks o WHERE o.server_id=s.id AND o.online=1),'')),''),
	 EXISTS(SELECT 1 FROM discord_maintenance_servers m JOIN discord_bot_settings b ON b.singleton=1 WHERE m.server_id=s.id AND b.maintenance_enabled=1 AND (b.maintenance_ends_at IS NULL OR b.maintenance_ends_at>?))
	 FROM `+choices.servers+` d JOIN media_servers s ON s.id=d.server_id JOIN provider_settings p ON p.provider_id=s.service_type
	 WHERE s.is_active=1 AND p.enabled=1 ORDER BY s.server_nickname COLLATE NOCASE,s.id`, now.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	servers := []liveServer{}
	for rows.Next() {
		var server liveServer
		var since string
		if err := rows.Scan(&server.ID, &server.Name, &server.Online, &since, &server.Maintenance); err != nil {
			return nil, err
		}
		if at, err := time.Parse(time.RFC3339Nano, since); err == nil {
			server.OfflineSince = at
		}
		servers = append(servers, server)
	}
	return servers, rows.Err()
}

func readLiveLibraries(ctx context.Context, tx *sql.Tx, choices discordChoices, servers []liveServer) error {
	rows, err := tx.QueryContext(ctx, `SELECT l.server_id,l.id,l.name,coalesce(l.library_type,''),l.item_count FROM `+choices.libraries+` d JOIN media_libraries l ON l.id=d.library_id
	 WHERE l.is_available=1 AND l.item_count IS NOT NULL ORDER BY l.name COLLATE NOCASE,l.id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var server int64
		var library liveLibrary
		if err := rows.Scan(&server, &library.ID, &library.Name, &library.Kind, &library.Items); err != nil {
			return err
		}
		if i := slices.IndexFunc(servers, func(s liveServer) bool { return s.ID == server }); i >= 0 {
			servers[i].Libraries = append(servers[i].Libraries, library)
		}
	}
	return rows.Err()
}

// readLiveStreams reads what is playing on the chosen servers. A server whose
// activity can't be read right now counts as playing nothing.
func (a *App) readLiveStreams(ctx context.Context, tx *sql.Tx, servers []liveServer, people bool, now time.Time) ([]liveStream, error) {
	streams := []liveStream{}
	for _, server := range servers {
		q := activityReadQuery{All: true, Server: server.ID, Before: math.MaxInt64}
		statuses, _, err := readActivityStatuses(ctx, tx, "", q, now, a.store.activitySocketConnected)
		if err != nil {
			return nil, err
		}
		if len(statuses) != 1 || statuses[0].Freshness != "fresh" {
			continue
		}
		items, _, err := readActivityItems(ctx, tx, "", q)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			stream := liveStream{Kind: item.Kind, Title: liveTitle(item), Paused: item.Paused, Percent: livePercent(item.Position, item.Duration),
				Transcoding: item.Display.IsTranscode != nil && *item.Display.IsTranscode, Resolution: liveResolution(item.Display.MediaVideoResolution)}
			stream.ID, err = strconv.ParseInt(item.ID, 10, 64)
			if err != nil {
				return nil, err
			}
			stream.Server, stream.serverID, stream.service, stream.viewer = server.Name, server.ID, statuses[0].Provider, item.Service
			if item.Owner != nil {
				stream.viewer = *item.Owner
			}
			if stream.Percent >= 0 {
				stream.Position, stream.Length = liveTicks(*item.Position), liveTicks(*item.Duration)
			}
			switch item.Display.Stream {
			case "Direct Play", "Direct Stream", "Transcode":
				stream.Method = item.Display.Stream
			}
			// The player's own name often holds a person's name.
			stream.Player = item.Display.Product
			if stream.Player == "" {
				stream.Player = item.Display.PlayerPlatform
			}
			if item.Display.Bitrate != nil {
				stream.Bitrate = max(*item.Display.Bitrate, 0)
			}
			if people && item.OwnerName != nil {
				// A name can be an email address; only what comes before the @ shows.
				stream.Person, _, _ = strings.Cut(*item.OwnerName, "@")
			}
			streams = append(streams, stream)
		}
	}
	return streams, nil
}

func liveTitle(item activityReadItem) string {
	d := item.Display
	parent := d.GrandparentTitle
	if parent == "" {
		parent = d.ParentTitle
	}
	if parent == "" && item.ParentTitle != nil {
		parent = *item.ParentTitle
	}
	switch {
	case parent != "" && parent != item.Title:
		return parent + ": " + item.Title
	case strings.EqualFold(item.Kind, "movie") && d.Year != "":
		return item.Title + " (" + d.Year + ")"
	}
	return item.Title
}

func livePercent(position, duration *string) int {
	if position == nil || duration == nil {
		return -1
	}
	at, err1 := strconv.ParseInt(*position, 10, 64)
	length, err2 := strconv.ParseInt(*duration, 10, 64)
	if err1 != nil || err2 != nil || length <= 0 {
		return -1
	}
	return int(min(max(float64(at)/float64(length)*100, 0), 100))
}

// liveTicks reads a time counted in 100 nanoseconds.
func liveTicks(ticks string) time.Duration {
	n, _ := strconv.ParseInt(ticks, 10, 64)
	return time.Duration(min(max(n, 0), math.MaxInt64/100)) * 100
}

// liveClock writes a place in a title, as in 1:03:32.
func liveClock(at time.Duration) string {
	seconds := int64(at.Seconds())
	return fmt.Sprintf("%d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
}

func liveMbps(bits int64) string {
	return strconv.FormatFloat(math.Round(float64(bits)/1e5)/10, 'f', -1, 64) + " Mbps"
}

func liveResolution(value string) string {
	if n, err := strconv.Atoi(value); err == nil {
		value = strconv.Itoa(n) + "p"
	}
	switch value = strings.ToLower(value); value {
	case "4k", "2k", "sd":
		value = strings.ToUpper(value)
	}
	return activityResolution(value)
}

// readLiveDownloads reads what the Arr apps are downloading. An app that
// doesn't answer in time is left out.
func (a *App) readLiveDownloads(ctx context.Context, now time.Time) ([]liveDownload, error) {
	rows, err := a.store.reader.QueryContext(ctx, "SELECT kind,url,api_key FROM arr_apps WHERE enabled=1 ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type app struct{ kind, url, key string }
	apps := []app{}
	for rows.Next() {
		var one app
		if err := rows.Scan(&one.kind, &one.url, &one.key); err != nil {
			return nil, err
		}
		apps = append(apps, one)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	ctx, cancel := context.WithTimeout(ctx, liveQueueBudget)
	defer cancel()
	downloads := []liveDownload{}
	for _, one := range apps {
		client, err := newArrClient(one.kind, one.url, one.key, a.ProviderHTTP)
		if err != nil {
			continue
		}
		records, _, err := client.Queue(ctx)
		if err != nil {
			continue
		}
		seen := map[string]bool{}
		for _, record := range records {
			// A season is one download with a line for each episode.
			if key := stuckKey(record); seen[key] || downloadState(record) != "downloading" || record.Size <= 0 {
				continue
			} else {
				seen[key] = true
			}
			media := stuckMediaOf(record)
			if media.Name == "" {
				media.Name = stuckReleaseGuess(record.Title).Name
			}
			if media.Name == "" {
				continue
			}
			download := liveDownload{Title: strings.TrimSpace(media.Name + " " + media.Detail), Percent: int(min(max((record.Size-record.SizeLeft)/record.Size*100, 0), 100))}
			if done, ok := arrapp.Date(record.EstimatedCompletion); ok && done.After(now) {
				download.Left = done.Sub(now)
			}
			downloads = append(downloads, download)
		}
	}
	return downloads, nil
}

// liveClean drops what could break out of a line, and shortens it.
func liveClean(text string) string {
	text = strings.Join(strings.FieldsFunc(text, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
	if runes := []rune(text); len(runes) > liveNameLimit {
		text = strings.TrimSpace(string(runes[:liveNameLimit-1])) + "…"
	}
	return text
}

var liveMarkdown = strings.NewReplacer(`\`, `\\`, "*", `\*`, "_", `\_`, "~", `\~`, "`", "\\`", "|", `\|`, "<", `\<`, ">", `\>`, "[", `\[`, "]", `\]`, "(", `\(`, ")", `\)`, "#", `\#`, "@", "@\u200b", ":", `\:`)

// liveText is a name that shows as it is written, whatever Discord would make
// of its characters.
func liveText(text string) string { return liveMarkdown.Replace(liveClean(text)) }

// liveCode is a name inside a code block, which only a backtick could end.
func liveCode(text string) string { return strings.ReplaceAll(liveClean(text), "`", "'") }

func liveLength(text string) int { return len(utf16.Encode([]rune(text))) }

func liveBar(percent int) string {
	done := percent * liveBarCells / 100
	return strings.Repeat("▓", done) + strings.Repeat("░", liveBarCells-done) + " " + strconv.Itoa(percent) + "%"
}

func liveCount(n int64) string {
	digits := strconv.FormatInt(n, 10)
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "," + digits[i:]
	}
	return digits
}

func livePlural(n int64, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return liveCount(n) + " " + many
}

func liveKindIcon(kind string) string {
	switch strings.ToLower(kind) {
	case "movie", "movies":
		return "🎬"
	case "episode", "show", "tvshows", "series":
		return "📺"
	case "track", "artist", "music", "song":
		return "🎵"
	case "audiobook", "audiobooks", "podcast":
		return "🎧"
	case "book", "books", "comic", "comics", "manga", "ebook":
		return "📚"
	case "game", "rom":
		return "🎮"
	case "photo", "photos":
		return "🖼️"
	}
	return "📁"
}

func liveTimeLeft(left time.Duration) string {
	switch minutes := int64(math.Ceil(left.Minutes())); {
	case left <= 0:
		return ""
	case minutes < 60:
		return livePlural(minutes, "minute", "minutes") + " left"
	case minutes < 48*60:
		return livePlural(int64(math.Round(left.Hours())), "hour", "hours") + " left"
	default:
		return livePlural(int64(math.Round(left.Hours()/24)), "day", "days") + " left"
	}
}

// liveBlocks joins code blocks into one field, and says how many more there
// are than fit. It also answers how many it shows.
func liveBlocks(blocks []string, total, shown int) (text string, used int) {
	for _, block := range blocks[:min(len(blocks), shown)] {
		if liveLength(text)+liveLength(block)+30 > liveFieldLimit {
			break
		}
		text += block
		used++
	}
	if more := total - used; more > 0 {
		text += fmt.Sprintf("and %d more", more)
	}
	return text, used
}

func liveBlock(lines ...string) string {
	lines = slices.DeleteFunc(lines, func(line string) bool { return line == "" })
	return "```\n" + strings.Join(lines, "\n") + "\n```"
}

func joinSet(parts ...string) string {
	return strings.Join(slices.DeleteFunc(parts, func(part string) bool { return part == "" }), ", ")
}

// watchingText is what the bot's status says it watches, or nothing when
// streams aren't shown.
func watchingText(s discordBotSettings, snapshot liveSnapshot) string {
	if !s.Shows.Streams || len(snapshot.Servers) == 0 {
		return ""
	}
	return livePlural(int64(len(snapshot.Streams)), "stream", "streams")
}

// liveMessage writes the message.
func liveMessage(s discordBotSettings, snapshot liveSnapshot) discordbot.Message {
	embed := &discordbot.Embed{Title: liveText(s.GuildName), Color: liveGreen, Footer: &discordbot.Footer{Text: "Updated"}, Timestamp: snapshot.Now.UTC().Format(time.RFC3339)}
	maintenance := maintenanceField(s, snapshot.Servers)
	if len(snapshot.Servers) == 0 && !s.Shows.Downloads || !s.Shows.any() && maintenance.Value == "" {
		embed.Description = "Nothing is chosen to show here yet."
		return discordbot.Message{Embed: embed}
	}
	embed.Description = liveSummary(s, snapshot)
	streams := 0
	add := func(name, value string, inline bool) bool {
		used := liveLength(embed.Title) + liveLength(embed.Description) + liveLength(embed.Footer.Text)
		for _, f := range embed.Fields {
			used += liveLength(f.Name) + liveLength(f.Value)
		}
		if value != "" && len(embed.Fields) < 25 && used+liveLength(name)+liveLength(value) <= liveEmbedLimit {
			embed.Fields = append(embed.Fields, discordbot.Field{Name: name, Value: value, Inline: inline})
			return true
		}
		return false
	}
	if add(maintenance.Name, maintenance.Value, false) {
		embed.Color = liveAmber
	}
	if s.Shows.Status {
		lines, offline := liveStatusLines(snapshot.Servers)
		if offline {
			embed.Color = liveAmber
		}
		add("Servers", liveLines(lines), false)
	}
	if s.Shows.LibraryTotals {
		totals := []liveLibrary{}
		for _, server := range snapshot.Servers {
			totals = append(totals, server.Libraries...)
		}
		if len(totals) <= liveInlineTotals {
			for _, library := range totals {
				add(liveKindIcon(library.Kind)+" "+liveText(library.Name), liveCount(library.Items), true)
			}
		} else {
			lines := []string{}
			for _, library := range totals {
				lines = append(lines, liveKindIcon(library.Kind)+" "+liveText(library.Name)+": **"+liveCount(library.Items)+"**")
			}
			add("Libraries", liveLines(lines), false)
		}
	}
	if s.Shows.Streams && len(snapshot.Streams) > 0 {
		blocks := []string{}
		for _, stream := range snapshot.Streams[:min(len(snapshot.Streams), liveStreamsShown)] {
			blocks = append(blocks, liveStreamBlock(stream))
		}
		if text, shown := liveBlocks(blocks, len(snapshot.Streams), liveStreamsShown); add("Playing now", text, false) {
			streams = shown
		}
	}
	if s.Shows.Downloads && len(snapshot.Downloads) > 0 {
		blocks := []string{}
		for _, download := range snapshot.Downloads[:min(len(snapshot.Downloads), liveDownloadsShown)] {
			blocks = append(blocks, liveBlock("⬇️ "+liveCode(download.Title), joinSet(liveBar(download.Percent), liveTimeLeft(download.Left))))
		}
		text, _ := liveBlocks(blocks, len(snapshot.Downloads), liveDownloadsShown)
		add("Downloading", text, false)
	}
	return discordbot.Message{Embed: embed, Buttons: liveButtons(s, snapshot, streams)}
}

func liveSummary(s discordBotSettings, snapshot liveSnapshot) string {
	if len(snapshot.Servers) == 0 {
		return ""
	}
	var transcoding, bits int64
	for _, stream := range snapshot.Streams {
		if stream.Transcoding {
			transcoding++
		}
		bits += stream.Bitrate
	}
	parts := []string{}
	if s.Shows.Streams {
		parts = append(parts, livePlural(int64(len(snapshot.Streams)), "stream", "streams"))
	}
	if s.Shows.Transcoding {
		parts = append(parts, liveCount(transcoding)+" transcoding")
	}
	if s.Shows.Bandwidth {
		parts = append(parts, liveMbps(bits))
	}
	return strings.Join(parts, ", ")
}

func liveStatusLines(servers []liveServer) (lines []string, offline bool) {
	for _, server := range servers {
		name := liveText(server.Name)
		switch {
		case server.Maintenance:
			lines = append(lines, maintenanceIcon+" "+name+", under maintenance")
		case !server.Online.Valid:
			lines = append(lines, "⚪ "+name+", not checked yet")
		case server.Online.Bool:
			lines = append(lines, "🟢 "+name)
		default:
			offline = true
			line := "🔴 " + name + ", offline"
			if !server.OfflineSince.IsZero() {
				// Discord keeps the "5 minutes ago" of this mark up to date itself.
				line = "🔴 " + name + ", went offline <t:" + strconv.FormatInt(server.OfflineSince.Unix(), 10) + ":R>"
			}
			lines = append(lines, line)
		}
	}
	return lines, offline
}

// liveLines fits lines into one field.
func liveLines(lines []string) string {
	text := ""
	for i, line := range lines {
		if liveLength(text)+liveLength(line)+30 > liveFieldLimit {
			return text + fmt.Sprintf("and %d more", len(lines)-i)
		}
		text += line + "\n"
	}
	return strings.TrimSuffix(text, "\n")
}

func liveStreamBlock(stream liveStream) string {
	progress := ""
	if stream.Percent >= 0 {
		progress = liveBar(stream.Percent)
	}
	state := ""
	if stream.Paused {
		state = "paused"
	}
	method := ""
	if stream.Transcoding {
		method = "transcoding"
	}
	title := liveKindIcon(stream.Kind) + " " + liveCode(stream.Title)
	if stream.Person != "" {
		title += ", " + liveCode(stream.Person)
	}
	return liveBlock(title, joinSet(progress, state), joinSet(stream.Resolution, method, liveCode(stream.Player)))
}

// updateLiveMessage brings the message up to date, or posts it when there is
// none. It answers what the bot's status should say.
func (a *App) updateLiveMessage(ctx context.Context, client *discordbot.Client, s discordBotSettings, now time.Time) (watching string, err error) {
	snapshot, err := a.readLiveSnapshot(ctx, liveMessageChoices, s.Shows, s.ShowPeople, now)
	if err != nil {
		return "", err
	}
	if s.Shows.Downloads {
		if snapshot.Downloads, err = a.readLiveDownloads(ctx, now); err != nil {
			return "", err
		}
	}
	watching = watchingText(s, snapshot)
	message := liveMessage(s, snapshot)
	if s.messageID != "" {
		err := client.Edit(ctx, s.ChannelID, s.messageID, message)
		refused, ok := errors.AsType[*discordbot.Refused](err)
		if !ok || refused.Status != 404 || refused.Code != discordbot.UnknownMessage {
			return watching, err
		}
		// Someone deleted the message: a new one takes its place.
	}
	id, err := client.Post(ctx, s.ChannelID, a.discordBot.nonce(s), message)
	if err != nil {
		return watching, err
	}
	kept := false
	err = a.store.write(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, "UPDATE discord_bot_settings SET message_id=? WHERE singleton=1 AND revision=?", id, s.Revision)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		kept = n == 1
		return err
	})
	if err != nil {
		return watching, err
	}
	a.discordBot.posted()
	if !kept {
		// The settings changed meanwhile, so this message belongs to nothing.
		return watching, client.Delete(ctx, s.ChannelID, id)
	}
	return watching, nil
}
