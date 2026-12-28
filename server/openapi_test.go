package main

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var pathParameter = regexp.MustCompile(`\{[^}]+\}`)

// Every registered API route is called without a bearer token. A route the
// document marks as secured must answer 401; a route it marks as public must
// not, so the document's authentication claims match real behaviour.
func TestOpenAPIDocumentMatchesServedRoutesAndAuthentication(t *testing.T) {
	a, _ := testApp(t)
	if len(a.apiRoutes) < 100 {
		t.Fatal("routes were not recorded", len(a.apiRoutes))
	}
	for name := range cookieAPIRoutes {
		if _, both := publicAPIRoutes[name]; both {
			t.Fatal("route is both public and cookie-authenticated", name)
		}
	}
	for name := range publicAPIRoutes {
		method, path, _ := strings.Cut(name, " ")
		found := false
		for _, r := range a.apiRoutes {
			found = found || r.Method == method && r.Path == path
		}
		if !found {
			t.Fatal("public list names an unregistered route", name)
		}
	}
	mismatches := []string{}
	for _, r := range a.apiRoutes {
		// Use a real action value so the dispatcher reaches its authentication check.
		path := pathParameter.ReplaceAllStringFunc(r.Path, func(p string) string {
			if p == "{action}" {
				return "cancel"
			}
			return "1"
		})
		w := apiRequest(a, r.Method, path, "", nil, nil)
		_, public := publicAPIRoutes[r.Method+" "+r.Path]
		if unauthenticated := w.Code == 401; unauthenticated == public {
			mismatches = append(mismatches, r.Method+" "+r.Path+" -> "+w.Result().Status)
		}
	}
	if len(mismatches) > 0 {
		t.Fatalf("authentication claims differ from behaviour:\n%s", strings.Join(mismatches, "\n"))
	}

	w := apiRequest(a, "GET", "/api/openapi/openapi.json", "", nil, nil)
	if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
		t.Fatal(w.Code, w.Header())
	}
	var doc struct {
		OpenAPI string                               `json:"openapi"`
		Paths   map[string]map[string]map[string]any `json:"paths"`
		Comps   struct {
			Schemes map[string]map[string]string `json:"securitySchemes"`
		} `json:"components"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.OpenAPI != "3.1.0" || doc.Comps.Schemes["BearerAuth"]["scheme"] != "bearer" {
		t.Fatal(doc.OpenAPI, doc.Comps)
	}
	operations, ids := 0, map[string]bool{}
	for path, methods := range doc.Paths {
		for method, op := range methods {
			operations++
			id := op["operationId"].(string)
			if ids[id] {
				t.Fatal("duplicate operationId", id)
			}
			ids[id] = true
			all, _ := op["parameters"].([]any)
			params := slices.DeleteFunc(all, func(p any) bool { return p.(map[string]any)["in"] != "path" })
			if len(params) != len(pathParameter.FindAllString(path, -1)) {
				t.Fatal("path parameters", method, path, params)
			}
			key := strings.ToUpper(method) + " " + path
			_, public := publicAPIRoutes[key]
			_, cookie := cookieAPIRoutes[key]
			security, hasOverride := op["security"].([]any)
			switch {
			case public && !(hasOverride && len(security) == 0),
				cookie && !(hasOverride && len(security) == 1 && strings.Contains(asJSON(security), "RefreshCookie")),
				!public && !cookie && hasOverride:
				t.Fatal("security marking", key, security)
			}
		}
	}
	if operations != len(a.apiRoutes) {
		t.Fatal("document operations", operations, "registered", len(a.apiRoutes))
	}
	for _, secret := range []string{"password_hash", "fixture-secret"} {
		if strings.Contains(w.Body.String(), secret) {
			t.Fatal("document exposes", secret)
		}
	}
}

// Every endpoint is described once, in words that can stand on their own, and
// the list names nothing MUM doesn't serve.
func TestEveryEndpointIsDescribed(t *testing.T) {
	a, _ := testApp(t)
	served := map[string]bool{}
	for _, r := range a.apiRoutes {
		served[r.Method+" "+r.Path] = true
	}
	described, titles, groups := map[string]bool{}, map[string]string{}, map[string]bool{}
	for _, group := range apiGroups {
		if group.Section == "" || groups[group.Name] || !strings.HasSuffix(group.About, ".") {
			t.Error("a group needs a section, its own name and an introduction:", group.Name)
		}
		groups[group.Name] = true
		for _, e := range group.Endpoints {
			_, public := publicAPIRoutes[e.Route]
			_, cookie := cookieAPIRoutes[e.Route]
			switch {
			case !served[e.Route]:
				t.Error("described but not served:", e.Route)
			case described[e.Route]:
				t.Error("described twice:", e.Route)
			case e.Title == "" || len(e.Title) > 60 || strings.Contains(e.Title, "/api/") || titles[e.Title] != "":
				t.Errorf("%s needs a short title of its own, not %q (%s)", e.Route, e.Title, titles[e.Title])
			case !strings.HasSuffix(e.About, "."):
				t.Error("needs a description:", e.Route)
			case public != (e.Access == forAnyone) || cookie != (e.Access == forBrowser):
				t.Error("who may use it differs from publicAPIRoutes or cookieAPIRoutes:", e.Route)
			}
			described[e.Route], titles[e.Title] = true, e.Route
		}
	}
	for route := range served {
		if !described[route] {
			t.Error("add a title, a description and who may use it to api_docs.go:", route)
		}
	}
}

// The document lists endpoints in the order of apiGroups, each with its group,
// title and audience.
func TestOpenAPIDocumentFollowsTheGroups(t *testing.T) {
	a, _ := testApp(t)
	body := apiRequest(a, "GET", "/api/openapi/openapi.json", "", nil, nil).Body.String()
	var doc struct {
		Tags     []struct{ Name, Description string }
		Sections []struct {
			Name string
			Tags []string
		} `json:"x-tagGroups"`
		Paths map[string]map[string]struct {
			Summary, Description string
			Tags                 []string
		}
	}
	if err := json.Unmarshal([]byte(body), &doc); err != nil {
		t.Fatal(err)
	}
	grouped := []string{}
	for _, section := range doc.Sections {
		grouped = append(grouped, section.Tags...)
	}
	if len(doc.Tags) != len(apiGroups) || len(grouped) != len(apiGroups) {
		t.Fatal("groups", len(doc.Tags), len(grouped))
	}
	for i, group := range apiGroups {
		if doc.Tags[i].Name != group.Name || grouped[i] != group.Name || doc.Tags[i].Description != group.About {
			t.Fatal("group order", i, group.Name, doc.Tags[i], grouped[i])
		}
	}
	if first, second := strings.Index(body, `"/api/auth/methods":`), strings.Index(body, `"/api/account/profile":`); first < 0 || second < first {
		t.Fatal("endpoint order", first, second)
	}
	for path, want := range map[string]string{
		"/api/admin-requests/{request}/approve": "People with the Review Requests permission.",
		"/api/setup/complete":                   "The owner.",
		"/api/arr-apps":                         "People with the Edit Arr Apps permission.",
		"/api/events":                           "Administrators.",
		"/api/chat":                             "Anyone signed in.",
		"/api/auth/login":                       "Anyone, without an access token. Password sign-in.",
		"/api/auth/refresh":                     "A signed-in browser.",
	} {
		if op := doc.Paths[path]["post"]; op.Summary == "" || len(op.Tags) != 1 || !strings.Contains(op.Description, "**Who may use it:** "+want) {
			t.Fatal(path, op)
		}
	}
}

func asJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
