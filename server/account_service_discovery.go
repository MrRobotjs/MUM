package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

// findVerifiedServiceUser reads the configured server only if the verified
// account is absent locally. A failed or incomplete provider read fails closed.
func (a *App) findVerifiedServiceUser(ctx context.Context, server ManagedServer, external string) (*ProviderUser, error) {
	var exists bool
	match, id := "external_user_id=?", external
	if canonical, ok := canonicalAccountID(server.Type, external); ok {
		match, id = "lower(replace(external_user_id,'-',''))=?", canonical
	}
	if err := a.store.reader.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM service_accounts WHERE server_id=? AND "+match+")", server.ID, id).Scan(&exists); err != nil {
		return nil, err
	}
	if exists {
		return nil, nil
	}
	connection, err := newServerConnection(ProviderConfig{server.Type, server.URL, server.apiKey}, a.ProviderHTTP)
	if err != nil {
		return nil, err
	}
	users, err := connection.Users(ctx)
	if err != nil {
		return nil, err
	}
	for _, user := range users {
		id, wanted := user.ID, external
		if canonical, ok := canonicalAccountID(server.Type, id); ok {
			id = canonical
		}
		if canonical, ok := canonicalAccountID(server.Type, wanted); ok {
			wanted = canonical
		}
		if id == wanted && user.Active {
			return &user, nil
		}
	}
	return nil, errServiceAccountUnknown
}

// saveVerifiedServiceUser adds an independently verified account without
// restoring accounts explicitly deleted by an administrator.
func saveVerifiedServiceUser(ctx context.Context, tx *sql.Tx, server ManagedServer, user *ProviderUser) error {
	if user == nil {
		return nil
	}
	var exists, deleted bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM service_accounts WHERE server_id=? AND external_user_id=?), EXISTS(SELECT 1 FROM edit_removed_identities WHERE server_id=? AND external_user_id=?)", server.ID, user.ID, server.ID, user.ID).Scan(&exists, &deleted); err != nil {
		return err
	}
	if deleted {
		return errServiceAccountUnknown
	}
	if exists {
		return nil
	}
	if busy, err := editSourceBusy(ctx, tx, server.ID, ""); err != nil {
		return err
	} else if busy {
		return errAccountChangeUnderway
	}
	id, now := newUUID(), utcTimestamp(time.Now())
	if _, err := tx.ExecContext(ctx, "INSERT INTO identities(uuid,kind) VALUES(?,'service')", id); err != nil {
		return err
	}
	libraries, err := json.Marshal(user.LibraryIDs)
	if err != nil {
		return err
	}
	settings, err := json.Marshal(map[string]bool{"all_libraries": user.AllLibraries, "library_policy_known": user.Access != nil && user.Access.LibrariesKnown})
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO service_accounts(uuid,server_id,external_user_id,external_username,external_email,allowed_library_ids,service_settings,is_active,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?)`, id, server.ID, user.ID, user.Name, user.Email, string(libraries), string(settings), user.Active, now, now)
	return err
}
