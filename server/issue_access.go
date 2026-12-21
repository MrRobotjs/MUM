package main

import (
	"context"
	"database/sql"
	"net/http"
	"time"
)

func (a *App) setIssueConversationLock(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "manage_issues")
	if !ok {
		return
	}
	id, ok := issueID(w, r)
	if !ok {
		return
	}
	var in struct {
		Locked   *bool `json:"locked"`
		Revision int64 `json:"revision"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if in.Locked == nil || in.Revision < 1 {
		fail(w, 400, "INVALID_CONVERSATION_LOCK", "Choose a conversation lock state and provide the issue revision")
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		_, st, err := issueAccess(r.Context(), tx, actor.UUID, bearer(r), id)
		if err != nil {
			return err
		}
		if !st.Moderator {
			return ErrForbidden
		}
		if st.Revision != in.Revision || st.ConversationLocked == *in.Locked {
			return ErrConflict
		}
		if _, err := tx.ExecContext(r.Context(), "UPDATE media_issues SET conversation_locked=?,revision=revision+1,updated_at=? WHERE id=?",
			*in.Locked, utcTimestamp(time.Now()), id); err != nil {
			return err
		}
		return auditDetails(r.Context(), tx, actor.UUID, "issue.conversation_lock", map[string]any{"issue_id": id, "locked": *in.Locked})
	})
	if err != nil {
		issueError(w, err)
		return
	}
	respond(w, 200, map[string]any{"id": id, "conversation_locked": *in.Locked})
}

func issueFollowerNames(ctx context.Context, tx *sql.Tx, issue int64, staff bool) ([]string, int, error) {
	rows, err := tx.QueryContext(ctx, `SELECT CASE WHEN ? OR f.name_public THEN coalesce(nullif(`+humanNameSQL("u")+`,''),'Someone') END AS name
	 FROM issue_subscriptions f JOIN user_accounts u ON u.uuid=f.user_uuid
	 WHERE f.issue_id=? ORDER BY name COLLATE NOCASE,u.uuid`, staff, issue)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var names []string
	anonymous := 0
	for rows.Next() {
		var name sql.NullString
		if err := rows.Scan(&name); err != nil {
			return nil, 0, err
		}
		if name.Valid {
			names = append(names, name.String)
		} else {
			anonymous++
		}
	}
	return names, anonymous, rows.Err()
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
	rows, err := tx.QueryContext(ctx, `WITH viewer(uuid,staff,may_view,reporter,hide_reporter) AS (VALUES(?,?,?,?,?)),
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
	   (p.author_uuid=s.reported_by AND (s.visibility='private' OR s.anonymous=1) AND NOT v.staff AND p.author_uuid<>v.uuid),0)
	 FROM events e JOIN media_issue_posts p ON p.id=e.post_id JOIN media_issues s ON s.id=p.issue_id
	 LEFT JOIN user_accounts u ON u.uuid=p.author_uuid CROSS JOIN viewer v
	 LEFT JOIN media_issues d ON d.id=s.id AND (v.staff OR s.reported_by=v.uuid OR (s.visibility='public' AND v.may_view))`,
		viewer.UUID, viewer.Moderator, viewer.View, reporter, hideReporter, issue, issue)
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

// pruneIssueFollowerNotices also invalidates the affected inboxes.
func pruneIssueFollowerNotices(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `WITH subscriptions AS MATERIALIZED (SELECT issue_id,user_uuid FROM issue_subscriptions)
	 DELETE FROM admin_notifications AS n
	 WHERE n.notification_type='ISSUE_UPDATED' AND EXISTS (
	  SELECT 1 FROM media_issues i WHERE i.id=n.issue_id AND i.reported_by<>n.recipient_uuid
	  AND (i.visibility='private' OR NOT EXISTS (
	   SELECT 1 FROM subscriptions f WHERE f.issue_id=i.id AND f.user_uuid=n.recipient_uuid
	  ))
	 )`)
	return err
}
