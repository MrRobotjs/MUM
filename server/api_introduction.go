package main

import (
	"fmt"
	"strings"
)

// apiIntroduction opens the documentation: guides, the rules every endpoint
// shares and the live updates. Its headings are in the page's menu.
var apiIntroduction = strings.ReplaceAll(apiGuides+"\n\n"+apiLiveUpdates, "~", "`") + "\n\n" + apiLiveChannelTable()

// The texts have ~ where the page has a backtick.
const apiGuides = `Everything MUM's own pages do goes through this API, so a script can do the same. This page is made from the endpoints this copy of MUM really serves.

New here? Start with **Make your first call** below. In the examples, replace ~http://localhost:5699~ with your MUM's address and ~$TOKEN~ with your access token.

## How-to guides

### Make your first call

1. Sign in with ~POST /api/auth/login~:

~~~
curl -X POST http://localhost:5699/api/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username": "alex", "password": "a long password"}'
~~~

2. Copy the ~access_token~ from the answer.
3. Send it with every other call. ~GET /api/auth/session~ shows who you are and what you may do:

~~~
curl http://localhost:5699/api/auth/session \
  -H "Authorization: Bearer $TOKEN"
~~~

To only try something out, press **Copy Access Token** at the top of this page and paste it under **Authentication**.

If the account has an authenticator app, step 1 answers with ~code_required~ instead of an ~access_token~. Keep the cookie it sets, with ~-c cookies.txt~, and send the app's code with it to ~POST /api/auth/code~:

~~~
curl -X POST http://localhost:5699/api/auth/code \
  -b cookies.txt -c cookies.txt \
  -H 'Content-Type: application/json' \
  -d '{"code": "123456"}'
~~~

With ~set_up_required~ in that answer, the account needs an authenticator app and has none: sign in to MUM in a browser once and set it up there.

People can also approve it on their phone: ~POST /api/auth/code/approval~ asks the phone, and ~POST /api/auth/code/approval/check~ says when it is done.

### Show what's playing now

1. ~GET /api/activity/current~ with ~scope=all~ lists everyone's streams. Without it you only get your own.

~~~
curl 'http://localhost:5699/api/activity/current?scope=all' \
  -H "Authorization: Bearer $TOKEN"
~~~

2. Each of the ~items~ is one stream. ~title~ says what is playing, ~service_username~ who is watching and ~display~ how it is played.
3. To stop a stream, send its ~id~ to ~POST /api/activity/current/{observation}/terminate~.

To hear about changes instead of asking again and again, see **Live updates**.

### Invite someone

1. ~GET /api/servers~ lists your media servers. Take the ~id~ of the one to share.
2. ~GET /api/libraries~ with ~server_id~ lists its libraries. Take the ~external_id~ of each one to share, not its ~id~.
3. Make the invite with ~POST /api/invitations~:

~~~
curl -X POST http://localhost:5699/api/invitations \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"grants": [{"server_id": 1, "library_ids": ["1", "2"]}], "max_uses": 1}'
~~~

4. The person opens your MUM's address followed by ~/invite/~ and the ~token~ from the answer. ~GET /api/invitations/{invitation}/share-link~ gives that path again later.

To count visits, send ~POST /api/public/invitations/{token}/view~ once for a visible page. Send the same random ~visitor_id~ with the sign-up. Use a different ID for each invite and never reuse the secret ~request_id~. View counts are estimates. Read ~GET /api/invitations/{invitation}/traffic~ and divide ~converted_visitors~ by ~unique_visitors~ for the conversion rate when there are visitors.

To let the person pick a plan instead, send ~plan_ids~ with the ~id~ of one or more plans from ~GET /api/plans~ and leave out ~grants~. When people can pay through Stripe, a plan with a price is paid for before anything is set up. An invite with ~grants~ hides subscriptions from whoever joins, unless you send ~show_subscriptions~ as ~true~.

### Approve a request

1. ~GET /api/admin-requests~ lists the requests waiting for a decision. Take the ~id~ and ~revision~ of one.
2. Send the ~revision~ to ~POST /api/admin-requests/{request}/approve~:

~~~
curl -X POST http://localhost:5699/api/admin-requests/42/approve \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"revision": 1}'
~~~

3. MUM sends it to the Arr app. If that fails, or the title is removed from the app before it is available, its ~status~ becomes ~failed~, and ~POST /api/admin-requests/{request}/retry~ tries again.

To say no, use ~POST /api/admin-requests/{request}/decline~. It takes a ~reason~ too.

## Shared rules

### Signing in

An access token lasts 15 minutes. After that, calls answer 401 with ~UNAUTHENTICATED~. There are two ways to get a new one:

- **Renew it** with ~POST /api/auth/refresh~. This needs the cookie the sign-in set, so keep it: with curl, add ~-c cookies.txt~ when signing in and ~-b cookies.txt -c cookies.txt~ when renewing. The cookie changes each time.
- **Sign in again.** This is allowed 20 times a minute.

The sign-in itself ends after 7 days without use, and after 30 days in any case. Administrators can change both in the settings.

When a script is done, ~POST /api/auth/logout~ ends its session. Send the token or the cookie with it.

### Who may use what

Each endpoint says who may use it. **Anyone signed in** means every account, but people still only see and change what they are allowed to. Administrators have every permission, also ones added later. A permission that starts with **Manage** is the sum of the smaller ones it holds. Whoever acts on people or roles must rank above them. A few things are for the **owner** only, the account made during setup.

### Sending data

Send JSON, with the header ~Content-Type: application/json~, up to 1 MB.

### Answers

Nearly every answer is JSON in the same shape:

- It worked: ~{"data": …}~. Some lists have ~meta~ beside it, with what is needed for the next page.
- It didn't: ~{"error": {"code": "NOT_FOUND", "message": "…"}}~. The code stays the same between versions; the message is written for people.

Pictures and files are sent as they are. New fields can be added to an answer at any time, so ignore the ones you don't know.

### Errors

These can come from any endpoint. Each endpoint lists the other ones it has.

- **400** ~INVALID_BODY~: What was sent isn't valid JSON, or is too large.
- **401** ~UNAUTHENTICATED~: Not signed in, or the token has run out.
- **403** ~FORBIDDEN~: Signed in, but not allowed.
- **403** ~ORIGIN_REJECTED~: A web page on another address tried to change something.
- **404** ~NOT_FOUND~: It doesn't exist, or this account can't see it.
- **409** ~CONFLICT~: It changed since it was read, or something else is in the way.
- **415** ~JSON_REQUIRED~: The ~Content-Type~ header is missing.
- **500** ~PERSISTENCE_FAILED~: MUM couldn't save it.

A 429 means too many calls: wait as many seconds as the ~Retry-After~ header says, or a minute if there is none. A 502 or 503 means that a media server or another service didn't answer, or that MUM is busy.

### Getting the next page

Long lists come in pages. An endpoint has one of these:

- **~before~:** send the ~next_before~ of the page you have. When it is ~null~, that was the last page.
- **~after~:** the same with ~next_after~. It can also be missing on the last page.
- **~page~:** a number, starting at 1. ~total_pages~ says how many there are, and ~page_size~ sets how many are on a page where the endpoint takes it.

### Saving changes

Many things have a ~revision~. Send back the one you read when you save. If someone else saved in between, the answer is 409 and nothing is overwritten: read it again and repeat the change.

Some have their own name for it, such as ~profile_revision~. For an avatar, read ~GET /api/account/avatar~ and send its ~avatar_revision~ with ~PUT /api/account/avatar~. To reset, send zero for ~avatar_character~ and an empty string for ~avatar_color~. A few of these are text and not a number, so send them back exactly as you got them.

### Dates and IDs

- Dates are in UTC, such as ~2026-12-23T18:30:00Z~. In answers they can have parts of a second too. Send them in the same way.
- Lengths of time say their unit in the name or the description. Most are in seconds or milliseconds.
- Some IDs are numbers and others are text, even for the same thing. Treat them as text if your language is strict about it.
- ~null~ means that there is no value or that it isn't known.`

const apiLiveUpdates = `## Live updates

MUM can tell you when something changes, over a WebSocket at ~/ws~. Its address is your MUM's with ~ws~ instead of ~http~, such as ~ws://localhost:5699/ws~, or ~wss~ for ~https~. A web page can only connect to the MUM it came from.

### Connecting

Every message is JSON, in both directions.

1. Send your access token within 10 seconds of connecting:

~~~
{"type": "authenticate", "access_token": "…"}
~~~

MUM answers ~{"type": "authenticated"}~. If the token isn't good, it closes the connection.

2. Choose what to hear about, up to 64 channels. ~YOUR-UUID~ is the ~uuid~ of your account, from ~GET /api/auth/session~:

~~~
{"type": "subscribe", "channels": ["activity.YOUR-UUID.own", "notifications.YOUR-UUID"]}
~~~

MUM answers with the channels you get and the ones you may not have:

~~~
{"type": "subscriptions", "channels": ["activity.YOUR-UUID.own", "notifications.YOUR-UUID"], "rejected": []}
~~~

3. Events then look like this:

~~~
{"type": "event", "event": {"channel": "notifications.YOUR-UUID", "type": "NotificationInvalidated", "payload": {"actor_uuid": "YOUR-UUID"}, "timestamp": "2026-12-23T18:30:00Z"}}
~~~

~{"type": "unsubscribe", "channels": […]}~ stops channels.

### Staying connected

- **Before the token runs out**, send ~authenticate~ again with a new one for the same account. That clears your channels, so subscribe again after it. Otherwise the connection closes when the token stops working.
- MUM pings every 15 seconds. Most WebSocket libraries answer by themselves.
- If you read too slowly, MUM closes the connection.
- After a connection was lost, read what you show again: events sent in between are gone.

### Channels and events

Most events only say that something changed, so call the endpoint again to see what. The first one for activity, history and messages can come right after you subscribe.`

type apiLiveEvent struct {
	Channel  string // with YOUR-UUID for the subscriber's own account
	Audience string // forMembers, forAdministrators or a permission
	Type     string
	About    string
	Payload  string // an example
}

var apiLiveEvents = []apiLiveEvent{
	{"notifications.YOUR-UUID", forMembers, "NotificationInvalidated", "Your messages changed. Read them with `GET /api/notifications`.", `{"actor_uuid": "YOUR-UUID"}`},
	{"sign_ins.YOUR-UUID", forMembers, "SignInApprovalsChanged", "A sign-in to your account waits for approval, or was answered. Read them with `GET /api/account/sign-ins`.", `{}`},
	{"activity.YOUR-UUID.own", forMembers, "ActivityInvalidated", "Your own streams changed. Read them with `GET /api/account/watching` or `GET /api/activity/current`.", `{"actor_uuid": "YOUR-UUID", "scope": "own"}`},
	{"activity.YOUR-UUID.all", "view_streams", "ActivityInvalidated", "Someone's streams changed. Read them with `GET /api/activity/current` and `scope=all`.", `{"actor_uuid": "YOUR-UUID", "scope": "all"}`},
	{"history.YOUR-UUID.own", forMembers, "HistoryInvalidated", "Your play history changed. Read it with `GET /api/activity/history`.", `{"actor_uuid": "YOUR-UUID", "scope": "own"}`},
	{"history.YOUR-UUID.all", "view_history", "HistoryInvalidated", "Someone's play history changed. Read it with `GET /api/activity/history` and `scope=all`.", `{"actor_uuid": "YOUR-UUID", "scope": "all"}`},
	{"chat.global", forMembers, "ChatMessage", "Someone sent a chat message. This is the whole message.", `{"id": 5, "user_uuid": "…", "username": "alex", "message": "Hello", "created_at": "2026-12-23T18:30:00Z"}`},
	{"system.server_health", "view_media_servers", "ServerHealth", "The media servers were checked. `changed` says whether one went up or down. See `GET /api/servers`.", `{"changed": true}`},
	{"system.sync_status", "edit_media_servers", "TaskProgress", "A sync moved on. Also for people with Sync Libraries. The same as `GET /api/sync/status`.", `{"is_syncing": true, "started_at": "2026-12-23T18:30:00Z", "started_by": 1, "started_by_username": "owner", "progress": {"current_server": 1, "total_servers": 2, "current_server_name": "Home"}}`},
	{"system.scheduled_tasks", "edit_media_servers", "ScheduledTasksChanged", "A refresh started, ended or was changed. Also for people with Sync Libraries or System Settings. Read them with `GET /api/settings/scheduled-tasks`.", `{}`},
	{"system.scheduled_tasks", "edit_media_servers", "ScheduledTaskProgress", "How far a running refresh is. Also for people with Sync Libraries or System Settings. `total` is `0` when the server doesn't say.", `{"server_id": 1, "scope": "libraries", "progress": {"library": "Movies", "phase": "items", "done": 40, "total": 812}}`},
	{"system.keep_searching", "view_arr_apps", "KeepSearching", "A Keep searching run started or ended. Read it with `GET /api/arr-apps/overview`.", `{}`},
}

func apiLiveChannelTable() string {
	var b strings.Builder
	for _, e := range apiLiveEvents {
		who := "Anyone signed in."
		switch e.Audience {
		case forMembers:
		case forAdministrators:
			who = "Administrators."
		default:
			who = "People with the " + permissionByName(e.Audience).Label + " permission."
		}
		fmt.Fprintf(&b, "\n- **`%s`**, event `%s`. %s %s\n\n  `%s`\n", e.Channel, e.Type, who, e.About, e.Payload)
	}
	return b.String()
}
