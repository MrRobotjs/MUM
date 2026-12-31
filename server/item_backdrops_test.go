package main

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestItemBackdrop(t *testing.T) {
	f := newCatalogueFixture(t, 3)
	if w := apiRequest(f.a, "POST", f.path("/sync"), f.token, nil, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	items := f.list(t, "sort_by=title_asc").Data
	link := func(item int64) string {
		t.Helper()
		got, _ := responseData(t, apiRequest(f.a, "GET", f.path(fmt.Sprintf("/media/%d", item)), f.token, nil, nil))["backdrop_url"].(string)
		if !strings.HasPrefix(got, fmt.Sprintf("/api/media/backdrops/%d?", item)) {
			t.Fatal("no signed backdrop link", got)
		}
		return got
	}
	// The second item has no poster, which doesn't matter for its backdrop.
	if items[1].Thumb != "" {
		t.Fatal("the fixture's second item has a poster")
	}
	for _, item := range items[:2] {
		w := apiRequest(f.a, "GET", link(item.ID), "", nil, nil)
		if w.Code != 200 || w.Body.String() != "wide fixture" || w.Header().Get("Content-Type") != "image/jpeg" || !strings.HasPrefix(w.Header().Get("Cache-Control"), "private") {
			t.Fatal(item.Title, w.Code, w.Body.String(), w.Header())
		}
	}
	f.upstream.mu.Lock()
	f.upstream.noBackdrop = true
	f.upstream.mu.Unlock()
	if w := apiRequest(f.a, "GET", link(items[2].ID), "", nil, nil); w.Code != 404 || !strings.Contains(w.Body.String(), "NOT_FOUND") {
		t.Fatal("an item without a backdrop", w.Code, w.Body.String())
	}
	// A poster's link can't fetch the backdrop, nor the other way round.
	wide, _ := url.Parse(link(items[0].ID))
	poster, _ := url.Parse(items[0].Thumb)
	hits := f.upstream.backdropHit
	for _, bad := range []string{wide.Path + "?" + poster.RawQuery, poster.Path + "?" + wide.RawQuery} {
		if w := apiRequest(f.a, "GET", bad, "", nil, nil); w.Code != 403 {
			t.Fatal("a link for another picture was accepted", bad, w.Code)
		}
	}
	activityExec(t, f.s, "DELETE FROM app_sessions")
	if w := apiRequest(f.a, "GET", wide.String(), "", nil, nil); w.Code != 403 || f.upstream.backdropHit != hits {
		t.Fatal("a signed-out session read a backdrop", w.Code)
	}
}

func TestBackdropsOnlyFromServicesThatKeepThem(t *testing.T) {
	for service, want := range map[string]bool{"plex": true, "jellyfin": true, "emby": true, "tofa": true, "kavita": false, "komga": false, "audiobookshelf": false, "romm": false} {
		if _, got := moduleRules(service).(backdropImageReader); got != want {
			t.Errorf("%s keeps backdrops: %v", service, got)
		}
	}
}

func TestItemBackdropFromTMDB(t *testing.T) {
	f := newCatalogueFixture(t, 5)
	tmdb := newTMDBFixture(t, f.a)
	if w := apiRequest(f.a, "POST", f.path("/sync"), f.token, nil, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	f.upstream.mu.Lock()
	f.upstream.noBackdrop = true
	f.upstream.mu.Unlock()
	items := f.list(t, "sort_by=title_asc").Data
	open := func(item int64) *httptest.ResponseRecorder {
		t.Helper()
		link := responseData(t, apiRequest(f.a, "GET", f.path(fmt.Sprintf("/media/%d", item)), f.token, nil, nil))["backdrop_url"].(string)
		return apiRequest(f.a, "GET", link, "", nil, nil)
	}
	set := func(item int64, ids string) {
		t.Helper()
		activityExec(t, f.s, "UPDATE media_items SET tmdb_id=NULL,tvdb_id=NULL,imdb_id=NULL WHERE id=?", item)
		activityExec(t, f.s, "UPDATE media_items SET "+ids+" WHERE id=?", item)
	}
	for name, ids := range map[string]string{
		"a TMDB ID":                       "tmdb_id=603",
		"an IMDb ID":                      "imdb_id='tt0133093'",
		"a TMDB ID that no longer exists": "tmdb_id=999999,imdb_id='tt0133093'",
	} {
		set(items[0].ID, ids)
		w := open(items[0].ID)
		link := w.Header().Get("Location")
		if w.Code != 302 || !strings.HasPrefix(link, "/api/discover/images?") || w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal(name, w.Code, link, w.Body.String())
		}
		if picture := apiRequest(f.a, "GET", link, "", nil, nil); picture.Code != 200 || picture.Body.String() != "jpeg-bytes" {
			t.Fatal(name, picture.Code, picture.Body.String())
		}
	}
	for name, ids := range map[string]string{"no IDs": "tmdb_id=NULL", "an unknown ID": "tmdb_id=999999", "a kind TMDB doesn't list": "tmdb_id=603,item_type='album'"} {
		set(items[1].ID, ids)
		if w := open(items[1].ID); w.Code != 404 {
			t.Fatal(name, w.Code, w.Header().Get("Location"))
		}
	}
	// With Discover off TMDB isn't asked.
	set(items[0].ID, "tmdb_id=603")
	activityExec(t, f.s, "UPDATE discover_settings SET enabled=0")
	f.a.tmdb.mu.Lock()
	clear(f.a.tmdb.entries)
	f.a.tmdb.order.Init()
	f.a.tmdb.mu.Unlock()
	asked := tmdb.hits("/movie/603")
	if w := open(items[0].ID); w.Code != 404 || tmdb.hits("/movie/603") != asked {
		t.Fatal("TMDB was asked while Discover is off", w.Code)
	}
	// The server's own picture comes first.
	activityExec(t, f.s, "UPDATE discover_settings SET enabled=1")
	f.upstream.mu.Lock()
	f.upstream.noBackdrop = false
	f.upstream.mu.Unlock()
	if w := open(items[0].ID); w.Code != 200 || w.Body.String() != "wide fixture" {
		t.Fatal(w.Code, w.Body.String())
	}
}
