package main

import (
	"context"
	"database/sql"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

var issueMentionNumber = regexp.MustCompile(`#[1-9][0-9]*`)

func issueMentionIDs(message string, source int64) []int64 {
	isWord := func(r rune) bool {
		return unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_' || r == '#'
	}
	var ids []int64
	for _, match := range issueMentionNumber.FindAllStringIndex(message, -1) {
		before, _ := utf8.DecodeLastRuneInString(message[:match[0]])
		after, _ := utf8.DecodeRuneInString(message[match[1]:])
		if isWord(before) || isWord(after) {
			continue
		}
		id, err := strconv.ParseInt(message[match[0]+1:match[1]], 10, 64)
		if err == nil && id != source && id < 1<<53 && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}

func saveIssueMentions(ctx context.Context, tx *sql.Tx, viewer issueViewer, postID int64, ids []int64) error {
	visible, access := viewer.visible()
	args := []any{postID}
	for _, id := range ids {
		args = append(args, id)
	}
	args = append(args, access...)
	_, err := tx.ExecContext(ctx, `INSERT INTO media_issue_mentions(post_id,issue_id)
	 SELECT ?,i.id FROM media_issues i WHERE i.id IN (?`+strings.Repeat(",?", len(ids)-1)+`) AND `+visible, args...)
	return err
}

func issueReplyMentions(ctx context.Context, tx *sql.Tx, viewer issueViewer, issueID int64) (map[int64][]int64, error) {
	visible, access := viewer.visible()
	args := append([]any{issueID}, access...)
	rows, err := tx.QueryContext(ctx, `SELECT m.post_id,i.id FROM media_issue_posts p
	 JOIN media_issue_mentions m ON m.post_id=p.id JOIN media_issues i ON i.id=m.issue_id
	 WHERE p.issue_id=? AND `+visible+` ORDER BY m.post_id,i.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	mentions := make(map[int64][]int64)
	for rows.Next() {
		var postID, target int64
		if err := rows.Scan(&postID, &target); err != nil {
			return nil, err
		}
		mentions[postID] = append(mentions[postID], target)
	}
	return mentions, rows.Err()
}

func issueMentionEvents(ctx context.Context, tx *sql.Tx, viewer issueViewer, issueID int64, reporter string, hideReporter bool) ([]issuePostView, error) {
	rows, err := tx.QueryContext(ctx, `WITH viewer(uuid,staff,reveal,may_view,reporter,hide_reporter) AS (VALUES(?,?,?,?,?,?))
	 SELECT p.id,p.created_at,i.id,i.visibility,d.subject,
	 CASE WHEN i.state='open' THEN 'open' WHEN i.closure_reason='done' THEN 'fixed'
	  WHEN i.closure_reason='not_planned' THEN 'not_planned' ELSE 'duplicate' END,i.progress,`+humanNameSQL("u")+`,
	 coalesce(d.id IS NOT NULL AND p.author_uuid=v.uuid,0),
	 coalesce(d.id IS NULL OR (v.hide_reporter AND p.author_uuid=v.reporter) OR
	  (i.anonymous AND p.author_uuid=i.reported_by AND NOT v.reveal AND p.author_uuid<>v.uuid),0)
	 FROM media_issue_mentions m JOIN media_issue_posts p ON p.id=m.post_id
	 JOIN media_issues i ON i.id=p.issue_id JOIN media_issues target ON target.id=m.issue_id
	 LEFT JOIN user_accounts u ON u.uuid=p.author_uuid CROSS JOIN viewer v
	 LEFT JOIN media_issues d ON d.id=i.id AND (v.staff OR i.reported_by=v.uuid OR (i.visibility='public' AND v.may_view))
	 WHERE m.issue_id=? AND (d.id IS NOT NULL OR (i.visibility='private' AND target.visibility='public'))`,
		viewer.UUID, viewer.Moderator, viewer.Reveal, viewer.View, reporter, hideReporter, issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var posts []issuePostView
	for rows.Next() {
		source := issueReferenceSource{}
		post := issuePostView{Kind: "mentioned", MentionSource: &source}
		var subject, author sql.NullString
		var hideAuthor bool
		if err := rows.Scan(&post.ID, &post.CreatedAt, &source.ID, &source.Visibility, &subject, &source.Status, &source.Progress, &author, &post.Mine, &hideAuthor); err != nil {
			return nil, err
		}
		source.Subject = nullText(subject)
		if hideAuthor {
			author = sql.NullString{String: anonymousName, Valid: true}
		}
		post.Author = nullText(author)
		posts = append(posts, post)
	}
	return posts, rows.Err()
}
