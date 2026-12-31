package main

import "slices"

const (
	apiExampleSessions = `{"session_idle_days": 7, "session_max_days": 30}`
	apiExampleNetwork  = `"public_address": "https://mum.example.com", "listen": "0.0.0.0:5699", "trusted_proxies": ["172.16.0.0/12"], "secure_cookies": true, "open_browser": false, "frame_sites": ["https://dashboard.example.com"]`
	apiExampleNetNow   = `{` + apiExampleNetwork + `, "running_listen": "0.0.0.0:5699", "https_detected": false, "connected_from": "172.18.0.1", "proxy_trust": "after_restart", "docker": true, "fixed_by": {"listen": "MUM_LISTEN", "trusted_proxies": null, "secure_cookies": null}, "restart_needed": ["trusted_proxies"]}`
	apiExampleSignIn   = `{"passwordless_accounts": 2, "passwordless_admins": 1, "service_sign_in": true, "service_sign_in_admins": false, "authenticator_required_for": "administrators", "authenticators_missing": {"administrators": 1, "admin_roles": 3, "everyone": 24}, "own_authenticator": true}`
	apiExampleDiscord  = `"enable_oauth": true, "client_id": "123456789012345678", "guild_id": "223456789012345678", "server_invite_url": "https://discord.gg/example", "redirect_uri_invite": "https://mum.example.com/api/discord/callback", "default_require_discord_auth": false,
 "default_require_discord_guild_membership": false, "sign_in_enabled": true, "sign_in_admins": false, "add_members": true`
	apiExampleDiscordNow = `{` + apiExampleDiscord + `, "revision": 2, "sign_in_waiting": false, "client_secret_set": true, "guild_name": "My server", "verified_at": "2026-12-20T10:00:00Z", "invite_ready": true, "membership_ready": true, "redirect_problem": null,
 "enable_membership_requirement": false, "oauth_auth_url": null, "redirect_uri_admin": null, "admin_linked": false, "admin_user": null}`
	apiExampleTMDB          = `{"built_in": true, "revision": 2, "source": "own", "updated_at": "2026-12-20T10:00:00Z"}`
	apiExampleRequestLimits = `"revision": 1, "movie_limit": 5, "movie_days": 7, "season_limit": 5, "season_days": 7, "album_limit": null, "album_days": 7`
	apiExampleDebug         = `{"available": true, "window_hours": 24, "dropped_records": 0, "streams": [{"provider": "jellyfin", "provider_name": "Jellyfin", "transport": "http", "enabled": true, "enabled_until": "2026-12-24T18:30:00Z"}],
 "files": [{"name": "jellyfin-http.log", "provider": "jellyfin", "transport": "http", "part": 0, "size_bytes": 695, "modified_at": "2026-12-23T18:30:00Z"}]}`
)

// Fields and errors that several settings share.
var (
	apiSavedRev     = apiField{Name: "revision", Type: "integer", Required: true, About: "The settings' `revision` you read."}
	apiConfigFile   = apiError{409, "CONFIG_FILE_INVALID", "Someone left a mistake in `mum-config.json`. Correct it in the data folder."}
	apiLogLevels    = []string{"debug", "info", "warn", "error"}
	apiSignInErrors = []apiError{apiBadBody, {400, "INVALID_SETTINGS", "Something is missing."}, apiNotJSON}
	apiCacheMode    = apiField{Name: "mode", Type: "string", Required: true, About: "Shares the common limit, has its own, or keeps nothing. Turning one off clears its pictures.", Values: []string{"global", "override", "disabled"}}
	apiCacheLimit   = apiField{Name: "limit_mb", Type: "integer", Required: true, About: "Its own limit in MB, 1 to 1048576. Used with `override`."}
	apiNoCache      = apiError{503, "IMAGE_CACHE_UNAVAILABLE", "MUM can't use its picture folder."}
	apiTransport    = apiField{Name: "transport", Type: "string", Required: true, About: "Ordinary requests, or the live connection.", Values: []string{"http", "websocket"}}
	apiWebhookBody  = []apiField{
		{Name: "webhook_url", Type: "string", About: "The webhook's address, from the channel's settings in Discord."},
		{Name: "username", Type: "string", About: "The name messages come from, up to 80 characters. Discord doesn't allow `discord` or `clyde` in it."},
		{Name: "avatar_url", Type: "string", About: "An `https://` address of the picture beside it."},
		{Name: "colour", Type: "integer", About: "The colour of the message's edge, as a number: `3900150` is #3B82F6."},
		{Name: "poster", Type: "string", Required: true, About: "How the title's poster is shown.", Values: []string{"off", "small", "large"}},
		{Name: "summary", Type: "boolean", About: "Also shows what the title is about."},
		{Name: "title_link", Type: "string", Required: true, About: "What the message's title opens: nothing, or the title's public page.", Values: []string{"none", "info"}},
	}
	apiTriggerFields = []apiField{{Name: "trigger", Type: "string", Required: true, About: "The trigger's `id` from **List destinations**."},
		{Name: "title", Type: "string or null", About: "The message's title, with parameters such as `{user}`. Leave it out for the usual one."}, {Name: "message", Type: "string or null", About: "The text below it, in the same way."}}
	apiDestinationBody = append([]apiField{{Name: "type", Type: "string", Required: true, About: "What kind of destination it is.", Values: []string{"discord"}}, {Name: "name", Type: "string", Required: true, About: "A name of your own, up to 80 characters."},
		{Name: "enabled", Type: "boolean", About: "Whether messages are sent. It needs a webhook."},
		{Name: "triggers", Type: "objects", Required: true, About: "What it sends messages about.", Fields: apiTriggerFields},
		{Name: "saved_texts", Type: "objects", About: "Texts to keep for triggers that are off.", Fields: apiTriggerFields},
		{Name: "conditions", Type: "objects", Required: true, About: "Only send when these are met. It can be empty.", Fields: []apiField{{Name: "field", Type: "string", Required: true, About: "One of the `condition_fields` from **List destinations**."},
			{Name: "operator", Type: "string", Required: true, About: "`contains` is only for fields with `text`.", Values: []string{"is", "is_not", "contains"}}, {Name: "value", Type: "string", Required: true, About: "What to compare with. For a user, their UUID."}}},
		{Name: "match_all", Type: "boolean", About: "Whether every condition has to be met, or just one."},
		{Name: "all_servers", Type: "boolean", About: "Whether it hears about every media server. If not, choose some with the next two."},
		{Name: "servers", Type: "integers", About: "Only these servers, by `id`."}, {Name: "service_types", Type: "strings", About: "Every server of these kinds."}}, apiWebhookBody...)
	apiDestinationPath   = []apiField{{Name: "destination", Type: "integer", Required: true, About: "The destination's `id`."}}
	apiDestinationRev    = apiField{Name: "revision", Type: "integer", Required: true, About: "The destination's `revision` you read."}
	apiNoDestination     = apiError{404, "DESTINATION_NOT_FOUND", "There is no such destination."}
	apiDestinationStale  = apiError{409, "DESTINATION_CHANGED", "The destination changed since it was read. Read it again."}
	apiNoWebhook         = apiError{400, "WEBHOOK_REQUIRED", "It needs a webhook's address first."}
	apiMessageErrors     = []apiError{apiBadBody, {400, "INVALID_USERNAME", "Discord doesn't allow this name."}, {400, "INVALID_AVATAR", "The picture's address isn't an `https://` one."}, {400, "INVALID_COLOUR", "It isn't a colour."}, {400, "INVALID_INFO_CARD", "`poster` or `title_link` isn't one of these."}, {400, "INVALID_TRIGGERS", "There is no such trigger, or one is listed twice."}, {400, "INVALID_TEXT", "A text is too long, or has a parameter its trigger doesn't have."}, apiNotJSON}
	apiDestinationErrors = append(slices.Clone(apiMessageErrors), apiError{400, "INVALID_DESTINATION", "The type or the revision isn't valid."}, apiError{400, "INVALID_NAME", "The name is missing or too long."}, apiError{400, "INVALID_WEBHOOK", "It isn't a Discord webhook's address."},
		apiError{400, "INVALID_CONDITIONS", "A condition isn't complete or doesn't fit its field."}, apiError{400, "INVALID_SERVERS", "No server is chosen, or one doesn't exist."}, apiNoWebhook)
	apiSampleBody = append(slices.Clone(apiTriggerFields), apiWebhookBody...)
)

const apiExampleDiscordBot = `{"revision": 4, "enabled": true, "token_set": true, "bot_name": "MUM", "invite_url": "https://discord.com/oauth2/authorize?client_id=123456789012345678&permissions=1068048&scope=bot+applications.commands", "state": "connected", "problem": null,
 "live_message": {"enabled": true, "channel": {"id": "323456789012345678", "name": "media-status", "discord_server_id": "223456789012345678", "discord_server_name": "Movie Night"}, "show_people": false,
 "shows": {"status": true, "streams": true, "transcoding": true, "bandwidth": false, "library_totals": true, "downloads": false, "statistics": true}, "updated_at": "2026-12-28T20:46:00Z", "problem": null},
 "statistics_channels": {"enabled": true, "discord_server": {"id": "223456789012345678", "name": "Movie Night"}, "layout": "one_category", "shows": {"status": true, "streams": true, "transcoding": false, "bandwidth": false, "library_totals": true}, "servers": [1], "libraries": [2], "problem": null},
 "requests": {"enabled": true, "discord_server": {"id": "223456789012345678", "name": "Movie Night"}, "channel": {"id": "323456789012345680", "name": "requests"}, "review_channel": {"id": "323456789012345681", "name": "request-review"}, "issues": true, "linking_ready": true, "problem": null},
 "maintenance": {"enabled": true, "servers": [1], "reason": "Moving to a bigger disk.", "ends_at": "2026-12-28T23:00:00Z"},
 "servers": [{"id": 1, "server_nickname": "Home", "service_type": "plex", "chosen": true, "libraries": [{"id": 2, "name": "Movies", "library_type": "movie", "chosen": true}]}]}`

var (
	apiDiscordToken = apiError{422, "DISCORD_TOKEN_REFUSED", "Discord doesn't accept the token."}
	apiDiscordAway  = apiError{502, "DISCORD_UNREACHABLE", "Discord couldn't be reached."}
)

const apiExampleDestination = `"type": "discord", "name": "Requests", "enabled": true, "match_all": true, "all_servers": true, "username": "MUM", "avatar_url": "", "colour": 3900150, "poster": "large", "summary": true, "title_link": "info",
 "triggers": [{"trigger": "REQUEST_PENDING", "title": null, "message": null}], "saved_texts": [{"trigger": "ISSUE_OPENED", "title": "New issue", "message": null}]`

const apiExampleSample = `{"trigger": "PLAYBACK_START", "title": "{user} is watching", "username": "MUM", "colour": 3900150, "poster": "large", "summary": true, "title_link": "info"`

var apiMessageDetails = map[string]apiDetail{
	"GET /api/notifications": {
		Query: []apiField{{Name: "after", Type: "integer", About: "For the next page, the `next_after` of the page you have."}},
		Answer: `{"actor_uuid": "` + apiExampleActor + `", "content_revision": 3, "inbox_revision": 1, "notifications": [{"id": 3, "timestamp": "2026-12-23T18:30:00Z", "notification_type": "ISSUE_OPENED", "title": "Issue #14 reopened", "message": "alex reopened \"A Movie\" (2026).",
 "read": false, "resolved": false, "link": "/issues/14", "poster_url": "/api/discover/images?…", "media_type": "movie", "issue_status": "open"}], "total": 1, "unread_count": 1, "next_after": null}`,
		Errors: []apiError{{400, "INVALID_NOTIFICATION_QUERY", "`after` isn't a page."}},
	},
	"POST /api/notifications/state": {
		Body: []apiField{apiExpectActor, {Name: "content_revision", Type: "integer", Required: true, About: "The `content_revision` you read."}, {Name: "inbox_revision", Type: "integer", Required: true, About: "The `inbox_revision` you read."},
			{Name: "operation", Type: "string", Required: true, About: "What to do.", Values: []string{"read", "read_all", "dismiss", "dismiss_all", "restore"}}, {Name: "notification_ids", Type: "integers", About: "Which ones, 1 to 100. Leave it out for `read_all` and `dismiss_all`. For `restore`, dismissed ones, up to 10,000."}},
		Example: `{"expected_actor_uuid": "` + apiExampleActor + `", "content_revision": 3, "inbox_revision": 1, "operation": "read", "notification_ids": [3]}`,
		Answer:  `{"actor_uuid": "` + apiExampleActor + `", "content_revision": 3, "inbox_revision": 2, "operation": "read", "notification_ids": [3]}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_NOTIFICATION_CHANGE", "Something is missing, repeated or doesn't fit the operation."}, {403, "FORBIDDEN", "`expected_actor_uuid` isn't the caller."}, {404, "NOT_FOUND", "One of the notifications isn't there."},
			{409, "CONFLICT", "The notifications changed since they were read. Read them again."}, apiNotJSON},
	},
	"GET /api/settings/destinations": {
		Answer: `{"destinations": [{"id": 1, ` + apiExampleDestination + `, "servers": [], "service_types": [], "conditions": [{"field": "user", "operator": "is", "value": "` + apiExamplePerson + `", "label": "alex"}], "has_webhook": true, "revision": 1, "last_delivery_at": "2026-12-23T18:00:00Z",
 "last_delivery_code": "SENT", "queued": 0}], "triggers": [{"id": "PLAYBACK_START", "group": "Playback", "label": "Playback Start", "parameters": ["user"], "fields": ["user"], "servers": "playback", "default_title": "{user} started playing",
 "default_message": "{full_title} on {server}", "note": "Seen when MUM next reads the server's activity."}], "condition_fields": [{"id": "media_type", "label": "Media Type", "options": [{"value": "movie", "label": "Movie"}], "text": false}],
 "parameters": [{"name": "datetime", "group": "General", "description": "When it happened.", "note": "UTC, such as 2026-01-31 18:30 UTC"}], "servers": [{"id": 1, "name": "Home", "service_type": "plex", "color": "#e5a00d", "playback": true}]}`,
	},
	"POST /api/settings/destinations": {
		Body: append(slices.Clone(apiDestinationBody), apiField{Name: "webhook_from", Type: "integer", About: "Another destination whose webhook to use, if `webhook_url` is left out."}), Status: 201,
		Example: `{` + apiExampleDestination + `, "conditions": [], "webhook_url": "https://discord.com/api/webhooks/…"}`, Answer: `{"id": 1}`, Errors: apiDestinationErrors,
	},
	"PUT /api/settings/destinations/{destination}": {
		Path: apiDestinationPath, Body: append([]apiField{apiDestinationRev}, apiDestinationBody...), Example: `{"revision": 1, ` + apiExampleDestination + `, "conditions": []}`, Answer: `{"saved": true}`,
		Errors: append(slices.Clone(apiDestinationErrors), apiNoDestination, apiDestinationStale),
	},
	"DELETE /api/settings/destinations/{destination}": {
		Path: apiDestinationPath, Query: []apiField{apiDestinationRev}, Answer: `{"saved": true}`, Errors: []apiError{{400, "INVALID_DESTINATION", "The revision is missing."}, apiNoDestination, apiDestinationStale},
	},
	"PUT /api/settings/destinations/{destination}/enabled": {
		Path: apiDestinationPath, Body: []apiField{apiDestinationRev, {Name: "enabled", Type: "boolean", Required: true, About: "Whether messages are sent."}}, Example: `{"revision": 1, "enabled": false}`, Answer: `{"saved": true}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_DESTINATION", "The revision is missing."}, apiNoWebhook, apiNoDestination, apiDestinationStale, apiNotJSON},
	},
	"POST /api/settings/destinations/preview": {
		Body: append(slices.Clone(apiSampleBody), apiField{Name: "show_parameters", Type: "boolean", About: "Shows the parameters' names instead of sample values."}), Example: apiExampleSample + `}`,
		Answer: `{"username": "MUM", "allowed_mentions": {"parse": []}, "embeds": [{"color": 3900150, "title": "Sample User is watching", "description": "Big Buck Bunny (2008) on Sample Server", "timestamp": "2026-12-23T18:30:00Z", "url": "https://www.themoviedb.org/movie/10378",
 "fields": [{"name": "View Details", "value": "[The Movie Database](https://www.themoviedb.org/movie/10378)"}], "image": {"url": "https://image.tmdb.org/t/p/w342/example.jpg"}}]}`,
		Errors: apiMessageErrors,
	},
	"POST /api/settings/destinations/test": {
		Body: append(slices.Clone(apiSampleBody), apiField{Name: "destination_id", Type: "integer", About: "A saved destination whose webhook to use, if `webhook_url` is left out."}), Example: apiExampleSample + `, "destination_id": 1}`, Answer: `{"sent": true}`,
		Errors: append(slices.Clone(apiMessageErrors), apiError{400, "INVALID_WEBHOOK", "It isn't a Discord webhook's address."}, apiNoWebhook, apiError{429, "TEST_RATE_LIMITED", "A test was sent less than five seconds ago."},
			apiError{502, "DISCORD_WEBHOOK_INVALID", "Discord no longer knows the webhook. Other codes that start with `DISCORD_` say what else went wrong."}),
	},
	"GET /api/chat": {
		Query: []apiField{{Name: "before_id", Type: "integer", About: "Only messages older than the one with this `id`."}}, Answer: `[{"id": 1, "user_uuid": "` + apiExamplePerson + `", "username": "alex", "message": "Hello", "created_at": "2026-12-23T18:30:00Z"}]`,
		Errors: []apiError{{400, "INVALID_CURSOR", "`before_id` isn't valid."}, {503, "CHAT_UNAVAILABLE", "The messages couldn't be read."}},
	},
	"POST /api/chat": {
		Body: []apiField{{Name: "message", Type: "string", Required: true, About: "The message, up to 4,000 characters."}}, Example: `{"message": "Hello"}`, Status: 201,
		Answer: `{"id": 1, "user_uuid": "` + apiExamplePerson + `", "username": "alex", "message": "Hello", "created_at": "2026-12-23T18:30:00Z"}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_MESSAGE", "The message is empty or too long."}, apiNotJSON, {503, "CHAT_UNAVAILABLE", "The message wasn't saved."}},
	},
}

var apiSettingDetails = map[string]apiDetail{
	"GET /api/settings/general": {Answer: `{"app_name": "MUM"}`},
	"PATCH /api/settings/general": {
		Body:    []apiField{{Name: "app_name", Type: "string", Required: true, About: "What this MUM is called, up to 100 characters."}},
		Example: `{"app_name": "MUM"}`, Answer: `{"app_name": "MUM"}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_SETTINGS", "The name is missing."}, {400, "INVALID_NAME", "The name is empty or too long."}, apiNotJSON},
	},
	"GET /api/settings/sessions": {Answer: apiExampleSessions},
	"PUT /api/settings/sessions": {
		Body:    []apiField{{Name: "session_idle_days", Type: "integer", Required: true, About: "Days without use before someone is signed out, 1 to 90."}, {Name: "session_max_days", Type: "integer", Required: true, About: "Days before everyone has to sign in again, 1 to 365."}},
		Example: apiExampleSessions, Answer: apiExampleSessions,
		Errors: []apiError{apiBadBody, {400, "INVALID_SETTINGS", "Something is missing. Both are needed."}, {400, "INVALID_SESSION_LENGTH", "The days are out of range, or the first is longer than the second."}, apiNotJSON},
	},
	"GET /api/settings/network":             {Answer: apiExampleNetNow, Errors: []apiError{apiConfigFile}},
	"POST /api/settings/network/phone-test": {Status: 201, Example: `{}`, Answer: `{"id": "` + apiExampleAttempt + `", "public_address": "https://mum.example.com", "expires_at": "2026-12-20T09:10:00Z"}`, Errors: []apiError{apiNotJSON}},
	"GET /api/settings/network/phone-test/{test}": {
		Path: []apiField{{Name: "test", About: "The `id` of the test."}}, Answer: `{"reached_at": "2026-12-20T09:01:00Z"}`, Errors: []apiError{apiTestEnded},
	},
	"PATCH /api/settings/network": {
		Body: []apiField{{Name: "public_address", Type: "string", Required: true, About: "The address people outside your network use, starting with `http://` or `https://` and without a path. It can be empty."},
			{Name: "listen", Type: "string", Required: true, About: "The IP address and port MUM answers on. `127.0.0.1:5699` is only this computer, `0.0.0.0:5699` every network it is connected to."},
			{Name: "trusted_proxies", Type: "strings", Required: true, About: "The addresses or ranges of your own reverse proxies. MUM believes what they say about who is visiting."},
			{Name: "secure_cookies", Type: "boolean", Required: true, About: "Whether signing in only works over `https://`."}, {Name: "open_browser", Type: "boolean", Required: true, About: "Whether MUM opens in the browser when it starts. It does nothing in Docker."},
			{Name: "frame_sites", Type: "strings", Required: true, About: "The websites that may show MUM inside their own pages, up to 20. Leave the list empty to allow none."}},
		Example: `{` + apiExampleNetwork + `}`, Answer: apiExampleNetNow,
		Errors: []apiError{apiBadBody, {400, "INVALID_SETTINGS", "Something is missing. All six are needed."}, {400, "INVALID_URL", "The public address isn't valid or has a path."}, {400, "INVALID_FRAME_SITES", "A website isn't a plain address, or there are more than 20."},
			{400, "INVALID_LISTEN", "It isn't an IP address and a port."}, {400, "INVALID_PROXIES", "A trusted proxy isn't an IP address or range."}, {409, "SETTING_FIXED", "You changed something that is set where MUM is started. `fixed_by` says where."},
			{409, "ADDRESS_UNAVAILABLE", "MUM can't use this address and port. Another program may be using the port."}, apiConfigFile, apiNotJSON, {500, "CONFIG_NOT_SAVED", "The public address and websites were saved, but MUM couldn't write its settings file."}},
	},
	"PUT /api/settings/log-level": {
		Body:    []apiField{{Name: "log_level", Type: "string", Required: true, About: "The least important kind of message to write.", Values: apiLogLevels}},
		Example: `{"log_level": "debug"}`, Answer: `{"log_level": "debug"}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_LOG_LEVEL", "It isn't one of these."}, {409, "SETTING_FIXED", "It is set where MUM is started. `log_level_fixed_by` of **Get facts about this installation** says where."}, apiConfigFile, apiNotJSON, {500, "CONFIG_NOT_SAVED", "MUM couldn't write its settings file."}},
	},
	"PUT /api/settings/home-message": {
		Body: []apiField{{Name: "title", Type: "string", Required: true, About: "A title above the message, up to 100 characters. It can be empty."},
			{Name: "text", Type: "string", Required: true, About: "The message, up to 1000 characters. Lines are kept and web addresses can be opened. An empty text, with an empty title, removes the message."}},
		Example: `{"title": "Maintenance", "text": "The servers are off on Saturday morning."}`, Answer: `{"message": {"title": "Maintenance", "text": "The servers are off on Saturday morning."}}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_MESSAGE", "The title or text is missing or too long, or there is a title without a text."}, apiNotJSON},
	},
	"GET /api/settings/profiles": {Answer: `{"enabled": true}`},
	"PUT /api/settings/profiles": {
		Body:    []apiField{{Name: "enabled", Type: "boolean", Required: true, About: "Whether people have profiles."}},
		Example: `{"enabled": true}`, Answer: `{"enabled": true}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_SETTING", "`enabled` is missing."}, apiNotJSON},
	},
	"GET /api/settings/sign-in": {Answer: apiExampleSignIn},
	"PUT /api/settings/sign-in": {
		Body: []apiField{{Name: "service_sign_in", Type: "boolean", Required: true, About: "Whether people can sign in with their media server account."}, {Name: "service_sign_in_admins", Type: "boolean", Required: true, About: "Whether people with admin roles can too, on its own. Changing it needs Administrator."},
			{Name: "authenticator_required_for", Type: "string", About: "Who has to use an authenticator app. Leave it out to keep it. Only the owner can change it.", Values: authenticatorRequirements}},
		Example: `{"service_sign_in": true, "service_sign_in_admins": false, "authenticator_required_for": "administrators"}`, Answer: apiExampleSignIn,
		Errors: slices.Concat(apiSignInErrors, []apiError{{403, "ADMINISTRATOR_ONLY", "You change `service_sign_in_admins` without being an administrator."}, {403, "OWNER_ONLY", "You change `authenticator_required_for` without being the owner."}, {409, "AUTHENTICATOR_NEEDED", "You choose someone who has to use an authenticator app, but have none yourself."}}),
	},
	"GET /api/settings/sign-in/passwordless": {
		Answer: `{"accounts": [{"uuid": "` + apiExamplePerson + `", "username": "alex", "email": null, "is_admin": false, "avatar_url": "/api/service-avatars/12?…", "servers": [{"name": "Home", "service_type": "plex"}]}]}`,
	},
	"GET /api/settings/runtime-info": {
		Answer: `{"actor_uuid": "` + apiExampleActor + `", "version": "v2026.12.27-beta.3", "go_version": "go1.27.3", "platform": "linux/amd64", "timezone": "UTC", "timezone_offset_seconds": 0, "database_type": "SQLite", "database_version": "3.54.1", "database_file": "/data/mum.db", "data_directory": "/data",
 "log_storage": "SQLite log_entries; process output", "build_revision": null, "build_modified": null, "log_level": "info", "log_level_fixed_by": null}`,
		Errors: []apiError{{400, "INVALID_RUNTIME_QUERY", "This address takes no choices."}},
	},

	"GET /api/settings/discord": {Answer: apiExampleDiscordNow},
	"PATCH /api/settings/discord": {
		Body: []apiField{apiSavedRev, {Name: "enable_oauth", Type: "boolean", About: "Turns Discord on. It needs a client ID and secret."}, {Name: "client_id", Type: "string", About: "The client ID of your application at Discord."},
			{Name: "client_secret", Type: "string", About: "Its client secret. Leave it out to keep the saved one."}, {Name: "guild_id", Type: "string", About: "Your Discord server's ID. An invite link sets it."},
			{Name: "server_invite_url", Type: "string", About: "An invite link to your Discord server that never expires."}, {Name: "redirect_uri_invite", Type: "string or null", About: "Where Discord sends people back to: this MUM's address with `/api/discord/callback`."},
			{Name: "default_require_discord_auth", Type: "boolean", About: "New invites ask for a Discord account."}, {Name: "default_require_discord_guild_membership", Type: "boolean", About: "New invites also ask people to be on your Discord server."},
			{Name: "sign_in_enabled", Type: "boolean", About: "People can sign in with Discord."}, {Name: "sign_in_admins", Type: "boolean", About: "People with admin roles can too. Changing it needs Administrator."},
			{Name: "add_members", Type: "boolean", About: "Invites that ask for your Discord server add people to it when they connect Discord. It needs an invite link, and MUM's Discord bot with the same application. While the bot can't do it, people join with the invite link."},
			{Name: "allow_sign_in", Type: "boolean", About: "`true` lets MUM use an application that waits (`sign_in_waiting`). Only for administrators."}},
		Example: `{"revision": 1, ` + apiExampleDiscord + `, "client_secret": "the client secret"}`, Answer: apiExampleDiscordNow,
		Errors: []apiError{apiBadBody, {400, "DISCORD_REVISION_REQUIRED", "The revision is missing."}, {400, "INVALID_DISCORD_SETTINGS", "An ID, a link or the secret isn't valid."}, {400, "DISCORD_CREDENTIALS_REQUIRED", "Discord needs a client ID and secret to be turned on."},
			{400, "DISCORD_OAUTH_REQUIRED", "The other choices need Discord to be on."}, {403, "FORBIDDEN", "A permission is missing. Changing who can sign in with Discord also needs Sign-in Settings, and `allow_sign_in` needs Administrator."}, {403, "ADMINISTRATOR_ONLY", "You change `sign_in_admins` without being an administrator."}, {400, "DISCORD_GUILD_REQUIRED", "Asking for membership, or adding people, needs an invite link."}, apiSettingsStale, apiNotJSON,
			{422, "DISCORD_FEATURE_UNAVAILABLE", "Something was sent that MUM doesn't have, such as its own authorize address."}, {422, "DISCORD_INVITE_EXPIRES", "The invite link expires."}, {422, "DISCORD_INVITE_INVALID", "Discord doesn't know the invite link."},
			{502, "DISCORD_VERIFICATION_FAILED", "Discord refused the client ID and secret, or couldn't check them."}, {502, "DISCORD_UNREACHABLE", "Discord couldn't be reached to check the invite link."}},
	},
	"GET /api/settings/discord/add-members": {
		Answer: `{"problem": "no_permission", "invite_url": "https://discord.com/oauth2/authorize?client_id=123456789012345678&permissions=19457&scope=bot+applications.commands&guild_id=223456789012345678"}`,
		Errors: []apiError{{409, "DISCORD_GUILD_REQUIRED", "No invite link to your Discord server is saved."}, {409, "DISCORD_KEY_LOST", "The file `discord.key` is gone, so the bot's token can't be read."},
			{422, "DISCORD_TOKEN_REFUSED", "Discord doesn't accept the bot's token."}, {502, "DISCORD_UNREACHABLE", "Discord couldn't be reached."}},
	},
	"POST /api/settings/discord/test": {
		Body: []apiField{{Name: "type", Type: "string", About: "What to test.", Values: []string{"oauth"}}}, Example: `{"type": "oauth"}`, Answer: `{"success": true, "message": "Discord accepted the client ID and secret, and the invite link works"}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_DISCORD_TEST", "`type` isn't one of these."}, apiNotJSON},
	}, "GET /api/settings/discord-bot": {Answer: apiExampleDiscordBot},
	"PUT /api/settings/discord-bot": {
		Body: []apiField{apiSavedRev, {Name: "enabled", Type: "boolean", About: "Turns the bot on. It needs a saved token."},
			{Name: "live_message", Type: "object", About: "The live message. What is left out is off.", Fields: []apiField{
				{Name: "enabled", Type: "boolean", About: "Keeps the message up to date. It needs a channel."},
				{Name: "channel_id", Type: "string", About: "The channel it is in, or empty for none."},
				{Name: "show_people", Type: "boolean", About: "Adds the MUM name of who is watching to streams."},
				{Name: "shows", Type: "object", About: "What it shows.", Fields: []apiField{{Name: "status", Type: "boolean", About: "Whether each server is online."}, {Name: "streams", Type: "boolean", About: "What is playing."}, {Name: "transcoding", Type: "boolean", About: "How many streams are transcoding."}, {Name: "bandwidth", Type: "boolean", About: "How much bandwidth the streams use."}, {Name: "library_totals", Type: "boolean", About: "How many items the chosen libraries have."}, {Name: "downloads", Type: "boolean", About: "What the Arr apps are downloading."}, {Name: "statistics", Type: "boolean", About: "A Statistics button. It counts everything played on the chosen servers, without names."}}},
			}},
			{Name: "servers", Type: "integers", About: "The IDs of the media servers it shows. The others are left out."}, {Name: "libraries", Type: "integers", About: "The IDs of the libraries whose totals it shows. A library only counts while its server is shown too."},
			{Name: "statistics_channels", Type: "object", About: "The statistics channels. What is left out is off.", Fields: []apiField{
				{Name: "enabled", Type: "boolean", About: "Makes the channels and keeps them up to date. It needs a Discord server."},
				{Name: "discord_server_id", Type: "string", About: "The Discord server they are in, or empty for none."},
				{Name: "layout", Type: "string", About: "One category with the numbers of all chosen servers added up, or a category for each server. Left out, it is `one_category`.", Values: []string{layoutOneCategory, layoutPerServer}},
				{Name: "shows", Type: "object", About: "What gets a channel.", Fields: []apiField{{Name: "status", Type: "boolean", About: "Whether each server is online."}, {Name: "streams", Type: "boolean", About: "How many streams there are."}, {Name: "transcoding", Type: "boolean", About: "How many streams are transcoding."}, {Name: "bandwidth", Type: "boolean", About: "How much bandwidth the streams use."}, {Name: "library_totals", Type: "boolean", About: "How many items each chosen library has."}}},
				{Name: "servers", Type: "integers", About: "The IDs of the media servers they include."}, {Name: "libraries", Type: "integers", About: "The IDs of the libraries that get a channel. A library only counts while its server is included too."}}},
			{Name: "requests", Type: "object", About: "Requesting with /request in Discord, and reporting problems with /issue. What is left out is off.", Fields: []apiField{
				{Name: "enabled", Type: "boolean", About: "Adds /request to the Discord server. It needs a Discord server."},
				{Name: "discord_server_id", Type: "string", About: "The Discord server people request in, or empty for none."},
				{Name: "channel_id", Type: "string", About: "The only channel the commands answer in, or empty for any channel."},
				{Name: "review_channel_id", Type: "string", About: "Where new requests are posted with buttons to approve and decline them, or empty for only in MUM. The messages show who asked."},
				{Name: "issues", Type: "boolean", About: "Also adds /issue, so people can report problems with titles on your media servers. It only counts while `enabled` is true."}}},
			{Name: "maintenance", Type: "object", About: "Shows media servers as under maintenance instead of offline. What is left out is off or empty.", Fields: []apiField{
				{Name: "enabled", Type: "boolean", About: "Turns it on. It needs at least one server."},
				{Name: "servers", Type: "integers", About: "The IDs of the media servers under maintenance. Discord only shows those that the live message or the statistics channels include."},
				{Name: "reason", Type: "string", About: "What is going on, up to 200 characters. Everyone who can read the live message sees it."},
				{Name: "ends_at", Type: "string or null", About: "When the servers should be back, within a year. Maintenance turns itself off then. `null` keeps it on until it is turned off."}}}},
		Example: `{"revision": 3, "enabled": true, "live_message": {"enabled": true, "channel_id": "323456789012345678", "show_people": false, "shows": {"status": true, "streams": true, "transcoding": true, "bandwidth": false, "library_totals": true, "downloads": false, "statistics": true}}, "servers": [1], "libraries": [2],
		 "statistics_channels": {"enabled": true, "discord_server_id": "223456789012345678", "layout": "one_category", "shows": {"status": true, "streams": true, "library_totals": true}, "servers": [1], "libraries": [2]},
		 "requests": {"enabled": true, "discord_server_id": "223456789012345678", "channel_id": "323456789012345680", "review_channel_id": "323456789012345681", "issues": true},
		 "maintenance": {"enabled": true, "servers": [1], "reason": "Moving to a bigger disk.", "ends_at": "2026-12-28T23:00:00Z"}}`,
		Answer: apiExampleDiscordBot,
		Errors: []apiError{apiBadBody, {400, "INVALID_DISCORD_BOT", "The revision is missing, or the channel's ID isn't one."}, {400, "DISCORD_TOKEN_REQUIRED", "The bot can't be turned on, or a channel chosen, before its token is saved."}, {400, "DISCORD_CHANNEL_REQUIRED", "The live message is on without a channel."}, {400, "INVALID_STATISTICS_CHANNELS", "The Discord server's ID isn't one, or there is no such layout."}, {400, "DISCORD_SERVER_REQUIRED", "The statistics channels or requests are on without a Discord server."}, {400, "INVALID_DISCORD_MAINTENANCE", "Maintenance is on without a server, its end has passed or is more than a year away, or the reason is too long."}, {400, "INVALID_DISCORD_REQUESTS", "An ID for requests isn't one, a channel is in another Discord server, or people would request and helpers approve in the same channel."},
			{409, "CONFLICT", "Someone else saved the settings meanwhile, or a server or library was removed. Read them again."}, {409, "DISCORD_KEY_LOST", "The file `discord.key` is gone, so the token can't be read. Save it again."}, apiNotJSON,
			{422, "DISCORD_CHANNEL_UNKNOWN", "The bot can't see the channel, or messages can't be posted in it."}, {422, "DISCORD_SERVER_UNKNOWN", "The bot isn't in the Discord server chosen for the statistics channels or for requests."}, apiDiscordToken, apiDiscordAway},
	},
	"PUT /api/settings/discord-bot/token": {
		Body:    []apiField{apiSavedRev, {Name: "token", Type: "string", Required: true, About: "The token from the Bot page of your application in Discord's Developer Portal."}},
		Example: `{"revision": 1, "token": "the bot's token"}`, Answer: apiExampleDiscordBot,
		Errors: []apiError{apiBadBody, {400, "INVALID_DISCORD_TOKEN", "The revision is missing, or the text can't be a token."}, {409, "CONFLICT", "Someone else saved the settings meanwhile. Read them again."}, apiNotJSON, apiDiscordToken, apiDiscordAway},
	},
	"GET /api/settings/discord-bot/channels": {
		Answer: `{"discord_servers": [{"id": "223456789012345678", "name": "Movie Night", "channels": [{"id": "323456789012345678", "name": "media-status"}]}]}`,
		Errors: []apiError{{400, "DISCORD_TOKEN_REQUIRED", "No token is saved yet."}, {409, "DISCORD_KEY_LOST", "The file `discord.key` is gone, so the token can't be read. Save it again."}, apiDiscordToken, apiDiscordAway},
	},

	"GET /api/settings/tmdb": {Answer: apiExampleTMDB},
	"PUT /api/settings/tmdb": {
		Body: []apiField{apiSavedRev, {Name: "api_key", Type: "string", Required: true, About: "TMDB's API Read Access Token or API Key."}}, Example: `{"revision": 1, "api_key": "the TMDB key"}`, Answer: apiExampleTMDB,
		Errors: []apiError{apiBadBody, {400, "INVALID_TMDB_KEY", "It doesn't look like a TMDB key."}, {400, "TMDB_KEY_REJECTED", "TMDB doesn't accept the key."}, apiSettingsStale, apiNotJSON,
			{503, "TMDB_UNAVAILABLE", "TMDB couldn't be reached to check the key."}},
	},
	"DELETE /api/settings/tmdb": {
		Body: []apiField{apiSavedRev}, Example: `{"revision": 2}`, Answer: `{"built_in": true, "revision": 3, "source": "built_in", "updated_at": "2026-12-23T18:30:00Z"}`,
		Errors: []apiError{apiBadBody, {400, "REVISION_REQUIRED", "The revision is missing."}, apiSettingsStale, apiNotJSON},
	},
	"GET /api/settings/discover": {Answer: `{"enabled": true, "requests_enabled": true, "revision": 1, "tmdb": true, "radarr_ready": true, "sonarr_ready": true, "lidarr_ready": false}`},
	"PUT /api/settings/discover": {
		Body:    []apiField{apiSavedRev, {Name: "enabled", Type: "boolean", Required: true, About: "Whether people can use Discover."}, {Name: "requests_enabled", Type: "boolean", Required: true, About: "Whether they can request titles."}},
		Example: `{"revision": 1, "enabled": true, "requests_enabled": true}`, Answer: `{"saved": true}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_DISCOVER_SETTINGS", "The revision or a switch is missing."}, {409, "DISCOVER_SETTINGS_CHANGED", "The settings changed since they were read. Read them again."}, apiNotJSON},
	},
	"GET /api/settings/request-limits": {Answer: `{` + apiExampleRequestLimits + `}`},
	"PUT /api/settings/request-limits": {
		Body: []apiField{apiSavedRev, {Name: "movie_limit", Type: "integer or null", About: "How many movies one person can request, 1 to 1000. `null` is no limit."}, {Name: "movie_days", Type: "integer", Required: true, About: "In how many days, 1 to 365."},
			{Name: "season_limit", Type: "integer or null", About: "The same for seasons of shows."}, {Name: "season_days", Type: "integer", Required: true, About: "In how many days."},
			{Name: "album_limit", Type: "integer or null", About: "The same for albums."}, {Name: "album_days", Type: "integer", Required: true, About: "In how many days."}},
		Example: `{` + apiExampleRequestLimits + `}`, Answer: `{"saved": true}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_REQUEST_LIMITS", "A number or the revision is missing or out of range."}, {409, "REQUEST_LIMITS_CHANGED", "The limits changed since they were read. Read them again."}, apiNotJSON},
	},

	"GET /api/settings/scheduled-tasks": {
		Answer: `{"actor_uuid": "` + apiExampleActor + `", "checkpoint_error": false, "configuration_available": true, "runtime_available": true, "generated_at": "2026-12-23T18:30:00Z", "tasks": [{"server_id": 1, "server_name": "Home", "provider": "plex", "scope": "libraries", "revision": 1,
 "server_revision": 5, "enabled": true, "interval_seconds": 3600, "state": "scheduled", "next_run_time": "2026-12-23T19:00:00Z", "started_at": "2026-12-23T18:00:00Z", "finished_at": "2026-12-23T18:00:04Z", "last_code": "SUCCEEDED", "attempts": 0, "progress": null,
 "queued_library_ids": [2]}]}`,
		Errors: []apiError{{400, "INVALID_TASK_QUERY", "This address takes no choices."}},
	},
	"GET /api/settings/image-cache": {
		Answer: `{"available": true, "limit_mb": 1024, "revision": 1, "usage_bytes": 52428800, "servers": [{"id": 1, "name": "Home", "provider": "plex", "mode": "global", "limit_mb": 1024, "usage_bytes": 41943040}],
 "catalogues": [{"id": "tmdb", "name": "TMDB", "mode": "override", "limit_mb": 256, "usage_bytes": 10485760}]}`,
	},
	"PUT /api/settings/image-cache": {
		Body: []apiField{apiSavedRev, {Name: "limit_mb", Type: "integer", Required: true, About: "The common limit in MB, 1 to 1048576."},
			{Name: "servers", Type: "objects", About: "Media servers to change. The others stay as they are.", Fields: []apiField{{Name: "id", Type: "integer", Required: true, About: "The server's `id`."}, apiCacheMode, apiCacheLimit}},
			{Name: "catalogues", Type: "objects", About: "Picture sources to change. The others stay as they are.", Fields: []apiField{{Name: "id", Type: "string", Required: true, About: "The source.", Values: imageCatalogueIDs()}, apiCacheMode, apiCacheLimit}}},
		Example: `{"revision": 1, "limit_mb": 2048, "servers": [{"id": 1, "mode": "override", "limit_mb": 512}], "catalogues": [{"id": "tmdb", "mode": "override", "limit_mb": 256}]}`, Answer: `{"revision": 2}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_CACHE_SETTINGS", "A mode or limit isn't valid, or something is listed twice."}, {404, "NOT_FOUND", "One of the servers doesn't exist."}, apiSettingsStale, apiNotJSON,
			{500, "IMAGE_CACHE_ENFORCEMENT_FAILED", "The settings were saved, but the pictures over the limit couldn't be deleted yet."}},
	},
	"POST /api/settings/image-cache/clear": {Answer: `{"cleared": true}`, Errors: []apiError{apiNoCache}},
	"POST /api/settings/image-cache/catalogues/{catalogue}/clear": {
		Path: []apiField{{Name: "catalogue", Type: "string", Required: true, About: "The picture source.", Values: imageCatalogueIDs()}}, Answer: `{"cleared": true}`, Errors: []apiError{{404, "NOT_FOUND", "There is no such source."}, apiNoCache},
	},
	"POST /api/servers/{server}/image-cache/clear": {Path: apiServerPath, Answer: `{"cleared": true}`, Errors: []apiError{apiNoServer, apiNoCache}},

	"GET /api/audit-events": {
		Query: []apiField{{Name: "limit", Type: "integer", About: "How many, 1 to 50. 5 is the default."}}, Answer: `[{"id": 9, "timestamp": "2026-12-23T18:30:00Z", "event_type": "arr.keep_searching.update", "message": "What was done"}]`,
		Errors: []apiError{{400, "INVALID_AUDIT_QUERY", "`limit` is out of range, or something else was sent."}},
	},
	"POST /api/events": {
		Body: []apiField{{Name: "source", Type: "string", Required: true, About: "Where it comes from, up to 100 characters."}, {Name: "type", Type: "string", Required: true, About: "What kind of event it is, up to 100 characters."},
			{Name: "payload", Type: "object", Required: true, About: "Anything else, up to 64 KiB."}, {Name: "server_id", Type: "integer", About: "The media server it is about."}, {Name: "event_key", Type: "string", About: "Your own ID for it, up to 512 characters."},
			{Name: "occurred_at", Type: "string", About: "When it happened. Leave it out for now."}},
		Example: `{"source": "backup", "type": "finished", "payload": {"ok": true}}`, Status: 202, Answer: `{"accepted": true, "durable": false}`,
		Errors: []apiError{apiBadBody, {400, "EVENT_REJECTED", "Something is missing or too long. With 429, too many are waiting; with 503, MUM is shutting down or can't save."}, apiNotJSON},
	},
	"GET /api/settings/debug-logging": {Answer: apiExampleDebug},
	"PUT /api/settings/debug-logging": {
		Body:    []apiField{{Name: "provider", Type: "string", Required: true, About: "The media service, such as `plex`."}, apiTransport, {Name: "enabled", Type: "boolean", Required: true, About: "Turns it on for 24 hours, or off."}},
		Example: `{"provider": "jellyfin", "transport": "http", "enabled": true}`, Answer: apiExampleDebug,
		Errors: []apiError{apiBadBody, {400, "INVALID_DEBUG_LOGGING", "`enabled` is missing, or the service has no such log."}, apiNotJSON},
	},
	"GET /api/settings/debug-logging/entries": {
		Query: []apiField{{Name: "provider", Type: "string", Required: true, About: "The media service, such as `plex`."}, apiTransport, {Name: "limit", Type: "integer", About: "How many, 1 to 200. 50 is the default."}},
		Answer: `{"provider": "jellyfin", "transport": "http", "entries": [{"time": "2026-12-23T18:30:00Z", "server_id": 1, "server": "Home", "provider": "jellyfin", "transport": "http", "direction": "response", "method": "GET", "url": "http://jellyfin:8096/Users", "status": 200,
 "duration_ms": 12, "bytes": 116, "body": "[…]"}]}`,
		Errors: []apiError{{400, "INVALID_DEBUG_LOG_QUERY", "The service, `transport` or `limit` isn't valid."}, {403, "FORBIDDEN", "A permission is missing. It needs both View Logs and See IP Addresses."}},
	},
	"GET /api/settings/debug-logging/files/{name}": {
		Path: []apiField{{Name: "name", Type: "string", Required: true, About: "The file's `name` from **Get the debug logs**."}}, File: "application/x-ndjson", Errors: []apiError{{403, "FORBIDDEN", "A permission is missing. It needs both View Logs and See IP Addresses."}, {404, "NOT_FOUND", "There is no such file."}},
	},
	"DELETE /api/settings/debug-logging/files": {Answer: apiExampleDebug},

	"GET /api/health":               {Answer: `{"status": "ok"}`, Errors: []apiError{{503, "UNHEALTHY", "MUM can't use its database."}}},
	"GET /api/openapi/openapi.json": {File: "application/json"},
}

// The links to these pictures are made by MUM, and come with other answers.
var apiPictureDetails = map[string]apiDetail{
	"GET /api/media/images/{item}":                     apiPictureDetail("item"),
	"GET /api/media/collections/images/{collection}":   apiPictureDetail("collection"),
	"GET /api/media/backdrops/{item}":                  apiPictureDetail("item"),
	"GET /api/activity/images/{item}":                  apiPictureDetail("item"),
	"GET /api/activity/history-images/{item}":          apiPictureDetail("item"),
	"GET /api/activity/imported-history-images/{item}": apiPictureDetail("item"),
	"GET /api/profiles/{user}/posters/{kind}/{item}":   apiPictureDetail("user", "kind", "item"),
	"GET /api/activity/avatars/{item}":                 apiPictureDetail("item"),
	"GET /api/user-avatars/{item}":                     apiPictureDetail("item"),
	"GET /api/service-avatars/{item}":                  apiPictureDetail("item"),
	"GET /api/discord-avatars/{item}":                  apiPictureDetail("item"),
}

func apiPictureDetail(parts ...string) apiDetail {
	path := make([]apiField, len(parts))
	for i, part := range parts {
		path[i] = apiLinkPart(part)
	}
	return apiDetail{
		Path: path, Query: []apiField{apiLinkPart("s"), apiLinkPart("e"), apiLinkPart("g")}, Picture: true,
		Errors: []apiError{{403, "IMAGE_LINK_INVALID", "The link is wrong or has run out. Read what it came with again for a new one."}, {404, "NOT_FOUND", "There is no such picture, or not any more."}, {409, "CONFLICT", "The picture changed while it was fetched. Try again."},
			{502, "IMAGE_UNAVAILABLE", "The picture couldn't be loaded."}, {503, "IMAGE_PROXY_BUSY", "Too many pictures are being loaded. Try again in a second."}},
	}
}

func imageCatalogueIDs() []string {
	ids := make([]string, len(imageCatalogues))
	for i, c := range imageCatalogues {
		ids[i] = c.id
	}
	return ids
}
