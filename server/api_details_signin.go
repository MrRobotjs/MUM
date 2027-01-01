package main

import (
	"slices"
	"strings"
)

const (
	apiExampleToken   = "qT8xV2mK5wR9bN3hJ7cL1fD4gS6pY0zA-eU_iO2kXvM"
	apiExampleSession = "6d2f8b1a-4c7e-4f39-a5d0-8e1b3c9f7a62"
	apiExampleMe      = `{"id": 12, "uuid": "` + apiExamplePerson + `", "username": "alex", "display_name": "Alex", "user_type": "local", "is_active": true,
 "created_at": "2026-12-01T18:30:00Z", "has_admin_access": false, "permissions": ["request_movies"], "admin_access_waiting": false, "admin_access_paused": false}`
	apiExampleSignedIn = `"access_token": "` + apiExampleToken + `", "user": ` + apiExampleMe

	apiExampleRecoveryCodes = `{"recovery_codes": ["k7mq-2xhd", "9wpt-c4vb", "h3nr-8yfg", "b6zs-m2qk", "x4dj-7tcw", "p8vf-3hnm", "r2kb-9gxs", "c5yt-w6zd", "n7qh-4mpj", "f3sx-8bkr"]}`

	apiExampleAvatar      = `{"user_uuid": "` + apiExamplePerson + `", "avatar_revision": 2, "avatar_character": 1, "avatar_color": "#8B83F6"}`
	apiExampleDisplay     = `{"user_uuid": "` + apiExamplePerson + `", "profile_revision": 4, "display": {"mode": "named", "time_format": "24", "time_zone": "Europe/Paris", "country": null}}`
	apiExamplePreferences = `{"user_uuid": "` + apiExamplePerson + `", "profile_revision": 5, "sync_enabled": true, "preferences": {"stream_counter": true}}`
)

// Fields and errors that several endpoints about signing in share.
const apiExampleNotificationSettings = `{"topics": [{"id": "request_available", "in_mum": true, "on_devices": true, "group": "yours", "always_in_mum": false}, {"id": "your_plan", "in_mum": true, "on_devices": true, "group": "yours", "always_in_mum": true}],
 "hide_details": false, "devices": [{"id": 4, "user_agent": "Mozilla/5.0", "this_device": true, "created_at": "2026-12-20T09:00:00Z", "last_used_at": "2026-12-23T08:15:00Z"}],
 "device_key": "BP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A8"}`

var (
	apiRemember      = apiField{Name: "remember", Type: "boolean", About: "Keeps the sign-in cookie after the browser closes."}
	apiSignInServer  = apiField{Name: "server_id", Type: "integer", Required: true, About: "The media server. **List sign-in methods** has them."}
	apiServerLogin   = []apiField{apiSignInServer, {Name: "username", Type: "string", Required: true, About: "The username on that server."}, {Name: "password", Type: "string", Required: true, About: "The password on that server."}}
	apiAttemptPath   = []apiField{{Name: "attempt", Type: "string", Required: true, About: "The `id` you got when starting."}}
	apiMyUUID        = apiField{Name: "expected_user_uuid", Type: "string", Required: true, About: "Your own account's UUID."}
	apiMyRevision    = apiField{Name: "profile_revision", Type: "integer", Required: true, About: "The `profile_revision` you read."}
	apiMyPassword    = apiField{Name: "current_password", Type: "string", Required: true, About: "Your MUM password, to confirm it is you."}
	apiMySignsOut    = apiField{Name: "acknowledge_revoke_sessions", Type: "boolean", Required: true, About: "Must be `true`: the change signs you out everywhere, this session included."}
	apiAnotherMe     = apiError{403, "FORBIDDEN", "`expected_user_uuid` isn't your own account, or it has no MUM password."}
	apiWrongPassword = apiError{403, "CURRENT_PASSWORD_INVALID", "Your password is wrong."}
	apiMyConflict    = apiError{409, "CONFLICT", "Your account changed since it was read. Read it again."}
	apiMyCode        = []apiField{{Name: "code", Type: "string", Required: true, About: "The 6-digit code the app shows now, or one of your recovery codes."}}
	apiWrongCode     = apiError{403, "CODE_INVALID", "The code is wrong, too old or used already."}
	apiCodesWait     = apiError{429, "CODES_WAITING", "Five wrong codes in a row. `Retry-After` says how many seconds to wait: 15 minutes at first, twice as long after each further five, up to a day."}
	apiCodeKey       = apiError{503, "AUTHENTICATOR_KEY_MISSING", "`authenticator.key` is missing from MUM's data folder, or was changed, so no code can be checked."}
	apiNoCodes       = apiError{409, "AUTHENTICATOR_OFF", "No authenticator app is set up."}
	apiHeldEnded     = apiError{401, "CODE_CHECK_ENDED", "The sign-in ran out after 10 minutes, was finished, stopped or is no longer allowed, or the browser's cookie is missing. Sign in again."}
	apiTestEnded     = apiError{404, "TEST_ENDED", "The test ran out after 10 minutes, or doesn't exist."}
	apiMySignIn      = []apiField{{Name: "sign_in", About: "The `id` of the request."}}
	// What a phone that approves a sign-in can be told.
	apiApprovalErrors = []apiError{apiBadBody, apiForbidden, {403, "APPROVAL_NEEDS_CODE", "This session didn't give a code when it signed in. Sign in again with one."}, {403, "APPROVAL_OTHER_ACCOUNT", "The request belongs to another account."},
		{404, "APPROVAL_ENDED", "The request ran out after two minutes, was answered already, or another session opened it last."}, apiNotJSON}
	// The answer of a sign-in when the account has an authenticator app.
	apiCodeRequired  = []apiField{{Name: "code_required", Type: "boolean", About: "Only when the account has an authenticator app or needs one, and then always `true`. `access_token` and `user` are missing: send the code to **Enter the code from an authenticator app** first."}, {Name: "code_expires_at", Type: "string", About: "Until when the code can be entered. Comes with `code_required`."}, {Name: "set_up_required", Type: "boolean", About: "Only when the account has to use an authenticator app and has none, and then always `true`. There is no code to send yet: use **Set up an authenticator app to sign in** first."}}
	apiBadServerPick = apiError{400, "INVALID_SIGN_IN", "The server, username or password is missing or too long."}
	apiBadPassword   = apiError{400, "INVALID_PASSWORD", "The password is too short or too long."}
	apiAccountGone   = apiError{401, "INVALID_CREDENTIALS", "The MUM account is deactivated or expired."}
	apiDiscordFull   = apiError{429, "DISCORD_RATE_LIMITED", "Too many people are signing in with Discord right now. Try again later."}
	apiNoDiscord     = apiError{409, "DISCORD_UNAVAILABLE", "Discord isn't set up in Settings, or waits for an administrator to allow it."}

	// What checking a login with a media server can answer.
	apiServerLoginErrors = []apiError{{401, "SERVICE_SIGN_IN_FAILED", "The server doesn't accept the username and password."}, {404, "SERVICE_SIGN_IN_SERVER", "The server is off, doesn't exist, waits for an administrator to allow it or can't be used for this."},
		{429, "SERVICE_SIGN_IN_LIMIT", "Too many attempts. Wait a minute."}, {429, "SERVICE_SIGN_IN_BUSY", "Too many sign-ins are being checked. Try again shortly."},
		{502, "SERVICE_SIGN_IN_UNAVAILABLE", "The media server or service couldn't check it."}, apiShuttingDown}
	// What finding the MUM account of a checked login can answer.
	apiFindAccountErrors = []apiError{{403, "SERVICE_ACCOUNT_NOT_IN_MUM", "MUM doesn't know the account yet. An administrator has to sync the server."}, {403, "SERVICE_ACCOUNT_INACTIVE", "The media server account is turned off, or gone from its server."},
		{409, "ACCOUNT_CHANGE_IN_PROGRESS", "An administrator is changing accounts on this server. Try again shortly."}}
	apiSessionErrors = []apiError{{403, "ADMIN_PASSWORD_REQUIRED", "People with admin roles may only sign in with their MUM password."}, {403, "ACCOUNT_UNAVAILABLE", "The MUM account is deactivated or expired."}}
	apiServiceOff    = apiError{409, "SERVICE_SIGN_IN_DISABLED", "Signing in with a media server is turned off in Settings."}
	apiClaimed       = apiError{409, "SERVICE_ACCOUNT_CLAIMED", "The media server account belongs to another MUM account."}
	apiMyLinkFailed  = apiError{403, "ACCOUNT_UNAVAILABLE", "Your session ended, or the way you signed in was turned off."}
)

func apiExampleAttemptAt(status, more string) string {
	return `{"id": "` + apiExampleAttempt + `", "status": "` + status + `", ` + more + `}`
}

var apiSignInDetails = map[string]apiDetail{
	"GET /api/auth/methods": {Answer: `{"service_sign_in": true, "plex": true, "tofa": false, "servers": [{"id": 1, "name": "Home", "type": "jellyfin", "color": "#7c3aed"}], "discord": false}`},
	"POST /api/auth/code": {
		Body: []apiField{{Name: "code", Type: "string", Required: true, About: "The 6-digit code the app shows now, or one of the person's recovery codes. Each works once."}}, Example: `{"code": "123456"}`, Answer: `{` + apiExampleSignedIn + `}`,
		Errors: []apiError{apiBadBody, {401, "CODE_CHECK_ENDED", "The sign-in ran out after 10 minutes, was finished or is no longer allowed, or the browser's cookie is missing. Sign in again."}, apiWrongCode, apiNotJSON, apiCodesWait, apiCodeKey},
	},
	"POST /api/auth/code/set-up": {
		Body:    []apiField{{Name: "current_password", Type: "string", About: "The MUM password. Only needed after `PASSWORD_NEEDED`."}},
		Example: `{}`, Answer: `{"secret": "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ", "address": "otpauth://totp/MUM:alex?secret=GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ&issuer=MUM", "expires_at": "2026-12-20T09:10:00Z"}`,
		Errors: []apiError{apiBadBody, apiHeldEnded, {403, "PASSWORD_NEEDED", "The person signed in with a media server or Discord login and has a MUM password. Ask for it and send it along."}, apiWrongPassword, {429, "RATE_LIMITED", "Too many passwords were tried from this address. Wait a minute."}, apiNotJSON, apiCodeKey},
	},
	"POST /api/auth/code/set-up/turn-on": {
		Body: []apiField{{Name: "code", Type: "string", Required: true, About: "The 6-digit code the app shows now."}}, Example: `{"code": "123456"}`,
		Answer: `{` + apiExampleSignedIn + `, ` + strings.TrimPrefix(apiExampleRecoveryCodes, "{"),
		Errors: []apiError{apiBadBody, apiHeldEnded, {403, "CODE_INVALID", "The code is wrong. Here wrong codes never have to wait."}, {409, "AUTHENTICATOR_SETUP_ENDED", "The setup wasn't started. Ask for the key first."}, apiNotJSON, apiCodeKey},
	},
	"POST /api/auth/code/approval": {
		Example: `{}`, Answer: `{"id": "` + apiExampleAttempt + `", "public_address": "https://mum.example.com", "expires_at": "2026-12-20T09:02:00Z"}`,
		Errors: []apiError{apiHeldEnded, {409, "APPROVALS_WAIT", "Someone chose Not me or picked three wrong numbers in the last 15 minutes, or three requests of the account wait already. Send the code instead."}, apiNotJSON},
	},
	"POST /api/auth/code/approval/check": {
		Sometimes: []apiField{{Name: "number", Type: "integer or null", About: "Missing once signed in. The number to show, while `status` is `opened`. `null` otherwise."}, {Name: "seconds_left", Type: "integer", About: "Missing once signed in. How long the phone can still answer."}},
		Example:   `{}`, Answer: apiExampleAttemptAt("signed_in", apiExampleSignedIn),
		Errors: []apiError{apiHeldEnded, apiNotJSON},
	},
	"POST /api/auth/phone-test/{test}": {
		Path: []apiField{{Name: "test", About: "The `id` of the test."}}, Example: `{}`, Answer: `{"success": true}`, Errors: []apiError{apiTestEnded, apiNotJSON},
	},
	"POST /api/auth/login": {
		Sometimes: apiCodeRequired,
		Body:      []apiField{{Name: "username", Type: "string", Required: true, About: "The MUM username."}, {Name: "password", Type: "string", Required: true, About: "The MUM password."}, apiRemember},
		Example:   `{"username": "alex", "password": "a long password"}`, Answer: `{` + apiExampleSignedIn + `}`,
		Errors: []apiError{{400, "INVALID_BODY", "The body isn't one JSON object."}, {401, "INVALID_CREDENTIALS", "The username or password is wrong, or the account is deactivated or expired."}, apiNotJSON, apiTooManyPass, apiPassBusy},
	},
	"POST /api/auth/service": {
		Sometimes: apiCodeRequired,
		Body:      slices.Concat(apiServerLogin, []apiField{apiRemember}), Example: `{"server_id": 1, "username": "alex", "password": "their server password"}`, Answer: `{` + apiExampleSignedIn + `}`,
		Errors: slices.Concat([]apiError{apiBadBody, apiBadServerPick, apiServiceOff, apiNotJSON}, apiServerLoginErrors, apiFindAccountErrors, apiSessionErrors),
	},
	"POST /api/auth/plex": {
		Body: []apiField{apiRemember}, Example: `{"remember": false}`, Status: 201,
		Answer: apiExampleAttemptAt("pending", `"expires_at": "2026-12-01T18:45:00Z", "authorization_url": "https://app.plex.tv/auth#?code=example"`),
		Errors: []apiError{apiBadBody, {409, "PLEX_SIGN_IN_DISABLED", "Signing in with Plex is turned off in Settings."}, apiNotJSON, {429, "PLEX_SIGN_IN_LIMIT", "Too many attempts. Wait a minute."},
			{502, "PLEX_SIGN_IN_UNAVAILABLE", "Plex couldn't be reached."}, apiServerBusy, apiShuttingDown},
	},
	"POST /api/auth/plex/{attempt}/poll": {
		Sometimes: slices.Concat([]apiField{{Name: "expires_at", About: "When the attempt runs out, while it is still waiting. `access_token` and `user` are then missing."}}, apiCodeRequired),
		Path:      apiAttemptPath, Example: `{}`, Answer: apiExampleAttemptAt("signed_in", apiExampleSignedIn),
		Errors: []apiError{apiBadBody, apiAccountGone, {403, "PLEX_SIGN_IN_EXPIRED", "The attempt has ended, or the browser's cookie from starting is missing or another's."},
			{403, "PLEX_ACCOUNT_NOT_ON_SERVER", "The Plex account isn't on any of MUM's Plex servers."}, {403, "PLEX_ACCOUNT_NOT_LINKED", "The Plex account owns the server but isn't linked to a MUM account yet."}, apiSessionErrors[0],
			{409, "PLEX_SIGN_IN_DISABLED", "Signing in with Plex is turned off in Settings."}, {409, "PLEX_SIGN_IN_CONFLICT", "The attempt is finished, or is being checked right now."}, apiClaimed, apiNotJSON,
			{429, "PLEX_SIGN_IN_LIMIT", "Too soon. Wait two seconds before asking again."}, {502, "PLEX_SIGN_IN_UNAVAILABLE", "Plex couldn't be asked."},
			{503, "PLEX_MEMBERSHIP_UNKNOWN", "Plex couldn't say whether the account has access. Try again shortly."}, apiServerBusy, apiShuttingDown},
	},
	"POST /api/auth/tofa": {
		Body: []apiField{apiRemember, {Name: "link", Type: "boolean", About: "`true` links the Tofa account to the signed-in MUM account instead of signing in. Send your access token with it."}}, Example: `{"remember": false}`, Status: 201,
		Answer: apiExampleAttemptAt("pending", `"user_code": "ABCD-EFGH", "verification_uri": "https://app.tofa.tv/link", "expires_at": "2026-12-01T18:40:00Z", "interval": 5`),
		Errors: slices.Concat([]apiError{apiBadBody, {401, "UNAUTHENTICATED", "With `link`: you aren't signed in."}, apiMyLinkFailed, apiServiceOff, apiNotJSON}, apiServerLoginErrors[1:]),
	},
	"POST /api/auth/tofa/{attempt}/poll": {
		Sometimes: apiCodeRequired,
		Path:      apiAttemptPath, Example: `{}`, Answer: apiExampleAttemptAt("signed_in", apiExampleSignedIn),
		Errors: slices.Concat([]apiError{apiBadBody, {401, "UNAUTHENTICATED", "The attempt links an account and you aren't signed in."},
			{403, "TOFA_SIGN_IN_EXPIRED", "The attempt has ended, or the browser's cookie from starting is missing or another's."}, apiServiceOff, apiClaimed,
			{409, "TOFA_SIGN_IN_CONFLICT", "The attempt is being checked right now, or a Tofa server changed meanwhile. Start again."}, apiNotJSON,
			{429, "TOFA_SIGN_IN_WAIT", "Too soon. Wait the `interval` you got when starting, in seconds."}}, apiServerLoginErrors[1:], apiFindAccountErrors, apiSessionErrors),
	},
	"POST /api/auth/tofa/{attempt}/cancel": {
		Path: apiAttemptPath, Example: `{}`, Status: 204,
		Errors: []apiError{apiBadBody, {403, "TOFA_SIGN_IN_EXPIRED", "The attempt has ended, or the browser's cookie from starting is missing or another's."}, apiNotJSON},
	},
	"POST /api/auth/quick-connect": {
		Body: []apiField{apiSignInServer, apiRemember}, Example: `{"server_id": 1}`, Status: 201,
		Answer: apiExampleAttemptAt("pending", `"code": "123456", "expires_at": "2026-12-01T18:40:00Z"`),
		Errors: slices.Concat([]apiError{apiBadBody, {400, "INVALID_SIGN_IN", "The server is missing."}, apiServiceOff, {409, "QUICK_CONNECT_OFF", "Quick Connect is turned off on that server."}, apiNotJSON}, apiServerLoginErrors[1:]),
	},
	"POST /api/auth/quick-connect/{attempt}/poll": {
		Sometimes: slices.Concat([]apiField{{Name: "expires_at", About: "When the attempt runs out, while it is still waiting. `access_token` and `user` are then missing."}}, apiCodeRequired),
		Path:      apiAttemptPath, Example: `{}`, Answer: apiExampleAttemptAt("signed_in", apiExampleSignedIn),
		Errors: slices.Concat([]apiError{apiBadBody, {403, "QUICK_CONNECT_EXPIRED", "The code has ended, or the browser's cookie from starting is missing or another's."}, apiServiceOff,
			{409, "QUICK_CONNECT_CONFLICT", "The code is being checked right now."}, apiNotJSON, {429, "QUICK_CONNECT_WAIT", "Too soon. Wait two seconds before asking again."}}, apiServerLoginErrors[1:], apiFindAccountErrors, apiSessionErrors),
	},
	"POST /api/auth/discord": {
		Body: []apiField{apiRemember}, Example: `{"remember": false}`, Status: 201,
		Answer: `{"redirect_url": "https://discord.com/oauth2/authorize?client_id=123456789012345678&response_type=code", "expires_at": "2026-12-01T18:40:00Z"}`,
		Errors: []apiError{apiBadBody, apiNoDiscord, {409, "DISCORD_SIGN_IN_DISABLED", "Signing in with Discord is turned off in Settings."}, apiNotJSON, apiDiscordFull},
	},
	"GET /api/discord/callback": {
		Query: []apiField{{Name: "state", Type: "string", About: "Which attempt this is. Discord sends back what MUM gave it."}, {Name: "code", Type: "string", About: "Discord's one-time code."},
			{Name: "error", Type: "string", About: "Why Discord didn't approve it, when it didn't."}},
		Status: 303,
	},
	"GET /api/auth/session": {
		Answer: `{"user": ` + apiExampleMe + `, "permissions": ["request_movies"], "setup_complete": true,
 "feature_flags": {"discover": true, "request_movies": true, "request_tv": true, "request_music": false, "request_movies_4k": false, "request_tv_4k": false, "subscriptions": false, "profiles": true}, "app_name": "MUM"}`,
	},
	"POST /api/auth/refresh": {
		Answer: `{` + apiExampleSignedIn + `}`,
		Errors: []apiError{{401, "UNAUTHENTICATED", "There is no sign-in cookie, or the session has ended."}, {401, "SESSION_ENDED", "An old cookie was used again, so MUM ended the session to be safe. Sign in again."}},
	},
	"POST /api/auth/logout": {Answer: `{"success": true}`},

	"GET /api/setup/status": {
		Answer: `{"account_complete": true, "app_complete": true, "media_servers_complete": false, "discord_complete": false, "setup_complete": false, "completed_steps": ["account", "app"]}`,
	},
	"POST /api/setup/account": {
		Body: []apiField{{Name: "username", Type: "string", Required: true, About: "The owner's username, up to 255 characters."},
			{Name: "password", Type: "string", Required: true, About: "The owner's password, at least 12 characters."}, {Name: "confirm_password", Type: "string", Required: true, About: "The password again."}},
		Example: `{"username": "owner", "password": "a long password", "confirm_password": "a long password"}`, Status: 201, Answer: `{"access_token": "` + apiExampleToken + `"}`,
		Errors: []apiError{{400, "INVALID_BODY", "The body isn't one JSON object."}, {400, "INVALID_ACCOUNT", "The username is missing or too long, or the passwords don't match."}, apiBadPassword,
			{409, "SETUP_CLOSED", "There is already an owner."}, apiNotJSON, apiTooManyPass, apiPassBusy},
	},
	"POST /api/setup/app": {
		Body: []apiField{{Name: "app_name", Type: "string", Required: true, About: "What this copy of MUM is called, up to 100 characters."},
			{Name: "public_address", Type: "string", About: "The address people open MUM at, such as `https://mum.example.com`, without a path. Leave it empty if there is none."}},
		Example: `{"app_name": "MUM", "public_address": "https://mum.example.com"}`, Answer: `{"app_name": "MUM"}`,
		Errors: []apiError{{400, "INVALID_BODY", "The body isn't one JSON object."}, {400, "INVALID_NAME", "The name is missing or too long."}, {400, "INVALID_URL", "The address isn't valid."}, apiForbidden,
			{409, "SETUP_CLOSED", "Setup is finished. Use Settings instead."}, apiNotJSON},
	},
	"POST /api/setup/complete": {Answer: `{"setup_complete": true}`, Errors: []apiError{apiForbidden, {409, "SETUP_INCOMPLETE", "The name and address aren't saved yet."}}},

	"GET /api/account/profile": {
		Answer: `{"uuid": "` + apiExamplePerson + `", "username": "alex", "display_name": "Alex", "email": "alex@example.com", "user_type": "local", "has_password": true, "force_password_change": false,
 "last_login_at": "2026-12-20T09:00:00Z", "plex_authorization_enabled": true, "profile_changes_available": false, "password_change_available": true, "email_change_available": true,
 "profile_revision": 3, "email_verified": false, "initial_credentials_available": false}`,
	},
	"PATCH /api/account/email": {
		Body: []apiField{apiMyUUID, apiMyRevision, apiMyPassword, {Name: "email", Type: "string", Required: true, About: "The new address, up to 254 characters. Empty removes it."},
			{Name: "acknowledge_unverified_contact", Type: "boolean", Required: true, About: "Must be `true`: MUM doesn't check that the address is yours."}},
		Example: `{"expected_user_uuid": "` + apiExamplePerson + `", "profile_revision": 3, "current_password": "a long password", "email": "alex@example.com", "acknowledge_unverified_contact": true}`,
		Answer:  `{"user_uuid": "` + apiExamplePerson + `", "email": "alex@example.com", "profile_revision": 4, "email_verified": false}`,
		Errors:  []apiError{apiBadBody, {400, "INVALID_EMAIL_CHANGE", "Something needed is missing."}, {400, "INVALID_CONTACT_EMAIL", "The address isn't valid."}, apiAnotherMe, apiWrongPassword, apiMyConflict, apiNotJSON, apiTooManyPass, apiPassBusy},
	},
	"GET /api/account/username": {
		Answer: `{"user_uuid": "` + apiExamplePerson + `", "username": "alex", "profile_revision": 3, "username_change_available": true, "initial_credentials_available": false}`, Errors: []apiError{apiForbidden},
	},
	"PATCH /api/account/username": {
		Body:    []apiField{apiMyUUID, apiMyRevision, apiMyPassword, {Name: "username", Type: "string", Required: true, About: "The new username, up to 255 English letters, numbers, spaces and standard symbols."}, apiMySignsOut},
		Example: `{"expected_user_uuid": "` + apiExamplePerson + `", "profile_revision": 3, "current_password": "a long password", "username": "alexandra", "acknowledge_revoke_sessions": true}`,
		Answer:  `{"user_uuid": "` + apiExamplePerson + `", "username": "alexandra", "profile_revision": 4, "sessions_revoked": true, "reauthentication_required": true}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_USERNAME_CHANGE", "The username isn't valid, or something needed is missing."}, apiAnotherMe, apiWrongPassword,
			{409, "CONFLICT", "Someone has that username, or your account changed since it was read."}, apiNotJSON, apiTooManyPass, apiPassBusy},
	},
	"POST /api/account/password": {
		Body: []apiField{apiMyUUID, apiMyPassword, {Name: "new_password", Type: "string", Required: true, About: "The new password, 12 to 1,024 characters and not the one you have."},
			{Name: "confirm_password", Type: "string", Required: true, About: "The new password again."}, apiMySignsOut},
		Example: `{"expected_user_uuid": "` + apiExamplePerson + `", "current_password": "a long password", "new_password": "a new long password", "confirm_password": "a new long password", "acknowledge_revoke_sessions": true}`,
		Answer:  `{"user_uuid": "` + apiExamplePerson + `", "password_changed": true, "sessions_revoked": true, "reauthentication_required": true}`,
		Errors:  []apiError{apiBadBody, {400, "INVALID_PASSWORD_CHANGE", "The new password isn't valid or isn't the same twice, or something needed is missing."}, apiAnotherMe, apiWrongPassword, apiMyConflict, apiNotJSON, apiTooManyPass, apiPassBusy},
	},
	"POST /api/account/initial-credentials": {
		Body: []apiField{{Name: "username", Type: "string", Required: true, About: "The MUM username you want, up to 255 English letters, numbers, spaces and standard symbols."},
			{Name: "password", Type: "string", Required: true, About: "The MUM password you want, 12 to 1,024 characters."},
			{Name: "verification", Type: "object", About: "The login of one of your linked media server accounts. Leave it out only if you have just Plex or Tofa accounts and signed in through one in the last five minutes.",
				Fields: []apiField{{Name: "server_id", Type: "integer", Required: true, About: "The media server."}, apiServerLogin[1], apiServerLogin[2]}}},
		Example: `{"username": "alex", "password": "a long password", "verification": {"server_id": 1, "username": "alex", "password": "their server password"}}`,
		Answer: `{"user": {"uuid": "` + apiExamplePerson + `", "username": "alex", "email": null, "display_name": "alex", "user_type": "local", "has_password": true, "force_password_change": false,
 "last_login_at": "2026-12-20T09:00:00Z"}, "capabilities": {"can_set_initial_credentials": false, "can_change_password": true}}`,
		Errors: slices.Concat([]apiError{apiBadBody, {400, "INVALID_CREDENTIALS_INPUT", "The username, the password or `verification` isn't valid."}, apiBadPassword,
			{403, "VERIFICATION_REQUIRED", "You have to prove a linked account again, or the one you proved isn't yours."}, {409, "PASSWORD_ALREADY_SET", "You already have a MUM password."},
			{409, "USERNAME_UNAVAILABLE", "Someone has that username."}, apiServiceOff, apiNotJSON}, apiServerLoginErrors, []apiError{apiTooManyPass, apiPassBusy}),
	},
	"GET /api/account/authenticator": {Answer: `{"enabled": true, "enabled_at": "2026-12-20T09:00:00Z", "recovery_codes_left": 9, "confirm_with": "password", "required": false}`, Errors: []apiError{apiForbidden}},
	"POST /api/account/authenticator/set-up": {
		Body: []apiField{{Name: "current_password", Type: "string", About: "Your MUM password. Needed when `confirm_with` is `password`."},
			{Name: "verification", Type: "object", About: "Without a MUM password: the login of one of your linked media server accounts. Not needed when `confirm_with` is `nothing`.",
				Fields: []apiField{{Name: "server_id", Type: "integer", Required: true, About: "The media server."}, apiServerLogin[1], apiServerLogin[2]}}},
		Example: `{"current_password": "a long password"}`,
		Answer:  `{"secret": "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ", "address": "otpauth://totp/MUM:alex?secret=GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ&issuer=MUM", "expires_at": "2026-12-20T09:15:00Z"}`,
		Errors: slices.Concat([]apiError{apiBadBody, apiForbidden, apiWrongPassword, {403, "VERIFICATION_REQUIRED", "You have no MUM password, and signed in more than five minutes ago or proved an account that isn't yours."},
			{409, "AUTHENTICATOR_ON", "An authenticator app is already set up. Turn it off first."}, apiMyConflict, apiServiceOff, apiNotJSON}, apiServerLoginErrors, []apiError{apiTooManyPass, apiPassBusy, apiCodeKey}),
	},
	"POST /api/account/authenticator/turn-on": {
		Body: []apiField{{Name: "code", Type: "string", Required: true, About: "The 6-digit code the app shows now."}}, Example: `{"code": "123456"}`, Answer: apiExampleRecoveryCodes,
		Errors: []apiError{apiBadBody, apiForbidden, {403, "CODE_INVALID", "The code is wrong. Here wrong codes never have to wait."}, {409, "AUTHENTICATOR_ON", "An authenticator app is already set up."},
			{409, "AUTHENTICATOR_SETUP_ENDED", "The setup ran out after 15 minutes, or this session didn't start it. Start again."}, apiNotJSON, apiCodeKey},
	},
	"POST /api/account/authenticator/recovery-codes": {
		Body: apiMyCode, Example: `{"code": "123456"}`, Answer: apiExampleRecoveryCodes, Errors: []apiError{apiBadBody, apiForbidden, apiWrongCode, apiNoCodes, apiNotJSON, apiCodesWait, apiCodeKey},
	},
	"POST /api/account/authenticator/turn-off": {
		Body: apiMyCode, Example: `{"code": "123456"}`, Answer: `{"enabled": false, "signed_out": false}`, Errors: []apiError{apiBadBody, apiForbidden, apiWrongCode, apiNoCodes, apiNotJSON, apiCodesWait, apiCodeKey},
	},
	"GET /api/account/sign-ins": {Answer: `{"sign_ins": [{"id": "` + apiExampleAttempt + `", "created_at": "2026-12-20T09:00:00Z", "expires_at": "2026-12-20T09:02:00Z"}]}`, Errors: []apiError{apiForbidden}},
	"POST /api/account/sign-ins/{sign_in}/open": {
		Path: apiMySignIn, Example: `{}`,
		Answer: `{"id": "` + apiExampleAttempt + `", "user_agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64)", "ip_address": "203.0.113.7", "same_network": true, "created_at": "2026-12-20T09:00:00Z", "expires_at": "2026-12-20T09:02:00Z", "numbers": [82, 47, 15]}`,
		Errors: apiApprovalErrors,
	},
	"POST /api/account/sign-ins/{sign_in}/approve": {
		Path: apiMySignIn, Body: []apiField{{Name: "number", Type: "integer", Required: true, About: "The number the computer shows."}}, Example: `{"number": 47}`,
		Answer: `{"id": "` + apiExampleAttempt + `", "status": "approved"}`, Errors: apiApprovalErrors,
	},
	"POST /api/account/sign-ins/{sign_in}/stop": {
		Path: apiMySignIn, Example: `{}`, Answer: `{"id": "` + apiExampleAttempt + `", "status": "stopped"}`, Errors: apiApprovalErrors,
	},
	"GET /api/account/avatar": {Answer: apiExampleAvatar, Errors: []apiError{apiForbidden}},
	"PUT /api/account/avatar": {
		Body: []apiField{apiMyUUID, {Name: "avatar_revision", Type: "integer", Required: true, About: "Current positive version from GET /api/account/avatar."},
			{Name: "avatar_character", Type: "integer", Required: true, About: "1 through 80 in gallery order, or 0 to reset."},
			{Name: "avatar_color", Type: "string", Required: true, About: "A # followed by six hexadecimal digits in either case. Send an empty string for a reset."}},
		Example: `{"expected_user_uuid": "` + apiExamplePerson + `", "avatar_revision": 1, "avatar_character": 1, "avatar_color": "#8B83F6"}`,
		Answer:  apiExampleAvatar, Errors: []apiError{apiBadBody, {400, "INVALID_AVATAR", "Missing or invalid revision, character or background color."}, {403, "FORBIDDEN", "The account or session does not match."}, apiMyConflict, apiNotJSON}},
	"GET /api/account/display": {Answer: apiExampleDisplay, Errors: []apiError{apiForbidden}},
	"PUT /api/account/display": {
		Body: []apiField{apiMyUUID, apiMyRevision, {Name: "display", Type: "object", Required: true, About: "How times are shown.", Fields: []apiField{
			{Name: "mode", Type: "string", Required: true, About: "The time zone to use: this device's, UTC, or the one in `time_zone`.", Values: []string{"device", "utc", "named"}},
			{Name: "time_format", Type: "string", Required: true, About: "A 12-hour or 24-hour clock.", Values: []string{"12", "24"}},
			{Name: "time_zone", Type: "string or null", Required: true, About: "For `named`: a time zone such as `Europe/Paris`. `null` otherwise."},
			{Name: "country", Type: "string or null", About: "Your country as two capital letters, such as `DE`. `null` takes it from the time zone. Leave it out to keep the saved one."}}}},
		Example: `{"expected_user_uuid": "` + apiExamplePerson + `", "profile_revision": 3, "display": {"mode": "named", "time_format": "24", "time_zone": "Europe/Paris", "country": null}}`,
		Answer:  apiExampleDisplay,
		Errors:  []apiError{apiBadBody, {400, "INVALID_DISPLAY", "Something is missing, there is no such time zone, or the country isn't two capital letters."}, {403, "FORBIDDEN", "`expected_user_uuid` isn't your own account."}, apiMyConflict, apiNotJSON},
	},
	"GET /api/account/preferences": {Answer: apiExamplePreferences, Errors: []apiError{apiForbidden}},
	"PUT /api/account/preferences": {
		Body: []apiField{apiMyUUID, apiMyRevision, {Name: "sync_enabled", Type: "boolean", Required: true, About: "Whether these preferences follow you to your other devices."},
			{Name: "preferences", Type: "object", Required: true, About: "What to show.", Fields: []apiField{{Name: "stream_counter", Type: "boolean", Required: true, About: "Shows how many streams are playing."}}}},
		Example: `{"expected_user_uuid": "` + apiExamplePerson + `", "profile_revision": 4, "sync_enabled": true, "preferences": {"stream_counter": true}}`, Answer: apiExamplePreferences,
		Errors: []apiError{apiBadBody, {400, "INVALID_PREFERENCES", "Something needed is missing."}, {403, "FORBIDDEN", "`expected_user_uuid` isn't your own account."}, apiMyConflict, apiNotJSON},
	},
	"GET /api/account/notification-settings": {Answer: apiExampleNotificationSettings, Errors: []apiError{apiForbidden}},
	"PUT /api/account/notification-settings": {
		Body: []apiField{{Name: "topics", Type: "objects", About: "The topics to change. Leave it out to change none.", Fields: []apiField{
			{Name: "id", Type: "string", Required: true, About: "The topic, one of those you read."},
			{Name: "in_mum", Type: "boolean", Required: true, About: "Lists it under the bell. It must be `true` when the topic is `always_in_mum`."},
			{Name: "on_devices", Type: "boolean", Required: true, About: "Shows it on your phones and computers."}}},
			{Name: "hide_details", Type: "boolean", About: "Shows only that there is a notification on your devices, without the title and names. Leave it out to keep it as it is."}},
		Example: `{"topics": [{"id": "request_available", "in_mum": true, "on_devices": true}], "hide_details": false}`, Answer: apiExampleNotificationSettings,
		Errors: []apiError{apiBadBody, {400, "INVALID_SETTING", "There is nothing to change, a topic is named twice or isn't yours, or it can't be turned off in MUM."}, apiForbidden, apiNotJSON},
	},
	"POST /api/account/notification-devices": {
		Body: []apiField{{Name: "endpoint", Type: "string", Required: true, About: "The subscription's address, up to 1,024 characters. It must be one of Apple, Google, Mozilla or Microsoft."},
			{Name: "p256dh", Type: "string", Required: true, About: "The subscription's `p256dh` key, in base64url without padding."},
			{Name: "auth", Type: "string", Required: true, About: "The subscription's `auth` secret, in base64url without padding."},
			{Name: "renew", Type: "boolean", About: "`true` only records that the device is still used. A device that was removed from the list isn't added again."}},
		Example: `{"endpoint": "https://web.push.apple.com/EXAMPLE", "p256dh": "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4", "auth": "BTBZMqHH6r4Tts7J_aSIgg"}`, Answer: `{"id": 4}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_DEVICE", "The address isn't one of a known notification service, or a key isn't valid."}, apiForbidden, {409, "DEVICE_OFF", "With `renew`: the device was removed from your list."}, {410, "DEVICE_GONE", "With `renew`: the address stopped working. Subscribe again in the browser and send the new address without `renew`."}, apiNotJSON},
	},
	"POST /api/account/notification-devices/test": {Answer: `{"sent": true}`,
		Errors: []apiError{apiForbidden, {409, "DEVICE_OFF", "Notifications are off for this device, or its notification service says they were turned off there."}, {429, "TOO_MANY_TESTS", "You sent 5 in the last minute. `Retry-After` says how long to wait."},
			{502, "PUSH_UNREACHABLE", "MUM couldn't reach the device's notification service."}, {502, "PUSH_REFUSED", "The device's notification service didn't take the message."}},
	},
	"DELETE /api/account/notification-devices/{device}": {
		Path: []apiField{{Name: "device", Type: "integer", Required: true, About: "The device's `id`."}}, Answer: `{"removed": true}`, Errors: []apiError{apiForbidden, {404, "NOT_FOUND", "You have no such device."}},
	},
	"GET /api/account/sessions": {
		Answer: `{"sessions": [{"id": "` + apiExampleSession + `", "current": true, "sign_in": "password", "created_at": "2026-12-20T09:00:00Z", "last_used_at": "2026-12-23T08:15:00Z",
 "expires_at": "2027-01-22T08:15:00Z", "user_agent": "Mozilla/5.0", "ip_address": "192.0.2.10"}]}`,
		Errors: []apiError{apiForbidden},
	},
	"DELETE /api/account/sessions/{session}": {
		Path: []apiField{{Name: "session", Type: "string", Required: true, About: "The session's `id`."}}, Answer: `{"ended": 1, "signed_out_here": false}`, Errors: []apiError{apiForbidden, {404, "NOT_FOUND", "You have no such session."}},
	},
	"POST /api/account/sessions/sign-out-others": {Answer: `{"ended": 2, "signed_out_here": false}`, Errors: []apiError{apiForbidden}},
	"POST /api/account/sessions/sign-out-all":    {Answer: `{"ended": 3, "signed_out_here": true}`, Errors: []apiError{apiForbidden}},
	"GET /api/account/home": {
		Answer: `{"message": {"title": "Maintenance", "text": "The servers are off on Saturday morning."}, "access_ends_at": null, "servers": [{"server_id": 1, "server_name": "Home", "service_type": "jellyfin", "server_color": "#7c3aed", "username": "alex", "state": "ready", "url": "https://media.example.com", "access_ends_at": null}],
 "recent_plays": [{"id": "mum-9051", "server_id": 1, "server_name": "Home", "service_type": "jellyfin", "media_type": "Episode", "title": "The Pilot", "parent_title": "A Show", "played_at": "2026-12-22T21:10:00Z", "poster_url": "/api/activity/history-images/9051?…"}],
 "recently_added": [{"id": 4412, "server_id": 1, "server_name": "Home", "service_type": "jellyfin", "library_name": "Films", "item_type": "movie", "title": "A film", "year": 2026, "added_at": "2026-12-22T09:00:00Z", "poster_url": "/api/media/images/4412?…"}]}`,
		Errors: []apiError{apiForbidden},
	},
	"GET /api/account/watching": {
		Answer: `{"read_at": "2026-12-23T18:30:00Z", "streams": [{"id": "9051", "server_id": 1, "server_name": "Home", "service_type": "plex", "server_color": "", "media_type": "episode", "title": "The Pilot", "parent_title": "Season 1", "grandparent_title": "A Show", "year": "2026",
 "paused": false, "position_ticks": "18000000000", "duration_ticks": "27000000000", "last_observed_at": "2026-12-23T18:29:58Z", "quality": "Original (6.9 Mbps)", "transcoding": false, "device": "Living room", "poster_url": "/api/activity/images/9051?…"}]}`,
		Errors: []apiError{apiForbidden, {409, "CONFLICT", "A server or an account changed at the same moment. Read it again."}},
	},
	"GET /api/account/profile-settings": {Answer: apiExampleProfileSettings, Errors: []apiError{apiForbidden, apiProfilesOff}},
	"PUT /api/account/profile-settings": {
		Body: []apiField{{Name: "revision", Type: "integer", Required: true, About: "The `revision` you read. It is 0 before the first save."},
			{Name: "name", Type: "string", Required: true, About: "The name on your profile, up to 40 characters. Empty is allowed while only you see it."},
			{Name: "about", Type: "string", Required: true, About: "A few words about you, up to 200 characters. It can be empty."},
			{Name: "visible_to", Type: "string", Required: true, Values: []string{profileForMe, profileForEveryone}, About: "Who can see your profile: `me` is only you, `everyone` is everyone who is signed in."},
			{Name: "sections", Type: "object", Required: true, About: "Which parts other people see. Send all of them.", Fields: []apiField{
				{Name: "watching_now", Type: "boolean", Required: true, About: "What you are playing now."},
				{Name: "recently_watched", Type: "boolean", Required: true, About: "The titles you watched last, by day."},
				{Name: "most_watched", Type: "boolean", Required: true, About: "The titles you played most this year."},
				{Name: "requests", Type: "boolean", Required: true, About: "What you requested, and how it is going."},
				{Name: "joined", Type: "boolean", Required: true, About: "The month you joined."}}},
			{Name: "private_libraries", Type: "integers", Required: true, About: "The `id` of every library whose titles stay off your profile. While a server has one, a title whose library MUM doesn't know stays off too."}},
		Example: `{"revision": 2, "name": "Alex", "about": "Slow films and long books.", "visible_to": "everyone", "sections": {"watching_now": false, "recently_watched": true, "most_watched": true, "requests": false, "joined": true}, "private_libraries": [3]}`,
		Answer:  apiExampleProfileSettings,
		Errors: []apiError{apiBadBody, {400, "INVALID_PROFILE", "A field is missing, or `visible_to` isn't one of its values."}, {400, "INVALID_PROFILE_NAME", "The name is too long, or has characters that can't be seen."},
			{400, "INVALID_PROFILE_ABOUT", "The text about you is too long, or has characters that can't be seen."}, {400, "PROFILE_NAME_REQUIRED", "Others can only see a profile that has a name."},
			{400, "UNKNOWN_LIBRARY", "A library isn't one of the `libraries` of your profile settings."}, apiForbidden, apiProfilesOff, {409, "PROFILE_CHANGED", "The settings changed since you read them. Read them again."}, apiNotJSON},
	},
	"GET /api/profiles/{user}": {
		Path:  []apiField{{Name: "user", Type: "string", Required: true, About: "The account's `uuid`."}},
		Query: []apiField{{Name: "as", Type: "string", Values: []string{"others"}, About: "Send `others` to see your own profile as other people do."}},
		Answer: `{"user_uuid": "` + apiExamplePerson + `", "avatar_character": 1, "avatar_color": "#8B83F6", "mine": true, "name": "Alex", "about": "Slow films and long books.", "joined": "2026-03",
 "sharing": {"visible_to": "everyone", "sections": ` + apiExampleProfileSections + `},
 "watching_now": [{"media_type": "episode", "title": "The Pilot", "parent_title": "Season 1", "grandparent_title": "A Show", "paused": false, "percent": 42, "private": false, "poster_url": "/api/activity/images/9051?…"}],
 "recently_watched": [{"media_type": "episode", "title": "A Show", "subtitle": "The Pilot", "days_ago": 1, "private": false, "poster_url": "/api/activity/history-images/9051?…"}],
 "most_watched": [{"media_type": "episode", "title": "A Show", "count": 12, "counted": "episodes", "private": false, "poster_url": "/api/media/images/4412?…"}],
 "requests": [{"media_type": "movie", "tmdb_id": 603, "album_id": null, "title": "A film", "artist": null, "year": 2026, "seasons": [], "status": "processing", "download_stage": "downloading", "days_ago": 2, "poster_url": "/api/discover/images?…"}]}`,
		Errors: []apiError{{400, "INVALID_PROFILE_VIEW", "`as` can only be `others`."}, apiForbidden, apiProfilesOff, {404, "PROFILE_UNAVAILABLE", "The person keeps the profile to themselves, or there is no such account. Which one isn't said."}},
	},
	"GET /api/account/service-links": {
		Sometimes: []apiField{{Name: "links.avatar_url", About: "The account's picture, if it has one."}},
		Answer: `{"links": [{"service_uuid": "` + apiExampleService + `", "server_id": 1, "server_name": "Home", "server_type": "jellyfin", "username": "alex", "can_unlink": false, "server_color": "#7c3aed", "avatar_url": "/api/service-avatars/31?…"}],
 "servers": [{"id": 1, "name": "Home", "type": "jellyfin", "color": "#7c3aed"}], "service_sign_in": true}`,
	},
	"POST /api/account/service-links": {
		Body: apiServerLogin, Example: `{"server_id": 1, "username": "alex", "password": "their server password"}`, Answer: `{"linked": true}`,
		Errors: slices.Concat([]apiError{apiBadBody, apiBadServerPick, apiMyLinkFailed, apiClaimed, apiNotJSON}, apiServerLoginErrors, apiFindAccountErrors),
	},
	"DELETE /api/account/service-links/{service}": {
		Path: apiServicePath, Status: 204,
		Errors: []apiError{{403, "LINK_MANAGED_BY_ADMINS", "The account is still on its server, so only an administrator can unlink it."}, {404, "NOT_FOUND", "You have no such linked account."},
			{409, "LAST_SIGN_IN_METHOD", "You would have no way left to sign in."}, apiFindAccountErrors[2]},
	},
	"GET /api/account/discord": {Answer: `{"available": true, "linked": true, "username": "alex", "sign_in": true, "avatar_url": "/api/discord-avatars/example"}`},
	"POST /api/account/discord": {
		Body: []apiField{{Name: "remember", Type: "boolean", About: "Changes nothing here."}}, Example: `{}`, Status: 201,
		Answer: `{"redirect_url": "https://discord.com/oauth2/authorize?client_id=123456789012345678&response_type=code", "expires_at": "2026-12-01T18:40:00Z"}`,
		Errors: []apiError{apiBadBody, apiNoDiscord, apiNotJSON, apiDiscordFull},
	},
	"DELETE /api/account/discord": {Answer: `{"linked": false}`},
}

const (
	apiExampleProfileSections = `{"watching_now": false, "recently_watched": true, "most_watched": true, "requests": false, "joined": true}`
	apiExampleProfileSettings = `{"revision": 3, "name": "Alex", "about": "Slow films and long books.", "visible_to": "everyone", "sections": ` + apiExampleProfileSections + `,
 "libraries": [{"id": 3, "name": "Films", "server_name": "Home", "service_type": "jellyfin", "private": true}]}`
)

var apiProfilesOff = apiError{404, "PROFILES_OFF", "Profiles are turned off for this MUM."}
