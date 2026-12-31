package main

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
)

func TestDiscoverListsArePaged(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	tmdb := newTMDBFixture(t, a)
	member := discoverMember(t, s, owner)
	w := apiRequest(a, "GET", "/api/discover/lists/trending?page=2", member, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	page := responseData(t, w)
	if page["page"] != float64(2) || page["total_pages"] != float64(7) || tmdb.query("/trending/all/week").Get("page") != "2" {
		t.Fatal("a list's later pages come from TMDB's", page)
	}
	for _, bad := range []string{"0", "501", "x"} {
		if w := apiRequest(a, "GET", "/api/discover/lists/trending?page="+bad, member, nil, nil); w.Code != 400 {
			t.Fatal("page", bad, w.Code)
		}
	}
}

func TestDiscoverBrowseSorts(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	tmdb := newTMDBFixture(t, a)
	member := discoverMember(t, s, owner)
	catalogueTitle(t, s, "movie", 603, nil)

	w := apiRequest(a, "GET", "/api/discover/browse/movie", member, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	movies := responseData(t, w)
	results := movies["results"].([]any)
	sent := tmdb.query("/discover/movie")
	if sent.Get("sort_by") != "popularity.desc" || sent.Get("include_adult") != "false" || sent.Get("page") != "1" {
		t.Fatal("most popular first, adult titles never asked for", sent)
	}
	if len(results) != 1 || len(results[0].(map[string]any)["availability"].([]any)) != 1 || movies["total_pages"] != float64(12) {
		t.Fatal("movies with where each is, adult titles left out", movies)
	}
	for _, c := range []struct{ kind, sort, want string }{
		{"movie", "title-desc", "original_title.desc"}, {"movie", "release-asc", "primary_release_date.asc"}, {"movie", "rating-desc", "vote_average.desc"},
		{"tv", "release-asc", "first_air_date.asc"}, {"tv", "title-asc", "original_name.asc"}, {"tv", "popularity-asc", "popularity.asc"},
	} {
		if w := apiRequest(a, "GET", "/api/discover/browse/"+c.kind+"?sort="+c.sort+"&page=3", member, nil, nil); w.Code != 200 {
			t.Fatal(c, w.Code, w.Body.String())
		}
		if sent := tmdb.query("/discover/" + c.kind); sent.Get("sort_by") != c.want || sent.Get("page") != "3" {
			t.Fatal(c, sent)
		}
	}
	shows := responseData(t, apiRequest(a, "GET", "/api/discover/browse/tv", member, nil, nil))
	if shows["total_pages"] != float64(500) || shows["results"].([]any)[0].(map[string]any)["media_type"] != "tv" {
		t.Fatal("TV shows, at most 500 pages", shows)
	}
	before := tmdb.hits("/discover/movie")
	for path, code := range map[string]int{"/api/discover/browse/movie?sort=bogus": 400, "/api/discover/browse/movie?page=501": 400,
		"/api/discover/browse/movie?page=0": 400, "/api/discover/browse/person": 404} {
		if w := apiRequest(a, "GET", path, member, nil, nil); w.Code != code {
			t.Fatal(path, w.Code, w.Body.String())
		}
	}
	if tmdb.hits("/discover/movie") != before {
		t.Fatal("bad input reached TMDB")
	}
}

func TestBrowseFiltersReachTMDB(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	tmdb := newTMDBFixture(t, a)
	member := discoverMember(t, s, owner)
	movie := "/api/discover/browse/movie?from=2020-01-01&to=2021-12-31&studio=420&genres=28,12&exclude_genres=27,53&keywords=1,2&exclude_keywords=3&language=en,es" +
		"&rating=PG,PG-13&region=GB&watch_region=CA&runtime_min=60&runtime_max=180&score_min=6.5&score_max=10&votes_min=100&votes_max=5000&providers=8,9"
	if w := apiRequest(a, "GET", movie, member, nil, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	want := map[string]string{"primary_release_date.gte": "2020-01-01", "primary_release_date.lte": "2021-12-31", "with_companies": "420", "with_genres": "28,12", "without_genres": "27,53",
		"with_keywords": "1,2", "without_keywords": "3", "with_original_language": "en|es", "certification": "PG|PG-13", "certification_country": "GB",
		"with_runtime.gte": "60", "with_runtime.lte": "180", "vote_average.gte": "6.5", "vote_average.lte": "10", "vote_count.gte": "100", "vote_count.lte": "5000",
		"with_watch_providers": "8|9", "watch_region": "CA", "include_adult": "false"}
	sent := tmdb.query("/discover/movie")
	for key, value := range want {
		if sent.Get(key) != value {
			t.Fatal(key, sent.Get(key), "want", value)
		}
	}
	if w := apiRequest(a, "GET", "/api/discover/browse/tv?from=2010-01-01&status=0,3&rating=TV-MA", member, nil, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	sent = tmdb.query("/discover/tv")
	if sent.Get("first_air_date.gte") != "2010-01-01" || sent.Get("with_status") != "0|3" || sent.Get("certification") != "TV-MA" || sent.Get("certification_country") != "US" || sent.Get("watch_region") != "" {
		t.Fatal("TV shows filter by first air date and status; ratings default to the US", sent)
	}
	if w := apiRequest(a, "GET", "/api/discover/browse/movie", member, nil, nil); w.Code != 200 || tmdb.query("/discover/movie").Get("with_genres") != "" {
		t.Fatal("no filters send none", tmdb.query("/discover/movie"))
	}
}

func TestBrowseRejectsBadFilters(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	tmdb := newTMDBFixture(t, a)
	member := discoverMember(t, s, owner)
	many := "1"
	for i := 2; i <= 21; i++ {
		many += "," + itoa(int64(i))
	}
	for _, path := range []string{
		"movie?from=2020-13-01", "movie?to=yesterday", "movie?runtime_max=401", "movie?runtime_min=-1", "movie?score_min=11", "movie?score_max=6.55",
		"movie?votes_max=1000001", "movie?score_min=10.5", "movie?score_max=10.9", "movie?genres=" + many, "movie?genres=28,,12", "movie?exclude_genres=x", "tv?exclude_genres=" + many, "movie?genres=x", "movie?language=eng", "tv?studio=420", "movie?status=1",
		"tv?status=6", "movie?rating=%3Cscript%3E", "movie?rating=PG,,R", "movie?language=en,eng", "movie?region=gb", "movie?providers=8&watch_region=ca", "movie?providers=8|9", "movie?runtime_min=120&runtime_max=60",
		"movie?from=2022-01-01&to=2021-01-01", "movie?studio=1,2",
	} {
		if w := apiRequest(a, "GET", "/api/discover/browse/"+path, member, nil, nil); w.Code != 400 || !strings.Contains(w.Body.String(), "INVALID_BROWSE") {
			t.Fatal(path, w.Code, w.Body.String())
		}
	}
	if tmdb.hits("/discover/movie")+tmdb.hits("/discover/tv") != 0 {
		t.Fatal("bad filters reached TMDB")
	}
}

func TestBrowseLookups(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	tmdb := newTMDBFixture(t, a)
	member := discoverMember(t, s, owner)
	get := func(path string) map[string]any {
		t.Helper()
		w := apiRequest(a, "GET", path, member, nil, nil)
		if w.Code != 200 {
			t.Fatal(path, w.Code, w.Body.String())
		}
		return responseData(t, w)
	}
	if got := fmt.Sprint(get("/api/discover/genres/movie")["genres"]); got != "[map[id:28 name:Action] map[id:12 name:Adventure]]" {
		t.Fatal("genres", got)
	}
	if got := fmt.Sprint(get("/api/discover/languages")["languages"]); got != "[map[code:en name:English] map[code:fr name:French] map[code:xx name:No Language]]" {
		t.Fatal("languages by name", got)
	}
	if got := fmt.Sprint(get("/api/discover/certifications/movie")["certifications"]); got != "[map[code:PG order:2] map[code:R order:4]]" {
		t.Fatal("the US ratings in order", got)
	}
	if got := fmt.Sprint(get("/api/discover/certifications/movie?region=GB")["certifications"]); got != "[map[code:15 order:4]]" {
		t.Fatal("ratings for the region", got)
	}
	providers := get("/api/discover/providers/movie?region=US")["providers"].([]any)
	first := providers[0].(map[string]any)
	if len(providers) != 2 || first["name"] != "Netflix" || first["id"] != float64(8) || first["logo_url"] == nil || tmdb.query("/watch/providers/movie").Get("watch_region") != "US" {
		t.Fatal("streaming services for the region, most shown first, with logos", providers)
	}
	many := get("/api/discover/providers/movie?region=CA")["providers"].([]any)
	if len(many) != browseMaxServices || many[0].(map[string]any)["id"] != float64(510) {
		t.Fatal("a long list keeps the most shown services", len(many), many[0])
	}
	if got := fmt.Sprint(get("/api/discover/regions")["regions"]); got != "[map[code:DE name:Germany] map[code:GB name:United Kingdom] map[code:US name:United States of America]]" {
		t.Fatal("streaming countries by name", got)
	}
	if got := fmt.Sprint(get("/api/discover/companies?query=marvel")["companies"]); got != "[map[id:420 name:Marvel Studios]]" || tmdb.query("/search/company").Get("query") != "marvel" {
		t.Fatal("studios", got)
	}
	if got := fmt.Sprint(get("/api/discover/keywords?query=hack")["keywords"]); got != "[map[id:1 name:hacker]]" {
		t.Fatal("keywords", got)
	}
	for path, code := range map[string]int{"/api/discover/genres/person": 404, "/api/discover/companies?query=": 400, "/api/discover/keywords?query=" + strings.Repeat("x", 101): 400,
		"/api/discover/providers/movie?region=usa": 400, "/api/discover/certifications/tv?region=1": 400} {
		if w := apiRequest(a, "GET", path, member, nil, nil); w.Code != code {
			t.Fatal(path, w.Code)
		}
	}
	setDiscover(t, s, false)
	if w := apiRequest(a, "GET", "/api/discover/genres/movie", member, nil, nil); w.Code != 404 || !strings.Contains(w.Body.String(), "DISCOVER_OFF") {
		t.Fatal("lookups need Discover", w.Code)
	}
}

func TestBrowseAnime(t *testing.T) {
	for _, c := range []struct{ query, genres, language, keywords, without string }{
		{"anime=only", "16", "ja", "", ""},
		{"anime=only&genres=16,28", "16,28", "ja", "", ""},
		{"anime=only&genres=28&language=en,ja", "28,16", "ja", "", ""},
		{"anime=only&language=en", "", "en", "210024", ""},
		{"genres=28,35", "28,35", "", "", ""},
		{"genres=28,35&genre_match=any", "28|35", "", "", ""},
		{"genres=28,35&genre_match=any&anime=only", "28|35", "", "210024", ""},
		{"genres=28&genre_match=any&anime=only", "28,16", "ja", "", ""},
		{"anime=hide&exclude_keywords=3", "", "", "", "3,210024"},
	} {
		q, _ := url.ParseQuery(c.query)
		got, err := browseQuery("movie", q)
		if err != nil || got.Get("with_genres") != c.genres || got.Get("with_original_language") != c.language || got.Get("with_keywords") != c.keywords || got.Get("without_keywords") != c.without {
			t.Error(c.query, got, err)
		}
	}
	for _, q := range []url.Values{{"anime": {"yes"}}, {"genre_match": {"some"}}} {
		if _, err := browseQuery("tv", q); err == nil {
			t.Error("an unknown value was taken", q)
		}
	}
}
