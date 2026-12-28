package main

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The guides only name endpoints that exist, and send what they take.
func TestAPIGuidesNameRealEndpoints(t *testing.T) {
	routes := map[string]bool{}
	for _, group := range apiGroups {
		for _, e := range group.Endpoints {
			routes[e.Route] = true
		}
	}
	named := regexp.MustCompile("`((?:GET|POST|PUT|PATCH|DELETE) /api/[^`]*)`").FindAllStringSubmatch(apiIntroduction, -1)
	if len(named) < 20 {
		t.Fatal("endpoints weren't found in the text", len(named))
	}
	for _, m := range named {
		if !routes[m[1]] {
			t.Error("there is no endpoint", m[1])
		}
	}
	calls := regexp.MustCompile(`curl (?:-X (\w+) )?'?http://localhost:5699(/api/[^ ?']*)[^\n]*(?:\n  [^\n]*)*`).FindAllStringSubmatch(apiIntroduction, -1)
	if len(calls) != 5 {
		t.Fatal("calls weren't found in the text", len(calls))
	}
	number := regexp.MustCompile(`/\d+/`)
	for _, call := range calls {
		method := call[1]
		if method == "" {
			method = "GET"
		}
		i := slices.IndexFunc(named, func(m []string) bool {
			return m[1] == method+" "+call[2] || regexp.MustCompile(`/\{\w+\}/`).ReplaceAllString(m[1], "/1/") == method+" "+number.ReplaceAllString(call[2], "/1/")
		})
		if i < 0 {
			t.Error("a call goes nowhere:", method, call[2])
			continue
		}
		_, body, sends := strings.Cut(call[0], "-d '")
		if !sends {
			continue
		}
		body, _, _ = strings.Cut(body, "'")
		values := map[string]any{}
		if err := json.Unmarshal([]byte(body), &values); err != nil {
			t.Error(named[i][1], err)
		} else if problem := apiTypeProblem(apiDetails[named[i][1]].Body, values); problem != "" {
			t.Error(named[i][1], problem)
		}
	}
}

// The errors any endpoint can give are ones the code sends.
func TestAPISharedErrorsExist(t *testing.T) {
	source := serverSource(t)
	rows := regexp.MustCompile("- \\*\\*(\\d{3})\\*\\* `([A-Z_]+)`:").FindAllStringSubmatch(apiIntroduction, -1)
	if len(rows) < 8 {
		t.Fatal("errors weren't found in the text", len(rows))
	}
	for _, row := range rows {
		if !strings.Contains(source, `fail(w, `+row[1]+`, "`+row[2]+`"`) {
			t.Error("no endpoint answers", row[1], row[2])
		}
	}
}

func serverSource(t *testing.T) string {
	t.Helper()
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, file := range files {
		if name := file.Name(); strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") && !strings.HasPrefix(name, "api_") {
			text, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			b.Write(text)
		}
	}
	return b.String()
}

// The live updates list every event MUM sends and who may have its channel.
func TestAPILiveEventsMatchTheCode(t *testing.T) {
	sent := map[string]bool{}
	for _, m := range regexp.MustCompile(`hub\.publish\([^,]+, "(\w+)"|"type": +"([A-Z]\w+)", "payload"`).FindAllStringSubmatch(serverSource(t), -1) {
		sent[m[1]+m[2]] = true
	}
	if len(sent) < 9 {
		t.Fatal("events weren't found in the code", sent)
	}
	a, _ := testApp(t)
	administrator := Principal{UUID: "person", Admin: true}
	for _, p := range permissionCatalogue {
		administrator.held = append(administrator.held, p.Name)
	}
	listed := map[string]bool{}
	for _, e := range apiLiveEvents {
		if !sent[e.Type] {
			t.Error("MUM never sends", e.Type)
		}
		listed[e.Type] = true
		channel := strings.ReplaceAll(e.Channel, "YOUR-UUID", "person")
		if !a.hub.canSubscribe(t.Context(), administrator, channel) {
			t.Error("administrators can't have", e.Channel)
		}
		if e.Audience != forMembers && e.Audience != forAdministrators && !a.hub.canSubscribe(t.Context(), Principal{UUID: "person", held: []string{e.Audience}}, channel) {
			t.Errorf("%s is refused with its permission", e.Channel)
		}
		if member := a.hub.canSubscribe(t.Context(), Principal{UUID: "person"}, channel); member != (e.Audience == forMembers) {
			t.Error("the wrong people are named for", e.Channel)
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(e.Payload), &payload); err != nil {
			t.Error(e.Type, err)
		}
	}
	for name := range sent {
		if !listed[name] {
			t.Error("the live updates don't mention", name)
		}
	}
}
