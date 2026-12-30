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
	// Type is string, integer, number, boolean, object, or integers, strings
	// or objects for a list; "string or null" and "integer or null" take null too.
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
	Example           string     // a body to send; {} alone when it takes no fields
	Status            int        // of a good answer; 0 is 200, 204 has no body and 303 sends the browser on
	Answer            string     // what "data" holds
	Meta              string     // what "meta" beside it holds, if there is one
	Picture           bool       // the answer is a picture instead
	File              string     // the answer is a file of this type instead
	Sometimes         []apiField // fields of "data" that only some answers have, such as "steps.plex"
	Errors            []apiError
}

// apiDetails holds the endpoints whose details are written, by route.
var apiDetails = func() map[string]apiDetail {
	all := maps.Clone(apiRequestDetails)
	maps.Copy(all, apiDiscoverDetails)
	maps.Copy(all, apiUserDetails)
	maps.Copy(all, apiPeopleDetails)
	maps.Copy(all, apiEditDetails)
	maps.Copy(all, apiInviteDetails)
	maps.Copy(all, apiPlanDetails)
	maps.Copy(all, apiSignInDetails)
	maps.Copy(all, apiServerDetails)
	maps.Copy(all, apiLibraryDetails)
	maps.Copy(all, apiWatchingDetails)
	maps.Copy(all, apiIssueDetails)
	maps.Copy(all, apiArrDetails)
	maps.Copy(all, apiMessageDetails)
	maps.Copy(all, apiSettingDetails)
	maps.Copy(all, apiBackupDetails)
	maps.Copy(all, apiPictureDetails)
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
	case "objects":
		schema = map[string]any{"type": "array", "items": apiObject(f.Fields)}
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
func (d apiDetail) describeOperation(route string, operation map[string]any) {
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
	if d.Example != "" {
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
	if d.File != "" {
		content = map[string]any{d.File: map[string]any{}}
	} else if !d.Picture {
		content = map[string]any{"application/json": map[string]any{"schema": apiAnswerSchema(route, d), "example": json.RawMessage(`{"data": ` + d.Answer + meta + `}`)}}
	}
	switch {
	case status == 204:
		responses["204"] = map[string]any{"description": "It worked. The answer is empty."}
	case status == 303:
		responses["303"] = map[string]any{"description": "Sends the browser on to a page of MUM, whether it worked or not."}
	case d.Answer != "" || d.Picture || d.File != "":
		responses[strconv.Itoa(status)] = map[string]any{"description": "It worked.", "content": content}
	}
	if good, ok := responses[strconv.Itoa(status)].(map[string]any); ok && len(d.Sometimes) > 0 {
		lines := []string{"It worked. Only some answers have:"}
		for _, f := range d.Sometimes {
			lines = append(lines, fmt.Sprintf("`%s`: %s", f.Name, f.About))
		}
		good["description"] = strings.Join(lines, "\n\n")
	}
	meanings := map[int][]string{}
	for _, e := range d.Errors {
		meanings[e.Status] = append(meanings[e.Status], fmt.Sprintf("`%s`: %s", e.Code, e.Meaning))
	}
	for code, lines := range meanings {
		responses[strconv.Itoa(code)] = map[string]any{"description": strings.Join(lines, "\n\n")}
	}
}
