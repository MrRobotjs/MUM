package main

import "slices"

const apiExamplePlan = `{"id": 3, "revision": 2, "name": "VIP", "description": "Everything on both servers.", "shown": true, "price": {"amount": 500, "currency": "USD", "every": "month"}, "year_amount": 5000,
 "length_days": null, "trial_days": 7, "max_members": 20,
 "servers": [{"server_id": 1, "all_libraries": false, "library_ids": ["1", "2"], "allow_downloads": true, "allow_4k_transcode": true, "allow_live_tv": false}],
 "request_permissions": ["auto_approve_movies", "request_movies", "request_series"],
 "request_limits": {"movie_limit": null, "movie_days": 7, "season_limit": 5, "season_days": 7, "album_limit": null, "album_days": 7},
 "plex_terms_accepted_at": "2026-12-25T18:30:00Z", "created_at": "2026-12-25T18:30:00Z", "updated_at": "2026-12-25T19:00:00Z", "archived_at": null}`

const apiExamplePlanBody = `"name": "VIP", "description": "Everything on both servers.", "shown": true, "price": {"amount": 500, "currency": "USD", "every": "month"}, "year_amount": 5000, "trial_days": 7, "max_members": 20,
 "servers": [{"server_id": 1, "all_libraries": false, "library_ids": ["1", "2"], "allow_downloads": true, "allow_4k_transcode": true}],
 "request_permissions": ["request_movies", "request_series", "auto_approve_movies"],
 "request_limits": {"movie_limit": null, "movie_days": 7, "season_limit": 5, "season_days": 7, "album_limit": null, "album_days": 7}, "accept_plex_terms": true`

const apiExamplePlanMember = `{"id": 7, "revision": 1, "user_uuid": "` + apiExamplePerson + `", "name": "Alex", "plan_id": 3, "plan_name": "VIP", "status": "active",
 "started_at": "2026-12-25T18:30:00Z", "ends_at": "2027-01-25T18:30:00Z", "access_ends_at": "2027-01-25T18:30:00Z", "price": {"amount": 500, "currency": "USD", "every": "month"}, "next_plan_name": null, "ends_all_access": false, "held": false, "by_stripe": true, "cancels_at": null, "stripe_url": "https://dashboard.stripe.com/subscriptions/sub_1Q2w3E4r5T6y", "stripe_missing": false, "can_change": true, "working": false,
 "servers": [{"server_id": 1, "server_name": "Living room", "service_type": "jellyfin", "state": "attention", "code": "no_account",
  "given": {"all_libraries": false, "library_ids": ["2"], "allow_downloads": true, "allow_4k_transcode": false, "allow_live_tv": false}, "turned_off": false, "removed": false, "updated_at": "2026-12-25T18:30:05Z"}]}`

const apiExampleEndedMember = `{"id": 7, "revision": 5, "user_uuid": "` + apiExamplePerson + `", "name": "Alex", "plan_id": 3, "plan_name": "VIP", "status": "ended",
 "started_at": "2026-12-25T18:30:00Z", "ends_at": "2027-01-10T09:00:00Z", "access_ends_at": "2027-01-10T09:00:00Z", "price": {"amount": 500, "currency": "USD", "every": "month"}, "next_plan_name": null, "ends_all_access": false, "held": false, "by_stripe": false, "cancels_at": null, "stripe_url": null, "stripe_missing": false, "can_change": true, "working": true,
 "servers": [{"server_id": 1, "server_name": "Living room", "service_type": "jellyfin", "state": "pending", "code": null,
  "given": {"all_libraries": false, "library_ids": ["2"], "allow_downloads": true, "allow_4k_transcode": false, "allow_live_tv": false}, "turned_off": false, "removed": false, "updated_at": "2027-01-10T09:00:00Z"}]}`

const apiExampleOffer = `"id": 3, "revision": 2, "name": "VIP", "description": "Everything on both servers.", "price": {"amount": 500, "currency": "USD", "every": "month"}, "year_amount": 5000, "length_days": null, "trial_days": 7,
  "servers": [{"server_id": 1, "server_name": "Living room", "service_type": "jellyfin", "all_libraries": false, "libraries": ["Movies", "TV Shows"], "allow_downloads": true, "allow_4k_transcode": true, "allow_live_tv": false}],
  "request_permissions": ["auto_approve_movies", "request_movies", "request_series"],
  "request_limits": {"movie_limit": null, "movie_days": 7, "season_limit": 5, "season_days": 7, "album_limit": null, "album_days": 7}`

const apiExampleMembership = `{"plan": {` + apiExampleOffer + `}, "status": "trial",
 "started_at": "2026-12-25T18:30:00Z", "ends_at": "2027-01-01T18:30:00Z", "access_ends_at": "2027-01-01T18:30:00Z", "working": true,
 "access": [{"server_id": 1, "state": "pending", "code": null, "url": null}], "price": null, "pay_every": ["month", "year"], "next_plan_name": "Free", "by_stripe": false, "cancels_at": null}`

// Another plan on the page of someone who is on one.
const apiExampleOffered = `{"id": 4, "revision": 1, "name": "Basic", "description": "", "price": {"amount": 200, "currency": "USD", "every": "month"}, "year_amount": null, "length_days": null, "trial_days": null,
  "servers": [{"server_id": 1, "server_name": "Living room", "service_type": "jellyfin", "all_libraries": false, "libraries": ["Movies"], "allow_downloads": false, "allow_4k_transcode": false, "allow_live_tv": false}],
  "request_permissions": ["request_movies"], "request_limits": {"movie_limit": null, "movie_days": 7, "season_limit": null, "season_days": 7, "album_limit": null, "album_days": 7}, "start": "pay", "blocked": null, "starts_at": null}`

const apiExampleOwnSubscription = `{"enabled": true, "member": ` + apiExampleMembership + `, "payment": null, "plans": [` + apiExampleOffered + `]}`

// The page of someone who came back from paying for their plan.
const apiExampleReturned = `{"enabled": true, "member": ` + apiExampleMembership + `, "payment": {"plan_id": 3, "plan_name": "VIP", "returned": true}, "plans": [` + apiExampleOffered + `]}`

const apiExampleStripe = `{"connected": true, "live": true, "test_payments": false, "problem": null, "paying": 12, "revision": 2, "service_sign_in": true}`

// Fields and errors that several endpoints about plans share.
var (
	apiStripeErrors = []apiError{{409, "STRIPE_OFF", "Stripe isn't connected any more."}, {409, "STRIPE_KEY_LOST", "MUM can't read the saved Stripe key. An administrator has to enter it again."},
		{502, "STRIPE_UNAVAILABLE", "Stripe didn't answer. Nothing changed in MUM."}, {502, "STRIPE_KEY_REFUSED", "Stripe doesn't accept the saved key."},
		{502, "STRIPE_KEY_PERMISSION", "The saved key is missing a permission."}, {502, "STRIPE_REFUSED", "Stripe turned the request down. The log says more."}}
	apiManyPayments = apiError{429, "RATE_LIMITED", "More than 20 tries in 10 minutes."}

	apiPlanPath = []apiField{{Name: "plan", Type: "integer", Required: true, About: "The plan's `id`."}}
	apiPlanRev  = apiField{Name: "revision", Type: "integer", Required: true, About: "The plan's `revision` you read."}
	apiPlanBody = []apiField{
		{Name: "name", Type: "string", Required: true, About: "The plan's name, up to 40 characters. Two plans can't share a name unless one is archived."},
		{Name: "description", Type: "string", About: "A few words about it, up to 300 characters."},
		{Name: "shown", Type: "boolean", Required: true, About: "Whether everyone signed in sees the plan on their Subscription page, where they can start it if it is free or has a free trial."},
		{Name: "price", Type: "object or null", About: "What it costs. Leave it out for a free plan.", Fields: []apiField{
			{Name: "amount", Type: "integer", Required: true, About: "In the currency's smallest unit: `500` is $5.00, and ¥500 for `JPY`."},
			{Name: "currency", Type: "string", Required: true, About: "The currency.", Values: planCurrencies},
			{Name: "every", Type: "string", Required: true, About: "How often it is paid.", Values: []string{"month", "year"}}}},
		{Name: "year_amount", Type: "integer or null", About: "What it costs when it is paid every year instead, in the same currency. Only for plans paid every month."},
		{Name: "length_days", Type: "integer or null", About: "How many days a free plan lasts, 1 to 3,650. Leave it out for life. Plans with a price renew instead."},
		{Name: "trial_days", Type: "integer or null", About: "How many days are free first, 1 to 90. Only for plans with a price."},
		{Name: "max_members", Type: "integer or null", About: "How many people can have it, 1 to 100,000. Leave it out for no limit."},
		{Name: "servers", Type: "objects", Required: true, About: "What it gives, for 1 to 20 servers, each once.", Fields: []apiField{
			{Name: "server_id", Type: "integer", Required: true, About: "The server."},
			{Name: "all_libraries", Type: "boolean", About: "Gives every library, instead of `library_ids`."},
			{Name: "library_ids", Type: "strings", About: "The libraries it gives, by the server's own library IDs. Needed unless `all_libraries` is `true`."},
			{Name: "allow_downloads", Type: "boolean", About: "Lets people download."},
			{Name: "allow_4k_transcode", Type: "boolean", About: "`false`, or leaving it out, has MUM stop streams that transcode a 4K source."},
			{Name: "allow_live_tv", Type: "boolean", About: "Gives Live TV. Only for servers that have it: Plex, Jellyfin and Emby."}}},
		{Name: "request_permissions", Type: "strings", About: "What people may request, and which types are approved automatically. An `auto_approve_` permission needs the `request_` one of the same type.",
			Values: []string{"request_movies", "request_series", "request_music", "request_4k_movies", "request_4k_series", "auto_approve_movies", "auto_approve_series", "auto_approve_music", "auto_approve_4k_movies", "auto_approve_4k_series"}},
		{Name: "request_limits", Type: "object", Required: true, About: "How much people may request. A limit of `null` is no limit.", Fields: []apiField{
			{Name: "movie_limit", Type: "integer or null", About: "How many movies, 1 to 1000."}, {Name: "movie_days", Type: "integer", Required: true, About: "In how many days, 1 to 365."},
			{Name: "season_limit", Type: "integer or null", About: "The same for seasons of shows."}, {Name: "season_days", Type: "integer", Required: true, About: "In how many days."},
			{Name: "album_limit", Type: "integer or null", About: "The same for albums."}, {Name: "album_days", Type: "integer", Required: true, About: "In how many days."}}},
		{Name: "accept_plex_terms", Type: "boolean", About: "Must be `true` the first time a plan with a price includes a Plex server. Plex's terms allow personal, non-commercial use only, so charging for access could cost you your Plex account. MUM keeps who accepted this and when."}}

	apiMemberPath   = []apiField{{Name: "member", Type: "integer", Required: true, About: "The member's `id`."}}
	apiMemberRev    = apiField{Name: "revision", Type: "integer", Required: true, About: "The member's `revision` you read."}
	apiMemberAbove  = apiError{403, "FORBIDDEN", "The caller isn't allowed to do this, or the person doesn't rank below them."}
	apiMemberErrors = []apiError{apiMemberAbove, apiBadBody, {400, "INVALID_ID", "The member's ID isn't valid."}, {400, "INVALID_PLAN_MEMBER", "The revision is missing."}, {404, "NOT_FOUND", "There is no such member, or they were removed."},
		{409, "MEMBER_CHANGED", "The member changed since they were read. Read them again."}, {409, "MEMBER_BUSY", "MUM is still changing the member's access. Wait until `working` is `false`."}, apiNotJSON}

	apiPayEvery = apiField{Name: "every", Type: "string", About: "How often they pay. Leave it out for the plan's own period. `year` also works for a monthly plan with a `year_amount`.", Values: []string{"month", "year"}}
	apiNoPrice  = apiError{409, "PRICE_UNAVAILABLE", "The plan can't be paid that often."}

	apiSubscriptionsOff = apiError{409, "SUBSCRIPTIONS_OFF", "Subscriptions is turned off in Settings."}

	apiNoPlan     = apiError{404, "NOT_FOUND", "There is no such plan."}
	apiBadPlanID  = apiError{400, "INVALID_ID", "The plan's ID isn't valid."}
	apiPlanStale  = apiError{409, "PLAN_CHANGED", "The plan changed since it was read. Read it again."}
	apiPlanName   = apiError{409, "PLAN_NAME_TAKEN", "Another plan that isn't archived has this name."}
	apiPlanErrors = []apiError{apiForbidden, {403, "PERMISSION_NOT_HELD", "The change adds or takes away a request the caller may not make themselves."}, apiBadBody, {400, "INVALID_PLAN", "A value is missing or out of range. The message says which."}, apiPlanName,
		{409, "PLAN_SERVER_UNAVAILABLE", "A server is turned off or listed twice, a library doesn't exist, or the server can't give what is asked. Servers of the plan that you don't change aren't checked again."},
		{409, "PLEX_TERMS_NOT_ACCEPTED", "The plan has a price and a Plex server, and `accept_plex_terms` isn't `true`."}, apiNotJSON}
)

var apiPlanDetails = map[string]apiDetail{
	"GET /api/plans":  {Answer: `{"plans": [` + apiExamplePlan + `], "currencies": ["EUR", "USD"], "payments": true, "pay_first": []}`},
	"POST /api/plans": {Body: apiPlanBody, Example: `{` + apiExamplePlanBody + `}`, Status: 201, Answer: apiExamplePlan, Errors: apiPlanErrors},
	"GET /api/plans/{plan}": {
		Path: apiPlanPath, Answer: apiExamplePlan, Errors: []apiError{apiBadPlanID, apiNoPlan},
	},
	"PUT /api/plans/{plan}": {
		Path: apiPlanPath, Body: append([]apiField{apiPlanRev}, apiPlanBody...), Example: `{"revision": 1, ` + apiExamplePlanBody + `}`, Answer: apiExamplePlan,
		Errors: append(slices.Clone(apiPlanErrors), apiBadPlanID, apiNoPlan, apiPlanStale, apiError{409, "PLAN_ARCHIVED", "The plan is archived. Restore it first."}),
	},
	"POST /api/plans/{plan}/archive": {
		Path: apiPlanPath, Body: []apiField{apiPlanRev}, Example: `{"revision": 2}`, Answer: apiExamplePlan,
		Errors: []apiError{apiBadBody, apiBadPlanID, {400, "INVALID_PLAN", "The revision is missing."}, apiNoPlan, {409, "PLAN_CHANGED", "The plan changed since it was read, or is already archived."}, apiNotJSON},
	},
	"POST /api/plans/{plan}/restore": {
		Path: apiPlanPath, Body: []apiField{apiPlanRev}, Example: `{"revision": 3}`, Answer: apiExamplePlan,
		Errors: []apiError{apiBadBody, apiBadPlanID, {400, "INVALID_PLAN", "The revision is missing."}, apiNoPlan, {409, "PLAN_CHANGED", "The plan changed since it was read, or isn't archived."}, apiPlanName, apiNotJSON},
	},
	"GET /api/plan-members": {
		Query:  []apiField{{Name: "user", Type: "string", About: "Only this person, by the `uuid` of their MUM account. The list is empty when they aren't on a plan."}},
		Answer: `{"members": [` + apiExamplePlanMember + `], "shown": null, "can_manage": null}`, Errors: []apiError{{400, "INVALID_PLAN_MEMBER", "The person's ID isn't valid, or the address has something else in it."}},
	},
	"GET /api/plan-members/people": {
		Answer: `[{"user_uuid": "` + apiExamplePerson + `", "name": "Sam", "email": "sam@example.com"}]`, Errors: []apiError{apiForbidden},
	},
	"POST /api/plan-members": {
		Body: []apiField{
			{Name: "user_uuid", Type: "string", Required: true, About: "The person's MUM account. The owner and administrators can't be on a plan."},
			{Name: "plan_id", Type: "integer", Required: true, About: "The plan."},
			{Name: "plan_revision", Type: "integer", Required: true, About: "The plan's `revision` you read."},
			{Name: "for_life", Type: "boolean", About: "`true` gives the plan without an end. Otherwise it lasts the plan's `length_days`, or one paid month or year from now."},
			apiPayEvery,
			{Name: "trial", Type: "boolean", About: "`true` starts them in the plan's free trial, which has no grace period. Each person gets one free trial. Not together with `for_life`."},
			{Name: "ends_all_access", Type: "boolean", About: "`true` ends everything the person has on the plan's servers when the plan ends. Otherwise only what the plan gave is taken. Use it for people who had their access before they joined."}},
		Example: `{"user_uuid": "` + apiExamplePerson + `", "plan_id": 3, "plan_revision": 2, "for_life": false}`, Status: 201, Answer: apiExamplePlanMember,
		Errors: []apiError{apiMemberAbove, apiBadBody, {400, "INVALID_PLAN_MEMBER", "The person, the plan or its revision is missing or isn't valid, or both `trial` and `for_life` are `true`."}, {404, "NOT_FOUND", "There is no such person or plan."}, apiPlanStale,
			{409, "PLAN_ARCHIVED", "The plan is archived. Restore it first."}, apiSubscriptionsOff, {409, "PLAN_FULL", "Every place on the plan is taken by a member or by someone accepting an invite."},
			{409, "TRIAL_USED", "The person already had a free trial."}, {409, "NO_TRIAL", "The plan has no free trial."}, apiNoPrice,
			{409, "ALREADY_MEMBER", "The person is on a plan already. Change their plan instead."}, {409, "MEMBER_NOT_ALLOWED", "The person is the owner or an administrator."},
			{409, "PERSON_PAYING", "The person has a payment page open or still pays through Stripe. A page closes after about half an hour."}, apiNotJSON},
	},
	"POST /api/plan-members/{member}/access": {
		Path: apiMemberPath, Body: []apiField{apiMemberRev}, Example: `{"revision": 1}`, Status: 202, Answer: apiExamplePlanMember,
		Errors: append(slices.Clone(apiMemberErrors), apiError{409, "SUBSCRIPTIONS_OFF", "The person's plan ended and Subscriptions is turned off in Settings."}),
	},
	"POST /api/plan-members/{member}/renew": {
		Path: apiMemberPath, Body: []apiField{apiMemberRev, {Name: "for_life", Type: "boolean", About: "`true` gives them the plan without an end."},
			apiAbout(apiPayEvery, "How often they pay from now on. Leave it out to keep it as it is. `year` also works for a monthly plan with a `year_amount`.")},
		Example: `{"revision": 1, "for_life": false}`, Answer: apiExamplePlanMember,
		Errors: append(slices.Clone(apiMemberErrors), apiSubscriptionsOff, apiNoPrice, apiError{409, "ALREADY_FOR_LIFE", "They already have the plan for life."},
			apiError{409, "PLAN_FULL", "Their plan ended and its places are taken."}, apiError{409, "MEMBER_NOT_ALLOWED", "Their plan ended and they are an administrator now."},
			apiError{409, "PAYS_WITH_STRIPE", "They pay through Stripe."}),
	},
	"POST /api/plan-members/{member}/end": {
		Path: apiMemberPath, Body: []apiField{apiMemberRev}, Example: `{"revision": 4}`, Status: 202, Answer: apiExampleEndedMember, Errors: append(slices.Concat(apiMemberErrors, apiStripeErrors), apiSubscriptionsOff),
	},
	"POST /api/plan-members/{member}/change": {
		Path: apiMemberPath, Body: []apiField{apiMemberRev,
			{Name: "plan_id", Type: "integer", Required: true, About: "The plan they move to."},
			{Name: "plan_revision", Type: "integer", Required: true, About: "That plan's `revision` you read."},
			{Name: "for_life", Type: "boolean", About: "`true` gives the plan without an end. Otherwise it lasts the plan's `length_days`, or one paid month or year from now."},
			apiPayEvery,
			{Name: "trial", Type: "boolean", About: "`true` starts them in the plan's free trial. Not together with `for_life`."}},
		Example: `{"revision": 4, "plan_id": 3, "plan_revision": 2, "every": "month"}`, Status: 202, Answer: apiExamplePlanMember,
		Errors: append(slices.Concat(apiMemberErrors, apiStripeErrors), apiSubscriptionsOff, apiPlanStale, apiNoPrice, apiError{409, "SAME_PLAN", "They are on this plan already."}, apiError{409, "PLAN_ARCHIVED", "The plan is archived. Restore it first."},
			apiError{409, "PLAN_FULL", "Every place on the plan is taken by a member or by someone accepting an invite."}, apiError{409, "TRIAL_USED", "The person already had a free trial."}, apiError{409, "NO_TRIAL", "The plan has no free trial."},
			apiError{409, "PERSON_PAYING", "The person has a payment page open. It closes after about half an hour."}, apiError{409, "MEMBER_NOT_ALLOWED", "They are an administrator now."}),
	},
	"POST /api/plan-members/end-held": {
		Body: []apiField{{Name: "members", Type: "objects", Required: true, About: "1 to 1,000 members whose `held` is `true`.", Fields: []apiField{
			{Name: "id", Type: "integer", Required: true, About: "The member's `id`."}, {Name: "revision", Type: "integer", Required: true, About: "The member's `revision` you read."}}}},
		Example: `{"members": [{"id": 7, "revision": 3}]}`, Answer: `{"approved": 1}`,
		Errors: []apiError{{403, "FORBIDDEN", "The caller isn't allowed to do this, or one of the people doesn't rank below them. Nothing was approved."}, apiBadBody, {400, "INVALID_PLAN_MEMBER", "No members, or more than 1,000."}, {409, "MEMBER_CHANGED", "One of them changed, or isn't held any more. Nothing was approved."}, apiSubscriptionsOff, apiNotJSON},
	},
	"POST /api/plan-members/{member}/remove": {
		Path: apiMemberPath, Body: []apiField{apiMemberRev}, Example: `{"revision": 1}`, Answer: `{"removed": true}`, Errors: slices.Concat(apiMemberErrors, apiStripeErrors),
	},
	"GET /api/account/subscription": {Answer: apiExampleOwnSubscription, Errors: []apiError{apiForbidden}},
	"POST /api/account/subscription": {
		Body:    []apiField{{Name: "plan_id", Type: "integer", Required: true, About: "The plan's `id`."}, {Name: "plan_revision", Type: "integer", Required: true, About: "The plan's `revision` you read."}},
		Example: `{"plan_id": 3, "plan_revision": 2}`, Status: 201, Answer: apiExampleOwnSubscription,
		Errors: append(slices.Clone(apiStripeErrors), apiBadBody, apiError{400, "INVALID_SUBSCRIPTION", "The plan or its revision is missing or isn't valid."}, apiForbidden, apiError{404, "NOT_FOUND", "There is no such plan, or it isn't shown."}, apiPlanStale, apiSubscriptionsOff,
			apiError{409, "ALREADY_MEMBER", "You are on this plan, already move to it, or your last one is still being ended."}, apiError{409, "TRIAL_USED", "You already had a free trial. Each person gets one."}, apiError{409, "PLAN_FULL", "Every place on the plan is taken."},
			apiError{409, "ASK_ADMINISTRATOR", "You can't pay for the plan yourself, or you were on it before."}, apiError{409, "PAYMENT_NEEDED", "You can only start it by paying for it."}, apiError{409, "PAYMENT_CONFIRMING", "You have a payment page open for a plan."},
			apiError{409, "ALREADY_FOR_LIFE", "You have a plan with a price for life."}, apiError{409, "PAID_AHEAD", "You paid an administrator for time you still have."}, apiError{409, "MEMBER_CHANGED", "Your plan changed at the same moment. Get your subscription again."},
			apiError{409, "MEMBER_BUSY", "MUM is still changing your access."}, apiError{409, "MEMBER_NOT_ALLOWED", "You are the owner or an administrator."}, apiManyPayments, apiNotJSON),
	},
	"POST /api/account/subscription/access": {
		Status: 202, Answer: apiExampleOwnSubscription,
		Errors: []apiError{apiForbidden, {404, "NOT_FOUND", "You aren't on a plan, or nothing is missing."}, apiSubscriptionsOff, {409, "MEMBER_BUSY", "MUM is still working on it, or tried less than a minute ago."}},
	},
	"POST /api/account/subscription/checkout": {
		Body: []apiField{{Name: "plan_id", Type: "integer", Required: true, About: "The plan's `id`. It needs a price."}, {Name: "plan_revision", Type: "integer", Required: true, About: "The plan's `revision` you read."},
			apiAbout(apiPayEvery, "How often you pay. Leave it out for the plan's own period. `year` also works for a monthly plan with a `year_amount`.")},
		Example: `{"plan_id": 3, "plan_revision": 2, "every": "year"}`, Answer: `{"url": "https://checkout.stripe.com/c/pay/cs_live_a1B2c3D4"}`,
		Errors: append(slices.Concat([]apiError{apiBadBody, {400, "INVALID_SUBSCRIPTION", "The plan or its revision is missing or isn't valid."}, apiForbidden, {404, "NOT_FOUND", "There is no such plan, or it isn't shown."}, apiPlanStale, apiSubscriptionsOff}, apiStripeErrors),
			apiError{409, "PAYMENTS_CLOSED", "The plan has no price, Stripe isn't connected or doesn't accept its key, or it has a test key and test payments aren't allowed."},
			apiError{409, "PAYMENT_CONFIRMING", "You already paid and MUM is putting you on the plan."}, apiError{409, "PAYS_WITH_STRIPE", "You already pay for this plan that often."}, apiError{409, "ALREADY_MEMBER", "Your last plan is still being ended."}, apiNoPrice,
			apiError{409, "PAID_AHEAD", "You paid an administrator for time you still have on another plan."}, apiError{409, "OTHER_CURRENCY", "The plan is priced in another currency than the one you pay for."},
			apiError{409, "ALREADY_FOR_LIFE", "You already have the plan for life."}, apiError{409, "ASK_ADMINISTRATOR", "An administrator took you off this plan."}, apiError{409, "PLAN_ARCHIVED", "The plan isn't offered any more."},
			apiError{409, "PLAN_FULL", "Every place on the plan is taken by a member or by someone who is joining or paying."}, apiError{409, "SERVER_FULL", "A Plex server of the plan has no places left."},
			apiError{409, "MEMBER_NOT_ALLOWED", "You are the owner or an administrator."}, apiManyPayments, apiNotJSON),
	},
	"POST /api/account/subscription/checkout/check": {
		Example: `{}`, Answer: apiExampleReturned, Errors: []apiError{apiBadBody, apiForbidden, apiManyPayments, apiNotJSON},
	},
	"POST /api/account/subscription/portal": {
		Example: `{}`, Answer: `{"url": "https://billing.stripe.com/p/session/a1B2c3D4"}`,
		Errors: append(slices.Clone(apiStripeErrors), apiBadBody, apiForbidden, apiError{404, "NOT_FOUND", "You don't pay through Stripe."}, apiManyPayments, apiNotJSON),
	},
	"POST /api/account/subscription/portal/check": {
		Example: `{}`, Answer: apiExampleOwnSubscription,
		Errors: append(slices.Clone(apiStripeErrors), apiBadBody, apiForbidden, apiManyPayments, apiNotJSON),
	},
	"GET /api/settings/subscriptions/stripe": {Answer: apiExampleStripe},
	"PUT /api/settings/subscriptions/stripe": {
		Body: []apiField{apiSavedRev, {Name: "api_key", Type: "string", About: "A restricted key (`rk_…`) with write access to Checkout Sessions, Subscriptions and Customer portal, or a secret key (`sk_…`). Leave it out to keep the saved one."},
			{Name: "test_payments", Type: "boolean", Required: true, About: "Whether people can pay while the key is a test key. Anyone can then get a plan with one of Stripe's test cards, so use it only to try things out."}},
		Example: `{"revision": 1, "api_key": "YOUR_STRIPE_KEY", "test_payments": false}`, Answer: apiExampleStripe,
		Errors: []apiError{apiBadBody, {400, "INVALID_STRIPE_SETTINGS", "The revision or `test_payments` is missing."}, {400, "INVALID_STRIPE_KEY", "This isn't a restricted or secret key."}, {409, "STRIPE_SETTINGS_CHANGED", "The settings changed since they were read. Read them again."},
			{409, "STRIPE_OFF", "Stripe isn't connected and there is no `api_key`."}, {409, "STRIPE_IN_USE", "People pay with a live key and this is a test key, or the other way round."},
			{409, "STRIPE_OTHER_ACCOUNT", "People pay through another Stripe account. Use a key of that one."}, {502, "STRIPE_KEY_REFUSED", "Stripe doesn't accept the key."},
			{502, "STRIPE_KEY_PERMISSION", "The key is missing one of the permissions."}, {502, "STRIPE_UNAVAILABLE", "Stripe didn't answer."}, {502, "STRIPE_REFUSED", "Stripe turned the request down. The log says more."}, apiNotJSON},
	},
	"POST /api/settings/subscriptions/stripe/disconnect": {
		Body: []apiField{apiSavedRev}, Example: `{"revision": 2}`, Answer: `{"connected": false, "live": false, "test_payments": false, "problem": null, "paying": 0, "revision": 3, "service_sign_in": true}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_STRIPE_SETTINGS", "The revision is missing."}, {409, "STRIPE_SETTINGS_CHANGED", "The settings changed since they were read. Read them again."}, {409, "STRIPE_OFF", "Stripe isn't connected."},
			{409, "STRIPE_IN_USE", "People still pay through Stripe, or have a payment page open. End or remove them first."}, apiNotJSON},
	},
	"GET /api/settings/subscriptions": {Answer: `{"enabled": true, "grace_days": 3, "remove_from_plex": true, "revision": 1}`},
	"PUT /api/settings/subscriptions": {
		Body: []apiField{apiSavedRev, {Name: "enabled", Type: "boolean", Required: true, About: "Whether Subscriptions is on. While it is off nobody joins a plan and no plan ends."},
			{Name: "grace_days", Type: "integer", Required: true, About: "How many days someone keeps their access after a missed payment, 0 to 30. Plans without a price and free trials have no grace period. Someone already in theirs keeps the end they were told."},
			{Name: "remove_from_plex", Type: "boolean", Required: true, About: "`true` also removes someone from Plex once an ended plan leaves them nothing there, which frees their place. They need a new invitation to come back. `false` only stops sharing the server."}},
		Example: `{"revision": 1, "enabled": true, "grace_days": 3, "remove_from_plex": true}`, Answer: `{"saved": true}`,
		Errors: []apiError{apiBadBody, {400, "INVALID_SUBSCRIPTION_SETTINGS", "A value is missing, or the grace period isn't 0 to 30 days."}, {409, "SUBSCRIPTION_SETTINGS_CHANGED", "The settings changed since they were read. Read them again."}, {409, "STRIPE_IN_USE", "Subscriptions can't be turned off while people pay through Stripe."}, apiNotJSON},
	},
}
