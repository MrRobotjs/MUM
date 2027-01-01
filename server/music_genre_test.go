package main

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"
)

// musicGenrePage asks for a genre's rows and returns them by their ID, the IDs
// in order and whether nothing is missing.
func musicGenrePage(t *testing.T, a *App, token, genre string) (map[string]map[string]any, string, bool) {
	t.Helper()
	w := apiRequest(a, "GET", "/api/discover/music/genres/"+url.PathEscape(genre)+"/rows", token, nil, nil)
	if w.Code != 200 {
		t.Fatal(genre, w.Code, w.Body.String())
	}
	data, rows, ids := responseData(t, w), map[string]map[string]any{}, []string{}
	for _, v := range data["rows"].([]any) {
		row := v.(map[string]any)
		ids = append(ids, row["id"].(string))
		rows[row["id"].(string)] = row
	}
	return rows, strings.Join(ids, " "), data["complete"].(bool)
}

func rowTitles(row map[string]any) []string {
	titles := []string{}
	for _, v := range row["results"].([]any) {
		titles = append(titles, v.(map[string]any)["title"].(string))
	}
	return titles
}

func TestMusicGenreRows(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	f := newMusicFixture(t, a)
	member := discoverMember(t, s, owner)
	// Twenty-five albums of the nineties, nine of the eighties and one that is new.
	lastYear := time.Now().UTC().Year() - 1
	f.rock = map[string]string{albumNumber(70): fmt.Sprintf("%d-05-01", lastYear)}
	for n := 10; n < 44; n++ {
		f.rock[albumNumber(n)] = "1994-03-08"
		if n >= 35 {
			f.rock[albumNumber(n)] = "1984"
		}
	}
	rows, ids, complete := musicGenrePage(t, a, member, "Rock")
	if ids != "popular-week new all-time 1990s" || !complete {
		t.Fatal("a decade needs enough albums", ids, complete)
	}
	for id, want := range map[string]struct {
		title, browse string
		count         int
	}{
		"popular-week": {"Popular this week", `{"genres":"rock"}`, 20},
		"new":          {"New and popular", fmt.Sprintf(`{"genres":"rock","sort":"popular-year","years":"%d-"}`, lastYear), 1},
		"all-time":     {"All-time favourites", `{"genres":"rock","sort":"popular-all"}`, 20},
		"1990s":        {"90s rock", `{"genres":"rock","sort":"popular-all","years":"1990-1999"}`, 20},
	} {
		row := rows[id]
		if titles := rowTitles(row); row["title"] != want.title || asJSON(row["browse"]) != want.browse || len(titles) != want.count {
			t.Error(id, row["title"], asJSON(row["browse"]), titles)
		}
		// See all starts with what the row shows.
		query := url.Values{}
		for name, value := range row["browse"].(map[string]any) {
			query.Set(name, value.(string))
		}
		if albums, _ := musicPage(t, a, member, query.Encode()); albums[0]["title"] != rowTitles(row)[0] {
			t.Error(id, "opens another list", albums[0]["title"])
		}
	}
	if got := rowTitles(rows["new"])[0]; got != "Album 70" {
		t.Error(got)
	}

	if rows, ids, _ := musicGenrePage(t, a, member, "r&b"); ids != "popular-week all-time" || rowTitles(rows["all-time"])[0] != "Blonde" {
		t.Error("a genre with a few albums has fewer rows", ids)
	}
	if _, ids, complete := musicGenrePage(t, a, member, "polka"); ids != "" || !complete {
		t.Error("a genre without any has none", ids, complete)
	}
	if w := apiRequest(a, "GET", "/api/discover/music/genres/a,b/rows", member, nil, nil); w.Code != 404 || !strings.Contains(w.Body.String(), "GENRE_NOT_FOUND") {
		t.Error(w.Code, w.Body.String())
	}
	if w := apiRequest(a, "GET", "/api/discover/music/genres/rock/rows", "", nil, nil); w.Code != 401 {
		t.Error(w.Code)
	}
}

func TestMusicGenreRowsAreRankedAndRepeatAlbums(t *testing.T) {
	albums := []catalogueAlbum{}
	for n := range 12 {
		albums = append(albums, catalogueAlbum{ID: albumNumber(n), Date: "2004", genres: []string{"r&b"}})
	}
	rows := decadeRows("r&b", albums)
	if len(rows) != 1 || rows[0].ID != "2000s" || rows[0].Title != "2000s R&B" || len(rows[0].albums) != 12 || rows[0].albums[0].ID != albumNumber(0) {
		t.Fatal(rows)
	}
	if rows := decadeRows("r&b", albums[:decadeAlbums-1]); len(rows) != 0 {
		t.Fatal(rows)
	}
}

func TestMusicGenreRowsArriveAsTheChartsAreRead(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	f := newMusicFixture(t, a)
	member := discoverMember(t, s, owner)
	a.music.listenTurns.gap, a.music.rowsTime = 50*time.Millisecond, 20*time.Millisecond
	_, ids, complete := musicGenrePage(t, a, member, "k-pop")
	if ids != "" || complete {
		t.Fatal("nothing is known yet", ids, complete)
	}
	a.music.rowsTime = time.Minute
	if _, ids, complete = musicGenrePage(t, a, member, "k-pop"); ids != "popular-week all-time" || !complete {
		t.Fatal(ids, complete)
	}
	if asked := f.hits("/lb/stats/sitewide/release-groups"); asked != 3*chartBlocks {
		t.Fatal("no block is read twice", asked)
	}
}

func TestMusicGenreRowsWithoutListenBrainz(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	f := newMusicFixture(t, a)
	member := discoverMember(t, s, owner)
	f.down = true
	w := apiRequest(a, "GET", "/api/discover/music/genres/rock/rows", member, nil, nil)
	if w.Code != 503 || !strings.Contains(w.Body.String(), "MUSIC_UNAVAILABLE") {
		t.Fatal(w.Code, w.Body.String())
	}
}
