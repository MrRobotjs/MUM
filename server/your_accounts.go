package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"
)

// Your accounts: the server accounts that are probably the MUM owner's own.
// Sync records how each account stands on its server. The owner is asked
// about each server's owner account (Plex's owner, Audiobookshelf's root) and
// the account MUM's key belongs to; where a service tells neither (Jellyfin
// and Emby connect with a key that belongs to no user), about its
// administrators. Nothing is linked until the owner accepts, and only the
// owner sees the list, since a linked account signs in as the owner.
//
// A Plex owner account is checked in advance (verified) when its Plex ID is
// the Plex account the owner signed in with in MUM. "Not me" is remembered
// but keeps the account listed, so it can be restored or linked later.

type yourAccountCandidate struct {
	Service    string  `json:"service_uuid"`
	ServerID   int64   `json:"server_id"`
	Server     string  `json:"server_nickname"`
	Type       string  `json:"service_type"`
	Username   string  `json:"username"`
	Email      string  `json:"email"`
	Standing   string  `json:"standing"`
	Holder     *string `json:"holder_uuid"`
	HolderName string  `json:"holder_name"`
	Verified   bool    `json:"verified"`
	Dismissed  bool    `json:"dismissed"`
}

// yourAccountsLimit caps one list.
const yourAccountsLimit = 500

// ownerOnlyTx allows the MUM owner and no one else.
func ownerOnlyTx(ctx context.Context, tx *sql.Tx, actor, access string) error {
	if err := accountPreferenceAuthority(ctx, tx, actor, access); err != nil {
		return err
	}
	authority, err := readAdminRoleHierarchyActor(ctx, tx, actor, "administrator")
	if err != nil {
		return err
	}
	if !authority.Owner {
		return ErrForbidden
	}
	return nil
}

// yourAccountCandidates lists owner's candidate accounts; with service set,
// only that one.
func yourAccountCandidates(ctx context.Context, tx *sql.Tx, owner, service string) ([]yourAccountCandidate, error) {
	rows, err := tx.QueryContext(ctx, `SELECT sa.uuid,m.id,m.server_nickname,m.service_type,coalesce(sa.external_username,''),coalesce(sa.external_email,''),sa.server_standing,
	  l.user_uuid,coalesce((SELECT `+humanNameSQL("u")+` FROM user_accounts u WHERE u.uuid=l.user_uuid),''),
	  m.service_type='plex' AND sa.server_standing='owner' AND coalesce(sa.external_account_id,'')<>'' AND EXISTS(SELECT 1 FROM plex_authorizations pa
	   WHERE pa.owner_uuid=?1 AND pa.status IN ('verified','consumed') AND pa.account_id=sa.external_account_id),
	  EXISTS(SELECT 1 FROM link_suggestion_dismissals d WHERE d.service_uuid=sa.uuid AND d.user_uuid=?1)
	 FROM service_accounts sa JOIN media_servers m ON m.id=sa.server_id
	 LEFT JOIN service_links l ON l.service_uuid=sa.uuid AND l.link_kind='owner'
	 WHERE sa.removed_at IS NULL AND sa.server_standing IS NOT NULL AND (?2='' OR sa.uuid=?2)
	  AND coalesce(l.user_uuid,'')<>?1
	  AND (sa.server_standing<>'admin' OR NOT EXISTS(SELECT 1 FROM service_accounts o WHERE o.server_id=sa.server_id AND o.removed_at IS NULL AND o.server_standing IN ('owner','key')))
	  AND NOT EXISTS(SELECT 1 FROM service_links mine JOIN service_accounts ms ON ms.uuid=mine.service_uuid
	   WHERE mine.user_uuid=?1 AND mine.link_kind='owner' AND ms.server_id=sa.server_id AND ms.removed_at IS NULL AND ms.server_standing IN ('owner','key'))
	 ORDER BY m.server_nickname COLLATE NOCASE,sa.external_username COLLATE NOCASE,sa.uuid LIMIT ?3`, owner, service, yourAccountsLimit)
	if err != nil {
		return nil, err
	}
	out := []yourAccountCandidate{}
	for rows.Next() {
		var c yourAccountCandidate
		var holder sql.NullString
		if err := rows.Scan(&c.Service, &c.ServerID, &c.Server, &c.Type, &c.Username, &c.Email, &c.Standing, &holder, &c.HolderName, &c.Verified, &c.Dismissed); err != nil {
			rows.Close()
			return nil, err
		}
		if holder.Valid {
			c.Holder = &holder.String
		}
		out = append(out, c)
	}
	return out, errors.Join(rows.Err(), rows.Close())
}

func (a *App) listYourAccounts(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "administrator")
	if !ok {
		return
	}
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	if err := ownerOnlyTx(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
		domainError(w, err)
		return
	}
	accounts, err := yourAccountCandidates(r.Context(), tx, actor.UUID, "")
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"accounts": accounts})
}

// answerYourAccount links one listed account to the owner, dismisses it, or
// restores a dismissed one.
func (a *App) answerYourAccount(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, ok := a.require(w, r, "administrator")
		if !ok {
			return
		}
		var input struct {
			Service string `json:"service_uuid"`
		}
		if !decodeStrictBody(w, r, &input) {
			return
		}
		err := a.store.write(r.Context(), func(tx *sql.Tx) error {
			ctx := r.Context()
			if err := ownerOnlyTx(ctx, tx, actor.UUID, bearer(r)); err != nil {
				return err
			}
			if input.Service == "" {
				return ErrConflict
			}
			found, err := yourAccountCandidates(ctx, tx, actor.UUID, input.Service)
			if err != nil {
				return err
			}
			if len(found) != 1 {
				return ErrConflict
			}
			c := found[0]
			now := utcTimestamp(time.Now())
			details := map[string]any{"service_uuid": c.Service, "server_id": c.ServerID}
			switch action {
			case "dismiss":
				if _, err := tx.ExecContext(ctx, "INSERT INTO link_suggestion_dismissals(service_uuid,user_uuid,dismissed_at,dismissed_by) VALUES(?,?,?,?) ON CONFLICT DO NOTHING", c.Service, actor.UUID, now, actor.UUID); err != nil {
					return err
				}
				return auditDetails(ctx, tx, actor.UUID, "account.your_accounts.dismissed", details)
			case "restore":
				if _, err := tx.ExecContext(ctx, "DELETE FROM link_suggestion_dismissals WHERE service_uuid=? AND user_uuid=?", c.Service, actor.UUID); err != nil {
					return err
				}
				return auditDetails(ctx, tx, actor.UUID, "account.your_accounts.restored", details)
			}
			if busy, err := editSourceBusy(ctx, tx, c.ServerID, ""); err != nil {
				return err
			} else if busy {
				return ErrConflict
			}
			if _, err := tx.ExecContext(ctx, "DELETE FROM link_suggestion_dismissals WHERE service_uuid=? AND user_uuid=?", c.Service, actor.UUID); err != nil {
				return err
			}
			if c.Holder != nil {
				if err := moveServiceOwner(ctx, tx, actor.UUID, c.Service, *c.Holder, actor.UUID); err != nil {
					return err
				}
			} else if _, err := tx.ExecContext(ctx, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at,created_by) VALUES(?,?,'owner',?,?)", actor.UUID, c.Service, now, actor.UUID); err != nil {
				return err
			}
			return auditDetails(ctx, tx, actor.UUID, "account.your_accounts.linked", details)
		})
		if err != nil {
			domainError(w, err)
			return
		}
		respond(w, 200, map[string]any{"service_uuid": input.Service})
	}
}
