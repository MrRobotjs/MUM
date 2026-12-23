package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// The details of the API documentation: what an endpoint takes, an example of
// its answer and what can go wrong. Tests check the names against the code.

type apiField struct {
	Name, Type string // string, integer, boolean, integers (a list) or object
	Required   bool
	About      string
	Values     []string // the only values it takes, when there is a fixed list
	Fields     []apiField
}

type apiError struct {
	Status        int
	Code, Meaning string
}

type apiDetail struct {
	Path, Query, Body []apiField
	Example           string // a body to send
	Status            int    // of a good answer; 0 is 200
	Answer            string // what "data" holds
	Errors            []apiError
}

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
	apiBefore    = apiField{Name: "before", Type: "integer", About: "For the next page, the `next_before` of the page you have. Leave it out for the first page."}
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
	apiExampleRequest = `"id": 42, "media_type": "tv", "tmdb_id": 1396, "album_id": null, "title": "Breaking Bad", "artist": null, "year": 2008,
 "poster_url": null, "seasons": [1, 2], "is_4k": false, "status": "pending", "decline_reason": null, "mine": true, "following": false,
 "followers": 1, "revision": 1, "created_at": "2026-12-01T18:30:00Z", "updated_at": "2026-12-01T18:30:00Z", "download": null`
	apiExampleAlbum = "f5093c06-23e3-404f-aeaa-40f72885ee3a"
)

// apiDetails holds the endpoints whose details are written, by route.
var apiDetails = map[string]apiDetail{
	"GET /api/requests": {
		Query:  []apiField{{Name: "scope", Type: "string", About: "Only `mine`, which is also what leaving it out means.", Values: []string{"mine"}}, apiBefore},
		Answer: `{"requests": [{` + apiExampleRequest + `}], "next_before": null}`,
		Errors: []apiError{{400, "INVALID_SCOPE", "`scope` is something other than `mine`."}, apiBadPage, apiDiscoverOff, apiTooMany},
	},
	"POST /api/requests": {
		Body: slices.Concat(apiTitleFields, []apiField{
			{Name: "seasons", Type: "integers", About: "The seasons of a show to request. Send this or `all_seasons`, not both."},
			{Name: "all_seasons", Type: "boolean", About: "Requests the whole show."},
			apiTVDBField, api4KField,
			{Name: "on_behalf_of", Type: "string", About: "The UUID of the person to request for. It needs the Request for Others permission."},
			{Name: "ignore_limit", Type: "boolean", About: "Goes past the person's request limit. Administrators only."},
			apiAbout(apiOptions, "Chooses the app and how it adds the title. It needs the Request Advanced permission."),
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
		Answer: `{"exempt": false, "movies": {"limit": 5, "days": 7, "used": 2}, "seasons": null, "albums": null}`,
		Errors: []apiError{apiDiscoverOff, apiTooMany},
	},
	"GET /api/requests/options": {
		Query: []apiField{apiKindQuery, api4KQuery},
		Answer: `{"apps": [{"id": 1, "name": "Radarr", "is_default": true, "quality_profiles": [{"id": 4, "name": "HD-1080p"}],
 "root_folders": [{"path": "/movies", "free_space": 512000000000}], "tags": [], "quality_profile_id": 4, "root_folder": "/movies", "default_tags": []}]}`,
		Errors: []apiError{apiBadRequest, apiNotAllowed, apiDiscoverOff, apiNo4KApp, apiTooMany},
	},
	"GET /api/requests/requesters": {
		Query: []apiField{apiKindQuery, api4KQuery, {Name: "search", Type: "string", About: "Part of a name, up to 100 characters."}},
		Answer: `{"people": [{"uuid": "3f8f0f6e-6c1c-4a55-9d0b-0d6f8f0f2a11", "name": "Alex",
 "allowance": {"exempt": false, "movies": null, "seasons": null, "albums": null}}]}`,
		Errors: []apiError{apiBadRequest, apiNotAllowed, apiDiscoverOff, apiTooMany},
	},
	"GET /api/admin-requests": {
		Query: []apiField{
			{Name: "status", Type: "string", About: "Which requests to list. Leaving it out lists pending ones.", Values: []string{"pending", "approved", "processing", "completed", "declined", "failed", "all"}},
			apiBefore,
			{Name: "media_type", Type: "string", About: "With `tmdb_id` or `album_id`, only the requests for that title; `tv` is a show.", Values: []string{"movie", "tv", "album"}},
			apiTitleFields[1], apiTitleFields[2],
		},
		Answer: `{"requests": [{` + apiExampleRequest + `, "requested_by": {"uuid": "3f8f0f6e-6c1c-4a55-9d0b-0d6f8f0f2a11", "name": "Alex"},
 "decided_by": null, "decided_at": null, "failure": null, "searching": null, "arr": null, "options": null}], "next_before": null}`,
		Errors: []apiError{{400, "INVALID_STATUS", "`status` isn't one of the listed ones."}, apiBadPage, apiBadRequest},
	},
	"GET /api/admin-requests/summary": {Answer: `{"pending": 3}`},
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
			{409, "REQUEST_NOT_FAILED", "Only a failed request can be sent again."}, apiNotJSON},
	},
	"GET /api/admin-requests/blocklist": {
		Answer: `{"titles": [{"media_type": "movie", "tmdb_id": 603, "album_id": null, "tvdb_id": null, "title": "The Matrix", "artist": null, "year": 1999,
 "poster_url": null, "reason": "Not for this server", "blocked_by": "Alex", "created_at": "2026-12-01T18:30:00Z", "updated_at": "2026-12-01T18:30:00Z"}]}`,
	},
	"PUT /api/admin-requests/blocklist": {
		Body:    slices.Concat(apiTitleFields, []apiField{apiTVDBField, {Name: "reason", Type: "string", About: "Why, in up to 200 characters."}}),
		Example: `{"media_type": "album", "album_id": "` + apiExampleAlbum + `", "reason": "Not for this server"}`,
		Answer:  `{"media_type": "album", "album_id": "` + apiExampleAlbum + `", "declined": 1}`,
		Errors:  []apiError{apiBadBody, {400, "INVALID_BLOCK", "The title isn't valid, or the reason is too long."}, apiNoTitle, apiNotJSON, apiNoTMDB},
	},
	"DELETE /api/admin-requests/blocklist/{kind}/{title}": {
		Path: []apiField{
			{Name: "kind", Type: "string", Required: true, About: "What the title is; `tv` is a show.", Values: []string{"movie", "tv", "album"}},
			{Name: "title", Type: "string", Required: true, About: "The TMDB ID of a movie or show, or the MusicBrainz release group ID of an album."},
		},
		Answer: `{"media_type": "movie", "tmdb_id": 603}`,
		Errors: []apiError{{400, "INVALID_BLOCK", "The kind and ID don't name a title."}, {404, "NOT_FOUND", "The title isn't blocked."}},
	},
}

// apiAbout is a shared field with words for where it is used.
func apiAbout(f apiField, about string) apiField {
	f.About = about
	return f
}

func apiSchema(f apiField) map[string]any {
	schema := map[string]any{"type": f.Type}
	switch f.Type {
	case "integers":
		schema = map[string]any{"type": "array", "items": map[string]string{"type": "integer"}}
	case "object":
		schema = apiObject(f.Fields)
	}
	if f.About != "" {
		schema["description"] = f.About
	}
	if len(f.Values) > 0 {
		schema["enum"] = f.Values
	}
	return schema
}

func apiObject(fields []apiField) map[string]any {
	properties, required := orderedObject{}, []string{}
	for _, f := range fields {
		properties = append(properties, orderedField{f.Name, apiSchema(f)})
		if f.Required {
			required = append(required, f.Name)
		}
	}
	return map[string]any{"type": "object", "properties": properties, "required": required, "additionalProperties": false}
}

func apiParameter(f apiField, in string) map[string]any {
	about := f.About
	f.About = "" // said once, beside the name
	return map[string]any{"name": f.Name, "in": in, "required": f.Required, "description": about, "schema": apiSchema(f)}
}

// describeOperation adds an endpoint's details to its operation, which
// already has its path parameters.
func (d apiDetail) describeOperation(operation map[string]any) {
	parameters, _ := operation["parameters"].([]map[string]any)
	for i, p := range parameters {
		if n := slices.IndexFunc(d.Path, func(f apiField) bool { return f.Name == p["name"] }); n >= 0 {
			parameters[i] = apiParameter(d.Path[n], "path")
		}
	}
	for _, f := range d.Query {
		parameters = append(parameters, apiParameter(f, "query"))
	}
	if len(parameters) > 0 {
		operation["parameters"] = parameters
	}
	if len(d.Body) > 0 {
		operation["requestBody"] = map[string]any{"required": true, "content": map[string]any{"application/json": map[string]any{
			"schema": apiObject(d.Body), "example": json.RawMessage(d.Example),
		}}}
	}
	status := d.Status
	if status == 0 {
		status = 200
	}
	responses := operation["responses"].(map[string]any)
	responses[strconv.Itoa(status)] = map[string]any{"description": "It worked.", "content": map[string]any{"application/json": map[string]any{
		"example": json.RawMessage(`{"data": ` + d.Answer + `}`),
	}}}
	meanings := map[int][]string{}
	for _, e := range d.Errors {
		meanings[e.Status] = append(meanings[e.Status], fmt.Sprintf("`%s`: %s", e.Code, e.Meaning))
	}
	for code, lines := range meanings {
		responses[strconv.Itoa(code)] = map[string]any{"description": strings.Join(lines, "\n\n")}
	}
}
