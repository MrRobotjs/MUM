package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"
)

// Showing and hiding subscriptions. Someone they are hidden from sees no plans
// or prices and can't start a plan, so their access is managed by hand. Whoever
// is on a plan or may see everyone's always sees it.

// Why someone's subscriptions stay shown.
const (
	shownOnPlan = "on_plan"
	shownStaff  = "administrator"
	// Nothing to show or hide without a MUM account.
	shownNoAccount = "no_mum_account"
	// The person doesn't rank below the caller.
	shownRanksAbove = "ranks_above"
)

type keptShown struct {
	User   string `json:"user_uuid"`
	Reason string `json:"reason"`
}

// showSubscriptions serves PUT /api/users/subscriptions/shown.
func (a *App) showSubscriptions(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "manage_members")
	if !ok {
		return
	}
	var in struct {
		Users []string `json:"user_uuids"`
		Shown *bool    `json:"shown"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	seen := map[string]bool{}
	valid := in.Shown != nil && len(in.Users) > 0 && len(in.Users) <= 1000
	for _, user := range in.Users {
		valid = valid && uuidPattern.MatchString(user) && !seen[user]
		seen[user] = true
	}
	if !valid {
		fail(w, 400, "INVALID_USERS", "Choose 1 to 1000 people, and whether they see subscriptions")
		return
	}
	var changed []string
	var kept []keptShown
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		ctx := r.Context()
		changed, kept = []string{}, []keptShown{}
		reach, err := memberAuthority(ctx, tx, actor.UUID, bearer(r))
		if err != nil {
			return err
		}
		if err := requireSubscriptions(ctx, tx); err != nil {
			return err
		}
		for _, user := range in.Users {
			reason, err := keepsShown(ctx, tx, user)
			if err != nil {
				return err
			}
			if reason != shownNoAccount {
				if err := checkMemberReach(ctx, tx, reach, user); errors.Is(err, ErrForbidden) {
					reason = shownRanksAbove
				} else if err != nil {
					return err
				}
			}
			if reason == shownNoAccount || reason == shownRanksAbove || reason != "" && !*in.Shown {
				kept = append(kept, keptShown{user, reason})
				continue
			}
			result, err := tx.ExecContext(ctx, "UPDATE user_accounts SET subscriptions_hidden=?1,updated_at=?2 WHERE uuid=?3 AND subscriptions_hidden<>?1", !*in.Shown, utcTimestamp(time.Now()), user)
			if err != nil {
				return err
			}
			if n, err := result.RowsAffected(); err != nil {
				return err
			} else if n > 0 {
				changed = append(changed, user)
			}
		}
		if len(changed) == 0 {
			return nil
		}
		return auditDetails(ctx, tx, actor.UUID, "subscriptions.shown", map[string]any{"user_uuids": changed, "shown": *in.Shown})
	})
	if err != nil {
		planMemberError(w, err)
		return
	}
	respond(w, 200, map[string]any{"changed": changed, "kept": kept})
}

// keepsShown says why subscriptions can't be hidden from someone, or nothing.
func keepsShown(ctx context.Context, tx *sql.Tx, user string) (string, error) {
	var staff, onPlan bool
	err := tx.QueryRowContext(ctx, "SELECT u.kind='owner' OR "+holdsPermissionSQL("u.uuid", "view_subscriptions")+",EXISTS(SELECT 1 FROM plan_members m WHERE m.user_uuid=u.uuid AND m.ended_at IS NULL AND m.access_ended_at IS NULL) FROM user_accounts u WHERE u.uuid=? AND u.deleted_at IS NULL", user).Scan(&staff, &onPlan)
	if errors.Is(err, sql.ErrNoRows) {
		return shownNoAccount, nil
	}
	if err != nil {
		return "", err
	}
	if !onPlan {
		if onPlan, err = openPayment(ctx, tx, user); err != nil {
			return "", err
		}
	}
	switch {
	case staff:
		return shownStaff, nil
	case onPlan:
		return shownOnPlan, nil
	}
	return "", nil
}
