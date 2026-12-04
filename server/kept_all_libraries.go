package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"
)

// Kavita has no all-libraries setting: each account holds a plain list of
// libraries. When an administrator gives a Kavita account all libraries, MUM
// writes the current list and marks the account (keeps_all_libraries). Each
// library refresh then adds any library the account is missing, so the account
// keeps every library as new ones are created. The mark is cleared when the
// account's libraries are edited to a selection, or when a library it held is
// taken away on the server itself.

// listOnlyLibraries reports whether a service stores library access only as a
// list, so MUM keeps "all libraries" itself.
func listOnlyLibraries(kind string) bool { return moduleDefinition(kind).ListOnlyLibraries }

// accountSettingsSQL reads a server account's stored settings, with an account
// MUM keeps on every library reported as having all libraries.
const accountSettingsSQL = `CASE WHEN a.keeps_all_libraries=1 THEN json_set(coalesce(a.service_settings,'{}'),'$.all_libraries',json('true')) ELSE coalesce(a.service_settings,'{}') END`

var errKeptAccountBusy = errors.New("account has other work in progress")

// availableLibraryIDs lists a server's available libraries by external ID.
func availableLibraryIDs(ctx context.Context, tx *sql.Tx, server int64) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT external_id FROM media_libraries WHERE server_id=? AND is_available=1 ORDER BY id`, server)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// releaseKeptAllLibraries clears the mark when a user sync shows the account
// lost a library it held that the server still has: someone narrowed its
// access on the server, and MUM must not add the library back.
func releaseKeptAllLibraries(ctx context.Context, tx *sql.Tx, server int64, uuid string, before sql.NullString, observed []string) error {
	var held []string
	if !before.Valid || json.Unmarshal([]byte(before.String), &held) != nil {
		return nil
	}
	available, err := availableLibraryIDs(ctx, tx, server)
	if err != nil {
		return err
	}
	for _, id := range held {
		if slices.Contains(available, id) && !slices.Contains(observed, id) {
			_, err := tx.ExecContext(ctx, `UPDATE service_accounts SET keeps_all_libraries=0 WHERE uuid=? AND keeps_all_libraries=1`, uuid)
			return err
		}
	}
	return nil
}

type keptAccount struct {
	uuid, id, name string
}

// keepAllLibraries adds new libraries to the accounts MUM keeps on every
// library. It runs in a libraries refresh, after the library list is stored.
// Each account is read on the server, written and read back, outside any
// transaction; a failure is logged and tried again by the next refresh.
// Writing the full list again is safe to repeat, and nothing is created.
func (a *App) keepAllLibraries(ctx context.Context, server ManagedServer, actor string, log *refreshLog) {
	if !listOnlyLibraries(server.Type) {
		return
	}
	accounts, err := a.accountsMissingLibraries(ctx, server.ID)
	if err != nil {
		log.add(refreshLogWarning, "Couldn't check accounts given all libraries", "The next refresh checks again.")
		return
	}
	if len(accounts) == 0 {
		return
	}
	connection, err := newServerConnection(ProviderConfig{server.Type, server.URL, server.apiKey}, a.ProviderHTTP)
	if err != nil {
		return
	}
	var granted, skipped []refreshLogItem
	for _, account := range accounts {
		if ctx.Err() != nil {
			return
		}
		if err := a.keepAccountOnAllLibraries(ctx, connection, server.ID, actor, account); err != nil {
			note := "Not changed; the next refresh tries again."
			if errors.Is(err, errKeptAccountBusy) {
				note = "Other work on this account was in progress; the next refresh tries again."
			}
			a.logger.Warn("Could not add new libraries to an account given all libraries", "server_id", server.ID, "error", err.Error())
			skipped = append(skipped, refreshLogItem{Title: account.name, Change: "skipped", Note: note})
			continue
		}
		granted = append(granted, refreshLogItem{Title: account.name, Change: "updated"})
	}
	if len(granted) > 0 {
		log.addItems(refreshLogSuccess, "New libraries added to "+plural(len(granted), "account", "accounts")+" given all libraries", "", granted, len(granted))
	}
	if len(skipped) > 0 {
		log.addItems(refreshLogWarning, "New libraries not added to "+plural(len(skipped), "account", "accounts")+" given all libraries", "", skipped, len(skipped))
	}
}

// accountsMissingLibraries lists the server's kept accounts whose stored list
// lacks one of its available libraries.
func (a *App) accountsMissingLibraries(ctx context.Context, server int64) ([]keptAccount, error) {
	rows, err := a.store.reader.QueryContext(ctx, `SELECT a.uuid,a.external_user_id,coalesce(a.external_username,'') FROM service_accounts a
 WHERE a.server_id=? AND a.keeps_all_libraries=1 AND a.removed_at IS NULL AND a.external_user_id IS NOT NULL
 AND EXISTS(SELECT 1 FROM media_libraries l WHERE l.server_id=a.server_id AND l.is_available=1 AND l.external_id NOT IN (SELECT value FROM json_each(coalesce(a.allowed_library_ids,'[]'))))
 ORDER BY a.uuid`, server)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var accounts []keptAccount
	for rows.Next() {
		var k keptAccount
		if err := rows.Scan(&k.uuid, &k.id, &k.name); err != nil {
			return nil, err
		}
		accounts = append(accounts, k)
	}
	return accounts, rows.Err()
}

// keptAccountReady checks that the account is still kept on all libraries and
// that no edit, invitation or remote access change is under way on the server.
func (a *App) keptAccountReady(ctx context.Context, server int64, account keptAccount) error {
	tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var kept bool
	err = tx.QueryRowContext(ctx, `SELECT keeps_all_libraries=1 AND removed_at IS NULL AND external_user_id=? FROM service_accounts WHERE uuid=? AND server_id=?`, account.id, account.uuid, server).Scan(&kept)
	if err != nil {
		return err
	}
	if !kept {
		return ErrConflict
	}
	busy, err := servicePendingWork(ctx, tx, server)
	if err != nil {
		return err
	}
	if busy {
		return errKeptAccountBusy
	}
	return nil
}

func (a *App) keepAccountOnAllLibraries(ctx context.Context, connection *serverConnection, server int64, actor string, account keptAccount) error {
	editor, ok := connection.module().(libraryAccessEditor)
	if !ok {
		return ErrConflict
	}
	if err := a.keptAccountReady(ctx, server, account); err != nil {
		return err
	}
	request := editProviderRequest{Action: "update_libraries", ID: account.id, Name: account.name, AllLibraries: true, LibraryIDs: []string{}}
	observed, err := connection.inspectProvisionedUser(ctx, account.id, account.name)
	if err != nil {
		return err
	}
	if observed.Absent {
		return ErrNotFound
	}
	wrote := false
	if !connection.editGrantMatches(ctx, request, observed) {
		// Checked again just before the write, after the read above.
		if err := a.keptAccountReady(ctx, server, account); err != nil {
			return err
		}
		writeErr := connection.editWriteGrant(ctx, request, observed)
		after, err := connection.inspectProvisionedUser(ctx, account.id, account.name)
		if err != nil {
			return errors.Join(writeErr, err)
		}
		if after.Absent || connection.editGrantProtection(after) != connection.editGrantProtection(observed) {
			return errors.Join(writeErr, errors.New("account settings changed during the update"))
		}
		if !connection.editGrantMatches(ctx, request, after) {
			return errors.Join(writeErr, errors.New("libraries not added"))
		}
		observed, wrote = after, true
	}
	_, ids, known := editor.LibraryAccess(observed)
	if !known {
		return ErrConflict
	}
	if ids == nil {
		ids = []string{}
	}
	encoded, _ := json.Marshal(ids)
	return a.store.write(ctx, func(tx *sql.Tx) error {
		now := utcTimestamp(time.Now())
		result, err := tx.ExecContext(ctx, `UPDATE service_accounts SET allowed_library_ids=?,updated_at=? WHERE uuid=? AND server_id=? AND keeps_all_libraries=1 AND removed_at IS NULL`, string(encoded), now, account.uuid, server)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return errors.Join(err, ErrConflict)
		}
		if !wrote {
			return nil
		}
		details, _ := json.Marshal(map[string]any{"server_id": server, "service_uuid": account.uuid, "library_ids": ids})
		_, err = tx.ExecContext(ctx, `INSERT INTO audit_events(actor_uuid,action,details,occurred_at) VALUES(nullif(?,''),'service.libraries.keep_all',?,?)`, actor, string(details), now)
		return err
	})
}
