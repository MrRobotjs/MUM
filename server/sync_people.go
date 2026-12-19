package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

// Every server account belongs to a person: a users sync gives each server
// account without one a MUM account. The new account has no username, no
// password and no roles, so it signs in only through its server, and it is
// never granted anything for being created.
//
// Plex gives a person the same ID on every Plex server, so a Plex account
// joins the MUM account that already owns that ID elsewhere, and a new one is
// shared by all of that ID's accounts. When two different MUM accounts own the
// ID, nothing is merged: the account gets its own. Accounts on other services
// are never matched by name or email.
//
// A Plex server lists its owner under a local ID every Plex server shares, so
// the owner's record is grouped by the real Plex ID stored with it, or gets a
// MUM account of its own when that is unknown.
//
// Left alone: removed accounts (their person is kept or deleted by the admin),
// invitations not yet accepted, accounts an
// unfinished invitation may still claim (by its remote ID or username; this
// only holds the account back, it never decides who owns it), and every
// account on a server while an account change is underway there. The next
// sync picks them up.

// plexPersonIDSQL is a Plex account's real Plex ID (alias sa).
const plexPersonIDSQL = `CASE WHEN sa.external_user_id='` + plexOwnerAccountID + `' THEN coalesce(sa.external_account_id,'') ELSE sa.external_user_id END`

const unadoptedServiceSQL = `sa.removed_at IS NULL AND coalesce(sa.external_user_id,'')<>''
 AND coalesce(json_extract(sa.service_settings,'$.invitation_pending'),0)<>1
 AND NOT EXISTS(SELECT 1 FROM service_links l WHERE l.service_uuid=sa.uuid AND l.link_kind='owner')
 AND NOT EXISTS(SELECT 1 FROM provisioning_steps ps JOIN provisioning_jobs j ON j.id=ps.job_id
  WHERE ps.server_id=sa.server_id AND j.resolution IS NULL AND j.status<>'completed'
  AND (ps.remote_id=sa.external_user_id OR lower(coalesce(ps.remote_username,j.requested_username,''))=lower(coalesce(sa.external_username,''))))`

// adoptServerAccounts gives server's unowned accounts MUM accounts and returns
// how many MUM accounts it created.
func adoptServerAccounts(ctx context.Context, tx *sql.Tx, actor string, server int64, now string) (int, error) {
	if busy, err := editSourceBusy(ctx, tx, server, ""); err != nil || busy {
		return 0, err
	}
	var kind string
	if err := tx.QueryRowContext(ctx, "SELECT service_type FROM media_servers WHERE id=?", server).Scan(&kind); err != nil {
		return 0, err
	}
	type candidate struct{ uuid, external string }
	rows, err := tx.QueryContext(ctx, "SELECT sa.uuid,"+plexPersonIDSQL+" FROM service_accounts sa WHERE sa.server_id=? AND "+unadoptedServiceSQL+" ORDER BY sa.created_at,sa.uuid", server)
	if err != nil {
		return 0, err
	}
	var candidates []candidate
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.uuid, &c.external); err != nil {
			rows.Close()
			return 0, err
		}
		candidates = append(candidates, c)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return 0, err
	}
	created := 0
	for _, c := range candidates {
		made, err := adoptServerAccount(ctx, tx, kind, server, c.uuid, c.external, now)
		if err != nil {
			return created, err
		}
		if made {
			created++
		}
	}
	if created == 0 {
		return 0, nil
	}
	details, _ := json.Marshal(map[string]any{"server_id": server, "created": created})
	_, err = tx.ExecContext(ctx, "INSERT INTO audit_events(actor_uuid,action,details,occurred_at) VALUES(nullif(?,''),'account.created.sync',?,?)", actor, string(details), now)
	return created, err
}

// adoptServerAccount gives one unowned account on server its person, and
// reports whether a new MUM account was created for it. For Plex, external is
// the real Plex ID (empty when unknown).
func adoptServerAccount(ctx context.Context, tx *sql.Tx, kind string, server int64, service, external, now string) (bool, error) {
	// A sibling adopted earlier may already have taken it.
	var owned bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM service_links WHERE service_uuid=? AND link_kind='owner')", service).Scan(&owned); err != nil || owned {
		return false, err
	}
	person, contested, created := "", kind == "plex" && external == "", false
	if kind == "plex" && !contested {
		owners, err := plexIDOwners(ctx, tx, external, service)
		if err != nil {
			return false, err
		}
		contested = len(owners) > 1
		if len(owners) == 1 {
			person = owners[0]
		}
	}
	if person == "" {
		person, created = newUUID(), true
		if _, err := tx.ExecContext(ctx, "INSERT INTO identities(uuid,kind) VALUES(?,'local')", person); err != nil {
			return false, err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO user_accounts(uuid,kind,created_at,updated_at) VALUES(?,'local',?,?)", person, now, now); err != nil {
			return false, err
		}
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'owner',?)", person, service, now); err != nil {
		return false, err
	}
	if kind == "plex" && !contested {
		// The person's unowned accounts on the other Plex servers join too,
		// except on a server with an account change underway.
		if _, err := tx.ExecContext(ctx, `INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at)
		 SELECT ?,sa.uuid,'owner',? FROM service_accounts sa JOIN media_servers m ON m.id=sa.server_id
		 WHERE m.service_type='plex' AND `+plexPersonIDSQL+`=? AND sa.server_id<>? AND `+unadoptedServiceSQL+`
		 AND NOT EXISTS(SELECT 1 FROM edit_source_locks k WHERE k.server_id=sa.server_id)`, person, now, external, server); err != nil {
			return false, err
		}
	}
	return created, nil
}

// plexIDOwners lists the MUM accounts that own another account with plexID on
// any Plex server.
func plexIDOwners(ctx context.Context, tx *sql.Tx, plexID, except string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT l.user_uuid FROM service_accounts sa JOIN media_servers m ON m.id=sa.server_id
	 JOIN service_links l ON l.service_uuid=sa.uuid AND l.link_kind='owner'
	 WHERE m.service_type='plex' AND `+plexPersonIDSQL+`=? AND sa.uuid<>? ORDER BY l.user_uuid`, plexID, except)
	if err != nil {
		return nil, err
	}
	var owners []string
	for rows.Next() {
		var owner string
		if err := rows.Scan(&owner); err != nil {
			rows.Close()
			return nil, err
		}
		owners = append(owners, owner)
	}
	return owners, errors.Join(rows.Err(), rows.Close())
}

// placeholderPersonSQL holds for a MUM account (alias u) that nobody has used:
// sync created it and it has never signed in, has no username, password,
// email, notes, Discord, invitation or roles. It only holds server accounts.
const placeholderPersonSQL = `u.kind='local' AND u.deleted_at IS NULL AND u.last_login_at IS NULL AND u.local_username IS NULL
 AND coalesce(u.password_hash,'')='' AND u.email IS NULL AND coalesce(u.notes,'')='' AND u.discord_user_id IS NULL AND u.used_invite_id IS NULL
 AND NOT EXISTS(SELECT 1 FROM admin_privileges g WHERE g.user_uuid=u.uuid)`

func isPlaceholderPerson(ctx context.Context, tx *sql.Tx, person string) (bool, error) {
	var placeholder bool
	err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM user_accounts u WHERE u.uuid=? AND "+placeholderPersonSQL+")", person).Scan(&placeholder)
	return placeholder, err
}

// retireEmptyPlaceholder retires person when it is a placeholder left with no
// server accounts, as happens when its account moves to the person it really
// belongs to. Nothing anyone entered is lost.
func retireEmptyPlaceholder(ctx context.Context, tx *sql.Tx, actor, person, now string) error {
	result, err := tx.ExecContext(ctx, `UPDATE user_accounts AS u SET deleted_at=?,is_active=0,profile_revision=profile_revision+1,updated_at=?
	 WHERE u.uuid=? AND `+placeholderPersonSQL+` AND NOT EXISTS(SELECT 1 FROM service_links l WHERE l.user_uuid=u.uuid)`, now, now, person)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return err
	}
	return auditDetails(ctx, tx, actor, "account.placeholder.retired", map[string]any{"user_uuid": person})
}
