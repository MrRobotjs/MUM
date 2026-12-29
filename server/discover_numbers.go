package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// Searching by number. A TMDB, IMDb or TVDB number, or the address of a
// title's page there, finds that title instead of ones with a similar name. A
// MusicBrainz ID or address does the same for an album. A bare number is a
// name, as in 1917 or 300.

// titleNumber is a title's number at one of the catalogues.
type titleNumber struct {
	source string // tmdb, imdb or tvdb
	id     string
	// kind is movie or tv when the address says so.
	kind string
}

var (
	namedNumber  = regexp.MustCompile(`^(tmdb|tvdb) ?[:#]? ?([0-9]{1,10})$`)
	imdbNumber   = regexp.MustCompile(`^(?:imdb ?[:#]? ?)?(tt[0-9]{7,10})$`)
	imdbAddress  = regexp.MustCompile(`^(?:https?://)?(?:www\.|m\.)?imdb\.com/(?:[a-z]{2}/)?title/(tt[0-9]{7,10})(?:[/?#].*)?$`)
	tmdbAddress  = regexp.MustCompile(`^(?:https?://)?(?:www\.)?themoviedb\.org/(movie|tv)/([0-9]{1,10})(?:[-/?#].*)?$`)
	albumAddress = regexp.MustCompile(`^(?:https?://)?(?:www\.|beta\.)?(?:musicbrainz\.org/(release-group|release)|listenbrainz\.org/(album|release))/([0-9a-f-]{36})(?:[/?#].*)?$`)
)

func readTitleNumber(text string) (titleNumber, bool) {
	text = strings.ToLower(strings.TrimSpace(text))
	if m := imdbNumber.FindStringSubmatch(text); m != nil {
		return titleNumber{source: "imdb", id: m[1]}, true
	}
	if m := imdbAddress.FindStringSubmatch(text); m != nil {
		return titleNumber{source: "imdb", id: m[1]}, true
	}
	n := titleNumber{}
	if m := namedNumber.FindStringSubmatch(text); m != nil {
		n.source, n.id = m[1], m[2]
	} else if m := tmdbAddress.FindStringSubmatch(text); m != nil {
		n = titleNumber{"tmdb", m[2], m[1]}
	} else {
		return n, false
	}
	number, err := strconv.ParseInt(n.id, 10, 64)
	n.id = strconv.FormatInt(number, 10)
	return n, err == nil && validTMDBID(number)
}

// text is the number the way Radarr and Sonarr look one up.
func (n titleNumber) text() string { return n.source + ":" + n.id }

// titlesByNumber finds the title with a number. A TMDB number can belong to a
// movie and to a show at once, and then both are found.
func (a *App) titlesByNumber(ctx context.Context, n titleNumber, kind string) ([]*discoverTitle, error) {
	titles := []*discoverTitle{}
	if n.source == "tmdb" {
		id, _ := strconv.ParseInt(n.id, 10, 64)
		for _, one := range []string{"movie", "tv"} {
			if kind != "" && kind != one || n.kind != "" && n.kind != one {
				continue
			}
			details, err := a.tmdbTitleDetails(ctx, one, id)
			if errors.Is(err, errTMDBNotFound) {
				continue
			}
			if err != nil {
				return nil, err
			}
			titles = append(titles, &details.discoverTitle)
		}
		return titles, nil
	}
	body, err := a.tmdb.get(ctx, "/find/"+n.id, url.Values{"external_source": {n.source + "_id"}, "language": {tmdbLanguage}}, discoverSearchTTL)
	if errors.Is(err, errTMDBNotFound) {
		return titles, nil
	}
	if err != nil {
		return nil, err
	}
	var found struct {
		Movies []tmdbSearchResult `json:"movie_results"`
		Shows  []tmdbSearchResult `json:"tv_results"`
	}
	if json.Unmarshal(body, &found) != nil {
		return nil, errTMDBUnavailable
	}
	add := func(one string, results []tmdbSearchResult) {
		for _, r := range results {
			r.MediaType = one
			if t := titleFromTMDB(r); t != nil && (kind == "" || kind == one) {
				titles = append(titles, t)
			}
		}
	}
	add("movie", found.Movies)
	add("tv", found.Shows)
	return titles, nil
}

// readAlbumNumber reads a MusicBrainz ID. edition is true when the address says
// it is one edition of an album; a bare ID can be either.
func readAlbumNumber(text string) (id string, edition, ok bool) {
	text = strings.ToLower(strings.TrimSpace(text))
	if m := albumAddress.FindStringSubmatch(text); m != nil {
		return m[3], m[1] == "release" || m[2] == "release", musicBrainzID.MatchString(m[3])
	}
	return text, false, musicBrainzID.MatchString(text)
}

// albumByNumber finds the album with a MusicBrainz ID, or the album one of
// its editions belongs to.
func (c *musicCatalogue) albumByNumber(ctx context.Context, id string, edition bool) ([]catalogueAlbum, error) {
	if !edition {
		details, err := c.album(ctx, id)
		if err == nil {
			return []catalogueAlbum{details.catalogueAlbum}, nil
		}
		if !errors.Is(err, errAlbumNotFound) {
			return nil, err
		}
	}
	albums, err := c.albumsOfEditions(ctx, []string{id})
	if err != nil || albums[id] == "" {
		return []catalogueAlbum{}, err
	}
	details, err := c.album(ctx, albums[id])
	if errors.Is(err, errAlbumNotFound) {
		return []catalogueAlbum{}, nil
	}
	return []catalogueAlbum{details.catalogueAlbum}, err
}
