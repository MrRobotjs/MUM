package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
)

// Every answer a test gets through apiRequest is compared with the endpoint's
// example. TestMain fails the run for fields the example doesn't show.
var undocumentedAnswers = struct {
	sync.Mutex
	found map[string]bool
}{found: map[string]bool{}}

// apiSometimes reports whether the details say only some answers have a field.
func apiSometimes(route, field string) bool {
	return slices.ContainsFunc(apiDetails[route].Sometimes, func(f apiField) bool { return field == f.Name || strings.HasPrefix(field, f.Name+".") })
}

// apiUnknownFields lists the fields of an answer that its example doesn't
// show. A field shown as null or empty says nothing about what is inside.
func apiUnknownFields(example, answer any, at string) []string {
	var unknown []string
	switch sent := answer.(type) {
	case map[string]any:
		shown, ok := example.(map[string]any)
		if !ok || len(shown) == 0 {
			return nil
		}
		for _, name := range slices.Sorted(maps.Keys(sent)) {
			field := strings.TrimPrefix(at+"."+name, ".")
			if value, known := shown[name]; !known {
				unknown = append(unknown, field)
			} else if !slices.Contains(apiNamedValues, name) {
				unknown = append(unknown, apiUnknownFields(value, sent[name], field)...)
			}
		}
	case []any:
		shown, _ := example.([]any)
		for _, item := range sent {
			// An item fits when any of the examples has all of its fields.
			var fewest []string
			for i, one := range shown {
				if left := apiUnknownFields(one, item, at); i == 0 || len(left) < len(fewest) {
					fewest = left
				}
			}
			unknown = append(unknown, fewest...)
		}
	}
	return unknown
}

// apiDetailRoutes finds the endpoint a request is for.
var apiDetailRoutes = sync.OnceValue(func() *http.ServeMux {
	mux := http.NewServeMux()
	for _, group := range apiGroups {
		for _, e := range group.Endpoints {
			mux.Handle(e.Route, http.NotFoundHandler())
		}
	}
	return mux
})

func noteUndocumentedAnswer(r *http.Request, w *httptest.ResponseRecorder) {
	_, route := apiDetailRoutes().Handler(r)
	d, known := apiDetails[route]
	if !known || w.Code >= 300 || d.Answer == "" {
		return
	}
	var sent, shown struct{ Data any }
	if json.Unmarshal(w.Body.Bytes(), &sent) != nil || json.Unmarshal([]byte(`{"data": `+d.Answer+`}`), &shown) != nil {
		return
	}
	undocumentedAnswers.Lock()
	defer undocumentedAnswers.Unlock()
	for _, field := range apiUnknownFields(shown.Data, sent.Data, "") {
		if !apiSometimes(route, field) {
			undocumentedAnswers.found[route+" "+field] = true
		}
	}
	for _, problem := range apiAnswerShapes()[route].problems(sent.Data, "") {
		undocumentedAnswers.found[route+" "+problem] = true
	}
}

var apiAnswerShapes = sync.OnceValue(func() map[string]apiAnswerPart {
	shapes := map[string]apiAnswerPart{}
	for route, d := range apiDetails {
		if d.Answer != "" {
			shapes[route] = apiAnswerShape(route, d)
		}
	}
	return shapes
})

// problems says where a real value differs from what the documentation says
// about its type, its possible values and whether it can be null.
func (s apiAnswerPart) problems(value any, at string) []string {
	name := strings.TrimPrefix(at, ".")
	kind := ""
	switch v := value.(type) {
	case nil:
		if s.Null || s.Type == "null" {
			return nil
		}
		return []string{name + " can be null"}
	case bool:
		kind = "boolean"
	case string:
		kind = "string"
		if len(s.Values) > 0 && !slices.Contains(s.Values, v) {
			return []string{fmt.Sprintf("%s can be %q", name, v)}
		}
	case float64:
		kind = "number"
		if s.Type == "integer" && v == math.Trunc(v) {
			kind = "integer"
		}
	case []any:
		kind = "array"
	case map[string]any:
		kind = "object"
	}
	if s.Type != kind {
		return []string{fmt.Sprintf("%s is %s, not %q", name, kind, s.Type)}
	}
	found := []string{}
	if list, ok := value.([]any); ok && s.Items != nil {
		for _, item := range list {
			found = append(found, s.Items.problems(item, at)...)
		}
	}
	if object, ok := value.(map[string]any); ok {
		for _, f := range s.Fields {
			if inside, sent := object[f.Name]; sent {
				found = append(found, f.Shape.problems(inside, at+"."+f.Name)...)
			}
		}
	}
	return found
}

// reportUndocumentedAnswers prints what was found and says whether that is
// nothing.
func reportUndocumentedAnswers() bool {
	undocumentedAnswers.Lock()
	defer undocumentedAnswers.Unlock()
	for _, field := range slices.Sorted(maps.Keys(undocumentedAnswers.found)) {
		fmt.Fprintln(os.Stderr, "--- FAIL: the API details don't show what was sent:", field)
	}
	return len(undocumentedAnswers.found) == 0
}
