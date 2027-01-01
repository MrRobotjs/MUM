package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// genreTMDB answers what a genre's page asks for, with ids for each list.
func genreTMDB(t *testing.T, a *App, lists func(path string, q url.Values) []int) {
	t.Helper()
	genres := `{"genres":[{"id":35,"name":"Comedy"},{"id":37,"name":"Western"}]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasPrefix(r.URL.Path, "/genre/") {
			w.Write([]byte(genres))
			return
		}
		ids := lists(r.URL.Path, r.URL.Query())
		if ids == nil {
			w.WriteHeader(500)
			return
		}
		results := []map[string]any{}
		for _, id := range ids {
			genre := 35
			if id%10 == 9 {
				genre = 37
			}
			results = append(results, map[string]any{"id": id, "title": "Title", "release_date": "2020-01-01", "genre_ids": []int{genre}})
		}
		json.NewEncoder(w).Encode(map[string]any{"page": 1, "total_pages": 3, "results": results})
	}))
	t.Cleanup(server.Close)
	a.tmdb.base = server.URL
}

func idsFrom(first, count int) []int {
	ids := []int{}
	for i := range count {
		ids = append(ids, first+i)
	}
	return ids
}

func TestDiscoverGenre(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	member := discoverMember(t, s, owner)
	var mu sync.Mutex
	asked := map[string]url.Values{}
	genreTMDB(t, a, func(path string, q url.Values) []int {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case path == "/trending/movie/week" && q.Get("page") == "1":
			return idsFrom(1, 9)
		case path == "/trending/movie/week":
			return []int{}
		case q.Get("sort_by") == "vote_average.desc":
			asked["top"] = q
			return idsFrom(1, 20)
		case q.Get("with_keywords") == "10123":
			asked["dark"] = q
			return idsFrom(5, 20)
		case q.Get("with_keywords") == "8201":
			return nil
		case q.Get("with_keywords") == "9755":
			return idsFrom(1, 8)
		case q.Get("with_genres") == "35,10749":
			return idsFrom(300, 1)
		case q.Get("with_keywords") != "":
			return []int{}
		}
		asked["new"] = q
		return idsFrom(100, 7)
	})
	w := apiRequest(a, "GET", "/api/discover/genres/movie/35", member, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	data := responseData(t, w)
	if genre := data["genre"].(map[string]any); genre["name"] != "Comedy" || genre["id"] != float64(35) {
		t.Fatal(genre)
	}
	got := map[string][]any{}
	order := []string{}
	for _, entry := range data["rows"].([]any) {
		row := entry.(map[string]any)
		order = append(order, row["id"].(string))
		got[row["id"].(string)] = row["results"].([]any)
		if (row["browse"] == nil) != (row["id"] == "trending") {
			t.Error("every row but trending has a longer list", row["id"], row["browse"])
		}
		if browse, ok := row["browse"].(map[string]any); ok && browse["genres"] != "35" && (browse["genres"] != "35,10749" || row["id"] != "romantic-comedies") {
			t.Error(row["id"], browse)
		}
	}
	// One title is enough for a row. Satire can't be read, and all of the
	// parodies are in rows above.
	if strings.Join(order, ",") != "trending,best-new,romantic-comedies,dark-comedies,top-rated" {
		t.Fatal(order)
	}
	// The ninth trending title is a western.
	if len(got["trending"]) != 8 || len(got["top-rated"]) != 20 {
		t.Fatal(len(got["trending"]), len(got["top-rated"]))
	}
	if first := got["dark-comedies"][0].(map[string]any); first["tmdb_id"] != float64(9) {
		t.Error("a title is only in the first row that has it", first)
	}
	if q := asked["new"]; q.Get("primary_release_date.gte") != time.Now().UTC().AddDate(-1, 0, 0).Format(time.DateOnly) || q.Get("vote_average.gte") != genreNewScore {
		t.Error(q)
	}
	if asked["top"].Get("vote_count.gte") != genreVotes["movie"].top || asked["dark"].Get("with_genres") != "35" {
		t.Error(asked)
	}
	for path, code := range map[string]string{"movie/99999": "GENRE_NOT_FOUND", "movie/x": "GENRE_NOT_FOUND", "person/35": "NOT_FOUND"} {
		if w := apiRequest(a, "GET", "/api/discover/genres/"+path, member, nil, nil); w.Code != 404 || !strings.Contains(w.Body.String(), code) {
			t.Error(path, w.Code, w.Body.String())
		}
	}
	if w := apiRequest(a, "GET", "/api/discover/genres/movie/35", "", nil, nil); w.Code != 401 {
		t.Error(w.Code)
	}
}

func TestDiscoverGenreAnimeAndFailure(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	member := discoverMember(t, s, owner)
	var mu sync.Mutex
	working, languages := true, map[string]bool{}
	genreTMDB(t, a, func(path string, q url.Values) []int {
		mu.Lock()
		defer mu.Unlock()
		if !working {
			return nil
		}
		if path == "/discover/tv" {
			languages[q.Get("with_original_language")] = true
		}
		return []int{}
	})
	w := apiRequest(a, "GET", "/api/discover/genres/tv/210024", member, nil, nil)
	if w.Code != 200 || len(responseData(t, w)["rows"].([]any)) != 0 || len(languages) != 1 || !languages["ja"] {
		t.Fatal(w.Code, w.Body.String(), languages)
	}
	mu.Lock()
	working = false
	mu.Unlock()
	if w := apiRequest(a, "GET", "/api/discover/genres/movie/35", member, nil, nil); w.Code != 503 || !strings.Contains(w.Body.String(), "TMDB_UNAVAILABLE") {
		t.Fatal(w.Code, w.Body.String())
	}
}

// Rows are told apart by their ID, and every style says what it is made of.
func TestGenreStyles(t *testing.T) {
	for kind, genres := range genreStyles {
		for genre, styles := range genres {
			seen := map[string]bool{}
			for _, row := range genreRows(kind, genre, time.Now()) {
				query := url.Values{}
				for name, value := range row.Browse {
					query.Set(name, value)
				}
				if _, err := browseQuery(kind, query); err != nil || seen[row.ID] || row.Title == "" {
					t.Error(kind, genre, row.ID, err)
				}
				seen[row.ID] = true
			}
			for _, style := range styles {
				if (style.keyword == 0) == (style.genre == 0) || style.genre == genre {
					t.Error(kind, genre, style)
				}
			}
		}
	}
}
