package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"
)

// Subscriptions are off until an administrator turns them on in Settings →
// Subscriptions. While they are off nobody joins a plan and no plan ends, so
// everyone keeps what they have.

type subscriptionSettings struct {
	Enabled bool `json:"enabled"`
	// GraceDays is how long someone keeps their access after a missed payment.
	GraceDays int `json:"grace_days"`
	// RemoveFromPlex also ends the Plex friendship of someone who has nothing
	// left, which frees their place.
	RemoveFromPlex bool  `json:"remove_from_plex"`
	Revision       int64 `json:"revision"`
}

func readSubscriptionSettings(ctx context.Context, q queryRower) (subscriptionSettings, error) {
	var s subscriptionSettings
	err := q.QueryRowContext(ctx, "SELECT enabled,grace_days,remove_from_plex,revision FROM subscription_settings WHERE singleton=1").Scan(&s.Enabled, &s.GraceDays, &s.RemoveFromPlex, &s.Revision)
	return s, err
}

// subscriptionSettingsView serves GET /api/settings/subscriptions.
func (a *App) subscriptionSettingsView(w http.ResponseWriter, r *http.Request) {
	tx, ok := a.administratorRead(w, r)
	if !ok {
		return
	}
	defer tx.Rollback()
	s, err := readSubscriptionSettings(r.Context(), tx)
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, s)
}

// saveSubscriptionSettings serves PUT /api/settings/subscriptions.
func (a *App) saveSubscriptionSettings(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "administrator")
	if !ok {
		return
	}
	var in struct {
		Revision       int64 `json:"revision"`
		Enabled        *bool `json:"enabled"`
		GraceDays      *int  `json:"grace_days"`
		RemoveFromPlex *bool `json:"remove_from_plex"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if in.Revision < 1 || in.Enabled == nil || in.RemoveFromPlex == nil || in.GraceDays == nil || *in.GraceDays < 0 || *in.GraceDays > 30 {
		fail(w, 400, "INVALID_SUBSCRIPTION_SETTINGS", "Give the revision, both switches and a grace period of 0 to 30 days")
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := notificationAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
			return err
		}
		// Nobody keeps being charged while MUM doesn't follow the payments.
		if !*in.Enabled {
			if err := stripeUnused(r.Context(), tx); err != nil {
				return err
			}
		}
		result, err := tx.ExecContext(r.Context(), "UPDATE subscription_settings SET enabled=?,grace_days=?,remove_from_plex=?,revision=revision+1,updated_at=? WHERE singleton=1 AND revision=?",
			*in.Enabled, *in.GraceDays, *in.RemoveFromPlex, utcTimestamp(time.Now()), in.Revision)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return errors.Join(err, ErrConflict)
		}
		return auditDetails(r.Context(), tx, actor.UUID, "settings.subscriptions", map[string]any{"enabled": *in.Enabled, "grace_days": *in.GraceDays, "remove_from_plex": *in.RemoveFromPlex})
	})
	switch {
	case errors.Is(err, ErrConflict):
		fail(w, 409, "SUBSCRIPTION_SETTINGS_CHANGED", "These settings changed since you opened them; reload and try again")
	case err != nil:
		stripeError(w, err)
	default:
		a.wakePlanEndings()
		respond(w, 200, map[string]any{"saved": true})
	}
}

// administratorRead opens one consistent read for a signed-in administrator.
// The caller rolls it back.
func (a *App) administratorRead(w http.ResponseWriter, r *http.Request) (*sql.Tx, bool) {
	actor, ok := a.require(w, r, "administrator")
	if !ok {
		return nil, false
	}
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return nil, false
	}
	if err := notificationAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
		_ = tx.Rollback()
		domainError(w, err)
		return nil, false
	}
	return tx, true
}
