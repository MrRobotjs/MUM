package main

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Radarr and Sonarr say when a request's files are there. Where no media
// server has a library of that type, that marks the request ready; where one
// has, the media server decides and administrators see both.

const (
	requestArrivalReads  = 50
	requestArrivalBudget = 30 * time.Second
)

// arrivalCursor walks through sent requests a batch at a time, so every
// request is looked at even when there are more than one batch.
var arrivalCursor atomic.Int64

type arrivalCheck struct {
	RequestID, RemoteID int64
	Kind, URL, Key      string
	Seasons             []int
	Ready               bool
	Known               bool
}

// checkArrArrivals asks Radarr and Sonarr whether the files of sent requests
// are there and records the answer. A title it can't read is left as it was.
// The questions get at most half of the check's time, and a server that
// doesn't answer isn't asked again in the same check, so a silent Radarr
// can't hold up completion from media servers.
func (a *App) checkArrArrivals(ctx context.Context, now time.Time) error {
	budget := requestArrivalBudget
	if deadline, ok := ctx.Deadline(); ok {
		budget = min(budget, time.Until(deadline)/2)
	}
	askCtx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	checks, err := loadArrivalChecks(askCtx, a.store.reader, arrivalCursor.Load())
	if err != nil {
		return err
	}
	if len(checks) < requestArrivalReads {
		arrivalCursor.Store(0)
	} else {
		arrivalCursor.Store(checks[len(checks)-1].RequestID)
	}
	silent := map[string]bool{}
	known := 0
	for i := range checks {
		c := &checks[i]
		if silent[c.URL] || askCtx.Err() != nil {
			continue
		}
		client, err := newArrClient(c.Kind, c.URL, c.Key, a.ProviderHTTP)
		if err != nil {
			continue
		}
		ready, err := arrHasFiles(askCtx, client, c)
		switch {
		case err == nil:
			c.Ready, c.Known = ready, true
			known++
		case errors.Is(err, errArrUnreachable):
			silent[c.URL] = true
		}
	}
	if known == 0 {
		return nil
	}
	stamp := utcTimestamp(now)
	return a.store.write(ctx, func(tx *sql.Tx) error {
		for _, c := range checks {
			if !c.Known {
				continue
			}
			query := "UPDATE request_handoffs SET arr_ready_at=NULL WHERE request_id=?"
			args := []any{c.RequestID}
			if c.Ready {
				query, args = "UPDATE request_handoffs SET arr_ready_at=coalesce(arr_ready_at,?) WHERE request_id=?", []any{stamp, c.RequestID}
			}
			if _, err := tx.ExecContext(ctx, query, args...); err != nil {
				return err
			}
		}
		return nil
	})
}

func loadArrivalChecks(ctx context.Context, q *sql.DB, after int64) ([]arrivalCheck, error) {
	rows, err := q.QueryContext(ctx, `SELECT h.request_id,h.remote_id,s.kind,s.url,s.api_key,
	 coalesce((SELECT group_concat(season_number) FROM media_request_seasons m WHERE m.request_id=r.id),'')
	 FROM request_handoffs h JOIN media_requests r ON r.id=h.request_id JOIN arr_servers s ON s.id=h.server_id
	 WHERE h.stage='done' AND r.status='processing' AND h.remote_id IS NOT NULL AND s.enabled=1 AND h.request_id>?
	 ORDER BY h.request_id LIMIT ?`, after, requestArrivalReads)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []arrivalCheck{}
	for rows.Next() {
		var c arrivalCheck
		var seasons string
		if err := rows.Scan(&c.RequestID, &c.RemoteID, &c.Kind, &c.URL, &c.Key, &seasons); err != nil {
			return nil, err
		}
		for part := range strings.SplitSeq(seasons, ",") {
			if n, err := strconv.Atoi(part); err == nil {
				c.Seasons = append(c.Seasons, n)
			}
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// arrHasFiles reports whether the title's files are there: a movie's file,
// or every aired episode of each requested season. It returns an error when
// the answer couldn't be read; a title removed there counts as not there.
func arrHasFiles(ctx context.Context, client *arrClient, c *arrivalCheck) (bool, error) {
	remote := strconv.FormatInt(c.RemoteID, 10)
	if c.Kind == "radarr" {
		var movie struct {
			HasFile bool `json:"hasFile"`
		}
		if err := client.get(ctx, "/api/v3/movie/"+remote, &movie); err != nil {
			return false, notGone(err)
		}
		return movie.HasFile, nil
	}
	var series struct {
		Seasons []arrSeasonStats `json:"seasons"`
	}
	if err := client.get(ctx, "/api/v3/series/"+remote, &series); err != nil {
		return false, notGone(err)
	}
	if len(c.Seasons) == 0 {
		return false, nil
	}
	for _, want := range c.Seasons {
		i := slices.IndexFunc(series.Seasons, func(s arrSeasonStats) bool { return s.Number == want })
		if i < 0 {
			return false, nil
		}
		if s := series.Seasons[i].Statistics; s.Episodes == 0 || s.Files < s.Episodes {
			return false, nil
		}
	}
	return true, nil
}

// notGone keeps a failed read's error unless the title was removed, which is
// a known answer.
func notGone(err error) error {
	if gone(err) {
		return nil
	}
	return err
}

// libraryHoldsSQL is true while an available library on an active, enabled
// media server holds items of the given types.
const libraryHoldsSQL = `EXISTS(SELECT 1 FROM media_items i JOIN media_libraries l ON l.id=i.library_id JOIN media_servers s ON s.id=l.server_id
 JOIN provider_settings p ON p.provider_id=s.service_type WHERE i.item_type IN (%s) AND l.is_available=1 AND s.is_active=1 AND p.enabled=1)`

// completeFromArr completes requests Radarr or Sonarr has the files for,
// for media types no media server has a library of.
func completeFromArr(ctx context.Context, tx *sql.Tx, stamp string) ([]int64, error) {
	var ids []int64
	for kind, items := range map[string]string{"movie": "'movie'", "tv": "'show','series'"} {
		rows, err := tx.QueryContext(ctx, `UPDATE media_requests SET status='completed',failure_code=NULL,completed_at=?,revision=revision+1,updated_at=?
		 WHERE media_type=? AND status IN `+completableStatuses+` AND id IN (SELECT request_id FROM request_handoffs WHERE arr_ready_at IS NOT NULL)
		 AND NOT `+strings.Replace(libraryHoldsSQL, "%s", items, 1)+` RETURNING id`, stamp, stamp, kind)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return nil, err
			}
			ids = append(ids, id)
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return nil, err
		}
	}
	return ids, nil
}
