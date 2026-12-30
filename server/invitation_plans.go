package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"
)

// Invitations that offer plans: whoever accepts one picks a plan and joins it.

var (
	errPickPlan        = errors.New("the invitation offers several plans")
	errPlanNotInvited  = errors.New("the invitation doesn't offer this plan")
	maxInvitationPlans = 20
)

// invitedPlans are the plans an invitation offers, in the order they are shown.
func invitedPlans(ctx context.Context, tx *sql.Tx, invite int64) ([]plan, error) {
	ids, err := memberIDs(ctx, tx, "SELECT plan_id FROM invitation_plans WHERE invite_id=? ORDER BY position", invite)
	if err != nil {
		return nil, err
	}
	plans := make([]plan, 0, len(ids))
	for _, id := range ids {
		p, err := readPlan(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		plans = append(plans, p)
	}
	return plans, nil
}

// chosenInvitedPlan is the plan someone accepts an invitation with, or nil when
// it gives servers instead. The only plan doesn't have to be picked.
func chosenInvitedPlan(ctx context.Context, tx *sql.Tx, invite int64, picked *int64) (*plan, error) {
	plans, err := invitedPlans(ctx, tx, invite)
	if err != nil {
		return nil, err
	}
	if picked != nil {
		if i := slices.IndexFunc(plans, func(p plan) bool { return p.ID == *picked }); i >= 0 {
			return &plans[i], nil
		}
		return nil, errPlanNotInvited
	}
	switch len(plans) {
	case 0:
		return nil, nil
	case 1:
		return &plans[0], nil
	}
	return nil, errPickPlan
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

// invitationGrants are the servers an invitation is saved with: everything its
// plans give together, or the ones chosen. Each is checked.
func invitationGrants(ctx context.Context, tx *sql.Tx, planIDs []int64, chosen []InvitationGrant) ([]InvitationGrant, error) {
	grants := chosen
	if len(planIDs) > 0 {
		if err := requireSubscriptions(ctx, tx); err != nil {
			return nil, err
		}
		plans := make([]plan, 0, len(planIDs))
		for _, id := range planIDs {
			p, err := readPlan(ctx, tx, id)
			if err != nil {
				return nil, err
			}
			if p.ArchivedAt != nil {
				return nil, errPlanArchived
			}
			plans = append(plans, p)
		}
		grants = plansGrants(plans)
	}
	if len(grants) > 20 {
		return nil, ErrConflict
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

// plansGrants is everything several plans give together. Nobody is given this:
// it says which servers and libraries an invitation can lead to.
func plansGrants(plans []plan) []InvitationGrant {
	all := []InvitationGrant{}
	for _, p := range plans {
		for _, g := range p.grants() {
			i := slices.IndexFunc(all, func(o InvitationGrant) bool { return o.ServerID == g.ServerID })
			if i < 0 {
				g.LibraryIDs = append([]string{}, g.LibraryIDs...)
				all = append(all, g)
				continue
			}
			o := &all[i]
			o.AllLibraries = o.AllLibraries || g.AllLibraries
			o.AllowDownloads = o.AllowDownloads || g.AllowDownloads
			allow4K, liveTV := o.Allows4KTranscode() || g.Allows4KTranscode(), o.AllowsLiveTV() || g.AllowsLiveTV()
			o.Allow4KTranscode, o.AllowLiveTV = &allow4K, &liveTV
			for _, id := range g.LibraryIDs {
				if !slices.Contains(o.LibraryIDs, id) {
					o.LibraryIDs = append(o.LibraryIDs, id)
				}
			}
			if o.AllLibraries {
				o.LibraryIDs = []string{}
			}
		}
	}
	return all
}

func writeInvitationPlans(ctx context.Context, tx *sql.Tx, invite int64, plans []int64) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM invitation_plans WHERE invite_id=?", invite); err != nil {
		return err
	}
	for i, id := range plans {
		if _, err := tx.ExecContext(ctx, "INSERT INTO invitation_plans(invite_id,plan_id,position) VALUES(?,?,?)", invite, id, i); err != nil {
			return err
		}
	}
	return nil
}

// updatePlanInvitations gives the invitations that offer a plan its new
// servers. Someone in the middle of accepting one gets what they were shown.
func updatePlanInvitations(ctx context.Context, tx *sql.Tx, p plan) error {
	invites, err := memberIDs(ctx, tx, "SELECT i.id FROM invites i JOIN invitation_plans ip ON ip.invite_id=i.id WHERE ip.plan_id=? AND i.archived_at IS NULL", p.ID)
	if err != nil {
		return err
	}
	for _, id := range invites {
		plans, err := invitedPlans(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := writeInvitationGrants(ctx, tx, id, plansGrants(plans)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE invites SET revision=revision+1,updated_at=? WHERE id=?", utcTimestamp(time.Now()), id); err != nil {
			return err
		}
	}
	return nil
}

// joinInvitedPlan finishes what an invitation says about subscriptions once it
// set up someone's accounts: whether they see them, and the plan they picked,
// with the free trial if the plan has one. The invitation made their accounts,
// so all of that access ends with the plan.
func joinInvitedPlan(ctx context.Context, tx *sql.Tx, job string) error {
	var invite int64
	var user string
	var planID sql.NullInt64
	if err := tx.QueryRowContext(ctx, "SELECT invite_id,user_uuid,plan_id FROM provisioning_jobs WHERE id=?", job).Scan(&invite, &user, &planID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE provisioning_jobs SET sign_up=NULL,try_at=NULL WHERE id=?", job); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE user_accounts SET subscriptions_hidden=(SELECT 1-show_subscriptions FROM invites WHERE id=?) WHERE uuid=?", invite, user); err != nil || !planID.Valid {
		return err
	}
	p, err := readPlan(ctx, tx, planID.Int64)
	if err != nil {
		return err
	}
	now := time.Now()
	// Their place was held since they began, so only a count from before this
	// membership could say the plan is full.
	joining := joiningMember{user: user, plan: p, trial: p.TrialDays != nil, endsAll: true}
	joining.plan.MaxMembers = nil
	payment, err := signUpPayment(ctx, tx, job)
	if err != nil {
		return err
	}
	if payment.subscription != "" {
		joining.trial, joining.every = false, payment.price.Every
	} else if pays, err := paysWithInvitation(ctx, tx, p); err != nil {
		return err
	} else if pays {
		// The payment was stopped before an administrator finished this.
		settings, err := readSubscriptionSettings(ctx, tx)
		if err != nil {
			return err
		}
		joining.payWithin = max(1, settings.GraceDays)
	}
	id, err := newPlanMember(ctx, tx, joining, now)
	if err != nil {
		return err
	}
	if payment.subscription != "" {
		if err := payment.paysFor(ctx, tx, id, now); err != nil {
			return err
		}
	}
	if joining.payWithin > 0 {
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

// paysWithInvitation is true when someone has to pay for a plan before an
// invitation sets anything up. They don't when the plan is free or starts with
// a trial, and when they couldn't manage the payments afterwards, because
// payments are closed or they can't sign in to MUM with their new media server
// account. Then they join right away and an administrator collects.
func paysWithInvitation(ctx context.Context, tx *sql.Tx, p plan) (bool, error) {
	if p.Price == nil || p.TrialDays != nil {
		return false, nil
	}
	if open, err := paymentsOpen(ctx, tx); err != nil || !open {
		return false, err
	}
	var signsIn bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM plan_servers ps JOIN media_servers s ON s.id=ps.server_id WHERE ps.plan_id=? AND s.service_type IN "+serviceSignInTypesSQL+")", p.ID).Scan(&signsIn); err != nil {
		return false, err
	}
	users, _ := serviceSignInSettings(ctx, tx)
	return users && signsIn, nil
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

// validInvitationAccess checks that an invitation offers either plans, whose
// own length counts, or 1 to 20 servers.
func validInvitationAccess(plans []int64, grants []InvitationGrant, days any) bool {
	if len(plans) == 0 {
		return len(grants) > 0 && len(grants) <= 20
	}
	seen := map[int64]bool{}
	for _, id := range plans {
		if id < 1 || seen[id] {
			return false
		}
		seen[id] = true
	}
	return len(plans) <= maxInvitationPlans && len(grants) == 0 && days == nil
}

// invitedPlanOffer is a plan the way someone with an invitation sees it.
type invitedPlanOffer struct {
	source            plan
	IncludedLibraries []planLibrary `json:"included_libraries"`
	planOffer
	// PayFirst is set when they pay before anything is set up.
	PayFirst bool `json:"pay_first"`
	// Full is set when every place is taken.
	Full bool `json:"full"`
}

// pickedPlan reads which plan of an invitation someone looks at, if any.
func pickedPlan(w http.ResponseWriter, r *http.Request) (*int64, bool) {
	raw := r.URL.Query().Get("plan")
	if raw == "" {
		return nil, true
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id < 1 {
		fail(w, 400, "INVALID_PLAN_CHOICE", "plan must be the ID of one of the invitation's plans")
		return nil, false
	}
	return &id, true
}

// publicInvitedPlans are the plans someone sees on an invitation, and the one
// they picked. It fails when that one, or every plan, can't be joined now.
func (a *App) publicInvitedPlans(ctx context.Context, invite int64, picked *int64) ([]invitedPlanOffer, *plan, error) {
	offers := []invitedPlanOffer{}
	tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback()
	plans, err := invitedPlans(ctx, tx, invite)
	if err != nil {
		return nil, nil, err
	}
	var chosen *plan
	if picked != nil || len(plans) <= 1 {
		if chosen, err = chosenInvitedPlan(ctx, tx, invite, picked); err != nil {
			return nil, nil, err
		}
		if err := checkInvitedPlan(ctx, tx, chosen); err != nil {
			return nil, nil, err
		}
	}
	var closed error
	joinable := false
	for _, p := range plans {
		err := checkInvitedPlan(ctx, tx, &p)
		full := errors.Is(err, errPlanFull)
		switch {
		case err == nil:
			joinable = true
		case full:
			closed = errPlanFull
		case errors.Is(err, errPlanArchived) || errors.Is(err, errSubscriptionsOff):
			if closed == nil {
				closed = err
			}
			continue
		default:
			return nil, nil, err
		}
		offer := invitedPlanOffer{Full: full, source: p}
		if offer.PayFirst, err = paysWithInvitation(ctx, tx, p); err != nil {
			return nil, nil, err
		}
		if offer.planOffer, err = readPlanOffer(ctx, tx, p); err != nil {
			return nil, nil, err
		}
		offers = append(offers, offer)
	}
	if len(plans) > 0 && !joinable {
		return nil, nil, closed
	}
	return offers, chosen, nil
}

// invitedPlanError answers someone whose invitation's plan can't be joined,
// and reports whether it did.
func invitedPlanError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, errPlanFull):
		fail(w, 409, "PLAN_FULL", "Every place on this plan is taken")
	case errors.Is(err, errPickPlan) || errors.Is(err, errPlanNotInvited) || errors.Is(err, errNoYearlyPrice):
		fail(w, 400, "INVALID_PLAN_CHOICE", "Pick one of the invitation's plans, paid every month or year")
	case errors.Is(err, errSubscriptionsOff) || errors.Is(err, errPlanArchived):
		fail(w, 410, "INVITATION_UNAVAILABLE", "This invitation's plan isn't offered any more")
	default:
		return false
	}
	return true
}
