package audiobookshelf

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"app/server/providers/provider"
)

// A library's books and podcasts are read page by page into catalogue items;
// a page that doesn't add up rejects the whole snapshot.
func TestCatalogueItems(t *testing.T) {
	page := `{"results":[
		{"id":"li-1","mediaType":"book","addedAt":1768228933832,"media":{"metadata":{"title":"The Snowman","titleIgnorePrefix":"Snowman","description":"A story.","publishedYear":"1996","explicit":true},"coverPath":"/books/cover.jpg","duration":6719.5}},
		{"id":"li-2","mediaType":"podcast","media":{"metadata":{"title":"Weekly Show","titleIgnorePrefix":"","publishedYear":null},"coverPath":null}}
	],"total":2}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/libraries/lib-1/items" || r.URL.Query().Get("minified") != "1" || r.Header.Get("Authorization") != "Bearer key" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, page)
	}))
	defer server.Close()
	s := New(provider.Config{URL: server.URL, APIKey: "key", Transport: provider.Transport{Client: server.Client()}})
	items, err := s.CatalogueItems(t.Context(), "lib-1", "book", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("items %+v", items)
	}
	book, podcast := items[0], items[1]
	if book.Type != "audiobook" || book.SortTitle != "Snowman" || book.Year == nil || *book.Year != 1996 || book.DurationMS == nil || *book.DurationMS != 6719500 || book.ImageTag != "cover" || book.AddedAt == "" || book.Summary != "A story." || book.Explicit == nil || !*book.Explicit {
		t.Fatalf("book %+v", book)
	}
	if podcast.Type != "podcast" || podcast.SortTitle != "Weekly Show" || podcast.ImageTag != "" || podcast.Year != nil || podcast.Explicit != nil {
		t.Fatalf("podcast %+v", podcast)
	}
	for _, bad := range []string{
		`{"results":[{"id":"li-1","mediaType":"book","media":{"metadata":{"title":"A"}}}],"total":2}`,
		`{"results":[{"id":"li-1","mediaType":"book","media":{"metadata":{"title":"A"}}},{"id":"li-1","mediaType":"book","media":{"metadata":{"title":"A"}}}],"total":2}`,
		`{"results":[{"id":"li-1","mediaType":"video","media":{"metadata":{"title":"A"}}}],"total":1}`,
		`{"results":null,"total":0}`,
	} {
		page = bad
		if _, err := s.CatalogueItems(t.Context(), "lib-1", "book", nil); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

// A podcast's episodes come from the expanded item, numbered where
// Audiobookshelf gives whole numbers.
func TestCatalogueEpisodes(t *testing.T) {
	item := `{"id":"pod-1","mediaType":"podcast","media":{"episodes":[
		{"id":"ep_1","title":"Pilot","season":"1","episode":"2","description":"First.","publishedAt":1700000000000,"addedAt":1700000500000,"audioFile":{"duration":1800.5}},
		{"id":"ep_2","title":"Bonus","season":"","episode":"bonus","duration":60}
	]}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/items/pod-1" || r.URL.Query().Get("expanded") != "1" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, item)
	}))
	defer server.Close()
	s := New(provider.Config{URL: server.URL, APIKey: "key", Transport: provider.Transport{Client: server.Client()}})
	episodes, err := s.CatalogueEpisodes(t.Context(), "pod-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(episodes) != 2 {
		t.Fatalf("episodes %+v", episodes)
	}
	pilot, bonus := episodes[0], episodes[1]
	if pilot.Type != "episode" || pilot.Season == nil || *pilot.Season != 1 || pilot.Episode == nil || *pilot.Episode != 2 || pilot.DurationMS == nil || *pilot.DurationMS != 1800500 || pilot.Year == nil || *pilot.Year != 2023 || pilot.AddedAt == "" {
		t.Fatalf("pilot %+v", pilot)
	}
	if bonus.Season != nil || bonus.Episode != nil || bonus.DurationMS == nil || *bonus.DurationMS != 60000 {
		t.Fatalf("bonus %+v", bonus)
	}
	for _, bad := range []string{
		`{"id":"pod-1","mediaType":"book","media":{"episodes":[]}}`,
		`{"id":"pod-2","mediaType":"podcast","media":{"episodes":[]}}`,
		`{"id":"pod-1","mediaType":"podcast","media":{"episodes":[{"id":"ep_1","title":"A"},{"id":"ep_1","title":"A"}]}}`,
		`{"id":"pod-1","mediaType":"podcast","media":{}}`,
	} {
		item = bad
		if _, err := s.CatalogueEpisodes(t.Context(), "pod-1"); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}
