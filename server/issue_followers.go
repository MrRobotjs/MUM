package main

import (
	"context"
	"database/sql"
	"net/http"
	"time"
)

// followIssue serves POST /api/issues/{issue}/follow: someone with the same
// problem says "me too". Only open public issues someone else reported can be
// followed, by people who may report issues.
func (a *App) followIssue(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	id, ok := issueID(w, r)
	if !ok {
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		viewer, st, err := issueAccess(r.Context(), tx, actor.UUID, bearer(r), id)
		switch {
		case err != nil:
			return err
		case !viewer.Report || !viewer.View:
			return errIssueReport
		case st.Owns || st.Status != "open" || st.Visibility != "public":
			return errIssueFollow
		}
		if _, err := tx.ExecContext(r.Context(), "DELETE FROM media_issue_follow_opt_outs WHERE issue_id=? AND user_uuid=?", id, actor.UUID); err != nil {
			return err
		}
		_, err = tx.ExecContext(r.Context(), `INSERT INTO media_issue_followers(issue_id,user_uuid,created_at,name_public) VALUES(?,?,?,1)
		 ON CONFLICT(issue_id,user_uuid) DO UPDATE SET name_public=1`, id, actor.UUID, utcTimestamp(time.Now()))
		return err
	})
	if err != nil {
		issueError(w, err)
		return
	}
	respond(w, 200, map[string]any{"id": id, "following": true})
}

// unfollowIssue serves DELETE /api/issues/{issue}/follow.
func (a *App) unfollowIssue(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	id, ok := issueID(w, r)
	if !ok {
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := accountPreferenceAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(r.Context(), `INSERT OR IGNORE INTO media_issue_follow_opt_outs(issue_id,user_uuid)
		 SELECT issue_id,user_uuid FROM issue_subscriptions WHERE issue_id=? AND user_uuid=?`, id, actor.UUID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(r.Context(), "DELETE FROM media_issue_followers WHERE issue_id=? AND user_uuid=?", id, actor.UUID); err != nil {
			return err
		}
		return pruneIssueFollowerNotices(r.Context(), tx)
	})
	if err != nil {
		issueError(w, err)
		return
	}
	respond(w, 200, map[string]any{"id": id, "following": false})
}

func issueFollowerNames(ctx context.Context, tx *sql.Tx, issue int64, reveal bool) ([]string, int, error) {
	rows, err := tx.QueryContext(ctx, `SELECT CASE WHEN ? OR f.name_public THEN coalesce(nullif(`+humanNameSQL("u")+`,''),'Someone') END AS name
	 FROM issue_subscriptions f JOIN user_accounts u ON u.uuid=f.user_uuid
	 WHERE f.issue_id=? ORDER BY name COLLATE NOCASE,u.uuid`, reveal, issue)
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
