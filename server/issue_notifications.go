package main

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
)

const (
	noticeIssueOpened  = "ISSUE_OPENED"
	noticeIssueReply   = "ISSUE_REPLY"
	noticeIssueUpdated = "ISSUE_UPDATED"
)

// issueNotices sends member replies to the people who manage issues and other
// updates to subscribers.
func issueNotices(ctx context.Context, tx *sql.Tx, issue int64, actor string, moderator, reply bool, now string) error {
	if reply && !moderator {
		return notifyIssueModerators(ctx, tx, issue, noticeIssueReply, now)
	}
	if err := resolveIssueNotices(ctx, tx, issue); err != nil {
		return err
	}
	return notifyIssueFollowers(ctx, tx, issue, actor)
}

// notifyIssueModerators adds a fresh shared notice for the issue,
// replacing an earlier one of the same kind so it is unread again.
func notifyIssueModerators(ctx context.Context, tx *sql.Tx, issue int64, kind, occurredAt string) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM admin_notifications WHERE issue_id=? AND notification_type=? AND audience='administrators'", issue, kind); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "INSERT INTO admin_notifications(notification_type,audience,issue_id,occurred_at) VALUES(?,'administrators',?,?)", kind, issue, occurredAt)
	return err
}

// notifyIssueFollowers tells the reporter, and the followers while the issue
// is public, that it was replied to or changed by someone else; one notice
// per issue for each, unread again each time.
func notifyIssueFollowers(ctx context.Context, tx *sql.Tx, issue int64, actor string) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM admin_notifications WHERE issue_id=? AND notification_type=? AND audience='recipient' AND recipient_uuid<>?", issue, noticeIssueUpdated, actor); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO admin_notifications(notification_type,audience,recipient_uuid,issue_id)
	 SELECT ?,'recipient',u.uuid,? FROM user_accounts u
	 WHERE u.uuid IN (SELECT reported_by FROM media_issues WHERE id=?
	  UNION SELECT f.user_uuid FROM issue_subscriptions f JOIN media_issues i ON i.id=f.issue_id WHERE f.issue_id=? AND i.visibility='public')
	  AND u.uuid<>? AND u.request_notifications=1 AND u.deleted_at IS NULL`, noticeIssueUpdated, issue, issue, issue, actor)
	return err
}

// resolveIssueNotices marks the issue's shared notices handled once someone
// who manages issues has replied or changed its status.
func resolveIssueNotices(ctx context.Context, tx *sql.Tx, issue int64) error {
	_, err := tx.ExecContext(ctx, "UPDATE admin_notifications SET resolved=1 WHERE issue_id=? AND audience='administrators' AND resolved=0", issue)
	return err
}

// issueNotice is what an issue notice is worded from.
type issueNotice struct {
	Kind  string
	Issue int64
	// Title and Year name an issue about a title; Subject names any other.
	Title   string
	Year    *int64
	Subject string
	// Who reported the issue, or replied to it in a reply notice.
	Who string
	// Problem is the kind of problem; Status the issue's status now.
	Problem, Status    string
	Progress, LastKind string
	// DuplicateOf is the issue it was closed as a duplicate of.
	DuplicateOf *int64
	// Yours is whether the recipient reported it rather than follows it.
	Yours bool
}

// text words the notice.
func (n issueNotice) text() (string, string) {
	name := fmt.Sprintf("%q", n.Subject)
	if n.Title != "" {
		name = fmt.Sprintf("%q", n.Title)
		if n.Year != nil {
			name = fmt.Sprintf("%q (%d)", n.Title, *n.Year)
		}
	}
	number := "#" + strconv.FormatInt(n.Issue, 10)
	switch n.Kind {
	case noticeIssueOpened:
		if n.LastKind == "reopened" {
			return "Issue " + number + " reopened", fmt.Sprintf("%s reopened %s.", n.Who, name)
		}
		if n.Title == "" {
			return "New issue " + number, fmt.Sprintf("%s reported %s: %s.", n.Who, name, issueKindLabels[n.Problem])
		}
		return "New issue " + number, fmt.Sprintf("%s reported a problem with %s: %s.", n.Who, name, issueKindLabels[n.Problem])
	case noticeIssueReply:
		return "Issue " + number + " reply", fmt.Sprintf("%s replied about %s.", n.Who, name)
	}
	if n.Kind == noticeIssueUpdated && n.LastKind == "progress" {
		labels := map[string]string{"open": "Open", "backlog": "Backlog", "todo": "Todo", "in_progress": "In progress", "in_review": "In review"}
		return "Issue " + number + " updated", name + " was moved to " + labels[n.Progress] + "."
	}
	about := name
	if n.Yours {
		about = "Your report on " + name
	}
	switch n.Status {
	case "fixed":
		return "Issue " + number + " completed", about + " was closed as completed."
	case "not_planned":
		return "Issue " + number + " closed", about + " was closed as not planned."
	case "duplicate":
		if n.DuplicateOf == nil {
			return "Issue " + number + " closed", about + " was closed as a duplicate."
		}
		return "Issue " + number + " closed", about + " was closed as a duplicate of #" + strconv.FormatInt(*n.DuplicateOf, 10) + "."
	}
	if n.Yours {
		return "Issue " + number + " reply", "There's a new reply about your report on " + name + "."
	}
	return "Issue " + number + " reply", "There's a new reply about " + name + "."
}

var issueKindLabels = map[string]string{"video": "Video", "audio": "Audio", "subtitles": "Subtitles", "playback": "Playback",
	"connection": "Can't connect", "account": "Account or sign-in", "requests": "Requests", "other": "Other"}

// issueWhere names the part of a show an issue is about; empty for a movie.
func issueWhere(season, episode *int64) string {
	switch {
	case season == nil:
		return ""
	case episode == nil && *season == 0:
		return "Specials"
	case episode == nil:
		return "Season " + strconv.FormatInt(*season, 10)
	case *season == 0:
		return "Specials · Episode " + strconv.FormatInt(*episode, 10)
	}
	return "Season " + strconv.FormatInt(*season, 10) + " · Episode " + strconv.FormatInt(*episode, 10)
}

// queueIssueChannelNotice posts a newly reported issue to the channels whose
// agents have the trigger. Channels may be seen by members, so an anonymous
// reporter stays unnamed there.
func queueIssueChannelNotice(ctx context.Context, tx *sql.Tx, issue int64) error {
	var visibility string
	if err := tx.QueryRowContext(ctx, "SELECT visibility FROM media_issues WHERE id=?", issue).Scan(&visibility); err != nil {
		return err
	}
	url := routedIssueURL(ctx, tx, issue)
	if visibility == "private" {
		return queueNotification(ctx, tx, privateIssueNotification(url, issue))
	}
	var subject, mediaType, title, poster, reporter, reporterUUID, kind, message, server string
	var anonymous bool
	var year, season, episode *int64
	err := tx.QueryRowContext(ctx, `SELECT i.subject,coalesce(t.media_type,''),coalesce(t.title,''),t.year,coalesce(t.poster,''),coalesce(`+humanNameSQL("u")+`,'Someone'),i.reported_by,i.anonymous,
	 i.kind,i.season_number,i.episode_number,coalesce(s.server_nickname,''),
	 coalesce((SELECT body FROM media_issue_posts p WHERE p.issue_id=i.id AND p.kind='message' ORDER BY p.id LIMIT 1),'')
	 FROM media_issues i LEFT JOIN request_titles t ON t.id=i.title_id LEFT JOIN media_servers s ON s.id=i.server_id LEFT JOIN user_accounts u ON u.uuid=i.reported_by WHERE i.id=?`, issue).
		Scan(&subject, &mediaType, &title, &year, &poster, &reporter, &reporterUUID, &anonymous, &kind, &season, &episode, &server, &message)
	if err != nil {
		return err
	}
	full, yearText := subject, ""
	if title != "" {
		full = title
		if year != nil {
			yearText = strconv.FormatInt(*year, 10)
			full = title + " (" + yearText + ")"
		}
	}
	problem := issueKindLabels[kind]
	if title != "" {
		problem += " · " + full
	}
	if where := issueWhere(season, episode); where != "" {
		problem += " · " + where
	}
	if server != "" {
		problem += " · " + server
	}
	if anonymous {
		reporter = anonymousName
	}
	ev := notificationEvent{Trigger: noticeIssueOpened, IssueID: issue, URL: url, Person: reporterUUID, MediaType: mediaType, Values: map[string]string{
		"subject": subject, "full_title": full, "title": title, "year": yearText, "media_type": map[string]string{"movie": "Movie", "tv": "TV show"}[mediaType],
		"reporter": reporter, "problem": problem, "message": message, "number": "#" + strconv.FormatInt(issue, 10),
	}}
	ev.Values["link"] = url
	ev.Thumbnail = posterThumbnail(poster)
	return queueNotification(ctx, tx, ev)
}

func routedIssueURL(ctx context.Context, q queryRower, issue int64) string {
	if public := publicAddressTx(ctx, q); public != "" {
		return public + "/issues/" + strconv.FormatInt(issue, 10)
	}
	return ""
}

func privateIssueNotification(url string, issue int64) notificationEvent {
	return notificationEvent{Trigger: noticeIssueOpened, IssueID: issue, PrivateIssue: true, URL: url,
		Values: map[string]string{"number": "#" + strconv.FormatInt(issue, 10)}}
}
