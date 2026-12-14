package main

import (
	"context"
	"database/sql"
	"net/http"
	"time"
)

func (a *App) setIssueConversationLock(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r, true)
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
		if !st.Staff {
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
