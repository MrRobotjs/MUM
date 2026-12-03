package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"
)

// Administrators manage people's Plex links: they can see a person's linked
// Plex account and disconnect it, with the same rank rules as other link
// changes. Disconnecting someone's only working way to sign in needs an
// explicit acknowledgement.

type adminPlexConnection struct {
	Actor      string                  `json:"actor_uuid"`
	Target     string                  `json:"user_uuid"`
	Connection *adminPlexConnectionRow `json:"connection"`
	// LastSignIn reports that disconnecting would leave the person no working
	// way to sign in.
	LastSignIn bool `json:"last_sign_in"`
}

type adminPlexConnectionRow struct {
	ID         string `json:"id"`
	AccountID  string `json:"account_id"`
	Username   string `json:"username"`
	VerifiedAt string `json:"verified_at"`
}

var errLastSignInAcknowledgement = errors.New("disconnecting removes the person's only way to sign in")

func readAdminPlexConnection(ctx context.Context, tx *sql.Tx, actor, access, target string) (adminPlexConnection, error) {
	out := adminPlexConnection{Actor: actor, Target: target}
	if !validAdminMemberCursor(target) {
		return out, ErrNotFound
	}
	if err := editAuthorityTx(ctx, tx, actor, access); err != nil {
		return out, err
	}
	if err := accountLinkTargetAuthority(ctx, tx, actor, target); err != nil {
		return out, err
	}
	var row adminPlexConnectionRow
	err := tx.QueryRowContext(ctx, "SELECT id,account_id,username,verified_at FROM plex_connections WHERE owner_uuid=? AND status='active'", target).Scan(&row.ID, &row.AccountID, &row.Username, &row.VerifiedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	out.Connection = &row
	other, err := otherSignInMethod(ctx, tx, target, "", true)
	out.LastSignIn = !other
	return out, err
}

func (a *App) adminPlexConnection(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r, true)
	if !ok {
		return
	}
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	out, err := readAdminPlexConnection(r.Context(), tx, actor.UUID, bearer(r), r.PathValue("user"))
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, out)
}

func (a *App) adminDisconnectPlex(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r, true)
	if !ok {
		return
	}
	var input struct {
		Connection  string `json:"expected_connection_id"`
		Acknowledge bool   `json:"acknowledge_last_sign_in"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	target := r.PathValue("user")
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		current, err := readAdminPlexConnection(r.Context(), tx, actor.UUID, bearer(r), target)
		if err != nil {
			return err
		}
		if current.Connection == nil || current.Connection.ID != input.Connection {
			return ErrConflict
		}
		if current.LastSignIn && !input.Acknowledge {
			return errLastSignInAcknowledgement
		}
		now := utcTimestamp(time.Now())
		result, err := tx.ExecContext(r.Context(), "UPDATE plex_connections SET status='revoked',secret=NULL,revoked_at=?,revoked_by=? WHERE id=? AND owner_uuid=? AND status='active'", now, actor.UUID, input.Connection, target)
		if err != nil {
			return err
		}
		if n, _ := result.RowsAffected(); n != 1 {
			return ErrConflict
		}
		if _, err := tx.ExecContext(r.Context(), "UPDATE plex_authorizations SET status='failed',secret=NULL,operation_token=NULL,operation_expires_at=NULL,revision=revision+1,updated_at=? WHERE owner_uuid=? AND status IN ('creating','pending','verified')", now, target); err != nil {
			return err
		}
		return auditAction(r.Context(), tx, actor.UUID, "plex.connection.revoke.admin")
	})
	if errors.Is(err, errLastSignInAcknowledgement) {
		fail(w, 409, "LAST_SIGN_IN_ACKNOWLEDGEMENT_REQUIRED", "This is the person's only way to sign in. Confirm that they will not be able to sign in until they get another way.")
		return
	}
	if err != nil {
		domainError(w, err)
		return
	}
	// Sessions signed in through the link end with it.
	a.hub.closeAccountConnections(target)
	respond(w, 200, map[string]string{"id": input.Connection, "status": "revoked"})
}
