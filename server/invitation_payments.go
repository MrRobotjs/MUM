package main

import (
	"context"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"app/server/stripe"
)

// Paying while accepting an invitation. Everything is checked and the place is
// held first, then the person pays at Stripe, and only then are their accounts
// set up. MUM finishes that by itself, so nothing depends on the browser coming
// back. Without a payment the whole attempt is dropped again.

const (
	// How long a place is held before the payment page is open; the page's own
	// time counts after that.
	signUpPayWithin = checkoutOpenFor
	signUpTryAgain  = 5 * time.Minute
	// How long MUM tries to set up what someone paid for before it cancels the
	// subscription.
	signUpGiveUpAfter = 24 * time.Hour
)

var (
	errNoSignUp      = errors.New("the sign-up doesn't exist any more")
	errSignUpSealing = errors.New("the sign-up details can't be sealed")
)

// signUp is one person setting up their accounts with an invitation.
type signUp struct {
	job, user   string
	invite      int64
	input       redemptionInput
	credentials map[int64]redemptionCredentials
	grants      []InvitationGrant
	servers     map[int64]ManagedServer
	// The Plex account they signed in with, and their sealed sign-in.
	plexAccount, plexUsername string
	plexKey                   plexInviteeKey
}

// signUpDetails is what has to be kept, sealed, while someone pays.
type signUpDetails struct {
	Username    string                  `json:"username"`
	Password    string                  `json:"password"`
	Email       string                  `json:"email"`
	Credentials []redemptionCredentials `json:"credentials"`
	PlexAccount string                  `json:"plex_account"`
	PlexName    string                  `json:"plex_name"`
	PlexSealed  []byte                  `json:"plex_sealed"`
	PlexPurpose string                  `json:"plex_purpose"`
}

func signUpLabel(job string) []byte { return []byte("sign-up.v1:" + job) }

// waitForPayment holds a sign-up back until its plan is paid for.
func (u signUp) waitForPayment(ctx context.Context, tx *sql.Tx, aead cipher.AEAD, p plan) error {
	price := p.priceFor(u.input.Every)
	if price == nil {
		return errNoYearlyPrice
	}
	if aead == nil {
		return errSignUpSealing
	}
	plain, err := json.Marshal(signUpDetails{Username: u.input.Username, Password: u.input.Password, Email: u.input.Email, Credentials: u.input.ServerCredentials,
		PlexAccount: u.plexAccount, PlexName: u.plexUsername, PlexSealed: u.plexKey.sealed, PlexPurpose: u.plexKey.purpose})
	if err != nil {
		return err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "UPDATE provisioning_jobs SET status='pending',payment='waiting',price_amount=?,price_currency=?,price_every=?,pay_until=?,sign_up=? WHERE id=?",
		price.Amount, price.Currency, price.Every, utcTimestamp(time.Now().Add(signUpPayWithin)), aead.Seal(nonce, nonce, plain, signUpLabel(u.job)), u.job)
	return err
}

// readSignUp reads a sign-up that was paid for, with its servers as they are
// now.
func (a *App) readSignUp(ctx context.Context, job string) (signUp, error) {
	u := signUp{job: job, credentials: map[int64]redemptionCredentials{}, servers: map[int64]ManagedServer{}}
	aead, err := a.store.invitationAEAD(ctx, false)
	if err != nil {
		return u, err
	}
	var sealed []byte
	if err := a.store.reader.QueryRowContext(ctx, "SELECT user_uuid,invite_id,sign_up FROM provisioning_jobs WHERE id=?", job).Scan(&u.user, &u.invite, &sealed); err != nil {
		return u, err
	}
	if len(sealed) < aead.NonceSize() {
		return u, errSignUpSealing
	}
	plain, err := aead.Open(nil, sealed[:aead.NonceSize()], sealed[aead.NonceSize():], signUpLabel(job))
	if err != nil {
		return u, errSignUpSealing
	}
	var details signUpDetails
	if err := json.Unmarshal(plain, &details); err != nil {
		return u, errSignUpSealing
	}
	u.input = redemptionInput{Username: details.Username, Password: details.Password, Email: details.Email}
	for _, c := range details.Credentials {
		u.credentials[c.ServerID] = c
	}
	u.plexAccount, u.plexUsername = details.PlexAccount, details.PlexName
	u.plexKey = plexInviteeKey{sealed: details.PlexSealed, purpose: details.PlexPurpose, account: details.PlexAccount}
	fingerprints, err := u.readSteps(ctx, a.store.reader)
	if err != nil {
		return u, err
	}
	for id, fingerprint := range fingerprints {
		s, err := a.loadServer(ctx, id)
		if err != nil {
			return u, err
		}
		if providerFingerprint(s) != fingerprint {
			return u, ErrConflict
		}
		u.servers[id] = s
	}
	return u, nil
}

// readSteps reads what is still to be set up, and which server each part was
// checked against.
func (u *signUp) readSteps(ctx context.Context, q grantQuerier) (map[int64]string, error) {
	rows, err := q.QueryContext(ctx, "SELECT server_id,status,grant_snapshot,coalesce(provider_fingerprint,'') FROM provisioning_steps WHERE job_id=? ORDER BY server_id", u.job)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	fingerprints := map[int64]string{}
	for rows.Next() {
		var id int64
		var status, snapshot, fingerprint string
		if err := rows.Scan(&id, &status, &snapshot, &fingerprint); err != nil {
			return nil, err
		}
		fingerprints[id] = fingerprint
		if status == "completed" {
			continue
		}
		var g InvitationGrant
		if err := json.Unmarshal([]byte(snapshot), &g); err != nil {
			return nil, err
		}
		u.grants = append(u.grants, g)
	}
	return fingerprints, rows.Err()
}

// setUp makes the accounts of a sign-up and finishes it.
func (a *App) setUp(ctx context.Context, u signUp) error {
	for _, g := range u.grants {
		s := u.servers[g.ServerID]
		c := serverLogin(u.input, u.credentials, s.ID)
		provider, err := newServerConnection(ProviderConfig{s.Type, s.URL, s.apiKey}, a.ProviderHTTP)
		if err != nil {
			return err
		}
		if sharesServer(s.Type) {
			accepted, err := provider.sharePlexInvitation(ctx, u.plexAccount, u.plexUsername, g, func(stage, remoteID string) error {
				return a.provisionCheckpoint(ctx, u.job, u.invite, s, stage, remoteID)
			})
			if err != nil {
				if plexRefusedAsFull(err) {
					a.markMemberLimitReached(s.ID)
				}
				return err
			}
			// Accepted as the invitee with their own sign-in, so they have nothing
			// to accept from Plex's email.
			if !accepted {
				accepted = a.acceptPlexInvitationAsInvitee(ctx, provider, u.plexKey, g)
			}
			if err := a.commitPlexInvitationStep(ctx, u.job, u.user, u.invite, s, g, u.plexUsername, accepted); err != nil {
				return err
			}
			continue
		}
		if emailsInvitations(s.Type) {
			if err := a.sendTofaInvitation(ctx, u.job, u.invite, s, u.input.Email, g); err != nil {
				return err
			}
			continue
		}
		if err := provider.provisionUser(ctx, c.Username, c.Password, g, func(stage, remoteID string) error {
			return a.provisionCheckpoint(ctx, u.job, u.invite, s, stage, remoteID)
		}); err != nil {
			return err
		}
		if err := a.commitProvisionedStep(ctx, u.job, u.user, u.invite, s, g, c.Username); err != nil {
			return err
		}
	}
	return a.completeRedemption(ctx, u.job, u.user, u.invite, u.servers)
}

func (a *App) logSignUpFailure(u signUp, err error) {
	code, status := invitationFailureLog(err)
	a.logger.Warn("Invitation provisioning failed; administrator review required", "job", u.job, "invite_id", u.invite, "code", code, "upstream_status", status)
}

// followSignUps drops the sign-ups nobody paid for, sets up the paid ones, and
// gives up on those that couldn't be finished.
func (a *App) followSignUps(ctx context.Context, now time.Time) error {
	at := utcTimestamp(now)
	var any bool
	if err := a.store.reader.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM provisioning_jobs j WHERE j.payment='waiting' AND j.pay_until<=? OR j.payment='paid' AND j.status<>'completed' AND EXISTS(SELECT 1 FROM stripe_checkouts c WHERE c.job_id=j.id AND c.state='done'))", at).Scan(&any); err != nil || !any {
		return err
	}
	var ready []string
	err := a.store.write(ctx, func(tx *sql.Tx) error {
		ready = nil
		unpaid, err := textIDs(ctx, tx, "SELECT id FROM provisioning_jobs j WHERE payment='waiting' AND pay_until<=? AND NOT EXISTS(SELECT 1 FROM stripe_checkouts c WHERE c.job_id=j.id AND c.state IN ('opening','open')) LIMIT 100", at)
		if err != nil {
			return err
		}
		for _, job := range unpaid {
			if err := dropSignUp(ctx, tx, job); err != nil {
				return err
			}
		}
		if err := giveUpOnSignUps(ctx, tx, now); err != nil {
			return err
		}
		// Administrators hear about the ones that didn't work the first time.
		if _, err := tx.ExecContext(ctx, `INSERT INTO admin_notifications(notification_type,audience,checkout_id,occurred_at)
		 SELECT ?1,'administrators',c.id,?2 FROM provisioning_jobs j JOIN stripe_checkouts c ON c.job_id=j.id AND c.state='done'
		 WHERE j.payment='paid' AND j.resolution IS NULL AND (j.status='failed' OR j.status='pending' AND j.try_at IS NOT NULL) AND NOT EXISTS(SELECT 1 FROM admin_notifications n WHERE n.checkout_id=c.id)`, noticePaidWrong, at); err != nil {
			return err
		}
		if ready, err = textIDs(ctx, tx, "SELECT id FROM provisioning_jobs WHERE payment='paid' AND status='pending' AND resolution IS NULL AND (try_at IS NULL OR try_at<=?) ORDER BY paid_at LIMIT 20", at); err != nil {
			return err
		}
		for _, job := range ready {
			if _, err := tx.ExecContext(ctx, "UPDATE provisioning_jobs SET status='running',updated_at=? WHERE id=?", at, job); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, job := range ready {
		a.startSignUp(job)
	}
	return nil
}

// dropSignUp removes a sign-up nobody paid for, as if it never began. Nothing
// was sent to a server for it.
func dropSignUp(ctx context.Context, tx *sql.Tx, job string) error {
	var user string
	if err := tx.QueryRowContext(ctx, "SELECT user_uuid FROM provisioning_jobs WHERE id=? AND payment='waiting'", job).Scan(&user); err != nil {
		return err
	}
	for _, remove := range []struct{ query, id string }{
		{"DELETE FROM stripe_checkouts WHERE job_id=?", job},
		{"DELETE FROM provisioning_steps WHERE job_id=?", job},
		{"DELETE FROM invitation_discord_proofs WHERE job_id=?", job},
		{"DELETE FROM provisioning_jobs WHERE id=?", job},
		{"DELETE FROM user_accounts WHERE uuid=?", user},
		{"DELETE FROM identities WHERE uuid=?", user},
	} {
		if _, err := tx.ExecContext(ctx, remove.query, remove.id); err != nil {
			return err
		}
	}
	return auditAction(ctx, tx, "", "invitation.unpaid")
}

// giveUpOnSignUps cancels the subscriptions of people whose accounts weren't
// set up within a day, or whose sign-up an administrator cancelled, and tells
// the administrators to give the money back.
func giveUpOnSignUps(ctx context.Context, tx *sql.Tx, now time.Time) error {
	at := utcTimestamp(now)
	over, err := textIDs(ctx, tx, `SELECT c.id FROM provisioning_jobs j JOIN stripe_checkouts c ON c.job_id=j.id AND c.state='done' WHERE j.payment='paid' AND (j.resolution='cancelled' OR j.status IN ('pending','failed') AND j.paid_at<=?)`, utcTimestamp(now.Add(-signUpGiveUpAfter)))
	if err != nil {
		return err
	}
	for _, checkout := range over {
		for _, query := range []string{
			"UPDATE stripe_checkouts SET state='refused',updated_at=?1 WHERE id=?2",
			"UPDATE stripe_subscriptions SET cancel_wanted_at=?1,try_at=NULL,updated_at=?1 WHERE checkout_id=?2 AND member_id IS NULL AND closed_at IS NULL",
			"DELETE FROM admin_notifications WHERE checkout_id=?2 AND ?1<>''",
			"INSERT INTO admin_notifications(notification_type,audience,checkout_id,occurred_at) VALUES('" + noticePaidWrong + "','administrators',?2,?1)",
			// Without anything on a server there is nothing left to review.
			`UPDATE provisioning_jobs SET status='failed',resolution='cancelled',reservation_held=0,error_code='CANCELLED',sign_up=NULL,revision=revision+1,updated_at=?1
			 WHERE id=(SELECT job_id FROM stripe_checkouts WHERE id=?2) AND status='pending' AND NOT EXISTS(SELECT 1 FROM provisioning_steps s WHERE s.job_id=provisioning_jobs.id AND s.status<>'pending')`,
			"UPDATE provisioning_jobs SET status='failed',error_code='REVIEW_REQUIRED',sign_up=NULL,revision=revision+1,updated_at=?1 WHERE id=(SELECT job_id FROM stripe_checkouts WHERE id=?2) AND status='pending'",
		} {
			if _, err := tx.ExecContext(ctx, query, at, checkout); err != nil {
				return err
			}
		}
	}
	return nil
}

// startSignUp sets up a paid sign-up in the background once a provider slot is
// free. While MUM is closing it is left for the next start.
func (a *App) startSignUp(job string) {
	a.provisionMu.Lock()
	defer a.provisionMu.Unlock()
	if a.provisionClosing {
		return
	}
	a.provisionWG.Go(func() {
		select {
		case a.provisionSlots <- struct{}{}:
			defer func() { <-a.provisionSlots }()
		case <-a.provisionCtx.Done():
			return
		}
		ctx, cancel := context.WithTimeout(a.provisionCtx, 2*time.Minute)
		defer cancel()
		u, err := a.readSignUp(ctx, job)
		if err == nil {
			err = a.serversAnswer(ctx, u)
		}
		if err == nil {
			err = a.setUp(ctx, u)
		}
		if err != nil {
			a.logSignUpFailure(u, err)
			if err := a.setBackSignUp(job); err != nil {
				a.logger.Warn("Could not save a paid sign-up", "job", job, "code", consoleErrorCode(err))
			}
		}
		// Reads the new member's subscription, or tells the administrators.
		a.wakeStripe()
	})
}

// serversAnswer checks every server first, so that nothing is left half done
// because one of them is off.
func (a *App) serversAnswer(ctx context.Context, u signUp) error {
	for _, g := range u.grants {
		s := u.servers[g.ServerID]
		if !s.EffectiveActive {
			return ErrConflict
		}
		connection, err := newServerConnection(ProviderConfig{s.Type, s.URL, s.apiKey}, a.ProviderHTTP)
		if err != nil {
			return err
		}
		if _, err := connection.Test(ctx); err != nil {
			return err
		}
	}
	return nil
}

// setBackSignUp has a paid sign-up tried again later. When MUM can't tell what
// a server did with a request, an administrator has to look at it instead.
func (a *App) setBackSignUp(job string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	again := false
	if err := a.store.write(ctx, func(tx *sql.Tx) error {
		now := time.Now()
		result, err := tx.ExecContext(ctx, `UPDATE provisioning_jobs SET status='pending',try_at=?,updated_at=? WHERE id=? AND status='running' AND payment='paid' AND sign_up IS NOT NULL
		 AND NOT EXISTS(SELECT 1 FROM provisioning_steps s WHERE s.job_id=provisioning_jobs.id AND s.status NOT IN ('pending','completed'))`, utcTimestamp(now.Add(signUpTryAgain)), utcTimestamp(now), job)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		again = n == 1
		return err
	}); err != nil || again {
		return err
	}
	return a.failRedemption(job, "REVIEW_REQUIRED")
}

// paidSignUp notes that a sign-up was paid for. Its accounts are set up next.
func paidSignUp(ctx context.Context, tx *sql.Tx, c stripeCheckout, paid stripe.Subscription, at string) error {
	if _, err := tx.ExecContext(ctx, "INSERT INTO stripe_subscriptions(id,checkout_id,user_uuid,customer,status,created_at,updated_at) VALUES(?,?,?,?,?,?,?)",
		paid.ID, c.id, c.user, paid.Customer, paid.Status, at, at); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE provisioning_jobs SET payment='paid',paid_at=?1,pay_until=NULL,updated_at=?1 WHERE id=?2 AND payment='waiting'", at, c.job); err != nil {
		return err
	}
	return auditDetails(ctx, tx, "", "invitation.paid", map[string]any{"user_uuid": c.user, "plan": c.plan, "plan_name": c.planName})
}

// signUpMoney is the subscription that pays for a sign-up's plan, if one does.
type signUpMoney struct {
	subscription, checkout string
	price                  planPrice
}

func signUpPayment(ctx context.Context, tx *sql.Tx, job string) (signUpMoney, error) {
	var m signUpMoney
	err := tx.QueryRowContext(ctx, `SELECT s.id,c.id,c.price_amount,c.price_currency,c.price_every FROM stripe_checkouts c JOIN stripe_subscriptions s ON s.checkout_id=c.id
	 WHERE c.job_id=? AND c.state='done' AND s.member_id IS NULL AND s.closed_at IS NULL AND s.cancel_wanted_at IS NULL`, job).Scan(&m.subscription, &m.checkout, &m.price.Amount, &m.price.Currency, &m.price.Every)
	if errors.Is(err, sql.ErrNoRows) {
		return m, nil
	}
	return m, err
}

// paysFor has the subscription pay for the new membership. Its dates follow
// once it is read from Stripe.
func (m signUpMoney) paysFor(ctx context.Context, tx *sql.Tx, member int64, now time.Time) error {
	if _, err := tx.ExecContext(ctx, "UPDATE plan_members SET by_stripe=1 WHERE id=?", member); err != nil {
		return err
	}
	if err := setMemberPrice(ctx, tx, member, &m.price); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE stripe_subscriptions SET member_id=?,try_at=NULL,updated_at=? WHERE id=?", member, utcTimestamp(now), m.subscription); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE admin_notifications SET resolved=1 WHERE checkout_id=?", m.checkout); err != nil {
		return err
	}
	return notifyAboutMember(ctx, tx, member, noticeSubscriptionStarted, now)
}

// waitingSignUp is a sign-up its browser asks about while it is to be paid for.
type waitingSignUp struct {
	job, user string
	waiting   bool
	open      *stripeCheckout
}

// readWaitingSignUp finds a sign-up by the request ID only its browser knows.
func readWaitingSignUp(ctx context.Context, q queryRower, token, request string) (waitingSignUp, error) {
	var u waitingSignUp
	err := q.QueryRowContext(ctx, `SELECT j.id,j.user_uuid,coalesce(j.payment,'')='waiting' FROM provisioning_jobs j JOIN invites i ON i.id=j.invite_id WHERE i.token=? AND j.request_hash=?`, tokenHash(token), tokenHash(request)).Scan(&u.job, &u.user, &u.waiting)
	if errors.Is(err, sql.ErrNoRows) {
		return u, errNoSignUp
	}
	if err != nil || !u.waiting {
		return u, err
	}
	u.open, err = openStripeCheckout(ctx, q, u.user)
	return u, err
}

func signUpPaymentError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errNoSignUp):
		fail(w, 404, "ATTEMPT_NOT_FOUND", "This sign-up doesn't exist any more. Nothing was charged or set up; start again")
	case errors.Is(err, errSubscriptionsOff):
		fail(w, 409, "PAYMENTS_CLOSED", "Paying isn't possible right now; ask your administrator")
	default:
		stripeError(w, err)
	}
}

func signUpRequest(w http.ResponseWriter, r *http.Request) (string, bool) {
	var in struct {
		RequestID string `json:"request_id"`
	}
	if !decodeStrictBody(w, r, &in) {
		return "", false
	}
	if !validInvitationCode(r.PathValue("token")) || len(in.RequestID) < 32 || len(in.RequestID) > 128 {
		fail(w, 400, "INVALID_RECEIPT_REFERENCE", "Provide the request ID the sign-up was started with")
		return "", false
	}
	return in.RequestID, true
}

// openSignUpPayment serves POST /api/public/invitations/{token}/payment: opens
// the page at Stripe where someone pays for the plan they picked.
func (a *App) openSignUpPayment(w http.ResponseWriter, r *http.Request) {
	request, ok := signUpRequest(w, r)
	if !ok {
		return
	}
	address, err := a.signUpPaymentAddress(r, request)
	if err != nil {
		signUpPaymentError(w, err)
		return
	}
	respond(w, 200, map[string]any{"url": address})
}

func (a *App) signUpPaymentAddress(r *http.Request, request string) (string, error) {
	ctx := r.Context()
	client, settings, err := a.stripeClient(ctx)
	if errors.Is(err, errStripeOff) || errors.Is(err, errStripeKeyLost) {
		return "", errPaymentsClosed
	}
	if err != nil {
		return "", err
	}
	for range 2 {
		var saved stripeCheckout
		err := a.store.write(ctx, func(tx *sql.Tx) error {
			u, err := readWaitingSignUp(ctx, tx, r.PathValue("token"), request)
			if err != nil {
				return err
			}
			if !u.waiting {
				return errPaymentConfirming
			}
			if err := requireSubscriptions(ctx, tx); err != nil {
				return err
			}
			if open, err := paymentsOpen(ctx, tx); err != nil {
				return err
			} else if !open {
				return errPaymentsClosed
			}
			now := time.Now()
			if u.open != nil {
				created, err := time.Parse(time.RFC3339, u.open.createdAt)
				if err != nil {
					return err
				}
				if u.open.state == "open" || now.Sub(created) < checkoutRetryFor {
					saved = *u.open
					return nil
				}
				// Nobody was ever given this page's address.
				if _, err := tx.ExecContext(ctx, "UPDATE stripe_checkouts SET state='expired',updated_at=? WHERE id=?", utcTimestamp(now), u.open.id); err != nil {
					return err
				}
			}
			at := utcTimestamp(now)
			saved = stripeCheckout{id: newUUID(), user: u.user, job: u.job, returnURL: openedAddress(r) + "/invite/" + r.PathValue("token") + "?step=pay", expiresAt: now.Add(checkoutOpenFor).Unix(), state: "opening", createdAt: at}
			if err := tx.QueryRowContext(ctx, "SELECT p.id,p.name,j.price_amount,j.price_currency,j.price_every FROM provisioning_jobs j JOIN plans p ON p.id=j.plan_id WHERE j.id=?", u.job).
				Scan(&saved.plan, &saved.planName, &saved.price.Amount, &saved.price.Currency, &saved.price.Every); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, "INSERT INTO stripe_checkouts(id,user_uuid,job_id,plan_id,plan_name,price_amount,price_currency,price_every,return_url,expires_at,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)",
				saved.id, u.user, u.job, saved.plan, saved.planName, saved.price.Amount, saved.price.Currency, saved.price.Every, saved.returnURL, saved.expiresAt, at, at); err != nil {
				return err
			}
			_, err = tx.ExecContext(ctx, "UPDATE provisioning_jobs SET pay_until=? WHERE id=?", utcTimestamp(time.Unix(saved.expiresAt, 0)), u.job)
			return err
		})
		if err != nil {
			return "", err
		}
		if saved.state == "opening" {
			return a.openSignUpPage(ctx, client, settings, saved)
		}
		// They were here before: see what became of that page first.
		state, err := a.readCheckout(ctx, client, saved)
		a.noteStripeAnswer(ctx, settings, err)
		switch {
		case err != nil:
			return "", err
		case state == "complete":
			a.wakeStripe()
			return "", errPaymentConfirming
		case state != "expired":
			return saved.url, nil
		}
	}
	return "", stripe.ErrUnavailable
}

func (a *App) openSignUpPage(ctx context.Context, client *stripe.Client, settings stripeSettings, c stripeCheckout) (string, error) {
	page, err := client.OpenCheckout(ctx, c.request())
	a.noteStripeAnswer(ctx, settings, err)
	if err != nil {
		var refusal *stripe.Refusal
		if errors.As(err, &refusal) || errors.Is(err, stripe.ErrNotFound) {
			a.logger.Warn("Stripe refused a payment page", "error", err)
			err = errors.Join(err, a.closeCheckout(ctx, c.id, "expired"))
		}
		return "", err
	}
	kept := false
	if err := a.store.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE stripe_checkouts SET state='open',session_id=?,url=?,updated_at=? WHERE id=? AND state='opening'", page.ID, page.URL, utcTimestamp(time.Now()), c.id)
		if err != nil {
			return err
		}
		return tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM stripe_checkouts WHERE id=? AND state='open')", c.id).Scan(&kept)
	}); err != nil {
		return "", err
	}
	if !kept {
		// The sign-up was dropped meanwhile, so nobody may pay on this page.
		return "", errors.Join(errNoSignUp, client.ExpireCheckout(ctx, page.ID))
	}
	return page.URL, nil
}

// checkSignUpPayment serves POST /api/public/invitations/{token}/payment/check:
// someone came back from the payment page, so MUM looks whether they paid.
func (a *App) checkSignUpPayment(w http.ResponseWriter, r *http.Request) {
	request, ok := signUpRequest(w, r)
	if !ok {
		return
	}
	var u waitingSignUp
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		var err error
		if u, err = readWaitingSignUp(r.Context(), tx, r.PathValue("token"), request); err != nil || u.open == nil {
			return err
		}
		now := utcTimestamp(time.Now())
		_, err = tx.ExecContext(r.Context(), "UPDATE stripe_checkouts SET returned_at=?1,updated_at=?1 WHERE id=?2 AND state='open'", now, u.open.id)
		return err
	})
	if err != nil {
		signUpPaymentError(w, err)
		return
	}
	a.wakeStripe()
	job, err := a.loadRedemption(r.Context(), u.job)
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, publicRedemption(job))
}

// cancelSignUpPayment serves POST /api/public/invitations/{token}/payment/cancel:
// someone doesn't want to pay after all, so their place is given back.
func (a *App) cancelSignUpPayment(w http.ResponseWriter, r *http.Request) {
	request, ok := signUpRequest(w, r)
	if !ok {
		return
	}
	if err := a.dropWaitingSignUp(r.Context(), r.PathValue("token"), request); err != nil {
		signUpPaymentError(w, err)
		return
	}
	respond(w, 200, map[string]any{"cancelled": true})
}

func (a *App) dropWaitingSignUp(ctx context.Context, token, request string) error {
	u, err := readWaitingSignUp(ctx, a.store.reader, token, request)
	if err != nil {
		return err
	}
	if !u.waiting {
		return errPaymentConfirming
	}
	if u.open != nil && u.open.state == "open" {
		// Stripe closes the page first: after that it can't be paid on.
		client, settings, err := a.stripeClient(ctx)
		if err != nil {
			return err
		}
		var refusal *stripe.Refusal
		if err := client.ExpireCheckout(ctx, u.open.session); err != nil && !errors.As(err, &refusal) && !errors.Is(err, stripe.ErrNotFound) {
			return err
		}
		state, err := a.readCheckout(ctx, client, *u.open)
		a.noteStripeAnswer(ctx, settings, err)
		if err != nil {
			return err
		}
		if state != "expired" {
			a.wakeStripe()
			return errPaymentConfirming
		}
	}
	return a.store.write(ctx, func(tx *sql.Tx) error {
		now, err := readWaitingSignUp(ctx, tx, token, request)
		if err != nil {
			return err
		}
		if !now.waiting || now.open != nil && now.open.state == "open" {
			return errPaymentConfirming
		}
		return dropSignUp(ctx, tx, now.job)
	})
}
