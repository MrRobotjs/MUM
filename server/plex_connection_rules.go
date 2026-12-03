package main

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// plexAccountOnMUMServer reports whether the plex.tv account has an account,
// active or disabled, on one of MUM's Plex servers (owners matched by their
// plex.tv ID, never the server-local owner ID).
func plexAccountOnMUMServer(ctx context.Context, db queryRower, account string) (bool, error) {
	var found bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM service_accounts sa JOIN media_servers m ON m.id=sa.server_id
	 WHERE m.service_type='plex' AND sa.removed_at IS NULL
	 AND ((sa.external_user_id<>? AND sa.external_user_id=?) OR (sa.external_user_id=? AND sa.external_account_id=?)))`, plexOwnerAccountID, account, plexOwnerAccountID, account).Scan(&found)
	return found, err
}

// selfPlexDisconnectAllowed applies the rules for disconnecting one's own
// Plex link: while the Plex account is on one of MUM's Plex servers the link
// is managed by administrators, and it is never the last way to sign in. The
// owner, whom no one ranks above, manages their own.
func selfPlexDisconnectAllowed(ctx context.Context, tx queryRower, p Principal, connection string) error {
	var account string
	err := tx.QueryRowContext(ctx, "SELECT account_id FROM plex_connections WHERE id=? AND owner_uuid=? AND status='active'", connection, p.UUID).Scan(&account)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrConflict
	}
	if err != nil {
		return err
	}
	if p.Kind != "owner" {
		if managed, err := plexAccountOnMUMServer(ctx, tx, account); err != nil {
			return err
		} else if managed {
			return errLinkManagedByAdmins
		}
	}
	if other, err := otherSignInMethod(ctx, tx, p.UUID, "", true); err != nil {
		return err
	} else if !other {
		return errLastSignInMethod
	}
	return nil
}

var errPlexLinkRemovedByAdmin = errors.New("an administrator removed this Plex sign-in")

// plexLinkRemovedByAdmin reports whether the latest Plex link between user
// and the plex.tv account was disconnected by an administrator.
func plexLinkRemovedByAdmin(ctx context.Context, db queryRower, user, account string) (bool, error) {
	var removed bool
	err := db.QueryRowContext(ctx, `SELECT coalesce((SELECT status='revoked' AND revoked_by IS NOT NULL AND revoked_by<>owner_uuid FROM plex_connections
	 WHERE owner_uuid=? AND account_id=? ORDER BY coalesce(revoked_at,created_at) DESC,created_at DESC LIMIT 1),0)`, user, account).Scan(&removed)
	return removed, err
}

// autoLinkPlex saves a Plex link for a person who signed in with Plex through
// a share of their own, as Connect Plex would, so that losing the share later
// does not take away their Plex sign-in. It returns the new link's ID, or ""
// when the account already has a Plex link (or the Plex account another).
func autoLinkPlex(ctx context.Context, tx *sql.Tx, user, account, username string) (string, error) {
	var taken bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM plex_connections WHERE status='active' AND (owner_uuid=? OR account_id=?)) OR EXISTS(SELECT 1 FROM plex_invitation_credentials WHERE status='active' AND account_id=?)", user, account, account).Scan(&taken); err != nil {
		return "", err
	}
	if taken || username == "" {
		return "", nil
	}
	id := newUUID()
	now := utcTimestamp(time.Now())
	if _, err := tx.ExecContext(ctx, `INSERT INTO plex_connections(id,owner_uuid,account_id,username,status,created_at,verified_at) VALUES(?,?,?,?,'active',?,?)`, id, user, account, username, now, now); err != nil {
		return "", err
	}
	return id, auditAction(ctx, tx, user, "plex.connection.auto")
}
