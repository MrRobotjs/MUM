package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"
)

// Joining a plan without an administrator: someone starts a free plan or a
// free trial on their own account page, or accepts an invitation that carries
// a plan.

const noticeSubscriptionStarted = "SUBSCRIPTION_STARTED"

// Why someone can't start a plan themselves.
const (
	planStartStaff    = "not_allowed"
	planStartOnPlan   = "on_plan"
	planStartHadPlan  = "had_plan"
	planStartHadTrial = "had_trial"
	planStartPaid     = "paid"
	planStartFull     = "full"
	planStartForLife  = "for_life"
	planStartAhead    = "paid_ahead"
	planStartNext     = "next"
)

var (
	errTrialUsed    = errors.New("the person already had a free trial")
	errNoTrial      = errors.New("the plan has no free trial")
	errPlanNotYours = errors.New("the person can't start this plan themselves")
)

// offeredServer is one server of a plan the way its members see it.
type offeredServer struct {
	ServerID         int64    `json:"server_id"`
	ServerName       string   `json:"server_name"`
	Service          string   `json:"service_type"`
	AllLibraries     bool     `json:"all_libraries"`
	Libraries        []string `json:"libraries"`
	AllowDownloads   bool     `json:"allow_downloads"`
	Allow4KTranscode bool     `json:"allow_4k_transcode"`
	AllowLiveTV      bool     `json:"allow_live_tv"`
}

// planOffer is a plan the way its members see it.
type planOffer struct {
	ID                 int64           `json:"id"`
	Revision           int64           `json:"revision"`
	Name               string          `json:"name"`
	Description        string          `json:"description"`
	Price              *planPrice      `json:"price"`
	YearAmount         *int64          `json:"year_amount"`
	LengthDays         *int            `json:"length_days"`
	TrialDays          *int            `json:"trial_days"`
	Servers            []offeredServer `json:"servers"`
	RequestPermissions []string        `json:"request_permissions"`
	RequestLimits      requestLimits   `json:"request_limits"`
}

// offeredPlan is a planOffer someone may be able to start now. Start is
// "free", "trial" or "pay", or empty with Blocked saying why not. StartsAt is
// set when it starts later, once the time they have runs out.
type offeredPlan struct {
	planOffer
	Start    *string `json:"start"`
	StartsAt *string `json:"starts_at"`
	Blocked  *string `json:"blocked"`
}

// ownServerAccess is how far a member's access on one server is.
type ownServerAccess struct {
	ServerID int64   `json:"server_id"`
	State    string  `json:"state"`
	Code     *string `json:"code"`
	URL      *string `json:"url"`
}

type ownMembership struct {
	Plan         planOffer         `json:"plan"`
	Status       string            `json:"status"`
	StartedAt    string            `json:"started_at"`
	EndsAt       *string           `json:"ends_at"`
	AccessEndsAt *string           `json:"access_ends_at"`
	Working      bool              `json:"working"`
	Access       []ownServerAccess `json:"access"`
	// Price is what they pay, or null while they don't.
	Price *planPrice `json:"price"`
	// PayEvery are the periods they can pay for the plan now: the other one
	// while Stripe already takes the payments, or none.
	PayEvery []string `json:"pay_every"`
	// NextPlan is the free plan they move to when this one ends.
	NextPlan *string `json:"next_plan_name"`
	// ByStripe is set while Stripe takes the payments, until CancelsAt when
	// they cancelled it.
	ByStripe  bool    `json:"by_stripe"`
	CancelsAt *string `json:"cancels_at"`
}

// ownPayment is a payment page someone opened and MUM hasn't seen the end of.
type ownPayment struct {
	PlanID   int64  `json:"plan_id"`
	PlanName string `json:"plan_name"`
	// Returned is set once they came back from the page.
	Returned bool `json:"returned"`
}

type ownSubscription struct {
	Enabled bool           `json:"enabled"`
	Member  *ownMembership `json:"member"`
	Payment *ownPayment    `json:"payment"`
	Plans   []offeredPlan  `json:"plans"`
}

// readPlanOffer names the servers and libraries of a plan. A library the
// server no longer has is left out.
func readPlanOffer(ctx context.Context, tx *sql.Tx, p plan) (planOffer, error) {
	out := planOffer{ID: p.ID, Revision: p.Revision, Name: p.Name, Description: p.Description, Price: p.Price, YearAmount: p.YearAmount, LengthDays: p.LengthDays, TrialDays: p.TrialDays,
		Servers: []offeredServer{}, RequestPermissions: p.RequestPermissions, RequestLimits: p.RequestLimits}
	for _, s := range p.Servers {
		o := offeredServer{ServerID: s.ServerID, AllLibraries: s.AllLibraries, Libraries: []string{}, AllowDownloads: s.AllowDownloads, Allow4KTranscode: s.Allow4KTranscode, AllowLiveTV: s.AllowLiveTV}
		if err := tx.QueryRowContext(ctx, "SELECT server_nickname,service_type FROM media_servers WHERE id=?", s.ServerID).Scan(&o.ServerName, &o.Service); err != nil {
			return out, err
		}
		if !s.AllLibraries {
			var err error
			if o.Libraries, err = libraryNames(ctx, tx, s.ServerID, s.LibraryIDs); err != nil {
				return out, err
			}
		}
		out.Servers = append(out.Servers, o)
	}
	return out, nil
}

func libraryNames(ctx context.Context, tx *sql.Tx, server int64, ids []string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, "SELECT external_id,name FROM media_libraries WHERE server_id=? AND is_available=1 ORDER BY id", server)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := []string{}
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		if slices.Contains(ids, id) {
			names = append(names, name)
		}
	}
	return names, rows.Err()
}

// planJoiner is what decides which plans a person can start themselves.
type planJoiner struct {
	staff, hadTrial, payments bool
	held                      heldPlan
	// stopped are the plans an administrator last took them off, which they
	// can't start again by themselves.
	stopped []int64
	// had are the plans they were on before.
	had []int64
}

func readPlanJoiner(ctx context.Context, tx *sql.Tx, user string) (planJoiner, error) {
	var j planJoiner
	err := tx.QueryRowContext(ctx, `SELECT u.kind<>'local' OR `+holdsAdministratorSQL("u.uuid")+` FROM user_accounts u WHERE u.uuid=? AND u.deleted_at IS NULL`, user).Scan(&j.staff)
	if errors.Is(err, sql.ErrNoRows) {
		return j, ErrNotFound
	}
	if err != nil {
		return j, err
	}
	if j.hadTrial, err = hadTrial(ctx, tx, user); err != nil {
		return j, err
	}
	if j.held, err = readHeldPlan(ctx, tx, user); err != nil {
		return j, err
	}
	if j.payments, err = paymentsOpen(ctx, tx); err != nil {
		return j, err
	}
	if j.stopped, err = stoppedPlans(ctx, tx, user); err != nil {
		return j, err
	}
	j.had, err = memberIDs(ctx, tx, "SELECT DISTINCT plan_id FROM plan_members WHERE user_uuid=?", user)
	return j, err
}

// planStart is how a person can start a plan themselves: "free", "trial" or
// "pay", at a later time when that is set, or why they can't.
type planStart struct {
	kind, blocked, at string
}

func (j planJoiner) start(p plan, full bool, now time.Time) planStart {
	switch {
	case j.staff:
		return planStart{blocked: planStartStaff}
	case j.held.leaving:
		return planStart{blocked: planStartOnPlan}
	case j.held.keepsForLife():
		return planStart{blocked: planStartForLife}
	case j.held.moving() == p.ID:
		return planStart{blocked: planStartNext, at: j.held.endsAt}
	}
	had, stopped := slices.Contains(j.had, p.ID), slices.Contains(j.stopped, p.ID)
	if p.Price == nil {
		switch {
		case stopped || had && p.LengthDays != nil:
			return planStart{blocked: planStartHadPlan}
		case full:
			return planStart{blocked: planStartFull}
		}
		if _, left := j.held.left(now); left {
			return planStart{kind: "free", at: j.held.endsAt}
		}
		return planStart{kind: "free"}
	}
	trial := p.TrialDays != nil && !j.hadTrial && !had && (!j.held.current || j.held.free)
	switch {
	case !trial && (!j.payments || stopped):
		switch {
		case had:
			return planStart{blocked: planStartHadPlan}
		case p.TrialDays != nil && j.hadTrial:
			return planStart{blocked: planStartHadTrial}
		}
		return planStart{blocked: planStartPaid}
	case !trial && j.held.paidAhead(now):
		return planStart{blocked: planStartAhead}
	case !trial && j.held.byStripe && j.held.currency != p.Price.Currency:
		return planStart{blocked: planStartPaid}
	case full:
		return planStart{blocked: planStartFull}
	case trial:
		return planStart{kind: "trial"}
	}
	return planStart{kind: "pay"}
}

// takenPlaces counts a plan's members, the people who are setting up their
// account with an invitation to it and those paying for it, other than user.
func takenPlaces(ctx context.Context, tx *sql.Tx, plan int64, user string) (int, error) {
	var n int
	err := tx.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM plan_members m WHERE m.plan_id=?1 AND m.user_uuid<>?2 AND `+currentMembershipSQL+`)
	 +(SELECT count(*) FROM provisioning_jobs j JOIN invites i ON i.id=j.invite_id WHERE i.plan_id=?1 AND j.reservation_held=1)
	 +(SELECT count(*) FROM stripe_checkouts c WHERE c.plan_id=?1 AND c.user_uuid<>?2 AND c.state IN ('opening','open') AND NOT EXISTS(SELECT 1 FROM plan_members m WHERE m.user_uuid=c.user_uuid AND m.plan_id=?1 AND `+currentMembershipSQL+`))`, plan, user).Scan(&n)
	return n, err
}

func planFull(ctx context.Context, tx *sql.Tx, p plan, user string) (bool, error) {
	if p.MaxMembers == nil {
		return false, nil
	}
	taken, err := takenPlaces(ctx, tx, p.ID, user)
	return taken >= *p.MaxMembers, err
}

// readOwnSubscription is what a person sees on Account → Subscription: the
// plan they are on, and the other plans that are shown.
func readOwnSubscription(ctx context.Context, tx *sql.Tx, user string) (ownSubscription, error) {
	out := ownSubscription{Plans: []offeredPlan{}}
	settings, err := readSubscriptionSettings(ctx, tx)
	if err != nil || !settings.Enabled {
		return out, err
	}
	out.Enabled = true
	joiner, err := readPlanJoiner(ctx, tx, user)
	if err != nil {
		return out, err
	}
	members, err := readPlanMembers(ctx, tx, user, 0)
	if err != nil {
		return out, err
	}
	if open, err := openStripeCheckout(ctx, tx, user); err != nil {
		return out, err
	} else if open != nil && open.state == "open" {
		out.Payment = &ownPayment{PlanID: open.plan, PlanName: open.planName, Returned: open.returned}
	}
	plans, err := readPlans(ctx, tx, 0)
	if err != nil {
		return out, err
	}
	for _, p := range plans {
		mine := len(members) == 1 && members[0].PlanID == p.ID
		if !mine && (!p.Shown || p.ArchivedAt != nil) {
			continue
		}
		offer, err := readPlanOffer(ctx, tx, p)
		if err != nil {
			return out, err
		}
		if mine {
			if out.Member, err = readOwnMembership(ctx, tx, members[0], offer); err != nil {
				return out, err
			}
			if out.Member.PayEvery, err = payPeriods(ctx, tx, user, p); err != nil {
				return out, err
			}
			continue
		}
		full, err := planFull(ctx, tx, p, user)
		if err != nil {
			return out, err
		}
		item := offeredPlan{planOffer: offer}
		start := joiner.start(p, full, time.Now())
		if start.at != "" {
			item.StartsAt = &start.at
		}
		if start.blocked != "" {
			item.Blocked = &start.blocked
		} else {
			item.Start = &start.kind
		}
		out.Plans = append(out.Plans, item)
	}
	return out, nil
}

func readOwnMembership(ctx context.Context, tx *sql.Tx, m planMember, offer planOffer) (*ownMembership, error) {
	out := &ownMembership{Plan: offer, Status: m.Status, StartedAt: m.StartedAt, EndsAt: m.EndsAt, AccessEndsAt: m.AccessEndsAt, Working: m.Working, Access: []ownServerAccess{}, Price: m.Price, PayEvery: []string{}, NextPlan: m.NextPlan, ByStripe: m.ByStripe, CancelsAt: m.CancelsAt}
	for _, s := range m.Servers {
		own := ownServerAccess{ServerID: s.ServerID, State: s.State, Code: s.Code}
		if s.State == "given" {
			var url sql.NullString
			if err := tx.QueryRowContext(ctx, "SELECT nullif(public_url,'') FROM media_servers WHERE id=?", s.ServerID).Scan(&url); err != nil {
				return nil, err
			}
			if url.Valid {
				own.URL = &url.String
			}
		}
		out.Access = append(out.Access, own)
	}
	return out, nil
}

// accountSubscription serves GET /api/account/subscription.
func (a *App) accountSubscription(w http.ResponseWriter, r *http.Request) {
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
	out, err := readOwnSubscription(r.Context(), tx, p.UUID)
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, out)
}

// startSubscription serves POST /api/account/subscription: starts a free plan
// or a free trial, or moves to a free plan once the time they have runs out.
// The answer comes before the access on the servers.
func (a *App) startSubscription(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	var in struct {
		Plan         int64 `json:"plan_id"`
		PlanRevision int64 `json:"plan_revision"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if in.Plan < 1 || in.PlanRevision < 1 {
		fail(w, 400, "INVALID_SUBSCRIPTION", "Choose a plan, with its revision")
		return
	}
	out, run, err := a.startOwnPlan(r, actor.UUID, in.Plan, in.PlanRevision)
	if atEnd := errors.Is(err, errCancelAtEnd); atEnd || errors.Is(err, errCancelNow) {
		if !a.paymentAllowed(w, actor.UUID) {
			return
		}
		if err = a.stopOwnPayments(r.Context(), actor.UUID, !atEnd); err == nil {
			out, run, err = a.startOwnPlan(r, actor.UUID, in.Plan, in.PlanRevision)
		}
	}
	if err != nil {
		stripeError(w, err)
		return
	}
	if run.member == 0 {
		respond(w, 200, out)
		return
	}
	a.startPlanRun(run)
	respond(w, 201, out)
}

// startOwnPlan makes the change startSubscription is asked for. The run is
// empty when it only happens later.
func (a *App) startOwnPlan(r *http.Request, user string, planID, revision int64) (out ownSubscription, run planAccessRun, err error) {
	err = a.store.write(r.Context(), func(tx *sql.Tx) error {
		run = planAccessRun{}
		ctx, now := r.Context(), time.Now()
		if err := accountPreferenceAuthority(ctx, tx, user, bearer(r)); err != nil {
			return err
		}
		if err := requireSubscriptions(ctx, tx); err != nil {
			return err
		}
		p, err := readPlan(ctx, tx, planID)
		if err != nil {
			return err
		}
		// A hidden plan is answered like one that doesn't exist.
		if !p.Shown || p.ArchivedAt != nil {
			return ErrNotFound
		}
		if p.Revision != revision {
			return ErrConflict
		}
		joiner, err := readPlanJoiner(ctx, tx, user)
		if err != nil {
			return err
		}
		if joiner.held.planID == p.ID && (joiner.held.current || joiner.held.leaving) {
			return errAlreadyMember
		}
		full, err := planFull(ctx, tx, p, user)
		if err != nil {
			return err
		}
		start := joiner.start(p, full, now)
		if err := planStartError(start.blocked); err != nil {
			return err
		}
		if start.kind == "pay" {
			return errPlanNeedsPayment
		}
		if open, err := openCheckoutPage(ctx, tx, user); err != nil {
			return err
		} else if open {
			return errPaymentConfirming
		}
		audit := map[string]any{"user_uuid": user, "plan": p.ID, "plan_name": p.Name, "trial": start.kind == "trial"}
		if joiner.held.byStripe {
			if start.at == "" {
				return errCancelNow
			}
			if !joiner.held.cancelled {
				return errCancelAtEnd
			}
		}
		if start.at != "" {
			if _, err := tx.ExecContext(ctx, "UPDATE plan_members SET next_plan_id=?,moves_at_end=1,revision=revision+1,updated_at=? WHERE user_uuid=? AND ended_at IS NULL", p.ID, utcTimestamp(now), user); err != nil {
				return err
			}
			audit["at"] = start.at
			if out, err = readOwnSubscription(ctx, tx, user); err != nil {
				return err
			}
			return auditDetails(ctx, tx, user, "plan_member.move_later", audit)
		}
		id, err := joinOrChange(ctx, tx, joiningMember{user: user, plan: p, trial: start.kind == "trial"}, now)
		if err != nil {
			return err
		}
		if run, err = a.claimPlanGiving(ctx, tx, id); err != nil {
			return err
		}
		if err := notifyAboutMember(ctx, tx, id, noticeSubscriptionStarted, now); err != nil {
			return err
		}
		if out, err = readOwnSubscription(ctx, tx, user); err != nil {
			return err
		}
		return auditDetails(ctx, tx, user, "plan_member.start", audit)
	})
	return out, run, err
}

func planStartError(blocked string) error {
	switch blocked {
	case "":
		return nil
	case planStartStaff:
		return errMemberNotAllowed
	case planStartOnPlan, planStartNext:
		return errAlreadyMember
	case planStartForLife:
		return errMemberForLife
	case planStartAhead:
		return errPaidAhead
	case planStartHadTrial:
		return errTrialUsed
	case planStartFull:
		return errPlanFull
	}
	return errPlanNotYours
}

// joiningMember is someone about to be on a plan.
type joiningMember struct {
	user  string
	plan  plan
	trial bool
	// addedBy is the administrator who added them, if one did.
	addedBy string
	forLife bool
	endsAll bool
	// payWithin is how many days they have to pay for the plan, when they do
	// that themselves.
	payWithin int
	// every is how often they pay, or empty for the plan's own period.
	every string
	// next is the plan they go back to when this one ends, or 0.
	next int64
	// token is set when MUM starts giving the access in the same step.
	token string
}

// newPlanMember makes someone a member, after checking that they may be one.
func newPlanMember(ctx context.Context, tx *sql.Tx, j joiningMember, now time.Time) (int64, error) {
	at := utcTimestamp(now)
	if err := checkNewMember(ctx, tx, j.user, j.plan, at); err != nil {
		return 0, err
	}
	end := memberEnd(j.plan, j.forLife, j.every, now)
	price := j.plan.priceFor(j.every)
	if j.forLife || j.trial || j.payWithin > 0 {
		price = nil
	}
	grace := ""
	if j.payWithin > 0 {
		end, grace = &at, utcTimestamp(now.AddDate(0, 0, j.payWithin))
	}
	if j.trial {
		if j.plan.TrialDays == nil {
			return 0, errNoTrial
		}
		had, err := hadTrial(ctx, tx, j.user)
		if err != nil {
			return 0, err
		}
		if had {
			return 0, errTrialUsed
		}
		until := utcTimestamp(now.AddDate(0, 0, *j.plan.TrialDays))
		end = &until
	}
	result, err := tx.ExecContext(ctx, "INSERT INTO plan_members(plan_id,user_uuid,added_by,started_at,ends_at,trial,had_trial,ends_all_access,run_token,updated_at,grace_ends_at,next_plan_id) VALUES(?,?,nullif(?,''),?,?,?,?,?,nullif(?,''),?,nullif(?,''),nullif(?,0))",
		j.plan.ID, j.user, j.addedBy, at, end, j.trial, j.trial, j.endsAll, j.token, at, grace, j.next)
	if err != nil {
		return 0, err
	}
	member, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	return member, setMemberPrice(ctx, tx, member, price)
}

func setMemberPrice(ctx context.Context, tx *sql.Tx, member int64, price *planPrice) error {
	var amount, currency, every any
	if price != nil {
		amount, currency, every = price.Amount, price.Currency, price.Every
	}
	_, err := tx.ExecContext(ctx, "UPDATE plan_members SET price_amount=?,price_currency=?,price_every=? WHERE id=?", amount, currency, every, member)
	return err
}

// claimPlanGiving makes one run the only one that may give a member their
// access. The member asked for it, so it acts with the owner's authority
// through a key that is good only while this run gives a current member what
// their plan has (see planRunAuthority).
func (a *App) claimPlanGiving(ctx context.Context, tx *sql.Tx, member int64) (planAccessRun, error) {
	run := planAccessRun{app: a, member: member, access: randomToken(), token: newUUID()}
	if err := tx.QueryRowContext(ctx, "SELECT uuid FROM user_accounts WHERE kind='owner'").Scan(&run.actor); err != nil {
		return run, err
	}
	_, err := tx.ExecContext(ctx, "UPDATE plan_members SET run_token=?,run_key=?,revision=revision+1,updated_at=? WHERE id=?", run.token, tokenHash(run.access), utcTimestamp(time.Now()), member)
	return run, err
}

// retryOwnAccess serves POST /api/account/subscription/access: tries again to
// give what is still missing, at most once a minute.
func (a *App) retryOwnAccess(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	var out ownSubscription
	var run planAccessRun
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		ctx := r.Context()
		if err := accountPreferenceAuthority(ctx, tx, actor.UUID, bearer(r)); err != nil {
			return err
		}
		if err := requireSubscriptions(ctx, tx); err != nil {
			return err
		}
		var id, planID int64
		var ready bool
		err := tx.QueryRowContext(ctx, `SELECT m.id,m.plan_id,m.run_token IS NULL AND julianday('now')-julianday(m.updated_at)>=1.0/1440 FROM plan_members m
		 WHERE m.user_uuid=? AND `+currentMembershipSQL+` AND EXISTS(SELECT 1 FROM plan_access x WHERE x.member_id=m.id AND x.state='attention')`, actor.UUID).Scan(&id, &planID, &ready)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if !ready {
			return errMemberBusy
		}
		p, err := readPlan(ctx, tx, planID)
		if err != nil {
			return err
		}
		if err := queuePlanAccess(ctx, tx, id, p); err != nil {
			return err
		}
		if run, err = a.claimPlanGiving(ctx, tx, id); err != nil {
			return err
		}
		if out, err = readOwnSubscription(ctx, tx, actor.UUID); err != nil {
			return err
		}
		return auditDetails(ctx, tx, actor.UUID, "plan_member.give_access", map[string]any{"user_uuid": actor.UUID, "plan": p.ID})
	})
	if err != nil {
		planMemberError(w, err)
		return
	}
	a.startPlanRun(run)
	respond(w, 202, out)
}

// invitedPlan is the plan an invitation carries, if it does.
func invitedPlan(ctx context.Context, tx *sql.Tx, invite int64) (*plan, error) {
	var id sql.NullInt64
	if err := tx.QueryRowContext(ctx, "SELECT plan_id FROM invites WHERE id=?", invite).Scan(&id); err != nil || !id.Valid {
		return nil, err
	}
	p, err := readPlan(ctx, tx, id.Int64)
	return &p, err
}

// checkInvitedPlan refuses an invitation whose plan can't be joined now.
func checkInvitedPlan(ctx context.Context, tx *sql.Tx, p *plan) error {
	if p == nil {
		return nil
	}
	if err := requireSubscriptions(ctx, tx); err != nil {
		return err
	}
	if p.ArchivedAt != nil {
		return errPlanArchived
	}
	full, err := planFull(ctx, tx, *p, "")
	if err == nil && full {
		return errPlanFull
	}
	return err
}

// invitationGrants are the servers an invitation is saved with: its plan's
// when it carries one, or the ones chosen. Each is checked.
func invitationGrants(ctx context.Context, tx *sql.Tx, planID *int64, chosen []InvitationGrant) ([]InvitationGrant, error) {
	grants := chosen
	if planID != nil {
		if err := requireSubscriptions(ctx, tx); err != nil {
			return nil, err
		}
		p, err := readPlan(ctx, tx, *planID)
		if err != nil {
			return nil, err
		}
		if p.ArchivedAt != nil {
			return nil, errPlanArchived
		}
		grants = p.grants()
	}
	seen := map[int64]bool{}
	for i, g := range grants {
		if seen[g.ServerID] {
			return nil, ErrConflict
		}
		seen[g.ServerID] = true
		if _, err := validateInvitationGrant(ctx, tx, g); err != nil {
			return nil, err
		}
		if g.LibraryIDs == nil {
			grants[i].LibraryIDs = []string{}
		}
	}
	return grants, nil
}

func (p plan) grants() []InvitationGrant {
	grants := make([]InvitationGrant, 0, len(p.Servers))
	for _, s := range p.Servers {
		grants = append(grants, s.grant())
	}
	return grants
}

func writeInvitationGrants(ctx context.Context, tx *sql.Tx, invite int64, grants []InvitationGrant) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM invitation_grants WHERE invite_id=?", invite); err != nil {
		return err
	}
	for _, g := range grants {
		ids, err := json.Marshal(append([]string{}, g.LibraryIDs...))
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO invitation_grants(invite_id,server_id,all_libraries,library_ids,allow_downloads,allow_4k_transcode,purge_protected,invite_to_plex_home,allow_live_tv) VALUES(?,?,?,?,?,?,?,?,?)",
			invite, g.ServerID, g.AllLibraries, string(ids), g.AllowDownloads, g.Allows4KTranscode(), g.Protected(), g.InvitesToHome(), g.AllowsLiveTV()); err != nil {
			return err
		}
	}
	return nil
}

// updatePlanInvitations gives the invitations that carry a plan its new
// servers. Someone in the middle of accepting one gets what they were shown.
func updatePlanInvitations(ctx context.Context, tx *sql.Tx, p plan) error {
	invites, err := memberIDs(ctx, tx, "SELECT id FROM invites WHERE plan_id=? AND archived_at IS NULL", p.ID)
	if err != nil {
		return err
	}
	for _, id := range invites {
		if err := writeInvitationGrants(ctx, tx, id, p.grants()); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE invites SET revision=revision+1,updated_at=? WHERE id=?", utcTimestamp(time.Now()), id); err != nil {
			return err
		}
	}
	return nil
}

// joinInvitedPlan puts the person whose account an invitation set up on the
// plan it carries, with the free trial if the plan has one. The invitation
// made their accounts, so all of that access ends with the plan.
func joinInvitedPlan(ctx context.Context, tx *sql.Tx, job string) error {
	var invite int64
	var user string
	if err := tx.QueryRowContext(ctx, "SELECT invite_id,user_uuid FROM provisioning_jobs WHERE id=?", job).Scan(&invite, &user); err != nil {
		return err
	}
	p, err := invitedPlan(ctx, tx, invite)
	if err != nil || p == nil {
		return err
	}
	now := time.Now()
	// Their place was held since they began, so only a count from before this
	// membership could say the plan is full.
	joining := *p
	joining.MaxMembers = nil
	days, err := invitedPayDays(ctx, tx, *p)
	if err != nil {
		return err
	}
	id, err := newPlanMember(ctx, tx, joiningMember{user: user, plan: joining, trial: p.TrialDays != nil, endsAll: true, payWithin: days}, now)
	if err != nil {
		return err
	}
	if days > 0 {
		if err := errors.Join(notifyMember(ctx, tx, id, noticeSubscriptionDue, now), notifyAboutMember(ctx, tx, id, noticeSubscriptionDue, now)); err != nil {
			return err
		}
	}
	for _, s := range p.Servers {
		access, err := invitedAccess(ctx, tx, job, user, s.ServerID)
		if err != nil {
			return err
		}
		given, err := access.given.stored()
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO plan_access(member_id,server_id,service_uuid,state,code,given,updated_at) VALUES(?,?,?,?,nullif(?,''),?,?)",
			id, s.ServerID, access.service, access.state, access.code, given, utcTimestamp(now)); err != nil {
			return err
		}
	}
	return auditDetails(ctx, tx, "", "plan_member.invited", map[string]any{"user_uuid": user, "plan": p.ID, "plan_name": p.Name, "invitation": invite})
}

// invitedPayDays is how many days someone who joins with an invitation has to
// pay for its plan, or 0 when they don't have to: the plan is free or starts
// with a trial, or they couldn't pay, because payments are closed or they
// can't sign in to MUM with their new media server account.
func invitedPayDays(ctx context.Context, tx *sql.Tx, p plan) (int, error) {
	if p.Price == nil || p.TrialDays != nil {
		return 0, nil
	}
	if open, err := paymentsOpen(ctx, tx); err != nil || !open {
		return 0, err
	}
	var signsIn bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM plan_servers ps JOIN media_servers s ON s.id=ps.server_id WHERE ps.plan_id=? AND s.service_type IN "+serviceSignInTypesSQL+")", p.ID).Scan(&signsIn); err != nil {
		return 0, err
	}
	if users, _ := serviceSignInSettings(ctx, tx); !users || !signsIn {
		return 0, nil
	}
	settings, err := readSubscriptionSettings(ctx, tx)
	return max(1, settings.GraceDays), err
}

type invitedServerAccess struct {
	service     sql.NullString
	state, code string
	given       planGiven
}

// invitedAccess is what an invitation set up on one server of its plan. The
// person has to accept a Plex or Tofa invitation before the access works.
func invitedAccess(ctx context.Context, tx *sql.Tx, job, user string, server int64) (invitedServerAccess, error) {
	out := invitedServerAccess{state: "attention", code: planNoAccount, given: planGiven{LibraryIDs: []string{}}}
	var snapshot, kind string
	err := tx.QueryRowContext(ctx, "SELECT p.grant_snapshot,s.service_type FROM provisioning_steps p JOIN media_servers s ON s.id=p.server_id WHERE p.job_id=? AND p.server_id=? AND p.status='completed'", job, server).Scan(&snapshot, &kind)
	if errors.Is(err, sql.ErrNoRows) {
		// They went without this server because it was full or unavailable.
		return out, nil
	}
	if err != nil {
		return out, err
	}
	var g InvitationGrant
	if err := json.Unmarshal([]byte(snapshot), &g); err != nil {
		return out, err
	}
	out.given = planGiven{AllLibraries: g.AllLibraries, LibraryIDs: append([]string{}, g.LibraryIDs...), AllowDownloads: g.AllowDownloads, Allow4KTranscode: g.Allows4KTranscode(), AllowLiveTV: g.AllowsLiveTV()}
	var count int
	if err := tx.QueryRowContext(ctx, memberAccountsSQL, user, server).Scan(&count, &out.service); err != nil {
		return out, err
	}
	if count == 0 {
		if emailsInvitations(kind) {
			out.code = planInvited
		}
		return out, nil
	}
	var active bool
	if err := tx.QueryRowContext(ctx, "SELECT is_active FROM service_accounts WHERE uuid=?", out.service.String).Scan(&active); err != nil {
		return out, err
	}
	if out.state, out.code = "given", ""; !active {
		out.state, out.code = "attention", planInvited
	}
	return out, nil
}

// openInvitation is true while someone still has to accept the emailed
// invitation a server was joined with, and has no account there yet.
func openInvitation(ctx context.Context, tx *sql.Tx, user string, server int64) (bool, error) {
	var open bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tofa_invitation_receipts r JOIN provisioning_jobs j ON j.id=r.job_id WHERE j.user_uuid=? AND r.server_id=? AND r.state IN ('queued','waiting','invited','joined'))`, user, server).Scan(&open)
	return open, err
}

// validInvitationAccess checks that an invitation gives either a plan, whose
// own length counts, or 1 to 20 servers.
func validInvitationAccess(planID *int64, grants []InvitationGrant, days any) bool {
	if planID != nil {
		return *planID > 0 && len(grants) == 0 && days == nil
	}
	return len(grants) > 0 && len(grants) <= 20
}

// invitedPlanOffer is the plan the way someone with an invitation sees it.
type invitedPlanOffer struct {
	planOffer
	// PayWithinDays is how long they have to pay after joining, if they do.
	PayWithinDays *int `json:"pay_within_days"`
}

// publicInvitedPlan is the plan someone sees on an invitation that carries
// one, or an error when it can't be joined now.
func (a *App) publicInvitedPlan(ctx context.Context, invite int64) (*invitedPlanOffer, error) {
	tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	p, err := invitedPlan(ctx, tx, invite)
	if err != nil || p == nil {
		return nil, err
	}
	if err := checkInvitedPlan(ctx, tx, p); err != nil {
		return nil, err
	}
	days, err := invitedPayDays(ctx, tx, *p)
	if err != nil {
		return nil, err
	}
	out := invitedPlanOffer{}
	if days > 0 {
		out.PayWithinDays = &days
	}
	out.planOffer, err = readPlanOffer(ctx, tx, *p)
	return &out, err
}

// invitedPlanError answers someone whose invitation's plan can't be joined,
// and reports whether it did.
func invitedPlanError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, errPlanFull):
		fail(w, 409, "PLAN_FULL", "Every place on this plan is taken")
	case errors.Is(err, errSubscriptionsOff) || errors.Is(err, errPlanArchived):
		fail(w, 410, "INVITATION_UNAVAILABLE", "This invitation's plan isn't offered any more")
	default:
		return false
	}
	return true
}
