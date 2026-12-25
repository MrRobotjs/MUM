package lidarr

import (
	"context"
	"net/url"
)

// ArtistPhoto looks up an artist by MusicBrainz ID and returns the address of
// its picture, empty when it has none. The artist needn't be in the library,
// and nothing is added.
func (a *App) ArtistPhoto(ctx context.Context, id string) (string, error) {
	var artists []struct {
		ID     string `json:"foreignArtistId"`
		Images []struct {
			Type    string `json:"coverType"`
			Address string `json:"remoteUrl"`
		} `json:"images"`
	}
	if err := a.Get(ctx, "/artist/lookup", url.Values{"term": {"lidarr:" + id}}, &artists); err != nil {
		return "", err
	}
	for _, artist := range artists {
		if artist.ID != id {
			continue
		}
		for _, image := range artist.Images {
			if image.Type == "poster" && image.Address != "" {
				return image.Address, nil
			}
		}
	}
	return "", nil
}
