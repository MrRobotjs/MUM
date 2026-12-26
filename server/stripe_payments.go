package main

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"time"

	"app/server/stripe"
)

// Following payments. MUM asks Stripe about every open payment page and
// subscription itself, so it needs no address Stripe can reach. A subscription
// is read every few minutes and right after its paid time runs out. While one
// is open its member stays on the plan, whatever the dates say: access only
// ends once Stripe has confirmed that nothing is charged any more. When Stripe
// can't be reached nobody loses anything.

const (
	stripeEvery = 30 * time.Second
	// How often someone's payment is looked for right after they came back,
	// and for how long.
	stripeReturnedEvery = 3 * time.Second
	stripeReturnedFor   = 2 * time.Minute
	stripeCheckoutEvery = time.Minute
	stripeReadEvery     = 15 * time.Minute
	stripeReadSoon      = time.Minute
	// Most subscriptions read in one go, and how many may fail in a row.
	stripeReadMost  = 50
	stripeMayFail   = 3
	noticePaidWrong = "SUBSCRIPTION_PAYMENT_PROBLEM"
)

func (a *App) runStripeLoop(ctx context.Context) {
	for {
		if err := a.checkStripe(ctx); err != nil && ctx.Err() == nil {
			a.logger.Warn("Could not check payments at Stripe", "code", strconv.Quote(consoleErrorCode(err)))
		}
		wait := stripeEvery
		var returned bool
		if err := a.store.reader.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM stripe_checkouts WHERE state='open' AND returned_at>?)", utcTimestamp(time.Now().Add(-stripeReturnedFor))).Scan(&returned); err == nil && returned {
			wait = stripeReturnedEvery
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-a.scheduler.stripeWake:
			timer.Stop()
		case <-timer.C:
		}
	}
}

// wakeStripe looks for payments now instead of at the next turn.
func (a *App) wakeStripe() {
	select {
	case a.scheduler.stripeWake <- struct{}{}:
	default:
	}
}

// checkStripe reads every payment page and subscription that is due, and then
// goes on with the sign-ups that were paid for.
func (a *App) checkStripe(ctx context.Context) error {
	return errors.Join(a.readStripe(ctx), a.followSignUps(ctx, time.Now()))
}

func (a *App) readStripe(ctx context.Context) error {
	now := time.Now()
	// A page whose address was never given out can't have been paid on.
	if err := a.dropLostCheckouts(ctx, now); err != nil {
		return err
	}
	checkouts, err := a.dueCheckouts(ctx, now)
	if err != nil {
		return err
	}
	subscriptions, err := a.dueStripeSubscriptions(ctx, now)
	if err != nil || len(checkouts) == 0 && len(subscriptions) == 0 {
		return err
	}
	client, settings, err := a.stripeClient(ctx)
	if errors.Is(err, errStripeOff) || errors.Is(err, errStripeKeyLost) {
		return nil
	}
	if err != nil {
		return err
	}
	failed := 0
	// goOn notes an answer and says whether to ask for the next one.
	goOn := func(err error) bool {
		a.noteStripeAnswer(ctx, settings, err)
		if err == nil {
			failed = 0
			return ctx.Err() == nil
		}
		if failed++; ctx.Err() == nil && !errors.Is(err, stripe.ErrUnavailable) && !errors.Is(err, stripe.ErrKeyRefused) && !errors.Is(err, stripe.ErrPermission) {
			a.logger.Warn("Could not follow a payment at Stripe", "error", err)
		}
		return ctx.Err() == nil && failed < stripeMayFail && !errors.Is(err, stripe.ErrKeyRefused)
	}
	for _, c := range checkouts {
		if _, err := a.readCheckout(ctx, client, c); !goOn(err) {
			return ctx.Err()
		}
	}
	for _, s := range subscriptions {
		if err := a.readStripeSubscription(ctx, client, s); !goOn(err) {
			return ctx.Err()
		}
	}
	return nil
}

func (a *App) dropLostCheckouts(ctx context.Context, now time.Time) error {
	var lost bool
	if err := a.store.reader.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM stripe_checkouts WHERE state='opening' AND expires_at<=?)", now.Unix()).Scan(&lost); err != nil || !lost {
		return err
	}
	return a.store.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE stripe_checkouts SET state='expired',updated_at=? WHERE state='opening' AND expires_at<=?", utcTimestamp(now), now.Unix())
		return err
	})
}

func (a *App) dueCheckouts(ctx context.Context, now time.Time) ([]stripeCheckout, error) {
	rows, err := a.store.reader.QueryContext(ctx, "SELECT "+stripeCheckoutColumns+` FROM stripe_checkouts WHERE state='open' AND (read_at IS NULL OR read_at<=?1 OR returned_at>?2 AND read_at<=?3) ORDER BY coalesce(read_at,'') LIMIT 50`,
		utcTimestamp(now.Add(-stripeCheckoutEvery)), utcTimestamp(now.Add(-stripeReturnedFor)), utcTimestamp(now.Add(-stripeReturnedEvery/2)))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var due []stripeCheckout
	for rows.Next() {
		c, err := scanStripeCheckout(rows)
		if err != nil {
			return nil, err
		}
		due = append(due, c)
	}
	return due, rows.Err()
}

// readCheckout asks Stripe what became of a payment page, and puts who paid on
// their plan.
func (a *App) readCheckout(ctx context.Context, client *stripe.Client, c stripeCheckout) (string, error) {
	page, err := client.Checkout(ctx, c.session)
	if errors.Is(err, stripe.ErrNotFound) && time.Now().Unix() > c.expiresAt {
		return "expired", a.closeCheckout(ctx, c.id, "expired")
	}
	var paid stripe.Subscription
	if err == nil && page.Status == "complete" {
		paid, err = client.Subscription(ctx, page.Subscription)
	}
	if err != nil {
		return "", errors.Join(err, a.store.write(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, "UPDATE stripe_checkouts SET read_at=? WHERE id=?", utcTimestamp(time.Now()), c.id)
			return err
		}))
	}
	switch page.Status {
	case "complete":
		return page.Status, a.settleCheckout(ctx, c, paid)
	case "expired":
		return page.Status, a.closeCheckout(ctx, c.id, "expired")
	}
	return page.Status, a.store.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE stripe_checkouts SET read_at=? WHERE id=?", utcTimestamp(time.Now()), c.id)
		return err
	})
}

// settleCheckout puts someone who paid on the plan. When that isn't possible
// the subscription is cancelled and the administrators are told, because only
// they can give the money back.
func (a *App) settleCheckout(ctx context.Context, c stripeCheckout, paid stripe.Subscription) error {
	var run planAccessRun
	err := a.store.write(ctx, func(tx *sql.Tx) error {
		run = planAccessRun{}
		now := time.Now()
		at := utcTimestamp(now)
		result, err := tx.ExecContext(ctx, "UPDATE stripe_checkouts SET state='done',read_at=?1,updated_at=?1 WHERE id=?2 AND state='open'", at, c.id)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n == 0 {
			return err
		}
		if c.job != "" {
			return paidSignUp(ctx, tx, c, paid, at)
		}
		member, gives, err := payingMembership(ctx, tx, c, now)
		if err != nil {
			return err
		}
		if member != 0 {
			if err := takeOverPayments(ctx, tx, c, member, at); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO stripe_subscriptions(id,checkout_id,user_uuid,member_id,customer,status,created_at,updated_at) VALUES(?,?,?,nullif(?,0),?,?,?,?)",
			paid.ID, c.id, c.user, member, paid.Customer, paid.Status, at, at); err != nil {
			return err
		}
		if member == 0 {
			if _, err := tx.ExecContext(ctx, "UPDATE stripe_checkouts SET state='refused' WHERE id=?", c.id); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, "UPDATE stripe_subscriptions SET cancel_wanted_at=? WHERE id=?", at, paid.ID); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, "INSERT INTO admin_notifications(notification_type,audience,checkout_id,occurred_at) VALUES(?,'administrators',?,?)", noticePaidWrong, c.id, at)
			return err
		}
		if err := applyStripeStatus(ctx, tx, stripeSubscriptionRow{id: paid.ID, member: member}, paid, now); err != nil {
			return err
		}
		if err := auditDetails(ctx, tx, "", "plan_member.paid", map[string]any{"user_uuid": c.user, "plan": c.plan, "plan_name": c.planName}); err != nil || !gives {
			return err
		}
		p, err := readPlan(ctx, tx, c.plan)
		if err != nil {
			return err
		}
		if err := queuePlanAccess(ctx, tx, member, p); err != nil {
			return err
		}
		if run, err = a.claimPlanGiving(ctx, tx, member); err != nil {
			return err
		}
		return notifyAboutMember(ctx, tx, member, noticeSubscriptionStarted, now)
	})
	if err != nil {
		return err
	}
	if run.member != 0 {
		a.startPlanRun(run)
	}
	a.wakeStripe()
	return nil
}

// payingMembership finds or makes the membership a payment is for. It returns
// 0 when the person can't be on the plan, and whether the plan's access still
// has to be given.
func payingMembership(ctx context.Context, tx *sql.Tx, c stripeCheckout, now time.Time) (member int64, gives bool, err error) {
	p, err := readPlan(ctx, tx, c.plan)
	if err != nil {
		return 0, false, err
	}
	stopped, err := stoppedPlans(ctx, tx, c.user)
	if err != nil {
		return 0, false, err
	}
	if slices.Contains(stopped, p.ID) {
		return 0, false, nil
	}
	// Their place was held while they paid.
	p.MaxMembers = nil
	if err := checkMayJoin(ctx, tx, c.user, p); errors.Is(err, errMemberNotAllowed) || errors.Is(err, ErrNotFound) {
		return 0, false, nil
	} else if err != nil {
		return 0, false, err
	}
	var on int64
	var working, current, over, lifetime, free, byStripe bool
	var pays string
	err = tx.QueryRowContext(ctx, `SELECT m.id,m.plan_id,m.run_token IS NOT NULL,`+currentMembershipSQL+`,m.access_ended_at IS NOT NULL,m.ends_at IS NULL,mp.price_amount IS NULL,m.by_stripe,coalesce(s.id,'')
	 FROM plan_members m JOIN plans mp ON mp.id=m.plan_id LEFT JOIN stripe_subscriptions s ON s.member_id=m.id AND s.closed_at IS NULL WHERE m.user_uuid=? AND m.ended_at IS NULL`, c.user).
		Scan(&member, &on, &working, &current, &over, &lifetime, &free, &byStripe, &pays)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, false, err
	}
	if err != nil || over && on != p.ID {
		member, err = joinOrChange(ctx, tx, joiningMember{user: c.user, plan: p, every: c.price.Every}, now)
		return member, true, err
	}
	// Someone who already pays can only change what this page replaces.
	if (byStripe || pays != "") && pays != c.replaces || lifetime && (on == p.ID || !free) {
		return 0, false, nil
	}
	if on == p.ID && current {
		return member, false, nil
	}
	if working {
		// Their access is being changed right now; this waits until it's done.
		return 0, false, errMemberBusy
	}
	if on != p.ID {
		member, err = joinOrChange(ctx, tx, joiningMember{user: c.user, plan: p, every: c.price.Every}, now)
	}
	return member, true, err
}

// takeOverPayments has a new subscription pay for a membership instead of the
// one it replaces, which is then cancelled with credit for its unused time.
func takeOverPayments(ctx context.Context, tx *sql.Tx, c stripeCheckout, member int64, at string) error {
	if c.replaces != "" {
		if _, err := tx.ExecContext(ctx, "UPDATE stripe_subscriptions SET member_id=NULL,cancel_wanted_at=?1,credit=1,try_at=NULL,updated_at=?1 WHERE id=?2 AND user_uuid=?3 AND closed_at IS NULL", at, c.replaces, c.user); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, "UPDATE plan_members SET price_amount=?,price_currency=?,price_every=?,moves_at_end=0 WHERE id=?", c.price.Amount, c.price.Currency, c.price.Every, member)
	return err
}

// stripeSubscriptionRow is what MUM keeps about a subscription.
type stripeSubscriptionRow struct {
	id string
	// member is 0 when the person couldn't be put on the plan.
	member       int64
	cancelWanted bool
	// credit is set when another subscription replaced this one, so its unused
	// time is credited.
	credit bool
}

func (a *App) dueStripeSubscriptions(ctx context.Context, now time.Time) ([]stripeSubscriptionRow, error) {
	rows, err := a.store.reader.QueryContext(ctx, "SELECT id,coalesce(member_id,0),cancel_wanted_at IS NOT NULL,credit FROM stripe_subscriptions WHERE closed_at IS NULL AND (try_at IS NULL OR try_at<=?) ORDER BY coalesce(try_at,''),id LIMIT ?", utcTimestamp(now), stripeReadMost)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var due []stripeSubscriptionRow
	for rows.Next() {
		var s stripeSubscriptionRow
		if err := rows.Scan(&s.id, &s.member, &s.cancelWanted, &s.credit); err != nil {
			return nil, err
		}
		due = append(due, s)
	}
	return due, rows.Err()
}

// readStripeSubscription brings one subscription up to date, and cancels it
// when MUM decided to. Someone who paid just in time keeps the plan.
func (a *App) readStripeSubscription(ctx context.Context, client *stripe.Client, row stripeSubscriptionRow) error {
	s, err := client.Subscription(ctx, row.id)
	if err == nil && !stripeClosed(s.Status) && (s.Status == "paused" || row.cancelWanted && (row.member == 0 || !stripePaid(s.Status))) {
		s, err = client.CancelSubscription(ctx, row.id, row.credit && s.Status == "active")
	}
	if errors.Is(err, stripe.ErrNotFound) {
		// Nobody's access depends on one without a member.
		return a.store.write(ctx, func(tx *sql.Tx) error {
			now := time.Now()
			_, err := tx.ExecContext(ctx, "UPDATE stripe_subscriptions SET missing=1,read_at=?1,try_at=?2,closed_at=iif(member_id IS NULL,?1,NULL),updated_at=?1 WHERE id=?3 AND closed_at IS NULL", utcTimestamp(now), utcTimestamp(now.Add(stripeReadEvery)), row.id)
			return err
		})
	}
	if err != nil {
		return errors.Join(err, a.store.write(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, "UPDATE stripe_subscriptions SET try_at=? WHERE id=? AND closed_at IS NULL", utcTimestamp(time.Now().Add(stripeReadSoon)), row.id)
			return err
		}))
	}
	if err := a.store.write(ctx, func(tx *sql.Tx) error { return applyStripeStatus(ctx, tx, row, s, time.Now()) }); err != nil {
		return err
	}
	if stripeClosed(s.Status) {
		a.wakePlanEndings()
	}
	return nil
}

func stripePaid(status string) bool { return status == "active" || status == "trialing" }

func stripeClosed(status string) bool { return status == "canceled" || status == "incomplete_expired" }

// applyStripeStatus saves what Stripe says about a subscription and what it
// means for the member.
func applyStripeStatus(ctx context.Context, tx *sql.Tx, row stripeSubscriptionRow, s stripe.Subscription, now time.Time) error {
	at := utcTimestamp(now)
	next := now.Add(stripeReadEvery)
	if after := s.PeriodEnd.Add(stripeReadSoon); after.After(now) && after.Before(next) {
		next = after
	}
	cancels := ""
	if !s.CancelsAt.IsZero() {
		cancels = utcTimestamp(s.CancelsAt)
	}
	result, err := tx.ExecContext(ctx, `UPDATE stripe_subscriptions SET status=?1,cancels_at=nullif(?2,''),missing=0,read_at=?3,try_at=?4,closed_at=iif(?5,?3,NULL),
	 cancel_wanted_at=iif(?6 AND member_id IS NOT NULL,NULL,cancel_wanted_at),updated_at=?3 WHERE id=?7 AND closed_at IS NULL`,
		s.Status, cancels, at, utcTimestamp(next), stripeClosed(s.Status), stripePaid(s.Status), row.id)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 || row.member == 0 {
		return err
	}
	var trial, byStripe, due bool
	var ends string
	err = tx.QueryRowContext(ctx, "SELECT trial,by_stripe,grace_ends_at IS NOT NULL,coalesce(ends_at,'') FROM plan_members WHERE id=? AND ended_at IS NULL", row.member).Scan(&trial, &byStripe, &due, &ends)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	switch {
	case stripePaid(s.Status):
		until := utcTimestamp(s.PeriodEnd)
		trial = trial && s.Status == "trialing"
		if byStripe && !due && ends == until {
			_, err := tx.ExecContext(ctx, "UPDATE plan_members SET trial=?,moves_at_end=iif(?,0,moves_at_end) WHERE id=?", trial, cancels == "", row.member)
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE plan_members SET by_stripe=1,ends_at=?,trial=?,reminded_at=NULL,grace_ends_at=NULL,held_at=NULL,end_approved=0,ending_at=NULL,try_end_at=NULL,access_ended_at=NULL,
		 moves_at_end=iif(?,0,moves_at_end),revision=revision+1,updated_at=? WHERE id=?`, until, trial, cancels == "", at, row.member); err != nil {
			return err
		}
		return errors.Join(resolveMemberNotices(ctx, tx, row.member), resolveHeldNotice(ctx, tx))
	case stripeClosed(s.Status):
		// What they paid for stays until it runs out; then there is no grace
		// period, because nothing is due any more.
		_, err := tx.ExecContext(ctx, "UPDATE plan_members SET by_stripe=0,grace_ends_at=coalesce(grace_ends_at,ends_at),revision=revision+1,updated_at=? WHERE id=?", at, row.member)
		return err
	case s.Status == "past_due" || s.Status == "unpaid":
		if byStripe && due {
			return nil
		}
		settings, err := readSubscriptionSettings(ctx, tx)
		if err != nil {
			return err
		}
		grace := now.AddDate(0, 0, settings.GraceDays)
		if _, err := tx.ExecContext(ctx, `UPDATE plan_members SET by_stripe=1,trial=0,ends_at=iif(julianday(ends_at)<julianday(?1),ends_at,?1),grace_ends_at=?2,revision=revision+1,updated_at=?1 WHERE id=?3`, at, utcTimestamp(grace), row.member); err != nil {
			return err
		}
		if err := resolveMemberNotices(ctx, tx, row.member); err != nil {
			return err
		}
		return errors.Join(notifyMember(ctx, tx, row.member, noticeSubscriptionDue, now), notifyAboutMember(ctx, tx, row.member, noticeSubscriptionDue, now))
	case !byStripe:
		_, err := tx.ExecContext(ctx, "UPDATE plan_members SET by_stripe=1,revision=revision+1,updated_at=? WHERE id=?", at, row.member)
		return err
	}
	return nil
}

// cancelUnpaid has the subscriptions cancelled whose members' grace period is
// over. Their access ends once Stripe has confirmed it.
func cancelUnpaid(ctx context.Context, tx *sql.Tx, now time.Time) (bool, error) {
	at := utcTimestamp(now)
	const due = `ended_at IS NULL AND by_stripe=1 AND (held_at IS NULL OR end_approved=1) AND julianday(grace_ends_at)<=julianday(?1)`
	result, err := tx.ExecContext(ctx, `UPDATE stripe_subscriptions SET cancel_wanted_at=?1,try_at=NULL,updated_at=?1 WHERE closed_at IS NULL AND cancel_wanted_at IS NULL
	 AND member_id IN (SELECT id FROM plan_members WHERE `+due+`)`, at)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	if err != nil || n == 0 {
		return false, err
	}
	_, err = tx.ExecContext(ctx, "UPDATE plan_members SET ending_at=?1,held_at=NULL WHERE ending_at IS NULL AND "+due, at)
	return true, err
}

// cancelMemberPayments stops the payments of a member an administrator is
// ending or removing, before anything is taken from them. It returns the
// subscription that was cancelled, or nothing.
func (a *App) cancelMemberPayments(ctx context.Context, actor, access string, member, revision int64) (string, error) {
	tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if err := notificationAuthority(ctx, tx, actor, access); err != nil {
		return "", err
	}
	if _, err := memberChange(ctx, tx, member, revision); err != nil {
		return "", err
	}
	var id string
	err = tx.QueryRowContext(ctx, "SELECT id FROM stripe_subscriptions WHERE member_id=? AND closed_at IS NULL", member).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if err := tx.Rollback(); err != nil {
		return "", err
	}
	client, settings, err := a.stripeClient(ctx)
	if err != nil {
		return "", err
	}
	_, err = client.CancelSubscription(ctx, id, false)
	if errors.Is(err, stripe.ErrNotFound) {
		// Cancelled before, or gone from Stripe: then nothing is charged.
		var s stripe.Subscription
		if s, err = client.Subscription(ctx, id); errors.Is(err, stripe.ErrNotFound) {
			err = nil
		} else if err == nil && !stripeClosed(s.Status) {
			err = stripe.ErrUnavailable
		}
	}
	a.noteStripeAnswer(ctx, settings, err)
	return id, err
}

// stopMember notes that an administrator took someone off their plan, and
// closes the subscription that was cancelled for it. One that came up in the
// meantime has to be cancelled first.
func stopMember(ctx context.Context, tx *sql.Tx, member int64, cancelled, at string) error {
	if err := closeMemberPayments(ctx, tx, member, cancelled, at); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "UPDATE plan_members SET stopped=1 WHERE id=?", member)
	return err
}

func closeMemberPayments(ctx context.Context, tx *sql.Tx, member int64, cancelled, at string) error {
	if cancelled != "" {
		if _, err := tx.ExecContext(ctx, "UPDATE stripe_subscriptions SET status='canceled',closed_at=?1,updated_at=?1 WHERE id=?2 AND closed_at IS NULL", at, cancelled); err != nil {
			return err
		}
	}
	var open bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM stripe_subscriptions WHERE member_id=? AND closed_at IS NULL)", member).Scan(&open); err != nil {
		return err
	}
	if open {
		return errMemberChanged
	}
	_, err := tx.ExecContext(ctx, "UPDATE plan_members SET by_stripe=0 WHERE id=?", member)
	return err
}

// openCheckoutPage is true while someone has a payment page open.
func openCheckoutPage(ctx context.Context, tx *sql.Tx, user string) (bool, error) {
	var open bool
	err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM stripe_checkouts WHERE user_uuid=? AND state IN ('opening','open'))", user).Scan(&open)
	return open, err
}

// openPayment is true while someone pays through Stripe or has a payment page
// open.
func openPayment(ctx context.Context, tx *sql.Tx, user string) (bool, error) {
	var open bool
	err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM stripe_subscriptions WHERE user_uuid=?1 AND closed_at IS NULL) OR EXISTS(SELECT 1 FROM stripe_checkouts WHERE user_uuid=?1 AND state IN ('opening','open'))", user).Scan(&open)
	return open, err
}
