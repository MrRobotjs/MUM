package main

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

// pictureOf reads which picture a signed link is for.
func pictureOf(t *testing.T, link any) string {
	t.Helper()
	if link == nil {
		return ""
	}
	u, err := url.Parse(link.(string))
	if err != nil || u.Path != "/api/discover/images" || u.Query().Get("g") == "" {
		t.Fatal("not a signed picture link", link, err)
	}
	return u.Query().Get("p")
}

func TestGenrePictures(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	tmdb := newTMDBFixture(t, a)
	member := discoverMember(t, s, owner)
	for range 2 {
		w := apiRequest(a, "GET", "/api/discover/genres/movie/pictures", member, nil, nil)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		got := map[float64]string{}
		for _, entry := range responseData(t, w)["pictures"].([]any) {
			picture := entry.(map[string]any)
			got[picture["id"].(float64)] = pictureOf(t, picture["image_url"])
		}
		// The title both genres have is used once, and an adult title never.
		if len(got) != 3 || got[animeKeyword] != "tmdb/w780/anime.jpg" || got[28] != "tmdb/w780/both.jpg" || got[12] != "tmdb/w780/quest.jpg" {
			t.Fatal(got)
		}
	}
	if tmdb.hits("/discover/movie") != 3 {
		t.Fatal("the pictures are remembered", tmdb.hits("/discover/movie"))
	}
	if w := apiRequest(a, "GET", "/api/discover/genres/person/pictures", member, nil, nil); w.Code != 404 {
		t.Fatal(w.Code)
	}
}

func TestPickBackdrop(t *testing.T) {
	titles := []genreTitle{{Backdrop: "/one.jpg", Genres: []int64{1, 2}}, {Backdrop: "/two.jpg", Genres: []int64{2}}}
	used := map[string]bool{}
	for i, want := range []string{"/two.jpg", "/one.jpg", "/one.jpg"} {
		if got := pickBackdrop(2, titles, used); got != want {
			t.Error(i, got, want)
		}
	}
	if got := pickBackdrop(2, nil, used); got != "" {
		t.Error("a genre without titles has no picture", got)
	}
}

func TestMusicGenrePictures(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	f := newMusicFixture(t, a)
	member := discoverMember(t, s, owner)
	const path = "/api/discover/music/genres/pictures?genres="
	w := apiRequest(a, "GET", path+"Rock,k-pop,polka", member, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	pictures := responseData(t, w)["pictures"].([]any)
	if len(pictures) != 3 {
		t.Fatal(pictures)
	}
	for i, genre := range []string{"rock", "k-pop", "polka"} {
		picture := pictures[i].(map[string]any)
		if picture["genre"] != genre || strings.HasPrefix(pictureOf(t, picture["image_url"]), "covers/") != (genre != "polka") {
			t.Error(genre, picture)
		}
	}
	if asked := f.hits("/lb/stats/sitewide/release-groups"); asked != len(musicPictureCharts) {
		t.Error("covers come from the top of two charts", asked)
	}
	for _, bad := range []string{"", ",", strings.Repeat("a,", musicPicturesMax) + "a", strings.Repeat("x", genreNameMax+1)} {
		if w := apiRequest(a, "GET", path+bad, member, nil, nil); w.Code != 400 || !strings.Contains(w.Body.String(), "INVALID_GENRES") {
			t.Error(bad, w.Code)
		}
	}
}

func TestPickCovers(t *testing.T) {
	album := func(id string, genres ...string) catalogueAlbum {
		return catalogueAlbum{ID: id, cover: id, genres: genres}
	}
	albums := []catalogueAlbum{album("one", "alternative rock", "pop"), album("two", "art pop", "rock"), album("three", "pop"), album("four", "jazz fusion")}
	albums = append(albums, catalogueAlbum{ID: "none", genres: []string{"rock"}})
	got := pickCovers([]string{"rock", "pop", "jazz", "latin"}, albums)
	if len(got) != 3 || got["rock"] != "one" || got["pop"] != "three" || got["jazz"] != "four" {
		t.Fatal("an album that is mostly of a genre stands for it, and only one with a cover", got)
	}
	if got := pickCovers([]string{"pop", "art pop"}, albums[2:3]); len(got) != 1 {
		t.Fatal("no cover is used twice", got)
	}
}

func TestMusicGenresAreOrderedByVotes(t *testing.T) {
	var f albumFacts
	f.Tags.Album = []musicTag{{Name: "classical", Count: 1, Genre: "x"}, {Name: "seen live", Count: 90}, {Name: "rock", Count: 12, Genre: "x"}}
	if got := f.genres(); strings.Join(got, ",") != "rock,classical" {
		t.Fatal(got)
	}
}

func TestMusicGenrePicturesWhenTheChartIsSlow(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newMusicFixture(t, a)
	member := discoverMember(t, s, owner)
	a.music.listenTurns.gap, a.music.chartTime = time.Second, 20*time.Millisecond
	w := apiRequest(a, "GET", "/api/discover/music/genres/pictures?genres=polka", member, nil, nil)
	if w.Code != 503 || !strings.Contains(w.Body.String(), `"MUSIC_BUSY"`) || w.Header().Get("Retry-After") != "1" {
		t.Fatal(w.Code, w.Body.String())
	}
}
