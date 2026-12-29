package main

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"app/server/discordbot"
)

// Requesting from Discord. /request movie, /request show and /request music
// look for a title, and only the person who asked sees the answer. It goes
// through the same checks as on Discover, for the MUM account that linked the
// Discord account: permissions, limits, blocked titles and what is already
// there.

const (
	discordRequestCommand = "request"

	// Every press but the last two begins with the kind of title.
	pressTitles  = "titles"  // titles:movie:PAGE:SEARCH, a page of results
	pressTitle   = "title"   // title:movie:ID:PAGE:SEARCH, one of them
	pressSeasons = "seasons" // seasons:tv:ID:PAGE:SEARCH, choosing seasons
	pressAsk     = "ask"     // ask:movie:ID, ask:tv:ID or ask:tv:ID:1,2
	pressFollow  = "follow"  // follow:movie:ID, hearing about others' requests
	pressApprove = "approve" // the rest is the request
	pressDecline = "decline"

	// discordSeasonsChosen keeps the chosen seasons within a button's ID.
	discordSeasonsChosen = 15
)

// discordRequestsOff is the problem shown while MUM takes no requests.
const discordRequestsOff = "requests_off"

const discordLinkFirst = "Link your Discord account in MUM first: open Account Settings and choose Linked accounts."

var discordCommandGone = discordbot.Message{Text: "This no longer does anything. Use the command again."}

func isRequestPress(press discordbot.Press) bool {
	action, _, _ := strings.Cut(press.Button, ":")
	return press.Command == discordRequestCommand || slices.Contains([]string{pressTitles, pressTitle, pressSeasons, pressAsk, pressFollow, pressApprove, pressDecline}, action)
}

// discordElsewhere says that commands only work in another channel, if so.
func discordElsewhere(s discordBotSettings, press discordbot.Press) string {
	if s.RequestsChannelID == "" || press.Channel == s.RequestsChannelID {
		return ""
	}
	return "This only works in <#" + s.RequestsChannelID + ">."
}

func (a *App) discordRequestAnswer(ctx context.Context, s discordBotSettings, press discordbot.Press) (discordbot.Message, error) {
	action, rest, _ := strings.Cut(press.Button, ":")
	if action == pressApprove || action == pressDecline {
		return a.discordReviewAnswer(ctx, s, press, action == pressApprove, rest)
	}
	kind, page, _ := strings.Cut(rest, ":")
	if press.Command != "" {
		kind = discordWordKind(press.Word)
	}
	if _, known := requestPermissionFor[kind]; !known || press.Command == "" && !press.Private {
		return discordCommandGone, nil
	}
	if elsewhere := discordElsewhere(s, press); elsewhere != "" {
		return discordbot.Message{Text: elsewhere}, nil
	}
	actor, refusal, err := a.discordRequester(ctx, press.User, kind)
	if err != nil || refusal != "" {
		return discordbot.Message{Text: refusal}, err
	}
	answer := discordCommandGone
	switch action {
	case "":
		answer, err = a.discordSearchAnswer(ctx, actor, kind, discordSearch{1, press.Text})
	case pressTitles:
		if back, ok := readDiscordSearch(page); ok {
			answer, err = a.discordSearchAnswer(ctx, actor, kind, back)
		}
	case pressTitle:
		if title, back, ok := readDiscordResult(rest); ok {
			answer, err = a.discordTitleAnswer(ctx, actor, title, nil, back)
		}
	case pressSeasons:
		title, back, ok := readDiscordResult(rest)
		_, seasons, chosen := readDiscordTitle(discordTitleID(title, nil) + ":" + strings.Join(press.Values, ","))
		if ok && chosen && title.MediaType == "tv" {
			answer, err = a.discordTitleAnswer(ctx, actor, title, seasons, back)
		}
	case pressAsk:
		if title, seasons, ok := readDiscordTitle(rest); ok {
			answer, err = a.discordAsk(ctx, actor, press.User, title, seasons)
		}
	case pressFollow:
		if title, _, ok := readDiscordTitle(rest); ok {
			answer, err = a.discordFollow(ctx, actor, press.User, title)
		}
	}
	if problem, ok := errors.AsType[*requestProblem](err); ok {
		return discordbot.Message{Text: liveMarkdown.Replace(problem.message) + "."}, nil
	}
	return answer, err
}

// discordAccount is the MUM account behind a Discord account, if check has
// nothing against it, or else why it can't do this now.
func (a *App) discordAccount(ctx context.Context, discordID string, check func(tx *sql.Tx, feature discoverSettings, person string) (string, error)) (actor Principal, refusal string, err error) {
	tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return actor, "", err
	}
	defer tx.Rollback()
	feature, err := readDiscoverSettings(ctx, tx)
	if err != nil {
		return actor, "", err
	}
	person, err := linkedDiscordPerson(ctx, tx, discordID)
	if err != nil {
		return actor, "", err
	}
	if person == "" {
		return actor, discordLinkFirst, nil
	}
	if refusal, err = check(tx, feature, person); err != nil || refusal != "" {
		return actor, refusal, err
	}
	if !a.discoverLimits.allow(person, time.Now()) {
		return actor, "That was a lot at once. Wait a minute and try again.", nil
	}
	actor, err = loadPrincipal(ctx, tx, person)
	return actor, "", err
}

func (a *App) discordRequester(ctx context.Context, discordID, kind string) (Principal, string, error) {
	return a.discordAccount(ctx, discordID, func(tx *sql.Tx, feature discoverSettings, person string) (string, error) {
		if !feature.allows(kind) {
			return "MUM takes no requests for " + mediaTypeWords[kind].Many + " right now.", nil
		}
		err := requireRequestPermission(ctx, tx, person, kind, false)
		if errors.Is(err, ErrForbidden) {
			return "Your MUM account can't request " + mediaTypeWords[kind].Many + ". Ask the people who run this server.", nil
		}
		return "", err
	})
}

// discordSearchAnswer shows a page of results. A single result opens right
// away.
func (a *App) discordSearchAnswer(ctx context.Context, actor Principal, kind string, search discordSearch) (discordbot.Message, error) {
	query := discordQuery(kind, search.query)
	if query == "" {
		return discordbot.Message{Text: "Type what you are looking for after the command."}, nil
	}
	found, more, refusal, err := a.discordFind(ctx, actor, kind, query)
	switch {
	case err != nil || refusal != "":
		return discordbot.Message{Text: refusal}, err
	case len(found) == 0:
		return discordNothing(kind, query), nil
	case len(found) == 1:
		return a.discordTitleAnswer(ctx, actor, found[0].title, nil, discordSearch{})
	}
	return discordList{intro: "Results for", turn: pressTitles, open: pressTitle, kind: kind, query: query, page: search.page, status: true}.message(found, more), nil
}

// discordTitleAnswer shows a title with what can be requested of it. For a
// show, chosen are the seasons picked from its menu. back is where Back to
// results leads.
func (a *App) discordTitleAnswer(ctx context.Context, actor Principal, title titleRef, chosen []int, back discordSearch) (discordbot.Message, error) {
	answer, err := a.discordTitleCard(ctx, actor, title, chosen, back)
	if back.query != "" {
		answer.Buttons = append(answer.Buttons, discordbot.Button{ID: pressTitles + ":" + title.MediaType + ":" + back.id(), Label: "Back to results", Style: discordbot.ButtonSecondary})
	}
	return answer, err
}

// discordCard is a title's picture while it is put together.
type discordCard struct {
	discordbot.Message
}

func (c *discordCard) field(name, value string) {
	if name == "Status" {
		c.Embed.Color = discordStatusColor(value)
	}
	if value != "" {
		c.Embed.Fields = append(c.Embed.Fields, discordbot.Field{Name: name, Value: value, Inline: true})
	}
}

// released adds the day a title came out, if it is known to the day.
func (c *discordCard) released(date string) {
	if day, err := time.Parse(time.DateOnly, date); err == nil {
		c.field("Released", day.Format("January 2, 2006"))
	}
}

func (c *discordCard) genres(genres []string) {
	c.field("Genres", clip(liveMarkdown.Replace(strings.Join(genres[:min(len(genres), 3)], ", ")), 200))
}

// ask adds the buttons to request a movie or album, or to hear about
// someone else's request for it.
func (c *discordCard) ask(title titleRef, available bool, request *discoverRequestState) {
	c.field("Status", discordTitleStatus(available, request))
	if !available && request == nil {
		c.Buttons = append(c.Buttons, discordbot.Button{ID: pressAsk + ":" + discordTitleID(title, nil), Label: "Request", Style: discordbot.ButtonPrimary})
	}
	c.follow(title, request)
}

func (c *discordCard) follow(title titleRef, request *discoverRequestState) {
	switch {
	case request == nil || request.Mine:
	case request.Following:
		c.Text = "You're following this request."
	default:
		c.Buttons = append(c.Buttons, discordbot.Button{ID: pressFollow + ":" + discordTitleID(title, nil), Label: "Notify me", Emoji: "🔔", Style: discordbot.ButtonSecondary})
	}
}

func (a *App) discordTitleCard(ctx context.Context, actor Principal, title titleRef, chosen []int, back discordSearch) (discordbot.Message, error) {
	var card *discordCard
	var err error
	if title.MediaType == "album" {
		card, err = a.discordAlbumCard(ctx, actor, title)
	} else {
		card, err = a.discordVideoCard(ctx, actor, title, chosen, back)
	}
	if err != nil || card.Embed == nil {
		return card.Message, err
	}
	left, err := discordAllowance(ctx, a.store.reader, actor.UUID, title.MediaType)
	card.field("Left", left)
	return card.Message, err
}

func (a *App) discordAlbumCard(ctx context.Context, actor Principal, title titleRef) (*discordCard, error) {
	card := &discordCard{}
	details, err := a.findAlbum(ctx, title.AlbumID)
	if err != nil {
		return card, err
	}
	albums, err := a.discoverAlbums(ctx, actor, "", []catalogueAlbum{details.catalogueAlbum})
	if err != nil {
		return card, err
	}
	album := albums[0]
	if album.Blocked {
		return card, titleBlocked
	}
	// MusicBrainz may have merged this album into another one.
	title.AlbumID = album.ID
	picture := discordPicture(title, discordAlbumName(album), "", "")
	card.Embed = &picture
	card.ask(title, len(album.Availability) > 0, album.Request)
	card.released(details.Date)
	if len(details.Tracks) > 0 {
		card.field("Tracks", strconv.Itoa(len(details.Tracks)))
	}
	card.genres(details.Genres)
	return card, nil
}

func (a *App) discordVideoCard(ctx context.Context, actor Principal, title titleRef, chosen []int, back discordSearch) (*discordCard, error) {
	card := &discordCard{}
	details, _, err := a.titleDetails(ctx, title.MediaType, title.TMDBID, nil)
	if errors.Is(err, errTMDBNotFound) {
		card.Text = "This title is gone. Search for it again."
		return card, nil
	}
	if err != nil {
		card.Text = "This title can't be looked up right now. Try again in a moment."
		return card, nil
	}
	if err := a.fillAvailability(ctx, actor, "", []*discoverTitle{&details.discoverTitle}); err != nil {
		return card, err
	}
	if details.Blocked {
		return card, titleBlocked
	}
	picture := discordPicture(title, discordTitleName(details.Title, details.Year), details.poster, shorten(details.Overview, discordOverview))
	card.Embed = &picture
	if title.MediaType == "movie" {
		card.ask(title, len(details.Availability) > 0, details.Request)
	} else if err := a.discordSeasons(ctx, details, title, chosen, back, card); err != nil {
		return card, err
	}
	if details.ReleaseDate != nil {
		card.released(*details.ReleaseDate)
	}
	if details.Runtime != nil && *details.Runtime > 0 {
		card.field("Length", discordLength(*details.Runtime))
	}
	if details.Rating != nil && *details.Rating > 0 {
		card.field("Rating", strconv.FormatFloat(*details.Rating, 'f', 1, 64)+" of 10")
	}
	card.genres(details.Genres)
	return card, nil
}

// discordSeasons adds where a show's seasons stand, and the menu and button to
// request the ones nobody has or asked for.
func (a *App) discordSeasons(ctx context.Context, details discoverDetails, title titleRef, chosen []int, back discordSearch, card *discordCard) error {
	have, err := a.catalogueSeasons(ctx, details.TMDBID, details.TVDBID, false)
	if err != nil {
		return err
	}
	var free []discoverSeason
	var available, requested []int
	whole := 0
	for _, season := range details.Seasons {
		switch {
		case seasonAvailable(have, season):
			available = append(available, season.Number)
		case details.Request != nil && slices.Contains(details.Request.Seasons, season.Number):
			requested = append(requested, season.Number)
		default:
			free = append(free, season)
			if season.Number > 0 {
				whole++
			}
		}
	}
	card.field("Status", discordTitleStatus(whole == 0 && len(requested) == 0 && len(available) > 0, details.Request))
	card.field("Available", discordSeasonList(available))
	card.field("Requested", discordSeasonList(requested))
	defer card.follow(title, details.Request)
	if len(free) == 0 {
		return nil
	}
	chosen = slices.DeleteFunc(chosen, func(number int) bool {
		return !slices.ContainsFunc(free, func(s discoverSeason) bool { return s.Number == number })
	})
	if len(chosen) > 0 {
		card.field("Chosen", discordSeasonList(chosen))
		card.Buttons = append(card.Buttons, discordbot.Button{ID: pressAsk + ":" + discordTitleID(title, chosen), Label: "Request " + plural(len(chosen), "season", "seasons"), Style: discordbot.ButtonPrimary})
	} else if whole > 0 {
		label := "Request every season"
		if len(available)+len(requested) > 0 {
			label = "Request the missing seasons"
		}
		card.Buttons = append(card.Buttons, discordbot.Button{ID: pressAsk + ":" + discordTitleID(title, nil), Label: label, Style: discordbot.ButtonPrimary})
	}
	// Of a very long show the newest seasons are the ones offered.
	slices.SortFunc(free, func(a, b discoverSeason) int { return b.Number - a.Number })
	free = free[:min(len(free), discordbot.MenuChoices)]
	id := pressSeasons + ":" + discordTitleID(title, nil)
	if back.query != "" {
		id += ":" + back.id()
	}
	menu := discordbot.Menu{ID: id, Hint: "Or choose seasons", Most: min(len(free), discordSeasonsChosen)}
	for _, season := range slices.Backward(free) {
		menu.Choices = append(menu.Choices, discordbot.Choice{Label: discordSeasonName(season.Number), Value: strconv.Itoa(season.Number), About: plural(season.Episodes, "episode", "episodes")})
	}
	card.Menus = append(card.Menus, menu)
	return nil
}

func discordSeasonName(number int) string {
	if number == 0 {
		return "Specials"
	}
	return "Season " + strconv.Itoa(number)
}

func discordSeasonList(seasons []int) string {
	numbers := []string{}
	for _, season := range seasons {
		numbers = append(numbers, strconv.Itoa(season))
	}
	return clip(seasonNames(strings.Join(numbers, ",")), 200)
}

// discordAllowance says what is left of a person's request limit, or nothing
// when they have none.
func discordAllowance(ctx context.Context, q queryRower, person, mediaType string) (string, error) {
	exempt, err := hasPermission(ctx, q, person, "administrator")
	if err != nil || exempt {
		return "", err
	}
	limits, err := effectiveLimits(ctx, q, person)
	if err != nil {
		return "", err
	}
	used, err := requestUsage(ctx, q, person, limits, time.Now())
	if err != nil {
		return "", err
	}
	limit, days, count, one := limits.MovieLimit, limits.MovieDays, used.Movies, "movie"
	switch mediaType {
	case "tv":
		limit, days, count, one = limits.SeasonLimit, limits.SeasonDays, used.Seasons, "season"
	case "album":
		limit, days, count, one = limits.AlbumLimit, limits.AlbumDays, used.Albums, "album"
	}
	if limit == nil {
		return "", nil
	}
	return strconv.Itoa(max(*limit-count, 0)) + " of " + plural(*limit, one, one+"s") + " in " + plural(days, "day", "days"), nil
}

// discordAsk makes the request.
func (a *App) discordAsk(ctx context.Context, actor Principal, discordID string, title titleRef, seasons []int) (discordbot.Message, error) {
	in := requestInput{titleRef: title, Seasons: seasons, AllSeasons: title.MediaType == "tv" && len(seasons) == 0}
	if !in.valid() {
		return discordbot.Message{Text: "This can't be requested."}, nil
	}
	requester, err := a.checkRequest(ctx, actor, in)
	if err != nil {
		return discordbot.Message{}, err
	}
	wanted, numbers, err := a.wantedTitle(ctx, actor, "", in)
	if err != nil {
		return discordbot.Message{}, err
	}
	_, approved, err := a.saveRequest(ctx, newRequest{actor: actor.UUID, requester: requester, input: in, title: wanted, seasons: numbers, discordUser: discordID,
		authority: func(ctx context.Context, tx *sql.Tx) error { return stillLinked(ctx, tx, discordID, actor.UUID) }})
	if err != nil {
		return discordbot.Message{}, err
	}
	text := "✅ Requested. Someone looks at it next. You get the answer as a message from this bot, and in MUM."
	if approved {
		text = "✅ Requested and approved. The bot sends you a message when it's ready."
	}
	return a.discordDone(ctx, actor, title, text), nil
}

// discordFollow lets someone hear about a request someone else made.
func (a *App) discordFollow(ctx context.Context, actor Principal, discordID string, title titleRef) (discordbot.Message, error) {
	_, err := a.saveFollow(ctx, newFollow{actor: actor.UUID, input: followInput{titleRef: title}, discordUser: discordID,
		authority: func(ctx context.Context, tx *sql.Tx) error { return stillLinked(ctx, tx, discordID, actor.UUID) }})
	if err != nil {
		return discordbot.Message{}, err
	}
	return a.discordDone(ctx, actor, title, "🔔 You get a message from this bot when it's approved, declined or ready."), nil
}

// discordDone shows a title after something was done with it. That happened,
// whatever becomes of the picture.
func (a *App) discordDone(ctx context.Context, actor Principal, title titleRef, text string) discordbot.Message {
	answer, err := a.discordTitleCard(ctx, actor, title, nil, discordSearch{})
	if err != nil {
		answer = discordbot.Message{}
	}
	answer.Menus, answer.Buttons, answer.Text = nil, nil, text
	return answer
}

// stillLinked checks that a Discord account still belongs to a MUM account
// that may be used.
func stillLinked(ctx context.Context, tx *sql.Tx, discordID, user string) error {
	person, err := linkedDiscordPerson(ctx, tx, discordID)
	if err == nil && person != user {
		err = ErrForbidden
	}
	return err
}
