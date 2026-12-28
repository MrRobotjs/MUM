package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"
)

// The sign-in settings can require an authenticator app. Someone who needs one
// and has none sets it up at their next sign-in, before a session exists.
// Devices that are signed in stay signed in, but what they may manage is paused
// until it is set up (managingPausedSQL).

const authenticatorRequiredSetting = "AUTHENTICATOR_REQUIRED_FOR"

// Who has to use an authenticator app.
const (
	requiredForNobody         = "nobody"
	requiredForAdministrators = "administrators"
	requiredForAdminRoles     = "admin_roles"
	requiredForEveryone       = "everyone"
)

var authenticatorRequirements = []string{requiredForNobody, requiredForAdministrators, requiredForAdminRoles, requiredForEveryone}

var errAuthenticatorOwner = errors.New("only the owner decides who has to use an authenticator app")

var errSetUpPassword = errors.New("the setup at sign-in needs the MUM password first")

var errAuthenticatorNeeded = errors.New("requiring an authenticator app needs one of your own")

// holdsAdminRoleSQL is true when the account whose uuid column is given has an
// admin role: one with any permission that manages MUM. When @everyone has
// one, that is everyone it counts for.
func holdsAdminRoleSQL(uuid string) string {
	return `(EXISTS(SELECT 1 FROM admin_privileges ra JOIN admin_role_permissions rr ON rr.role_id=ra.role_id
	 JOIN admin_permissions rn ON rn.id=rr.permission_id WHERE ra.user_uuid=` + uuid + ` AND rn.name IN (` + managingNamesSQL + `))
	 OR EXISTS(SELECT 1 FROM user_accounts re WHERE re.uuid=` + uuid + ` AND ` + managingCountsSQL("re") + `)
	  AND EXISTS(SELECT 1 FROM everyone_permissions rv JOIN admin_permissions rw ON rw.id=rv.permission_id WHERE rw.name IN (` + managingNamesSQL + `)))`
}

// authenticatorRequiredSQL is true when the account in the uuid column has to
// use an authenticator app under the choice.
func authenticatorRequiredSQL(choice, uuid string) string {
	owner := `EXISTS(SELECT 1 FROM user_accounts ro WHERE ro.uuid=` + uuid + ` AND ro.kind='owner')`
	switch choice {
	case requiredForAdministrators:
		return `(` + owner + ` OR ` + holdsAdministratorSQL(uuid) + `)`
	case requiredForAdminRoles:
		return `(` + owner + ` OR ` + holdsAdminRoleSQL(uuid) + `)`
	case requiredForEveryone:
		return `1`
	default:
		return `0`
	}
}

func authenticatorRequirement(ctx context.Context, db queryRower) (string, error) {
	choice := requiredForNobody
	err := db.QueryRowContext(ctx, "SELECT value FROM settings WHERE key=?", authenticatorRequiredSetting).Scan(&choice)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return choice, err
}

// authenticatorRequired reports whether an account has to use an authenticator
// app now, whether or not it has one.
func authenticatorRequired(ctx context.Context, db queryRower, user string) (bool, error) {
	choice, err := authenticatorRequirement(ctx, db)
	if err != nil {
		return false, err
	}
	var required bool
	err = db.QueryRowContext(ctx, "SELECT "+authenticatorRequiredSQL(choice, "x.uid")+" FROM (SELECT ? AS uid) x", user).Scan(&required)
	return required, err
}

// authenticatorsMissing counts, for each choice, the active accounts that
// would have to set an authenticator app up.
func authenticatorsMissing(ctx context.Context, db queryRower) (map[string]int, error) {
	choices := authenticatorRequirements[1:]
	columns, counts, targets := make([]string, len(choices)), make([]int, len(choices)), make([]any, len(choices))
	for i, choice := range choices {
		columns[i], targets[i] = "count(CASE WHEN "+authenticatorRequiredSQL(choice, "u.uuid")+" THEN 1 END)", &counts[i]
	}
	err := db.QueryRowContext(ctx, `SELECT `+strings.Join(columns, ",")+` FROM user_accounts u WHERE u.is_active=1 AND u.deleted_at IS NULL AND u.kind IN ('owner','local')
	 AND (u.access_expires_at IS NULL OR julianday(u.access_expires_at)>julianday('now'))
	 AND NOT EXISTS(SELECT 1 FROM account_authenticators k WHERE k.user_uuid=u.uuid)`).Scan(targets...)
	missing := map[string]int{}
	for i, choice := range choices {
		missing[choice] = counts[i]
	}
	return missing, err
}

// saveAuthenticatorRequirement changes who has to use an authenticator app.
// Only the owner does, so whoever takes over an administrator's account can't
// turn that protection off.
// Whoever requires one has to use one already, so nobody is surprised by a
// setup that doesn't work for them.
func saveAuthenticatorRequirement(ctx context.Context, tx *sql.Tx, actor, choice string) error {
	current, err := authenticatorRequirement(ctx, tx)
	if err != nil || choice == current {
		return err
	}
	var owner bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM user_accounts WHERE uuid=? AND kind='owner')", actor).Scan(&owner); err != nil {
		return err
	} else if !owner {
		return errAuthenticatorOwner
	}
	if choice != requiredForNobody {
		if on, err := authenticatorOn(ctx, tx, actor); err != nil {
			return err
		} else if !on {
			return errAuthenticatorNeeded
		}
	}
	return putSetting(ctx, tx, authenticatorRequiredSetting, choice)
}

// authenticatorKeyLost reports whether authenticator apps were used before and
// their key is gone or changed, so that nobody can set one up or use one.
func (s *Store) authenticatorKeyLost(ctx context.Context) (bool, error) {
	var used bool
	if err := s.reader.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM authenticator_key_metadata)").Scan(&used); err != nil || !used {
		return false, err
	}
	_, err := s.authenticatorKeys(ctx, false)
	if errors.Is(err, errAuthenticatorKey) {
		return true, nil
	}
	return false, err
}

// heldCodeKeys reads the keys for a held sign-in. While no key was ever made,
// nobody has an authenticator app the sign-in could be finished with.
func (a *App) heldCodeKeys(ctx context.Context) (authenticatorKeys, error) {
	keys, err := a.store.authenticatorKeys(ctx, false)
	if errors.Is(err, errAuthenticatorKey) {
		if lost, e := a.store.authenticatorKeyLost(ctx); e != nil {
			err = e
		} else if !lost {
			err = errCodeCheckEnded
		}
	}
	return keys, err
}

// readSetUpCheck reads a held sign-in of an account that has no authenticator
// app. One that got it meanwhile signs in again, with its code.
func readSetUpCheck(ctx context.Context, tx *sql.Tx, token string, now time.Time) (heldCodeCheck, error) {
	held, err := readCodeCheck(ctx, tx, token, now)
	if err != nil {
		return held, err
	}
	on, err := authenticatorOn(ctx, tx, held.User)
	if err == nil && on {
		err = errCodeCheckEnded
	}
	return held, err
}

// setUpAtSignIn hands out the secret for the authenticator app a held sign-in
// needs. Someone with a MUM password who signed in another way has to give it
// first: a media server or Discord login alone must not decide whose phone the
// codes come from. Asking again gives the same secret.
func (a *App) setUpAtSignIn(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Password string `json:"current_password"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	token, err := codeCheckToken(r)
	if err != nil {
		authenticatorError(w, err)
		return
	}
	ctx := r.Context()
	// The hash to give the password for, or "" when the sign-in needs no more.
	var hash string
	err = a.store.reader.QueryRowContext(ctx, `SELECT CASE WHEN c.sign_in_origin='password' THEN '' ELSE coalesce(u.password_hash,'') END
	 FROM sign_in_code_checks c JOIN user_accounts u ON u.uuid=c.user_uuid WHERE c.token_hash=? AND c.expires_at>?`, tokenHash(token), utcTimestamp(time.Now())).Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		err = errCodeCheckEnded
	}
	if err == nil && hash != "" && input.Password == "" {
		err = errSetUpPassword
	}
	if err != nil {
		authenticatorError(w, err)
		return
	}
	if hash != "" {
		if !a.passwordAdmission(w, r) {
			return
		}
		right := len(input.Password) <= 1024 && verifyPassword(hash, input.Password)
		<-a.passwordSlots
		if !right {
			authenticatorError(w, errCurrentAccountPassword)
			return
		}
	}
	keys, err := a.store.authenticatorKeys(ctx, true)
	if err != nil {
		authenticatorError(w, err)
		return
	}
	var secret []byte
	var name, expires string
	err = a.store.write(ctx, func(tx *sql.Tx) error {
		check, err := readSetUpCheck(ctx, tx, token, time.Now())
		if err != nil {
			return err
		}
		if check.Origin.Kind != "password" {
			var current string
			if err := tx.QueryRowContext(ctx, "SELECT coalesce(password_hash,'') FROM user_accounts WHERE uuid=?", check.User).Scan(&current); err != nil {
				return err
			}
			if current != hash {
				return errSetUpPassword
			}
		}
		var sealed []byte
		if err := tx.QueryRowContext(ctx, "SELECT set_up_secret,expires_at FROM sign_in_code_checks WHERE token_hash=?", tokenHash(token)).Scan(&sealed, &expires); err != nil {
			return err
		}
		if name, err = authenticatorAccountName(ctx, tx, check.User); err != nil {
			return err
		}
		if sealed != nil {
			secret, err = keys.openSecret(check.User, sealed)
			return err
		}
		secret = newAuthenticatorSecret()
		if sealed, err = keys.sealSecret(check.User, secret); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE sign_in_code_checks SET set_up_secret=? WHERE token_hash=?", sealed, tokenHash(token))
		return err
	})
	if err != nil {
		authenticatorError(w, err)
		return
	}
	a.answerAuthenticatorSecret(w, r, name, secret, expires)
}

// turnOnAtSignIn finishes that setup with the first code from the app and
// signs in. Like any setup it signs out the account's other devices and shows
// the recovery codes once.
func (a *App) turnOnAtSignIn(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Code string `json:"code"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	token, err := codeCheckToken(r)
	if err != nil {
		authenticatorError(w, err)
		return
	}
	ctx := r.Context()
	keys, err := a.heldCodeKeys(ctx)
	if err != nil {
		authenticatorError(w, err)
		return
	}
	var right bool
	var tokens sessionTokens
	var principal Principal
	var codes []string
	err = a.store.write(ctx, func(tx *sql.Tx) error {
		now := time.Now()
		held, err := readSetUpCheck(ctx, tx, token, now)
		if err != nil {
			return err
		}
		var sealed []byte
		if err := tx.QueryRowContext(ctx, "SELECT set_up_secret FROM sign_in_code_checks WHERE token_hash=?", tokenHash(token)).Scan(&sealed); err != nil {
			return err
		}
		if sealed == nil {
			return errAuthenticatorSetup
		}
		secret, err := keys.openSecret(held.User, sealed)
		if err != nil {
			return err
		}
		var step int64
		if step, right = matchAuthenticatorCode(secret, input.Code, 0, now); !right {
			return nil
		}
		held.Origin.PassedCode = true
		if tokens, err = finishHeldSignIn(ctx, tx, token, held); err != nil {
			return err
		}
		session, err := currentSessionID(ctx, tx, tokens.Access)
		if err != nil {
			return err
		}
		if codes, err = startUsingAuthenticator(ctx, tx, keys, held.User, session, sealed, step, now); err != nil {
			return err
		}
		principal, err = loadPrincipal(ctx, tx, held.User)
		return err
	})
	if errors.Is(err, ErrForbidden) {
		// The account, or its way of signing in, was turned off meanwhile.
		err = errCodeCheckEnded
	}
	if err != nil {
		authenticatorError(w, err)
		return
	}
	if !right {
		refuseCode(w, codeCheck{})
		return
	}
	a.hub.closeAccountConnections(principal.UUID)
	a.setCodeCheckCookie(w, r, "", -1)
	a.setRefreshCookie(w, r, tokens)
	w.Header().Set("Cache-Control", "no-store")
	respond(w, 200, map[string]any{"access_token": tokens.Access, "user": principal, "recovery_codes": codes})
}
