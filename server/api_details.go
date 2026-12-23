package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// The details of the API documentation: what an endpoint takes, an example of
// its answer and what can go wrong. Tests check the names against the code.

type apiField struct {
	// Type is string, integer, number, boolean, object, or integers or strings
	// for a list; "string or null" and "integer or null" take null too.
	Name, Type string
	Required   bool
	About      string
	Values     []string // the only values it takes, when there is a fixed list
	Fields     []apiField
}

type apiError struct {
	Status        int
	Code, Meaning string
}

type apiDetail struct {
	Path, Query, Body []apiField
	Example           string // a body to send
	Status            int    // of a good answer; 0 is 200
	Answer            string // what "data" holds
	Meta              string // what "meta" beside it holds, if there is one
	Picture           bool   // the answer is a picture instead
	Errors            []apiError
}

// apiDetails holds the endpoints whose details are written, by route.
var apiDetails = func() map[string]apiDetail {
	all := maps.Clone(apiRequestDetails)
	maps.Copy(all, apiDiscoverDetails)
	maps.Copy(all, apiUserDetails)
	return all
}()

// apiAbout is a shared field with words for where it is used.
func apiAbout(f apiField, about string) apiField {
	f.About = about
	return f
}

func apiSchema(f apiField) map[string]any {
	schema := map[string]any{"type": f.Type}
	switch f.Type {
	case "string or null", "integer or null":
		kind, _, _ := strings.Cut(f.Type, " ")
		schema["type"] = []string{kind, "null"}
	case "strings":
		schema = map[string]any{"type": "array", "items": map[string]string{"type": "string"}}
	case "integers":
		schema = map[string]any{"type": "array", "items": map[string]string{"type": "integer"}}
	case "object":
		schema = apiObject(f.Fields)
	}
	if f.About != "" {
		schema["description"] = f.About
	}
	if len(f.Values) > 0 {
		schema["enum"] = f.Values
	}
	return schema
}

func apiObject(fields []apiField) map[string]any {
	properties, required := orderedObject{}, []string{}
	for _, f := range fields {
		properties = append(properties, orderedField{f.Name, apiSchema(f)})
		if f.Required {
			required = append(required, f.Name)
		}
	}
	return map[string]any{"type": "object", "properties": properties, "required": required, "additionalProperties": false}
}

func apiParameter(f apiField, in string) map[string]any {
	about := f.About
	f.About = "" // said once, beside the name
	return map[string]any{"name": f.Name, "in": in, "required": f.Required, "description": about, "schema": apiSchema(f)}
}

// describeOperation adds an endpoint's details to its operation, which
// already has its path parameters.
func (d apiDetail) describeOperation(operation map[string]any) {
	parameters, _ := operation["parameters"].([]map[string]any)
	for i, p := range parameters {
		if n := slices.IndexFunc(d.Path, func(f apiField) bool { return f.Name == p["name"] }); n >= 0 {
			parameters[i] = apiParameter(d.Path[n], "path")
		}
	}
	for _, f := range d.Query {
		parameters = append(parameters, apiParameter(f, "query"))
	}
	if len(parameters) > 0 {
		operation["parameters"] = parameters
	}
	if len(d.Body) > 0 {
		operation["requestBody"] = map[string]any{"required": true, "content": map[string]any{"application/json": map[string]any{
			"schema": apiObject(d.Body), "example": json.RawMessage(d.Example),
		}}}
	}
	status := d.Status
	if status == 0 {
		status = 200
	}
	responses := operation["responses"].(map[string]any)
	meta := ""
	if d.Meta != "" {
		meta = `, "meta": ` + d.Meta
	}
	content := map[string]any{"image/*": map[string]any{}}
	if !d.Picture {
		content = map[string]any{"application/json": map[string]any{"example": json.RawMessage(`{"data": ` + d.Answer + meta + `}`)}}
	}
	responses[strconv.Itoa(status)] = map[string]any{"description": "It worked.", "content": content}
	meanings := map[int][]string{}
	for _, e := range d.Errors {
		meanings[e.Status] = append(meanings[e.Status], fmt.Sprintf("`%s`: %s", e.Code, e.Meaning))
	}
	for code, lines := range meanings {
		responses[strconv.Itoa(code)] = map[string]any{"description": strings.Join(lines, "\n\n")}
	}
}
