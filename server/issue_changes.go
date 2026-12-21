package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"time"
)

type issueStatusChange struct {
	Status      string `json:"status"`
	Progress    string `json:"progress"`
	DuplicateOf *int64 `json:"duplicate_of"`
	Revision    int64  `json:"revision"`
}

// setIssueStatus serves PUT /api/issues/{issue}/status with {status,
// duplicate_of, revision}. A status change is recorded in the thread.
func (a *App) setIssueStatus(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	id, ok := issueID(w, r)
	if !ok {
		return
	}
	var in issueStatusChange
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if !slices.Contains([]string{"open", "fixed", "not_planned", "duplicate"}, in.Status) || in.Revision < 1 ||
		(in.Progress != "" && (in.Status != "open" || !slices.Contains([]string{"backlog", "todo", "in_progress", "in_review"}, in.Progress))) || (in.Status == "duplicate") != (in.DuplicateOf != nil) || in.DuplicateOf != nil && *in.DuplicateOf < 1 {
		fail(w, 400, "INVALID_ISSUE_STATUS", "Choose open, fixed, not planned, or the issue this one duplicates")
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		_, st, err := issueAccess(r.Context(), tx, actor.UUID, bearer(r), id)
		if err != nil {
			return err
		}
		if !st.Moderator {
			can, err := st.abilities(r.Context(), tx, id)
			if err != nil {
				return err
			}
			if in.Progress != "" || !slices.Contains(can.Statuses, in.Status) {
				return errIssueStatus
			}
		}
		sameStatus := st.Status == in.Status
		if sameStatus && in.Status == "duplicate" && in.DuplicateOf != nil && (st.DuplicateOf == nil || *st.DuplicateOf != *in.DuplicateOf) {
			sameStatus = false
		}
		if st.Revision != in.Revision || sameStatus {
			return ErrConflict
		}
		if in.DuplicateOf != nil {
			if err := duplicateTarget(r.Context(), tx, id, *in.DuplicateOf, st.Reporter); err != nil {
				return err
			}
		}
		return applyIssueStatus(r.Context(), tx, id, actor.UUID, st, in)
	})
	if err != nil {
		issueError(w, err)
		return
	}
	respond(w, 200, map[string]any{"id": id, "status": in.Status})
}

func applyIssueStatus(ctx context.Context, tx *sql.Tx, id int64, actor string, st issueState, in issueStatusChange) error {
	now := utcTimestamp(time.Now())
	post := in.Status
	if in.Status == "open" {
		progress := in.Progress
		if progress == "" {
			progress = "backlog"
		}
		if err := reopenIssue(ctx, tx, id, progress, now); err != nil {
			return err
		}
		post = "reopened"
	} else if _, err := tx.ExecContext(ctx, "UPDATE media_issues SET state='closed',closure_reason=CASE ? WHEN 'fixed' THEN 'done' WHEN 'not_planned' THEN 'not_planned' ELSE 'duplicate' END,duplicate_of=?,revision=revision+1,updated_at=? WHERE id=?", in.Status, in.DuplicateOf, now, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO media_issue_posts(issue_id,author_uuid,kind,duplicate_of,created_at) VALUES(?,?,?,?,?)", id, actor, post, in.DuplicateOf, now); err != nil {
		return err
	}
	if st.DuplicateOf != nil {
		if err := pruneIssueFollowerNotices(ctx, tx); err != nil {
			return err
		}
	}
	if in.Status == "open" && !st.Moderator {
		if err := notifyIssueModerators(ctx, tx, id, noticeIssueOpened, now); err != nil {
			return err
		}
	} else if err := issueNotices(ctx, tx, id, actor, st.Moderator, false, now); err != nil {
		return err
	}
	return auditDetails(ctx, tx, actor, "issue.status", map[string]any{"issue_id": id, "from": st.Status, "to": in.Status, "duplicate_of": in.DuplicateOf})
}

// reopenIssue opens a closed issue again; a duplicate becomes an issue of its own.
func reopenIssue(ctx context.Context, tx *sql.Tx, id int64, progress, now string) error {
	_, err := tx.ExecContext(ctx, "UPDATE media_issues SET state='open',closure_reason=NULL,duplicate_of=NULL,progress=?,revision=revision+1,updated_at=? WHERE id=? AND state='closed'", progress, now, id)
	return err
}

// duplicateTarget checks that issue can be closed as a duplicate of original:
// another issue that isn't a duplicate itself, and public unless the same
// person reported both, so its new followers can read it.
func duplicateTarget(ctx context.Context, tx *sql.Tx, issue, original int64, reporter string) error {
	var status, visibility, by string
	switch err := tx.QueryRowContext(ctx, "SELECT CASE WHEN state='open' THEN 'open' WHEN closure_reason='done' THEN 'fixed' WHEN closure_reason='not_planned' THEN 'not_planned' ELSE 'duplicate' END,visibility,reported_by FROM media_issues WHERE id=?", original).Scan(&status, &visibility, &by); {
	case errors.Is(err, sql.ErrNoRows):
		return errIssueDuplicate
	case err != nil:
		return err
	case original == issue, status == "duplicate", visibility != "public" && by != reporter:
		return errIssueDuplicate
	}
	return nil
}

// setIssueProgress changes the workflow stage of an open issue.
func (a *App) setIssueProgress(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "manage_issues")
	if !ok {
		return
	}
	id, ok := issueID(w, r)
	if !ok {
		return
	}
	var in struct {
		Progress string `json:"progress"`
		Revision int64  `json:"revision"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if !slices.Contains([]string{"backlog", "todo", "in_progress", "in_review"}, in.Progress) || in.Revision < 1 {
		fail(w, 400, "INVALID_ISSUE_PROGRESS", "Choose a valid progress stage")
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		_, st, err := issueAccess(r.Context(), tx, actor.UUID, bearer(r), id)
		if err != nil {
			return err
		}
		if !st.Moderator {
			return errIssueStatus
		}
		if st.Status != "open" || st.Revision != in.Revision {
			return ErrConflict
		}
		return applyIssueProgress(r.Context(), tx, actor.UUID, id, in.Revision, in.Progress)
	})
	if err != nil {
		issueError(w, err)
		return
	}
	respond(w, 200, map[string]any{"id": id, "progress": in.Progress})
}

func applyIssueProgress(ctx context.Context, tx *sql.Tx, actor string, id, revision int64, progress string) error {
	now := utcTimestamp(time.Now())
	result, err := tx.ExecContext(ctx, "UPDATE media_issues SET progress=?,revision=revision+1,updated_at=? WHERE id=? AND revision=? AND progress<>?", progress, now, id, revision, progress)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return ErrConflict
	}
	return auditDetails(ctx, tx, actor, "issue.progress", map[string]any{"issue_id": id, "progress": progress})
}

// setIssueVisibility serves PUT /api/issues/{issue}/visibility with
// {visibility, revision}: the reporter or a Manage Issues holder makes an issue
// public or private. Account issues stay private.
func (a *App) setIssueVisibility(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	id, ok := issueID(w, r)
	if !ok {
		return
	}
	var in struct {
		Visibility string `json:"visibility"`
		Revision   int64  `json:"revision"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if in.Visibility != "public" && in.Visibility != "private" || in.Revision < 1 {
		fail(w, 400, "INVALID_ISSUE_VISIBILITY", "Choose public or private")
		return
	}
	a.issueWebhookMu.Lock()
	defer a.issueWebhookMu.Unlock()
	var revision int64
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		_, st, err := actingIssue(r.Context(), tx, actor.UUID, bearer(r), id, true)
		if err != nil {
			return err
		}
		if st.Kind == "account" && in.Visibility == "public" {
			return errIssuePrivate
		}
		if st.Revision != in.Revision || st.Visibility == in.Visibility {
			return ErrConflict
		}
		if err := tx.QueryRowContext(r.Context(), "UPDATE media_issues SET visibility=?,revision=revision+1,updated_at=? WHERE id=? RETURNING revision",
			in.Visibility, utcTimestamp(time.Now()), id).Scan(&revision); err != nil {
			return err
		}
		if in.Visibility == "private" {
			if err := pruneIssueFollowerNotices(r.Context(), tx); err != nil {
				return err
			}
		}
		return auditDetails(r.Context(), tx, actor.UUID, "issue.visibility", map[string]any{"issue_id": id, "from": st.Visibility, "to": in.Visibility})
	})
	if err != nil {
		issueError(w, err)
		return
	}
	respond(w, 200, map[string]any{"id": id, "visibility": in.Visibility, "revision": revision})
}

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

// deleteIssue permanently removes an issue and its associated posts and notifications.
func (a *App) deleteIssue(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "manage_issues")
	if !ok {
		return
	}
	id, ok := issueID(w, r)
	if !ok {
		return
	}
	var in struct {
		Revision int64 `json:"revision"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if in.Revision < 1 {
		fail(w, 400, "INVALID_ISSUE", "A valid issue revision is required")
		return
	}
	a.issueWebhookMu.Lock()
	defer a.issueWebhookMu.Unlock()
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		_, st, err := issueAccess(r.Context(), tx, actor.UUID, bearer(r), id)
		if err != nil {
			return err
		}
		if !st.Moderator {
			return ErrForbidden
		}
		if st.Revision != in.Revision {
			return ErrConflict
		}
		if _, err := tx.ExecContext(r.Context(), "UPDATE media_issues SET revision=revision+1 WHERE duplicate_of=?", id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(r.Context(), "DELETE FROM media_issues WHERE id=?", id); err != nil {
			return err
		}
		if err := pruneIssueFollowerNotices(r.Context(), tx); err != nil {
			return err
		}
		return auditDetails(r.Context(), tx, actor.UUID, "issue.delete", map[string]any{"issue_id": id})
	})
	if err != nil {
		issueError(w, err)
		return
	}
	respond(w, 200, map[string]any{"id": id})
}
