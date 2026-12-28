package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
)

// addablePerson is someone who can be put on a plan.
type addablePerson struct {
	UUID string `json:"user_uuid"`
	Name string `json:"name"`
	// Email helps to tell people apart, for callers who may see users.
	Email *string `json:"email"`
}

// planPeople serves GET /api/plan-members/people: who the caller can put on a
// plan. Manage Members doesn't open the user list, so it gives names only.
func (a *App) planPeople(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "manage_members")
	if !ok {
		return
	}
	tx, err := a.beginPermittedRead(r.Context(), actor.UUID, bearer(r), "manage_members")
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	people, err := readAddablePeople(r.Context(), tx, actor.UUID)
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, people)
}

// readAddablePeople returns the MUM accounts by name that aren't on a plan,
// may be on one and are within the actor's reach.
func readAddablePeople(ctx context.Context, tx *sql.Tx, actor string) ([]addablePerson, error) {
	reach, err := readAdminRoleHierarchyActor(ctx, tx, actor, "manage_members")
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT u.uuid,coalesce(`+humanNameSQL("u")+`,''),coalesce(nullif(u.email,''),`+humanEmailSQL("u")+`) FROM user_accounts u
	 WHERE u.kind='local' AND u.deleted_at IS NULL AND NOT `+holdsAdministratorSQL("u.uuid")+`
	 AND NOT EXISTS(SELECT 1 FROM plan_members m WHERE m.user_uuid=u.uuid AND m.ended_at IS NULL)
	 ORDER BY 2 COLLATE NOCASE,u.uuid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []addablePerson{}
	for rows.Next() {
		var p addablePerson
		if err := rows.Scan(&p.UUID, &p.Name, &p.Email); err != nil {
			return nil, err
		}
		if !reach.holds("view_users") {
			p.Email = nil
		}
		found = append(found, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	people := []addablePerson{}
	for _, p := range found {
		err := checkMemberReach(ctx, tx, reach, p.UUID)
		if errors.Is(err, ErrForbidden) {
			continue
		}
		if err != nil {
			return nil, err
		}
		people = append(people, p)
	}
	return people, nil
}
