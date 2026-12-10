package main

import (
	"app/server/providers/provider"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

type activityReadClaim struct {
	Server, ConfigRevision, Generation, MappingRevision int64
	Provider, Actor, Access, Token                      string
	Source                                              string
	Started                                             time.Time
	MonitorRevision                                     int64
}
type resolvedActivity struct {
	Session activitySession
	Service string
	Owner   *string
}
type activeActivity struct {
	History      int64
	Service      string
	ExternalUser string
	Owner        *string
	Item, Kind   string
	LastSeen     time.Time
	PausedSince  *time.Time // a running pause, from paused_since (or paused)
	Paused       bool
}
type activityApplyResult struct {
	Started, Updated, Ended int
	Revision                int64
}

func (s *Store) beginActivityRead(ctx context.Context, actor, access string, server int64) (activityReadClaim, error) {
	claim := activityReadClaim{Actor: actor, Access: access, Server: server, Token: newUUID(), Started: time.Now().UTC()}
	err := s.write(ctx, func(tx *sql.Tx) error {
		if err := notificationAuthority(ctx, tx, actor, access); err != nil {
			return err
		}
		var active bool
		if err := tx.QueryRowContext(ctx, `SELECT s.service_type,s.config_revision,(s.is_active=1 AND p.enabled=1) FROM media_servers s JOIN provider_settings p ON p.provider_id=s.service_type WHERE s.id=?`, server).Scan(&claim.Provider, &claim.ConfigRevision, &active); err != nil {
			return err
		}
		if !active || !activitySupported(claim.Provider) {
			return ErrConflict
		}
		if err := tx.QueryRowContext(ctx, `SELECT generation+1,mapping_revision FROM media_activity_state WHERE server_id=?`, server).Scan(&claim.Generation, &claim.MappingRevision); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE media_activity_state SET generation=?,pending_token=?,pending_at=?,pending_until=?,revision=revision+1 WHERE server_id=?`, claim.Generation, claim.Token, utcTimestamp(claim.Started), utcTimestamp(claim.Started.Add(20*time.Second)), server)
		return err
	})
	return claim, err
}
func checkActivityClaim(ctx context.Context, tx *sql.Tx, c activityReadClaim) error {
	var authorityErr error
	if c.MonitorRevision != 0 {
		authorityErr = checkActivityMonitorClaim(ctx, tx, c)
	} else {
		authorityErr = notificationAuthority(ctx, tx, c.Actor, c.Access)
	}
	if authorityErr != nil {
		return authorityErr
	}
	var valid bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM media_activity_state a JOIN media_servers s ON s.id=a.server_id JOIN provider_settings p ON p.provider_id=s.service_type WHERE a.server_id=? AND a.generation=? AND a.mapping_revision=? AND a.pending_token=? AND julianday(a.pending_until)>julianday('now') AND s.config_revision=? AND s.service_type=? AND s.is_active=1 AND p.enabled=1)`, c.Server, c.Generation, c.MappingRevision, c.Token, c.ConfigRevision, c.Provider).Scan(&valid)
	if err != nil {
		return err
	}
	if !valid {
		return ErrConflict
	}
	return nil
}
func sameActivityOwner(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
func endActivity(ctx context.Context, tx *sql.Tx, server int64, id string, current activeActivity, observed, reason string, events []provider.PlaybackEvent, until time.Time) error {
	if _, err := tx.ExecContext(ctx, `UPDATE media_activity_history SET ended_at=?,end_reason=?,paused_since=NULL WHERE id=? AND ended_at IS NULL`, observed, reason, current.History); err != nil {
		return err
	}
	// A play that stopped (rather than changing owner) takes its stop time,
	// final position and last pause from its notifications. A stop within
	// 10 seconds of the end counts as the full length.
	if reason == "not_observed" || reason == "item_changed" {
		out := playbackStretch{From: current.LastSeen, Until: until, PausedSince: current.PausedSince, Events: stretchEvents(events, id, current.Item, current.LastSeen, until)}.outcome()
		if _, err := tx.ExecContext(ctx, `UPDATE media_activity_history SET last_seen_at=?,paused_seconds=CASE WHEN paused_seconds IS NULL THEN NULL ELSE paused_seconds+? END,
		 position_ticks=CASE WHEN ? IS NULL THEN position_ticks WHEN duration_ticks IS NOT NULL AND ?>duration_ticks THEN duration_ticks ELSE ? END WHERE id=?`,
			utcTimestamp(out.LastSeen), wholeSeconds(out.PausedFor), out.Position, out.Position, out.Position, current.History); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE media_activity_history SET position_ticks=duration_ticks WHERE id=? AND duration_ticks IS NOT NULL AND position_ticks IS NOT NULL AND duration_ticks-position_ticks<=100000000`, current.History); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM media_activity_current WHERE server_id=? AND external_session_id=?`, server, id)
	return err
}
func commitActivitySnapshot(ctx context.Context, tx *sql.Tx, c activityReadClaim, snapshot activitySnapshot) (activityApplyResult, error) {
	if busy, err := editSourceBusy(ctx, tx, c.Server, ""); err != nil {
		return activityApplyResult{}, err
	} else if busy {
		return activityApplyResult{}, ErrConflict
	}

	result := activityApplyResult{}
	if err := checkActivityClaim(ctx, tx, c); err != nil {
		return result, err
	}
	if snapshot.Provider != c.Provider || snapshot.Sessions == nil || len(snapshot.Sessions) > 1000 || snapshot.ObservedAt.IsZero() || snapshot.ObservedAt.Before(c.Started) || snapshot.ObservedAt.After(time.Now().Add(time.Second)) {
		return result, errActivitySnapshot
	}
	// The service's rules, read once: whether an account first seen playing
	// has unknown library access, how its avatar is kept, and whether its
	// playback events are only trusted between barriers.
	rules := moduleRules(c.Provider)
	librariesRule, _ := rules.(observedLibrariesRule)
	librariesUnknown := librariesRule != nil && librariesRule.ObservedLibrariesUnknown()
	avatars, _ := rules.(syncedAvatarReader)
	barriers := liveBarriers(c.Provider)
	var previous *string
	if err := tx.QueryRowContext(ctx, "SELECT observed_at FROM media_activity_state WHERE server_id=?", c.Server).Scan(&previous); err != nil {
		return result, err
	}
	if previous != nil {
		last, err := time.Parse(time.RFC3339Nano, *previous)
		if err != nil || snapshot.ObservedAt.Before(last) {
			return result, ErrConflict
		}
	}
	seen := map[string]bool{}
	resolved := []resolvedActivity{}
	// Resolve the whole snapshot before closing or opening any history.
	for _, session := range snapshot.Sessions {
		if !validActivitySession(session) || seen[session.Session] {
			return result, errActivitySnapshot
		}
		seen[session.Session] = true
		if ownCloudAccounts(c.Provider) {
			var exists bool
			if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM service_accounts WHERE server_id=? AND external_user_id=?)", c.Server, session.User).Scan(&exists); err != nil {
				return result, err
			}
			if !exists {
				var removed bool
				if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM edit_removed_identities WHERE server_id=? AND external_user_id=?)", c.Server, session.User).Scan(&removed); err != nil {
					return result, err
				}
				if removed {
					continue
				}
				id := newUUID()
				now := utcTimestamp(time.Now())
				settings := `{"activity_observed":true}`
				if librariesUnknown {
					settings = `{"activity_observed":true,"library_policy_known":false}`
					if session.UserName == "" {
						session.UserName = "Unknown user"
					}
				}
				if _, err := tx.ExecContext(ctx, "INSERT INTO identities(uuid,kind) VALUES(?,'service')", id); err != nil {
					return result, err
				}
				if _, err := tx.ExecContext(ctx, `INSERT INTO service_accounts(uuid,server_id,external_user_id,external_username,service_settings,created_at,updated_at) VALUES(?,?,?,?,?, ?,?)`, id, c.Server, session.User, session.UserName, settings, now, now); err != nil {
					return result, err
				}
				if err := auditAction(ctx, tx, c.Actor, "activity.identity.observe"); err != nil {
					return result, err
				}
				if err := tx.QueryRowContext(ctx, "SELECT mapping_revision FROM media_activity_state WHERE server_id=?", c.Server).Scan(&c.MappingRevision); err != nil {
					return result, err
				}
			}
			// A playback session can supply a missing profile picture (the server
			// owner never appears in the cloud user list). It only fills an empty
			// avatar, so a cloud profile from user sync is never overwritten, and it
			// commits or rolls back with the rest of this validated snapshot.
			if avatars != nil && session.Display != nil && session.Display.AvatarPath != "" && avatars.SyncedAvatar(session.Display.AvatarPath) == session.Display.AvatarPath {
				if _, err := tx.ExecContext(ctx, `UPDATE service_accounts SET external_avatar_url=? WHERE server_id=? AND external_user_id=? AND coalesce(external_avatar_url,'')=''`, session.Display.AvatarPath, c.Server, session.User); err != nil {
					return result, err
				}
			}
		}
		row := resolvedActivity{Session: session}
		err := tx.QueryRowContext(ctx, `SELECT s.uuid,(SELECT l.user_uuid FROM service_links l WHERE l.service_uuid=s.uuid AND l.link_kind='owner') FROM service_accounts s WHERE s.server_id=? AND s.external_user_id=? AND s.is_active=1`, c.Server, session.User).Scan(&row.Service, &row.Owner)
		if err != nil {
			return result, err
		}
		resolved = append(resolved, row)
	}
	rows, err := tx.QueryContext(ctx, `SELECT c.external_session_id,h.id,h.service_uuid,h.owner_uuid,h.item_id,h.media_type,h.last_seen_at,CASE WHEN h.paused_since IS NOT NULL THEN h.paused_since WHEN h.paused=1 THEN h.last_seen_at END,coalesce(sa.external_user_id,''),h.paused FROM media_activity_current c JOIN media_activity_history h ON h.id=c.history_id LEFT JOIN service_accounts sa ON sa.uuid=h.service_uuid WHERE c.server_id=? ORDER BY c.external_session_id LIMIT 1001`, c.Server)
	if err != nil {
		return result, err
	}
	current := map[string]activeActivity{}
	for rows.Next() {
		var key, lastSeen string
		var pausedSince *string
		var row activeActivity
		if err = rows.Scan(&key, &row.History, &row.Service, &row.Owner, &row.Item, &row.Kind, &lastSeen, &pausedSince, &row.ExternalUser, &row.Paused); err != nil {
			break
		}
		if row.LastSeen, err = time.Parse(time.RFC3339Nano, lastSeen); err != nil {
			break
		}
		if pausedSince != nil {
			at, parseErr := time.Parse(time.RFC3339Nano, *pausedSince)
			if err = parseErr; err != nil {
				break
			}
			row.PausedSince = &at
		}
		current[key] = row
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return result, err
	}
	if len(current) > 1000 {
		return result, ErrConflict
	}
	observed := utcTimestamp(snapshot.ObservedAt)
	// A new play may begin at its first notification after the previous read
	// (or within a minute before this one, for a server's first read).
	newSince := snapshot.ObservedAt.Add(-time.Minute)
	if previous != nil {
		newSince, _ = time.Parse(time.RFC3339Nano, *previous)
	}
	// Playback moments go to notification agents once every play's record
	// is complete: plays that ended first, then the rest.
	var stopped, notices []playbackNotice
	for _, row := range resolved {
		session := row.Session
		old, exists := current[session.Session]
		ownerChanged := false
		if exists {
			reason := ""
			if old.Service != row.Service {
				reason = "identity_changed"
			} else if !sameActivityOwner(old.Owner, row.Owner) {
				reason = "ownership_changed"
			} else if old.Item != session.Item || old.Kind != session.Kind {
				reason = "item_changed"
			}
			if reason != "" {
				events := snapshot.Events
				if barriers {
					events = nil
				}
				if err := endActivity(ctx, tx, c.Server, session.Session, old, observed, reason, events, snapshot.ObservedAt); err != nil {
					return result, err
				}
				result.Ended++
				exists = false
				ownerChanged = reason != "item_changed"
				if !ownerChanged {
					stopped = append(stopped, playbackNotice{triggerPlaybackStop, old.History})
				}
			}
		}
		historyID := old.History
		if exists {
			events := stretchEvents(snapshot.Events, session.Session, session.Item, old.LastSeen, snapshot.ObservedAt)
			if barriers {
				events = itemlessStretchEvents(snapshot.Events, session.Session, old.ExternalUser, session.Item, old.LastSeen, snapshot.ObservedAt)
				for _, event := range events {
					if event.State == "stopped" {
						events = nil
						break
					}
				}
				if len(events) > 0 {
					state := "playing"
					if session.Paused {
						state = "paused"
					}
					events = append(events, provider.PlaybackEvent{State: state, At: snapshot.ObservedAt})
				}
			}
			out := playbackStretch{From: old.LastSeen, Until: snapshot.ObservedAt, PausedSince: old.PausedSince, Events: events, Observed: true, Paused: session.Paused}.outcome()
			if _, err := tx.ExecContext(ctx, `UPDATE media_activity_history SET paused_seconds=CASE WHEN paused_seconds IS NOT NULL THEN paused_seconds+? END,paused_since=?,title=?,last_seen_at=?,paused=?,position_ticks=?,duration_ticks=?,client=coalesce(nullif(?,''),client),device_name=coalesce(nullif(?,''),device_name),play_method=coalesce(nullif(?,''),play_method),platform=coalesce(nullif(?,''),platform),ip_address=coalesce(nullif(?,''),ip_address) WHERE id=?`, wholeSeconds(out.PausedFor), optionalTimestamp(out.PausedSince), session.Title, observed, session.Paused, session.Position, session.Duration, session.Client, session.Device, session.PlayMethod, session.Platform, session.Address, old.History); err != nil {
				return result, err
			}
			result.Updated++
			if old.Paused != session.Paused {
				trigger := triggerPlaybackResume
				if session.Paused {
					trigger = triggerPlaybackPause
				}
				notices = append(notices, playbackNotice{trigger, old.History})
			}
		} else {
			// It starts at its first notification since the previous read,
			// unless it only changed owner (the play itself went on).
			stretch := playbackStretch{From: snapshot.ObservedAt, Until: snapshot.ObservedAt, Observed: true, Paused: session.Paused}
			if events := stretchEvents(snapshot.Events, session.Session, session.Item, newSince, snapshot.ObservedAt); len(events) > 0 && !ownerChanged {
				stretch.From, stretch.Events = events[0].At, events
			}
			out := stretch.outcome()
			inserted, err := tx.ExecContext(ctx, `INSERT INTO media_activity_history(server_id,external_session_id,service_uuid,owner_uuid,item_id,media_type,title,first_seen_at,last_seen_at,paused,position_ticks,duration_ticks,parent_item_id,parent_title,client,device_name,play_method,paused_seconds,platform,ip_address,paused_since) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,nullif(?,''),nullif(?,''),nullif(?,''),nullif(?,''),nullif(?,''),?,nullif(?,''),nullif(?,''),?)`, c.Server, session.Session, row.Service, row.Owner, session.Item, session.Kind, session.Title, utcTimestamp(stretch.From), observed, session.Paused, session.Position, session.Duration, session.Parent, session.ParentTitle, session.Client, session.Device, session.PlayMethod, wholeSeconds(out.PausedFor), session.Platform, session.Address, optionalTimestamp(out.PausedSince))
			if err != nil {
				return result, err
			}
			id, err := inserted.LastInsertId()
			if err != nil {
				return result, err
			}
			historyID = id
			if _, err := tx.ExecContext(ctx, `INSERT INTO media_activity_current(server_id,external_session_id,history_id) VALUES(?,?,?)`, c.Server, session.Session, id); err != nil {
				return result, err
			}
			result.Started++
			if !ownerChanged {
				notices = append(notices, playbackNotice{triggerPlaybackStart, id})
			}
		}
		delete(current, session.Session)
		display := []byte("{}")
		if session.Display != nil {
			var err error
			display, err = json.Marshal(session.Display)
			if err == nil && len(display) > 16384 && session.Display.RawDataJSON != "" {
				// Enrichment may grow the display after parsing. Diagnostics are
				// optional; never lose valid playback because of their budget.
				withoutDiagnostics := *session.Display
				withoutDiagnostics.RawDataJSON = ""
				display, err = json.Marshal(&withoutDiagnostics)
			}
			if err != nil || len(display) > 16384 {
				return result, errActivitySnapshot
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE media_activity_current SET display_json=? WHERE server_id=? AND external_session_id=?`, string(display), c.Server, session.Session); err != nil {
			return result, err
		}
		// Keep the poster reference and library with the retained play, so
		// history can show them after the live display is gone. A later
		// snapshot without them never erases known values.
		if session.Display != nil {
			posterItem, posterPath := session.Display.PosterItem, session.Display.PosterPath
			if !validPosterReference(c.Provider, posterItem, posterPath) {
				posterItem, posterPath = "", ""
			}
			library := session.Display.Library
			if len(library) > 1024 {
				library = ""
			}
			if _, err := tx.ExecContext(ctx, `UPDATE media_activity_history SET poster_item=CASE WHEN ?<>'' THEN ? ELSE poster_item END,poster_path=CASE WHEN ?<>'' THEN ? ELSE poster_path END,library_name=coalesce(nullif(?,''),library_name),source_resolution=coalesce(nullif(?,''),source_resolution),stream_resolution=coalesce(nullif(?,''),stream_resolution) WHERE id=?`, posterPath, posterItem, posterPath, posterPath, library, activityResolution(session.Display.SourceResolution), activityResolution(session.Display.StreamResolution), historyID); err != nil {
				return result, err
			}
		}
	}
	for id, old := range current {
		events := snapshot.Events
		if barriers {
			events = itemlessStretchEvents(events, id, old.ExternalUser, old.Item, old.LastSeen, snapshot.ObservedAt)
			if len(events) > 0 && events[len(events)-1].State != "stopped" {
				events = nil
			}
		}
		if err := endActivity(ctx, tx, c.Server, id, old, observed, "not_observed", events, snapshot.ObservedAt); err != nil {
			return result, err
		}
		result.Ended++
		stopped = append(stopped, playbackNotice{triggerPlaybackStop, old.History})
	}
	for _, n := range append(stopped, notices...) {
		if err := queuePlaybackNotice(ctx, tx, n); err != nil {
			return result, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE media_activity_state SET pending_token=NULL,pending_at=NULL,pending_until=NULL,observed_at=?,observed_config_revision=?,observed_mapping_revision=?,observed_source=?,last_result='fresh',revision=revision+1 WHERE server_id=?`, observed, c.ConfigRevision, c.MappingRevision, activityObservationSource(c.Source), c.Server); err != nil {
		return result, err
	}
	if err := tx.QueryRowContext(ctx, `SELECT revision FROM media_activity_state WHERE server_id=?`, c.Server).Scan(&result.Revision); err != nil {
		return result, err
	}
	details, _ := json.Marshal(struct {
		Server, Generation      int64
		Started, Updated, Ended int
	}{c.Server, c.Generation, result.Started, result.Updated, result.Ended})
	if c.MonitorRevision != 0 {
		if err := finishActivityMonitor(ctx, tx, c, "SUCCEEDED"); err != nil {
			return result, err
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO audit_events(actor_uuid,action,details,occurred_at) VALUES(?,'activity.snapshot',?,?)`, c.Actor, string(details), observed)
	return result, err
}
func (s *Store) applyActivitySnapshot(ctx context.Context, c activityReadClaim, snapshot activitySnapshot) (activityApplyResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var result activityApplyResult
	err := s.write(ctx, func(tx *sql.Tx) error {
		var err error
		result, err = commitActivitySnapshot(ctx, tx, c, snapshot)
		return err
	})
	if err != nil {
		return activityApplyResult{}, err
	}
	return result, nil
}
func (s *Store) failActivityRead(ctx context.Context, c activityReadClaim) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		if err := notificationAuthority(ctx, tx, c.Actor, c.Access); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `UPDATE media_activity_state SET pending_token=NULL,pending_at=NULL,pending_until=NULL,last_result='failed',revision=revision+1 WHERE server_id=? AND generation=? AND pending_token=?`, c.Server, c.Generation, c.Token)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count != 1 {
			return ErrConflict
		}
		return nil
	})
}

// Private interactive helper. Scheduled polling uses a separately scoped
// persisted system claim; user access tokens are never cached for workers.
func (a *App) captureProviderActivity(ctx context.Context, actor, access string, serverID int64) (activityApplyResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	c, err := a.store.beginActivityRead(ctx, actor, access, serverID)
	if err != nil {
		return activityApplyResult{}, err
	}
	server, err := a.loadServer(ctx, serverID)
	var snapshot activitySnapshot
	if err == nil && (server.ConfigRevision != c.ConfigRevision || !server.EffectiveActive) {
		err = ErrConflict
	}
	var provider *serverConnection
	if err == nil {
		provider, err = newServerConnection(ProviderConfig{server.Type, server.URL, server.apiKey}, a.ProviderHTTP)
		if err == nil {
			provider.locations = &a.locationCache
			snapshot, err = provider.readActivitySnapshot(ctx)
			if err == nil {
				a.enrichMediaBrowserLocations(ctx, &snapshot)
			}
		}
	}
	var result activityApplyResult
	if err == nil {
		result, err = a.saveActivity(ctx, c, snapshot)
		if err == nil {
			a.enforceTranscodePolicy(ctx, serverID, server.Type, provider, snapshot)
		}
	}
	if err != nil {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if recordErr := a.store.failActivityRead(cleanup, c); recordErr != nil && !errors.Is(recordErr, ErrConflict) && !errors.Is(recordErr, ErrForbidden) {
			return activityApplyResult{}, errors.Join(err, recordErr)
		}
		return activityApplyResult{}, err
	}
	return result, nil
}

func activityObservationSource(source string) string {
	if source == "ws" {
		return "ws"
	}
	return "http"
}
