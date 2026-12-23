package main

import (
	"encoding/json"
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
		if strings.HasSuffix(name, "_test.go") || name == "api_details.go" {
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
		if !json.Valid([]byte(d.Answer)) {
			t.Error("the example answer isn't JSON:", route)
		}
		for _, f := range d.Path {
			if !strings.Contains(path, "{"+f.Name+"}") {
				t.Error("no such part of the path:", route, f.Name)
			}
		}
		for _, f := range d.Query {
			if !strings.Contains(source.String(), `query.Get("`+f.Name+`")`) {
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

// The answers shown for requests have exactly the fields the server sends.
func TestAPIExampleRequestHasEveryField(t *testing.T) {
	var answer struct {
		Requests []map[string]any `json:"requests"`
	}
	if err := json.Unmarshal([]byte(apiDetails["GET /api/admin-requests"].Answer), &answer); err != nil {
		t.Fatal(err)
	}
	var sent map[string]any
	if err := json.Unmarshal([]byte(asJSON(reviewRequestView{})), &sent); err != nil {
		t.Fatal(err)
	}
	for name := range sent {
		if _, shown := answer.Requests[0][name]; !shown {
			t.Error("the example leaves out", name)
		}
	}
	for name := range answer.Requests[0] {
		if _, real := sent[name]; !real {
			t.Error("the example makes up", name)
		}
	}
}
