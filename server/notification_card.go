package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// The info card is what a channel message shows about the title it is about:
// a poster, a summary and links. Pictures and title pages are only ever
// public ones (TMDB, TVDB, MusicBrainz and the Cover Art Archive). The
// address of a media server or of MUM is never put in a message, since
// everyone in the channel can read it.

const (
	posterOff   = "off"
	posterSmall = "small"
	posterLarge = "large"

	titleLinkNone = "none"
	titleLinkInfo = "info"

	cardSummaryLimit = 500
	cardLookupWait   = 5 * time.Second
	discordTextLimit = 4096
)

// infoCardSettings is a destination's choice of what its messages show.
type infoCardSettings struct {
	Poster    string `json:"poster"`
	Summary   bool   `json:"summary"`
	TitleLink string `json:"title_link"`
}

func (c infoCardSettings) valid() bool {
	return (c.Poster == posterOff || c.Poster == posterSmall || c.Poster == posterLarge) && (c.TitleLink == titleLinkNone || c.TitleLink == titleLinkInfo)
}

// titleCard is what MUM knows about an event's title. Empty fields are
// unknown; an event with no title leaves them all empty.
type titleCard struct {
	MediaType string // "movie" or "tv", for the TMDB ID
	TMDB      int64
	Album     string // MusicBrainz "release-group/<id>" or "release/<id>"
	Poster    string // public image address
	Summary   string
}

// page is the title's public page, or "".
func (c titleCard) page() string {
	switch {
	case c.TMDB > 0:
		return "https://www.themoviedb.org/" + c.MediaType + "/" + strconv.FormatInt(c.TMDB, 10)
	case c.Album != "":
		return "https://musicbrainz.org/" + c.Album
	}
	return ""
}

// pageName is the site the title's page is on.
func (c titleCard) pageName() string {
	if c.TMDB > 0 {
		return "The Movie Database"
	}
	return "MusicBrainz"
}

// picture is the title's public poster or cover for a size, or "".
func (c titleCard) picture(size string) string {
	if c.Poster != "" || c.Album == "" {
		return c.Poster
	}
	if size == posterLarge {
		return "https://coverartarchive.org/" + c.Album + "/front-500"
	}
	return "https://coverartarchive.org/" + c.Album + "/front-250"
}

// addPicture puts a poster beside the text, or below it when large.
func addPicture(embed map[string]any, size, address string) {
	switch {
	case address == "" || size == posterOff:
	case size == posterLarge:
		embed["image"] = map[string]any{"url": address}
	default:
		embed["thumbnail"] = map[string]any{"url": address}
	}
}

// cardSummary puts a summary on one line and keeps it short.
func cardSummary(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(text) > cardSummaryLimit {
		text = strings.TrimSpace(string([]rune(text)[:cardSummaryLimit-1])) + "…"
	}
	return text
}

// addSummary puts a summary under the message's text, unless the two
// together are more than Discord takes.
func addSummary(embed map[string]any, summary string) {
	summary = discordEscaper.Replace(cardSummary(summary))
	if summary == "" {
		return
	}
	text, _ := embed["description"].(string)
	if text != "" {
		text += "\n\n"
	}
	if text += summary; utf8.RuneCountInString(text) <= discordTextLimit {
		embed["description"] = text
	}
}

// addCard adds what the destination shows of the event's title.
func addCard(embed map[string]any, settings infoCardSettings, ev notificationEvent) {
	if page := ev.Card.page(); page != "" && settings.TitleLink == titleLinkInfo {
		embed["url"] = page
	}
	addPicture(embed, settings.Poster, ev.Card.picture(settings.Poster))
	if settings.Summary {
		addSummary(embed, ev.Card.Summary)
		if page := ev.Card.page(); page != "" {
			embed["fields"] = []any{map[string]any{"name": "View Details", "value": "[" + ev.Card.pageName() + "](" + page + ")"}}
		}
	}
}

// cardLookup is what a message still needs from TMDB. It is saved with the
// message, because asking TMDB has to wait until the event is stored.
type cardLookup struct {
	MediaType string `json:"media_type"`
	TMDB      int64  `json:"tmdb_id"`
	Poster    string `json:"poster"`
	Summary   bool   `json:"summary"`
}

// missingFrom is the lookup a card needs, or nil when nothing is missing or
// TMDB can't supply it.
func (c infoCardSettings) missingFrom(card titleCard) *cardLookup {
	look := cardLookup{MediaType: card.MediaType, TMDB: card.TMDB, Poster: posterOff, Summary: c.Summary && cardSummary(card.Summary) == ""}
	if card.Poster == "" {
		look.Poster = c.Poster
	}
	if card.TMDB < 1 || look.Poster == posterOff && !look.Summary {
		return nil
	}
	return &look
}

// fillCard adds a title's poster and summary from TMDB to a message. A
// message is worth more than its picture, so when TMDB can't answer the
// message stays as it is.
func (a *App) fillCard(ctx context.Context, message map[string]any, look *cardLookup) {
	embeds, _ := message["embeds"].([]any)
	if look == nil || len(embeds) != 1 {
		return
	}
	embed, ok := embeds[0].(map[string]any)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, cardLookupWait)
	defer cancel()
	title, err := a.tmdbTitleDetails(ctx, look.MediaType, look.TMDB)
	if err != nil {
		return
	}
	addPicture(embed, look.Poster, publicPoster(title.poster))
	if look.Summary {
		addSummary(embed, title.Overview)
	}
}

// filledDelivery is a waiting message's body with its card filled in.
func (a *App) filledDelivery(ctx context.Context, body, lookup string) []byte {
	var look cardLookup
	var message map[string]any
	if lookup == "" || json.Unmarshal([]byte(lookup), &look) != nil || json.Unmarshal([]byte(body), &message) != nil {
		return []byte(body)
	}
	a.fillCard(ctx, message, &look)
	filled, err := json.Marshal(message)
	if err != nil {
		return []byte(body)
	}
	return filled
}

// playedTitle reads what the library knows about a play's title: the show of
// an episode and the album of a track, with the episode's or track's own
// summary when it has one. A title that isn't in the library is left empty.
func playedTitle(ctx context.Context, tx *sql.Tx, history int64) (titleCard, error) {
	var card titleCard
	var kind string
	err := tx.QueryRowContext(ctx, `SELECT t.item_type,coalesce(t.tmdb_id,0),coalesce(t.musicbrainz_ref,''),coalesce(nullif(o.summary,''),t.summary,'')
	 FROM media_activity_history h JOIN media_items t ON t.server_id=h.server_id AND t.parent_id IS NULL AND t.external_id=coalesce(h.parent_item_id,h.item_id)
	 LEFT JOIN media_items o ON o.library_id=t.library_id AND o.external_id=h.item_id
	 WHERE h.id=? ORDER BY t.id LIMIT 1`, history).Scan(&kind, &card.TMDB, &card.Album, &card.Summary)
	if errors.Is(err, sql.ErrNoRows) {
		return titleCard{}, nil
	}
	switch kind {
	case "movie":
		card.MediaType = "movie"
	case "show", "series":
		card.MediaType = "tv"
	default:
		card.TMDB = 0
	}
	return card, err
}
