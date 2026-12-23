package main

import (
	"encoding/json"
	"strings"
	"testing"

	"app/server/arrapps/arrapp"
)

func TestStuckMediaReadsAlbums(t *testing.T) {
	const cover = "https://images.lidarr.audio/cache/https://coverartarchive.org/release/7f1bd2b4-6f4f-4c3c-9a0f-0123456789ab/20314002710-1200.jpg"
	for name, c := range map[string]struct {
		record string
		want   stuckMedia
	}{
		"an album": {`{"title":"x","artist":{"artistName":"Frank Ocean"},"album":{"title":"Blonde","releaseDate":"2016-08-20T00:00:00Z","images":[{"coverType":"cover","remoteUrl":"` + cover + `"}]}}`,
			stuckMedia{"Frank Ocean - Blonde", "2016", "covers/release/7f1bd2b4-6f4f-4c3c-9a0f-0123456789ab/20314002710.jpg"}},
		"no date or cover": {`{"title":"x","artist":{"artistName":"Frank Ocean"},"album":{"title":"Blonde","images":[{"coverType":"cover","remoteUrl":"https://example.com/x.jpg"}]}}`,
			stuckMedia{Name: "Frank Ocean - Blonde"}},
		"only the album":  {`{"title":"x","album":{"title":"Blonde"}}`, stuckMedia{Name: "Blonde"}},
		"only the artist": {`{"title":"x","artist":{"artistName":"Frank Ocean"}}`, stuckMedia{Name: "Frank Ocean"}},
	} {
		var rec arrapp.QueueRecord
		if err := json.Unmarshal([]byte(c.record), &rec); err != nil {
			t.Fatal(name, err)
		}
		if got := stuckMediaOf(rec); got != c.want {
			t.Fatalf("%s: got %+v, want %+v", name, got, c.want)
		}
	}
}

// A stuck album is removed like any other download. One Lidarr couldn't name
// keeps its release name: TMDB only knows movies and shows.
func TestStuckDownloadsOnLidarr(t *testing.T) {
	a, _ := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	tmdb := newTMDBFixture(t, a)
	f := newQueueFixture(t)
	f.app = "Lidarr"
	w := apiRequest(a, "POST", "/api/arr-apps", owner, lidarrBody("Music", f.URL, arrFixtureKey, 0), nil)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	id := int64(responseData(t, w)["app"].(map[string]any)["id"].(float64))
	stalled := map[string]any{"status": "warning", "errorMessage": "The download is stalled"}
	named := download(1, "aaa", stalled)
	named["artist"], named["album"] = map[string]any{"artistName": "Frank Ocean"}, map[string]any{"title": "Blonde", "releaseDate": "2016-08-20T00:00:00Z"}
	unnamed := download(2, "bbb", stalled)
	unnamed["title"] = "The.Matrix.1999.1080p.BluRay.x264"
	f.set(named, unnamed)
	saveStuck(t, a, owner, id, stuckBody(0, map[string]any{"strikes": 2, "dry_run": false}))
	runStuck(t, a, owner, id)
	if q := f.lastQuery(); !strings.Contains(q, "includeArtist=true") || !strings.Contains(q, "includeAlbum=true") {
		t.Fatal("the queue was read without its albums", q)
	}
	names := map[string]string{}
	for _, item := range stuckServer(t, a, owner, id)["items"].([]any) {
		item := item.(map[string]any)
		names[item["title"].(string)] = item["name"].(string)
	}
	if names["Release aaa"] != "Frank Ocean - Blonde" || names["The.Matrix.1999.1080p.BluRay.x264"] != "" || tmdb.hits("/search/movie") != 0 {
		t.Fatal(names, tmdb.hits("/search/movie"))
	}
	runStuck(t, a, owner, id)
	removed := f.removals()
	if len(removed) != 2 || !strings.HasPrefix(removed[0], "/api/v1/queue/") || !strings.Contains(removed[0], "blocklist=true") || !strings.Contains(removed[0], "skipRedownload=false") {
		t.Fatal(removed)
	}
}
