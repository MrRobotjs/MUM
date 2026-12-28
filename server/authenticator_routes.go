package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"time"
)

var (
	errAuthenticatorOff   = errors.New("no authenticator app is set up")
	errAuthenticatorOn    = errors.New("an authenticator app is already set up")
	errCodeCheckEnded     = errors.New("the sign-in waiting for a code has ended")
	errAuthenticatorSetup = errors.New("the authenticator app setup has ended")
)

const codeCheckCookie = "mum_code"

func authenticatorError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errAuthenticatorOff):
		fail(w, 409, "AUTHENTICATOR_OFF", "No authenticator app is set up")
	case errors.Is(err, errAuthenticatorOn):
		fail(w, 409, "AUTHENTICATOR_ON", "An authenticator app is already set up. Turn it off first to use another one.")
	case errors.Is(err, errCodeCheckEnded):
		fail(w, 401, "CODE_CHECK_ENDED", "This sign-in has expired. Sign in again.")
	case errors.Is(err, errAuthenticatorOwner):
		fail(w, 403, "OWNER_ONLY", "Only the owner can change who has to use an authenticator app")
	case errors.Is(err, errSetUpPassword):
		fail(w, 403, "PASSWORD_NEEDED", "Enter your MUM password before you set up an authenticator app")
	case errors.Is(err, errAuthenticatorNeeded):
		fail(w, 409, "AUTHENTICATOR_NEEDED", "Set up your own authenticator app first")
	case errors.Is(err, errAuthenticatorSetup):
		fail(w, 409, "AUTHENTICATOR_SETUP_ENDED", "This setup has expired. Start again.")
	case errors.Is(err, errVerificationRequired):
		fail(w, 403, "VERIFICATION_REQUIRED", "Confirm it's you with a linked media server login, or sign in again and try within five minutes")
	case errors.Is(err, errCurrentAccountPassword):
		fail(w, 403, "CURRENT_PASSWORD_INVALID", "That password isn't right")
	case errors.Is(err, errAuthenticatorKey):
		fail(w, 503, "AUTHENTICATOR_KEY_MISSING", "MUM can't check codes: authenticator.key is missing from its data folder, or was changed")
	default:
		domainError(w, err)
	}
}

// refuseCode answers a code that wasn't accepted.
func refuseCode(w http.ResponseWriter, check codeCheck) {
	if check.Wait.IsZero() {
		fail(w, 403, "CODE_INVALID", "That code didn't work")
		return
	}
	w.Header().Set("Retry-After", strconv.Itoa(max(1, int(time.Until(check.Wait).Seconds()))))
	fail(w, 429, "CODES_WAITING", "Too many wrong codes. Wait before trying another one.")
}

func (a *App) setCodeCheckCookie(w http.ResponseWriter, r *http.Request, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: codeCheckCookie, Value: value, Path: "/api/auth/code", MaxAge: maxAge, HttpOnly: true, Secure: a.secureCookie(r), SameSite: http.SameSiteStrictMode})
}

// answerSignIn finishes every accepted sign-in: with the session, or by asking
// for the code of the account's authenticator app. attempt is the id of a
// sign-in that was checked step by step.
func (a *App) answerSignIn(w http.ResponseWriter, r *http.Request, tokens sessionTokens, p Principal, attempt string) {
	body := map[string]any{}
	if tokens.CodeCheck != "" {
		a.setCodeCheckCookie(w, r, tokens.CodeCheck, int(codeCheckLifetime.Seconds()))
		body["code_required"], body["code_expires_at"] = true, utcTimestamp(tokens.CodeExpires)
		if tokens.SetUp {
			body["set_up_required"] = true
		}
	} else {
		a.setRefreshCookie(w, r, tokens)
		body["access_token"], body["user"] = tokens.Access, p
	}
	if attempt != "" {
		body["id"], body["status"] = attempt, "signed_in"
		if tokens.CodeCheck != "" {
			body["status"] = "code_required"
		}
	}
	respond(w, 200, body)
}

// enterSignInCode checks the code of a sign-in that waits for one, in the
// browser that started it, and starts the session.
func (a *App) enterSignInCode(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Code string `json:"code"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if len(input.Code) < 6 || len(input.Code) > 16 {
		refuseCode(w, codeCheck{})
		return
	}
	token, err := codeCheckToken(r)
	if err != nil {
		authenticatorError(w, err)
		return
	}
	keys, err := a.heldCodeKeys(r.Context())
	if err != nil {
		authenticatorError(w, err)
		return
	}
	var check codeCheck
	var tokens sessionTokens
	var principal Principal
	err = a.store.write(r.Context(), func(tx *sql.Tx) error {
		var user string
		var err error
		if check, tokens, user, err = finishCodeCheck(r.Context(), tx, keys, token, input.Code, time.Now()); err != nil || !check.Right {
			return err
		}
		principal, err = loadPrincipal(r.Context(), tx, user)
		return err
	})
	if errors.Is(err, ErrForbidden) || errors.Is(err, errAuthenticatorOff) {
		// The account, or its way of signing in, was turned off meanwhile.
		err = errCodeCheckEnded
	}
	if err != nil {
		authenticatorError(w, err)
		return
	}
	if !check.Right {
		refuseCode(w, check)
		return
	}
	a.setCodeCheckCookie(w, r, "", -1)
	a.answerSignIn(w, r, tokens, principal, "")
}

type accountAuthenticator struct {
	Enabled       bool    `json:"enabled"`
	EnabledAt     *string `json:"enabled_at"`
	RecoveryCodes int     `json:"recovery_codes_left"`
	// Confirm is how someone shows who they are before setting it up.
	Confirm string `json:"confirm_with"`
	// Required means that the sign-in settings ask this account for one.
	Required bool `json:"required"`
}

// Ways to confirm who someone is before an authenticator app is set up.
const (
	confirmWithPassword = "password"
	confirmWithSignIn   = "recent_sign_in"
	confirmNothingMore  = "nothing"
)

func readAuthenticator(ctx context.Context, tx *sql.Tx, user, access string) (accountAuthenticator, error) {
	var v accountAuthenticator
	var password bool
	err := tx.QueryRowContext(ctx, `SELECT k.enabled_at,(SELECT count(*) FROM account_recovery_codes c WHERE c.user_uuid=u.uuid),coalesce(u.password_hash,'')<>''
	 FROM user_accounts u LEFT JOIN account_authenticators k ON k.user_uuid=u.uuid WHERE u.uuid=?`, user).Scan(&v.EnabledAt, &v.RecoveryCodes, &password)
	if err != nil {
		return v, err
	}
	if v.Required, err = authenticatorRequired(ctx, tx, user); err != nil {
		return v, err
	}
	v.Enabled, v.Confirm = v.EnabledAt != nil, confirmWithPassword
	if !password {
		v.Confirm = confirmWithSignIn
		if err := freshSession(ctx, tx, user, access); err == nil {
			v.Confirm = confirmNothingMore
		} else if !errors.Is(err, errVerificationRequired) {
			return v, err
		}
	}
	return v, nil
}

// freshSession accepts a session that signed in within the last five minutes
// in place of a password.
func freshSession(ctx context.Context, tx *sql.Tx, user, access string) error {
	var fresh bool
	err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM app_sessions s JOIN session_access_tokens t ON t.session_id=s.id WHERE s.user_uuid=? AND t.token_hash=? AND s.created_at>?)",
		user, tokenHash(access), utcTimestamp(time.Now().Add(-5*time.Minute))).Scan(&fresh)
	if err == nil && !fresh {
		err = errVerificationRequired
	}
	return err
}

func (a *App) accountAuthenticator(w http.ResponseWriter, r *http.Request) {
	p, ok := a.principal(w, r)
	if !ok {
		return
	}
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	if err := accountPreferenceAuthority(r.Context(), tx, p.UUID, bearer(r)); err != nil {
		domainError(w, err)
		return
	}
	v, err := readAuthenticator(r.Context(), tx, p.UUID, bearer(r))
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, v)
}

// confirmPassword checks the MUM password of the person asking. It returns the
// hash it was checked against, for the change to compare.
func (a *App) confirmPassword(r *http.Request, user, password string) (string, error) {
	if len(password) < 12 || len(password) > 1024 {
		return "", errCurrentAccountPassword
	}
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return "", err
	}
	hash, err := accountPasswordAuthority(r.Context(), tx, user, bearer(r))
	tx.Rollback()
	if err != nil {
		return "", err
	}
	if !verifyPassword(hash, password) {
		return "", errCurrentAccountPassword
	}
	return hash, nil
}

// setUpAuthenticator confirms who is asking and hands out a new secret for
// their authenticator app. It does nothing until a code from the app comes back.
func (a *App) setUpAuthenticator(w http.ResponseWriter, r *http.Request) {
	p, ok := a.principal(w, r)
	if !ok {
		return
	}
	var input struct {
		Password     string              `json:"current_password"`
		Verification *serviceCredentials `json:"verification"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if input.Verification != nil && !input.Verification.valid() {
		authenticatorError(w, errVerificationRequired)
		return
	}
	ctx := r.Context()
	var hasPassword bool
	if err := a.store.reader.QueryRowContext(ctx, "SELECT coalesce(password_hash,'')<>'' FROM user_accounts WHERE uuid=?", p.UUID).Scan(&hasPassword); err != nil {
		domainError(w, err)
		return
	}
	var hash, verifiedID string
	switch {
	case hasPassword:
		if !a.passwordAdmission(w, r) {
			return
		}
		var err error
		hash, err = a.confirmPassword(r, p.UUID, input.Password)
		<-a.passwordSlots
		if err != nil {
			authenticatorError(w, err)
			return
		}
	case input.Verification != nil:
		operation, done, ok := a.startSignInOperation(w, r)
		if !ok {
			return
		}
		login, err := a.verifyServiceLogin(operation, r, input.Verification.ServerID, input.Verification.Username, input.Verification.Password)
		done()
		if err != nil {
			accountLinkError(w, err)
			return
		}
		verifiedID = login.ID
	}
	keys, err := a.store.authenticatorKeys(ctx, true)
	if err != nil {
		authenticatorError(w, err)
		return
	}
	secret := newAuthenticatorSecret()
	sealed, err := keys.sealSecret(p.UUID, secret)
	if err != nil {
		authenticatorError(w, err)
		return
	}
	expires := time.Now().Add(setupLifetime)
	var name string
	err = a.store.write(ctx, func(tx *sql.Tx) error {
		if err := accountPreferenceAuthority(ctx, tx, p.UUID, bearer(r)); err != nil {
			return err
		}
		var current string
		if err := tx.QueryRowContext(ctx, "SELECT coalesce(password_hash,'') FROM user_accounts WHERE uuid=?", p.UUID).Scan(&current); err != nil {
			return err
		}
		var err error
		if name, err = authenticatorAccountName(ctx, tx, p.UUID); err != nil {
			return err
		}
		if current != hash {
			return ErrConflict
		}
		if verifiedID != "" {
			if owner, _, err := resolveServiceAccount(ctx, tx, input.Verification.ServerID, verifiedID, false); err != nil || owner != p.UUID {
				return errVerificationRequired
			}
		} else if hash == "" {
			if err := freshSession(ctx, tx, p.UUID, bearer(r)); err != nil {
				return err
			}
		}
		if on, err := authenticatorOn(ctx, tx, p.UUID); err != nil {
			return err
		} else if on {
			return errAuthenticatorOn
		}
		session, err := currentSessionID(ctx, tx, bearer(r))
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO authenticator_setups(user_uuid,session_id,secret,expires_at) VALUES(?,?,?,?)
		 ON CONFLICT(user_uuid) DO UPDATE SET session_id=excluded.session_id,secret=excluded.secret,expires_at=excluded.expires_at`, p.UUID, session, sealed, utcTimestamp(expires))
		return err
	})
	if err != nil {
		authenticatorError(w, err)
		return
	}
	a.answerAuthenticatorSecret(w, r, name, secret, utcTimestamp(expires))
}

// authenticatorAccountName is what the authenticator app calls the account.
func authenticatorAccountName(ctx context.Context, tx *sql.Tx, user string) (string, error) {
	var name string
	err := tx.QueryRowContext(ctx, "SELECT coalesce(nullif(local_username,''),"+humanNameSQL("u")+",'account') FROM user_accounts u WHERE uuid=?", user).Scan(&name)
	return name, err
}

func (a *App) answerAuthenticatorSecret(w http.ResponseWriter, r *http.Request, name string, secret []byte, expires string) {
	w.Header().Set("Cache-Control", "no-store")
	respond(w, 200, map[string]any{"secret": authenticatorText(secret), "address": authenticatorAddress(a.setting(r.Context(), "APP_NAME", "MUM"), name, secret), "expires_at": expires})
}

// startUsingAuthenticator turns an authenticator app on after its first code.
// It signs out the person's other devices and returns their recovery codes.
func startUsingAuthenticator(ctx context.Context, tx *sql.Tx, keys authenticatorKeys, user, session string, sealed []byte, step int64, now time.Time) ([]string, error) {
	if _, err := tx.ExecContext(ctx, "INSERT INTO account_authenticators(user_uuid,secret,enabled_at,last_step) VALUES(?,?,?,?)", user, sealed, utcTimestamp(now), step); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM authenticator_setups WHERE user_uuid=?", user); err != nil {
		return nil, err
	}
	if _, err := signOutEverywhere(ctx, tx, user, session); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE app_sessions SET passed_code=1 WHERE id=?", session); err != nil {
		return nil, err
	}
	codes, err := replaceRecoveryCodes(ctx, tx, keys, user)
	if err != nil {
		return nil, err
	}
	if err := notifyAuthenticator(ctx, tx, user, noticeAuthenticatorOn); err != nil {
		return nil, err
	}
	return codes, auditAction(ctx, tx, user, "account.authenticator.on")
}

// turnOnAuthenticator finishes a setup with the first code from the app. It
// signs out the person's other devices and shows their recovery codes once.
func (a *App) turnOnAuthenticator(w http.ResponseWriter, r *http.Request) {
	a.useAuthenticatorCode(w, r, func(ctx context.Context, tx *sql.Tx, keys authenticatorKeys, user, code string) (codeCheck, map[string]any, error) {
		session, err := currentSessionID(ctx, tx, bearer(r))
		if err != nil {
			return codeCheck{}, nil, err
		}
		if on, err := authenticatorOn(ctx, tx, user); err != nil {
			return codeCheck{}, nil, err
		} else if on {
			return codeCheck{}, nil, errAuthenticatorOn
		}
		now := time.Now()
		var sealed []byte
		err = tx.QueryRowContext(ctx, "SELECT secret FROM authenticator_setups WHERE user_uuid=? AND session_id=? AND expires_at>?", user, session, utcTimestamp(now)).Scan(&sealed)
		if errors.Is(err, sql.ErrNoRows) {
			return codeCheck{}, nil, errAuthenticatorSetup
		}
		if err != nil {
			return codeCheck{}, nil, err
		}
		secret, err := keys.openSecret(user, sealed)
		if err != nil {
			return codeCheck{}, nil, err
		}
		step, ok := matchAuthenticatorCode(secret, code, 0, now)
		if !ok {
			return codeCheck{}, nil, nil
		}
		codes, err := startUsingAuthenticator(ctx, tx, keys, user, session, sealed, step, now)
		return codeCheck{Right: true}, map[string]any{"recovery_codes": codes}, err
	})
}

// makeRecoveryCodes replaces the recovery codes, confirmed with a code.
func (a *App) makeRecoveryCodes(w http.ResponseWriter, r *http.Request) {
	a.useAuthenticatorCode(w, r, func(ctx context.Context, tx *sql.Tx, keys authenticatorKeys, user, code string) (codeCheck, map[string]any, error) {
		check, err := checkAuthenticatorCode(ctx, tx, keys, user, code, time.Now())
		if err != nil || !check.Right {
			return check, nil, err
		}
		codes, err := replaceRecoveryCodes(ctx, tx, keys, user)
		if err != nil {
			return check, nil, err
		}
		if err := notifyAuthenticator(ctx, tx, user, noticeRecoveryCodesMade); err != nil {
			return check, nil, err
		}
		return check, map[string]any{"recovery_codes": codes}, auditAction(ctx, tx, user, "account.recovery_codes.new")
	})
}

// turnOffAuthenticator removes the authenticator app, confirmed with a code.
// Someone who has to use one is signed out, and sets it up again to sign in.
func (a *App) turnOffAuthenticator(w http.ResponseWriter, r *http.Request) {
	a.useAuthenticatorCode(w, r, func(ctx context.Context, tx *sql.Tx, keys authenticatorKeys, user, code string) (codeCheck, map[string]any, error) {
		check, err := checkAuthenticatorCode(ctx, tx, keys, user, code, time.Now())
		if err != nil || !check.Right {
			return check, nil, err
		}
		if _, err := removeAuthenticator(ctx, tx, user); err != nil {
			return check, nil, err
		}
		if err := notifyAuthenticator(ctx, tx, user, noticeAuthenticatorOff); err != nil {
			return check, nil, err
		}
		required, err := authenticatorRequired(ctx, tx, user)
		if err != nil {
			return check, nil, err
		}
		if required {
			if _, err := signOutEverywhere(ctx, tx, user, ""); err != nil {
				return check, nil, err
			}
		}
		return check, map[string]any{"enabled": false, "signed_out": required}, auditAction(ctx, tx, user, "account.authenticator.off")
	})
}

// useAuthenticatorCode runs a change to someone's own authenticator app that
// needs a code. A wrong code is counted and answered as one.
func (a *App) useAuthenticatorCode(w http.ResponseWriter, r *http.Request, change func(context.Context, *sql.Tx, authenticatorKeys, string, string) (codeCheck, map[string]any, error)) {
	p, ok := a.principal(w, r)
	if !ok {
		return
	}
	var input struct {
		Code string `json:"code"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if len(input.Code) < 6 || len(input.Code) > 16 {
		refuseCode(w, codeCheck{})
		return
	}
	var on, settingUp bool
	if err := a.store.reader.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM account_authenticators WHERE user_uuid=?1),EXISTS(SELECT 1 FROM authenticator_setups WHERE user_uuid=?1)", p.UUID).Scan(&on, &settingUp); err != nil {
		domainError(w, err)
		return
	}
	if !on && !settingUp {
		err := errAuthenticatorOff
		if r.URL.Path == "/api/account/authenticator/turn-on" {
			err = errAuthenticatorSetup
		}
		authenticatorError(w, err)
		return
	}
	keys, err := a.store.authenticatorKeys(r.Context(), false)
	if err != nil {
		authenticatorError(w, err)
		return
	}
	var check codeCheck
	var answer map[string]any
	err = a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := accountPreferenceAuthority(r.Context(), tx, p.UUID, bearer(r)); err != nil {
			return err
		}
		var err error
		check, answer, err = change(r.Context(), tx, keys, p.UUID, input.Code)
		return err
	})
	if err != nil {
		authenticatorError(w, err)
		return
	}
	if !check.Right {
		refuseCode(w, check)
		return
	}
	if !on || answer["signed_out"] == true {
		// Other devices were signed out, or all of them.
		a.hub.closeAccountConnections(p.UUID)
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, 200, answer)
}

// userAuthenticatorAuthority allows the owner, for someone else's MUM account.
func userAuthenticatorAuthority(ctx context.Context, tx *sql.Tx, actor, access, target string) error {
	if err := accountPreferenceAuthority(ctx, tx, actor, access); err != nil {
		return err
	}
	authority, err := readAdminRoleHierarchyActor(ctx, tx, actor, "administrator")
	if err != nil {
		return err
	}
	if !authority.Owner || target == actor {
		return ErrForbidden
	}
	var exists bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM user_accounts WHERE uuid=? AND deleted_at IS NULL)", target).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrNotFound
	}
	return nil
}

// userAuthenticator tells the owner whether someone has an authenticator app.
func (a *App) userAuthenticator(w http.ResponseWriter, r *http.Request) {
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
	target := r.PathValue("user")
	if err := userAuthenticatorAuthority(r.Context(), tx, actor.UUID, bearer(r), target); err != nil {
		domainError(w, err)
		return
	}
	var since *string
	if err := tx.QueryRowContext(r.Context(), "SELECT (SELECT enabled_at FROM account_authenticators WHERE user_uuid=?)", target).Scan(&since); err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"enabled": since != nil, "enabled_at": since})
}

// turnOffUserAuthenticator lets the owner help someone who lost their phone
// and recovery codes. It signs the person out everywhere and tells them.
func (a *App) turnOffUserAuthenticator(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "administrator")
	if !ok {
		return
	}
	var input struct {
		Password string `json:"current_owner_password"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if actor.Kind != "owner" {
		domainError(w, ErrForbidden)
		return
	}
	if !a.passwordAdmission(w, r) {
		return
	}
	hash, err := a.confirmPassword(r, actor.UUID, input.Password)
	<-a.passwordSlots
	if err != nil {
		authenticatorError(w, err)
		return
	}
	target, ctx := r.PathValue("user"), r.Context()
	err = a.store.write(ctx, func(tx *sql.Tx) error {
		if err := userAuthenticatorAuthority(ctx, tx, actor.UUID, bearer(r), target); err != nil {
			return err
		}
		if current, err := accountPasswordAuthority(ctx, tx, actor.UUID, bearer(r)); err != nil {
			return err
		} else if current != hash {
			return ErrConflict
		}
		removed, err := removeAuthenticator(ctx, tx, target)
		if err != nil {
			return err
		}
		if !removed {
			return errAuthenticatorOff
		}
		if err := revokeHumanSignIn(ctx, tx, target, utcTimestamp(time.Now())); err != nil {
			return err
		}
		if err := notifyAuthenticator(ctx, tx, target, noticeAuthenticatorRemoved); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO audit_events(actor_uuid,action,details,occurred_at) VALUES(?,'account.authenticator.remove',json_object('target_uuid',?),?)", actor.UUID, target, utcTimestamp(time.Now()))
		return err
	})
	if err != nil {
		authenticatorError(w, err)
		return
	}
	a.hub.closeAccountConnections(target)
	respond(w, 200, map[string]any{"enabled": false, "enabled_at": nil})
}
