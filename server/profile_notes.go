package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"time"
	"unicode/utf8"
)

type profileNoteCapabilities struct {
	EditNotes      bool `json:"edit_notes"`
	Activation     bool `json:"activation"`
	Expiry         bool `json:"expiry"`
	ProviderPolicy bool `json:"provider_policy"`
	Whitelist      bool `json:"whitelist"`
}
type profileNoteRecord struct {
	Actor        string                  `json:"actor_uuid"`
	Target       string                  `json:"user_uuid"`
	Kind         string                  `json:"user_type"`
	Notes        string                  `json:"notes"`
	NoteRevision string                  `json:"note_revision"`
	RoleRevision string                  `json:"role_revision"`
	LinkRevision string                  `json:"link_revision"`
	Capabilities profileNoteCapabilities `json:"capabilities"`
}

func validProfileNotes(notes string) bool {
	if !utf8.ValidString(notes) || characters(notes) > 16384 {
		return false
	}
	for _, r := range notes {
		if r < 32 && r != '\n' && r != '\r' && r != '\t' || r == 127 {
			return false
		}
	}
	return true
}

func readProfileNotes(ctx context.Context, tx *sql.Tx, actor, access, target string) (profileNoteRecord, error) {
	out := profileNoteRecord{Actor: actor, Target: target}
	if !validAdminMemberCursor(target) {
		return out, ErrNotFound
	}
	if err := accountPreferenceAuthority(ctx, tx, actor, access); err != nil {
		return out, err
	}
	if err := requirePermission(ctx, tx, actor, "view_users"); err != nil {
		return out, err
	}
	authority, err := readAdminRoleReach(ctx, tx, actor, "edit_users")
	if err != nil {
		return out, err
	}
	var note, role, link int64
	err = tx.QueryRowContext(ctx, `SELECT i.kind,coalesce(u.notes,a.notes,''),n.revision FROM identities i
 JOIN profile_note_state n ON n.uuid=i.uuid LEFT JOIN user_accounts u ON u.uuid=i.uuid LEFT JOIN service_accounts a ON a.uuid=i.uuid
 WHERE i.uuid=? AND (u.uuid IS NOT NULL OR a.uuid IS NOT NULL)`, target).Scan(&out.Kind, &out.Notes, &note)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	if err != nil {
		return out, err
	}
	// Anyone who sees users reads the notes; changing them needs the reach of
	// Edit Users. A server account's notes follow the person it belongs to.
	out.Capabilities.EditNotes = authority.Owner
	if !authority.Owner {
		person := target
		if out.Kind == "service" {
			if err = tx.QueryRowContext(ctx, "SELECT user_uuid FROM service_links WHERE service_uuid=? AND link_kind='owner'", target).Scan(&person); errors.Is(err, sql.ErrNoRows) {
				err = ErrForbidden
			}
		}
		if err == nil {
			err = checkAdminRoleHierarchyTarget(ctx, tx, authority, person)
		}
		if err != nil && !errors.Is(err, ErrForbidden) {
			return out, err
		}
		out.Capabilities.EditNotes = err == nil
	}
	if !validProfileNotes(out.Notes) {
		return out, ErrConflict
	}
	if err = tx.QueryRowContext(ctx, "SELECT revision FROM admin_role_state WHERE singleton=1").Scan(&role); err == nil {
		err = tx.QueryRowContext(ctx, "SELECT revision FROM account_link_state WHERE singleton=1").Scan(&link)
	}
	if err != nil {
		return out, err
	}
	out.NoteRevision = strconv.FormatInt(note, 10)
	out.RoleRevision = strconv.FormatInt(role, 10)
	out.LinkRevision = strconv.FormatInt(link, 10)
	return out, nil
}

func (a *App) profileNotes(w http.ResponseWriter, r *http.Request) {
	name := "view_users"
	if r.Method != http.MethodGet {
		name = "edit_users"
	}
	actor, ok := a.require(w, r, name)
	if !ok {
		return
	}
	if r.URL.RawQuery != "" {
		fail(w, 400, "INVALID_SELECTION", "Select one profile")
		return
	}
	if r.Method == http.MethodGet {
		tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
		if err != nil {
			domainError(w, err)
			return
		}
		defer tx.Rollback()
		out, err := readProfileNotes(r.Context(), tx, actor.UUID, bearer(r), r.PathValue("user"))
		if err == nil {
			err = tx.Commit()
		}
		if err != nil {
			domainError(w, err)
			return
		}
		respond(w, 200, out)
		return
	}
	var input struct {
		Actor        string  `json:"expected_actor_uuid"`
		Target       string  `json:"expected_user_uuid"`
		NoteRevision string  `json:"note_revision"`
		RoleRevision string  `json:"role_revision"`
		LinkRevision string  `json:"link_revision"`
		Notes        *string `json:"notes"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if input.Notes == nil || !validProfileNotes(*input.Notes) {
		fail(w, 400, "INVALID_NOTES", "Notes can be up to 16,384 characters")
		return
	}
	var out profileNoteRecord
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		current, err := readProfileNotes(r.Context(), tx, actor.UUID, bearer(r), r.PathValue("user"))
		if err != nil {
			return err
		}
		if input.Actor != actor.UUID || !current.Capabilities.EditNotes {
			return ErrForbidden
		}
		if input.Target != current.Target || input.NoteRevision != current.NoteRevision || input.RoleRevision != current.RoleRevision || input.LinkRevision != current.LinkRevision || *input.Notes == current.Notes {
			return ErrConflict
		}
		statement := "UPDATE user_accounts SET notes=?,updated_at=? WHERE uuid=?"
		if current.Kind == "service" {
			statement = "UPDATE service_accounts SET notes=?,updated_at=? WHERE uuid=?"
		}
		if _, err = tx.ExecContext(r.Context(), statement, *input.Notes, utcTimestamp(time.Now()), current.Target); err != nil {
			return err
		}
		if _, err = tx.ExecContext(r.Context(), `INSERT INTO audit_events(actor_uuid,action,details,occurred_at)
   VALUES(?,'profile.notes.save',json_object('target_uuid',?,'target_kind',?),?)`, actor.UUID, current.Target, current.Kind, utcTimestamp(time.Now())); err != nil {
			return err
		}
		out, err = readProfileNotes(r.Context(), tx, actor.UUID, bearer(r), current.Target)
		return err
	})
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, out)
}
