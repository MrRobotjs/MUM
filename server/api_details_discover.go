package main

const (
	apiExampleAvailability = `[{"server": "Home", "service_type": "plex", "color": "#e5a00d", "library": "Movies", "link": null, "is_4k": false}]`
	apiExampleTitle        = `"media_type": "movie", "tmdb_id": 603, "tvdb_id": null, "title": "The Matrix", "year": 1999, "overview": "A hacker learns what the world really is.",
 "poster_url": null, "availability": ` + apiExampleAvailability + `, "request": null, "request_4k": null, "available_4k": false, "blocked": false`
	apiExampleTitles     = `{"source": "tmdb", "page": 1, "total_pages": 12, "results": [{` + apiExampleTitle + `}]}`
	apiExampleAlbumEntry = `"id": "` + apiExampleAlbum + `", "title": "Example Album", "artist": "Example Artist", "type": "Album", "year": 2016, "cover_url": null,
 "availability": [], "request": {"status": "pending", "download_stage": null, "seasons": [], "season_states": [], "mine": true, "following": false}, "blocked": false`
	apiExampleTitlePage = `{"title": {` + apiExampleTitle + `, "backdrop_url": null, "runtime": 136, "rating": 8.2, "status": "Released", "genres": ["Action"],
 "cast": [{"id": 6384, "name": "Keanu Reeves", "character": "Neo", "profile_url": null}], "trailer_url": null, "imdb_id": "tt0133093", "seasons": [],
 "tagline": "", "release_date": "1999-03-31", "crew": [], "studios": ["Warner Bros. Pictures"], "budget": 63000000, "revenue": null, "recommendations": [],
 "blocked_reason": null, "keywords": [], "original_language": "en", "countries": ["United States of America"], "collection": null, "streaming": []}, "source": "tmdb"}`
	apiExampleShowPage = `{"title": {"media_type": "tv", "tmdb_id": 1396, "tvdb_id": 81189, "title": "Breaking Bad", "year": 2008, "overview": "A teacher turns to crime.",
 "poster_url": null, "availability": [], "request": {"status": "pending", "download_stage": null, "seasons": [2],
 "season_states": [{"season_number": 2, "status": "pending", "download_stage": null}], "mine": true, "following": false}, "request_4k": null, "available_4k": false,
 "blocked": false, "backdrop_url": null, "runtime": 47, "rating": 8.9, "status": "Ended", "genres": ["Drama"], "cast": [], "trailer_url": null, "imdb_id": "tt0903747",
 "seasons": [{"season_number": 1, "name": "Season 1", "episode_count": 7, "air_date": "2008-01-20", "available": true, "available_4k": false}],
 "tagline": "", "release_date": "2008-01-20", "crew": [], "studios": ["AMC"], "budget": null, "revenue": null, "recommendations": [], "blocked_reason": null,
 "keywords": [], "original_language": "en", "countries": ["United States of America"], "collection": null, "streaming": []}, "source": "tmdb"}`
)

// Fields and errors that several Discover endpoints share.
var (
	apiPage       = apiField{Name: "page", Type: "integer", About: "The page, 1 to 500. Leaving it out gives the first."}
	apiTMDBPath   = apiField{Name: "tmdb", Type: "integer", Required: true, About: "The title's TMDB ID."}
	apiAlbumPath  = apiField{Name: "album", Type: "string", Required: true, About: "The album's MusicBrainz release group ID."}
	apiNoAlbum    = apiError{404, "ALBUM_NOT_FOUND", "There is no such album."}
	apiTVDBQuery  = apiField{Name: "tvdb", Type: "integer", About: "The show's TVDB ID, for when TMDB can't be reached or a media server only knows that ID."}
	apiKindPath   = apiField{Name: "kind", Type: "string", Required: true, About: "`movie` for movies or `tv` for shows.", Values: []string{"movie", "tv"}}
	apiRegion     = apiField{Name: "region", Type: "string", About: "A country code in capitals, such as `GB`. Leaving it out means `US`."}
	apiFindQuery  = []apiField{{Name: "query", Type: "string", Required: true, About: "What to look for, up to 100 characters."}}
	apiAnime      = apiField{Name: "anime", Type: "string", About: "`only` for just anime, or `hide` to leave it out. Anime is animation made in Japanese. It counts on top of `genres`, whatever `genre_match` is.", Values: []string{"only", "hide"}}
	apiGenreMatch = apiField{Name: "genre_match", Type: "string", About: "`all` when a title must have every genre in `genres`, or `any` when one is enough. Leaving it out means `all`.", Values: []string{"all", "any"}}
	apiBadKind    = apiError{404, "NOT_FOUND", "`kind` is something other than `movie` or `tv`."}
	apiBadBrowse  = apiError{400, "INVALID_BROWSE", "The sort, page or one of the filters isn't valid."}
	apiBadTitle   = apiError{400, "INVALID_TITLE", "The TMDB or TVDB ID isn't valid."}
	apiBadRegion  = apiError{400, "INVALID_REGION", "The region isn't a two-letter country code in capitals."}
	apiBadFind    = apiError{400, "INVALID_QUERY", "The search is empty or longer than 100 characters."}
	apiNeedsTMDB  = apiError{503, "TMDB_UNAVAILABLE", "TMDB isn't set up or can't be reached."}
	apiNeedsMusic = apiError{503, "MUSIC_UNAVAILABLE", "The music catalogue can't be reached."}
)

var apiDiscoverDetails = map[string]apiDetail{
	"GET /api/discover/search": {
		Query: []apiField{{Name: "query", Type: "string", Required: true, About: "What to look for, up to 200 characters. The number of a title finds only that one: an IMDb number such as `tt0133093`, `tmdb:603`, `tvdb:121361`, or the address of its page at IMDb or TMDB."},
			{Name: "type", Type: "string", About: "`movie` for only movies or `tv` for only shows. Leaving it out searches both. The filters below need it.", Values: []string{"movie", "tv"}}, apiAbout(apiPage, "The page, 1 to 500. Leaving it out gives the first. A search with filters can read up to five pages at once, so ask for the one after the answer's `page` next."),
			{Name: "genres", Type: "string", About: "Genre IDs from **List genres**, separated by commas, up to 20."},
			apiGenreMatch,
			{Name: "exclude_genres", Type: "string", About: "Genre IDs to leave out, separated by commas, up to 20."},
			apiAnime,
			{Name: "from", Type: "string", About: "Released, or first shown, on or after this date, such as `2020-01-31`."},
			{Name: "to", Type: "string", About: "Released, or first shown, on or before this date."},
			{Name: "language", Type: "string", About: "Original languages, such as `en,ja`, up to 20. Any of them matches."},
			{Name: "score_min", Type: "number", About: "The lowest TMDB score, 0 to 10 with at most one decimal."},
			{Name: "score_max", Type: "number", About: "The highest TMDB score, 0 to 10 with at most one decimal."},
			{Name: "votes_min", Type: "integer", About: "The fewest TMDB votes, up to 1,000,000."},
			{Name: "votes_max", Type: "integer", About: "The most TMDB votes, up to 1,000,000."}},
		Answer: apiExampleTitles,
		Errors: []apiError{{400, "INVALID_SEARCH", "The search is empty or too long, the type, page or a filter isn't valid, or there are filters without a type."}, apiDiscoverOff, apiTooMany,
			{503, "SEARCH_UNAVAILABLE", "Neither TMDB nor an Arr app that takes requests can be reached. With filters, only TMDB counts."}},
	},
	"GET /api/discover/lists/{list}": {
		Path:   []apiField{{Name: "list", Type: "string", Required: true, About: "The row.", Values: []string{"trending", "popular-movies", "popular-tv", "upcoming"}}},
		Query:  []apiField{apiPage},
		Answer: apiExampleTitles,
		Errors: []apiError{{400, "INVALID_LIST_PAGE", "The page isn't valid."}, apiDiscoverOff, {404, "LIST_NOT_FOUND", "There is no such row."}, apiTooMany, apiNeedsTMDB},
	},
	"GET /api/discover/browse/{kind}": {
		Path: []apiField{apiKindPath},
		Query: []apiField{
			{Name: "sort", Type: "string", About: "The order. Leaving it out means `popularity-desc`.", Values: []string{"popularity-desc", "popularity-asc", "release-desc", "release-asc", "rating-desc", "rating-asc", "title-asc", "title-desc"}},
			apiPage,
			{Name: "from", Type: "string", About: "Released, or first shown, on or after this date, such as `2020-01-31`."},
			{Name: "to", Type: "string", About: "Released, or first shown, on or before this date."},
			{Name: "genres", Type: "string", About: "Genre IDs from **List genres**, separated by commas, up to 20."},
			apiGenreMatch,
			{Name: "exclude_genres", Type: "string", About: "Genre IDs to leave out, separated by commas, up to 20. A title with any of them isn't found."},
			apiAnime,
			{Name: "keywords", Type: "string", About: "Keyword IDs from **Find keywords**, separated by commas, up to 20. A title must have all of them."},
			{Name: "exclude_keywords", Type: "string", About: "Keyword IDs to leave out, separated by commas, up to 20."},
			{Name: "studio", Type: "integer", About: "A studio's ID from **Find studios**. Movies only."},
			{Name: "status", Type: "string", About: "Shows only. One or more of these, separated by commas: `0` returning, `1` planned, `2` in production, `3` ended, `4` cancelled, `5` pilot."},
			{Name: "language", Type: "string", About: "Original languages, such as `en,ja`, up to 20. Any of them matches."},
			{Name: "rating", Type: "string", About: "Age ratings from **List age ratings**, separated by commas, up to 30. Any of them matches."},
			apiAbout(apiRegion, "The country the age ratings are from, such as `GB`. Leaving it out means `US`."),
			{Name: "runtime_min", Type: "integer", About: "The shortest running time in minutes, up to 400."},
			{Name: "runtime_max", Type: "integer", About: "The longest running time in minutes, up to 400."},
			{Name: "score_min", Type: "number", About: "The lowest TMDB score, 0 to 10 with at most one decimal."},
			{Name: "score_max", Type: "number", About: "The highest TMDB score, 0 to 10 with at most one decimal."},
			{Name: "votes_min", Type: "integer", About: "The fewest TMDB votes, up to 1,000,000."},
			{Name: "votes_max", Type: "integer", About: "The most TMDB votes, up to 1,000,000."},
			{Name: "providers", Type: "string", About: "Streaming service IDs from **List streaming services**, separated by commas, up to 20. Any of them matches."},
			{Name: "watch_region", Type: "string", About: "The country the streaming services are for. Leaving it out means the same as `region`."},
		},
		Answer: apiExampleTitles,
		Errors: []apiError{apiBadBrowse, apiDiscoverOff, apiBadKind, apiTooMany, apiNeedsTMDB},
	},
	"GET /api/discover/movie/{tmdb}": {
		Path:   []apiField{apiTMDBPath},
		Query:  []apiField{apiAbout(apiRegion, "The country to list streaming services for, such as `GB`. Leaving it out means `US`.")},
		Answer: apiExampleTitlePage,
		Errors: []apiError{apiBadTitle, apiBadRegion, apiDiscoverOff, apiNoTitle, apiTooMany, apiNoTMDB},
	},
	"GET /api/discover/tv/{tmdb}": {
		Path:   []apiField{apiTMDBPath},
		Query:  []apiField{apiTVDBQuery, apiAbout(apiRegion, "The country to list streaming services for, such as `GB`. Leaving it out means `US`.")},
		Answer: apiExampleShowPage,
		Errors: []apiError{apiBadTitle, apiBadRegion, apiDiscoverOff, apiNoTitle, apiTooMany, apiNoTMDB},
	},
	"GET /api/discover/tv/{tmdb}/season/{season}": {
		Path:  []apiField{apiTMDBPath, {Name: "season", Type: "integer", Required: true, About: "The season's number; `0` is the specials."}},
		Query: []apiField{apiTVDBQuery},
		Answer: `{"season": {"season_number": 1, "name": "Season 1", "overview": "", "air_date": "2008-01-20", "episodes": [
 {"episode_number": 1, "name": "Pilot", "overview": "", "air_date": "2008-01-20", "runtime": 59, "still_url": null, "available": true}]}}`,
		Errors: []apiError{apiBadTitle, {400, "INVALID_SEASON", "The season's number isn't valid."}, apiDiscoverOff,
			{404, "SEASON_NOT_FOUND", "There is no such season."}, apiTooMany, apiNeedsTMDB},
	},
	"GET /api/discover/person/{person}": {
		Path: []apiField{{Name: "person", Type: "integer", Required: true, About: "The person's TMDB ID, the `id` in a title's cast or crew."}},
		Answer: `{"person": {"id": 6384, "name": "Keanu Reeves", "biography": "", "birthday": "1964-09-02", "deathday": null, "place_of_birth": "Beirut, Lebanon",
 "known_for_department": "Acting", "also_known_as": [], "profile_url": null, "imdb_id": "nm0000206", "cast": [{` + apiExampleTitle + `, "role": "Neo"}], "crew": [], "backdrops": []}}`,
		Errors: []apiError{{400, "INVALID_PERSON", "The ID isn't valid."}, apiDiscoverOff, {404, "PERSON_NOT_FOUND", "There is no such person."}, apiTooMany, apiNeedsTMDB},
	},
	"GET /api/discover/collection/{collection}": {
		Path: []apiField{{Name: "collection", Type: "integer", Required: true, About: "The collection's TMDB ID, the `id` in a movie's `collection`."}},
		Answer: `{"collection": {"id": 2344, "name": "The Matrix Collection", "overview": "", "poster_url": null, "backdrop_url": null,
 "parts": [{` + apiExampleTitle + `}]}}`,
		Errors: []apiError{{400, "INVALID_COLLECTION", "The ID isn't valid."}, apiDiscoverOff, {404, "COLLECTION_NOT_FOUND", "There is no such collection."}, apiTooMany, apiNeedsTMDB},
	},
	"GET /api/discover/keyword/{keyword}": {
		Path: []apiField{{Name: "keyword", Type: "integer", Required: true, About: "The keyword's TMDB ID, from a title's `keywords` or **Find keywords**."}},
		Query: []apiField{
			{Name: "type", Type: "string", Required: true, About: "`movie` for movies or `tv` for shows.", Values: []string{"movie", "tv"}}, apiPage},
		Answer: `{"keyword": {"id": 83, "name": "saving the world"}, "page": 1, "total_pages": 4, "results": [{` + apiExampleTitle + `}]}`,
		Errors: []apiError{{400, "INVALID_KEYWORD", "The ID, `type` or page isn't valid."}, apiDiscoverOff, {404, "KEYWORD_NOT_FOUND", "There is no such keyword."}, apiTooMany, apiNeedsTMDB},
	},
	"GET /api/discover/music": {
		Query: []apiField{
			{Name: "sort", Type: "string", About: "The most played albums of a week, month, year or all time, or albums by release date. Leaving it out means `popular-week`. A search ignores it.",
				Values: []string{"popular-week", "popular-month", "popular-year", "popular-all", "release-desc", "release-asc"}},
			{Name: "query", Type: "string", About: "Searches for albums instead, up to 200 characters. The MusicBrainz ID of an album or one of its editions, or the address of its page there or at ListenBrainz, finds only that album."},
			{Name: "types", Type: "string", About: "Only albums of these types, separated by commas: `album`, `ep` or both."},
			{Name: "genres", Type: "string", About: "Only albums with one of these genres, up to 10 separated by commas, such as `hip hop,soul`. A genre includes its kinds: `rock` also finds `indie rock`. An album nobody gave a genre isn't found, which is true of most new ones."},
			{Name: "exclude_genres", Type: "string", About: "Leaves out albums with any of these genres or a kind of them, up to 10 separated by commas. An album nobody gave a genre stays."},
			{Name: "years", Type: "string", About: "Only albums released in these years, such as `1990-1999`. Leave out one end for no limit on that side: `2020-` or `-1979`."}, apiPage,
		},
		Answer: `{"page": 1, "total_pages": 20, "results": [{` + apiExampleAlbumEntry + `}]}`,
		Errors: []apiError{apiBadBrowse, apiDiscoverOff, apiTooMany, apiNeedsMusic,
			{503, "MUSIC_BUSY", "MusicBrainz is too busy to search, which is common and passes quickly, or a rare genre takes long to find. Send the same request again after the seconds in `Retry-After`; it often takes a few tries."}},
	},
	"GET /api/discover/music/{album}": {
		Path: []apiField{apiAlbumPath},
		Answer: `{"album": {` + apiExampleAlbumEntry + `, "kinds": [], "release_date": "2016-08-20", "genres": ["r&b"], "label": "Example Records",
 "tracks": [{"disc": 1, "position": 1, "title": "Opening", "duration_ms": 314000, "artist": ""}], "blocked_reason": null}}`,
		Errors: []apiError{apiDiscoverOff, apiNoAlbum, apiTooMany, apiNeedsMusic},
	},
	"GET /api/discover/music/genres": {
		Answer: `{"genres": ["hip hop", "rock", "trip hop"]}`,
		Errors: []apiError{apiDiscoverOff, apiTooMany, apiNeedsMusic},
	},
	"GET /api/discover/music/genres/pictures": {
		Query:  []apiField{{Name: "genres", Type: "string", Required: true, About: "The genres to find a cover for, up to 20 separated by commas, such as `hip hop,soul`."}},
		Answer: `{"pictures": [{"genre": "hip hop", "image_url": "/api/discover/images?…"}, {"genre": "soul", "image_url": null}]}`,
		Errors: []apiError{{400, "INVALID_GENRES", "`genres` is missing, or a name in it isn't valid."}, apiDiscoverOff, apiTooMany, apiNeedsMusic,
			{503, "MUSIC_BUSY", "Reading the chart takes longer than usual. Send the same request again after the seconds in `Retry-After`."}},
	},
	"GET /api/discover/music/genres/{genre}/rows": {
		Path: []apiField{{Name: "genre", Type: "string", Required: true, About: "A genre's name, such as `rock` or `r%26b`. It includes its kinds: `rock` also finds `indie rock`."}},
		Answer: `{"genre": "rock", "rows": [{"id": "popular-week", "title": "Popular this week", "browse": {"genres": "rock"}, "results": [{` + apiExampleAlbumEntry + `}]},
 {"id": "1990s", "title": "90s rock", "browse": {"genres": "rock", "sort": "popular-all", "years": "1990-1999"}, "results": [{` + apiExampleAlbumEntry + `}]}], "complete": true}`,
		Errors: []apiError{apiDiscoverOff, {404, "GENRE_NOT_FOUND", "The name isn't valid. A genre without albums isn't an error: it has no rows."}, apiTooMany, apiNeedsMusic},
	},
	"GET /api/discover/music/{album}/artists": {
		Path: []apiField{apiAlbumPath},
		Answer: `{"artists": [{"id": "8f6bd1e4-fbe1-4f50-aa9b-94c450ec0f11", "name": "A Band", "member": false, "type": "Group", "instruments": [], "former": false, "photo_url": "/api/discover/images?…"},
 {"id": "5adcb9d9-5ea2-428d-af46-ef626966e106", "name": "A Singer", "member": true, "type": "Person", "instruments": ["lead vocals"], "former": false, "photo_url": null}], "complete": true}`,
		Errors: []apiError{apiDiscoverOff, apiNoAlbum, apiTooMany, apiNeedsMusic},
	},
	"GET /api/discover/music/{album}/more": {
		Path:   []apiField{apiAlbumPath},
		Answer: `{"artist": "A Band", "results": [{` + apiExampleAlbumEntry + `}]}`,
		Errors: []apiError{apiDiscoverOff, apiNoAlbum, apiTooMany, apiNeedsMusic},
	},
	"GET /api/discover/genres/{kind}": {
		Path: []apiField{apiKindPath}, Answer: `{"genres": [{"id": 28, "name": "Action"}]}`,
		Errors: []apiError{apiDiscoverOff, apiBadKind, apiTooMany, apiNeedsTMDB},
	},
	"GET /api/discover/genres/{kind}/pictures": {
		Path: []apiField{apiKindPath}, Answer: `{"pictures": [{"id": 28, "image_url": "/api/discover/images?…"}]}`,
		Errors: []apiError{apiDiscoverOff, apiBadKind, apiTooMany, apiNeedsTMDB},
	},
	"GET /api/discover/genres/{kind}/{genre}": {
		Path:   []apiField{apiKindPath, {Name: "genre", Type: "integer", Required: true, About: "A genre's ID from **List genres**, or `210024` for anime."}},
		Answer: `{"genre": {"id": 35, "name": "Comedy"}, "rows": [{"id": "trending", "title": "Trending", "browse": null, "results": [{` + apiExampleTitle + `}]}, {"id": "dark-comedies", "title": "Dark comedies", "browse": {"genres": "35", "keywords": "10123", "votes_min": "200"}, "results": [{` + apiExampleTitle + `}]}]}`,
		Errors: []apiError{apiDiscoverOff, apiBadKind, {404, "GENRE_NOT_FOUND", "TMDB has no such genre for this kind."}, apiTooMany, apiNeedsTMDB},
	},
	"GET /api/discover/certifications/{kind}": {
		Path: []apiField{apiKindPath}, Query: []apiField{apiRegion}, Answer: `{"certifications": [{"code": "PG-13", "order": 3}]}`,
		Errors: []apiError{apiBadRegion, apiDiscoverOff, apiBadKind, apiTooMany, apiNeedsTMDB},
	},
	"GET /api/discover/providers/{kind}": {
		Path: []apiField{apiKindPath}, Query: []apiField{apiRegion}, Answer: `{"providers": [{"id": 8, "name": "Netflix", "logo_url": null}]}`,
		Errors: []apiError{apiBadRegion, apiDiscoverOff, apiBadKind, apiTooMany, apiNeedsTMDB},
	},
	"GET /api/discover/regions": {
		Answer: `{"regions": [{"code": "GB", "name": "United Kingdom"}]}`, Errors: []apiError{apiDiscoverOff, apiTooMany, apiNeedsTMDB},
	},
	"GET /api/discover/languages": {
		Answer: `{"languages": [{"code": "en", "name": "English"}]}`, Errors: []apiError{apiDiscoverOff, apiTooMany, apiNeedsTMDB},
	},
	"GET /api/discover/companies": {
		Query: apiFindQuery, Answer: `{"companies": [{"id": 174, "name": "Warner Bros. Pictures"}]}`,
		Errors: []apiError{apiBadFind, apiDiscoverOff, apiTooMany, apiNeedsTMDB},
	},
	"GET /api/discover/keywords": {
		Query: apiFindQuery, Answer: `{"keywords": [{"id": 83, "name": "saving the world"}]}`,
		Errors: []apiError{apiBadFind, apiDiscoverOff, apiTooMany, apiNeedsTMDB},
	},
	"GET /api/discover/images": {
		// The link is made by MUM, so its parts aren't for anyone to fill in.
		Query:   []apiField{apiLinkPart("p"), apiLinkPart("s"), apiLinkPart("e"), apiLinkPart("g")},
		Picture: true,
		Errors: []apiError{{403, "IMAGE_LINK_INVALID", "The link is wrong or has run out. Read the title again for a new one."},
			{502, "IMAGE_UNAVAILABLE", "The picture couldn't be loaded."}, {503, "IMAGE_PROXY_BUSY", "Too many pictures are being loaded. Try again in a second."}},
	},
}

func apiLinkPart(name string) apiField {
	return apiField{Name: name, Type: "string", Required: true, About: "Part of the link. Use a `poster_url`, `cover_url` or other picture link whole, as it was given."}
}
