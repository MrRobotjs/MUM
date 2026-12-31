package plex

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"app/server/providers/provider"
)

// Plex movie/show catalogue. MUM's core pins the library kind and revisions
// around these reads.

// CatalogueLibrarySupported: Plex catalogues numeric movie, show and music
// sections. A music ("artist") section is catalogued by its albums, the items
// Plex records as each track play's parent, as Jellyfin and Emby music is.
func (s *Server) CatalogueLibrarySupported(kind, section string) bool {
	return NumericID(section) && (kind == "movie" || kind == "show" || kind == "artist")
}

// ValidPoster reports whether path is the item's own poster (optionally
// versioned).
func ValidPoster(item, path string) bool {
	if !NumericID(item) {
		return false
	}
	base := "/library/metadata/" + item + "/thumb"
	if path == base {
		return true
	}
	if !strings.HasPrefix(path, base+"/") {
		return false
	}
	version := strings.TrimPrefix(path, base+"/")
	return version == "0" || NumericID(version)
}

// validCollectionPoster accepts a collection's generated composite or custom
// poster, either way bound to the collection's own rating key.
func validCollectionPoster(collection, path string) bool {
	if ValidPoster(collection, path) {
		return true
	}
	base := "/library/collections/" + collection + "/composite/"
	return NumericID(collection) && strings.HasPrefix(path, base) && NumericID(strings.TrimPrefix(path, base))
}

// catalogueGet reads one catalogue page or poster with header-only
// credentials, a 15-second bound and at most max bytes. start >= 0 requests
// one page of that offset.
func (s *Server) catalogueGet(ctx context.Context, path, accept string, start int, max int64, allowType func(string) bool) (string, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url+path, nil)
	if err != nil {
		return "", nil, errors.New("invalid Plex catalogue request")
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("X-Plex-Token", s.token)
	req.Header.Set("X-Plex-Client-Identifier", DefaultClientID)
	if start >= 0 {
		req.Header.Set("X-Plex-Container-Start", strconv.Itoa(start))
		req.Header.Set("X-Plex-Container-Size", strconv.Itoa(provider.CataloguePageSize))
	}
	kind, body, err := s.transport.Fetch(req, max, allowType)
	switch {
	case errors.Is(err, provider.ErrRequestFailed):
		return "", nil, fmt.Errorf("Plex catalogue request failed or timed out: %w", err)
	case errors.Is(err, provider.ErrUnreadableBody):
		return "", nil, fmt.Errorf("Plex catalogue response is empty, oversized or unreadable: %w", err)
	case errors.Is(err, provider.ErrUnsupportedType):
		return "", nil, fmt.Errorf("unsupported Plex catalogue image type: %w", err)
	case err != nil:
		return "", nil, err
	}
	return kind, body, nil
}

// CatalogueEntry is one item or directory in a catalogue page.
type CatalogueEntry struct {
	XMLName   xml.Name
	ID        string   `xml:"ratingKey,attr"`
	Kind      string   `xml:"type,attr"`
	Title     string   `xml:"title,attr"`
	SortTitle string   `xml:"titleSort,attr"`
	Summary   string   `xml:"summary,attr"`
	Section   string   `xml:"librarySectionID,attr"`
	Poster    string   `xml:"thumb,attr"`
	Year      *int64   `xml:"year,attr"`
	Rating    *float64 `xml:"rating,attr"`
	Duration  *int64   `xml:"duration,attr"`
	Added     *int64   `xml:"addedAt,attr"`
	Children  *int64   `xml:"childCount,attr"`
	Smart     string   `xml:"smart,attr"`
	// Episodes only: their show, season number and episode number. Tracks:
	// their album, disc number, track number and any music video of them.
	Show        string `xml:"grandparentRatingKey,attr"`
	Album       string `xml:"parentRatingKey,attr"`
	SeasonIndex *int64 `xml:"parentIndex,attr"`
	Index       *int64 `xml:"index,attr"`
	Video       string `xml:"primaryExtraKey,attr"`
	// The item's files; the first is the one the media info shows.
	Media []catalogueMediaEntry `xml:"Media"`
	// The title's IDs in the shared databases, as tmdb://…, tvdb://… and
	// imdb://…; sent when the request asks for them (includeGuids=1).
	Guids []struct {
		ID string `xml:"id,attr"`
	} `xml:"Guid"`
}

// externalIDs reads the entry's TMDB, TVDB and IMDb IDs, and an album's
// MusicBrainz release.
func (e CatalogueEntry) externalIDs() provider.ExternalIDs {
	var ids provider.ExternalIDs
	for _, guid := range e.Guids {
		if release, ok := strings.CutPrefix(guid.ID, "mbid://"); ok {
			if e.Kind == "album" {
				ids.Set("MusicBrainzAlbum", release)
			}
			continue
		}
		ids.SetGuid(guid.ID)
	}
	return ids
}

// CataloguePage is one page of a section listing.
type CataloguePage struct {
	XMLName xml.Name         `xml:"MediaContainer"`
	Size    *int             `xml:"size,attr"`
	Total   *int             `xml:"totalSize,attr"`
	Offset  *int             `xml:"offset,attr"`
	Section string           `xml:"librarySectionID,attr"`
	Items   []CatalogueEntry `xml:",any"`
}

// DecodeCataloguePage decodes a Plex MediaContainer strictly. encoding/xml
// ignores unknown fields and permits duplicate attributes, so ambiguity, extra
// roots and excessive nesting are refused before decoding values.
func DecodeCataloguePage(body []byte) (CataloguePage, error) {
	var page CataloguePage
	if err := strictXML(body); err != nil {
		return page, err
	}
	if err := xml.Unmarshal(body, &page); err != nil {
		return page, errors.New("invalid Plex catalogue fields")
	}
	return page, nil
}

// strictXML refuses ambiguous Plex XML before it is decoded: duplicate or
// namespaced attributes, directives, text outside elements, more than one root
// and excessive nesting.
func strictXML(body []byte) error {
	decoder := xml.NewDecoder(bytes.NewReader(body))
	depth, roots := 0, 0
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return errors.New("invalid Plex catalogue XML")
		}
		switch node := token.(type) {
		case xml.StartElement:
			if depth == 0 {
				roots++
			}
			depth++
			if depth > 64 || node.Name.Space != "" {
				return errors.New("unsupported Plex catalogue XML structure")
			}
			seen := map[xml.Name]bool{}
			for _, attr := range node.Attr {
				if seen[attr.Name] || attr.Name.Space != "" {
					return errors.New("ambiguous Plex catalogue XML attributes")
				}
				seen[attr.Name] = true
			}
		case xml.EndElement:
			depth--
		case xml.Directive:
			return errors.New("unsupported Plex catalogue XML directive")
		case xml.CharData:
			if depth <= 1 && strings.TrimSpace(string(node)) != "" {
				return errors.New("invalid Plex catalogue XML content")
			}
		}
	}
	if roots != 1 || depth != 0 {
		return errors.New("invalid Plex catalogue XML roots")
	}
	return nil
}

// pages reads every page of one listing and hands each entry to visit. Plex
// has no snapshot isolation, so missing or inconsistent paging, a changed
// total, a mis-scoped page or a short final count rejects the whole snapshot.
// A listing outside one known section (a show's episodes) passes section ""
// and must then keep to whichever single section its first page reports.
func (s *Server) pages(ctx context.Context, path, section string, max int, query url.Values, progress func(fetched, total int), visit func(CatalogueEntry) error) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	total, read := -1, 0
	for start := 0; ; {
		_, body, err := s.catalogueGet(ctx, path+"?"+query.Encode(), "application/xml", start, 16<<20, nil)
		if err != nil {
			return err
		}
		page, err := DecodeCataloguePage(body)
		if err != nil {
			return err
		}
		if section == "" && NumericID(page.Section) {
			section = page.Section
		}
		if page.Size == nil || page.Total == nil || page.Offset == nil || *page.Total < 0 || *page.Total > max || *page.Size < 0 || *page.Size > provider.CataloguePageSize || *page.Size != len(page.Items) || *page.Offset != start || page.Section != "" && page.Section != section {
			return errors.New("invalid Plex catalogue pagination or section")
		}
		if total >= 0 && total != *page.Total {
			return errors.New("Plex catalogue changed during synchronization")
		}
		total = *page.Total
		for _, row := range page.Items {
			if section == "" && NumericID(row.Section) {
				section = row.Section
			}
			if row.Section != "" && row.Section != section {
				return errors.New("mis-scoped Plex catalogue entry")
			}
			if err := visit(row); err != nil {
				return err
			}
		}
		read += len(page.Items)
		if read > total {
			return errors.New("Plex catalogue exceeds reported total")
		}
		if progress != nil {
			progress(read, total)
		}
		if read == total {
			return nil
		}
		if len(page.Items) == 0 {
			return errors.New("Plex catalogue ended before its reported total")
		}
		start += len(page.Items)
	}
}

func addedAt(added *int64) string {
	if added != nil && *added >= 0 && *added <= 253402300799 {
		return provider.Timestamp(time.Unix(*added, 0))
	}
	return ""
}

// CatalogueItems reads a movie or show section's complete item list.
func (s *Server) CatalogueItems(ctx context.Context, section, kind string, progress func(fetched, total int)) ([]provider.CatalogueItem, error) {
	if !s.CatalogueLibrarySupported(kind, section) {
		return nil, provider.ErrCatalogueUnsupported
	}
	// Plex item types: 1 movie, 2 show, 9 album. rowKind is the listed
	// entry's type, which is also the stored item type.
	itemType, element, rowKind := "1", "Video", kind
	switch kind {
	case "show":
		itemType, element = "2", "Directory"
	case "artist":
		itemType, element, rowKind = "9", "Directory", "album"
	}
	items := []provider.CatalogueItem{}
	seen := map[string]bool{}
	query := url.Values{"type": {itemType}, "includeCollections": {"0"}, "sort": {"titleSort:asc"}, "includeGuids": {"1"}}
	err := s.pages(ctx, "/library/sections/"+section+"/all", section, provider.CatalogueMaxItems, query, progress, func(row CatalogueEntry) error {
		title := provider.TruncateRunes(row.Title, 512)
		if row.XMLName.Local != element || row.Kind != rowKind || !NumericID(row.ID) || seen[row.ID] || title == "" || row.Poster != "" && !ValidPoster(row.ID, row.Poster) {
			return errors.New("invalid, duplicate or mis-scoped Plex catalogue item")
		}
		seen[row.ID] = true
		item := provider.CatalogueItem{ID: row.ID, Type: rowKind, Title: title, SortTitle: provider.TruncateRunes(row.SortTitle, 512), Summary: provider.TruncateRunes(row.Summary, 8000), ImageTag: row.Poster}
		if item.SortTitle == "" {
			item.SortTitle = title
		}
		if row.Year != nil && *row.Year > 0 && *row.Year < 10000 {
			item.Year = row.Year
		}
		if row.Rating != nil && !math.IsNaN(*row.Rating) && !math.IsInf(*row.Rating, 0) && *row.Rating >= 0 && *row.Rating <= 10 {
			item.Rating = row.Rating
		}
		if row.Duration != nil && *row.Duration >= 0 {
			item.DurationMS = row.Duration
		}
		item.AddedAt = addedAt(row.Added)
		item.Media = catalogueMedia(row)
		item.IDs = row.externalIDs()
		items = append(items, item)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return items, nil
}

// CatalogueEpisodes reads one show's complete episode list: every episode of
// every season, from the show's "all leaves" listing. Each episode must be its
// own numbered item of that show; anything else rejects the snapshot. A
// thumbnail that is not the episode's own is dropped rather than stored, so it
// is never fetched.
func (s *Server) CatalogueEpisodes(ctx context.Context, show string) ([]provider.CatalogueItem, error) {
	if !NumericID(show) {
		return nil, errors.New("invalid Plex show identifier")
	}
	items := []provider.CatalogueItem{}
	seen := map[string]bool{}
	err := s.pages(ctx, "/library/metadata/"+show+"/allLeaves", "", provider.CatalogueMaxEpisodes, url.Values{"includeGuids": {"1"}}, nil, func(row CatalogueEntry) error {
		title := provider.TruncateRunes(row.Title, 512)
		if row.XMLName.Local != "Video" || row.Kind != "episode" || !NumericID(row.ID) || seen[row.ID] || row.Show != show || title == "" {
			return errors.New("invalid, duplicate or mis-scoped Plex episode")
		}
		seen[row.ID] = true
		item := catalogueChild(row, "episode", title)
		items = append(items, item)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return items, nil
}

// CatalogueTracks reads one album's complete track list, from the album's
// children, with disc and track numbers. A track whose music video Plex links
// (its primary extra) is followed by that video as its own item, read in
// batches; a linked video that cannot be read rejects the snapshot. A
// thumbnail that is not the item's own is dropped.
func (s *Server) CatalogueTracks(ctx context.Context, album string) ([]provider.CatalogueItem, error) {
	if !NumericID(album) {
		return nil, errors.New("invalid Plex album identifier")
	}
	tracks := []provider.CatalogueItem{}
	seen := map[string]bool{}
	videoOf := map[string]provider.CatalogueItem{} // video ID -> its track
	videos := []string{}
	err := s.pages(ctx, "/library/metadata/"+album+"/children", "", provider.CatalogueMaxEpisodes, url.Values{}, nil, func(row CatalogueEntry) error {
		title := provider.TruncateRunes(row.Title, 512)
		if row.XMLName.Local != "Track" || row.Kind != "track" || !NumericID(row.ID) || seen[row.ID] || row.Album != album || title == "" {
			return errors.New("invalid, duplicate or mis-scoped Plex track")
		}
		seen[row.ID] = true
		track := catalogueChild(row, "track", title)
		tracks = append(tracks, track)
		if row.Video != "" {
			video := strings.TrimPrefix(row.Video, "/library/metadata/")
			if !NumericID(video) || video == row.ID {
				return errors.New("invalid Plex track video")
			}
			if _, linked := videoOf[video]; !linked {
				videoOf[video] = track
				videos = append(videos, video)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(tracks)+len(videos) > provider.CatalogueMaxEpisodes {
		return nil, errors.New("Plex album exceeds the catalogue limit")
	}
	found := map[string]provider.CatalogueItem{}
	for start := 0; start < len(videos); start += 50 {
		batch := videos[start:min(start+50, len(videos))]
		_, body, err := s.catalogueGet(ctx, "/library/metadata/"+strings.Join(batch, ","), "application/xml", -1, 16<<20, nil)
		if err != nil {
			return nil, err
		}
		page, err := DecodeCataloguePage(body)
		if err != nil {
			return nil, err
		}
		for _, row := range page.Items {
			title := provider.TruncateRunes(row.Title, 512)
			track, requested := videoOf[row.ID]
			if row.XMLName.Local != "Video" || row.Kind != "clip" || !requested || seen[row.ID] || title == "" {
				return nil, errors.New("invalid, duplicate or unrequested Plex music video")
			}
			seen[row.ID] = true
			video := catalogueChild(row, "music_video", title)
			// A video sorts with its track: same disc and track number.
			video.Season, video.Episode = track.Season, track.Episode
			found[row.ID] = video
		}
	}
	if len(found) != len(videos) {
		return nil, errors.New("Plex did not return every linked music video")
	}
	items := make([]provider.CatalogueItem, 0, len(tracks)+len(videos))
	items = append(items, tracks...)
	for _, video := range videos {
		items = append(items, found[video])
	}
	return items, nil
}

// catalogueChild builds an episode, track or video item from its entry.
func catalogueChild(row CatalogueEntry, kind, title string) provider.CatalogueItem {
	item := provider.CatalogueItem{ID: row.ID, Type: kind, Title: title, SortTitle: provider.TruncateRunes(row.SortTitle, 512), Summary: provider.TruncateRunes(row.Summary, 8000)}
	if item.SortTitle == "" {
		item.SortTitle = title
	}
	if ValidPoster(row.ID, row.Poster) {
		item.ImageTag = row.Poster
	}
	if row.Year != nil && *row.Year > 0 && *row.Year < 10000 {
		item.Year = row.Year
	}
	if row.Rating != nil && !math.IsNaN(*row.Rating) && !math.IsInf(*row.Rating, 0) && *row.Rating >= 0 && *row.Rating <= 10 {
		item.Rating = row.Rating
	}
	if row.Duration != nil && *row.Duration >= 0 {
		item.DurationMS = row.Duration
	}
	if row.SeasonIndex != nil && *row.SeasonIndex >= 0 && *row.SeasonIndex <= 100000 {
		item.Season = row.SeasonIndex
	}
	if row.Index != nil && *row.Index >= 0 && *row.Index <= 100000 {
		item.Episode = row.Index
	}
	item.AddedAt = addedAt(row.Added)
	item.Media = catalogueMedia(row)
	item.IDs = row.externalIDs()
	return item
}

// CatalogueCollections reads one section's complete collection list. A
// poster reference in an unrecognised form is dropped rather than stored, so
// it is never fetched; every other inconsistency rejects the snapshot.
func (s *Server) CatalogueCollections(ctx context.Context, section, kind string) ([]provider.CatalogueCollection, error) {
	if !s.CatalogueLibrarySupported(kind, section) {
		return nil, provider.ErrCatalogueUnsupported
	}
	collections := []provider.CatalogueCollection{}
	seen := map[string]bool{}
	err := s.pages(ctx, "/library/sections/"+section+"/collections", section, provider.CatalogueMaxItems, url.Values{"sort": {"titleSort:asc"}}, nil, func(row CatalogueEntry) error {
		title := provider.TruncateRunes(row.Title, 512)
		if row.XMLName.Local != "Directory" || row.Kind != "collection" || !NumericID(row.ID) || seen[row.ID] || title == "" || row.Children != nil && *row.Children < 0 || row.Smart != "" && row.Smart != "0" && row.Smart != "1" {
			return errors.New("invalid, duplicate or mis-scoped Plex collection")
		}
		seen[row.ID] = true
		c := provider.CatalogueCollection{ID: row.ID, Title: title, SortTitle: provider.TruncateRunes(row.SortTitle, 512), ChildCount: row.Children, Smart: row.Smart == "1", AddedAt: addedAt(row.Added)}
		if c.SortTitle == "" {
			c.SortTitle = title
		}
		if validCollectionPoster(row.ID, row.Poster) {
			c.ImageTag = row.Poster
		}
		collections = append(collections, c)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return collections, nil
}

// CatalogueImage fetches an item's own poster.
func (s *Server) CatalogueImage(ctx context.Context, item, poster string) (string, []byte, error) {
	if !ValidPoster(item, poster) {
		return "", nil, errors.New("invalid Plex catalogue poster identity")
	}
	return s.cataloguePoster(ctx, poster)
}

// BackdropImage fetches an item's wide picture, resized by Plex: the originals
// are often several megabytes.
func (s *Server) BackdropImage(ctx context.Context, item string) (string, []byte, error) {
	if !NumericID(item) {
		return "", nil, provider.ErrCatalogueUnsupported
	}
	return s.fetchPosterPath(ctx, "/photo/:/transcode?"+url.Values{
		"width":   {"1280"},
		"height":  {"720"},
		"minSize": {"1"},
		"upscale": {"0"},
		"url":     {"/library/metadata/" + item + "/art"},
	}.Encode())
}

// CollectionImage fetches a collection's poster.
func (s *Server) CollectionImage(ctx context.Context, collection, poster string) (string, []byte, error) {
	if !validCollectionPoster(collection, poster) {
		return "", nil, errors.New("invalid Plex collection poster identity")
	}
	return s.cataloguePoster(ctx, poster)
}

// Plex may redirect metadata artwork to its public image service. Never send
// the Plex token, browser cookies or other credentials to that service.
func (s *Server) cataloguePoster(ctx context.Context, path string) (string, []byte, error) {
	kind, body, err := s.fetchPosterPath(ctx, path)
	if errors.Is(err, provider.ErrUnreadableBody) {
		// Fall back to Plex's photo resizer when the raw poster exceeds
		// CatalogueImageMax so high-resolution artwork still loads within bounds.
		resized := "/photo/:/transcode?" + url.Values{
			"width":   {"600"},
			"height":  {"900"},
			"minSize": {"1"},
			"upscale": {"1"},
			"url":     {path},
		}.Encode()
		if resizedKind, resizedBody, resizedErr := s.fetchPosterPath(ctx, resized); resizedErr == nil {
			return resizedKind, resizedBody, nil
		}
	}
	return kind, body, err
}

func (s *Server) fetchPosterPath(ctx context.Context, path string) (string, []byte, error) {
	origin, err := url.Parse(s.url)
	if err != nil {
		return "", nil, errors.New("invalid Plex poster origin")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url+path, nil)
	if err != nil {
		return "", nil, errors.New("invalid Plex poster request")
	}
	req.Header.Set("Accept", "image/*")
	req.Header.Set("X-Plex-Token", s.token)
	req.Header.Set("X-Plex-Client-Identifier", DefaultClientID)
	client := *s.transport.Client
	client.Jar = nil
	client.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if len(via) > 3 || next.URL == nil || next.URL.User != nil || next.URL.Fragment != "" || next.URL.Opaque != "" {
			return errors.New("invalid Plex poster redirect")
		}
		if s.transport.Guard != nil {
			if err := s.transport.Guard(next.Context()); err != nil {
				return err
			}
		}
		local := len(via) > 0 && sameOrigin(next.URL, origin) && sameOrigin(via[len(via)-1].URL, origin)
		cloud := next.URL.Scheme == "https" && strings.EqualFold(next.URL.Hostname(), "images.plex.tv") && (next.URL.Port() == "" || next.URL.Port() == "443")
		if !local && !cloud {
			return errors.New("unapproved Plex poster redirect")
		}
		if !local && s.token != "" {
			value := next.URL.String()
			for range 3 {
				if strings.Contains(value, s.token) {
					return errors.New("credential in Plex poster redirect")
				}
				decoded, err := url.QueryUnescape(value)
				if err != nil || decoded == value {
					break
				}
				value = decoded
			}
		}
		next.Header = make(http.Header)
		next.Header.Set("Accept", "image/*")
		if local {
			next.Header.Set("X-Plex-Token", s.token)
			next.Header.Set("X-Plex-Client-Identifier", DefaultClientID)
		}
		return nil
	}
	transport := provider.Transport{Client: &client, Guard: s.transport.Guard}
	return transport.Fetch(req, provider.CatalogueImageMax, provider.ImageType)
}

// Read fetches a server path as XML with the catalogue's headers and bounds.
// The core's activity reads use it until they move into this package.
func (s *Server) Read(ctx context.Context, path string, max int64) ([]byte, error) {
	_, body, err := s.catalogueGet(ctx, path, "application/xml", -1, max, nil)
	return body, err
}
