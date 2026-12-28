package main

import (
	"app/server/providers/plex"
	"context"
	"crypto/ed25519"
	"database/sql"
	"errors"
	"net"
	"net/http"
	"slices"
	"time"
)

// Sign in with Plex is media server sign-in for Plex. An anonymous Plex PIN
// authorization, bound to the browser that started it, proves a plex.tv
// account; MUM signs in the MUM account that owns that account's Plex server
// accounts (shares, or the server owner record), under the media server
// sign-in switches and the administrator rule. Unowned shares join or create
// an account on first sign-in; the server owner record never creates one. A
// plex.tv account on none of MUM's Plex servers cannot sign in. The Plex
// token only proves the account during the attempt: it is never stored, and
// the attempt ends in at most one session.

var (
	errPlexLoginDisabled    = errors.New("Plex sign-in is disabled")
	errPlexLoginUnlinked    = errors.New("Plex account is not linked to a MUM account")
	errPlexLoginNotOnServer = errors.New("Plex account is on none of MUM's Plex servers")
)

type plexLoginAttempt struct {
	ID, Browser, Status, Expires, PollAfter string
	Revision                                int64
	Remember                                bool
	Secret                                  []byte
}

const plexLoginSelect = `SELECT id,browser_hash,status,expires_at,poll_after,revision,remember,secret FROM plex_login_attempts WHERE id=?`

func scanPlexLogin(row *sql.Row) (plexLoginAttempt, error) {
	var p plexLoginAttempt
	err := row.Scan(&p.ID, &p.Browser, &p.Status, &p.Expires, &p.PollAfter, &p.Revision, &p.Remember, &p.Secret)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrForbidden
	}
	return p, err
}

func plexLoginPurpose(p plexLoginAttempt) string { return "login:" + p.ID + ":" + p.Browser }
func plexLoginCookieName(id string) string       { return "mum_plex_login_" + id }
func (a *App) setPlexLoginCookie(w http.ResponseWriter, r *http.Request, id, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: plexLoginCookieName(id), Value: value, Path: "/api/auth/plex/" + id, HttpOnly: true, Secure: a.secureCookie(r), SameSite: http.SameSiteStrictMode, MaxAge: maxAge})
}
func plexLoginBound(p plexLoginAttempt, browser string) bool {
	return len(browser) == 43 && tokenHash(browser) == p.Browser && p.Expires > utcTimestamp(time.Now())
}

func plexLoginError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errPlexRateLimit):
		w.Header().Set("Retry-After", "2")
		fail(w, 429, "PLEX_SIGN_IN_LIMIT", "Wait before starting or checking Plex sign-in")
	case errors.Is(err, errPlexLoginDisabled):
		fail(w, 409, "PLEX_SIGN_IN_DISABLED", "Plex sign-in is turned off")
	case errors.Is(err, errServiceAccountClaimed), errors.Is(err, errServiceAdminPassword):
		serviceLoginError(w, err)
	case errors.Is(err, errPlexMembershipUnknown):
		w.Header().Set("Retry-After", "30")
		fail(w, 503, "PLEX_MEMBERSHIP_UNKNOWN", "MUM couldn't check this Plex account's access with Plex. Try again in a moment.")
	case errors.Is(err, errPlexLoginNotOnServer):
		fail(w, 403, "PLEX_ACCOUNT_NOT_ON_SERVER", "This Plex account isn't on any of this site's Plex servers, so it can't sign in here.")
	case errors.Is(err, errPlexLoginUnlinked):
		fail(w, 403, "PLEX_ACCOUNT_NOT_LINKED", "This Plex account isn't linked to a MUM account yet. Sign in another way, then link it in Account Settings under Linked accounts.")
	case errors.Is(err, ErrForbidden):
		fail(w, 403, "PLEX_SIGN_IN_EXPIRED", "This Plex sign-in has expired or belongs to another browser. Start again.")
	case errors.Is(err, ErrConflict):
		fail(w, 409, "PLEX_SIGN_IN_CONFLICT", "This Plex sign-in is already finished or being checked. Start again if you are not signed in.")
	default:
		fail(w, 502, "PLEX_SIGN_IN_UNAVAILABLE", "Plex sign-in could not be completed. Try again.")
	}
}

// plexLoginEnabled reports whether Plex sign-in is offered: the Plex provider
// is on and media server sign-in is on for someone.
func plexLoginEnabled(ctx context.Context, tx *sql.Tx) error {
	if err := plexProviderEnabled(ctx, tx); errors.Is(err, ErrConflict) {
		return errPlexLoginDisabled
	} else if err != nil {
		return err
	}
	if !serviceSignInOffered(ctx, tx) {
		return errPlexLoginDisabled
	}
	return nil
}

// startPlexLogin begins a Plex PIN authorization and returns the Plex page to
// approve it on.
func (a *App) startPlexLogin(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Remember bool `json:"remember"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	ctx, done, ok := a.startReviewOperation(w, r)
	if !ok {
		return
	}
	defer done()
	if _, err := a.store.plexAEAD(ctx, true); err != nil {
		plexLoginError(w, err)
		return
	}
	device, err := plex.NewDevice(a.ProviderHTTP)
	if err != nil {
		plexLoginError(w, err)
		return
	}
	now := time.Now()
	browser := randomToken()
	p := plexLoginAttempt{ID: newUUID(), Browser: tokenHash(browser), Status: "creating", Expires: utcTimestamp(now.Add(15 * time.Minute)), PollAfter: utcTimestamp(now), Revision: 1, Remember: input.Remember}
	source, _, splitErr := net.SplitHostPort(r.RemoteAddr)
	if splitErr != nil {
		source = r.RemoteAddr
	}
	sourceHash := tokenHash(source)
	err = a.store.write(ctx, func(tx *sql.Tx) error {
		if err := plexLoginEnabled(ctx, tx); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM plex_login_attempts WHERE expires_at<? AND (operation_token IS NULL OR operation_expires_at<?)", utcTimestamp(now.Add(-24*time.Hour)), utcTimestamp(now)); err != nil {
			return err
		}
		var active, total, recentSource, recentGlobal int
		if err := tx.QueryRowContext(ctx, `SELECT count(CASE WHEN status IN ('creating','pending') AND expires_at>? THEN 1 END),count(*),count(CASE WHEN source_hash=? AND created_at>? THEN 1 END),count(CASE WHEN created_at>? THEN 1 END) FROM plex_login_attempts`,
			utcTimestamp(now), sourceHash, utcTimestamp(now.Add(-time.Minute)), utcTimestamp(now.Add(-time.Minute))).Scan(&active, &total, &recentSource, &recentGlobal); err != nil {
			return err
		}
		if active >= 100 || total >= 5000 || recentSource >= 10 || recentGlobal >= 60 {
			return errPlexRateLimit
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO plex_login_attempts(id,browser_hash,source_hash,status,remember,expires_at,poll_after,created_at,updated_at) VALUES(?,?,?,'creating',?,?,?,?,?)`,
			p.ID, p.Browser, sourceHash, p.Remember, p.Expires, p.PollAfter, utcTimestamp(now), utcTimestamp(now))
		return err
	})
	if err != nil {
		plexLoginError(w, err)
		return
	}
	committed := false
	defer func() {
		if !committed {
			cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = a.store.write(cleanup, func(tx *sql.Tx) error {
				_, err := tx.ExecContext(cleanup, "UPDATE plex_login_attempts SET status='failed',secret=NULL WHERE id=? AND status='creating'", p.ID)
				return err
			})
		}
	}()
	pin, err := device.BeginPIN(ctx)
	if err != nil {
		plexLoginError(w, err)
		return
	}
	p.Expires = utcTimestamp(pin.Expires)
	secret := plexStoredCredential{ClientID: device.ClientID, KeyID: device.KeyID, PrivateKey: []byte(device.PrivateKey), PINID: pin.ID, PINCode: pin.Code, Expires: pin.Expires}
	encoded, err := a.store.sealPlexCredential(ctx, plexLoginPurpose(p), secret)
	if err != nil {
		plexLoginError(w, err)
		return
	}
	err = a.store.write(ctx, func(tx *sql.Tx) error {
		if err := plexLoginEnabled(ctx, tx); err != nil {
			return err
		}
		updated, err := tx.ExecContext(ctx, "UPDATE plex_login_attempts SET status='pending',secret=?,expires_at=?,revision=revision+1,updated_at=? WHERE id=? AND status='creating' AND expires_at>?", encoded, p.Expires, utcTimestamp(time.Now()), p.ID, utcTimestamp(time.Now()))
		if err != nil {
			return err
		}
		if count, _ := updated.RowsAffected(); count != 1 {
			return ErrConflict
		}
		return nil
	})
	if err != nil {
		plexLoginError(w, err)
		return
	}
	committed = true
	a.setPlexLoginCookie(w, r, p.ID, browser, int(time.Until(pin.Expires).Seconds()))
	respond(w, 201, map[string]any{"id": p.ID, "status": "pending", "expires_at": p.Expires, "authorization_url": pin.AuthorizationURL})
}

// pollPlexLogin checks the authorization once. When Plex has verified the
// account, the attempt is consumed and, if that account is linked to an active
// MUM account, a session is issued exactly as a password sign-in issues one.
func (a *App) pollPlexLogin(w http.ResponseWriter, r *http.Request) {
	var input struct{}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	id := r.PathValue("attempt")
	cookie, err := r.Cookie(plexLoginCookieName(id))
	if !validProvisionedID(id) || err != nil || len(cookie.Value) != 43 {
		plexLoginError(w, ErrForbidden)
		return
	}
	ctx, done, ok := a.startReviewOperation(w, r)
	if !ok {
		return
	}
	defer done()
	var p plexLoginAttempt
	lease := randomToken()
	err = a.store.write(ctx, func(tx *sql.Tx) error {
		if err := plexLoginEnabled(ctx, tx); err != nil {
			return err
		}
		var err error
		if p, err = scanPlexLogin(tx.QueryRowContext(ctx, plexLoginSelect, id)); err != nil {
			return err
		}
		if !plexLoginBound(p, cookie.Value) {
			return ErrForbidden
		}
		if p.Status != "pending" {
			return ErrConflict
		}
		now := time.Now()
		if p.PollAfter > utcTimestamp(now) {
			return errPlexRateLimit
		}
		result, err := tx.ExecContext(ctx, `UPDATE plex_login_attempts SET operation_token=?,operation_expires_at=?,poll_after=?,revision=revision+1,updated_at=? WHERE id=? AND revision=? AND (operation_token IS NULL OR operation_expires_at<?)`,
			lease, utcTimestamp(now.Add(30*time.Second)), utcTimestamp(now.Add(2*time.Second)), utcTimestamp(now), p.ID, p.Revision, utcTimestamp(now))
		if err != nil {
			return err
		}
		if count, _ := result.RowsAffected(); count != 1 {
			return ErrConflict
		}
		p.Revision++
		return nil
	})
	if err != nil {
		plexLoginError(w, err)
		return
	}
	release := func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = a.store.write(cleanup, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(cleanup, "UPDATE plex_login_attempts SET operation_token=NULL,operation_expires_at=NULL WHERE id=? AND operation_token=?", id, lease)
			return err
		})
	}
	secret, err := a.store.openPlexCredential(ctx, plexLoginPurpose(p), p.Secret)
	if err != nil {
		release()
		plexLoginError(w, err)
		return
	}
	device, err := plex.NewDevice(a.ProviderHTTP)
	if err != nil {
		release()
		plexLoginError(w, err)
		return
	}
	device.ClientID, device.KeyID, device.PrivateKey = secret.ClientID, secret.KeyID, ed25519.PrivateKey(secret.PrivateKey)
	result, err := device.PollPIN(ctx, plex.PIN{ID: secret.PINID, Code: secret.PINCode, Expires: secret.Expires, ClientID: secret.ClientID})
	if err != nil || !result.Pending && result.Account == nil {
		release()
		plexLoginError(w, errors.Join(errPlexAuthentication, err))
		return
	}
	if result.Pending {
		release()
		respond(w, 200, map[string]any{"id": id, "status": "pending", "expires_at": p.Expires})
		return
	}
	// A first sign-in through synced shares no MUM account owns creates an
	// account, so those shares need the account's access confirmed, as linking
	// does. Asking Plex happens here, before the transaction.
	var members []plexMemberServer
	missing := errPlexLoginNotOnServer
	if needs, err := plexSignInNeedsMembership(ctx, a.store.reader, result.Account.ID); err != nil {
		release()
		plexLoginError(w, err)
		return
	} else if needs {
		var err error
		if members, err = a.plexMembership(ctx, result.Account.ID); err != nil && !errors.Is(err, errPlexNotMember) {
			missing = err
		}
	}
	// Plex verified the account: the attempt is consumed either way, and its
	// device secret is discarded.
	var owner string
	var origin sessionOrigin
	var refused error
	err = a.store.write(ctx, func(tx *sql.Tx) error {
		if err := plexLoginEnabled(ctx, tx); err != nil {
			return err
		}
		confirmed, err := plexMembersCurrent(ctx, tx, members)
		if err != nil {
			return err
		}
		if err := savePlexVerifiedMembers(ctx, tx, members, confirmed); err != nil {
			return err
		}
		var service string
		owner, service, refused = resolvePlexShares(ctx, tx, result.Account.ID, confirmed, missing)
		origin = sessionOrigin{Kind: "service", Service: service}
		next, action := "consumed", "auth.login.plex"
		if refused != nil {
			next, action, owner = "failed", "auth.login.plex.refused", ""
			if errors.Is(refused, errPlexLoginUnlinked) {
				action = "auth.login.plex.unlinked"
			}
		}
		updated, err := tx.ExecContext(ctx, `UPDATE plex_login_attempts SET status=?,secret=NULL,operation_token=NULL,operation_expires_at=NULL,revision=revision+1,updated_at=? WHERE id=? AND browser_hash=? AND revision=? AND status='pending' AND operation_token=? AND operation_expires_at>? AND expires_at>?`,
			next, utcTimestamp(time.Now()), id, tokenHash(cookie.Value), p.Revision, lease, utcTimestamp(time.Now()), utcTimestamp(time.Now()))
		if err != nil {
			return err
		}
		if count, _ := updated.RowsAffected(); count != 1 {
			return ErrConflict
		}
		return auditAction(ctx, tx, owner, action)
	})
	if err != nil {
		release()
		plexLoginError(w, err)
		return
	}
	a.setPlexLoginCookie(w, r, id, "", -1)
	if refused != nil {
		plexLoginError(w, refused)
		return
	}
	// Plex has proved the account, which stands in for the password proof. The
	// switches and the administrator rule are checked again; every session
	// rechecks that the account is active and unexpired.
	var tokens sessionTokens
	var principal Principal
	err = a.store.write(ctx, func(tx *sql.Tx) error {
		var err error
		if principal, err = loadPrincipal(ctx, tx, owner); err != nil {
			return err
		}
		if err := serviceSignInPermitted(ctx, tx, principal); err != nil {
			return err
		}
		tokens, err = insertSession(ctx, tx, owner, origin, p.Remember)
		return err
	})
	if errors.Is(err, errServiceLoginDisabled) {
		err = errPlexLoginDisabled
	}
	if errors.Is(err, errServiceAdminPassword) || errors.Is(err, errPlexLoginDisabled) {
		plexLoginError(w, err)
		return
	}
	if err != nil {
		fail(w, 401, "INVALID_CREDENTIALS", "Account is unavailable")
		return
	}
	a.setRefreshCookie(w, r, tokens)
	respond(w, 200, map[string]any{"id": id, "status": "signed_in", "access_token": tokens.Access, "user": principal})
}

// resolvePlexShares finds the active accounts of a verified Plex account on
// enabled Plex servers (its shares, and the server owner record whose
// plex.tv ID it is) and returns the MUM account they belong to. Accounts
// owned by different MUM accounts are refused; unowned shares join the
// account, since the verified Plex account proves them all. With no owned
// account, one is created only from a share on a server in confirmed, the
// servers that confirmed the account's access, and never from the server
// owner record; otherwise the sign-in is refused with missing.
func resolvePlexShares(ctx context.Context, tx *sql.Tx, account string, confirmed map[int64]bool, missing error) (user, service string, err error) {
	if account == "" || account == plexOwnerAccountID {
		return "", "", errPlexLoginNotOnServer
	}
	rows, err := tx.QueryContext(ctx, `SELECT sa.uuid,sa.server_id,coalesce((SELECT l.user_uuid FROM service_links l WHERE l.service_uuid=sa.uuid AND l.link_kind='owner'),''),sa.external_user_id=?
	 FROM service_accounts sa JOIN media_servers m ON m.id=sa.server_id JOIN provider_settings p ON p.provider_id=m.service_type
	 WHERE m.service_type='plex' AND m.is_active=1 AND m.sign_in_waiting=0 AND p.enabled=1 AND ((sa.is_active=1 AND sa.removed_at IS NULL) OR EXISTS(SELECT 1 FROM service_links l WHERE l.service_uuid=sa.uuid AND l.link_kind='owner'))
	 AND ((sa.external_user_id<>? AND sa.external_user_id=?) OR (sa.external_user_id=? AND sa.external_account_id=?))
	 ORDER BY sa.server_id,sa.uuid`, plexOwnerAccountID, plexOwnerAccountID, account, plexOwnerAccountID, account)
	if err != nil {
		return "", "", err
	}
	type share struct {
		service, owner string
		server         int64
		serverOwner    bool
	}
	var shares []share
	for rows.Next() {
		var s share
		if err := rows.Scan(&s.service, &s.server, &s.owner, &s.serverOwner); err != nil {
			rows.Close()
			return "", "", err
		}
		shares = append(shares, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return "", "", err
	}
	if len(shares) == 0 {
		return "", "", errPlexLoginNotOnServer
	}
	for _, s := range shares {
		if s.owner == "" {
			continue
		}
		if user != "" && user != s.owner {
			return "", "", errServiceAccountClaimed
		}
		user, service = s.owner, s.service
	}
	if user == "" {
		// The server owner record is linked only by proving it on the account
		// page; it never creates an account.
		shares = slices.DeleteFunc(shares, func(s share) bool { return s.serverOwner })
		if len(shares) == 0 {
			return "", "", errPlexLoginUnlinked
		}
		first := slices.IndexFunc(shares, func(s share) bool { return confirmed[s.server] })
		if first < 0 {
			return "", "", missing
		}
		if user, service, err = resolveServiceAccount(ctx, tx, shares[first].server, account, true); err != nil {
			return "", "", err
		}
	}
	now := utcTimestamp(time.Now())
	for _, s := range shares {
		if s.owner != "" || s.service == service || !confirmed[s.server] {
			continue
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'owner',?)", user, s.service, now); err != nil {
			return "", "", err
		}
	}
	return user, service, nil
}
