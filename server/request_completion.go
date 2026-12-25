package main

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Check requests marks requests completed once a synced library holds what
// they asked for: a movie with the same TMDB ID, an album with the same
// MusicBrainz ID, or every requested season of a show with as many episodes as
// TMDB lists. It runs every few minutes and
// soon after a library or episode sync is saved. A 4K request completes only
// from a 4K copy. Completion only reads the
// catalogue; an Arr app having a file is not enough, because the
// member watches on a media server.

const (
	requestCheckEvery   = 5 * time.Minute
	requestCheckSpacing = 30 * time.Second // the soonest a sync can bring the next check forward
	requestCheckTimeout = time.Minute
	requestCheckShows   = 50 // shows asked about per check, so TMDB is never flooded
)

// completableStatuses are the requests a check may complete: sent, waiting to
// be sent, or failed (an administrator may have added the title by hand).
const completableStatuses = "('approved','processing','failed')"

// movieArrivedSQL and albumArrivedSQL are the requested titles, of a request
// media_requests, that an available library holds.
var (
	arrivedLibrarySQL = ` JOIN media_libraries l ON l.id=i.library_id JOIN media_servers s ON s.id=l.server_id JOIN provider_settings p ON p.provider_id=s.service_type
	 WHERE l.is_available=1 AND s.is_active=1 AND p.enabled=1 AND `
	movieArrivedSQL = `SELECT t.id FROM request_titles t JOIN media_items i ON i.item_type='movie' AND i.parent_id IS NULL AND i.tmdb_id=t.tmdb_id` +
		arrivedLibrarySQL + `t.media_type='movie' AND (media_requests.is_4k=0 OR ` + is4KSQL("i") + `)`
	albumArrivedSQL = `SELECT t.id FROM request_titles t JOIN media_items i ON i.parent_id IS NULL AND (i.musicbrainz_ref='release-group/'||t.album_id
	  OR i.musicbrainz_ref IN (SELECT 'release/'||e.release_id FROM album_editions e WHERE e.release_group_id=t.album_id))` +
		arrivedLibrarySQL + `t.media_type='album'`
)

// wakeRequestCheck asks for a check soon after a library sync is saved.
func (a *App) wakeRequestCheck() {
	select {
	case a.scheduler.requestCheckWake <- struct{}{}:
	default:
	}
}

// checkRequests completes every request whose title is now available and
// returns how many it completed.
func (a *App) checkRequests(ctx context.Context, now time.Time) (int, error) {
	// While Discover is off, nothing is completed or announced.
	if feature, err := readDiscoverSettings(ctx, a.store.reader); err != nil || !feature.Enabled {
		return 0, err
	}
	// Arr apps not answering doesn't stop completion from media
	// servers; the error is reported after it.
	removed, arrErr := a.checkArrArrivals(ctx, now)
	stamp := utcTimestamp(now)
	completed := 0
	err := a.store.write(ctx, func(tx *sql.Tx) error {
		var ids []int64
		for _, arrived := range []string{movieArrivedSQL, albumArrivedSQL} {
			rows, err := tx.QueryContext(ctx, `UPDATE media_requests SET status='completed',failure_code=NULL,completed_at=?,revision=revision+1,updated_at=?
			 WHERE status IN `+completableStatuses+` AND title_id IN (`+arrived+`) RETURNING id`, stamp, stamp)
			if err != nil {
				return err
			}
			for rows.Next() {
				var id int64
				if err := rows.Scan(&id); err != nil {
					rows.Close()
					return err
				}
				ids = append(ids, id)
			}
			if err := errors.Join(rows.Err(), rows.Close()); err != nil {
				return err
			}
		}
		fromArr, err := completeFromArr(ctx, tx, now)
		if err != nil {
			return err
		}
		ids = append(ids, fromArr...)
		for _, id := range ids {
			if err := requestCompleted(ctx, tx, id); err != nil {
				return err
			}
		}
		completed = len(ids)
		return nil
	})
	if err != nil {
		return 0, err
	}
	ready, err := a.completeShowRequests(ctx)
	if err != nil {
		return completed, errors.Join(err, arrErr)
	}
	if len(ready) == 0 {
		return completed, errors.Join(a.failRemovedTitles(ctx, removed, now), arrErr)
	}
	err = a.store.write(ctx, func(tx *sql.Tx) error {
		for _, id := range ready {
			result, err := tx.ExecContext(ctx, "UPDATE media_requests SET status='completed',failure_code=NULL,completed_at=?,revision=revision+1,updated_at=? WHERE id=? AND status IN "+completableStatuses, stamp, stamp, id)
			if err != nil {
				return err
			}
			n, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if n > 0 {
				if err := requestCompleted(ctx, tx, id); err != nil {
					return err
				}
				completed++
			}
		}
		return nil
	})
	if err == nil {
		err = a.failRemovedTitles(ctx, removed, now)
	}
	return completed, errors.Join(err, arrErr)
}

// requestCompleted closes a completed request's failure notice and tells the
// people who asked.
func requestCompleted(ctx context.Context, tx *sql.Tx, id int64) error {
	if err := resolveRequestNotices(ctx, tx, id, noticeRequestFailed); err != nil {
		return err
	}
	return notifyRequesters(ctx, tx, id, noticeRequestAvailable)
}

// showRequest is an open show request and the seasons it asks for.
type showRequest struct {
	ID      int64
	Seasons []int
	FourK   bool
}

// completeShowRequests returns the show requests whose seasons are all
// complete in the catalogue. TMDB is asked for episode counts only about
// shows that have at least one requested season in a library.
func (a *App) completeShowRequests(ctx context.Context) ([]int64, error) {
	rows, err := a.store.reader.QueryContext(ctx, `SELECT r.id,r.is_4k,t.tmdb_id,t.tvdb_id,coalesce((SELECT group_concat(season_number) FROM media_request_seasons s WHERE s.request_id=r.id),'')
	 FROM media_requests r JOIN request_titles t ON t.id=r.title_id WHERE r.media_type='tv' AND r.status IN `+completableStatuses+` ORDER BY r.id LIMIT 500`)
	if err != nil {
		return nil, err
	}
	type show struct {
		tvdb     *int64
		requests []showRequest
	}
	shows := map[int64]*show{}
	var order []int64
	for rows.Next() {
		var id, tmdb int64
		var tvdb sql.NullInt64
		var seasons string
		var fourK bool
		if err := rows.Scan(&id, &fourK, &tmdb, &tvdb, &seasons); err != nil {
			rows.Close()
			return nil, err
		}
		req := showRequest{ID: id, FourK: fourK}
		for part := range strings.SplitSeq(seasons, ",") {
			if n, err := strconv.Atoi(part); err == nil {
				req.Seasons = append(req.Seasons, n)
			}
		}
		if len(req.Seasons) == 0 {
			continue
		}
		s := shows[tmdb]
		if s == nil {
			s = &show{}
			if tvdb.Valid {
				s.tvdb = &tvdb.Int64
			}
			shows[tmdb] = s
			order = append(order, tmdb)
		}
		s.requests = append(s.requests, req)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	ready := []int64{}
	asked := 0
	for _, tmdb := range order {
		if ctx.Err() != nil {
			return ready, ctx.Err()
		}
		s := shows[tmdb]
		// have[false] counts every episode, have[true] only 4K ones.
		have := map[bool]map[int]int{}
		for _, r := range s.requests {
			if have[r.FourK] == nil {
				counts, err := a.catalogueSeasons(ctx, tmdb, s.tvdb, r.FourK)
				if err != nil {
					return nil, err
				}
				have[r.FourK] = counts
			}
		}
		started := slices.ContainsFunc(s.requests, func(r showRequest) bool {
			return slices.ContainsFunc(r.Seasons, func(n int) bool { return have[r.FourK][n] > 0 })
		})
		if !started || asked == requestCheckShows {
			continue
		}
		asked++
		details, _, err := a.titleDetails(ctx, "tv", tmdb, s.tvdb)
		if err != nil {
			continue // TMDB is unavailable or no longer lists it; the next check tries again
		}
		seasons := map[int]discoverSeason{}
		for _, season := range details.Seasons {
			seasons[season.Number] = season
		}
		for _, r := range s.requests {
			complete := func(n int) bool { season, ok := seasons[n]; return ok && seasonAvailable(have[r.FourK], season) }
			if !slices.ContainsFunc(r.Seasons, func(n int) bool { return !complete(n) }) {
				ready = append(ready, r.ID)
			}
		}
	}
	return ready, nil
}

// runRequestCheck runs a check and logs what it completed.
func (a *App) runRequestCheck(ctx context.Context) error {
	checkCtx, cancel := context.WithTimeout(ctx, requestCheckTimeout)
	defer cancel()
	n, err := a.checkRequests(checkCtx, time.Now())
	if n > 0 && a.logger != nil {
		a.logger.Info("Requests completed", "count", n)
	}
	if ctx.Err() != nil {
		return nil
	}
	return err
}
