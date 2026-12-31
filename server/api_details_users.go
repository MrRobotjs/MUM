package main

import "slices"

const (
	apiExamplePerson = "3f8f0f6e-6c1c-4a55-9d0b-0d6f8f0f2a11"
	apiExampleActor  = "8a0b6a1c-2c1c-4d2b-9a53-5f0a3f0b7c42"
	apiExampleRole   = "0f0a5d2e-7a35-4a5c-8a0e-6a1b1f1f9d10"
	apiExampleUser   = `"id": 12, "uuid": "` + apiExamplePerson + `", "user_type": "local", "username": "alex", "display_name": "Alex", "email": "alex@example.com",
 "external_email": "alex@example.com", "is_active": true, "created_at": "2026-12-01T18:30:00Z", "notes": "", "access_expires_at": null, "access_state": null,
 "admin_access_waiting": false, "roles": [{"id": "` + apiExampleRole + `", "name": "Requesters", "administrator": false, "description": null, "color": null, "icon": null, "badge_style": "default"}],
 "badges": [{"badge": "downloads", "badge_style": "default", "color": null, "description": "Allowed to download from this server.", "icon": "fa-solid fa-download", "name": "Downloads", "server_nickname": "Home", "service_type": "plex"}],
 "linked_service_count": 1, "linked_accounts": [{"uuid": "` + apiExampleService + `", "username": "alex", "server_nickname": "Home", "service_type": "plex"}], "linked_local_user": null, "avatar_character": 1, "avatar_color": "#8B83F6", "mum_last_login_at": "2026-12-20T09:00:00Z", "avatar_url": null,
 "server_id": null, "server_nickname": "", "service_type": "", "service_join_date": "2026-12-01T18:30:00Z", "external_user_id": null, "external_user_alt_id": null,
 "libraries": [], "allowed_library_ids": [], "has_all_libraries": false, "library_policy_known": false, "allow_downloads": null, "allow_live_tv": null,
 "allow_4k_transcode": null, "plex_home": null, "is_purge_whitelisted": null, "last_streamed_at": null, "last_streamed_source": null,
 "discord_user_id": null, "discord_username": null`
	apiExampleWho        = `"actor_uuid": "` + apiExampleActor + `", "user_uuid": "` + apiExamplePerson + `"`
	apiExampleExpectWho  = `"expected_actor_uuid": "` + apiExampleActor + `", "expected_user_uuid": "` + apiExamplePerson + `"`
	apiExampleActivation = `{` + apiExampleWho + `, "user_type": "local", "username": "alex", "is_active": true, "activation_revision": "1", "profile_revision": "1",
 "role_revision": "25", "can_activate": false, "can_deactivate": true, "availability": "available", "sessions_revoked": false}`
	apiExampleExpiry = `{` + apiExampleWho + `, "user_type": "local", "username": "alex", "is_active": true, "access_expires_at": null, "expiry_revision": "1",
 "profile_revision": "1", "activation_revision": "1", "role_revision": "25", "can_edit": true, "availability": "available", "sessions_revoked": false}`
	apiExampleCredentials = `{` + apiExampleWho + `, "username": "alex", "is_active": true, "has_password": true, "credential_revision": "1", "profile_revision": "1",
 "activation_revision": "1", "role_revision": "25", "can_set_username": false, "can_set_initial": false, "can_reset": true, "availability": "available", "sessions_revoked": false}`
	apiExampleNotes = `{` + apiExampleWho + `, "user_type": "local", "notes": "Friend of Sam", "note_revision": "2", "role_revision": "25", "link_revision": "1",
 "capabilities": {"edit_notes": true, "activation": false, "expiry": false, "provider_policy": false, "whitelist": false}}`
	apiExampleLimits = `{"movie_limit": 5, "movie_days": 7, "season_limit": null, "season_days": 7, "album_limit": null, "album_days": 7}`
)

// Fields and errors that several endpoints about users share.
var (
	apiUserPath     = []apiField{{Name: "user", Type: "string", Required: true, About: "The account's `uuid`."}}
	apiExpectActor  = apiField{Name: "expected_actor_uuid", Type: "string", Required: true, About: "Your own account's UUID: the `actor_uuid` you read."}
	apiExpectTarget = apiField{Name: "expected_user_uuid", Type: "string", Required: true, About: "The account to change: the `user_uuid` you read."}
	apiExpectActive = apiField{Name: "expected_is_active", Type: "boolean", Required: true, About: "The `is_active` you read."}
	apiProfileRev   = apiReadBack("profile_revision")
	apiActivateRev  = apiReadBack("activation_revision")
	apiRoleRev      = apiReadBack("role_revision")
	apiSignsOut     = apiField{Name: "acknowledge_revoke_sessions", Type: "boolean", Required: true, About: "Must be `true`: the change signs the person out everywhere."}
	apiOnlyMUM      = apiField{Name: "acknowledge_local_only", Type: "boolean", Required: true, About: "Must be `true`: only the MUM account changes, not the accounts on media servers."}

	apiForbidden   = apiError{403, "FORBIDDEN", "The caller isn't allowed to do this."}
	apiNotFound    = apiError{404, "NOT_FOUND", "There is no such account."}
	apiConflict    = apiError{409, "CONFLICT", "Something changed since it was read, or this can't be done now. Read it again."}
	apiBadChoice   = apiError{400, "INVALID_SELECTION", "This address takes no filters."}
	apiTooManyPass = apiError{429, "RATE_LIMITED", "Too many attempts from this address in a minute."}
	apiPassBusy    = apiError{503, "BUSY", "Too many passwords are being checked. Try again shortly."}
)

// apiReadBack is a revision sent back as it was read.
func apiReadBack(name string) apiField {
	return apiField{Name: name, Type: "string", Required: true, About: "The `" + name + "` you read."}
}

var apiUserDetails = map[string]apiDetail{
	"GET /api/users": {
		Sometimes: []apiField{{Name: "servers", About: "The person's accounts on media servers, for a MUM account."}, {Name: "no_server_access", About: "For a MUM account, whether they can't use any media server."},
			{Name: "plays", About: "How often the person watched something. Only for a MUM account with `people`."}, {Name: "watch_seconds", About: "How long the person watched, in seconds. Only for a MUM account with `people`."},
			{Name: "last_played", About: "What the person watched last. Only for a MUM account with `people`."}, {Name: "last_ip", About: "The IP address the person used last. Only for a MUM account with `people`."}},
		Query: []apiField{
			{Name: "page", Type: "integer", About: "The page. Leaving it out gives the first."},
			{Name: "page_size", Type: "integer", About: "How many on a page, 1 to 100. Leaving it out gives 50."},
			{Name: "sort", Type: "string", About: "The order. Leaving it out lists the newest entries first. People who never watched anything come last in both watching orders.",
				Values: []string{"created_desc", "created_asc", "username_asc", "username_desc", "last_streamed_desc", "last_streamed_asc"}},
			{Name: "people", Type: "string", About: "`true` lists each person once, with their media server accounts in `servers`. Accounts linked to nobody are listed on their own.", Values: []string{"true"}},
			{Name: "search", Type: "string", About: "Part of a name, email address or note."},
			{Name: "user_type", Type: "string", About: "Only the owner, the other MUM accounts (`local`), everyone with a MUM account including the owner (`mum`) or media server accounts (`service`).", Values: []string{"owner", "local", "mum", "service"}},
			{Name: "account_type", Type: "string", About: "Only MUM accounts with a MUM username (`username`), or those that sign in only through a media server (`server`).", Values: []string{"username", "server"}},
			{Name: "signed_in", Type: "string", About: "Only MUM accounts that have signed in to MUM (`true`) or never have (`false`).", Values: []string{"true", "false"}},
			{Name: "discord", Type: "string", About: "Only MUM accounts that linked Discord, or those that haven't.", Values: []string{"linked", "not_linked"}},
			{Name: "server_id", Type: "integer", About: "Only accounts on this media server."},
			{Name: "role_id", Type: "string", About: "Only accounts with this role."},
			{Name: "badge", Type: "string", About: "Only accounts with this badge on this type of server, such as `plex.home_user`. **List badges** has them."},
			{Name: "linked_to", Type: "string", About: "Only the media server accounts linked to this MUM account's UUID."},
			{Name: "unlinked", Type: "string", About: "`true` lists only media server accounts linked to nobody.", Values: []string{"true"}},
		},
		Answer: `[{` + apiExampleUser + `, "no_server_access": false, "plays": 42, "watch_seconds": 180000, "last_ip": "192.0.2.10", "last_played": {"title": "The Pilot", "parent_title": "A Show"}, "servers": [{"id": 31, "uuid": "` + apiExampleService + `", "username": "alex", "email": "alex@example.com", "server_id": 1, "server_nickname": "Home", "service_type": "plex",
 "libraries": ["Movies"], "has_all_libraries": false, "access_state": null, "access_expires_at": null, "service_join_date": "2026-12-01T18:30:00Z", "last_streamed_at": "2026-12-22T21:10:00Z", "last_played": {"title": "The Pilot", "parent_title": "A Show"}, "avatar_url": "/api/user-avatars/31?…", "badges": [{"badge": "downloads", "badge_style": "default", "color": null, "description": "Allowed to download from this server.", "icon": "fa-solid fa-download", "name": "Downloads", "server_nickname": "Home", "service_type": "plex"}]}]}]`,
		Meta: `{"pagination": {"page": 1, "page_size": 50, "total_items": 1, "total_pages": 1}}`,
		Errors: []apiError{{400, "INVALID_PAGE", "The page isn't valid."}, {400, "INVALID_PAGE_SIZE", "The page size isn't 1 to 100."}, {400, "INVALID_SORT", "There is no such order."},
			{400, "INVALID_USER_TYPE", "There is no such type of account."}, {400, "INVALID_ACCOUNT_TYPE", "`account_type` isn't `username` or `server`."},
			{400, "INVALID_SIGNED_IN", "`signed_in` isn't `true` or `false`."}, {400, "INVALID_DISCORD_FILTER", "`discord` isn't `linked` or `not_linked`."}, {400, "INVALID_ID", "The server's ID isn't valid."},
			{400, "INVALID_ROLE_FILTER", "The role's ID isn't valid."}, {400, "INVALID_BADGE_FILTER", "There is no such badge."}},
	},
	"GET /api/users/{user}": {Path: apiUserPath, Answer: `{` + apiExampleUser + `}`, Errors: []apiError{apiNotFound}},
	"POST /api/users": {
		Body: []apiField{
			{Name: "username", Type: "string", Required: true, About: "What the person signs in with, up to 255 characters."},
			{Name: "password", Type: "string", Required: true, About: "The person's password, at least 12 characters."},
			{Name: "role_ids", Type: "strings", About: "The IDs of roles to give the account."},
			{Name: "snapshot_revision", Type: "integer", About: "The revision of the list of roles you chose from. Needed when `role_ids` has any."},
		},
		Example: `{"username": "alex", "password": "a long password"}`,
		Status:  201,
		Answer:  `{"uuid": "` + apiExamplePerson + `", "username": "alex", "role_ids": []}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_USERNAME", "The username is empty or too long."}, {400, "INVALID_PASSWORD", "The password is too short or too long."},
			{400, "INVALID_ROLES", "A role is listed twice, or the revision is missing."}, apiForbidden, apiNotHeld, {409, "USERNAME_TAKEN", "Someone already has that username."},
			apiConflict, apiNotJSON, apiTooManyPass, apiPassBusy},
	},
	"POST /api/users/sync-all": {
		Sometimes: []apiField{{Name: "results.message", About: "What went wrong on that server."}},
		Answer: `{"results": [{"server_id": 1, "server_name": "Home", "service_type": "plex", "success": true, "added": 1, "updated": 4, "removed": 0}],
 "summary": {"total_servers": 1, "successful": 1, "failed": 0, "total_added": 1, "total_updated": 4, "total_removed": 0}}`,
		Errors: []apiError{{409, "SYNC_BUSY", "Another sync is running."}},
	},
	"GET /api/users/{user}/activation": {Path: apiUserPath, Answer: apiExampleActivation, Errors: []apiError{apiBadChoice, apiForbidden, apiNotFound}},
	"PUT /api/users/subscriptions/shown": {
		Body: []apiField{{Name: "user_uuids", Type: "strings", Required: true, About: "The people, by the `uuid` of their MUM accounts, 1 to 1,000, each once."},
			{Name: "shown", Type: "boolean", Required: true, About: "`false` hides the Subscription page, the plans and their prices from them, so you manage their access by hand."}},
		Example: `{"user_uuids": ["` + apiExamplePerson + `"], "shown": false}`,
		Answer:  `{"changed": ["` + apiExamplePerson + `"], "kept": [{"user_uuid": "9f1c2e4a-7b3d-4c58-8a6e-0d5f2b7c1e93", "reason": "on_plan"}]}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_USERS", "Nobody or more than 1,000 people were chosen, someone was named twice, or `shown` is missing."}, apiForbidden,
			apiSubscriptionsOff, apiNotJSON},
	},
	"PUT /api/users/{user}/activation": {
		Path: apiUserPath,
		Body: []apiField{apiExpectActor, apiExpectTarget, apiActivateRev, apiProfileRev, apiRoleRev, apiExpectActive,
			{Name: "is_active", Type: "boolean", Required: true, About: "`true` to activate the account, `false` to deactivate it."}, apiSignsOut, apiOnlyMUM},
		Example: `{` + apiExampleExpectWho + `, "activation_revision": "1", "profile_revision": "1", "role_revision": "25", "expected_is_active": true, "is_active": false,
 "acknowledge_revoke_sessions": true, "acknowledge_local_only": true}`,
		Answer: apiExampleActivation,
		Errors: []apiError{apiBadBody, {400, "INVALID_ACTIVATION", "The state is missing, or one of the two confirmations is."}, apiForbidden, apiNotFound, apiConflict, apiNotJSON},
	},
	"GET /api/users/{user}/expiry": {Path: apiUserPath, Answer: apiExampleExpiry, Errors: []apiError{apiBadChoice, apiForbidden, apiNotFound}},
	"PUT /api/users/{user}/expiry": {
		Path: apiUserPath,
		Body: []apiField{apiExpectActor, apiExpectTarget, apiReadBack("expiry_revision"), apiProfileRev, apiActivateRev, apiRoleRev, apiExpectActive,
			{Name: "expected_access_expires_at", Type: "string or null", Required: true, About: "The `access_expires_at` you read."},
			{Name: "access_expires_at", Type: "string or null", Required: true, About: "When the account expires, in the future and in UTC, such as `2027-06-30T00:00:00Z`; `null` for never."}, apiSignsOut, apiOnlyMUM},
		Example: `{` + apiExampleExpectWho + `, "expiry_revision": "1", "profile_revision": "1", "activation_revision": "1", "role_revision": "25", "expected_is_active": true,
 "expected_access_expires_at": null, "access_expires_at": "2027-06-30T00:00:00Z", "acknowledge_revoke_sessions": true, "acknowledge_local_only": true}`,
		Answer: apiExampleExpiry,
		Errors: []apiError{apiBadBody, {400, "INVALID_EXPIRY", "The date isn't a future one in the right form, or something needed is missing."}, apiForbidden, apiNotFound, apiConflict, apiNotJSON},
	},
	"GET /api/users/{user}/local-credentials": {Path: apiUserPath, Answer: apiExampleCredentials, Errors: []apiError{apiBadChoice, apiForbidden, apiNotFound}},
	"GET /api/users/{user}/authenticator":     {Path: apiUserPath, Answer: `{"enabled": true, "enabled_at": "2026-12-20T09:00:00Z"}`, Errors: []apiError{{403, "FORBIDDEN", "You aren't the owner, or it is your own account."}, apiNotFound}},
	"POST /api/users/{user}/authenticator/turn-off": {
		Path: apiUserPath, Body: []apiField{{Name: "current_owner_password", Type: "string", Required: true, About: "Your own MUM password, to confirm it is you."}},
		Example: `{"current_owner_password": "a long password"}`, Answer: `{"enabled": false, "enabled_at": null}`,
		Errors: []apiError{apiBadBody, {403, "FORBIDDEN", "You aren't the owner, or it is your own account."}, apiWrongPassword, apiNotFound, {409, "AUTHENTICATOR_OFF", "They have no authenticator app."},
			{409, "CONFLICT", "Your password changed meanwhile. Try again."}, apiNotJSON, apiTooManyPass, apiPassBusy},
	},
	"PUT /api/users/{user}/local-credentials": {
		Path: apiUserPath,
		Body: []apiField{apiExpectActor, apiExpectTarget,
			{Name: "expected_username", Type: "string", Required: true, About: "The `username` you read."},
			{Name: "expected_has_password", Type: "boolean", Required: true, About: "The `has_password` you read."},
			apiReadBack("credential_revision"), apiProfileRev, apiActivateRev, apiRoleRev,
			{Name: "operation", Type: "string", Required: true, About: "`set_initial` gives an account its first password; `reset` replaces the one it has.", Values: []string{"set_initial", "reset"}},
			{Name: "new_username", Type: "string", About: "A new username, for an account whose `can_set_username` is true."},
			{Name: "current_owner_password", Type: "string", Required: true, About: "Your own password, to confirm it is you."},
			{Name: "new_password", Type: "string", Required: true, About: "The person's new password, at least 12 characters."},
			{Name: "confirm_password", Type: "string", Required: true, About: "The new password again."}, apiSignsOut, apiOnlyMUM},
		Example: `{` + apiExampleExpectWho + `, "expected_username": "alex", "expected_has_password": true, "credential_revision": "1", "profile_revision": "1", "activation_revision": "1",
 "role_revision": "25", "operation": "reset", "current_owner_password": "your own password", "new_password": "a new long password", "confirm_password": "a new long password",
 "acknowledge_revoke_sessions": true, "acknowledge_local_only": true}`,
		Answer: apiExampleCredentials,
		Errors: []apiError{apiBadBody, {400, "INVALID_CREDENTIAL_CHANGE", "The passwords don't match or are too short, the username isn't valid, or a confirmation is missing."},
			apiForbidden, {403, "CURRENT_PASSWORD_INVALID", "Your own password is wrong."}, apiNotFound, apiConflict, apiNotJSON, apiTooManyPass, apiPassBusy},
	},
	"POST /api/users/{user}/sessions/sign-out": {
		Path: apiUserPath, Answer: `{"user_uuid": "` + apiExamplePerson + `", "ended": 2}`, Errors: []apiError{apiForbidden, apiNotFound},
	},
	"GET /api/users/{user}/notes": {Path: apiUserPath, Answer: apiExampleNotes, Errors: []apiError{apiBadChoice, apiForbidden, apiNotFound}},
	"PUT /api/users/{user}/notes": {
		Path: apiUserPath,
		Body: []apiField{apiExpectActor, apiExpectTarget, apiReadBack("note_revision"), apiRoleRev, apiReadBack("link_revision"),
			{Name: "notes", Type: "string", Required: true, About: "The new notes, up to 16,384 characters. Empty removes them."}},
		Example: `{` + apiExampleExpectWho + `, "note_revision": "1", "role_revision": "25", "link_revision": "1", "notes": "Friend of Sam"}`,
		Answer:  apiExampleNotes,
		Errors:  []apiError{apiBadBody, {400, "INVALID_NOTES", "The notes are missing or too long."}, apiForbidden, apiNotFound, apiConflict, apiNotJSON},
	},
	"GET /api/users/{user}/request-limits": {
		Path: apiUserPath,
		Answer: `{"custom": true, "revision": 1, "limits": ` + apiExampleLimits + `, "plan": {"name": "VIP", "limits": ` + apiExampleLimits + `}, "defaults": ` + apiExampleLimits + `, "exempt": false,
 "used": {"movies": 2, "seasons": 0, "albums": 0}}`,
		Errors: []apiError{{404, "USER_NOT_FOUND", "There is no such MUM account."}},
	},
	"PUT /api/users/{user}/request-limits": {
		Path: apiUserPath,
		Body: slices.Concat([]apiField{
			{Name: "revision", Type: "integer", Required: true, About: "The `revision` you read; `0` while the person has no limits of their own."},
			{Name: "custom", Type: "boolean", Required: true, About: "`true` gives the person these limits, `false` puts them back on the default ones."}},
			apiLimit("movie", "movies"), apiLimit("season", "seasons"), apiLimit("album", "albums")),
		Example: `{"revision": 0, "custom": true, "movie_limit": 5, "movie_days": 7, "season_limit": null, "season_days": 7, "album_limit": null, "album_days": 7}`,
		Answer:  `{"saved": true}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_REQUEST_LIMITS", "A limit isn't 1 to 1,000, or its days aren't 1 to 365."}, {404, "USER_NOT_FOUND", "There is no such MUM account."},
			{409, "REQUEST_LIMITS_CHANGED", "The limits changed since they were read. Read them again."}, apiNotJSON},
	},
	"GET /api/users/{user}/debug": {
		Sometimes: []apiField{{Name: "user_info.server_name", About: "The server, for an account on a media server."}, {Name: "user_info.service_type", About: "The kind of server."}, {Name: "user_info.external_user_id", About: "The account's ID there."}, {Name: "user_info.external_user_alt_id", About: "Its other ID there, for Plex."}},
		Path:      apiUserPath,
		Answer: `{"user_info": {"username": "alex", "user_uuid": "` + apiExamplePerson + `", "user_type": "local"}, "has_data": true, "service_data": [
 {"server_id": 1, "server_name": "Home", "service_type": "plex", "service_settings": {}, "raw_data": {"service_uuid": "` + apiExampleRole + `", "external_user_id": "1234",
 "external_username": "alex", "external_email": "alex@example.com", "is_active": true, "allowed_library_ids": ["1"], "allow_downloads": false, "access_expires_at": null}}]}`,
		Errors: []apiError{apiForbidden, apiNotFound, {409, "CONFLICT", "The person has too many accounts to show."}},
	},
	"GET /api/users/servers": {
		Answer: `[{"id": 1, "server_nickname": "Home", "service_type": "plex", "color": "#e5a00d", "effective_active": true,
 "capabilities": ["users.libraries.update", "users.downloads.update", "users.live_tv.update", "users.plex_home.update"]}]`,
	},
	"GET /api/users/servers/{server}/libraries": {
		Path:   apiServerPath,
		Answer: `[{"id": 7, "external_id": "1", "name": "Movies", "library_type": "movie"}]`,
		Errors: []apiError{apiNoServer},
	},
	"GET /api/badges": {
		Answer: `{"servers": [{"server_id": 1, "server_nickname": "Home", "service_type": "plex", "color": null, "badges": [
 {"badge": "home_user", "name": "Home User", "description": "In the server owner's Plex Home.", "icon": "fa-solid fa-house", "badge_style": "default", "count": 3}]}]}`,
	},
}

// apiLimit is one kind's request limit and the days it covers.
func apiLimit(kind, many string) []apiField {
	return []apiField{
		{Name: kind + "_limit", Type: "integer or null", About: "How many " + many + " the person may request, 1 to 1,000; `null` for no limit."},
		{Name: kind + "_days", Type: "integer", About: "Over how many days, 1 to 365."},
	}
}
