package main

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"app/server/arrapps/arrapp"
)

// Download progress for sent requests. About once a minute the requests
// worker reads the download queue of each Arr app that has
// sent requests, once per app, and records per request how much is left,
// what state the downloads are in and when they should finish. An app that
// can't be read keeps what it last said; progress older than a few minutes
// isn't shown.

const (
	requestDownloadsEvery  = time.Minute
	requestDownloadsFresh  = 5 * time.Minute
	requestDownloadsBudget = 30 * time.Second
	requestDownloadsLimit  = 1000
)

type downloadTarget struct {
	RequestID, RemoteID int64
	Seasons             []int
}

type downloadServer struct {
	ID             int64
	Kind, URL, Key string
	Targets        []downloadTarget
}

type requestDownloadRow struct {
	RequestID      int64
	Size, SizeLeft int64
	Downloads      int
	State          string
	ETA            *string
}

// requestDownloadView is a request's download as the requester and
// administrators see it: no release names or download IDs.
type requestDownloadView struct {
	Percent   int     `json:"percent"`
	State     string  `json:"state"`
	ETA       *string `json:"eta"`
	Downloads int     `json:"downloads"`
}

// downloadStates in the order one request's downloads are summed up: any one
// downloading makes the request downloading, and so on.
var downloadStates = []string{"downloading", "importing", "import_failed", "stalled", "queued"}

func downloadState(rec arrapp.QueueRecord) string {
	status, state := strings.ToLower(rec.Status), strings.ToLower(rec.TrackedDownloadState)
	tracked := strings.ToLower(rec.TrackedDownloadStatus)
	switch {
	case state == "importblocked" || state == "importfailed" || state == "importpending" && (tracked == "warning" || tracked == "error"):
		return "import_failed"
	case status == "completed" || state == "importpending" || state == "importing" || state == "imported":
		return "importing"
	case status == "stalled" || strings.Contains(strings.ToLower(rec.ErrorMessage), "stalled"):
		return "stalled"
	case status == "downloading":
		return "downloading"
	}
	return "queued"
}

// summarizeDownloads matches an app's queue to its sent requests: Radarr
// by movie, Sonarr by series and requested season, Lidarr by album. Each
// download counts once, however many episodes it holds.
func summarizeDownloads(kind string, targets []downloadTarget, records []arrapp.QueueRecord) []requestDownloadRow {
	rows := []requestDownloadRow{}
	for _, t := range targets {
		row := requestDownloadRow{RequestID: t.RequestID}
		seen := map[string]bool{}
		state := len(downloadStates)
		var eta time.Time
		for _, rec := range records {
			match := kind == "radarr" && rec.MovieID == t.RemoteID ||
				kind == "sonarr" && rec.SeriesID == t.RemoteID && rec.SeasonNumber != nil && slices.Contains(t.Seasons, *rec.SeasonNumber) ||
				kind == "lidarr" && rec.AlbumID == t.RemoteID
			if !match {
				continue
			}
			key := stuckKey(rec)
			if seen[key] {
				continue
			}
			seen[key] = true
			size := int64(max(rec.Size, 0))
			row.Size += size
			row.SizeLeft += min(int64(max(rec.SizeLeft, 0)), size)
			row.Downloads++
			state = min(state, slices.Index(downloadStates, downloadState(rec)))
			if done, ok := arrapp.Date(rec.EstimatedCompletion); ok && done.After(eta) {
				eta = done
			}
		}
		if row.Downloads == 0 {
			continue
		}
		row.State = downloadStates[state]
		if !eta.IsZero() {
			value := eta.UTC().Format(time.RFC3339)
			row.ETA = &value
		}
		rows = append(rows, row)
	}
	return rows
}

func loadDownloadServers(ctx context.Context, q *sql.DB) ([]downloadServer, error) {
	rows, err := q.QueryContext(ctx, `SELECT h.request_id,h.remote_id,s.id,s.kind,s.url,s.api_key,
	 coalesce((SELECT group_concat(season_number) FROM media_request_seasons m WHERE m.request_id=r.id),'')
	 FROM request_handoffs h JOIN media_requests r ON r.id=h.request_id JOIN arr_apps s ON s.id=h.app_id
	 WHERE h.stage='done' AND r.status='processing' AND h.remote_id IS NOT NULL AND s.enabled=1
	 ORDER BY s.id,h.request_id LIMIT ?`, requestDownloadsLimit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	servers := []downloadServer{}
	for rows.Next() {
		var t downloadTarget
		var s downloadServer
		var seasons string
		if err := rows.Scan(&t.RequestID, &t.RemoteID, &s.ID, &s.Kind, &s.URL, &s.Key, &seasons); err != nil {
			return nil, err
		}
		for part := range strings.SplitSeq(seasons, ",") {
			if n, err := strconv.Atoi(part); err == nil {
				t.Seasons = append(t.Seasons, n)
			}
		}
		if n := len(servers); n == 0 || servers[n-1].ID != s.ID {
			servers = append(servers, s)
		}
		last := &servers[len(servers)-1]
		last.Targets = append(last.Targets, t)
	}
	return servers, rows.Err()
}

// refreshRequestDownloads reads the queues and records each sent request's
// download. Requests no longer sent lose theirs.
func (a *App) refreshRequestDownloads(ctx context.Context, now time.Time) error {
	askCtx, cancel := context.WithTimeout(ctx, requestDownloadsBudget)
	defer cancel()
	servers, err := loadDownloadServers(askCtx, a.store.reader)
	if err != nil {
		return err
	}
	type result struct {
		server   downloadServer
		complete bool
		rows     []requestDownloadRow
	}
	results := []result{}
	for _, s := range servers {
		if askCtx.Err() != nil {
			break
		}
		client, err := newArrClient(s.Kind, s.URL, s.Key, a.ProviderHTTP)
		if err != nil {
			continue
		}
		records, more, err := client.Queue(askCtx)
		if err != nil {
			continue // keeps what the app last said
		}
		results = append(results, result{server: s, complete: !more, rows: summarizeDownloads(s.Kind, s.Targets, records)})
	}
	stamp := utcTimestamp(now)
	return a.store.write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM request_downloads WHERE request_id NOT IN
		 (SELECT r.id FROM media_requests r JOIN request_handoffs h ON h.request_id=r.id WHERE r.status='processing' AND h.stage='done')`); err != nil {
			return err
		}
		for _, res := range results {
			// A queue read in full says what isn't downloading too.
			if res.complete {
				for _, t := range res.server.Targets {
					if _, err := tx.ExecContext(ctx, "DELETE FROM request_downloads WHERE request_id=?", t.RequestID); err != nil {
						return err
					}
				}
			}
			for _, row := range res.rows {
				if _, err := tx.ExecContext(ctx, `INSERT INTO request_downloads(request_id,size,size_left,downloads,state,eta,seen_at)
				 SELECT ?,?,?,?,?,?,? WHERE EXISTS(SELECT 1 FROM media_requests WHERE id=? AND status='processing')
				 ON CONFLICT(request_id) DO UPDATE SET size=excluded.size,size_left=excluded.size_left,downloads=excluded.downloads,
				 state=excluded.state,eta=excluded.eta,seen_at=excluded.seen_at`,
					row.RequestID, row.Size, row.SizeLeft, row.Downloads, row.State, row.ETA, stamp, row.RequestID); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// runRequestDownloads refreshes download progress and reports only errors
// worth keeping; stopping isn't one.
func (a *App) runRequestDownloads(ctx context.Context) error {
	err := a.refreshRequestDownloads(ctx, time.Now())
	if ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) {
		return nil
	}
	return err
}

// downloadView turns a stored row into what a request shows.
// downloadStageSQL is how far the Arr app is with the sent request r:
// "downloading" while it has a download for it, "downloaded" when it has the
// files and no library does yet, and empty otherwise. It takes
// downloadStageSince.
const downloadStageSQL = `CASE WHEN r.status<>'processing' THEN ''
 WHEN EXISTS(SELECT 1 FROM request_downloads p WHERE p.request_id=r.id AND p.seen_at>?) THEN 'downloading'
 WHEN EXISTS(SELECT 1 FROM request_handoffs p WHERE p.request_id=r.id AND p.arr_ready_at IS NOT NULL) THEN 'downloaded' ELSE '' END`

// downloadStageSince is the oldest reading of a download that still counts.
func downloadStageSince(now time.Time) string { return utcTimestamp(now.Add(-requestDownloadsFresh)) }

// stageView is a stage as it is answered: null when there is none.
func stageView(stage string) *string {
	if stage == "" {
		return nil
	}
	return &stage
}

func downloadView(size, sizeLeft sql.NullInt64, downloads sql.NullInt64, state, eta sql.NullString) *requestDownloadView {
	if !state.Valid || !downloads.Valid {
		return nil
	}
	v := &requestDownloadView{State: state.String, Downloads: int(downloads.Int64)}
	if size.Int64 > 0 {
		v.Percent = int((size.Int64 - sizeLeft.Int64) * 100 / size.Int64)
	}
	if eta.Valid {
		v.ETA = &eta.String
	}
	return v
}
