package main

import "slices"

const (
	apiExampleApp = `{"id": 1, "kind": "radarr", "name": "Movies", "url": "http://radarr:7878", "key_set": true, "is_default": true, "enabled": true, "quality_profile_id": 4, "metadata_profile_id": 0, "root_folder": "/media/movies", "tags": [2],
 "minimum_availability": "released", "series_type": null, "season_folders": null, "search_on_add": true, "is_4k": false, "tag_requests": false, "request_deletion": "mum", "link_url": "https://radarr.example.com", "version": "5.14.0.9383", "revision": 2}`
	apiExampleHealth = `{"integrations": [{"id": 1, "kind": "radarr", "name": "Movies", "status": "online", "checked_at": "2026-12-23T18:30:00Z", "hours": [{"hour": "2026-12-23T18:00:00Z", "checks": 2, "up": 2}]}]}`
	apiExampleKeep   = `"enabled": true, "missing_enabled": true, "batch_size": 2, "sleep_interval_mins": 30, "hourly_cap": 4, "cooldown_days": 14, "post_release_grace_hrs": 6, "missing_hot_retry_window_hrs": 0, "missing_hot_retry_interval_hrs": 2, "queue_limit": 0,
 "allowed_time_window": "01:00-07:00", "search_order": "random", "tag_filter_include": [], "tag_filter_exclude": [9], "tag_filter_missing_exclude": [], "sonarr_search_mode": "episode", "lidarr_search_mode": "album", "cutoff_enabled": false,
 "cutoff_batch_size": 1, "cutoff_cooldown_days": 21, "cutoff_hourly_cap": 1, "tag_filter_cutoff_exclude": [], "upgrade_enabled": false, "upgrade_batch_size": 1, "upgrade_cooldown_days": 90, "upgrade_hourly_cap": 1, "tag_filter_upgrade_exclude": [],
 "upgrade_sonarr_search_mode": "episode", "upgrade_lidarr_search_mode": "album", "upgrade_series_window_size": 5`
	apiExampleStuck = `"enabled": true, "dry_run": true, "strikes": 3, "max_size_gb": 25, "max_download_minutes": 120, "search_again": true, "remove_failed_imports": false, "interval_minutes": 10`
)

// Fields and errors that several endpoints about Arr apps share.
var (
	apiAppPath   = []apiField{{Name: "app", Type: "integer", Required: true, About: "The app's `id`."}}
	apiAppRev    = apiField{Name: "revision", Type: "integer", Required: true, About: "The app's `revision` you read."}
	apiNoApp     = apiError{404, "NOT_FOUND", "There is no such app."}
	apiAppStale  = apiError{409, "CONFLICT", "The app changed since it was read. Read it again."}
	apiBadArrApp = apiError{400, "INVALID_ARR_APP", "Something is missing or isn't valid."}
	apiAppDown   = apiError{502, "ARR_UNAVAILABLE", "The app couldn't be reached, refused the key or isn't the app it should be. The message says which."}
	apiAppKind   = apiField{Name: "kind", Type: "string", Required: true, About: "Which app it is. It can't be changed later.", Values: arrKinds()}
	apiAppTest   = []apiField{apiAppKind, {Name: "url", Type: "string", Required: true, About: "The app's address, as MUM reaches it."},
		{Name: "api_key", Type: "string", About: "The app's API key."}}
	apiAppBody = append(slices.Clone(apiAppTest),
		apiField{Name: "name", Type: "string", Required: true, About: "A name of your own, up to 100 characters."},
		apiField{Name: "enabled", Type: "boolean", Required: true, About: "Whether MUM uses the app."},
		apiField{Name: "is_default", Type: "boolean", Required: true, About: "Whether it takes requests."},
		apiField{Name: "is_4k", Type: "boolean", About: "Whether it holds the 4K versions. Not for Lidarr."},
		apiField{Name: "quality_profile_id", Type: "integer", About: "The quality profile of requested titles. Only Lidarr can go without, together with the next two."},
		apiField{Name: "metadata_profile_id", Type: "integer", About: "Lidarr's metadata profile. Only for Lidarr."},
		apiField{Name: "root_folder", Type: "string", About: "Where requested titles go: one of the app's root folders."},
		apiField{Name: "tags", Type: "integers", Required: true, About: "Up to 20 of the app's tags, put on requested titles. It can be empty."},
		apiField{Name: "minimum_availability", Type: "string or null", About: "When Radarr starts looking. Required for Radarr, and only for it.", Values: []string{"announced", "inCinemas", "released"}},
		apiField{Name: "series_type", Type: "string or null", About: "How Sonarr counts episodes. Required for Sonarr, and only for it.", Values: []string{"standard", "daily", "anime"}},
		apiField{Name: "season_folders", Type: "boolean", About: "Whether Sonarr makes season folders. Required for Sonarr, and only for it."},
		apiField{Name: "search_on_add", Type: "boolean", Required: true, About: "Whether the app searches as soon as a request reaches it."},
		apiField{Name: "tag_requests", Type: "boolean", About: "Also tags each title with who asked for it."},
		apiField{Name: "request_deletion", Type: "string", About: "What deleting a request does: only removes it from MUM, also removes the title from the app, or asks each time. `mum` is the default for a new app.", Values: []string{"mum", "both", "ask"}},
		apiField{Name: "link_url", Type: "string", About: "The address people open in their browser, if it's another one."})
	apiAppErrors = []apiError{apiBadBody, apiBadArrApp, {409, "NAME_TAKEN", "Another app of the same kind has this name."},
		{409, "ARR_DEFAULTS_CHANGED", "The app no longer has the chosen profile, folder or tag. Test it again to see what it has."}, apiNotJSON, apiAppDown}

	apiSettingsRev   = apiField{Name: "revision", Type: "integer", Required: true, About: "The settings' `revision` you read. `0` when they were never saved."}
	apiSettingsStale = apiError{409, "CONFLICT", "The settings changed since they were read. Read them again."}
	apiCannotRun     = apiError{409, "CONFLICT", "It is already running, or it or the app is turned off."}

	// The names and limits are the ones on the Keep searching page.
	apiKeepSearchingBody = []apiField{apiSettingsRev,
		{Name: "enabled", Type: "boolean", Required: true, About: "Whether MUM searches for this app at all."},
		{Name: "missing_enabled", Type: "boolean", Required: true, About: "Searches titles the app is missing."},
		{Name: "batch_size", Type: "integer", Required: true, About: "Missing titles searched in one run, 1 to 250."},
		{Name: "sleep_interval_mins", Type: "integer", Required: true, About: "Minutes between runs, 1 to 525600."},
		{Name: "hourly_cap", Type: "integer", Required: true, About: "The most missing searches in an hour, up to 10000. `0` is no limit."},
		{Name: "cooldown_days", Type: "integer", Required: true, About: "Days before the same missing title is searched again, up to 3650."},
		{Name: "post_release_grace_hrs", Type: "integer", Required: true, About: "Hours to wait after a release, up to 8760."},
		{Name: "missing_hot_retry_window_hrs", Type: "integer", Required: true, About: "For how many hours after that a new title is tried more often, up to 8760. `0` is never."},
		{Name: "missing_hot_retry_interval_hrs", Type: "integer", Required: true, About: "Hours between those tries, up to 8760."},
		{Name: "queue_limit", Type: "integer", Required: true, About: "Skips a run while the app has this many downloads, up to 10000. `0` is no limit."},
		{Name: "allowed_time_window", Type: "string", Required: true, About: "When searching is allowed, such as `01:00-07:00`. Empty is always."},
		{Name: "search_order", Type: "string", Required: true, About: "Which titles come first.", Values: []string{"random", "chronological"}},
		{Name: "tag_filter_include", Type: "integers", Required: true, About: "Only titles with one of these tags of the app, up to 32. Empty is every title."},
		{Name: "tag_filter_exclude", Type: "integers", Required: true, About: "Never titles with one of these tags."},
		{Name: "tag_filter_missing_exclude", Type: "integers", Required: true, About: "The same, only when searching missing titles."},
		{Name: "sonarr_search_mode", Type: "string", Required: true, About: "Searches one episode at a time, or its season. Used by Sonarr.", Values: []string{"episode", "season_context"}},
		{Name: "lidarr_search_mode", Type: "string", Required: true, About: "Searches one album at a time, or its artist. Used by Lidarr.", Values: []string{"album", "artist_context"}},
		{Name: "cutoff_enabled", Type: "boolean", Required: true, About: "Also searches titles below the quality the profile aims for."},
		{Name: "cutoff_batch_size", Type: "integer", Required: true, About: "Those searched in one run, 1 to 250."},
		{Name: "cutoff_cooldown_days", Type: "integer", Required: true, About: "Days before the same one is searched again, up to 3650."},
		{Name: "cutoff_hourly_cap", Type: "integer", Required: true, About: "The most of those searches in an hour, up to 10000. `0` is no limit."},
		{Name: "tag_filter_cutoff_exclude", Type: "integers", Required: true, About: "Never those with one of these tags."},
		{Name: "upgrade_enabled", Type: "boolean", Required: true, About: "Also searches titles that already have that quality."},
		{Name: "upgrade_batch_size", Type: "integer", Required: true, About: "Those searched in one run. More than 5 is saved as 5."},
		{Name: "upgrade_cooldown_days", Type: "integer", Required: true, About: "Days before the same one is searched again. Less than 7 is saved as 7."},
		{Name: "upgrade_hourly_cap", Type: "integer", Required: true, About: "The most of those searches in an hour. More than 5 is saved as 5."},
		{Name: "tag_filter_upgrade_exclude", Type: "integers", Required: true, About: "Never those with one of these tags."},
		{Name: "upgrade_sonarr_search_mode", Type: "string", Required: true, About: "As `sonarr_search_mode`, for these searches.", Values: []string{"episode", "season_context"}},
		{Name: "upgrade_lidarr_search_mode", Type: "string", Required: true, About: "As `lidarr_search_mode`, for these searches.", Values: []string{"album", "artist_context"}},
		{Name: "upgrade_series_window_size", Type: "integer", Required: true, About: "How many shows a run looks through, 1 to 100. Used by Sonarr."},
	}
	apiStuckBody = []apiField{apiSettingsRev,
		{Name: "enabled", Type: "boolean", Required: true, About: "Whether MUM checks this app's downloads."},
		{Name: "dry_run", Type: "boolean", Required: true, About: "Only reports what would be removed."},
		{Name: "strikes", Type: "integer", Required: true, About: "Checks without progress before a download is removed, 1 to 10."},
		{Name: "max_size_gb", Type: "integer", Required: true, About: "Larger downloads are left alone, 1 to 1000."},
		{Name: "max_download_minutes", Type: "integer", Required: true, About: "How long a download may take before checks count, up to 10080."},
		{Name: "search_again", Type: "boolean", Required: true, About: "Searches for another release after removing one."},
		{Name: "remove_failed_imports", Type: "boolean", Required: true, About: "Also removes finished downloads the app couldn't import."},
		{Name: "interval_minutes", Type: "integer", Required: true, About: "Minutes between checks, 5 to 1440."},
	}
)

var apiArrDetails = map[string]apiDetail{
	"GET /api/arr-apps": {Answer: `{"apps": [` + apiExampleApp + `]}`},
	"POST /api/arr-apps": {
		Body: apiAppBody, Status: 201,
		Example: `{"kind": "radarr", "name": "Movies", "url": "http://radarr:7878", "api_key": "the app's key", "enabled": true, "is_default": true, "quality_profile_id": 4, "root_folder": "/media/movies", "tags": [2], "minimum_availability": "released", "search_on_add": true}`,
		Answer:  `{"app": ` + apiExampleApp + `}`, Errors: apiAppErrors,
	},
	"PUT /api/arr-apps/{app}": {
		Path: apiAppPath, Body: append([]apiField{apiAppRev}, apiAppBody...),
		Example: `{"revision": 1, "kind": "radarr", "name": "Movies", "url": "http://radarr:7878", "enabled": true, "is_default": true, "quality_profile_id": 4, "root_folder": "/media/movies", "tags": [2], "minimum_availability": "released", "search_on_add": true}`,
		Answer:  `{"app": ` + apiExampleApp + `}`,
		Errors:  append(slices.Clone(apiAppErrors), apiError{400, "API_KEY_REQUIRED", "A new address needs the key again. Otherwise, leaving the key out keeps the saved one."}, apiNoApp, apiAppStale),
	},
	"DELETE /api/arr-apps/{app}": {
		Path: apiAppPath, Body: []apiField{apiAppRev}, Example: `{"revision": 2}`, Answer: `{"deleted": true}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_ARR_APP", "The revision is missing."}, apiNoApp, apiAppStale, apiNotJSON},
	},
	"POST /api/arr-apps/test": {
		Body: append(slices.Clone(apiAppTest), apiField{Name: "app_id", Type: "integer", About: "A saved app whose key is used when `api_key` is left out."}), Example: `{"kind": "radarr", "url": "http://radarr:7878", "api_key": "the app's key"}`,
		Answer: `{"version": "5.14.0.9383", "quality_profiles": [{"id": 4, "name": "HD-1080p"}], "metadata_profiles": [{"id": 5, "name": "Standard"}], "root_folders": [{"path": "/media/movies", "free_space": 1000000000}], "tags": [{"id": 2, "label": "mum"}]}`,
		Errors: []apiError{apiBadBody, apiBadArrApp, {400, "API_KEY_REQUIRED", "The key is missing, and the saved one is for another address."}, apiNoApp, apiNotJSON, apiAppDown},
	},
	"PUT /api/arr-apps/{app}/requests": {
		Path: apiAppPath, Body: []apiField{apiAppRev, {Name: "takes_requests", Type: "boolean", Required: true, About: "Whether requests go to this app."}}, Example: `{"revision": 1, "takes_requests": true}`, Answer: `{"app": ` + apiExampleApp + `}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_ARR_APP", "The revision or `takes_requests` is missing."}, apiNoApp, apiAppStale, {409, "ARR_REQUEST_SETTINGS_NEEDED", "The app has no quality profile and root folder to add titles with yet."}, apiNotJSON},
	},
	"GET /api/arr-apps/overview": {
		Answer: `{"checked_at": "2026-12-23T18:30:00Z", "apps_on": 1, "apps_total": 2, "last_search_at": "2026-12-23T18:10:00Z", "library": {"tracked": 25, "eligible": 17, "gated": 4, "unreleased": 4, "missing_cooldown": 2, "cutoff_cooldown": 1, "upgrade_cooldown": 1},
 "recent": [{"title": "A Movie", "pass": "missing", "app_id": 1, "app_name": "Movies", "app_type": "radarr", "is_4k": false, "searched_at": "2026-12-23T18:10:00Z"}],
 "apps": [{"app_id": 1, "name": "Movies", "type": "radarr", "library": {"tracked": 20, "eligible": 14, "gated": 3, "unreleased": 3, "missing_cooldown": 1, "cutoff_cooldown": 1, "upgrade_cooldown": 1}, "is_4k": false, "enabled": true, "app_enabled": true, "wanted": 20, "eligible": 14, "searched": 40, "cooldown_total": 3, "cooldown_next": [{"title": "A Movie", "pass": "missing", "ready_at": "2026-12-26T18:10:00Z"}],
 "hourly_used": 1, "hourly_cap": 5, "chips": {"sleep_interval_mins": 30, "batch_size": 2, "hourly_cap": 4, "cooldown_days": 14, "post_release_grace_hrs": 6, "upgrade_cooldown_days": 90, "cutoff_enabled": true},
 "last_search_at": "2026-12-23T18:10:00Z", "next_run_at": "2026-12-23T18:40:00Z", "running": false}]}`,
	},
	"GET /api/arr-apps/health":        {Answer: apiExampleHealth},
	"POST /api/arr-apps/health/check": {Answer: apiExampleHealth},

	"GET /api/arr-apps/keep-searching": {
		Answer: `{"apps": [{"app_id": 1, ` + apiExampleKeep + `, "revision": 1, "state": "scheduled", "next_run_at": "2026-12-23T18:40:00Z", "last_finished_at": "2026-12-23T18:10:00Z", "searches_24h": 12, "searches_1h": {"missing": 1, "cutoff": 0, "upgrade": 0},
 "runs": [{"started_at": "2026-12-23T18:09:00Z", "finished_at": "2026-12-23T18:10:00Z", "missing_searched": 1, "upgrades_searched": 0, "code": "searched", "message": "", "titles": ["A Movie"]}]}]}`,
	},
	"GET /api/arr-apps/keep-searching/summary": {
		Answer: `{"apps": [{"app_id": 1, "kind": "radarr", "name": "Movies", "state": "scheduled", "next_run_at": "2026-12-23T18:40:00Z", "hourly_used": 1, "hourly_cap": 5, "missing_total": 40, "upgrade_total": 3, "revision": 2, "since_at": "2026-12-01T10:00:00Z", "reset_allowed": true,
 "stuck_downloads": {"state": "scheduled", "next_run_at": "2026-12-23T18:35:00Z", "last_finished_at": "2026-12-23T18:25:00Z", "dry_run": false, "stuck": 2, "failed_imports": 1, "removed_30d": 5, "would_remove_30d": 0}}]}`,
	},
	"GET /api/arr-apps/{app}/keep-searching/cooldowns": {
		Path: apiAppPath, Query: []apiField{apiListPage, {Name: "page_size", Type: "integer", About: "How many a page, 1 to 100. 20 is the default."}, {Name: "pass", Type: "string", About: "Only titles searched for this reason. Leave it out for all of them.", Values: []string{"missing", "cutoff", "upgrade"}}},
		Answer: `{"items": [{"title": "A Movie", "pass": "missing", "searched_at": "2026-12-23T18:10:00Z", "ready_at": "2027-01-06T18:10:00Z"}], "pagination": {"page": 1, "page_size": 20, "total_items": 42, "total_pages": 3}}`,
		Errors: []apiError{apiPageErrors[0], {400, "INVALID_PASS", "There is no such search."}, apiNoApp},
	},
	"GET /api/arr-apps/{app}/keep-searching/history": {
		Path: apiAppPath, Query: []apiField{apiListPage, {Name: "page_size", Type: "integer", About: "How many a page, 1 to 100. 20 is the default."}},
		Answer: `{"items": [{"title": "A Movie", "pass": "missing", "searched_at": "2026-12-23T18:10:00Z"}], "pagination": {"page": 1, "page_size": 20, "total_items": 42, "total_pages": 3}}`,
		Errors: []apiError{apiPageErrors[0], apiNoApp},
	},
	"GET /api/arr-apps/{app}/keep-searching/runs": {
		Path: apiAppPath, Answer: `{"runs": [{"started_at": "2026-12-23T18:09:00Z", "finished_at": "2026-12-23T18:10:00Z", "missing_searched": 1, "upgrades_searched": 0, "code": "searched", "message": "", "titles": ["A Movie"]}]}`,
		Errors: []apiError{apiNoApp},
	},
	"PUT /api/arr-apps/{app}/keep-searching": {
		Path: apiAppPath, Body: apiKeepSearchingBody, Example: `{"revision": 1, ` + apiExampleKeep + `}`, Answer: `{"saved": true}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_KEEP_SEARCHING", "A setting is missing or out of range. The message says more about the time window."}, apiNoApp, apiSettingsStale, apiNotJSON},
	},
	"POST /api/arr-apps/{app}/keep-searching/run": {Path: apiAppPath, Example: "{}", Answer: `{"queued": true}`, Errors: []apiError{apiBadBody, apiNoApp, apiCannotRun, apiNotJSON}},
	"POST /api/arr-apps/{app}/keep-searching/reset": {
		Path: apiAppPath, Body: []apiField{{Name: "revision", Type: "integer", Required: true, About: "The `revision` from **Get the Keep searching figures**."}}, Example: `{"revision": 2}`, Answer: `{"reset": true}`,
		Errors: []apiError{apiBadBody, apiNoApp, {409, "CONFLICT", "The figures changed since they were read, or a run is going on."}, apiNotJSON},
	},

	"GET /api/arr-apps/stuck-downloads": {
		Answer: `{"apps": [{"app_id": 1, ` + apiExampleStuck + `, "revision": 1, "state": "scheduled", "next_run_at": "2026-12-23T18:40:00Z", "last_finished_at": "2026-12-23T18:30:00Z",
 "runs": [{"started_at": "2026-12-23T18:30:00Z", "finished_at": "2026-12-23T18:30:01Z", "checked": 2, "struck": 1, "removed": 0, "failed_imports": 0, "code": "checked", "message": ""}],
 "items": [{"title": "A.Movie.2026.1080p", "strikes": 1, "failed_import": false, "note": "The download is stalled", "first_seen_at": "2026-12-23T16:00:00Z", "checked_at": "2026-12-23T18:30:00Z", "name": "A Movie", "detail": "2026", "poster_url": "/api/discover/images?…"}],
 "removals": [{"title": "Another.Movie.2025.1080p", "reason": "stalled", "outcome": "would_remove", "strikes": 3, "occurred_at": "2026-12-22T10:00:00Z", "note": "The download is stalled", "name": "Another Movie", "detail": "2025", "poster_url": "/api/discover/images?…"}]}]}`,
	},
	"GET /api/arr-apps/{app}/stuck-downloads/removals": {
		Path: apiAppPath, Query: []apiField{apiListPage, {Name: "page_size", Type: "integer", About: "How many a page, 1 to 100. 20 is the default."}},
		Answer: `{"items": [{"title": "Another.Movie.2025.1080p", "reason": "stalled", "outcome": "would_remove", "strikes": 3, "occurred_at": "2026-12-22T10:00:00Z", "note": "The download is stalled", "name": "Another Movie", "detail": "2025", "poster_url": "/api/discover/images?…"}], "pagination": {"page": 1, "page_size": 20, "total_items": 42, "total_pages": 3}}`,
		Errors: []apiError{apiPageErrors[0], apiNoApp},
	},
	"GET /api/arr-apps/{app}/stuck-downloads/runs": {
		Path: apiAppPath, Answer: `{"runs": [{"started_at": "2026-12-23T18:30:00Z", "finished_at": "2026-12-23T18:30:01Z", "checked": 2, "struck": 1, "removed": 0, "failed_imports": 0, "code": "checked", "message": ""}]}`,
		Errors: []apiError{apiNoApp},
	},
	"PUT /api/arr-apps/{app}/stuck-downloads": {
		Path: apiAppPath, Body: apiStuckBody, Example: `{"revision": 1, ` + apiExampleStuck + `}`, Answer: `{"saved": true}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_STUCK_DOWNLOADS", "A setting or the revision is missing or out of range."}, apiNoApp, apiSettingsStale, apiNotJSON},
	},
	"POST /api/arr-apps/{app}/stuck-downloads/run": {Path: apiAppPath, Example: "{}", Answer: `{"queued": true}`, Errors: []apiError{apiBadBody, apiNoApp, apiCannotRun, apiNotJSON}},
}

func arrKinds() []string {
	kinds := make([]string, len(arrModules))
	for i, m := range arrModules {
		kinds[i] = m.Definition.ID
	}
	return kinds
}
