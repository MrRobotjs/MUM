package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"app/server/providers/plex"
)

var (
	errPlexNotMember         = errors.New("the Plex account has no access to this MUM's Plex servers")
	errPlexMembershipUnknown = errors.New("Plex access could not be confirmed")
)

// plexMembershipMaxAge is the longest a saved Plex user list counts, whatever
// the server's users refresh interval.
const plexMembershipMaxAge = 24 * time.Hour

// plexMembershipLiveTimeout bounds the live reads of one membership check.
const plexMembershipLiveTimeout = 15 * time.Second

// plexMemberServer is an enabled Plex server that confirmed a Plex account,
// with the connection settings it was confirmed under.
type plexMemberServer struct {
	ID             int64
	ConfigRevision int64
	User           *ProviderUser
}

// plexMembership returns the enabled Plex servers on which the plex.tv
// account has accepted access or which it owns, matched by account ID only.
// A server's saved user list counts when it was read with the server's
// current settings within twice its users refresh interval, and never more
// than 24 hours ago; otherwise the server is read live as its owner. A pending
// invitation is not access. With no match the result is errPlexNotMember only
// when every server answered completely; any failed read makes it
// errPlexMembershipUnknown. It may contact Plex, so it never runs inside a
// write transaction.
func (a *App) plexMembership(ctx context.Context, account string) ([]plexMemberServer, error) {
	if !plex.NumericID(account) || account == plexOwnerAccountID {
		return nil, errPlexNotMember
	}
	rows, err := a.store.reader.QueryContext(ctx, `SELECT s.id,s.config_revision,coalesce(r.interval_seconds,3600),coalesce(o.observed_at,''),coalesce(o.config_revision,0),
	 EXISTS(SELECT 1 FROM service_accounts sa WHERE sa.server_id=s.id AND sa.is_active=1 AND sa.removed_at IS NULL
	  AND ((sa.external_user_id<>? AND sa.external_user_id=?) OR (sa.external_user_id=? AND sa.external_account_id=?)))
	 FROM media_servers s JOIN provider_settings p ON p.provider_id=s.service_type AND p.enabled=1
	 LEFT JOIN server_refresh_schedules r ON r.server_id=s.id AND r.scope='users'
	 LEFT JOIN server_user_observations o ON o.server_id=s.id
	 WHERE s.service_type='plex' AND s.is_active=1 AND s.sign_in_waiting=0 ORDER BY s.id`, plexOwnerAccountID, account, plexOwnerAccountID, account)
	if err != nil {
		return nil, err
	}
	var members, stale []plexMemberServer
	now := time.Now()
	for rows.Next() {
		var server plexMemberServer
		var interval, observedRevision int64
		var observed string
		var member bool
		if err := rows.Scan(&server.ID, &server.ConfigRevision, &interval, &observed, &observedRevision, &member); err != nil {
			rows.Close()
			return nil, err
		}
		if member && plexObservationFresh(observed, observedRevision, server.ConfigRevision, interval, now) {
			members = append(members, server)
			continue
		}
		stale = append(stale, server)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	unknown := false
	if len(stale) > 0 {
		live, cancel := context.WithTimeout(ctx, plexMembershipLiveTimeout)
		defer cancel()
		for _, server := range stale {
			user, err := a.plexMemberLive(live, server, account)
			if err != nil {
				unknown = true
				continue
			}
			if user != nil {
				server.User = user
				members = append(members, server)
			}
		}
	}
	switch {
	case len(members) > 0:
		return members, nil
	case unknown:
		return nil, errPlexMembershipUnknown
	default:
		return nil, errPlexNotMember
	}
}

// plexObservationFresh reports whether a saved user list read at observed,
// with connection settings observedRevision, still counts for a server whose
// settings are now currentRevision and whose users refresh every interval
// seconds.
func plexObservationFresh(observed string, observedRevision, currentRevision, interval int64, now time.Time) bool {
	if observed == "" || observedRevision != currentRevision {
		return false
	}
	at, err := time.Parse(time.RFC3339Nano, observed)
	if err != nil || at.After(now) {
		return false
	}
	return now.Sub(at) <= min(2*time.Duration(interval)*time.Second, plexMembershipMaxAge)
}

// plexMemberLive reads one Plex server's complete user list as its owner and
// reports whether the account owns the server or has accepted access to it.
// A server whose settings changed since it was chosen is not read.
func (a *App) plexMemberLive(ctx context.Context, server plexMemberServer, account string) (*ProviderUser, error) {
	s, err := scanServer(a.store.reader.QueryRowContext(ctx, serverSelect+" WHERE s.id=?", server.ID))
	if err != nil {
		return nil, err
	}
	if s.Type != "plex" || !s.EffectiveActive || s.ConfigRevision != server.ConfigRevision {
		return nil, ErrConflict
	}
	connection, err := newServerConnection(ProviderConfig{s.Type, s.URL, s.apiKey}, a.ProviderHTTP)
	if err != nil {
		return nil, err
	}
	users, err := connection.Users(ctx)
	if err != nil {
		return nil, err
	}
	for _, u := range users {
		if u.ID == plexOwnerAccountID && u.AccountID == account || u.ID != plexOwnerAccountID && u.ID == account && u.Active {
			return &u, nil
		}
	}
	return nil, nil
}

// savePlexVerifiedMembers records verified accounts without restoring an
// administrator-disabled or deleted account.
func savePlexVerifiedMembers(ctx context.Context, tx *sql.Tx, members []plexMemberServer, current map[int64]bool) error {
	for _, member := range members {
		u := member.User
		if u == nil || !current[member.ID] {
			continue
		}
		var exists, deleted bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM service_accounts WHERE server_id=? AND external_user_id=?), EXISTS(SELECT 1 FROM edit_removed_identities WHERE server_id=? AND external_user_id=?)`, member.ID, u.ID, member.ID, u.ID).Scan(&exists, &deleted); err != nil {
			return err
		}
		if deleted {
			continue
		}
		if busy, err := editSourceBusy(ctx, tx, member.ID, ""); err != nil {
			return err
		} else if busy {
			return errAccountChangeUnderway
		}
		if exists {
			if _, err := tx.ExecContext(ctx, `UPDATE service_accounts SET is_active=1,removed_at=NULL,updated_at=? WHERE server_id=? AND external_user_id=? AND NOT EXISTS(SELECT 1 FROM service_access_suspensions x WHERE x.service_uuid=service_accounts.uuid) AND (is_active=0 OR removed_at IS NOT NULL)`, utcTimestamp(time.Now()), member.ID, u.ID); err != nil {
				return err
			}
			continue
		}
		id, now := newUUID(), utcTimestamp(time.Now())
		if _, err := tx.ExecContext(ctx, "INSERT INTO identities(uuid,kind) VALUES(?,'service')", id); err != nil {
			return err
		}
		libraries, err := json.Marshal(u.LibraryIDs)
		if err != nil {
			return err
		}
		settings, err := json.Marshal(map[string]bool{"all_libraries": u.AllLibraries, "library_policy_known": u.Access != nil && u.Access.LibrariesKnown})
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO service_accounts(uuid,server_id,external_user_id,external_account_id,external_username,external_email,allowed_library_ids,service_settings,is_active,created_at,updated_at) VALUES(?,?,?,nullif(?,''),?,?,?,?,?,?,?)`, id, member.ID, u.ID, u.AccountID, u.Name, u.Email, string(libraries), string(settings), u.Active, now, now); err != nil {
			return err
		}
	}
	return nil
}

// plexMembersCurrent returns which of the confirmed servers are still enabled
// with the settings they confirmed the account under, checked inside the
// transaction that acts on the confirmation.
func plexMembersCurrent(ctx context.Context, tx *sql.Tx, members []plexMemberServer) (map[int64]bool, error) {
	current := map[int64]bool{}
	for _, m := range members {
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM media_servers s JOIN provider_settings p ON p.provider_id=s.service_type AND p.enabled=1
		 WHERE s.id=? AND s.service_type='plex' AND s.is_active=1 AND s.config_revision=?)`, m.ID, m.ConfigRevision).Scan(&ok); err != nil {
			return nil, err
		}
		if ok {
			current[m.ID] = true
		}
	}
	return current, nil
}

// plexSignInNeedsMembership reports whether a Plex sign-in by the plex.tv
// account would create a MUM account from synced shares: it owns no active
// share on an enabled Plex server, and has an unowned one.
func plexSignInNeedsMembership(ctx context.Context, db queryRower, account string) (bool, error) {
	var needs bool
	err := db.QueryRowContext(ctx, `WITH shares AS (SELECT EXISTS(SELECT 1 FROM service_links l WHERE l.service_uuid=sa.uuid AND l.link_kind='owner') AS owned
	 FROM service_accounts sa JOIN media_servers m ON m.id=sa.server_id JOIN provider_settings p ON p.provider_id=m.service_type
	 WHERE m.service_type='plex' AND m.is_active=1 AND m.sign_in_waiting=0 AND p.enabled=1 AND ((sa.external_user_id<>? AND sa.external_user_id=?) OR (sa.external_user_id=? AND sa.external_account_id=?)))
	 SELECT NOT EXISTS(SELECT 1 FROM shares WHERE owned)`, plexOwnerAccountID, account, plexOwnerAccountID, account).Scan(&needs)
	return needs, err
}
