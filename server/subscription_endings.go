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

// Ending a plan's access. Once someone's time is over their access is taken
// from every server of the plan: at once, or after the grace period when they
// paid for the plan and it isn't their free trial. Only what the plan gave is taken, unless nothing else is
// left there or the member was added with "End all their access". Then the
// account is turned off, which saves what it had, so paying again gives it
// back. A Plex friend can also be removed, which frees their place.
//
// Nothing here runs while Subscriptions is off.

const (
	planEndingEvery = 30 * time.Second
	// How long until an ending that couldn't finish is tried again.
	planRetrySoon = time.Minute
	planRetry     = 15 * time.Minute
	// More endings than this in a day, that are also more than a fifth of all
	// members, wait for an administrator: many people running out at once is
	// more likely a mistake than a coincidence.
	planEndingsAllowed = 5

	noticeSubscriptionEnding = "SUBSCRIPTION_ENDING"
	noticeSubscriptionDue    = "SUBSCRIPTION_DUE"
	noticeSubscriptionEnded  = "SUBSCRIPTION_ENDED"
	noticeEndingsHeld        = "SUBSCRIPTION_ENDINGS_HELD"
)

// planEndingRetries are the reasons an ending is tried again by itself.
var planEndingRetries = []string{planUnavailable, planBusy, planInterrupted, planUncertain, planInvited}

func (a *App) runPlanEndingsLoop(ctx context.Context) {
	for {
		if err := a.checkPlanEndings(ctx); err != nil && ctx.Err() == nil {
			a.logger.Warn("Could not check for plans that ended", "code", strconv.Quote(consoleErrorCode(err)))
		}
		timer := time.NewTimer(planEndingEvery)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-a.scheduler.planEndingsWake:
			timer.Stop()
		case <-timer.C:
		}
	}
}

// wakePlanEndings checks for endings now instead of at the next turn.
func (a *App) wakePlanEndings() {
	select {
	case a.scheduler.planEndingsWake <- struct{}{}:
	default:
	}
}

// checkPlanEndings notes whose time is over or almost over, and starts taking
// the access that is due.
func (a *App) checkPlanEndings(ctx context.Context) error {
	if settings, err := readSubscriptionSettings(ctx, a.store.reader); err != nil || !settings.Enabled {
		return err
	}
	var runs []planAccessRun
	cancels := false
	err := a.store.write(ctx, func(tx *sql.Tx) error {
		runs, cancels = nil, false
		settings, err := readSubscriptionSettings(ctx, tx)
		if err != nil || !settings.Enabled {
			return err
		}
		now := time.Now()
		if err := notePlanEndings(ctx, tx, settings, now); err != nil {
			return err
		}
		if err := holdPlanEndings(ctx, tx, now); err != nil {
			return err
		}
		if err := settleInvitedMembers(ctx, tx, now); err != nil {
			return err
		}
		if cancels, err = cancelUnpaid(ctx, tx, now); err != nil {
			return err
		}
		due, err := memberIDs(ctx, tx, `SELECT id FROM plan_members WHERE ended_at IS NULL AND access_ended_at IS NULL AND run_token IS NULL AND by_stripe=0 AND (held_at IS NULL OR end_approved=1)
		 AND julianday(grace_ends_at)<=julianday(?1) AND (try_end_at IS NULL OR julianday(try_end_at)<=julianday(?1)) ORDER BY grace_ends_at,id LIMIT 20`, utcTimestamp(now))
		if err != nil {
			return err
		}
		for _, id := range due {
			next, err := moveToNextPlan(ctx, tx, id, now)
			if err != nil {
				return err
			}
			var run planAccessRun
			if next != 0 {
				run, err = a.claimPlanGiving(ctx, tx, next)
			} else {
				run, err = a.claimPlanEnding(ctx, tx, id, now)
			}
			if err != nil {
				return err
			}
			runs = append(runs, run)
		}
		changing, err := a.goOnChanging(ctx, tx, now)
		runs = append(runs, changing...)
		return err
	})
	if err != nil {
		return err
	}
	for _, run := range runs {
		a.startPlanRun(run)
	}
	if cancels {
		a.wakeStripe()
	}
	return nil
}

func memberIDs(ctx context.Context, tx *sql.Tx, query string, args ...any) ([]int64, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// textIDs is memberIDs for IDs that are text.
func textIDs(ctx context.Context, tx *sql.Tx, query string, args ...any) ([]string, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// notePlanEndings reminds people the day before, and sets when the access of
// those whose time is over ends. The grace period starts when MUM sees it, so
// nobody loses access without notice because MUM was off. Members who pay
// through Stripe follow their payments instead.
func notePlanEndings(ctx context.Context, tx *sql.Tx, settings subscriptionSettings, now time.Time) error {
	at := utcTimestamp(now)
	soon, err := memberIDs(ctx, tx, `SELECT id FROM plan_members WHERE ended_at IS NULL AND by_stripe=0 AND moves_at_end=0 AND reminded_at IS NULL AND julianday(ends_at)>julianday(?1) AND julianday(ends_at)<=julianday(?1)+1
	 AND julianday(ends_at)-julianday(started_at)>1.5`, at)
	if err != nil {
		return err
	}
	for _, id := range soon {
		if _, err := tx.ExecContext(ctx, "UPDATE plan_members SET reminded_at=? WHERE id=?", at, id); err != nil {
			return err
		}
		if err := notifyMember(ctx, tx, id, noticeSubscriptionEnding, now); err != nil {
			return err
		}
	}
	for _, paid := range []bool{false, true} {
		over, err := memberIDs(ctx, tx, `SELECT m.id FROM plan_members m JOIN plans p ON p.id=m.plan_id WHERE m.ended_at IS NULL AND m.by_stripe=0 AND m.access_ended_at IS NULL AND m.grace_ends_at IS NULL
		 AND julianday(m.ends_at)<=julianday(?) AND (p.price_amount IS NOT NULL AND m.trial=0 AND m.moves_at_end=0)=?`, at, paid)
		if err != nil {
			return err
		}
		grace := now
		if paid {
			grace = now.AddDate(0, 0, settings.GraceDays)
		}
		for _, id := range over {
			if _, err := tx.ExecContext(ctx, "UPDATE plan_members SET grace_ends_at=?,revision=revision+1,updated_at=? WHERE id=?", utcTimestamp(grace), at, id); err != nil {
				return err
			}
			if err := resolveMemberNotices(ctx, tx, id); err != nil {
				return err
			}
			if !grace.After(now) {
				continue
			}
			if err := errors.Join(notifyMember(ctx, tx, id, noticeSubscriptionDue, now), notifyAboutMember(ctx, tx, id, noticeSubscriptionDue, now)); err != nil {
				return err
			}
		}
	}
	return nil
}

// holdPlanEndings keeps new endings waiting when there are too many at once.
func holdPlanEndings(ctx context.Context, tx *sql.Tx, now time.Time) error {
	at := utcTimestamp(now)
	const fresh = `ended_at IS NULL AND access_ended_at IS NULL AND ending_at IS NULL AND held_at IS NULL AND end_approved=0 AND julianday(grace_ends_at)<=julianday(?1)`
	var waiting, held, recent, members int
	if err := tx.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM plan_members WHERE `+fresh+`),
	 (SELECT count(*) FROM plan_members WHERE ended_at IS NULL AND held_at IS NOT NULL),
	 (SELECT count(*) FROM plan_members WHERE end_approved=0 AND julianday(ending_at)>julianday(?1)-1),
	 (SELECT count(*) FROM plan_members WHERE ended_at IS NULL)`, at).Scan(&waiting, &held, &recent, &members); err != nil {
		return err
	}
	total := waiting + held + recent
	if waiting == 0 || total <= planEndingsAllowed || total*5 <= members {
		return nil
	}
	if _, err := tx.ExecContext(ctx, "UPDATE plan_members SET held_at=?1,revision=revision+1,updated_at=?1 WHERE "+fresh, at); err != nil {
		return err
	}
	return noticeHeldEndings(ctx, tx, at)
}

// noticeHeldEndings tells administrators, once, that endings are held.
func noticeHeldEndings(ctx context.Context, tx *sql.Tx, at string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO admin_notifications(notification_type,audience,occurred_at) SELECT ?,'administrators',?
	 WHERE NOT EXISTS(SELECT 1 FROM admin_notifications WHERE notification_type=? AND resolved=0)`, noticeEndingsHeld, at, noticeEndingsHeld)
	return err
}

// resolveHeldNotice closes the notice once no ending is held any more.
func resolveHeldNotice(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `UPDATE admin_notifications SET resolved=1 WHERE notification_type=? AND resolved=0
	 AND NOT EXISTS(SELECT 1 FROM plan_members WHERE ended_at IS NULL AND held_at IS NOT NULL)`, noticeEndingsHeld)
	return err
}

// settleInvitedMembers marks the access as given once someone accepted the
// invitation that gives it back.
func settleInvitedMembers(ctx context.Context, tx *sql.Tx, now time.Time) error {
	// An emailed invitation makes the account only once it is accepted.
	if _, err := tx.ExecContext(ctx, `UPDATE plan_access SET service_uuid=(SELECT min(a.uuid) FROM service_links l JOIN service_accounts a ON a.uuid=l.service_uuid JOIN plan_members m ON m.user_uuid=l.user_uuid
	  WHERE m.id=plan_access.member_id AND a.server_id=plan_access.server_id AND l.link_kind='owner' AND a.removed_at IS NULL HAVING count(*)=1)
	 WHERE code=? AND service_uuid IS NULL`, planInvited); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE plan_access SET state='given',code=NULL,updated_at=? WHERE code=? AND member_id IN (SELECT m.id FROM plan_members m WHERE m.run_token IS NULL AND `+currentMembershipSQL+`)
	 AND service_uuid IN (SELECT a.uuid FROM service_accounts a WHERE a.is_active=1 AND a.removed_at IS NULL AND NOT EXISTS(SELECT 1 FROM service_access_suspensions x WHERE x.service_uuid=a.uuid))`,
		utcTimestamp(now), planInvited)
	return err
}

// claimPlanEnding makes one run the only one that may end a member's access.
// It acts with the owner's authority, through a key that is good only for
// this ending (see planRunAuthority).
func (a *App) claimPlanEnding(ctx context.Context, tx *sql.Tx, member int64, now time.Time) (planAccessRun, error) {
	run := planAccessRun{app: a, member: member, access: randomToken(), token: newUUID(), ending: true}
	if err := tx.QueryRowContext(ctx, "SELECT uuid FROM user_accounts WHERE kind='owner'").Scan(&run.actor); err != nil {
		return run, err
	}
	at := utcTimestamp(now)
	if _, err := tx.ExecContext(ctx, "UPDATE plan_members SET run_token=?,run_key=?,ending_at=coalesce(ending_at,?),held_at=NULL,try_end_at=NULL,next_plan_id=NULL,moves_at_end=0,changed=0,updated_at=? WHERE id=?",
		run.token, tokenHash(run.access), at, at, member); err != nil {
		return run, err
	}
	_, err := tx.ExecContext(ctx, "UPDATE plan_access SET state='pending',code=NULL,updated_at=? WHERE member_id=? AND state<>'ended'", at, member)
	return run, err
}

// planRunAuthority accepts the key of a run in place of a session: only for
// the owner, while Subscriptions is on, and only to end the access of a member
// whose time is over, or to give a current member theirs.
func planRunAuthority(ctx context.Context, tx *sql.Tx, actor, access string) (bool, error) {
	var valid bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM plan_members m JOIN subscription_settings s ON s.singleton=1 AND s.enabled=1 JOIN user_accounts o ON o.uuid=? AND o.kind='owner'
	 WHERE m.run_key=? AND m.run_token IS NOT NULL AND m.access_ended_at IS NULL AND iif(m.ending_at IS NULL,`+currentMembershipSQL+`,m.ended_at IS NULL AND julianday(m.grace_ends_at)<=julianday('now')))`, actor, tokenHash(access)).Scan(&valid)
	return valid, err
}

// sessionOrPlanAuthority is accountPreferenceAuthority for work that giving or
// ending a plan does too.
func sessionOrPlanAuthority(ctx context.Context, tx *sql.Tx, actor, access string) error {
	if len(access) != 43 {
		return ErrForbidden
	}
	running, err := planRunAuthority(ctx, tx, actor, access)
	if err != nil {
		return err
	}
	if running {
		_, err := loadPrincipal(ctx, tx, actor)
		return err
	}
	return accountPreferenceAuthority(ctx, tx, actor, access)
}

// retryPlanAccess is how long to wait before trying again what didn't work out
// for a member, or 0 when trying again wouldn't help.
func retryPlanAccess(ctx context.Context, tx *sql.Tx, member int64) (time.Duration, error) {
	rows, err := tx.QueryContext(ctx, "SELECT code FROM plan_access WHERE member_id=? AND state='attention'", member)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var wait time.Duration
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return 0, err
		}
		switch {
		case !slices.Contains(planEndingRetries, code):
		case code == planUncertain || code == planBusy || code == planInterrupted:
			// An unknown outcome keeps its server locked for other changes, and
			// what only stopped can go on.
			wait = planRetrySoon
		case wait == 0:
			wait = planRetry
		}
	}
	return wait, rows.Err()
}

// finishPlanEnding says when to try again, or that the access has ended.
func finishPlanEnding(ctx context.Context, tx *sql.Tx, member int64) error {
	wait, err := retryPlanAccess(ctx, tx, member)
	if err != nil {
		return err
	}
	now := time.Now()
	if wait > 0 {
		_, err := tx.ExecContext(ctx, "UPDATE plan_members SET try_end_at=? WHERE id=?", utcTimestamp(now.Add(wait)), member)
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE plan_members SET access_ended_at=?,revision=revision+1,updated_at=? WHERE id=?", utcTimestamp(now), utcTimestamp(now), member); err != nil {
		return err
	}
	return errors.Join(resolveMemberNotices(ctx, tx, member), notifyMember(ctx, tx, member, noticeSubscriptionEnded, now), notifyAboutMember(ctx, tx, member, noticeSubscriptionEnded, now))
}

// planAccessRow is what MUM knows about one server of a membership.
type planAccessRow struct {
	serverID           int64
	service            sql.NullString
	given              planGiven
	turnedOff, removed bool
	endsAll            bool
	removeFromPlex     bool
	user               string
}

func (p planAccessRun) row(ctx context.Context, server int64) (planAccessRow, error) {
	r := planAccessRow{serverID: server}
	var given string
	err := p.app.store.reader.QueryRowContext(ctx, `SELECT x.service_uuid,x.given,x.turned_off,x.removed,m.ends_all_access,s.remove_from_plex,m.user_uuid
	 FROM plan_access x JOIN plan_members m ON m.id=x.member_id JOIN subscription_settings s ON s.singleton=1 WHERE x.member_id=? AND x.server_id=?`, p.member, server).
		Scan(&r.service, &given, &r.turnedOff, &r.removed, &r.endsAll, &r.removeFromPlex, &r.user)
	if err != nil {
		return r, err
	}
	r.given, err = readPlanGiven(given)
	return r, err
}

// take ends the access on one server. It returns why it couldn't, or nothing.
func (p planAccessRun) take(ctx context.Context, server int64) (string, error) {
	if code, err := p.lookUp(ctx, server); err != nil || code != "" {
		return code, err
	}
	row, err := p.row(ctx, server)
	if err != nil {
		return "", err
	}
	if !row.endsAll && !row.turnedOff && row.given.empty() {
		return "", nil
	}
	account, found, err := p.takenAccount(ctx, row)
	if err != nil {
		return "", err
	}
	if !found {
		return p.unaccepted(ctx, row)
	}
	if code := account.keeps(); code != "" {
		return code, nil
	}
	// Someone else already turned the account off: there is nothing to take.
	if !account.active && !row.turnedOff {
		return "", nil
	}
	if account.active {
		if code := p.sync(ctx, server); code != "" {
			return code, nil
		}
		if account, found, err = p.takenAccount(ctx, row); err != nil || !found {
			return "", err
		}
		if code := account.keeps(); code != "" {
			return code, nil
		}
		if !account.active {
			return "", nil
		}
		if !row.endsAll && !account.nothingBut(row.given) {
			return p.takeGiven(ctx, row)
		}
		if code, err := p.change(ctx, server, account.uuid, planStep{kind: stepTurnOff}, editOperationInput{Action: editDisableAccess}); err != nil || code != "" {
			return code, err
		}
	}
	return p.removeFromPlex(ctx, server, account)
}

// unaccepted keeps an ending going while the person can still accept the
// emailed invitation they joined with, which would give them the access.
func (p planAccessRun) unaccepted(ctx context.Context, row planAccessRow) (string, error) {
	if row.service.Valid {
		return "", nil
	}
	tx, err := p.app.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	open, err := openInvitation(ctx, tx, row.user, row.serverID)
	if err == nil && open {
		return planInvited, nil
	}
	return "", err
}

// takeGiven takes back what the plan gave and leaves the rest.
func (p planAccessRun) takeGiven(ctx context.Context, row planAccessRow) (string, error) {
	for range 4 {
		account, found, err := p.takenAccount(ctx, row)
		if err != nil || !found {
			return "", err
		}
		step, op := account.taking(row.given)
		if op.Action == "" {
			break
		}
		if code, err := p.change(ctx, row.serverID, account.uuid, step, op); err != nil || code != "" {
			return code, err
		}
	}
	return "", p.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE plan_access SET given='{}' WHERE member_id=? AND server_id=?", p.member, row.serverID)
		return err
	})
}

// removeFromPlex ends the friendship of someone who has nothing left on any
// server of this Plex owner. Their account in MUM and its history stay.
func (p planAccessRun) removeFromPlex(ctx context.Context, server int64, account planAccount) (string, error) {
	row, err := p.row(ctx, server)
	if err != nil || !sharesServer(account.kind) || !row.turnedOff || row.removed || !row.removeFromPlex {
		return "", err
	}
	return p.change(ctx, server, account.uuid, planStep{kind: stepRemove}, editOperationInput{Action: "delete_users", KeepRecords: true})
}

// takenAccount is the account the plan's access was given to, or the person's
// account there when nothing was. An account that is gone or belongs to
// someone else now is not found.
func (p planAccessRun) takenAccount(ctx context.Context, row planAccessRow) (planAccount, bool, error) {
	tx, err := p.app.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return planAccount{}, false, err
	}
	defer tx.Rollback()
	id := row.service.String
	if !row.service.Valid {
		var count int
		var only sql.NullString
		if err := tx.QueryRowContext(ctx, memberAccountsSQL, row.user, row.serverID).Scan(&count, &only); err != nil || count != 1 {
			return planAccount{}, false, err
		}
		id = only.String
	}
	var theirs bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM service_links l JOIN service_accounts a ON a.uuid=l.service_uuid WHERE l.service_uuid=? AND l.user_uuid=? AND l.link_kind='owner' AND a.server_id=? AND a.removed_at IS NULL)`, id, row.user, row.serverID).Scan(&theirs); err != nil || !theirs {
		return planAccount{}, false, err
	}
	account, err := readPlanAccount(ctx, tx, id, p.actor)
	return account, err == nil, err
}

// keeps is why an account's access is never taken by a plan, or nothing.
func (c planAccount) keeps() string {
	switch {
	case c.protected || c.staff || c.kept:
		return planProtected
	case c.invited():
		return planInvited
	}
	return ""
}

// invited is true while the person still has to accept an invitation.
func (c planAccount) invited() bool {
	return c.suspension == "reenable_pending" || c.pending && !c.active
}

func (g planGiven) empty() bool {
	return !g.AllLibraries && len(g.LibraryIDs) == 0 && !g.AllowDownloads && !g.AllowLiveTV && !g.Allow4KTranscode
}

// nothingBut is true when every library the account sees came from the plan.
func (c planAccount) nothingBut(g planGiven) bool {
	if !changesLibraries(c.kind) {
		return false
	}
	if g.AllLibraries {
		return c.all && len(commonIDs(g.before, c.available)) == 0
	}
	held := commonIDs(c.held, c.available)
	return !c.all && len(held) > 0 && len(commonIDs(held, g.LibraryIDs)) == len(held)
}

// commonIDs is the values that are also in set.
func commonIDs(values, set []string) []string {
	out := []string{}
	for _, v := range values {
		if slices.Contains(set, v) {
			out = append(out, v)
		}
	}
	return out
}

// taking is the next change that takes back something the plan gave and the
// account still has, or an empty action. Libraries someone set by hand since,
// from a list to all of them or the other way round, are left alone.
func (c planAccount) taking(g planGiven) (planStep, editOperationInput) {
	off := false
	if changesLibraries(c.kind) {
		if g.AllLibraries && c.all {
			libraries := commonIDs(g.before, c.available)
			slices.Sort(libraries)
			return planStep{stepTake, planGiven{AllLibraries: true}}, editOperationInput{Action: "update_libraries", LibraryIDs: libraries}
		}
		if libraries := commonIDs(commonIDs(g.LibraryIDs, c.held), c.available); !c.all && len(libraries) > 0 {
			slices.Sort(libraries)
			return planStep{stepTake, planGiven{LibraryIDs: libraries}}, editOperationInput{Action: "update_libraries", RemoveLibraryIDs: libraries}
		}
	}
	step, op := planStep{kind: stepTake}, editOperationInput{Action: "update_features"}
	if g.AllowDownloads && c.downloads && changesDownloads(c.kind) {
		step.AllowDownloads, op.AllowDownloads = true, &off
	}
	if g.AllowLiveTV && c.liveTV && hasLiveTV(c.kind) {
		step.AllowLiveTV, op.AllowLiveTV = true, &off
	}
	if step.AllowDownloads || step.AllowLiveTV {
		return step, op
	}
	if g.Allow4KTranscode && c.transcodes && transcodePolicySupported(c.kind) {
		return planStep{stepTake, planGiven{Allow4KTranscode: true}}, editOperationInput{Action: "set_4k_transcode", Allow4KTranscode: &off}
	}
	return planStep{}, editOperationInput{}
}

// turnOn gives an account its access back that ending the plan turned off.
func (p planAccessRun) turnOn(ctx context.Context, server int64) (string, error) {
	row, err := p.row(ctx, server)
	if err != nil || !row.turnedOff {
		return "", err
	}
	account, found, err := p.takenAccount(ctx, row)
	if err != nil {
		return "", err
	}
	if !found || account.suspension != "disabled" {
		// Someone turned it on by hand, or it is gone.
		return "", p.write(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, "UPDATE plan_access SET turned_off=0,removed=0 WHERE member_id=? AND server_id=?", p.member, server)
			return err
		})
	}
	return p.change(ctx, server, account.uuid, planStep{kind: stepTurnOn}, editOperationInput{Action: editEnableAccess})
}

// notifyMember tells the person on the plan.
func notifyMember(ctx context.Context, tx *sql.Tx, member int64, kind string, now time.Time) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO admin_notifications(notification_type,audience,recipient_uuid,member_id,occurred_at) SELECT ?,'recipient',user_uuid,id,? FROM plan_members WHERE id=?", kind, utcTimestamp(now), member)
	return err
}

// notifyAboutMember tells the administrators.
func notifyAboutMember(ctx context.Context, tx *sql.Tx, member int64, kind string, now time.Time) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO admin_notifications(notification_type,audience,member_id,occurred_at) VALUES(?,'administrators',?,?)", kind, member, utcTimestamp(now))
	return err
}

func resolveMemberNotices(ctx context.Context, tx *sql.Tx, member int64) error {
	_, err := tx.ExecContext(ctx, "UPDATE admin_notifications SET resolved=1 WHERE member_id=? AND resolved=0", member)
	return err
}

// subscriptionNotice is what a notice about a membership says. Who is the
// member's name, set only on administrators' notices.
type subscriptionNotice struct {
	Kind, Plan, Who, AccessEnds string
	// Next is the plan they moved to when this one ended.
	Next string
	// Trial is set for a free trial, and Left when part of the access couldn't
	// be given or taken.
	Resolved, Left, Trial bool
	// ByStripe is set while Stripe takes the member's payments.
	ByStripe bool
	// SignUp is set for someone who paid while accepting an invitation and whose
	// accounts aren't set up yet, and Review when an administrator has to look.
	SignUp, Review bool
}

// daysLeft says how long is left in whole days, rounded up.
func daysLeft(left time.Duration) string {
	days := int((left + 24*time.Hour - 1) / (24 * time.Hour))
	if days <= 1 {
		return "less than a day"
	}
	return strconv.Itoa(days) + " days"
}

func (n subscriptionNotice) text() (title, message string) {
	// Days left instead of a date, which depends on the reader's timezone.
	left := ""
	if at, err := time.Parse(time.RFC3339, n.AccessEnds); err == nil {
		left = daysLeft(time.Until(at))
	}
	switch n.Kind {
	case noticeEndingsHeld:
		if n.Resolved {
			return "Plans ending", "The plans that ended at once were checked."
		}
		return "Plans waiting for you", "Many plans ended at once, so MUM kept everyone's access. Check who should lose theirs on Subscriptions."
	case noticePaidWrong:
		if n.SignUp {
			message = n.Who + " paid for " + n.Plan + " with an invitation, but MUM couldn't set up their access yet."
			switch {
			case n.Resolved:
				message = n.Who + " paid for " + n.Plan + " with an invitation. Their access is set up now."
			case n.Review:
				message += " Open the invitation and review their sign-up. If it isn't finished a day after they paid, MUM cancels the subscription."
			default:
				message += " MUM keeps trying for a day and then cancels the subscription."
			}
			return "A paid sign-up isn't finished", message
		}
		return "A payment needs you", n.Who + " paid for " + n.Plan + " but can't be on that plan. MUM cancelled the subscription. Refund them in Stripe if they were charged."
	case noticeSubscriptionStarted:
		message = n.Who + " started " + n.Plan + "."
		if n.Trial {
			message = n.Who + " started a free trial of " + n.Plan + "."
		}
		if n.Left && !n.Resolved {
			message += " MUM couldn't give all of the access yet. Check them on Subscriptions."
		}
		return "Plan started", message
	case noticeSubscriptionEnding:
		if n.Trial {
			return "Your free trial of " + n.Plan + " ends soon", "Less than a day is left. Open Subscription in your account to see how to keep the plan."
		}
		return "Your " + n.Plan + " plan ends soon", "Less than a day is left. Open Subscription in your account to see how to keep it."
	case noticeSubscriptionDue:
		if n.Who == "" {
			title, message = "Payment due for "+n.Plan, "Your "+n.Plan+" plan isn't paid."
			if !n.Resolved && left != "" {
				message += " Your access ends in " + left + "."
			}
			return title, message
		}
		title, message = "Payment due", n.Who+" hasn't paid for "+n.Plan+"."
		if !n.Resolved && left != "" {
			message += " Their access ends in " + left + " unless "
			if n.ByStripe {
				message += "they pay."
			} else {
				message += "you mark it as paid."
			}
		}
		return title, message
	}
	if n.Who == "" {
		title = "Your " + n.Plan + " plan ended"
		if n.Trial {
			title = "Your free trial of " + n.Plan + " ended"
		}
		if n.Next != "" {
			return title, "You're on " + n.Next + " now."
		}
		return title, "The access it gave you ends with it."
	}
	if n.Next != "" {
		return "Plan ended", n.Who + "'s " + n.Plan + " plan ended. They're on " + n.Next + " now."
	}
	message = n.Who + "'s " + n.Plan + " plan ended, and so did the access it gave."
	if n.Left {
		message = n.Who + "'s " + n.Plan + " plan ended, but MUM couldn't take all of their access. Check them on Subscriptions."
	}
	return "Plan ended", message
}

// renewPlanMember serves POST /api/plan-members/{member}/renew: another month,
// year or length of the plan, or for life. Someone whose access already ended
// gets it back.
func (a *App) renewPlanMember(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "manage_members")
	if !ok {
		return
	}
	id, ok := pathID(w, r, "member")
	if !ok {
		return
	}
	var in struct {
		Revision int64  `json:"revision"`
		ForLife  bool   `json:"for_life"`
		Every    string `json:"every"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if in.Revision < 1 || !validEvery(in.Every) {
		fail(w, 400, "INVALID_PLAN_MEMBER", "Give the member's revision, and whether they paid for a month or a year")
		return
	}
	// Set when the access has to be given back.
	token := ""
	var run planAccessRun
	var out planMember
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		ctx := r.Context()
		m, p, reach, err := subscriptionChange(ctx, tx, actor.UUID, bearer(r), id, in.Revision)
		if err != nil {
			return err
		}
		if m.Status == "lifetime" {
			return errMemberForLife
		}
		if m.ByStripe {
			return errPaysByStripe
		}
		every := in.Every
		if every == "" && m.Price != nil && p.priceFor(m.Price.Every) != nil {
			every = m.Price.Every
		}
		price := p.priceFor(every)
		if price == nil && in.Every != "" {
			return errNoYearlyPrice
		}
		if in.ForLife {
			price = nil
		}
		now := time.Now()
		token = ""
		ended, from := m.Status == "ended", now
		if ended {
			if err := checkMayJoin(ctx, tx, m.UserUUID, p); err != nil {
				return err
			}
			token = newUUID()
		} else if from, err = time.Parse(time.RFC3339, *m.EndsAt); err != nil {
			return err
		}
		end := memberEnd(p, in.ForLife, every, from)
		if end != nil && *end <= utcTimestamp(now) {
			end = memberEnd(p, in.ForLife, every, now)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE plan_members SET ends_at=?,trial=0,reminded_at=NULL,grace_ends_at=NULL,held_at=NULL,end_approved=0,ending_at=NULL,try_end_at=NULL,access_ended_at=NULL,stopped=0,moves_at_end=0,
		 run_token=nullif(?,''),revision=revision+1,updated_at=? WHERE id=?`, end, token, utcTimestamp(now), id); err != nil {
			return err
		}
		if err := setMemberPrice(ctx, tx, id, price); err != nil {
			return err
		}
		if err := errors.Join(resolveMemberNotices(ctx, tx, id), resolveHeldNotice(ctx, tx)); err != nil {
			return err
		}
		if ended {
			if err := queuePlanAccess(ctx, tx, id, p); err != nil {
				return err
			}
			if run, err = a.planGivingRun(ctx, tx, reach, bearer(r), id, token); err != nil {
				return err
			}
		}
		if out, err = changedPlanMember(ctx, tx, id); err != nil {
			return err
		}
		return auditDetails(ctx, tx, actor.UUID, "plan_member.renew", map[string]any{"user_uuid": m.UserUUID, "plan": p.ID, "plan_name": p.Name, "ends_at": out.EndsAt})
	})
	if err != nil {
		stripeError(w, err)
		return
	}
	if token != "" {
		a.startPlanRun(run)
	}
	respond(w, 200, out)
}

// endPlanMember serves POST /api/plan-members/{member}/end: the plan ends now,
// without a grace period. Payments through Stripe are cancelled first.
func (a *App) endPlanMember(w http.ResponseWriter, r *http.Request) {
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
	var out planMember
	var run planAccessRun
	err = a.store.write(r.Context(), func(tx *sql.Tx) error {
		ctx := r.Context()
		m, p, _, err := subscriptionChange(ctx, tx, actor.UUID, bearer(r), id, revision)
		if err != nil {
			return err
		}
		now := time.Now()
		at := utcTimestamp(now)
		if err := stopMember(ctx, tx, id, cancelled, at); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE plan_members SET ends_at=CASE WHEN ends_at IS NULL OR julianday(ends_at)>julianday(?1) THEN ?1 ELSE ends_at END,grace_ends_at=?1,access_ended_at=NULL,end_approved=1,
		 revision=revision+1,updated_at=?1 WHERE id=?2`, at, id); err != nil {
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
		return auditDetails(ctx, tx, actor.UUID, "plan_member.end", map[string]any{"user_uuid": m.UserUUID, "plan": p.ID, "plan_name": p.Name})
	})
	if err != nil {
		planMemberError(w, err)
		return
	}
	a.startPlanRun(run)
	respond(w, 202, out)
}

// endHeldMembers serves POST /api/plan-members/end-held: lets the endings go
// on that MUM held because there were many at once.
func (a *App) endHeldMembers(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "manage_members")
	if !ok {
		return
	}
	var in struct {
		Members []struct {
			ID       int64 `json:"id"`
			Revision int64 `json:"revision"`
		} `json:"members"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if len(in.Members) == 0 || len(in.Members) > 1000 {
		fail(w, 400, "INVALID_PLAN_MEMBER", "Choose 1 to 1,000 members, each with their revision")
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		ctx := r.Context()
		reach, err := memberAuthority(ctx, tx, actor.UUID, bearer(r))
		if err != nil {
			return err
		}
		if err := requireSubscriptions(ctx, tx); err != nil {
			return err
		}
		ids := []int64{}
		for _, m := range in.Members {
			var user string
			if err := tx.QueryRowContext(ctx, "SELECT user_uuid FROM plan_members WHERE id=?", m.ID).Scan(&user); errors.Is(err, sql.ErrNoRows) {
				return errMemberChanged
			} else if err != nil {
				return err
			}
			if err := checkMemberReach(ctx, tx, reach, user); err != nil {
				return err
			}
			result, err := tx.ExecContext(ctx, "UPDATE plan_members SET end_approved=1,held_at=NULL,revision=revision+1,updated_at=? WHERE id=? AND revision=? AND held_at IS NOT NULL AND ended_at IS NULL", utcTimestamp(time.Now()), m.ID, m.Revision)
			if err != nil {
				return err
			}
			if n, err := result.RowsAffected(); err != nil || n != 1 {
				return errors.Join(err, errMemberChanged)
			}
			ids = append(ids, m.ID)
		}
		if err := resolveHeldNotice(ctx, tx); err != nil {
			return err
		}
		return auditDetails(ctx, tx, actor.UUID, "plan_member.end_held", map[string]any{"members": ids})
	})
	if err != nil {
		planMemberError(w, err)
		return
	}
	a.wakePlanEndings()
	respond(w, 200, map[string]any{"approved": len(in.Members)})
}

func requireSubscriptions(ctx context.Context, tx *sql.Tx) error {
	settings, err := readSubscriptionSettings(ctx, tx)
	if err == nil && !settings.Enabled {
		return errSubscriptionsOff
	}
	return err
}

// requireShownSubscriptions also refuses someone subscriptions are hidden from,
// as if they were off.
func requireShownSubscriptions(ctx context.Context, tx *sql.Tx, user string) error {
	if err := requireSubscriptions(ctx, tx); err != nil {
		return err
	}
	var hidden bool
	err := tx.QueryRowContext(ctx, "SELECT subscriptions_hidden FROM user_accounts WHERE uuid=?", user).Scan(&hidden)
	if err == nil && hidden {
		return errSubscriptionsOff
	}
	return err
}

// subscriptionChange checks a change to a member's time and reads what it is
// about.
func subscriptionChange(ctx context.Context, tx *sql.Tx, actor, access string, id, revision int64) (planMember, plan, adminRoleHierarchyActor, error) {
	m, reach, err := permittedMemberChange(ctx, tx, actor, access, id, revision)
	if err != nil {
		return m, plan{}, reach, err
	}
	if err := requireSubscriptions(ctx, tx); err != nil {
		return m, plan{}, reach, err
	}
	p, err := readPlan(ctx, tx, m.PlanID)
	return m, p, reach, err
}

// planStep is one change on a server: what it gives or takes.
type planStep struct {
	kind string
	planGiven
}

// The kinds of change. A step without one was written before endings and
// gives access.
const (
	stepGive    = ""
	stepTake    = "take"
	stepTurnOff = "turn_off"
	stepRemove  = "remove"
	stepTurnOn  = "turn_on"
	// stepNarrow goes back from all libraries to a list with the given ones.
	stepNarrow = "narrow"
)

type storedPlanStep struct {
	storedPlanGiven
	Kind string `json:"kind,omitempty"`
}

func (s planStep) stored() (string, error) {
	text, err := json.Marshal(storedPlanStep{storedPlanGiven{s.planGiven, s.before}, s.kind})
	return string(text), err
}

func readPlanStep(text string) (planStep, error) {
	var stored storedPlanStep
	if err := json.Unmarshal([]byte(text), &stored); err != nil {
		return planStep{}, err
	}
	given, err := readPlanGiven(text)
	return planStep{stored.Kind, given}, err
}

// without is what is left after a step took something back.
func (g planGiven) without(step planGiven) planGiven {
	if step.AllLibraries {
		g.AllLibraries, g.before = false, nil
	}
	g.LibraryIDs = slices.DeleteFunc(slices.Clone(g.LibraryIDs), func(id string) bool { return slices.Contains(step.LibraryIDs, id) })
	g.AllowDownloads = g.AllowDownloads && !step.AllowDownloads
	g.Allow4KTranscode = g.Allow4KTranscode && !step.Allow4KTranscode
	g.AllowLiveTV = g.AllowLiveTV && !step.AllowLiveTV
	return g
}
