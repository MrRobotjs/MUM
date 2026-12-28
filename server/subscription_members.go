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

// A member is a person on a plan. The plan's request permissions and limits
// apply while they are on it; what it gives on the servers is given by
// subscription_access.go.

type memberServerAccess struct {
	ServerID   int64     `json:"server_id"`
	ServerName string    `json:"server_name"`
	Service    string    `json:"service_type"`
	State      string    `json:"state"`
	Code       *string   `json:"code"`
	Given      planGiven `json:"given"`
	// TurnedOff is set while the whole account is off because the plan ended,
	// and Removed once the person was also removed from Plex.
	TurnedOff bool   `json:"turned_off"`
	Removed   bool   `json:"removed"`
	UpdatedAt string `json:"updated_at"`
}

type planMember struct {
	ID        int64   `json:"id"`
	Revision  int64   `json:"revision"`
	UserUUID  string  `json:"user_uuid"`
	Name      string  `json:"name"`
	PlanID    int64   `json:"plan_id"`
	PlanName  string  `json:"plan_name"`
	Status    string  `json:"status"`
	StartedAt string  `json:"started_at"`
	EndsAt    *string `json:"ends_at"`
	// AccessEndsAt is EndsAt, or later during a grace period.
	AccessEndsAt  *string `json:"access_ends_at"`
	EndsAllAccess bool    `json:"ends_all_access"`
	// Price is what they pay, or null while they don't.
	Price *planPrice `json:"price"`
	// NextPlan is the free plan they move to when this one ends.
	NextPlan *string `json:"next_plan_name"`
	// Held is set while the ending waits for an administrator.
	Held bool `json:"held"`
	// ByStripe is set while Stripe takes the payments, which renews the plan by
	// itself unless they cancelled it.
	ByStripe  bool    `json:"by_stripe"`
	CancelsAt *string `json:"cancels_at"`
	// StripeURL opens the payments at Stripe, and StripeMissing is set when
	// Stripe doesn't know them.
	StripeURL     *string `json:"stripe_url"`
	StripeMissing bool    `json:"stripe_missing"`
	// CanChange is whether the caller may change this membership.
	CanChange bool `json:"can_change"`

	Working bool                 `json:"working"`
	Servers []memberServerAccess `json:"servers"`
}

var (
	errSubscriptionsOff = errors.New("subscriptions are off")
	errPlanFull         = errors.New("the plan has no places left")
	errAlreadyMember    = errors.New("the person is already on a plan")
	errMemberNotAllowed = errors.New("the owner and administrators can't be on a plan")
	errMemberBusy       = errors.New("the member's access is being changed")
	errMemberForLife    = errors.New("the member has the plan for life")
	errPersonPaying     = errors.New("the person is paying for a plan")
	errMemberChanged    = errors.New("the member changed")
)

// currentMembershipSQL is true for the membership m a person has now: not
// ended, and not past the time they have and its grace period. While Stripe
// takes the payments only Stripe says when it is over.
const currentMembershipSQL = `m.ended_at IS NULL AND (m.ends_at IS NULL OR m.by_stripe=1 OR julianday(coalesce(m.grace_ends_at,m.ends_at))>julianday('now'))`

// planPermissionSQL is true when the plan of the account in the uuid column
// gives the permission named by the SQL expression name. Only permissions to
// request ever come from a plan.
func planPermissionSQL(uuid, name string) string {
	return `(` + name + ` IN (` + planPermissionNamesSQL + `) AND EXISTS(SELECT 1 FROM plan_members m JOIN plans mp ON mp.id=m.plan_id
	 WHERE m.user_uuid=` + uuid + ` AND ` + currentMembershipSQL + ` AND EXISTS(SELECT 1 FROM json_each(mp.request_permissions) g WHERE g.value=` + name + `)))`
}

// readPlanLimits returns the request limits of the plan a person is on.
func readPlanLimits(ctx context.Context, q queryRower, user string) (name string, l requestLimits, on bool, err error) {
	l, err = scanRequestLimits(q.QueryRowContext(ctx, "SELECT "+requestLimitColumns+",p.name FROM plan_members m JOIN plans p ON p.id=m.plan_id WHERE m.user_uuid=? AND "+currentMembershipSQL, user), &name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", requestLimits{}, false, nil
	}
	return name, l, err == nil, err
}

// readPlanMembers returns the people on a plan by name; a user or an id
// narrows it to one.
func readPlanMembers(ctx context.Context, tx *sql.Tx, user string, id int64) ([]planMember, error) {
	rows, err := tx.QueryContext(ctx, `SELECT m.id,m.revision,m.user_uuid,coalesce(`+humanNameSQL("u")+`,''),p.id,p.name,m.started_at,m.ends_at,coalesce(m.grace_ends_at,m.ends_at),m.ends_all_access,m.held_at IS NOT NULL,m.run_token IS NOT NULL,m.price_amount,coalesce(m.price_currency,''),coalesce(m.price_every,''),np.name,
	 m.by_stripe,ss.cancels_at,'https://dashboard.stripe.com/'||iif((SELECT live FROM stripe_settings),'','test/')||'subscriptions/'||ss.id,coalesce(ss.missing,0),
	 CASE WHEN m.ends_at IS NULL THEN 'lifetime' WHEN julianday(m.ends_at)>julianday('now') OR m.by_stripe=1 AND m.grace_ends_at IS NULL THEN iif(m.trial,'trial','active') WHEN `+currentMembershipSQL+` THEN 'payment_due' ELSE 'ended' END
	 FROM plan_members m JOIN plans p ON p.id=m.plan_id JOIN user_accounts u ON u.uuid=m.user_uuid LEFT JOIN stripe_subscriptions ss ON ss.member_id=m.id AND ss.closed_at IS NULL LEFT JOIN plans np ON np.id=m.next_plan_id AND np.archived_at IS NULL
	 WHERE m.ended_at IS NULL AND (?1='' OR m.user_uuid=?1) AND (?2=0 OR m.id=?2) ORDER BY 4 COLLATE NOCASE,m.id`, user, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	members := []planMember{}
	at := map[int64]int{}
	for rows.Next() {
		m := planMember{Servers: []memberServerAccess{}}
		var amount sql.NullInt64
		var price planPrice
		if err := rows.Scan(&m.ID, &m.Revision, &m.UserUUID, &m.Name, &m.PlanID, &m.PlanName, &m.StartedAt, &m.EndsAt, &m.AccessEndsAt, &m.EndsAllAccess, &m.Held, &m.Working, &amount, &price.Currency, &price.Every, &m.NextPlan, &m.ByStripe, &m.CancelsAt, &m.StripeURL, &m.StripeMissing, &m.Status); err != nil {
			return nil, err
		}
		if amount.Valid {
			price.Amount = amount.Int64
			m.Price = &price
		}
		at[m.ID] = len(members)
		members = append(members, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	access, err := tx.QueryContext(ctx, `SELECT x.member_id,x.server_id,s.server_nickname,s.service_type,x.state,x.code,x.given,x.turned_off,x.removed,x.updated_at FROM plan_access x
	 JOIN plan_members m ON m.id=x.member_id JOIN media_servers s ON s.id=x.server_id
	 WHERE m.ended_at IS NULL AND (?1='' OR m.user_uuid=?1) AND (?2=0 OR m.id=?2) ORDER BY x.member_id,x.server_id`, user, id)
	if err != nil {
		return nil, err
	}
	defer access.Close()
	for access.Next() {
		var member int64
		var s memberServerAccess
		var given string
		if err := access.Scan(&member, &s.ServerID, &s.ServerName, &s.Service, &s.State, &s.Code, &given, &s.TurnedOff, &s.Removed, &s.UpdatedAt); err != nil {
			return nil, err
		}
		if s.Given, err = readPlanGiven(given); err != nil {
			return nil, err
		}
		if i, ok := at[member]; ok {
			members[i].Servers = append(members[i].Servers, s)
		}
	}
	return members, access.Err()
}

func readPlanMember(ctx context.Context, tx *sql.Tx, id int64) (planMember, error) {
	members, err := readPlanMembers(ctx, tx, "", id)
	if err != nil {
		return planMember{}, err
	}
	if id == 0 || len(members) != 1 {
		return planMember{}, ErrNotFound
	}
	return members[0], nil
}

func planMemberError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errSubscriptionsOff):
		fail(w, 409, "SUBSCRIPTIONS_OFF", "Turn on Subscriptions in Settings first")
	case errors.Is(err, errPlanFull):
		fail(w, 409, "PLAN_FULL", "Every place on this plan is taken")
	case errors.Is(err, errAlreadyMember):
		fail(w, 409, "ALREADY_MEMBER", "This person is already on a plan; remove them from it first")
	case errors.Is(err, errMemberNotAllowed):
		fail(w, 409, "MEMBER_NOT_ALLOWED", "The owner and administrators already have everything, so they can't be on a plan")
	case errors.Is(err, errMemberBusy):
		fail(w, 409, "MEMBER_BUSY", "MUM is still changing this member's access; try again in a moment")
	case errors.Is(err, errPersonPaying):
		fail(w, 409, "PERSON_PAYING", "This person has a page open to pay for a plan; try again in half an hour")
	case errors.Is(err, errSamePlan):
		fail(w, 409, "SAME_PLAN", "This person is already on that plan; renew it instead")
	case errors.Is(err, errNoYearlyPrice):
		fail(w, 409, "PRICE_UNAVAILABLE", "The plan has no price for that; reload to see what it costs now")
	case errors.Is(err, errPaidAhead):
		fail(w, 409, "PAID_AHEAD", "There is paid time left on the plan now; an administrator can change it before that runs out")
	case errors.Is(err, errOtherCurrency):
		fail(w, 409, "OTHER_CURRENCY", "This plan is priced in another currency; an administrator can change it")
	case errors.Is(err, errMemberForLife):
		fail(w, 409, "ALREADY_FOR_LIFE", "This person already has the plan for life")
	case errors.Is(err, errTrialUsed):
		fail(w, 409, "TRIAL_USED", "Each person gets one free trial, and this person already had theirs")
	case errors.Is(err, errNoTrial):
		fail(w, 409, "NO_TRIAL", "This plan has no free trial")
	case errors.Is(err, errPlanNotYours):
		fail(w, 409, "ASK_ADMINISTRATOR", "Ask an administrator for this plan")
	case errors.Is(err, errMemberChanged):
		fail(w, 409, "MEMBER_CHANGED", "This member changed since you opened the page; reload and try again")
	default:
		planError(w, err)
	}
}

// markChangeableMembers marks the members an account may change.
func markChangeableMembers(ctx context.Context, tx *sql.Tx, members []planMember, actor string) error {
	reach, err := readAdminRoleHierarchyActor(ctx, tx, actor, "manage_members")
	if errors.Is(err, ErrForbidden) {
		return nil
	}
	if err != nil {
		return err
	}
	for i := range members {
		err := checkMemberReach(ctx, tx, reach, members[i].UserUUID)
		if err != nil && !errors.Is(err, ErrForbidden) {
			return err
		}
		members[i].CanChange = err == nil
	}
	return nil
}

// mayChangeMember is whether the actor may change one person's subscription.
func mayChangeMember(ctx context.Context, tx *sql.Tx, actor, user string) (bool, error) {
	reach, err := readAdminRoleHierarchyActor(ctx, tx, actor, "manage_members")
	if err == nil {
		err = checkMemberReach(ctx, tx, reach, user)
	}
	if errors.Is(err, ErrForbidden) {
		return false, nil
	}
	return err == nil, err
}

// planMembersView serves GET /api/plan-members: everyone on a plan, or with
// ?user= the person's own membership.
func (a *App) planMembersView(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "view_subscriptions")
	if !ok {
		return
	}
	tx, err := a.beginPermittedRead(r.Context(), actor.UUID, bearer(r), "view_subscriptions")
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	query := r.URL.Query()
	user := query.Get("user")
	if len(query) > 1 || len(query) == 1 && (len(query["user"]) != 1 || !uuidPattern.MatchString(user)) {
		fail(w, 400, "INVALID_PLAN_MEMBER", "Use only a person's ID")
		return
	}
	members, err := readPlanMembers(r.Context(), tx, user, 0)
	if err != nil {
		domainError(w, err)
		return
	}
	if err := markChangeableMembers(r.Context(), tx, members, actor.UUID); err != nil {
		domainError(w, err)
		return
	}
	// Whether the person sees subscriptions and the caller may change that and
	// their plan, when asked about one person.
	var shown, manage *bool
	if user != "" {
		var hidden bool
		if err := tx.QueryRowContext(r.Context(), "SELECT subscriptions_hidden FROM user_accounts WHERE uuid=?", user).Scan(&hidden); err == nil {
			hidden = !hidden
			shown = &hidden
			can, err := mayChangeMember(r.Context(), tx, actor.UUID, user)
			if err != nil {
				domainError(w, err)
				return
			}
			manage = &can
		} else if !errors.Is(err, sql.ErrNoRows) {
			domainError(w, err)
			return
		}
	}
	respond(w, 200, map[string]any{"members": members, "shown": shown, "can_manage": manage})
}

// addMonths is the same day n months later, or that month's last day.
func addMonths(at time.Time, n int) time.Time {
	next := at.AddDate(0, n, 0)
	if next.Day() != at.Day() {
		next = next.AddDate(0, 0, -next.Day())
	}
	return next
}

// memberEnd is when the time a new member gets runs out, or nil for life: a
// plan's length, or one paid month or year.
func memberEnd(p plan, forLife bool, every string, now time.Time) *string {
	if every == "" && p.Price != nil {
		every = p.Price.Every
	}
	var end time.Time
	switch {
	case forLife || p.Price == nil && p.LengthDays == nil:
		return nil
	case p.LengthDays != nil:
		end = now.AddDate(0, 0, *p.LengthDays)
	case every == "year":
		end = addMonths(now, 12)
	default:
		end = addMonths(now, 1)
	}
	text := utcTimestamp(end)
	return &text
}

// addPlanMember serves POST /api/plan-members. The answer comes at once; MUM
// then gives the access on each server.
func (a *App) addPlanMember(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "manage_members")
	if !ok {
		return
	}
	var in struct {
		User         string `json:"user_uuid"`
		Plan         int64  `json:"plan_id"`
		PlanRevision int64  `json:"plan_revision"`
		Every        string `json:"every"`
		ForLife      bool   `json:"for_life"`
		Trial        bool   `json:"trial"`
		EndsAll      bool   `json:"ends_all_access"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if !uuidPattern.MatchString(in.User) || in.Plan < 1 || in.PlanRevision < 1 || !validEvery(in.Every) {
		fail(w, 400, "INVALID_PLAN_MEMBER", "Choose a person and a plan, with the plan's revision, paid every month or year")
		return
	}
	if in.Trial && in.ForLife {
		fail(w, 400, "INVALID_PLAN_MEMBER", "Choose a free trial or the plan for life, not both")
		return
	}
	token := newUUID()
	var run planAccessRun
	var out planMember
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		ctx := r.Context()
		reach, err := memberAuthority(ctx, tx, actor.UUID, bearer(r))
		if err != nil {
			return err
		}
		if err := checkMemberReach(ctx, tx, reach, in.User); err != nil {
			return err
		}
		if err := requireSubscriptions(ctx, tx); err != nil {
			return err
		}
		p, err := readPlan(ctx, tx, in.Plan)
		if err != nil {
			return err
		}
		if p.Revision != in.PlanRevision {
			return ErrConflict
		}
		if p.ArchivedAt != nil {
			return errPlanArchived
		}
		if in.Every != "" && p.priceFor(in.Every) == nil {
			return errNoYearlyPrice
		}
		if paying, err := openPayment(ctx, tx, in.User); err != nil {
			return err
		} else if paying {
			return errPersonPaying
		}
		now := time.Now()
		id, err := newPlanMember(ctx, tx, joiningMember{user: in.User, plan: p, trial: in.Trial, addedBy: actor.UUID, forLife: in.ForLife, endsAll: in.EndsAll, token: token, every: in.Every}, now)
		if err != nil {
			return err
		}
		if err := bringTurnedOffAccess(ctx, tx, id); err != nil {
			return err
		}
		if err := queuePlanAccess(ctx, tx, id, p); err != nil {
			return err
		}
		if run, err = a.planGivingRun(ctx, tx, reach, bearer(r), id, token); err != nil {
			return err
		}
		if out, err = changedPlanMember(ctx, tx, id); err != nil {
			return err
		}
		return auditDetails(ctx, tx, actor.UUID, "plan_member.add", map[string]any{"user_uuid": in.User, "plan": p.ID, "plan_name": p.Name, "trial": in.Trial, "ends_at": out.EndsAt})
	})
	if err != nil {
		planMemberError(w, err)
		return
	}
	a.startPlanRun(run)
	respond(w, 201, out)
}

// bringTurnedOffAccess hands a new membership what ending an earlier one
// turned off, so joining again turns it back on. What another plan gave and
// this one doesn't is then taken back.
func bringTurnedOffAccess(ctx context.Context, tx *sql.Tx, member int64) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO plan_access(member_id,server_id,service_uuid,state,given,turned_off,removed,updated_at)
	 SELECT m.id,x.server_id,x.service_uuid,'pending',x.given,1,x.removed,m.updated_at FROM plan_members m JOIN plan_access x ON x.turned_off=1 AND x.service_uuid IS NOT NULL
	  AND x.member_id=(SELECT max(o.id) FROM plan_members o JOIN plan_access y ON y.member_id=o.id AND y.server_id=x.server_id WHERE o.user_uuid=m.user_uuid AND o.id<m.id)
	 WHERE m.id=? AND EXISTS(SELECT 1 FROM plan_servers s WHERE s.plan_id=m.plan_id AND s.server_id=x.server_id)`, member); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE plan_members SET changed=1 WHERE id=?1 AND EXISTS(SELECT 1 FROM plan_access x WHERE x.member_id=?1)
	 AND plan_id<>(SELECT o.plan_id FROM plan_members o WHERE o.user_uuid=plan_members.user_uuid AND o.id<?1 ORDER BY o.id DESC LIMIT 1)`, member)
	return err
}

// checkNewMember checks that a person can join a plan now. A membership whose
// access has ended makes way for the new one.
func checkNewMember(ctx context.Context, tx *sql.Tx, user string, p plan, now string) error {
	if _, err := tx.ExecContext(ctx, "UPDATE plan_members SET ended_at=?,revision=revision+1,updated_at=? WHERE user_uuid=? AND ended_at IS NULL AND run_token IS NULL AND access_ended_at IS NOT NULL", now, now, user); err != nil {
		return err
	}
	var already bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM plan_members WHERE user_uuid=? AND ended_at IS NULL)", user).Scan(&already); err != nil {
		return err
	}
	if err := checkMayJoin(ctx, tx, user, p); err != nil {
		return err
	}
	if already {
		return errAlreadyMember
	}
	return nil
}

// checkMayJoin checks that a person may be on a plan and that it has a place
// for one more.
func checkMayJoin(ctx context.Context, tx *sql.Tx, user string, p plan) error {
	var staff bool
	err := tx.QueryRowContext(ctx, "SELECT u.kind='owner' OR "+holdsAdministratorSQL("u.uuid")+" FROM user_accounts u WHERE u.uuid=? AND u.deleted_at IS NULL", user).Scan(&staff)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if staff {
		return errMemberNotAllowed
	}
	full, err := planFull(ctx, tx, p, user)
	if err == nil && full {
		return errPlanFull
	}
	return err
}

// memberAuthority reads what someone may reach with Manage Members, whose
// session must be current.
func memberAuthority(ctx context.Context, tx *sql.Tx, actor, access string) (adminRoleHierarchyActor, error) {
	if err := accountPreferenceAuthority(ctx, tx, actor, access); err != nil {
		return adminRoleHierarchyActor{}, err
	}
	return readAdminRoleHierarchyActor(ctx, tx, actor, "manage_members")
}

// checkMemberReach refuses to change the subscription of someone who doesn't
// rank below the caller, themselves included. Administrators reach everyone.
func checkMemberReach(ctx context.Context, tx *sql.Tx, reach adminRoleHierarchyActor, user string) error {
	if reach.holds("admin") {
		return nil
	}
	return checkAdminRoleHierarchyTarget(ctx, tx, reach, user)
}

// planGivingRun is the run that gives a member their access after someone put
// them on a plan. An administrator's goes on with their own session. Manage
// Members alone doesn't let anyone edit accounts, so those runs use a key that
// is good only for giving this member what the plan has.
func (a *App) planGivingRun(ctx context.Context, tx *sql.Tx, reach adminRoleHierarchyActor, access string, member int64, token string) (planAccessRun, error) {
	if reach.holds("admin") {
		return planAccessRun{app: a, member: member, actor: reach.UUID, access: access, token: token}, nil
	}
	if err := requireSubscriptions(ctx, tx); err != nil {
		return planAccessRun{}, err
	}
	return a.claimPlanGiving(ctx, tx, member)
}

// changedPlanMember reads a member for the answer to whoever changed them.
func changedPlanMember(ctx context.Context, tx *sql.Tx, id int64) (planMember, error) {
	m, err := readPlanMember(ctx, tx, id)
	m.CanChange = err == nil
	return m, err
}

// permittedMemberChange is memberChange for someone who may change this member.
func permittedMemberChange(ctx context.Context, tx *sql.Tx, actor, access string, id, revision int64) (planMember, adminRoleHierarchyActor, error) {
	reach, err := memberAuthority(ctx, tx, actor, access)
	if err != nil {
		return planMember{}, reach, err
	}
	m, err := memberChange(ctx, tx, id, revision)
	if err != nil {
		return m, reach, err
	}
	return m, reach, checkMemberReach(ctx, tx, reach, m.UserUUID)
}

// memberChange reads the member a request names inside its transaction, and
// refuses an old revision or one whose access is being given.
func memberChange(ctx context.Context, tx *sql.Tx, id, revision int64) (planMember, error) {
	m, err := readPlanMember(ctx, tx, id)
	switch {
	case err != nil:
		return m, err
	case m.Revision != revision:
		return m, errMemberChanged
	case m.Working:
		return m, errMemberBusy
	}
	return m, nil
}

func memberRequest(w http.ResponseWriter, r *http.Request) (id, revision int64, ok bool) {
	if id, ok = pathID(w, r, "member"); !ok {
		return 0, 0, false
	}
	var in struct {
		Revision int64 `json:"revision"`
	}
	if !decodeStrictBody(w, r, &in) {
		return 0, 0, false
	}
	if in.Revision < 1 {
		fail(w, 400, "INVALID_PLAN_MEMBER", "Give the member's revision")
		return 0, 0, false
	}
	return id, in.Revision, true
}

// giveMemberAccess serves POST /api/plan-members/{member}/access: gives what
// is still missing, and checks what couldn't be confirmed. For someone whose
// plan ended it tries again to take what they still have.
func (a *App) giveMemberAccess(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "manage_members")
	if !ok {
		return
	}
	id, revision, ok := memberRequest(w, r)
	if !ok {
		return
	}
	token := newUUID()
	var run planAccessRun
	var out planMember
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		ctx := r.Context()
		m, reach, err := permittedMemberChange(ctx, tx, actor.UUID, bearer(r), id, revision)
		if err != nil {
			return err
		}
		if m.Status == "ended" {
			if err := requireSubscriptions(ctx, tx); err != nil {
				return err
			}
			now := time.Now()
			if _, err := tx.ExecContext(ctx, "UPDATE plan_members SET grace_ends_at=coalesce(grace_ends_at,ends_at),access_ended_at=NULL,end_approved=1,revision=revision+1 WHERE id=?", id); err != nil {
				return err
			}
			if run, err = a.claimPlanEnding(ctx, tx, id, now); err != nil {
				return err
			}
			if err := resolveHeldNotice(ctx, tx); err != nil {
				return err
			}
			if out, err = changedPlanMember(ctx, tx, id); err != nil {
				return err
			}
			return auditDetails(ctx, tx, actor.UUID, "plan_member.end", map[string]any{"user_uuid": m.UserUUID, "plan": m.PlanID, "plan_name": m.PlanName})
		}
		p, err := readPlan(ctx, tx, m.PlanID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE plan_members SET run_token=?,revision=revision+1,updated_at=? WHERE id=?", token, utcTimestamp(time.Now()), id); err != nil {
			return err
		}
		if err := queuePlanAccess(ctx, tx, id, p); err != nil {
			return err
		}
		if run, err = a.planGivingRun(ctx, tx, reach, bearer(r), id, token); err != nil {
			return err
		}
		if out, err = changedPlanMember(ctx, tx, id); err != nil {
			return err
		}
		return auditDetails(ctx, tx, actor.UUID, "plan_member.give_access", map[string]any{"user_uuid": m.UserUUID, "plan": p.ID})
	})
	if err != nil {
		planMemberError(w, err)
		return
	}
	a.startPlanRun(run)
	respond(w, 202, out)
}

// removePlanMember serves POST /api/plan-members/{member}/remove. The plan's
// requests and limits stop at once; the access on the servers stays. Payments
// through Stripe are cancelled first.
func (a *App) removePlanMember(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "manage_members")
	if !ok {
		return
	}
	id, revision, ok := memberRequest(w, r)
	if !ok {
		return
	}
	cancelled, err := a.cancelMemberPayments(r.Context(), actor.UUID, bearer(r), id, revision)
	if err != nil {
		stripeError(w, err)
		return
	}
	err = a.store.write(r.Context(), func(tx *sql.Tx) error {
		ctx := r.Context()
		m, _, err := permittedMemberChange(ctx, tx, actor.UUID, bearer(r), id, revision)
		if err != nil {
			return err
		}
		now := utcTimestamp(time.Now())
		if err := stopMember(ctx, tx, id, cancelled, now); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE plan_members SET ended_at=?,revision=revision+1,updated_at=? WHERE id=?", now, now, id); err != nil {
			return err
		}
		if err := errors.Join(resolveMemberNotices(ctx, tx, id), resolveHeldNotice(ctx, tx)); err != nil {
			return err
		}
		return auditDetails(ctx, tx, actor.UUID, "plan_member.remove", map[string]any{"user_uuid": m.UserUUID, "plan": m.PlanID, "plan_name": m.PlanName})
	})
	if err != nil {
		planMemberError(w, err)
		return
	}
	respond(w, 200, map[string]any{"removed": true})
}

// planGiven is what a plan gave on one server that the person didn't have.
type planGiven struct {
	AllLibraries     bool     `json:"all_libraries"`
	LibraryIDs       []string `json:"library_ids"`
	AllowDownloads   bool     `json:"allow_downloads"`
	Allow4KTranscode bool     `json:"allow_4k_transcode"`
	AllowLiveTV      bool     `json:"allow_live_tv"`
	// before is the libraries someone had until the plan gave them all.
	before []string
}

// storedPlanGiven is planGiven as plan_access keeps it.
type storedPlanGiven struct {
	planGiven
	Before []string `json:"libraries_before,omitempty"`
}

func readPlanGiven(text string) (planGiven, error) {
	var stored storedPlanGiven
	err := json.Unmarshal([]byte(text), &stored)
	g := stored.planGiven
	g.before = stored.Before
	if g.LibraryIDs == nil {
		g.LibraryIDs = []string{}
	}
	return g, err
}

func (g planGiven) stored() (string, error) {
	text, err := json.Marshal(storedPlanGiven{g, g.before})
	return string(text), err
}

// with is what was given before together with one more step.
func (g planGiven) with(step planGiven) planGiven {
	if step.AllLibraries && !g.AllLibraries {
		g.AllLibraries, g.before = true, step.before
	}
	for _, id := range step.LibraryIDs {
		if !slices.Contains(g.LibraryIDs, id) {
			g.LibraryIDs = append(g.LibraryIDs, id)
		}
	}
	g.AllowDownloads = g.AllowDownloads || step.AllowDownloads
	g.Allow4KTranscode = g.Allow4KTranscode || step.Allow4KTranscode
	g.AllowLiveTV = g.AllowLiveTV || step.AllowLiveTV
	return g
}
