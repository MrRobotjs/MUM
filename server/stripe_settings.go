package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"app/server/stripe"
)

// Stripe collects the payments for plans with a price. An administrator
// connects their own Stripe account with a key; MUM never sees card details.

// Why Stripe can't be used although a key is saved.
const (
	stripeRefused    = "refused"
	stripePermission = "permission"
	stripeKeyLost    = "key_lost"
)

var (
	errStripeOff         = errors.New("stripe isn't connected")
	errStripeKeyLost     = errors.New("the saved stripe key can't be read")
	errStripeKeyShape    = errors.New("not a stripe key")
	errStripeInUse       = errors.New("people still pay through stripe")
	errStripeOtherOwner  = errors.New("the key is for another stripe account")
	errStripeChanged     = errors.New("the stripe settings changed")
	errPaymentsClosed    = errors.New("nobody can pay now")
	errPaymentConfirming = errors.New("a payment is being confirmed")
	errPaysByStripe      = errors.New("the member pays through stripe")
	errStripePlaceFull   = errors.New("a server of the plan is full")
)

type stripeSettings struct {
	sealed       []byte
	portal       string
	Connected    bool
	Live         bool
	TestPayments bool
	Problem      *string
	Revision     int64
}

func readStripeSettings(ctx context.Context, q queryRower) (stripeSettings, error) {
	var s stripeSettings
	err := q.QueryRowContext(ctx, "SELECT api_key,coalesce(portal_configuration,''),live,test_payments,problem,revision FROM stripe_settings WHERE singleton=1").Scan(&s.sealed, &s.portal, &s.Live, &s.TestPayments, &s.Problem, &s.Revision)
	s.Connected = s.sealed != nil
	return s, err
}

// open reports whether people can pay. With a test key anyone could get in
// with one of Stripe's test cards, so that has to be allowed first.
func (s stripeSettings) open() bool {
	return s.Connected && s.Problem == nil && (s.Live || s.TestPayments)
}

func paymentsOpen(ctx context.Context, q queryRower) (bool, error) {
	s, err := readStripeSettings(ctx, q)
	return s.open(), err
}

// stripeAEAD seals the Stripe key with a key of its own outside the database.
// Without that file the Stripe key has to be entered again.
func (s *Store) stripeAEAD(create bool) (cipher.AEAD, error) {
	s.secretsMu.Lock()
	defer s.secretsMu.Unlock()
	path := filepath.Join(s.dataDir, "stripe.key")
	key, err := os.ReadFile(path)
	if create && (errors.Is(err, os.ErrNotExist) || err == nil && len(key) != 32) {
		key = make([]byte, 32)
		if _, err = rand.Read(key); err == nil {
			err = os.WriteFile(path, key, 0600)
		}
	}
	if err != nil || len(key) != 32 {
		return nil, errors.Join(errStripeKeyLost, err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

var stripeKeyLabel = []byte("stripe.v1")

func (s *Store) sealStripeKey(key string) ([]byte, error) {
	aead, err := s.stripeAEAD(true)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return aead.Seal(nonce, nonce, []byte(key), stripeKeyLabel), nil
}

func (s *Store) openStripeKey(sealed []byte) (string, error) {
	aead, err := s.stripeAEAD(false)
	if err != nil {
		return "", err
	}
	if len(sealed) < aead.NonceSize() {
		return "", errStripeKeyLost
	}
	plain, err := aead.Open(nil, sealed[:aead.NonceSize()], sealed[aead.NonceSize():], stripeKeyLabel)
	if err != nil {
		return "", errStripeKeyLost
	}
	return string(plain), nil
}

func (a *App) newStripeClient(key string) *stripe.Client {
	return stripe.New(a.StripeAPI, key, a.ProviderHTTP)
}

// stripeClient opens the connected Stripe account.
func (a *App) stripeClient(ctx context.Context) (*stripe.Client, stripeSettings, error) {
	s, err := readStripeSettings(ctx, a.store.reader)
	if err != nil {
		return nil, s, err
	}
	if !s.Connected {
		return nil, s, errStripeOff
	}
	key, err := a.store.openStripeKey(s.sealed)
	if err != nil {
		return nil, s, errors.Join(err, a.setStripeProblem(ctx, s, stripeKeyLost))
	}
	return a.newStripeClient(key), s, nil
}

// noteStripeAnswer keeps why Stripe refused the key, for the settings page,
// until the key works again.
func (a *App) noteStripeAnswer(ctx context.Context, s stripeSettings, answer error) {
	problem := ""
	switch {
	case errors.Is(answer, stripe.ErrKeyRefused):
		problem = stripeRefused
	case errors.Is(answer, stripe.ErrPermission):
		problem = stripePermission
	case answer != nil:
		return
	}
	if err := a.setStripeProblem(ctx, s, problem); err != nil {
		a.logger.Warn("Could not save what Stripe answered", "error", err)
	}
}

func (a *App) setStripeProblem(ctx context.Context, s stripeSettings, problem string) error {
	if s.Problem == nil && problem == "" || s.Problem != nil && *s.Problem == problem {
		return nil
	}
	if problem != "" {
		a.logger.Warn("Stripe can't be used", "problem", problem)
	}
	return a.store.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE stripe_settings SET problem=nullif(?,''),updated_at=? WHERE singleton=1 AND api_key IS NOT NULL AND revision=?", problem, utcTimestamp(time.Now()), s.Revision)
		return err
	})
}

type stripeSettingsAnswer struct {
	Connected    bool    `json:"connected"`
	Live         bool    `json:"live"`
	TestPayments bool    `json:"test_payments"`
	Problem      *string `json:"problem"`
	// Paying counts the people whose subscription is still open.
	Paying   int   `json:"paying"`
	Revision int64 `json:"revision"`
	// ServiceSignIn is whether people can sign in to MUM with their media
	// server account, which those who joined with an invite need to pay.
	ServiceSignIn bool `json:"service_sign_in"`
}

func (a *App) readStripeAnswer(ctx context.Context, tx *sql.Tx) (stripeSettingsAnswer, error) {
	s, err := readStripeSettings(ctx, tx)
	if err != nil {
		return stripeSettingsAnswer{}, err
	}
	out := stripeSettingsAnswer{Connected: s.Connected, Live: s.Live, TestPayments: s.TestPayments, Problem: s.Problem, Revision: s.Revision}
	out.ServiceSignIn, _ = serviceSignInSettings(ctx, tx)
	err = tx.QueryRowContext(ctx, "SELECT count(*) FROM stripe_subscriptions WHERE closed_at IS NULL").Scan(&out.Paying)
	return out, err
}

func stripeError(w http.ResponseWriter, err error) {
	var refusal *stripe.Refusal
	switch {
	case errors.Is(err, errStripeChanged):
		fail(w, 409, "STRIPE_SETTINGS_CHANGED", "These settings changed since you opened them; reload and try again")
	case errors.Is(err, errStripeKeyShape):
		fail(w, 400, "INVALID_STRIPE_KEY", "Give a restricted or secret key from Stripe. It starts with rk_ or sk_")
	case errors.Is(err, errStripeInUse):
		fail(w, 409, "STRIPE_IN_USE", "People still pay through Stripe; end or remove them from their plan first")
	case errors.Is(err, errStripeOtherOwner):
		fail(w, 409, "STRIPE_OTHER_ACCOUNT", "People pay through another Stripe account; use a key of that account")
	case errors.Is(err, errStripeOff):
		fail(w, 409, "STRIPE_OFF", "Stripe isn't connected")
	case errors.Is(err, errStripeKeyLost):
		fail(w, 409, "STRIPE_KEY_LOST", "MUM can't read the saved Stripe key; an administrator has to enter it again")
	case errors.Is(err, errPaymentsClosed):
		fail(w, 409, "PAYMENTS_CLOSED", "Paying isn't possible right now; ask your administrator")
	case errors.Is(err, errPaymentConfirming):
		fail(w, 409, "PAYMENT_CONFIRMING", "A payment is being confirmed; try again in a moment")
	case errors.Is(err, errPaysByStripe):
		fail(w, 409, "PAYS_WITH_STRIPE", "They pay through Stripe, which renews the plan by itself")
	case errors.Is(err, errPlanNeedsPayment):
		fail(w, 409, "PAYMENT_NEEDED", "Pay for this plan to start it")
	case errors.Is(err, errStripePlaceFull):
		fail(w, 409, "SERVER_FULL", "A server of this plan has no places left")
	case errors.Is(err, stripe.ErrKeyRefused):
		fail(w, 502, "STRIPE_KEY_REFUSED", "Stripe doesn't accept the key")
	case errors.Is(err, stripe.ErrPermission):
		fail(w, 502, "STRIPE_KEY_PERMISSION", "The Stripe key is missing a permission")
	case errors.Is(err, stripe.ErrUnavailable):
		fail(w, 502, "STRIPE_UNAVAILABLE", "Stripe didn't answer; try again in a moment")
	case errors.Is(err, stripe.ErrNotFound) || errors.As(err, &refusal):
		fail(w, 502, "STRIPE_REFUSED", "Stripe didn't accept this; ask your administrator to check the plan's price and the server log")
	default:
		planMemberError(w, err)
	}
}

// stripeSettingsView serves GET /api/settings/subscriptions/stripe.
func (a *App) stripeSettingsView(w http.ResponseWriter, r *http.Request) {
	tx, ok := a.permittedRead(w, r, "payment_settings")
	if !ok {
		return
	}
	defer tx.Rollback()
	out, err := a.readStripeAnswer(r.Context(), tx)
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, out)
}

// saveStripeSettings serves PUT /api/settings/subscriptions/stripe. A new key
// is tried at Stripe before it is saved.
func (a *App) saveStripeSettings(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "payment_settings")
	if !ok {
		return
	}
	var in struct {
		Revision     int64  `json:"revision"`
		Key          string `json:"api_key"`
		TestPayments *bool  `json:"test_payments"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	in.Key = strings.TrimSpace(in.Key)
	if in.Revision < 1 || in.TestPayments == nil {
		fail(w, 400, "INVALID_STRIPE_SETTINGS", "Give the revision, and whether people can pay with test cards")
		return
	}
	var sealed []byte
	var portal string
	var live bool
	if in.Key != "" {
		var err error
		if live, portal, err = a.tryStripeKey(r.Context(), actor.UUID, bearer(r), in.Key); err == nil {
			sealed, err = a.store.sealStripeKey(in.Key)
		}
		if err != nil {
			stripeError(w, err)
			return
		}
	}
	var out stripeSettingsAnswer
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		ctx := r.Context()
		if err := sessionPermission(ctx, tx, actor.UUID, bearer(r), "payment_settings"); err != nil {
			return err
		}
		saved, err := readStripeSettings(ctx, tx)
		if err != nil {
			return err
		}
		if saved.Revision != in.Revision {
			return errStripeChanged
		}
		now := utcTimestamp(time.Now())
		if sealed != nil {
			if saved.Connected && saved.Live != live {
				if err := stripeUnused(ctx, tx); err != nil {
					return err
				}
			}
			if _, err := tx.ExecContext(ctx, "UPDATE stripe_settings SET api_key=?,portal_configuration=?,live=?,problem=NULL WHERE singleton=1", sealed, portal, live); err != nil {
				return err
			}
		} else if !saved.Connected {
			return errStripeOff
		}
		if _, err := tx.ExecContext(ctx, "UPDATE stripe_settings SET test_payments=?,revision=revision+1,updated_at=? WHERE singleton=1", *in.TestPayments, now); err != nil {
			return err
		}
		if out, err = a.readStripeAnswer(ctx, tx); err != nil {
			return err
		}
		return auditDetails(ctx, tx, actor.UUID, "settings.stripe", map[string]any{"new_key": sealed != nil, "live": out.Live, "test_payments": out.TestPayments})
	})
	if err != nil {
		stripeError(w, err)
		return
	}
	a.wakeStripe()
	respond(w, 200, out)
}

// tryStripeKey makes sure a key works and, while people pay, that it belongs
// to the Stripe account they pay to.
func (a *App) tryStripeKey(ctx context.Context, actor, access, key string) (live bool, portal string, err error) {
	live, ok := stripe.ParseKey(key)
	if !ok {
		return false, "", errStripeKeyShape
	}
	tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return false, "", err
	}
	defer tx.Rollback()
	if err := sessionPermission(ctx, tx, actor, access, "payment_settings"); err != nil {
		return false, "", err
	}
	var paying, page string
	if err := tx.QueryRowContext(ctx, "SELECT coalesce((SELECT id FROM stripe_subscriptions WHERE closed_at IS NULL ORDER BY missing,id LIMIT 1),''),coalesce((SELECT session_id FROM stripe_checkouts WHERE state='open' LIMIT 1),'')").Scan(&paying, &page); err != nil {
		return false, "", err
	}
	if err := tx.Rollback(); err != nil {
		return false, "", err
	}
	client := a.newStripeClient(key)
	if err := client.Check(ctx); err != nil {
		return false, "", err
	}
	if paying != "" {
		_, err = client.Subscription(ctx, paying)
	} else if page != "" {
		_, err = client.Checkout(ctx, page)
	}
	if errors.Is(err, stripe.ErrNotFound) {
		return false, "", errStripeOtherOwner
	}
	if err != nil {
		return false, "", err
	}
	portal, err = client.CreatePortalConfiguration(ctx, newUUID())
	return live, portal, err
}

// stripeUnused refuses to let go of a Stripe account people still pay to.
func stripeUnused(ctx context.Context, tx *sql.Tx) error {
	var used bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM stripe_subscriptions WHERE closed_at IS NULL) OR EXISTS(SELECT 1 FROM stripe_checkouts WHERE state IN ('opening','open'))").Scan(&used); err != nil {
		return err
	}
	if used {
		return errStripeInUse
	}
	return nil
}

// disconnectStripe serves POST /api/settings/subscriptions/stripe/disconnect.
func (a *App) disconnectStripe(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "payment_settings")
	if !ok {
		return
	}
	var in struct {
		Revision int64 `json:"revision"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if in.Revision < 1 {
		fail(w, 400, "INVALID_STRIPE_SETTINGS", "Give the revision")
		return
	}
	var out stripeSettingsAnswer
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		ctx := r.Context()
		if err := sessionPermission(ctx, tx, actor.UUID, bearer(r), "payment_settings"); err != nil {
			return err
		}
		saved, err := readStripeSettings(ctx, tx)
		if err != nil {
			return err
		}
		if saved.Revision != in.Revision {
			return errStripeChanged
		}
		if !saved.Connected {
			return errStripeOff
		}
		if err := stripeUnused(ctx, tx); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE stripe_settings SET api_key=NULL,portal_configuration=NULL,live=0,test_payments=0,problem=NULL,revision=revision+1,updated_at=? WHERE singleton=1", utcTimestamp(time.Now())); err != nil {
			return err
		}
		if out, err = a.readStripeAnswer(ctx, tx); err != nil {
			return err
		}
		return auditAction(ctx, tx, actor.UUID, "settings.stripe.disconnect")
	})
	if err != nil {
		stripeError(w, err)
		return
	}
	respond(w, 200, out)
}
