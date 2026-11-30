package kavita

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"app/server/providers/provider"
)

// Kavita's series filter: library equals the given ID, sorted by sort name.
const (
	filterLibraries   = 19
	filterEqual       = 0
	filterAll         = 1
	sortBySortName    = 1
	seriesCoverImage  = "cover"
	chapterCoverImage = "chapter"
	// looseVolume is the volume Kavita files chapters under when they belong
	// to no numbered volume.
	looseVolume = -100000
	// chapterPrefix marks a chapter's ID: Kavita numbers series and chapters
	// separately, and a library's items need IDs that never collide.
	chapterPrefix = "chapter-"
)

// CatalogueItems reads one library's series, page by page. The page replies
// carry no total, so the series counted from the library's jump bar before
// reading is the snapshot's size: a duplicate, or a count that differs from
// it, rejects the whole snapshot instead of returning part.
func (s *Server) CatalogueItems(ctx context.Context, library, kind string, progress func(fetched, total int)) ([]provider.CatalogueItem, error) {
	if _, err := RecordedID(library); err != nil {
		return nil, errors.New("invalid provider library identifier")
	}
	expected, err := s.seriesCount(ctx, library)
	if err != nil {
		return nil, err
	}
	if expected > provider.CatalogueMaxItems {
		return nil, errors.New("provider library is too large to synchronize")
	}
	filter := map[string]any{
		"statements":  []map[string]any{{"comparison": filterEqual, "field": filterLibraries, "value": library}},
		"combination": filterAll,
		"sortOptions": map[string]any{"sortField": sortBySortName, "isAscending": true},
		"limitTo":     0,
	}
	total := int(expected)
	items := []provider.CatalogueItem{}
	seen := map[int64]bool{}
	for page := 1; ; page++ {
		query := url.Values{"PageNumber": {strconv.Itoa(page)}, "PageSize": {strconv.Itoa(provider.CataloguePageSize)}}
		var rows []struct {
			ID        *int64 `json:"id"`
			Name      string `json:"name"`
			SortName  string `json:"sortName"`
			LibraryID *int64 `json:"libraryId"`
			Created   string `json:"created"`
		}
		if err := s.api(ctx, http.MethodPost, "/Series/all-v2?"+query.Encode(), filter, &rows); err != nil {
			return nil, err
		}
		if rows == nil {
			return nil, errors.New("provider returned a null series page")
		}
		for _, row := range rows {
			title := provider.TruncateRunes(row.Name, 512)
			if row.ID == nil || *row.ID < 1 || seen[*row.ID] || title == "" || row.LibraryID == nil || strconv.FormatInt(*row.LibraryID, 10) != library {
				return nil, errors.New("provider returned an invalid or duplicate series")
			}
			seen[*row.ID] = true
			item := provider.CatalogueItem{ID: strconv.FormatInt(*row.ID, 10), Title: title, SortTitle: provider.TruncateRunes(row.SortName, 512), Type: "series", ImageTag: seriesCoverImage}
			if item.SortTitle == "" {
				item.SortTitle = title
			}
			if added := scanTime(row.Created); added != nil {
				item.AddedAt = provider.Timestamp(*added)
			}
			items = append(items, item)
		}
		if progress != nil {
			progress(len(items), total)
		}
		if len(items) > total {
			return nil, errors.New("library changed during synchronization")
		}
		if len(rows) < provider.CataloguePageSize {
			if len(items) != total {
				return nil, errors.New("library changed during synchronization")
			}
			// The series list has no summary or year; each series' metadata does.
			for n := range items {
				if err := s.seriesMetadata(ctx, &items[n]); err != nil {
					return nil, err
				}
			}
			return items, nil
		}
	}
}

// seriesMetadata adds a series' summary and release year where Kavita has
// them (a year of 0 means none).
func (s *Server) seriesMetadata(ctx context.Context, item *provider.CatalogueItem) error {
	var metadata struct {
		SeriesID    *int64 `json:"seriesId"`
		Summary     string `json:"summary"`
		ReleaseYear *int64 `json:"releaseYear"`
	}
	if err := s.api(ctx, http.MethodGet, "/Series/metadata?"+url.Values{"seriesId": {item.ID}}.Encode(), nil, &metadata); err != nil {
		return err
	}
	if metadata.SeriesID == nil || strconv.FormatInt(*metadata.SeriesID, 10) != item.ID {
		return errors.New("provider returned metadata for another series")
	}
	item.Summary = provider.TruncateRunes(metadata.Summary, 8000)
	if y := metadata.ReleaseYear; y != nil && *y > 0 && *y < 10000 {
		item.Year = y
	}
	return nil
}

// CatalogueBooks reads one series' chapters, which are its issues for
// comics, in reading order. A chapter without its own name reads as the
// series and its number ("Cable #32"); a chapter in a numbered volume keeps
// the volume number; a volume Kavita holds as one file is listed as that
// volume.
func (s *Server) CatalogueBooks(ctx context.Context, series string) ([]provider.CatalogueItem, error) {
	if _, err := RecordedID(series); err != nil {
		return nil, errors.New("invalid provider series identifier")
	}
	var info struct {
		ID   *int64 `json:"id"`
		Name string `json:"name"`
	}
	if err := s.api(ctx, http.MethodGet, "/Series/"+series, nil, &info); err != nil {
		return nil, err
	}
	if info.ID == nil || strconv.FormatInt(*info.ID, 10) != series || info.Name == "" {
		return nil, errors.New("provider returned another series")
	}
	var volumes []struct {
		Number   *int64 `json:"minNumber"`
		Name     string `json:"name"`
		Chapters []struct {
			ID        *int64   `json:"id"`
			Range     string   `json:"range"`
			Number    *float64 `json:"minNumber"`
			TitleName string   `json:"titleName"`
			Summary   string   `json:"summary"`
			Created   string   `json:"created"`
			Release   string   `json:"releaseDate"`
		} `json:"chapters"`
	}
	if err := s.api(ctx, http.MethodGet, "/Series/volumes?"+url.Values{"seriesId": {series}}.Encode(), nil, &volumes); err != nil {
		return nil, err
	}
	if volumes == nil {
		return nil, errors.New("provider returned a null volume list")
	}
	books := []provider.CatalogueItem{}
	seen := map[int64]bool{}
	for _, v := range volumes {
		numbered := v.Number != nil && *v.Number != looseVolume && *v.Number >= 0 && *v.Number <= 100000
		for _, c := range v.Chapters {
			if c.ID == nil || *c.ID < 1 || seen[*c.ID] || len(books) >= provider.CatalogueMaxEpisodes {
				return nil, errors.New("provider returned an invalid or duplicate chapter")
			}
			seen[*c.ID] = true
			loose := c.Number == nil || *c.Number == looseVolume
			title := c.TitleName
			switch {
			case title != "":
			case numbered && loose:
				title = "Volume " + v.Name
			case c.Range != "" && c.Range != strconv.Itoa(looseVolume):
				title = info.Name + " #" + c.Range
			default:
				title = "Chapter " + strconv.FormatInt(*c.ID, 10)
			}
			title = provider.TruncateRunes(title, 512)
			book := provider.CatalogueItem{ID: chapterPrefix + strconv.FormatInt(*c.ID, 10), Title: title, SortTitle: title, Type: "book", Summary: provider.TruncateRunes(c.Summary, 8000), ImageTag: chapterCoverImage}
			if numbered {
				number := *v.Number
				book.Season = &number
			}
			if !loose && *c.Number >= 0 && *c.Number <= 100000 && *c.Number == float64(int64(*c.Number)) {
				number := int64(*c.Number)
				book.Episode = &number
			}
			if released := scanTime(c.Release); released != nil {
				year := int64(released.Year())
				book.Year = &year
			}
			if added := scanTime(c.Created); added != nil {
				book.AddedAt = provider.Timestamp(*added)
			}
			books = append(books, book)
		}
	}
	return books, nil
}

// CatalogueImage fetches one bounded cover: "cover" for a series, "chapter"
// for one of its chapters.
func (s *Server) CatalogueImage(ctx context.Context, item, tag string) (string, []byte, error) {
	var endpoint string
	switch chapter, isChapter := strings.CutPrefix(item, chapterPrefix); {
	case tag == seriesCoverImage && !isChapter:
		endpoint = "/api/Image/series-cover?" + url.Values{"seriesId": {item}}.Encode()
	case tag == chapterCoverImage && isChapter:
		endpoint, item = "/api/Image/chapter-cover?"+url.Values{"chapterId": {chapter}}.Encode(), chapter
	}
	if _, err := RecordedID(item); err != nil || endpoint == "" {
		return "", nil, provider.ErrCatalogueUnsupported
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url+endpoint, nil)
	if err != nil {
		return "", nil, errors.New("invalid provider request")
	}
	req.Header.Set("Accept", "image/*")
	s.authorize(req.Header)
	kind, body, err := s.transport.Fetch(req, provider.CatalogueImageMax, provider.ImageType)
	switch {
	case errors.Is(err, provider.ErrUnsupportedType):
		return "", nil, errors.New("provider returned an unsupported image type")
	case errors.Is(err, provider.ErrUnreadableBody):
		return "", nil, errors.New("provider image exceeds size limit or could not be read")
	case err != nil:
		return "", nil, err
	}
	return kind, body, nil
}
