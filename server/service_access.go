package main

import (
	"context"
	"database/sql"
	"encoding/json"

	"app/server/providers/provider"
)

// Access effects: what disabling a server account did on its server.
const (
	accessShareRemoved     = "share_removed"     // Plex share or Tofa grant removed
	accessLibrariesRemoved = "libraries_removed" // every library (and Live TV and channels) taken away
	accessPlatformsHidden  = "platforms_hidden"  // every RomM platform hidden
)

// accessRestored reports whether a server's complete user list shows the
// access that a disable with the given effect took away.
func accessRestored(effect string, u ProviderUser) bool {
	switch effect {
	case accessShareRemoved:
		return u.Active
	case accessLibrariesRemoved:
		if u.Access != nil && !u.Access.LibrariesKnown {
			return false
		}
		return u.AllLibraries || len(u.LibraryIDs) > 0
	default:
		// The user list does not say which RomM platforms are visible.
		return false
	}
}

// reconcileAccessSuspensions ends the disabled state of server accounts on
// serverID whose access the server's complete user list, saved in the same
// transaction, shows again: a re-invitation that was accepted, or access
// restored on the server itself. Anything else keeps the account disabled.
// The sync's revision check has already refused a list read before a disable
// finished.
func reconcileAccessSuspensions(ctx context.Context, tx *sql.Tx, actor string, serverID int64, accounts []ProviderUser, now string) error {
	rows, err := tx.QueryContext(ctx, `SELECT x.service_uuid,x.state,x.effect,coalesce(sa.external_user_id,'') FROM service_access_suspensions x
	 JOIN service_accounts sa ON sa.uuid=x.service_uuid WHERE sa.server_id=? ORDER BY x.service_uuid`, serverID)
	if err != nil {
		return err
	}
	type suspension struct{ service, state, effect, external string }
	var suspended []suspension
	for rows.Next() {
		var s suspension
		if err := rows.Scan(&s.service, &s.state, &s.effect, &s.external); err != nil {
			rows.Close()
			return err
		}
		suspended = append(suspended, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(suspended) == 0 {
		return nil
	}
	listed := make(map[string]ProviderUser, len(accounts))
	for _, u := range accounts {
		listed[u.ID] = u
	}
	for _, s := range suspended {
		u, ok := listed[s.external]
		if !ok || s.external == "" || !accessRestored(s.effect, u) {
			continue
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM service_access_suspensions WHERE service_uuid=?", s.service); err != nil {
			return err
		}
		action := "service.access.restored"
		if s.state == "reenable_pending" {
			action = "service.access.reenabled"
		}
		details, err := json.Marshal(struct {
			Server  int64  `json:"server_id"`
			Service string `json:"service_uuid"`
			State   string `json:"state"`
		}{serverID, s.service, s.state})
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO audit_events(actor_uuid,action,details,occurred_at) VALUES(nullif(?,''),?,?,?)", actor, action, string(details), now); err != nil {
			return err
		}
	}
	return nil
}

// platformHider hides platforms a disabled account can see again (RomM).
type platformHider interface {
	HideNewPlatforms(ctx context.Context, user provider.Account) error
}

// keepPlatformsHidden hides every platform from the accounts on serverID
// whose access MUM disabled by hiding platforms, after a libraries sync that
// may have found new ones. A failure is logged and tried again on the next
// sync; the accounts stay disabled.
func (a *App) keepPlatformsHidden(ctx context.Context, serverID int64, connection *serverConnection) {
	hider, ok := connection.module().(platformHider)
	if !ok {
		return
	}
	rows, err := a.store.reader.QueryContext(ctx, `SELECT sa.external_user_id,coalesce(sa.external_username,'') FROM service_access_suspensions x
	 JOIN service_accounts sa ON sa.uuid=x.service_uuid WHERE sa.server_id=? AND x.effect=? AND sa.external_user_id IS NOT NULL ORDER BY sa.external_user_id`, serverID, accessPlatformsHidden)
	if err != nil {
		a.logger.Warn("Disabled accounts could not be read", "server_id", serverID, "code", "SUSPENSION_READ_FAILED")
		return
	}
	type account struct{ id, name string }
	var accounts []account
	for rows.Next() {
		var item account
		if rows.Scan(&item.id, &item.name) == nil {
			accounts = append(accounts, item)
		}
	}
	rows.Close()
	if rows.Err() != nil {
		a.logger.Warn("Disabled accounts could not be read", "server_id", serverID, "code", "SUSPENSION_READ_FAILED")
		return
	}
	for _, item := range accounts {
		user, err := connection.inspectProvisionedUser(ctx, item.id, item.name)
		if err == nil && !user.Absent {
			err = hider.HideNewPlatforms(ctx, user)
		}
		if err != nil {
			a.logger.Warn("New platforms could not be hidden from a disabled account", "server_id", serverID, "external_user_id", item.id, "code", consoleErrorCode(err))
		}
	}
}

// A deliberate change to access takes precedence over a pending invitation.
// Sync replaces the invitation settings when the server reports the account.
const serverAccessStateSQL = `coalesce((SELECT state FROM service_access_suspensions WHERE service_uuid=a.uuid),
 CASE WHEN a.is_active=0 AND a.removed_at IS NULL AND json_extract(a.service_settings,'$.invitation_pending')=1 THEN 'invitation_pending' END)`

func addAccessStates(ctx context.Context, tx *sql.Tx, items []map[string]any) error {
	for _, item := range items {
		uuid, ok := item["uuid"].(string)
		if !ok {
			continue
		}
		var state sql.NullString
		if err := tx.QueryRowContext(ctx, `SELECT `+serverAccessStateSQL+` FROM service_accounts a WHERE a.uuid=?`, uuid).Scan(&state); err != nil && err != sql.ErrNoRows {
			return err
		}
		if state.Valid {
			item["access_state"] = state.String
		} else {
			item["access_state"] = nil
		}
	}
	return nil
}
