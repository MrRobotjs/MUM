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

// Requesting from Discord. /request looks for a movie or show, and only the
// person who asked sees the answer. It goes through the same checks as on
// Discover, for the MUM account that linked the Discord account: permissions,
// limits, blocked titles and what is already there. Nothing is kept between
// two presses; each button and menu says itself what it is about.

const (
	discordCommand = "request"

	pressTitles  = "titles"  // choosing another result; the rest is the search
	pressSeasons = "seasons" // choosing seasons; the rest is the show
	pressAsk     = "ask"     // ask:movie:ID, ask:tv:ID or ask:tv:ID:1,2
	pressApprove = "approve" // the rest is the request
	pressDecline = "decline"
)

const (
	// discordSearchLimit leaves room for a menu's name in front of the search.
	discordSearchLimit = 80
	// discordSeasonsChosen keeps the chosen seasons within a button's ID.
	discordSeasonsChosen = 15
	discordOverview      = 350
)

// discordRequestsOff is the problem shown while MUM takes no requests.
const discordRequestsOff = "requests_off"

const discordLinkFirst = "Link your Discord account in MUM first: open Account Settings and choose Linked accounts."

func isRequestPress(button string) bool {
	action, _, _ := strings.Cut(button, ":")
	return slices.Contains([]string{pressTitles, pressSeasons, pressAsk, pressApprove, pressDecline}, action)
}

func (a *App) discordRequestAnswer(ctx context.Context, s discordBotSettings, press discordbot.Press) (discordbot.Message, error) {
	gone := discordbot.Message{Text: "This no longer does anything. Use /request again."}
	action, rest, _ := strings.Cut(press.Button, ":")
	if !s.RequestsEnabled || press.Guild != s.RequestsGuildID || press.Command != "" && press.Command != discordCommand {
		return gone, nil
	}
	if action == pressApprove || action == pressDecline {
		return a.discordReviewAnswer(ctx, s, press, action == pressApprove, rest)
	}
	if press.Command == "" && !press.Private {
		return gone, nil
	}
	if s.RequestsChannelID != "" && press.Channel != s.RequestsChannelID {
		return discordbot.Message{Text: "Requests only work in <#" + s.RequestsChannelID + ">."}, nil
	}
	actor, refusal, err := a.discordRequester(ctx, press.User)
	if err != nil || refusal != "" {
		return discordbot.Message{Text: refusal}, err
	}
	var answer discordbot.Message
	switch action {
	case "":
		answer, err = a.discordSearchAnswer(ctx, actor, press.Text, titleRef{})
	case pressTitles:
		if len(press.Values) != 1 {
			return gone, nil
		}
		title, _, ok := readDiscordTitle(press.Values[0])
		if !ok {
			return gone, nil
		}
		answer, err = a.discordSearchAnswer(ctx, actor, rest, title)
	case pressSeasons:
		title, seasons, ok := readDiscordTitle(rest + ":" + strings.Join(press.Values, ","))
		if !ok || title.MediaType != "tv" || len(seasons) == 0 {
			return gone, nil
		}
		answer, err = a.discordTitleAnswer(ctx, actor, title, seasons)
	case pressAsk:
		title, seasons, ok := readDiscordTitle(rest)
		if !ok {
			return gone, nil
		}
		answer, err = a.discordAsk(ctx, actor, press.User, title, seasons)
	}
	if problem, ok := errors.AsType[*requestProblem](err); ok {
		return discordbot.Message{Text: liveMarkdown.Replace(problem.message) + "."}, nil
	}
	return answer, err
}

// discordTitleID names a title, and seasons of it, in a button or menu.
func discordTitleID(title titleRef, seasons []int) string {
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
	number, err := strconv.ParseInt(parts[1], 10, 64)
	title = titleRef{MediaType: parts[0], TMDBID: number}
	if err != nil || title.MediaType != "movie" && title.MediaType != "tv" || !title.valid() {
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

// discordRequester is the MUM account behind a Discord account, or why it
// can't request now.
func (a *App) discordRequester(ctx context.Context, discordID string) (actor Principal, refusal string, err error) {
	tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return actor, "", err
	}
	defer tx.Rollback()
	feature, err := readDiscoverSettings(ctx, tx)
	if err != nil {
		return actor, "", err
	}
	if !feature.allows("movie") && !feature.allows("tv") {
		return actor, "MUM takes no requests for movies and shows right now.", nil
	}
	person, err := linkedDiscordPerson(ctx, tx, discordID)
	if err != nil {
		return actor, "", err
	}
	if person == "" {
		return actor, discordLinkFirst, nil
	}
	allowed := false
	for _, kind := range []string{"movie", "tv"} {
		err := requireRequestPermission(ctx, tx, person, kind, false)
		if err != nil && !errors.Is(err, ErrForbidden) {
			return actor, "", err
		}
		allowed = allowed || err == nil
	}
	if !allowed {
		return actor, "Your MUM account can't request movies or shows. Ask the people who run this server.", nil
	}
	if !a.discoverLimits.allow(person, time.Now()) {
		return actor, "That was a lot at once. Wait a minute and try again.", nil
	}
	actor, err = loadPrincipal(ctx, tx, person)
	return actor, "", err
}

// discordSearchAnswer shows one result of a search, the first unless another
// was chosen, with the others in a menu.
func (a *App) discordSearchAnswer(ctx context.Context, actor Principal, query string, chosen titleRef) (discordbot.Message, error) {
	query = strings.Join(strings.Fields(query), " ")
	if runes := []rune(query); len(runes) > discordSearchLimit {
		query = string(runes[:discordSearchLimit])
	}
	if query == "" {
		return discordbot.Message{Text: "Type what you are looking for after /request."}, nil
	}
	titles, _, _, err := a.searchTitles(ctx, query, "", 1)
	if errors.Is(err, errSearchUnavailable) {
		return discordbot.Message{Text: "Searching doesn't work right now. Try again in a moment."}, nil
	}
	if err == nil {
		err = a.fillAvailability(ctx, actor, "", titles)
	}
	if err != nil {
		return discordbot.Message{}, err
	}
	titles = slices.DeleteFunc(titles, func(t *discoverTitle) bool { return t.Blocked })
	titles = titles[:min(len(titles), discordbot.MenuChoices)]
	if len(titles) == 0 {
		return discordbot.Message{Text: "Nothing found for **" + liveText(query) + "**. Check the spelling."}, nil
	}
	if chosen.TMDBID == 0 {
		chosen = titleRef{MediaType: titles[0].MediaType, TMDBID: titles[0].TMDBID}
	}
	answer, err := a.discordTitleAnswer(ctx, actor, chosen, nil)
	if err != nil {
		return answer, err
	}
	menu := discordbot.Menu{ID: pressTitles + ":" + query, Hint: "Choose another result"}
	for _, t := range titles {
		if t.MediaType == chosen.MediaType && t.TMDBID == chosen.TMDBID {
			continue
		}
		menu.Choices = append(menu.Choices, discordbot.Choice{Label: clip(discordTitleName(t.Title, t.Year), discordbot.MenuText-1), About: mediaTypeLabels[t.MediaType],
			Value: discordTitleID(titleRef{MediaType: t.MediaType, TMDBID: t.TMDBID}, nil)})
	}
	if len(menu.Choices) > 0 {
		answer.Menus = append(answer.Menus, menu)
	}
	return answer, nil
}

func discordTitleName(title string, year *int) string {
	if year != nil {
		title += " (" + strconv.Itoa(*year) + ")"
	}
	return title
}

// discordTitleAnswer shows a title with what can be requested of it. For a
// show, chosen are the seasons picked from its menu.
func (a *App) discordTitleAnswer(ctx context.Context, actor Principal, title titleRef, chosen []int) (discordbot.Message, error) {
	details, _, err := a.titleDetails(ctx, title.MediaType, title.TMDBID, nil)
	if errors.Is(err, errTMDBNotFound) {
		return discordbot.Message{Text: "This title is gone. Search again with /request."}, nil
	}
	if err != nil {
		return discordbot.Message{Text: "This title can't be looked up right now. Try again in a moment."}, nil
	}
	if err := a.fillAvailability(ctx, actor, "", []*discoverTitle{&details.discoverTitle}); err != nil {
		return discordbot.Message{}, err
	}
	if details.Blocked {
		return discordbot.Message{}, titleBlocked
	}
	embed := &discordbot.Embed{Title: liveKindIcon(discordKind(title.MediaType)) + " " + liveText(discordTitleName(details.Title, details.Year)), Description: liveMarkdown.Replace(clip(details.Overview, discordOverview)), Color: discordBlue}
	if poster := publicPoster(details.poster); poster != "" {
		embed.Thumbnail = &discordbot.Image{URL: poster}
	}
	answer := discordbot.Message{Embed: embed}
	field := func(name, value string) {
		if value != "" {
			embed.Fields = append(embed.Fields, discordbot.Field{Name: name, Value: value, Inline: true})
		}
	}
	field("Kind", mediaTypeLabels[title.MediaType])
	allowed := requireRequestPermission(ctx, a.store.reader, actor.UUID, title.MediaType, false)
	if allowed != nil && !errors.Is(allowed, ErrForbidden) {
		return answer, allowed
	}
	if title.MediaType == "movie" {
		field("Status", discordTitleStatus(len(details.Availability) > 0, details.Request))
		if allowed == nil && len(details.Availability) == 0 && details.Request == nil {
			answer.Buttons = []discordbot.Button{{ID: pressAsk + ":" + discordTitleID(title, nil), Label: "Request", Style: discordbot.ButtonPrimary}}
		}
	} else if err := a.discordSeasons(ctx, details, title, chosen, allowed == nil, &answer, field); err != nil {
		return answer, err
	}
	if allowed != nil {
		answer.Text = "Your MUM account can't request " + mediaTypeWords[title.MediaType].Many + "."
		return answer, nil
	}
	left, err := discordAllowance(ctx, a.store.reader, actor.UUID, title.MediaType)
	field("Left", left)
	return answer, err
}

// discordKind is the kind liveKindIcon knows a title by.
func discordKind(mediaType string) string {
	if mediaType == "tv" {
		return "show"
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

// discordSeasons adds where a show's seasons stand, and the menu and button to
// request the ones nobody has or asked for.
func (a *App) discordSeasons(ctx context.Context, details discoverDetails, title titleRef, chosen []int, allowed bool, answer *discordbot.Message, field func(name, value string)) error {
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
	field("Status", discordTitleStatus(whole == 0 && len(requested) == 0 && len(available) > 0, details.Request))
	field("Available", discordSeasonList(available))
	field("Requested", discordSeasonList(requested))
	if !allowed || len(free) == 0 {
		return nil
	}
	chosen = slices.DeleteFunc(chosen, func(number int) bool {
		return !slices.ContainsFunc(free, func(s discoverSeason) bool { return s.Number == number })
	})
	if len(chosen) > 0 {
		field("Chosen", discordSeasonList(chosen))
		answer.Buttons = append(answer.Buttons, discordbot.Button{ID: pressAsk + ":" + discordTitleID(title, chosen), Label: "Request " + plural(len(chosen), "season", "seasons"), Style: discordbot.ButtonPrimary})
	} else if whole > 0 {
		label := "Request every season"
		if len(available)+len(requested) > 0 {
			label = "Request the missing seasons"
		}
		answer.Buttons = append(answer.Buttons, discordbot.Button{ID: pressAsk + ":" + discordTitleID(title, nil), Label: label, Style: discordbot.ButtonPrimary})
	}
	// Of a very long show the newest seasons are the ones offered.
	slices.SortFunc(free, func(a, b discoverSeason) int { return b.Number - a.Number })
	free = free[:min(len(free), discordbot.MenuChoices)]
	menu := discordbot.Menu{ID: pressSeasons + ":" + discordTitleID(title, nil), Hint: "Or choose seasons", Most: min(len(free), discordSeasonsChosen)}
	for _, season := range slices.Backward(free) {
		menu.Choices = append(menu.Choices, discordbot.Choice{Label: discordSeasonName(season.Number), Value: strconv.Itoa(season.Number), About: plural(season.Episodes, "episode", "episodes")})
	}
	answer.Menus = append(answer.Menus, menu)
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
	if mediaType == "tv" {
		limit, days, count, one = limits.SeasonLimit, limits.SeasonDays, used.Seasons, "season"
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
	answer, err := a.discordTitleAnswer(ctx, actor, title, nil)
	if err != nil {
		// The request is made, whatever became of the picture of it.
		answer = discordbot.Message{}
	}
	answer.Menus, answer.Buttons = nil, nil
	answer.Text = "✅ Requested. Someone looks at it next. You get the answer as a message from this bot, and in MUM."
	if approved {
		answer.Text = "✅ Requested and approved. The bot sends you a message when it's ready."
	}
	return answer, nil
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
