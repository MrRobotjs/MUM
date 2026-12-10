package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Keep searching spends each run's missing searches on requests first. A
// request handed to the server is searched again 1 hour, 6 hours and 24 hours
// after it was sent or last searched, then daily, until a library has it.
// Titles the server already has files for, or no longer monitors, are skipped.

var requestSearchWaits = []time.Duration{time.Hour, 6 * time.Hour, 24 * time.Hour}

const (
	requestSearchReads = 10                  // request titles read from the server per run
	requestStillAfter  = 14 * 24 * time.Hour // when a request is flagged as still searching
)

func requestSearchWait(searches int) time.Duration {
	return requestSearchWaits[min(searches, len(requestSearchWaits)-1)]
}

// requestSearch is a sent request that is due for another search.
type requestSearch struct {
	RequestID int64
	RemoteID  int64
	Title     string
	Seasons   []int
}

// loadRequestSearches reads the requests sent to a server that are due for a
// search, the longest waiting first.
func loadRequestSearches(ctx context.Context, tx *sql.Tx, server int64, now time.Time) ([]requestSearch, error) {
	if feature, err := readDiscoverSettings(ctx, tx); err != nil || !feature.Enabled {
		return []requestSearch{}, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT h.request_id,h.remote_id,t.title,h.searches,coalesce(h.last_searched_at,h.sent_at),
	 coalesce((SELECT group_concat(season_number) FROM media_request_seasons s WHERE s.request_id=r.id),'')
	 FROM request_handoffs h JOIN media_requests r ON r.id=h.request_id JOIN request_titles t ON t.id=r.title_id
	 WHERE h.server_id=? AND h.stage='done' AND r.status='processing' AND h.remote_id IS NOT NULL AND h.sent_at IS NOT NULL
	 ORDER BY coalesce(h.last_searched_at,h.sent_at),h.request_id LIMIT 200`, server)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	due := []requestSearch{}
	for rows.Next() {
		var r requestSearch
		var searches int
		var since, seasons string
		if err := rows.Scan(&r.RequestID, &r.RemoteID, &r.Title, &searches, &since, &seasons); err != nil {
			return nil, err
		}
		last, err := time.Parse(time.RFC3339Nano, since)
		if err != nil || last.Add(requestSearchWait(searches)).After(now) {
			continue
		}
		for part := range strings.SplitSeq(seasons, ",") {
			if n, err := strconv.Atoi(part); err == nil {
				r.Seasons = append(r.Seasons, n)
			}
		}
		if due = append(due, r); len(due) == requestSearchReads {
			break
		}
	}
	return due, rows.Err()
}

// arrSeasonStats is a Sonarr season with the counts that tell whether it is
// still missing episodes. episodeCount counts monitored episodes that have
// aired, so a season that hasn't started yet has none.
type arrSeasonStats struct {
	Number     int  `json:"seasonNumber"`
	Monitored  bool `json:"monitored"`
	Statistics struct {
		Episodes int `json:"episodeCount"`
		Files    int `json:"episodeFileCount"`
	} `json:"statistics"`
}

// requestCandidates reads each due request's title from the server and
// returns up to want searches for those still missing something.
func requestCandidates(ctx context.Context, client *arrClient, job *arrSearchJob, want int) ([]arrSearchCandidate, error) {
	picked := []arrSearchCandidate{}
	for _, r := range job.Requests {
		if len(picked) >= want {
			break
		}
		remote := strconv.FormatInt(r.RemoteID, 10)
		if job.Kind == "radarr" {
			var movie struct {
				Monitored   bool `json:"monitored"`
				HasFile     bool `json:"hasFile"`
				IsAvailable bool `json:"isAvailable"`
			}
			if err := client.get(ctx, "/api/v3/movie/"+remote, &movie); err != nil {
				if gone(err) {
					continue
				}
				return nil, err
			}
			if !movie.Monitored || movie.HasFile || job.Settings.SkipUnreleased && !movie.IsAvailable {
				continue
			}
			picked = append(picked, arrSearchCandidate{Key: "m" + remote, Title: arrLogTitle(r.Title), Request: r.RequestID,
				Command: map[string]any{"name": "MoviesSearch", "movieIds": []int64{r.RemoteID}}})
			continue
		}
		var series struct {
			Monitored bool             `json:"monitored"`
			Seasons   []arrSeasonStats `json:"seasons"`
		}
		if err := client.get(ctx, "/api/v3/series/"+remote, &series); err != nil {
			if gone(err) {
				continue
			}
			return nil, err
		}
		if !series.Monitored {
			continue
		}
		for _, season := range series.Seasons {
			s := season.Statistics
			if len(picked) >= want || !season.Monitored || s.Episodes == 0 || s.Files >= s.Episodes || !slices.Contains(r.Seasons, season.Number) {
				continue
			}
			picked = append(picked, arrSearchCandidate{Key: fmt.Sprintf("s%d:%d", r.RemoteID, season.Number), Title: arrLogTitle(fmt.Sprintf("%s S%02d", r.Title, season.Number)), Request: r.RequestID,
				Command: map[string]any{"name": "SeasonSearch", "seriesId": r.RemoteID, "seasonNumber": season.Number}})
		}
	}
	return picked, nil
}

// gone reports whether the server answered that the title no longer exists.
func gone(err error) bool {
	status, ok := errors.AsType[*providerHTTPError](err)
	return ok && status.StatusCode == 404
}
