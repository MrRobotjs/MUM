package main

import (
	"encoding/json"
	"io"
	"slices"
	"strings"
)

// The schema of an answer comes from its example, which says which fields
// there are, and from apiMeanings, which says what they mean.

// apiMeaning says what a field of an answer means.
type apiMeaning struct {
	About  string
	Values []string // the only values it has, when there is a fixed list
	// Type is needed when an example only shows null or an empty list, and
	// for whole numbers that can have decimals: string, integer, number,
	// boolean, object, null, or strings, integers or objects for a list.
	Type string
	Null bool // it can be null
}

// apiAnswerPart is one value of an answer.
type apiAnswerPart struct {
	apiMeaning
	Key    string // where the meaning was found
	Fields []apiShapeField
	Named  *apiAnswerPart // the value of each name, for fields without fixed names
	Items  *apiAnswerPart // of a list
}

type apiShapeField struct {
	Name  string
	Shape apiAnswerPart
}

// apiPlace is where in an answer a field is. Parent is the field around it,
// or "" for the outermost ones.
type apiPlace struct{ Route, Parent, Name string }

// find looks for the most exact entry: one for the endpoint, for the field
// around it, or for the name alone.
func (p apiPlace) find(known func(key string) bool) string {
	_, path, _ := strings.Cut(p.Route, " ")
	path = strings.TrimPrefix(path, "/api") + " "
	keys := []string{path + p.Name, p.Name}
	if p.Parent != "" {
		inside := p.Parent + "." + p.Name
		keys = []string{path + inside, inside, p.Name}
	}
	for _, key := range keys {
		if known(key) {
			return key
		}
	}
	return ""
}

// apiNamedValues hold a value for each server, kind of media or device, so
// their names aren't fixed.
var apiNamedValues = []string{"values", "counts", "plays", "seconds", "media"}

// apiInside shows what is inside fields that examples leave null or empty.
var apiInside = map[string]string{
	"request":                            apiExampleOwnRequest,
	"request_4k":                         apiExampleOwnRequest,
	"season_states":                      `[{"season_number": 1, "status": "pending", "download_stage": null}]`,
	"requests.download":                  `{"percent": 40, "state": "downloading", "eta": "2026-12-23T19:10:00Z", "downloads": 1}`,
	"title.collection":                   `{"id": 2344, "name": "The Matrix Collection", "backdrop_url": null}`,
	"title.cast":                         `[{"id": 6384, "name": "Keanu Reeves", "character": "Neo", "profile_url": null}]`,
	"title.seasons":                      `[{"season_number": 1, "name": "Season 1", "episode_count": 7, "air_date": "2008-01-20", "available": true, "available_4k": false}]`,
	"title.crew":                         `[{"id": 9340, "name": "Lana Wachowski", "job": "Director", "department": "Directing", "profile_url": null}]`,
	"person.crew":                        `[{` + apiExampleTitle + `, "role": "Producer"}]`,
	"recommendations":                    `[{` + apiExampleTitle + `}]`,
	"availability":                       `[{"server": "Home", "service_type": "plex", "color": "", "library": "Movies", "is_4k": false, "link": null}]`,
	"/shareable-servers member_capacity": `{"members": 42, "limit": 100, "home_members": 3, "home_limit": 15, "state": "open", "home_state": "open"}`,
	"availability.link":                  `{"server_id": 1, "library_id": 2, "media_id": 310}`,
	"keywords":                           `[{"id": 83, "name": "saving the world"}]`,
	"streaming":                          `[{"name": "Netflix", "logo_url": null}]`,
	"items.badges":                       `[{"badge": "downloads", "name": "Downloads", "description": "Allowed to download from this server.", "icon": null, "color": null, "badge_style": "default", "server_nickname": "Home", "service_type": "plex"}]`,
	"linked_local_user":                  `{"uuid": "` + apiExamplePerson + `", "username": "alex", "display_name": "Alex"}`,
	"/requests/advanced apps.tags":       `[{"id": 2, "label": "mum"}]`,
	"/invitations/{invitation} plans":    `[{"id": 3, "name": "VIP"}]`,
	"skipped_servers":                    `[{"server_id": 2, "reason": "full"}]`,
	"albums":                             `{"used": 0, "limit": 5, "days": 7}`,
	"plex_progress":                      `{"phase": "awaiting_acceptance", "requires_review": false, "operation_in_progress": false, "completion_available": false}`,
	"steps.plex":                         `{"state": "awaiting_acceptance", "revision": 1, "access_verified": false, "operation_in_progress": false, "reconciliation_required": false, "cleanup_scope": "none"}`,
	"steps.tofa":                         `{"state": "waiting", "remote_invite_id": "7c1e5a", "requires_review": false}`,
	"matches":                            `[{"uuid": "` + apiExampleService + `", "username": "alex", "email": null, "external_id": "42"}]`,
	"tasks.progress":                     `{"library": "Movies", "phase": "items", "done": 40, "total": 812}`,
}

const apiExampleOwnRequest = `{"status": "pending", "download_stage": null, "seasons": [1], "season_states": [{"season_number": 1, "status": "pending", "download_stage": null}], "mine": true, "following": false}`

// apiValue reads JSON with the fields of objects in their order.
func apiValue(d *json.Decoder) (any, error) {
	token, err := d.Token()
	if err != nil {
		return nil, err
	}
	switch token {
	case json.Delim('{'):
		object := orderedObject{}
		for d.More() {
			name, err := d.Token()
			if err != nil {
				return nil, err
			}
			value, err := apiValue(d)
			if err != nil {
				return nil, err
			}
			object = append(object, orderedField{name.(string), value})
		}
		_, err := d.Token()
		return object, err
	case json.Delim('['):
		list := []any{}
		for d.More() {
			value, err := apiValue(d)
			if err != nil {
				return nil, err
			}
			list = append(list, value)
		}
		_, err := d.Token()
		return list, err
	}
	return token, nil
}

func apiExampleValue(example string) any {
	d := json.NewDecoder(strings.NewReader(example))
	d.UseNumber()
	value, err := apiValue(d)
	if err != nil && err != io.EOF {
		return nil // tests check that every example is valid JSON
	}
	return value
}

// apiAnswerShape describes what "data" holds, with the fields only some
// answers have.
func apiAnswerShape(route string, d apiDetail) apiAnswerPart {
	shape := apiShapeAt(apiPlace{Route: route}, apiMeaning{}, "", apiExampleValue(d.Answer))
	for _, f := range d.Sometimes {
		shape.add(route, "", strings.Split(f.Name, "."), f.About)
	}
	return shape
}

func apiMetaShape(route string, d apiDetail) apiAnswerPart {
	return apiShapeAt(apiPlace{Route: route, Name: "META"}, apiMeaning{}, "", apiExampleValue(d.Meta))
}

func (s *apiAnswerPart) add(route, parent string, path []string, about string) {
	for s.Items != nil {
		s = s.Items
	}
	i := slices.IndexFunc(s.Fields, func(f apiShapeField) bool { return f.Name == path[0] })
	if len(path) > 1 {
		if i >= 0 {
			s.Fields[i].Shape.add(route, path[0], path[1:], about)
		}
		return
	}
	if i >= 0 {
		return
	}
	field := apiFieldShape(apiPlace{route, parent, path[0]}, nil)
	field.About = about + " Only some answers have it."
	s.Fields = append(s.Fields, apiShapeField{path[0], field})
}

// apiFieldShape describes a field by its example value.
func apiFieldShape(at apiPlace, value any) apiAnswerPart {
	key := at.find(func(key string) bool { _, ok := apiMeanings[key]; return ok })
	list, isList := value.([]any)
	if value == nil || isList && len(list) == 0 {
		if hidden := at.find(func(key string) bool { return apiInside[key] != "" }); hidden != "" {
			value = apiExampleValue(apiInside[hidden])
		}
	}
	return apiShapeAt(at, apiMeanings[key], key, value)
}

func apiShapeAt(at apiPlace, meaning apiMeaning, key string, value any) apiAnswerPart {
	shape := apiAnswerPart{apiMeaning: meaning, Key: key}
	switch v := value.(type) {
	case nil:
		if item, list := strings.CutSuffix(shape.Type, "s"); list {
			shape.Type, shape.Items = "array", &apiAnswerPart{Type: item}
		}
	case string:
		shape.Type = "string"
	case bool:
		shape.Type = "boolean"
	case json.Number:
		if shape.Type != "number" {
			shape.Type = "integer"
			if strings.Contains(v.String(), ".") {
				shape.Type = "number"
			}
		}
	case []any:
		if len(v) == 0 {
			return apiShapeAt(at, meaning, key, nil)
		}
		shape.Type, shape.Items = "array", &apiAnswerPart{}
		for _, item := range v {
			shape.Items.merge(apiShapeAt(at, apiMeaning{}, "", item))
		}
	case orderedObject:
		shape.Type = "object"
		if slices.Contains(apiNamedValues, at.Name) && !slices.ContainsFunc(v, func(f orderedField) bool { _, number := f.Value.(json.Number); return !number }) {
			shape.Named = &apiAnswerPart{Type: "integer"}
			return shape
		}
		for _, f := range v {
			shape.Fields = append(shape.Fields, apiShapeField{f.Name, apiFieldShape(apiPlace{at.Route, at.Name, f.Name}, f.Value)})
		}
	}
	return shape
}

// merge adds what another item of the same list shows.
func (s *apiAnswerPart) merge(other apiAnswerPart) {
	if s.Type == "" {
		*s = other
		return
	}
	for _, f := range other.Fields {
		i := slices.IndexFunc(s.Fields, func(known apiShapeField) bool { return known.Name == f.Name })
		if i < 0 {
			s.Fields = append(s.Fields, f)
			continue
		}
		known := &s.Fields[i].Shape
		switch {
		case known.Type == "" || len(known.Fields) == 0 && known.Items == nil:
			if f.Shape.Type != "" {
				*known = f.Shape
			}
		case known.Items != nil && f.Shape.Items != nil:
			known.Items.merge(*f.Shape.Items)
		default:
			known.merge(f.Shape)
		}
	}
}

// schema writes the shape as JSON Schema.
func (s apiAnswerPart) schema() orderedObject {
	schema := orderedObject{}
	if s.Type != "" {
		schema = append(schema, orderedField{"type", s.Type})
		if s.Null && s.Type != "null" {
			schema[0].Value = []string{s.Type, "null"}
		}
	}
	if s.About != "" {
		schema = append(schema, orderedField{"description", s.About})
	}
	if len(s.Values) > 0 {
		values := []any{}
		for _, value := range s.Values {
			values = append(values, value)
		}
		if s.Null {
			values = append(values, nil)
		}
		schema = append(schema, orderedField{"enum", values})
	}
	if s.Items != nil {
		schema = append(schema, orderedField{"items", s.Items.schema()})
	}
	if s.Named != nil {
		schema = append(schema, orderedField{"additionalProperties", s.Named.schema()})
	}
	if len(s.Fields) > 0 {
		properties := orderedObject{}
		for _, f := range s.Fields {
			properties = append(properties, orderedField{f.Name, f.Shape.schema()})
		}
		schema = append(schema, orderedField{"properties", properties})
	}
	return schema
}

// apiAnswerSchema describes a whole answer.
func apiAnswerSchema(route string, d apiDetail) orderedObject {
	properties := orderedObject{{"data", apiAnswerShape(route, d).schema()}}
	if d.Meta != "" {
		properties = append(properties, orderedField{"meta", apiMetaShape(route, d).schema()})
	}
	return orderedObject{{"type", "object"}, {"properties", properties}}
}
