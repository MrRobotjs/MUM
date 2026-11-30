package romm

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"app/server/providers/provider"
)

// coverPrefix is where RomM serves the cover images it stores for its ROMs.
const coverPrefix = "/assets/romm/resources/"

// validCover accepts a stored cover path below RomM's resources folder:
// letters, digits and "/_.-", with no empty, "." or ".." segment.
func validCover(path string) bool {
	if path == "" || len(path) > 512 {
		return false
	}
	for segment := range strings.SplitSeq(path, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return false
		}
		for _, c := range segment {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '.' || c == '-') {
				return false
			}
		}
	}
	return true
}

// CatalogueItems reads one platform's ROMs, page by page. The server has no
// snapshot isolation, so a changed total, a duplicate or a short final count
// rejects the whole snapshot instead of returning part.
func (s *Server) CatalogueItems(ctx context.Context, library, kind string, progress func(fetched, total int)) ([]provider.CatalogueItem, error) {
	if !RecordedID(library) {
		return nil, errors.New("invalid provider platform identifier")
	}
	items := []provider.CatalogueItem{}
	seen := map[int64]bool{}
	total := -1
	for offset := 0; ; offset += provider.CataloguePageSize {
		query := url.Values{"platform_ids": {library}, "limit": {strconv.Itoa(provider.CataloguePageSize)}, "offset": {strconv.Itoa(offset)}, "order_by": {"name"}, "order_dir": {"asc"}}
		var body struct {
			Items *[]struct {
				ID         *int64 `json:"id"`
				PlatformID *int64 `json:"platform_id"`
				Name       string `json:"name"`
				FileName   string `json:"fs_name"`
				SortKey    string `json:"name_sort_key"`
				Summary    string `json:"summary"`
				Created    string `json:"created_at"`
				Cover      string `json:"path_cover_small"`
				Metadata   struct {
					Released *int64   `json:"first_release_date"`
					Rating   *float64 `json:"average_rating"`
				} `json:"metadatum"`
			} `json:"items"`
			Total *int64 `json:"total"`
		}
		if err := s.get(ctx, "/api/roms?"+query.Encode(), &body); err != nil {
			return nil, err
		}
		if body.Items == nil || body.Total == nil || *body.Total < 0 || *body.Total > provider.CatalogueMaxItems {
			return nil, errors.New("provider returned an invalid or oversized ROM page")
		}
		if total >= 0 && int(*body.Total) != total {
			return nil, errors.New("platform changed during synchronization")
		}
		total = int(*body.Total)
		for _, row := range *body.Items {
			title := row.Name
			if title == "" {
				title = row.FileName
			}
			title = provider.TruncateRunes(title, 512)
			if row.ID == nil || *row.ID < 1 || seen[*row.ID] || title == "" || row.PlatformID == nil || strconv.FormatInt(*row.PlatformID, 10) != library {
				return nil, errors.New("provider returned an invalid or duplicate ROM")
			}
			seen[*row.ID] = true
			item := provider.CatalogueItem{ID: strconv.FormatInt(*row.ID, 10), Title: title, SortTitle: provider.TruncateRunes(row.SortKey, 512), Type: "game", Summary: provider.TruncateRunes(row.Summary, 8000)}
			if item.SortTitle == "" {
				item.SortTitle = title
			}
			if released := row.Metadata.Released; released != nil && *released > 0 {
				year := int64(time.UnixMilli(*released).UTC().Year())
				item.Year = &year
			}
			// RomM rates out of 100; the catalogue keeps ratings out of 10.
			if r := row.Metadata.Rating; r != nil && !math.IsNaN(*r) && *r >= 0 && *r <= 100 {
				rating := math.Round(*r) / 10
				item.Rating = &rating
			}
			if added, err := time.Parse(time.RFC3339Nano, row.Created); err == nil {
				item.AddedAt = provider.Timestamp(added)
			}
			// The cover path, without RomM's resources prefix and cache query.
			cover, _, _ := strings.Cut(row.Cover, "?")
			if tag, ok := strings.CutPrefix(cover, coverPrefix); ok && validCover(tag) {
				item.ImageTag = tag
			}
			items = append(items, item)
		}
		if progress != nil {
			progress(len(items), total)
		}
		if len(items) > total {
			return nil, errors.New("provider returned more ROMs than its reported total")
		}
		if len(items) == total {
			return items, nil
		}
		if len(*body.Items) == 0 {
			return nil, errors.New("provider ROM pages ended before the reported total")
		}
	}
}

// CatalogueImage fetches one bounded ROM cover from RomM's resources folder.
func (s *Server) CatalogueImage(ctx context.Context, item, tag string) (string, []byte, error) {
	if !RecordedID(item) || !validCover(tag) {
		return "", nil, provider.ErrCatalogueUnsupported
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url+coverPrefix+tag, nil)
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
