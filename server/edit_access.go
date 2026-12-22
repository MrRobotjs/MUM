package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"time"

	"app/server/providers/provider"
)

// Disable and Re-enable (edit actions disable_access and enable_access) take
// a server account's access away while its login stays, and give it back.
// Plex and Tofa remove the server's share and share it again instead
// (plex_access.go, tofa_access.go).

const (
	editDisableAccess = "disable_access"
	editEnableAccess  = "enable_access"
)

var errEditAccessUnsupported = errors.New("EDIT_ACCESS_UNSUPPORTED")

func editAccessAction(action string) bool {
	return action == editDisableAccess || action == editEnableAccess
}

// accessEffect is what disabling does on a server of this type.
func accessEffect(serviceType string) string {
	switch {
	case ownCloudAccounts(serviceType):
		return accessShareRemoved
	case moduleHides(serviceType):
		return accessPlatformsHidden
	}
	return accessLibrariesRemoved
}

// librarySnapshot is the library access a library-only disable removes.
type librarySnapshot struct {
	AllLibraries bool     `json:"all_libraries"`
	Libraries    []string `json:"library_ids"`
}

// libraryAccessSuspender disables through a module's library access editor:
// no libraries while disabled, the saved libraries that still exist when
// re-enabled.
type libraryAccessSuspender struct {
	p *serverConnection
	m libraryAccessEditor
}

func (l libraryAccessSuspender) AccessSnapshot(u provider.Account) ([]byte, error) {
	all, ids, ok := l.m.LibraryAccess(u)
	if !ok {
		return nil, ErrConflict
	}
	if !all && len(ids) == 0 {
		return nil, &provider.AccessRefusal{Reason: "no_access"}
	}
	ids = slices.Clone(ids)
	slices.Sort(ids)
	if all {
		ids = []string{}
	}
	return json.Marshal(librarySnapshot{all, ids})
}

func (l libraryAccessSuspender) SuspendAccess(ctx context.Context, u provider.Account) error {
	return l.m.WriteLibraryAccess(ctx, u, false, []string{})
}

func (l libraryAccessSuspender) AccessSuspended(_ context.Context, u provider.Account) bool {
	all, ids, ok := l.m.LibraryAccess(u)
	return ok && !all && len(ids) == 0
}

// restorable is the snapshot's grant limited to libraries the server still
// has; a library deleted meanwhile cannot be given back.
func (l libraryAccessSuspender) restorable(ctx context.Context, snapshot []byte) (librarySnapshot, error) {
	var s librarySnapshot
	if json.Unmarshal(snapshot, &s) != nil {
		return s, ErrConflict
	}
	if s.AllLibraries {
		s.Libraries = []string{}
		return s, nil
	}
	libraries, err := l.p.Libraries(ctx)
	if err != nil {
		return s, err
	}
	current := map[string]bool{}
	for _, library := range libraries {
		current[library.ID] = true
	}
	s.Libraries = slices.DeleteFunc(slices.Clone(s.Libraries), func(id string) bool { return !current[id] })
	return s, nil
}

func (l libraryAccessSuspender) RestoreAccess(ctx context.Context, u provider.Account, snapshot []byte) error {
	s, err := l.restorable(ctx, snapshot)
	if err != nil {
		return err
	}
	return l.m.WriteLibraryAccess(ctx, u, s.AllLibraries, s.Libraries)
}

func (l libraryAccessSuspender) AccessRestored(ctx context.Context, u provider.Account, snapshot []byte) bool {
	s, err := l.restorable(ctx, snapshot)
	if err != nil {
		return false
	}
	return l.p.editGrantMatches(ctx, editProviderRequest{AllLibraries: s.AllLibraries, LibraryIDs: s.Libraries}, u)
}

func (l libraryAccessSuspender) StateWithoutAccess(u provider.Account) any {
	return l.m.StateWithoutLibraryAccess(u)
}

// accessSuspender returns how this server disables access, or nil when it
// cannot.
func (p *serverConnection) accessSuspender() accessSuspender {
	m := p.module()
	if s, ok := m.(accessSuspender); ok {
		return s
	}
	if e, ok := m.(libraryAccessEditor); ok && !sharesServer(p.config.Type) {
		return libraryAccessSuspender{p, e}
	}
	return nil
}

// accessProtection is the observed account minus the access disabling
// changes: it must be the same before and after.
func accessProtection(s accessSuspender, u provider.Account) string {
	u.Detail = s.StateWithoutAccess(u)
	return editHash(u)
}

func (p *serverConnection) prepareEditAccess(ctx context.Context, r editProviderRequest) (editProviderSnapshot, error) {
	switch {
	case sharesServer(p.config.Type):
		return p.prepareEditPlexAccess(ctx, r)
	case emailsInvitations(p.config.Type):
		return p.prepareEditTofaAccess(ctx, r)
	}
	s := p.accessSuspender()
	if s == nil {
		return editProviderSnapshot{}, errEditAccessUnsupported
	}
	u, err := p.inspectProvisionedUser(ctx, r.ID, r.Name)
	if err != nil {
		return editProviderSnapshot{}, err
	}
	out := editProviderSnapshot{Group: editHash([]string{p.config.Type, p.config.URL, r.ID}), Absent: u.Absent, user: u, Revision: editHash(u)}
	if !u.Absent && !s.AccessSuspended(ctx, u) {
		if out.Access, err = s.AccessSnapshot(u); err != nil {
			return editProviderSnapshot{}, err
		}
	}
	return out, nil
}

func (p *serverConnection) executeEditAccess(ctx context.Context, r editProviderRequest, fresh editProviderSnapshot, checkpoint func(string) error) (editProviderResult, error) {
	switch {
	case sharesServer(p.config.Type):
		return p.executeEditPlexAccess(ctx, r, fresh, checkpoint)
	case emailsInvitations(p.config.Type):
		return p.executeEditTofaAccess(ctx, r, checkpoint)
	}
	s := p.accessSuspender()
	if s == nil {
		return editProviderResult{"failed", "ACCESS_UNSUPPORTED"}, errEditAccessUnsupported
	}
	if fresh.Absent {
		return editProviderResult{"failed", "REMOTE_ABSENT"}, nil
	}
	disable := r.Action == editDisableAccess
	if disable && s.AccessSuspended(ctx, fresh.user) {
		return editProviderResult{"failed", "NO_ACCESS"}, nil
	}
	if !disable && !s.AccessSuspended(ctx, fresh.user) {
		// Someone gave access back on the server; MUM never overwrites it.
		return editProviderResult{"failed", "ACCESS_CHANGED_ON_SERVER"}, nil
	}
	if len(r.Access) == 0 {
		return editProviderResult{"failed", "ACCESS_SNAPSHOT_MISSING"}, ErrConflict
	}
	if checkpoint == nil {
		return editProviderResult{"failed", "CHECKPOINT_REQUIRED"}, ErrConflict
	}
	stage := "access_restore_dispatched"
	if disable {
		stage = "access_removal_dispatched"
	}
	if err := checkpoint(stage); err != nil {
		return editProviderResult{"failed", "CHECKPOINT_FAILED"}, err
	}
	var writeErr error
	if disable {
		writeErr = s.SuspendAccess(ctx, fresh.user)
	} else {
		writeErr = s.RestoreAccess(ctx, fresh.user, r.Access)
	}
	observed, err := p.inspectProvisionedUser(ctx, r.ID, r.Name)
	if err != nil || observed.Absent {
		return editProviderResult{"unknown", "REMOTE_UNVERIFIED"}, nil
	}
	if accessProtection(s, observed) != accessProtection(s, fresh.user) {
		return editProviderResult{"unknown", "REMOTE_POLICY_CHANGED"}, nil
	}
	if disable && s.AccessSuspended(ctx, observed) {
		return editProviderResult{"updated", "ACCESS_REMOVED"}, nil
	}
	if !disable && s.AccessRestored(ctx, observed, r.Access) {
		return editProviderResult{"updated", "ACCESS_RESTORED"}, nil
	}
	if writeErr != nil {
		return editProviderResult{"unknown", "REMOTE_UNVERIFIED"}, nil
	}
	return editProviderResult{"failed", "REMOTE_NOT_APPLIED"}, nil
}

// reconcileEditAccess settles an uncertain Disable or Re-enable by reading
// the account only; the change is never sent again.
func (p *serverConnection) reconcileEditAccess(ctx context.Context, r editProviderRequest) (editProviderResult, error) {
	switch {
	case sharesServer(p.config.Type):
		return p.reconcileEditPlexAccess(ctx, r)
	case emailsInvitations(p.config.Type):
		return p.reconcileEditTofaAccess(ctx, r)
	}
	s := p.accessSuspender()
	if s == nil {
		return editProviderResult{"unknown", "ACCESS_UNSUPPORTED"}, errEditAccessUnsupported
	}
	u, err := p.inspectProvisionedUser(ctx, r.ID, r.Name)
	if err != nil {
		return editProviderResult{"unknown", "REMOTE_INSPECTION_FAILED"}, err
	}
	if !u.Absent && r.Action == editDisableAccess && s.AccessSuspended(ctx, u) {
		return editProviderResult{"updated", "ACCESS_REMOVED"}, nil
	}
	if !u.Absent && r.Action == editEnableAccess && s.AccessRestored(ctx, u, r.Access) {
		return editProviderResult{"updated", "ACCESS_RESTORED"}, nil
	}
	return editProviderResult{"unknown", "REMOTE_UNVERIFIED"}, nil
}

// editAccessRefusal is the result reason for a provider that refused to
// prepare a Disable, or "" for other errors.
func editAccessRefusal(err error) string {
	if refusal, ok := errors.AsType[*provider.AccessRefusal](err); ok {
		return refusal.Reason
	}
	if errors.Is(err, errEditAccessUnsupported) {
		return "access_unsupported"
	}
	if errors.Is(err, errEditSettingUnsupported) {
		return "setting_unsupported"
	}
	if errors.Is(err, errEditSettingUnknown) {
		return "setting_unknown"
	}
	return ""
}

// suspendedAccess is what service_access_suspensions.before_access holds: the
// server's access snapshot and MUM's own "keeps all libraries" setting.
type suspendedAccess struct {
	Access            json.RawMessage `json:"access"`
	KeepsAllLibraries bool            `json:"keeps_all_libraries"`
}

// editAccessTargetState checks a server account against its disabled state
// for a Disable or Re-enable: the reason it is skipped, if any, and for a
// Re-enable the access to restore.
func editAccessTargetState(ctx context.Context, tx *sql.Tx, action, service string) (string, json.RawMessage, error) {
	var state, before string
	err := tx.QueryRowContext(ctx, "SELECT state,before_access FROM service_access_suspensions WHERE service_uuid=?", service).Scan(&state, &before)
	if errors.Is(err, sql.ErrNoRows) {
		if action == editEnableAccess {
			return "not_disabled", nil, nil
		}
		return "", nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	if action == editDisableAccess {
		return "already_disabled", nil, nil
	}
	if state == "reenable_pending" {
		return "reenable_pending", nil, nil
	}
	var saved suspendedAccess
	if json.Unmarshal([]byte(before), &saved) != nil || len(saved.Access) == 0 {
		return "", nil, ErrConflict
	}
	return "", saved.Access, nil
}

// finalizeEditAccess records a verified Disable or Re-enable. A Disable saves
// the removed access and shows the account with none; a Re-enable that the
// server applied ends the disabled state and shows the restored access, and
// one that sent an invitation leaves it disabled, pending acceptance.
func finalizeEditAccess(ctx context.Context, tx *sql.Tx, b *editStored, t editTarget, reason string) error {
	now := utcTimestamp(time.Now())
	var kind string
	var keeps bool
	if err := tx.QueryRowContext(ctx, "SELECT m.service_type,a.keeps_all_libraries FROM service_accounts a JOIN media_servers m ON m.id=a.server_id WHERE a.uuid=?", t.UUID).Scan(&kind, &keeps); err != nil {
		return err
	}
	effect := accessEffect(kind)
	if b.Action == editDisableAccess {
		before, err := json.Marshal(suspendedAccess{t.BeforeAccess, keeps})
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO service_access_suspensions(service_uuid,state,effect,before_access,operation_id,disabled_by,disabled_at,updated_at) VALUES(?,'disabled',?,?,?,?,?,?)`, t.UUID, effect, string(before), b.ID, b.Actor, now, now); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE service_accounts SET allowed_library_ids='[]',service_settings=json_set(coalesce(service_settings,'{}'),'$.all_libraries',json('false'),'$.library_policy_known',json('true')),keeps_all_libraries=0,
		 is_active=CASE WHEN ?='share_removed' THEN 0 ELSE is_active END,updated_at=? WHERE uuid=?`, effect, now, t.UUID)
		return err
	}
	if reason == "REINVITED" {
		_, err := tx.ExecContext(ctx, "UPDATE service_access_suspensions SET state='reenable_pending',review_code=NULL,revision=revision+1,updated_at=? WHERE service_uuid=?", now, t.UUID)
		return err
	}
	if effect == accessPlatformsHidden {
		// A RomM snapshot holds hidden platforms, not libraries: the next users
		// sync shows the restored platforms.
		_, err := tx.ExecContext(ctx, "DELETE FROM service_access_suspensions WHERE service_uuid=?", t.UUID)
		return err
	}
	var before string
	if err := tx.QueryRowContext(ctx, "SELECT before_access FROM service_access_suspensions WHERE service_uuid=?", t.UUID).Scan(&before); err != nil {
		return err
	}
	var saved suspendedAccess
	var granted librarySnapshot
	if json.Unmarshal([]byte(before), &saved) != nil || json.Unmarshal(saved.Access, &granted) != nil {
		return ErrConflict
	}
	if granted.Libraries == nil {
		granted.Libraries = []string{}
	}
	ids, _ := json.Marshal(granted.Libraries)
	if _, err := tx.ExecContext(ctx, "DELETE FROM service_access_suspensions WHERE service_uuid=?", t.UUID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE service_accounts SET allowed_library_ids=?,service_settings=json_set(coalesce(service_settings,'{}'),'$.all_libraries',json(?),'$.library_policy_known',json('true')),keeps_all_libraries=?,
	 is_active=CASE WHEN ?='share_removed' THEN 1 ELSE is_active END,removed_at=NULL,updated_at=? WHERE uuid=?`, string(ids), strconv.FormatBool(granted.AllLibraries), saved.KeepsAllLibraries, effect, now, t.UUID)
	return err
}
