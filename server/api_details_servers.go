package main

import (
	"slices"
)

const (
	apiExampleServer = `"id": 1, "server_nickname": "Home", "server_name": "HOMESERVER", "service_type": "plex", "url": "http://192.168.1.20:32400", "public_url": "", "is_active": true,
 "cache_images": true, "color": "#e5a00d", "provider_enabled": true, "effective_active": true, "has_api_key": true, "last_version": "1.43.0", "version_check": "tested",
 "last_sync_at": "2026-12-23T04:00:00Z", "last_status": true, "last_status_check": "2026-12-23T18:29:00Z", "created_at": "2026-11-01T10:00:00Z", "updated_at": "2026-12-23T04:00:00Z",
 "revision": 14, "overseerr_enabled": false, "overseerr_url": "", "has_overseerr_api_key": false`
	apiExampleCapacity = `"member_capacity": {"members": 42, "limit": 100, "home_members": 3, "home_limit": 15, "state": "open", "home_state": "open"}`
	apiExampleInfo     = `"server": {"name": "HOMESERVER", "version": "1.43.0"}`

	apiExampleNightly = `"server_id": 1, "server_name": "Home", "enabled": true, "update_level": "show", "update_strategy": "next", "on_play": true, "on_new_episodes": true, "nightly": true,
 "nightly_time": "02:00", "skip_label": "AL_IGNORE", "revision": 3, "state": "idle", "next_run_at": "2026-12-24T01:00:00Z", "last_started_at": "2026-12-23T01:00:00Z",
 "last_finished_at": "2026-12-23T01:02:10Z", "last_code": "finished"`
)

// Fields and errors that several endpoints about media servers share.
var (
	apiServerPath    = []apiField{{Name: "server", Type: "integer", Required: true, About: "The server's `id`."}}
	apiMediaService  = []apiField{{Name: "provider", Type: "string", Required: true, About: "The kind of server, such as `plex` or `jellyfin`. **List media services** has them as `id`."}}
	apiExpectServer  = apiField{Name: "expected_server_revision", Type: "integer", About: "The server's `revision` you read. The body can be left out altogether; if it is sent, this is required and the call is refused when the server changed since."}
	apiNoServer      = apiError{404, "NOT_FOUND", "There is no such server."}
	apiNoService     = apiError{404, "UNKNOWN_PROVIDER", "MUM doesn't support that kind of server."}
	apiServerChanged = apiError{409, "CONFLICT", "The server changed since it was read. Read it again."}
	apiBadRevision   = apiError{400, "INVALID_REVISION", "A body was sent without a valid `expected_server_revision`."}
	apiNoStatistics  = []apiError{apiNoServer, {409, "STATISTICS_UNSUPPORTED", "This kind of server doesn't report them."}, {409, "SERVER_INACTIVE", "The server or its media service is turned off."},
		{502, "STATISTICS_UNAVAILABLE", "The server couldn't be reached or didn't return them. Plex needs a Plex Pass."}, {503, "STATISTICS_BUSY", "Too many statistics are being read. Try again in a second."}}

	apiServerFields = []apiField{
		{Name: "server_nickname", Type: "string", About: "The name shown in MUM, up to 100 characters: letters, numbers, spaces, hyphens, underscores and plus signs. Required for a new server."},
		{Name: "service_type", Type: "string", About: "The kind of server, such as `plex`. It can't be changed later. Required for a new server unless it is in the address."},
		{Name: "url", Type: "string", About: "The address MUM uses to reach the server. Required for a new server."},
		{Name: "api_key", Type: "string", About: "The server's key or token. It is never shown again."},
		{Name: "public_url", Type: "string", About: "The address people use to open the server."},
		{Name: "is_active", Type: "boolean", About: "Whether MUM uses the server. A new server is on unless this is `false`."},
		{Name: "color", Type: "string", About: "The server's colour, such as `#e5a00d`, or empty for the default."},
		{Name: "overseerr_enabled", Type: "boolean", About: "Connects an Overseerr to the server. Plex only; the connection is tested before it is saved."},
		{Name: "overseerr_url", Type: "string", About: "Overseerr's address."},
		{Name: "overseerr_api_key", Type: "string", About: "Overseerr's API key. Leaving it out or empty keeps the saved one."},
	}
	apiSaveServerErrors = []apiError{apiBadBody, {400, "INVALID_SERVER", "The name, an address or the key is missing or isn't valid."}, {400, "INVALID_SERVER_NICKNAME", "The name has other characters than allowed, or no letter or number."},
		{400, "INVALID_SERVER_COLOR", "The colour isn't six hexadecimal digits after a `#`."}, {400, "INVALID_OVERSEERR", "Overseerr's address or key isn't valid."},
		{409, "SERVER_NICKNAME_CONFLICT", "Another server of this kind has a name that is too alike."}, apiNotJSON,
		{422, "UNSUPPORTED_INTEGRATION", "Overseerr only works with Plex servers."}, {502, "OVERSEERR_UNAVAILABLE", "Overseerr couldn't be reached or refused the key."}}
	apiSyncErrors = []apiError{apiBadBody, apiBadRevision, apiNoServer, {409, "CONFLICT", "The server or its media service is turned off, or the server changed since it was read."},
		{409, "SYNC_BUSY", "Another sync is running."}, apiNotJSON, {502, "SYNC_FAILED", "The server couldn't be read. What MUM had saved is kept."}}

	apiRefreshSettings = []apiField{
		{Name: "users_interval_hours", Type: "integer", Required: true, About: "Hours between reading the users, 1 to 8760."},
		{Name: "libraries_interval_hours", Type: "integer", Required: true, About: "Hours between reading the libraries, 1 to 8760."},
		{Name: "users_on_startup", Type: "boolean", Required: true, About: "Also reads the users when MUM starts."},
		{Name: "libraries_on_startup", Type: "boolean", Required: true, About: "Also reads the libraries when MUM starts."},
		{Name: "include_episodes_and_tracks", Type: "boolean", Required: true, About: "Also reads every show's episodes, album's tracks and series' books. It takes longer."},
	}
	apiPlexProofPath = []apiField{{Name: "authorization", Type: "string", Required: true, About: "The `id` you got when starting."}}
	apiPlexNoReply   = apiError{502, "PLEX_AUTHORIZATION_UNAVAILABLE", "Plex couldn't be asked, or its answer couldn't be used."}
	apiPlexStale     = apiError{409, "CONFLICT", "It was already used, failed or ended, or Plex is turned off. Start again."}
	apiNotMyProof    = apiError{403, "FORBIDDEN", "The browser's cookie from starting is missing, or this belongs to someone else."}
)

func apiSyncDetail(scope, counts string) apiDetail {
	return apiDetail{Path: apiServerPath, Body: []apiField{apiExpectServer}, Example: `{"expected_server_revision": 14}`,
		Answer: `{"server_id": 1, "source_revision": 14, "revision": 15, "scope": "` + scope + `", ` + counts + `}`, Errors: apiSyncErrors}
}

var apiServerDetails = map[string]apiDetail{
	"GET /api/providers": {Answer: `[{"id": "plex", "name": "Plex", "description": "Plex Media Server", "tested_version": "1.43.0", "enabled": true, "server_count": 1,
 "capabilities": ["auth.api_key", "server.test", "libraries.read", "users.sync"], "features": [{"key": "users.invites", "supported": true}, {"key": "extras.overseerr", "supported": true}]}]`},
	"POST /api/providers/{provider}/enable":  {Path: apiMediaService, Answer: `{"id": "plex", "enabled": true}`, Errors: []apiError{apiNoService}},
	"POST /api/providers/{provider}/disable": {Path: apiMediaService, Answer: `{"id": "plex", "enabled": false}`, Errors: []apiError{apiNoService}},
	"GET /api/providers/{provider}/servers":  {Path: apiMediaService, Answer: `[{` + apiExampleServer + `, ` + apiExampleCapacity + `}]`, Errors: []apiError{apiNoService}},
	"POST /api/providers/{provider}/servers": {
		Path: apiMediaService, Body: slices.DeleteFunc(slices.Clone(apiServerFields), func(f apiField) bool { return f.Name == "service_type" }),
		Example: `{"server_nickname": "Home", "url": "http://192.168.1.20:32400", "api_key": "the server's token"}`,
		Status:  201, Answer: `{` + apiExampleServer + `}`,
		Errors: append(slices.Clone(apiSaveServerErrors), apiError{400, "PROVIDER_MISMATCH", "The body names another kind of server than the address."}),
	},
	"POST /api/providers/{provider}/test-connection": {
		Path: apiMediaService,
		Body: []apiField{{Name: "url", Type: "string", Required: true, About: "The server's address."}, {Name: "api_key", Type: "string", Required: true, About: "Its key or token."},
			{Name: "overseerr_enabled", Type: "boolean", About: "Also tests an Overseerr. Its result comes back as `overseerr`, which is left out otherwise."},
			{Name: "overseerr_url", Type: "string", About: "Overseerr's address."}, {Name: "overseerr_api_key", Type: "string", About: "Overseerr's API key."}},
		Example: `{"url": "http://192.168.1.20:32400", "api_key": "the server's token", "overseerr_enabled": true, "overseerr_url": "http://192.168.1.20:5055", "overseerr_api_key": "Overseerr's key"}`,
		Answer: `{"success": true, "message": "Connected to HOMESERVER", ` + apiExampleInfo + `,
 "overseerr": {"success": true, "message": "Connected to Overseerr v1.34.0; 42 users visible", "linked_users": []}}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_SERVER", "The kind of server, the address or the key isn't valid."}, apiNotJSON, {502, "UPSTREAM_FAILED", "The server couldn't be reached or refused the key. The message says why."}},
	},
	"GET /api/servers": {
		Query:  []apiField{{Name: "service_type", Type: "string", About: "Only servers of this kind."}, {Name: "active_only", Type: "boolean", About: "`true` leaves out servers that are turned off."}},
		Answer: `[{` + apiExampleServer + `, ` + apiExampleCapacity + `}]`,
	},
	"POST /api/servers": {
		Body: apiServerFields, Example: `{"server_nickname": "Home", "service_type": "plex", "url": "http://192.168.1.20:32400", "api_key": "the server's token"}`,
		Status: 201, Answer: `{` + apiExampleServer + `}`, Errors: apiSaveServerErrors,
	},
	"GET /api/servers/{server}": {Path: apiServerPath, Answer: `{` + apiExampleServer + `, ` + apiExampleCapacity + `}`, Errors: []apiError{apiNoServer}},
	"PATCH /api/servers/{server}": {
		Path: apiServerPath, Body: append(slices.Clone(apiServerFields), apiField{Name: "revision", Type: "integer", About: "The `revision` you read. The change is refused if the server changed since."}),
		Example: `{"server_nickname": "Living room", "revision": 14}`, Answer: `{` + apiExampleServer + `}`,
		Errors: append(slices.Clone(apiSaveServerErrors), apiError{400, "IMMUTABLE_PROVIDER", "A server's kind can't be changed. Add another server."}, apiNoServer, apiServerChanged),
	},
	"DELETE /api/servers/{server}": {Path: apiServerPath, Answer: `{"success": true}`, Errors: []apiError{apiNoServer, {409, "CONFLICT", "MUM still has accounts, libraries, history, logs or invites for the server, or a plan includes it. Turn it off instead."}}},
	"POST /api/servers/{server}/test-connection": {
		Path: apiServerPath, Body: []apiField{apiExpectServer}, Example: `{"expected_server_revision": 14}`,
		Answer: `{"success": true, ` + apiExampleInfo + `, "server_id": 1, "revision": 14, "checked_at": "2026-12-23T18:30:00Z"}`,
		Errors: []apiError{apiBadBody, apiBadRevision, apiNoServer, apiServerChanged, apiNotJSON, {502, "UPSTREAM_FAILED", "The server couldn't be reached or refused the key. The message says why."}},
	},
	"GET /api/servers/{server}/accounts": {
		Path: apiServerPath,
		Query: []apiField{
			{Name: "records", Type: "string", About: "Whose plays are counted: MUM's own, the history imported from the server, or both, which is the default.", Values: []string{"all", "mum", "server"}},
			{Name: "search", Type: "string", About: "Part of a username or email, up to 200 characters."},
			{Name: "sort", Type: "string", About: "The order. `username_asc` is the default.", Values: []string{"username_asc", "username_desc", "email_asc", "email_desc", "last_streamed_asc", "last_streamed_desc",
				"last_played_asc", "last_played_desc", "plays_asc", "plays_desc", "watch_asc", "watch_desc", "last_ip_asc", "last_ip_desc", "last_platform_asc", "last_platform_desc", "last_player_asc", "last_player_desc",
				"libraries_asc", "libraries_desc", "expires_asc", "expires_desc"}},
			{Name: "page", Type: "integer", About: "The page, from 1."}, {Name: "page_size", Type: "integer", About: "How many a page, 1 to 200. 100 is the default."},
		},
		Answer: `{"server_id": 1, "server_name": "Home", "service_type": "plex", "live": true, "records": "all", "items": [{"uuid": "` + apiExampleService + `", "username": "alex", "duplicate_username": false,
 "email": "alex@example.com", "is_active": true, "access_expires_at": null, "access_state": null, "plays": 120, "watch_seconds": 432000, "last_streamed_at": "2026-12-22T21:10:00Z",
 "last_played": {"title": "The Pilot", "parent_title": "A Show", "media_type": "episode", "source": "mum", "poster_url": "/api/activity/history-images/…", "link": {"library_id": 2, "media_id": 310, "episode_id": 4412}},
 "last_ip": "203.0.113.7", "last_platform": "Chrome", "last_player": "Living room", "linked_profile": {"uuid": "` + apiExamplePerson + `", "name": "alex", "display_name": "Alex"},
 "libraries": ["Movies", "TV Shows"], "has_all_libraries": false, "library_policy_known": true, "created_at": "2026-12-01T18:30:00Z", "service_join_date": null,
 "mum_last_login_at": "2026-12-23T08:00:00Z", "notes": null, "badges": [], "avatar_url": "/api/service-avatars/…"}], "page": 1, "page_size": 100, "total_items": 42, "total_pages": 1}`,
		Errors: []apiError{{400, "INVALID_SERVER_ACCOUNTS_QUERY", "One of the choices isn't valid, or isn't one of these."}, apiNoServer},
	},
	"GET /api/servers/{server}/accounts/lookup": {
		Sometimes: []apiField{{Name: "matches", About: "A list of the accounts, when several share the username. The other fields are then missing."}},
		Path:      apiServerPath,
		Query:     []apiField{{Name: "username", Type: "string", Required: true, About: "The exact username."}, {Name: "id", Type: "string", About: "The account's UUID, to pick one when several share the username."}},
		Answer:    `{"uuid": "` + apiExampleService + `", "username": "alex", "email": "alex@example.com", "external_id": "1234567"}`,
		Errors:    []apiError{{400, "INVALID_USERNAME", "The username is missing or too long, or the UUID isn't valid."}, {404, "NOT_FOUND", "The server has no such account."}, {422, "TOO_MANY_MATCHES", "More than 100 accounts have this username."}},
	},
	"GET /api/servers/{server}/uptime": {
		Path: apiServerPath, Query: []apiField{{Name: "range", Type: "string", About: "How far back. `24h` is the default. `hours` always covers the last 90 days.", Values: []string{"24h", "7d", "30d"}}},
		Answer: `{"server_id": 1, "generated_at": "2026-12-23T18:30:00Z", "range": "24h", "monitored": true, "live_connection": true, "first_check_at": "2026-11-01T10:00:00Z",
 "current": {"online": true, "checked_at": "2026-12-23T18:29:00Z", "socket_state": "connected"},
 "hours": [{"hour": "2026-12-23T18:00:00Z", "checks": 30, "up": 29, "response_avg_ms": 12, "response_max_ms": 80}],
 "socket": [{"state": "connected", "from": "2026-12-23T04:00:00Z", "to": null}],
 "points": [{"at": "2026-12-23T18:29:00Z", "checks": 1, "up": 1, "response_avg_ms": 11, "response_max_ms": 11}],
 "summary": {"availability": 99.9, "response_avg_ms": 12, "downtimes": 1, "downtime_seconds": 60, "socket_uptime": 100},
 "downtimes": [{"kind": "server", "started_at": "2026-12-23T18:10:00Z", "ended_at": "2026-12-23T18:11:00Z", "seconds": 60}]}`,
		Errors: []apiError{{400, "INVALID_RANGE", "The range isn't one of these."}, apiNoServer},
	},
	"GET /api/servers/uptime-summary": {Answer: `{"generated_at": "2026-12-23T18:30:00Z", "hours": 24, "servers": [{"server_id": 1, "hours": [{"hour": "2026-12-23T18:00:00Z", "checks": 30, "up": 29}]}]}`},
	"GET /api/servers/{server}/statistics/host": {
		Path: apiServerPath, Query: []apiField{{Name: "range", Type: "string", About: "How far back. `1h` is the default.", Values: []string{"1h", "24h", "7d", "14d"}}},
		Answer: `{"server_id": 3, "generated_at": "2026-12-23T18:30:00Z", "range": "1h", "resolution_secs": 2,
 "host": {"os": "Linux", "arch": "x86_64", "deployment": "docker", "version": "0.14.0", "cores": 8, "physical_cores": 4, "ram": 34359738368, "uptime_secs": 86400},
 "disks": [{"label": "/media", "filesystem": "ext4", "categories": ["Library"], "total": 8000000000000, "used": 5000000000000, "available": 3000000000000, "bytes_per_day": 1500000000, "days_until_full": 2000}],
 "acceleration": {"mode": "auto", "backend": "vaapi", "session_cap": 4, "sessions_in_use": 1, "devices": ["Intel UHD 770"], "encoders": ["hevc_vaapi"]},
 "samples": [{"at": "2026-12-23T18:29:58Z", "cpu_total": 12.5, "cpu_server": 1.2, "cpu_transcode": 8, "cpu_preview": null, "cpu_skips": null, "gpu": 20, "mem_used": 12000000000, "mem_total": 34359738368,
 "mem_server": 900000000, "net_rx": 1000, "net_tx": 2000000, "sessions": 1, "transcodes": 1}]}`,
		Errors: append([]apiError{{400, "INVALID_RANGE", "The range isn't one of these."}}, apiNoStatistics...),
	},
	"GET /api/servers/{server}/statistics/resources": {
		Path: apiServerPath, Answer: `{"server_id": 1, "generated_at": "2026-12-23T18:30:00Z", "samples": [{"at": "2026-12-23T18:29:58Z", "host_cpu": 12.5, "process_cpu": 3.1, "host_memory": 45.2, "process_memory": 2.4}]}`,
		Errors: apiNoStatistics,
	},
	"GET /api/servers/{server}/statistics/bandwidth": {
		Path: apiServerPath,
		Query: []apiField{{Name: "timespan", Type: "string", About: "How long each reading covers. `seconds` is the default.", Values: []string{"seconds", "hours", "days", "weeks", "months"}},
			{Name: "since", Type: "string", About: "Only readings after this time, such as `2026-12-23T00:00:00Z`."}},
		Answer: `{"server_id": 1, "timespan": "seconds", "generated_at": "2026-12-23T18:30:00Z", "samples": [{"at": "2026-12-23T18:29:58Z", "bytes": 1250000, "lan": false, "account_id": "1234567", "device_id": "12"}],
 "accounts": [{"id": "1234567", "name": "alex"}], "devices": [{"id": "12", "name": "Living room"}]}`,
		Errors: append([]apiError{{400, "INVALID_TIMESPAN", "The timespan isn't one of these."}, {400, "INVALID_SINCE", "`since` isn't a time in the past."}}, apiNoStatistics...),
	},
	"POST /api/servers/{server}/overseerr/requests/{request}/{action}": {
		Path: append(slices.Clone(apiServerPath), apiField{Name: "request", Type: "integer", Required: true, About: "The request's ID in Overseerr."},
			apiField{Name: "action", Type: "string", Required: true, About: "What to decide.", Values: []string{"approve", "decline"}}),
		Answer: `{"request_id": 41, "status": 2, "outcome": "approved"}`,
		Errors: []apiError{{400, "INVALID_OVERSEERR_ACTION", "The request's ID or the action isn't valid."}, apiNoServer, {409, "CONFLICT", "The server has no Overseerr."},
			{409, "OVERSEERR_USER_NOT_LINKED", "Nobody linked in MUM made this request."}, {409, "OVERSEERR_REQUEST_NOT_PENDING", "It was already decided the other way."},
			{409, "OVERSEERR_ACTION_NOT_VERIFIED", "Overseerr answered, but the request didn't change."}, {502, "OVERSEERR_UNAVAILABLE", "Overseerr couldn't be reached or refused the key."},
			{503, "OVERSEERR_OUTCOME_UNCERTAIN", "Overseerr didn't answer, so the change may have been made. Look before trying again."}},
	},

	"POST /api/plex/authorizations": {
		Example: "{}", Status: 201,
		Answer: `{"id": "` + apiExampleAttempt + `", "status": "pending", "expires_at": "2026-12-23T18:45:00Z", "revision": 2, "authorization_url": "https://app.plex.tv/auth#?…"}`,
		Errors: []apiError{apiBadBody, {409, "CONFLICT", "Plex is turned off."}, apiNotJSON, apiManyPlex, apiPlexNoReply, apiShuttingDown},
	},
	"POST /api/plex/authorizations/{authorization}/poll": {
		Path: apiPlexProofPath, Example: "{}",
		Answer: `{"id": "` + apiExampleAttempt + `", "status": "verified", "expires_at": "2026-12-23T18:45:00Z", "revision": 4, "account": {"id": "1234567", "username": "alex"}}`,
		Errors: []apiError{apiBadBody, apiNotMyProof, apiPlexStale, apiNotJSON, apiManyPlex, apiPlexNoReply, apiShuttingDown},
	},
	"POST /api/plex/authorizations/{authorization}/confirm": {
		Path: apiPlexProofPath, Body: []apiField{{Name: "expected_account_id", Type: "string", Required: true, About: "The Plex account's `id` you were shown."}}, Example: `{"expected_account_id": "1234567"}`,
		Answer: `{"account_id": "1234567", "username": "alex", "linked": 1}`,
		Errors: []apiError{apiBadBody, apiNotMyProof, {403, "PLEX_ACCOUNT_NOT_ON_SERVER", "The Plex account isn't on any of MUM's Plex servers."}, apiPlexStale, apiClaimed, apiNotJSON, apiPlexNoReply,
			{503, "PLEX_MEMBERSHIP_UNKNOWN", "Plex couldn't be asked about the account's access. Try again shortly."}},
	},

	"GET /api/sync/status":                      {Answer: `{"is_syncing": true, "started_at": "2026-12-23T18:30:00Z", "started_by": 1, "started_by_username": "owner", "progress": {"current_server": 1, "total_servers": 2, "current_server_name": "Home"}}`},
	"POST /api/servers/{server}/sync":           apiSyncDetail("all", `"libraries": 4, "users": 42, "added": 1, "updated": 2, "removed": 0`),
	"POST /api/servers/{server}/sync-users":     apiSyncDetail("users", `"libraries": 0, "users": 42, "added": 1, "updated": 2, "removed": 0`),
	"POST /api/servers/{server}/sync-libraries": apiSyncDetail("libraries", `"libraries": 4, "users": 0, "added": 0, "updated": 0, "removed": 0`),
	"POST /api/servers/{server}/refresh-libraries": {
		Path: apiServerPath, Body: []apiField{{Name: "include_episodes_and_tracks", Type: "boolean", Required: true, About: "Also reads every show's episodes, album's tracks and series' books. It takes longer."}},
		Example: `{"include_episodes_and_tracks": false}`, Status: 202, Answer: `{"server_id": 1, "include_episodes_and_tracks": false}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_REFRESH_REQUEST", "`include_episodes_and_tracks` is missing."}, {400, "CHILDREN_UNSUPPORTED", "The server has no episodes, tracks or books."}, apiNoServer,
			{409, "LIBRARIES_UNSUPPORTED", "The server has no libraries."}, {409, "SERVER_INACTIVE", "The server or its media service is turned off."}, {409, "REFRESH_RUNNING", "Its libraries are already being read."}, apiNotJSON},
	},
	"GET /api/servers/{server}/refresh-settings": {
		Path: apiServerPath, Answer: `{"revision": 2, "server_revision": 5, "users_interval_hours": 12, "libraries_interval_hours": 24, "users_on_startup": true, "libraries_on_startup": false, "include_episodes_and_tracks": false}`,
		Errors: []apiError{apiNoServer},
	},
	"PUT /api/servers/{server}/refresh-settings": {
		Path: apiServerPath, Body: append([]apiField{apiSavedRev, {Name: "server_revision", Type: "integer", Required: true, About: "The `server_revision` you read."}}, apiRefreshSettings...),
		Example: `{"revision": 2, "server_revision": 5, "users_interval_hours": 12, "libraries_interval_hours": 24, "users_on_startup": true, "libraries_on_startup": false, "include_episodes_and_tracks": false}`,
		Answer:  `{"revision": 3}`, Errors: []apiError{apiBadBody, {400, "INVALID_REFRESH_SETTINGS", "A setting is missing or out of range."}, apiNoServer, {409, "CONFLICT", "The schedule or the server changed since it was read. Read it again."}, apiNotJSON},
	},
	"GET /api/servers/{server}/refresh-runs": {
		Sometimes: []apiField{{Name: "runs.entries.detail", About: "More about the entry."}, {Name: "runs.entries.items", About: "The titles or people that changed."}, {Name: "runs.entries.items.note", About: "More about the change."}},
		Path:      apiServerPath, Query: []apiField{{Name: "scope", Type: "string", Required: true, About: "Which of the two schedules.", Values: []string{"users", "libraries"}}},
		Answer: `{"server_id": 1, "scope": "libraries", "runs": [{"id": 88, "started_at": "2026-12-23T04:00:00Z", "finished_at": "2026-12-23T04:01:12Z", "outcome": "succeeded",
 "entries": [{"level": "success", "message": "Library list refreshed: 4 libraries"}, {"level": "success", "message": "Movies refreshed", "detail": "1 added", "items": [{"title": "A Movie", "change": "added", "item_id": 310, "library_id": 2, "poster_url": "/api/libraries/…"}]}]}]}`,
		Errors: []apiError{{400, "INVALID_TASK_QUERY", "`scope` is missing or isn't one of these."}, apiNoServer},
	},

	"GET /api/settings/auto-languages": {Answer: `{"servers": [{` + apiExampleNightly + `}]}`, Errors: []apiError{{400, "INVALID_AUTO_LANGUAGES", "This address takes no choices."}}},
	"GET /api/servers/{server}/auto-languages": {
		Path: apiServerPath, Answer: `{` + apiExampleNightly + `, "changes": [{"occurred_at": "2026-12-22T21:10:00Z", "trigger": "play", "show": "A Show", "user": "alex", "audio": "Japanese (AAC Stereo)", "subtitles": "English (SRT)", "updated": 12}]}`,
		Errors: []apiError{{404, "NOT_FOUND", "There is no such Plex server."}},
	},
	"PUT /api/servers/{server}/auto-languages": {
		Path: apiServerPath,
		Body: []apiField{{Name: "revision", Type: "integer", Required: true, About: "The `revision` you read, or `0` if it was never saved."}, {Name: "enabled", Type: "boolean", Required: true, About: "Turns Auto Languages on for the server."},
			{Name: "update_level", Type: "string", Required: true, About: "How far a choice is carried over.", Values: []string{"show", "season"}},
			{Name: "update_strategy", Type: "string", Required: true, About: "`next` changes only the episodes after the one played, `all` changes every episode.", Values: []string{"next", "all"}},
			{Name: "on_play", Type: "boolean", Required: true, About: "Carries a choice over when an episode is played."}, {Name: "on_new_episodes", Type: "boolean", Required: true, About: "Sets new episodes when they are added."},
			{Name: "nightly", Type: "boolean", Required: true, About: "Also checks every night."}, {Name: "nightly_time", Type: "string", Required: true, About: "When, such as `02:00`, in the time zone of the machine MUM runs on."},
			{Name: "skip_label", Type: "string", Required: true, About: "Shows with this Plex label are left alone. Up to 100 characters; empty skips none."}},
		Example: `{"revision": 3, "enabled": true, "update_level": "show", "update_strategy": "next", "on_play": true, "on_new_episodes": true, "nightly": true, "nightly_time": "02:00", "skip_label": "AL_IGNORE"}`,
		Answer:  `{"revision": 4}`,
		Errors:  []apiError{apiBadBody, {400, "INVALID_AUTO_LANGUAGES", "A setting is missing or isn't valid."}, {404, "NOT_FOUND", "There is no such Plex server."}, {409, "CONFLICT", "The settings changed since they were read. Read them again."}, apiNotJSON},
	},
	"POST /api/servers/{server}/auto-languages/run": {
		Path: apiServerPath, Example: "{}", Answer: `{"queued": true}`,
		Errors: []apiError{apiBadBody, {409, "CONFLICT", "Auto Languages is off for this server, a check is already running, or this isn't an active Plex server."}, apiNotJSON},
	},
}
