package main

import (
	"net/url"
	"testing"
)

func TestTitleFilterKeeps(t *testing.T) {
	anime := tmdbSearchResult{MediaType: "movie", ReleaseDate: "2001-07-20", GenreIDs: []int64{16, 14}, OriginalLanguage: "ja", VoteAverage: 8.5, VoteCount: 900}
	show := tmdbSearchResult{MediaType: "tv", FirstAirDate: "2011-04-17", GenreIDs: []int64{18}, OriginalLanguage: "en", VoteAverage: 6}
	undated := tmdbSearchResult{MediaType: "movie"}
	for _, c := range []struct {
		kind, query string
		title       tmdbSearchResult
		want        bool
	}{
		{"movie", "genres=16", anime, true}, {"movie", "genres=16,14", anime, true}, {"movie", "genres=16,28", anime, false},
		{"movie", "genres=16,28&genre_match=any", anime, true}, {"movie", "genres=28,35&genre_match=any", anime, false}, {"movie", "genre_match=any&language=ja", anime, true},
		{"movie", "genres=16,28&genre_match=any&exclude_genres=14", anime, false},
		{"movie", "exclude_genres=27,14", anime, false}, {"movie", "exclude_genres=27", anime, true},
		{"movie", "anime=only", anime, true}, {"movie", "anime=hide", anime, false}, {"tv", "anime=only", show, false}, {"tv", "anime=hide", show, true},
		{"movie", "from=2001-07-20&to=2001-07-20", anime, true}, {"movie", "from=2001-07-21", anime, false}, {"movie", "to=2001-07-19", anime, false},
		{"tv", "from=2011-01-01&to=2011-12-31", show, true}, {"movie", "to=2020-01-01", undated, false},
		{"movie", "language=en,ja", anime, true}, {"movie", "language=fr", anime, false},
		{"movie", "score_min=8.5", anime, true}, {"movie", "score_min=8.6", anime, false}, {"movie", "score_max=8", anime, false}, {"movie", "score_min=1", undated, false},
		{"movie", "votes_min=900&votes_max=900", anime, true}, {"movie", "votes_min=901", anime, false},
	} {
		q, _ := url.ParseQuery(c.query)
		f, err := searchFilter(c.kind, q)
		if err != nil || f == nil || f.keeps(c.title) != c.want {
			t.Error(c.kind, c.query, f, err)
		}
	}
	if f, err := searchFilter("", url.Values{"query": {"a"}, "page": {"2"}}); f != nil || err != nil {
		t.Error("a search without filters", f, err)
	}
	for _, c := range [][2]string{{"", "genres=28"}, {"movie", "genres=x"}, {"movie", "from=2020-13-01"}, {"tv", "score_min=11"}, {"tv", "anime=yes"}, {"tv", "genres=16&genre_match=some"}, {"movie", "votes_min=5&votes_max=1"}} {
		q, _ := url.ParseQuery(c[1])
		if _, err := searchFilter(c[0], q); err == nil {
			t.Error("taken", c)
		}
	}
}

func TestDiscoverSearchWithFilters(t *testing.T) {
	a, _ := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	tmdb := newTMDBFixture(t, a)
	const love = "/api/discover/search?type=movie&query=love"
	for _, c := range []struct {
		name, query   string
		page, results float64
		hits          int
	}{
		{"enough on one page", "&genres=35", 1, 19, 1},
		{"stops after three pages", "&genres=27&page=1", 3, 1, 3},
		{"goes on from the next page", "&genres=27&page=4", 6, 1, 6},
		{"stops at the last page", "&genres=27&page=8", 9, 1, 8},
		{"another filter asks for nothing new", "&genres=99&page=4", 6, 0, 8},
	} {
		w := apiRequest(a, "GET", love+c.query, owner, nil, nil)
		if w.Code != 200 {
			t.Fatal(c.name, w.Code, w.Body.String())
		}
		data := responseData(t, w)
		if data["page"] != c.page || data["total_pages"] != float64(9) || float64(len(data["results"].([]any))) != c.results || tmdb.hits("/search/movie") != c.hits {
			t.Fatal(c.name, data["page"], data["total_pages"], len(data["results"].([]any)), tmdb.hits("/search/movie"))
		}
	}
	// A short search is read to its end before nothing is said to match.
	w := apiRequest(a, "GET", "/api/discover/search?type=movie&query=brief&genres=27", owner, nil, nil)
	if data := responseData(t, w); data["page"] != float64(5) || len(data["results"].([]any)) != 1 {
		t.Fatal(w.Body.String())
	}
	// The number of a title finds it whatever the filters are.
	w = apiRequest(a, "GET", "/api/discover/search?type=movie&query=tmdb:603&genres=27", owner, nil, nil)
	if w.Code != 200 || len(responseData(t, w)["results"].([]any)) != 1 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := apiRequest(a, "GET", "/api/discover/search?query=love&genres=27", owner, nil, nil); w.Code != 400 {
		t.Fatal("filters need a type", w.Code)
	}
	// Unfiltered results never stand in for filtered ones.
	a.tmdb.builtIn = "wrong-key"
	if w := apiRequest(a, "GET", "/api/discover/search?type=movie&query=other&genres=27", owner, nil, nil); w.Code != 503 {
		t.Fatal(w.Code, w.Body.String())
	}
}
