package komga

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"app/server/providers/provider"
)

// validID restricts Komga series and library IDs, which are placed in API
// paths, to the letters and digits Komga uses.
func validID(v string) bool {
	if v == "" || len(v) > 64 {
		return false
	}
	for _, c := range v {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

// CatalogueItems reads one library's series, page by page. The server has no
// snapshot isolation, so a changed total, a duplicate or a short final count
// rejects the whole snapshot instead of returning part.
func (s *Server) CatalogueItems(ctx context.Context, library, kind string, progress func(fetched, total int)) ([]provider.CatalogueItem, error) {
	if !validID(library) {
		return nil, errors.New("invalid provider library identifier")
	}
	search := map[string]any{"condition": map[string]any{"libraryId": map[string]any{"operator": "is", "value": library}}}
	items := []provider.CatalogueItem{}
	seen := map[string]bool{}
	total := -1
	for page := 0; ; page++ {
		query := url.Values{"page": {strconv.Itoa(page)}, "size": {strconv.Itoa(provider.CataloguePageSize)}, "sort": {"metadata.titleSort,asc"}}
		var body struct {
			Content *[]struct {
				ID       string `json:"id"`
				Name     string `json:"name"`
				URL      string `json:"url"`
				Created  string `json:"created"`
				Metadata struct {
					Title     string `json:"title"`
					TitleSort string `json:"titleSort"`
					Summary   string `json:"summary"`
				} `json:"metadata"`
				BooksMetadata struct {
					ReleaseDate *string `json:"releaseDate"`
					Summary     string  `json:"summary"`
				} `json:"booksMetadata"`
			} `json:"content"`
			Total *int64 `json:"totalElements"`
		}
		if err := s.transport.JSON(ctx, http.MethodPost, s.url+"/api/v1/series/list?"+query.Encode(), s.authorize, search, &body); err != nil {
			return nil, err
		}
		if body.Content == nil || body.Total == nil || *body.Total < 0 || *body.Total > provider.CatalogueMaxItems {
			return nil, errors.New("provider returned an invalid or oversized series page")
		}
		if total >= 0 && int(*body.Total) != total {
			return nil, errors.New("library changed during synchronization")
		}
		total = int(*body.Total)
		for _, row := range *body.Content {
			title := seriesTitle(row.Metadata.Title, row.Name, row.URL)
			title = provider.TruncateRunes(title, 512)
			if !validID(row.ID) || seen[row.ID] || title == "" {
				return nil, errors.New("provider returned an invalid or duplicate series")
			}
			seen[row.ID] = true
			item := provider.CatalogueItem{ID: row.ID, Title: title, SortTitle: provider.TruncateRunes(row.Metadata.TitleSort, 512), Type: "series", ImageTag: "thumbnail"}
			if item.SortTitle == "" {
				item.SortTitle = title
			}
			item.Summary = row.Metadata.Summary
			if item.Summary == "" {
				item.Summary = row.BooksMetadata.Summary
			}
			item.Summary = provider.TruncateRunes(item.Summary, 8000)
			if row.BooksMetadata.ReleaseDate != nil {
				if released, err := time.Parse(time.DateOnly, *row.BooksMetadata.ReleaseDate); err == nil {
					year := int64(released.Year())
					item.Year = &year
				}
			}
			if added, err := time.Parse(time.RFC3339Nano, row.Created); err == nil {
				item.AddedAt = provider.Timestamp(added)
			}
			items = append(items, item)
		}
		if progress != nil {
			progress(len(items), total)
		}
		if len(items) > total {
			return nil, errors.New("provider returned more series than its reported total")
		}
		if len(items) == total {
			return items, nil
		}
		if len(*body.Content) == 0 {
			return nil, errors.New("provider series pages ended before the reported total")
		}
	}
}

// genericFolder matches folder names that say nothing about the series on
// their own: "Annual", "Volume 1 (1993)", "Vol. 2", a year, "Specials".
var genericFolder = regexp.MustCompile(`(?i)^(annuals?|specials?|one[- ]?shots?|(volume|vol\.?)\s*\d+.*|\d{4})$`)

// seriesTitle is the series' title as Komga shows it, except where Komga only
// copied a generic folder name ("Annual", "Volume 1"): that is prefixed with
// the nearest folder above it that names something, so "Cable/Volume 1
// (1993)/Annual" reads "Cable – Annual". A title set in Komga is kept.
func seriesTitle(title, name, path string) string {
	if title == "" {
		title = name
	}
	if title != name || !genericFolder.MatchString(strings.TrimSpace(name)) {
		return title
	}
	folders := strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == '\\' })
	for n := len(folders) - 2; n >= 0; n-- {
		folder := strings.TrimSpace(folders[n])
		if folder != "" && !genericFolder.MatchString(folder) && !strings.HasSuffix(folder, ":") {
			return folder + " – " + title
		}
	}
	return title
}

// CatalogueBooks reads one series' books in reading order.
func (s *Server) CatalogueBooks(ctx context.Context, series string) ([]provider.CatalogueItem, error) {
	if !validID(series) {
		return nil, errors.New("invalid provider series identifier")
	}
	var body struct {
		Content *[]struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			SeriesID string `json:"seriesId"`
			Created  string `json:"created"`
			Metadata struct {
				Title       string   `json:"title"`
				NumberSort  *float64 `json:"numberSort"`
				Summary     string   `json:"summary"`
				ReleaseDate *string  `json:"releaseDate"`
			} `json:"metadata"`
		} `json:"content"`
		Total *int64 `json:"totalElements"`
	}
	query := url.Values{"unpaged": {"true"}, "sort": {"metadata.numberSort,asc"}}
	if err := s.get(ctx, "/api/v1/series/"+series+"/books?"+query.Encode(), &body); err != nil {
		return nil, err
	}
	if body.Content == nil || body.Total == nil || int(*body.Total) != len(*body.Content) || *body.Total > provider.CatalogueMaxEpisodes {
		return nil, errors.New("provider returned an invalid or incomplete book list")
	}
	books := []provider.CatalogueItem{}
	seen := map[string]bool{}
	for _, row := range *body.Content {
		title := row.Metadata.Title
		if title == "" {
			title = row.Name
		}
		title = provider.TruncateRunes(title, 512)
		if !validID(row.ID) || seen[row.ID] || title == "" || row.SeriesID != series {
			return nil, errors.New("provider returned an invalid or duplicate book")
		}
		seen[row.ID] = true
		book := provider.CatalogueItem{ID: row.ID, Title: title, SortTitle: title, Type: "book", Summary: provider.TruncateRunes(row.Metadata.Summary, 8000), ImageTag: "book"}
		// A whole book number is its place in the series.
		if n := row.Metadata.NumberSort; n != nil && *n >= 0 && *n <= 100000 && *n == float64(int64(*n)) {
			number := int64(*n)
			book.Episode = &number
		}
		if row.Metadata.ReleaseDate != nil {
			if released, err := time.Parse(time.DateOnly, *row.Metadata.ReleaseDate); err == nil {
				year := int64(released.Year())
				book.Year = &year
			}
		}
		if added, err := time.Parse(time.RFC3339Nano, row.Created); err == nil {
			book.AddedAt = provider.Timestamp(added)
		}
		books = append(books, book)
	}
	return books, nil
}

// CatalogueImage fetches one bounded thumbnail: "thumbnail" for a series,
// "book" for a book.
func (s *Server) CatalogueImage(ctx context.Context, item, tag string) (string, []byte, error) {
	kind := map[string]string{"thumbnail": "series", "book": "books"}[tag]
	if kind == "" || !validID(item) {
		return "", nil, provider.ErrCatalogueUnsupported
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url+"/api/v1/"+kind+"/"+item+"/thumbnail", nil)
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
