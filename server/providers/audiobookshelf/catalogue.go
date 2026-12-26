package audiobookshelf

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"app/server/providers/provider"
)

// CatalogueItems reads one library's books or podcasts, page by page. The
// server has no snapshot isolation, so a changed total, a duplicate or a short
// final count rejects the whole snapshot instead of returning part.
func (s *Server) CatalogueItems(ctx context.Context, library, kind string, progress func(fetched, total int)) ([]provider.CatalogueItem, error) {
	if !ValidItemID(library) {
		return nil, errors.New("invalid provider library identifier")
	}
	items := []provider.CatalogueItem{}
	seen := map[string]bool{}
	total := -1
	for page := 0; ; page++ {
		query := url.Values{"limit": {strconv.Itoa(provider.CataloguePageSize)}, "page": {strconv.Itoa(page)}, "minified": {"1"}, "sort": {"media.metadata.title"}}
		var body struct {
			Results *[]struct {
				ID        string `json:"id"`
				MediaType string `json:"mediaType"`
				AddedAt   *int64 `json:"addedAt"`
				Media     struct {
					Metadata struct {
						Title       string `json:"title"`
						SortTitle   string `json:"titleIgnorePrefix"`
						Description string `json:"description"`
						Year        string `json:"publishedYear"`
						Explicit    *bool  `json:"explicit"`
					} `json:"metadata"`
					CoverPath *string  `json:"coverPath"`
					Duration  *float64 `json:"duration"`
				} `json:"media"`
			} `json:"results"`
			Total *int64 `json:"total"`
		}
		if err := s.api(ctx, http.MethodGet, "/libraries/"+library+"/items?"+query.Encode(), nil, &body); err != nil {
			return nil, err
		}
		if body.Results == nil || body.Total == nil || *body.Total < 0 || *body.Total > provider.CatalogueMaxItems {
			return nil, errors.New("provider returned an invalid or oversized item page")
		}
		if total >= 0 && int(*body.Total) != total {
			return nil, errors.New("library changed during synchronization")
		}
		total = int(*body.Total)
		for _, row := range *body.Results {
			title := provider.TruncateRunes(row.Media.Metadata.Title, 512)
			kind, ok := map[string]string{"book": "audiobook", "podcast": "podcast"}[row.MediaType]
			if !ok || !ValidItemID(row.ID) || seen[row.ID] || title == "" {
				return nil, errors.New("provider returned an invalid or duplicate item")
			}
			seen[row.ID] = true
			item := provider.CatalogueItem{ID: row.ID, Title: title, SortTitle: provider.TruncateRunes(row.Media.Metadata.SortTitle, 512), Type: kind, Summary: provider.TruncateRunes(row.Media.Metadata.Description, 8000), Explicit: row.Media.Metadata.Explicit}
			if item.SortTitle == "" {
				item.SortTitle = title
			}
			if year, err := strconv.ParseInt(row.Media.Metadata.Year, 10, 64); err == nil && year > 0 && year < 10000 {
				item.Year = &year
			}
			if d := row.Media.Duration; d != nil && !math.IsNaN(*d) && *d >= 0 && *d < math.MaxInt64/1000 {
				ms := int64(*d * 1000)
				item.DurationMS = &ms
			}
			if row.AddedAt != nil && *row.AddedAt > 0 {
				item.AddedAt = provider.Timestamp(time.UnixMilli(*row.AddedAt))
			}
			// The cover is fetched by item ID; "cover" marks that it has one.
			if row.Media.CoverPath != nil && *row.Media.CoverPath != "" {
				item.ImageTag = "cover"
			}
			items = append(items, item)
		}
		if progress != nil {
			progress(len(items), total)
		}
		if len(items) > total {
			return nil, errors.New("provider returned more items than its reported total")
		}
		if len(items) == total {
			return items, nil
		}
		if len(*body.Results) == 0 {
			return nil, errors.New("provider item pages ended before the reported total")
		}
	}
}

// episodeNumber reads a whole season or episode number written as text.
func episodeNumber(text string) *int64 {
	if n, err := strconv.ParseInt(text, 10, 64); err == nil && n >= 0 && n <= 100000 {
		return &n
	}
	return nil
}

// CatalogueEpisodes reads one podcast's episodes. Audiobookshelf numbers
// them with text that may be empty; whole numbers become the season and
// episode.
func (s *Server) CatalogueEpisodes(ctx context.Context, podcast string) ([]provider.CatalogueItem, error) {
	if !ValidItemID(podcast) {
		return nil, errors.New("invalid provider podcast identifier")
	}
	var item struct {
		ID        string `json:"id"`
		MediaType string `json:"mediaType"`
		Media     struct {
			Episodes *[]struct {
				ID          string   `json:"id"`
				Title       string   `json:"title"`
				Season      string   `json:"season"`
				Episode     string   `json:"episode"`
				Description string   `json:"description"`
				PublishedAt *int64   `json:"publishedAt"`
				AddedAt     *int64   `json:"addedAt"`
				Duration    *float64 `json:"duration"`
				AudioFile   *struct {
					Duration *float64 `json:"duration"`
				} `json:"audioFile"`
			} `json:"episodes"`
		} `json:"media"`
	}
	if err := s.api(ctx, http.MethodGet, "/items/"+podcast+"?expanded=1", nil, &item); err != nil {
		return nil, err
	}
	if item.ID != podcast || item.MediaType != "podcast" || item.Media.Episodes == nil || len(*item.Media.Episodes) > provider.CatalogueMaxEpisodes {
		return nil, errors.New("provider returned an invalid podcast")
	}
	episodes := []provider.CatalogueItem{}
	seen := map[string]bool{}
	for _, row := range *item.Media.Episodes {
		title := provider.TruncateRunes(row.Title, 512)
		if !ValidItemID(row.ID) || seen[row.ID] || title == "" {
			return nil, errors.New("provider returned an invalid or duplicate episode")
		}
		seen[row.ID] = true
		episode := provider.CatalogueItem{ID: row.ID, Title: title, SortTitle: title, Type: "episode", Summary: provider.TruncateRunes(row.Description, 8000)}
		episode.Season, episode.Episode = episodeNumber(row.Season), episodeNumber(row.Episode)
		duration := row.Duration
		if row.AudioFile != nil && row.AudioFile.Duration != nil {
			duration = row.AudioFile.Duration
		}
		if duration != nil && !math.IsNaN(*duration) && *duration >= 0 && *duration < math.MaxInt64/1000 {
			ms := int64(*duration * 1000)
			episode.DurationMS = &ms
		}
		if row.PublishedAt != nil && *row.PublishedAt > 0 {
			published := time.UnixMilli(*row.PublishedAt).UTC()
			year := int64(published.Year())
			episode.Year = &year
		}
		if row.AddedAt != nil && *row.AddedAt > 0 {
			episode.AddedAt = provider.Timestamp(time.UnixMilli(*row.AddedAt))
		}
		episodes = append(episodes, episode)
	}
	return episodes, nil
}
