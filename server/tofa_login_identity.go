package main

import (
	"context"
	"database/sql"
	"time"
)

type tofaVerifiedAccount struct {
	server   int64
	id       string
	revision int64
}

func claimTofaAccounts(ctx context.Context, tx *sql.Tx, accounts []tofaVerifiedAccount, owner string) error {
	if len(accounts) == 0 {
		return errServiceAccountUnknown
	}
	type match struct {
		server         int64
		service, owner string
	}
	matches := make([]match, 0, len(accounts))
	seen := map[int64]bool{}
	for _, account := range accounts {
		if seen[account.server] {
			return ErrConflict
		}
		seen[account.server] = true
		if err := serverAccountAvailable(ctx, tx, account.server, `('tofa')`); err != nil {
			return err
		}
		var revision int64
		if err := tx.QueryRowContext(ctx, "SELECT config_revision FROM media_servers WHERE id=?", account.server).Scan(&revision); err != nil || revision != account.revision {
			return ErrConflict
		}
		current, service, err := resolveServiceAccount(ctx, tx, account.server, account.id, false)
		if err != nil {
			return err
		}
		if current != "" && current != owner {
			return errServiceAccountClaimed
		}
		matches = append(matches, match{account.server, service, current})
	}
	for _, m := range matches {
		if m.owner != "" {
			continue
		}
		if busy, err := editSourceBusy(ctx, tx, m.server, ""); err != nil {
			return err
		} else if busy {
			return errAccountChangeUnderway
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_by,created_at) VALUES(?,?,'owner',?,?)", owner, m.service, owner, utcTimestamp(time.Now())); err != nil {
			return err
		}
	}
	return auditAction(ctx, tx, owner, "account.link.tofa")
}

// resolveTofaAccounts joins only accounts independently verified on their
// respective servers. A conflict leaves the transaction unchanged.
func resolveTofaAccounts(ctx context.Context, tx *sql.Tx, accounts []tofaVerifiedAccount) (string, string, error) {
	if len(accounts) == 0 {
		return "", "", errServiceAccountUnknown
	}
	type match struct {
		server             int64
		id, service, owner string
	}
	matches := make([]match, 0, len(accounts))
	seen := map[int64]bool{}
	owner, origin := "", ""
	for _, account := range accounts {
		if seen[account.server] {
			return "", "", ErrConflict
		}
		seen[account.server] = true
		if err := serverSignInAvailable(ctx, tx, account.server, `('tofa')`); err != nil {
			return "", "", err
		}
		if account.revision > 0 {
			var current int64
			if err := tx.QueryRowContext(ctx, "SELECT config_revision FROM media_servers WHERE id=?", account.server).Scan(&current); err != nil || current != account.revision {
				return "", "", ErrConflict
			}
		}
		user, service, err := resolveServiceAccount(ctx, tx, account.server, account.id, false)
		if err != nil {
			return "", "", err
		}
		if user != "" && owner != "" && user != owner {
			return "", "", errServiceAccountClaimed
		}
		if user != "" {
			owner, origin = user, service
		}
		matches = append(matches, match{account.server, account.id, service, user})
	}
	if owner == "" {
		var err error
		owner, origin, err = resolveServiceAccount(ctx, tx, matches[0].server, matches[0].id, true)
		if err != nil {
			return "", "", err
		}
	}
	if err := serviceSignInPermittedFor(ctx, tx, owner); err != nil {
		return "", "", err
	}
	for _, m := range matches {
		if m.owner != "" || m.service == origin {
			continue
		}
		if busy, err := editSourceBusy(ctx, tx, m.server, ""); err != nil {
			return "", "", err
		} else if busy {
			return "", "", errAccountChangeUnderway
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'owner',?)", owner, m.service, utcTimestamp(time.Now())); err != nil {
			return "", "", err
		}
	}
	return owner, origin, nil
}
