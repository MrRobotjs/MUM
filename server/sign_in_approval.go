package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/netip"
	"slices"
	"time"
)

// A sign-in that waits for a code can be approved on a phone instead. The
// computer shows a number; the phone has to be signed in to the same account,
// with a session that gave a code itself, and picks that number.

const (
	approvalLifetime = 2 * time.Minute
	// Someone who only knows a password can't fill a phone with questions.
	approvalsAtOnce     = 3
	wrongNumbersAllowed = 3
	approvalWait        = 15 * time.Minute
)

const (
	approvalWaiting  = "waiting"
	approvalOpened   = "opened"
	approvalApproved = "approved"
	approvalStopped  = "stopped"
	approvalExpired  = "expired"
)

var (
	errApprovalsWait        = errors.New("sign-ins can't be approved on a phone for now")
	errApprovalEnded        = errors.New("the sign-in to approve has ended")
	errApprovalOtherAccount = errors.New("the sign-in to approve belongs to another account")
	errApprovalNeedsCode    = errors.New("this session gave no code")
)

func approvalError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errApprovalsWait):
		fail(w, 409, "APPROVALS_WAIT", "Signing in can't be approved on a phone right now. Enter the code instead.")
	case errors.Is(err, errApprovalEnded):
		fail(w, 404, "APPROVAL_ENDED", "This request has run out or was answered already")
	case errors.Is(err, errApprovalOtherAccount):
		fail(w, 403, "APPROVAL_OTHER_ACCOUNT", "This request belongs to another account")
	case errors.Is(err, errApprovalNeedsCode):
		fail(w, 403, "APPROVAL_NEEDS_CODE", "Sign in on this device with a code first")
	default:
		authenticatorError(w, err)
	}
}

func approvalChannel(user string) string { return "sign_ins." + user }

func (a *App) approvalsChanged(user string) {
	a.hub.publish(approvalChannel(user), "SignInApprovalsChanged", map[string]any{})
}

// approvalNumbers draws three different two-digit numbers; the second result
// is the one the computer shows.
func approvalNumbers() ([]int64, int64, error) {
	draw := func(n int64) (int64, error) {
		v, err := rand.Int(rand.Reader, big.NewInt(n))
		if err != nil {
			return 0, err
		}
		return v.Int64(), nil
	}
	var numbers []int64
	for len(numbers) < 3 {
		n, err := draw(90)
		if err != nil {
			return nil, 0, err
		}
		if !slices.Contains(numbers, n+10) {
			numbers = append(numbers, n+10)
		}
	}
	right, err := draw(3)
	if err != nil {
		return nil, 0, err
	}
	return numbers, numbers[right], nil
}

type startedApproval struct {
	ID      string `json:"id"`
	Address string `json:"public_address"`
	Expires string `json:"expires_at"`
}

// startApproval asks the account's phone about a held sign-in. A request that
// still waits is returned again.
func startApproval(ctx context.Context, tx *sql.Tx, token string, now time.Time) (startedApproval, string, error) {
	var v startedApproval
	var user, checkEnds string
	stamp := utcTimestamp(now)
	err := tx.QueryRowContext(ctx, "SELECT user_uuid,expires_at FROM sign_in_code_checks WHERE token_hash=? AND expires_at>?", tokenHash(token), stamp).Scan(&user, &checkEnds)
	if errors.Is(err, sql.ErrNoRows) {
		return v, "", errCodeCheckEnded
	}
	if err != nil {
		return v, "", err
	}
	var state string
	err = tx.QueryRowContext(ctx, "SELECT id,state,expires_at FROM sign_in_approvals WHERE code_check=?", tokenHash(token)).Scan(&v.ID, &state, &v.Expires)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return v, "", err
	case state == approvalStopped:
		return v, "", errCodeCheckEnded
	case state == approvalApproved || v.Expires > stamp:
		return v, "", nil
	}
	var wait string
	var others int
	err = tx.QueryRowContext(ctx, `SELECT coalesce(k.approvals_wait_until,''),(SELECT count(*) FROM sign_in_approvals p JOIN sign_in_code_checks c ON c.token_hash=p.code_check
	 WHERE c.user_uuid=k.user_uuid AND p.state IN ('waiting','opened') AND p.expires_at>?) FROM account_authenticators k WHERE k.user_uuid=?`, stamp, user).Scan(&wait, &others)
	if errors.Is(err, sql.ErrNoRows) {
		return v, "", errCodeCheckEnded
	}
	if err != nil {
		return v, "", err
	}
	if wait > stamp || others >= approvalsAtOnce {
		return v, "", errApprovalsWait
	}
	choices, number, err := approvalNumbers()
	if err != nil {
		return v, "", err
	}
	raw, err := json.Marshal(choices)
	if err != nil {
		return v, "", err
	}
	v.ID, v.Expires = newUUID(), min(utcTimestamp(now.Add(approvalLifetime)), checkEnds)
	device := deviceFrom(ctx)
	_, err = tx.ExecContext(ctx, `INSERT INTO sign_in_approvals(id,code_check,state,number,choices,user_agent,client_ip,created_at,expires_at) VALUES(?,?,'waiting',?,?,nullif(?,''),nullif(?,''),?,?)
	 ON CONFLICT(code_check) DO UPDATE SET id=excluded.id,state=excluded.state,number=excluded.number,choices=excluded.choices,user_agent=excluded.user_agent,client_ip=excluded.client_ip,session_id=NULL,created_at=excluded.created_at,expires_at=excluded.expires_at`,
		v.ID, tokenHash(token), number, string(raw), device.userAgent, device.ip, stamp, v.Expires)
	return v, user, err
}

func codeCheckToken(r *http.Request) (string, error) {
	cookie, err := r.Cookie(codeCheckCookie)
	if err != nil || len(cookie.Value) != 43 {
		return "", errCodeCheckEnded
	}
	return cookie.Value, nil
}

// startSignInApproval is called by the browser whose sign-in waits for a code.
func (a *App) startSignInApproval(w http.ResponseWriter, r *http.Request) {
	var input struct{}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	token, err := codeCheckToken(r)
	if err != nil {
		approvalError(w, err)
		return
	}
	var v startedApproval
	var user string
	err = a.store.write(r.Context(), func(tx *sql.Tx) error {
		var err error
		v, user, err = startApproval(r.Context(), tx, token, time.Now())
		return err
	})
	if err != nil {
		approvalError(w, err)
		return
	}
	if user != "" {
		a.approvalsChanged(user)
	}
	v.Address = a.publicAddress(r.Context())
	respond(w, 200, v)
}

// checkSignInApproval tells the waiting browser how far its request is and,
// once it is approved, signs it in.
func (a *App) checkSignInApproval(w http.ResponseWriter, r *http.Request) {
	var input struct{}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	token, err := codeCheckToken(r)
	if err != nil {
		approvalError(w, err)
		return
	}
	var id, state, expires string
	var number int64
	now := utcTimestamp(time.Now())
	err = a.store.reader.QueryRowContext(r.Context(), `SELECT p.id,p.state,p.number,p.expires_at FROM sign_in_approvals p JOIN sign_in_code_checks c ON c.token_hash=p.code_check
	 WHERE c.token_hash=? AND c.expires_at>?`, tokenHash(token), now).Scan(&id, &state, &number, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		err = errCodeCheckEnded
	}
	if err != nil {
		approvalError(w, err)
		return
	}
	switch state {
	case approvalApproved:
		a.finishApproval(w, r, token, id)
		return
	case approvalStopped:
		if err := a.store.write(r.Context(), func(tx *sql.Tx) error {
			_, err := tx.ExecContext(r.Context(), "DELETE FROM sign_in_code_checks WHERE token_hash=?", tokenHash(token))
			return err
		}); err != nil {
			approvalError(w, err)
			return
		}
		a.setCodeCheckCookie(w, r, "", -1)
	default:
		if expires <= now {
			state = approvalExpired
		}
	}
	answer := map[string]any{"id": id, "status": state, "number": nil, "seconds_left": 0}
	// The number is only shown once a phone asks for it.
	if state == approvalOpened {
		answer["number"] = number
	}
	if state == approvalOpened || state == approvalWaiting {
		if ends, err := time.Parse(time.RFC3339, expires); err == nil {
			answer["seconds_left"] = max(0, int(time.Until(ends).Seconds()))
		}
	}
	respond(w, 200, answer)
}

func (a *App) finishApproval(w http.ResponseWriter, r *http.Request, token, id string) {
	var tokens sessionTokens
	var principal Principal
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		held, err := readCodeCheck(r.Context(), tx, token, time.Now())
		if err != nil {
			return err
		}
		result, err := tx.ExecContext(r.Context(), "DELETE FROM sign_in_approvals WHERE id=? AND code_check=? AND state='approved'", id, tokenHash(token))
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return errCodeCheckEnded
		}
		if tokens, err = finishHeldSignIn(r.Context(), tx, token, held); err != nil {
			return err
		}
		principal, err = loadPrincipal(r.Context(), tx, held.User)
		return err
	})
	if errors.Is(err, ErrForbidden) {
		err = errCodeCheckEnded
	}
	if err != nil {
		approvalError(w, err)
		return
	}
	a.setCodeCheckCookie(w, r, "", -1)
	a.answerSignIn(w, r, tokens, principal, id)
}

// approvingSession is the caller's session, when it may approve sign-ins.
func approvingSession(ctx context.Context, tx *sql.Tx, user, access string) (string, error) {
	if err := accountPreferenceAuthority(ctx, tx, user, access); err != nil {
		return "", err
	}
	session, err := currentSessionID(ctx, tx, access)
	if err != nil {
		return "", err
	}
	var passed bool
	err = tx.QueryRowContext(ctx, "SELECT passed_code AND EXISTS(SELECT 1 FROM account_authenticators WHERE user_uuid=?) FROM app_sessions WHERE id=?", user, session).Scan(&passed)
	if err == nil && !passed {
		err = errApprovalNeedsCode
	}
	return session, err
}

type waitingSignIn struct {
	ID      string `json:"id"`
	Created string `json:"created_at"`
	Expires string `json:"expires_at"`
}

// waitingSignIns lists the caller's own sign-ins this device can approve.
func (a *App) waitingSignIns(w http.ResponseWriter, r *http.Request) {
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
	list := []waitingSignIn{}
	_, err = approvingSession(r.Context(), tx, p.UUID, bearer(r))
	if errors.Is(err, errApprovalNeedsCode) {
		respond(w, 200, map[string]any{"sign_ins": list})
		return
	}
	if err != nil {
		approvalError(w, err)
		return
	}
	rows, err := tx.QueryContext(r.Context(), `SELECT p.id,p.created_at,p.expires_at FROM sign_in_approvals p JOIN sign_in_code_checks c ON c.token_hash=p.code_check
	 WHERE c.user_uuid=? AND p.state IN ('waiting','opened') AND p.expires_at>? ORDER BY p.created_at DESC,p.id`, p.UUID, utcTimestamp(time.Now()))
	if err != nil {
		domainError(w, err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var v waitingSignIn
		if err := rows.Scan(&v.ID, &v.Created, &v.Expires); err != nil {
			domainError(w, err)
			return
		}
		list = append(list, v)
	}
	if err := rows.Err(); err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"sign_ins": list})
}

// phoneApproval is a request as the phone's account sees it.
type phoneApproval struct {
	State, Choices, Agent, IP, Session, Created, Expires string
	Number                                               int64
}

func readPhoneApproval(ctx context.Context, tx *sql.Tx, id, user string) (phoneApproval, error) {
	var v phoneApproval
	var owner string
	err := tx.QueryRowContext(ctx, `SELECT c.user_uuid,p.state,p.number,p.choices,coalesce(p.user_agent,''),coalesce(p.client_ip,''),coalesce(p.session_id,''),p.created_at,p.expires_at
	 FROM sign_in_approvals p JOIN sign_in_code_checks c ON c.token_hash=p.code_check WHERE p.id=?`, id).Scan(&owner, &v.State, &v.Number, &v.Choices, &v.Agent, &v.IP, &v.Session, &v.Created, &v.Expires)
	if errors.Is(err, sql.ErrNoRows) {
		return v, errApprovalEnded
	}
	if err == nil && owner != user {
		err = errApprovalOtherAccount
	}
	return v, err
}

func (v phoneApproval) open(now time.Time) bool {
	return (v.State == approvalWaiting || v.State == approvalOpened) && v.Expires > utcTimestamp(now)
}

// samePublicNetwork reports whether two visitors share an internet address. A
// private address says nothing: behind a proxy or Docker everyone has the same.
func samePublicNetwork(a, b string) bool {
	address, err := netip.ParseAddr(a)
	return err == nil && a == b && address.IsGlobalUnicast() && !address.Unmap().IsPrivate()
}

// openSignInApproval shows a waiting sign-in on the phone and lets the
// computer show its number.
func (a *App) openSignInApproval(w http.ResponseWriter, r *http.Request) {
	p, ok := a.principal(w, r)
	if !ok {
		return
	}
	var input struct{}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	var v phoneApproval
	id := r.PathValue("sign_in")
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		var err error
		if err = accountPreferenceAuthority(r.Context(), tx, p.UUID, bearer(r)); err != nil {
			return err
		}
		if v, err = readPhoneApproval(r.Context(), tx, id, p.UUID); err != nil {
			return err
		}
		if !v.open(time.Now()) {
			return errApprovalEnded
		}
		session, err := approvingSession(r.Context(), tx, p.UUID, bearer(r))
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(r.Context(), "UPDATE sign_in_approvals SET state='opened',session_id=? WHERE id=?", session, id)
		return err
	})
	if err != nil {
		approvalError(w, err)
		return
	}
	optional := func(text string) any {
		if text == "" {
			return nil
		}
		return text
	}
	respond(w, 200, map[string]any{"id": id, "user_agent": optional(v.Agent), "ip_address": optional(v.IP), "same_network": samePublicNetwork(v.IP, deviceFrom(r.Context()).ip),
		"created_at": v.Created, "expires_at": v.Expires, "numbers": json.RawMessage(v.Choices)})
}

// approveSignIn approves a sign-in with the number its computer shows. A wrong
// one stops it.
func (a *App) approveSignIn(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Number int64 `json:"number"`
	}
	a.answerApproval(w, r, &input, func(ctx context.Context, tx *sql.Tx, user, session, id string, v phoneApproval) (string, error) {
		if !v.open(time.Now()) || v.State != approvalOpened || v.Session != session {
			return "", errApprovalEnded
		}
		if input.Number == v.Number {
			if _, err := tx.ExecContext(ctx, "UPDATE account_authenticators SET wrong_numbers=0 WHERE user_uuid=?", user); err != nil {
				return "", err
			}
			return approvalApproved, auditAction(ctx, tx, user, "account.sign_in.approve")
		}
		_, err := tx.ExecContext(ctx, `UPDATE account_authenticators SET approvals_wait_until=CASE WHEN wrong_numbers+1>=?1 THEN ?2 ELSE approvals_wait_until END,
		 wrong_numbers=CASE WHEN wrong_numbers+1>=?1 THEN 0 ELSE wrong_numbers+1 END WHERE user_uuid=?3`, wrongNumbersAllowed, utcTimestamp(time.Now().Add(approvalWait)), user)
		if err != nil {
			return "", err
		}
		return approvalStopped, auditAction(ctx, tx, user, "account.sign_in.stop")
	})
}

// stopSignIn is Not me: it ends the sign-in, and for a while none can be
// approved on a phone.
func (a *App) stopSignIn(w http.ResponseWriter, r *http.Request) {
	var input struct{}
	a.answerApproval(w, r, &input, func(ctx context.Context, tx *sql.Tx, user, _, _ string, v phoneApproval) (string, error) {
		if v.State == approvalApproved {
			return "", errApprovalEnded
		}
		if _, err := tx.ExecContext(ctx, "UPDATE account_authenticators SET approvals_wait_until=?,wrong_numbers=0 WHERE user_uuid=?", utcTimestamp(time.Now().Add(approvalWait)), user); err != nil {
			return "", err
		}
		return approvalStopped, auditAction(ctx, tx, user, "account.sign_in.stop")
	})
}

func (a *App) answerApproval(w http.ResponseWriter, r *http.Request, input any, decide func(ctx context.Context, tx *sql.Tx, user, session, id string, v phoneApproval) (string, error)) {
	p, ok := a.principal(w, r)
	if !ok || !decodeStrictBody(w, r, input) {
		return
	}
	var state string
	id := r.PathValue("sign_in")
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		session, err := approvingSession(r.Context(), tx, p.UUID, bearer(r))
		if err != nil {
			return err
		}
		v, err := readPhoneApproval(r.Context(), tx, id, p.UUID)
		if err != nil {
			return err
		}
		if state, err = decide(r.Context(), tx, p.UUID, session, id, v); err != nil {
			return err
		}
		_, err = tx.ExecContext(r.Context(), "UPDATE sign_in_approvals SET state=? WHERE id=?", state, id)
		return err
	})
	if err != nil {
		approvalError(w, err)
		return
	}
	a.approvalsChanged(p.UUID)
	respond(w, 200, map[string]any{"id": id, "status": state})
}
