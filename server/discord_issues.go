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

// Reporting a problem from Discord. /issue looks for a title that is on a
// media server, and its button opens a form. What is sent becomes an issue in
// MUM like any other, of the account that linked the Discord account.

const (
	discordIssueCommand = "issue"

	pressFound   = "found"   // found:movie:PAGE:SEARCH, a page of titles
	pressReport  = "report"  // report:movie:ID:PAGE:SEARCH, opens the form
	pressProblem = "problem" // problem:movie:ID, the form itself

	fieldKind, fieldSeason, fieldEpisode, fieldMessage, fieldVisibility = "kind", "season", "episode", "message", "visibility"
)

func isIssuePress(press discordbot.Press) bool {
	action, _, _ := strings.Cut(press.Button, ":")
	return press.Command == discordIssueCommand || slices.Contains([]string{pressFound, pressReport, pressProblem}, action)
}

func (a *App) discordReporter(ctx context.Context, discordID string) (Principal, string, error) {
	return a.discordAccount(ctx, discordID, func(tx *sql.Tx, feature discoverSettings, person string) (string, error) {
		if !feature.Enabled {
			return "Problems with titles can't be reported right now.", nil
		}
		err := requirePermission(ctx, tx, person, "report_issues")
		if errors.Is(err, ErrForbidden) {
			return "Your MUM account can't report problems. Ask the people who run this server.", nil
		}
		return "", err
	})
}

// discordForm is the form a button opens, if it opens one for this person. If
// it doesn't, discordIssueAnswer says why.
func (a *App) discordForm(ctx context.Context, press discordbot.Press) (discordbot.Form, bool) {
	none := discordbot.Form{}
	action, rest, _ := strings.Cut(press.Button, ":")
	title, _, ok := readDiscordResult(rest)
	if action != pressReport || !ok || !press.Private {
		return none, false
	}
	s, err := readDiscordBotSettings(ctx, a.store.reader)
	if err != nil || !s.Enabled || press.Application != s.ApplicationID || !s.RequestsEnabled || !s.IssuesEnabled || press.Guild != s.RequestsGuildID || discordElsewhere(s, press) != "" {
		return none, false
	}
	if _, refusal, err := a.discordReporter(ctx, press.User); err != nil || refusal != "" {
		return none, false
	}
	kinds := []discordbot.Choice{}
	for _, kind := range issueKinds[title.MediaType] {
		kinds = append(kinds, discordbot.Choice{Label: issueKindLabels[kind], Value: kind})
	}
	form := discordbot.Form{ID: pressProblem + ":" + discordTitleID(title, nil), Title: "Report a problem",
		Fields: []discordbot.FormField{{ID: fieldKind, Label: "What is the problem with?", Choices: kinds}}}
	if title.MediaType == "tv" {
		form.Fields = append(form.Fields, discordbot.FormField{ID: fieldSeason, Label: "Season", Hint: "Leave empty for the whole show", Optional: true, Longest: 4},
			discordbot.FormField{ID: fieldEpisode, Label: "Episode", Hint: "Leave empty for the whole season", Optional: true, Longest: 5})
	}
	form.Fields = append(form.Fields, discordbot.FormField{ID: fieldMessage, Label: "What happens?", Hint: "For example: there's no sound after 20 minutes", Large: true, Longest: issueMessageMax},
		discordbot.FormField{ID: fieldVisibility, Label: "Who can see it", Choices: []discordbot.Choice{{Label: "Everyone who can view issues in MUM", Value: "public", Chosen: true}, {Label: "Only you and people who review issues", Value: "private"}}})
	return form, true
}

func (a *App) discordIssueAnswer(ctx context.Context, s discordBotSettings, press discordbot.Press) (discordbot.Message, error) {
	action, rest, _ := strings.Cut(press.Button, ":")
	kind, page, _ := strings.Cut(rest, ":")
	if press.Command != "" {
		kind = discordWordKind(press.Word)
	}
	if _, known := issueKinds[kind]; !known || kind == "" || press.Command == "" && !press.Private {
		return discordCommandGone, nil
	}
	if elsewhere := discordElsewhere(s, press); elsewhere != "" {
		return discordbot.Message{Text: elsewhere}, nil
	}
	actor, refusal, err := a.discordReporter(ctx, press.User)
	if err != nil || refusal != "" {
		return discordbot.Message{Text: refusal}, err
	}
	switch action {
	case "":
		return a.discordProblemTitles(ctx, actor, kind, discordSearch{1, press.Text})
	case pressFound:
		if back, ok := readDiscordSearch(page); ok {
			return a.discordProblemTitles(ctx, actor, kind, back)
		}
	case pressProblem:
		if title, _, ok := readDiscordTitle(rest); ok && press.Form != nil {
			return a.discordReport(ctx, actor, press, title)
		}
	}
	return discordCommandGone, nil
}

// discordProblemTitles shows what a search found on the media servers.
func (a *App) discordProblemTitles(ctx context.Context, actor Principal, kind string, search discordSearch) (discordbot.Message, error) {
	query := discordQuery(kind, search.query)
	if query == "" {
		return discordbot.Message{Text: "Type which title has the problem after the command."}, nil
	}
	found, more, refusal, err := a.discordFind(ctx, actor, kind, query)
	if err != nil || refusal != "" {
		return discordbot.Message{Text: refusal}, err
	}
	if len(found) == 0 {
		return discordNothing(kind, query), nil
	}
	found = slices.DeleteFunc(found, func(one discordFound) bool { return !one.available })
	if len(found) == 0 {
		return discordbot.Message{Text: "Nothing like **" + liveText(query) + "** is on a media server. Problems can only be reported with titles that are."}, nil
	}
	return discordList{intro: "Choose what has the problem. Results for", turn: pressFound, open: pressReport, kind: kind, query: query, page: search.page}.message(found, more), nil
}

// discordNumber reads a season or episode, which may be left empty.
func discordNumber(text string) (*int, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, true
	}
	number, err := strconv.Atoi(text)
	return &number, err == nil && number >= 0
}

// discordReport opens the issue. When it can't, the answer repeats what was
// written, so nobody has to write it again.
func (a *App) discordReport(ctx context.Context, actor Principal, press discordbot.Press, title titleRef) (discordbot.Message, error) {
	message := strings.TrimSpace(press.Form[fieldMessage])
	refuse := func(why string) (discordbot.Message, error) {
		answer := discordbot.Message{Text: why + " Nothing was reported."}
		if message != "" {
			answer.Text += "\n\nYou wrote:"
			answer.Embed = &discordbot.Embed{Description: liveMarkdown.Replace(clip(message, issueMessageMax)), Color: discordGrey}
		}
		return answer, nil
	}
	season, seasonOK := discordNumber(press.Form[fieldSeason])
	episode, episodeOK := discordNumber(press.Form[fieldEpisode])
	if !seasonOK || !episodeOK || episode != nil && season == nil {
		return refuse("Give the season and episode as numbers, such as 1 and 3. An episode needs its season.")
	}
	if !a.issueLimits.allow(actor.UUID, time.Now()) {
		return refuse("That's too many reports and replies this hour. Try again later.")
	}
	about, err := a.issueTitle(ctx, actor, title, nil)
	if problem, ok := errors.AsType[*requestProblem](err); ok {
		return refuse(liveMarkdown.Replace(problem.message) + ".")
	}
	if err != nil {
		return discordbot.Message{}, err
	}
	in := issueInput{titleRef: about.titleRef, Kind: press.Form[fieldKind], Message: message, Visibility: press.Form[fieldVisibility], Season: season, Episode: episode}
	in.Subject = discordSubject(about, in)
	if !in.normalize() {
		return refuse("The form isn't complete, or a number in it is wrong.")
	}
	id, err := a.saveIssue(ctx, issueReport{actor: actor.UUID, input: in, title: about,
		authority: func(ctx context.Context, tx *sql.Tx) error { return stillLinked(ctx, tx, press.User, actor.UUID) }})
	if errors.Is(err, errIssueReport) {
		return refuse("Your MUM account can't report problems.")
	}
	if err != nil {
		return discordbot.Message{}, err
	}
	return discordbot.Message{Text: "✅ Thanks, this is issue #" + strconv.FormatInt(id, 10) + " now. You find the answers in MUM, under Issues."}, nil
}

// discordSubject names an issue after its kind and title, such as Audio
// problem with Heat (1995).
func discordSubject(title requestTitle, in issueInput) string {
	subject := "Problem with "
	if in.Kind != "other" {
		subject = issueKindLabels[in.Kind] + " problem with "
	}
	where := ""
	if in.Season != nil {
		where = ", " + strings.ToLower(discordSeasonName(*in.Season))
		if in.Episode != nil {
			where += " episode " + strconv.Itoa(*in.Episode)
		}
	}
	name := title.Title
	if title.Artist != "" {
		name = title.Artist + " – " + name
	}
	return subject + shorten(discordTitleName(name, title.Year), issueSubjectMax-len(subject)-len(where)) + where
}
