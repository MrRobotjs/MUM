package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"
)

// Giving a member what their plan includes. Each server is read first, then
// only what the person is missing is added, through the same journalled edits
// an administrator makes on the Users page. Nothing is taken away here, except
// what a plan the member changed from had given (subscription_changing.go).
// What was added is recorded, so ending the plan can take back exactly that
// (subscription_endings.go).

// Why a server needs an administrator's attention.
const (
	planNoAccount      = "no_account"
	planManyAccounts   = "several_accounts"
	planTurnedOff      = "turned_off"
	planProtected      = "protected"
	planUnavailable    = "server_unavailable"
	planBusy           = "busy"
	planNoLibrary      = "library_missing"
	planFixedLibraries = "libraries_fixed"
	planRefused        = "refused"
	planUncertain      = "uncertain"
	planInterrupted    = "interrupted"
	planHome           = "plex_home"
	planInvited        = "invited"
)

// planSyncWait is how long to wait for another sync to finish.
const planSyncWait = 30 * time.Second

// queuePlanAccess lists the plan's servers as waiting. A change whose outcome
// isn't known yet is kept, to be looked up first.
func queuePlanAccess(ctx context.Context, tx *sql.Tx, member int64, p plan) error {
	now := utcTimestamp(time.Now())
	for _, s := range p.Servers {
		if _, err := tx.ExecContext(ctx, `INSERT INTO plan_access(member_id,server_id,state,updated_at) VALUES(?,?,'pending',?)
		 ON CONFLICT(member_id,server_id) DO UPDATE SET state='pending',code=NULL,updated_at=excluded.updated_at`, member, s.ServerID, now); err != nil {
			return err
		}
	}
	return nil
}

// planAccessRun gives one member their access. It acts for the administrator
// who asked, and stops when their session or rights end. A run the member
// started themselves, or one that takes the access instead, uses the key made
// for it.
type planAccessRun struct {
	app           *App
	member        int64
	actor, access string
	token         string
	ending        bool
}

func (a *App) startPlanAccess(member int64, actor, access, token string) {
	a.startPlanRun(planAccessRun{app: a, member: member, actor: actor, access: access, token: token})
}

// startPlanRun does the work in the background once a provider slot is free.
// While MUM is closing it leaves the member for recoverPlanAccess.
func (a *App) startPlanRun(run planAccessRun) {
	a.provisionMu.Lock()
	defer a.provisionMu.Unlock()
	if a.provisionClosing {
		return
	}
	a.provisionWG.Go(func() {
		select {
		case a.provisionSlots <- struct{}{}:
			defer func() { <-a.provisionSlots }()
			run.all()
		case <-a.provisionCtx.Done():
		}
		run.finish()
	})
}

func (p planAccessRun) all() {
	ctx, cancel := context.WithTimeout(p.app.provisionCtx, 15*time.Minute)
	defer cancel()
	servers, err := p.servers(ctx)
	if err != nil {
		p.app.logger.Warn("Could not read what a plan gives", "member", p.member, "error", err)
		return
	}
	change, done := p.give, "given"
	if p.ending {
		change, done = func(ctx context.Context, s planServer) (string, error) { return p.take(ctx, s.ServerID) }, "ended"
	}
	for _, s := range servers {
		if err := p.setState(ctx, s.ServerID, "working", ""); err != nil {
			return
		}
		code, err := change(ctx, s)
		if err != nil {
			p.app.logger.Warn("Could not change a plan's access", "member", p.member, "server_id", s.ServerID, "ending", p.ending, "error", err)
			code = planInterrupted
		}
		state := done
		if code != "" {
			state = "attention"
		}
		if err := p.setState(ctx, s.ServerID, state, code); err != nil {
			p.app.logger.Warn("Could not save a plan's access", "member", p.member, "server_id", s.ServerID, "error", err)
			return
		}
	}
	if p.ending {
		return
	}
	if err := p.takeFormer(ctx, servers); err != nil {
		p.app.logger.Warn("Could not finish a change of plan", "member", p.member, "error", err)
	}
}

// servers are the plan's servers, or when ending those where it gave access
// that isn't taken yet.
func (p planAccessRun) servers(ctx context.Context) ([]planServer, error) {
	tx, err := p.app.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	m, err := readPlanMember(ctx, tx, p.member)
	if err != nil {
		return nil, err
	}
	if p.ending {
		var servers []planServer
		for _, s := range m.Servers {
			if s.State != "ended" {
				servers = append(servers, planServer{ServerID: s.ServerID})
			}
		}
		return servers, nil
	}
	saved, err := readPlan(ctx, tx, m.PlanID)
	return saved.Servers, err
}

// write runs a change only while this run still owns the member.
func (p planAccessRun) write(ctx context.Context, change func(*sql.Tx) error) error {
	return p.app.store.write(ctx, func(tx *sql.Tx) error {
		var mine bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM plan_members WHERE id=? AND run_token=?)", p.member, p.token).Scan(&mine); err != nil {
			return err
		}
		if !mine {
			return ErrConflict
		}
		return change(tx)
	})
}

func (p planAccessRun) setState(ctx context.Context, server int64, state, code string) error {
	return p.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE plan_access SET state=?,code=nullif(?,''),updated_at=? WHERE member_id=? AND server_id=?", state, code, utcTimestamp(time.Now()), p.member, server)
		return err
	})
}

// finish frees the member. Servers it didn't get to say so.
func (p planAccessRun) finish() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := p.write(ctx, func(tx *sql.Tx) error {
		if err := releasePlanMember(ctx, tx, p.member); err != nil {
			return err
		}
		if !p.ending {
			return settleChange(ctx, tx, p.member)
		}
		return finishPlanEnding(ctx, tx, p.member)
	})
	if err != nil {
		p.app.logger.Warn("Could not finish a plan's access", "member", p.member, "ending", p.ending, "error", err)
	}
}

func releasePlanMember(ctx context.Context, tx *sql.Tx, member int64) error {
	now := utcTimestamp(time.Now())
	if _, err := tx.ExecContext(ctx, "UPDATE plan_access SET state='attention',code=?,updated_at=? WHERE member_id=? AND state IN ('pending','working')", planInterrupted, now, member); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "UPDATE plan_members SET run_token=NULL,run_key=NULL,updated_at=? WHERE id=?", now, member)
	return err
}

// recoverPlanAccess runs at startup, after interrupted edits were closed:
// what they are known to have changed is recorded, and the rest is tried again
// soon. Endings go on by themselves.
func (a *App) recoverPlanAccess(ctx context.Context) error {
	rows, err := a.store.reader.QueryContext(ctx, "SELECT m.id,coalesce(x.server_id,0) FROM plan_members m LEFT JOIN plan_access x ON x.member_id=m.id AND x.operation_id IS NOT NULL WHERE m.run_token IS NOT NULL")
	if err != nil {
		return err
	}
	defer rows.Close()
	var stopped [][2]int64
	for rows.Next() {
		var row [2]int64
		if err := rows.Scan(&row[0], &row[1]); err != nil {
			return err
		}
		stopped = append(stopped, row)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	return a.store.write(ctx, func(tx *sql.Tx) error {
		for _, row := range stopped {
			if row[1] != 0 {
				if _, _, err := settlePlanStep(ctx, tx, row[0], row[1]); err != nil {
					return err
				}
			}
			if err := errors.Join(releasePlanMember(ctx, tx, row[0]), settleChange(ctx, tx, row[0])); err != nil {
				return err
			}
		}
		return nil
	})
}

// settlePlanStep records the outcome of the change that was being made on a
// server. An outcome nobody knows keeps the change, so it is looked up later
// and never sent twice.
func settlePlanStep(ctx context.Context, tx *sql.Tx, member, server int64) (outcome, reason string, err error) {
	var operation, step, given string
	if err := tx.QueryRowContext(ctx, "SELECT operation_id,step,given FROM plan_access WHERE member_id=? AND server_id=? AND operation_id IS NOT NULL", member, server).Scan(&operation, &step, &given); err != nil {
		return "", "", err
	}
	edit, err := loadEdit(ctx, tx, operation)
	if err != nil {
		return "", "", err
	}
	if len(edit.Results) != 1 {
		return "", "", ErrConflict
	}
	outcome, reason = edit.Results[0].Outcome, edit.Results[0].Reason
	switch {
	case outcome == "unknown" || outcome == "pending" && edit.State != "prepared":
		return "unknown", reason, nil
	case outcome == "updated" || outcome == "deleted":
		had, err := readPlanGiven(given)
		if err != nil {
			return "", "", err
		}
		done, err := readPlanStep(step)
		if err != nil {
			return "", "", err
		}
		flags := ""
		switch done.kind {
		case stepGive:
			had = had.with(done.planGiven)
		case stepTake:
			had = had.without(done.planGiven)
		case stepNarrow:
			had = had.without(planGiven{AllLibraries: true}).with(done.planGiven)
		case stepTurnOff:
			flags = ",turned_off=1"
		case stepRemove:
			flags = ",removed=1"
		case stepTurnOn:
			flags = ",turned_off=0,removed=0"
		}
		if given, err = had.stored(); err != nil {
			return "", "", err
		}
		if flags != "" {
			if _, err := tx.ExecContext(ctx, "UPDATE plan_access SET updated_at=?"+flags+" WHERE member_id=? AND server_id=?", utcTimestamp(time.Now()), member, server); err != nil {
				return "", "", err
			}
		}
	}
	_, err = tx.ExecContext(ctx, "UPDATE plan_access SET given=?,step=NULL,operation_id=NULL,updated_at=? WHERE member_id=? AND server_id=?", given, utcTimestamp(time.Now()), member, server)
	return outcome, reason, err
}

func (p planAccessRun) settle(ctx context.Context, server int64) (outcome, reason string, err error) {
	err = p.write(ctx, func(tx *sql.Tx) error {
		outcome, reason, err = settlePlanStep(ctx, tx, p.member, server)
		return err
	})
	return outcome, reason, err
}

// give adds what the person is missing on one server. It returns why it
// couldn't, or nothing.
func (p planAccessRun) give(ctx context.Context, s planServer) (string, error) {
	if code, err := p.lookUp(ctx, s.ServerID); err != nil || code != "" {
		return code, err
	}
	if code, err := p.turnOn(ctx, s.ServerID); err != nil || code != "" {
		return code, err
	}
	account, code, err := p.account(ctx, s.ServerID)
	if err != nil || code != "" {
		return code, err
	}
	// The saved list of what people have can be hours old. Adding to an old
	// list would take away what was given on the server since.
	if code := p.sync(ctx, s.ServerID); code != "" {
		return code, nil
	}
	// The account is kept with what it was given, so ending the plan finds it
	// even when nothing was missing.
	if err := p.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE plan_access SET service_uuid=? WHERE member_id=? AND server_id=?", account.uuid, p.member, s.ServerID)
		return err
	}); err != nil {
		return "", err
	}
	// Libraries, features and the 4K setting are separate changes.
	for range 3 {
		if account, code, err = p.account(ctx, s.ServerID); err != nil || code != "" {
			return code, err
		}
		step, op := account.missing(s)
		if op.Action == "" {
			break
		}
		if code, err := p.change(ctx, s.ServerID, account.uuid, planStep{planGiven: step}, op); err != nil || code != "" {
			return code, err
		}
	}
	return account.lacking(s), nil
}

// lookUp settles a change whose outcome wasn't known, by reading the server.
func (p planAccessRun) lookUp(ctx context.Context, server int64) (string, error) {
	var operation, revision, state sql.NullString
	err := p.app.store.reader.QueryRowContext(ctx, "SELECT x.operation_id,o.revision,o.state FROM plan_access x LEFT JOIN edit_operations o ON o.id=x.operation_id WHERE x.member_id=? AND x.server_id=?", p.member, server).Scan(&operation, &revision, &state)
	if err != nil || !operation.Valid {
		return "", err
	}
	if state.String == "needs_review" {
		// The change belongs to the membership, not to who began it.
		if err := p.write(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, "UPDATE edit_operations SET actor_uuid=? WHERE id=? AND state='needs_review'", p.actor, operation.String)
			return err
		}); err != nil {
			return "", err
		}
		check, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		// Whether it could be read or not, the edit now says what is known.
		_ = p.app.lookUpEdit(check, p.actor, p.access, operation.String, revision.String)
	}
	outcome, _, err := p.settle(ctx, server)
	if err != nil {
		return "", err
	}
	if outcome == "unknown" {
		return planUncertain, nil
	}
	return "", nil
}

func (p planAccessRun) sync(ctx context.Context, server int64) string {
	for end := time.Now().Add(planSyncWait); !p.app.syncRun.TryLock(); {
		if ctx.Err() != nil {
			return planInterrupted
		}
		if time.Now().After(end) {
			return planBusy
		}
		time.Sleep(100 * time.Millisecond)
	}
	defer p.app.syncRun.Unlock()
	source, err := p.app.loadServer(ctx, server)
	if err != nil || !source.EffectiveActive {
		return planUnavailable
	}
	reading, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	switch _, err := p.app.syncServer(reading, p.actor, p.access, source, false, true); {
	case err == nil:
		return ""
	case errors.Is(err, ErrForbidden) || ctx.Err() != nil:
		return planInterrupted
	case errors.Is(err, ErrConflict):
		return planBusy
	}
	return planUnavailable
}

// change makes one edit. What it does is recorded before the server is asked.
func (p planAccessRun) change(ctx context.Context, server int64, account string, step planStep, op editOperationInput) (string, error) {
	edit, _, err := p.app.newEdit(ctx, p.actor, p.access, newUUID(), editDigest(op), []string{account}, op)
	if errors.Is(err, ErrConflict) {
		return planBusy, nil
	}
	if err != nil {
		return "", err
	}
	if edit.Results[0].Outcome != "pending" {
		return planChangeCode(edit.Results[0].Outcome, edit.Results[0].Reason), nil
	}
	text, err := step.stored()
	if err != nil {
		return "", err
	}
	if err := p.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE plan_access SET service_uuid=?,step=?,operation_id=?,updated_at=? WHERE member_id=? AND server_id=?", account, text, edit.ID, utcTimestamp(time.Now()), p.member, server)
		return err
	}); err != nil {
		return "", err
	}
	started, startErr := p.app.startEdit(ctx, edit, p.access)
	if startErr == nil {
		p.app.runEdit(started, p.access, false)
	}
	outcome, reason, err := p.settle(ctx, server)
	switch {
	case err != nil:
		return "", err
	case errors.Is(startErr, ErrConflict):
		return planBusy, nil
	case startErr != nil:
		return "", startErr
	}
	return planChangeCode(outcome, reason), nil
}

// planChangeCode is what an edit's result means for the member, or nothing
// when the account is as the edit makes it.
func planChangeCode(outcome, reason string) string {
	switch outcome {
	case "updated", "unchanged", "deleted":
		if reason == "REINVITED" {
			return planInvited
		}
		return ""
	case "unknown":
		return planUncertain
	}
	switch reason {
	case "no_access", "shared_elsewhere":
		return ""
	case "pending_work":
		return planBusy
	case "protected_account", "protected_plex_impact":
		return planProtected
	case "plex_home_member":
		return planHome
	case "plex_impact_unavailable", "server_unavailable", "provider_unavailable", "provider_inspection_failed":
		return planUnavailable
	case "stale_authority", "interrupted_before_dispatch", "remote_awaiting_review":
		return planInterrupted
	}
	return planRefused
}

// planAccount is what a person's account on one server has now.
type planAccount struct {
	uuid, kind                    string
	all                           bool
	held, available               []string
	downloads, liveTV, transcodes bool
	// protected accounts belong to the owner or the one who asks, staff ones to
	// an administrator, and kept ones are kept out of purges.
	active, protected, staff, kept bool
	// suspension is the state of an account whose access is turned off, and
	// pending is set until a new Plex member accepts their invitation.
	suspension string
	pending    bool
}

// memberAccountsSQL counts a person's own accounts on a server and names one.
const memberAccountsSQL = `SELECT count(*),min(a.uuid) FROM service_links l JOIN service_accounts a ON a.uuid=l.service_uuid
 WHERE l.link_kind='owner' AND l.user_uuid=? AND a.server_id=? AND a.removed_at IS NULL`

// account finds the person's own account on a server, by its link and never
// by its name, or says why the plan can't use it.
func (p planAccessRun) account(ctx context.Context, server int64) (planAccount, string, error) {
	var out planAccount
	tx, err := p.app.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, "", err
	}
	defer tx.Rollback()
	var count int
	var user string
	var id sql.NullString
	if err := tx.QueryRowContext(ctx, "SELECT user_uuid FROM plan_members WHERE id=?", p.member).Scan(&user); err != nil {
		return out, "", err
	}
	if err := tx.QueryRowContext(ctx, memberAccountsSQL, user, server).Scan(&count, &id); err != nil {
		return out, "", err
	}
	if count == 0 {
		return out, planNoAccount, nil
	}
	if count > 1 {
		return out, planManyAccounts, nil
	}
	if out, err = readPlanAccount(ctx, tx, id.String, p.actor); err != nil {
		return out, "", err
	}
	switch {
	case out.protected:
		return out, planProtected, nil
	case out.invited():
		return out, planInvited, nil
	case !out.active:
		return out, planTurnedOff, nil
	}
	return out, "", nil
}

func readPlanAccount(ctx context.Context, tx *sql.Tx, id, actor string) (planAccount, error) {
	out := planAccount{uuid: id}
	var held string
	var server int64
	if err := tx.QueryRowContext(ctx, `SELECT a.server_id,s.service_type,a.is_active=1 AND x.service_uuid IS NULL,coalesce(x.state,''),a.is_purge_whitelisted,
	 EXISTS(SELECT 1 FROM service_links l WHERE l.service_uuid=a.uuid AND `+holdsAdministratorSQL("l.user_uuid")+`),
	 coalesce(json_extract(`+accountSettingsSQL+`,'$.all_libraries'),0),coalesce(a.allowed_library_ids,'[]'),a.allow_downloads,coalesce(json_extract(a.service_settings,'$.allow_live_tv'),0),a.allow_4k_transcode,coalesce(json_extract(a.service_settings,'$.invitation_pending'),0)
	 FROM service_accounts a JOIN media_servers s ON s.id=a.server_id LEFT JOIN service_access_suspensions x ON x.service_uuid=a.uuid WHERE a.uuid=?`, id).
		Scan(&server, &out.kind, &out.active, &out.suspension, &out.kept, &out.staff, &out.all, &held, &out.downloads, &out.liveTV, &out.transcodes, &out.pending); err != nil {
		return out, err
	}
	if err := tx.QueryRowContext(ctx, protectedServiceSQL, id, actor, actor).Scan(&out.protected); err != nil {
		return out, err
	}
	if err := json.Unmarshal([]byte(held), &out.held); err != nil {
		return out, err
	}
	var err error
	out.available, err = availableLibraryIDs(ctx, tx, server)
	return out, err
}

// unseen are the plan's libraries that the server has and the account can't
// see.
func (c planAccount) unseen(s planServer) []string {
	wanted := s.LibraryIDs
	if s.AllLibraries {
		wanted = c.available
	}
	var libraries []string
	for _, id := range wanted {
		if !c.all && slices.Contains(c.available, id) && !slices.Contains(c.held, id) {
			libraries = append(libraries, id)
		}
	}
	return libraries
}

// lacking says why the account can't have every library of the plan, or
// nothing.
func (c planAccount) lacking(s planServer) string {
	if !changesLibraries(c.kind) && len(c.unseen(s)) > 0 {
		return planFixedLibraries
	}
	if !s.AllLibraries && slices.ContainsFunc(s.LibraryIDs, func(id string) bool { return !slices.Contains(c.available, id) }) {
		return planNoLibrary
	}
	return ""
}

// missing is the next change that gives the account something the plan has
// and it doesn't, or an empty action.
func (c planAccount) missing(s planServer) (planGiven, editOperationInput) {
	on := true
	var libraries []string
	if changesLibraries(c.kind) {
		libraries = c.unseen(s)
	}
	// A Plex share can't be switched to all libraries, including later ones,
	// so its friends get every library there is now.
	if s.AllLibraries && !c.all && changesLibraries(c.kind) && !sharesServer(c.kind) {
		return planGiven{AllLibraries: true, before: c.held}, editOperationInput{Action: "update_libraries", HasAllLibraries: true}
	}
	if len(libraries) > 0 {
		slices.Sort(libraries)
		return planGiven{LibraryIDs: libraries}, editOperationInput{Action: "update_libraries", AddLibraryIDs: libraries}
	}
	step, op := planGiven{}, editOperationInput{Action: "update_features"}
	if s.AllowDownloads && !c.downloads && changesDownloads(c.kind) {
		step.AllowDownloads, op.AllowDownloads = true, &on
	}
	if s.AllowLiveTV && !c.liveTV && hasLiveTV(c.kind) {
		step.AllowLiveTV, op.AllowLiveTV = true, &on
	}
	if step.AllowDownloads || step.AllowLiveTV {
		return step, op
	}
	if s.Allow4KTranscode && !c.transcodes && transcodePolicySupported(c.kind) {
		return planGiven{Allow4KTranscode: true}, editOperationInput{Action: "set_4k_transcode", Allow4KTranscode: &on}
	}
	return planGiven{}, editOperationInput{}
}
