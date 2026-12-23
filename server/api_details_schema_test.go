package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

// Every field of every answer says what it is and what it means.
func TestAPIAnswerFieldsHaveMeanings(t *testing.T) {
	used := map[string]bool{}
	var check func(route, at string, s apiAnswerPart)
	check = func(route, at string, s apiAnswerPart) {
		used[s.Key] = true
		if s.Type == "" || s.Type == "array" && (s.Items == nil || s.Items.Type == "") {
			t.Errorf("%s: %s has no type", route, at)
		}
		if at != "" && strings.TrimSpace(s.About) == "" {
			t.Errorf("%s: %s has no meaning", route, at)
		}
		for s.Items != nil {
			s = *s.Items
		}
		for _, f := range s.Fields {
			check(route, strings.TrimPrefix(at+"."+f.Name, "."), f.Shape)
		}
	}
	for route, d := range apiDetails {
		if d.Answer != "" {
			check(route, "", apiAnswerShape(route, d))
		}
		if d.Meta != "" {
			check(route, "", apiMetaShape(route, d))
		}
	}
	for _, key := range slices.Sorted(maps.Keys(apiMeanings)) {
		if !used[key] {
			t.Errorf("no answer has the field %q", key)
		}
	}
}

// Examples follow their own schema.
func TestAPIExampleAnswersFitTheirSchema(t *testing.T) {
	for route, d := range apiDetails {
		if d.Answer == "" {
			if !d.Picture && d.File == "" && d.Status != 204 && d.Status != 303 {
				t.Error("add an example of the answer:", route)
			}
			continue
		}
		var example any
		decodeJSON(t, d.Answer, &example)
		for _, problem := range apiAnswerShape(route, d).problems(example, "") {
			t.Error(route, problem)
		}
	}
}

func TestAPIShapeProblems(t *testing.T) {
	shape := apiAnswerShape("GET /api/test", apiDetail{Answer: `{"link_url": "a", "requests": [{"id": 1, "seasons": [1]}]}`})
	for answer, want := range map[string]string{
		`{"link_url": "b", "requests": []}`: "[]",
		`{"link_url": 5}`:                   `[link_url is number, not "string"]`,
		`{"requests": [{"id": 1.5}]}`:       `[requests.id is number, not "integer"]`,
		`{"requests": [{"id": 1, "seasons": [1]}, {"id": 2, "seasons": ["2"]}]}`: `[requests.seasons is string, not "integer"]`,
		`{"link_url": null}`: "[link_url can be null]",
	} {
		var value any
		decodeJSON(t, answer, &value)
		if got := fmt.Sprint(shape.problems(value, "")); got != want {
			t.Errorf("%s: %s, want %s", answer, got, want)
		}
	}
}

func decodeJSON(t *testing.T, text string, into any) {
	t.Helper()
	if err := json.Unmarshal([]byte(text), into); err != nil {
		t.Fatal(err)
	}
}
