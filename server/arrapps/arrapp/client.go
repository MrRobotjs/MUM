package arrapp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"app/server/providers/provider"
)

// Client talks to one app. Requests go only to the configured origin plus
// fixed API paths, redirects are refused so the key never leaves that origin,
// and every response is size-bounded.
type Client struct {
	def    Definition
	api    string // the app's address and its API's path
	key    string
	client *http.Client
	slow   *http.Client // for whole-library lists, which take an app longer
}

// slowTimeout is how long an app may take over a whole-library list.
const slowTimeout = 90 * time.Second

// listLimit bounds the library, series and episode lists.
const listLimit = 200_000

// NewClient checks the address and key and builds a client.
func NewClient(def Definition, cfg Config) (*Client, error) {
	address := NormalURL(cfg.URL)
	if !ValidURL(address) || !validKey(cfg.Key) {
		return nil, ErrInput
	}
	if cfg.HTTP == nil {
		cfg.HTTP = &http.Client{Timeout: 10 * time.Second}
	}
	copied := *cfg.HTTP
	copied.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	slow := copied
	slow.Timeout = max(slow.Timeout, slowTimeout)
	return &Client{def: def, api: address + def.APIPath, key: cfg.Key, client: &copied, slow: &slow}, nil
}

// Get reads path, which is under the API, into out.
func (c *Client) Get(ctx context.Context, path string, query url.Values, out any) error {
	return c.getWith(ctx, c.client, path, query, out)
}

func (c *Client) getWith(ctx context.Context, client *http.Client, path string, query url.Values, out any) error {
	reply, err := c.open(ctx, client, path, query)
	if err != nil {
		return err
	}
	defer reply.Close()
	// A page of the queue or a Wanted list carries every title's details, up
	// to about 20 KB each.
	const limit = 32 << 20
	body, err := io.ReadAll(io.LimitReader(reply, limit+1))
	if err != nil || len(body) > limit || json.Unmarshal(body, out) != nil {
		return ErrMalformed
	}
	return nil
}

func (c *Client) request(ctx context.Context, method, path string, query url.Values, body io.Reader) (*http.Request, error) {
	address := c.api + path
	if len(query) > 0 {
		address += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return nil, ErrInput
	}
	req.Header.Set("X-Api-Key", c.key)
	req.Header.Set("Accept", "application/json")
	return req, nil
}

// open sends a GET and returns the reply's body, which the caller closes.
func (c *Client) open(ctx context.Context, client *http.Client, path string, query url.Values) (io.ReadCloser, error) {
	req, err := c.request(ctx, http.MethodGet, path, query, nil)
	if err != nil {
		return nil, err
	}
	response, err := client.Do(req)
	if err != nil {
		return nil, ErrUnreachable
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		response.Body.Close()
		return nil, &provider.HTTPError{StatusCode: response.StatusCode}
	}
	return response.Body, nil
}

// List reads a whole-library list, calling each once per item with the
// function that decodes it. These lists carry every title's details and run to
// hundreds of megabytes, so they are read an item at a time and never held
// whole.
func (c *Client) List(ctx context.Context, path string, each func(decode func(any) error) error) error {
	reply, err := c.open(ctx, c.slow, path, nil)
	if err != nil {
		return err
	}
	defer reply.Close()
	return decodeList(io.LimitReader(reply, 1<<30), each)
}

// decodeList reads one JSON array, calling each once per item.
func decodeList(r io.Reader, each func(decode func(any) error) error) error {
	decoder := json.NewDecoder(r)
	if start, err := decoder.Token(); err != nil || start != json.Delim('[') {
		return ErrMalformed
	}
	for count := 0; decoder.More(); count++ {
		if count >= listLimit || each(decoder.Decode) != nil {
			return ErrMalformed
		}
	}
	if end, err := decoder.Token(); err != nil || end != json.Delim(']') {
		return ErrMalformed
	}
	if _, err := decoder.Token(); err != io.EOF {
		return ErrMalformed
	}
	return nil
}

// Send writes a JSON body with POST or PUT. The reply is read (bounded) and,
// when out is not nil, decoded into it. A failed write is reported without
// the reply's text.
func (c *Client) Send(ctx context.Context, method, path string, body, out any) error {
	encoded, err := json.Marshal(body)
	if err != nil || method != http.MethodPost && method != http.MethodPut {
		return ErrInput
	}
	req, err := c.request(ctx, method, path, nil, bytes.NewReader(encoded))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	response, err := c.client.Do(req)
	if err != nil {
		return ErrUnreachable
	}
	defer response.Body.Close()
	const limit = 4 << 20
	reply, readErr := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return &provider.HTTPError{StatusCode: response.StatusCode}
	}
	if out == nil {
		return nil
	}
	if readErr != nil || len(reply) > limit || json.Unmarshal(reply, out) != nil {
		return ErrMalformed
	}
	return nil
}

// SendRemoval sends one monitoring update or a bodyless delete. A lost
// response or an unexpected reply requires review before another attempt.
func (c *Client) SendRemoval(ctx context.Context, method, path string, query url.Values, body any) error {
	var payload io.Reader
	switch method {
	case http.MethodPut:
		encoded, err := json.Marshal(body)
		if err != nil {
			return ErrInput
		}
		payload = bytes.NewReader(encoded)
	case http.MethodDelete:
		if len(query) == 0 || body != nil {
			return ErrInput
		}
	default:
		return ErrInput
	}
	req, err := c.request(ctx, method, path, query, payload)
	if err != nil {
		return err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	response, err := c.client.Do(req)
	if err != nil {
		return ErrRemovalUncertain
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusNoContent {
		return ErrRemovalUncertain
	}
	const limit = 4 << 20
	reply, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil || len(reply) > limit || len(reply) > 0 && !json.Valid(reply) {
		return ErrRemovalUncertain
	}
	return nil
}

// Search tells the app to search for a title.
func (c *Client) Search(ctx context.Context, s Search) error {
	return c.Send(ctx, http.MethodPost, "/command", s.Command, nil)
}

// Status asks what is running at the address. A different application is
// ErrWrongApp and an unreadable version ErrMalformed; how old the version is
// isn't checked.
func (c *Client) Status(ctx context.Context) (version string, err error) {
	var status struct {
		AppName string `json:"appName"`
		Version string `json:"version"`
	}
	if err := c.Get(ctx, "/system/status", nil, &status); err != nil {
		return "", err
	}
	if !strings.EqualFold(status.AppName, c.def.Name) {
		return "", ErrWrongApp
	}
	if status.Version == "" || len(status.Version) > 64 {
		return "", ErrMalformed
	}
	return status.Version, nil
}

// Profile is a quality or metadata profile.
type Profile struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type RootFolder struct {
	Path      string `json:"path"`
	FreeSpace int64  `json:"free_space"`
}

type Tag struct {
	ID    int64  `json:"id"`
	Label string `json:"label"`
}

// Inspection is what an app offers for the defaults form.
type Inspection struct {
	Version         string    `json:"version"`
	QualityProfiles []Profile `json:"quality_profiles"`
	// MetadataProfiles are empty for an app that has none.
	MetadataProfiles []Profile    `json:"metadata_profiles"`
	RootFolders      []RootFolder `json:"root_folders"`
	Tags             []Tag        `json:"tags"`
}

// profiles reads a list of quality or metadata profiles.
func (c *Client) profiles(ctx context.Context, path string) ([]Profile, error) {
	var found []Profile
	if err := c.Get(ctx, path, nil, &found); err != nil {
		return nil, err
	}
	if len(found) > 500 {
		return nil, ErrMalformed
	}
	profiles := []Profile{}
	for _, p := range found {
		if p.ID < 1 || p.Name == "" || len(p.Name) > 200 {
			return nil, ErrMalformed
		}
		profiles = append(profiles, p)
	}
	return profiles, nil
}

// Inspect checks the application and version, then reads its profiles, root
// folders and tags. Any missing or malformed part fails the whole read.
func (c *Client) Inspect(ctx context.Context) (Inspection, error) {
	var result Inspection
	version, err := c.Status(ctx)
	if err != nil {
		return result, err
	}
	majorText, _, _ := strings.Cut(version, ".")
	major, err := strconv.Atoi(majorText)
	if err != nil {
		return result, ErrMalformed
	}
	if major < c.def.MinimumMajor {
		return result, ErrVersion
	}
	result.Version = version

	if result.QualityProfiles, err = c.profiles(ctx, "/qualityprofile"); err != nil {
		return result, err
	}
	result.MetadataProfiles = []Profile{}
	if c.def.MetadataProfiles {
		if result.MetadataProfiles, err = c.profiles(ctx, "/metadataprofile"); err != nil {
			return result, err
		}
	}
	var folders []struct {
		Path       string `json:"path"`
		Accessible *bool  `json:"accessible"`
		FreeSpace  int64  `json:"freeSpace"`
	}
	if err := c.Get(ctx, "/rootfolder", nil, &folders); err != nil {
		return result, err
	}
	var tags []Tag
	if err := c.Get(ctx, "/tag", nil, &tags); err != nil {
		return result, err
	}
	if len(folders) > 500 || len(tags) > 1000 {
		return result, ErrMalformed
	}
	result.RootFolders = []RootFolder{}
	for _, f := range folders {
		if f.Path == "" || len(f.Path) > 1024 {
			return result, ErrMalformed
		}
		// Folders the server reports as unreachable are not offered.
		if f.Accessible != nil && !*f.Accessible {
			continue
		}
		result.RootFolders = append(result.RootFolders, RootFolder{Path: f.Path, FreeSpace: max(f.FreeSpace, 0)})
	}
	result.Tags = []Tag{}
	for _, t := range tags {
		if t.ID < 1 || t.Label == "" || len(t.Label) > 200 {
			return result, ErrMalformed
		}
		result.Tags = append(result.Tags, t)
	}
	return result, nil
}
