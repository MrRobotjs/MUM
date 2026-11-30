package komga

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"app/server/providers/provider"
)

// A library's series are read from series searches limited to the library;
// a page that doesn't add up rejects the whole snapshot.
func TestCatalogueItems(t *testing.T) {
	page := `{"content":[
		{"id":"0A1","name":"folder name","created":"2024-10-18T00:00:03Z","metadata":{"title":"Saga","titleSort":"Saga","summary":""},"booksMetadata":{"releaseDate":"2012-03-14","summary":"Space opera."}},
		{"id":"0A2","name":"Bone","created":"bad","metadata":{"title":"","titleSort":"","summary":"Valley."},"booksMetadata":{"releaseDate":null,"summary":""}}
	],"totalElements":2}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var search struct {
			Condition struct {
				LibraryID struct{ Operator, Value string } `json:"libraryId"`
			} `json:"condition"`
		}
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/series/list" || json.NewDecoder(r.Body).Decode(&search) != nil || search.Condition.LibraryID.Value != "LIB1" || r.Header.Get("X-API-Key") != "key" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, page)
	}))
	defer server.Close()
	s := New(provider.Config{URL: server.URL, APIKey: "key", Transport: provider.Transport{Client: server.Client()}})
	items, err := s.CatalogueItems(t.Context(), "LIB1", "comic", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("items %+v", items)
	}
	saga, bone := items[0], items[1]
	if saga.Title != "Saga" || saga.Type != "series" || saga.Year == nil || *saga.Year != 2012 || saga.Summary != "Space opera." || saga.ImageTag != "thumbnail" || saga.AddedAt == "" {
		t.Fatalf("series %+v", saga)
	}
	if bone.Title != "Bone" || bone.SortTitle != "Bone" || bone.Summary != "Valley." || bone.AddedAt != "" {
		t.Fatalf("series without a metadata title %+v", bone)
	}
	for _, bad := range []string{
		`{"content":[{"id":"0A1","name":"A","metadata":{"title":"A"}}],"totalElements":3}`,
		`{"content":[{"id":"0A1","name":"A","metadata":{"title":"A"}},{"id":"0A1","name":"A","metadata":{"title":"A"}}],"totalElements":2}`,
		`{"content":[{"id":"../x","name":"A","metadata":{"title":"A"}}],"totalElements":1}`,
		`{"content":null,"totalElements":0}`,
	} {
		page = bad
		if _, err := s.CatalogueItems(t.Context(), "LIB1", "comic", nil); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	if _, _, err := s.CatalogueImage(t.Context(), "0A1", "cover"); err == nil {
		t.Error("fetched an image reference a series doesn't have")
	}
}

// A series Komga titled only with a generic folder name reads with the folder
// that names it; a title set in Komga is kept.
func TestSeriesTitle(t *testing.T) {
	for _, c := range []struct{ title, name, path, want string }{
		{"Annual", "Annual", "/data/Comics/Cable/Volume 1 (1993)/Annual", "Cable – Annual"},
		{"Volume 01 (1993)", "Volume 01 (1993)", "/data/Comics/Blood Syndicate (1993)/Volume 01 (1993)", "Blood Syndicate (1993) – Volume 01 (1993)"},
		{"Annual", "Annual", `D:\Comics\Peter Parker (1999)\Annual`, "Peter Parker (1999) – Annual"},
		{"Cable (1993)", "Volume 1 (1993)", "/data/Comics/Cable/Volume 1 (1993)", "Cable (1993)"},
		{"Logan's Run", "Logan's Run", "/data/Comics/Logan's Run", "Logan's Run"},
		{"Annual", "Annual", "/Annual", "Annual"},
		{"", "Bone", "/data/Bone", "Bone"},
	} {
		if got := seriesTitle(c.title, c.name, c.path); got != c.want {
			t.Errorf("seriesTitle(%q, %q, %q) = %q, want %q", c.title, c.name, c.path, got, c.want)
		}
	}
}

// A series' books are read in reading order with their numbers; a list that
// doesn't add up is rejected.
func TestCatalogueBooks(t *testing.T) {
	list := `{"content":[
		{"id":"B1","name":"file 001","seriesId":"S1","created":"2025-09-06T18:02:20Z","metadata":{"title":"Blood Syndicate 001 (1993)","numberSort":1.0,"summary":"Issue one.","releaseDate":"1993-04-01"}},
		{"id":"B2","name":"file 1.5","seriesId":"S1","metadata":{"title":"","numberSort":1.5,"summary":"","releaseDate":null}}
	],"totalElements":2}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/series/S1/books" || r.URL.Query().Get("unpaged") != "true" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, list)
	}))
	defer server.Close()
	s := New(provider.Config{URL: server.URL, APIKey: "key", Transport: provider.Transport{Client: server.Client()}})
	books, err := s.CatalogueBooks(t.Context(), "S1")
	if err != nil {
		t.Fatal(err)
	}
	if len(books) != 2 {
		t.Fatalf("books %+v", books)
	}
	first, half := books[0], books[1]
	if first.Title != "Blood Syndicate 001 (1993)" || first.Type != "book" || first.Episode == nil || *first.Episode != 1 || first.Year == nil || *first.Year != 1993 || first.ImageTag != "book" || first.AddedAt == "" || first.Summary != "Issue one." {
		t.Fatalf("book %+v", first)
	}
	if half.Title != "file 1.5" || half.Episode != nil {
		t.Fatalf("book with a fractional number %+v", half)
	}
	for _, bad := range []string{
		`{"content":[{"id":"B1","name":"a","seriesId":"S1","metadata":{}}],"totalElements":2}`,
		`{"content":[{"id":"B1","name":"a","seriesId":"S2","metadata":{}}],"totalElements":1}`,
		`{"content":[{"id":"B1","name":"a","seriesId":"S1","metadata":{}},{"id":"B1","name":"a","seriesId":"S1","metadata":{}}],"totalElements":2}`,
	} {
		list = bad
		if _, err := s.CatalogueBooks(t.Context(), "S1"); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}
