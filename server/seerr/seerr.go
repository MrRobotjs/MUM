// Package seerr reads people, requests, issues and blocked titles from Seerr,
// Overseerr or seerr-ng through their API. It only ever reads: nothing is
// changed there.
package seerr

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var (
	ErrAddress     = errors.New("not a usable Seerr address or API key")
	ErrUnreachable = errors.New("Seerr could not be reached")
	ErrKeyRefused  = errors.New("Seerr refused the API key")
	ErrNotSeerr    = errors.New("the address does not answer like Seerr")
	ErrTooLarge    = errors.New("Seerr has more than can be imported")
)

const (
	maxAnswer  = 32 << 20
	maxEntries = 100_000
	// Seerr asks its Radarr and Sonarr servers for their profiles with every
	// page of requests, which takes a while when one doesn't answer.
	answerTimeout = 90 * time.Second
	pageSize      = 100
)

// Request statuses, as Seerr numbers them.
const (
	Pending   = 1
	Approved  = 2
	Declined  = 3
	Failed    = 4
	Completed = 5
)

// Kinds of account a person signs in to Seerr with.
const (
	PlexUser     = 1
	LocalUser    = 2
	JellyfinUser = 3
	EmbyUser     = 4
)

const mediaAvailable = 5

// User is a person in Seerr. PlexID is 0 and JellyfinID (Emby's too) empty
// for someone without that account.
type User struct {
	ID         int64  `json:"id"`
	Name       string `json:"displayName"`
	Type       int    `json:"userType"`
	PlexID     int64  `json:"plexId"`
	JellyfinID string `json:"jellyfinUserId"`
}

type media struct {
	TMDBID   int64 `json:"tmdbId"`
	TVDBID   int64 `json:"tvdbId"`
	Status   int   `json:"status"`
	Status4K int   `json:"status4k"`
}

// Title is the movie or show something is about.
type Title struct {
	MediaType string // movie or tv
	TMDBID    int64
	TVDBID    int64 // 0 when Seerr doesn't know it
}

// Request is one request. By and DecidedBy are Seerr's user IDs, 0 for nobody.
type Request struct {
	ID, By, DecidedBy int64
	Title             Title
	Status            int
	Available         bool // Seerr says all of it can be watched
	Is4K              bool
	Seasons           []int
	Created, Updated  time.Time
}

// Issue is one reported problem. The first comment describes it.
type Issue struct {
	ID, By, ClosedBy int64
	Title            Title
	Kind             int // 1 video, 2 audio, 3 subtitles, 4 other
	Open             bool
	Season, Episode  int // 0 for all of them
	Created, Updated time.Time
	Comments         []Comment
}

type Comment struct {
	By      int64
	Message string
	Created time.Time
}

// Blocked is a title someone blocked by hand.
type Blocked struct {
	Title   Title
	By      int64
	Created time.Time
}

// Client reads one Seerr.
type Client struct {
	http         *http.Client
	address, key string
}

// New checks the address, which may include the path Seerr is served under,
// and the API key. The key is sent as a header and never follows a redirect.
func New(client *http.Client, address, key string) (*Client, error) {
	address = strings.TrimRight(address, "/")
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || len(address) > 512 ||
		key == "" || len(key) > 256 || strings.ContainsFunc(key, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return nil, ErrAddress
	}
	copied := *client
	copied.Timeout = answerTimeout
	copied.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{http: &copied, address: address, key: key}, nil
}

// errMissing is an answer of 404.
var errMissing = errors.New("not there")

func (c *Client) get(ctx context.Context, path string, query url.Values, out any) error {
	address := c.address + "/api/v1" + path
	if len(query) > 0 {
		address += "?" + query.Encode()
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return ErrAddress
	}
	if path != statusPath {
		request.Header.Set("X-API-Key", c.key)
	}
	request.Header.Set("Accept", "application/json")
	response, err := c.http.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrUnreachable
	}
	defer response.Body.Close()
	switch {
	case response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden:
		return ErrKeyRefused
	case response.StatusCode == http.StatusNotFound:
		return errMissing
	case response.StatusCode >= 500:
		return ErrUnreachable
	case response.StatusCode != http.StatusOK:
		return ErrNotSeerr
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxAnswer+1))
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case err != nil:
		return ErrUnreachable
	case len(body) > maxAnswer:
		return ErrTooLarge
	case json.Unmarshal(body, out) != nil:
		return ErrNotSeerr
	}
	return nil
}

// statusPath answers without a key.
const statusPath = "/status"

// Check makes sure the address is a Seerr before the key is sent there.
func (c *Client) Check(ctx context.Context) error {
	var status struct {
		Version string `json:"version"`
	}
	err := c.get(ctx, statusPath, nil, &status)
	if errors.Is(err, errMissing) || errors.Is(err, ErrKeyRefused) || err == nil && status.Version == "" {
		return ErrNotSeerr
	}
	return err
}

// list reads every page of a list, newest entries first or in the order of
// their IDs, and hands over each entry once. An entry added meanwhile moves
// the others down a page, so some are read twice. progress is told how many
// there are and how many were read.
func (c *Client) list(ctx context.Context, path string, query url.Values, progress func(done, total int), entry func(raw json.RawMessage)) error {
	if query == nil {
		query = url.Values{}
	}
	query.Set("take", strconv.Itoa(pageSize))
	for skip := 0; ; skip += pageSize {
		query.Set("skip", strconv.Itoa(skip))
		var page struct {
			Info *struct {
				Results int `json:"results"`
			} `json:"pageInfo"`
			Results []json.RawMessage `json:"results"`
		}
		if err := c.get(ctx, path, query, &page); err != nil {
			return err
		}
		if page.Info == nil {
			return ErrNotSeerr
		}
		if page.Info.Results > maxEntries {
			return ErrTooLarge
		}
		for _, raw := range page.Results {
			entry(raw)
		}
		done := skip + len(page.Results)
		progress(min(done, page.Info.Results), page.Info.Results)
		if len(page.Results) == 0 || done >= page.Info.Results {
			return nil
		}
		if done > maxEntries {
			return ErrTooLarge
		}
	}
}

func missing(err error) error {
	if errors.Is(err, errMissing) {
		return ErrNotSeerr
	}
	return err
}

// Users reads everyone, by ID.
func (c *Client) Users(ctx context.Context) (map[int64]User, error) {
	users := map[int64]User{}
	err := c.list(ctx, "/user", nil, func(int, int) {}, func(raw json.RawMessage) {
		var user User
		if json.Unmarshal(raw, &user) == nil && user.ID > 0 {
			users[user.ID] = user
		}
	})
	return users, missing(err)
}

type person struct {
	ID int64 `json:"id"`
}

func (p *person) id() int64 {
	if p == nil {
		return 0
	}
	return p.ID
}

func titleOf(mediaType string, m *media) (Title, bool) {
	const most = 1 << 31
	if m == nil || mediaType != "movie" && mediaType != "tv" || m.TMDBID < 1 || m.TMDBID > most {
		return Title{}, false
	}
	t := Title{MediaType: mediaType, TMDBID: m.TMDBID}
	if mediaType == "tv" && m.TVDBID > 0 && m.TVDBID <= most {
		t.TVDBID = m.TVDBID
	}
	return t, true
}

// Requests reads every request for a movie or show. The number returned with
// them is how many entries were left out: other media, or unreadable.
func (c *Client) Requests(ctx context.Context, progress func(done, total int)) ([]Request, int, error) {
	var out []Request
	seen, other := map[int64]bool{}, 0
	err := c.list(ctx, "/request", nil, progress, func(raw json.RawMessage) {
		var v struct {
			ID          int64     `json:"id"`
			Type        string    `json:"type"`
			Status      int       `json:"status"`
			Is4K        bool      `json:"is4k"`
			Media       *media    `json:"media"`
			RequestedBy *person   `json:"requestedBy"`
			ModifiedBy  *person   `json:"modifiedBy"`
			Created     time.Time `json:"createdAt"`
			Updated     time.Time `json:"updatedAt"`
			Seasons     []struct {
				Number int `json:"seasonNumber"`
			} `json:"seasons"`
		}
		failed := json.Unmarshal(raw, &v) != nil
		if v.ID > 0 && seen[v.ID] {
			return
		}
		seen[v.ID] = true
		title, known := titleOf(v.Type, v.Media)
		if failed || !known || v.ID < 1 || v.Status < Pending || v.Status > Completed || v.Created.IsZero() {
			other++
			return
		}
		r := Request{ID: v.ID, By: v.RequestedBy.id(), DecidedBy: v.ModifiedBy.id(), Title: title, Status: v.Status, Is4K: v.Is4K, Created: v.Created, Updated: v.Updated}
		r.Available = v.Status == Completed || !v.Is4K && v.Media.Status == mediaAvailable || v.Is4K && v.Media.Status4K == mediaAvailable
		if v.Type == "tv" {
			for _, s := range v.Seasons {
				if s.Number >= 0 && s.Number <= 1000 {
					r.Seasons = append(r.Seasons, s.Number)
				}
			}
			if len(r.Seasons) == 0 {
				other++
				return
			}
		}
		out = append(out, r)
	})
	return out, other, missing(err)
}

type rawIssue struct {
	ID         int64     `json:"id"`
	Kind       int       `json:"issueType"`
	Status     int       `json:"status"`
	Season     int       `json:"problemSeason"`
	Episode    int       `json:"problemEpisode"`
	CreatedBy  *person   `json:"createdBy"`
	ModifiedBy *person   `json:"modifiedBy"`
	Created    time.Time `json:"createdAt"`
	Updated    time.Time `json:"updatedAt"`
	Media      *struct {
		media
		Type string `json:"mediaType"`
	} `json:"media"`
	Comments []struct {
		ID      int64     `json:"id"`
		User    *person   `json:"user"`
		Message string    `json:"message"`
		Created time.Time `json:"createdAt"`
	} `json:"comments"`
}

// Issues reads every issue about a movie or show with its comments. The number
// returned with them is how many were left out.
func (c *Client) Issues(ctx context.Context, progress func(done, total int)) ([]Issue, int, error) {
	var raws []rawIssue
	seen, other := map[int64]bool{}, 0
	err := c.list(ctx, "/issue", nil, progress, func(raw json.RawMessage) {
		var v rawIssue
		failed := json.Unmarshal(raw, &v) != nil
		if v.ID > 0 && seen[v.ID] {
			return
		}
		seen[v.ID] = true
		if failed || v.ID < 1 {
			other++
			return
		}
		raws = append(raws, v)
	})
	if err != nil {
		return nil, 0, missing(err)
	}
	var out []Issue
	for _, v := range raws {
		var m *media
		kind := ""
		if v.Media != nil {
			m, kind = &v.Media.media, v.Media.Type
		}
		title, known := titleOf(kind, m)
		if !known || v.Created.IsZero() {
			other++
			continue
		}
		// The list leaves out who wrote the replies.
		if len(v.Comments) > 1 {
			var whole rawIssue
			switch err := c.get(ctx, "/issue/"+strconv.FormatInt(v.ID, 10), nil, &whole); {
			case errors.Is(err, errMissing): // deleted meanwhile
				continue
			case err != nil:
				return nil, 0, err
			case whole.ID == v.ID:
				v.Comments = whole.Comments
			}
		}
		i := Issue{ID: v.ID, By: v.CreatedBy.id(), ClosedBy: v.ModifiedBy.id(), Title: title, Kind: v.Kind, Open: v.Status != 2, Created: v.Created, Updated: v.Updated}
		if kind == "tv" && v.Season > 0 && v.Season <= 1000 {
			i.Season = v.Season
			if v.Episode > 0 && v.Episode <= 10000 {
				i.Episode = v.Episode
			}
		}
		for n, comment := range v.Comments {
			by := comment.User.id()
			if n == 0 && by == 0 {
				by = i.By
			}
			i.Comments = append(i.Comments, Comment{By: by, Message: comment.Message, Created: comment.Created})
		}
		out = append(out, i)
	}
	return out, other, nil
}

// Blocked reads the titles people blocked by hand, and leaves out those Seerr
// blocked by their tags. Overseerr has no such list. Asking for the first kind
// only would be refused by versions that don't know the difference.
func (c *Client) Blocked(ctx context.Context, progress func(done, total int)) ([]Blocked, error) {
	var out []Blocked
	seen := map[Title]bool{}
	read := func(path string) error {
		return c.list(ctx, path, nil, progress, func(raw json.RawMessage) {
			var v struct {
				media
				Type    string    `json:"mediaType"`
				User    *person   `json:"user"`
				Tags    *string   `json:"blocklistedTags"`
				OldTags *string   `json:"blacklistedTags"`
				Created time.Time `json:"createdAt"`
			}
			if json.Unmarshal(raw, &v) != nil || v.Tags != nil || v.OldTags != nil {
				return
			}
			if title, known := titleOf(v.Type, &v.media); known && !seen[title] {
				seen[title] = true
				out = append(out, Blocked{Title: title, By: v.User.id(), Created: v.Created})
			}
		})
	}
	// It was called the blacklist before.
	err := read("/blocklist")
	if errors.Is(err, errMissing) {
		err = read("/blacklist")
	}
	if errors.Is(err, errMissing) {
		return nil, nil
	}
	return out, err
}
