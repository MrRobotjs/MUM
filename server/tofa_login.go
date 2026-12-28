package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"app/server/providers/tofa"
)

type tofaLoginAttempt struct {
	browser, code      string
	owner              string
	remember, busy     bool
	expires, pollAfter time.Time
	interval           time.Duration
	timer              *time.Timer
	session            string
	finished           bool
}

type tofaLoginAttempts struct {
	mu    sync.Mutex
	items map[string]*tofaLoginAttempt
}

func (q *tofaLoginAttempts) add(id string, attempt tofaLoginAttempt, now time.Time) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.items == nil {
		q.items = map[string]*tofaLoginAttempt{}
	}
	for key, v := range q.items {
		if !v.busy && !v.expires.After(now) {
			delete(q.items, key)
		}
	}
	if len(q.items) >= 100 {
		return errServiceLoginBusy
	}
	q.items[id] = &attempt
	attempt.timer = time.AfterFunc(time.Until(attempt.expires), func() { q.remove(id) })
	return nil
}
func (q *tofaLoginAttempts) claim(id, browser string, now time.Time) (tofaLoginAttempt, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	a := q.items[id]
	if a == nil || len(browser) != 43 || tokenHash(browser) != a.browser || !a.expires.After(now) {
		return tofaLoginAttempt{}, ErrForbidden
	}
	if a.busy || a.finished {
		return tofaLoginAttempt{}, ErrConflict
	}
	if a.pollAfter.After(now) {
		return tofaLoginAttempt{}, errQuickConnectWait
	}
	a.busy = true
	a.pollAfter = now.Add(a.interval)
	return *a, nil
}
func (q *tofaLoginAttempts) release(id string, slower bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if a := q.items[id]; a != nil {
		if slower {
			a.interval += 5 * time.Second
			a.pollAfter = time.Now().Add(a.interval)
		}
		a.busy = false
	}
}
func (q *tofaLoginAttempts) remove(id string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if a := q.items[id]; a != nil && a.timer != nil {
		a.timer.Stop()
	}
	delete(q.items, id)
}
func (q *tofaLoginAttempts) cancel(id, browser string, revoke func(string) error) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	a := q.items[id]
	if a == nil || len(browser) != 43 || tokenHash(browser) != a.browser {
		return ErrForbidden
	}
	if a.session != "" {
		if err := revoke(a.session); err != nil {
			return err
		}
	}
	if a.timer != nil {
		a.timer.Stop()
	}
	delete(q.items, id)
	return nil
}
func (q *tofaLoginAttempts) finish(id, browser string, commit func() (string, error)) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	a := q.items[id]
	if a == nil || !a.busy || len(browser) != 43 || tokenHash(browser) != a.browser || !a.expires.After(time.Now()) {
		return ErrForbidden
	}
	session, err := commit()
	if err == nil {
		a.session = session
		a.code = ""
		a.finished = true
		a.busy = false
	}
	return err
}
func tofaLoginCookieName(id string) string { return "mum_tofa_login_" + id }
func tofaLoginError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errQuickConnectWait):
		w.Header().Set("Retry-After", "5")
		fail(w, 429, "TOFA_SIGN_IN_WAIT", "Wait before checking Tofa sign-in again.")
	case errors.Is(err, ErrForbidden):
		fail(w, 403, "TOFA_SIGN_IN_EXPIRED", "This Tofa sign-in has expired or belongs to another browser. Start again.")
	case errors.Is(err, ErrConflict):
		fail(w, 409, "TOFA_SIGN_IN_CONFLICT", "Tofa sign-in could not be completed. Start again or contact your administrator.")
	default:
		serviceLoginError(w, err)
	}
}
func (a *App) setTofaLoginCookie(w http.ResponseWriter, r *http.Request, id, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: tofaLoginCookieName(id), Value: value, Path: "/api/auth/tofa/" + id, HttpOnly: true, Secure: a.secureCookie(r), SameSite: http.SameSiteStrictMode, MaxAge: maxAge})
}

func (a *App) cancelTofaLogin(w http.ResponseWriter, r *http.Request) {
	var input struct{}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	id := r.PathValue("attempt")
	cookie, err := r.Cookie(tofaLoginCookieName(id))
	if !validProvisionedID(id) || err != nil {
		tofaLoginError(w, ErrForbidden)
		return
	}
	if err := a.tofaLogin.cancel(id, cookie.Value, func(session string) error {
		return a.store.write(r.Context(), func(tx *sql.Tx) error {
			_, err := tx.ExecContext(r.Context(), "DELETE FROM app_sessions WHERE id=?", session)
			return err
		})
	}); err != nil {
		tofaLoginError(w, err)
		return
	}
	a.setTofaLoginCookie(w, r, id, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) startTofaLogin(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Remember bool `json:"remember"`
		Link     bool `json:"link"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	ctx, done, ok := a.startSignInOperation(w, r)
	if !ok {
		return
	}
	defer done()
	owner := ""
	if input.Link {
		p, ok := a.principal(w, r)
		if !ok {
			return
		}
		owner = p.UUID
	}
	var server int64
	if err := a.store.reader.QueryRowContext(ctx, `SELECT s.id FROM media_servers s JOIN provider_settings p ON p.provider_id=s.service_type WHERE s.service_type='tofa' AND s.is_active=1 AND s.sign_in_waiting=0 AND p.enabled=1 ORDER BY s.id LIMIT 1`).Scan(&server); err != nil {
		serviceLoginError(w, errServiceLoginServer)
		return
	}
	err := a.store.write(ctx, func(tx *sql.Tx) error {
		if input.Link {
			if err := plexSessionOwner(ctx, tx, bearer(r), owner); err != nil {
				return err
			}
			if err := serverAccountAvailable(ctx, tx, server, `('tofa')`); err != nil {
				return err
			}
		} else if err := serverSignInAvailable(ctx, tx, server, `('tofa')`); err != nil {
			return err
		}
		return serviceSignInAdmission(ctx, tx, requestSource(r), server, "tofa-device\x00"+requestSource(r))
	})
	if err != nil {
		serviceLoginError(w, err)
		return
	}
	code, err := tofa.NewCloudClient(a.ProviderHTTP).Begin(ctx)
	if err != nil {
		serviceLoginError(w, err)
		return
	}
	now := time.Now()
	id, browser := newUUID(), randomToken()
	attempt := tofaLoginAttempt{browser: tokenHash(browser), code: code.DeviceCode, owner: owner, remember: input.Remember, expires: now.Add(time.Duration(code.ExpiresIn) * time.Second), pollAfter: now.Add(time.Duration(code.Interval) * time.Second), interval: time.Duration(code.Interval) * time.Second}
	if err := a.tofaLogin.add(id, attempt, now); err != nil {
		serviceLoginError(w, err)
		return
	}
	a.setTofaLoginCookie(w, r, id, browser, int(code.ExpiresIn))
	respond(w, 201, map[string]any{"id": id, "status": "pending", "user_code": code.UserCode, "verification_uri": code.VerificationURI, "expires_at": utcTimestamp(attempt.expires), "interval": code.Interval})
}

type tofaServerSnapshot struct {
	id, revision int64
	cloudID      string
	module       *tofa.Server
}

func (a *App) tofaServerSnapshots(ctx context.Context) ([]tofaServerSnapshot, error) {
	rows, err := a.store.reader.QueryContext(ctx, `SELECT s.id FROM media_servers s JOIN provider_settings p ON p.provider_id=s.service_type WHERE s.service_type='tofa' AND s.is_active=1 AND s.sign_in_waiting=0 AND p.enabled=1 ORDER BY s.id`)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 || len(ids) > 100 {
		return nil, errServiceLoginServer
	}
	result := make([]tofaServerSnapshot, 0, len(ids))
	seen := map[string]bool{}
	for _, id := range ids {
		server, err := a.loadServer(ctx, id)
		if err != nil || !server.EffectiveActive || server.Type != "tofa" {
			return nil, errServiceLoginServer
		}
		connection, err := newServerConnection(ProviderConfig{server.Type, server.URL, server.apiKey}, a.ProviderHTTP)
		if err != nil {
			return nil, err
		}
		module, ok := connection.module().(*tofa.Server)
		if !ok {
			return nil, errServiceLoginServer
		}
		cloudID, err := module.SignInServerID(ctx)
		if err != nil || seen[cloudID] {
			return nil, ErrConflict
		}
		seen[cloudID] = true
		result = append(result, tofaServerSnapshot{id: id, revision: server.ConfigRevision, cloudID: cloudID, module: module})
	}
	return result, nil
}

func (a *App) pollTofaLogin(w http.ResponseWriter, r *http.Request) {
	var input struct{}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	id := r.PathValue("attempt")
	cookie, err := r.Cookie(tofaLoginCookieName(id))
	if !validProvisionedID(id) || err != nil {
		tofaLoginError(w, ErrForbidden)
		return
	}
	ctx, done, ok := a.startSignInOperation(w, r)
	if !ok {
		return
	}
	defer done()
	attempt, err := a.tofaLogin.claim(id, cookie.Value, time.Now())
	if err != nil {
		tofaLoginError(w, err)
		return
	}
	if attempt.owner != "" {
		p, ok := a.principal(w, r)
		if !ok {
			a.tofaLogin.remove(id)
			return
		}
		if p.UUID != attempt.owner {
			a.tofaLogin.remove(id)
			tofaLoginError(w, ErrForbidden)
			return
		}
	} else if !serviceSignInOffered(ctx, a.store.reader) {
		a.tofaLogin.remove(id)
		serviceLoginError(w, errServiceLoginDisabled)
		return
	}
	cloud := tofa.NewCloudClient(a.ProviderHTTP)
	token, state, err := cloud.Poll(ctx, attempt.code)
	if err != nil {
		a.tofaLogin.remove(id)
		serviceLoginError(w, err)
		return
	}
	if state != tofa.CloudPollComplete {
		slower := state == tofa.CloudPollSlowDown
		a.tofaLogin.release(id, slower)
		if slower {
			tofaLoginError(w, errQuickConnectWait)
			return
		}
		respond(w, 200, map[string]any{"id": id, "status": "pending"})
		return
	}
	// The cloud code is single-use. Keep the claimed attempt until the short
	// commit so cancellation and expiry can prevent session issuance.
	completed := false
	defer func() {
		if !completed {
			a.tofaLogin.remove(id)
		}
	}()
	servers, err := cloud.Servers(ctx, token.AccessToken)
	if err != nil {
		serviceLoginError(w, err)
		return
	}
	accessible := map[string]bool{}
	for _, server := range servers {
		accessible[strings.ToLower(server.ID)] = true
	}
	snapshots, err := a.tofaServerSnapshots(ctx)
	if err != nil {
		serviceLoginError(w, err)
		return
	}
	var verified []tofaVerifiedAccount
	verifiedUsers := map[int64]*ProviderUser{}
	verifiedServers := map[int64]ManagedServer{}
	for _, server := range snapshots {
		if !accessible[server.cloudID] {
			continue
		}
		scoped, err := cloud.ServerSession(ctx, token.AccessToken, server.cloudID)
		if err != nil {
			serviceLoginError(w, err)
			return
		}
		user, err := server.module.SignInCurrentUser(ctx, scoped.AccessToken)
		if err != nil {
			serviceLoginError(w, err)
			return
		}
		verified = append(verified, tofaVerifiedAccount{server: server.id, id: user.ID, revision: server.revision})
		if attempt.owner != "" {
			configured, err := a.loadServer(ctx, server.id)
			if err != nil || configured.ConfigRevision != server.revision {
				serviceLoginError(w, ErrConflict)
				return
			}
			found, err := a.findVerifiedServiceUser(ctx, configured, user.ID)
			if err != nil {
				serviceLoginError(w, err)
				return
			}
			verifiedUsers[server.id], verifiedServers[server.id] = found, configured
		}
	}
	var tokens sessionTokens
	var principal Principal
	var sessionID string
	err = a.tofaLogin.finish(id, cookie.Value, func() (string, error) {
		err := a.store.write(ctx, func(tx *sql.Tx) error {
			var count int
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM media_servers s JOIN provider_settings p ON p.provider_id=s.service_type WHERE s.service_type='tofa' AND s.is_active=1 AND s.sign_in_waiting=0 AND p.enabled=1`).Scan(&count); err != nil {
				return err
			}
			if count != len(snapshots) {
				return ErrConflict
			}
			for _, s := range snapshots {
				var revision int64
				if err := tx.QueryRowContext(ctx, `SELECT config_revision FROM media_servers WHERE id=? AND service_type='tofa' AND is_active=1`, s.id).Scan(&revision); err != nil || revision != s.revision {
					return ErrConflict
				}
			}
			if attempt.owner != "" {
				if !attempt.expires.After(time.Now()) {
					return ErrForbidden
				}
				if err := plexSessionOwner(ctx, tx, bearer(r), attempt.owner); err != nil {
					return err
				}
				for _, account := range verified {
					if err := saveVerifiedServiceUser(ctx, tx, verifiedServers[account.server], verifiedUsers[account.server]); err != nil {
						return err
					}
				}
				return claimTofaAccounts(ctx, tx, verified, attempt.owner)
			}
			owner, service, err := resolveTofaAccounts(ctx, tx, verified)
			if err != nil {
				return err
			}
			principal, err = loadPrincipal(ctx, tx, owner)
			if err != nil {
				return err
			}
			if err = serviceSignInPermitted(ctx, tx, principal); err != nil {
				return err
			}
			if !attempt.expires.After(time.Now()) {
				return ErrForbidden
			}
			tokens, err = insertSession(ctx, tx, owner, sessionOrigin{Kind: "service", Service: service}, attempt.remember)
			if err != nil {
				return err
			}
			if err = tx.QueryRowContext(ctx, "SELECT id FROM app_sessions WHERE access_hash=?", tokenHash(tokens.Access)).Scan(&sessionID); err != nil {
				return err
			}
			return auditAction(ctx, tx, owner, "auth.login.tofa")
		})
		return sessionID, err
	})
	if err != nil {
		tofaLoginError(w, err)
		return
	}
	completed = true
	if attempt.owner != "" {
		a.setTofaLoginCookie(w, r, id, "", -1)
		respond(w, 200, map[string]any{"id": id, "status": "linked"})
		return
	}
	a.setRefreshCookie(w, r, tokens)
	respond(w, 200, map[string]any{"id": id, "status": "signed_in", "access_token": tokens.Access, "user": principal})
}
