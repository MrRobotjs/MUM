package main

import (
	"app/server/providers/plex"
	"context"
	"crypto/ed25519"
	"database/sql"
	"errors"
	"net/http"
	"time"
)

var errPlexRateLimit = errors.New("Plex authorization admission limit")

type plexAuthorization struct {
	ID, Owner, Browser, Status, Expires, PollAfter, AccountID, Username, Operation string
	Revision                                                                       int64
	Secret                                                                         []byte
}

const plexAuthorizationSelect = `SELECT id,owner_uuid,browser_hash,status,expires_at,poll_after,coalesce(account_id,''),coalesce(username,''),coalesce(operation_token,''),revision,secret FROM plex_authorizations WHERE id=? AND owner_uuid=?`

func scanPlexAuthorization(row *sql.Row) (plexAuthorization, error) {
	var value plexAuthorization
	err := row.Scan(&value.ID, &value.Owner, &value.Browser, &value.Status, &value.Expires, &value.PollAfter, &value.AccountID, &value.Username, &value.Operation, &value.Revision, &value.Secret)
	if err == sql.ErrNoRows {
		err = ErrForbidden
	}
	return value, err
}
func plexAuthorizationPurpose(row plexAuthorization) string {
	return "authorization:" + row.ID + ":" + row.Owner + ":" + row.Browser
}
func plexCookieName(id string) string { return "mum_plex_" + id }
func (a *App) plexCookie(w http.ResponseWriter, r *http.Request, id, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: plexCookieName(id), Value: value, Path: "/api/plex/authorizations/" + id, HttpOnly: true, Secure: a.secureCookie(r), SameSite: http.SameSiteStrictMode, MaxAge: maxAge})
}
func plexSessionOwner(ctx context.Context, tx *sql.Tx, access, owner string) error {
	now := utcTimestamp(time.Now())
	var current string
	var origin sessionOrigin
	if len(access) != 43 {
		return ErrForbidden
	}
	err := tx.QueryRowContext(ctx, `SELECT s.user_uuid,`+sessionOriginColumns+` FROM app_sessions s JOIN session_access_tokens t ON t.session_id=s.id WHERE t.token_hash=? AND t.expires_at>? AND s.refresh_expires_at>?`, tokenHash(access), now, now).Scan(&current, &origin.Kind, &origin.Service, &origin.Discord)
	if err != nil || current != owner {
		return ErrForbidden
	}
	p, err := loadPrincipal(ctx, tx, owner)
	if err != nil {
		return err
	}
	return sessionOriginAllowed(ctx, tx, p, origin)
}

func plexProviderEnabled(ctx context.Context, tx *sql.Tx) error {
	var enabled bool
	if err := tx.QueryRowContext(ctx, "SELECT enabled FROM provider_settings WHERE provider_id='plex'").Scan(&enabled); err != nil {
		return err
	}
	if !enabled {
		return ErrConflict
	}
	return nil
}
func plexAuthorizationBound(row plexAuthorization, browser string) bool {
	return len(browser) == 43 && tokenHash(browser) == row.Browser && row.Expires > utcTimestamp(time.Now())
}
func plexAuthorizationView(row plexAuthorization) map[string]any {
	result := map[string]any{"id": row.ID, "status": row.Status, "expires_at": row.Expires, "revision": row.Revision}
	if row.Status == "verified" {
		result["account"] = map[string]string{"id": row.AccountID, "username": row.Username}
	}
	return result
}
func plexAuthorizationError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errPlexRateLimit):
		w.Header().Set("Retry-After", "2")
		fail(w, 429, "PLEX_AUTHORIZATION_LIMIT", "Wait before starting or polling Plex authorization")
	case errors.Is(err, errPlexNotMember):
		fail(w, 403, "PLEX_NOT_A_MEMBER", "This Plex account doesn't have access to any of this MUM's Plex servers. Accept the server's Plex invitation first, or sign in to Plex with the account that has access.")
	case errors.Is(err, errPlexMembershipUnknown):
		w.Header().Set("Retry-After", "30")
		fail(w, 503, "PLEX_MEMBERSHIP_UNKNOWN", "MUM couldn't check this Plex account's access with Plex. Try again in a moment.")
	case errors.Is(err, errPlexLoginNotOnServer):
		fail(w, 403, "PLEX_ACCOUNT_NOT_ON_SERVER", "This Plex account isn't on any of this site's Plex servers, so it can't be linked.")
	case errors.Is(err, errServiceAccountClaimed), errors.Is(err, errServiceLoginDisabled), errors.Is(err, errServiceAdminPassword):
		serviceLoginError(w, err)
	case errors.Is(err, ErrForbidden), errors.Is(err, ErrConflict):
		domainError(w, err)
	default:
		fail(w, 502, "PLEX_AUTHORIZATION_UNAVAILABLE", "Plex authorization could not be completed. Try again.")
	}
}
func (a *App) startPlexAuthorization(w http.ResponseWriter, r *http.Request) {
	owner, ok := a.principal(w, r)
	if !ok {
		return
	}
	var input struct{}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	ctx, done, ok := a.startReviewOperation(w, r)
	if !ok {
		return
	}
	defer done()
	device, err := plex.NewDevice(a.ProviderHTTP)
	if err != nil {
		plexAuthorizationError(w, err)
		return
	}
	// Establish/validate the key before inserting a durable row referencing it.
	if _, err = a.store.plexAEAD(ctx, true); err != nil {
		plexAuthorizationError(w, err)
		return
	}
	now := time.Now()
	browser := randomToken()
	row := plexAuthorization{ID: newUUID(), Owner: owner.UUID, Browser: tokenHash(browser), Status: "creating", Expires: utcTimestamp(now.Add(15 * time.Minute)), PollAfter: utcTimestamp(now), Revision: 1}
	err = a.store.write(ctx, func(tx *sql.Tx) error {
		if err := plexSessionOwner(ctx, tx, bearer(r), owner.UUID); err != nil {
			return err
		}
		if err := plexProviderEnabled(ctx, tx); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM plex_authorizations WHERE expires_at<? AND (operation_token IS NULL OR operation_expires_at<?)", utcTimestamp(now.Add(-24*time.Hour)), utcTimestamp(now)); err != nil {
			return err
		}
		var ownActive, active, total, recent, globalRecent int
		if err := tx.QueryRowContext(ctx, `SELECT count(CASE WHEN owner_uuid=? AND status IN ('creating','pending','verified') AND expires_at>? THEN 1 END),count(CASE WHEN status IN ('creating','pending','verified') AND expires_at>? THEN 1 END),count(*),count(CASE WHEN owner_uuid=? AND created_at>? THEN 1 END),count(CASE WHEN created_at>? THEN 1 END) FROM plex_authorizations`, owner.UUID, utcTimestamp(now), utcTimestamp(now), owner.UUID, utcTimestamp(now.Add(-time.Minute)), utcTimestamp(now.Add(-time.Minute))).Scan(&ownActive, &active, &total, &recent, &globalRecent); err != nil {
			return err
		}
		if ownActive >= 3 || active >= 100 || total >= 5000 || recent >= 6 || globalRecent >= 60 {
			return errPlexRateLimit
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO plex_authorizations(id,owner_uuid,browser_hash,status,expires_at,poll_after,created_at,updated_at) VALUES(?,?,?,'creating',?,?,?,?)`, row.ID, row.Owner, row.Browser, row.Expires, row.PollAfter, utcTimestamp(now), utcTimestamp(now)); err != nil {
			return err
		}
		return auditAction(ctx, tx, owner.UUID, "plex.authorization.start")
	})
	if err != nil {
		plexAuthorizationError(w, err)
		return
	}
	committed := false
	defer func() {
		if !committed {
			cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = a.store.write(cleanup, func(tx *sql.Tx) error {
				_, err := tx.ExecContext(cleanup, "UPDATE plex_authorizations SET status='failed',secret=NULL,updated_at=? WHERE id=? AND status='creating'", utcTimestamp(time.Now()), row.ID)
				return err
			})
		}
	}()
	pin, err := device.BeginPIN(ctx)
	if err != nil {
		plexAuthorizationError(w, err)
		return
	}
	secret := plexStoredCredential{ClientID: device.ClientID, KeyID: device.KeyID, PrivateKey: []byte(device.PrivateKey), PINID: pin.ID, PINCode: pin.Code, Expires: pin.Expires}
	row.Expires = utcTimestamp(pin.Expires)
	encoded, err := a.store.sealPlexCredential(ctx, plexAuthorizationPurpose(row), secret)
	if err != nil {
		plexAuthorizationError(w, err)
		return
	}
	err = a.store.write(ctx, func(tx *sql.Tx) error {
		if err := plexSessionOwner(ctx, tx, bearer(r), owner.UUID); err != nil {
			return err
		}
		if err := plexProviderEnabled(ctx, tx); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, "UPDATE plex_authorizations SET status='pending',secret=?,expires_at=?,revision=revision+1,updated_at=? WHERE id=? AND owner_uuid=? AND status='creating' AND expires_at>?", encoded, row.Expires, utcTimestamp(time.Now()), row.ID, row.Owner, utcTimestamp(time.Now()))
		if err != nil {
			return err
		}
		count, _ := result.RowsAffected()
		if count != 1 {
			return ErrConflict
		}
		return nil
	})
	if err != nil {
		plexAuthorizationError(w, err)
		return
	}
	committed = true
	row.Status = "pending"
	row.Revision++
	a.plexCookie(w, r, row.ID, browser, int(time.Until(pin.Expires).Seconds()))
	view := plexAuthorizationView(row)
	view["authorization_url"] = pin.AuthorizationURL
	respond(w, 201, view)
}
func (a *App) pollPlexAuthorization(w http.ResponseWriter, r *http.Request) {
	owner, ok := a.principal(w, r)
	if !ok {
		return
	}
	var input struct{}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	id := r.PathValue("authorization")
	if !validProvisionedID(id) {
		domainError(w, ErrForbidden)
		return
	}
	cookie, err := r.Cookie(plexCookieName(id))
	if err != nil || len(cookie.Value) != 43 {
		domainError(w, ErrForbidden)
		return
	}
	ctx, done, ok := a.startReviewOperation(w, r)
	if !ok {
		return
	}
	defer done()
	var row plexAuthorization
	lease := randomToken()
	err = a.store.write(ctx, func(tx *sql.Tx) error {
		if err := plexSessionOwner(ctx, tx, bearer(r), owner.UUID); err != nil {
			return err
		}
		if err := plexProviderEnabled(ctx, tx); err != nil {
			return err
		}
		var err error
		row, err = scanPlexAuthorization(tx.QueryRowContext(ctx, plexAuthorizationSelect, id, owner.UUID))
		if err != nil {
			return err
		}
		if !plexAuthorizationBound(row, cookie.Value) {
			return ErrForbidden
		}
		if row.Status == "verified" {
			return nil
		}
		if row.Status != "pending" {
			return ErrConflict
		}
		now := time.Now()
		if row.PollAfter > utcTimestamp(now) {
			return errPlexRateLimit
		}
		result, err := tx.ExecContext(ctx, `UPDATE plex_authorizations SET operation_token=?,operation_expires_at=?,poll_after=?,revision=revision+1,updated_at=? WHERE id=? AND revision=? AND (operation_token IS NULL OR operation_expires_at<?)`, lease, utcTimestamp(now.Add(30*time.Second)), utcTimestamp(now.Add(2*time.Second)), utcTimestamp(now), row.ID, row.Revision, utcTimestamp(now))
		if err != nil {
			return err
		}
		count, _ := result.RowsAffected()
		if count != 1 {
			return ErrConflict
		}
		row.Revision++
		return nil
	})
	if err != nil {
		plexAuthorizationError(w, err)
		return
	}
	if row.Status == "verified" {
		respond(w, 200, plexAuthorizationView(row))
		return
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = a.store.write(cleanup, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(cleanup, "UPDATE plex_authorizations SET operation_token=NULL,operation_expires_at=NULL WHERE id=? AND operation_token=?", id, lease)
			return err
		})
	}()
	secret, err := a.store.openPlexCredential(ctx, plexAuthorizationPurpose(row), row.Secret)
	if err != nil {
		plexAuthorizationError(w, err)
		return
	}
	device, err := plex.NewDevice(a.ProviderHTTP)
	if err != nil {
		plexAuthorizationError(w, err)
		return
	}
	device.ClientID = secret.ClientID
	device.KeyID = secret.KeyID
	device.PrivateKey = ed25519.PrivateKey(secret.PrivateKey)
	result, err := device.PollPIN(ctx, plex.PIN{ID: secret.PINID, Code: secret.PINCode, Expires: secret.Expires, ClientID: secret.ClientID})
	if err != nil {
		plexAuthorizationError(w, err)
		return
	}
	encoded := row.Secret
	if !result.Pending {
		if result.Account == nil {
			plexAuthorizationError(w, errPlexAuthentication)
			return
		}
		secret.Token = result.AuthToken
		secret.AccountID = result.Account.ID
		// PIN proof is no longer reusable as a new cloud assertion after verification.
		secret.PINCode = ""
		secret.PINID = 0
		encoded, err = a.store.sealPlexCredential(ctx, plexAuthorizationPurpose(row), secret)
		if err != nil {
			plexAuthorizationError(w, err)
			return
		}
	}
	err = a.store.write(ctx, func(tx *sql.Tx) error {
		if err := plexSessionOwner(ctx, tx, bearer(r), owner.UUID); err != nil {
			return err
		}
		if err := plexProviderEnabled(ctx, tx); err != nil {
			return err
		}
		next := "pending"
		accountID, username := "", ""
		if !result.Pending {
			next = "verified"
			accountID = result.Account.ID
			username = result.Account.Username
		}
		updated, err := tx.ExecContext(ctx, `UPDATE plex_authorizations SET status=?,secret=?,account_id=?,username=?,operation_token=NULL,operation_expires_at=NULL,revision=revision+1,updated_at=? WHERE id=? AND owner_uuid=? AND browser_hash=? AND revision=? AND status='pending' AND operation_token=? AND operation_expires_at>? AND expires_at>?`, next, encoded, accountID, username, utcTimestamp(time.Now()), id, owner.UUID, tokenHash(cookie.Value), row.Revision, lease, utcTimestamp(time.Now()), utcTimestamp(time.Now()))
		if err != nil {
			return err
		}
		count, _ := updated.RowsAffected()
		if count != 1 {
			return ErrConflict
		}
		row.Status = next
		row.AccountID = accountID
		row.Username = username
		row.Revision++
		if !result.Pending {
			return auditAction(ctx, tx, owner.UUID, "plex.authorization.verified")
		}
		return nil
	})
	if err != nil {
		plexAuthorizationError(w, err)
		return
	}
	respond(w, 200, plexAuthorizationView(row))
}
func (a *App) confirmPlexAuthorization(w http.ResponseWriter, r *http.Request) {
	owner, ok := a.principal(w, r)
	if !ok {
		return
	}
	var input struct {
		ExpectedAccountID string `json:"expected_account_id"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	id := r.PathValue("authorization")
	cookie, err := r.Cookie(plexCookieName(id))
	if !validProvisionedID(id) || err != nil || len(cookie.Value) != 43 {
		domainError(w, ErrForbidden)
		return
	}
	row, err := scanPlexAuthorization(a.store.reader.QueryRowContext(r.Context(), plexAuthorizationSelect, id, owner.UUID))
	if err != nil {
		plexAuthorizationError(w, err)
		return
	}
	if !plexAuthorizationBound(row, cookie.Value) || row.Status != "verified" || row.AccountID != input.ExpectedAccountID {
		domainError(w, ErrConflict)
		return
	}
	secret, err := a.store.openPlexCredential(r.Context(), plexAuthorizationPurpose(row), row.Secret)
	if err != nil {
		plexAuthorizationError(w, err)
		return
	}
	if !secret.Expires.After(time.Now()) || secret.AccountID != row.AccountID || !plex.JWTShape(secret.Token) {
		plexAuthorizationError(w, errPlexAuthentication)
		return
	}
	members, err := a.plexMembership(r.Context(), row.AccountID)
	if err != nil {
		if errors.Is(err, errPlexNotMember) {
			err = errPlexLoginNotOnServer
		}
		plexAuthorizationError(w, err)
		return
	}
	// The proven plex.tv account links its accounts on MUM's Plex servers to
	// the caller, as signing in to another server's account links it.
	var linked int
	err = a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := plexSessionOwner(r.Context(), tx, bearer(r), owner.UUID); err != nil {
			return err
		}
		if err := plexProviderEnabled(r.Context(), tx); err != nil {
			return err
		}
		confirmed, err := plexMembersCurrent(r.Context(), tx, members)
		if err != nil {
			return err
		}
		if err := savePlexVerifiedMembers(r.Context(), tx, members, confirmed); err != nil {
			return err
		}
		result, err := tx.ExecContext(r.Context(), `UPDATE plex_authorizations SET status='consumed',secret=NULL,revision=revision+1,updated_at=? WHERE id=? AND owner_uuid=? AND browser_hash=? AND revision=? AND status='verified' AND expires_at>? AND operation_token IS NULL`, utcTimestamp(time.Now()), id, owner.UUID, row.Browser, row.Revision, utcTimestamp(time.Now()))
		if err != nil {
			return err
		}
		if count, _ := result.RowsAffected(); count != 1 {
			return ErrConflict
		}
		linked, err = claimPlexShares(r.Context(), tx, owner.UUID, row.AccountID, confirmed)
		return err
	})
	if err != nil {
		plexAuthorizationError(w, err)
		return
	}
	a.plexCookie(w, r, id, "", -1)
	respond(w, 200, map[string]any{"account_id": row.AccountID, "username": row.Username, "linked": linked})
}

// claimPlexShares links the plex.tv account's accounts on MUM's Plex servers
// (its shares, and the server owner record whose plex.tv ID it is) to user,
// and returns how many it linked. It refuses when the account is on none of
// them, or when every one belongs to someone else. Servers with an account
// change underway are left alone.
func claimPlexShares(ctx context.Context, tx *sql.Tx, user, account string, confirmed map[int64]bool) (int, error) {
	if account == "" || account == plexOwnerAccountID {
		return 0, errPlexLoginNotOnServer
	}
	rows, err := tx.QueryContext(ctx, `SELECT sa.uuid,sa.server_id,coalesce((SELECT l.user_uuid FROM service_links l WHERE l.service_uuid=sa.uuid AND l.link_kind='owner'),'')
	 FROM service_accounts sa JOIN media_servers m ON m.id=sa.server_id
	 WHERE m.service_type='plex' AND m.is_active=1 AND m.sign_in_waiting=0 AND sa.is_active=1 AND sa.removed_at IS NULL
	 AND ((sa.external_user_id<>? AND sa.external_user_id=?) OR (sa.external_user_id=? AND sa.external_account_id=?)) ORDER BY sa.server_id,sa.uuid`, plexOwnerAccountID, account, plexOwnerAccountID, account)
	if err != nil {
		return 0, err
	}
	type share struct {
		service, owner string
		server         int64
	}
	var shares []share
	for rows.Next() {
		var s share
		if err := rows.Scan(&s.service, &s.server, &s.owner); err != nil {
			rows.Close()
			return 0, err
		}
		shares = append(shares, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(shares) == 0 {
		return 0, errPlexLoginNotOnServer
	}
	for _, s := range shares {
		if confirmed[s.server] && s.owner != "" && s.owner != user {
			return 0, errServiceAccountClaimed
		}
	}
	linked, mine := 0, false
	for _, s := range shares {
		if !confirmed[s.server] {
			continue
		}
		mine = mine || s.owner == user
		if s.owner != "" {
			continue
		}
		if busy, err := editSourceBusy(ctx, tx, s.server, ""); err != nil {
			return 0, err
		} else if busy {
			continue
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_by,created_at) VALUES(?,?,'owner',?,?)", user, s.service, user, utcTimestamp(time.Now())); err != nil {
			return 0, err
		}
		linked++
	}
	if linked == 0 {
		if mine {
			return 0, nil
		}
		if len(confirmed) == 0 {
			return 0, errPlexLoginNotOnServer
		}
		return 0, errServiceAccountClaimed
	}
	return linked, auditAction(ctx, tx, user, "account.link.plex")
}
