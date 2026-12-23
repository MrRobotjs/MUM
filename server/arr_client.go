package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// arrMinimumMajor is the oldest supported major version per kind: only
// current releases are supported.
var arrMinimumMajor = map[string]int{"radarr": 5, "sonarr": 4, "lidarr": 3}

var arrAppName = map[string]string{"radarr": "Radarr", "sonarr": "Sonarr", "lidarr": "Lidarr"}

// arrAPIPath is where each kind's API lives under its address.
var arrAPIPath = map[string]string{"radarr": "/api/v3", "sonarr": "/api/v3", "lidarr": "/api/v1"}

// arrClient reads one Arr app. Requests go only to the
// configured origin plus fixed API paths, redirects are refused so the key
// never leaves that origin, and every response is size-bounded.
type arrClient struct {
	kind   string
	base   string
	api    string // the API's path, such as /api/v3
	key    string
	client *http.Client
	slow   *http.Client // for whole-library lists, which take an app longer
}

// arrSlowTimeout is how long an app may take over a whole-library list.
const arrSlowTimeout = 90 * time.Second

// validArrURL accepts an HTTP(S) base URL without credentials, query or
// fragment. Trailing slashes are removed by the caller.
func validArrURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Host != "" && (u.Scheme == "http" || u.Scheme == "https") && u.User == nil &&
		u.RawQuery == "" && u.Fragment == "" && !u.ForceQuery && len(raw) <= 512 && !strings.ContainsAny(raw, " \t\r\n\\")
}

func validArrKey(key string) bool {
	if len(key) < 1 || len(key) > 256 {
		return false
	}
	for _, c := range key {
		if c <= ' ' || c > '~' {
			return false
		}
	}
	return true
}

func normalArrURL(raw string) string {
	return strings.TrimRight(strings.TrimSpace(raw), "/")
}

func newArrClient(kind, rawURL, key string, client *http.Client) (*arrClient, error) {
	rawURL = normalArrURL(rawURL)
	if _, ok := arrAppName[kind]; !ok || !validArrURL(rawURL) || !validArrKey(key) {
		return nil, errArrInput
	}
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	copied := *client
	copied.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	slow := copied
	slow.Timeout = max(slow.Timeout, arrSlowTimeout)
	return &arrClient{kind: kind, base: rawURL, api: arrAPIPath[kind], key: key, client: &copied, slow: &slow}, nil
}

var (
	errArrInput       = errors.New("invalid Arr app connection details")
	errArrUnreachable = errors.New("unreachable")
	errArrMalformed   = errors.New("malformed")
)

func (c *arrClient) get(ctx context.Context, path string, out any) error {
	return c.getWith(ctx, c.client, path, out)
}

func (c *arrClient) getWith(ctx context.Context, client *http.Client, path string, out any) error {
	reply, err := c.open(ctx, client, path)
	if err != nil {
		return err
	}
	defer reply.Close()
	// A page of the queue or a Wanted list carries every title's details, up
	// to about 20 KB each.
	const limit = 32 << 20
	body, err := io.ReadAll(io.LimitReader(reply, limit+1))
	if err != nil || len(body) > limit {
		return errArrMalformed
	}
	if json.Unmarshal(body, out) != nil {
		return errArrMalformed
	}
	return nil
}

// open sends a GET and returns the reply's body, which the caller closes.
func (c *arrClient) open(ctx context.Context, client *http.Client, path string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return nil, errArrInput
	}
	req.Header.Set("X-Api-Key", c.key)
	req.Header.Set("Accept", "application/json")
	response, err := client.Do(req)
	if err != nil {
		return nil, errArrUnreachable
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		response.Body.Close()
		return nil, &providerHTTPError{StatusCode: response.StatusCode}
	}
	return response.Body, nil
}

// list reads a whole-library list, calling each once per item. These lists
// carry every title's details and run to hundreds of megabytes, so they are
// read an item at a time and never held whole.
func (c *arrClient) list(ctx context.Context, path string, each func(decode func(any) error) error) error {
	reply, err := c.open(ctx, c.slow, path)
	if err != nil {
		return err
	}
	defer reply.Close()
	return decodeArrList(io.LimitReader(reply, 1<<30), each)
}

// decodeArrList reads one JSON array, calling each once per item with the
// function that decodes it.
func decodeArrList(r io.Reader, each func(decode func(any) error) error) error {
	decoder := json.NewDecoder(r)
	if start, err := decoder.Token(); err != nil || start != json.Delim('[') {
		return errArrMalformed
	}
	for count := 0; decoder.More(); count++ {
		if count >= arrListLimit || each(decoder.Decode) != nil {
			return errArrMalformed
		}
	}
	if end, err := decoder.Token(); err != nil || end != json.Delim(']') {
		return errArrMalformed
	}
	if _, err := decoder.Token(); err != io.EOF {
		return errArrMalformed
	}
	return nil
}

// arrMessage maps a failure to fixed text; upstream bodies are never echoed.
func arrMessage(kind string, err error) string {
	name := arrAppName[kind]
	if status, ok := errors.AsType[*providerHTTPError](err); ok {
		switch status.StatusCode {
		case 401, 403:
			return "Invalid " + name + " API key"
		case 404:
			return "No " + name + " API at this address"
		}
		return name + " returned HTTP " + strconv.Itoa(status.StatusCode)
	}
	switch {
	case errors.Is(err, errArrUnreachable):
		return name + " is unreachable or timed out"
	case errors.Is(err, errArrVersion):
		return "This " + name + " version is not supported; update to " + name + " " + strconv.Itoa(arrMinimumMajor[kind]) + " or newer"
	case errors.Is(err, errArrWrongApp):
		return "This address is not a " + name + " app"
	case errors.Is(err, errArrInput):
		return "Use an HTTP or HTTPS address without credentials, query or fragment, and a valid API key"
	}
	return name + " returned an unexpected response"
}

var (
	errArrVersion  = errors.New("unsupported version")
	errArrWrongApp = errors.New("wrong application")
)

type arrQualityProfile struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type arrRootFolder struct {
	Path      string `json:"path"`
	FreeSpace int64  `json:"free_space"`
}

type arrTag struct {
	ID    int64  `json:"id"`
	Label string `json:"label"`
}

// arrInspection is what a server offers for the defaults form.
type arrInspection struct {
	Version         string              `json:"version"`
	QualityProfiles []arrQualityProfile `json:"quality_profiles"`
	RootFolders     []arrRootFolder     `json:"root_folders"`
	Tags            []arrTag            `json:"tags"`
}

// inspect checks the application and version, then reads quality profiles,
// root folders and tags. Any missing or malformed part fails the whole read.
func (c *arrClient) inspect(ctx context.Context) (arrInspection, error) {
	var result arrInspection
	var status struct {
		AppName string `json:"appName"`
		Version string `json:"version"`
	}
	if err := c.get(ctx, c.api+"/system/status", &status); err != nil {
		return result, err
	}
	if !strings.EqualFold(status.AppName, arrAppName[c.kind]) {
		return result, errArrWrongApp
	}
	majorText, _, _ := strings.Cut(status.Version, ".")
	major, err := strconv.Atoi(majorText)
	if err != nil || len(status.Version) > 64 {
		return result, errArrMalformed
	}
	if major < arrMinimumMajor[c.kind] {
		return result, errArrVersion
	}
	result.Version = status.Version

	var profiles []arrQualityProfile
	if err := c.get(ctx, c.api+"/qualityprofile", &profiles); err != nil {
		return result, err
	}
	var folders []struct {
		Path       string `json:"path"`
		Accessible *bool  `json:"accessible"`
		FreeSpace  int64  `json:"freeSpace"`
	}
	if err := c.get(ctx, c.api+"/rootfolder", &folders); err != nil {
		return result, err
	}
	var tags []arrTag
	if err := c.get(ctx, c.api+"/tag", &tags); err != nil {
		return result, err
	}
	if len(profiles) > 500 || len(folders) > 500 || len(tags) > 1000 {
		return result, errArrMalformed
	}
	result.QualityProfiles = []arrQualityProfile{}
	for _, p := range profiles {
		if p.ID < 1 || p.Name == "" || len(p.Name) > 200 {
			return result, errArrMalformed
		}
		result.QualityProfiles = append(result.QualityProfiles, p)
	}
	result.RootFolders = []arrRootFolder{}
	for _, f := range folders {
		if f.Path == "" || len(f.Path) > 1024 {
			return result, errArrMalformed
		}
		// Folders the server reports as unreachable are not offered.
		if f.Accessible != nil && !*f.Accessible {
			continue
		}
		result.RootFolders = append(result.RootFolders, arrRootFolder{Path: f.Path, FreeSpace: max(f.FreeSpace, 0)})
	}
	result.Tags = []arrTag{}
	for _, t := range tags {
		if t.ID < 1 || t.Label == "" || len(t.Label) > 200 {
			return result, errArrMalformed
		}
		result.Tags = append(result.Tags, t)
	}
	return result, nil
}

// post sends a command; the reply is discarded.
func (c *arrClient) post(ctx context.Context, path string, body any) error {
	return c.send(ctx, http.MethodPost, path, body, nil)
}

// send writes a JSON body with POST or PUT. The reply is read (bounded) and,
// when out is not nil, decoded into it. A failed write is reported without
// the reply's text.
func (c *arrClient) send(ctx context.Context, method, path string, body, out any) error {
	encoded, err := json.Marshal(body)
	if err != nil || method != http.MethodPost && method != http.MethodPut {
		return errArrInput
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, bytes.NewReader(encoded))
	if err != nil {
		return errArrInput
	}
	req.Header.Set("X-Api-Key", c.key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	response, err := c.client.Do(req)
	if err != nil {
		return errArrUnreachable
	}
	defer response.Body.Close()
	const limit = 4 << 20
	reply, readErr := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return &providerHTTPError{StatusCode: response.StatusCode}
	}
	if out == nil {
		return nil
	}
	if readErr != nil || len(reply) > limit || json.Unmarshal(reply, out) != nil {
		return errArrMalformed
	}
	return nil
}

// arrWantedRecord is one entry of Wanted → Missing or Cutoff Unmet: a movie
// on Radarr, an episode (with its series) on Sonarr, an album (with its
// artist) on Lidarr.
type arrWantedRecord struct {
	ID              int64   `json:"id"`
	Title           string  `json:"title"`
	Monitored       bool    `json:"monitored"`
	Tags            []int64 `json:"tags"`
	IsAvailable     bool    `json:"isAvailable"`
	InCinemas       *string `json:"inCinemas"`
	PhysicalRelease *string `json:"physicalRelease"`
	DigitalRelease  *string `json:"digitalRelease"`
	SeriesID        int64   `json:"seriesId"`
	SeasonNumber    int     `json:"seasonNumber"`
	EpisodeNumber   int     `json:"episodeNumber"`
	AirDateUTC      *string `json:"airDateUtc"`
	Series          *struct {
		ID        int64   `json:"id"`
		Title     string  `json:"title"`
		Monitored bool    `json:"monitored"`
		Tags      []int64 `json:"tags"`
	} `json:"series"`
	ArtistID    int64      `json:"artistId"`
	ReleaseDate *string    `json:"releaseDate"`
	Artist      *arrArtist `json:"artist"`
}

type arrArtist struct {
	ID        int64   `json:"id"`
	Name      string  `json:"artistName"`
	Monitored bool    `json:"monitored"`
	Tags      []int64 `json:"tags"`
}

const arrWantedPageSize = 50

type arrWantedPage struct {
	TotalRecords int               `json:"totalRecords"`
	Records      []arrWantedRecord `json:"records"`
}

// wanted reads one page of Wanted → Missing ("missing") or Cutoff Unmet
// ("cutoff"); oldest first sorts it by release date, oldest first.
func (c *arrClient) wanted(ctx context.Context, list string, page int, monitoredOnly, oldestFirst bool) (arrWantedPage, error) {
	return c.wantedPage(ctx, c.client, list, page, arrWantedPageSize, monitoredOnly, oldestFirst)
}

// A whole Wanted list is read in larger pages, up to 50,000 titles.
const (
	arrWholePageSize = 500
	arrWholePages    = 100
)

// wantedAll reads every monitored title on a Wanted list. Complete is false
// when the list is longer than that, or changed while it was read so that
// its pages don't add up.
func (c *arrClient) wantedAll(ctx context.Context, list string) (records []arrWantedRecord, complete bool, err error) {
	seen := map[int64]bool{}
	total := 0
	for page := 1; page <= arrWholePages; page++ {
		result, err := c.wantedPage(ctx, c.slow, list, page, arrWholePageSize, true, true)
		if err != nil {
			return nil, false, err
		}
		if page == 1 {
			total = result.TotalRecords
		} else if result.TotalRecords != total {
			return records, false, nil
		}
		for _, r := range result.Records {
			if seen[r.ID] {
				return records, false, nil
			}
			seen[r.ID] = true
		}
		records = append(records, result.Records...)
		if len(result.Records) < arrWholePageSize || len(records) >= total {
			break
		}
	}
	return records, len(records) == total, nil
}

func (c *arrClient) wantedPage(ctx context.Context, client *http.Client, list string, page, size int, monitoredOnly, oldestFirst bool) (arrWantedPage, error) {
	path := c.api + "/wanted/missing"
	if list == "cutoff" {
		path = c.api + "/wanted/cutoff"
	}
	query := url.Values{"page": {strconv.Itoa(page)}, "pageSize": {strconv.Itoa(size)}}
	if monitoredOnly {
		query.Set("monitored", "true")
	}
	switch c.kind {
	case "sonarr":
		query.Set("includeSeries", "true")
	case "lidarr":
		query.Set("includeArtist", "true")
	}
	if oldestFirst {
		query.Set("sortKey", map[string]string{"radarr": "movieMetadata.inCinemas", "sonarr": "airDateUtc", "lidarr": "releaseDate"}[c.kind])
		query.Set("sortDirection", "ascending")
	}
	var result arrWantedPage
	if err := c.getWith(ctx, client, path+"?"+query.Encode(), &result); err != nil {
		return result, err
	}
	if result.TotalRecords < 0 || result.TotalRecords > 10_000_000 || len(result.Records) > size {
		return result, errArrMalformed
	}
	for _, r := range result.Records {
		if r.ID < 1 || len(r.Title) > 2000 || len(r.Tags) > 100 || c.kind == "sonarr" && (r.SeriesID < 1 || r.Series == nil || r.Series.ID != r.SeriesID || len(r.Series.Tags) > 100) ||
			c.kind == "lidarr" && !validAlbumArtist(r.ArtistID, r.Artist) {
			return result, errArrMalformed
		}
	}
	return result, nil
}

func validAlbumArtist(id int64, artist *arrArtist) bool {
	return id > 0 && artist != nil && artist.ID == id && len(artist.Tags) <= 100
}

// arrCutoffFile is the file a movie or episode has, and whether it is below
// the quality profile's cutoff.
type arrCutoffFile struct {
	QualityCutoffNotMet *bool `json:"qualityCutoffNotMet"`
}

type arrLibraryMovie struct {
	ID        int64          `json:"id"`
	Title     string         `json:"title"`
	Monitored bool           `json:"monitored"`
	HasFile   bool           `json:"hasFile"`
	Tags      []int64        `json:"tags"`
	MovieFile *arrCutoffFile `json:"movieFile"`
}

type arrSeries struct {
	ID        int64   `json:"id"`
	Title     string  `json:"title"`
	Monitored bool    `json:"monitored"`
	Tags      []int64 `json:"tags"`
}

type arrEpisode struct {
	ID            int64          `json:"id"`
	SeriesID      int64          `json:"seriesId"`
	SeasonNumber  int            `json:"seasonNumber"`
	EpisodeNumber int            `json:"episodeNumber"`
	Monitored     bool           `json:"monitored"`
	HasFile       bool           `json:"hasFile"`
	EpisodeFile   *arrCutoffFile `json:"episodeFile"`
}

// arrAlbum is an album in Lidarr, with how many of its tracks have files.
type arrAlbum struct {
	ID         int64      `json:"id"`
	Title      string     `json:"title"`
	Monitored  bool       `json:"monitored"`
	ArtistID   int64      `json:"artistId"`
	Artist     *arrArtist `json:"artist"`
	Statistics struct {
		TrackFiles int `json:"trackFileCount"`
		Tracks     int `json:"trackCount"`
	} `json:"statistics"`
}

// arrListLimit bounds the library, series and episode lists MUM reads.
const arrListLimit = 200_000

// library reads every movie in Radarr.
func (c *arrClient) library(ctx context.Context) ([]arrLibraryMovie, error) {
	movies := []arrLibraryMovie{}
	err := c.list(ctx, "/api/v3/movie", func(decode func(any) error) error {
		var m arrLibraryMovie
		if err := decode(&m); err != nil || m.ID < 1 || len(m.Title) > 500 || len(m.Tags) > 100 {
			return errArrMalformed
		}
		movies = append(movies, m)
		return nil
	})
	return movies, err
}

// albums reads every album in Lidarr with its artist.
func (c *arrClient) albums(ctx context.Context) ([]arrAlbum, error) {
	albums := []arrAlbum{}
	err := c.list(ctx, c.api+"/album", func(decode func(any) error) error {
		var album arrAlbum
		if err := decode(&album); err != nil || album.ID < 1 || len(album.Title) > 2000 || !validAlbumArtist(album.ArtistID, album.Artist) {
			return errArrMalformed
		}
		albums = append(albums, album)
		return nil
	})
	return albums, err
}

// albumsBelowCutoff reads the whole Cutoff Unmet list in Lidarr, as album IDs.
func (c *arrClient) albumsBelowCutoff(ctx context.Context) (map[int64]bool, error) {
	records, complete, err := c.wantedAll(ctx, "cutoff")
	if err != nil {
		return nil, err
	}
	if !complete {
		return nil, errArrMalformed
	}
	below := map[int64]bool{}
	for _, r := range records {
		below[r.ID] = true
	}
	return below, nil
}

// allSeries reads every series in Sonarr.
func (c *arrClient) allSeries(ctx context.Context) ([]arrSeries, error) {
	series := []arrSeries{}
	err := c.list(ctx, "/api/v3/series", func(decode func(any) error) error {
		var s arrSeries
		if err := decode(&s); err != nil || s.ID < 1 || len(s.Title) > 500 || len(s.Tags) > 100 {
			return errArrMalformed
		}
		series = append(series, s)
		return nil
	})
	return series, err
}

// episodes reads one series' episodes with their files.
func (c *arrClient) episodes(ctx context.Context, series int64) ([]arrEpisode, error) {
	var episodes []arrEpisode
	if err := c.get(ctx, "/api/v3/episode?"+url.Values{"seriesId": {strconv.FormatInt(series, 10)}, "includeEpisodeFile": {"true"}}.Encode(), &episodes); err != nil {
		return nil, err
	}
	if episodes == nil || len(episodes) > arrListLimit || slices.ContainsFunc(episodes, func(e arrEpisode) bool { return e.ID < 1 || e.SeriesID != series }) {
		return nil, errArrMalformed
	}
	return episodes, nil
}

// queueSize is how many items the download queue holds.
func (c *arrClient) queueSize(ctx context.Context) (int, error) {
	var result struct {
		TotalRecords *int `json:"totalRecords"`
	}
	if err := c.get(ctx, c.api+"/queue?page=1&pageSize=1", &result); err != nil {
		return 0, err
	}
	if result.TotalRecords == nil || *result.TotalRecords < 0 {
		return 0, errArrMalformed
	}
	return *result.TotalRecords, nil
}

// arrQueueRecord is one download in the queue. Sizes are bytes; added is when
// the release was grabbed. Radarr fills MovieID; Sonarr SeriesID and
// SeasonNumber, one record per episode, so a season pack is listed once per
// episode with the same DownloadID; Lidarr AlbumID, one record per album.
type arrQueueRecord struct {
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
	// (Lidarr) the download is for, when the queue is read with them.
	Movie   *arrQueueTitle   `json:"movie"`
	Series  *arrQueueTitle   `json:"series"`
	Episode *arrQueueEpisode `json:"episode"`
	Album   *arrQueueTitle   `json:"album"`
	Artist  *struct {
		Name string `json:"artistName"`
	} `json:"artist"`
}

type arrQueueTitle struct {
	Title       string  `json:"title"`
	Year        int     `json:"year"`
	ReleaseDate *string `json:"releaseDate"` // albums, which have no year
	Images      []struct {
		CoverType string `json:"coverType"`
		RemoteURL string `json:"remoteUrl"`
	} `json:"images"`
}

type arrQueueEpisode struct {
	SeasonNumber  int `json:"seasonNumber"`
	EpisodeNumber int `json:"episodeNumber"`
}

const (
	arrQueuePageSize = 200
	arrQueuePages    = 5
)

// queue reads the download queue, up to 1,000 downloads, with the title each
// is for. More reports whether the queue holds more
// than were read.
func (c *arrClient) queue(ctx context.Context) (records []arrQueueRecord, more bool, err error) {
	records = []arrQueueRecord{}
	include := map[string]string{"radarr": "&includeMovie=true", "sonarr": "&includeSeries=true&includeEpisode=true", "lidarr": "&includeArtist=true&includeAlbum=true"}[c.kind]
	for page := 1; page <= arrQueuePages; page++ {
		var result struct {
			TotalRecords *int             `json:"totalRecords"`
			Records      []arrQueueRecord `json:"records"`
		}
		if err := c.get(ctx, fmt.Sprintf("%s/queue?page=%d&pageSize=%d", c.api, page, arrQueuePageSize)+include, &result); err != nil {
			return nil, false, err
		}
		if result.TotalRecords == nil || *result.TotalRecords < 0 || result.Records == nil {
			return nil, false, errArrMalformed
		}
		records = append(records, result.Records...)
		if len(result.Records) < arrQueuePageSize || len(records) >= *result.TotalRecords {
			return records, false, nil
		}
	}
	return records, true, nil
}

// removeDownload removes a download from the queue and the download client
// and blocklists its release; searchAgain lets the app look for another.
// A download already gone answers 404 (a *providerHTTPError).
func (c *arrClient) removeDownload(ctx context.Context, id int64, searchAgain bool) error {
	query := url.Values{"removeFromClient": {"true"}, "blocklist": {"true"}, "skipRedownload": {strconv.FormatBool(!searchAgain)}}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, c.base+c.api+"/queue/"+strconv.FormatInt(id, 10)+"?"+query.Encode(), nil)
	if err != nil {
		return errArrInput
	}
	req.Header.Set("X-Api-Key", c.key)
	req.Header.Set("Accept", "application/json")
	response, err := c.client.Do(req)
	if err != nil {
		return errArrUnreachable
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 1<<20))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return &providerHTTPError{StatusCode: response.StatusCode}
	}
	return nil
}

// requesterTag returns the ID of the tag with this label, creating it when
// the server has none. A create whose reply is lost is found by looking
// again, so the tag is never made twice.
func (c *arrClient) requesterTag(ctx context.Context, label string) (int64, error) {
	find := func() (int64, error) {
		var tags []arrTag
		if err := c.get(ctx, c.api+"/tag", &tags); err != nil {
			return 0, err
		}
		for _, t := range tags {
			if t.ID > 0 && strings.EqualFold(t.Label, label) {
				return t.ID, nil
			}
		}
		return 0, nil
	}
	if id, err := find(); err != nil || id > 0 {
		return id, err
	}
	var created arrTag
	sendErr := c.send(ctx, http.MethodPost, c.api+"/tag", map[string]string{"label": label}, &created)
	if sendErr == nil && created.ID > 0 {
		return created.ID, nil
	}
	id, err := find()
	switch {
	case err != nil:
		return 0, err
	case id > 0:
		return id, nil
	case sendErr != nil:
		return 0, sendErr
	}
	return 0, errArrMalformed
}

// requesterTagLabel names a requester in the characters Radarr and Sonarr
// accept in a tag (lower-case letters, digits and dashes), with the start of
// their account ID so two people with the same name get different tags.
func requesterTagLabel(name, account string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
		if b.Len() >= 40 {
			break
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		slug = "user"
	}
	short := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'f' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, strings.ToLower(account))
	return slug + "-" + short[:min(6, len(short))]
}
