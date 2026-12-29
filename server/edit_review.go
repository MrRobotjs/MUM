package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"time"
)

// A deletion from the Users list can leave a lock even when this browser
// has no saved receipt. Only the admin who made the edit can review it.
func (a *App) editsForReview(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "view_users")
	if !ok {
		return
	}
	ctx := r.Context()
	tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	if err = editAuthorityTx(ctx, tx, actor.UUID, bearer(r), "view_users"); err != nil {
		domainError(w, err)
		return
	}
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT e.id,e.action FROM edit_source_locks l JOIN edit_operations e ON e.id=l.operation_id
 WHERE e.actor_uuid=? AND e.state='needs_review' AND e.operation_token IS NULL ORDER BY e.id`, actor.UUID)
	if err != nil {
		domainError(w, err)
		return
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id, action string
		if err = rows.Scan(&id, &action); err != nil {
			domainError(w, err)
			return
		}
		if actor.can(editPermission(action)) {
			ids = append(ids, id)
		}
	}
	if err = rows.Err(); err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string][]string{"operation_ids": ids})
}

// Ignore settles the review only. It never applies an unverified change to
// local accounts, calls a server or discards the original outcome evidence.
func (a *App) ignoreEdit(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "view_users")
	if !ok {
		return
	}
	var input struct {
		Revision    string `json:"revision"`
		Acknowledge bool   `json:"acknowledge_uncertainty"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if !input.Acknowledge {
		fail(w, 400, "CONFIRMATION_REQUIRED", "Confirm that the server outcome is unknown.")
		return
	}
	ctx := r.Context()
	var receipt editReceipt
	err := a.store.write(ctx, func(tx *sql.Tx) error {
		b, err := loadEdit(ctx, tx, r.PathValue("operation"))
		if err != nil {
			return err
		}
		if actor.UUID != b.Actor {
			return ErrForbidden
		}
		if err = editAuthorityTx(ctx, tx, actor.UUID, bearer(r), "view_users"); err != nil {
			return err
		}
		if err = requirePermission(ctx, tx, actor.UUID, editPermission(b.Action)); err != nil {
			return err
		}
		if b.State != "needs_review" || b.Token != "" || b.Revision != input.Revision || b.Summary["unknown"] == 0 || b.Summary["pending"] != 0 {
			return ErrConflict
		}
		original := []editUserResult{}
		for i, result := range b.Results {
			if result.Outcome == "unknown" {
				original = append(original, result)
				b.Results[i].Outcome = "skipped"
				b.Results[i].Reason = "ignored_unconfirmed"
			}
		}
		b.State = "completed"
		if err = saveEdit(ctx, tx, &b); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, "DELETE FROM edit_source_locks WHERE operation_id=?", b.ID)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return ErrConflict
		}
		details, err := json.Marshal(map[string]any{"operation_id": b.ID, "revision": input.Revision, "unconfirmed": original})
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO audit_events(actor_uuid,action,details,occurred_at) VALUES(?,?,?,?)", actor.UUID, "edit."+b.Action+".ignored", string(details), utcTimestamp(time.Now()))
		receipt = b.editReceipt
		return err
	})
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, receipt)
}
