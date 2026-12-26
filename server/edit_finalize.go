package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"time"
)

func finalizeEditProvider(ctx context.Context, tx *sql.Tx, b *editStored, index int, outcome, reason string) error {
	target := b.Targets[index]
	if err := checkEditImpacts(ctx, tx, *b, target); err != nil {
		return err
	}
	indices := []int{index}
	if b.Action == "delete_users" && target.Group != "" {
		indices = nil
		for i, t := range b.Targets {
			if t.Group == target.Group && (b.Results[i].Outcome == "pending" || b.Results[i].Outcome == "unknown" || b.Results[i].Outcome == "failed") {
				indices = append(indices, i)
			}
		}
	}
	for _, i := range indices {
		if err := checkEditTarget(ctx, tx, b.Actor, "", b.Operation, b.Targets[i]); err != nil {
			return err
		}
	}
	touched := map[int64]bool{}
	selected := map[string]bool{}
	for _, i := range indices {
		t := b.Targets[i]
		selected[t.UUID] = true
		touched[t.ServerID] = true
		switch b.Action {
		case "delete_users":
			if outcome != "deleted" {
				return ErrConflict
			}
			if b.Operation.KeepRecords {
				break
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO edit_removed_identities(server_id,external_user_id,operation_id,removed_at) VALUES(?,?,?,?) ON CONFLICT(server_id,external_user_id) DO UPDATE SET operation_id=excluded.operation_id,removed_at=excluded.removed_at`, t.ServerID, t.RemoteID, b.ID, utcTimestamp(time.Now())); err != nil {
				return err
			}
			request, _ := http.NewRequestWithContext(ctx, http.MethodPost, "/", nil)
			if _, err := editDeleteService(request, tx, b.Actor, t.UUID); err != nil {
				return err
			}
		case "update_libraries":
			all, resolved, err := editLibraryGrant(ctx, tx, b.Operation, t)
			if err != nil {
				return err
			}
			var kind string
			if err := tx.QueryRowContext(ctx, "SELECT service_type FROM media_servers WHERE id=?", t.ServerID).Scan(&kind); err != nil {
				return err
			}
			// A server without an all-libraries setting was given its current
			// libraries as a list; MUM keeps the account on all of them.
			keeps := false
			if listOnlyLibraries(kind) && all {
				if resolved, err = availableLibraryIDs(ctx, tx, t.ServerID); err != nil {
					return err
				}
				all, keeps = false, true
			}
			ids, _ := json.Marshal(resolved)
			if _, err := tx.ExecContext(ctx, `UPDATE service_accounts SET allowed_library_ids=?,service_settings=json_set(coalesce(service_settings,'{}'),'$.all_libraries',json(?),'$.library_policy_known',json('true')),keeps_all_libraries=?,updated_at=? WHERE uuid=?`, string(ids), strconv.FormatBool(all), keeps, utcTimestamp(time.Now()), t.UUID); err != nil {
				return err
			}
		case "update_features":
			op := b.Operation
			if op.AllowDownloads != nil {
				if _, err := tx.ExecContext(ctx, `UPDATE service_accounts SET allow_downloads=?,service_settings=json_set(coalesce(service_settings,'{}'),'$.download_policy_known',json('true')),updated_at=? WHERE uuid=?`, *op.AllowDownloads, utcTimestamp(time.Now()), t.UUID); err != nil {
					return err
				}
			}
			if op.AllowLiveTV != nil {
				if _, err := tx.ExecContext(ctx, `UPDATE service_accounts SET service_settings=json_set(coalesce(service_settings,'{}'),'$.allow_live_tv',json(?),'$.live_tv_known',json('true')),updated_at=? WHERE uuid=?`, strconv.FormatBool(*op.AllowLiveTV), utcTimestamp(time.Now()), t.UUID); err != nil {
					return err
				}
			}
		case "set_plex_home":
			// Only a verified membership is recorded; an invitation is not.
			member := reason == "PLEX_HOME_MEMBER"
			if member || reason == "PLEX_HOME_REMOVED" {
				if _, err := tx.ExecContext(ctx, `UPDATE service_accounts SET service_settings=json_set(coalesce(service_settings,'{}'),'$.plex_home',json(?)),updated_at=? WHERE uuid=?`, strconv.FormatBool(member), utcTimestamp(time.Now()), t.UUID); err != nil {
					return err
				}
			}
		case editDisableAccess, editEnableAccess:
			if outcome != "updated" {
				return ErrConflict
			}
			if err := finalizeEditAccess(ctx, tx, b, t, reason); err != nil {
				return err
			}
		}
		b.Results[i] = editUserResult{UUID: t.UUID, Outcome: outcome, Reason: reason}
	}
	for _, impact := range target.Impacts {
		touched[impact.ServerID] = true
		if !selected[impact.UUID] && !b.Operation.KeepRecords {
			if _, err := tx.ExecContext(ctx, "UPDATE service_accounts SET is_active=0,removed_at=coalesce(removed_at,?),updated_at=? WHERE uuid=?", utcTimestamp(time.Now()), utcTimestamp(time.Now()), impact.UUID); err != nil {
				return err
			}
		}
	}
	for server := range touched {
		if server == 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, "UPDATE media_servers SET revision=revision+1 WHERE id=?", server); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE media_activity_state SET mapping_revision=mapping_revision+1 WHERE server_id=?", server); err != nil {
			return err
		}
		for j := range b.Targets {
			if b.Targets[j].ServerID == server {
				b.Targets[j].SourceRevision++
			}
			for k := range b.Targets[j].Impacts {
				if b.Targets[j].Impacts[k].ServerID == server {
					b.Targets[j].Impacts[k].SourceRevision++
				}
			}
		}
	}
	return nil
}
