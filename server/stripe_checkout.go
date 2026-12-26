package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"time"

	"app/server/stripe"
)

// Paying for a plan: MUM opens a page at Stripe, where the person gives their
// card, and Stripe then takes every payment. stripe_payments.go follows what
// was paid.

const (
	// Stripe keeps a payment page open for at least 30 minutes, counted from
	// when it is made. The rest is for asking again after a lost answer.
	checkoutOpenFor  = 36 * time.Minute
	checkoutRetryFor = 5 * time.Minute
	// A page with less time left than this isn't given out again.
	checkoutTimeLeft = 3 * time.Minute
	// Stripe takes a first payment at least 48 hours ahead, or right away.
	firstPaymentAhead = 49 * time.Hour
)

var errPlanNeedsPayment = errors.New("the plan has to be paid for")

// stripeCheckout is one visit to the payment page.
type stripeCheckout struct {
	id, user, planName string
	plan               int64
	price              planPrice
	firstPayment       int64
	returnURL          string
	expiresAt          int64
	session, url       string
	state              string
	returned           bool
	createdAt          string
	// customer is who already pays, and replaces their subscription that is
	// cancelled once this page is paid.
	customer, replaces string
	// job is the sign-up with an invitation this pays for.
	job string
}

const stripeCheckoutColumns = "id,user_uuid,plan_id,plan_name,price_amount,price_currency,price_every,coalesce(first_payment_at,0),return_url,expires_at,coalesce(session_id,''),coalesce(url,''),state,returned_at IS NOT NULL,created_at,coalesce(customer,''),coalesce(replaces,''),coalesce(job_id,'')"

func scanStripeCheckout(row rowScanner) (stripeCheckout, error) {
	var c stripeCheckout
	err := row.Scan(&c.id, &c.user, &c.plan, &c.planName, &c.price.Amount, &c.price.Currency, &c.price.Every, &c.firstPayment, &c.returnURL, &c.expiresAt, &c.session, &c.url, &c.state, &c.returned, &c.createdAt, &c.customer, &c.replaces, &c.job)
	return c, err
}

// openStripeCheckout is the payment page a person has open, or nil.
func openStripeCheckout(ctx context.Context, q queryRower, user string) (*stripeCheckout, error) {
	c, err := scanStripeCheckout(q.QueryRowContext(ctx, "SELECT "+stripeCheckoutColumns+" FROM stripe_checkouts WHERE user_uuid=? AND state IN ('opening','open')", user))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &c, err
}

// request is what Stripe is asked for. It only depends on what is saved, so
// asking again opens the same page.
func (c stripeCheckout) request() stripe.NewCheckout {
	return stripe.NewCheckout{Reference: c.id, Name: c.planName, Amount: c.price.Amount, Currency: c.price.Currency, Every: c.price.Every, FirstPayment: c.firstPayment,
		Customer: c.customer, ReturnURL: c.returnURL + "&payment=done", CancelURL: c.returnURL, ExpiresAt: c.expiresAt}
}

// usable is true while the page can still be given to someone who wants this
// plan on these terms.
func (c stripeCheckout) usable(p plan, t payTerms, now time.Time) bool {
	if c.plan != p.ID || c.planName != p.Name || c.price != t.price || c.replaces != t.replaces || c.firstPayment > 0 && c.firstPayment <= now.Unix() {
		return false
	}
	if c.state == "opening" {
		created, err := time.Parse(time.RFC3339, c.createdAt)
		return err == nil && now.Sub(created) < checkoutRetryFor
	}
	return now.Add(checkoutTimeLeft).Unix() < c.expiresAt
}

// stoppedPlans are the plans an administrator last took the person off.
func stoppedPlans(ctx context.Context, tx *sql.Tx, user string) ([]int64, error) {
	return memberIDs(ctx, tx, "SELECT m.plan_id FROM plan_members m WHERE m.user_uuid=?1 AND m.stopped=1 AND m.id=(SELECT max(o.id) FROM plan_members o WHERE o.user_uuid=?1 AND o.plan_id=m.plan_id)", user)
}

// payTerms is what someone pays for a plan.
type payTerms struct {
	price planPrice
	// first is when the first payment is taken: when the time they already
	// have runs out, or 0 for right away.
	first int64
	// customer and replaces are set when they already pay for a plan. That
	// subscription is cancelled once the new one is paid, and Stripe credits
	// its unused time.
	customer, replaces string
}

// checkMayPay checks that a person can pay for a plan every month or year now.
func checkMayPay(ctx context.Context, tx *sql.Tx, user string, p plan, every string, now time.Time) (payTerms, error) {
	var t payTerms
	open, err := paymentsOpen(ctx, tx)
	if err != nil {
		return t, err
	}
	if !open || p.Price == nil {
		return t, errPaymentsClosed
	}
	price := p.priceFor(every)
	if price == nil {
		return t, errNoYearlyPrice
	}
	t.price = *price
	h, err := readHeldPlan(ctx, tx, user)
	if err != nil {
		return t, err
	}
	mine := h.planID == p.ID
	switch {
	case h.leaving && !mine:
		return t, errAlreadyMember
	case h.keepsForLife() || mine && h.lifetime:
		return t, errMemberForLife
	case mine && h.byStripe && h.every == price.Every:
		return t, errPaysByStripe
	case !mine && h.paidAhead(now):
		return t, errPaidAhead
	case h.byStripe && h.currency != price.Currency:
		return t, errOtherCurrency
	}
	// A plan that isn't offered can still be paid for by who is on it.
	if !(mine && h.current) {
		if !p.Shown && !mine {
			return t, ErrNotFound
		}
		if p.ArchivedAt != nil {
			return t, errPlanArchived
		}
	}
	stopped, err := stoppedPlans(ctx, tx, user)
	if err != nil {
		return t, err
	}
	if slices.Contains(stopped, p.ID) {
		return t, errPlanNotYours
	}
	joining := p
	if mine && h.current {
		joining.MaxMembers = nil
	}
	if err := checkMayJoin(ctx, tx, user, joining); err != nil {
		return t, err
	}
	if !mine || !h.current {
		full, err := planServerFull(ctx, tx, user, p)
		if err != nil {
			return t, err
		}
		if full {
			return t, errStripePlaceFull
		}
	}
	if h.byStripe {
		t.replaces = h.subscription
		if !h.missing {
			t.customer = h.customer
		}
	}
	// Time they paid for by hand, or that is free, comes before the first
	// payment. What they paid Stripe for is credited instead.
	if ends, left := h.left(now); left && mine && (!h.byStripe || h.status == "trialing") && ends.After(now.Add(firstPaymentAhead)) {
		t.first = ends.Unix()
	}
	return t, nil
}

// payPeriods are the periods someone can pay for the plan they are on or were
// on.
func payPeriods(ctx context.Context, tx *sql.Tx, user string, p plan) ([]string, error) {
	periods := []string{}
	for _, every := range []string{"month", "year"} {
		if p.priceFor(every) == nil {
			continue
		}
		_, err := checkMayPay(ctx, tx, user, p, every, time.Now())
		if err == nil {
			periods = append(periods, every)
		} else if !slices.ContainsFunc([]error{errPaymentsClosed, errAlreadyMember, errMemberForLife, errPaysByStripe, errPlanArchived, errPlanNotYours, errMemberNotAllowed, errPlanFull, errStripePlaceFull, errOtherCurrency, ErrNotFound},
			func(no error) bool { return errors.Is(err, no) }) {
			return nil, err
		}
	}
	return periods, nil
}

// planServerFull is true when a server of the plan has no place for someone
// who isn't on it yet, counting the people who are paying for one right now.
func planServerFull(ctx context.Context, tx *sql.Tx, user string, p plan) (bool, error) {
	for _, s := range p.Servers {
		var kind string
		var has bool
		if err := tx.QueryRowContext(ctx, `SELECT s.service_type,EXISTS(SELECT 1 FROM service_links l JOIN service_accounts a ON a.uuid=l.service_uuid WHERE l.user_uuid=? AND l.link_kind='owner' AND a.server_id=s.id AND a.removed_at IS NULL AND a.is_active=1)
		 FROM media_servers s WHERE s.id=?`, user, s.ServerID).Scan(&kind, &has); err != nil {
			return false, err
		}
		if has {
			continue
		}
		capacity, err := readServerCapacity(ctx, tx, s.ServerID, kind)
		if err != nil || capacity == nil {
			if err != nil {
				return false, err
			}
			continue
		}
		var paying int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM stripe_checkouts c JOIN plan_servers ps ON ps.plan_id=c.plan_id AND ps.server_id=?1 WHERE c.user_uuid<>?2 AND c.job_id IS NULL AND c.state IN ('opening','open')
		 AND NOT EXISTS(SELECT 1 FROM service_links l JOIN service_accounts a ON a.uuid=l.service_uuid WHERE l.user_uuid=c.user_uuid AND l.link_kind='owner' AND a.server_id=?1 AND a.removed_at IS NULL AND a.is_active=1)`, s.ServerID, user).Scan(&paying); err != nil {
			return false, err
		}
		if capacity.State == "full" || capacity.Members+paying >= capacity.Limit {
			return true, nil
		}
	}
	return false, nil
}

// returnAddress is where Stripe sends the browser back to.
func returnAddress(r *http.Request) string {
	return openedAddress(r) + "/account?tab=subscription"
}

// openedAddress is the address MUM was opened at.
func openedAddress(r *http.Request) string {
	base := "http://" + r.Host
	if requestHTTPS(r) {
		base = "https://" + r.Host
	}
	if o, err := url.Parse(r.Header.Get("Origin")); err == nil && (o.Scheme == "https" || o.Scheme == "http") && o.Host != "" {
		base = o.Scheme + "://" + o.Host
	}
	return base
}

func (a *App) paymentAllowed(w http.ResponseWriter, user string) bool {
	if a.paymentLimits.allow(user, time.Now()) {
		return true
	}
	fail(w, 429, "RATE_LIMITED", "Too many tries; wait a few minutes")
	return false
}

// openCheckout serves POST /api/account/subscription/checkout: opens the page
// at Stripe where someone pays for a plan.
func (a *App) openCheckout(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	var in struct {
		Plan         int64  `json:"plan_id"`
		PlanRevision int64  `json:"plan_revision"`
		Every        string `json:"every"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if in.Plan < 1 || in.PlanRevision < 1 || !validEvery(in.Every) {
		fail(w, 400, "INVALID_SUBSCRIPTION", "Choose a plan, with its revision, paid every month or year")
		return
	}
	if !a.paymentAllowed(w, actor.UUID) {
		return
	}
	address, err := a.checkoutAddress(r, actor.UUID, in.Plan, in.PlanRevision, in.Every)
	if err != nil {
		stripeError(w, err)
		return
	}
	respond(w, 200, map[string]any{"url": address})
}

func (a *App) checkoutAddress(r *http.Request, user string, planID, revision int64, every string) (string, error) {
	ctx := r.Context()
	client, settings, err := a.stripeClient(ctx)
	if errors.Is(err, errStripeOff) || errors.Is(err, errStripeKeyLost) {
		return "", errPaymentsClosed
	}
	if err != nil {
		return "", err
	}
	for range 3 {
		var saved stripeCheckout
		var p plan
		var terms payTerms
		fresh := false
		err := a.store.write(ctx, func(tx *sql.Tx) error {
			if err := accountPreferenceAuthority(ctx, tx, user, bearer(r)); err != nil {
				return err
			}
			if err := requireShownSubscriptions(ctx, tx, user); err != nil {
				return err
			}
			var err error
			if p, err = readPlan(ctx, tx, planID); err != nil {
				return err
			}
			now := time.Now()
			if terms, err = checkMayPay(ctx, tx, user, p, every, now); err != nil {
				return err
			}
			if p.Revision != revision {
				return ErrConflict
			}
			open, err := openStripeCheckout(ctx, tx, user)
			if err != nil {
				return err
			}
			if open != nil && (open.state == "open" || open.usable(p, terms, now)) {
				saved, fresh = *open, false
				return nil
			}
			at := utcTimestamp(now)
			if open != nil {
				// Nobody was ever given this page's address.
				if _, err := tx.ExecContext(ctx, "UPDATE stripe_checkouts SET state='expired',updated_at=? WHERE id=?", at, open.id); err != nil {
					return err
				}
			}
			saved = stripeCheckout{id: newUUID(), user: user, planName: p.Name, plan: p.ID, price: terms.price, firstPayment: terms.first, customer: terms.customer, replaces: terms.replaces, returnURL: returnAddress(r), expiresAt: now.Add(checkoutOpenFor).Unix(), state: "opening", createdAt: at}
			fresh = true
			_, err = tx.ExecContext(ctx, "INSERT INTO stripe_checkouts(id,user_uuid,plan_id,plan_name,price_amount,price_currency,price_every,first_payment_at,return_url,expires_at,customer,replaces,created_at,updated_at) VALUES(?,?,?,?,?,?,?,nullif(?,0),?,?,nullif(?,''),nullif(?,''),?,?)",
				saved.id, user, p.ID, p.Name, saved.price.Amount, saved.price.Currency, saved.price.Every, saved.firstPayment, saved.returnURL, saved.expiresAt, saved.customer, saved.replaces, at, at)
			return err
		})
		if err != nil {
			return "", err
		}
		if fresh || saved.state == "opening" {
			page, err := client.OpenCheckout(ctx, saved.request())
			a.noteStripeAnswer(ctx, settings, err)
			if err != nil {
				var refusal *stripe.Refusal
				if errors.As(err, &refusal) || errors.Is(err, stripe.ErrNotFound) {
					a.logger.Warn("Stripe refused a payment page", "error", err)
					err = errors.Join(err, a.closeCheckout(ctx, saved.id, "expired"))
				}
				return "", err
			}
			return page.URL, a.store.write(ctx, func(tx *sql.Tx) error {
				_, err := tx.ExecContext(ctx, "UPDATE stripe_checkouts SET state='open',session_id=?,url=?,updated_at=? WHERE id=? AND state='opening'", page.ID, page.URL, utcTimestamp(time.Now()), saved.id)
				return err
			})
		}
		// They were here before: see what became of that page first.
		state, err := a.readCheckout(ctx, client, saved)
		a.noteStripeAnswer(ctx, settings, err)
		switch {
		case err != nil:
			return "", err
		case state == "complete":
			return "", errPaymentConfirming
		case state == "expired":
			continue
		case saved.usable(p, terms, time.Now()):
			return saved.url, nil
		}
		var refusal *stripe.Refusal
		if err := client.ExpireCheckout(ctx, saved.session); err != nil && !errors.As(err, &refusal) {
			return "", err
		}
		// Whether it was paid in the meantime shows on the next turn.
		if state, err = a.readCheckout(ctx, client, saved); err != nil {
			return "", err
		}
		if state == "complete" {
			return "", errPaymentConfirming
		}
	}
	return "", stripe.ErrUnavailable
}

func (a *App) closeCheckout(ctx context.Context, id, state string) error {
	return a.store.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE stripe_checkouts SET state=?,updated_at=? WHERE id=? AND state IN ('opening','open')", state, utcTimestamp(time.Now()), id)
		return err
	})
}

// checkCheckout serves POST /api/account/subscription/checkout/check: someone
// came back from the payment page, so MUM looks whether they paid.
func (a *App) checkCheckout(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	var in struct{}
	if !decodeStrictBody(w, r, &in) || !a.paymentAllowed(w, actor.UUID) {
		return
	}
	var out ownSubscription
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		ctx := r.Context()
		if err := accountPreferenceAuthority(ctx, tx, actor.UUID, bearer(r)); err != nil {
			return err
		}
		now := utcTimestamp(time.Now())
		if _, err := tx.ExecContext(ctx, "UPDATE stripe_checkouts SET returned_at=?,updated_at=? WHERE user_uuid=? AND state='open'", now, now, actor.UUID); err != nil {
			return err
		}
		var err error
		out, err = readOwnSubscription(ctx, tx, actor.UUID)
		return err
	})
	if err != nil {
		stripeError(w, err)
		return
	}
	a.wakeStripe()
	respond(w, 200, out)
}

// openPortal serves POST /api/account/subscription/portal: opens the page at
// Stripe where someone changes their card, sees their invoices or cancels.
func (a *App) openPortal(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	var in struct{}
	if !decodeStrictBody(w, r, &in) || !a.paymentAllowed(w, actor.UUID) {
		return
	}
	ctx := r.Context()
	var customer string
	tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err == nil {
		defer tx.Rollback()
		if err = accountPreferenceAuthority(ctx, tx, actor.UUID, bearer(r)); err == nil {
			err = tx.QueryRowContext(ctx, "SELECT customer FROM stripe_subscriptions WHERE user_uuid=? AND closed_at IS NULL ORDER BY member_id IS NULL,created_at DESC LIMIT 1", actor.UUID).Scan(&customer)
		}
		_ = tx.Rollback()
	}
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	if err != nil {
		stripeError(w, err)
		return
	}
	client, settings, err := a.stripeClient(ctx)
	if err != nil {
		stripeError(w, err)
		return
	}
	address, err := client.OpenPortal(ctx, customer, settings.portal, returnAddress(r)+"&payment=changed")
	a.noteStripeAnswer(ctx, settings, err)
	if err != nil {
		stripeError(w, err)
		return
	}
	respond(w, 200, map[string]any{"url": address})
}

// checkPortal serves POST /api/account/subscription/portal/check: someone came
// back from managing their payments, so MUM reads what they changed.
func (a *App) checkPortal(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	var in struct{}
	if !decodeStrictBody(w, r, &in) || !a.paymentAllowed(w, actor.UUID) {
		return
	}
	if err := a.readOwnPayments(r.Context(), actor.UUID, bearer(r)); err != nil {
		stripeError(w, err)
		return
	}
	var out ownSubscription
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err == nil {
		defer tx.Rollback()
		if err = accountPreferenceAuthority(r.Context(), tx, actor.UUID, bearer(r)); err == nil {
			out, err = readOwnSubscription(r.Context(), tx, actor.UUID)
		}
	}
	if err != nil {
		stripeError(w, err)
		return
	}
	respond(w, 200, out)
}

// readOwnPayments brings the subscription someone pays for their plan with up
// to date. Without one there is nothing to read.
func (a *App) readOwnPayments(ctx context.Context, user, access string) error {
	tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := accountPreferenceAuthority(ctx, tx, user, access); err != nil {
		return err
	}
	var row stripeSubscriptionRow
	err = tx.QueryRowContext(ctx, "SELECT id,member_id,cancel_wanted_at IS NOT NULL,credit FROM stripe_subscriptions WHERE user_uuid=? AND member_id IS NOT NULL AND closed_at IS NULL", user).Scan(&row.id, &row.member, &row.cancelWanted, &row.credit)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := tx.Rollback(); err != nil {
		return err
	}
	client, settings, err := a.stripeClient(ctx)
	if err != nil {
		return err
	}
	err = a.readStripeSubscription(ctx, client, row)
	a.noteStripeAnswer(ctx, settings, err)
	return err
}
