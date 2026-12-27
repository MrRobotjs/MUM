package main

import (
	"slices"
	"strings"
)

const (
	apiExampleWatched = `{"observation_source": "ws", "server_id": "1", "provider": "plex", "observed_at": "2026-12-23T18:29:58Z", "age_seconds": 2, "freshness": "fresh", "pending": "none", "last_result": "fresh"`
	apiExampleStream  = `"id": "9051", "server_id": "1", "service_uuid": "` + apiExampleService + `", "service_username": "alex", "item_id": "4412", "media_type": "Episode", "title": "The Pilot", "first_observed_at": "2026-12-23T18:00:00Z",
 "last_observed_at": "2026-12-23T18:29:58Z", "paused": false, "position_ticks": "18000000000", "duration_ticks": "27000000000", "parent_title": "A Show", "owner_uuid": "` + apiExamplePerson + `", "owner_name": "alex"`
	apiExampleNow = `{` + apiExampleStream + `, "ended_observation_at": null, "end_reason": null, "link": {"library_id": 2, "media_id": 310, "episode_id": 4412},
 "display": {"state": "playing", "raw_data_json": "{…}", "media_duration": 2700000, "media_bitrate": 6900, "media_height": 1080, "media_audio_channels": 6, "media_audio_codec": "eac3", "media_video_codec": "hevc", "media_video_resolution": "1080p",
 "media_container": "mkv", "library_name": "TV Shows", "year": "2026", "edition": "", "player_title": "Living room", "player_platform": "Chrome", "product": "Plex Web", "quality_detail": "Original (6.9 Mbps)", "stream_detail": "Transcode",
 "container_detail": "Converting (MKV → MPEGTS)", "video_detail": "Direct Stream (HEVC 1080p)", "audio_detail": "Transcode (English (EAC3 5.1) → MP3 Stereo)", "subtitle_detail": "None", "location_detail": "LAN: 192.168.1.30", "location_ip": "192.168.1.30",
 "location_type_calc": "LAN", "bandwidth_detail": "12.4 Mbps", "bitrate_calc": 12400000, "is_transcode_calc": true, "transcode_speed": 2.5, "transcode_throttled": true, "thumb_url": "/api/activity/images/9051?…", "is_public_ip": false,
 "parent_title": "Season 1", "grandparent_title": "A Show", "profile_name": "", "user_avatar_url": "/api/activity/avatars/9051?…", "media_path": "/media/tv/a-show-s01e01.mkv"}}`
	apiExampleNowOwn = `{"id": "9051", "server_id": "1", "service_uuid": "` + apiExampleService + `", "item_id": "4412", "media_type": "Episode", "title": "The Pilot", "first_observed_at": "2026-12-23T18:00:00Z", "last_observed_at": "2026-12-23T18:29:58Z",
 "ended_observation_at": null, "end_reason": null, "paused": false, "position_ticks": "18000000000", "duration_ticks": "27000000000"}`
	apiExampleRecorded = `{` + apiExampleStream + `, "ended_observation_at": "2026-12-23T18:30:00Z", "end_reason": "not_observed", "library_name": "TV Shows", "client": "Plex Web", "poster_url": "/api/activity/history-images/9051?…"}`
	apiExampleCounts   = `"recorded_observations": "120", "ended_observations": "119", "retained_current_observations": "1", "fresh_current_observations": "1"`
	apiExampleTimeline = `{"source": "mum", "from_tautulli": false, "id": "mum-9051", "server_id": "1", "service_uuid": "` + apiExampleService + `", "media_type": "episode", "title": "The Pilot", "parent_title": "A Show", "library_name": "TV Shows", "played_at": "2026-12-22T21:10:00Z",
 "client": "Plex Web", "play_method": "direct_play", "position_ticks": "27000000000", "duration_ticks": "27000000000", "platform": "Chrome", "player": "Living room", "ip_address": "203.0.113.7", "stopped_at": "2026-12-22T21:55:00Z", "paused_seconds": "60",
 "watched_seconds": "2640", "in_progress": false, "listened_seconds": null, "person_uuid": "` + apiExamplePerson + `", "person_name": "alex", "link": {"library_id": 2, "media_id": 310, "episode_id": 4412}, "poster_url": "/api/activity/history-images/9051?…"}`
	apiTautulliReading = `{"server_id": 1, "state": "reading", "source": "connection", "error_code": null, "progress": {"step": "waiting", "done": 0, "total": null, "seconds": 0}, "summary": null}`
	apiTautulliReady   = `{"server_id": 1, "state": "ready", "source": "connection", "error_code": null, "progress": null, "summary": {"plays": 18240, "people": 23, "unknown_people": 2, "oldest_play": "2019-03-02T19:00:00Z", "newest_play": "2026-12-23T17:00:00Z",
 "new_plays": 8740, "updated_plays": 6400, "already_stored": 0, "already_recorded": 3100, "skipped": 4, "other_servers": false}}`
	apiExampleShownServer = `[{"server_id": "1", "name": "Home", "service_type": "plex", "live": true, "history": true}]`
	apiExampleGroup       = `"plays": {"movies": 1, "tv": 3}, "seconds": {"movies": 3600, "tv": 9000}`
	apiExampleMethods     = `"plays": {"direct_play": 3, "transcode": 1}, "seconds": {"direct_play": 9000, "transcode": 3600}`
)

// Fields and errors that several endpoints about watching share.
var (
	apiPersonPath   = []apiField{{Name: "identity", Type: "string", Required: true, About: "The UUID of a MUM account or of an account on a media server."}}
	apiScope        = apiField{Name: "scope", Type: "string", About: "`own`, the default, shows what the caller watched. `all` shows everyone and needs an administrator.", Values: []string{"own", "all"}}
	apiWhichServer  = apiField{Name: "server", Type: "integer", About: "Only this server."}
	apiNoPerson     = apiError{404, "NOT_FOUND", "There is no such person."}
	apiHidden       = apiError{403, "FORBIDDEN", "Only administrators can see other people's plays."}
	apiBadActivity  = apiError{400, "INVALID_ACTIVITY_QUERY", "One of the choices isn't valid, or isn't one of these."}
	apiBadSummary   = apiError{400, "INVALID_ACTIVITY_SUMMARY_QUERY", "One of the choices isn't valid, or isn't one of these."}
	apiBadTimeline  = apiError{400, "INVALID_TIMELINE_QUERY", "One of the choices isn't valid, or isn't one of these."}
	apiBadGraph     = apiError{400, "INVALID_GRAPH_QUERY", "One of the choices isn't valid, or isn't one of these."}
	apiBadImport    = apiError{400, "INVALID_HISTORY_IMPORT", "The person or the server isn't valid."}
	apiNoImport     = apiError{409, "HISTORY_UNAVAILABLE", "The server keeps no history MUM can import, is turned off or has no key."}
	apiImportBusy   = apiError{409, "HISTORY_RUNNING", "The server's history is already being imported."}
	apiNoTautulli   = apiError{409, "HISTORY_UNAVAILABLE", "The server isn't a Plex server, is turned off or has no key."}
	apiTautulliBusy = apiError{409, "TAUTULLI_BUSY", "Another Tautulli history is being read."}
	apiPlayIDs      = []apiField{{Name: "ids", Type: "strings", Required: true, About: "The plays' `id`s, 1 to 500. All of them have to belong here, or none is deleted."}}
	apiBadPlayIDs   = apiError{400, "INVALID_HISTORY_DELETE", "There are none, too many or repeated IDs, or one isn't valid."}
	apiPlayActive   = apiError{409, "HISTORY_PLAY_ACTIVE", "One of the plays is still going on."}
	apiNoSuchPlay   = apiError{404, "NOT_FOUND", "One of the plays doesn't exist or doesn't belong here."}
	apiMonitorTasks = `[{"server_id": "1", "server_name": "Home", "provider": "plex", "revision": 2, "server_revision": 5, "enabled": true, "socket_enabled": true, "socket_state": "connected", "socket_error": "", "interval_seconds": 30, "state": "scheduled",
 "last_code": "SUCCEEDED", "next_run_at": "2026-12-23T18:30:28Z", "started_at": "2026-12-23T18:29:58Z", "finished_at": "2026-12-23T18:29:58Z", "attempts": 0}]`

	apiTimelineFilters = []apiField{
		{Name: "records", Type: "string", About: "Which plays: the ones MUM recorded, the ones imported from the server, or both, which is the default.", Values: []string{"all", "mum", "server"}},
		{Name: "types", Type: "string", About: "Only these kinds, with commas between them: `movies`, `tv`, `music`, `videos`, `books` and `podcasts`."},
		{Name: "methods", Type: "string", About: "Only plays sent in these ways, with commas between them: `direct_play`, `direct_stream` and `transcode`."},
		{Name: "before", Type: "string", About: "The `next_before` of the page before this one."},
	}
	apiGraphFilters = []apiField{{Name: "days", Type: "integer", About: "How many days back, 1 to 365. 30 is the default."}, {Name: "server_id", Type: "string", About: "Only this server, by its `id`. `all` is the default."}, apiZone}
	apiGraphPerson  = apiField{Name: "user", Type: "string", About: "Only this person, by UUID. `all` is the default."}
)

func apiActivityDetail(path []apiField, item, more string, history bool) apiDetail {
	d := apiDetail{Path: path, Query: []apiField{apiScope, apiWhichServer}, Errors: []apiError{apiBadActivity, apiHidden}}
	next := "null"
	if history {
		d.Query, next = append(d.Query, apiBefore), `"9022"`
	}
	if path != nil {
		d.Errors = append(d.Errors, apiNoPerson)
	}
	d.Answer = `{"actor_uuid": "` + apiExampleActor + `", "scope": "all", "read_at": "2026-12-23T18:30:00Z", "items": [` + item + `], "servers": [` + apiExampleWatched + `}], "next_before": ` + next + more + `}`
	return d
}

func apiSummaryDetail(path []apiField, more string) apiDetail {
	d := apiDetail{Path: path, Query: []apiField{apiScope, apiWhichServer}, Errors: []apiError{apiBadSummary, apiHidden},
		Answer: `{"actor_uuid": "` + apiExampleActor + `", "scope": "all", "read_at": "2026-12-23T18:30:00Z", ` + apiExampleCounts + `, "servers": [` + apiExampleWatched + `, ` + apiExampleCounts + `}]` + more + `}`}
	if path != nil {
		d.Errors = append(d.Errors, apiNoPerson)
	}
	return d
}

var apiWatchingDetails = map[string]apiDetail{
	"GET /api/activity/current":                       apiActivityDetail(nil, apiExampleNow, "", false),
	"GET /api/activity/history":                       apiActivityDetail(nil, apiExampleRecorded, "", true),
	"GET /api/activity/summary":                       apiSummaryDetail(nil, ""),
	"GET /api/activity/identities/{identity}/current": apiActivityDetail(apiPersonPath, apiExampleNowOwn, `, "target_uuid": "`+apiExamplePerson+`"`, false),
	"GET /api/activity/identities/{identity}/history": apiActivityDetail(apiPersonPath, `{"id": "9051", "server_id": "1", "service_uuid": "`+apiExampleService+`", "item_id": "4412", "media_type": "Episode", "title": "The Pilot",
 "first_observed_at": "2026-12-22T21:10:00Z", "last_observed_at": "2026-12-22T21:55:00Z", "ended_observation_at": "2026-12-22T21:55:00Z", "end_reason": "not_observed", "paused": false, "position_ticks": "27000000000", "duration_ticks": "27000000000"}`,
		`, "target_uuid": "`+apiExamplePerson+`"`, true),
	"GET /api/activity/identities/{identity}/summary": apiSummaryDetail(apiPersonPath, `, "target_uuid": "`+apiExamplePerson+`"`),
	"POST /api/activity/current/{observation}/terminate": {
		Path: []apiField{{Name: "observation", Type: "integer", Required: true, About: "The stream's `id` from **List current streams**."}},
		Body: []apiField{{Name: "message", Type: "string", About: "What the viewer is told, up to 500 characters. Only some kinds of server show one."}}, Example: `{"message": "The server restarts in a minute."}`,
		Answer: `{"id": "9051", "status": "terminated"}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_MESSAGE", "The message is too long or has other characters than plain text."}, {400, "INVALID_ID", "The stream's ID isn't valid."}, {400, "MESSAGE_UNSUPPORTED", "This kind of server can't show a message."},
			{404, "STREAM_NOT_FOUND", "The stream has ended, or its server is turned off."}, {409, "SERVER_UNAVAILABLE", "The server or its media service is turned off."}, {409, "TERMINATE_UNSUPPORTED", "This kind of server can't stop streams for MUM."},
			{409, "STREAM_ENDED", "The stream had already ended."}, {409, "TERMINATE_REFUSED", "The server refused. The message says why, when MUM knows."}, apiNotJSON, {502, "TERMINATE_FAILED", "The server couldn't be reached. The stream may still be playing."}},
	},
	"GET /api/settings/activity-monitoring": {
		Answer: `{"actor_uuid": "` + apiExampleActor + `", "checkpoint_error": false, "configuration_available": true, "runtime_available": true, "tasks": ` + apiMonitorTasks + `}`,
		Errors: []apiError{{400, "INVALID_MONITOR_QUERY", "This address takes no choices."}},
	},
	"PUT /api/settings/activity-monitoring/{server}": {
		Path: apiServerPath,
		Body: []apiField{apiExpectActor, {Name: "revision", Type: "integer", Required: true, About: "The task's `revision` you read."}, {Name: "server_revision", Type: "integer", Required: true, About: "Its `server_revision`."}, {Name: "interval_seconds", Type: "integer", Required: true, About: "Seconds between checks, 15 to 3600."},
			{Name: "enabled", Type: "boolean", About: "Turns monitoring on or off. Leaving this and `socket_enabled` out turns both on and only sets the interval."},
			{Name: "socket_enabled", Type: "boolean", About: "Also listens to the server for changes as they happen. It needs `enabled`."},
			{Name: "acknowledge_complete_session_visibility", Type: "boolean", About: "Must be `true` when `enabled` is sent as `true`: MUM then sees every stream on the server."}},
		Example: `{"expected_actor_uuid": "` + apiExampleActor + `", "revision": 2, "server_revision": 5, "interval_seconds": 30, "enabled": true, "socket_enabled": true, "acknowledge_complete_session_visibility": true}`,
		Answer:  `{"actor_uuid": "` + apiExampleActor + `", "server_id": "1", "revision": 3}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_ACTIVITY_MONITOR", "A value is missing or out of range, or the acknowledgement is missing."}, {403, "FORBIDDEN", "The caller isn't the owner, or `expected_actor_uuid` isn't their account."}, apiNoServer,
			{409, "CONFLICT", "The settings or the server changed since they were read, or the server is turned off."}, apiNotJSON},
	},
	"GET /api/settings/streaming-map": {Answer: `{"revision": 1, "configured": false}`},
	"PUT /api/settings/streaming-map": {
		Body:    []apiField{apiSavedRev, {Name: "api_key", Type: "string", Required: true, About: "The CARTO key. Empty removes the saved one."}},
		Example: `{"revision": 1, "api_key": "the CARTO key"}`, Answer: `{"revision": 2, "configured": true}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_MAP_KEY", "The key is missing, too long or has characters a key can't have."}, {409, "CONFLICT", "The settings changed since they were read. Read them again."}, apiNotJSON},
	},
	"GET /api/activity/map-tiles/{theme}/{z}/{x}/{y}": {
		Path: []apiField{{Name: "theme", Type: "string", Required: true, About: "The map's look.", Values: []string{"dark", "light"}}, {Name: "z", Type: "integer", Required: true, About: "How far zoomed in, 0 to 12."},
			{Name: "x", Type: "integer", Required: true, About: "The square's column at that zoom."}, {Name: "y", Type: "integer", Required: true, About: "The square's row at that zoom."}},
		Picture: true,
		Errors: []apiError{{400, "INVALID_TILE", "There is no such square."}, {409, "MAP_KEY_MISSING", "The streaming map has no key yet."}, {409, "MAP_CHANGED", "The key changed while the picture was fetched. Try again."},
			{502, "MAP_UNAVAILABLE", "CARTO couldn't be reached or refused the key."}},
	},

	"GET /api/activity/timeline": {
		Query: append([]apiField{{Name: "server", Type: "string", About: "Only this server, by its `id`, or `all`. Without it, the server with the newest play is shown."}, {Name: "user", Type: "string", About: "Only this person, by UUID."}}, apiTimelineFilters...),
		Answer: `{"actor_uuid": "` + apiExampleActor + `", "user": null, "server_id": "1", "records": "all", "servers": ` + apiExampleShownServer + `, "categories": ["movies", "tv"], "people": [{"uuid": "` + apiExamplePerson + `", "name": "alex"}],
 "items": [` + apiExampleTimeline + `], "next_before": "2026-12-22T21:10:00.000000000Z_m_9051"}`,
		Errors: []apiError{apiBadTimeline, {404, "NOT_FOUND", "There is no such server or person."}},
	},
	"GET /api/activity/identities/{identity}/timeline": {
		Path: apiPersonPath, Query: append([]apiField{apiScope, {Name: "server", Type: "integer", About: "Only this server. Without it, the server with the newest play is shown."}}, apiTimelineFilters...),
		Answer: `{"actor_uuid": "` + apiExampleActor + `", "scope": "all", "target_uuid": "` + apiExamplePerson + `", "server_id": "1", "records": "all", "servers": ` + apiExampleShownServer + `, "categories": ["movies", "tv"],
 "items": [` + apiExampleTimeline + `], "next_before": "2026-12-22T21:10:00.000000000Z_m_9051"}`,
		Errors: []apiError{apiBadTimeline, apiHidden, {404, "NOT_FOUND", "There is no such person, or they have no plays on that server."}},
	},
	"GET /api/activity/identities/{identity}/plays": {
		Path: apiPersonPath,
		Query: []apiField{{Name: "scope", Type: "string", Required: true, About: apiScope.About, Values: apiScope.Values},
			{Name: "source", Type: "string", Required: true, About: "Which plays: both kinds, MUM's own, or those imported from one kind of server.", Values: append([]string{"all", "mum"}, importableHistory...)}},
		Answer: `{"actor_uuid": "` + apiExampleActor + `", "scope": "all", "target_uuid": "` + apiExamplePerson + `", "source": "all", "sources": ["plex"], "imported_plays": "40",
 "periods": [{"period": "day", "plays": "3", "timed_plays": "3", "seconds": "9000"}], "recent_plays": [{"source": "mum", "media_type": "episode", "title": "The Pilot", "parent_title": "A Show", "played_at": "2026-12-22T21:10:00Z",
 "poster_url": "/api/activity/history-images/9051?…"}], "players": [{"client": "Plex Web", "platform": "Chrome", "plays": "12"}]}`,
		Errors: []apiError{{400, "INVALID_PLAY_TOTALS_QUERY", "`scope` or `source` is missing or isn't one of these."}, apiHidden, apiNoPerson},
	},
	"POST /api/activity/identities/{identity}/timeline/delete": {
		Path: apiPersonPath, Body: apiPlayIDs, Example: `{"ids": ["mum-9051", "plex-88"]}`, Answer: `{"deleted": 2}`,
		Errors: []apiError{apiBadBody, apiBadPlayIDs, apiNoSuchPlay, apiPlayActive, apiNotJSON},
	},
	"POST /api/activity/servers/{server}/timeline/delete": {
		Path: []apiField{{Name: "server", Type: "string", Required: true, About: "The server's `id`, or `all`."}}, Body: apiPlayIDs, Example: `{"ids": ["mum-9051", "plex-88"]}`, Answer: `{"deleted": 2}`,
		Errors: []apiError{apiBadBody, apiBadPlayIDs, {400, "INVALID_ID", "The server's ID isn't valid."}, apiNoSuchPlay, apiPlayActive, apiNotJSON},
	},
	"GET /api/servers/{server}/library-activity": {
		Path: apiServerPath, Query: []apiField{{Name: "records", Type: "string", About: "Whose plays are counted: MUM's own, the history imported from the server, or both, which is the default.", Values: []string{"all", "mum", "server"}}},
		Answer: `{"server_id": 1, "server_name": "Home", "service_type": "plex", "live": true, "records": "all", "episodes_and_tracks_supported": true, "items": [{"id": 2, "external_id": "7", "name": "TV Shows", "library_type": "show", "item_count": 120,
 "parent_count": 480, "child_count": 5200, "catalogue_synced": true, "sync_supported": true, "sync_children": "episodes", "last_scanned": "2026-12-23T04:00:00Z", "server_scanned_at": "2026-12-23T03:00:00Z", "reads": null, "last_read_on": null, "plays": 900,
 "watch_seconds": 2400000, "last_streamed_at": "2026-12-22T21:10:00Z", "last_played": {"title": "The Pilot", "parent_title": "A Show", "media_type": "episode", "source": "mum", "link": {"library_id": 2, "media_id": 310, "episode_id": 4412}}}]}`,
		Errors: []apiError{{400, "INVALID_SERVER_LIBRARIES_QUERY", "`records` isn't one of these."}, apiNoServer},
	},
	"GET /api/servers/{server}/play-history": {
		Path: apiServerPath,
		Answer: `{"server_id": 1, "state": "completed", "scope": "server", "started_at": "2026-12-20T10:00:00Z", "finished_at": "2026-12-20T10:04:00Z", "total": 5000, "read": 5000, "added": 4800, "updated": 0, "already_stored": 100, "already_recorded": 60, "unknown_accounts": 40,
 "error_code": null, "stored_plays": 4900, "oldest_play": "2021-02-01T20:00:00Z", "newest_play": "2026-11-01T19:00:00Z", "mum_since": "2026-11-01T20:00:00Z"}`,
		Errors: []apiError{apiNoServer},
	},
	"POST /api/servers/{server}/play-history/import": {
		Path: apiServerPath, Status: 202, Answer: `{"server_id": 1, "state": "running", "started_at": "2026-12-23T18:30:00Z"}`, Errors: []apiError{apiNoServer, apiNoImport, apiImportBusy, apiShuttingDown},
	},
	"GET /api/servers/{server}/play-history/imports": {
		Path: apiServerPath,
		Answer: `{"server_id": 1, "imports": [{"id": 6, "source": "server", "state": "completed", "started_at": "2026-12-20T10:00:00Z", "finished_at": "2026-12-20T10:04:00Z", "started_by": {"uuid": "` + apiExampleActor + `", "name": "owner"}, "total": 5000, "read": 5000,
 "added": 4800, "updated": 0, "already_stored": 100, "already_recorded": 60, "unknown_accounts": 40, "accounts": 12, "media": {"movie": 800, "episode": 4000}, "oldest_play": "2021-02-01T20:00:00Z", "newest_play": "2026-11-01T19:00:00Z", "error_code": null}]}`,
		Errors: []apiError{apiNoServer},
	},
	"GET /api/servers/{server}/play-history/tautulli": {Path: apiServerPath, Answer: apiTautulliReady, Errors: []apiError{apiNoServer}},
	"DELETE /api/servers/{server}/play-history/tautulli": {
		Path: apiServerPath, Answer: `{"server_id": 1, "state": "none", "source": null, "error_code": null, "progress": null, "summary": null}`, Errors: []apiError{apiNoServer},
	},
	"POST /api/servers/{server}/play-history/tautulli/connect": {
		Path: apiServerPath, Status: 202,
		Body: []apiField{{Name: "address", Type: "string", Required: true, About: "Where Tautulli is, starting with `http://` or `https://`, with its path if it has one."},
			{Name: "api_key", Type: "string", Required: true, About: "Tautulli's API key, from its **Settings → Web Interface**. It is used once and not saved."}},
		Example: `{"address": "http://192.168.1.20:8181", "api_key": "the API key"}`, Answer: apiTautulliReading,
		Errors: []apiError{apiBadBody, {400, "INVALID_TAUTULLI", "The address or the API key isn't valid."}, apiNoServer, apiNoTautulli, apiTautulliBusy, apiNotJSON, apiShuttingDown},
	},
	"POST /api/servers/{server}/play-history/tautulli/file": {
		Path: apiServerPath, Status: 202, Answer: strings.Replace(apiTautulliReading, "connection", "file", 1),
		Errors: []apiError{apiNoServer, apiNoTautulli, apiTautulliBusy, {413, "FILE_TOO_LARGE", "The file is larger than 4 GB."}, {415, "FILE_REQUIRED", "The body isn't sent as `application/octet-stream`."}, apiShuttingDown},
	},
	"POST /api/servers/{server}/play-history/tautulli/import": {
		Path: apiServerPath, Status: 202, Answer: `{"server_id": 1, "state": "running", "started_at": "2026-12-23T18:30:00Z"}`,
		Errors: []apiError{apiNoServer, apiNoTautulli, {409, "TAUTULLI_NOT_CHECKED", "There is no finished check for this server, or its hour is over."}, apiImportBusy, apiShuttingDown},
	},
	"GET /api/activity/identities/{identity}/history-import": {
		Path: apiPersonPath, Query: []apiField{{Name: "server", Type: "integer", Required: true, About: "The server the history is on."}},
		Answer: `{"server_id": 1, "support": "account", "state": "completed", "scope": "account", "started_at": "2026-12-20T10:00:00Z", "finished_at": "2026-12-20T10:01:00Z", "added": 300, "person_added": 300, "already_stored": 12, "already_recorded": 4, "error_code": null}`,
		Errors: []apiError{apiBadImport, {404, "NOT_FOUND", "There is no such person, or they have no account on the server."}},
	},
	"POST /api/activity/identities/{identity}/history-import": {
		Path: apiPersonPath, Body: []apiField{{Name: "server_id", Type: "integer", Required: true, About: "The server the history is on."}}, Example: `{"server_id": 1}`,
		Status: 202, Answer: `{"server_id": 1, "state": "running", "started_at": "2026-12-23T18:30:00Z"}`,
		Errors: []apiError{apiBadBody, apiBadImport, {404, "NOT_FOUND", "There is no such person, or they have no account on the server."}, {409, "HISTORY_FULL_IMPORT_ONLY", "This kind of server only gives everyone's history. Import the server's instead."},
			apiNoImport, apiImportBusy, apiNotJSON, apiShuttingDown},
	},

	"GET /api/activity/statistics": {
		Query: []apiField{{Name: "days", Type: "integer", About: "How many days back, up to 3650, or `0` for all time. 7 is the default."}, apiWhichServer,
			{Name: "order", Type: "string", About: "What makes a title or person rank higher. `plays` is the default.", Values: []string{"plays", "duration"}},
			{Name: "imported", Type: "string", About: "`1` also counts imported plays: all of those from Tautulli, and the others from before MUM started recording a server.", Values: []string{"0", "1"}}},
		Answer: `{"days": 7, "server_id": null, "order": "plays", "with_imported": false, "totals": {"plays": 120, "seconds": 432000, "people": 9, "titles": 44},
 "sections": [{"kind": "shows", "items": [{"server_id": 1, "title": "A Show", "subtitle": null, "plays": 12, "seconds": 32000, "people": 3, "poster_url": "/api/activity/history-images/9051?…", "not_in_library": true, "played_at": "2026-12-22T21:10:00Z",
 "user_uuid": "` + apiExamplePerson + `", "library_id": 2, "library_type": "show", "avatar_url": "/api/service-avatars/12?…", "user_name": "alex", "link": {"library_id": 2, "media_id": 310, "episode_id": null}, "server_ids": [1]}]}],
 "platforms": [{"name": "Roku", "plays": 40, "seconds": 90000, "server_ids": [1]}], "concurrent": [{"kind": "all", "count": 4, "started": "2026-12-20T20:00:00Z", "stopped": "2026-12-20T20:40:00Z"}],
 "servers": [{"server_id": 1, "name": "Home", "service_type": "plex", "imported_at": null}], "unreported": [{"server_id": 3, "name": "Comics", "service_type": "kavita", "imported_at": null}],
 "imported": [{"server_id": 2, "name": "Books", "service_type": "audiobookshelf", "imported_at": "2026-12-20T10:04:00Z"}]}`,
		Errors: []apiError{{400, "INVALID_STATISTICS_QUERY", "One of the choices isn't valid, or the server doesn't report plays."}, apiNoServer},
	},
	"GET /api/graphs/play-history": {
		Query: append(slices.Clone(apiGraphFilters), apiField{Name: "media", Type: "string", About: "Only this kind. `all` is the default.", Values: append([]string{"all"}, playHistoryMedia...)}, apiGraphPerson,
			apiField{Name: "interval", Type: "string", About: "How long each step is. Without it, MUM picks one that fits the period.", Values: []string{"day", "month"}}),
		Answer: `{"days": 7, "server_id": null, "media": "all", "user": null, "bucket": "day", "buckets": [{"start": "2026-12-22", "end": "2026-12-22", "plays": {"movies": 1, "tv": 3}, "seconds": {"movies": 3600, "tv": 9000}}],
 "totals": {"movies": 7200, "tv": 40000, "music": 0, "photos": 0, "other": 0}, "users": [{"uuid": "` + apiExamplePerson + `", "name": "alex"}]}`,
		Errors: []apiError{apiBadGraph},
	},
	"GET /api/graphs/analytics": {
		Query: append(slices.Clone(apiGraphFilters), apiField{Name: "server_mode", Type: "string", About: "`separated` also gives every figure per server, as `separated`. `combined` is the default.", Values: []string{"combined", "separated"}}),
		Answer: `{"hourly_activity": [{"hour": 20, "plays": 14}], "watch_time_activity": [{"date": "2026-12-22", "label": "2026-12-22", "minutes": 210}], "device_preferences": [{"name": "Chrome", "value": 31}],
 "playback_health": [{"name": "Direct Play", "value": 80, "color": "#10b981"}], "separated": {"enabled": true, "servers": [{"id": 1, "key": "s1", "name": "Home", "service_type": "plex"}],
 "hourly_activity": [{"hour": 20, "label": "20:00", "values": {"s1": 14}}], "watch_time_activity": [{"date": "2026-12-22", "label": "2026-12-22", "values": {"s1": 210}}],
 "device_preferences": {"categories": [{"key": "Chrome", "label": "Chrome", "color": "#06b6d4"}], "rows": [{"server_id": 1, "server_key": "s1", "server_name": "Home", "service_type": "plex", "total": 42, "values": {"Chrome": 31}, "counts": {"Chrome": 13}}]},
 "playback_health": {"categories": [{"key": "Direct Play", "label": "Direct Play", "color": "#10b981"}], "rows": [{"server_id": 1, "server_key": "s1", "server_name": "Home", "service_type": "plex", "total": 100, "values": {"Direct Play": 80}, "counts": {"Direct Play": 80}}]}}}`,
		Meta: `{"generated_at": "2026-12-23T18:30:00Z", "filters": {"days": 30, "server_id": "all", "server_mode": "separated", "scoped_server_count": 1, "tz": "UTC"}, "sources": {"hourly_activity": "…", "watch_time_activity": "…", "device_preferences": "…", "playback_health": "…"},
 "notes": ["How the figures are counted."], "unavailable": [], "playback_health": {"total_rows_considered": 100, "rows_with_playback_mode": 100, "rows_with_device": 42}}`,
		Errors: []apiError{apiBadGraph},
	},
	"GET /api/graphs/breakdowns": {
		Query: append(slices.Clone(apiGraphFilters), apiGraphPerson, apiField{Name: "rank", Type: "string", About: "What decides which people and platforms are shown. `plays` is the default.", Values: []string{"plays", "seconds"}}),
		Answer: `{"hourly_media": [{"label": "20:00", ` + apiExampleGroup + `}], "daily_modes": [{"label": "2026-12-22", ` + apiExampleMethods + `}], "concurrent_modes": [{"label": "2026-12-22", "plays": {"total": 3, "direct_play": 2, "transcode": 1}, "seconds": {}}],
 "users_media": [{"label": "alex", "id": "` + apiExamplePerson + `", ` + apiExampleGroup + `}], "users_modes": [{"label": "alex", "id": "` + apiExamplePerson + `", ` + apiExampleMethods + `}],
 "platforms_media": [{"label": "Chrome", ` + apiExampleGroup + `}], "platforms_modes": [{"label": "Chrome", ` + apiExampleMethods + `}],
 "source_resolution": [{"label": "1080p", "plays": {"total": 4}, "seconds": {"total": 12600}}], "source_resolution_missing": 0, "stream_resolution": [{"label": "720p", "plays": {"total": 4}, "seconds": {"total": 12600}}], "stream_resolution_missing": 2}`,
		Meta:   `{"unavailable": false, "notes": ["Plays MUM recorded or imported from Tautulli. Plays from a server's own history are not included."]}`,
		Errors: []apiError{apiBadGraph},
	},
}
