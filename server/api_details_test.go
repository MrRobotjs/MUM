package main

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// The details name endpoints, fields and error codes the code really has.
func TestAPIDetailsMatchTheCode(t *testing.T) {
	a, _ := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var source strings.Builder
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") || strings.HasPrefix(name, "api_details") {
			continue
		}
		text, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		source.Write(text)
	}
	for _, group := range apiGroups {
		for _, e := range group.Endpoints {
			if d, written := apiDetails[e.Route]; !written || d.Answer == "" && !d.Picture && d.File == "" && d.Status == 0 && d.Errors == nil {
				t.Error("no details:", e.Route)
			}
		}
	}
	for route, d := range apiDetails {
		method, path, _ := strings.Cut(route, " ")
		if !slices.Contains(a.apiRoutes, apiRoute{method, path}) {
			t.Error("details for a route that isn't served:", route)
		}
		if !d.Picture && d.Answer != "" && !json.Valid([]byte(d.Answer)) {
			t.Error("the example answer isn't JSON:", route)
		}
		if strings.Contains(d.Answer, `"api_key"`) {
			t.Error("the example answer shows a key:", route)
		}
		for _, f := range d.Path {
			if !strings.Contains(path, "{"+f.Name+"}") {
				t.Error("no such part of the path:", route, f.Name)
			}
		}
		for _, f := range d.Query {
			// Browsing's and the purge list's filters have their own tests.
			if path != "/api/discover/browse/{kind}" && path != "/api/users/eligible-for-purge" && !strings.Contains(source.String(), `.Get("`+f.Name+`")`) && !strings.Contains(source.String(), `case "`+f.Name+`"`) && !strings.Contains(source.String(), `values["`+f.Name+`"]`) {
				t.Error("nothing reads the filter:", route, f.Name)
			}
		}
		for _, e := range d.Errors {
			// The ways the code names an error's code.
			if !slices.ContainsFunc([]string{", " + asJSON(e.Status) + `, "` + e.Code + `"`, `, status, "` + e.Code + `"`, `return "` + e.Code + `", "`, `&inputProblem{"` + e.Code + `"`, `&streamStopProblem{` + asJSON(e.Status) + `, "` + e.Code + `"`, `&requestProblem{` + asJSON(e.Status) + `, "` + e.Code + `"`,
				`outcome, code = "failed", "` + e.Code + `"`, `Code: "` + e.Code + `"`, ` = "` + strings.TrimPrefix(e.Code, "DISCORD_") + `"`}, func(written string) bool { return strings.Contains(source.String(), written) }) {
				t.Error("nothing answers with:", route, e.Status, e.Code)
			}
		}
		if d.Example == "" {
			continue
		}
		// Bodies are read strictly, so a field the endpoint doesn't know is
		// refused as an invalid body. Empty values change nothing.
		body, example := map[string]any{}, map[string]any{}
		for _, f := range d.Body {
			body[f.Name] = nil
		}
		if err := json.Unmarshal([]byte(d.Example), &example); err != nil {
			t.Error("the example body isn't JSON:", route, err)
		}
		for name := range example {
			if _, known := body[name]; !known {
				t.Error("the example sends an undocumented field:", route, name)
			}
		}
		if problem := apiTypeProblem(d.Body, example); problem != "" {
			t.Error("the example body doesn't fit its fields:", route, problem)
		}
		w := apiRequest(a, method, pathParameter.ReplaceAllString(path, "1"), owner, body, nil)
		if strings.Contains(w.Body.String(), "UNAUTHENTICATED") || strings.Contains(w.Body.String(), "DISCOVER_OFF") || strings.Contains(w.Body.String(), "INVALID_BODY") {
			t.Error("the documented body isn't what the endpoint reads:", route, w.Code, w.Body.String())
		}
	}
}

// apiTypeProblem says which value isn't of its field's type, or which
// required field is missing.
func apiTypeProblem(fields []apiField, values map[string]any) string {
	for _, f := range fields {
		v, sent := values[f.Name]
		if !sent {
			if f.Required {
				return f.Name + " is required"
			}
			continue
		}
		kind, list := strings.CutSuffix(strings.TrimSuffix(f.Type, " or null"), "s")
		if v == nil && !strings.HasSuffix(f.Type, " or null") {
			return f.Name + " can't be null"
		}
		items, isList := v.([]any)
		if v != nil && isList != list {
			return f.Name + " isn't " + f.Type
		}
		if !list && v != nil {
			items = []any{v}
		}
		for _, item := range items {
			fits := false
			switch value := item.(type) {
			case string:
				fits = kind == "string" && (f.Values == nil || value == "" || slices.Contains(f.Values, value))
			case float64:
				fits = kind == "number" || kind == "integer"
			case bool:
				fits = kind == "boolean"
			case map[string]any:
				if fits = kind == "object"; fits && f.Fields != nil {
					if problem := apiTypeProblem(f.Fields, value); problem != "" {
						return f.Name + ": " + problem
					}
				}
			}
			if !fits {
				return f.Name + " isn't " + f.Type + " or one of its values"
			}
		}
	}
	return ""
}

// The example answers have exactly the fields the server sends.
func TestAPIExampleAnswersHaveEveryField(t *testing.T) {
	for _, c := range []struct {
		route, in string
		list      bool
		sent      any
	}{
		{"GET /api/admin-requests", "requests", true, reviewRequestView{}},
		{"GET /api/requests", "requests", true, mediaRequestView{}},
		{"GET /api/admin-requests/blocklist", "titles", true, blockedTitle{}},
		{"GET /api/requests/advanced", "apps", true, advancedRequestApp{}},
		{"GET /api/badges", "servers", true, serverBadges{}},
		{"GET /api/account-links/{user}/accounts", "available_accounts", true, accountLinkAccount{}},
		{"GET /api/users/link-suggestions", "suggestions", true, linkSuggestion{}},
		{"GET /api/users/your-accounts", "accounts", true, yourAccountCandidate{}},
		{"GET /api/admin-roles", "roles", true, adminRoleRecord{}},
		{"GET /api/admin-roles/{role}/users", "members", true, adminRoleMemberRecord{}},
		{"GET /api/admin-roles/{role}/candidates", "candidates", true, adminRoleMemberRecord{}},
		{"POST /api/users/edit/prepare", "", false, editReceipt{}},
		{"POST /api/edit-operations/{operation}/execute", "", false, editReceipt{}},
		{"GET /api/edit-operations/{operation}", "", false, editReceipt{}},
		{"GET /api/users/eligible-for-purge", "criteria", false, editPurgeRule{}},
		{"GET /api/users/without-server-access", "people", true, accessReviewPerson{}},
		{"GET /api/users/{user}/remote-access", "", false, serviceRemotePlan{}},
		{"GET /api/users/{user}/remote-access", "accounts", true, serviceRemoteRecord{}},
		{"GET /api/service-accounts/{service}/remote-access", "", false, serviceRemoteRecord{}},
		{"GET /api/service-accounts/{service}/expiry", "", false, serviceExpiryRecord{}},
		{"GET /api/discover/search", "results", true, discoverTitle{}},
		{"GET /api/discover/movie/{tmdb}", "title", false, discoverDetails{}},
		{"GET /api/discover/tv/{tmdb}", "title", false, discoverDetails{}},
		{"GET /api/discover/tv/{tmdb}/season/{season}", "season", false, discoverSeasonDetails{}},
		{"GET /api/discover/person/{person}", "person", false, discoverPerson{}},
		{"GET /api/discover/collection/{collection}", "collection", false, discoverCollection{}},
		{"GET /api/discover/music", "results", true, discoverAlbum{}},
		{"GET /api/discover/music/{album}", "album", false, discoverAlbumPage{}},
		{"GET /api/discover/music/{album}/artists", "artists", true, albumPerson{}},
		{"GET /api/discover/music/{album}/more", "results", true, discoverAlbum{}},
	} {
		var answer map[string]json.RawMessage
		if err := json.Unmarshal([]byte(apiDetails[c.route].Answer), &answer); err != nil {
			t.Fatal(c.route, err)
		}
		var shown, sent map[string]any
		raw := answer[c.in]
		if c.in == "" {
			raw = json.RawMessage(apiDetails[c.route].Answer)
		}
		if c.list {
			var list []json.RawMessage
			if err := json.Unmarshal(raw, &list); err != nil || len(list) == 0 {
				t.Fatal(c.route, err)
			}
			raw = list[0]
		}
		if err := json.Unmarshal(raw, &shown); err != nil {
			t.Fatal(c.route, err)
		}
		if err := json.Unmarshal([]byte(asJSON(c.sent)), &sent); err != nil {
			t.Fatal(c.route, err)
		}
		if got, want := slices.Sorted(maps.Keys(shown)), slices.Sorted(maps.Keys(sent)); !slices.Equal(got, want) {
			t.Errorf("%s shows %v, the server sends %v", c.route, got, want)
		}
	}
}

// Browsing refuses a bad value for every documented filter, so each one is
// really read, and the documented sorts and rows are the real ones.
func TestAPIDetailsOfDiscoverChoices(t *testing.T) {
	browse := apiDetails["GET /api/discover/browse/{kind}"]
	for _, f := range browse.Query {
		q := url.Values{f.Name: {"!"}}
		_, movieErr := browseQuery("movie", q)
		_, showErr := browseQuery("tv", q)
		if movieErr == nil || showErr == nil {
			t.Error("browsing doesn't read", f.Name)
		}
	}
	music := append(slices.Collect(maps.Keys(chartRanges)), "release-desc", "release-asc")
	for _, c := range []struct {
		name         string
		listed, real []string
	}{
		{"movie sorts", browse.Query[0].Values, slices.Collect(maps.Keys(browseSorts["movie"]))},
		{"show sorts", browse.Query[0].Values, slices.Collect(maps.Keys(browseSorts["tv"]))},
		{"rows", apiDetails["GET /api/discover/lists/{list}"].Path[0].Values, slices.Collect(maps.Keys(discoverLists))},
		{"music sorts", apiDetails["GET /api/discover/music"].Query[0].Values, music},
		{"request statuses", apiDetails["GET /api/admin-requests"].Query[0].Values, slices.Collect(maps.Keys(reviewStatuses))},
	} {
		if !slices.Equal(slices.Sorted(slices.Values(c.listed)), slices.Sorted(slices.Values(c.real))) {
			t.Error(c.name, c.listed, c.real)
		}
	}
}

// The examples about users have the fields of real answers.
func TestAPIUserExamplesMatchRealAnswers(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	_, member := requestMember(t, a, s, owner, "member", "request_movies")
	var role string
	if err := s.reader.QueryRow("SELECT role_id FROM admin_privileges WHERE user_uuid=?", member).Scan(&role); err != nil {
		t.Fatal(err)
	}
	fields := func(raw []byte) []string {
		var one map[string]any
		var list []map[string]any
		if json.Unmarshal(raw, &one) != nil && json.Unmarshal(raw, &list) == nil && len(list) > 0 {
			one = list[0]
		}
		return slices.Sorted(maps.Keys(one))
	}
	for _, route := range []string{"GET /api/users", "GET /api/users/{user}", "GET /api/users/{user}/activation", "GET /api/users/{user}/expiry", "GET /api/users/{user}/local-credentials",
		"GET /api/users/{user}/notes", "GET /api/users/{user}/request-limits", "GET /api/users/{user}/debug", "GET /api/badges", "GET /api/account-links/{user}/accounts", "GET /api/account-links/{user}/leftover", "GET /api/admin-permissions",
		"GET /api/admin-roles", "GET /api/admin-roles/{role}", "GET /api/admin-roles/{role}/users", "GET /api/admin-roles/{role}/candidates", "GET /api/admin-roles/everyone", "POST /api/users/sync-all", "POST /api/users/{user}/sessions/sign-out"} {
		method, path, _ := strings.Cut(route, " ")
		w := apiRequest(a, method, strings.NewReplacer("{user}", member, "{role}", role).Replace(path), owner, nil, nil)
		var real struct {
			Data, Meta json.RawMessage
		}
		if err := json.Unmarshal(w.Body.Bytes(), &real); err != nil || w.Code != 200 {
			t.Fatal(route, w.Code, w.Body.String())
		}
		if got, want := slices.DeleteFunc(fields([]byte(apiDetails[route].Answer)), func(name string) bool { return apiSometimes(route, name) }), fields(real.Data); len(want) == 0 || !slices.Equal(got, want) {
			t.Errorf("%s shows %v, the server sends %v", route, got, want)
		}
		if (len(real.Meta) > 0) != (apiDetails[route].Meta != "") {
			t.Error("the example's meta differs:", route)
		}
	}
	for _, order := range apiDetails["GET /api/users"].Query[2].Values {
		if w := apiRequest(a, "GET", "/api/users?sort="+order, owner, nil, nil); w.Code != 200 {
			t.Error("no such order:", order, w.Code)
		}
	}
}

// An edit takes every documented action, and its fields and those of the purge
// list are the ones the server reads.
func TestAPIDetailsOfEdits(t *testing.T) {
	yes, later := true, time.Now().Add(48*time.Hour).UTC().Format(time.RFC3339)
	person := newUUID()
	fields := map[string]editOperationInput{
		"set_expiration": {ExpiresAt: &later}, "extend_access": {Days: 30}, "update_libraries": {LibraryIDs: []string{"1"}}, "update_features": {AllowDownloads: &yes},
		"set_plex_home": {PlexHome: &yes}, "set_4k_transcode": {Allow4KTranscode: &yes}, "set_purge_protection": {PurgeProtected: &yes},
		"link_local": {TargetLocalUserUUID: person}, "move_local": {TargetLocalUserUUID: person},
	}
	for _, action := range apiEditOperation.Fields[0].Values {
		op := fields[action]
		op.Action = action
		if !validEditInput(op) {
			t.Error("an edit doesn't take", action)
		}
	}
	for _, f := range []apiField{apiEditOperation, apiEditOperation.Fields[len(apiEditOperation.Fields)-1]} {
		body := map[string]any{}
		for _, inner := range f.Fields {
			body[inner.Name] = nil
		}
		decoder := json.NewDecoder(strings.NewReader(asJSON(map[string]any{f.Name: body})))
		decoder.DisallowUnknownFields()
		var in struct {
			Operation editOperationInput `json:"operation"`
			Purge     editPurgeRule      `json:"purge"`
		}
		if err := decoder.Decode(&in); err != nil {
			t.Error(f.Name, err)
		}
	}
	for _, f := range apiDetails["GET /api/users/eligible-for-purge"].Query {
		values := map[string][]string{"inactive_days": {"90"}}
		if _, _, ok := parsePurgeQuery(values); !ok {
			t.Fatal("the purge list doesn't take days")
		}
		value := "1"
		if len(f.Values) > 0 {
			value = f.Values[0]
		}
		values[f.Name] = []string{value}
		if _, _, ok := parsePurgeQuery(values); !ok {
			t.Error("the purge list doesn't read", f.Name)
		}
	}
}

// apiShape lists every field in an answer, with the fields inside it. A list
// has the fields of all its items.
func apiShape(prefix string, value any, into map[string]bool) {
	switch v := value.(type) {
	case map[string]any:
		for name, inner := range v {
			into[prefix+name] = true
			apiShape(prefix+name+".", inner, into)
		}
	case []any:
		for _, inner := range v {
			apiShape(prefix, inner, into)
		}
	}
}

func apiShapeOf(t *testing.T, raw []byte) []string {
	t.Helper()
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err, string(raw))
	}
	into := map[string]bool{}
	apiShape("", value, into)
	return slices.Sorted(maps.Keys(into))
}

func apiShapeDifference(example, real []string) string {
	without := func(names, others []string) []string {
		return slices.DeleteFunc(slices.Clone(names), func(name string) bool { return slices.Contains(others, name) })
	}
	return fmt.Sprintf("the example leaves out %v and makes up %v", without(real, example), without(example, real))
}

// checkAPIExample compares an endpoint's example with a real answer, which it
// returns.
func checkAPIExample(t *testing.T, route string, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	d, known := apiDetails[route]
	if want := max(d.Status, 200); !known || w.Code != want {
		t.Fatal(route, w.Code, w.Body.String())
	}
	if d.Answer == "" {
		if strings.Contains(w.Body.String(), `"data"`) {
			t.Error("the answer has no example:", route)
		}
		return nil
	}
	var real struct {
		Data, Meta json.RawMessage
	}
	if err := json.Unmarshal(w.Body.Bytes(), &real); err != nil {
		t.Fatal(route, err)
	}
	got, want := apiShapeOf(t, []byte(d.Answer)), apiShapeOf(t, real.Data)
	got = slices.DeleteFunc(got, func(field string) bool { return apiSometimes(route, field) && !slices.Contains(want, field) })
	if !slices.Equal(got, want) {
		t.Errorf("%s: %s", route, apiShapeDifference(got, want))
	}
	if len(real.Meta) == 0 != (d.Meta == "") {
		t.Error("the example's meta differs:", route)
	} else if d.Meta != "" && !slices.Equal(apiShapeOf(t, []byte(d.Meta)), apiShapeOf(t, real.Meta)) {
		t.Error("the example's meta differs:", route, string(real.Meta))
	}
	data := map[string]any{}
	_ = json.Unmarshal(real.Data, &data)
	return data
}

// The examples about invites have the fields of real answers, at every depth.
func TestAPIInviteExamplesMatchRealAnswers(t *testing.T) {
	checked := map[string]bool{}
	check := func(route string, w *httptest.ResponseRecorder) map[string]any {
		t.Helper()
		checked[route] = true
		return checkAPIExample(t, route, w)
	}

	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	good, bad := newProvisioningFixture(t, ""), newProvisioningFixture(t, "password")
	_, _, servers := prepareInvitation(t, a, owner, good, bad)
	yes, no := true, false
	invite := func(server int64, more map[string]any) (string, string) {
		t.Helper()
		body := map[string]any{"grants": []InvitationGrant{{ServerID: server, LibraryIDs: []string{"movies"}, Allow4KTranscode: &yes, PurgeProtected: &no}}}
		maps.Copy(body, more)
		data := check("POST /api/invitations", apiRequest(a, "POST", "/api/invitations", owner, body, nil))
		return asJSON(data["id"]), data["token"].(string)
	}
	id, token := invite(servers[0], map[string]any{"custom_path": "movie-night"})
	public := "/api/public/invitations/" + token
	check("GET /api/public/invitation-paths/{path}", apiRequest(a, "GET", "/api/public/invitation-paths/movie-night", "", nil, nil))
	activityExec(t, s, "UPDATE subscription_settings SET enabled=1")
	plan := createPlan(t, a, owner, planBody(servers[0], map[string]any{"servers": []map[string]any{{"server_id": servers[0], "all_libraries": false, "library_ids": []string{"movies"}, "allow_downloads": false, "allow_4k_transcode": true, "allow_live_tv": false}}}))
	withPlan := responseData(t, apiRequest(a, "POST", "/api/invitations", owner, map[string]any{"plan_ids": []any{plan["id"]}, "grants": []any{}}, nil))
	check("GET /api/public/invitations/{token}", apiRequest(a, "GET", "/api/public/invitations/"+withPlan["token"].(string), "", nil, nil))
	visitor := newUUID()
	check("POST /api/public/invitations/{token}/view", apiRequest(a, "POST", public+"/view", "", map[string]any{"visitor_id": visitor}, nil))
	attempt := redeemBody("alex", newUUID())
	attempt["visitor_id"] = visitor
	used := check("POST /api/public/invitations/{token}/redeem", apiRequest(a, "POST", public+"/redeem", "", attempt, nil))
	check("POST /api/public/invitations/{token}/receipt", apiRequest(a, "POST", public+"/receipt", "", map[string]any{"job_id": used["id"], "request_id": attempt["request_id"]}, nil))
	check("GET /api/invitations", apiRequest(a, "GET", "/api/invitations", owner, nil, nil))
	check("GET /api/plan-members/people", apiRequest(a, "GET", "/api/plan-members/people", owner, nil, nil))
	check("GET /api/shareable-servers", apiRequest(a, "GET", "/api/shareable-servers", owner, nil, nil))
	check("GET /api/invitations/options", apiRequest(a, "GET", "/api/invitations/options", owner, nil, nil))
	check("GET /api/invitations/{invitation}/traffic", apiRequest(a, "GET", "/api/invitations/"+id+"/traffic", owner, nil, nil))
	check("GET /api/invitations/{invitation}", apiRequest(a, "GET", "/api/invitations/"+id, owner, nil, nil))
	check("GET /api/invitations/{invitation}/share-link", apiRequest(a, "GET", "/api/invitations/"+id+"/share-link", owner, nil, nil))
	check("GET /api/provisioning-jobs", apiRequest(a, "GET", "/api/provisioning-jobs", owner, nil, nil))
	check("PATCH /api/invitations/{invitation}", apiRequest(a, "PATCH", "/api/invitations/"+id, owner, map[string]any{"revision": 1, "is_active": true, "grants": []InvitationGrant{{ServerID: servers[0], AllLibraries: true}}}, nil))
	check("POST /api/invitations/actions", apiRequest(a, "POST", "/api/invitations/actions", owner, map[string]any{"ids": []json.RawMessage{json.RawMessage(id)}, "action": "disable"}, nil))
	check("DELETE /api/invitations/{invitation}", apiRequest(a, "DELETE", "/api/invitations/"+id, owner, nil, nil))
	_, token = invite(servers[1], nil)
	stopped := responseData(t, apiRequest(a, "POST", "/api/public/invitations/"+token+"/redeem", "", redeemBody("sam", newUUID()), nil))
	check("GET /api/provisioning-jobs/{job}", apiRequest(a, "GET", "/api/provisioning-jobs/"+stopped["id"].(string), owner, nil, nil))

	paid, _, _, _, public, _, stripe := signUpToPay(t, nil)
	pay := func(route, step, request string) map[string]any {
		return check("POST /api/public/invitations/{token}/payment"+route, apiRequest(paid, "POST", public+"/payment"+step, "", map[string]any{"request_id": request}, nil))
	}
	request := startSignUpPayment(t, paid, public)
	pay("/cancel", "/cancel", request)
	request = startSignUpPayment(t, paid, public)
	pay("", "", request)
	stripe.pay("active", time.Now().AddDate(0, 1, 0))
	pay("/check", "/check", request)

	discord, _, _, _, gated := discordInvitationApp(t)
	_, token = gated(true)
	path := "/api/public/invitations/" + token
	check("POST /api/public/invitations/{token}/discord-authorizations", apiRequest(discord, "POST", path+"/discord-authorizations", "", map[string]any{"invitation_revision": 1}, nil))
	cookie, _, _ := signIn(t, discord, token, "good-code")
	check("GET /api/public/invitations/{token}/discord-authorization", apiRequest(discord, "GET", path+"/discord-authorization", "", nil, cookie))

	plexApp, _ := testApp(t)
	admin, _ := bootstrapOwner(t, plexApp)
	plexApp.ProviderHTTP = newPlexAuthFixture(t, "").client
	token, _, _ = seedPlexProofInvitation(t, plexApp, admin)
	path = "/api/public/invitations/" + token + "/plex-authorizations"
	w := apiRequest(plexApp, "POST", path, "", map[string]any{"invitation_revision": 1}, nil)
	path += "/" + check("POST /api/public/invitations/{token}/plex-authorizations", w)["id"].(string)
	cookie = w.Result().Cookies()[0]
	check("POST /api/public/invitations/{token}/plex-authorizations/{authorization}/poll", apiRequest(plexApp, "POST", path+"/poll", "", map[string]any{}, cookie))
	check("POST /api/public/invitations/{token}/plex-authorizations/{authorization}/confirm", apiRequest(plexApp, "POST", path+"/confirm", "", map[string]any{"invitation_revision": 1, "expected_account_id": "2"}, cookie))

	// Settling an invite use answers with the invite use.
	for route, d := range apiInviteDetails {
		if checked[route] {
			continue
		}
		var job redemptionJob
		decoder := json.NewDecoder(strings.NewReader(d.Answer))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&job); err != nil {
			t.Fatal(route, err)
		}
		if got, want := apiShapeOf(t, []byte(d.Answer)), apiShapeOf(t, []byte(asJSON(job))); !slices.Equal(got, want) {
			t.Errorf("%s: %s", route, apiShapeDifference(got, want))
		}
	}
}

// The fields inside an invite's lists, and those that settle an invite use,
// are the ones the server reads.
func TestAPIDetailsOfInvites(t *testing.T) {
	names := func(fields []apiField) []string {
		all := map[string]bool{}
		for _, f := range fields {
			all[f.Name] = true
		}
		return slices.Sorted(maps.Keys(all))
	}
	field := func(route, name string) []apiField {
		fields := apiDetails[route].Body
		n := slices.IndexFunc(fields, func(f apiField) bool { return f.Name == name })
		if n < 0 {
			t.Fatal(route, name)
		}
		return fields[n].Fields
	}
	yes := true
	settle, redeem := "POST /api/provisioning-jobs/{job}/{action}", "POST /api/public/invitations/{token}/redeem"
	both := map[string]any{}
	for _, in := range []any{resumeInput{}, reviewInput{ReleaseUsername: true, Manual: []manualReview{{}}}} {
		if err := json.Unmarshal([]byte(asJSON(in)), &both); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name string
		got  []string
		read any
	}{
		{"grants", names(field("POST /api/invitations", "grants")), InvitationGrant{Allow4KTranscode: &yes, PurgeProtected: &yes, InviteToHome: &yes, AllowLiveTV: &yes}},
		{"server_credentials", names(field(redeem, "server_credentials")), redemptionCredentials{}},
		{"server_passwords", names(field(settle, "server_passwords")), resumePassword{}},
		{"manual_resolutions", names(field(settle, "manual_resolutions")), manualReview{}},
		{"settling", names(apiDetails[settle].Body), both},
	} {
		var read map[string]any
		if err := json.Unmarshal([]byte(asJSON(c.read)), &read); err != nil {
			t.Fatal(err)
		}
		if want := slices.Sorted(maps.Keys(read)); !slices.Equal(c.got, want) {
			t.Errorf("%s shows %v, the server reads %v", c.name, c.got, want)
		}
	}
}

// The examples about signing in, setup and one's own account have the fields
// of real answers, at every depth.
func TestAPISignInExamplesMatchRealAnswers(t *testing.T) {
	checked := map[string]bool{}
	call := func(a *App, route, token string, body any, cookie *http.Cookie, parts ...string) (map[string]any, *httptest.ResponseRecorder) {
		t.Helper()
		method, path, _ := strings.Cut(route, " ")
		w := apiRequest(a, method, strings.NewReplacer(parts...).Replace(path), token, body, cookie)
		checked[route] = true
		return checkAPIExample(t, route, w), w
	}
	attemptCookie := func(w *httptest.ResponseRecorder) *http.Cookie { return w.Result().Cookies()[0] }
	empty := map[string]any{}

	// Setup, with the documented bodies.
	a, _ := testApp(t)
	fill := func(route string) (body map[string]any) {
		t.Helper()
		if err := json.Unmarshal([]byte(apiDetails[route].Example), &body); err != nil {
			t.Fatal(route, err)
		}
		return body
	}
	data, _ := call(a, "POST /api/setup/account", "", fill("POST /api/setup/account"), nil)
	owner := data["access_token"].(string)
	call(a, "GET /api/setup/status", "", nil, nil)
	call(a, "POST /api/setup/app", owner, fill("POST /api/setup/app"), nil)
	call(a, "POST /api/setup/complete", owner, nil, nil)
	login := map[string]any{"username": "owner", "password": "a long password", "remember": true}
	_, w := call(a, "POST /api/auth/login", "", login, nil)
	call(a, "POST /api/auth/refresh", "", nil, attemptCookie(w))

	// One's own account, with a password.
	profile, _ := call(a, "GET /api/account/profile", owner, nil, nil)
	me := func(more map[string]any) map[string]any {
		t.Helper()
		body := map[string]any{"expected_user_uuid": profile["uuid"], "profile_revision": responseData(t, apiRequest(a, "GET", "/api/account/profile", owner, nil, nil))["profile_revision"]}
		maps.Copy(body, more)
		return body
	}
	call(a, "GET /api/account/username", owner, nil, nil)
	avatar, _ := call(a, "GET /api/account/avatar", owner, nil, nil)
	call(a, "PUT /api/account/avatar", owner, map[string]any{"expected_user_uuid": profile["uuid"], "avatar_revision": avatar["avatar_revision"], "avatar_character": 1, "avatar_color": "#8B83F6"}, nil)
	call(a, "GET /api/account/display", owner, nil, nil)
	for _, mode := range apiDetails["PUT /api/account/display"].Body[2].Fields[0].Values {
		display := map[string]any{"mode": mode, "time_format": "12", "time_zone": nil}
		if mode == "named" {
			display["time_zone"] = "Europe/Paris"
		}
		call(a, "PUT /api/account/display", owner, me(map[string]any{"display": display}), nil)
	}
	call(a, "GET /api/account/preferences", owner, nil, nil)
	call(a, "PUT /api/account/preferences", owner, me(map[string]any{"sync_enabled": true, "preferences": map[string]any{"stream_counter": true}}), nil)
	call(a, "PATCH /api/account/email", owner, me(map[string]any{"current_password": "a long password", "email": "a@example.com", "acknowledge_unverified_contact": true}), nil)
	call(a, "GET /api/auth/session", owner, nil, nil)
	sessions, _ := call(a, "GET /api/account/sessions", owner, nil, nil)
	for _, one := range sessions["sessions"].([]any) {
		if session := one.(map[string]any); session["current"] == false {
			call(a, "DELETE /api/account/sessions/{session}", owner, nil, nil, "{session}", session["id"].(string))
			break
		}
	}
	call(a, "POST /api/account/sessions/sign-out-others", owner, nil, nil)
	call(a, "PATCH /api/account/username", owner, me(map[string]any{"current_password": "a long password", "username": "boss", "acknowledge_revoke_sessions": true}), nil)
	login["username"] = "boss"
	data, _ = call(a, "POST /api/auth/login", "", login, nil)
	owner = data["access_token"].(string)
	password := fill("POST /api/account/password")
	password["expected_user_uuid"] = profile["uuid"]
	call(a, "POST /api/account/password", owner, password, nil)
	login["password"] = password["new_password"]
	data, _ = call(a, "POST /api/auth/login", "", login, nil)
	newTMDBFixture(t, a)
	owner = data["access_token"].(string)
	activityExec(t, a.store, "INSERT INTO settings(key,value,value_type) VALUES('DISCOVER_ENABLED','true','boolean') ON CONFLICT(key) DO UPDATE SET value='true'")
	newTestPush(a)
	call(a, "POST /api/account/notification-devices", owner, fill("POST /api/account/notification-devices"), nil)
	call(a, "GET /api/account/notification-settings", owner, nil, nil)
	call(a, "PUT /api/account/notification-settings", owner, map[string]any{"hide_details": true}, nil)
	call(a, "POST /api/account/notification-devices/test", owner, nil, nil)
	call(a, "DELETE /api/account/notification-devices/{device}", owner, nil, nil, "{device}", "1")
	call(a, "GET /api/account/authenticator", owner, nil, nil)
	setup, _ := call(a, "POST /api/account/authenticator/set-up", owner, map[string]any{"current_password": login["password"]}, nil)
	secret, err := authenticatorEncoding.DecodeString(setup["secret"].(string))
	if err != nil {
		t.Fatal(err)
	}
	phone := &testAuthenticator{secret: secret}
	code := func() map[string]any { return map[string]any{"code": phone.next(t, a.store)} }
	call(a, "POST /api/account/authenticator/turn-on", owner, code(), nil)
	call(a, "POST /api/account/authenticator/recovery-codes", owner, code(), nil)
	call(a, "POST /api/auth/code", "", code(), attemptCookie(apiRequest(a, "POST", "/api/auth/login", "", login, nil)))
	call(a, "POST /api/account/authenticator/turn-off", owner, code(), nil)
	call(a, "POST /api/account/sessions/sign-out-all", owner, nil, nil)
	call(a, "POST /api/auth/logout", "", nil, nil)

	// A media server's login, and an account that only has that.
	f := newServiceLoginFixture(t)
	activityExec(t, f.s, "UPDATE media_servers SET color='#7c3aed' WHERE id=?", f.server)
	seedExternalService(t, f.s, f.server, aliceJellyfinID)
	bob := seedExternalService(t, f.s, f.server, "b0b")
	call(f.a, "GET /api/auth/methods", "", nil, nil)
	alice := map[string]any{"server_id": f.server, "username": "alice", "password": serviceFixturePassword}
	data, _ = call(f.a, "POST /api/auth/service", "", alice, nil)
	token := data["access_token"].(string)
	call(f.a, "GET /api/account/service-links", token, nil, nil)
	call(f.a, "POST /api/account/service-links", token, map[string]any{"server_id": f.server, "username": "bob", "password": serviceFixturePassword}, nil)
	activityExec(t, f.s, "UPDATE service_accounts SET removed_at=? WHERE uuid=?", utcTimestamp(time.Now()), bob)
	call(f.a, "DELETE /api/account/service-links/{service}", token, nil, nil, "{service}", bob)
	call(f.a, "POST /api/account/initial-credentials", token, map[string]any{"username": "alice", "password": "a long password", "verification": alice}, nil)

	q := newQuickConnectFixture(t)
	data, w = call(q.a, "POST /api/auth/quick-connect", "", map[string]any{"server_id": q.server}, nil)
	q.up.approved.Store(true)
	call(q.a, "POST /api/auth/quick-connect/{attempt}/poll", "", empty, attemptCookie(w), "{attempt}", data["id"].(string))

	plex, _, member, _ := plexLoginFixture(t, "")
	linkPlexForTest(t, plex, member)
	setSignInSwitches(t, plex.store, true, true)
	data, w = call(plex, "POST /api/auth/plex", "", empty, nil)
	call(plex, "POST /api/auth/plex/{attempt}/poll", "", empty, attemptCookie(w), "{attempt}", data["id"].(string))

	discord, _, _, _, _, token := discordSignInApp(t, true, false)
	call(discord, "POST /api/auth/discord", "", empty, nil)
	data, w = call(discord, "POST /api/account/discord", token, empty, nil)
	back, err := url.Parse(data["redirect_url"].(string))
	if err != nil {
		t.Fatal(err)
	}
	w = apiRequest(discord, "GET", discordCallbackPath+"?code=good-code&state="+url.QueryEscape(back.Query().Get("state")), "", nil, attemptCookie(w))
	checkAPIExample(t, "GET /api/discord/callback", w)
	checked["GET /api/discord/callback"] = true
	call(discord, "GET /api/account/discord", token, nil, nil)
	call(discord, "DELETE /api/account/discord", token, nil, nil)

	tofaApp := newServiceLoginFixture(t)
	activityExec(t, tofaApp.s, "UPDATE provider_settings SET enabled=1 WHERE provider_id='tofa'")
	activityExec(t, tofaApp.s, "INSERT INTO media_servers(server_nickname,service_type,url,api_key) VALUES('Tofa','tofa','http://tofa.invalid','secret')")
	seedExternalService(t, tofaApp.s, tofaApp.server+1, "11234567-89ab-4cde-8fab-0123456789ab")
	answers := map[string]string{
		"api.tofa.tv/device/code":  `{"device_code":"private","user_code":"ABCD-EFGH","verification_uri":"https://app.tofa.tv/link","verification_uri_complete":"https://app.tofa.tv/link?code=ABCDEFGH","expires_in":600,"interval":5}`,
		"api.tofa.tv/device/token": `{"access_token":"cloud","refresh_token":"cloud","token_type":"Bearer","expires_in":900}`,
		"api.tofa.tv/servers":      `{"items":[{"id":"01234567-89ab-4cde-8fab-0123456789ab","name":"Server"}],"total":1,"limit":100,"offset":0}`,
		"api.tofa.tv/servers/01234567-89ab-4cde-8fab-0123456789ab/server-session": `{"access_token":"scoped","refresh_token":"scoped","token_type":"Bearer","expires_in":3600}`,
		"tofa.invalid/api/v1/auth/status":                                         `{"claimed":true,"server_id":"01234567-89ab-4cde-8fab-0123456789ab"}`,
		"tofa.invalid/api/v1/users/me":                                            `{"id":"11234567-89ab-4cde-8fab-0123456789ab","username":"reader","disabled":false}`,
	}
	tofaApp.a.ProviderHTTP = &http.Client{Transport: tofaLoginRoundTrip(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(answers[r.URL.Host+r.URL.Path])), Request: r}, nil
	})}
	data, w = call(tofaApp.a, "POST /api/auth/tofa", "", empty, nil)
	id := data["id"].(string)
	tofaApp.a.tofaLogin.mu.Lock()
	tofaApp.a.tofaLogin.items[id].pollAfter = time.Now().Add(-time.Second)
	tofaApp.a.tofaLogin.mu.Unlock()
	call(tofaApp.a, "POST /api/auth/tofa/{attempt}/poll", "", empty, attemptCookie(w), "{attempt}", id)
	call(tofaApp.a, "POST /api/auth/tofa/{attempt}/cancel", "", empty, attemptCookie(w), "{attempt}", id)

	home, _, _ := homeStreamFixture(t)
	activityExec(t, home.store, "UPDATE media_servers SET public_url='https://media.example.com',color='#7c3aed'")
	call(home.app, "GET /api/account/watching", home.token, nil, nil)
	// Most watched counts from January 1, so on that day yesterday is too early.
	watched := time.Now().Add(-24 * time.Hour)
	if newYear := time.Date(time.Now().Year(), 1, 1, 0, 0, 0, 0, time.Local); watched.Before(newYear) {
		watched = newYear
	}
	seedWatch(t, home, "earlier", "earlier", "Movie", "Another film", watched, 60)
	addHomeLibraries(t, home)
	if w := apiRequest(home.app, "PUT", "/api/settings/home-message", home.ownerToken, map[string]any{"title": "Maintenance", "text": "Off on Saturday."}, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	call(home.app, "GET /api/account/home", home.token, nil, nil)
	activityExec(t, home.store, "UPDATE media_items SET year=NULL,thumb_path=NULL")
	activityExec(t, home.store, "UPDATE media_servers SET public_url=NULL")
	call(home.app, "GET /api/account/home", home.token, nil, nil)

	activityExec(t, home.store, "UPDATE media_activity_history SET parent_title='A Show',parent_item_id='show' WHERE title='Another film'")
	call(home.app, "GET /api/account/profile-settings", home.token, nil, nil)
	call(home.app, "PUT /api/account/profile-settings", home.token, profileBody(0, nil), nil)
	seedProfileRequest(t, home)
	call(home.app, "GET /api/profiles/{user}", home.token, nil, nil, "{user}", home.user)

	phoneApp, phoneStore := testApp(t)
	approver, _ := bootstrapOwner(t, phoneApp)
	setUpAuthenticatorForTest(t, phoneApp, phoneStore, approver, ownerPassword)
	held := heldSignIn(t, phoneStore, passwordSignIn(phoneApp))
	data, _ = call(phoneApp, "POST /api/auth/code/approval", "", empty, held)
	request := data["id"].(string)
	call(phoneApp, "GET /api/account/sign-ins", approver, nil, nil)
	call(phoneApp, "POST /api/account/sign-ins/{sign_in}/open", approver, empty, nil, "{sign_in}", request)
	// The example is the answer once approved; before that it carries the number.
	data = responseData(t, apiRequest(phoneApp, "POST", "/api/auth/code/approval/check", "", empty, held))
	call(phoneApp, "POST /api/account/sign-ins/{sign_in}/approve", approver, map[string]any{"number": data["number"]}, nil, "{sign_in}", request)
	call(phoneApp, "POST /api/auth/code/approval/check", "", empty, held)
	held = heldSignIn(t, phoneStore, passwordSignIn(phoneApp))
	data, _ = call(phoneApp, "POST /api/auth/code/approval", "", empty, held)
	call(phoneApp, "POST /api/account/sign-ins/{sign_in}/stop", approver, empty, nil, "{sign_in}", data["id"].(string))
	call(phoneApp, "POST /api/auth/phone-test/{test}", "", empty, nil, "{test}", phoneApp.phoneReach.start(time.Now()))

	required, requiredStore := testApp(t)
	bootstrapOwner(t, required)
	requireAuthenticator(t, requiredStore, requiredForEveryone)
	held = heldSignIn(t, requiredStore, passwordSignIn(required))
	data, _ = call(required, "POST /api/auth/code/set-up", "", empty, held)
	call(required, "POST /api/auth/code/set-up/turn-on", "", map[string]any{"code": firstCode(t, data)}, held)

	for route := range apiSignInDetails {
		if !checked[route] {
			t.Error("not compared with a real answer:", route)
		}
	}
}
