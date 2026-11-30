package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A comic server's series sync as items and their books as the series'
// children, through the same routes as a show's episodes; a comic series
// can't have episodes.
func TestSeriesBooksSyncThroughTheChildRoutes(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch strings.TrimPrefix(r.URL.Path, "/proxy") {
		case "/api/v1/libraries":
			fmt.Fprint(w, `[{"id":"shelf","name":"Comics"}]`)
		case "/api/v1/series/list":
			fmt.Fprint(w, `{"content":[{"id":"S1","name":"Annual","url":"/data/Comics/Cable/Volume 1 (1993)/Annual","created":"2025-09-06T18:02:20Z","metadata":{"title":"Annual","titleSort":"Annual"},"booksMetadata":{}}],"totalElements":1}`)
		case "/api/v1/books/list":
			fmt.Fprint(w, `{"content":[],"totalElements":2}`)
		case "/api/v1/series/S1/books":
			fmt.Fprint(w, `{"content":[{"id":"B1","name":"one","seriesId":"S1","metadata":{"title":"Cable Annual 1","numberSort":1}},{"id":"B2","name":"two","seriesId":"S1","metadata":{"title":"Cable Annual 2","numberSort":2}}],"totalElements":2}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	server := createManagedServer(t, a, token, "komga", upstream.URL+"/proxy")
	if w := apiRequest(a, "POST", fmt.Sprintf("/api/servers/%d/sync-libraries", server), token, nil, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var library int64
	if err := s.reader.QueryRow("SELECT id FROM media_libraries WHERE server_id=?", server).Scan(&library); err != nil {
		t.Fatal(err)
	}
	if w := apiRequest(a, "POST", fmt.Sprintf("/api/libraries/%d/sync", library), token, nil, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var series int64
	var title string
	if err := s.reader.QueryRow("SELECT id,title FROM media_items WHERE library_id=? AND item_type='series'", library).Scan(&series, &title); err != nil || title != "Cable – Annual" {
		t.Fatal("series not saved with its folder's name", title, err)
	}
	item := responseData(t, apiRequest(a, "GET", fmt.Sprintf("/api/libraries/%d/media/%d", library, series), token, nil, nil))
	if item["book_catalogue_supported"] != true || item["episode_catalogue_supported"] != false {
		t.Fatal("series child support", item)
	}
	path := fmt.Sprintf("/api/libraries/%d/media/%d/books", library, series)
	if w := apiRequest(a, "POST", path+"/sync", token, nil, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	books := responseData(t, apiRequest(a, "GET", path+"?sort_by=season_episode_asc", token, nil, nil))["books"].([]any)
	if len(books) != 2 || books[0].(map[string]any)["title"] != "Cable Annual 1" || books[1].(map[string]any)["episode_number"] != float64(2) {
		t.Fatal("books", books)
	}
	if w := apiRequest(a, "POST", fmt.Sprintf("/api/libraries/%d/media/%d/episodes/sync", library, series), token, nil, nil); w.Code != 409 || !strings.Contains(w.Body.String(), "NOT_A_SERIES") {
		t.Fatal("episodes synced for a comic series", w.Code, w.Body.String())
	}
	figures := responseData(t, apiRequest(a, "GET", fmt.Sprintf("/api/servers/%d/library-activity?records=all", server), token, nil, nil))["items"].([]any)
	if got := figures[0].(map[string]any)["child_count"]; got != float64(2) {
		t.Fatal("library's books", got)
	}
}

// Kavita numbers series and chapters separately: a chapter with the same
// number as its series is still its own book, and every chapter is saved.
func TestKavitaChaptersSaveBesideSeriesWithTheSameNumber(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/Library/libraries":
			fmt.Fprint(w, `[{"id":1,"name":"Comics","type":1}]`)
		case "/api/Library/jump-bar":
			fmt.Fprint(w, `[{"size":1,"key":"l","title":"L"}]`)
		case "/api/Stats/reading-counts":
			fmt.Fprint(w, `[]`)
		case "/api/Series/all-v2":
			fmt.Fprint(w, `[{"id":4,"name":"Logan's Run","sortName":"Logan's Run","libraryId":1}]`)
		case "/api/Series/metadata":
			fmt.Fprint(w, `{"seriesId":4,"summary":"","releaseYear":0}`)
		case "/api/Series/4":
			fmt.Fprint(w, `{"id":4,"name":"Logan's Run"}`)
		case "/api/Series/volumes":
			fmt.Fprint(w, `[{"minNumber":-100000,"name":"-100000","chapters":[{"id":4,"range":"1","minNumber":1},{"id":5,"range":"2","minNumber":2}]}]`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	server := createManagedServer(t, a, token, "kavita", upstream.URL)
	if w := apiRequest(a, "POST", fmt.Sprintf("/api/servers/%d/sync-libraries", server), token, nil, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var library, series int64
	if err := s.reader.QueryRow("SELECT id FROM media_libraries WHERE server_id=?", server).Scan(&library); err != nil {
		t.Fatal(err)
	}
	if w := apiRequest(a, "POST", fmt.Sprintf("/api/libraries/%d/sync", library), token, nil, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if err := s.reader.QueryRow("SELECT id FROM media_items WHERE library_id=? AND external_id='4'", library).Scan(&series); err != nil {
		t.Fatal(err)
	}
	if w := apiRequest(a, "POST", fmt.Sprintf("/api/libraries/%d/media/%d/books/sync", library, series), token, nil, nil); w.Code != 200 {
		t.Fatal("books sync", w.Code, w.Body.String())
	}
	if n := countRows(t, s, `SELECT count(*) FROM media_items WHERE library_id=? AND parent_id='4' AND item_type='book'`, library); n != 2 {
		t.Fatal("chapters saved", n)
	}
	// A background sync of the library with its books says so in its log.
	if w := apiRequest(a, "POST", fmt.Sprintf("/api/libraries/%d/refresh", library), token, map[string]any{"include_episodes_and_tracks": true}, nil); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	if err := a.runDueLibraryRequest(t.Context()); err != nil {
		t.Fatal(err)
	}
	runs := refreshRunLog(t, a, token, server, "libraries")
	if len(runs) == 0 || !runLogHas(runs[0], refreshLogSuccess, "Comics: books synced for 1 of 1 series") {
		t.Fatal("books run not described in the run log", runs)
	}
}
