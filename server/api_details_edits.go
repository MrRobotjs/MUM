package main

import "slices"

const (
	apiExampleOperation = "c7a1f0b2-6e35-4c1c-9b7d-3f2e8d4a5b60"
	apiExampleSummary   = `"warnings": [], "effects": ["Expiry is MUM policy. Changing a local account's expiry signs out its MUM sessions; it does not delete provider accounts."]`
	apiExamplePrepared  = `{"id": "` + apiExampleOperation + `", "revision": "1", "state": "prepared", "action": "extend_access",
 "results": [{"uuid": "` + apiExamplePerson + `", "outcome": "pending", "reason": ""}],
 "summary": {"updated": 0, "deleted": 0, "unchanged": 0, "skipped": 0, "failed": 0, "unknown": 0, "pending": 1}, ` + apiExampleSummary + `}`
	apiExampleRunning = `{"id": "` + apiExampleOperation + `", "revision": "2", "state": "running", "action": "extend_access",
 "results": [{"uuid": "` + apiExamplePerson + `", "outcome": "pending", "reason": ""}],
 "summary": {"updated": 0, "deleted": 0, "unchanged": 0, "skipped": 0, "failed": 0, "unknown": 0, "pending": 1}, ` + apiExampleSummary + `}`
	apiExampleEdited = `{"id": "` + apiExampleOperation + `", "revision": "4", "state": "completed", "action": "extend_access",
 "results": [{"uuid": "` + apiExamplePerson + `", "outcome": "updated", "reason": ""}],
 "summary": {"updated": 1, "deleted": 0, "unchanged": 0, "skipped": 0, "failed": 0, "unknown": 0, "pending": 0}, ` + apiExampleSummary + `}`

	apiExampleRemoteBody = `"expected_actor_uuid": "` + apiExampleActor + `", "expected_service_uuid": "` + apiExampleService + `", "operation_revision": "3", "link_revision": "4",
 "server_revision": "2", "expected_is_active": true, "expected_owner_uuid": "` + apiExamplePerson + `", "reason": "Moved to another server",
 "acknowledge_remote_write": true, "acknowledge_in_flight_risk": true`
	apiExampleServiceExpiry = `{"actor_uuid": "` + apiExampleActor + `", "service_uuid": "` + apiExampleService + `", "username": "alex", "server_id": "1", "owner_uuid": "` + apiExamplePerson + `",
 "is_active": true, "access_expires_at": null, "expiry_revision": "1", "link_revision": "4", "server_revision": "2", "can_edit": true, "availability": "available", "local_only": true}`
)

func apiExampleRemote(active, state string) string {
	return `{"actor_uuid": "` + apiExampleActor + `", "service_uuid": "` + apiExampleService + `", "server_id": "2", "service_type": "jellyfin", "username": "alex",
 "owner_uuid": "` + apiExamplePerson + `", "is_active": ` + active + `, "access_expires_at": null, "operation_revision": "3", "link_revision": "4", "server_revision": "2",
 "state": "` + state + `", "error_code": null, "checked_at": null, "cleanup_scope": "account", "availability": "available", "can_disable": true,
 "enable_availability": "available", "can_enable": true, "delete_availability": "disable_first", "can_delete": false}`
}

// Fields and errors that several endpoints about edits and server access share.
var (
	apiChosenUsers   = apiField{Name: "user_uuids", Type: "strings", Required: true, About: "The accounts, 1 to 500, each once."}
	apiChosenPeople  = []apiField{{Name: "user_uuids", Type: "strings", Required: true, About: "The MUM accounts, 1 to 1,000."}}
	apiEditPath      = []apiField{{Name: "operation", Type: "string", Required: true, About: "The edit's `id`."}}
	apiEditRevision  = apiField{Name: "revision", Type: "string", Required: true, About: "The edit's `revision` you read."}
	apiBadUsers      = apiError{400, "INVALID_SELECTION", "Nobody, too many or the same account twice was chosen, or a UUID isn't valid."}
	apiBadPeople     = apiError{400, "INVALID_PEOPLE", "Nobody or more than 1,000 people were chosen."}
	apiNoEdit        = apiError{404, "NOT_FOUND", "There is no such edit."}
	apiNotYourEdit   = apiError{403, "FORBIDDEN", "Someone else prepared the edit, or the caller may not change one of the accounts."}
	apiServerBusy    = apiError{503, "PROVISIONING_BUSY", "Too much is being changed on media servers. Try again shortly."}
	apiShuttingDown  = apiError{503, "SHUTTING_DOWN", "MUM is stopping."}
	apiNoFilterHere  = apiError{409, "CONFLICT", "This address takes no filters."}
	apiServicePath   = []apiField{{Name: "service", Type: "string", Required: true, About: "The media server account's UUID."}}
	apiExpectService = apiField{Name: "expected_service_uuid", Type: "string", Required: true, About: "The account to change: the `service_uuid` you read."}
	apiExpectOwner   = apiField{Name: "expected_owner_uuid", Type: "string or null", Required: true, About: "The `owner_uuid` you read; `null` when nobody is linked."}
	apiServerRev     = apiReadBack("server_revision")

	apiRemoteBody = []apiField{apiExpectActor, apiExpectService, apiReadBack("operation_revision"), apiReadBack("link_revision"), apiServerRev, apiExpectActive, apiExpectOwner,
		{Name: "reason", Type: "string", Required: true, About: "Why, in 10 to 1,000 characters. It is kept in the log of changes."},
		{Name: "acknowledge_remote_write", Type: "boolean", Required: true, About: "Must be `true`: the account changes on the media server itself."},
		{Name: "acknowledge_in_flight_risk", Type: "boolean", Required: true, About: "Must be `true`: if the server doesn't answer, it can stay unclear whether the change was made."}}
	apiRemoteErrors = []apiError{apiBadBody, {400, "REMOTE_ACCESS_CONFIRMATION_REQUIRED", "The reason or one of the two confirmations is missing."},
		{400, "REMOTE_DELETE_CONFIRMATION_REQUIRED", "Deleting needs the exact username and its own confirmation; nothing else takes them."}, apiForbidden, apiNotFound,
		{409, "CONFLICT", "Something changed since it was read, or this can't be done now. The `availability` fields say why."}, apiNotJSON, apiServerBusy, apiShuttingDown,
		{503, "REMOTE_ACCESS_STATE_UNCERTAIN", "It is unclear whether the change was made. Read the account again before trying anything else."}}

	apiEditOperation = apiField{Name: "operation", Type: "object", Required: true, About: "What to do. Send `action` and only the fields that action uses.", Fields: []apiField{
		{Name: "action", Type: "string", Required: true, About: "The change to make.", Values: []string{"set_expiration", "extend_access", "clear_expiration", "update_libraries", "update_features", "set_plex_home",
			"set_4k_transcode", "set_purge_protection", "disable_access", "enable_access", "link_local", "move_local", "unlink_local", "delete_users"}},
		{Name: "expires_at", Type: "string", About: "For `set_expiration`: a future date in UTC, such as `2027-06-30T00:00:00Z`."},
		{Name: "days", Type: "integer", About: "For `extend_access`: how many days to add, 1 to 36,500."},
		{Name: "library_ids", Type: "strings", About: "For `update_libraries`: the only libraries each account may use."},
		{Name: "has_all_libraries", Type: "boolean", About: "For `update_libraries`: gives every library, instead of `library_ids`."},
		{Name: "add_library_ids", Type: "strings", About: "For `update_libraries`: libraries to add, leaving each account's others as they are."},
		{Name: "remove_library_ids", Type: "strings", About: "For `update_libraries`: libraries to take away, leaving each account's others as they are."},
		{Name: "allow_downloads", Type: "boolean", About: "For `update_features`. Leave it out to keep each account's setting."},
		{Name: "allow_live_tv", Type: "boolean", About: "For `update_features`. Leave it out to keep each account's setting."},
		{Name: "plex_home", Type: "boolean", About: "For `set_plex_home`: `true` invites to the Plex Home, `false` takes out of it."},
		{Name: "allow_4k_transcode", Type: "boolean", About: "For `set_4k_transcode`."},
		{Name: "purge_protected", Type: "boolean", About: "For `set_purge_protection`."},
		{Name: "target_local_user_uuid", Type: "string", About: "For `link_local` and `move_local`: the MUM account to link to."},
		{Name: "purge", Type: "object", About: "For `delete_users` as a purge: the rule every account must still meet.", Fields: []apiField{
			{Name: "inactive_days", Type: "integer", Required: true, About: "Days without watching anything, 1 to 36,500."},
			{Name: "exclude_sharers", Type: "boolean", About: "Leaves out people who share their own server back."},
			{Name: "exclude_whitelisted", Type: "boolean", About: "Leaves out accounts protected from purges."},
			{Name: "ignore_creation_date", Type: "boolean", About: "Also takes people who joined less than that many days ago and never watched anything."}}},
	}}
)

var apiEditDetails = map[string]apiDetail{
	"POST /api/users/edit/prepare": {
		Body: []apiField{
			{Name: "request_id", Type: "string", Required: true, About: "A new UUID you make up. Sending the same request with it again returns the same edit instead of a second one."},
			apiChosenUsers, apiEditOperation},
		Example: `{"request_id": "` + apiExampleRole + `", "user_uuids": ["` + apiExamplePerson + `"], "operation": {"action": "extend_access", "days": 30}}`,
		Status:  201,
		Answer:  apiExamplePrepared,
		Errors: []apiError{apiBadBody, {400, "INVALID_EDIT_OPERATION", "The action, its fields or `request_id` isn't valid, or nobody or more than 500 accounts were chosen."}, apiBadUsers, apiForbidden,
			{409, "CONFLICT", "`request_id` was used for something else, or an account changed while the edit was prepared."}, apiNotJSON, apiServerBusy, apiShuttingDown},
	},
	"GET /api/users/edit/review": {Answer: `{"operation_ids":["` + apiExampleOperation + `"]}`, Errors: []apiError{apiForbidden}},
	"POST /api/edit-operations/{operation}/ignore": {
		Path: apiEditPath, Body: []apiField{apiEditRevision, {Name: "acknowledge_uncertainty", Type: "boolean", Required: true, About: "Must be true to end review of all unconfirmed results in this edit without verifying them."}},
		Example: `{"revision":"3","acknowledge_uncertainty":true}`,
		Answer: `{"id":"` + apiExampleOperation + `","revision":"4","state":"completed","action":"delete_users",
 "results":[{"uuid":"` + apiExampleService + `","outcome":"skipped","reason":"ignored_unconfirmed"}],
 "summary":{"updated":0,"deleted":0,"unchanged":0,"skipped":1,"failed":0,"unknown":0,"pending":0},"warnings":[],"effects":["` + deleteUsersEffect + `"]}`,
		Errors: []apiError{apiBadBody, {400, "CONFIRMATION_REQUIRED", "Confirm that the outcome is unknown."}, apiNotYourEdit, apiNoEdit, {409, "CONFLICT", "The revision changed, work is pending, or the edit no longer needs review for an unknown result with a server lock."}, apiNotJSON},
	},
	"POST /api/edit-operations/{operation}/execute": {
		Path:    apiEditPath,
		Body:    []apiField{apiEditRevision, {Name: "acknowledge_effects", Type: "boolean", Required: true, About: "Must be `true`: you have read the edit's `effects` and `warnings`."}},
		Example: `{"revision": "1", "acknowledge_effects": true}`, Status: 202, Answer: apiExampleRunning,
		Errors: []apiError{apiBadBody, {400, "CONFIRMATION_REQUIRED", "`acknowledge_effects` isn't `true`."}, apiNotYourEdit, apiNoEdit,
			{409, "CONFLICT", "Something changed since the edit was prepared, or a server is busy. Prepare it again."}, apiNotJSON,
			{503, "EDIT_BUSY", "Too much is being changed on media servers. Try again shortly."}, apiShuttingDown},
	},
	"GET /api/edit-operations/{operation}": {Path: apiEditPath, Answer: apiExampleEdited, Errors: []apiError{apiNotYourEdit, apiNoEdit}},
	"POST /api/edit-operations/{operation}/reconcile": {
		Path: apiEditPath, Body: []apiField{apiEditRevision}, Example: `{"revision": "3"}`, Answer: apiExampleEdited,
		Errors: []apiError{apiBadBody, apiNotYourEdit, apiNoEdit, {409, "CONFLICT", "The edit's `state` isn't `needs_review`, or something changed since it was read."}, apiNotJSON, apiServerBusy, apiShuttingDown},
	},
	"POST /api/users/edit/expiry": {
		Body: []apiField{apiChosenUsers}, Example: `{"user_uuids": ["` + apiExamplePerson + `"]}`,
		Answer: `{"users": [{"uuid": "` + apiExamplePerson + `", "access_expires_at": "2027-06-30T00:00:00Z"}]}`,
		Errors: []apiError{apiBadBody, apiBadUsers, apiForbidden, apiNotJSON},
	},
	"GET /api/users/eligible-for-purge": {
		Query: []apiField{
			{Name: "inactive_days", Type: "integer", Required: true, About: "Days without watching anything, 1 to 36,500."},
			{Name: "exclude_sharers", Type: "string", About: "Leaves out people who share their own server back. Leaving it out means `true`.", Values: []string{"true", "false"}},
			{Name: "exclude_whitelisted", Type: "string", About: "Leaves out accounts protected from purges. Leaving it out means `true`.", Values: []string{"true", "false"}},
			{Name: "ignore_creation_date", Type: "string", About: "Also lists people who joined less than that many days ago and never watched anything. Leaving it out means `false`.", Values: []string{"true", "false"}},
			{Name: "server_id", Type: "integer", About: "Only accounts on this Plex server."},
		},
		Answer: `{"users": [{"uuid": "` + apiExampleService + `", "username": "alex", "email": null, "server_id": 1, "server_name": "Home", "service_type": "plex", "avatar_url": null,
 "created_at": "2025-01-10T12:00:00Z", "last_streamed_at": null, "last_play_source": null, "last_login_at": null, "days_since_activity": 712, "is_sharer": false, "is_whitelisted": false,
 "owner_uuid": "` + apiExamplePerson + `", "owner_name": "Alex", "owner_other_accounts": [], "owner_others_complete": true}],
 "criteria": {"inactive_days": 90, "exclude_sharers": true, "exclude_whitelisted": true, "ignore_creation_date": false}}`,
		Errors: []apiError{{400, "INVALID_PURGE_RULE", "The days are missing, or a filter isn't valid."}, apiForbidden},
	},
	"GET /api/users/without-server-access": {
		Answer: `{"people": [{"uuid": "` + apiExamplePerson + `", "name": "Alex", "servers": ["Home"], "removed_at": "2026-12-01T18:30:00Z", "kept": false}]}`,
		Errors: []apiError{apiForbidden},
	},
	"POST /api/users/without-server-access/keep": {
		Body: apiChosenPeople, Example: `{"user_uuids": ["` + apiExamplePerson + `"]}`, Answer: `{"kept": 1}`, Errors: []apiError{apiBadBody, apiBadPeople, apiForbidden, apiNotJSON},
	},
	"POST /api/users/without-server-access/restore": {
		Body: apiChosenPeople, Example: `{"user_uuids": ["` + apiExamplePerson + `"]}`, Answer: `{"restored": 1}`, Errors: []apiError{apiBadBody, apiBadPeople, apiForbidden, apiNotJSON},
	},

	"GET /api/users/{user}/remote-access": {
		Path:   apiUserPath,
		Answer: `{` + apiExampleWho + `, "link_revision": "4", "accounts": [` + apiExampleRemote("true", "none") + `]}`,
		Errors: []apiError{apiForbidden, apiNotFound, {409, "CONFLICT", "The person has too many accounts to show, or a filter was sent; this address takes none."}},
	},
	"GET /api/service-accounts/{service}/remote-access": {Path: apiServicePath, Answer: apiExampleRemote("true", "none"), Errors: []apiError{apiForbidden, apiNotFound, apiNoFilterHere}},
	"POST /api/service-accounts/{service}/remote-access/enable": {
		Path: apiServicePath, Body: apiRemoteBody, Example: `{` + apiExampleRemoteBody + `}`, Answer: apiExampleRemote("true", "enabled"), Errors: apiRemoteErrors,
	},
	"POST /api/service-accounts/{service}/remote-access/disable": {
		Path: apiServicePath, Body: apiRemoteBody, Example: `{` + apiExampleRemoteBody + `}`, Answer: apiExampleRemote("false", "disabled"), Errors: apiRemoteErrors,
	},
	"POST /api/service-accounts/{service}/remote-access/delete": {
		Path: apiServicePath,
		Body: slices.Concat(apiRemoteBody, []apiField{
			{Name: "confirm_username", Type: "string", Required: true, About: "The account's exact `username`."},
			{Name: "acknowledge_irreversible", Type: "boolean", Required: true, About: "Must be `true`: the account can't be brought back."}}),
		Example: `{` + apiExampleRemoteBody + `, "confirm_username": "alex", "acknowledge_irreversible": true}`, Answer: apiExampleRemote("false", "deleted"), Errors: apiRemoteErrors,
	},
	"GET /api/service-accounts/{service}/expiry": {Path: apiServicePath, Answer: apiExampleServiceExpiry, Errors: []apiError{apiForbidden, apiNotFound, apiNoFilterHere}},
	"PUT /api/service-accounts/{service}/expiry": {
		Path: apiServicePath,
		Body: []apiField{apiExpectActor, apiExpectService, apiReadBack("expiry_revision"), apiReadBack("link_revision"), apiServerRev, apiExpectActive, apiExpectOwner,
			{Name: "expected_access_expires_at", Type: "string or null", Required: true, About: "The `access_expires_at` you read."},
			{Name: "access_expires_at", Type: "string or null", Required: true, About: "When the access ends, in the future and in UTC, such as `2027-06-30T00:00:00Z`; `null` for never."},
			{Name: "acknowledge_local_only", Type: "boolean", Required: true, About: "Must be `true`: MUM keeps the date; nothing changes on the media server now."}},
		Example: `{"expected_actor_uuid": "` + apiExampleActor + `", "expected_service_uuid": "` + apiExampleService + `", "expiry_revision": "1", "link_revision": "4", "server_revision": "2",
 "expected_is_active": true, "expected_owner_uuid": "` + apiExamplePerson + `", "expected_access_expires_at": null, "access_expires_at": "2027-06-30T00:00:00Z", "acknowledge_local_only": true}`,
		Answer: apiExampleServiceExpiry,
		Errors: []apiError{apiBadBody, apiForbidden, apiNotFound, {409, "CONFLICT", "The date isn't valid, something needed is missing, or something changed since it was read."}, apiNotJSON},
	},
}
