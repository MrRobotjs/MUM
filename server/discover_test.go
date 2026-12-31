package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
)

const (
	tmdbFixtureKey = "tmdb-fixture-key"
	ownTMDBKey     = "0123456789abcdef0123456789abcdef"
	ownTMDBToken   = "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJmaXh0dXJlIn0.c2lnbmF0dXJlLWZpeHR1cmU"
)

// tmdbFixture is a fake TMDB and image host that counts upstream calls.
type tmdbFixture struct {
	*httptest.Server
	mu    sync.Mutex
	calls map[string]int
	keys  []string
	// queries holds the last query sent to each path.
	queries map[string]url.Values
}

func newTMDBFixture(t *testing.T, a *App) *tmdbFixture {
	t.Helper()
	// Discover starts off.
	if _, err := a.store.writer.Exec("UPDATE discover_settings SET enabled=1 WHERE singleton=1 AND enabled=0 AND revision=1"); err != nil {
		t.Fatal(err)
	}
	f := &tmdbFixture{calls: map[string]int{}, queries: map[string]url.Values{}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.calls[r.URL.Path]++
		f.queries[r.URL.Path] = r.URL.Query()
		f.mu.Unlock()
		if strings.HasPrefix(r.URL.Path, "/img/") {
			switch r.URL.Path {
			case "/img/w342/poster.jpg", "/img/w1280/back.jpg", "/tvdb/banners/posters/81189-1.jpg":
				w.Header().Set("Content-Type", "image/jpeg")
				w.Write([]byte("jpeg-bytes"))
			default:
				w.Header().Set("Content-Type", "text/html")
				w.Write([]byte("<html>"))
			}
			return
		}
		if strings.HasPrefix(r.URL.Path, "/tvdb/") {
			w.Header().Set("Content-Type", "image/jpeg")
			w.Write([]byte("tvdb-bytes"))
			return
		}
		key := r.URL.Query().Get("api_key")
		if bearer, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
			key = bearer
		}
		if key != tmdbFixtureKey && key != ownTMDBKey && key != ownTMDBToken {
			w.WriteHeader(401)
			return
		}
		f.mu.Lock()
		f.keys = append(f.keys, key)
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/authentication":
			w.Write([]byte(`{"success":true}`))
		case "/search/multi":
			json.NewEncoder(w).Encode(map[string]any{"page": 1, "total_pages": 3, "results": []map[string]any{
				{"media_type": "movie", "id": 603, "title": "The Matrix", "release_date": "1999-03-31", "poster_path": "/poster.jpg", "overview": "A hacker learns the truth."},
				{"media_type": "tv", "id": 1399, "name": "Thrones", "first_air_date": "2011-04-17", "poster_path": "/../../etc/passwd"},
				{"media_type": "person", "id": 1, "name": "Someone"},
				{"media_type": "movie", "id": 9, "title": "Adult", "adult": true},
			}})
		case "/find/tt0133093", "/find/121361":
			found := map[string]any{"movie_results": []any{}, "tv_results": []any{}, "person_results": []any{}}
			switch r.URL.Path + r.URL.Query().Get("external_source") {
			case "/find/tt0133093imdb_id":
				found["movie_results"] = []map[string]any{{"id": 603, "title": "The Matrix", "release_date": "1999-03-31", "media_type": "movie"}}
			case "/find/121361tvdb_id":
				found["tv_results"] = []map[string]any{{"id": 1399, "name": "Thrones", "first_air_date": "2011-04-17"}}
			}
			json.NewEncoder(w).Encode(found)
		case "/trending/all/week":
			json.NewEncoder(w).Encode(map[string]any{"page": 1, "total_pages": 7, "results": []map[string]any{{"media_type": "movie", "id": 603, "title": "The Matrix"}, {"media_type": "person", "id": 5, "name": "Someone"}, {"media_type": "tv", "id": 1399, "name": "Thrones"}}})
		case "/tv/popular":
			json.NewEncoder(w).Encode(map[string]any{"results": []map[string]any{{"id": 1399, "name": "Thrones", "first_air_date": "2011-04-17"}}})
		case "/movie/10378":
			json.NewEncoder(w).Encode(map[string]any{"id": 10378, "title": "Big Buck Bunny", "release_date": "2008-04-10", "overview": "A giant rabbit.", "poster_path": "/bunny.jpg"})
		case "/movie/603":
			json.NewEncoder(w).Encode(map[string]any{"id": 603, "title": "The Matrix", "overview": "A hacker learns the truth.", "release_date": "1999-03-31", "runtime": 136, "vote_average": 8.24, "status": "Released",
				"poster_path": "/poster.jpg", "backdrop_path": "/back.jpg", "genres": []map[string]any{{"name": "Action"}},
				"external_ids":      map[string]any{"imdb_id": "tt0133093"},
				"original_language": "en", "production_countries": []map[string]any{{"name": "United States of America"}},
				"belongs_to_collection": map[string]any{"id": 2344, "name": "The Matrix Collection", "backdrop_path": "/coll.jpg"},
				"keywords":              map[string]any{"keywords": []map[string]any{{"id": 1, "name": "hacker"}, {"id": 1, "name": "hacker"}, {"id": 2, "name": "simulated reality"}, {"name": "no id"}}},
				"watch/providers": map[string]any{"results": map[string]any{
					"US":  map[string]any{"flatrate": []map[string]any{{"provider_name": "Max", "logo_path": "/max.png", "display_priority": 2}, {"provider_name": "Netflix", "logo_path": "/nf.png", "display_priority": 1}}, "buy": []map[string]any{{"provider_name": "Shop"}}},
					"GB":  map[string]any{"flatrate": []map[string]any{{"provider_name": "Now", "logo_path": "../now.png"}}},
					"bad": map[string]any{"flatrate": []map[string]any{{"provider_name": "Nope"}}},
				}},
				"tagline": "Welcome to the real world.", "budget": 63000000, "revenue": 0, "production_companies": []map[string]any{{"name": "Village Roadshow"}},
				"credits": map[string]any{"cast": []map[string]any{{"id": 6384, "name": "Keanu Reeves", "character": "Neo", "profile_path": "/keanu.jpg"}, {"name": "Carrie-Anne Moss", "profile_path": "../x.jpg"}},
					"crew": []map[string]any{{"name": "Joel Silver", "job": "Producer", "department": "Production"}, {"id": 9340, "name": "Lana Wachowski", "job": "Director", "department": "Directing", "profile_path": "/lana.jpg"},
						{"name": "Lana Wachowski", "job": "Director"}, {"name": "Grip", "job": "Key Grip"}, {"name": "Lilly Wachowski", "job": "Director", "department": "Directing"}, {"name": "Lana Wachowski", "job": "Writer"}}},
				"recommendations": map[string]any{"results": []map[string]any{{"id": 604, "title": "The Matrix Reloaded", "release_date": "2003-05-15", "poster_path": "/reloaded.jpg"}, {"id": 1, "title": "Adult", "adult": true}}},
				"videos":          map[string]any{"results": []map[string]any{{"site": "Vimeo", "type": "Trailer", "key": "abcdefg"}, {"site": "YouTube", "type": "Trailer", "key": "m8e-FF8MsqU", "official": true}, {"site": "YouTube", "type": "Trailer", "key": "bad key!"}}}})
		case "/tv/1399":
			json.NewEncoder(w).Encode(map[string]any{"id": 1399, "name": "Thrones", "first_air_date": "2011-04-17", "episode_run_time": []int{60},
				"created_by": []map[string]any{{"name": "David Benioff"}}, "keywords": map[string]any{"results": []map[string]any{{"id": 3, "name": "dragon"}}}, "networks": []map[string]any{{"name": "HBO"}},
				"external_ids": map[string]any{"tvdb_id": 121361}, "seasons": []map[string]any{{"season_number": 0, "name": "Specials", "episode_count": 3}, {"season_number": 1, "name": "Season 1", "episode_count": 10, "air_date": "2011-04-17"}}})
		case "/tv/1399/season/1":
			json.NewEncoder(w).Encode(map[string]any{"season_number": 1, "name": "Season 1", "overview": "Winter is coming.", "air_date": "2011-04-17", "episodes": []map[string]any{
				{"episode_number": 1, "name": "Winter Is Coming", "air_date": "2011-04-17", "runtime": 62, "still_path": "/still.jpg", "overview": "Lord Stark is troubled."},
				{"episode_number": 2, "name": "The Kingsroad", "air_date": "bad", "still_path": "../x.jpg"},
				{"episode_number": 3, "name": "Lord Snow"}}})
		case "/tv/1399/season/7":
			json.NewEncoder(w).Encode(map[string]any{"season_number": 6, "name": "Wrong"})
		case "/keyword/2":
			w.Write([]byte(`{"id":2,"name":"simulated reality"}`))
		case "/genre/movie/list":
			w.Write([]byte(`{"genres":[{"id":28,"name":"Action"},{"id":12,"name":"Adventure"},{"id":0,"name":"Bad"}]}`))
		case "/genre/tv/list":
			w.Write([]byte(`{"genres":[{"id":10765,"name":"Sci-Fi & Fantasy"}]}`))
		case "/configuration/languages":
			w.Write([]byte(`[{"iso_639_1":"fr","english_name":"French"},{"iso_639_1":"en","english_name":"English"},{"iso_639_1":"xx","english_name":"No Language"},{"iso_639_1":"bad!","english_name":"Bad"}]`))
		case "/certification/movie/list":
			w.Write([]byte(`{"certifications":{"US":[{"certification":"R","order":4},{"certification":"PG","order":2},{"certification":"bad cert","order":1}],"GB":[{"certification":"15","order":4}]}}`))
		case "/watch/providers/movie":
			if r.URL.Query().Get("watch_region") == "CA" {
				services := []map[string]any{}
				for i := 1; i <= 510; i++ {
					services = append(services, map[string]any{"provider_id": i, "provider_name": "Service " + strconv.Itoa(i), "display_priorities": map[string]int{"CA": 511 - i}})
				}
				json.NewEncoder(w).Encode(map[string]any{"results": services})
				return
			}
			w.Write([]byte(`{"results":[{"provider_id":9,"provider_name":"Prime Video","logo_path":"/prime.png","display_priorities":{"US":2}},{"provider_id":8,"provider_name":"Netflix","logo_path":"/nf.png","display_priorities":{"US":1}},{"provider_id":0,"provider_name":"Bad"}]}`))
		case "/watch/providers/regions":
			w.Write([]byte(`{"results":[{"iso_3166_1":"GB","english_name":"United Kingdom"},{"iso_3166_1":"US","english_name":"United States of America"},{"iso_3166_1":"usa","english_name":"Bad"},{"iso_3166_1":"DE","english_name":"Germany"}]}`))
		case "/search/movie":
			results := []map[string]any{}
			if q := r.URL.Query(); q.Get("query") == "brief" {
				// Five pages, with a match for horror only on the last.
				if q.Get("page") == "5" {
					results = append(results, map[string]any{"id": 77, "title": "Brief", "genre_ids": []int{27}})
				}
				json.NewEncoder(w).Encode(map[string]any{"total_pages": 5, "results": results})
				return
			}
			if q := r.URL.Query(); q.Get("query") == "love" {
				// Nine pages: page 1 has one match for horror, 5 and 9 have one too.
				page, _ := strconv.Atoi(q.Get("page"))
				for i := range 20 {
					genres := []int{35}
					if page%4 == 1 && i == 0 {
						genres = []int{27, 53}
					}
					results = append(results, map[string]any{"id": page*100 + i, "title": "Love", "release_date": "1985-06-01", "genre_ids": genres, "original_language": "en", "vote_average": 7.5, "vote_count": 90})
				}
				json.NewEncoder(w).Encode(map[string]any{"page": page, "total_pages": 9, "results": results})
				return
			}
			if r.URL.Query().Get("query") == "The Matrix" {
				results = append(results, map[string]any{"id": 603, "title": "The Matrix", "release_date": "1999-03-31", "poster_path": "/poster.jpg"})
			}
			if strings.HasSuffix(r.URL.Query().Get("query"), "matrix") {
				results = append(results, map[string]any{"id": 603, "title": "The Matrix", "release_date": "1999-03-31", "poster_path": "/poster.jpg", "overview": "A hacker learns the truth."},
					map[string]any{"id": 10378, "title": "Big Buck Bunny", "release_date": "2008-04-10"})
			}
			json.NewEncoder(w).Encode(map[string]any{"page": 1, "total_pages": 1, "results": results})
		case "/search/tv":
			results := []map[string]any{}
			if r.URL.Query().Get("query") == "Thrones" {
				results = append(results, map[string]any{"id": 1399, "name": "Thrones", "first_air_date": "2011-04-17", "poster_path": "/thrones.jpg"})
			}
			json.NewEncoder(w).Encode(map[string]any{"page": 1, "total_pages": 1, "results": results})
		case "/search/company":
			w.Write([]byte(`{"page":1,"results":[{"id":420,"name":"Marvel Studios"},{"id":0,"name":"Bad"}]}`))
		case "/search/keyword":
			w.Write([]byte(`{"page":1,"results":[{"id":1,"name":"hacker"}]}`))
		case "/discover/tv":
			json.NewEncoder(w).Encode(map[string]any{"page": 1, "total_pages": 900, "results": []map[string]any{{"id": 1399, "name": "Thrones", "first_air_date": "2011-04-17"}}})
		case "/discover/movie":
			if q := r.URL.Query(); q.Get("sort_by") == "vote_count.desc" {
				if q.Get("with_original_language") == "ja" {
					json.NewEncoder(w).Encode(map[string]any{"results": []map[string]any{{"backdrop_path": "/anime.jpg", "genre_ids": []int{16}}}})
					return
				}
				if q.Get("with_genres") == "12" {
					json.NewEncoder(w).Encode(map[string]any{"results": []map[string]any{{"backdrop_path": "/both.jpg", "genre_ids": []int{28, 12}}, {"backdrop_path": nil, "genre_ids": []int{12}}, {"backdrop_path": "/quest.jpg", "genre_ids": []int{12}}}})
					return
				}
				json.NewEncoder(w).Encode(map[string]any{"results": []map[string]any{{"backdrop_path": "/adult.jpg", "genre_ids": []int{28}, "adult": true}, {"backdrop_path": "/both.jpg", "genre_ids": []int{28, 12}}}})
				return
			}
			if r.URL.Query().Get("with_keywords") != "2" {
				json.NewEncoder(w).Encode(map[string]any{"page": 1, "total_pages": 12, "results": []map[string]any{{"id": 603, "title": "The Matrix", "release_date": "1999-03-31"}, {"id": 9, "title": "Adult", "adult": true}}})
				return
			}
			if r.URL.Query().Get("with_keywords") != "2" || r.URL.Query().Get("include_adult") != "false" {
				w.WriteHeader(400)
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"page": 1, "total_pages": 2, "results": []map[string]any{{"id": 603, "title": "The Matrix", "release_date": "1999-03-31"}, {"id": 9, "title": "Adult", "adult": true}}})
		case "/person/6384":
			json.NewEncoder(w).Encode(map[string]any{"id": 6384, "name": "Keanu Reeves", "biography": "An actor.", "birthday": "1964-09-02", "deathday": nil, "place_of_birth": "Beirut, Lebanon",
				"known_for_department": "Acting", "also_known_as": []string{"Keanu", "Keanu", ""}, "profile_path": "/keanu.jpg", "imdb_id": "nm0000206",
				"combined_credits": map[string]any{
					"cast": []map[string]any{{"media_type": "movie", "id": 603, "title": "The Matrix", "character": "Neo", "vote_count": 100, "backdrop_path": "/matrix-back.jpg"}, {"media_type": "movie", "id": 603, "title": "The Matrix", "character": "Thomas Anderson", "vote_count": 100, "backdrop_path": "/matrix-back.jpg"},
						{"media_type": "tv", "id": 1399, "name": "Thrones", "character": "Self", "vote_count": 500, "backdrop_path": "/thrones-back.jpg"}, {"media_type": "movie", "id": 9, "title": "Adult", "adult": true}},
					"crew": []map[string]any{{"media_type": "movie", "id": 604, "title": "The Matrix Reloaded", "job": "Producer", "backdrop_path": "bad path"}}}})
		case "/person/7":
			w.Write([]byte(`{"id":7,"name":"Someone","adult":true}`))
		case "/collection/2344":
			json.NewEncoder(w).Encode(map[string]any{"id": 2344, "name": "The Matrix Collection", "overview": "Neo's story.", "poster_path": "/poster.jpg", "backdrop_path": "/back.jpg",
				"parts": []map[string]any{{"id": 604, "title": "The Matrix Reloaded", "release_date": "2003-05-15"}, {"id": 999, "title": "The Matrix 5"}, {"id": 603, "title": "The Matrix", "release_date": "1999-03-31"}, {"id": 7, "title": "Adult", "adult": true}}})
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(f.Close)
	a.tmdb.base, a.tmdb.builtIn = f.URL, tmdbFixtureKey
	a.tmdb.images = map[string]string{"tmdb": f.URL + "/img", "tvdb": f.URL + "/tvdb"}
	return f
}

func (f *tmdbFixture) hits(path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[path]
}

// query returns the last query sent to a path, or nil.
func (f *tmdbFixture) query(path string) url.Values {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.queries[path]
}

// catalogueTitle adds a top-level item with external IDs to a Plex library.
func catalogueTitle(t *testing.T, s *Store, kind string, tmdb, tvdb any) int64 {
	t.Helper()
	activityExec(t, s, "UPDATE provider_settings SET enabled=1 WHERE provider_id='plex'")
	var server int64
	if s.reader.QueryRow("SELECT id FROM media_servers WHERE server_nickname='Plex Home'").Scan(&server) != nil {
		activityExec(t, s, `INSERT INTO media_servers(server_nickname,service_type,url,api_key,is_active) VALUES('Plex Home','plex','http://127.0.0.1:1','fixture-secret',1)`)
		s.reader.QueryRow("SELECT id FROM media_servers WHERE server_nickname='Plex Home'").Scan(&server)
		activityExec(t, s, "INSERT INTO media_libraries(server_id,external_id,name) VALUES(?,'movies','Movies'),(?,'shows','TV Shows')", server, server)
	}
	library := map[string]string{"movie": "movies", "show": "shows"}[kind]
	external := kind + "-" + itoa(int64(countRows(t, s, "SELECT count(*) FROM media_items")+1))
	activityExec(t, s, "INSERT INTO media_items(library_id,server_id,external_id,title,item_type,tmdb_id,tvdb_id) SELECT id,?,?,'Item',?,?,? FROM media_libraries WHERE server_id=? AND external_id=?",
		server, external, kind, tmdb, tvdb, server, library)
	var id int64
	s.reader.QueryRow("SELECT id FROM media_items WHERE external_id=?", external).Scan(&id)
	return id
}

func discoverMember(t *testing.T, s *Store, owner string) string {
	t.Helper()
	p, _ := s.Authenticate(t.Context(), owner)
	member, err := s.CreateAccount(t.Context(), p.UUID, "viewer", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	session, _ := s.issueSession(t.Context(), member, false)
	return session.Access
}

func search(t *testing.T, a *App, token, query string) map[string]any {
	t.Helper()
	w := apiRequest(a, "GET", "/api/discover/search?query="+url.QueryEscape(query), token, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), tmdbFixtureKey) || strings.Contains(w.Body.String(), arrFixtureKey) || strings.Contains(w.Body.String(), "fixture-secret") {
		t.Fatal("search response exposes a key")
	}
	return responseData(t, w)
}

func TestDiscoverSearchUsesTMDBWithAvailability(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	tmdb := newTMDBFixture(t, a)
	movie := catalogueTitle(t, s, "movie", 603, nil)
	catalogueTitle(t, s, "show", nil, 121361)
	catalogueTitle(t, s, "movie", 1399, nil) // same number, other kind: not a match
	member := discoverMember(t, s, owner)

	data := search(t, a, member, "matrix")
	results := data["results"].([]any)
	if data["source"] != "tmdb" || data["total_pages"] != float64(3) || len(results) != 2 {
		t.Fatal(data)
	}
	matrix, thrones := results[0].(map[string]any), results[1].(map[string]any)
	if matrix["title"] != "The Matrix" || matrix["year"] != float64(1999) || matrix["media_type"] != "movie" || matrix["poster_url"] == nil || thrones["poster_url"] != nil {
		t.Fatal(matrix, thrones)
	}
	available := matrix["availability"].([]any)
	if len(available) != 1 || available[0].(map[string]any)["server"] != "Plex Home" || available[0].(map[string]any)["library"] != "Movies" || available[0].(map[string]any)["link"] != nil {
		t.Fatal("members see where a title is, without links", available)
	}
	if entry := available[0].(map[string]any); entry["service_type"] == "" || entry["color"] != "" {
		t.Fatal("availability names the server's service for its badge", entry)
	}
	// TV matches by TVDB ID only after details are read; search has no TVDB ID.
	if len(thrones["availability"].([]any)) != 0 {
		t.Fatal(thrones)
	}

	admin := search(t, a, owner, "matrix")["results"].([]any)[0].(map[string]any)["availability"].([]any)
	if link := admin[0].(map[string]any)["link"].(map[string]any); link["media_id"] != float64(movie) || link["server_id"] == nil || link["library_id"] == nil {
		t.Fatal("administrators get the media page link", admin)
	}
	if n := tmdb.hits("/search/multi"); n != 1 {
		t.Fatal("repeated searches come from the cache", n)
	}

	// The poster link works for its session only, and only while it lasts.
	poster := matrix["poster_url"].(string)
	w := apiRequest(a, "GET", poster, "", nil, nil)
	if w.Code != 200 || w.Body.String() != "jpeg-bytes" || w.Header().Get("Content-Type") != "image/jpeg" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal(w.Code, w.Body.String(), w.Header())
	}
	apiRequest(a, "GET", poster, "", nil, nil)
	if n := tmdb.hits("/img/w342/poster.jpg"); n != 1 {
		t.Fatal("pictures are cached", n)
	}
	for _, bad := range []string{strings.Replace(poster, "poster.jpg", "other.jpg", 1), strings.Replace(poster, "&g=", "&g=x", 1), strings.Replace(poster, "tmdb%2Fw342%2Fposter.jpg", "tvdb%2F..%2Fsecret.jpg", 1)} {
		if w := apiRequest(a, "GET", bad, "", nil, nil); w.Code != 403 {
			t.Fatal("tampered link", bad, w.Code)
		}
	}
	viewer, _ := s.Authenticate(t.Context(), member)
	activityExec(t, s, "DELETE FROM app_sessions WHERE user_uuid=?", viewer.UUID)
	if w := apiRequest(a, "GET", poster, "", nil, nil); w.Code != 403 {
		t.Fatal("link outlived its session", w.Code)
	}
}

func TestDiscoverDetails(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	catalogueTitle(t, s, "show", nil, 121361)

	w := apiRequest(a, "GET", "/api/discover/movie/603", owner, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	movie := responseData(t, w)["title"].(map[string]any)
	if movie["runtime"] != float64(136) || movie["rating"] != 8.2 || movie["imdb_id"] != "tt0133093" || movie["trailer_url"] != "https://www.youtube.com/watch?v=m8e-FF8MsqU" ||
		len(movie["cast"].([]any)) != 2 || movie["genres"].([]any)[0] != "Action" || movie["backdrop_url"] == nil || len(movie["seasons"].([]any)) != 0 {
		t.Fatal(movie)
	}
	if w := apiRequest(a, "GET", movie["backdrop_url"].(string), "", nil, nil); w.Code != 200 || !strings.Contains(movie["backdrop_url"].(string), "w1280") {
		t.Fatal("backdrop", w.Code)
	}
	// The page's extra facts: every crew job as its own entry, headline jobs first, no repeats; photos only from the fixed host.
	crew, cast, recommended := movie["crew"].([]any), movie["cast"].([]any), movie["recommendations"].([]any)
	if movie["tagline"] != "Welcome to the real world." || movie["release_date"] != "1999-03-31" || movie["budget"] != float64(63000000) || movie["revenue"] != nil ||
		movie["studios"].([]any)[0] != "Village Roadshow" || fmt.Sprint(crewNames(crew)) != "[Director:Lana Wachowski Director:Lilly Wachowski Writer:Lana Wachowski Producer:Joel Silver Key Grip:Grip]" ||
		crew[0].(map[string]any)["department"] != "Directing" || crew[0].(map[string]any)["profile_url"] == nil || crew[1].(map[string]any)["profile_url"] != nil ||
		cast[0].(map[string]any)["profile_url"] == nil || cast[1].(map[string]any)["profile_url"] != nil ||
		len(recommended) != 1 || recommended[0].(map[string]any)["tmdb_id"] != float64(604) || recommended[0].(map[string]any)["poster_url"] == nil {
		t.Fatal(movie)
	}

	// Tags, collection and streaming: providers are the viewer's region's subscriptions in TMDB's order.
	streaming, collection := movie["streaming"].([]any), movie["collection"].(map[string]any)
	if fmt.Sprint(movie["keywords"]) != "[map[id:1 name:hacker] map[id:2 name:simulated reality]]" ||
		cast[0].(map[string]any)["id"] != float64(6384) || cast[1].(map[string]any)["id"] != float64(0) || crew[0].(map[string]any)["id"] != float64(9340) || movie["original_language"] != "en" || movie["countries"].([]any)[0] != "United States of America" ||
		collection["id"] != float64(2344) || collection["name"] != "The Matrix Collection" || collection["backdrop_url"] == nil ||
		len(streaming) != 2 || streaming[0].(map[string]any)["name"] != "Netflix" || !strings.Contains(streaming[0].(map[string]any)["logo_url"].(string), "w92") {
		t.Fatal(movie)
	}
	gb := responseData(t, apiRequest(a, "GET", "/api/discover/movie/603?region=GB", owner, nil, nil))["title"].(map[string]any)["streaming"].([]any)
	nz := responseData(t, apiRequest(a, "GET", "/api/discover/movie/603?region=NZ", owner, nil, nil))["title"].(map[string]any)["streaming"].([]any)
	if len(gb) != 1 || gb[0].(map[string]any)["name"] != "Now" || gb[0].(map[string]any)["logo_url"] != nil || len(nz) != 0 {
		t.Fatal("streaming follows the region", gb, nz)
	}
	if w := apiRequest(a, "GET", "/api/discover/movie/603?region=gb", owner, nil, nil); w.Code != 400 {
		t.Fatal("region", w.Code)
	}

	show := responseData(t, apiRequest(a, "GET", "/api/discover/tv/1399", owner, nil, nil))["title"].(map[string]any)
	seasons := show["seasons"].([]any)
	if show["tvdb_id"] != float64(121361) || show["runtime"] != float64(60) || len(seasons) != 2 || seasons[1].(map[string]any)["episode_count"] != float64(10) ||
		len(show["availability"].([]any)) != 1 || show["crew"].([]any)[0].(map[string]any)["job"] != "Creator" || show["studios"].([]any)[0] != "HBO" {
		t.Fatal("a show matches the catalogue by its TVDB ID", show)
	}
	if fmt.Sprint(show["keywords"]) != "[map[id:3 name:dragon]]" || show["collection"] != nil || len(show["streaming"].([]any)) != 0 {
		t.Fatal(show)
	}

	for path, code := range map[string]int{"/api/discover/movie/404": 404, "/api/discover/movie/0": 400, "/api/discover/tv/abc": 400} {
		if w := apiRequest(a, "GET", path, owner, nil, nil); w.Code != code {
			t.Fatal(path, w.Code)
		}
	}
	a.tmdb.builtIn = ""
	if w := apiRequest(a, "GET", "/api/discover/tv/1399", owner, nil, nil); w.Code != 503 {
		t.Fatal("details without TMDB", w.Code)
	}
}

func TestDiscoverSeasonEpisodes(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	show := catalogueTitle(t, s, "show", nil, 121361)
	for _, n := range []int{1, 3} {
		activityExec(t, s, `INSERT INTO media_items(library_id,server_id,external_id,parent_id,title,item_type,season_number,episode_number)
		 SELECT library_id,server_id,?,external_id,'Episode','episode',1,? FROM media_items WHERE id=?`, "ep-1-"+itoa(int64(n)), n, show)
	}
	member := discoverMember(t, s, owner)

	w := apiRequest(a, "GET", "/api/discover/tv/1399/season/1?tvdb=121361", member, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	season := responseData(t, w)["season"].(map[string]any)
	episodes := season["episodes"].([]any)
	first, second, third := episodes[0].(map[string]any), episodes[1].(map[string]any), episodes[2].(map[string]any)
	if season["name"] != "Season 1" || season["overview"] != "Winter is coming." || len(episodes) != 3 ||
		first["name"] != "Winter Is Coming" || first["runtime"] != float64(62) || first["air_date"] != "2011-04-17" || first["still_url"] == nil || first["available"] != true ||
		second["air_date"] != nil || second["still_url"] != nil || second["available"] != false || third["available"] != true {
		t.Fatal("episodes come from TMDB, marked when a media server has them", season)
	}
	if w := apiRequest(a, "GET", "/api/discover/tv/1399/season/1", member, nil, nil); w.Code != 200 ||
		responseData(t, w)["season"].(map[string]any)["episodes"].([]any)[0].(map[string]any)["available"] != false {
		t.Fatal("without the TVDB ID the catalogue show isn't matched", w.Code)
	}
	for path, code := range map[string]int{"/api/discover/tv/1399/season/2": 404, "/api/discover/tv/1399/season/7": 503, "/api/discover/tv/1399/season/-1": 400,
		"/api/discover/tv/0/season/1": 400, "/api/discover/tv/1399/season/1?tvdb=x": 400} {
		if w := apiRequest(a, "GET", path, member, nil, nil); w.Code != code {
			t.Fatal(path, w.Code)
		}
	}
	if w := apiRequest(a, "GET", "/api/discover/tv/1399/season/1", "", nil, nil); w.Code != 401 {
		t.Fatal("episodes need a session", w.Code)
	}
}

func TestDiscoverCollections(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	catalogueTitle(t, s, "movie", 603, nil)
	member := discoverMember(t, s, owner)

	w := apiRequest(a, "GET", "/api/discover/collection/2344", member, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	c := responseData(t, w)["collection"].(map[string]any)
	parts := c["parts"].([]any)
	if c["name"] != "The Matrix Collection" || c["overview"] != "Neo's story." || c["poster_url"] == nil || c["backdrop_url"] == nil || len(parts) != 3 {
		t.Fatal(c)
	}
	first, second, last := parts[0].(map[string]any), parts[1].(map[string]any), parts[2].(map[string]any)
	if first["tmdb_id"] != float64(603) || second["tmdb_id"] != float64(604) || last["tmdb_id"] != float64(999) || len(first["availability"].([]any)) != 1 || first["media_type"] != "movie" {
		t.Fatal("movies run oldest first, unreleased last, with where each is", parts)
	}
	for path, code := range map[string]int{"/api/discover/collection/1": 404, "/api/discover/collection/0": 400, "/api/discover/collection/x": 400} {
		if w := apiRequest(a, "GET", path, member, nil, nil); w.Code != code {
			t.Fatal(path, w.Code)
		}
	}
	if w := apiRequest(a, "GET", "/api/discover/collection/2344", "", nil, nil); w.Code != 401 {
		t.Fatal("collections need a session", w.Code)
	}
	a.tmdb.builtIn = ""
	if w := apiRequest(a, "GET", "/api/discover/collection/2344", member, nil, nil); w.Code != 503 {
		t.Fatal("collections need TMDB", w.Code)
	}
}

func TestDiscoverKeywordsAndPeople(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	catalogueTitle(t, s, "movie", 603, nil)
	member := discoverMember(t, s, owner)

	w := apiRequest(a, "GET", "/api/discover/keyword/2?type=movie", member, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	tagged := responseData(t, w)
	results := tagged["results"].([]any)
	if fmt.Sprint(tagged["keyword"]) != "map[id:2 name:simulated reality]" || tagged["total_pages"] != float64(2) || len(results) != 1 ||
		results[0].(map[string]any)["media_type"] != "movie" || len(results[0].(map[string]any)["availability"].([]any)) != 1 {
		t.Fatal("a tag lists TMDB's titles with it, adult titles left out, with where each is", tagged)
	}
	for path, code := range map[string]int{"/api/discover/keyword/2": 400, "/api/discover/keyword/2?type=person": 400, "/api/discover/keyword/0?type=tv": 400,
		"/api/discover/keyword/2?type=movie&page=501": 400, "/api/discover/keyword/5?type=movie": 404} {
		if w := apiRequest(a, "GET", path, member, nil, nil); w.Code != code {
			t.Fatal(path, w.Code)
		}
	}

	w = apiRequest(a, "GET", "/api/discover/person/6384", member, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	person := responseData(t, w)["person"].(map[string]any)
	cast, crew := person["cast"].([]any), person["crew"].([]any)
	if person["name"] != "Keanu Reeves" || person["birthday"] != "1964-09-02" || person["deathday"] != nil || person["imdb_id"] != "nm0000206" ||
		fmt.Sprint(person["also_known_as"]) != "[Keanu]" || person["profile_url"] == nil || person["known_for_department"] != "Acting" {
		t.Fatal(person)
	}
	if len(cast) != 2 || cast[0].(map[string]any)["media_type"] != "tv" || cast[1].(map[string]any)["role"] != "Neo, Thomas Anderson" ||
		len(cast[1].(map[string]any)["availability"].([]any)) != 1 || len(crew) != 1 || crew[0].(map[string]any)["role"] != "Producer" {
		t.Fatal("each title once with every role, most voted first, adult titles left out", cast, crew)
	}
	// The page header fades through backdrops of the titles shown first, each once.
	if backdrops, _ := person["backdrops"].([]any); len(backdrops) != 2 || backdrops[0] == backdrops[1] {
		t.Fatal("backdrops of the best-known titles, each once, bad ones left out", person["backdrops"])
	}
	for path, code := range map[string]int{"/api/discover/person/7": 404, "/api/discover/person/8": 404, "/api/discover/person/x": 400} {
		if w := apiRequest(a, "GET", path, member, nil, nil); w.Code != code {
			t.Fatal(path, w.Code)
		}
	}
	if w := apiRequest(a, "GET", "/api/discover/person/6384", "", nil, nil); w.Code != 401 {
		t.Fatal("people need a session", w.Code)
	}
	a.tmdb.builtIn = ""
	for _, path := range []string{"/api/discover/person/6384", "/api/discover/keyword/2?type=movie&page=2"} {
		if w := apiRequest(a, "GET", path, member, nil, nil); w.Code != 503 {
			t.Fatal(path, "needs TMDB", w.Code)
		}
	}
}

func TestDiscoverFallsBackToRadarrAndSonarr(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	tmdb := newTMDBFixture(t, a)
	a.tmdb.builtIn = ""
	if w := apiRequest(a, "GET", "/api/discover/search?query=matrix", owner, nil, nil); w.Code != 503 {
		t.Fatal("no source", w.Code, w.Body.String())
	}

	radarr := newWantedFixture(t, "Radarr")
	radarr.lookup = []map[string]any{
		{"title": "The Matrix", "year": 1999, "tmdbId": 603, "images": []map[string]any{{"coverType": "poster", "remoteUrl": "https://image.tmdb.org/t/p/original/poster.jpg"}}},
		{"title": "No TMDB ID", "year": 2001, "tmdbId": 0},
	}
	sonarr := newWantedFixture(t, "Sonarr")
	sonarr.lookup = []map[string]any{{"title": "Thrones", "year": 2011, "tmdbId": 1399, "tvdbId": 121361,
		"images": []map[string]any{{"coverType": "poster", "remoteUrl": "https://artworks.thetvdb.com/banners/posters/81189-1.jpg"}, {"coverType": "fanart", "remoteUrl": "http://evil.example/x.jpg"}}}}
	addKeepSearchingApp(t, a, owner, radarr, "radarr")
	addKeepSearchingApp(t, a, owner, sonarr, "sonarr")
	catalogueTitle(t, s, "show", nil, 121361)

	data := search(t, a, owner, "matrix")
	results := data["results"].([]any)
	if data["source"] != "arr" || data["total_pages"] != float64(1) || len(results) != 2 {
		t.Fatal(data)
	}
	movie, show := results[0].(map[string]any), results[1].(map[string]any)
	if movie["tmdb_id"] != float64(603) || movie["media_type"] != "movie" || show["media_type"] != "tv" || show["tvdb_id"] != float64(121361) || len(show["availability"].([]any)) != 1 {
		t.Fatal(movie, show)
	}
	for _, title := range []map[string]any{movie, show} {
		if w := apiRequest(a, "GET", title["poster_url"].(string), "", nil, nil); w.Code != 200 {
			t.Fatal("poster from the fixed hosts", w.Code, title["poster_url"])
		}
	}
	if tmdb.hits("/tvdb/banners/posters/81189-1.jpg") != 1 || tmdb.hits("/img/w342/poster.jpg") != 1 {
		t.Fatal(tmdb.calls)
	}

	// One type asks only the apps that have it.
	for kind, want := range map[string]string{"movie": "The Matrix", "tv": "Thrones"} {
		w := apiRequest(a, "GET", "/api/discover/search?query=matrix&type="+kind, owner, nil, nil)
		if results := responseData(t, w)["results"].([]any); w.Code != 200 || len(results) != 1 || results[0].(map[string]any)["title"] != want {
			t.Fatal(kind, w.Code, w.Body.String())
		}
	}

	// A failing TMDB also falls back.
	a.tmdb.builtIn = "wrong-key"
	if search(t, a, owner, "thrones")["source"] != "arr" {
		t.Fatal("TMDB failure did not fall back")
	}
}

func TestDiscoverSearchForOneType(t *testing.T) {
	a, _ := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	tmdb := newTMDBFixture(t, a)
	for _, c := range []struct{ kind, query, title string }{{"movie", "The Matrix", "The Matrix"}, {"tv", "Thrones", "Thrones"}} {
		w := apiRequest(a, "GET", "/api/discover/search?type="+c.kind+"&query="+url.QueryEscape(c.query), owner, nil, nil)
		if w.Code != 200 {
			t.Fatal(c.kind, w.Code, w.Body.String())
		}
		results := responseData(t, w)["results"].([]any)
		if len(results) != 1 || results[0].(map[string]any)["media_type"] != c.kind || results[0].(map[string]any)["title"] != c.title {
			t.Fatal(c.kind, results)
		}
	}
	if n := tmdb.hits("/search/multi"); n != 0 {
		t.Fatal("one type is searched on its own", n)
	}
	for _, kind := range []string{"person", "album", "Movie"} {
		if w := apiRequest(a, "GET", "/api/discover/search?query=a&type="+kind, owner, nil, nil); w.Code != 400 || !strings.Contains(w.Body.String(), "INVALID_SEARCH") {
			t.Fatal(kind, w.Code, w.Body.String())
		}
	}
}

func TestDiscoverLimitsAndValidation(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	member := discoverMember(t, s, owner)
	for _, query := range []string{"", "   ", strings.Repeat("x", 201)} {
		if w := apiRequest(a, "GET", "/api/discover/search?query="+url.QueryEscape(query), member, nil, nil); w.Code != 400 {
			t.Fatal(query, w.Code)
		}
	}
	if w := apiRequest(a, "GET", "/api/discover/search?query=a&page=501", member, nil, nil); w.Code != 400 {
		t.Fatal("page", w.Code)
	}
	for range discoverAccountLimit - 4 {
		search(t, a, member, "matrix")
	}
	if w := apiRequest(a, "GET", "/api/discover/search?query=matrix", member, nil, nil); w.Code != 429 || w.Header().Get("Retry-After") == "" {
		t.Fatal("per-account limit", w.Code)
	}
	// Another account is not affected.
	search(t, a, owner, "matrix")
}

func TestDiscoverImageReferencesStayOnFixedHosts(t *testing.T) {
	for raw, want := range map[string]string{
		"https://image.tmdb.org/t/p/original/abc.jpg":                                                                              "tmdb/w342/abc.jpg",
		"https://artworks.thetvdb.com/banners/posters/81189-1.jpg":                                                                 "tvdb/banners/posters/81189-1.jpg",
		"http://image.tmdb.org/t/p/original/abc.jpg":                                                                               "",
		"https://image.tmdb.org.evil.example/t/p/original/abc.jpg":                                                                 "",
		"https://user@image.tmdb.org/t/p/original/abc.jpg":                                                                         "",
		"https://image.tmdb.org:8443/t/p/original/abc.jpg":                                                                         "",
		"https://artworks.thetvdb.com/banners/../secret.jpg":                                                                       "",
		"https://artworks.thetvdb.com/banners/x.svg":                                                                               "",
		"https://images.lidarr.audio/cache/https://coverartarchive.org/release/7f1bd2b4-6f4f-4c3c-9a0f-0123456789ab/123-1200.jpg":  "covers/release/7f1bd2b4-6f4f-4c3c-9a0f-0123456789ab/123.jpg",
		"https://images.lidarr.audio/cache/https://coverartarchive.org/release-group/7f1bd2b4-6f4f-4c3c-9a0f-0123456789ab/123.jpg": "covers/release-group/7f1bd2b4-6f4f-4c3c-9a0f-0123456789ab/123.jpg",
		"https://images.lidarr.audio/cache/https://example.com/release/7f1bd2b4-6f4f-4c3c-9a0f-0123456789ab/123-1200.jpg":          "",
		"https://images.lidarr.audio/cache/https://assets.fanart.tv/fanart/a-band-5018e7421b050.jpg":                               "artists/a-band-5018e7421b050.jpg",
		"https://images.lidarr.audio/cache/https://assets.fanart.tv/fanart/../secret.jpg":                                          "",
		"https://images.lidarr.audio/cache/http://127.0.0.1/x.jpg":                                                                 "",
	} {
		if got := remoteImage(raw, "w342"); got != want {
			t.Fatal(raw, got)
		}
	}
	if url := newTMDBClient("").imageURL("covers/release/7f1bd2b4-6f4f-4c3c-9a0f-0123456789ab/123.jpg"); url != "https://images.lidarr.audio/cache/https://coverartarchive.org/release/7f1bd2b4-6f4f-4c3c-9a0f-0123456789ab/123-500.jpg" {
		t.Fatal(url)
	}
	if tmdbImage("/../x.jpg", "w342") != "" || validImageRef("covers/release/../123.jpg") || !validImageRef("covers/release/7f1bd2b4-6f4f-4c3c-9a0f-0123456789ab/123.jpg") || validImageRef("tmdb/original/abc.jpg") || validImageRef("tvdb/a/../b.jpg") {
		t.Fatal("unsafe reference accepted")
	}
}

func TestDiscoverListsComeFromTMDB(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	tmdb := newTMDBFixture(t, a)
	member := discoverMember(t, s, owner)
	catalogueTitle(t, s, "movie", 603, nil)

	w := apiRequest(a, "GET", "/api/discover/lists/trending", member, nil, nil)
	results := responseData(t, w)["results"].([]any)
	if w.Code != 200 || len(results) != 2 || len(results[0].(map[string]any)["availability"].([]any)) != 1 {
		t.Fatal(w.Code, results)
	}
	shows := responseData(t, apiRequest(a, "GET", "/api/discover/lists/popular-tv", member, nil, nil))["results"].([]any)
	if len(shows) != 1 || shows[0].(map[string]any)["media_type"] != "tv" || shows[0].(map[string]any)["year"] != float64(2011) {
		t.Fatal("a one-kind list fills in the kind", shows)
	}
	apiRequest(a, "GET", "/api/discover/lists/trending", member, nil, nil)
	if tmdb.hits("/trending/all/week") != 1 {
		t.Fatal("lists are cached")
	}
	if w := apiRequest(a, "GET", "/api/discover/lists/everything", member, nil, nil); w.Code != 404 {
		t.Fatal("unknown list", w.Code)
	}
	a.tmdb.builtIn = ""
	if w := apiRequest(a, "GET", "/api/discover/lists/upcoming", member, nil, nil); w.Code != 503 {
		t.Fatal("lists without TMDB", w.Code)
	}
}

func crewNames(crew []any) []string {
	names := []string{}
	for _, c := range crew {
		names = append(names, c.(map[string]any)["job"].(string)+":"+c.(map[string]any)["name"].(string))
	}
	return names
}
