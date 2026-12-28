package main

import "slices"

const (
	apiExampleService = "b1d0c3a4-52f7-4d0b-8f39-9e1c5a7d2e60"
	apiExampleLink    = `{` + apiExampleWho + `, "service_uuid": "` + apiExampleService + `", "role_revision": "25", "link_revision": "4", "profile_revision": "1",
 "can_link": false, "can_unlink": true, "last_sign_in": false, "can_move": false, "move_last_sign_in": false}`
	apiExampleLinkBody = apiExampleExpectWho + `, "expected_service_uuid": "` + apiExampleService + `", "role_revision": "25", "link_revision": "3", "profile_revision": "1"`
	apiExampleRoleFull = `{"id": "` + apiExampleRole + `", "name": "Requesters", "description": null, "position": 40, "color": "#3b82f6", "icon": null, "badge_style": "default",
 "is_auto_managed": false, "is_protected": false, "permissions": [{"id": "request_movies", "name": "request_movies", "description": "Can request movies.", "implemented": true}],
 "user_count": 6, "can_reorder": true, "reorder_max_position": 1000000, "can_update": true, "can_delete": true, "member_changes_available": true, "member_assignment_available": true}`
	apiExampleRoleState  = `"actor_uuid": "` + apiExampleActor + `", "snapshot_revision": 31, "mutations_available": true`
	apiExampleRoleMember = `{"uuid": "` + apiExamplePerson + `", "username": "alex", "user_type": "local", "email": null, "is_active": true, "profile_revision": 1,
 "service_type": null, "server_nickname": null, "has_password": true, "can_assign": false, "can_remove": true}`
	apiExampleRoleCandidate = `{"uuid": "` + apiExamplePerson + `", "username": "alex", "user_type": "local", "email": null, "is_active": true, "profile_revision": 1,
 "service_type": null, "server_nickname": null, "has_password": true, "can_assign": true, "can_remove": false}`
	apiExampleRoleActor = `"expected_actor_uuid": "` + apiExampleActor + `", "snapshot_revision": 31`
	apiExampleRoleBody  = `{` + apiExampleRoleActor + `, "role": {"name": "Requesters", "description": null, "position": 40, "color": "#3b82f6", "icon": null,
 "badge_style": "default", "permission_ids": ["request_movies"]}}`
)

// Fields and errors that several endpoints about links and roles share.
var (
	apiLinkPath    = slices.Concat(apiUserPath, []apiField{{Name: "service", Type: "string", Required: true, About: "The media server account's UUID."}})
	apiLinkBody    = []apiField{apiExpectActor, apiExpectTarget, {Name: "expected_service_uuid", Type: "string", Required: true, About: "The media server account: the `service_uuid` you read."}, apiRoleRev, apiReadBack("link_revision"), apiProfileRev}
	apiLastSignIn  = apiField{Name: "acknowledge_last_sign_in", Type: "boolean", About: "`true` goes ahead even though someone is left without a way to sign in."}
	apiOnlySignIn  = apiError{409, "LAST_SIGN_IN_ACKNOWLEDGEMENT_REQUIRED", "Someone would be left without a way to sign in. Send `acknowledge_last_sign_in` to go ahead."}
	apiBadProfile  = apiError{400, "INVALID_SELECTION", "The UUID isn't valid. This address takes no filters."}
	apiLinkGone    = apiError{409, "CONFLICT", "It is no longer on the list, or its server is being synced or edited."}
	apiServiceUUID = apiField{Name: "service_uuid", Type: "string", Required: true, About: "The `service_uuid` from the list."}

	apiRolePath    = []apiField{{Name: "role", Type: "string", Required: true, About: "The role's `id`."}}
	apiAfter       = []apiField{{Name: "after", Type: "string", About: "For the next page, the `next_after` of the page you have. A page has up to 100 people."}}
	apiRoleActor   = apiField{Name: "expected_actor_uuid", Type: "string", Required: true, About: "Your own account's UUID: the `actor_uuid` you read."}
	apiRoleCurrent = apiField{Name: "snapshot_revision", Type: "integer", Required: true, About: "The `snapshot_revision` you read."}
	apiRoleValues  = apiField{Name: "role", Type: "object", Required: true, About: "The whole role. Send every field, also the ones that stay the same.", Fields: []apiField{
		{Name: "name", Type: "string", Required: true, About: "Up to 100 characters."},
		{Name: "description", Type: "string or null", Required: true, About: "Up to 4,000 characters."},
		{Name: "position", Type: "integer", Required: true, About: "The role's rank, 0 to 1,000,000. A higher number ranks above a lower one."},
		{Name: "color", Type: "string or null", Required: true, About: "A colour such as `#3b82f6`."},
		{Name: "icon", Type: "string or null", Required: true, About: "A Font Awesome icon's classes, such as `fa-solid fa-star`."},
		{Name: "badge_style", Type: "string", Required: true, About: "How the role's badge looks.", Values: []string{"default", "fill", "outline"}},
		{Name: "permission_ids", Type: "strings", Required: true, About: "The `id` of each permission the role gives, from **List permissions**."},
	}}
	apiBadRole      = apiError{400, "INVALID_ROLE_QUERY", "The role's ID or the page isn't valid, or there is a filter this address doesn't take."}
	apiBadRoleEdit  = apiError{400, "INVALID_ROLE_CHANGE", "A value isn't valid, or something needed is missing."}
	apiRoleNotYours = apiError{403, "FORBIDDEN", "The role, or someone who has it, isn't below the caller's own rank, or only the owner may do this."}
	apiNotHeld      = apiError{403, "PERMISSION_NOT_HELD", "The change gives or takes away a permission the caller doesn't have."}
	apiNoRole       = apiError{404, "NOT_FOUND", "There is no such role."}
	apiRoleConflict = apiError{409, "CONFLICT", "Roles changed since they were read, or the change isn't possible. Read them again."}
)

var apiPeopleDetails = map[string]apiDetail{
	"GET /api/account-links/{user}/accounts": {
		Sometimes: []apiField{{Name: "available_accounts.owner_uuid", About: "The MUM account it belongs to now, if it can be moved."}, {Name: "available_accounts.owner_name", About: "That account's name."}},
		Path:      apiUserPath,
		Answer: `{` + apiExampleWho + `, "role_revision": "25", "link_revision": "3", "profile_revision": "1", "can_link": true, "can_unlink": true, "linked_accounts": [{"uuid": "` + apiExampleService + `", "external_username": "alex", "external_email": "", "service_type": "jellyfin", "server_name": "Cabin", "server_color": "", "avatar_url": "/api/service-avatars/31?…", "can_move": false}],
 "available_accounts": [{"uuid": "` + apiExampleService + `", "external_username": "alex", "external_email": "alex@example.com", "service_type": "plex",
 "server_name": "Home", "server_color": "", "can_move": false}]}`,
		Errors: []apiError{apiBadProfile, apiForbidden, apiNotFound, {409, "CONFLICT", "There are more than 1,000 accounts to show."}},
	},
	"GET /api/account-links/{user}/{service}": {Sometimes: []apiField{{Name: "owner_uuid", About: "The MUM account it belongs to now, if any."}}, Path: apiLinkPath, Answer: apiExampleLink, Errors: []apiError{apiForbidden, apiNotFound}},
	"PUT /api/account-links/{user}/{service}": {
		Path: apiLinkPath, Body: apiLinkBody, Example: `{` + apiExampleLinkBody + `}`, Answer: apiExampleLink,
		Errors: []apiError{apiBadBody, apiForbidden, apiNotFound, apiConflict, apiNotJSON},
	},
	"DELETE /api/account-links/{user}/{service}": {
		Path: apiLinkPath, Body: slices.Concat(apiLinkBody, []apiField{apiLastSignIn}), Example: `{` + apiExampleLinkBody + `}`, Answer: apiExampleLink,
		Errors: []apiError{apiBadBody, apiForbidden, apiNotFound, apiConflict, apiOnlySignIn, apiNotJSON},
	},
	"POST /api/account-links/{user}/{service}/move": {
		Path: apiLinkPath,
		Body: slices.Concat(apiLinkBody, []apiField{
			{Name: "expected_owner_uuid", Type: "string", Required: true, About: "The person who has the account now: the `owner_uuid` you read."}, apiLastSignIn}),
		Example: `{` + apiExampleLinkBody + `, "expected_owner_uuid": "` + apiExampleActor + `"}`, Answer: apiExampleLink,
		Errors: []apiError{apiBadBody, apiForbidden, apiNotFound, apiConflict, apiOnlySignIn, apiNotJSON},
	},
	"GET /api/account-links/{user}/leftover": {
		Path:   apiUserPath,
		Answer: `{"user_uuid": "` + apiExamplePerson + `", "name": "Alex", "owned_accounts": 0, "requests": 2, "issues": 0, "can_delete": true}`,
		Errors: []apiError{apiBadProfile, apiForbidden, apiNotFound},
	},
	"GET /api/users/link-suggestions": {
		Answer: `{"suggestions": [{"service_uuid": "` + apiExampleService + `", "server_id": 1, "server_nickname": "Home", "service_type": "plex", "username": "alex",
 "email": "alex@example.com", "from_uuid": "` + apiExampleActor + `", "user_uuid": "` + apiExamplePerson + `", "user_name": "Alex", "dismissed": false}]}`,
		Errors: []apiError{apiForbidden},
	},
	"POST /api/users/link-suggestions/accept":  apiSuggestionAnswer,
	"POST /api/users/link-suggestions/dismiss": apiSuggestionAnswer,
	"POST /api/users/link-suggestions/restore": apiSuggestionAnswer,
	"GET /api/users/your-accounts": {
		Answer: `{"accounts": [{"service_uuid": "` + apiExampleService + `", "server_id": 1, "server_nickname": "Home", "service_type": "plex", "username": "sam",
 "email": "sam@example.com", "standing": "owner", "holder_uuid": null, "holder_name": "", "verified": true, "dismissed": false}]}`,
		Errors: []apiError{apiForbidden},
	},
	"POST /api/users/your-accounts/link":    apiOwnAccountAnswer,
	"POST /api/users/your-accounts/dismiss": apiOwnAccountAnswer,
	"POST /api/users/your-accounts/restore": apiOwnAccountAnswer,

	"GET /api/admin-permissions": {
		Answer: `{"permissions": [{"id": "request_movies", "name": "request_movies", "description": "Can request movies.", "implemented": true}],
 "request_media_removal_available": false, ` + apiExampleRoleState + `}`,
		Errors: []apiError{apiBadRole, apiForbidden},
	},
	"GET /api/admin-roles": {
		Answer: `{"roles": [` + apiExampleRoleFull + `], ` + apiExampleRoleState + `, "creation": {"available": true, "max_position": 1000000}, "reorder_available": false}`,
		Errors: []apiError{apiBadRole, apiForbidden},
	},
	"POST /api/admin-roles": {
		Body: []apiField{apiRoleActor, apiRoleCurrent, apiRoleValues}, Example: apiExampleRoleBody, Status: 201, Answer: apiRoleChanged("create"),
		Errors: []apiError{apiBadBody, apiBadRoleEdit, apiRoleNotYours, apiNotHeld, apiRoleConflict, apiNotJSON},
	},
	"GET /api/admin-roles/{role}": {
		Path: apiRolePath, Answer: `{"role": ` + apiExampleRoleFull + `, ` + apiExampleRoleState + `}`, Errors: []apiError{apiBadRole, apiForbidden, apiNoRole},
	},
	"PUT /api/admin-roles/{role}": {
		Path: apiRolePath, Body: []apiField{apiRoleActor, apiRoleCurrent, apiRoleValues}, Example: apiExampleRoleBody, Answer: apiRoleChanged("update"),
		Errors: []apiError{apiBadBody, apiBadRoleEdit, apiRoleNotYours, apiNotHeld, apiNoRole, apiRoleConflict, apiNotJSON},
	},
	"DELETE /api/admin-roles/{role}": {
		Path:    apiRolePath,
		Body:    []apiField{apiRoleActor, apiRoleCurrent, {Name: "acknowledge_delete", Type: "boolean", Required: true, About: "Must be `true`: the role is gone for good."}},
		Example: `{` + apiExampleRoleActor + `, "acknowledge_delete": true}`, Answer: apiRoleChanged("delete"),
		Errors: []apiError{apiBadBody, apiBadRoleEdit, apiRoleNotYours, apiNoRole, apiRoleConflict, apiNotJSON},
	},
	"POST /api/admin-roles/reorder": {
		Body: []apiField{apiRoleActor, apiRoleCurrent, {Name: "positions", Type: "objects", Required: true, About: "Every role with its new position. No two may share one.", Fields: []apiField{
			{Name: "id", Type: "string", Required: true, About: "The role's `id`."},
			{Name: "position", Type: "integer", Required: true, About: "Its rank, 0 to 1,000,000. A higher number ranks above a lower one."}}}},
		Example: `{` + apiExampleRoleActor + `, "positions": [{"id": "` + apiExampleRole + `", "position": 20}, {"id": "` + apiExampleService + `", "position": 10}]}`,
		Answer:  `{"actor_uuid": "` + apiExampleActor + `", "snapshot_revision": 32, "operation": "reorder"}`,
		Errors:  []apiError{apiBadBody, apiBadRoleEdit, apiRoleNotYours, apiRoleConflict, apiNotJSON},
	},
	"GET /api/admin-roles/{role}/users": {
		Path: apiRolePath, Query: apiAfter,
		Answer: `{"members": [` + apiExampleRoleMember + `], ` + apiExampleRoleState + `, "role_id": "` + apiExampleRole + `", "member_changes_available": true, "total": 1, "next_after": null}`,
		Errors: []apiError{apiBadRole, apiForbidden, apiNoRole},
	},
	"GET /api/admin-roles/{role}/candidates": {
		Path: apiRolePath, Query: apiAfter,
		Answer: `{"candidates": [` + apiExampleRoleCandidate + `], ` + apiExampleRoleState + `, "role_id": "` + apiExampleRole + `", "member_changes_available": true, "total": 1, "next_after": null}`,
		Errors: []apiError{apiBadRole, apiRoleNotYours, apiNoRole},
	},
	"POST /api/admin-roles/{role}/memberships": {
		Path: apiRolePath,
		Body: []apiField{apiRoleActor, apiRoleCurrent,
			{Name: "operation", Type: "string", Required: true, About: "`assign` gives the role, `remove` takes it away.", Values: []string{"assign", "remove"}},
			{Name: "targets", Type: "objects", Required: true, About: "The people, 1 to 100. It is done for all of them or for none.", Fields: []apiField{
				{Name: "user_uuid", Type: "string", Required: true, About: "The person's `uuid`."},
				{Name: "profile_revision", Type: "integer", Required: true, About: "The person's `profile_revision` you read."}}},
			{Name: "acknowledge_permission_change", Type: "boolean", Required: true, About: "Must be `true`: what these people may do changes at once."}},
		Example: `{` + apiExampleRoleActor + `, "operation": "assign", "targets": [{"user_uuid": "` + apiExamplePerson + `", "profile_revision": 1}], "acknowledge_permission_change": true}`,
		Answer: `{"actor_uuid": "` + apiExampleActor + `", "role_id": "` + apiExampleRole + `", "operation": "assign", "snapshot_revision": 32,
 "targets": [{"user_uuid": "` + apiExamplePerson + `", "profile_revision": 1}]}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_ROLE_MEMBERSHIP", "A value isn't valid, or something needed is missing."}, apiRoleNotYours, apiNotHeld, apiNoRole, apiRoleConflict, apiNotJSON},
	},
	"GET /api/admin-roles/everyone": {Answer: apiExampleEveryone, Errors: []apiError{apiForbidden}},
	"PUT /api/admin-roles/everyone": {
		Body: []apiField{apiRoleActor, apiRoleCurrent,
			{Name: "permission_ids", Type: "strings", Required: true, About: "Every permission all accounts have from now on; the ones left out are taken away."}},
		Example: `{` + apiExampleRoleActor + `, "permission_ids": ["report_issues", "view_issues"]}`,
		Answer:  apiExampleEveryone,
		Errors: []apiError{apiBadBody, {400, "INVALID_EVERYONE_PERMISSIONS", "The revision is missing, or a permission is listed twice, doesn't exist, or is one that only roles can give: Administrator and the ones about users, roles, invites, subscriptions, servers, Arr apps, settings and what people watch."},
			apiForbidden, apiNotHeld, {409, "CONFLICT", "Roles changed since they were read, or nothing would change."}, apiNotJSON},
	},
}

const apiExampleEveryone = `{"permission_ids": ["report_issues", "view_issues"], "snapshot_revision": 31}`

var (
	apiSuggestionAnswer = apiDetail{
		Body:    []apiField{apiServiceUUID, {Name: "user_uuid", Type: "string", Required: true, About: "The suggested person: the `user_uuid` from the list."}},
		Example: `{"service_uuid": "` + apiExampleService + `", "user_uuid": "` + apiExamplePerson + `"}`,
		Answer:  `{"service_uuid": "` + apiExampleService + `", "user_uuid": "` + apiExamplePerson + `"}`,
		Errors:  []apiError{apiBadBody, apiForbidden, apiLinkGone, apiNotJSON},
	}
	apiOwnAccountAnswer = apiDetail{
		Body:    []apiField{apiServiceUUID},
		Example: `{"service_uuid": "` + apiExampleService + `"}`,
		Answer:  `{"service_uuid": "` + apiExampleService + `"}`,
		Errors:  []apiError{apiBadBody, apiForbidden, apiLinkGone, apiNotJSON},
	}
)

func apiRoleChanged(operation string) string {
	return `{"actor_uuid": "` + apiExampleActor + `", "snapshot_revision": 32, "operation": "` + operation + `", "role_id": "` + apiExampleRole + `"}`
}
