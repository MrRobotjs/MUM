package main

import (
	"strings"
	"testing"
	"time"
)

func TestMusicFilters(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	f := newMusicFixture(t, a)
	member := discoverMember(t, s, owner)
	for query, want := range map[string]string{
		"genres=r%26b":                            "Blonde",
		"genres=pop":                              "", // the album has genres of its own, so its artist's don't count
		"genres=k-pop":                            "Album 5",
		"genres=rock":                             "Album 120", // from the chart's second block, and by the artist's genre
		"genres=Rock,r%26b":                       "Blonde|Album 120",
		"types=ep":                                "Album 5",
		"types=album&genres=k-pop":                "",
		"types=album,ep&genres=k-pop":             "Album 5",
		"sort=release-desc&genres=genre+3":        "New 3",
		"sort=release-asc&types=album":            "New 1",
		"query=anything&genres=rock":              "OK Computer",
		"genres=Rock,r%26b&exclude_genres=rock":   "Blonde",
		"types=ep&exclude_genres=k-pop":           "",
		"types=ep&exclude_genres=jazz":            "Album 5",
		"query=anything&types=ep":                 "",
		"genres=rock&years=2010-2019":             "Album 120",
		"genres=rock&years=2016-":                 "Album 120",
		"genres=rock&years=2017-":                 "",
		"genres=rock&years=-2015":                 "",
		"query=anything&years=1990-1999":          "OK Computer",
		"query=anything&genres=alternative+r%26b": "Blonde",
	} {
		albums, pages := musicPage(t, a, member, query)
		titles := []string{}
		for _, album := range albums {
			titles = append(titles, album["title"].(string))
		}
		if strings.Join(titles, "|") != want || pages != 1 {
			t.Error(query, titles, pages)
		}
	}
	// 127 albums, less the one EP, are more than one page.
	if albums, pages := musicPage(t, a, member, "types=album&page=2"); len(albums) != 20 || pages != 3 {
		t.Error(len(albums), pages)
	}
	if all, _ := musicPage(t, a, member, ""); len(all) != 20 || f.hits("/lb/explore/fresh-releases/") != 1 {
		t.Error("a filter changed the shared list", len(all))
	}
	for _, bad := range []string{"types=single", "types=album,album", "types=,", "years=-", "years=2016", "years=2019-2010", "years=16-20", "years=1799-", "years=2010-2019-", "genres=,", "exclude_genres=,", "exclude_genres=" + strings.Repeat("a,", 10) + "a", "genres=" + strings.Repeat("x", 61), "genres=" + strings.Repeat("a,", 10) + "a"} {
		if w := apiRequest(a, "GET", "/api/discover/music?"+bad, member, nil, nil); w.Code != 400 {
			t.Error(bad, w.Code)
		}
	}
}

func TestARareGenreCarriesOnWhenAskedAgain(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	f := newMusicFixture(t, a)
	member := discoverMember(t, s, owner)
	// Three blocks at three requests each take longer than the time given.
	f.chart, a.music.listenTurns.gap, a.music.chartTime = 230, 40*time.Millisecond, 200*time.Millisecond
	const path = "/api/discover/music?genres=polka"
	w := apiRequest(a, "GET", path, member, nil, nil)
	if w.Code != 503 || !strings.Contains(w.Body.String(), `"MUSIC_BUSY"`) || w.Header().Get("Retry-After") != "1" {
		t.Fatal(w.Code, w.Body.String())
	}
	a.music.chartTime = time.Minute
	if w := apiRequest(a, "GET", path, member, nil, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if asked := f.hits("/lb/stats/sitewide/release-groups"); asked != chartBlocks {
		t.Fatal("no block is read twice", asked)
	}
}

func TestMusicGenres(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	f := newMusicFixture(t, a)
	member := discoverMember(t, s, owner)
	for range 2 {
		w := apiRequest(a, "GET", "/api/discover/music/genres", member, nil, nil)
		if w.Code != 200 || asJSON(responseData(t, w)["genres"]) != `["hip hop","rock","trip hop"]` {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if f.hits("/mb/genre/all") != 1 {
		t.Fatal("the genres are remembered")
	}
}
