package main

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"app/server/arrapps/arrapp"
)

// The Arr apps say when a request's files are there. Where no media
// server has a library of that type, that marks the request ready; where one
// has, the media server decides and administrators see both.

const (
	requestArrivalReads  = 50
	requestArrivalBudget = 30 * time.Second
	// albumMatchWait is how long a downloaded album may take to be recognised
	// on a media server.
	albumMatchWait = 24 * time.Hour
)

// arrivalCursor walks through sent requests a batch at a time, so every
// request is looked at even when there are more than one batch.
var arrivalCursor atomic.Int64

type arrivalCheck struct {
	RequestID, RemoteID int64
	Kind, URL, Key      string
	Seasons             []int
	Want                arrapp.Request
	Ready               bool
	Known               bool
	// NewID is the ID a title that was removed and added again has now.
	NewID int64
}

// checkArrArrivals asks the Arr apps whether the files of sent requests
// are there and records the answer. It returns the requests whose titles the
// app doesn't have any more. A title it can't read is left as it was.
// The questions get at most half of the check's time, and an app that
// doesn't answer isn't asked again in the same check, so a silent one
// can't hold up completion from media servers.
func (a *App) checkArrArrivals(ctx context.Context, now time.Time) ([]arrivalCheck, error) {
	budget := requestArrivalBudget
	if deadline, ok := ctx.Deadline(); ok {
		budget = min(budget, time.Until(deadline)/2)
	}
	askCtx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	checks, err := loadArrivalChecks(askCtx, a.store.reader, arrivalCursor.Load())
	if err != nil {
		return nil, err
	}
	if len(checks) < requestArrivalReads {
		arrivalCursor.Store(0)
	} else {
		arrivalCursor.Store(checks[len(checks)-1].RequestID)
	}
	silent := map[string]bool{}
	known := 0
	var removed []arrivalCheck
	for i := range checks {
		c := &checks[i]
		if silent[c.URL] || askCtx.Err() != nil {
			continue
		}
		client, err := newArrRequests(c.Kind, c.URL, c.Key, a.ProviderHTTP)
		if err != nil {
			continue
		}
		ready, err := client.HasFiles(askCtx, c.RemoteID, c.Seasons)
		switch {
		case arrapp.Gone(err):
			// The ID is gone. Looking the title up tells whether it was added
			// again, and an address without the app on it answers neither.
			title, err := client.Find(askCtx, c.Want)
			if err != nil {
				silent[c.URL] = errors.Is(err, arrapp.ErrUnreachable)
				continue
			}
			c.Known = true // not ready
			known++
			if c.NewID = title.ID(); title == nil {
				removed = append(removed, *c)
			}
		case err == nil:
			c.Ready, c.Known = ready, true
			known++
		case errors.Is(err, arrapp.ErrUnreachable):
			silent[c.URL] = true
		}
	}
	if known == 0 {
		return nil, nil
	}
	stamp := utcTimestamp(now)
	return removed, a.store.write(ctx, func(tx *sql.Tx) error {
		for _, c := range checks {
			if !c.Known {
				continue
			}
			if c.NewID > 0 {
				if err := followNewTitle(ctx, tx, c, now); err != nil {
					return err
				}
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
	 coalesce(t.tmdb_id,0),coalesce(t.tvdb_id,0),coalesce(t.album_id,''),
	 coalesce((SELECT group_concat(season_number) FROM media_request_seasons m WHERE m.request_id=r.id),'')
	 FROM request_handoffs h JOIN media_requests r ON r.id=h.request_id JOIN request_titles t ON t.id=r.title_id JOIN arr_apps s ON s.id=h.app_id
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
		if err := rows.Scan(&c.RequestID, &c.RemoteID, &c.Kind, &c.URL, &c.Key, &c.Want.TMDBID, &c.Want.TVDBID, &c.Want.AlbumID, &seasons); err != nil {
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

// libraryHoldsSQL is true while an available library on an active, enabled
// media server holds items of the given types.
const libraryHoldsSQL = `EXISTS(SELECT 1 FROM media_items i JOIN media_libraries l ON l.id=i.library_id JOIN media_servers s ON s.id=l.server_id
 JOIN provider_settings p ON p.provider_id=s.service_type WHERE i.item_type IN (%s) AND l.is_available=1 AND s.is_active=1 AND p.enabled=1)`

// completeFromArr completes requests an Arr app has the files for, for media
// types no media server has a library of. A media server recognises an album
// only by its MusicBrainz ID, which its files may lack, so an album is also
// ready a day after Lidarr had it.
func completeFromArr(ctx context.Context, tx *sql.Tx, now time.Time) ([]int64, error) {
	var ids []int64
	stamp := utcTimestamp(now)
	for kind, items := range map[string]string{"movie": "'movie'", "tv": "'show','series'", "album": "'album'"} {
		rows, err := tx.QueryContext(ctx, `UPDATE media_requests SET status='completed',failure_code=NULL,completed_at=?,revision=revision+1,updated_at=?
		 WHERE media_type=? AND status IN `+completableStatuses+` AND id IN (SELECT request_id FROM request_handoffs WHERE arr_ready_at IS NOT NULL)
		 AND (NOT `+strings.Replace(libraryHoldsSQL, "%s", items, 1)+` OR media_type='album' AND id IN (SELECT request_id FROM request_handoffs WHERE arr_ready_at<?)) RETURNING id`,
			stamp, stamp, kind, utcTimestamp(now.Add(-albumMatchWait)))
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
