package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"
)

type integrationHealthResult struct {
	revision int64
	online   bool
	checked  time.Time
}

type integrationHealthCache struct {
	run     sync.Mutex
	mu      sync.Mutex
	results map[int64]integrationHealthResult
}

type integrationHealthTarget struct {
	id, revision         int64
	kind, name, url, key string
	enabled              bool
}

type integrationHealthView struct {
	ID        int64                   `json:"id"`
	Kind      string                  `json:"kind"`
	Name      string                  `json:"name"`
	Status    string                  `json:"status"`
	CheckedAt *string                 `json:"checked_at"`
	Hours     []integrationUptimeHour `json:"hours"`
}

type integrationUptimeHour struct {
	Hour   string `json:"hour"`
	Checks int64  `json:"checks"`
	Up     int64  `json:"up"`
}

func readIntegrationTargets(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}) ([]integrationHealthTarget, error) {
	rows, err := q.QueryContext(ctx, "SELECT id,revision,kind,name,url,api_key,enabled FROM arr_servers ORDER BY kind,name COLLATE NOCASE,id LIMIT 1001")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var targets []integrationHealthTarget
	for rows.Next() {
		var target integrationHealthTarget
		if err := rows.Scan(&target.id, &target.revision, &target.kind, &target.name, &target.url, &target.key, &target.enabled); err != nil {
			return nil, err
		}
		targets = append(targets, target)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(targets) > 1000 {
		return nil, errors.New("too many integrations")
	}
	return targets, nil
}

// sweepIntegrationHealth reads provider status without holding a database
// transaction. A revision fence prevents results applying to changed servers.
func (a *App) sweepIntegrationHealth(ctx context.Context, force bool) error {
	locked := a.arrHealth.run.TryLock()
	if !locked {
		if !force {
			return ErrConflict
		}
		timer := time.NewTicker(100 * time.Millisecond)
		defer timer.Stop()
		for !locked {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-timer.C:
				locked = a.arrHealth.run.TryLock()
			}
		}
	}
	defer a.arrHealth.run.Unlock()
	targets, err := readIntegrationTargets(ctx, a.store.reader)
	if err != nil {
		return err
	}
	now := time.Now()
	a.arrHealth.mu.Lock()
	if a.arrHealth.results == nil {
		a.arrHealth.results = map[int64]integrationHealthResult{}
	}
	known := map[int64]bool{}
	var due []integrationHealthTarget
	for _, target := range targets {
		known[target.id] = true
		old, exists := a.arrHealth.results[target.id]
		if target.enabled && (force || !exists || old.revision != target.revision || now.Sub(old.checked) >= serverHealthInterval) {
			due = append(due, target)
		}
	}
	if !force && len(due) > 16 {
		due = due[:16]
	}
	for id := range a.arrHealth.results {
		if !known[id] {
			delete(a.arrHealth.results, id)
		}
	}
	a.arrHealth.mu.Unlock()
	jobs := make(chan int)
	results := make([]integrationHealthResult, len(due))
	var workers sync.WaitGroup
	for range min(serverHealthParallel, len(due)) {
		workers.Go(func() {
			for index := range jobs {
				target := due[index]
				client, err := newArrClient(target.kind, target.url, target.key, a.ProviderHTTP)
				probe, cancel := context.WithTimeout(ctx, 5*time.Second)
				var status struct {
					AppName string `json:"appName"`
					Version string `json:"version"`
				}
				if err == nil {
					err = client.get(probe, "/api/v3/system/status", &status)
				}
				cancel()
				if ctx.Err() != nil {
					continue
				}
				online := err == nil && strings.EqualFold(status.AppName, arrAppName[target.kind]) && status.Version != "" && len(status.Version) <= 64
				results[index] = integrationHealthResult{revision: target.revision, online: online, checked: time.Now()}
			}
		})
	}
	for index := range due {
		select {
		case jobs <- index:
		case <-ctx.Done():
			close(jobs)
			workers.Wait()
			return ctx.Err()
		}
	}
	close(jobs)
	workers.Wait()
	if ctx.Err() != nil || len(results) == 0 {
		return ctx.Err()
	}
	err = a.store.write(ctx, func(tx *sql.Tx) error {
		for index, result := range results {
			recorded, err := tx.ExecContext(ctx, `INSERT INTO arr_uptime_hours(server_id,hour,checks,up)
			 SELECT id,?,1,? FROM arr_servers WHERE id=? AND revision=? AND enabled=1
			 ON CONFLICT(server_id,hour) DO UPDATE SET checks=checks+1,up=up+excluded.up`,
				uptimeHourKey(result.checked), result.online, due[index].id, result.revision)
			if err != nil {
				return err
			}
			count, err := recorded.RowsAffected()
			if err != nil {
				return err
			}
			if count == 0 {
				results[index] = integrationHealthResult{}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	a.arrHealth.mu.Lock()
	for index, result := range results {
		if !result.checked.IsZero() {
			a.arrHealth.results[due[index].id] = result
		}
	}
	a.arrHealth.mu.Unlock()
	a.announceServerHealth(true)
	return nil
}

func readIntegrationUptime(ctx context.Context, tx *sql.Tx, now time.Time) (map[int64][]integrationUptimeHour, error) {
	rows, err := tx.QueryContext(ctx, `SELECT server_id,hour,checks,up FROM arr_uptime_hours
	 WHERE hour BETWEEN ? AND ? ORDER BY server_id,hour`, uptimeHourKey(now.Add(-(uptimeSummaryHours-1)*time.Hour)), uptimeHourKey(now))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	hours := make(map[int64][]integrationUptimeHour)
	for rows.Next() {
		var id int64
		var hour integrationUptimeHour
		if err := rows.Scan(&id, &hour.Hour, &hour.Checks, &hour.Up); err != nil {
			return nil, err
		}
		hours[id] = append(hours[id], hour)
	}
	return hours, rows.Err()
}

func (a *App) integrationHealthViews(targets []integrationHealthTarget, hours map[int64][]integrationUptimeHour) []integrationHealthView {
	views := make([]integrationHealthView, 0, len(targets))
	a.arrHealth.mu.Lock()
	defer a.arrHealth.mu.Unlock()
	for _, target := range targets {
		view := integrationHealthView{ID: target.id, Kind: target.kind, Name: target.name, Status: "unchecked"}
		view.Hours = hours[target.id]
		if view.Hours == nil {
			view.Hours = []integrationUptimeHour{}
		}
		result, ok := a.arrHealth.results[target.id]
		if !target.enabled {
			view.Status = "disabled"
		} else if ok && result.revision == target.revision && time.Since(result.checked) <= 3*serverHealthInterval {
			view.Status = "offline"
			if result.online {
				view.Status = "online"
			}
			checked := utcTimestamp(result.checked)
			view.CheckedAt = &checked
		}
		views = append(views, view)
	}
	return views
}

func (a *App) readIntegrationHealth(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "administrator")
	if !ok {
		return
	}
	tx, err := a.beginAdminRoleRead(r.Context(), actor.UUID, bearer(r))
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	targets, err := readIntegrationTargets(r.Context(), tx)
	if err != nil {
		domainError(w, err)
		return
	}
	hours, err := readIntegrationUptime(r.Context(), tx, time.Now())
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"integrations": a.integrationHealthViews(targets, hours)})
}

func (a *App) refreshIntegrationHealth(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "administrator")
	if !ok {
		return
	}
	var input struct{}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	ctx, done, ok := a.startReviewOperation(w, r)
	if !ok {
		return
	}
	defer done()
	if err := a.arrAuthority(ctx, actor, bearer(r)); err != nil {
		domainError(w, err)
		return
	}
	if err := a.sweepIntegrationHealth(ctx, true); err != nil {
		domainError(w, err)
		return
	}
	a.readIntegrationHealth(w, r)
}
