package main

import (
	"cmp"
	"context"
	"database/sql"
	"net/http"
	"slices"
	"strings"
	"time"
)

type issuePostView struct {
	ID                int64                 `json:"id"`
	Kind              string                `json:"kind"`
	Body              *string               `json:"body"`
	DuplicateOf       *int64                `json:"duplicate_of"`
	DuplicateSubject  *string               `json:"duplicate_subject"`
	DuplicateStatus   *string               `json:"duplicate_status"`
	DuplicateProgress *string               `json:"duplicate_progress"`
	DuplicatePrivate  bool                  `json:"duplicate_private"`
	DuplicateSource   *issueReferenceSource `json:"duplicate_source,omitempty"`
	MentionSource     *issueReferenceSource `json:"mention_source,omitempty"`
	MentionedIssues   []int64               `json:"mentioned_issues,omitempty"`
	Author            *string               `json:"author"`
	Owner             bool                  `json:"owner"` // written by the owner of MUM
	Role              *roleLook             `json:"role"`  // the author's highest role
	Reporter          bool                  `json:"reporter"`
	ActorRun          *int64                `json:"actor_run"`
	Mine              bool                  `json:"mine"`
	Revision          int64                 `json:"revision,omitempty"`
	CanEdit           bool                  `json:"can_edit,omitempty"`
	LastEditor        *string               `json:"last_editor,omitempty"`
	CreatedAt         string                `json:"created_at"`
}

type issueParticipant struct {
	Name string `json:"name"`
}

// issueThreadView is the issue page: the issue, its posts oldest first, and
// the people taking part.
type issueThreadView struct {
	Issue              issueView          `json:"issue"`
	Posts              []issuePostView    `json:"posts"`
	Participants       []issueParticipant `json:"participants"`
	FollowerNames      []string           `json:"follower_names,omitempty"`
	AnonymousFollowers int                `json:"anonymous_followers,omitempty"`
}

// issueThread serves GET /api/issues/{issue}: the issue and its posts, oldest first.
func (a *App) issueThread(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	session, err := a.sessionID(r)
	if err != nil {
		fail(w, 401, "UNAUTHENTICATED", "Sign in required")
		return
	}
	id, ok := issueID(w, r)
	if !ok {
		return
	}
	var thread issueThreadView
	err = a.readOnly(r.Context(), func(tx *sql.Tx) error {
		thread, err = a.readIssueThread(r.Context(), tx, actor.UUID, bearer(r), session, id)
		return err
	})
	if err != nil {
		issueError(w, err)
		return
	}
	respond(w, 200, thread)
}

// readIssueThread reads the issue page for the actor, with what they may do.
func (a *App) readIssueThread(ctx context.Context, tx *sql.Tx, actor, access, session string, id int64) (issueThreadView, error) {
	var thread issueThreadView
	viewer, st, err := issueAccess(ctx, tx, actor, access, id)
	if err != nil {
		return thread, err
	}
	can, err := st.abilities(ctx, tx, id)
	if err != nil {
		return thread, err
	}
	views, err := a.readIssues(ctx, tx, viewer, session, 1, false, "i.id=?", id)
	if err != nil {
		return thread, err
	}
	if len(views) == 0 {
		return thread, ErrNotFound
	}
	issue := views[0]
	issue.Can = &can
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(
	 SELECT 1 FROM media_issue_details_edits WHERE issue_id=? AND (? OR public))`, id, viewer.Moderator || issue.Mine).
		Scan(&issue.HasDetailsEdits); err != nil {
		return thread, err
	}
	if viewer.Moderator || issue.Visibility == "public" {
		thread.FollowerNames, thread.AnonymousFollowers, err = issueFollowerNames(ctx, tx, id, viewer.Reveal)
		if err != nil {
			return thread, err
		}
	}
	hide := issue.Anonymous && !st.SeeReporter
	posts, participants, err := readIssuePosts(ctx, tx, actor, viewer, st, &issue, hide)
	if err != nil {
		return thread, err
	}
	duplicates, err := issueDuplicateEvents(ctx, tx, id, viewer, st.Reporter, hide)
	if err != nil {
		return thread, err
	}
	mentions, err := issueReplyMentions(ctx, tx, viewer, id)
	if err != nil {
		return thread, err
	}
	for n := range posts {
		posts[n].MentionedIssues = mentions[posts[n].ID]
	}
	mentionEvents, err := issueMentionEvents(ctx, tx, viewer, id, st.Reporter, hide)
	if err != nil {
		return thread, err
	}
	if len(duplicates)+len(mentionEvents) > 0 {
		posts = append(posts, duplicates...)
		posts = append(posts, mentionEvents...)
		slices.SortFunc(posts, func(a, b issuePostView) int { return cmp.Compare(a.ID, b.ID) })
	}
	thread.Issue, thread.Posts, thread.Participants = issue, posts, participants
	return thread, nil
}

// readIssuePosts reads the issue's own posts, oldest first, and the people who
// wrote messages, the reporter first. hide keeps an anonymous reporter's name,
// owner mark and role from the viewer.
func readIssuePosts(ctx context.Context, tx *sql.Tx, actor string, viewer issueViewer, st issueState, issue *issueView, hide bool) ([]issuePostView, []issueParticipant, error) {
	id := issue.ID
	posts := []issuePostView{}
	participants := []issueParticipant{{Name: issue.Reporter}}
	rows, err := tx.QueryContext(ctx, `SELECT p.id,p.kind,p.body,p.duplicate_of,`+humanNameSQL("u")+`,coalesce(u.kind='owner',0),`+topRoleSQL("p.author_uuid")+`,coalesce(p.author_uuid=?,0),
	 coalesce(p.author_uuid=i.reported_by,0),p.created_at,p.author_uuid,p.revision,d.subject,coalesce(target.visibility='private' AND d.id IS NULL,0),
	 CASE WHEN d.id IS NOT NULL OR target.visibility='private' THEN CASE
	  WHEN target.state='open' THEN 'open' WHEN target.closure_reason='done' THEN 'fixed'
	  WHEN target.closure_reason='not_planned' THEN 'not_planned' ELSE 'duplicate' END END,
	 CASE WHEN d.id IS NOT NULL OR target.visibility='private' THEN target.progress END,
	 CASE WHEN ? AND latest.edited_by=i.reported_by THEN ? ELSE `+humanNameSQL("editor")+` END
	 FROM media_issue_posts p JOIN media_issues i ON i.id=p.issue_id LEFT JOIN user_accounts u ON u.uuid=p.author_uuid
	 LEFT JOIN media_issue_post_edits latest ON latest.post_id=p.id AND latest.revision=p.revision
	 LEFT JOIN user_accounts editor ON editor.uuid=latest.edited_by
	 LEFT JOIN media_issues target ON target.id=p.duplicate_of
	 LEFT JOIN media_issues d ON d.id=target.id AND (? OR d.reported_by=? OR (d.visibility='public' AND ?))
	 WHERE p.issue_id=? ORDER BY p.id`, actor, hide, anonymousName, viewer.Moderator, actor, viewer.View, id)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var lastActor string
	var actorRun int64
	seenParticipants := map[string]bool{st.Reporter: true}
	for rows.Next() {
		var p issuePostView
		var body, author, actorID, duplicateSubject, duplicateStatus, duplicateProgress, lastEditor, role sql.NullString
		var duplicateOf sql.NullInt64
		var revision int64
		if err := rows.Scan(&p.ID, &p.Kind, &body, &duplicateOf, &author, &p.Owner, &role, &p.Mine, &p.Reporter, &p.CreatedAt, &actorID, &revision, &duplicateSubject, &p.DuplicatePrivate, &duplicateStatus, &duplicateProgress, &lastEditor); err != nil {
			return nil, nil, err
		}
		if p.Role, err = readRoleLook(role); err != nil {
			return nil, nil, err
		}
		if p.Kind == "message" {
			p.Revision = revision
			p.CanEdit = st.canEditPost(p.Mine)
			p.LastEditor = nullText(lastEditor)
		}
		if actorID.Valid && actorID.String != "" {
			if actorID.String != lastActor {
				actorRun++
			}
			lastActor = actorID.String
			run := actorRun
			p.ActorRun = &run
		} else {
			lastActor = ""
		}
		p.Body, p.Author, p.DuplicateOf = nullText(body), nullText(author), nullInt64(duplicateOf)
		p.DuplicateSubject, p.DuplicateStatus, p.DuplicateProgress = nullText(duplicateSubject), nullText(duplicateStatus), nullText(duplicateProgress)
		if p.Reporter {
			p.Author = &issue.Reporter
			if hide {
				p.Owner, p.Role = false, nil
			}
		}
		if p.Kind == "message" && actorID.Valid && p.Author != nil && *p.Author != "" {
			if !seenParticipants[actorID.String] {
				seenParticipants[actorID.String] = true
				participants = append(participants, issueParticipant{Name: *p.Author})
			}
		}
		posts = append(posts, p)
	}
	return posts, participants, rows.Err()
}

// replyToIssue adds a message to an open or closed conversation.
func (a *App) replyToIssue(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	id, ok := issueID(w, r)
	if !ok {
		return
	}
	var in struct {
		Message string `json:"message"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if !validIssueMessage(in.Message) {
		fail(w, 400, "INVALID_ISSUE_POST", "Write a reply of up to 2,000 characters")
		return
	}
	if !a.issueLimits.allow(actor.UUID, time.Now()) {
		issueRateLimited(w)
		return
	}
	message := strings.TrimSpace(in.Message)
	mentions := issueMentionIDs(message, id)
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		viewer, st, err := actingIssue(r.Context(), tx, actor.UUID, bearer(r), id, false)
		if err != nil {
			return err
		}
		now := utcTimestamp(time.Now())
		var postID int64
		if err := tx.QueryRowContext(r.Context(), "INSERT INTO media_issue_posts(issue_id,author_uuid,kind,body,created_at) VALUES(?,?,'message',?,?) RETURNING id", id, actor.UUID, message, now).Scan(&postID); err != nil {
			return err
		}
		if len(mentions) > 0 {
			if err := saveIssueMentions(r.Context(), tx, viewer, postID, mentions); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(r.Context(), "UPDATE media_issues SET updated_at=? WHERE id=?", now, id); err != nil {
			return err
		}
		return issueNotices(r.Context(), tx, id, actor.UUID, st.Moderator, true, now)
	})
	if err != nil {
		issueError(w, err)
		return
	}
	respond(w, 201, map[string]any{"id": id})
}

type issueReferenceSource struct {
	ID         int64   `json:"id"`
	Visibility string  `json:"visibility"`
	Subject    *string `json:"subject"`
	Status     string  `json:"status"`
	Progress   string  `json:"progress"`
}

func issueDuplicateEvents(ctx context.Context, tx *sql.Tx, issue int64, viewer issueViewer, reporter string, hideReporter bool) ([]issuePostView, error) {
	// The first lifecycle event after a mark records when its link changed.
	rows, err := tx.QueryContext(ctx, `WITH viewer(uuid,staff,reveal,may_view,reporter,hide_reporter) AS (VALUES(?,?,?,?,?,?)),
	 marks AS (
	  SELECT id,issue_id,duplicate_of FROM media_issue_posts WHERE duplicate_of=? AND kind='duplicate' AND issue_id<>?
	 ),
	 events(post_id,kind) AS (
	  SELECT m.id,'marked_duplicate' FROM marks m
	  UNION ALL
	  SELECT n.id,'unmarked_duplicate' FROM marks m
	  JOIN media_issue_posts n ON n.id=(
	   SELECT p.id FROM media_issue_posts p
	   WHERE p.issue_id=m.issue_id AND p.id>m.id AND p.kind IN ('open','reopened','fixed','not_planned','duplicate')
	   ORDER BY p.id LIMIT 1
	  )
	  WHERE n.duplicate_of IS NOT m.duplicate_of
	 )
	 SELECT p.id,e.kind,s.id,s.visibility,d.subject,
	  CASE WHEN s.state='open' THEN 'open' WHEN s.closure_reason='done' THEN 'fixed'
	   WHEN s.closure_reason='not_planned' THEN 'not_planned' ELSE 'duplicate' END,s.progress,
	  p.created_at,`+humanNameSQL("u")+`,coalesce(p.author_uuid=v.uuid,0),
	  coalesce(p.author_uuid=v.reporter,0),coalesce(u.kind='owner',0),`+topRoleSQL("p.author_uuid")+`,
	  coalesce((v.hide_reporter AND p.author_uuid=v.reporter) OR
	   (p.author_uuid=s.reported_by AND ((s.visibility='private' AND NOT v.staff) OR (s.anonymous=1 AND NOT v.reveal)) AND p.author_uuid<>v.uuid),0)
	 FROM events e JOIN media_issue_posts p ON p.id=e.post_id JOIN media_issues s ON s.id=p.issue_id
	 LEFT JOIN user_accounts u ON u.uuid=p.author_uuid CROSS JOIN viewer v
	 LEFT JOIN media_issues d ON d.id=s.id AND (v.staff OR s.reported_by=v.uuid OR (s.visibility='public' AND v.may_view))`,
		viewer.UUID, viewer.Moderator, viewer.Reveal, viewer.View, reporter, hideReporter, issue, issue)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var posts []issuePostView
	for rows.Next() {
		source := issueReferenceSource{}
		post := issuePostView{DuplicateSource: &source}
		var subject, author, role sql.NullString
		var hideAuthor bool
		if err := rows.Scan(&post.ID, &post.Kind, &source.ID, &source.Visibility, &subject, &source.Status, &source.Progress, &post.CreatedAt, &author, &post.Mine, &post.Reporter, &post.Owner, &role, &hideAuthor); err != nil {
			return nil, err
		}
		var err error
		if post.Role, err = readRoleLook(role); err != nil {
			return nil, err
		}
		source.Subject = nullText(subject)
		post.Author = nullText(author)
		if hideAuthor {
			name := anonymousName
			post.Author, post.Owner, post.Role, post.Reporter = &name, false, nil, false
		}
		posts = append(posts, post)
	}
	return posts, rows.Err()
}
