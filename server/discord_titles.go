package main

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"app/server/discordbot"
)

// Finding a title from Discord, for a request or a problem: the results of a
// search, five to a page, each with a button. Nothing is kept between two
// presses, so every button says itself which title or page it is about.

const (
	// The text of a search is also in its buttons, whose IDs hold 100
	// characters. An album's own ID takes more of them.
	discordSearchLimit      = 70
	discordAlbumSearchLimit = 45
	// discordTextLongest is how much can be typed after a command, such as the
	// address of a title's page.
	discordTextLongest = 200
	// discordResults is how many titles a page shows, and discordFoundLimit how
	// many a search does.
	discordResults    = 5
	discordFoundLimit = 40

	discordOverview      = 600
	discordShortOverview = 220
)

// discordWords are the words after a command and the kind of title each means.
var discordWords = []struct{ word, mediaType, option, about string }{
	{"movie", "movie", "title", "The title, or its TMDB or IMDb number"},
	{"show", "tv", "title", "The title, or its TMDB, IMDb or TVDB number"},
	{"music", "album", "album", "The album and its artist, or its MusicBrainz ID"},
}

// discordWordKind is the kind of title a word after a command means, or empty.
func discordWordKind(word string) string {
	for _, one := range discordWords {
		if one.word == word {
			return one.mediaType
		}
	}
	return ""
}

// discordTitleID names a title, and seasons of it, in a button or menu.
func discordTitleID(title titleRef, seasons []int) string {
	if title.MediaType == "album" {
		return "album:" + title.AlbumID
	}
	id := title.MediaType + ":" + strconv.FormatInt(title.TMDBID, 10)
	if len(seasons) > 0 {
		numbers := []string{}
		for _, season := range seasons {
			numbers = append(numbers, strconv.Itoa(season))
		}
		id += ":" + strings.Join(numbers, ",")
	}
	return id
}

func readDiscordTitle(id string) (title titleRef, seasons []int, ok bool) {
	parts := strings.Split(id, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return title, nil, false
	}
	title.MediaType = parts[0]
	if title.MediaType == "album" {
		title.AlbumID = parts[1]
	} else {
		var err error
		if title.TMDBID, err = strconv.ParseInt(parts[1], 10, 64); err != nil {
			return title, nil, false
		}
	}
	if !title.valid() {
		return title, nil, false
	}
	if len(parts) == 3 {
		for text := range strings.SplitSeq(parts[2], ",") {
			season, err := strconv.Atoi(text)
			if err != nil {
				return title, nil, false
			}
			seasons = append(seasons, season)
		}
		slices.Sort(seasons)
	}
	return title, seasons, true
}

// discordSearch is the page of results a title was opened from. Without a
// search there is no way back.
type discordSearch struct {
	page  int
	query string
}

func (s discordSearch) id() string { return strconv.Itoa(s.page) + ":" + s.query }

func readDiscordSearch(id string) (discordSearch, bool) {
	number, query, _ := strings.Cut(id, ":")
	page, err := strconv.Atoi(number)
	return discordSearch{page, query}, err == nil && page > 0 && query != ""
}

// readDiscordResult reads a title, and the results it was opened from if any.
func readDiscordResult(id string) (title titleRef, back discordSearch, ok bool) {
	parts := strings.SplitN(id, ":", 3)
	if len(parts) < 2 {
		return title, back, false
	}
	if title, _, ok = readDiscordTitle(parts[0] + ":" + parts[1]); ok && len(parts) == 3 {
		back, ok = readDiscordSearch(parts[2])
	}
	return title, back, ok
}

// discordFound is a title that a search found.
type discordFound struct {
	title     titleRef
	name      string
	picture   discordbot.Embed
	available bool
	request   *discoverRequestState
}

func discordNumbered(kind, query string) bool {
	if kind == "album" {
		_, _, numbered := readAlbumNumber(query)
		return numbered
	}
	_, numbered := readTitleNumber(query)
	return numbered
}

// discordQuery is what to search for. Text that is too long ends after a
// whole word.
func discordQuery(kind, text string) string {
	text = strings.Join(strings.Fields(text), " ")
	limit := discordSearchLimit
	if kind == "album" {
		limit = discordAlbumSearchLimit
	}
	runes := []rune(text)
	if len(runes) <= limit || discordNumbered(kind, text) {
		return text
	}
	short := string(runes[:limit])
	if space := strings.LastIndex(short, " "); space > 0 && runes[limit] != ' ' {
		short = short[:space]
	}
	return strings.TrimSpace(short)
}

// discordFind searches for titles of a kind. more is true when there are
// others than these. refusal says why it can't search now.
func (a *App) discordFind(ctx context.Context, actor Principal, kind, query string) (found []discordFound, more bool, refusal string, err error) {
	const away = "Searching doesn't work right now. Try again in a moment."
	if kind == "album" {
		albums, err := a.music.search(ctx, query)
		if errors.Is(err, errMusicUnavailable) {
			return nil, false, away, nil
		}
		if err != nil {
			return nil, false, "", err
		}
		more = len(albums) > discordFoundLimit
		results, err := a.discoverAlbums(ctx, actor, "", albums[:min(len(albums), discordFoundLimit)])
		if err != nil {
			return nil, false, "", err
		}
		for _, album := range results {
			title := titleRef{MediaType: "album", AlbumID: album.ID}
			if name := discordAlbumName(album); !album.Blocked && title.valid() {
				found = append(found, discordFound{title, name, discordPicture(title, name, "", ""), len(album.Availability) > 0, album.Request})
			}
		}
		return found, more, "", nil
	}
	titles, _, pages, err := a.searchTitles(ctx, query, kind, 1)
	if errors.Is(err, errSearchUnavailable) {
		return nil, false, away, nil
	}
	if err == nil {
		err = a.fillAvailability(ctx, actor, "", titles)
	}
	if err != nil {
		return nil, false, "", err
	}
	// Discord refuses a message with the same button twice.
	seen := map[titleRef]bool{}
	for _, t := range titles {
		title := titleRef{MediaType: t.MediaType, TMDBID: t.TMDBID}
		if t.MediaType != kind || t.Blocked || !title.valid() || seen[title] {
			continue
		}
		seen[title] = true
		name := discordTitleName(t.Title, t.Year)
		found = append(found, discordFound{title, name, discordPicture(title, name, t.poster, shorten(t.Overview, discordShortOverview)), len(t.Availability) > 0, t.Request})
	}
	return found, pages > 1, "", nil
}

// discordNothing says that a search found nothing.
func discordNothing(kind, query string) discordbot.Message {
	check := "the spelling"
	if discordNumbered(kind, query) {
		check = "the number, and that it belongs to " + map[string]string{"movie": "a movie", "tv": "a show", "album": "an album"}[kind]
	}
	return discordbot.Message{Text: "Nothing found for **" + liveText(query) + "**. Check " + check + "."}
}

// discordList is a page of what a search found.
type discordList struct {
	// intro comes before the search. turn and open are what the buttons do that
	// turn the page and that belong to a title.
	intro, turn, open string
	kind, query       string
	page              int
	// status shows where each title stands.
	status bool
}

func (l discordList) message(found []discordFound, more bool) discordbot.Message {
	pages := (len(found) + discordResults - 1) / discordResults
	page := min(l.page, pages)
	answer := discordbot.Message{Text: l.intro + " **" + liveText(l.query) + "**"}
	if pages > 1 {
		answer.Text += ", page " + strconv.Itoa(page) + " of " + strconv.Itoa(pages)
	}
	if page == pages && more {
		answer.Text += ". Not here? Type more of the title."
	}
	for _, one := range found[(page-1)*discordResults : min(page*discordResults, len(found))] {
		if l.status {
			status := discordTitleStatus(one.available, one.request)
			one.picture.Color = discordStatusColor(status)
			one.picture.Fields = []discordbot.Field{{Name: "Status", Value: status, Inline: true}}
		}
		answer.Embeds = append(answer.Embeds, one.picture)
		answer.Buttons = append(answer.Buttons, discordbot.Button{ID: l.open + ":" + discordTitleID(one.title, nil) + ":" + discordSearch{page, l.query}.id(),
			Label: shorten(one.name, discordbot.ButtonText), Style: discordbot.ButtonPrimary})
	}
	turn := func(to int, label string) {
		answer.Buttons = append(answer.Buttons, discordbot.Button{ID: l.turn + ":" + l.kind + ":" + discordSearch{to, l.query}.id(), Label: label, Style: discordbot.ButtonSecondary, NewRow: to < page || page == 1})
	}
	if page > 1 {
		turn(page-1, "Previous page")
	}
	if page < pages {
		turn(page+1, "Next page")
	}
	return answer
}

// discordPicture is what every picture of a title begins with. Its name leads
// to the title's page at TMDB or MusicBrainz.
func discordPicture(title titleRef, name, poster, about string) discordbot.Embed {
	card := channelCard(title, poster)
	embed := discordbot.Embed{Title: liveKindIcon(discordKind(title.MediaType)) + " " + liveMarkdown.Replace(shorten(name, 150)), URL: card.page(), Description: liveMarkdown.Replace(about)}
	if picture := card.picture(posterSmall); picture != "" {
		embed.Thumbnail = &discordbot.Image{URL: picture}
	}
	return embed
}

func discordAlbumName(album discoverAlbum) string {
	return discordTitleName(album.Artist+" – "+album.Title, album.Year)
}

// shorten is clip for text people read: what is cut off ends in dots.
func shorten(text string, limit int) string {
	text = strings.Join(strings.Fields(text), " ")
	if short := clip(text, limit-1); short != clip(text, limit) {
		return strings.TrimSpace(short) + "…"
	}
	return clip(text, limit)
}

func discordLength(minutes int) string {
	if minutes < 60 {
		return strconv.Itoa(minutes) + " min"
	}
	return strings.TrimSuffix(strconv.Itoa(minutes/60)+" h "+strconv.Itoa(minutes%60)+" min", " 0 min")
}

func discordTitleName(title string, year *int) string {
	if year != nil {
		title += " (" + strconv.Itoa(*year) + ")"
	}
	return title
}

// discordStatusColor is the colour of a status, as on the badges in MUM.
func discordStatusColor(status string) int {
	switch status {
	case "Available":
		return liveGreen
	case "Pending":
		return discordAmber
	case "Not requested":
		return discordGrey
	}
	return discordBlue
}

// discordKind is the kind liveKindIcon knows a title by.
func discordKind(mediaType string) string {
	switch mediaType {
	case "tv":
		return "show"
	case "album":
		return "music"
	}
	return mediaType
}

// discordTitleStatus uses the words of the status badges in MUM.
func discordTitleStatus(available bool, request *discoverRequestState) string {
	switch {
	case available:
		return "Available"
	case request == nil:
		return "Not requested"
	case request.Status == "pending":
		return "Pending"
	case request.Status == "approved":
		return "Approved"
	case request.DownloadStage == nil:
		return "Searching"
	case *request.DownloadStage == "downloading":
		return "Downloading"
	}
	return "Almost ready"
}
