package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"
)

type editTarget struct {
	UUID            string
	Kind            string
	ServerID        int64
	SourceRevision  int64
	Fingerprint     string
	RemoteRevision  string
	Group           string
	PlexOwner       string
	PlexRecipient   string
	RemoteID        string
	Name            string
	Local           editLocalSelection
	Stage           string
	Impacts         []editTarget
	ImpactCatalogue string
	// BeforeAccess is the access a Disable removes (read when it was
	// prepared) or a Re-enable restores (saved by the Disable).
	BeforeAccess json.RawMessage `json:",omitempty"`
}

type editStored struct {
	liveAccess string
	editReceipt
	Actor      string
	AccessHash string
	Role       int64
	Token      string
	Operation  editOperationInput
	Targets    []editTarget
}

func editDigest(value any) string {
	encoded, _ := json.Marshal(value)
	hash := sha256.Sum256(encoded)
	return hex.EncodeToString(hash[:])
}

const deleteUsersEffect = "Retire local MUM accounts and unlink their services. Delete selected service accounts remotely before removing their MUM records and play history. A failed deletion can leave remote access disabled. Check unconfirmed results before choosing Ignore to release the server for sync."

func validEditInput(op editOperationInput) bool {
	if (op.Action == "set_4k_transcode") != (op.Allow4KTranscode != nil) || (op.Action == "set_purge_protection") != (op.PurgeProtected != nil) {
		return false
	}
	if op.KeepRecords {
		return false
	}
	if op.Purge != nil && (op.Action != "delete_users" || !validPurgeRule(*op.Purge)) {
		return false
	}
	changes := len(op.AddLibraryIDs) > 0 || len(op.RemoveLibraryIDs) > 0
	if changes && (op.Action != "update_libraries" || op.HasAllLibraries || len(op.LibraryIDs) > 0) {
		return false
	}
	features := op.AllowDownloads != nil || op.AllowLiveTV != nil
	if (op.Action == "update_features") != features || (op.Action == "set_plex_home") != (op.PlexHome != nil) {
		return false
	}
	switch op.Action {
	case "update_features", "set_plex_home":
		return op.Days == 0 && op.ExpiresAt == nil && len(op.LibraryIDs) == 0 && !op.HasAllLibraries && op.TargetLocalUserUUID == "" && op.Allow4KTranscode == nil && op.PurgeProtected == nil && (op.Action != "update_features" || op.PlexHome == nil)
	case "set_4k_transcode", "set_purge_protection":
		return op.Days == 0 && op.ExpiresAt == nil && len(op.LibraryIDs) == 0 && !op.HasAllLibraries && op.TargetLocalUserUUID == ""
	case "delete_users", "unlink_local", "clear_expiration", editDisableAccess, editEnableAccess:
		return op.Days == 0 && op.ExpiresAt == nil && len(op.LibraryIDs) == 0 && !op.HasAllLibraries && op.TargetLocalUserUUID == ""
	case "link_local", "move_local":
		return validAdminMemberCursor(op.TargetLocalUserUUID) && op.Days == 0 && op.ExpiresAt == nil && len(op.LibraryIDs) == 0 && !op.HasAllLibraries
	case "extend_access":
		return op.Days >= 1 && op.Days <= 36500 && op.ExpiresAt == nil && len(op.LibraryIDs) == 0 && !op.HasAllLibraries && op.TargetLocalUserUUID == ""
	case "set_expiration":
		if op.ExpiresAt == nil || op.Days != 0 || len(op.LibraryIDs) != 0 || op.HasAllLibraries || op.TargetLocalUserUUID != "" {
			return false
		}
		value, err := time.Parse(time.RFC3339, *op.ExpiresAt)
		return err == nil && value.UTC().Format(time.RFC3339) == *op.ExpiresAt && value.After(time.Now()) && value.Year() <= 9999
	case "update_libraries":
		if op.Days != 0 || op.ExpiresAt != nil || op.TargetLocalUserUUID != "" || len(op.LibraryIDs) > 1000 || op.HasAllLibraries && len(op.LibraryIDs) > 0 {
			return false
		}
		if len(op.AddLibraryIDs)+len(op.RemoveLibraryIDs) > 1000 {
			return false
		}
		// An ID is named once across the list, the additions and the removals.
		seen := map[string]bool{}
		for _, id := range slices.Concat(op.LibraryIDs, op.AddLibraryIDs, op.RemoveLibraryIDs) {
			if !validProvisionedID(id) || seen[id] {
				return false
			}
			seen[id] = true
		}
		return true
	}
	return false
}

// editServerAction reports whether an edit changes server accounts on their
// server and leaves MUM accounts out.
func editServerAction(action string) bool {
	return action == "update_libraries" || action == "update_features" || action == "set_plex_home" || editAccessAction(action)
}

// editPermission is the permission an edit needs.
func editPermission(action string) string {
	switch action {
	case "delete_users":
		return "delete_users"
	case "link_local", "unlink_local", "move_local":
		return "link_accounts"
	}
	return "edit_users"
}

func editAuthorityTx(ctx context.Context, tx *sql.Tx, actor, access, name string) error {
	if err := sessionOrPlanAuthority(ctx, tx, actor, access); err != nil {
		return err
	}
	return requirePermission(ctx, tx, actor, name)
}

func editServiceTarget(ctx context.Context, tx *sql.Tx, id string) (editTarget, error) {
	target := editTarget{UUID: id, Kind: "service"}
	var owner sql.NullString
	var active bool
	var updated, settings, libraries string
	var suspension string
	err := tx.QueryRowContext(ctx, `SELECT a.server_id,coalesce(a.external_user_id,''),coalesce(a.external_username,''),a.is_active,a.updated_at,coalesce(a.allowed_library_ids,'[]'),coalesce(a.service_settings,'{}'),(SELECT user_uuid FROM service_links WHERE service_uuid=a.uuid AND link_kind='owner'),
	 coalesce((SELECT state||':'||revision FROM service_access_suspensions WHERE service_uuid=a.uuid),'') FROM service_accounts a WHERE a.uuid=?`, id).Scan(&target.ServerID, &target.RemoteID, &target.Name, &active, &updated, &libraries, &settings, &owner, &suspension)
	if err != nil {
		return target, err
	}
	source, err := scanServer(tx.QueryRowContext(ctx, serverSelect+" WHERE s.id=?", target.ServerID))
	if err != nil {
		return target, err
	}
	target.SourceRevision = source.Revision
	target.Fingerprint = editDigest([]any{target.ServerID, target.RemoteID, target.Name, active, updated, libraries, settings, owner, providerFingerprint(source), source.ConfigRevision, suspension})
	return target, nil
}

// protectedServiceSQL matches a server account linked to the owner, to the
// acting account, or to an administrator unless the actor is the owner, who
// stands above administrators. Arguments: the
// service account, then the actor twice.
var protectedServiceSQL = `SELECT EXISTS(SELECT 1 FROM service_links l JOIN user_accounts u ON u.uuid=l.user_uuid WHERE l.service_uuid=? AND (u.kind='owner' OR u.uuid=?
 OR (` + holdsAdministratorSQL("u.uuid") + ` AND NOT EXISTS(SELECT 1 FROM user_accounts o WHERE o.uuid=? AND o.kind='owner'))))`

// protectedService reports whether an edit leaves a server account alone: it is
// protected, or the person it belongs to doesn't rank below the actor.
func protectedService(ctx context.Context, tx *sql.Tx, actor, service, name string) (bool, error) {
	var protected bool
	if err := tx.QueryRowContext(ctx, protectedServiceSQL, service, actor, actor).Scan(&protected); err != nil || protected {
		return protected, err
	}
	reach, err := readAdminRoleHierarchyActor(ctx, tx, actor, name)
	if err != nil || reach.Owner {
		return false, err
	}
	err = checkAdminRoleHierarchyTarget(ctx, tx, reach, service)
	if errors.Is(err, ErrForbidden) {
		return true, nil
	}
	return false, err
}

func editSourceBusy(ctx context.Context, tx *sql.Tx, server int64, except string) (bool, error) {
	var busy bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM edit_source_locks WHERE (?=0 OR server_id=?) AND operation_id<>?)`, server, server, except).Scan(&busy)
	return busy, err
}

func loadEdit(ctx context.Context, tx *sql.Tx, id string) (editStored, error) {
	var out editStored
	var revision int64
	var payload, targets, results, warnings, effects string
	err := tx.QueryRowContext(ctx, `SELECT id,actor_uuid,access_hash,action,state,revision,role_revision,coalesce(operation_token,''),payload,targets,results,warnings,effects FROM edit_operations WHERE id=?`, id).Scan(&out.ID, &out.Actor, &out.AccessHash, &out.Action, &out.State, &revision, &out.Role, &out.Token, &payload, &targets, &results, &warnings, &effects)
	if errors.Is(err, sql.ErrNoRows) {
		return out, ErrNotFound
	}
	if err != nil {
		return out, err
	}
	out.Revision = strconv.FormatInt(revision, 10)
	for _, part := range []struct {
		raw string
		to  any
	}{{payload, &out.Operation}, {targets, &out.Targets}, {results, &out.Results}, {warnings, &out.Warnings}, {effects, &out.Effects}} {
		if err := json.Unmarshal([]byte(part.raw), part.to); err != nil {
			return out, err
		}
	}
	out.count()
	return out, nil
}

func (b *editStored) count() {
	b.Summary = map[string]int{"updated": 0, "deleted": 0, "unchanged": 0, "skipped": 0, "failed": 0, "unknown": 0, "pending": 0}
	for _, item := range b.Results {
		b.Summary[item.Outcome]++
	}
}

func saveEdit(ctx context.Context, tx *sql.Tx, b *editStored) error {
	results, _ := json.Marshal(b.Results)
	targets, _ := json.Marshal(b.Targets)
	result, err := tx.ExecContext(ctx, `UPDATE edit_operations SET results=?,targets=?,state=?,revision=revision+1,updated_at=? WHERE id=? AND revision=? AND coalesce(operation_token,'')=?`, string(results), string(targets), b.State, utcTimestamp(time.Now()), b.ID, b.Revision, b.Token)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return ErrConflict
	}
	rev, _ := strconv.ParseInt(b.Revision, 10, 64)
	b.Revision = strconv.FormatInt(rev+1, 10)
	b.count()
	return nil
}

func (a *App) readEditReceipt(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "view_users")
	if !ok {
		return
	}
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	err = editAuthorityTx(r.Context(), tx, actor.UUID, bearer(r), "view_users")
	var stored editStored
	if err == nil {
		stored, err = loadEdit(r.Context(), tx, r.PathValue("operation"))
	}
	if err == nil && (stored.Actor != actor.UUID || !actor.can(editPermission(stored.Action))) {
		err = ErrForbidden
	}
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, stored.editReceipt)
}

func (a *App) prepareEdit(w http.ResponseWriter, r *http.Request) {
	ctx, done, admitted := a.startReviewOperation(w, r)
	if !admitted {
		return
	}
	defer done()
	r = r.WithContext(ctx)

	actor, ok := a.require(w, r, "view_users")
	if !ok {
		return
	}
	var input struct {
		RequestID string             `json:"request_id"`
		UUIDs     []string           `json:"user_uuids"`
		Operation editOperationInput `json:"operation"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if !validAdminMemberCursor(input.RequestID) || len(input.UUIDs) == 0 || len(input.UUIDs) > 500 || !validEditInput(input.Operation) {
		fail(w, 400, "INVALID_EDIT_OPERATION", "Choose a valid action, request identifier and 1–500 distinct users")
		return
	}
	seen := map[string]bool{}
	for _, id := range input.UUIDs {
		if !validAdminMemberCursor(id) || seen[id] {
			fail(w, 400, "INVALID_SELECTION", "Select each valid user once")
			return
		}
		seen[id] = true
	}
	if name := editPermission(input.Operation.Action); !actor.can(name) {
		fail(w, 403, "FORBIDDEN", permissionByName(name).Label+" permission required")
		return
	}
	slices.Sort(input.UUIDs)
	slices.Sort(input.Operation.LibraryIDs)
	slices.Sort(input.Operation.AddLibraryIDs)
	slices.Sort(input.Operation.RemoveLibraryIDs)
	stored, created, err := a.newEdit(ctx, actor.UUID, bearer(r), input.RequestID, editDigest(input), input.UUIDs, input.Operation)
	if err != nil {
		domainError(w, err)
		return
	}
	status := 200
	if created {
		status = 201
	}
	respond(w, status, stored.editReceipt)
}

// newEdit reads each account on its server and stores the edit, ready to be
// started. created is false when the actor already made this request; that
// edit is returned instead.
func (a *App) newEdit(ctx context.Context, actor, access, request, hash string, users []string, op editOperationInput) (stored editStored, created bool, err error) {
	tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return stored, false, err
	}
	defer tx.Rollback()
	if err = editAuthorityTx(ctx, tx, actor, access, editPermission(op.Action)); err != nil {
		return stored, false, err
	}
	var existing, previous string
	err = tx.QueryRowContext(ctx, "SELECT id,request_hash FROM edit_operations WHERE actor_uuid=? AND request_id=?", actor, request).Scan(&existing, &previous)
	if err == nil {
		if previous != hash {
			return stored, false, ErrConflict
		}
		stored, err = loadEdit(ctx, tx, existing)
		return stored, false, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return stored, false, err
	}
	stored = editStored{
		Actor:      actor,
		AccessHash: tokenHash(access),
		Operation:  op,
		ID:         newUUID(),
		Action:     op.Action,
		State:      "prepared",
		Revision:   "1",
		Results:    []editUserResult{},
		Targets:    []editTarget{},
		Warnings:   []string{},
		Effects:    []string{},
	}
	if err = tx.QueryRowContext(ctx, "SELECT revision FROM admin_role_state WHERE singleton=1").Scan(&stored.Role); err != nil {
		return stored, false, err
	}
	for _, id := range users {
		result := editUserResult{UUID: id, Outcome: "pending"}
		target := editTarget{UUID: id}
		err = tx.QueryRowContext(ctx, "SELECT kind FROM identities WHERE uuid=?", id).Scan(&target.Kind)
		if errors.Is(err, sql.ErrNoRows) {
			result.Outcome = "skipped"
			result.Reason = "not_found"
		} else if err != nil {
			return stored, false, err
		}
		if result.Outcome == "pending" && stored.Operation.Purge != nil && target.Kind != "service" {
			// A purge removes server accounts only; it never retires MUM accounts.
			result.Outcome = "skipped"
			result.Reason = "service_account_required"
		}
		if result.Outcome == "pending" {
			if target.Kind == "service" && (stored.Action == "delete_users" || editServerAction(stored.Action)) {
				target, err = editServiceTarget(ctx, tx, id)
				if err != nil {
					return stored, false, err
				}
				busy, e := servicePendingWork(ctx, tx, target.ServerID)
				if e != nil {
					return stored, false, e
				}
				if busy {
					result.Outcome = "skipped"
					result.Reason = "pending_work"
				}
				// The owner's and the caller's own server accounts are never deleted
				// here; administrators' accounts only by the owner, and other people's
				// only by someone ranked above them.
				protected, err := protectedService(ctx, tx, actor, id, editPermission(op.Action))
				if err != nil {
					return stored, false, err
				}
				if protected {
					result.Outcome = "skipped"
					result.Reason = "protected_account"
				}
				if result.Outcome == "pending" && editAccessAction(stored.Action) {
					reason, before, e := editAccessTargetState(ctx, tx, stored.Action, id)
					if e != nil {
						return stored, false, e
					}
					if reason != "" {
						result.Outcome = "skipped"
						result.Reason = reason
					}
					target.BeforeAccess = before
				}
				if result.Outcome == "pending" && stored.Operation.Purge != nil {
					reason, e := purgeTargetReason(ctx, tx, actor, id, *stored.Operation.Purge)
					if e != nil {
						return stored, false, e
					}
					if reason != "" {
						result.Outcome = "skipped"
						result.Reason = reason
					}
				}
			} else if target.Kind != "service" && editServerAction(stored.Action) {
				result.Outcome = "skipped"
				result.Reason = "service_only"
			} else {
				target.Local, err = prepareEditLocal(ctx, tx, actor, access, id, stored.Operation)
				if err != nil {
					result.Outcome = "skipped"
					result.Reason = "unavailable"
				} else if target.Local.Outcome == "skipped" || target.Local.Outcome == "unchanged" {
					result.Outcome = target.Local.Outcome
					result.Reason = target.Local.Reason
				}
				// Every server account belongs to a MUM account: a person is
				// deleted only together with all of their server accounts.
				if result.Outcome == "pending" && stored.Action == "delete_users" {
					keeps, e := keepsServerAccounts(ctx, tx, id, users)
					if e != nil {
						return stored, false, e
					}
					if keeps {
						result.Outcome = "skipped"
						result.Reason = "keeps_server_accounts"
					}
				}
			}
		}
		stored.Targets = append(stored.Targets, target)
		stored.Results = append(stored.Results, result)
	}
	if err = tx.Commit(); err != nil {
		return stored, false, err
	}
	// Provider inspection never runs while a SQLite transaction is held.
	for i := range stored.Targets {
		target := &stored.Targets[i]
		if stored.Results[i].Outcome != "pending" || target.ServerID == 0 {
			continue
		}
		source, e := a.loadServer(ctx, target.ServerID)
		if e != nil || !source.EffectiveActive || !source.HasAPIKey {
			stored.Results[i].Outcome = "skipped"
			stored.Results[i].Reason = "server_unavailable"
			continue
		}
		client, e := newServerConnection(ProviderConfig{source.Type, source.URL, source.apiKey}, a.ProviderHTTP)
		if e != nil {
			stored.Results[i].Outcome = "skipped"
			stored.Results[i].Reason = "unsupported"
			continue
		}
		provider := client
		provider.editAuthority = func(ctx context.Context) error {
			return a.editPreparedAuthority(ctx, stored.Actor, access, stored.Action, stored.Role, *target)
		}
		request, e := a.editProviderRequest(ctx, stored.Operation, *target)
		var snapshot editProviderSnapshot
		if e == nil {
			snapshot, e = provider.prepareEditUser(ctx, request)
		}
		if e != nil {
			// Module and transport errors never carry credentials or upstream text;
			// Plex share checks also name the check that failed.
			code, status := invitationFailureLog(e)
			a.logger.Warn("Edit operation could not read the account on its server", "server_id", target.ServerID, "provider", source.Type, "action", stored.Action, "error", e.Error(), "code", code, "upstream_status", status)
			stored.Results[i].Outcome = "skipped"
			stored.Results[i].Reason = "provider_inspection_failed"
			if errors.Is(e, errEditPlexDynamicAll) {
				stored.Results[i].Reason = "plex_dynamic_all_unsupported"
			}
			if reason := editAccessRefusal(e); reason != "" {
				stored.Results[i].Reason = reason
			}
			continue
		}
		if stored.Action == editDisableAccess {
			if snapshot.Absent || len(snapshot.Access) == 0 {
				stored.Results[i].Outcome = "skipped"
				stored.Results[i].Reason = "no_access"
				continue
			}
			target.BeforeAccess = snapshot.Access
		}
		target.RemoteRevision = snapshot.Revision
		target.Group = snapshot.Group
		target.PlexOwner = snapshot.PlexOwner
		target.PlexRecipient = snapshot.PlexRecipient
		if sharesServer(source.Type) && stored.Action == "delete_users" {
			stored.Warnings = append(stored.Warnings, "Plex deletion removes the friendship and can revoke shares on other configured or unconfigured servers. The Plex login is not deleted.")
		}
	}
	if err := a.prepareEditPlexImpacts(ctx, &stored, access); err != nil {
		return stored, false, err
	}
	if stored.Action == "update_libraries" && (len(stored.Operation.AddLibraryIDs) > 0 || len(stored.Operation.RemoveLibraryIDs) > 0) {
		stored.Effects = append(stored.Effects, "Add and remove only the named libraries; each account keeps the rest of its own library access.")
	} else if stored.Action == "update_libraries" {
		stored.Effects = append(stored.Effects, "Replace each eligible service account's library access with the explicitly selected set; an empty subset never means all libraries.")
	}
	if stored.Action == "set_plex_home" {
		if *stored.Operation.PlexHome {
			stored.Effects = append(stored.Effects, "Plex Home: each friend gets a Plex Home invitation, sent once, which they accept on plex.tv. Until then they are invited, not in the Home.")
		} else {
			stored.Effects = append(stored.Effects, "Plex Home: each member is taken out of the Plex Home. This changes their Plex account (their Home profile and PIN); they stay a friend with the same libraries. If Plex drops their share, the result says so.")
		}
	}
	if stored.Action == "update_features" {
		stored.Effects = append(stored.Effects, "Change Downloads and Live TV on each eligible server account. Settings left as they are stay unchanged, and so does everything else on the account, its libraries included.")
	}
	if stored.Action == "delete_users" {
		stored.Effects = append(stored.Effects, deleteUsersEffect)
	}
	if warning, err := editLastSignInWarning(ctx, a.store.reader, stored); err != nil {
		return stored, false, err
	} else if warning != "" {
		stored.Warnings = append(stored.Warnings, warning)
	}
	if stored.Action == editDisableAccess {
		stored.Effects = append(stored.Effects, "Disable takes each server account's access away and keeps its login, its MUM account, its links and its history. Plex and Tofa remove this server's share; other servers take away every library (Jellyfin and Emby also Live TV and channels; RomM hides every platform). Re-enable gives the same access back.")
	}
	if stored.Action == editEnableAccess {
		stored.Effects = append(stored.Effects, "Re-enable gives back the access each account had when it was disabled, unless it was changed on the server since. Plex shares the server again at once for a friend; anyone else, and Tofa, get a new invitation and stay disabled until they accept it. Tofa emails an address at most once a day, so its invitation can take up to a day to arrive.")
	}
	if stored.Action == "set_expiration" || stored.Action == "extend_access" || stored.Action == "clear_expiration" {
		stored.Effects = append(stored.Effects, "Expiry is MUM policy. Changing a local account's expiry signs out its MUM sessions; it does not delete provider accounts.")
	}
	if stored.Operation.Purge != nil {
		stored.Effects = append(stored.Effects, "Purge: each account is checked against the purge rule again just before its server is asked; anyone who played something or was protected since the list was made is skipped.")
	}
	if stored.Action == "set_purge_protection" {
		stored.Effects = append(stored.Effects, "Purge protection is MUM policy for server accounts. A protected account is left out of purges that skip protected people; nothing changes on the server.")
	}
	if stored.Action == "set_4k_transcode" {
		stored.Effects = append(stored.Effects, "4K transcoding is MUM policy for Plex, Jellyfin and Emby server accounts. When it is off, MUM stops a stream once when the server transcodes a 4K source; direct play is never stopped.")
	}
	err = a.store.write(ctx, func(tx *sql.Tx) error {
		if err := editAuthorityTx(ctx, tx, stored.Actor, access, editPermission(stored.Action)); err != nil {
			return err
		}
		var current int64
		if err := tx.QueryRowContext(ctx, "SELECT revision FROM admin_role_state WHERE singleton=1").Scan(&current); err != nil {
			return err
		}
		if current != stored.Role {
			return ErrConflict
		}
		// Do not permit a stale preparation to freeze an already changed identity.
		for i, target := range stored.Targets {
			if stored.Results[i].Outcome == "pending" {
				if err := checkEditTarget(ctx, tx, stored.Actor, access, stored.Operation, target); err != nil {
					return err
				}
			}
		}
		return insertEdit(ctx, tx, &stored, request, hash)
	})
	if err != nil {
		return stored, false, err
	}
	stored.count()
	return stored, true, nil
}

func insertEdit(ctx context.Context, tx *sql.Tx, b *editStored, request, hash string) error {
	payload, _ := json.Marshal(b.Operation)
	targets, _ := json.Marshal(b.Targets)
	results, _ := json.Marshal(b.Results)
	warnings, _ := json.Marshal(b.Warnings)
	effects, _ := json.Marshal(b.Effects)
	_, err := tx.ExecContext(ctx, `INSERT INTO edit_operations(id,actor_uuid,access_hash,request_id,request_hash,action,payload,targets,results,warnings,effects,state,role_revision,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,'prepared',?,?,?)`, b.ID, b.Actor, b.AccessHash, request, hash, b.Action, string(payload), string(targets), string(results), string(warnings), string(effects), b.Role, utcTimestamp(time.Now()), utcTimestamp(time.Now()))
	return err
}

func checkEditTarget(ctx context.Context, tx *sql.Tx, actor, access string, op editOperationInput, target editTarget) error {
	if target.ServerID != 0 {
		current, err := editServiceTarget(ctx, tx, target.UUID)
		if err != nil {
			return err
		}
		if current.Fingerprint != target.Fingerprint || current.SourceRevision != target.SourceRevision {
			return ErrConflict
		}
		if target.ImpactCatalogue != "" {
			catalogue, err := editPlexCatalogue(ctx, tx, target.RemoteID)
			if err != nil {
				return err
			}
			if catalogue != target.ImpactCatalogue {
				return ErrConflict
			}
		}
		for _, impact := range target.Impacts {
			if err := checkEditTarget(ctx, tx, actor, access, op, impact); err != nil {
				return err
			}
		}
		return nil
	}
	current, err := prepareEditLocal(ctx, tx, actor, access, target.UUID, op)
	if err != nil {
		return err
	}
	if current.Fingerprint != target.Local.Fingerprint {
		return ErrConflict
	}
	return nil
}

func (a *App) editPreparedAuthority(ctx context.Context, actor, access, action string, role int64, target editTarget) error {
	tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := editAuthorityTx(ctx, tx, actor, access, editPermission(action)); err != nil {
		return err
	}
	var current int64
	if err := tx.QueryRowContext(ctx, "SELECT revision FROM admin_role_state WHERE singleton=1").Scan(&current); err != nil {
		return err
	}
	if current != role {
		return ErrForbidden
	}
	return checkEditTarget(ctx, tx, actor, access, editOperationInput{}, target)
}

func (a *App) editProviderRequest(ctx context.Context, op editOperationInput, target editTarget) (editProviderRequest, error) {
	out := editProviderRequest{Action: op.Action, ID: target.RemoteID, Name: target.Name, AllLibraries: op.HasAllLibraries, LibraryIDs: []string{}, Access: target.BeforeAccess, Key: target.Fingerprint, AllowDownloads: op.AllowDownloads, AllowLiveTV: op.AllowLiveTV, PlexHome: op.PlexHome}
	if op.Action != "update_libraries" {
		return out, nil
	}
	tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	out.AllLibraries, out.LibraryIDs, err = editLibraryGrant(ctx, tx, op, target)
	if err != nil {
		return out, err
	}

	return out, nil
}

// editLibraryGrant is the grant an update_libraries edit gives one account. A
// list edit gives every account the same libraries. An add/remove edit changes
// only the named libraries and keeps the rest of the account's own grant, so
// a library only some of the selected accounts hold stays with them. An
// account on every library that loses none stays on all of them, including
// libraries added later. The result depends only on the stored grant, which
// the edit's fingerprint pins, so preparing, sending and recording agree.
func editLibraryGrant(ctx context.Context, tx *sql.Tx, op editOperationInput, target editTarget) (bool, []string, error) {
	if len(op.AddLibraryIDs) == 0 && len(op.RemoveLibraryIDs) == 0 {
		ids, err := resolveEditLibraryIDs(ctx, tx, target.ServerID, op.LibraryIDs)
		return op.HasAllLibraries, ids, err
	}
	add, err := resolveEditLibraryIDs(ctx, tx, target.ServerID, op.AddLibraryIDs)
	if err != nil {
		return false, nil, err
	}
	remove, err := resolveEditLibraryIDs(ctx, tx, target.ServerID, op.RemoveLibraryIDs)
	if err != nil {
		return false, nil, err
	}
	var raw string
	var all bool
	if err := tx.QueryRowContext(ctx, `SELECT coalesce(a.allowed_library_ids,'[]'),coalesce(json_extract(`+accountSettingsSQL+`,'$.all_libraries'),0) FROM service_accounts a WHERE a.uuid=?`, target.UUID).Scan(&raw, &all); err != nil {
		return false, nil, err
	}
	available, err := availableLibraryIDs(ctx, tx, target.ServerID)
	if err != nil {
		return false, nil, err
	}
	held := available
	if !all {
		var stored []string
		if err := json.Unmarshal([]byte(raw), &stored); err != nil {
			return false, nil, err
		}
		held = slices.DeleteFunc(slices.Clone(available), func(id string) bool { return !slices.Contains(stored, id) })
	}
	if all && !slices.ContainsFunc(remove, func(id string) bool { return slices.Contains(held, id) }) {
		return true, []string{}, nil
	}
	// In the server's library order, so every step builds the same list.
	ids := []string{}
	for _, id := range available {
		if !slices.Contains(remove, id) && (slices.Contains(held, id) || slices.Contains(add, id)) {
			ids = append(ids, id)
		}
	}
	return false, ids, nil
}

func resolveEditLibraryIDs(ctx context.Context, tx *sql.Tx, server int64, ids []string) ([]string, error) {
	out := []string{}
	for _, id := range ids {
		rows, err := tx.QueryContext(ctx, `SELECT external_id FROM media_libraries WHERE server_id=? AND is_available=1 AND external_id=? LIMIT 2`, server, id)
		if err != nil {
			return nil, err
		}
		count := 0
		external := ""
		for rows.Next() {
			count++
			if err := rows.Scan(&external); err != nil {
				rows.Close()
				return nil, err
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
		if count != 1 || slices.Contains(out, external) {
			return nil, ErrConflict
		}
		out = append(out, external)
	}
	return out, nil
}

// editLastSignInWarning warns when an unlink or move group takes away the
// only ways someone signs in to MUM. Each owner is judged on everything the
// group takes from them together: one account at a time can look harmless
// while the group as a whole leaves them no way in.
func editLastSignInWarning(ctx context.Context, db queryRower, stored editStored) (string, error) {
	if stored.Action != "unlink_local" && stored.Action != "move_local" {
		return "", nil
	}
	losses := map[string][]string{}
	var owners []string
	for i, target := range stored.Targets {
		if stored.Results[i].Outcome != "pending" {
			continue
		}
		owner := target.Local.Owner
		if stored.Action == "move_local" {
			owner = target.Local.From
		}
		if owner == "" {
			continue
		}
		if losses[owner] == nil {
			owners = append(owners, owner)
		}
		losses[owner] = append(losses[owner], target.UUID)
	}
	stranded := 0
	for _, owner := range owners {
		other, err := otherSignInMethod(ctx, db, owner, losses[owner])
		if err != nil {
			return "", err
		}
		if !other {
			stranded++
		}
	}
	switch stranded {
	case 0:
		return "", nil
	case 1:
		return "These changes take away the only way one person signs in to MUM. They will not be able to sign in until they get another way, such as a MUM password.", nil
	default:
		return "These changes take away the only way " + strconv.Itoa(stranded) + " people sign in to MUM. They will not be able to sign in until they get another way, such as a MUM password.", nil
	}
}
