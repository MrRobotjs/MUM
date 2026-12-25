package arrapp

import (
	"context"
	"net/http"
	"strings"
)

// Request is a requested title and how the app should add it.
type Request struct {
	TMDBID, TVDBID int64
	AlbumID        string // MusicBrainz release group, for an album
	Seasons        []int  // of a show
	QualityProfile int64
	RootFolder     string
	Tags           []int64
	// SearchOnAdd searches for the title once it is added or monitored.
	SearchOnAdd bool

	MinimumAvailability string // movies
	SeriesType          string // shows
	SeasonFolders       bool   // shows
	MetadataProfile     int64  // the artists of albums
}

// Record is a title as the app returns it. It is kept whole so a PUT sends
// back every field the app gave.
type Record map[string]any

// ID is the title's ID in the app, or 0 for one it doesn't have.
func (r Record) ID() int64 {
	n, _ := r["id"].(float64)
	if n < 1 || n > 1<<53 {
		return 0
	}
	return int64(n)
}

func (r Record) Flag(name string) bool {
	b, _ := r[name].(bool)
	return b
}

// Text is a field's words, or nothing when it has none.
func (r Record) Text(name string) string {
	s, _ := r[name].(string)
	return s
}

// NumberIs reports whether a field holds this number.
func (r Record) NumberIs(name string, want int64) bool {
	n, _ := r[name].(float64)
	return int64(n) == want
}

// Fill sets what every new title is added with.
func (r Record) Fill(want Request) {
	delete(r, "id")
	r["qualityProfileId"], r["rootFolderPath"], r["monitored"], r["tags"] = want.QualityProfile, want.RootFolder, true, want.Tags
}

// LookupTitle is a movie or show found by searching the app, with the facts a
// title page shows.
type LookupTitle struct {
	Title    string   `json:"title"`
	Year     int      `json:"year"`
	Overview string   `json:"overview"`
	TMDBID   int64    `json:"tmdbId"`
	TVDBID   int64    `json:"tvdbId"`
	Images   []Image  `json:"images"`
	Runtime  int      `json:"runtime"`
	Genres   []string `json:"genres"`
	Status   string   `json:"status"`
	Network  string   `json:"network"`
	Studio   string   `json:"studio"`
	IMDBID   string   `json:"imdbId"`
	Seasons  []struct {
		Number     int `json:"seasonNumber"`
		Statistics *struct {
			Episodes int `json:"totalEpisodeCount"`
		} `json:"statistics"`
	} `json:"seasons"`
}

// RequesterTag returns the ID of the tag with this label, creating it when
// the app has none. A create whose reply is lost is found by looking again,
// so the tag is never made twice.
func (c *Client) RequesterTag(ctx context.Context, label string) (int64, error) {
	find := func() (int64, error) {
		var tags []Tag
		if err := c.Get(ctx, "/tag", nil, &tags); err != nil {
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
	var created Tag
	sendErr := c.Send(ctx, http.MethodPost, "/tag", map[string]string{"label": label}, &created)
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
	return 0, ErrMalformed
}

// RequesterTagLabel names a requester in the characters the apps accept in a
// tag (lower-case letters, digits and dashes), with the start of their
// account ID so two people with the same name get different tags.
func RequesterTagLabel(name, account string) string {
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
