package main

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// album is a Lidarr album of ten tracks, with files for the first have.
func album(id, artist int64, title string, have int, extra map[string]any) map[string]any {
	m := map[string]any{"id": id, "artistId": artist, "title": title, "monitored": true, "releaseDate": "2016-08-20T00:00:00Z",
		"statistics": map[string]any{"trackFileCount": have, "trackCount": 10},
		"artist":     map[string]any{"id": artist, "artistName": "Artist " + itoa(artist), "monitored": true, "tags": []int64{}}}
	maps.Copy(m, extra)
	return m
}

func artistWith(id int64, extra map[string]any) map[string]any {
	m := map[string]any{"id": id, "artistName": "Artist " + itoa(id), "monitored": true, "tags": []int64{}}
	maps.Copy(m, extra)
	return m
}

func lidarrSearches(t *testing.T, extra map[string]any) (*App, string, *wantedFixture, int64) {
	t.Helper()
	a, _ := testApp(t)
	token, _ := bootstrapOwner(t, a)
	f := newWantedFixture(t, "Lidarr")
	id := addKeepSearchingApp(t, a, token, f, "lidarr")
	saveSearch(t, a, token, id, extra)
	return a, token, f, id
}

// sentFor lists the commands sent as "AlbumSearch 5" or "ArtistSearch 1", sorted.
func sentFor(f *wantedFixture) []string {
	sent := []string{}
	for _, c := range f.sent() {
		if ids, ok := c["albumIds"].([]any); ok {
			sent = append(sent, fmt.Sprintf("%v %v", c["name"], ids[0]))
		} else {
			sent = append(sent, fmt.Sprintf("%v %v", c["name"], c["artistId"]))
		}
	}
	slices.Sort(sent)
	return sent
}

func TestKeepSearchingLidarrSearchesAlbums(t *testing.T) {
	a, token, f, id := lidarrSearches(t, map[string]any{"batch_size": 10, "cutoff_enabled": true, "cutoff_batch_size": 5})
	soon := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	f.missing = []map[string]any{
		album(1, 1, "Wanted", 0, nil),
		album(2, 1, "Undated", 0, map[string]any{"releaseDate": nil}),
		album(3, 1, "Not out yet", 0, map[string]any{"releaseDate": soon}),
		album(4, 1, "Unmonitored", 0, map[string]any{"monitored": false}),
		album(5, 2, "Artist unmonitored", 0, map[string]any{"artist": artistWith(2, map[string]any{"monitored": false})}),
		album(6, 3, "Artist tagged", 0, map[string]any{"artist": artistWith(3, map[string]any{"tags": []int64{9}})}),
		album(7, 1, "Downloading", 0, nil),
	}
	f.cutoff = []map[string]any{album(8, 1, "Low quality", 10, nil)}
	f.queued = []map[string]any{{"id": 1, "albumId": 7, "artistId": 1}}
	runNow(t, a, token, id)
	if got := sentFor(f); !slices.Equal(got, []string{"AlbumSearch 1", "AlbumSearch 2", "AlbumSearch 8"}) {
		t.Fatal(got)
	}
	titles := fmt.Sprint(lastRun(t, a, token, id)["titles"])
	if !strings.Contains(titles, "Artist 1 - Wanted") || !strings.Contains(titles, "Artist 1 - Low quality (cutoff)") {
		t.Fatal(titles)
	}
	runNow(t, a, token, id)
	if got := sentFor(f); len(got) != 3 {
		t.Fatal("an album was searched again within its cooldown", got)
	}
}

func TestKeepSearchingLidarrSearchesByArtist(t *testing.T) {
	a, token, f, id := lidarrSearches(t, map[string]any{"batch_size": 10, "lidarr_search_mode": "artist_context", "cutoff_enabled": true, "cutoff_batch_size": 5})
	f.missing = []map[string]any{album(1, 1, "A", 0, nil), album(2, 1, "B", 0, nil), album(3, 2, "C", 0, nil), album(4, 3, "D", 0, nil), album(5, 3, "E", 0, nil)}
	f.cutoff = []map[string]any{album(8, 1, "Low quality", 10, nil)}
	// One of artist 1's albums is downloading, and all of artist 3's.
	f.queued = []map[string]any{{"id": 1, "albumId": 1}, {"id": 2, "albumId": 4}, {"id": 3, "albumId": 5}}
	runNow(t, a, token, id)
	if got := sentFor(f); !slices.Equal(got, []string{"AlbumSearch 8", "ArtistSearch 1", "ArtistSearch 2"}) {
		t.Fatal(got)
	}
	if titles := fmt.Sprint(lastRun(t, a, token, id)["titles"]); !strings.Contains(titles, "Artist 1") || strings.Contains(titles, "Artist 1 - A") {
		t.Fatal(titles)
	}
}

func TestKeepSearchingLidarrReadsOldestFirst(t *testing.T) {
	a, token, f, id := lidarrSearches(t, map[string]any{"search_order": "chronological"})
	f.missing = []map[string]any{album(1, 1, "A", 0, nil)}
	runNow(t, a, token, id)
	if len(f.reads) == 0 || !strings.Contains(f.reads[0], "sortKey=releaseDate") || !strings.Contains(f.reads[0], "includeArtist=true") {
		t.Fatal(f.reads)
	}
}

// Lidarr's album list doesn't say which albums are below their cutoff, so
// the upgrade search leaves out everything on the cutoff list, however long
// it is.
func TestKeepSearchingLidarrUpgradesCompleteAlbums(t *testing.T) {
	settings := map[string]any{"missing_enabled": false, "upgrade_enabled": true, "upgrade_batch_size": 5, "upgrade_hourly_cap": 5}
	library := []map[string]any{
		album(1, 1, "Complete", 10, nil),
		album(2, 1, "Also complete", 10, nil),
		album(3, 1, "Below cutoff", 10, nil),
		album(4, 1, "Half there", 5, nil),
		album(5, 1, "Unmonitored", 10, map[string]any{"monitored": false}),
		album(6, 2, "Artist unmonitored", 10, map[string]any{"artist": artistWith(2, map[string]any{"monitored": false})}),
		album(7, 3, "Artist tagged", 10, map[string]any{"artist": artistWith(3, map[string]any{"tags": []int64{9}})}),
		album(8, 4, "No tracks", 0, map[string]any{"statistics": map[string]any{"trackFileCount": 0, "trackCount": 0}}),
	}
	below := []map[string]any{}
	for i := range int64(600) {
		below = append(below, album(1000+i, 9, "Old", 10, nil))
	}
	below = append(below, album(3, 1, "Below cutoff", 10, nil))

	a, token, f, id := lidarrSearches(t, settings)
	f.library, f.cutoff = library, below
	runNow(t, a, token, id)
	if got := sentFor(f); !slices.Equal(got, []string{"AlbumSearch 1", "AlbumSearch 2"}) {
		t.Fatal(got)
	}

	settings["upgrade_lidarr_search_mode"] = "artist_context"
	a, token, f, id = lidarrSearches(t, settings)
	f.library, f.cutoff = library, below
	runNow(t, a, token, id)
	if got := sentFor(f); !slices.Equal(got, []string{"ArtistSearch 1"}) {
		t.Fatal(got)
	}

	// Without the cutoff list the right albums aren't known, so none are searched.
	a, token, f, id = lidarrSearches(t, settings)
	f.library, f.failCutoff = library, true
	runNow(t, a, token, id)
	if got := sentFor(f); len(got) != 0 || lastRun(t, a, token, id)["code"] != "failed" {
		t.Fatal(got, lastRun(t, a, token, id))
	}
}

func TestKeepSearchingLidarrModesAreChecked(t *testing.T) {
	a, token, _, id := lidarrSearches(t, nil)
	view := fetchKeepSearchingView(t, a, token, id)
	if view["lidarr_search_mode"] != "album" || view["upgrade_lidarr_search_mode"] != "album" {
		t.Fatal(view)
	}
	for _, key := range []string{"lidarr_search_mode", "upgrade_lidarr_search_mode"} {
		if w := apiRequest(a, "PUT", "/api/arr-apps/"+itoa(id)+"/keep-searching", token, searchSettings(1, map[string]any{key: "episode"}), nil); w.Code != 400 {
			t.Fatal(key, w.Code, w.Body.String())
		}
	}
	saveSearch(t, a, token, id, map[string]any{"lidarr_search_mode": "artist_context", "upgrade_lidarr_search_mode": "artist_context"})
	view = fetchKeepSearchingView(t, a, token, id)
	if view["lidarr_search_mode"] != "artist_context" || view["upgrade_lidarr_search_mode"] != "artist_context" {
		t.Fatal("modes not saved", view)
	}
}

// A whole library is much larger than any other reply and takes the app a
// while to put together.
func TestArrLibraryListsCanBeLargeAndSlow(t *testing.T) {
	f := newWantedFixture(t, "Radarr")
	overview := strings.Repeat("x", 40_000)
	for i := range int64(300) {
		f.library = append(f.library, movie(i+1, "Movie", map[string]any{"overview": overview}))
	}
	f.slow = 300 * time.Millisecond
	client, err := newArrClient("radarr", f.URL, arrFixtureKey, &http.Client{Timeout: 100 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	movies, err := client.library(t.Context())
	if err != nil || len(movies) != 300 {
		t.Fatal(len(movies), err)
	}
}

func TestArrListsMustBeLists(t *testing.T) {
	for _, body := range []string{`{}`, `null`, `[{"id":1}`, `[{"id":"x"}]`, `[] []`, ``} {
		if err := decodeArrList(strings.NewReader(body), func(decode func(any) error) error {
			var m arrLibraryMovie
			return decode(&m)
		}); err == nil {
			t.Fatal("accepted", body)
		}
	}
}
