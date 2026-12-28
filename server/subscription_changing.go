package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"time"

	"app/server/stripe"
)

// Changing plans. The new membership takes over what the one before gave, so
// everything both plans include stays as it is: what is missing is given
// first, and then only what the plan before gave and this one doesn't is
// taken back.
//
// Someone who moves to a free plan keeps the time they have, and moves when it
// runs out. Whoever came from a free plan without an end goes back to it when
// the plan they changed to ends.

var (
	errPaidAhead     = errors.New("the person has time left that they paid for by hand")
	errOtherCurrency = errors.New("the plans are priced in different currencies")
	errSamePlan      = errors.New("the member is already on this plan")
	errNoYearlyPrice = errors.New("the plan has no such price")
	// These need a call to Stripe before the change can be saved.
	errCancelAtEnd = errors.New("the payments have to stop at the end of the paid time first")
	errCancelNow   = errors.New("the payments have to be cancelled first")
)

// priceFor is what the plan costs every month or year, or nil when it can't be
// paid that way. Without a period it is the plan's own price.
func (p plan) priceFor(every string) *planPrice {
	if p.Price == nil || every == "" || every == p.Price.Every {
		return p.Price
	}
	if every == "year" && p.YearAmount != nil {
		return &planPrice{*p.YearAmount, p.Price.Currency, "year"}
	}
	return nil
}

// heldPlan is the plan someone is on or was on last, as far as it decides
// which plans they can change to.
type heldPlan struct {
	// planID is 0 when they never were on a plan.
	planID int64
	// current is set while they are on it, and leaving while their access is
	// still being taken.
	current, leaving bool
	// lifetime is set when it has no end, and free when the plan has no price.
	lifetime, free, trial bool
	// due is set while a payment is missing.
	due bool
	// subscription is the open subscription at Stripe that pays for it.
	byStripe                       bool
	subscription, customer, status string
	missing, cancelled             bool
	every, currency                string
	endsAt                         string
	next                           int64
	movesAtEnd                     bool
}

func readHeldPlan(ctx context.Context, q queryRower, user string) (heldPlan, error) {
	var h heldPlan
	err := q.QueryRowContext(ctx, `SELECT m.plan_id,`+currentMembershipSQL+`,m.access_ended_at IS NULL,m.ends_at IS NULL,p.price_amount IS NULL,m.trial,m.grace_ends_at IS NOT NULL AND julianday(m.ends_at)<=julianday('now'),
	 m.by_stripe,coalesce(s.id,''),coalesce(s.customer,''),coalesce(s.status,''),coalesce(s.missing,0),s.cancels_at IS NOT NULL,coalesce(m.price_every,''),coalesce(m.price_currency,''),coalesce(m.ends_at,''),coalesce(m.next_plan_id,0),m.moves_at_end
	 FROM plan_members m JOIN plans p ON p.id=m.plan_id LEFT JOIN stripe_subscriptions s ON s.member_id=m.id AND s.closed_at IS NULL WHERE m.user_uuid=? AND m.ended_at IS NULL`, user).
		Scan(&h.planID, &h.current, &h.leaving, &h.lifetime, &h.free, &h.trial, &h.due, &h.byStripe, &h.subscription, &h.customer, &h.status, &h.missing, &h.cancelled, &h.every, &h.currency, &h.endsAt, &h.next, &h.movesAtEnd)
	if errors.Is(err, sql.ErrNoRows) {
		return h, nil
	}
	h.leaving = h.leaving && !h.current
	return h, err
}

// left is when the time they have runs out, or nothing when none is left. A
// free plan and a missed payment leave nothing to lose.
func (h heldPlan) left(now time.Time) (time.Time, bool) {
	if !h.current || h.free || h.lifetime || h.due {
		return time.Time{}, false
	}
	ends, err := time.Parse(time.RFC3339, h.endsAt)
	return ends, err == nil && ends.After(now)
}

// paidAhead is true while they have time left that was paid for outside
// Stripe, which nobody could credit them.
func (h heldPlan) paidAhead(now time.Time) bool {
	_, left := h.left(now)
	return left && !h.byStripe && !h.trial
}

// keepsForLife is true when they have a plan with a price for life.
func (h heldPlan) keepsForLife() bool { return h.current && h.lifetime && !h.free }

// moving is the plan they asked to move to when their time runs out, or 0.
func (h heldPlan) moving() int64 {
	if !h.current || !h.movesAtEnd || h.byStripe && !h.cancelled {
		return 0
	}
	return h.next
}

// backTo is the plan someone goes back to when the one they change to ends: a
// free one without an end.
func backTo(ctx context.Context, tx *sql.Tx, member int64) (int64, error) {
	var back sql.NullInt64
	err := tx.QueryRowContext(ctx, "SELECT CASE WHEN p.price_amount IS NOT NULL THEN m.next_plan_id WHEN p.length_days IS NULL AND p.archived_at IS NULL THEN p.id END FROM plan_members m JOIN plans p ON p.id=m.plan_id WHERE m.id=?", member).Scan(&back)
	return back.Int64, err
}

// changePlan ends one membership and makes the next. The access moves along,
// and has to be claimed for giving afterwards.
func changePlan(ctx context.Context, tx *sql.Tx, from int64, j joiningMember, now time.Time) (int64, error) {
	var busy, endsAll bool
	if err := tx.QueryRowContext(ctx, "SELECT run_token IS NOT NULL,ends_all_access FROM plan_members WHERE id=? AND ended_at IS NULL", from).Scan(&busy, &endsAll); err != nil {
		return 0, err
	}
	if busy {
		return 0, errMemberBusy
	}
	at := utcTimestamp(now)
	if j.plan.Price != nil {
		var err error
		if j.next, err = backTo(ctx, tx, from); err != nil {
			return 0, err
		}
	}
	if _, err := tx.ExecContext(ctx, "UPDATE plan_members SET ended_at=?1,by_stripe=0,held_at=NULL,next_plan_id=NULL,changed=0,revision=revision+1,updated_at=?1 WHERE id=?2", at, from); err != nil {
		return 0, err
	}
	if err := errors.Join(resolveMemberNotices(ctx, tx, from), resolveHeldNotice(ctx, tx)); err != nil {
		return 0, err
	}
	j.endsAll = j.endsAll || endsAll
	member, err := newPlanMember(ctx, tx, j, now)
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE plan_access SET member_id=?,state='pending',code=NULL,updated_at=? WHERE member_id=? AND (state<>'ended' OR turned_off=1)", member, at, from); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE plan_members SET changed=1 WHERE id=?", member); err != nil {
		return 0, err
	}
	return member, queuePlanAccess(ctx, tx, member, j.plan)
}

// joinOrChange puts someone on a plan, from the one they are on if they are.
func joinOrChange(ctx context.Context, tx *sql.Tx, j joiningMember, now time.Time) (int64, error) {
	var from int64
	err := tx.QueryRowContext(ctx, "SELECT id FROM plan_members WHERE user_uuid=? AND ended_at IS NULL AND access_ended_at IS NULL", j.user).Scan(&from)
	if err == nil {
		return changePlan(ctx, tx, from, j, now)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	member, err := newPlanMember(ctx, tx, j, now)
	if err != nil {
		return 0, err
	}
	if err := bringTurnedOffAccess(ctx, tx, member); err != nil {
		return 0, err
	}
	return member, queuePlanAccess(ctx, tx, member, j.plan)
}

// moveToNextPlan puts a member whose time is over on the free plan that comes
// next. It returns 0 when there is none, or it isn't possible any more.
func moveToNextPlan(ctx context.Context, tx *sql.Tx, from int64, now time.Time) (int64, error) {
	var user string
	var next sql.NullInt64
	if err := tx.QueryRowContext(ctx, "SELECT user_uuid,next_plan_id FROM plan_members WHERE id=?", from).Scan(&user, &next); err != nil || !next.Valid {
		return 0, err
	}
	p, err := readPlan(ctx, tx, next.Int64)
	if err != nil {
		return 0, err
	}
	if p.Price != nil || p.ArchivedAt != nil {
		return 0, nil
	}
	// It was promised to them, so a full plan takes them too.
	p.MaxMembers = nil
	if err := checkMayJoin(ctx, tx, user, p); errors.Is(err, errMemberNotAllowed) || errors.Is(err, ErrNotFound) {
		return 0, nil
	} else if err != nil {
		return 0, err
	}
	member, err := changePlan(ctx, tx, from, joiningMember{user: user, plan: p}, now)
	if err != nil {
		return 0, err
	}
	if err := errors.Join(notifyMember(ctx, tx, from, noticeSubscriptionEnded, now), notifyAboutMember(ctx, tx, from, noticeSubscriptionEnded, now)); err != nil {
		return 0, err
	}
	return member, auditDetails(ctx, tx, "", "plan_member.move", map[string]any{"user_uuid": user, "plan": p.ID, "plan_name": p.Name})
}

// takeFormer takes back what only the plan before gave, after the new plan's
// access was given.
func (p planAccessRun) takeFormer(ctx context.Context, servers []planServer) error {
	rows, err := p.app.store.reader.QueryContext(ctx, "SELECT x.server_id,x.state,coalesce(x.code,'') FROM plan_access x JOIN plan_members m ON m.id=x.member_id WHERE m.id=? AND m.changed=1 ORDER BY x.server_id", p.member)
	if err != nil {
		return err
	}
	defer rows.Close()
	type held struct {
		server      int64
		state, code string
	}
	var all []held
	for rows.Next() {
		var h held
		if err := rows.Scan(&h.server, &h.state, &h.code); err != nil {
			return err
		}
		all = append(all, h)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	for _, h := range all {
		at := slices.IndexFunc(servers, func(s planServer) bool { return s.ServerID == h.server })
		var code string
		var err error
		if at < 0 {
			if err := p.setState(ctx, h.server, "working", ""); err != nil {
				return err
			}
			code, err = p.take(ctx, h.server)
		} else if h.state == "given" || h.code == planNoLibrary || h.code == planFixedLibraries {
			code, err = p.takeRest(ctx, servers[at])
		} else {
			// They don't have the new plan's access here yet.
			continue
		}
		if err != nil {
			p.app.logger.Warn("Could not take what the plan before gave", "member", p.member, "server_id", h.server, "error", err)
			code = planInterrupted
		}
		switch {
		case code != "":
			err = p.setState(ctx, h.server, "attention", code)
		case at < 0:
			err = p.setState(ctx, h.server, "ended", "")
		}
		if err != nil {
			return err
		}
	}
	return p.write(ctx, func(tx *sql.Tx) error {
		// Only an account that was turned off is still needed, to turn it on
		// again with a later plan.
		_, err := tx.ExecContext(ctx, "DELETE FROM plan_access WHERE member_id=? AND state='ended' AND turned_off=0", p.member)
		return err
	})
}

// takeRest takes back what the plan before gave on a server that is also part
// of the new plan.
func (p planAccessRun) takeRest(ctx context.Context, s planServer) (string, error) {
	var given planGiven
	stuck := false
	for range 4 {
		row, err := p.row(ctx, s.ServerID)
		if err != nil {
			return "", err
		}
		given = row.given
		account, found, err := p.takenAccount(ctx, row)
		if err != nil {
			return "", err
		}
		if !found || account.keeps() != "" {
			return "", nil
		}
		step, op := account.narrowing(given, s)
		if op.Action == "" {
			stuck = given.AllLibraries && !s.AllLibraries && account.all && changesLibraries(account.kind)
			break
		}
		if code, err := p.change(ctx, s.ServerID, account.uuid, step, op); err != nil || code != "" {
			return code, err
		}
	}
	if stuck {
		return planNoLibrary, nil
	}
	text, err := given.within(s).stored()
	if err != nil {
		return "", err
	}
	return "", p.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE plan_access SET given=? WHERE member_id=? AND server_id=?", text, p.member, s.ServerID)
		return err
	})
}

// within is the part of what was given that a plan includes too.
func (g planGiven) within(s planServer) planGiven {
	g.AllLibraries = g.AllLibraries && s.AllLibraries
	if !s.AllLibraries {
		g.LibraryIDs = commonIDs(g.LibraryIDs, s.LibraryIDs)
	}
	g.AllowDownloads = g.AllowDownloads && s.AllowDownloads
	g.Allow4KTranscode = g.Allow4KTranscode && s.Allow4KTranscode
	g.AllowLiveTV = g.AllowLiveTV && s.AllowLiveTV
	return g
}

// narrowing is the next change that takes back something of what was given
// that the plan doesn't include, or an empty action.
func (c planAccount) narrowing(g planGiven, s planServer) (planStep, editOperationInput) {
	extra := g.without(g.within(s))
	if g.AllLibraries && !s.AllLibraries && c.all && changesLibraries(c.kind) {
		// They go back to the libraries from before, without the ones an
		// earlier plan gave, and keep this plan's.
		own := slices.DeleteFunc(commonIDs(g.before, c.available), func(id string) bool { return slices.Contains(g.LibraryIDs, id) })
		planned := slices.DeleteFunc(commonIDs(s.LibraryIDs, c.available), func(id string) bool { return slices.Contains(own, id) })
		if len(own)+len(planned) == 0 {
			// An empty list isn't a change every server understands.
			return planStep{}, editOperationInput{}
		}
		libraries := slices.Sorted(slices.Values(slices.Concat(own, planned)))
		return planStep{stepNarrow, planGiven{LibraryIDs: planned}}, editOperationInput{Action: "update_libraries", LibraryIDs: libraries}
	}
	extra.AllLibraries = false
	return c.taking(extra)
}

// settleChange ends giving a plan or changing to it once nothing is left to
// do, or says when to go on with it. An invitation alone waits for the person.
func settleChange(ctx context.Context, tx *sql.Tx, member int64) error {
	wait, err := retryPlanAccess(ctx, tx, member)
	if err != nil {
		return err
	}
	if wait > 0 {
		_, err = tx.ExecContext(ctx, `UPDATE plan_members SET try_end_at=?1,changed=1 WHERE id=?2 AND ending_at IS NULL AND (changed=1
		 OR EXISTS(SELECT 1 FROM plan_access x WHERE x.member_id=?2 AND x.state='attention' AND x.code IN (?3,?4,?5,?6)))`,
			utcTimestamp(time.Now().Add(wait)), member, planUnavailable, planBusy, planInterrupted, planUncertain)
		return err
	}
	_, err = tx.ExecContext(ctx, "UPDATE plan_members SET changed=0,try_end_at=NULL WHERE id=? AND changed=1", member)
	return err
}

// goOnChanging claims the members who don't have everything of their plan yet,
// or still have something of the one before.
func (a *App) goOnChanging(ctx context.Context, tx *sql.Tx, now time.Time) ([]planAccessRun, error) {
	due, err := memberIDs(ctx, tx, "SELECT m.id FROM plan_members m WHERE m.changed=1 AND m.run_token IS NULL AND (m.try_end_at IS NULL OR julianday(m.try_end_at)<=julianday(?)) AND "+currentMembershipSQL+" ORDER BY m.id LIMIT 20", utcTimestamp(now))
	if err != nil {
		return nil, err
	}
	var runs []planAccessRun
	for _, id := range due {
		m, err := readPlanMember(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		p, err := readPlan(ctx, tx, m.PlanID)
		if err != nil {
			return nil, err
		}
		if err := queuePlanAccess(ctx, tx, id, p); err != nil {
			return nil, err
		}
		run, err := a.claimPlanGiving(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	return runs, nil
}

// stopOwnPayments has Stripe stop taking someone's payments before they move
// to a free plan: at the end of the time they paid for, or now when a payment
// is missing anyway.
func (a *App) stopOwnPayments(ctx context.Context, user string, now bool) error {
	var row stripeSubscriptionRow
	err := a.store.reader.QueryRowContext(ctx, "SELECT id,member_id FROM stripe_subscriptions WHERE user_uuid=? AND member_id IS NOT NULL AND closed_at IS NULL", user).Scan(&row.id, &row.member)
	if errors.Is(err, sql.ErrNoRows) {
		return errMemberChanged
	}
	if err != nil {
		return err
	}
	client, settings, err := a.stripeClient(ctx)
	if err != nil {
		return err
	}
	var s stripe.Subscription
	if now {
		s, err = client.CancelSubscription(ctx, row.id, false)
	} else {
		s, err = client.CancelAtPeriodEnd(ctx, row.id)
	}
	a.noteStripeAnswer(ctx, settings, err)
	if err != nil {
		return err
	}
	return a.store.write(ctx, func(tx *sql.Tx) error { return applyStripeStatus(ctx, tx, row, s, time.Now()) })
}

// checkMemberChange checks moving a member to another plan. It runs
// before the payments are cancelled and again when the change is saved.
func checkMemberChange(ctx context.Context, tx *sql.Tx, actor, access string, id int64, in memberPlanChange) (planMember, plan, adminRoleHierarchyActor, error) {
	m, _, reach, err := subscriptionChange(ctx, tx, actor, access, id, in.Revision)
	if err != nil {
		return m, plan{}, reach, err
	}
	p, err := readPlan(ctx, tx, in.Plan)
	switch {
	case err != nil:
		return m, p, reach, err
	case p.ID == m.PlanID:
		return m, p, reach, errSamePlan
	case p.Revision != in.PlanRevision:
		return m, p, reach, ErrConflict
	case p.ArchivedAt != nil:
		return m, p, reach, errPlanArchived
	case p.priceFor(in.Every) == nil && in.Every != "":
		return m, p, reach, errNoYearlyPrice
	}
	if open, err := openCheckoutPage(ctx, tx, m.UserUUID); err != nil {
		return m, p, reach, err
	} else if open {
		return m, p, reach, errPersonPaying
	}
	if in.Trial {
		if p.TrialDays == nil {
			return m, p, reach, errNoTrial
		}
		if had, err := hadTrial(ctx, tx, m.UserUUID); err != nil {
			return m, p, reach, err
		} else if had {
			return m, p, reach, errTrialUsed
		}
	}
	return m, p, reach, checkMayJoin(ctx, tx, m.UserUUID, p)
}

type memberPlanChange struct {
	Revision     int64  `json:"revision"`
	Plan         int64  `json:"plan_id"`
	PlanRevision int64  `json:"plan_revision"`
	Every        string `json:"every"`
	ForLife      bool   `json:"for_life"`
	Trial        bool   `json:"trial"`
}

func validEvery(every string) bool { return every == "" || every == "month" || every == "year" }

// changeMemberPlan serves POST /api/plan-members/{member}/change: moves
// someone to another plan now. Payments through Stripe are cancelled first.
func (a *App) changeMemberPlan(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "manage_members")
	if !ok {
		return
	}
	id, ok := pathID(w, r, "member")
	if !ok {
		return
	}
	var in memberPlanChange
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if in.Revision < 1 || in.Plan < 1 || in.PlanRevision < 1 || !validEvery(in.Every) || in.Trial && in.ForLife {
		fail(w, 400, "INVALID_PLAN_MEMBER", "Give the member's revision and a plan with its revision, paid every month or year, as a free trial or for life")
		return
	}
	if err := a.readTx(r.Context(), func(tx *sql.Tx) error {
		_, _, _, err := checkMemberChange(r.Context(), tx, actor.UUID, bearer(r), id, in)
		return err
	}); err != nil {
		stripeError(w, err)
		return
	}
	cancelled, err := a.cancelMemberPayments(r.Context(), actor.UUID, bearer(r), id, in.Revision)
	if err != nil {
		stripeError(w, err)
		return
	}
	token := newUUID()
	var run planAccessRun
	var out planMember
	err = a.store.write(r.Context(), func(tx *sql.Tx) error {
		ctx := r.Context()
		m, p, reach, err := checkMemberChange(ctx, tx, actor.UUID, bearer(r), id, in)
		if err != nil {
			return err
		}
		now := time.Now()
		if err := closeMemberPayments(ctx, tx, id, cancelled, utcTimestamp(now)); err != nil {
			return err
		}
		j := joiningMember{user: m.UserUUID, plan: p, trial: in.Trial, addedBy: actor.UUID, forLife: in.ForLife, token: token, every: in.Every}
		member, err := joinOrChange(ctx, tx, j, now)
		if err != nil {
			return err
		}
		if run, err = a.planGivingRun(ctx, tx, reach, bearer(r), member, token); err != nil {
			return err
		}
		if out, err = changedPlanMember(ctx, tx, member); err != nil {
			return err
		}
		return auditDetails(ctx, tx, actor.UUID, "plan_member.change", map[string]any{"user_uuid": m.UserUUID, "plan": p.ID, "plan_name": p.Name, "from_plan": m.PlanID, "from_plan_name": m.PlanName, "trial": in.Trial, "ends_at": out.EndsAt})
	})
	if err != nil {
		stripeError(w, err)
		return
	}
	a.startPlanRun(run)
	respond(w, 202, out)
}

// readTx runs a read in one snapshot.
func (a *App) readTx(ctx context.Context, read func(*sql.Tx) error) error {
	tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	return read(tx)
}

func hadTrial(ctx context.Context, tx *sql.Tx, user string) (bool, error) {
	var had bool
	err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM plan_members WHERE user_uuid=? AND had_trial=1)", user).Scan(&had)
	return had, err
}
