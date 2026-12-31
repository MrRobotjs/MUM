package main

import "maps"

const (
	apiExampleShelf = `"id": 2, "name": "Movies", "library_type": "movie", "server_id": 1, "server": {"id": 1, "server_nickname": "Home", "server_name": "HOMESERVER", "service_type": "plex"}`
	apiExampleFile  = `{"container": "MKV", "bitrate_kbps": 9000, "video_codec": "HEVC", "video_resolution": "1080p", "video_frame_rate": "24p", "audio_codec": "EAC3", "audio_channels": 6, "size_bytes": 8000000000}`
	apiExampleItem  = `"id": 310, "external_id": "4412", "title": "A Movie", "sort_title": "Movie", "item_type": "movie", "year": 2026, "rating": 7.8, "duration": 7200000,
 "thumb": "/api/media/images/310?…", "added_at": "2026-12-20T10:00:00Z", "last_synced": "2026-12-23T04:00:00Z", "stream_count": 12`
	apiExampleItemPlays = `"plays": {"plays": 14, "recorded_plays": 12, "imported_plays": 2, "watch_seconds": 86400, "viewers": 5, "last_played_at": "2026-12-22T21:10:00Z", "last_played_title": "A Movie", "last_viewer": "Alex"}`
	apiExampleItemIDs   = `"external_ids": {"tmdb": 603, "tvdb": null, "imdb": "tt0133093"}`
	apiExamplePages     = `"pagination": {"page": 1, "page_size": 24, "total_items": 42, "total_pages": 2}`
	apiExampleLibrary   = `{"id": 2, "internal_id": "d2a9f6c1-3b47-4e58-8c0d-7f1e5a9b3c24", "server_id": 1, "external_id": "7", "name": "Movies", "library_type": "movie", "item_count": 812, "last_scanned": "2026-12-23T04:00:00Z",
 "server": {"id": 1, "server_nickname": "Home", "service_type": "plex"}, "catalogue": {"supported": true, "collections_supported": true, "episodes_supported": true, "tracks_supported": true, "books_supported": false,
 "revision": 9, "synced_at": "2026-12-23T04:00:00Z", "item_count": 812}}`
	apiExamplePlay = `[{"id": 9051, "media_title": "The Pilot", "media_type": "episode", "grandparent_title": "A Show", "parent_title": null, "user_display_name": "Alex", "user_uuid": "` + apiExamplePerson + `", "user_avatar_url": null,
 "started_at": "2026-12-22T21:10:00Z", "duration_seconds": 2400, "platform": "Chrome", "player": "Living room", "product": "Plex Web", "thumb_path": "/api/media/images/310?…"}]`
	apiExamplePlayMeta = `{"days": 30, "since": "2026-11-24T00:00:00Z", ` + apiExamplePages + `}`
)

// Fields and errors that several endpoints about libraries share.
var (
	apiLibraryPath = []apiField{{Name: "library", Type: "integer", Required: true, About: "The library's `id`."}}
	apiItemPath    = []apiField{apiLibraryPath[0], {Name: "item", Type: "integer", Required: true, About: "The item's `id`."}}
	apiEpisodePath = []apiField{apiLibraryPath[0], {Name: "item", Type: "integer", Required: true, About: "The show's `id`."}, {Name: "episode", Type: "integer", Required: true, About: "The episode's `id`."}}

	apiListPage     = apiField{Name: "page", Type: "integer", About: "The page, from 1."}
	apiSearchTitle  = apiField{Name: "search", Type: "string", About: "Part of the title, up to 200 characters."}
	apiDays         = apiField{Name: "days", Type: "integer", About: "How many days back, 1 to 365. 30 is the default."}
	apiZone         = apiField{Name: "tz", Type: "string", About: "The time zone days are counted in, such as `Europe/Paris`. `UTC` is the default."}
	apiCatalogueRev = apiField{Name: "expected_catalogue_revision", Type: "integer", About: "The library's `catalogue.revision` you read. The body can be left out altogether; if it is sent, this is required and the call is refused when the library changed since."}
	apiChildrenRev  = apiField{Name: "expected_episode_revision", Type: "integer", About: "The `episode_revision` you read. The body can be left out altogether; if it is sent, this is required and the call is refused when the list changed since."}

	apiNoLibrary   = apiError{404, "NOT_FOUND", "There is no such library, or its server no longer has it."}
	apiNoItem      = apiError{404, "NOT_FOUND", "There is no such library or item."}
	apiPageErrors  = []apiError{{400, "INVALID_PAGE", "The page or the page size is out of range."}, {400, "SORT_UNAVAILABLE", "There is no such order."}, {400, "INVALID_SEARCH", "The search is too long."}}
	apiPlaysErrors = []apiError{{400, "INVALID_DAYS", "`days` is out of range."}, {400, "INVALID_TIMEZONE", "There is no such time zone."}}
	apiReadBusy    = apiError{409, "CATALOGUE_SYNC_BUSY", "This library, or two others, are being read. Try again when they finish."}
	apiStaleShelf  = apiError{409, "CONFLICT", "The server or its media service is turned off, or the library changed since it was read."}
)

func apiPlaysOf(path []apiField, missing apiError) apiDetail {
	return apiDetail{Path: path, Query: []apiField{apiDays, apiZone, apiListPage, {Name: "page_size", Type: "integer", About: "How many a page, 1 to 100. 20 is the default."}},
		Answer: apiExamplePlay, Meta: apiExamplePlayMeta, Errors: append([]apiError{apiPageErrors[0], missing}, apiPlaysErrors...)}
}

// apiChildDetails describes one list of what is inside an item: a show's
// episodes, an album's tracks or a series' books.
func apiChildDetails(c childCatalogue, kind, title, wrong string) map[string]apiDetail {
	base := "/api/libraries/{library}/media/{item}/" + c.Noun
	refused := []apiError{apiNoItem, {409, "CATALOGUE_UNSUPPORTED", "This kind of server doesn't let MUM read them."}, {409, c.Code, wrong}}
	return map[string]apiDetail{
		"GET " + base: {
			Path: apiItemPath,
			Query: []apiField{apiListPage, {Name: "page_size", Type: "integer", About: "How many a page, 1 to 100. 24 is the default."}, apiSearchTitle,
				{Name: "sort_by", Type: "string", About: "The order. `season_episode_asc`, which is by number, is the default.", Values: []string{"season_episode_asc", "season_episode_desc", "title_asc", "year_desc", "added_at_desc", "total_streams_desc", "total_streams_asc"}}},
			Answer: `{"` + c.Noun + `": [{"id": 4412, "title": "` + title + `", "item_type": "` + kind + `", "season_number": 1, "episode_number": 1, "year": 2026, "rating": 8.1, "duration": 2700000, "added_at": "2026-12-20T10:00:00Z", "stream_count": 3,
 "thumb": "/api/media/images/4412?…"}], "episode_revision": 4, "episodes_synced_at": "2026-12-23T04:00:00Z"}`,
			Meta: `{` + apiExamplePages + `}`, Errors: append(append([]apiError{}, apiPageErrors...), apiNoItem, apiError{409, c.Code, wrong}),
		},
		"POST " + base + "/sync": {
			Path: apiItemPath, Body: []apiField{apiChildrenRev}, Example: `{"expected_episode_revision": 4}`,
			Answer: `{"success": true, "library_id": 2, "item_id": 310, "source_revision": 4, "revision": 5, "synced_at": "2026-12-23T18:30:00Z", "message": "2 added, 0 updated, 0 removed", "result": {"added": 2, "updated": 0, "removed": 0, "total": 12}}`,
			Errors: append(append([]apiError{apiBadBody, {400, "INVALID_REVISION", "A body was sent without a valid revision."}}, refused...), apiReadBusy, apiStaleShelf, apiNotJSON,
				apiError{502, "EPISODE_SYNC_FAILED", "The server couldn't be read. What MUM had saved is kept."}),
		},
		"POST " + base + "/purge": {
			Path: apiItemPath, Body: []apiField{apiChildrenRev}, Example: `{"expected_episode_revision": 4}`,
			Answer: `{"success": true, "library_id": 2, "item_id": 310, "deleted_count": 12, "revision": 5}`,
			Errors: append(append([]apiError{apiBadBody, {400, "INVALID_REVISION", "A body was sent without a valid revision."}}, refused...), apiReadBusy, apiError{409, "CONFLICT", "The list changed since it was read. Read it again."}, apiNotJSON),
		},
	}
}

var apiLibraryDetails = func() map[string]apiDetail {
	all := map[string]apiDetail{
		"GET /api/libraries": {
			Query:  []apiField{{Name: "server_id", Type: "integer", About: "Only this server's libraries."}, {Name: "library_type", Type: "string", About: "Only libraries of this type, such as `movie` or `show`."}, {Name: "search", Type: "string", About: "Part of the library's name."}},
			Answer: `[` + apiExampleLibrary + `]`, Errors: []apiError{{400, "INVALID_ID", "The server's ID isn't valid."}},
		},
		"GET /api/libraries/{library}": {Path: apiLibraryPath, Answer: apiExampleLibrary, Errors: []apiError{apiNoLibrary}},
		"GET /api/libraries/{library}/media": {
			Path: apiLibraryPath,
			Query: []apiField{apiListPage, {Name: "page_size", Type: "integer", About: "How many a page, 1 to 100. 24 is the default."}, apiSearchTitle,
				{Name: "sort_by", Type: "string", About: "The order. `title_asc` is the default.", Values: []string{"title_asc", "year_desc", "added_desc", "total_streams_desc"}}},
			Answer: `[{` + apiExampleItem + `}]`, Meta: `{"catalogue_revision": 9, "catalogue_supported": true, ` + apiExamplePages + `}`,
			Errors: append(append([]apiError{}, apiPageErrors...), apiError{400, "INVALID_PAGE_SIZE", "The page size is out of range."}, apiNoLibrary),
		},
		"GET /api/libraries/{library}/media-info": {
			Path: apiLibraryPath,
			Query: []apiField{apiListPage, {Name: "page_size", Type: "integer", About: "How many a page, 1 to 100. 25 is the default."}, {Name: "search", Type: "string", About: "Part of a title, the show's or album's title, the container, a codec, the resolution or the frame rate."},
				{Name: "sort", Type: "string", About: "The column to sort by. `title` is the default.", Values: []string{"title", "added", "container", "bitrate", "video_codec", "video_resolution", "video_frame_rate", "audio_codec", "audio_channels", "size", "last_played", "plays"}},
				{Name: "order", Type: "string", About: "`asc` is the default. Items without a value always come last.", Values: []string{"asc", "desc"}}},
			Answer: `{"items": [{"id": 4412, "item_type": "episode", "title": "The Pilot", "parent_id": 310, "parent_title": "A Show", "season_number": 1, "episode_number": 1, "year": 2026, "added_at": "2026-12-20T10:00:00Z",
 "media_info": ` + apiExampleFile + `, "plays": 3, "last_played_at": "2026-12-22T21:10:00Z"}], ` + apiExamplePages + `}`,
			Errors: append(append([]apiError{}, apiPageErrors...), apiError{400, "INVALID_PAGE_SIZE", "The page size is out of range."}, apiError{400, "INVALID_ORDER", "`order` isn't one of these."}, apiNoLibrary),
		},
		"GET /api/libraries/{library}/collections": {
			Path: apiLibraryPath,
			Answer: `{"collections": [{"id": 12, "external_id": "900", "title": "Holiday films", "sort_title": "Holiday films", "child_count": 24, "smart": false, "thumb": "/api/media/collections/images/12?…", "added_at": "2026-12-01T10:00:00Z",
 "last_synced": "2026-12-23T04:00:00Z"}], "catalogue_revision": 9}`,
			Errors: []apiError{apiNoLibrary, {409, "COLLECTIONS_UNSUPPORTED", "This library can't have collections in MUM. Plex movie and show libraries can."}},
		},
		"GET /api/libraries/{library}/stats": {
			Path: apiLibraryPath, Query: []apiField{apiDays, apiZone},
			Answer: `{"library_id": 2, "days": 30, "since": "2026-11-24T00:00:00Z", "catalogue_synced": true, "basis": "Retained activity observations attributed through the stored item catalogue; durations are observed spans, not exact playback time.",
 "stats": {"total_streams": 120, "unique_users": 9, "total_duration": 432000, "average_session_length": 3600, "trending_content": [{"title": "A Movie", "streams": 12, "item_id": 310, "poster_url": "/api/media/images/310?…"}]},
 "chart_data": [{"label": "2026-12-22", "plays": 4, "time": 310}]}`,
			Errors: append([]apiError{apiNoLibrary}, apiPlaysErrors...),
		},
		"GET /api/libraries/{library}/activity":              apiPlaysOf(apiLibraryPath, apiNoLibrary),
		"GET /api/libraries/{library}/media/{item}/activity": apiPlaysOf(apiItemPath, apiNoItem),
		"GET /api/libraries/{library}/media/{item}": {
			Path: apiItemPath,
			Answer: `{` + apiExampleItem + `, "summary": "What it is about.", "backdrop_url": "/api/media/backdrops/310?…", "media_info": ` + apiExampleFile + `, ` + apiExampleItemIDs + `, "catalogue_revision": 9, "catalogue_supported": true, "episode_catalogue_supported": false,
 "track_catalogue_supported": false, "book_catalogue_supported": false, "episode_revision": 1, "episodes_synced_at": null, "episode_count": null, "library": {` + apiExampleShelf + `}, ` + apiExampleItemPlays + `}`,
			Errors: []apiError{apiNoItem},
		},
		"GET /api/libraries/{library}/media/{item}/episodes/{episode}": {
			Path: apiEpisodePath,
			Answer: `{"id": 4412, "external_id": "9013", "title": "The Pilot", "sort_title": "Pilot", "item_type": "episode", "season_number": 1, "episode_number": 1, "year": 2026, "rating": 8.1, "duration": 2700000, "summary": "How it starts.", "backdrop_url": "/api/media/backdrops/310?…",
 "thumb": "/api/media/images/4412?…", "added_at": "2026-12-20T10:00:00Z", "last_synced": "2026-12-23T04:00:00Z", "stream_count": 3, "show": {"id": 310, "title": "A Show"}, "library": {` + apiExampleShelf + `},
 "media_info": ` + apiExampleFile + `, ` + apiExampleItemIDs + `, ` + apiExampleItemPlays + `}`,
			Errors: []apiError{{404, "NOT_FOUND", "There is no such library, show or episode."}, {409, "NOT_A_SERIES", "The item isn't a show or a podcast."}},
		},
		"GET /api/libraries/{library}/media/{item}/episodes/{episode}/activity": apiPlaysOf(apiEpisodePath, apiError{404, "NOT_FOUND", "There is no such library, show or episode."}),
		"POST /api/libraries/{library}/sync": {
			Path: apiLibraryPath, Query: []apiField{{Name: "sync_episodes", Type: "boolean", About: "`true` goes on to read every show's episodes, album's tracks or series' books after answering. The answer then has `episodes`."}},
			Body: []apiField{apiCatalogueRev}, Example: `{"expected_catalogue_revision": 9}`,
			Answer: `{"success": true, "library_id": 2, "source_revision": 9, "revision": 10, "synced_at": "2026-12-23T18:30:00Z", "message": "2 added, 1 updated, 0 removed", "result": {"added": 2, "updated": 1, "removed": 0, "total": 814},
 "episodes": {"started": true, "shows": 120}}`,
			Errors: []apiError{apiBadBody, {400, "INVALID_REVISION", "A body was sent without a valid revision."}, {400, "INVALID_SYNC_EPISODES", "`sync_episodes` isn't `true` or `false`."}, apiNoLibrary,
				{409, "CATALOGUE_UNSUPPORTED", "MUM can't read what is in this library."}, apiReadBusy, apiStaleShelf, apiNotJSON, {502, "CATALOGUE_SYNC_FAILED", "The server couldn't be read. What MUM had saved is kept."}, apiShuttingDown},
		},
		"POST /api/libraries/{library}/refresh": {
			Path: apiLibraryPath, Body: []apiField{{Name: "include_episodes_and_tracks", Type: "boolean", Required: true, About: "Also reads every show's episodes, album's tracks or series' books. It takes longer."}},
			Example: `{"include_episodes_and_tracks": true}`, Status: 202, Answer: `{"library_id": 2, "include_episodes_and_tracks": true}`,
			Errors: []apiError{apiBadBody, {400, "INVALID_REFRESH_REQUEST", "`include_episodes_and_tracks` is missing."}, {400, "CHILDREN_UNSUPPORTED", "The library has no episodes, tracks or books."}, apiNoLibrary,
				{409, "LIBRARY_SYNC_UNSUPPORTED", "MUM can't read what is in this library."}, {409, "SERVER_INACTIVE", "The server or its media service is turned off."}, {409, "REFRESH_RUNNING", "The library is already being read."}, apiNotJSON},
		},
		"GET /api/libraries/{library}/sync-status": {
			Sometimes: []apiField{{Name: "last_episode_run", About: "What the last sync of episodes did. `null` if there was none."}},
			Path:      apiLibraryPath,
			Answer: `{"is_syncing": true, "library_id": 2, "started_at": "2026-12-23T18:30:00Z", "started_by": 1, "started_by_username": "owner", "progress": {"phase": "shows", "current_page": 2, "total_pages": 5, "total_items": 812, "total_fetched": 400,
 "shows_current": 0, "shows_total": 0, "shows_failed": 0, "message": "Reading provider items; nothing is saved until the complete snapshot is validated"}, "last_episode_run": {"finished_at": "2026-12-22T04:10:00Z", "added": 12, "updated": 0, "removed": 0, "shows_total": 120, "shows_synced": 118, "shows_skipped": 2, "shows_failed": 0, "stopped": null}}`,
		},
		"POST /api/libraries/{library}/purge": {
			Path: apiLibraryPath, Body: []apiField{apiCatalogueRev}, Example: `{"expected_catalogue_revision": 9}`, Answer: `{"success": true, "library_id": 2, "deleted_count": 812, "revision": 10}`,
			Errors: []apiError{apiBadBody, {400, "INVALID_REVISION", "A body was sent without a valid revision."}, apiNoLibrary, apiReadBusy, {409, "CONFLICT", "The library changed since it was read. Read it again."}, apiNotJSON},
		},
	}
	maps.Copy(all, apiChildDetails(episodeChildren, "episode", "The Pilot", "The item isn't a show or a podcast."))
	maps.Copy(all, apiChildDetails(trackChildren, "track", "First Song", "The item isn't an album."))
	maps.Copy(all, apiChildDetails(bookChildren, "book", "Volume 1", "The item isn't a comic or book series."))
	return all
}()
