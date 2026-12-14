package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

func (st issueState) canEditPost(mine bool) bool {
	return st.Staff || (mine && !st.ConversationLocked)
}

func issuePostID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("post"), 10, 64)
	if err != nil || id < 1 {
		fail(w, 404, "NOT_FOUND", "No such issue message")
		return 0, false
	}
	return id, true
}

func (a *App) editIssuePost(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r, false)
	if !ok {
		return
	}
	issue, ok := issueID(w, r)
	if !ok {
		return
	}
	post, ok := issuePostID(w, r)
	if !ok {
		return
	}
	var in struct {
		Message  string `json:"message"`
		Revision int64  `json:"revision"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if in.Revision < 1 || !validIssueMessage(in.Message) {
		fail(w, 400, "INVALID_ISSUE_POST", "Write a message of up to 2,000 characters and provide its current revision")
		return
	}
	ctx := r.Context()
	message := strings.TrimSpace(in.Message)
	err := a.store.write(ctx, func(tx *sql.Tx) error {
		viewer, st, err := issueAccess(ctx, tx, actor.UUID, bearer(r), issue)
		if err != nil {
			return err
		}
		var oldMessage string
		var revision int64
		var mine bool
		err = tx.QueryRowContext(ctx, "SELECT body,revision,coalesce(author_uuid=?,0) FROM media_issue_posts WHERE id=? AND issue_id=? AND kind='message'", actor.UUID, post, issue).
			Scan(&oldMessage, &revision, &mine)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if !st.canEditPost(mine) {
			if mine && st.ConversationLocked {
				return errIssueLocked
			}
			return ErrForbidden
		}
		if revision != in.Revision {
			return ErrConflict
		}
		if oldMessage == message {
			return nil
		}
		now := utcTimestamp(time.Now())
		if _, err := tx.ExecContext(ctx, "UPDATE media_issue_posts SET body=?,revision=revision+1 WHERE id=?", message, post); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO media_issue_post_edits(post_id,revision,edited_by,edited_at,previous_body) VALUES(?,?,?,?,?)", post, revision+1, actor.UUID, now, oldMessage); err != nil {
			return err
		}
		return updateIssuePostMentions(ctx, tx, viewer, issue, post, oldMessage, message)
	})
	if err != nil {
		issueError(w, err)
		return
	}
	respond(w, 200, map[string]int64{"id": post})
}

func (a *App) issuePostRevision(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r, false)
	if !ok {
		return
	}
	issue, ok := issueID(w, r)
	if !ok {
		return
	}
	post, ok := issuePostID(w, r)
	if !ok {
		return
	}
	revision, err := strconv.ParseInt(r.PathValue("revision"), 10, 64)
	if err != nil || revision < 1 {
		issueError(w, ErrNotFound)
		return
	}
	ctx := r.Context()
	var body, previous sql.NullString
	err = a.readOnly(ctx, func(tx *sql.Tx) error {
		if _, _, err := issueAccess(ctx, tx, actor.UUID, bearer(r), issue); err != nil {
			return err
		}
		return tx.QueryRowContext(ctx, `SELECT CASE WHEN p.revision=?1 THEN p.body ELSE next_edit.previous_body END, edit.previous_body
		 FROM media_issue_posts p
		 LEFT JOIN media_issue_post_edits edit ON edit.post_id=p.id AND edit.revision=?1
		 LEFT JOIN media_issue_post_edits next_edit ON next_edit.post_id=p.id AND next_edit.revision=?1+1
		 WHERE p.id=?2 AND p.issue_id=?3 AND p.kind='message' AND p.revision>=?1
		   AND (?1=1 OR edit.revision IS NOT NULL)`, revision, post, issue).Scan(&body, &previous)
	})
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	if err != nil {
		issueError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, 200, struct {
		Body         *string `json:"body"`
		PreviousBody *string `json:"previous_body"`
	}{nullText(body), nullText(previous)})
}

func updateIssuePostMentions(ctx context.Context, tx *sql.Tx, viewer issueViewer, issue, post int64, previous, message string) error {
	oldIDs := issueMentionIDs(previous, issue)
	newIDs := issueMentionIDs(message, issue)
	for _, id := range oldIDs {
		if !slices.Contains(newIDs, id) {
			if _, err := tx.ExecContext(ctx, "DELETE FROM media_issue_mentions WHERE post_id=? AND issue_id=?", post, id); err != nil {
				return err
			}
		}
	}
	added := slices.DeleteFunc(newIDs, func(id int64) bool { return slices.Contains(oldIDs, id) })
	if len(added) == 0 {
		return nil
	}
	return saveIssueMentions(ctx, tx, viewer, post, added)
}

type issuePostEditView struct {
	Revision int64   `json:"revision"`
	Editor   *string `json:"editor"`
	EditedAt string  `json:"edited_at"`
}

func (a *App) issuePostEdits(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r, false)
	if !ok {
		return
	}
	issue, ok := issueID(w, r)
	if !ok {
		return
	}
	post, ok := issuePostID(w, r)
	if !ok {
		return
	}
	var before int64
	if raw := r.URL.Query().Get("before"); raw != "" {
		var err error
		before, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || before < 2 {
			fail(w, 400, "INVALID_ISSUE_POST", "Provide a valid edit revision")
			return
		}
	}
	ctx := r.Context()
	const pageSize = 20
	edits := make([]issuePostEditView, 0, pageSize)
	err := a.readOnly(ctx, func(tx *sql.Tx) error {
		viewer, st, err := issueAccess(ctx, tx, actor.UUID, bearer(r), issue)
		if err != nil {
			return err
		}
		var anonymous bool
		err = tx.QueryRowContext(ctx, `SELECT i.anonymous FROM media_issue_posts p JOIN media_issues i ON i.id=p.issue_id
		 WHERE p.id=? AND p.issue_id=? AND p.kind='message'`, post, issue).Scan(&anonymous)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		hideReporter := anonymous && !viewer.Staff && viewer.UUID != st.Reporter
		rows, err := tx.QueryContext(ctx, `SELECT e.revision,CASE WHEN ? AND e.edited_by=? THEN ? ELSE `+humanNameSQL("u")+` END,e.edited_at
		 FROM media_issue_post_edits e LEFT JOIN user_accounts u ON u.uuid=e.edited_by
		 WHERE e.post_id=? AND (?=0 OR e.revision<?)
		 ORDER BY e.revision DESC LIMIT ?`, hideReporter, st.Reporter, anonymousName, post, before, before, pageSize+1)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var edit issuePostEditView
			var editor sql.NullString
			if err := rows.Scan(&edit.Revision, &editor, &edit.EditedAt); err != nil {
				return err
			}
			edit.Editor = nullText(editor)
			edits = append(edits, edit)
		}
		return rows.Err()
	})
	if err != nil {
		issueError(w, err)
		return
	}
	var next *int64
	if len(edits) > pageSize {
		edits = edits[:pageSize]
		next = &edits[pageSize-1].Revision
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, 200, struct {
		Edits []issuePostEditView `json:"edits"`
		Next  *int64              `json:"next_before"`
	}{edits, next})
}
