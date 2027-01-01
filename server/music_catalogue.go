package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Albums on Discover come from two public catalogues that need no key.
// ListenBrainz says what is played most, what is new and describes an album;
// MusicBrainz is searched, and describes the albums ListenBrainz doesn't know.
// An album is a MusicBrainz release group, which covers all of its editions
// (releases). Answers are only kept in memory.

const (
	musicBrainzAPI  = "https://musicbrainz.org/ws/2"
	listenBrainzAPI = "https://api.listenbrainz.org/1"
	// MusicBrainz takes one request a second from each address.
	musicBrainzGap = 1100 * time.Millisecond
	// ListenBrainz asks each application for no more than one a second.
	listenBrainzGap = 1050 * time.Millisecond
	// A service that says how long to wait is believed up to this long.
	musicHoldMax = time.Minute
	// MusicBrainz often answers that it is busy; another try usually works.
	musicTries = 4
	// ListenBrainz at times drops many of its connections. That fails quickly
	// and never reaches the service, so it is tried more often.
	connectionTries   = 10
	listenBrainzPause = 400 * time.Millisecond
	// A search is asked once: whoever asked is told that MusicBrainz is busy
	// and can ask again.
	musicSearchTries = 1
	// An old answer that couldn't be renewed is used this much longer.
	musicOldAnswerTTL = 5 * time.Minute

	musicAnswerTimeout = 25 * time.Second
	musicBodyLimit     = 16 << 20
	musicAnswerLimit   = 500

	// ListenBrainz ranks at most 1,000 albums and gives 100 at a time.
	chartBlock  = 100
	chartBlocks = 10
	// A rare genre can take every block. Whoever asked is told to ask again
	// after this long, which carries on from the blocks read so far.
	chartTime   = 20 * time.Second
	newAlbumsIn = "30"
	albumSearch = 100
	// ListenBrainz can't take an address naming many more albums than this.
	albumFactsBlock = 50

	albumTrackMax = 500
)

var (
	// Both services ask clients to say what they are and where to reach the
	// people behind them.
	musicUserAgent = "MUM/" + version + " ( https://github.com/MrRobotjs/MUM )"

	errMusicUnavailable = errors.New("music catalogue unavailable")
	errAlbumNotFound    = errors.New("album not found")
	// errMusicBusy is for MusicBrainz not answering this time; asking again
	// usually works.
	errMusicBusy = fmt.Errorf("busy: %w", errMusicUnavailable)
	// errMusicConnection is for a request that got no answer at all.
	errMusicConnection = fmt.Errorf("no answer: %w", errMusicUnavailable)

	musicBrainzID = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

	// chartRanges maps a sort to the time ListenBrainz ranks plays over.
	chartRanges = map[string]string{"popular-week": "this_week", "popular-month": "this_month", "popular-year": "this_year", "popular-all": "all_time"}
	// spokenAlbums are the kinds of album that aren't music.
	spokenAlbums = []string{"Audiobook", "Audio drama", "Interview", "Spokenword"}
)

// catalogueAlbum is one album as the catalogues describe it.
type catalogueAlbum struct {
	ID, Title, Artist, Type, Date string
	cover                         string
	// genres are in lower case, and only known for albums in a list.
	genres []string
}

type albumTrack struct {
	Disc       int    `json:"disc"`
	Position   int    `json:"position"`
	Title      string `json:"title"`
	DurationMS *int64 `json:"duration_ms"`
	// Artist is set when the track isn't by the album's artist.
	Artist string `json:"artist"`
}

type albumDetails struct {
	catalogueAlbum
	Kinds  []string
	Genres []string
	Label  string
	Tracks []albumTrack
	// Artists are the ones the album is credited to.
	Artists []albumArtist
}

// musicKeep says how long a kind of answer is remembered.
type musicKeep struct {
	ttl time.Duration
	// list is set for the browsing lists. There are few of them, so an old
	// one stays, and is shown while a newer one is fetched.
	list bool
}

var (
	keepList   = musicKeep{ttl: 6 * time.Hour, list: true}
	keepSearch = musicKeep{ttl: time.Hour}
	keepAlbum  = musicKeep{ttl: 24 * time.Hour}
	keepGenres = musicKeep{ttl: 7 * 24 * time.Hour, list: true}
)

// musicAnswer is one remembered answer; callers asking the same thing while
// it is being fetched wait for it together.
type musicAnswer struct {
	done    chan struct{}
	expires time.Time
	list    bool
	// renewing is set while a list's replacement is being fetched.
	renewing bool
	albums   []catalogueAlbum
	details  albumDetails
	genres   []string
	artist   musicArtist
	// photo is a reference to an artist's picture, empty when there is none.
	photo string
	err   error
}

type musicCatalogue struct {
	musicBrainz, listenBrainz string
	http                      *http.Client
	// brainzTurns and listenTurns space the requests to each service.
	brainzTurns, listenTurns musicTurns
	// chartTime and rowsTime are how long a chart and a genre's rows are waited for.
	pause, chartTime, rowsTime time.Duration

	mu      sync.Mutex
	answers map[string]*musicAnswer
}

// musicTurns spaces requests to one service. The catalogue's lock guards next.
type musicTurns struct {
	gap time.Duration
	// next is when the service may be asked again.
	next time.Time
}

func newMusicCatalogue() *musicCatalogue {
	refuse := func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	// A connection that hangs while it is being set up is given up early, so
	// there is time for another.
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSHandshakeTimeout = 3 * time.Second
	return &musicCatalogue{
		musicBrainz: musicBrainzAPI, listenBrainz: listenBrainzAPI, pause: listenBrainzPause, chartTime: chartTime, rowsTime: genreRowsTime,
		brainzTurns: musicTurns{gap: musicBrainzGap}, listenTurns: musicTurns{gap: listenBrainzGap},
		http:    &http.Client{Timeout: 15 * time.Second, CheckRedirect: refuse, Transport: transport},
		answers: map[string]*musicAnswer{},
	}
}

// answer returns the remembered answer for key, fetching it when missing or
// old. An old list is returned at once and renewed behind it. A failure is
// shared with those waiting but not remembered; when there is an old answer,
// that one is used instead.
func (c *musicCatalogue) answer(ctx context.Context, key string, keep musicKeep, fetch func(context.Context, *musicAnswer) error) (*musicAnswer, error) {
	now := time.Now()
	c.mu.Lock()
	got := c.answers[key]
	if got == nil || !got.expires.IsZero() && !now.Before(got.expires) && !got.renewing {
		old, fresh := got, &musicAnswer{done: make(chan struct{}), list: keep.list}
		if old != nil && keep.list {
			old.renewing = true
		} else {
			c.forgetOld(now)
			c.answers[key], got = fresh, fresh
		}
		// The fetch is not tied to the first caller, so a cancelled page
		// load doesn't fail the others waiting on it.
		go func() {
			fetchCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), musicAnswerTimeout)
			defer cancel()
			err := fetch(fetchCtx, fresh)
			c.mu.Lock()
			fresh.err, fresh.expires = err, time.Now().Add(keep.ttl)
			switch {
			case err == nil:
				c.answers[key] = fresh
			case old != nil && keep.list:
				old.renewing, old.expires = false, time.Now().Add(musicOldAnswerTTL)
			case old != nil && !errors.Is(err, errAlbumNotFound):
				fresh.albums, fresh.details, fresh.artist, fresh.photo, fresh.err, fresh.expires = old.albums, old.details, old.artist, old.photo, nil, time.Now().Add(musicOldAnswerTTL)
			case c.answers[key] == fresh:
				delete(c.answers, key)
			}
			c.mu.Unlock()
			close(fresh.done)
		}()
	}
	c.mu.Unlock()
	select {
	case <-got.done:
		return got, got.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// forgetOld makes room for one more answer: expired ones go first, then the
// one that would expire soonest. The lists stay, and an answer being fetched
// has no expiry yet.
func (c *musicCatalogue) forgetOld(now time.Time) {
	soonest := ""
	for key, got := range c.answers {
		switch {
		case got.list || got.expires.IsZero():
		case !now.Before(got.expires):
			delete(c.answers, key)
		case soonest == "" || got.expires.Before(c.answers[soonest].expires):
			soonest = key
		}
	}
	if len(c.answers) >= musicAnswerLimit && soonest != "" {
		delete(c.answers, soonest)
	}
}

// waitTurn waits until a service may be asked again.
func (c *musicCatalogue) waitTurn(ctx context.Context, turns *musicTurns) error {
	c.mu.Lock()
	now := time.Now()
	turn := turns.next
	if turn.Before(now) {
		turn = now
	}
	// A turn that can't come in time isn't taken from anyone else.
	if deadline, ok := ctx.Deadline(); ok && turn.After(deadline) {
		c.mu.Unlock()
		return errMusicBusy
	}
	turns.next = turn.Add(turns.gap)
	c.mu.Unlock()
	timer := time.NewTimer(time.Until(turn))
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return errMusicBusy
	}
}

// holdOff keeps a service from being asked for as long as it says, in seconds.
func (c *musicCatalogue) holdOff(turns *musicTurns, seconds string) {
	wait, err := strconv.Atoi(seconds)
	if err != nil || wait <= 0 {
		return
	}
	until := time.Now().Add(min(time.Duration(min(wait, 3600))*time.Second, musicHoldMax))
	c.mu.Lock()
	defer c.mu.Unlock()
	if turns.next.Before(until) {
		turns.next = until
	}
}

// ask makes one request and decodes the JSON answer into out; a *string gets
// the answer as it is. again is true when trying once more may help.
func (c *musicCatalogue) ask(ctx context.Context, turns *musicTurns, address string, body, out any) (again bool, err error) {
	method, sent := http.MethodGet, io.Reader(nil)
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return false, err
		}
		method, sent = http.MethodPost, bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, address, sent)
	if err != nil {
		return false, errMusicUnavailable
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", musicUserAgent)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	response, err := c.http.Do(req)
	if err != nil {
		return true, errMusicConnection
	}
	defer response.Body.Close()
	switch {
	case response.StatusCode == http.StatusNotFound:
		return false, errAlbumNotFound
	case response.StatusCode == http.StatusTooManyRequests || response.StatusCode >= 500:
		if response.StatusCode == http.StatusTooManyRequests {
			c.holdOff(turns, response.Header.Get("X-RateLimit-Reset-In"))
		}
		return true, errMusicUnavailable
	case response.StatusCode != http.StatusOK:
		return false, errMusicUnavailable
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, musicBodyLimit+1))
	if err != nil {
		return true, errMusicUnavailable
	}
	if text, ok := out.(*string); ok && len(raw) <= musicBodyLimit {
		*text = string(raw)
		return false, nil
	}
	if len(raw) > musicBodyLimit || json.Unmarshal(raw, out) != nil {
		return false, errMusicUnavailable
	}
	return false, nil
}

// askMusicBrainz asks up to tries times, and fails with errMusicBusy when once
// more could still help.
func (c *musicCatalogue) askMusicBrainz(ctx context.Context, path string, query url.Values, tries int, out any) error {
	if !query.Has("fmt") {
		query.Set("fmt", "json")
	}
	for try := 1; ; try++ {
		if err := c.waitTurn(ctx, &c.brainzTurns); err != nil {
			return err
		}
		again, err := c.ask(ctx, &c.brainzTurns, c.musicBrainz+path+"?"+query.Encode(), nil, out)
		switch {
		case err == nil || !again:
			return err
		case try >= tries || ctx.Err() != nil:
			return errMusicBusy
		}
	}
}

func (c *musicCatalogue) askListenBrainz(ctx context.Context, path string, query url.Values, body, out any) error {
	address := c.listenBrainz + path
	if len(query) > 0 {
		address += "?" + query.Encode()
	}
	dropped := false
	for try := 1; ; try++ {
		// A dropped connection never reached the service, so its turn is still unused.
		if !dropped {
			if err := c.waitTurn(ctx, &c.listenTurns); err != nil {
				return err
			}
		}
		again, err := c.ask(ctx, &c.listenTurns, address, body, out)
		dropped = errors.Is(err, errMusicConnection)
		tries := musicTries
		if dropped {
			tries = connectionTries
		}
		if err == nil || !again || try >= tries {
			return err
		}
		if !dropped {
			continue
		}
		timer := time.NewTimer(c.pause)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return err
		}
	}
}

// albumCover names a cover on the Cover Art Archive: a chosen edition's
// picture, or whichever the album has when none is known.
func albumCover(album, edition string, picture int64) string {
	ref := "covers/release-group/" + album + "/front.jpg"
	if edition != "" && picture > 0 {
		ref = "covers/release/" + edition + "/" + strconv.FormatInt(picture, 10) + ".jpg"
	}
	if !validImageRef(ref) {
		return ""
	}
	return ref
}

// albumFacts is what ListenBrainz knows about an album without asking
// MusicBrainz: its name, type, first release, cover and tags.
type albumFacts struct {
	Group struct {
		Name    string `json:"name"`
		Type    string `json:"type"`
		Date    string `json:"date"`
		Edition string `json:"caa_release_mbid"`
		Picture int64  `json:"caa_id"`
	} `json:"release_group"`
	Tags struct {
		Album  []musicTag `json:"release_group"`
		Artist []musicTag `json:"artist"`
	} `json:"tag"`
}

type musicTag struct {
	Name  string `json:"tag"`
	Count int    `json:"count"`
	// Genre is empty for a tag that isn't a genre.
	Genre string `json:"genre_mbid"`
}

// genres are the album's, or its artist's when it was given none, the ones
// most people gave it first.
func (f albumFacts) genres() []string {
	genres := []string{}
	for _, tags := range [][]musicTag{f.Tags.Album, f.Tags.Artist} {
		byVotes := slices.SortedStableFunc(slices.Values(tags), func(x, y musicTag) int { return cmp.Compare(y.Count, x.Count) })
		for _, tag := range byVotes {
			if tag.Genre != "" {
				genres = appendGenre(genres, tag.Name)
			}
		}
		if len(genres) > 0 {
			break
		}
	}
	return genres
}

func (c *musicCatalogue) facts(ctx context.Context, ids []string) (map[string]albumFacts, error) {
	out := map[string]albumFacts{}
	for block := range slices.Chunk(ids, albumFactsBlock) {
		part := map[string]albumFacts{}
		if err := c.askListenBrainz(ctx, "/metadata/release_group/", url.Values{"release_group_mbids": {strings.Join(block, ",")}, "inc": {"tag"}}, nil, &part); err != nil {
			return out, err
		}
		maps.Copy(out, part)
	}
	return out, nil
}

// chartPart reads one block of the most played albums. The chart lists
// singles too and names no types, so those are looked up and singles left
// out, as are entries MusicBrainz doesn't know.
func (c *musicCatalogue) chartPart(ctx context.Context, span string, block int) (*musicAnswer, error) {
	return c.answer(ctx, "chart/"+span+"/"+strconv.Itoa(block), keepList, func(ctx context.Context, out *musicAnswer) error {
		var chart struct {
			Payload struct {
				Albums []struct {
					ID     string `json:"release_group_mbid"`
					Title  string `json:"release_group_name"`
					Artist string `json:"artist_name"`
				} `json:"release_groups"`
			} `json:"payload"`
		}
		query := url.Values{"range": {span}, "count": {strconv.Itoa(chartBlock)}, "offset": {strconv.Itoa(block * chartBlock)}}
		if err := c.askListenBrainz(ctx, "/stats/sitewide/release-groups", query, nil, &chart); err != nil {
			return errMusicUnavailable
		}
		ids := []string{}
		for _, e := range chart.Payload.Albums {
			if musicBrainzID.MatchString(e.ID) && !slices.Contains(ids, e.ID) {
				ids = append(ids, e.ID)
			}
		}
		facts, err := c.facts(ctx, ids)
		if err != nil {
			return errMusicUnavailable
		}
		for _, e := range chart.Payload.Albums {
			f, known := facts[e.ID]
			if !known || f.Group.Type != "Album" && f.Group.Type != "EP" {
				continue
			}
			out.albums = appendAlbum(out.albums, catalogueAlbum{ID: e.ID, Title: e.Title, Artist: e.Artist, Type: f.Group.Type, Date: f.Group.Date,
				cover: albumCover(e.ID, f.Group.Edition, f.Group.Picture), genres: f.genres()})
		}
		return nil
	})
}

// appendAlbum adds an album once, with its text cut to size.
func appendAlbum(albums []catalogueAlbum, album catalogueAlbum) []catalogueAlbum {
	album.Title, album.Artist = clip(album.Title, 300), clip(album.Artist, 300)
	if album.Title == "" || !musicBrainzID.MatchString(album.ID) || slices.ContainsFunc(albums, func(a catalogueAlbum) bool { return a.ID == album.ID }) {
		return albums
	}
	return append(albums, album)
}

// chart returns one page of the most played albums that pass the filter, and
// whether more follow. Blocks are read only as far as the page needs. It fails
// with errMusicBusy when that takes too long; the blocks read are remembered.
func (c *musicCatalogue) chart(ctx context.Context, span string, filter albumFilter, page, size int) ([]catalogueAlbum, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, c.chartTime)
	defer cancel()
	albums := []catalogueAlbum{}
	for block := 0; block < chartBlocks && len(albums) <= page*size; block++ {
		part, err := c.chartPart(ctx, span, block)
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			return nil, false, errMusicBusy
		case err != nil:
			return nil, false, err
		}
		for _, album := range filter.pick(part.albums) {
			albums = appendAlbum(albums, album)
		}
	}
	return albumPage(albums, page, size), len(albums) > page*size, nil
}

func albumPage(albums []catalogueAlbum, page, size int) []catalogueAlbum {
	from := min((page-1)*size, len(albums))
	return albums[from:min(from+size, len(albums))]
}

// newAlbums returns the last weeks' albums and EPs, newest first. The full
// list is mostly bare entries for unknown singles, so only albums with a
// cover are kept.
func (c *musicCatalogue) newAlbums(ctx context.Context) ([]catalogueAlbum, error) {
	got, err := c.answer(ctx, "new", keepList, func(ctx context.Context, out *musicAnswer) error {
		var fresh struct {
			Payload struct {
				Albums []struct {
					ID      string   `json:"release_group_mbid"`
					Title   string   `json:"release_name"`
					Artist  string   `json:"artist_credit_name"`
					Type    string   `json:"release_group_primary_type"`
					Kind    string   `json:"release_group_secondary_type"`
					Date    string   `json:"release_date"`
					Edition string   `json:"caa_release_mbid"`
					Picture int64    `json:"caa_id"`
					Tags    []string `json:"release_tags"`
				} `json:"releases"`
			} `json:"payload"`
		}
		query := url.Values{"days": {newAlbumsIn}, "sort": {"release_date"}, "past": {"true"}, "future": {"false"}}
		if err := c.askListenBrainz(ctx, "/explore/fresh-releases/", query, nil, &fresh); err != nil {
			return errMusicUnavailable
		}
		seen := map[string]bool{}
		for _, e := range fresh.Payload.Albums {
			if seen[e.ID] || !musicBrainzID.MatchString(e.ID) || e.Type != "Album" && e.Type != "EP" || slices.Contains(spokenAlbums, e.Kind) || e.Edition == "" || e.Picture <= 0 {
				continue
			}
			title := clip(e.Title, 300)
			if title == "" {
				continue
			}
			seen[e.ID] = true
			genres := []string{}
			for _, tag := range e.Tags {
				genres = appendGenre(genres, tag)
			}
			out.albums = append(out.albums, catalogueAlbum{ID: e.ID, Title: title, Artist: clip(e.Artist, 300), Type: e.Type, Date: e.Date, cover: albumCover(e.ID, e.Edition, e.Picture), genres: genres})
		}
		slices.SortStableFunc(out.albums, func(x, y catalogueAlbum) int { return strings.Compare(y.Date, x.Date) })
		return nil
	})
	if err != nil {
		return nil, err
	}
	return got.albums, nil
}

type artistCredit []struct {
	Name   string `json:"name"`
	Join   string `json:"joinphrase"`
	Artist struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Type string `json:"type"`
	} `json:"artist"`
}

func (credit artistCredit) String() string {
	var name strings.Builder
	for _, artist := range credit {
		name.WriteString(artist.Name)
		name.WriteString(artist.Join)
	}
	return clip(name.String(), 300)
}

type musicBrainzAlbum struct {
	ID       string       `json:"id"`
	Title    string       `json:"title"`
	Type     string       `json:"primary-type"`
	Kinds    []string     `json:"secondary-types"`
	Date     string       `json:"first-release-date"`
	Artist   artistCredit `json:"artist-credit"`
	Releases []struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		Date   string `json:"date"`
		Media  []struct {
			Tracks int `json:"track-count"`
		} `json:"media"`
	} `json:"releases"`
	Genres []musicBrainzGenre `json:"genres"`
}

type musicBrainzGenre struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// albumSearchQuery finds albums and EPs with every word in the title or the
// artist's name. Words are quoted, so nothing typed is read as syntax.
func albumSearchQuery(text string) string {
	words := []string{}
	for word := range strings.FieldsSeq(text) {
		word = strings.TrimSpace(strings.NewReplacer(`"`, "", `\`, "").Replace(word))
		if word != "" && len(words) < 12 {
			words = append(words, `(releasegroup:"`+word+`" OR artist:"`+word+`")`)
		}
	}
	if len(words) == 0 {
		return ""
	}
	return strings.Join(words, " AND ") + " AND primarytype:(album OR ep) AND status:official"
}

// search returns up to 100 matching albums, the most played first.
func (c *musicCatalogue) search(ctx context.Context, text string) ([]catalogueAlbum, error) {
	if id, edition, ok := readAlbumNumber(text); ok {
		return c.albumByNumber(ctx, id, edition)
	}
	query := albumSearchQuery(text)
	if query == "" {
		return []catalogueAlbum{}, nil
	}
	got, err := c.answer(ctx, "search/"+strings.ToLower(query), keepSearch, func(ctx context.Context, out *musicAnswer) error {
		var found struct {
			Albums []musicBrainzAlbum `json:"release-groups"`
		}
		if err := c.askMusicBrainz(ctx, "/release-group", url.Values{"query": {query}, "limit": {strconv.Itoa(albumSearch)}}, musicSearchTries, &found); err != nil {
			return err
		}
		ids := []string{}
		for _, album := range found.Albums {
			before := len(out.albums)
			out.albums = appendAlbum(out.albums, catalogueAlbum{ID: album.ID, Title: album.Title, Artist: album.Artist.String(), Type: album.Type, Date: album.Date, cover: albumCover(album.ID, "", 0)})
			if len(out.albums) > before {
				ids = append(ids, album.ID)
			}
		}
		if len(ids) == 0 {
			return nil
		}
		// Without these two the results still stand: in MusicBrainz's own
		// order, with whichever cover the album has.
		var facts map[string]albumFacts
		var plays []struct {
			ID    string `json:"release_group_mbid"`
			Plays int64  `json:"total_listen_count"`
		}
		var both sync.WaitGroup
		both.Go(func() { facts, _ = c.facts(ctx, ids) })
		both.Go(func() {
			_ = c.askListenBrainz(ctx, "/popularity/release-group", nil, map[string][]string{"release_group_mbids": ids}, &plays)
		})
		both.Wait()
		played := map[string]int64{}
		for _, p := range plays {
			played[p.ID] = p.Plays
		}
		for i, album := range out.albums {
			f := facts[album.ID]
			if f.Group.Edition != "" {
				out.albums[i].cover = albumCover(album.ID, f.Group.Edition, f.Group.Picture)
			}
			out.albums[i].genres = f.genres()
		}
		slices.SortStableFunc(out.albums, func(x, y catalogueAlbum) int { return int(min(max(played[y.ID]-played[x.ID], -1), 1)) })
		return nil
	})
	if err != nil {
		return nil, err
	}
	return got.albums, nil
}

// usualEdition picks the edition whose tracks stand for the album: an
// official one with the most common number of tracks, the earliest of those.
func usualEdition(album musicBrainzAlbum) string {
	tracks := func(i int) int {
		total := 0
		for _, medium := range album.Releases[i].Media {
			total += medium.Tracks
		}
		return total
	}
	official := []int{}
	for i, release := range album.Releases {
		if release.Status == "Official" && tracks(i) > 0 {
			official = append(official, i)
		}
	}
	if len(official) == 0 {
		for i := range album.Releases {
			official = append(official, i)
		}
	}
	common := map[int]int{}
	for _, i := range official {
		common[tracks(i)]++
	}
	best := -1
	date := func(i int) string {
		if d := album.Releases[i].Date; d != "" {
			return d
		}
		return "9999"
	}
	for _, i := range official {
		if !musicBrainzID.MatchString(album.Releases[i].ID) {
			continue
		}
		if best < 0 || common[tracks(i)] > common[tracks(best)] || common[tracks(i)] == common[tracks(best)] && date(i) < date(best) {
			best = i
		}
	}
	if best < 0 {
		return ""
	}
	return album.Releases[best].ID
}

// album describes one album with its tracks. ListenBrainz answers much sooner;
// MusicBrainz is asked when it doesn't know the album or its tracks, or can't
// be reached. The two are never mixed into one answer.
func (c *musicCatalogue) album(ctx context.Context, id string) (albumDetails, error) {
	got, err := c.answer(ctx, "album/"+id, keepAlbum, func(ctx context.Context, out *musicAnswer) error {
		quick, known := c.listenBrainzAlbum(ctx, id)
		if known && len(quick.Tracks) > 0 {
			out.details = quick
			return nil
		}
		full, err := c.musicBrainzAlbum(ctx, id)
		if err != nil && known {
			full, err = quick, nil
		}
		out.details = full
		return err
	})
	if err != nil {
		return albumDetails{}, err
	}
	return got.details, nil
}

// listenBrainzAlbum describes an album the way ListenBrainz does, which names
// neither its label nor what kind it is besides its type.
func (c *musicCatalogue) listenBrainzAlbum(ctx context.Context, id string) (albumDetails, bool) {
	var found map[string]struct {
		albumFacts
		Artist struct {
			Name    string `json:"name"`
			Artists []struct {
				ID   string `json:"artist_mbid"`
				Name string `json:"name"`
				Type string `json:"type"`
			} `json:"artists"`
		} `json:"artist"`
		Recording struct {
			Media []struct {
				Position int `json:"position"`
				Tracks   []struct {
					Position int    `json:"position"`
					Title    string `json:"name"`
					Length   *int64 `json:"length"`
					Artists  []struct {
						Name string `json:"artist_credit_name"`
						Join string `json:"join_phrase"`
					} `json:"artists"`
				} `json:"tracks"`
			} `json:"mediums"`
		} `json:"recording"`
	}
	query := url.Values{"release_group_mbids": {id}, "inc": {"artist tag release recording"}}
	if err := c.askListenBrainz(ctx, "/metadata/release_group/", query, nil, &found); err != nil {
		return albumDetails{}, false
	}
	album := found[id]
	title := clip(album.Group.Name, 300)
	if title == "" {
		return albumDetails{}, false
	}
	d := albumDetails{ID: id, Title: title, Artist: clip(album.Artist.Name, 300), Type: album.Group.Type, Date: album.Group.Date,
		cover: albumCover(id, album.Group.Edition, album.Group.Picture), Kinds: []string{}, Genres: []string{}, Tracks: []albumTrack{}}
	for _, by := range album.Artist.Artists {
		d.addArtist(by.ID, by.Name, by.Type)
	}
	genres := []musicBrainzGenre{}
	for _, tag := range album.Tags.Album {
		if tag.Genre != "" {
			genres = append(genres, musicBrainzGenre{Name: tag.Name, Count: tag.Count})
		}
	}
	d.addGenres(genres)
	for _, medium := range album.Recording.Media {
		for _, t := range medium.Tracks {
			var artist strings.Builder
			for _, by := range t.Artists {
				artist.WriteString(by.Name)
				artist.WriteString(by.Join)
			}
			d.addTrack(albumTrack{Disc: medium.Position, Position: t.Position, Title: t.Title, DurationMS: t.Length, Artist: clip(artist.String(), 300)})
		}
	}
	return d, true
}

// addGenres keeps the five genres most people gave the album.
func (d *albumDetails) addGenres(genres []musicBrainzGenre) {
	slices.SortStableFunc(genres, func(x, y musicBrainzGenre) int { return y.Count - x.Count })
	for _, genre := range genres[:min(len(genres), 5)] {
		if name := clip(genre.Name, 60); name != "" {
			d.Genres = append(d.Genres, name)
		}
	}
}

// addTrack adds a track that has a name and a place on the album. Its artist
// is kept only when it isn't the album's, and its length when it is possible.
func (d *albumDetails) addTrack(track albumTrack) {
	track.Title = clip(track.Title, 300)
	if track.Title == "" || track.Disc < 1 || track.Position < 1 || len(d.Tracks) >= albumTrackMax {
		return
	}
	if ms := track.DurationMS; ms != nil && (*ms <= 0 || *ms > int64(24*time.Hour/time.Millisecond)) {
		track.DurationMS = nil
	}
	if track.Artist == d.Artist {
		track.Artist = ""
	}
	d.Tracks = append(d.Tracks, track)
}

// musicBrainzAlbum describes an album the way MusicBrainz does, with the
// tracks of its usual edition.
func (c *musicCatalogue) musicBrainzAlbum(ctx context.Context, id string) (albumDetails, error) {
	var album musicBrainzAlbum
	if err := c.askMusicBrainz(ctx, "/release-group/"+id, url.Values{"inc": {"artist-credits+releases+media+genres"}}, musicTries, &album); err != nil {
		return albumDetails{}, err
	}
	title := clip(album.Title, 300)
	if title == "" || !musicBrainzID.MatchString(album.ID) {
		return albumDetails{}, errMusicUnavailable
	}
	// An album merged into another answers with the one that is left.
	d := albumDetails{ID: album.ID, Title: title, Artist: album.Artist.String(), Type: album.Type, Date: album.Date, cover: albumCover(album.ID, "", 0),
		Kinds: []string{}, Genres: []string{}, Tracks: []albumTrack{}}
	for _, kind := range album.Kinds {
		if len(d.Kinds) < 10 {
			d.Kinds = append(d.Kinds, clip(kind, 60))
		}
	}
	for _, by := range album.Artist {
		d.addArtist(by.Artist.ID, by.Artist.Name, by.Artist.Type)
	}
	d.addGenres(album.Genres)
	if edition := usualEdition(album); edition != "" {
		if err := c.readEdition(ctx, edition, &d); err != nil {
			return albumDetails{}, errMusicUnavailable
		}
	}
	return d, nil
}

// readEdition adds an edition's label and tracks.
func (c *musicCatalogue) readEdition(ctx context.Context, id string, d *albumDetails) error {
	var edition struct {
		Labels []struct {
			Label struct {
				Name string `json:"name"`
			} `json:"label"`
		} `json:"label-info"`
		Media []struct {
			Position int `json:"position"`
			Tracks   []struct {
				Position int          `json:"position"`
				Title    string       `json:"title"`
				Length   *int64       `json:"length"`
				Artist   artistCredit `json:"artist-credit"`
			} `json:"tracks"`
		} `json:"media"`
	}
	if err := c.askMusicBrainz(ctx, "/release/"+id, url.Values{"inc": {"recordings+labels+artist-credits"}}, musicTries, &edition); err != nil {
		return err
	}
	for _, info := range edition.Labels {
		if d.Label = clip(info.Label.Name, 200); d.Label != "" {
			break
		}
	}
	for _, medium := range edition.Media {
		for _, t := range medium.Tracks {
			d.addTrack(albumTrack{Disc: medium.Position, Position: t.Position, Title: t.Title, DurationMS: t.Length, Artist: t.Artist.String()})
		}
	}
	return nil
}

// albumsOfEditions says which album each edition belongs to; editions
// MusicBrainz doesn't know are left out.
func (c *musicCatalogue) albumsOfEditions(ctx context.Context, editions []string) (map[string]string, error) {
	var found struct {
		Albums []musicBrainzAlbum `json:"release-groups"`
	}
	query := url.Values{"query": {"reid:(" + strings.Join(editions, " OR ") + ")"}, "limit": {"100"}}
	if err := c.askMusicBrainz(ctx, "/release-group", query, musicTries, &found); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, album := range found.Albums {
		if !musicBrainzID.MatchString(album.ID) {
			continue
		}
		for _, release := range album.Releases {
			if slices.Contains(editions, release.ID) {
				out[release.ID] = album.ID
			}
		}
	}
	return out, nil
}
