package main

import (
	"container/list"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

// tmdbBuildKey is MUM's TMDB application key, set when a release is built
// with -ldflags "-X main.tmdbBuildKey=...". It is never committed. The owner
// can save their own key, which takes its place. Without either, Discover
// searches through the default Radarr and Sonarr servers instead.
var tmdbBuildKey string

const (
	tmdbAPI    = "https://api.themoviedb.org/3"
	tmdbImages = "https://image.tmdb.org/t/p"
	tvdbImages = "https://artworks.thetvdb.com"
	// Album covers come through the copies Lidarr itself links to, which
	// answer without a redirect.
	coverImages = "https://images.lidarr.audio/cache/https://coverartarchive.org"
	// Artist pictures are Fanart.tv's, through the same copies.
	artistImages = "https://images.lidarr.audio/cache/https://assets.fanart.tv/preview"
	// Titles and descriptions are requested in this language.
	tmdbLanguage = "en-US"
)

var (
	errTMDBOff         = errors.New("tmdb key not set")
	errTMDBUnavailable = errors.New("tmdb unavailable")
	errTMDBNotFound    = errors.New("tmdb title not found")
	errTMDBBusy        = errors.New("tmdb request limit reached")
	errTMDBKeyRejected = errors.New("tmdb rejected the key")
)

const (
	tmdbCacheEntries = 2000
	tmdbCacheBytes   = 16 << 20
	// TMDB takes about 40 calls a second; MUM stays at half of that.
	tmdbGap         = 50 * time.Millisecond
	tmdbBurst       = 20
	tmdbLongestWait = 6 * time.Second
	tmdbBodyLimit   = 2 << 20
)

type tmdbCacheEntry struct {
	key     string
	body    []byte
	expires time.Time
}

type tmdbCall struct {
	done chan struct{}
	body []byte
	err  error
}

// tmdbClient reads TMDB with a fixed host. Responses are cached for a while,
// identical requests in flight share one upstream call, and upstream calls
// take turns so one busy server cannot exhaust the key.
type tmdbClient struct {
	base   string
	images map[string]string
	http   *http.Client

	mu sync.Mutex
	// builtIn is the key the build carries; own is the owner's saved key.
	builtIn, own string

	entries  map[string]*list.Element
	order    list.List
	size     int
	inflight map[string]*tmdbCall
	// next is when the turn after the last one given out comes.
	next time.Time
}

func newTMDBClient(key string) *tmdbClient {
	refuse := func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &tmdbClient{
		base:     tmdbAPI,
		images:   map[string]string{"tmdb": tmdbImages, "tvdb": tvdbImages, "covers": coverImages, "artists": artistImages},
		builtIn:  strings.TrimSpace(key),
		http:     &http.Client{Timeout: 5 * time.Second, CheckRedirect: refuse},
		entries:  map[string]*list.Element{},
		inflight: map[string]*tmdbCall{},
	}
}

// key is the key in use: the owner's own key, else the built-in one.
func (c *tmdbClient) key() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.own != "" {
		return c.own
	}
	return c.builtIn
}

func (c *tmdbClient) setOwn(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.own = key
}

// source says which key is in use: "own", "built_in" or "none".
func (c *tmdbClient) source() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case c.own != "":
		return "own"
	case c.builtIn != "":
		return "built_in"
	}
	return "none"
}

func (c *tmdbClient) cached(key string, now time.Time) ([]byte, bool) {
	e := c.entries[key]
	if e == nil {
		return nil, false
	}
	entry := e.Value.(*tmdbCacheEntry)
	if !now.Before(entry.expires) {
		c.forget(e)
		return nil, false
	}
	c.order.MoveToFront(e)
	return entry.body, true
}

func (c *tmdbClient) forget(e *list.Element) {
	entry := c.order.Remove(e).(*tmdbCacheEntry)
	delete(c.entries, entry.key)
	c.size -= len(entry.body)
}

func (c *tmdbClient) store(key string, body []byte, ttl time.Duration, now time.Time) {
	if old := c.entries[key]; old != nil {
		c.forget(old)
	}
	c.entries[key] = c.order.PushFront(&tmdbCacheEntry{key: key, body: body, expires: now.Add(ttl)})
	c.size += len(body)
	for c.order.Len() > tmdbCacheEntries || c.size > tmdbCacheBytes {
		c.forget(c.order.Back())
	}
}

// turn says how long the next upstream call has to wait. Calls are spaced
// tmdbGap apart once tmdbBurst of them came at once; ok is false when the
// turn would come too late to be of use.
func (c *tmdbClient) turn(now time.Time) (wait time.Duration, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if earliest := now.Add(-tmdbBurst * tmdbGap); c.next.Before(earliest) {
		c.next = earliest
	}
	wait = max(c.next.Add(tmdbGap).Sub(now), 0)
	if wait > tmdbLongestWait {
		return 0, false
	}
	c.next = c.next.Add(tmdbGap)
	return wait, true
}

// get returns the JSON body for path and query, from the cache when fresh.
func (c *tmdbClient) get(ctx context.Context, path string, query url.Values, ttl time.Duration) ([]byte, error) {
	apiKey := c.key()
	if apiKey == "" {
		return nil, errTMDBOff
	}
	key := path + "?" + query.Encode()
	now := time.Now()
	c.mu.Lock()
	if body, ok := c.cached(key, now); ok {
		c.mu.Unlock()
		return body, nil
	}
	call := c.inflight[key]
	if call == nil {
		call = &tmdbCall{done: make(chan struct{})}
		c.inflight[key] = call
		// The shared call is not tied to the first caller's request, so a
		// cancelled page load does not fail the others waiting on it.
		go func() {
			fetchCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 12*time.Second)
			defer cancel()
			body, err := []byte(nil), errTMDBBusy
			if wait, ok := c.turn(time.Now()); ok {
				time.Sleep(wait)
				body, err = c.fetch(fetchCtx, apiKey, path, query)
			}
			c.mu.Lock()
			if err == nil {
				c.store(key, body, ttl, time.Now())
			}
			delete(c.inflight, key)
			c.mu.Unlock()
			call.body, call.err = body, err
			close(call.done)
		}()
	}
	c.mu.Unlock()
	select {
	case <-call.done:
		return call.body, call.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (c *tmdbClient) fetch(ctx context.Context, apiKey, path string, query url.Values) ([]byte, error) {
	for attempt := 0; ; attempt++ {
		body, retry, err := c.fetchOnce(ctx, apiKey, path, query)
		if err == nil || !retry || attempt == 1 || ctx.Err() != nil {
			return body, err
		}
	}
}

// fetchOnce makes one request. A read access token (a JWT) is sent as a
// bearer token; a classic API key goes in the query.
func (c *tmdbClient) fetchOnce(ctx context.Context, apiKey, path string, query url.Values) ([]byte, bool, error) {
	q := url.Values{}
	maps.Copy(q, query)
	bearer := strings.HasPrefix(apiKey, "eyJ")
	if !bearer {
		q.Set("api_key", apiKey)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path+"?"+q.Encode(), nil)
	if err != nil {
		return nil, false, errTMDBUnavailable
	}
	if bearer {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	req.Header.Set("Accept", "application/json")
	response, err := c.http.Do(req)
	if err != nil {
		return nil, true, errTMDBUnavailable
	}
	defer response.Body.Close()
	switch {
	case response.StatusCode == http.StatusNotFound:
		return nil, false, errTMDBNotFound
	case response.StatusCode == http.StatusTooManyRequests:
		return nil, false, errTMDBBusy
	case response.StatusCode == http.StatusUnauthorized:
		return nil, false, errTMDBKeyRejected
	case response.StatusCode >= 500:
		return nil, true, errTMDBUnavailable
	case response.StatusCode < 200 || response.StatusCode >= 300:
		return nil, false, errTMDBUnavailable
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, tmdbBodyLimit+1))
	if err != nil || len(body) > tmdbBodyLimit || !json.Valid(body) {
		return nil, false, errTMDBUnavailable
	}
	return body, false, nil
}

// validTMDBKey accepts a classic API key or a read access token by shape.
var validTMDBKey = regexp.MustCompile(`^(?:[0-9a-f]{32}|eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,})$`)

// check asks TMDB whether a key works, without the cache or the shared limit.
func (c *tmdbClient) check(ctx context.Context, apiKey string) error {
	body, _, err := c.fetchOnce(ctx, apiKey, "/authentication", url.Values{})
	if err != nil {
		return err
	}
	var result struct {
		Success bool `json:"success"`
	}
	if json.Unmarshal(body, &result) != nil || !result.Success {
		return errTMDBKeyRejected
	}
	return nil
}

// Image references name a picture on one of the fixed image hosts:
// "tmdb/<size>/<file>", "tvdb/<path>", "covers/<release>/<file>" or
// "artists/<path>". Only these are ever fetched.
var (
	tmdbImageFile = regexp.MustCompile(`^/[A-Za-z0-9_-]{1,64}\.(jpg|png)$`)
	tmdbImageRef  = regexp.MustCompile(`^tmdb/(w92|w185|w342|w780|w1280)/[A-Za-z0-9_-]{1,64}\.(jpg|png)$`)
	tvdbImageRef  = regexp.MustCompile(`^tvdb(/[A-Za-z0-9_-]{1,80}){1,6}\.(jpg|png)$`)
	// An album whose picture isn't known by number is asked for its front.
	coverImageRef  = regexp.MustCompile(`^covers/(?:release|release-group)/[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}/(?:[0-9]{1,20}|front)\.jpg$`)
	artistImageRef = regexp.MustCompile(`^artists(/[A-Za-z0-9_-]{1,120}){1,4}\.(jpg|png)$`)
	// coverFile is a cover as Lidarr reports it; the size is left out.
	coverFile = regexp.MustCompile(`^/cache/https://coverartarchive\.org/([^.]+?)(?:-[0-9]{2,4})?\.jpg$`)
)

func validImageRef(ref string) bool {
	return tmdbImageRef.MatchString(ref) || tvdbImageRef.MatchString(ref) || coverImageRef.MatchString(ref) || artistImageRef.MatchString(ref)
}

// tmdbImage turns a TMDB file path such as "/abc.jpg" into a reference.
func tmdbImage(path, size string) string {
	if !tmdbImageFile.MatchString(path) {
		return ""
	}
	return "tmdb/" + size + path
}

// remoteImage turns a poster or cover address reported by an Arr app into a
// reference when it is on one of the fixed image hosts.
func remoteImage(raw, size string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return ""
	}
	switch u.Hostname() {
	case "image.tmdb.org":
		if !strings.HasPrefix(u.Path, "/t/p/") {
			return ""
		}
		return tmdbImage(u.Path[strings.LastIndex(u.Path, "/"):], size)
	case "artworks.thetvdb.com":
		if ref := "tvdb" + u.Path; tvdbImageRef.MatchString(ref) {
			return ref
		}
	case "images.lidarr.audio":
		if m := coverFile.FindStringSubmatch(u.Path); m != nil {
			if ref := "covers/" + m[1] + ".jpg"; coverImageRef.MatchString(ref) {
				return ref
			}
		}
		if file, ok := strings.CutPrefix(u.Path, "/cache/https://assets.fanart.tv/fanart/"); ok && artistImageRef.MatchString("artists/"+file) {
			return "artists/" + file
		}
	}
	return ""
}

// imageURL is the upstream address for a validated reference.
func (c *tmdbClient) imageURL(ref string) string {
	source, rest, _ := strings.Cut(ref, "/")
	switch source {
	case "tvdb":
		return c.images["tvdb"] + "/" + rest
	case "artists":
		return c.images["artists"] + "/" + rest
	case "covers":
		return c.images["covers"] + "/" + strings.TrimSuffix(rest, ".jpg") + "-500.jpg"
	}
	return c.images["tmdb"] + "/" + rest
}
