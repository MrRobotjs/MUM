package kavita

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"app/server/providers/provider"
)

// A library's series are read with a library filter; the jump bar's count is
// the snapshot's size, so a short or padded read is rejected.
func TestCatalogueItems(t *testing.T) {
	jump := `[{"size":2,"key":"a","title":"A"}]`
	page := `[{"id":4,"name":"Logan's Run","sortName":"Logan's Run","libraryId":1,"created":"2024-10-18T00:00:03.101993"},{"id":7,"name":"Bone","sortName":"","libraryId":1,"created":""}]`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/Library/jump-bar":
			fmt.Fprint(w, jump)
		case "/api/Series/metadata":
			id := r.URL.Query().Get("seriesId")
			if id == "4" {
				fmt.Fprintf(w, `{"seriesId":4,"summary":"A chase.","releaseYear":1977}`)
				return
			}
			fmt.Fprintf(w, `{"seriesId":%s,"summary":"","releaseYear":0}`, id)
		case "/api/Series/all-v2":
			var filter struct {
				Statements []struct {
					Comparison, Field int
					Value             string
				}
			}
			if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&filter) != nil || len(filter.Statements) != 1 || filter.Statements[0].Field != filterLibraries || filter.Statements[0].Value != "1" {
				t.Error("series not filtered to the library")
			}
			fmt.Fprint(w, page)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	s := New(provider.Config{URL: server.URL, APIKey: "key", Transport: provider.Transport{Client: server.Client()}})
	items, err := s.CatalogueItems(t.Context(), "1", "comic", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].ID != "4" || items[0].Type != "series" || items[0].ImageTag != "cover" || items[0].AddedAt == "" || items[1].SortTitle != "Bone" || items[1].AddedAt != "" {
		t.Fatalf("series %+v", items)
	}
	if items[0].Summary != "A chase." || items[0].Year == nil || *items[0].Year != 1977 || items[1].Summary != "" || items[1].Year != nil {
		t.Fatalf("series metadata %+v", items)
	}
	for _, c := range []struct{ jump, page string }{
		{`[{"size":3,"key":"a","title":"A"}]`, page},
		{jump, `[{"id":4,"name":"A","libraryId":1},{"id":4,"name":"A","libraryId":1}]`},
		{jump, `[{"id":4,"name":"A","libraryId":2},{"id":7,"name":"B","libraryId":1}]`},
		{jump, `null`},
	} {
		jump, page = c.jump, c.page
		if _, err := s.CatalogueItems(t.Context(), "1", "comic", nil); err == nil {
			t.Errorf("accepted %+v", c)
		}
	}
	if _, _, err := s.CatalogueImage(t.Context(), "-4", "cover"); err == nil {
		t.Error("fetched a cover for an invalid series ID")
	}
}

// A series' chapters are its books: loose chapters by issue number, a numbered
// volume held as one file by its volume, a named chapter by its name.
func TestCatalogueBooks(t *testing.T) {
	volumes := `[
		{"minNumber":-100000,"name":"-100000","chapters":[
			{"id":4,"range":"1","minNumber":1,"titleName":"","created":"2024-10-18T00:00:03.46"},
			{"id":5,"range":"2","minNumber":2,"titleName":"The Return","created":"2024-10-18T00:00:03.47"}]},
		{"minNumber":3,"name":"3","chapters":[{"id":9,"range":"-100000","minNumber":-100000,"titleName":"","releaseDate":"1998-05-01T00:00:00"}]}
	]`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/Series/4":
			fmt.Fprint(w, `{"id":4,"name":"Logan's Run"}`)
		case r.URL.Path == "/api/Series/volumes" && r.URL.Query().Get("seriesId") == "4":
			fmt.Fprint(w, volumes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	s := New(provider.Config{URL: server.URL, APIKey: "key", Transport: provider.Transport{Client: server.Client()}})
	books, err := s.CatalogueBooks(t.Context(), "4")
	if err != nil {
		t.Fatal(err)
	}
	if len(books) != 3 {
		t.Fatalf("books %+v", books)
	}
	issue, named, volume := books[0], books[1], books[2]
	if issue.ID != "chapter-4" || issue.Title != "Logan's Run #1" || issue.Type != "book" || issue.Episode == nil || *issue.Episode != 1 || issue.Season != nil || issue.ImageTag != "chapter" || issue.AddedAt == "" {
		t.Fatalf("issue %+v", issue)
	}
	if named.Title != "The Return" || *named.Episode != 2 {
		t.Fatalf("named chapter %+v", named)
	}
	if volume.Title != "Volume 3" || volume.Season == nil || *volume.Season != 3 || volume.Episode != nil || volume.Year == nil || *volume.Year != 1998 {
		t.Fatalf("volume %+v", volume)
	}
	for _, bad := range []string{`null`, `[{"minNumber":1,"name":"1","chapters":[{"id":4},{"id":4}]}]`, `[{"minNumber":1,"name":"1","chapters":[{"id":0}]}]`} {
		volumes = bad
		if _, err := s.CatalogueBooks(t.Context(), "4"); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	for _, c := range [][2]string{{"chapter-9", "page"}, {"9", "chapter"}, {"chapter-9", "cover"}, {"chapter-x", "chapter"}} {
		if _, _, err := s.CatalogueImage(t.Context(), c[0], c[1]); err == nil {
			t.Errorf("fetched image %v", c)
		}
	}
}
