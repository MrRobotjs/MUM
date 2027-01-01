package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// The Music page lists albums the way Movies and TV Shows list titles: one
// sorted grid, or what a search finds, with where each album already is.

const (
	musicPageSize = 20
	// Editions are matched to their albums this many at a time; one
	// MusicBrainz doesn't know is asked about again after a month.
	albumEditionBatch = 50
	albumEditionRetry = 30 * 24 * time.Hour
	albumEditionEvery = time.Minute
	albumEditionPause = 15 * time.Minute
)

type discoverAlbum struct {
	ID           string                 `json:"id"`
	Title        string                 `json:"title"`
	Artist       string                 `json:"artist"`
	Type         string                 `json:"type"`
	Year         *int                   `json:"year"`
	CoverURL     *string                `json:"cover_url"`
	Availability []discoverAvailability `json:"availability"`
	// Request is the album's open request, if it has one.
	Request *discoverRequestState `json:"request"`
	// Blocked is true when the album is on the request blocklist; only
	// people with Block Titles see blocked albums.
	Blocked       bool `json:"blocked"`
	blockedReason *string
}

// discoverAlbumPage is an album with what only its own page shows.
type discoverAlbumPage struct {
	discoverAlbum
	// Kinds says what sort of album it is besides its type: Live,
	// Compilation, Soundtrack and so on.
	Kinds       []string     `json:"kinds"`
	ReleaseDate *string      `json:"release_date"`
	Genres      []string     `json:"genres"`
	Label       string       `json:"label"`
	Tracks      []albumTrack `json:"tracks"`
	// BlockedReason is why it was blocked, if they said.
	BlockedReason *string `json:"blocked_reason"`
}

// discoverAlbums turns catalogue albums into results: signed covers, the
// servers that have each one, its open request and whether it is blocked.
func (a *App) discoverAlbums(ctx context.Context, actor Principal, session string, albums []catalogueAlbum) ([]discoverAlbum, error) {
	now := time.Now()
	out := []discoverAlbum{}
	groups, ids := []any{}, []any{}
	for _, album := range albums {
		out = append(out, discoverAlbum{ID: album.ID, Title: album.Title, Artist: album.Artist, Type: album.Type, Year: releaseYear(album.Date),
			CoverURL: a.discoverImageURL(session, album.cover, now), Availability: []discoverAvailability{}})
		groups, ids = append(groups, "release-group/"+album.ID), append(ids, album.ID)
	}
	if len(out) == 0 {
		return out, nil
	}
	marks := strings.TrimSuffix(strings.Repeat("?,", len(out)), ",")
	rows, err := a.store.reader.QueryContext(ctx, `WITH found(item,album) AS (
	  SELECT id,substr(musicbrainz_ref,15) FROM media_items WHERE musicbrainz_ref IN (`+marks+`)
	  UNION SELECT i.id,e.release_group_id FROM album_editions e JOIN media_items i ON i.musicbrainz_ref='release/'||e.release_id WHERE e.release_group_id IN (`+marks+`))
	 SELECT f.album,i.id,s.id,l.id,s.server_nickname,s.service_type,coalesce(s.color,''),l.name
	 FROM found f JOIN media_items i ON i.id=f.item JOIN media_libraries l ON l.id=i.library_id JOIN media_servers s ON s.id=l.server_id JOIN provider_settings p ON p.provider_id=s.service_type
	 WHERE i.parent_id IS NULL AND l.is_available=1 AND s.is_active=1 AND p.enabled=1
	 ORDER BY s.server_nickname,l.name,i.id LIMIT 2000`, append(groups, ids...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var album string
		var link discoverLink
		var entry discoverAvailability
		if err := rows.Scan(&album, &link.MediaID, &link.ServerID, &link.LibraryID, &entry.Server, &entry.ServiceType, &entry.Color, &entry.Library); err != nil {
			return nil, err
		}
		if !serverColor.MatchString(entry.Color) {
			entry.Color = ""
		}
		if actor.can("view_libraries") {
			entry.Link = &link
		}
		i := slices.IndexFunc(out, func(v discoverAlbum) bool { return v.ID == album })
		// Two editions in one library are one place to find the album.
		if i < 0 || slices.ContainsFunc(out[i].Availability, func(v discoverAvailability) bool { return v.Server == entry.Server && v.Library == entry.Library }) {
			continue
		}
		out[i].Availability = append(out[i].Availability, entry)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	requests, err := a.store.reader.QueryContext(ctx, `SELECT t.album_id,r.status,`+downloadStageSQL+`,r.requested_by=?,EXISTS(SELECT 1 FROM media_request_followers f WHERE f.request_id=r.id AND f.user_uuid=?)
	 FROM request_titles t JOIN media_requests r ON r.title_id=t.id WHERE t.album_id IN (`+marks+`) AND r.status IN `+openRequestStatuses, append([]any{downloadStageSince(now), actor.UUID, actor.UUID}, ids...)...)
	if err != nil {
		return nil, err
	}
	defer requests.Close()
	for requests.Next() {
		var album, status, stage string
		var mine, following bool
		if err := requests.Scan(&album, &status, &stage, &mine, &following); err != nil {
			return nil, err
		}
		for i := range out {
			if out[i].ID == album {
				out[i].Request = out[i].Request.add(status, stage, mine, following, -1)
			}
		}
	}
	if err := errors.Join(requests.Err(), requests.Close()); err != nil {
		return nil, err
	}
	blocked, err := a.store.reader.QueryContext(ctx, "SELECT t.album_id,b.reason FROM request_blocklist b JOIN request_titles t ON t.id=b.title_id WHERE t.album_id IN ("+marks+")", ids...)
	if err != nil {
		return nil, err
	}
	defer blocked.Close()
	for blocked.Next() {
		var album string
		var reason *string
		if err := blocked.Scan(&album, &reason); err != nil {
			return nil, err
		}
		for i := range out {
			if out[i].ID == album {
				out[i].Blocked, out[i].blockedReason = true, reason
			}
		}
	}
	return out, blocked.Err()
}

// discoverMusic serves GET /api/discover/music?sort=&page= and, for a
// search, ?query=&page=. Search results are ordered by plays, not by sort.
// ?types=, ?genres=, ?exclude_genres= and ?years= leave only some of either.
func (a *App) discoverMusic(w http.ResponseWriter, r *http.Request) {
	actor, session, ok := a.discoverPrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	sort, text := q.Get("sort"), strings.TrimSpace(q.Get("query"))
	if sort == "" {
		sort = "popular-week"
	}
	page, pageOK := tmdbPage(q.Get("page"))
	span, charted := chartRanges[sort]
	filter, filterOK := albumFilterFrom(q)
	if !pageOK || !filterOK || !charted && sort != "release-desc" && sort != "release-asc" || !utf8.ValidString(text) || utf8.RuneCountInString(text) > 200 {
		fail(w, 400, "INVALID_BROWSE", "Invalid sort, search, filter or page")
		return
	}
	var albums []catalogueAlbum
	var more bool
	var err error
	switch {
	case text != "" || !charted:
		if text != "" {
			albums, err = a.music.search(r.Context(), text)
		} else {
			albums, err = a.music.newAlbums(r.Context())
			if sort == "release-asc" {
				// The list is shared, so it is turned around in a copy.
				albums = slices.Clone(albums)
				slices.Reverse(albums)
			}
		}
		albums = filter.pick(albums)
		more = len(albums) > page*musicPageSize
		albums = albumPage(albums, page, musicPageSize)
	default:
		albums, more, err = a.music.chart(r.Context(), span, filter, page, musicPageSize)
	}
	if err != nil {
		switch {
		case r.Context().Err() != nil:
		case errors.Is(err, errMusicBusy):
			w.Header().Set("Retry-After", "1")
			reason := "This is taking longer than usual. Try again in a moment"
			if text != "" {
				reason = "MusicBrainz is too busy to search right now. Try again in a moment"
			}
			fail(w, 503, "MUSIC_BUSY", reason)
		default:
			a.musicUnavailable(w, text != "")
		}
		return
	}
	results, err := a.discoverAlbums(r.Context(), actor, session, albums)
	if err != nil {
		domainError(w, err)
		return
	}
	// How long a chart is isn't known until its end; one more page is
	// promised as long as there is one.
	pages := page
	if more {
		pages++
	}
	respond(w, 200, map[string]any{"page": page, "total_pages": pages, "results": visibleAlbums(actor, results)})
}

func (a *App) musicUnavailable(w http.ResponseWriter, musicBrainz bool) {
	name := "ListenBrainz"
	if musicBrainz {
		name = "MusicBrainz"
	}
	failRequest(w, musicProblem(name))
}

func musicProblem(name string) *requestProblem {
	return &requestProblem{503, "MUSIC_UNAVAILABLE", name + " can't be reached right now. Try again in a moment"}
}

// findAlbum reads an album from the catalogue, or answers why it can't.
func (a *App) findAlbum(ctx context.Context, id string) (albumDetails, error) {
	d, err := albumDetails{}, errAlbumNotFound
	if musicBrainzID.MatchString(id) {
		d, err = a.music.album(ctx, id)
	}
	switch {
	case errors.Is(err, errAlbumNotFound):
		return d, &requestProblem{404, "ALBUM_NOT_FOUND", "No such album"}
	case err != nil:
		return d, musicProblem("MusicBrainz")
	}
	return d, nil
}

// albumOrFail reads an album from the catalogue, answering itself when it can't.
func (a *App) albumOrFail(w http.ResponseWriter, r *http.Request, id string) (albumDetails, bool) {
	d, err := a.findAlbum(r.Context(), id)
	if err != nil && r.Context().Err() == nil {
		failRequest(w, err)
	}
	return d, err == nil
}

// discoverAlbumHandler serves GET /api/discover/music/{album}.
func (a *App) discoverAlbumHandler(w http.ResponseWriter, r *http.Request) {
	actor, session, ok := a.discoverPrincipal(w, r)
	if !ok {
		return
	}
	d, ok := a.albumOrFail(w, r, r.PathValue("album"))
	if !ok {
		return
	}
	found, err := a.discoverAlbums(r.Context(), actor, session, []catalogueAlbum{d.catalogueAlbum})
	if err != nil {
		domainError(w, err)
		return
	}
	if found[0].Blocked && !actor.can("block_titles") {
		fail(w, 404, "ALBUM_NOT_FOUND", "No such album")
		return
	}
	v := discoverAlbumPage{discoverAlbum: found[0], Kinds: d.Kinds, Genres: d.Genres, Label: d.Label, Tracks: d.Tracks, BlockedReason: found[0].blockedReason}
	// Only the year or month may be known.
	if _, err := time.Parse(time.DateOnly, d.Date); err == nil {
		v.ReleaseDate = &d.Date
	}
	respond(w, 200, map[string]any{"album": v})
}

// matchAlbumEditions looks up which albums a batch of the servers' editions
// belong to. It reports whether there was anything to look up.
func (a *App) matchAlbumEditions(ctx context.Context, now time.Time) (bool, error) {
	settings, err := readDiscoverSettings(ctx, a.store.reader)
	if err != nil || !settings.Enabled {
		return false, err
	}
	rows, err := a.store.reader.QueryContext(ctx, `SELECT DISTINCT substr(i.musicbrainz_ref,9) FROM media_items i LEFT JOIN album_editions e ON e.release_id=substr(i.musicbrainz_ref,9)
	 WHERE i.musicbrainz_ref GLOB 'release/*' AND (e.release_id IS NULL OR e.release_group_id IS NULL AND e.checked_at<?) LIMIT ?`, utcTimestamp(now.Add(-albumEditionRetry)), albumEditionBatch)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	editions := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return false, err
		}
		editions = append(editions, id)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil || len(editions) == 0 {
		return false, err
	}
	lookup, cancel := context.WithTimeout(ctx, musicAnswerTimeout)
	defer cancel()
	albums, err := a.music.albumsOfEditions(lookup, editions)
	if err != nil {
		return true, err
	}
	return true, a.store.write(ctx, func(tx *sql.Tx) error {
		for _, id := range editions {
			if _, err := tx.ExecContext(ctx, `INSERT INTO album_editions(release_id,release_group_id,checked_at) VALUES(?,nullif(?,''),?)
			 ON CONFLICT(release_id) DO UPDATE SET release_group_id=excluded.release_group_id,checked_at=excluded.checked_at`, id, albums[id], utcTimestamp(now)); err != nil {
				return err
			}
		}
		return nil
	})
}

// runAlbumEditionLoop matches new editions a batch a minute, and waits
// longer when MusicBrainz can't be reached.
func (a *App) runAlbumEditionLoop(ctx context.Context) {
	wait := time.Duration(0)
	for {
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		wait = albumEditionEvery
		if _, err := a.matchAlbumEditions(ctx, time.Now()); err != nil && ctx.Err() == nil {
			wait = albumEditionPause
			a.logger.Warn("Album editions could not be matched", "code", strconv.Quote(consoleErrorCode(err)))
		}
	}
}
