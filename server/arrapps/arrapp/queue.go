package arrapp

import (
	"context"
	"io"
	"maps"
	"net/http"
	"net/url"
	"strconv"

	"app/server/providers/provider"
)

// QueueSize is how many items the download queue holds.
func (c *Client) QueueSize(ctx context.Context) (int, error) {
	var result struct {
		TotalRecords *int `json:"totalRecords"`
	}
	if err := c.Get(ctx, "/queue", url.Values{"page": {"1"}, "pageSize": {"1"}}, &result); err != nil {
		return 0, err
	}
	if result.TotalRecords == nil || *result.TotalRecords < 0 {
		return 0, ErrMalformed
	}
	return *result.TotalRecords, nil
}

// QueueRecord is one download in the queue. Sizes are bytes; added is when
// the release was grabbed. Radarr fills MovieID; Sonarr SeriesID and
// SeasonNumber, one record per episode, so a season pack is listed once per
// episode with the same DownloadID; Lidarr AlbumID, one record per album.
type QueueRecord struct {
	ID                    int64   `json:"id"`
	Title                 string  `json:"title"`
	Size                  float64 `json:"size"`
	SizeLeft              float64 `json:"sizeleft"`
	Status                string  `json:"status"`
	TrackedDownloadStatus string  `json:"trackedDownloadStatus"`
	TrackedDownloadState  string  `json:"trackedDownloadState"`
	ErrorMessage          string  `json:"errorMessage"`
	DownloadID            string  `json:"downloadId"`
	Protocol              string  `json:"protocol"`
	Added                 *string `json:"added"`
	MovieID               int64   `json:"movieId"`
	SeriesID              int64   `json:"seriesId"`
	EpisodeID             int64   `json:"episodeId"`
	SeasonNumber          *int    `json:"seasonNumber"`
	AlbumID               int64   `json:"albumId"`
	EstimatedCompletion   *string `json:"estimatedCompletionTime"`
	// Why an import is blocked or failed, per file or release.
	StatusMessages []struct {
		Title    string   `json:"title"`
		Messages []string `json:"messages"`
	} `json:"statusMessages"`
	// The movie (Radarr), series and episode (Sonarr) or artist and album
	// (Lidarr) the download is for.
	Movie   *QueueTitle   `json:"movie"`
	Series  *QueueTitle   `json:"series"`
	Episode *QueueEpisode `json:"episode"`
	Album   *QueueTitle   `json:"album"`
	Artist  *struct {
		Name string `json:"artistName"`
	} `json:"artist"`
}

type QueueTitle struct {
	Title       string  `json:"title"`
	Year        int     `json:"year"`
	ReleaseDate *string `json:"releaseDate"` // albums, which have no year
	Images      []Image `json:"images"`
}

type QueueEpisode struct {
	SeasonNumber  int `json:"seasonNumber"`
	EpisodeNumber int `json:"episodeNumber"`
}

// Image is a poster, cover or background an app has the address of.
type Image struct {
	CoverType string `json:"coverType"`
	RemoteURL string `json:"remoteUrl"`
}

const (
	queuePageSize = 200
	queuePages    = 5
)

// Queue reads the download queue, up to 1,000 downloads, with the title each
// is for. More reports whether the queue holds more than were read.
func (c *Client) Queue(ctx context.Context) (records []QueueRecord, more bool, err error) {
	records = []QueueRecord{}
	for page := 1; page <= queuePages; page++ {
		var result struct {
			TotalRecords *int          `json:"totalRecords"`
			Records      []QueueRecord `json:"records"`
		}
		query := url.Values{"page": {strconv.Itoa(page)}, "pageSize": {strconv.Itoa(queuePageSize)}}
		maps.Copy(query, c.def.QueueInclude)
		if err := c.Get(ctx, "/queue", query, &result); err != nil {
			return nil, false, err
		}
		if result.TotalRecords == nil || *result.TotalRecords < 0 || result.Records == nil {
			return nil, false, ErrMalformed
		}
		records = append(records, result.Records...)
		if len(result.Records) < queuePageSize || len(records) >= *result.TotalRecords {
			return records, false, nil
		}
	}
	return records, true, nil
}

// RemoveDownload removes a download from the queue and the download client
// and blocklists its release; searchAgain lets the app look for another.
// A download already gone answers 404 (see Gone).
func (c *Client) RemoveDownload(ctx context.Context, id int64, searchAgain bool) error {
	query := url.Values{"removeFromClient": {"true"}, "blocklist": {"true"}, "skipRedownload": {strconv.FormatBool(!searchAgain)}}
	req, err := c.request(ctx, http.MethodDelete, "/queue/"+strconv.FormatInt(id, 10), query, nil)
	if err != nil {
		return err
	}
	response, err := c.client.Do(req)
	if err != nil {
		return ErrUnreachable
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 1<<20))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return &provider.HTTPError{StatusCode: response.StatusCode}
	}
	return nil
}
