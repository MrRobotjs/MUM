package main

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"time"
)

// Server health in the background: the dashboard's
// Server Health card stays current without pressing Refresh. MUM checks each
// active server about once a minute, with the same test as the Refresh
// button, a few servers at a time and never holding the database writer
// during a request. A successful activity read of Plex, Jellyfin or Emby also
// marks the server online between checks, but the timed check still runs once
// a minute so the Uptime page has response times. Status changes are
// announced to administrators on the realtime channel; the dashboard then
// reads the stored status again.

const serverHealthChannel = "system.server_health"

var (
	// serverHealthInterval is how old a server's last check may get.
	serverHealthInterval = 60 * time.Second
	// serverHealthTick is how often the monitor looks for servers due a check.
	serverHealthTick = 15 * time.Second
)

const (
	serverHealthParallel = 4
	serverHealthTimeout  = 15 * time.Second
)

// runServerHealth checks servers until ctx ends, then waits for any check in
// progress before returning.
func (a *App) runServerHealth(ctx context.Context) {
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	// Old uptime history and notifications are pruned hourly, the first time a minute after start.
	lastPrune := time.Now().Add(-uptimePruneInterval + time.Minute)
	for {
		select {
		case <-ctx.Done():
			return
		case id := <-a.healthNow:
			// A live connection connected or dropped: check that server now
			// rather than at its next regular check.
			if written, changed, err := a.checkServerHealth(ctx, id); err != nil && ctx.Err() == nil {
				a.logger.Warn("Server health check failed", "server_id", id, "code", consoleErrorCode(err))
			} else if written {
				a.announceServerHealth(changed)
			}
			continue
		case <-timer.C:
		}
		if _, err := a.sweepServerHealth(ctx); err != nil && ctx.Err() == nil {
			a.logger.Warn("Server health check failed", "code", consoleErrorCode(err))
		}
		if err := a.sweepIntegrationHealth(ctx, false); err != nil && !errors.Is(err, ErrConflict) && ctx.Err() == nil {
			a.logger.Warn("Integration health check failed", "code", consoleErrorCode(err))
		}
		if now := time.Now(); now.Sub(lastPrune) >= uptimePruneInterval {
			lastPrune = now
			if err := a.pruneUptime(ctx, now); err != nil && ctx.Err() == nil {
				a.logger.Warn("Uptime history cleanup failed", "code", consoleErrorCode(err))
			}
			if err := a.pruneNotifications(ctx); err != nil && ctx.Err() == nil {
				a.logger.Warn("Notification cleanup failed", "code", consoleErrorCode(err))
			}
		}
		timer.Reset(serverHealthTick)
	}
}

// sweepServerHealth checks every active server whose last timed check is
// older than the interval and says how many it recorded.
func (a *App) sweepServerHealth(ctx context.Context) (int, error) {
	cutoff := utcTimestamp(time.Now().Add(-serverHealthInterval + 5*time.Second))
	rows, err := a.store.reader.QueryContext(ctx, `SELECT s.id FROM media_servers s JOIN provider_settings p ON p.provider_id=s.service_type
	 WHERE s.is_active=1 AND p.enabled=1 AND NOT EXISTS(SELECT 1 FROM server_checks c WHERE c.server_id=s.id AND c.source='check' AND c.checked_at>=?)
	 ORDER BY s.id LIMIT 1000`, cutoff)
	if err != nil {
		return 0, err
	}
	var due []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		due = append(due, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	var mu sync.Mutex
	recorded, changed := 0, false
	var firstErr error
	slots := make(chan struct{}, serverHealthParallel)
	var wg sync.WaitGroup
	for _, id := range due {
		if ctx.Err() != nil {
			break
		}
		slots <- struct{}{}
		wg.Add(1)
		go func(id int64) {
			defer func() { <-slots; wg.Done() }()
			written, statusChanged, err := a.checkServerHealth(ctx, id)
			mu.Lock()
			defer mu.Unlock()
			if written {
				recorded++
			}
			changed = changed || statusChanged
			if err != nil && firstErr == nil {
				firstErr = err
			}
		}(id)
	}
	wg.Wait()
	if recorded > 0 {
		a.announceServerHealth(changed)
	}
	return recorded, firstErr
}

// checkServerHealth tests one server and records the outcome, unless the
// server was changed or turned off meanwhile.
func (a *App) checkServerHealth(ctx context.Context, id int64) (written, changed bool, err error) {
	s, err := a.loadServer(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return false, false, nil
	}
	if err != nil || !s.EffectiveActive {
		return false, false, err
	}
	connection, err := newServerConnection(ProviderConfig{s.Type, s.URL, s.apiKey}, a.ProviderHTTP)
	if err != nil {
		return false, false, nil
	}
	probe, cancel := context.WithTimeout(ctx, serverHealthTimeout)
	started := time.Now()
	var info ProviderInfo
	var probeErr error
	if checker, ok := connection.module().(healthChecker); ok {
		info, probeErr = checker.Health(probe)
	} else {
		info, probeErr = connection.Test(probe)
	}
	responseMS := time.Since(started).Milliseconds()
	cancel()
	if ctx.Err() != nil {
		return false, false, nil // shutting down: no verdict
	}
	online := probeErr == nil
	err = a.store.write(ctx, func(tx *sql.Tx) error {
		var previous sql.NullBool
		if err := tx.QueryRowContext(ctx, "SELECT last_status FROM media_servers WHERE id=? AND revision=? AND is_active=1", s.ID, s.Revision).Scan(&previous); errors.Is(err, sql.ErrNoRows) {
			return nil
		} else if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE media_servers SET server_name=CASE WHEN ? THEN ? ELSE server_name END,last_version=CASE WHEN ? THEN ? ELSE last_version END,last_status=?,last_status_check=? WHERE id=? AND revision=?`,
			online, info.Name, online, info.Version, online, utcTimestamp(time.Now()), s.ID, s.Revision); err != nil {
			return err
		}
		if err := recordServerCheck(ctx, tx, s.ID, time.Now(), online, &responseMS, checkSourceProbe); err != nil {
			return err
		}
		written = true
		changed = !previous.Valid || previous.Bool != online
		if previous.Valid && previous.Bool != online {
			return queueServerNotice(ctx, tx, s.ID, online)
		}
		return nil
	})
	return written, changed, err
}

// markServerReachable records a successful activity read as a passed health
// check; it says whether the server was not already online. Reads can come
// every few seconds, so an online server's check time is only saved again
// once it is 30 seconds old.
func (a *App) markServerReachable(ctx context.Context, id int64) (bool, error) {
	changed := false
	now := time.Now()
	err := a.store.write(ctx, func(tx *sql.Tx) error {
		var previous sql.NullBool
		var checked sql.NullString
		if err := tx.QueryRowContext(ctx, "SELECT last_status,last_status_check FROM media_servers WHERE id=? AND is_active=1", id).Scan(&previous, &checked); errors.Is(err, sql.ErrNoRows) {
			return nil
		} else if err != nil {
			return err
		}
		if previous.Valid && previous.Bool && checked.Valid && checked.String >= utcTimestamp(now.Add(-30*time.Second)) {
			return nil
		}
		if _, err := tx.ExecContext(ctx, "UPDATE media_servers SET last_status=1,last_status_check=? WHERE id=? AND is_active=1", utcTimestamp(now), id); err != nil {
			return err
		}
		if err := recordActivityCheck(ctx, tx, id, now); err != nil {
			return err
		}
		changed = !previous.Valid || !previous.Bool
		if previous.Valid && !previous.Bool {
			return queueServerNotice(ctx, tx, id, true)
		}
		return nil
	})
	if err == nil && changed {
		a.announceServerHealth(true)
	}
	return changed, err
}

// announceServerHealth tells administrators' dashboards to read the stored
// status again. The event carries no server details: each dashboard reads
// them with its own authority.
// requestHealthCheck asks for a server to be checked straight away. A full
// queue is fine: the regular check still runs within a minute.
func (a *App) requestHealthCheck(id int64) {
	if a.healthNow == nil {
		return
	}
	select {
	case a.healthNow <- id:
	default:
	}
}

func (a *App) announceServerHealth(changed bool) {
	if a.hub != nil {
		a.hub.publish(serverHealthChannel, "ServerHealth", map[string]any{"changed": changed})
	}
}
