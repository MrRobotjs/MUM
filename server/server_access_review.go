package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

// People without server access: a MUM account whose server accounts were all
// removed from their servers (found by sync) has no server access. Nothing is
// deleted for that: the Users page asks an administrator to keep or delete
// each such account. Keeping is remembered (server_access_reviews): a kept
// person stays listed as kept, can be restored to waiting, and waits again
// after regaining access and losing it. Deleting goes through the usual
// Delete users edit.

// noServerAccessSQL holds for a MUM account (alias u) that owns server
// accounts, none of them still on its server.
const noServerAccessSQL = `u.kind='local' AND u.deleted_at IS NULL
 AND EXISTS(SELECT 1 FROM service_links l WHERE l.user_uuid=u.uuid AND l.link_kind='owner')
 AND NOT EXISTS(SELECT 1 FROM service_links l JOIN service_accounts sa ON sa.uuid=l.service_uuid WHERE l.user_uuid=u.uuid AND l.link_kind='owner' AND sa.removed_at IS NULL)`

// accessReviewWaitingSQL holds when nobody has decided about the account
// (alias u) since its last server account was removed.
const accessReviewWaitingSQL = `coalesce((SELECT max(sa.removed_at) FROM service_links l JOIN service_accounts sa ON sa.uuid=l.service_uuid WHERE l.user_uuid=u.uuid AND l.link_kind='owner'),'')
  > coalesce((SELECT k.kept_at FROM server_access_reviews k WHERE k.user_uuid=u.uuid),'')`

// accessReviewDueSQL is an account without server access waiting for a
// decision.
const accessReviewDueSQL = noServerAccessSQL + " AND " + accessReviewWaitingSQL

type accessReviewPerson struct {
	UUID      string   `json:"uuid"`
	Name      string   `json:"name"`
	Servers   []string `json:"servers"`
	RemovedAt string   `json:"removed_at"`
	// Kept is true when an administrator kept the account since then.
	Kept bool `json:"kept"`
}

func (a *App) listAccessReviews(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "delete_users")
	if !ok {
		return
	}
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	if err := editAuthorityTx(r.Context(), tx, actor.UUID, bearer(r), "delete_users"); err != nil {
		domainError(w, err)
		return
	}
	rows, err := tx.QueryContext(r.Context(), `SELECT u.uuid,coalesce(`+humanNameSQL("u")+`,''),
	 (SELECT json_group_array(x.server_nickname) FROM (SELECT DISTINCT m.server_nickname FROM service_links l JOIN service_accounts sa ON sa.uuid=l.service_uuid JOIN media_servers m ON m.id=sa.server_id
	   WHERE l.user_uuid=u.uuid AND l.link_kind='owner' ORDER BY m.server_nickname COLLATE NOCASE) x),
	 (SELECT max(sa.removed_at) FROM service_links l JOIN service_accounts sa ON sa.uuid=l.service_uuid WHERE l.user_uuid=u.uuid AND l.link_kind='owner'),
	 NOT (`+accessReviewWaitingSQL+`)
	 FROM user_accounts u WHERE `+noServerAccessSQL+` ORDER BY 5,4 DESC,u.uuid LIMIT 1000`)
	if err != nil {
		domainError(w, err)
		return
	}
	defer rows.Close()
	people := []accessReviewPerson{}
	for rows.Next() {
		var p accessReviewPerson
		var servers string
		if err := rows.Scan(&p.UUID, &p.Name, &servers, &p.RemovedAt, &p.Kept); err != nil {
			domainError(w, err)
			return
		}
		if err := json.Unmarshal([]byte(servers), &p.Servers); err != nil {
			domainError(w, err)
			return
		}
		people = append(people, p)
	}
	if err := rows.Err(); err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"people": people})
}

// keepAccessReviews keeps the chosen MUM accounts. An account that no longer
// needs a decision (deleted, kept already, or back on a server) is left as it
// is and not counted.
func (a *App) keepAccessReviews(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "delete_users")
	if !ok {
		return
	}
	var input struct {
		People []string `json:"user_uuids"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if len(input.People) == 0 || len(input.People) > 1000 {
		fail(w, 400, "INVALID_PEOPLE", "Choose 1 to 1000 people")
		return
	}
	kept := 0
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := editAuthorityTx(r.Context(), tx, actor.UUID, bearer(r), "delete_users"); err != nil {
			return err
		}
		now := utcTimestamp(time.Now())
		for _, person := range input.People {
			result, err := tx.ExecContext(r.Context(), `INSERT INTO server_access_reviews(user_uuid,kept_at,kept_by)
			 SELECT u.uuid,?,? FROM user_accounts u WHERE u.uuid=? AND `+accessReviewDueSQL+`
			 ON CONFLICT(user_uuid) DO UPDATE SET kept_at=excluded.kept_at,kept_by=excluded.kept_by`, now, actor.UUID, person)
			if err != nil {
				return err
			}
			n, err := result.RowsAffected()
			if err != nil {
				return err
			}
			kept += int(n)
		}
		if kept == 0 {
			return nil
		}
		return auditDetails(r.Context(), tx, actor.UUID, "account.access_review.kept", map[string]any{"kept": kept})
	})
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"kept": kept})
}

// restoreAccessReviews puts kept people back to waiting for a decision and
// returns how many were kept.
func (a *App) restoreAccessReviews(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "delete_users")
	if !ok {
		return
	}
	var input struct {
		People []string `json:"user_uuids"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if len(input.People) == 0 || len(input.People) > 1000 {
		fail(w, 400, "INVALID_PEOPLE", "Choose 1 to 1000 people")
		return
	}
	restored := 0
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := editAuthorityTx(r.Context(), tx, actor.UUID, bearer(r), "delete_users"); err != nil {
			return err
		}
		for _, person := range input.People {
			result, err := tx.ExecContext(r.Context(), "DELETE FROM server_access_reviews WHERE user_uuid=?", person)
			if err != nil {
				return err
			}
			n, err := result.RowsAffected()
			if err != nil {
				return err
			}
			restored += int(n)
		}
		if restored == 0 {
			return nil
		}
		return auditDetails(r.Context(), tx, actor.UUID, "account.access_review.restored", map[string]any{"restored": restored})
	})
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"restored": restored})
}

// peopleWithoutServerAccess reports which of persons have no server access.
func peopleWithoutServerAccess(ctx context.Context, tx *sql.Tx, persons []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(persons) == 0 {
		return out, nil
	}
	args := make([]any, len(persons))
	for i, person := range persons {
		args[i] = person
	}
	rows, err := tx.QueryContext(ctx, "SELECT u.uuid FROM user_accounts u WHERE u.uuid IN (?"+strings.Repeat(",?", len(persons)-1)+") AND "+noServerAccessSQL, args...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var person string
		if err := rows.Scan(&person); err != nil {
			rows.Close()
			return nil, err
		}
		out[person] = true
	}
	return out, errors.Join(rows.Err(), rows.Close())
}

// keepsServerAccounts reports whether person owns a server account still on
// its server that is not among deleting. Deleting a Plex account removes the
// Plex friendship, which takes the accounts with the same Plex ID off every
// other Plex server too, so those are not kept.
func keepsServerAccounts(ctx context.Context, tx *sql.Tx, person string, deleting []string) (bool, error) {
	listed, err := json.Marshal(deleting)
	if err != nil {
		return false, err
	}
	var keeps bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM service_links l JOIN service_accounts sa ON sa.uuid=l.service_uuid
	 JOIN media_servers m ON m.id=sa.server_id
	 WHERE l.user_uuid=?2 AND l.link_kind='owner' AND sa.removed_at IS NULL AND sa.uuid NOT IN (SELECT value FROM json_each(?1))
	 AND NOT (m.service_type='plex' AND EXISTS(SELECT 1 FROM service_accounts d JOIN media_servers dm ON dm.id=d.server_id
	  WHERE dm.service_type='plex' AND d.external_user_id=sa.external_user_id AND d.uuid IN (SELECT value FROM json_each(?1)))))`, string(listed), person).Scan(&keeps)
	return keeps, err
}
