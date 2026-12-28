package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
)

// Link suggestions: sync gives every server account its own MUM account, so
// one person on two services starts as two people. When a server account sits
// on a MUM account that sync made and nobody used, and its email (case and
// surrounding spaces ignored) belongs to someone else, the Users page suggests
// moving it there. Nothing is linked until an administrator accepts.
//
// The person an email belongs to is the one used MUM account with that email,
// on the account itself or on one of its server accounts. When no used account
// has it, the oldest of the unused ones takes the others. When two used
// accounts have it, nothing is suggested. Accounts are never suggested onto
// the owner or an administrator, since the server account would then sign in
// as them. A suggestion turned down is remembered and stays listed as
// dismissed, so it can be restored or linked later.

type linkSuggestion struct {
	Service   string `json:"service_uuid"`
	ServerID  int64  `json:"server_id"`
	Server    string `json:"server_nickname"`
	Type      string `json:"service_type"`
	Username  string `json:"username"`
	Email     string `json:"email"`
	From      string `json:"from_uuid"`
	Target    string `json:"user_uuid"`
	Name      string `json:"user_name"`
	Dismissed bool   `json:"dismissed"`
}

// emailHolder is one MUM account that has an email.
type emailHolder struct {
	person      string
	created     string
	placeholder bool
	privileged  bool
}

// linkSuggestionLimit caps one list; the rest show once these are handled.
const linkSuggestionLimit = 500

// emailOwners maps each email to the MUM account it belongs to, leaving out
// emails that belong to no one person or to the owner or an administrator.
func emailOwners(ctx context.Context, tx *sql.Tx) (map[string]string, error) {
	rows, err := tx.QueryContext(ctx, `WITH emails(person,email) AS (
	  SELECT uuid,lower(trim(email)) FROM user_accounts WHERE trim(coalesce(email,''))<>''
	  UNION SELECT l.user_uuid,lower(trim(sa.external_email)) FROM service_links l JOIN service_accounts sa ON sa.uuid=l.service_uuid
	   WHERE l.link_kind='owner' AND sa.removed_at IS NULL AND trim(coalesce(sa.external_email,''))<>'')
	 SELECT e.email,u.uuid,u.created_at,(`+placeholderPersonSQL+`),
	  u.kind='owner' OR EXISTS(SELECT 1 FROM admin_privileges g WHERE g.user_uuid=u.uuid)
	 FROM emails e JOIN user_accounts u ON u.uuid=e.person WHERE u.deleted_at IS NULL AND u.kind IN ('local','owner')`)
	if err != nil {
		return nil, err
	}
	holders := map[string][]emailHolder{}
	for rows.Next() {
		var email string
		var h emailHolder
		if err := rows.Scan(&email, &h.person, &h.created, &h.placeholder, &h.privileged); err != nil {
			rows.Close()
			return nil, err
		}
		holders[email] = append(holders[email], h)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for email, list := range holders {
		var used []emailHolder
		for _, h := range list {
			if !h.placeholder {
				used = append(used, h)
			}
		}
		var owner emailHolder
		switch {
		case len(used) > 1:
			continue
		case len(used) == 1:
			owner = used[0]
		default:
			owner = slices.MinFunc(list, func(a, b emailHolder) int {
				return strings.Compare(a.created+a.person, b.created+b.person)
			})
		}
		if !owner.privileged {
			out[email] = owner.person
		}
	}
	return out, nil
}

// linkSuggestions lists the current suggestions, those turned down marked.
func linkSuggestions(ctx context.Context, tx *sql.Tx) ([]linkSuggestion, error) {
	owners, err := emailOwners(ctx, tx)
	if err != nil || len(owners) == 0 {
		return []linkSuggestion{}, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT sa.uuid,m.id,m.server_nickname,m.service_type,coalesce(sa.external_username,''),lower(trim(sa.external_email)),u.uuid
	 FROM service_accounts sa JOIN media_servers m ON m.id=sa.server_id
	 JOIN service_links l ON l.service_uuid=sa.uuid AND l.link_kind='owner' JOIN user_accounts u ON u.uuid=l.user_uuid
	 WHERE sa.removed_at IS NULL AND trim(coalesce(sa.external_email,''))<>'' AND `+placeholderPersonSQL+`
	 ORDER BY m.server_nickname COLLATE NOCASE,sa.external_username COLLATE NOCASE,sa.uuid`)
	if err != nil {
		return nil, err
	}
	out := []linkSuggestion{}
	for rows.Next() {
		var s linkSuggestion
		if err := rows.Scan(&s.Service, &s.ServerID, &s.Server, &s.Type, &s.Username, &s.Email, &s.From); err != nil {
			rows.Close()
			return nil, err
		}
		if target, ok := owners[s.Email]; ok && target != s.From {
			s.Target = target
			out = append(out, s)
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	kept := out[:0]
	for _, s := range out {
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM link_suggestion_dismissals WHERE service_uuid=? AND user_uuid=?)", s.Service, s.Target).Scan(&s.Dismissed); err != nil {
			return nil, err
		}
		if err := tx.QueryRowContext(ctx, "SELECT coalesce("+humanNameSQL("u")+",'') FROM user_accounts u WHERE u.uuid=?", s.Target).Scan(&s.Name); err != nil {
			return nil, err
		}
		kept = append(kept, s)
		if len(kept) == linkSuggestionLimit {
			break
		}
	}
	return kept, nil
}

// findLinkSuggestion returns the current suggestion to move service to target
// that actor may act on, or ErrConflict.
func findLinkSuggestion(ctx context.Context, tx *sql.Tx, actor, service, target string) (linkSuggestion, error) {
	suggestions, err := linkSuggestions(ctx, tx)
	if err != nil {
		return linkSuggestion{}, err
	}
	i := slices.IndexFunc(suggestions, func(s linkSuggestion) bool { return s.Service == service && s.Target == target })
	if i < 0 {
		return linkSuggestion{}, ErrConflict
	}
	if allowed, err := mayLinkSuggestion(ctx, tx, actor, suggestions[i]); err != nil {
		return linkSuggestion{}, err
	} else if !allowed {
		return linkSuggestion{}, ErrForbidden
	}
	return suggestions[i], nil
}

// mayLinkSuggestion reports whether actor may change both MUM accounts.
func mayLinkSuggestion(ctx context.Context, tx *sql.Tx, actor string, s linkSuggestion) (bool, error) {
	for _, person := range []string{s.From, s.Target} {
		if err := accountLinkTargetAuthority(ctx, tx, actor, person); errors.Is(err, ErrForbidden) || errors.Is(err, ErrNotFound) {
			return false, nil
		} else if err != nil {
			return false, err
		}
	}
	return true, nil
}

func (a *App) listLinkSuggestions(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "link_accounts")
	if !ok {
		return
	}
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	if err := editAuthorityTx(r.Context(), tx, actor.UUID, bearer(r), "link_accounts"); err != nil {
		domainError(w, err)
		return
	}
	suggestions, err := linkSuggestions(r.Context(), tx)
	if err != nil {
		domainError(w, err)
		return
	}
	shown := []linkSuggestion{}
	for _, s := range suggestions {
		allowed, err := mayLinkSuggestion(r.Context(), tx, actor.UUID, s)
		if err != nil {
			domainError(w, err)
			return
		}
		if allowed {
			shown = append(shown, s)
		}
	}
	respond(w, 200, map[string]any{"suggestions": shown})
}

// answerLinkSuggestion accepts one current suggestion (moves the server
// account to the person), dismisses it, or restores a dismissed one.
func (a *App) answerLinkSuggestion(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, ok := a.require(w, r, "link_accounts")
		if !ok {
			return
		}
		var input struct {
			Service string `json:"service_uuid"`
			Target  string `json:"user_uuid"`
		}
		if !decodeStrictBody(w, r, &input) {
			return
		}
		err := a.store.write(r.Context(), func(tx *sql.Tx) error {
			if err := editAuthorityTx(r.Context(), tx, actor.UUID, bearer(r), "link_accounts"); err != nil {
				return err
			}
			s, err := findLinkSuggestion(r.Context(), tx, actor.UUID, input.Service, input.Target)
			if err != nil {
				return err
			}
			details := map[string]any{"service_uuid": s.Service, "user_uuid": s.Target}
			switch action {
			case "dismiss":
				now := utcTimestamp(time.Now())
				if _, err := tx.ExecContext(r.Context(), "INSERT INTO link_suggestion_dismissals(service_uuid,user_uuid,dismissed_at,dismissed_by) VALUES(?,?,?,?) ON CONFLICT DO NOTHING", s.Service, s.Target, now, actor.UUID); err != nil {
					return err
				}
				return auditDetails(r.Context(), tx, actor.UUID, "account.link_suggestion.dismissed", details)
			case "restore":
				if _, err := tx.ExecContext(r.Context(), "DELETE FROM link_suggestion_dismissals WHERE service_uuid=? AND user_uuid=?", s.Service, s.Target); err != nil {
					return err
				}
				return auditDetails(r.Context(), tx, actor.UUID, "account.link_suggestion.restored", details)
			}
			if busy, err := editSourceBusy(r.Context(), tx, s.ServerID, ""); err != nil {
				return err
			} else if busy {
				return ErrConflict
			}
			return moveServiceOwner(r.Context(), tx, actor.UUID, s.Service, s.From, s.Target)
		})
		if err != nil {
			domainError(w, err)
			return
		}
		respond(w, 200, map[string]any{"service_uuid": input.Service, "user_uuid": input.Target})
	}
}
