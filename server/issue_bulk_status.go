package main

import (
	"database/sql"
	"net/http"
)

func (a *App) bulkMarkIssues(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "manage_issues")
	if !ok {
		return
	}
	var input struct {
		Status string `json:"status"`
		Issues []struct {
			ID       int64 `json:"id"`
			Revision int64 `json:"revision"`
		} `json:"issues"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	switch input.Status {
	case "open", "fixed", "not_planned":
	default:
		fail(w, 400, "INVALID_ISSUE_STATUS", "Choose Open, Completed, or Not planned")
		return
	}
	if len(input.Issues) == 0 || len(input.Issues) > 1000 {
		fail(w, 400, "INVALID_ISSUE_SELECTION", "Select between 1 and 1,000 issues")
		return
	}
	seen := make(map[int64]bool, len(input.Issues))
	for _, issue := range input.Issues {
		if issue.ID < 1 || issue.Revision < 1 || seen[issue.ID] {
			fail(w, 400, "INVALID_ISSUE_SELECTION", "Provide a current revision for each distinct issue")
			return
		}
		seen[issue.ID] = true
	}
	ctx := r.Context()
	changed := 0
	err := a.store.write(ctx, func(tx *sql.Tx) error {
		for _, issue := range input.Issues {
			_, st, err := issueAccess(ctx, tx, actor.UUID, bearer(r), issue.ID)
			if err != nil {
				return err
			}
			if !st.Moderator {
				return ErrForbidden
			}
			if st.Revision != issue.Revision {
				return ErrConflict
			}
			switch {
			case st.Status != input.Status:
				err = applyIssueStatus(ctx, tx, issue.ID, actor.UUID, st, issueStatusChange{Status: input.Status})
			case input.Status == "open" && st.Progress != "backlog":
				err = applyIssueProgress(ctx, tx, actor.UUID, issue.ID, issue.Revision, "backlog")
			default:
				continue
			}
			if err != nil {
				return err
			}
			changed++
		}
		return nil
	})
	if err != nil {
		issueError(w, err)
		return
	}
	respond(w, 200, map[string]int{"changed": changed})
}
