package main

import (
	"context"
	"database/sql"
	"net/http"
	"regexp"
	"strings"
	"time"
)

type avatarChoice struct {
	Character int    `json:"avatar_character"`
	Color     string `json:"avatar_color"`
}

type avatarRecord struct {
	User     string `json:"user_uuid"`
	Revision int64  `json:"avatar_revision"`
	avatarChoice
}

var avatarColor = regexp.MustCompile("^#[0-9A-Fa-f]{6}$")

func (a *App) accountAvatar(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	p := avatarRecord{User: actor.UUID}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if r.Method == http.MethodGet {
		err := a.store.reader.QueryRowContext(ctx, "SELECT avatar_revision,avatar_character,avatar_color FROM user_accounts WHERE uuid=?", p.User).Scan(&p.Revision, &p.Character, &p.Color)
		if err != nil {
			domainError(w, err)
			return
		}
		respond(w, 200, p)
		return
	}
	var input struct {
		User      string  `json:"expected_user_uuid"`
		Revision  int64   `json:"avatar_revision"`
		Character *int    `json:"avatar_character"`
		Color     *string `json:"avatar_color"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if input.User != actor.UUID {
		domainError(w, ErrForbidden)
		return
	}
	if input.Revision < 1 || input.Character == nil || input.Color == nil || *input.Character < 0 || *input.Character > 80 || (*input.Character == 0 && *input.Color != "") || (*input.Character != 0 && !avatarColor.MatchString(*input.Color)) {
		fail(w, 400, "INVALID_AVATAR", "Choose a character and a six-digit hex color, or reset to your initial. Include the current avatar revision.")
		return
	}
	p.Character, p.Color, p.Revision = *input.Character, strings.ToUpper(*input.Color), input.Revision+1
	err := a.store.write(ctx, func(tx *sql.Tx) error {
		if err := accountPreferenceAuthority(ctx, tx, p.User, bearer(r)); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `UPDATE user_accounts SET avatar_character=?,avatar_color=?,avatar_revision=avatar_revision+1,updated_at=? WHERE uuid=? AND avatar_revision=?`, p.Character, p.Color, utcTimestamp(time.Now()), p.User, input.Revision)
		if err != nil {
			return err
		}
		if n, _ := result.RowsAffected(); n != 1 {
			return ErrConflict
		}
		return auditAction(ctx, tx, p.User, "account.avatar.save")
	})
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, p)
}
