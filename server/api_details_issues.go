package main

import "slices"

const apiExampleIssue = `"id": 14, "subject": "No sound after the intro", "kind": "audio", "visibility": "public", "anonymous": false, "media_type": "tv", "tmdb_id": 1399, "album_id": null, "title": "A Show", "artist": null, "year": 2026, "poster_url": "/api/discover/images?…",
 "season": 1, "episode": 3, "disc": null, "track": null, "server_id": 1, "server": "Home", "service_type": "plex", "server_color": "#e5a00d", "status": "open", "progress": "backlog", "duplicate_of": null, "reporter": "alex", "mine": true, "conversation_locked": false, "can_post": true,
 "followers": 2, "following": false, "can_follow": false, "posts": 3, "last_post_at": "2026-12-22T21:10:00Z", "revision": 1, "created_at": "2026-12-22T20:00:00Z", "updated_at": "2026-12-22T21:10:00Z"`

// Fields and errors that several endpoints about issues share.
var (
	apiIssuePath     = []apiField{{Name: "issue", Type: "integer", Required: true, About: "The issue's number."}}
	apiPostPath      = []apiField{apiIssuePath[0], {Name: "post", Type: "integer", Required: true, About: "The message's `id`."}}
	apiIssueRev      = apiField{Name: "revision", Type: "integer", Required: true, About: "The issue's `revision` you read."}
	apiIssueTitle    = []apiField{{Name: "media_type", Type: "string", About: "The kind of title.", Values: []string{"movie", "tv", "album"}}, {Name: "tmdb_id", Type: "integer", About: "The movie's or show's TMDB ID."}, {Name: "album_id", Type: "string", About: "The album's MusicBrainz ID."}}
	apiIssueKindText = "What is wrong. A movie or show can have `video`, `audio`, `subtitles` or `other`; an album `audio` or `other`; without a title it is `playback`, `connection`, `account`, `requests` or `other`."

	apiNoIssue      = apiError{404, "NOT_FOUND", "There is no such issue, or the caller may not read it."}
	apiNoPost       = apiError{404, "NOT_FOUND", "There is no such issue, message or edit, or the caller may not read it."}
	apiIssueStale   = apiError{409, "ISSUE_CHANGED", "The issue changed since it was read. Read it again."}
	apiNoIssueRight = apiError{403, "ISSUE_NOT_ALLOWED", "The caller's permissions don't allow this."}
	apiIssueLocked  = apiError{403, "ISSUE_CONVERSATION_LOCKED", "The conversation is locked."}
	apiBadIssueName = apiError{400, "INVALID_TITLE", "The movie, show or album isn't valid."}
	apiBadIssuePost = apiError{400, "INVALID_ISSUE_POST", "The message is empty or longer than 2,000 characters."}
)

var apiIssueDetails = map[string]apiDetail{
	"GET /api/issues": {
		Query: append([]apiField{{Name: "q", Type: "string", About: "Words from the subject or the title."}, {Name: "sort", Type: "string", About: "`newest` is the default.", Values: []string{"newest", "oldest"}},
			{Name: "status", Type: "string", About: "Only issues that are open and untouched, being worked on or closed.", Values: []string{"open", "active", "closed"}},
			{Name: "scope", Type: "string", About: "`mine` leaves only the caller's own.", Values: []string{"all", "mine"}}, apiBefore}, apiIssueTitle...),
		Answer: `{"issues": [{` + apiExampleIssue + `}], "next_before": 14}`,
		Errors: []apiError{{400, "INVALID_SORT", "`sort` isn't one of these."}, {400, "INVALID_CURSOR", "`before` isn't valid."}, {400, "INVALID_SCOPE", "`scope` isn't one of these."}, {400, "INVALID_STATUS", "`status` isn't one of these."}, apiBadIssueName},
	},
	"GET /api/issues/counts":  {Query: []apiField{{Name: "q", Type: "string", About: "Only counts issues with these words."}}, Answer: `{"open": 3, "active": 1, "closed": 40, "mine": 2}`},
	"GET /api/issues/summary": {Answer: `{"open": 4}`},
	"POST /api/issues": {
		Body: append([]apiField{{Name: "subject", Type: "string", Required: true, About: "What it is about, up to 120 characters."}, {Name: "kind", Type: "string", Required: true, About: apiIssueKindText},
			{Name: "message", Type: "string", Required: true, About: "What happens, up to 2,000 characters."}, {Name: "visibility", Type: "string", About: "Who can read it. `account` issues are always private.", Values: []string{"public", "private"}},
			{Name: "anonymous", Type: "boolean", About: "Hides the caller's name from readers without Reveal Anonymous Reporters."}, {Name: "server_id", Type: "integer or null", About: "The server it happens on."},
			{Name: "season", Type: "integer or null", About: "The season, for a show."}, {Name: "episode", Type: "integer or null", About: "The episode. It needs `season`."},
			{Name: "disc", Type: "integer or null", About: "The disc of the track, for an album. It needs `track`."}, {Name: "track", Type: "integer or null", About: "The track's number on its disc. It needs `disc`."}}, apiIssueTitle...),
		Example: `{"subject": "No sound after the intro", "kind": "audio", "message": "It goes silent at 1:30.", "visibility": "public", "media_type": "tv", "tmdb_id": 1399, "season": 1, "episode": 3, "server_id": 1}`,
		Status:  201, Answer: `{"id": 14}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_ISSUE", "The subject, the kind, the message, the episode or the track isn't valid."}, {400, "INVALID_ISSUE_SERVER", "The server can't be chosen for this."}, apiNoIssueRight, {404, "TITLE_NOT_FOUND", "TMDB doesn't know the title."},
			{404, "ALBUM_NOT_FOUND", "MusicBrainz doesn't know the album."}, {409, "NOT_ON_A_SERVER", "No media server has the title."}, apiNotJSON},
	},
	"GET /api/issues/servers": {Answer: `{"servers": [{"id": 1, "name": "Home", "service_type": "plex"}]}`},
	"GET /api/issues/similar": {
		Query:  append([]apiField{{Name: "subject", Type: "string", Required: true, About: "The subject being written, up to 120 characters."}}, apiIssueTitle...),
		Answer: `{"issues": [{` + apiExampleIssue + `}]}`, Errors: []apiError{{400, "INVALID_ISSUE", "The subject is empty or too long."}, apiBadIssueName},
	},
	"GET /api/issues/{issue}": {
		Path: apiIssuePath,
		Answer: `{"issue": {` + apiExampleIssue + `, "has_details_edits": true, "can": {"statuses": ["fixed"], "edit": true, "change_visibility": true, "close_as_duplicate": false, "change_progress": false, "lock": false, "delete": false, "see_anonymous_reporter": true}},
 "posts": [{"id": 40, "kind": "message", "body": "It goes silent at 1:30. See #12.", "author": "alex", "owner": false, "role": {"name": "Helpers", "color": null, "icon": null, "badge_style": "default"}, "reporter": true, "actor_run": 1, "mine": true, "revision": 2,
 "can_edit": true, "last_editor": "alex", "mentioned_issues": [12], "created_at": "2026-12-22T20:00:00Z", "duplicate_of": 9, "duplicate_subject": "Silent episodes", "duplicate_status": "open", "duplicate_progress": "backlog", "duplicate_private": false,
 "duplicate_source": {"id": 15, "visibility": "public", "subject": "No audio", "status": "duplicate", "progress": "backlog"}, "mention_source": {"id": 16, "visibility": "public", "subject": "Same here", "status": "open", "progress": "backlog"}}],
 "participants": [{"name": "alex"}], "follower_names": ["sam"], "anonymous_followers": 1}`,
		Errors: []apiError{apiNoIssue},
	},
	"PATCH /api/issues/{issue}": {
		Path: apiIssuePath,
		Body: []apiField{apiIssueRev, {Name: "subject", Type: "string", Required: true, About: "The new subject, up to 120 characters."}, {Name: "kind", Type: "string", Required: true, About: apiIssueKindText},
			{Name: "attachment", Type: "object", About: "Another title for the issue. Leaving it out keeps the one it has. Another title drops the season, episode or track.", Fields: apiIssueTitle}},
		Example: `{"revision": 1, "subject": "No sound", "kind": "audio", "attachment": {"media_type": "movie", "tmdb_id": 603}}`, Answer: `{"id": 14}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_ISSUE", "The subject, the kind or the title isn't valid."}, {400, "INVALID_ISSUE_CATEGORY", "That kind doesn't fit the title."}, apiNoIssueRight, apiNoIssue, apiIssueStale, apiNotJSON},
	},
	"DELETE /api/issues/{issue}": {
		Path: apiIssuePath, Body: []apiField{apiIssueRev}, Example: `{"revision": 1}`, Answer: `{"id": 14}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_ISSUE", "The revision is missing."}, apiNoIssue, apiIssueStale, apiNotJSON},
	},
	"GET /api/issues/{issue}/edits": {
		Path: apiIssuePath, Query: []apiField{apiBefore},
		Answer: `{"edits": [{"revision": 2, "editor": "alex", "edited_at": "2026-12-22T20:30:00Z", "first": true,
 "before": {"subject": "No sound", "kind": "audio", "title": "A Movie", "artist": null, "media_type": "movie", "tmdb_id": 603, "album_id": null, "year": 1999, "season": null, "episode": null, "disc": null, "track": null, "visibility": "public"},
 "after": {"subject": "No sound after the intro", "kind": "audio", "title": "A Show", "artist": null, "media_type": "tv", "tmdb_id": 1399, "album_id": null, "year": 2026, "season": 1, "episode": 3, "disc": null, "track": null, "visibility": "public"}}], "next_before": null}`,
		Errors: []apiError{apiNoIssue},
	},
	"POST /api/issues/{issue}/posts": {
		Path: apiIssuePath, Body: []apiField{{Name: "message", Type: "string", Required: true, About: "The message, up to 2,000 characters."}}, Example: `{"message": "It works again."}`, Status: 201, Answer: `{"id": 14}`,
		Errors: []apiError{apiBadBody, apiBadIssuePost, apiNoIssueRight, apiIssueLocked, apiNoIssue, apiNotJSON},
	},
	"PATCH /api/issues/{issue}/posts/{post}": {
		Path: apiPostPath, Body: []apiField{{Name: "message", Type: "string", Required: true, About: "The message as it should be, up to 2,000 characters."}, {Name: "revision", Type: "integer", Required: true, About: "The message's `revision` you read."}},
		Example: `{"message": "It goes silent at 1:45.", "revision": 1}`, Answer: `{"id": 14}`,
		Errors: []apiError{apiBadBody, apiBadIssuePost, {403, "FORBIDDEN", "Someone else wrote the message."}, apiIssueLocked, apiNoPost, {409, "ISSUE_CHANGED", "The message changed since it was read. Read it again."}, apiNotJSON},
	},
	"GET /api/issues/{issue}/posts/{post}/edits": {
		Path: apiPostPath, Query: []apiField{apiBefore},
		Answer: `{"edits": [{"revision": 2, "editor": "alex", "edited_at": "2026-12-22T20:30:00Z"}], "next_before": null}`, Errors: []apiError{apiNoPost},
	},
	"GET /api/issues/{issue}/posts/{post}/edits/{revision}": {
		Path:   append(slices.Clone(apiPostPath), apiField{Name: "revision", Type: "integer", Required: true, About: "The edit's `revision`."}),
		Answer: `{"body": "It goes silent at 1:45.", "previous_body": "It goes silent at 1:30."}`, Errors: []apiError{apiNoPost},
	},
	"POST /api/issues/{issue}/follow":   {Path: apiIssuePath, Answer: `{"id": 14, "following": true}`, Errors: []apiError{apiNoIssueRight, apiNoIssue, {409, "ISSUE_CANNOT_FOLLOW", "It is the caller's own, private or closed."}}},
	"DELETE /api/issues/{issue}/follow": {Path: apiIssuePath, Answer: `{"id": 14, "following": false}`},
	"PUT /api/issues/{issue}/status": {
		Path: apiIssuePath,
		Body: []apiField{apiIssueRev, {Name: "status", Type: "string", Required: true, About: "The new status.", Values: []string{"open", "fixed", "not_planned", "duplicate"}}, {Name: "duplicate_of", Type: "integer or null", About: "The other issue's number. Required for `duplicate`, and only sent with it."},
			{Name: "progress", Type: "string", About: "Where a reopened issue goes. Only sent with `open`; it needs Review Issues.", Values: []string{"backlog", "todo", "in_progress", "in_review"}}},
		Example: `{"revision": 1, "status": "fixed"}`, Answer: `{"id": 14, "status": "fixed"}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_ISSUE_STATUS", "The status, or what is sent with it, isn't valid."}, {400, "INVALID_DUPLICATE", "It can't be a duplicate of that issue."}, {403, "ISSUE_STATUS_NOT_ALLOWED", "The caller can't give the issue this status."}, apiNoIssue, apiIssueStale, apiNotJSON},
	},
	"PUT /api/issues/{issue}/visibility": {
		Path: apiIssuePath, Body: []apiField{apiIssueRev, {Name: "visibility", Type: "string", Required: true, About: "Who can read it.", Values: []string{"public", "private"}}},
		Example: `{"revision": 1, "visibility": "private"}`, Answer: `{"id": 14, "visibility": "private", "revision": 2}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_ISSUE_VISIBILITY", "`visibility` isn't one of these."}, {400, "ISSUE_MUST_BE_PRIVATE", "An issue about an account stays private."}, apiNoIssueRight, apiNoIssue, apiIssueStale, apiNotJSON},
	},
	"PUT /api/issues/{issue}/progress": {
		Path: apiIssuePath, Body: []apiField{apiIssueRev, {Name: "progress", Type: "string", Required: true, About: "The new stage.", Values: []string{"backlog", "todo", "in_progress", "in_review"}}},
		Example: `{"revision": 1, "progress": "in_progress"}`, Answer: `{"id": 14, "progress": "in_progress"}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_ISSUE_PROGRESS", "`progress` isn't one of these."}, apiNoIssue, {409, "ISSUE_CHANGED", "The issue is closed, or changed since it was read."}, apiNotJSON},
	},
	"PUT /api/issues/{issue}/conversation-lock": {
		Path: apiIssuePath, Body: []apiField{apiIssueRev, {Name: "locked", Type: "boolean", Required: true, About: "Whether the conversation is locked."}}, Example: `{"revision": 1, "locked": true}`, Answer: `{"id": 14, "conversation_locked": true}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_CONVERSATION_LOCK", "`locked` or the revision is missing."}, apiNoIssue, apiIssueStale, apiNotJSON},
	},
	"POST /api/issues/bulk-status": {
		Body: []apiField{{Name: "status", Type: "string", Required: true, About: "The new status.", Values: []string{"open", "fixed", "not_planned"}},
			{Name: "issues", Type: "objects", Required: true, About: "The issues. If one changed since it was read, none is changed.", Fields: []apiField{{Name: "id", Type: "integer", Required: true, About: "The issue's number."}, apiIssueRev}}},
		Example: `{"status": "fixed", "issues": [{"id": 14, "revision": 1}]}`, Answer: `{"changed": 1}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_ISSUE_STATUS", "The status isn't one of these."}, {400, "INVALID_ISSUE_SELECTION", "There are no issues, more than 1,000 or repeated ones, or a revision is missing."}, apiIssueStale, apiNotJSON},
	},
}
