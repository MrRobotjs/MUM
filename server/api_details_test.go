package main

import (
	"encoding/json"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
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
	for route, d := range apiDetails {
		method, path, _ := strings.Cut(route, " ")
		if !slices.Contains(a.apiRoutes, apiRoute{method, path}) {
			t.Error("details for a route that isn't served:", route)
		}
		if !d.Picture && !json.Valid([]byte(d.Answer)) {
			t.Error("the example answer isn't JSON:", route)
		}
		for _, f := range d.Path {
			if !strings.Contains(path, "{"+f.Name+"}") {
				t.Error("no such part of the path:", route, f.Name)
			}
		}
		for _, f := range d.Query {
			// Browsing's filters have their own test.
			if path != "/api/discover/browse/{kind}" && !strings.Contains(source.String(), `.Get("`+f.Name+`")`) {
				t.Error("nothing reads the filter:", route, f.Name)
			}
		}
		for _, e := range d.Errors {
			if !strings.Contains(source.String(), `, `+asJSON(e.Status)+`, "`+e.Code+`"`) {
				t.Error("nothing answers with:", route, e.Status, e.Code)
			}
		}
		if len(d.Body) == 0 {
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
		w := apiRequest(a, method, pathParameter.ReplaceAllString(path, "1"), owner, body, nil)
		if w.Code == 401 || w.Code == 404 || strings.Contains(w.Body.String(), "INVALID_BODY") {
			t.Error("the documented body isn't what the endpoint reads:", route, w.Code, w.Body.String())
		}
	}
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
		{"GET /api/discover/search", "results", true, discoverTitle{}},
		{"GET /api/discover/movie/{tmdb}", "title", false, discoverDetails{}},
		{"GET /api/discover/tv/{tmdb}", "title", false, discoverDetails{}},
		{"GET /api/discover/tv/{tmdb}/season/{season}", "season", false, discoverSeasonDetails{}},
		{"GET /api/discover/person/{person}", "person", false, discoverPerson{}},
		{"GET /api/discover/collection/{collection}", "collection", false, discoverCollection{}},
		{"GET /api/discover/music", "results", true, discoverAlbum{}},
		{"GET /api/discover/music/{album}", "album", false, discoverAlbumPage{}},
	} {
		var answer map[string]json.RawMessage
		if err := json.Unmarshal([]byte(apiDetails[c.route].Answer), &answer); err != nil {
			t.Fatal(c.route, err)
		}
		var shown, sent map[string]any
		raw := answer[c.in]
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
	fields := func(raw []byte) []string {
		var one map[string]any
		var list []map[string]any
		if json.Unmarshal(raw, &one) != nil && json.Unmarshal(raw, &list) == nil && len(list) > 0 {
			one = list[0]
		}
		return slices.Sorted(maps.Keys(one))
	}
	for _, route := range []string{"GET /api/users", "GET /api/users/{user}", "GET /api/users/{user}/activation", "GET /api/users/{user}/expiry", "GET /api/users/{user}/local-credentials",
		"GET /api/users/{user}/notes", "GET /api/users/{user}/request-limits", "GET /api/users/{user}/debug", "GET /api/badges", "POST /api/users/sync-all", "POST /api/users/{user}/sessions/sign-out"} {
		method, path, _ := strings.Cut(route, " ")
		w := apiRequest(a, method, strings.Replace(path, "{user}", member, 1), owner, nil, nil)
		var real struct {
			Data, Meta json.RawMessage
		}
		if err := json.Unmarshal(w.Body.Bytes(), &real); err != nil || w.Code != 200 {
			t.Fatal(route, w.Code, w.Body.String())
		}
		if got, want := fields([]byte(apiDetails[route].Answer)), fields(real.Data); len(want) == 0 || !slices.Equal(got, want) {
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
