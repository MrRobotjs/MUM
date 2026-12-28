package main

import "slices"

// Fields and errors that several endpoints share.
var (
	apiTitleFields = []apiField{
		{Name: "media_type", Type: "string", Required: true, About: "What the title is; `tv` is a show.", Values: []string{"movie", "tv", "album"}},
		{Name: "tmdb_id", Type: "integer", About: "The TMDB ID of a movie or show. Leave it out for an album."},
		{Name: "album_id", Type: "string", About: "The MusicBrainz release group ID of an album. Leave it out for a movie or show."},
	}
	apiTVDBField = apiField{Name: "tvdb_id", Type: "integer", About: "A show's TVDB ID. It lets Sonarr describe the show when TMDB can't be reached."}
	api4KField   = apiField{Name: "is_4k", Type: "boolean", About: "The 4K version of a movie or show. Albums have none."}
	api4KQuery   = apiField{Name: "is_4k", Type: "string", About: "`1` for 4K requests; `0`, or leaving it out, for standard ones.", Values: []string{"0", "1"}}
	apiKindQuery = apiField{Name: "media_type", Type: "string", Required: true, About: "The kind of request; `tv` is a show.", Values: []string{"movie", "tv", "album"}}
	apiSeerrBusy = apiError{409, "SEERR_BUSY", "MUM is already reading or importing from Seerr."}
	apiBefore    = apiField{Name: "before", Type: "integer", About: "For the next page, the `next_before` of the page you have. Leave it out for the first page."}
	// apiListType and apiListSort narrow and order a list of requests.
	apiListType  = apiField{Name: "media_type", Type: "string", About: "Only requests of this type; `tv` is a show.", Values: []string{"movie", "tv", "album"}}
	apiListSort  = apiField{Name: "sort", Type: "string", About: "Which requests come first. Leaving it out lists the newest first. Keep it the same when you ask for the next page.", Values: []string{"newest", "oldest"}}
	apiRevision  = apiField{Name: "revision", Type: "integer", Required: true, About: "The request's `revision` when you read it."}
	apiRequestID = []apiField{{Name: "request", Type: "integer", Required: true, About: "The request's `id`."}}
	apiOptions   = apiField{Name: "options", Type: "object", Fields: []apiField{
		{Name: "app_id", Type: "integer", Required: true, About: "The Arr app, of the request's kind and quality."},
		{Name: "quality_profile_id", Type: "integer", Required: true, About: "One of the app's quality profiles."},
		{Name: "root_folder", Type: "string", Required: true, About: "One of the app's root folders."},
		{Name: "tags", Type: "integers", About: "Up to 20 of the app's tags."},
	}}

	apiBadBody       = apiError{400, "INVALID_BODY", "The body isn't one JSON object, or has a field this endpoint doesn't know."}
	apiBadRequest    = apiError{400, "INVALID_REQUEST", "The title, or something else that was sent, isn't valid."}
	apiBadPage       = apiError{400, "INVALID_CURSOR", "`before` isn't a page."}
	apiBadDecision   = apiError{400, "INVALID_DECISION", "The revision is missing, or something was sent that this decision doesn't take."}
	apiBadApp        = apiError{400, "INVALID_APP", "The chosen app is off, or isn't for this kind and quality."}
	apiNotJSON       = apiError{415, "JSON_REQUIRED", "The body must be sent as `application/json`."}
	apiNotAllowed    = apiError{403, "REQUEST_NOT_ALLOWED", "The account isn't allowed to do this."}
	apiDiscoverOff   = apiError{404, "DISCOVER_OFF", "Discover is turned off."}
	apiNoRequest     = apiError{404, "NOT_FOUND", "There is no such request, or it isn't the caller's."}
	apiNoTitle       = apiError{404, "TITLE_NOT_FOUND", "There is no such movie or show."}
	apiNo4KApp       = apiError{409, "NO_4K_APP", "There is no default 4K app for this kind of request."}
	apiChanged       = apiError{409, "REQUEST_CHANGED", "The request changed since it was read. Read it again and repeat."}
	apiOptionGone    = apiError{409, "OPTION_NOT_OFFERED", "The app no longer has that profile, folder or tag."}
	apiTooMany       = apiError{429, "DISCOVER_RATE_LIMITED", "Too many calls in a minute."}
	apiTooManyHourly = apiError{429, "REQUEST_RATE_LIMITED", "Too many requests in an hour."}
	apiNoTMDB        = apiError{503, "TMDB_UNAVAILABLE", "Neither TMDB nor an Arr app that takes requests can be reached."}
)

const (
	apiSeerrReady = `{"state": "ready", "error_code": null, "progress": null, "summary": {"people": 13, "skipped_people": [{"name": "Riley", "reason": "plex", "requests": 11, "issues": 1}],
 "oldest_request": "2023-03-04T10:12:00Z", "newest_request": "2026-12-26T20:03:00Z",
 "requests": {"found": 214, "new": 187, "already": 15, "unlisted": 1, "available": 151, "approved": 14, "pending": 6, "declined": 14, "failed": 2},
 "issues": {"found": 9, "new": 8, "already": 0, "unlisted": 0, "open": 3, "fixed": 5}, "blocked_titles": {"found": 4, "new": 3, "already": 1, "unlisted": 0}, "left_out": 0},
 "last_import": {"state": "completed", "finished_at": "2026-12-20T16:12:00Z", "requests": 40, "issues": 2, "blocked_titles": 0, "people_skipped": 2}}`
	apiExampleRequest = `"id": 42, "media_type": "tv", "tmdb_id": 1396, "album_id": null, "title": "Breaking Bad", "artist": null, "year": 2008,
 "poster_url": null, "seasons": [1, 2], "is_4k": false, "status": "pending", "decline_reason": null, "mine": true, "following": false,
 "followers": 1, "revision": 1, "created_at": "2026-12-01T18:30:00Z", "updated_at": "2026-12-01T18:30:00Z", "download": null, "download_stage": null`
	apiExampleAlbum = "f5093c06-23e3-404f-aeaa-40f72885ee3a"
)

var apiRequestDetails = map[string]apiDetail{
	"GET /api/requests": {
		Query: []apiField{{Name: "scope", Type: "string", About: "Only `mine`, which is also what leaving it out means.", Values: []string{"mine"}},
			{Name: "search", Type: "string", About: "Only requests whose title or artist contains this, in up to 100 characters."}, apiListType, apiListSort, apiBefore},
		Answer: `{"requests": [{` + apiExampleRequest + `}], "next_before": null}`,
		Errors: []apiError{{400, "INVALID_SCOPE", "`scope` is something other than `mine`."}, apiBadPage, apiBadRequest, apiDiscoverOff, apiTooMany},
	},
	"POST /api/requests": {
		Body: slices.Concat(apiTitleFields, []apiField{
			{Name: "seasons", Type: "integers", About: "The seasons of a show to request. Send this or `all_seasons`, not both."},
			{Name: "all_seasons", Type: "boolean", About: "Requests the whole show."},
			apiTVDBField, api4KField,
			{Name: "on_behalf_of", Type: "string", About: "The UUID of the person to request for. It needs the Request for Others permission."},
			{Name: "ignore_limit", Type: "boolean", About: "Goes past the person's request limit. Administrators only."},
			apiAbout(apiOptions, "Chooses the app and how it adds the title. It needs the Advanced Requests permission."),
		}),
		Example: `{"media_type": "tv", "tmdb_id": 1396, "seasons": [1, 2]}`,
		Status:  201,
		Answer:  `{"requests": [{` + apiExampleRequest + `}]}`,
		Errors: []apiError{apiBadBody, apiBadRequest, apiBadApp, apiNotAllowed, apiDiscoverOff, apiNoTitle,
			{404, "USER_NOT_FOUND", "The person in `on_behalf_of` doesn't exist or is deactivated."},
			{409, "ALREADY_REQUESTED", "It has already been requested. Follow the request instead."},
			{409, "ALREADY_AVAILABLE", "It is already on a media server the caller can use."},
			{409, "TITLE_BLOCKED", "An administrator has blocked the title."}, apiNo4KApp, apiOptionGone, apiNotJSON,
			{429, "REQUEST_LIMIT", "The person has used up their request limit."}, apiTooManyHourly, apiTooMany, apiNoTMDB},
	},
	"DELETE /api/requests/{request}": {
		Path:   apiRequestID,
		Answer: `{"outcome": "cancelled"}`,
		Errors: []apiError{apiDiscoverOff, apiNoRequest, {409, "REQUEST_NOT_PENDING", "It has already been decided, so it can't be cancelled."}},
	},
	"POST /api/requests/follow": {
		Body:    slices.Concat(apiTitleFields, []apiField{api4KField}),
		Example: `{"media_type": "movie", "tmdb_id": 603}`,
		Answer:  `{"requests": [{` + apiExampleRequest + `}]}`,
		Errors: []apiError{apiBadBody, apiBadRequest, apiNotAllowed, apiDiscoverOff,
			{409, "NOTHING_TO_FOLLOW", "Nobody else has an open request for it."}, apiNo4KApp, apiNotJSON, apiTooManyHourly, apiTooMany},
	},
	"POST /api/requests/unfollow": {
		Body:    slices.Concat(apiTitleFields, []apiField{api4KField}),
		Example: `{"media_type": "movie", "tmdb_id": 603}`,
		Answer:  `{"outcome": "unfollowed"}`,
		Errors:  []apiError{apiBadBody, apiBadRequest, {404, "NOT_FOLLOWING", "The caller follows no request for it."}, apiNotJSON},
	},
	"GET /api/requests/allowance": {
		Answer: `{"exempt": false, "movies": {"limit": 5, "days": 7, "used": 2}, "seasons": {"limit": 5, "days": 7, "used": 0}, "albums": null}`,
		Errors: []apiError{apiDiscoverOff, apiTooMany},
	},
	"GET /api/requests/advanced": {
		Query: []apiField{apiKindQuery, api4KQuery},
		Answer: `{"apps": [{"id": 1, "name": "Radarr", "is_default": true, "quality_profiles": [{"id": 4, "name": "HD-1080p"}],
 "root_folders": [{"path": "/movies", "free_space": 512000000000}], "tags": [], "quality_profile_id": 4, "root_folder": "/movies", "default_tags": []}]}`,
		Errors: []apiError{apiBadRequest, apiNotAllowed, apiDiscoverOff, apiNo4KApp, apiTooMany},
	},
	"GET /api/requests/requesters": {
		Query: []apiField{apiKindQuery, api4KQuery, {Name: "search", Type: "string", About: "Part of a name, up to 100 characters."}},
		Answer: `{"people": [{"uuid": "3f8f0f6e-6c1c-4a55-9d0b-0d6f8f0f2a11", "name": "Alex",
 "allowance": {"exempt": false, "movies": {"limit": 5, "days": 7, "used": 2}, "seasons": null, "albums": null}}]}`,
		Errors: []apiError{apiBadRequest, apiNotAllowed, apiDiscoverOff, apiTooMany},
	},
	"GET /api/admin-requests": {
		Query: []apiField{
			{Name: "status", Type: "string", About: "Which requests to list. Leaving it out lists pending ones. `approved` ones aren't at the Arr app yet and `processing` ones are. Those are split into `searching`, where nothing is downloading yet, `downloading`, and `downloaded`, where the Arr app has the files but no library does yet.", Values: []string{"pending", "approved", "processing", "searching", "downloading", "downloaded", "completed", "declined", "failed", "all"}},
			{Name: "search", Type: "string", About: "Only requests whose title, artist or requester's name contains this, in up to 100 characters."},
			apiAbout(apiListType, "Only requests of this type; `tv` is a show. With `tmdb_id` or `album_id`, only the requests for that title."),
			apiListSort, apiBefore,
			apiTitleFields[1], apiTitleFields[2],
		},
		Answer: `{"requests": [{` + apiExampleRequest + `, "requested_by": {"uuid": "3f8f0f6e-6c1c-4a55-9d0b-0d6f8f0f2a11", "name": "Alex"},
 "decided_by": {"uuid": "` + apiExampleActor + `", "name": "owner"}, "decided_at": "2026-12-01T19:00:00Z", "failure": null, "requested_again": null,
 "searching": {"sent_at": "2026-12-01T19:00:05Z", "searches": 1, "last_searched_at": "2026-12-01T19:00:06Z", "keep_searching": true, "still_searching": true}, "arr": {"kind": "sonarr", "ready": true},
 "options": {"app_id": 2, "quality_profile_id": 4, "root_folder": "/media/tv", "tags": [2]}}], "next_before": null}`,
		Errors: []apiError{{400, "INVALID_STATUS", "`status` isn't one of the listed ones."}, apiBadPage, apiBadRequest},
	},
	"GET /api/admin-requests/{request}/deletion": {
		Path:   apiRequestID,
		Answer: `{"revision":3,"created_at":"2026-01-01T00:00:00Z","mode":"ask","app_name":"Main","action":"movie","can_remove":true,"reason":"","blocked":false,"token":"confirmation"}`,
		Errors: []apiError{apiDiscoverOff, apiNoRequest},
	},
	"GET /api/admin-requests/{request}/arr-page": {
		Path:   apiRequestID,
		Answer: `{"kind": "sonarr", "app_name": "Main", "url": "https://sonarr.example.com/series/severance"}`,
		Errors: []apiError{apiDiscoverOff, {404, "NOT_FOUND", "There is no such request, it wasn't sent to an Arr app yet, or that app was removed or turned off."}, {502, "ARR_UNAVAILABLE", "The Arr app can't be reached or refused the request. The message says which."}},
	},
	"POST /api/admin-requests/{request}/delete": {
		Path:    apiRequestID,
		Body:    []apiField{apiRevision, {Name: "token", Type: "string", Required: true, About: "The token from the deletion preview."}, {Name: "remove_media", Type: "boolean", Required: true, About: "Remove the movie or unmonitor the requested seasons or album. Never deletes files."}},
		Example: `{"revision":3,"token":"confirmation","remove_media":false}`, Answer: `{"deleted":true}`,
		Errors: []apiError{apiBadBody, apiNotJSON, apiDiscoverOff, apiNoRequest, apiChanged, {400, "INVALID_DELETION", "Confirm the current revision and choice."}, {409, "REMOVAL_UNSAFE", "The media could not be removed safely."}, {502, "REMOVAL_UNCONFIRMED", "Check the Arr app before proceeding."}, {502, "REMOVAL_FAILED", "The Arr app could not be checked."}},
	},
	"GET /api/admin-requests/summary": {Answer: `{"pending": 3, "failed": 1}`},
	"POST /api/admin-requests/{request}/approve": {
		Path:    apiRequestID,
		Body:    []apiField{apiRevision, apiAbout(apiOptions, "Chooses the app and how it adds the title, instead of the app's own settings.")},
		Example: `{"revision": 1}`,
		Answer:  `{"id": 42, "status": "approved"}`,
		Errors: []apiError{apiBadBody, apiBadDecision, apiBadApp, apiDiscoverOff, apiNoRequest, apiChanged,
			{409, "REQUEST_NOT_PENDING", "It has already been decided."}, apiOptionGone, apiNotJSON},
	},
	"POST /api/admin-requests/{request}/decline": {
		Path:    apiRequestID,
		Body:    []apiField{apiRevision, {Name: "reason", Type: "string", About: "Why, in up to 500 characters. The requester sees it."}},
		Example: `{"revision": 1, "reason": "Already on the way"}`,
		Answer:  `{"id": 42, "status": "declined"}`,
		Errors: []apiError{apiBadBody, apiBadDecision, apiDiscoverOff, apiNoRequest, apiChanged,
			{409, "REQUEST_NOT_PENDING", "Only a pending or failed request can be declined."}, apiNotJSON},
	},
	"POST /api/admin-requests/{request}/retry": {
		Path:    apiRequestID,
		Body:    []apiField{apiRevision},
		Example: `{"revision": 3}`,
		Answer:  `{"id": 42, "status": "approved"}`,
		Errors: []apiError{apiBadBody, apiBadDecision, apiNoRequest, apiChanged,
			{409, "REQUEST_NOT_FAILED", "Only a failed request can be sent again."},
			{409, "ALREADY_REQUESTED", "Another open request already covers it: the same movie or album, or all of the show's seasons, in the same quality. Decide that one, or decline this one."}, apiNotJSON},
	},
	"GET /api/admin-requests/blocklist": {
		Answer: `{"titles": [{"media_type": "movie", "tmdb_id": 603, "album_id": null, "tvdb_id": null, "title": "The Matrix", "artist": null, "year": 1999,
 "poster_url": null, "reason": "Not for this server", "blocked_by": "Alex", "created_at": "2026-12-01T18:30:00Z", "updated_at": "2026-12-01T18:30:00Z"}]}`,
	},
	"GET /api/admin-requests/seerr-import":    {Answer: apiSeerrReady},
	"DELETE /api/admin-requests/seerr-import": {Answer: `{"state": "none", "error_code": null, "progress": null, "summary": null, "last_import": null}`, Errors: []apiError{apiSeerrBusy}},
	"POST /api/admin-requests/seerr-import/check": {
		Status: 202,
		Body: []apiField{{Name: "address", Type: "string", Required: true, About: "Where Seerr is, starting with `http://` or `https://`, with its path if it has one."},
			{Name: "api_key", Type: "string", Required: true, About: "Seerr's API key, from its **Settings → General**. It is used once and not saved."}},
		Example: `{"address": "http://192.168.1.10:5055", "api_key": "the API key"}`,
		Answer:  `{"state": "reading", "error_code": null, "progress": {"step": "connecting", "done": 0, "total": null, "seconds": 0}, "summary": null, "last_import": null}`,
		Errors:  []apiError{apiBadBody, {400, "INVALID_SEERR", "The address or the API key isn't valid."}, apiSeerrBusy, apiNotJSON, apiShuttingDown},
	},
	"POST /api/admin-requests/seerr-import/start": {
		Status: 202,
		Body: []apiField{{Name: "requests", Type: "boolean", About: "Import the requests."}, {Name: "issues", Type: "boolean", About: "Import the issues, with their comments."},
			{Name: "blocked_titles", Type: "boolean", About: "Import the blocked titles."}},
		Example: `{"requests": true, "issues": true, "blocked_titles": true}`,
		Answer:  `{"state": "importing", "error_code": null, "progress": {"step": "importing", "done": 0, "total": 198, "seconds": 0}, "summary": null, "last_import": null}`,
		Errors:  []apiError{apiBadBody, {400, "NOTHING_CHOSEN", "None of the three is `true`."}, {409, "SEERR_NOT_CHECKED", "There is no finished check, or its hour is over."}, apiNotJSON, apiShuttingDown},
	},
	"PUT /api/admin-requests/blocklist": {
		Sometimes: []apiField{{Name: "tmdb_id", About: "Instead of `album_id`, for a movie or show."}},
		Body:      slices.Concat(apiTitleFields, []apiField{apiTVDBField, {Name: "reason", Type: "string", About: "Why, in up to 200 characters."}}),
		Example:   `{"media_type": "album", "album_id": "` + apiExampleAlbum + `", "reason": "Not for this server"}`,
		Answer:    `{"media_type": "album", "album_id": "` + apiExampleAlbum + `", "declined": 1}`,
		Errors:    []apiError{apiBadBody, {400, "INVALID_BLOCK", "The title isn't valid, or the reason is too long."}, apiNoTitle, apiNotJSON, apiNoTMDB},
	},
	"DELETE /api/admin-requests/blocklist/{kind}/{title}": {
		Sometimes: []apiField{{Name: "album_id", About: "Instead of `tmdb_id`, for an album."}},
		Path: []apiField{
			{Name: "kind", Type: "string", Required: true, About: "What the title is; `tv` is a show.", Values: []string{"movie", "tv", "album"}},
			{Name: "title", Type: "string", Required: true, About: "The TMDB ID of a movie or show, or the MusicBrainz release group ID of an album."},
		},
		Answer: `{"media_type": "movie", "tmdb_id": 603}`,
		Errors: []apiError{{400, "INVALID_BLOCK", "The kind and ID don't name a title."}, {404, "NOT_FOUND", "The title isn't blocked."}},
	},
}
