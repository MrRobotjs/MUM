package arrapp

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// Title is one movie, episode or album as Keep searching sees it.
type Title struct {
	ID int64
	// Alone searches this title and nothing else. Together searches the
	// season or artist it belongs to, and has no key when there is neither.
	Alone, Together Search
	Monitored       bool    // with the series or artist it belongs to
	Tags            []int64 // the movie's, series' or artist's
	// Released is when it came out; Dated is false when that isn't known.
	Released time.Time
	Dated    bool
	// Unavailable is set when the app itself says it isn't out yet.
	Unavailable bool
	// DateOptional is set for kinds that often have no date: those are
	// searched without one.
	DateOptional bool
	// Upgradable is set when every file is there and none is below the
	// cutoff, so only an upgrade search would look for it.
	Upgradable bool
}

// Search is one search an app can be told to run: the key it is remembered
// by, a title for the run log and the command. Items are the movies, episodes
// or albums it covers.
type Search struct {
	Key     string
	Title   string
	Command map[string]any
	Items   []int64
	Order   int64 // sort key for searches in chronological order
}

// WantedPageSize is how many titles one page of a Wanted list holds.
const WantedPageSize = 50

// WantedPage is one page of a Wanted list, and how long the whole list is.
type WantedPage struct {
	Total  int
	Titles []Title
}

// Wanted reads one page of the monitored titles on Wanted → Missing
// ("missing") or Cutoff Unmet ("cutoff"), by release date when oldestFirst is
// set.
func (c *Client) Wanted(ctx context.Context, list string, page int, oldestFirst bool) (WantedPage, error) {
	return c.wantedPage(ctx, c.client, list, page, WantedPageSize, oldestFirst)
}

// A whole Wanted list is read in larger pages, up to 50,000 titles.
const (
	wholePageSize = 500
	wholePages    = 100
)

// WantedAll reads every monitored title on a Wanted list. Complete is false
// when the list is longer than that, or changed while it was read so that its
// pages don't add up.
func (c *Client) WantedAll(ctx context.Context, list string) (titles []Title, complete bool, err error) {
	seen := map[int64]bool{}
	total := 0
	for page := 1; page <= wholePages; page++ {
		result, err := c.wantedPage(ctx, c.slow, list, page, wholePageSize, true)
		if err != nil {
			return nil, false, err
		}
		if page == 1 {
			total = result.Total
		} else if result.Total != total {
			return titles, false, nil
		}
		for _, t := range result.Titles {
			if seen[t.ID] {
				return titles, false, nil
			}
			seen[t.ID] = true
		}
		titles = append(titles, result.Titles...)
		if len(result.Titles) < wholePageSize || len(titles) >= total {
			break
		}
	}
	return titles, len(titles) == total, nil
}

func (c *Client) wantedPage(ctx context.Context, client *http.Client, list string, page, size int, oldestFirst bool) (WantedPage, error) {
	path := "/wanted/missing"
	if list == "cutoff" {
		path = "/wanted/cutoff"
	}
	query := url.Values{"page": {strconv.Itoa(page)}, "pageSize": {strconv.Itoa(size)}, "monitored": {"true"}}
	maps.Copy(query, c.def.WantedInclude)
	if oldestFirst {
		query.Set("sortKey", c.def.WantedSort)
		query.Set("sortDirection", "ascending")
	}
	var reply struct {
		TotalRecords int               `json:"totalRecords"`
		Records      []json.RawMessage `json:"records"`
	}
	if err := c.getWith(ctx, client, path, query, &reply); err != nil {
		return WantedPage{}, err
	}
	if reply.TotalRecords < 0 || reply.TotalRecords > 10_000_000 || len(reply.Records) > size {
		return WantedPage{}, ErrMalformed
	}
	result := WantedPage{Total: reply.TotalRecords, Titles: make([]Title, 0, len(reply.Records))}
	for _, record := range reply.Records {
		title, err := c.def.ReadWanted(record)
		if err != nil {
			return WantedPage{}, ErrMalformed
		}
		result.Titles = append(result.Titles, title)
	}
	return result, nil
}
