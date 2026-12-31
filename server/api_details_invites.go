package main

import (
	"slices"
	"strings"
)

const (
	apiExampleJob     = "5b0c9f3e-2d17-4a86-9c5e-7f1a3e6b8d24"
	apiExampleProof   = "e2d4b6a8-1c3e-4f5a-8b7c-9d0e1f2a3b4c"
	apiExampleAttempt = "a4f7c2d9-8e31-4b60-a5d8-3c9e7f1b2d46"
	apiExampleGrant   = `{"server_id": 1, "all_libraries": false, "library_ids": ["1", "2"], "allow_downloads": true, "allow_4k_transcode": false, "purge_protected": false}`

	apiExampleInvite = `{"id": 12, "expires_at": "2027-06-30T00:00:00Z", "max_uses": 5, "current_uses": 1, "reserved_uses": 0, "is_active": true,
 "grants": [` + apiExampleGrant + `], "revision": 1, "created_at": "2026-12-01T18:30:00Z", "require_discord_auth": false, "require_discord_guild_membership": false,
 "custom_path": null, "membership_duration_days": 30, "archived_at": null, "plans": [], "show_subscriptions": false, "token_prefix": "aB3dE5"}`

	apiExamplePlansInvite = `{"id": 13, "expires_at": null, "max_uses": null, "current_uses": 0, "reserved_uses": 0, "is_active": true,
 "grants": [` + apiExampleGrant + `], "revision": 1, "created_at": "2026-12-02T18:30:00Z", "require_discord_auth": false, "require_discord_guild_membership": false,
 "custom_path": "join", "membership_duration_days": null, "archived_at": null, "plans": [{"id": 4, "name": "Basic"}, {"id": 3, "name": "VIP"}], "show_subscriptions": true, "token_prefix": "Qz7mK2"}`

	apiExampleRedeemed = `{"id": "` + apiExampleJob + `", "status": "completed", "error_code": "",
 "steps": [{"server_id": 1, "status": "completed", "stage": "completed", "error_code": ""}], "requires_review": false, "skipped_servers": [], "paid": false}`

	apiExampleStoppedJob = `{"id": "` + apiExampleJob + `", "status": "failed", "error_code": "REVIEW_REQUIRED", "user_uuid": "` + apiExamplePerson + `",
 "steps": [{"password_ascii_only": false, "cleanup_scope": "account", "password_max_bytes": 1024, "server_id": 1, "status": "failed", "stage": "setting_password",
 "remote_id": "7c1e5a", "error_code": "REVIEW_REQUIRED", "remote_username": "alex", "cleanup_state": "pending", "manual_resolution_required": false,
 "manual_resolution_allowed": false, "resume_state": "pending"}],
 "revision": 1, "invite_id": 12, "reservation_held": true, "review_in_progress": false, "resume_available": true, "skipped_servers": [], "paid": false}`
	apiExampleResumedJob = `{"id": "` + apiExampleJob + `", "status": "completed", "user_uuid": "` + apiExamplePerson + `",
 "steps": [{"password_ascii_only": false, "cleanup_scope": "account", "password_max_bytes": 1024, "server_id": 1, "status": "completed", "stage": "completed",
 "remote_id": "7c1e5a", "remote_username": "alex", "cleanup_state": "pending", "manual_resolution_required": false, "manual_resolution_allowed": false,
 "resume_state": "completed"}],
 "revision": 3, "invite_id": 12, "reservation_held": false, "review_in_progress": false, "resume_available": false, "skipped_servers": [], "paid": false}`
	apiExamplePlexJob = `{"plex_progress": {"phase": "completed", "requires_review": false, "operation_in_progress": false, "completion_available": false},
 "id": "` + apiExampleJob + `", "status": "completed", "user_uuid": "` + apiExamplePerson + `",
 "steps": [{"plex": {"completion_recorded": true, "verification_scope": "` + plexLibraryVerificationScope + `", "verified_at": "2026-12-01T18:32:00Z",
 "state": "access_observed", "revision": 4, "operation_in_progress": false, "reconciliation_required": false, "access_verified": false, "cleanup_scope": "none"},
 "password_ascii_only": false, "cleanup_scope": "media", "password_max_bytes": 1024, "server_id": 2, "status": "completed", "stage": "completed",
 "remote_id": "1234567", "remote_username": "alex", "cleanup_state": "pending", "manual_resolution_required": false, "manual_resolution_allowed": false,
 "resume_state": "pending"}],
 "revision": 2, "invite_id": 12, "reservation_held": false, "review_in_progress": false, "resume_available": false, "skipped_servers": [], "paid": false}`
)

// Fields and errors that several endpoints about invites share.
var (
	apiInvitePath = []apiField{{Name: "invitation", Type: "integer", Required: true, About: "The invite's `id`."}}
	apiJobPath    = apiField{Name: "job", Type: "string", Required: true, About: "The invite use's `id`."}
	apiCodePath   = apiField{Name: "token", Type: "string", Required: true, About: "The invite's code: the last part of its link. For a custom address, look the code up first."}
	apiProofPath  = apiField{Name: "authorization", Type: "string", Required: true, About: "The `id` you got when starting."}
	apiArchived   = apiField{Name: "include_archived", Type: "string", About: "Also shows deleted (archived) invites.", Values: []string{"1"}}
	apiInviteRev  = apiField{Name: "invitation_revision", Type: "integer", Required: true, About: "The invite's `revision` you read."}
	apiAttemptID  = apiField{Name: "request_id", Type: "string", Required: true, About: "The secret `request_id` the invite was used with."}
	apiRiskAck    = apiField{Name: "acknowledge_in_flight_risk", Type: "boolean", Required: true, About: "Must be `true`: something sent to a server earlier may still take effect."}
	apiWhy        = apiField{Name: "reason", Type: "string", Required: true, About: "Why, in 10 to 1,000 characters. It is kept in the log of changes."}

	apiInvitePlans = apiField{Name: "plan_ids", Type: "integers", About: "The plans the person picks one of, up to 20, in the order they are shown. The invite then gives the servers of the picked plan, also when the plan changes later. Leave out `grants` and `membership_duration_days` with it."}
	apiInviteShows = apiField{Name: "show_subscriptions", Type: "boolean", About: "Whether people who join with the invite see subscriptions: the Subscription page, the plans and their prices. Leaving it out means `false`. An invite to plans always shows them."}
	apiSignUpBody  = []apiField{apiAttemptID}
	apiNoSignUp    = apiError{404, "ATTEMPT_NOT_FOUND", "There is no such use of this invite. If it was never paid for, nothing was charged or set up."}
	apiBadSignUp   = apiError{400, "INVALID_RECEIPT_REFERENCE", "The code or `request_id` isn't valid."}
	apiGrants      = apiField{Name: "grants", Type: "objects", About: "What the invite gives, for 1 to 20 servers, each once. Needed unless there are `plan_ids`.", Fields: []apiField{
		{Name: "server_id", Type: "integer", Required: true, About: "The server."},
		{Name: "all_libraries", Type: "boolean", About: "Gives every library, instead of `library_ids`."},
		{Name: "library_ids", Type: "strings", About: "The libraries it gives, by the server's own library IDs. Needed unless `all_libraries` is `true`."},
		{Name: "allow_downloads", Type: "boolean", About: "Lets the person download."},
		{Name: "allow_4k_transcode", Type: "boolean", About: "`false` has MUM stop the person's streams that transcode a 4K source. Leaving it out allows them."},
		{Name: "purge_protected", Type: "boolean", About: "Keeps the account out of purges."},
		{Name: "invite_to_plex_home", Type: "boolean", About: "Also invites to the Plex Home. Only for Plex."},
		{Name: "allow_live_tv", Type: "boolean", About: "Gives Live TV. Only for servers that have it: Plex, Jellyfin and Emby."}}}
	apiInviteLimits = []apiField{
		{Name: "expires_at", Type: "string or null", About: "When the invite stops working, in the future, such as `2027-06-30T00:00:00Z`. Leave it out for never."},
		{Name: "max_uses", Type: "integer or null", About: "How many people can use it, up to 1,000,000. Leave it out for no limit."},
		{Name: "membership_duration_days", Type: "integer or null", About: "How many days the person's access lasts, 1 to 36,500. Leave it out for no end."},
		{Name: "require_discord_auth", Type: "boolean", About: "Asks the person to sign in with Discord."},
		{Name: "require_discord_guild_membership", Type: "boolean", About: "Also asks them to be in your Discord server. Needs `require_discord_auth`."}}

	apiNoInvite      = apiError{404, "NOT_FOUND", "There is no such invite."}
	apiBadInviteID   = apiError{400, "INVALID_ID", "The invite's ID isn't valid."}
	apiBadInvite     = apiError{400, "INVALID_INVITATION", "The end date, the uses, the days or the number of servers isn't valid, a plan was named twice, or plans were sent together with servers or days."}
	apiInviteNoPlan  = []apiError{{409, "PLAN_ARCHIVED", "One of the plans is archived. Restore it first."}, apiSubscriptionsOff}
	apiInvitePlaces  = apiError{409, "PLAN_FULL", "Every place on the picked plan, or on all of the invite's plans, is taken."}
	apiBadCursor     = apiError{400, "INVALID_CURSOR", "`before` isn't valid."}
	apiNoDiscordYet  = apiError{409, "DISCORD_NOT_CONFIGURED", "Discord sign-in isn't set up in Settings, or membership was asked for without sign-in or without a Discord server set up."}
	apiInviteGone    = apiError{410, "INVITATION_UNAVAILABLE", "The invite is off, has ended or has no uses left, or none of its plans is offered any more."}
	apiManyInvites   = apiError{429, "INVITATION_RATE_LIMIT", "Too many tries from this address. Wait a minute."}
	apiManyPlex      = apiError{429, "PLEX_AUTHORIZATION_LIMIT", "Too soon or too many. Wait two seconds before asking again."}
	apiPlexNoAnswer  = apiError{502, "PLEX_INVITATION_AUTHORIZATION_UNAVAILABLE", "Plex couldn't be asked, or its answer couldn't be used."}
	apiNotYourProof  = apiError{403, "FORBIDDEN", "The browser's cookie from starting is missing, or this belongs to another browser, invite or Plex account."}
	apiProofConflict = apiError{409, "CONFLICT", "The invite changed or can't be used any more, or this sign-in has ended. Start again."}
	apiJobConflict   = apiError{409, "CONFLICT", "The invite use changed since it was read, or this can't be done with it now. Read it again."}
)

func apiExamplePlexProof(status, more string) string {
	return `{"id": "` + apiExampleProof + `", "status": "` + status + `", "expires_at": "2026-12-01T18:45:00Z", "revision": 2, "invitation_revision": 1, ` + more + `}`
}

// What an invite use has only for some servers, or only after trouble.
var (
	apiPlexProgress = []apiField{
		{Name: "plex_progress", About: "For Plex servers, what is still to be done: `phase`, `requires_review`, `operation_in_progress` and `completion_available`."},
		{Name: "steps.plex", About: "For a Plex server, how far sharing is: `state`, `revision`, `access_verified`, `cleanup_scope` and more."},
		{Name: "steps.tofa", About: "For a Tofa server, its invitation: `state`, `remote_invite_id` and `requires_review`."},
	}
	apiJobTrouble = []apiField{
		{Name: "error_code", About: "Why it stopped."}, {Name: "review_error_code", About: "Why settling it stopped."}, {Name: "steps.error_code", About: "Why that server's step stopped."},
		{Name: "steps.cleanup_error_code", About: "Why undoing that step stopped."}, {Name: "steps.cleanup_checked_at", About: "When MUM last looked whether it was undone."},
	}
)

var apiInviteDetails = map[string]apiDetail{
	"GET /api/invitations": {
		Query: []apiField{apiBefore, apiArchived}, Answer: `[` + apiExamplePlansInvite + `, ` + apiExampleInvite + `]`, Meta: `{"next_before": null}`,
		Errors: []apiError{apiBadCursor, apiForbidden},
	},
	"POST /api/invitations": {
		Sometimes: []apiField{{Name: "grants.allow_live_tv", About: "Whether people can watch Live TV, on servers where that can be set."}},
		Body: slices.Concat([]apiField{apiGrants, apiInvitePlans, apiInviteShows}, apiInviteLimits, []apiField{
			{Name: "custom_path", Type: "string or null", About: "Your own address for the link, 3 to 100 letters, numbers, `-` or `_`, but not exactly 43. Leave it out for a made-up code."},
			{Name: "is_active", Type: "boolean", About: "Whether it can be used right away. Leaving it out means `true`."}}),
		Example: `{"grants": [` + apiExampleGrant + `], "expires_at": "2027-06-30T00:00:00Z", "max_uses": 5, "membership_duration_days": 30}`,
		Status:  201,
		Answer: `{"id": 12, "revision": 1, "token": "aB3dE5", "require_discord_auth": false, "require_discord_guild_membership": false, "expires_at": "2027-06-30T00:00:00Z", "max_uses": 5,
 "grants": [` + apiExampleGrant + `], "is_active": true, "custom_path": null, "membership_duration_days": 30, "plan_ids": [], "show_subscriptions": false}`,
		Errors: append(slices.Clone(apiInviteNoPlan), apiBadBody, apiBadInvite, apiError{400, "INVALID_CUSTOM_PATH", "The custom address isn't valid."}, apiForbidden,
			apiError{404, "NOT_FOUND", "There is no such server or plan."},
			apiError{409, "CONFLICT", "A server was named twice, is off or can't get accounts from MUM, or a library or option doesn't fit it."},
			apiError{409, "CUSTOM_PATH_TAKEN", "Another invite uses that address."}, apiNoDiscordYet, apiNotJSON,
			apiError{503, "SHARE_KEY_UNAVAILABLE", "The key that protects invite links can't be read or made in MUM's data folder."}),
	},
	"GET /api/shareable-servers": {
		Answer: `[{"id": 1, "server_nickname": "Living room", "service_type": "jellyfin", "color": "#3b82f6", "is_active": true, "provider_enabled": true, "effective_active": true, "takes_invites": true, "member_capacity": null,
 "libraries": [{"external_id": "1", "name": "Movies", "library_type": "movie"}]}]`,
		Errors: []apiError{apiForbidden},
	},
	"GET /api/invitations/options": {
		Answer: `{"discord": {"invite_ready": true, "membership_ready": false, "default_require_discord_auth": false, "default_require_discord_guild_membership": false},
 "plans": [` + apiExamplePlan + `], "pay_first": []}`,
		Errors: []apiError{apiForbidden},
	},
	"GET /api/invitations/{invitation}/traffic": {
		Path: apiInvitePath, Query: []apiField{apiArchived, {Name: "period", Type: "string", Values: []string{"24h", "7d", "30d", "all"}, About: "Current hour and previous 23 hours, today and previous 6 or 29 days, or since creation. Defaults to 7d."}, {Name: "tz", Type: "string", About: "IANA time zone for the periods. Defaults to UTC."}},
		Answer: `{"traffic_interval":"day","unique_visitors":2,"returning_visitors":1,"converted_visitors":1,"traffic":[{"period_start":"2026-12-29T00:00:00Z","page_views":3,"unique_visitors":2,"sign_ups_started":1,"sign_ups_completed":1}]}`,
		Errors: []apiError{apiBadInviteID, apiForbidden, apiNoInvite, {400, "INVALID_TRAFFIC_PERIOD", "Unknown period or invalid time zone."}},
	},
	"GET /api/invitations/{invitation}": {
		Path: apiInvitePath, Query: []apiField{apiArchived}, Answer: apiExampleInvite, Errors: []apiError{apiBadInviteID, apiForbidden, apiNoInvite},
	},
	"PATCH /api/invitations/{invitation}": {
		Path: apiInvitePath,
		Body: slices.Concat([]apiField{{Name: "revision", Type: "integer", Required: true, About: "The invite's `revision` you read."},
			apiAbout(apiGrants, "What the invite gives, for 1 to 20 servers, each once. This replaces what it gave. Needed unless there are `plan_ids`."), apiInvitePlans, apiInviteShows,
			{Name: "is_active", Type: "boolean", Required: true, About: "Whether it can be used. Leaving it out turns the invite off."}}, apiInviteLimits),
		Example: `{"revision": 1, "grants": [` + apiExampleGrant + `], "is_active": true, "expires_at": "2027-06-30T00:00:00Z", "max_uses": 10, "membership_duration_days": 30}`,
		Answer:  `{"id": 12, "revision": 2}`,
		Errors: append(slices.Clone(apiInviteNoPlan), apiBadBody, apiBadInviteID, apiBadInvite, apiForbidden, apiError{404, "NOT_FOUND", "There is no such invite, server or plan."},
			apiError{409, "CONFLICT", "The invite changed since it was read, someone is using it right now, `max_uses` is below its uses so far, or a server or library doesn't fit."}, apiNoDiscordYet, apiNotJSON),
	},
	"DELETE /api/invitations/{invitation}": {Path: apiInvitePath, Answer: `{"revoked": true}`, Errors: []apiError{apiBadInviteID, apiForbidden, apiNoInvite}},
	"GET /api/invitations/{invitation}/share-link": {
		Path: apiInvitePath, Answer: `{"id": 12, "token": "aB3dE5", "path": "/invite/aB3dE5", "public_address": "https://mum.example.com"}`,
		Errors: []apiError{apiBadInviteID, apiForbidden, {409, "SHARE_KEY_UNAVAILABLE", "The key that protects invite links is missing from MUM's data folder. Links already sent still work."},
			{409, "SHARE_LINK_UNAVAILABLE", "There is no such invite, or its link can't be read with this key."}},
	},
	"POST /api/invitations/actions": {
		Body: []apiField{{Name: "ids", Type: "integers", Required: true, About: "The invites, 1 to 1,000, each once."},
			{Name: "action", Type: "string", Required: true, About: "What to do. `archive` is what the app calls deleting; `purge` erases archived invites and their history for good. The accounts they made stay.",
				Values: []string{"enable", "disable", "archive", "purge"}}},
		Example: `{"ids": [12], "action": "disable"}`, Answer: `{"affected": 1, "action": "disable"}`,
		Errors: append(slices.Clone(apiInviteNoPlan), apiBadBody, apiError{400, "INVALID_ACTION", "There is no such action, or no or more than 1,000 invites were chosen."}, apiForbidden, apiError{404, "NOT_FOUND", "One of the invites doesn't exist, so none was changed."},
			apiError{409, "CONFLICT", "An invite was chosen twice, or can't be turned on: it has ended, someone is using it, or a server or library is gone. None was changed."},
			apiError{409, "INVITATION_NOT_ARCHIVED", "Only archived invites can be purged. None was."}, apiError{409, "INVITATION_IN_USE", "An invite to purge has a use that isn't settled. None was purged."}, apiNotJSON),
	},
	"GET /api/provisioning-jobs": {
		Sometimes: apiPlexProgress[:1],
		Query:     []apiField{{Name: "invite_id", Type: "integer", About: "Only uses of this invite."}, apiBefore},
		Answer: `[{"id": "` + apiExampleJob + `", "status": "completed", "user_uuid": "` + apiExamplePerson + `", "error_code": "", "updated_at": "2026-12-01T18:31:00Z",
 "created_at": "2026-12-01T18:30:00Z", "invite_id": 12, "username": "alex"}]`,
		Meta:   `{"next_before": null}`,
		Errors: []apiError{apiBadCursor, {400, "INVALID_INVITATION", "`invite_id` isn't valid."}, apiForbidden},
	},
	"GET /api/provisioning-jobs/{job}": {Sometimes: apiPlexProgress, Path: []apiField{apiJobPath}, Answer: apiExampleStoppedJob, Errors: []apiError{apiForbidden, {404, "NOT_FOUND", "There is no such invite use."}}},
	"POST /api/provisioning-jobs/{job}/{action}": {
		Sometimes: slices.Concat(apiPlexProgress, apiJobTrouble),
		Path:      []apiField{apiJobPath, {Name: "action", Type: "string", Required: true, About: "What to do.", Values: []string{"resume", "cancel", "disable-accounts"}}},
		Body: []apiField{{Name: "revision", Type: "integer", Required: true, About: "The invite use's `revision` you read."}, apiWhy, apiRiskAck,
			{Name: "acknowledge_password_changes", Type: "boolean", About: "For `resume`, which needs it to be `true`: the accounts get the passwords you send."},
			{Name: "server_passwords", Type: "objects", About: "For `resume`, which needs it: a password for the account on every server in `steps`.", Fields: []apiField{
				{Name: "server_id", Type: "integer", Required: true, About: "The server."},
				{Name: "password", Type: "string", Required: true, About: "The account's new password, 12 to 1,024 characters. Some servers take fewer: `password_max_bytes` says how many bytes."}}},
			{Name: "release_username", Type: "boolean", About: "For `cancel`: frees the MUM username, if the unfinished account has one."},
			{Name: "manual_resolutions", Type: "objects", About: "For `cancel`: servers you checked yourself because MUM can't. Only those whose `manual_resolution_allowed` is `true`.", Fields: []apiField{
				{Name: "server_id", Type: "integer", Required: true, About: "The server."},
				{Name: "reason", Type: "string", Required: true, About: "What you found or did there, in 10 to 1,000 characters."}}}},
		Example: `{"revision": 1, "reason": "The server was restarting", "acknowledge_in_flight_risk": true, "acknowledge_password_changes": true,
 "server_passwords": [{"server_id": 1, "password": "correct horse battery"}]}`,
		Answer: apiExampleResumedJob,
		Errors: []apiError{apiBadBody, {400, "INVALID_RESUME", "For `resume`: something it needs is missing or isn't valid. A password that one server doesn't take has that server's own code instead, such as `INVALID_KOMGA_CREDENTIALS`."},
			{400, "REVIEW_REQUIRED", "The reason or the confirmation is missing."}, {400, "INVALID_REVIEW", "`release_username` and `manual_resolutions` are only for `cancel`."}, apiForbidden,
			{404, "NOT_FOUND", "There is no such action."}, {409, "CONFLICT", "There is no such stopped invite use, it changed since it was read, or this can't be done with it now. Read it again."}, apiNotJSON,
			{502, "RESUME_REVIEW_REQUIRED", "A server didn't finish the work. Read the invite use again."}, apiServerBusy, apiShuttingDown,
			{503, "RESUME_STATE_UNCERTAIN", "The outcome of `resume` couldn't be saved. Read the invite use before trying anything else."},
			{503, "REVIEW_STATE_UNCERTAIN", "The outcome of `cancel` or `disable-accounts` couldn't be saved. Read the invite use before trying anything else."}},
	},
	"POST /api/provisioning-jobs/{job}/plex/{server}/{plex_action}": {
		Path: []apiField{apiJobPath, {Name: "server", Type: "integer", Required: true, About: "The Plex server."},
			{Name: "plex_action", Type: "string", Required: true, About: "What to do. `finalize` must follow within a minute of `verify`.", Values: []string{"verify", "finalize"}}},
		Body: []apiField{{Name: "job_revision", Type: "integer", Required: true, About: "The invite use's `revision` you read."},
			{Name: "checkpoint_revision", Type: "integer", Required: true, About: "The `revision` inside the server's `plex` you read."}, apiWhy,
			{Name: "verification_scope", Type: "string", Required: true, About: "What is checked: that the share was accepted and the person sees its libraries.", Values: []string{plexLibraryVerificationScope}}, apiRiskAck,
			{Name: "acknowledge_local_activation", Type: "boolean", Required: true, About: "`true` for `finalize`, which turns the MUM account on, and `false` for `verify`."}},
		Example: `{"job_revision": 2, "checkpoint_revision": 4, "reason": "Alex accepted the share", "verification_scope": "` + plexLibraryVerificationScope + `",
 "acknowledge_in_flight_risk": true, "acknowledge_local_activation": true}`,
		Answer: apiExamplePlexJob,
		Errors: []apiError{apiBadBody, {400, "PLEX_JOB_CONFIRMATION_REQUIRED", "Something needed is missing or isn't valid."}, apiForbidden,
			{404, "NOT_FOUND", "There is no such action, or no such Plex share."}, apiJobConflict,
			{409, "PLEX_JOB_ACTION_UNRESOLVED", "Plex couldn't confirm it. Read the invite use before trying anything else."}, apiNotJSON},
	},

	"GET /api/public/invitation-paths/{path}": {
		Path:   []apiField{{Name: "path", Type: "string", Required: true, About: "The custom address: the last part of the link."}},
		Answer: `{"token": "Zk3vR8yQ1mT6wX0bN5cJ7dL2fH9gP4sA-uE_iO1kVxY"}`,
		Errors: []apiError{apiNoInvite, {409, "SHARE_KEY_UNAVAILABLE", "The key that protects invite links is missing from MUM's data folder, so custom addresses don't work."}},
	},
	"POST /api/public/invitations/{token}/view": {
		Path: []apiField{apiCodePath}, Body: []apiField{{Name: "visitor_id", Type: "string", Required: true, About: "A random lowercase UUID for this browser and invite. Keep it separate from the secret request ID."}},
		Example: `{"visitor_id":"9bf6213d-3744-47ac-acae-444cfe491b87"}`, Answer: `{"recorded":true}`,
		Errors: []apiError{apiBadBody, apiNotJSON, apiNoInvite, apiInviteGone, apiManyInvites, {400, "INVALID_VISITOR", "Missing or malformed visitor ID."}},
	},
	"GET /api/public/invitations/{token}": {
		Sometimes: []apiField{{Name: "grants.invite_to_plex_home", About: "Whether the invite is for the Plex Home, for Plex servers."}},
		Path:      []apiField{apiCodePath},
		Query:     []apiField{{Name: "plan", Type: "integer", About: "The plan the person picked, to see `servers` and `grants` for it. Without it they cover the plans still open to the guest. Library counts use the latest library sync or a synced catalogue when the service gives no count. Unknown counts are null."}},
		Answer: `{"id": 12, "revision": 1, "expires_at": "2027-06-30T00:00:00Z", "max_uses": 5, "current_uses": 1, "reserved_uses": 0,
 "servers": [{"id": 1, "name": "Home", "provider": "jellyfin", "color": null, "access_url": "https://watch.example.com", "libraries": [{"id": "1", "name": "Movies", "library_type": "movie", "item_count": 812}, {"id": "2", "name": "TV Shows", "library_type": "show", "item_count": null}], "status": "open"}],
 "accepting": true, "grants": [{"server_id": 1, "all_libraries": false, "library_ids": ["1", "2"], "allow_downloads": true, "allow_4k_transcode": false, "allow_live_tv": false}], "plans": [{` + apiExampleOffer + `, "pay_first": false, "full": false, "included_libraries": [{"server_id": 1, "name": "Movies", "library_type": "movie", "item_count": 812}, {"server_id": 1, "name": "TV Shows", "library_type": "show", "item_count": null}]}], "plan_id": 3,
 "discord": {"required": false, "requires_guild": false, "available": false, "invite_url": null, "adds_members": false}, "service_sign_in": true}`,
		Errors: []apiError{{400, "INVALID_PLAN_CHOICE", "`plan` isn't one of the invite's plans."}, apiNoInvite, {409, "LIBRARY_UNAVAILABLE", "A library it gives is gone from its server."}, apiInvitePlaces, apiInviteGone, apiManyInvites},
	},
	"POST /api/public/invitations/{token}/redeem": {
		Sometimes: apiPlexProgress,
		Path:      []apiField{apiCodePath},
		Body: []apiField{
			{Name: "visitor_id", Type: "string", About: "The random lowercase UUID used to count the view. Optional. Missing or malformed IDs do not count toward conversion."},
			{Name: "request_id", Type: "string", Required: true, About: "A secret you make up for this use, 32 to 128 characters. Sending it again returns the same use, with status 200, instead of starting another. Keep it to follow the progress."},
			{Name: "username", Type: "string", About: "The username for the new server accounts. Plex and Tofa don't need one."},
			{Name: "password", Type: "string", About: "Their password, 12 to 1,024 characters. It isn't a MUM password."},
			{Name: "server_credentials", Type: "objects", About: "A different login for some of the servers.", Fields: []apiField{
				{Name: "server_id", Type: "integer", Required: true, About: "The server."},
				{Name: "username", Type: "string", Required: true, About: "The username there."},
				{Name: "password", Type: "string", Required: true, About: "The password there, 12 to 1,024 characters."}}},
			{Name: "email", Type: "string", About: "The person's email address. Tofa needs it, to send its invitation."},
			{Name: "invitation_revision", Type: "integer", About: "The invite's `revision` you read, to refuse the use if the invite has changed since."},
			{Name: "plex_authorization_id", Type: "string", About: "For invites to a Plex server: the `id` of the confirmed Plex sign-in."},
			{Name: "discord_authorization_id", Type: "string", About: "For invites that ask for Discord: the `authorization_id` of the proven Discord account."},
			{Name: "skipped_server_ids", Type: "integers", About: "The servers the person agreed to go without. They must be exactly those whose `status` isn't `open`: `full`, `home_full` (no place left in the Plex Home) or `unavailable`."},
			{Name: "plan_id", Type: "integer", About: "For invites to several plans: the one the person picked. It can be left out when there is only one."},
			{Name: "every", Type: "string", About: "For a plan that is paid for first (`pay_first`): how often. Leave it out for the plan's own period. `year` also works for a monthly plan with a `year_amount`.", Values: []string{"month", "year"}},
			{Name: "recover", Type: "boolean", About: "Only looks up the use that `request_id` started, and never starts one."}},
		Example: `{"request_id": "` + apiExampleAttempt + `", "username": "alex", "password": "correct horse battery", "invitation_revision": 1}`,
		Status:  201, Answer: apiExampleRedeemed,
		Errors: []apiError{apiBadBody, {400, "INVALID_REVISION", "`invitation_revision` isn't valid."}, {400, "INVALID_REDEMPTION", "`request_id`, the username or the password isn't valid."},
			{400, "INVALID_PLAN_CHOICE", "No plan was picked and the invite has several, the plan isn't one of them, or it can't be paid that often."},
			{400, "INVALID_EMAIL", "The email address isn't valid, or is missing and Tofa needs it."},
			{400, "INVALID_CREDENTIALS", "A server's login is missing or isn't valid. Audiobookshelf, Kavita, Komga and RomM have their own rules and codes, such as `INVALID_KOMGA_CREDENTIALS`."},
			{400, "DISCORD_AUTH_REQUIRED", "The invite asks for Discord and this browser hasn't proven an account, or it doesn't ask and one was sent."},
			{400, "DISCORD_ACCOUNT_IN_USE", "Someone else has that Discord account."}, {400, "PLEX_AUTH_REQUIRED", "The invite gives a Plex server and this browser hasn't signed in with Plex."},
			{403, "FORBIDDEN", "The Plex sign-in isn't confirmed, or belongs to another browser or invite."}, apiNoInvite, {404, "ATTEMPT_NOT_FOUND", "With `recover`: nothing was started with that `request_id`."},
			{409, "CONFLICT", "The invite can't be used or changed since it was read, or a login was sent for a server that takes none."},
			apiInvitePlaces, apiInviteGone, {409, "SERVERS_CHANGED", "Other servers are full or unavailable than `skipped_server_ids` says. Open the invite again."}, {409, "PLEX_ACCOUNT_IN_USE", "Someone else in MUM has that Plex account."},
			apiNotJSON, apiManyInvites, apiServerBusy, apiShuttingDown, {503, "JOB_STATE_UNCERTAIN", "The outcome couldn't be saved. An administrator has to look at it."}},
	},
	"POST /api/public/invitations/{token}/receipt": {
		Sometimes: apiPlexProgress,
		Path:      []apiField{apiCodePath},
		Body:      []apiField{{Name: "job_id", Type: "string", Required: true, About: "The `id` you got when using the invite."}, apiAttemptID},
		Example:   `{"job_id": "` + apiExampleJob + `", "request_id": "` + apiExampleAttempt + `"}`, Answer: apiExampleRedeemed,
		Errors: []apiError{apiBadBody, {400, "INVALID_RECEIPT_REFERENCE", "The code, `job_id` or `request_id` isn't valid."},
			{403, "RECEIPT_UNAVAILABLE", "No use of this invite has that `job_id` and `request_id`."}, apiNotJSON, apiManyInvites},
	},
	"POST /api/public/invitations/{token}/payment": {
		Path: []apiField{apiCodePath}, Body: apiSignUpBody, Example: `{"request_id": "` + apiExampleAttempt + `"}`,
		Answer: `{"url": "https://checkout.stripe.com/c/pay/cs_live_a1B2c3D4"}`,
		Errors: append(slices.Concat([]apiError{apiBadBody, apiBadSignUp, apiNoSignUp}, apiStripeErrors),
			apiError{409, "PAYMENTS_CLOSED", "Stripe isn't connected or doesn't accept its key, it has a test key and test payments aren't allowed, or Subscriptions is off."},
			apiError{409, "PAYMENT_CONFIRMING", "It is paid for already and MUM is setting up the access."}, apiNotJSON, apiManyInvites),
	},
	"POST /api/public/invitations/{token}/payment/check": {
		Sometimes: apiPlexProgress,
		Path:      []apiField{apiCodePath}, Body: apiSignUpBody, Example: `{"request_id": "` + apiExampleAttempt + `"}`,
		Answer: strings.Replace(apiExampleRedeemed, `"paid": false`, `"paid": true`, 1),
		Errors: []apiError{apiBadBody, apiBadSignUp, apiNoSignUp, apiNotJSON, apiManyInvites},
	},
	"POST /api/public/invitations/{token}/payment/cancel": {
		Path: []apiField{apiCodePath}, Body: apiSignUpBody, Example: `{"request_id": "` + apiExampleAttempt + `"}`, Answer: `{"cancelled": true}`,
		Errors: append(slices.Concat([]apiError{apiBadBody, apiBadSignUp, apiNoSignUp}, apiStripeErrors),
			apiError{409, "PAYMENT_CONFIRMING", "It is paid for already, so it can't be cancelled."}, apiNotJSON, apiManyInvites),
	},
	"POST /api/public/invitations/{token}/discord-authorizations": {
		Path: []apiField{apiCodePath}, Body: []apiField{apiInviteRev,
			{Name: "joined_already", Type: "boolean", About: "`true` only checks that the person is on the Discord server, also when the invite says `adds_members`. Use it after they joined with `invite_url`."},
			{Name: "window", Type: "boolean", About: "`true` when Discord opens in a window of its own. That window ends on a page that closes it."}},
		Example: `{"invitation_revision": 1, "window": true}`, Status: 201,
		Answer: `{"authorization_id": "` + apiExampleProof + `", "redirect_url": "https://discord.com/oauth2/authorize?client_id=123456789012345678&response_type=code", "expires_at": "2026-12-01T18:40:00Z"}`,
		Errors: []apiError{apiBadBody, apiNoInvite, {409, "CONFLICT", "The invite changed since it was read."},
			{409, "DISCORD_UNAVAILABLE", "The invite doesn't ask for Discord, or Discord sign-in isn't set up."}, apiInviteGone, apiNotJSON, apiManyInvites,
			{429, "DISCORD_RATE_LIMITED", "Too many people are signing in with Discord right now. Try again later."}},
	},
	"GET /api/public/invitations/{token}/discord-authorization": {
		Path: []apiField{apiCodePath},
		Answer: `{"authorization_id": "` + apiExampleProof + `", "status": "verified", "error_code": null,
 "user": {"id": "123456789012345678", "username": "alex", "avatar": null}, "guild_verified": true, "invite_url": "https://discord.gg/example"}`,
		Errors: []apiError{{404, "NOT_FOUND", "This browser hasn't started proving a Discord account for the invite."}, apiManyInvites},
	},
	"POST /api/public/invitations/{token}/plex-authorizations": {
		Path: []apiField{apiCodePath}, Body: []apiField{apiInviteRev}, Example: `{"invitation_revision": 1}`, Status: 201,
		Answer: apiExamplePlexProof("pending", `"authorization_url": "https://app.plex.tv/auth#?code=example"`),
		Errors: []apiError{apiBadBody, {403, "FORBIDDEN", "There is no such invite, or `invitation_revision` isn't valid."},
			{409, "CONFLICT", "The invite changed since it was read, can't be used, or gives no Plex server."}, apiNotJSON, apiManyInvites, apiManyPlex, apiPlexNoAnswer, apiServerBusy, apiShuttingDown},
	},
	"POST /api/public/invitations/{token}/plex-authorizations/{authorization}/poll": {
		Path: []apiField{apiCodePath, apiProofPath}, Example: `{}`,
		Answer: apiExamplePlexProof("verified", `"account": {"id": "1234567", "username": "alex"}`),
		Errors: []apiError{apiBadBody, apiNotYourProof, apiProofConflict, apiNotJSON, apiManyInvites, apiManyPlex, apiPlexNoAnswer, apiServerBusy, apiShuttingDown},
	},
	"POST /api/public/invitations/{token}/plex-authorizations/{authorization}/confirm": {
		Path:    []apiField{apiCodePath, apiProofPath},
		Body:    []apiField{apiInviteRev, {Name: "expected_account_id", Type: "string", Required: true, About: "The `id` of the Plex `account` you were shown."}},
		Example: `{"invitation_revision": 1, "expected_account_id": "1234567"}`,
		Answer:  apiExamplePlexProof("confirmed", `"account": {"id": "1234567", "username": "alex"}`),
		Errors:  []apiError{apiBadBody, apiNotYourProof, apiProofConflict, apiNotJSON, apiManyInvites, apiPlexNoAnswer},
	},
}
