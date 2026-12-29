package main

import (
	"context"
	"database/sql"
	"errors"
	"slices"
)

// issueViewer is who is looking at issues: Review Issues holders see every
// issue; View issues adds other people's public issues to one's own.
// Report is whether they may report issues and say "me too".
type issueViewer struct {
	UUID           string
	Moderator      bool // holds Review Issues
	View           bool
	Report         bool
	Delete, Reveal bool
}

// issueViewerFor checks the session inside a transaction and reads what the
// account may see.
func issueViewerFor(ctx context.Context, tx *sql.Tx, actor, access string) (issueViewer, error) {
	v := issueViewer{UUID: actor}
	if err := accountPreferenceAuthority(ctx, tx, actor, access); err != nil {
		return v, err
	}
	return readIssueViewer(ctx, tx, actor)
}

// readIssueViewer reads what an account may see, whose session was checked.
func readIssueViewer(ctx context.Context, tx *sql.Tx, actor string) (issueViewer, error) {
	v := issueViewer{UUID: actor}
	held, err := heldPermissions(ctx, tx, actor)
	if err != nil {
		return v, err
	}
	v.Moderator = slices.Contains(held, "review_issues")
	v.Delete = slices.Contains(held, "delete_issues")
	v.Reveal = slices.Contains(held, "reveal_anonymous_reporters")
	v.View, v.Report = slices.Contains(held, "view_issues"), slices.Contains(held, "report_issues")
	return v, nil
}

// visible limits issues to those the viewer may read.
func (v issueViewer) visible() (string, []any) {
	switch {
	case v.Moderator:
		return "1=1", nil
	case v.View:
		return "(i.visibility='public' OR i.reported_by=?)", []any{v.UUID}
	}
	return "i.reported_by=?", []any{v.UUID}
}

// issueState is what a change to an issue checks.
type issueState struct {
	Reporter, Status, Visibility, Kind string
	Progress                           string
	Revision                           int64
	DuplicateOf                        *int64
	ConversationLocked                 bool
	// Moderator is whether the viewer holds Review Issues; Owns whether they
	// may change the issue: its reporter or a moderator. Replies also come
	// from the followers of a public issue.
	Moderator, Owns, Replies bool
	Delete, SeeReporter      bool
}

// issueAbilities is what the viewer may do to an issue, worked out from the
// same rules the handlers enforce.
type issueAbilities struct {
	Statuses             []string `json:"statuses"`
	Edit                 bool     `json:"edit"`
	ChangeVisibility     bool     `json:"change_visibility"`
	CloseAsDuplicate     bool     `json:"close_as_duplicate"`
	ChangeProgress       bool     `json:"change_progress"`
	Lock                 bool     `json:"lock"`
	Delete               bool     `json:"delete"`
	SeeAnonymousReporter bool     `json:"see_anonymous_reporter"`
}

// abilities lists the statuses the viewer may set, in the order open, fixed,
// not planned, duplicate, and the other changes they may make. A moderator may
// set any other status, and point a duplicate at a different issue; a
// reporter may mark their open issue fixed, or reopen it if they closed it.
func (st issueState) abilities(ctx context.Context, tx *sql.Tx, id int64) (issueAbilities, error) {
	can := issueAbilities{
		Statuses:             []string{},
		Edit:                 st.Owns,
		ChangeVisibility:     st.Owns && st.Kind != "account",
		ChangeProgress:       st.Moderator,
		Lock:                 st.Moderator,
		Delete:               st.Delete,
		SeeAnonymousReporter: st.SeeReporter,
	}
	switch {
	case st.Moderator:
		for _, status := range []string{"open", "fixed", "not_planned", "duplicate"} {
			if status != st.Status || status == "duplicate" {
				can.Statuses = append(can.Statuses, status)
			}
		}
	case st.Owns && st.Status == "open":
		can.Statuses = append(can.Statuses, "fixed")
	default:
		reopen, err := st.canReopen(ctx, tx, id)
		if err != nil {
			return can, err
		}
		if reopen {
			can.Statuses = append(can.Statuses, "open")
		}
	}
	can.CloseAsDuplicate = slices.Contains(can.Statuses, "duplicate")
	return can, nil
}

func (st issueState) canReopen(ctx context.Context, tx *sql.Tx, id int64) (bool, error) {
	if st.Moderator {
		return st.Status != "open", nil
	}
	if !st.Owns || st.Status != "fixed" {
		return false, nil
	}
	var closedByReporter bool
	err := tx.QueryRowContext(ctx, `SELECT coalesce((
	 SELECT p.kind='fixed' AND p.author_uuid=? FROM media_issue_posts p
	 WHERE p.issue_id=? AND p.kind IN ('fixed','not_planned','duplicate','open','reopened')
	 ORDER BY p.id DESC LIMIT 1
	),0)`, st.Reporter, id).Scan(&closedByReporter)
	return closedByReporter, err
}

// issueAccess checks, inside a transaction, that the actor may read the issue
// (anyone else gets ErrNotFound) and returns its state.
func issueAccess(ctx context.Context, tx *sql.Tx, actor, access string, id int64) (issueViewer, issueState, error) {
	var st issueState
	viewer, err := issueViewerFor(ctx, tx, actor, access)
	if err != nil {
		return viewer, st, err
	}
	var follows bool
	if err := tx.QueryRowContext(ctx, "SELECT reported_by,CASE WHEN state='open' THEN 'open' WHEN closure_reason='done' THEN 'fixed' WHEN closure_reason='not_planned' THEN 'not_planned' ELSE 'duplicate' END,visibility,kind,progress,revision,duplicate_of,conversation_locked,EXISTS(SELECT 1 FROM issue_subscriptions f WHERE f.issue_id=media_issues.id AND f.user_uuid=?) FROM media_issues WHERE id=?", actor, id).
		Scan(&st.Reporter, &st.Status, &st.Visibility, &st.Kind, &st.Progress, &st.Revision, &st.DuplicateOf, &st.ConversationLocked, &follows); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			err = ErrNotFound
		}
		return viewer, st, err
	}
	public := st.Visibility == "public"
	st.Moderator, st.Owns = viewer.Moderator, viewer.Moderator || st.Reporter == actor
	st.Delete, st.SeeReporter = viewer.Delete, viewer.Reveal || st.Reporter == actor
	st.Replies = viewer.Moderator || !st.ConversationLocked && (st.Owns || follows && public && viewer.View && viewer.Report)
	if !st.Owns && (!public || !viewer.View) {
		return viewer, st, ErrNotFound
	}
	return viewer, st, nil
}

// actingIssue is issueAccess for a reply, or for a change when change is set:
// readers who may not do it are refused.
func actingIssue(ctx context.Context, tx *sql.Tx, actor, access string, id int64, change bool) (issueViewer, issueState, error) {
	viewer, st, err := issueAccess(ctx, tx, actor, access, id)
	switch {
	case err != nil:
	case change && !st.Owns:
		err = errIssueChange
	case !change && st.ConversationLocked && !st.Moderator:
		err = errIssueLocked
	case !change && !st.Replies:
		err = errIssueForbidden
	}
	return viewer, st, err
}
