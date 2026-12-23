package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
)

// The OpenAPI document is generated from the routes registered in NewApp, so it
// always lists exactly the API this binary serves. It describes paths, methods,
// path parameters, authentication and, from api_docs.go, what each endpoint is
// for and who may use it. api_details.go adds fields, examples and errors where
// they are written. Every route uses the same envelope: {"data": …} on success and
// {"error": {"code", "message"}} on failure.

type apiRoute struct {
	Method, Path string
}

// publicAPIRoutes are served without a bearer access token. They authenticate
// in other ways (invitation tokens, the refresh cookie, signed image links,
// password sign-in, first-run setup) or expose no account data. A test checks
// this list against every registered route.
var publicAPIRoutes = map[string]string{
	"GET /api/activity/history-images/{item}":                     "Signed, short-lived link; administrator session and the retained play's stored poster are rechecked on every fetch",
	"GET /api/activity/imported-history-images/{item}":            "Signed, short-lived link; administrator session and the imported play's stored poster are rechecked on every fetch",
	"GET /api/user-avatars/{item}":                                "Signed, short-lived link; administrator session and current user avatar source are rechecked on every fetch",
	"GET /api/service-avatars/{item}":                             "Signed, short-lived link; the session and its right to see the linked account (administrator, the account, its owner, or the matching Plex sign-in link) are rechecked on every fetch",
	"GET /api/discord-avatars/{item}":                             "Signed, short-lived link; the session (the account itself or an administrator) and the stored Discord picture are rechecked on every fetch",
	"GET /api/activity/avatars/{item}":                            "Signed, short-lived link; administrator session and current avatar source are rechecked on every fetch",
	"GET /api/activity/images/{item}":                             "Signed, short-lived link; administrator session and current activity are rechecked on every fetch",
	"GET /api/openapi/openapi.json":                               "This document",
	"GET /api/health":                                             "Health check",
	"GET /api/setup/status":                                       "First-run setup state",
	"POST /api/setup/account":                                     "Creates the owner during first-run setup only",
	"POST /api/auth/login":                                        "Password sign-in",
	"POST /api/auth/plex":                                         "Starts Sign in with Plex, bound to this browser by an HttpOnly cookie",
	"POST /api/auth/plex/{attempt}/poll":                          "Finishes Sign in with Plex from the browser that started it; signs in only the MUM account linked to the verified Plex account",
	"GET /api/auth/methods":                                       "Whether media server sign-in is on and which servers the login page may offer (names and types only)",
	"POST /api/auth/service":                                      "Media server sign-in: the chosen server checks its own username and password",
	"POST /api/auth/discord":                                      "Sign in with Discord: returns Discord's authorize address; the callback signs in the account that linked that Discord account",
	"POST /api/auth/quick-connect":                                "Starts Jellyfin Quick Connect sign-in on a chosen server, bound to this browser by an HttpOnly cookie",
	"POST /api/auth/quick-connect/{attempt}/poll":                 "Checks Quick Connect from the browser that started it; once approved, signs in the approving Jellyfin user",
	"POST /api/auth/tofa":                                         "Starts browser-bound Tofa account authorization",
	"POST /api/auth/tofa/{attempt}/poll":                          "Checks Tofa authorization and signs in the verified account",
	"POST /api/auth/tofa/{attempt}/cancel":                        "Cancels a browser-bound Tofa sign-in attempt",
	"POST /api/auth/logout":                                       "Ends the session named by the HttpOnly refresh cookie, if any",
	"GET /api/settings/general":                                   "Application name and URLs shown on sign-in pages",
	"GET /api/media/images/{item}":                                "Signed, short-lived link; the session is rechecked on every fetch",
	"GET /api/discover/images":                                    "Signed, short-lived link to TMDB, TVDB or Cover Art Archive artwork; the session is rechecked on every fetch",
	"GET /api/media/collections/images/{collection}":              "Signed, short-lived link; the session is rechecked on every fetch",
	"GET /api/public/invitations/{token}":                         "Invitation token",
	"GET /api/public/invitation-paths/{path}":                     "Custom invite path",
	"POST /api/public/invitations/{token}/redeem":                 "Invitation token",
	"POST /api/public/invitations/{token}/receipt":                "Invitation token",
	"POST /api/public/invitations/{token}/discord-authorizations": "Invitation token",
	"GET /api/public/invitations/{token}/discord-authorization":   "Invitation token",
	"GET /api/discord/callback":                                   "Discord OAuth callback for invitations, linking and sign-in, bound to its stored state and browser",
	"POST /api/public/invitations/{token}/plex-authorizations":    "Invitation token",
	"POST /api/public/invitations/{token}/plex-authorizations/{authorization}/poll":    "Invitation token",
	"POST /api/public/invitations/{token}/plex-authorizations/{authorization}/confirm": "Invitation token",
}

// cookieAPIRoutes authenticate with the HttpOnly refresh cookie instead of a
// bearer token and answer 401 without it.
var cookieAPIRoutes = map[string]string{
	"POST /api/auth/refresh": "Rotates the session using the HttpOnly refresh cookie",
}

// apiIntroduction opens the documentation.
const apiIntroduction = `Everything MUM's own pages do goes through this API, so a script can do the same. This page is made from the endpoints this copy of MUM really serves.

## Signing in

Send a username and password to **Sign in with a password**. The answer holds an access token; send it with every other call:

` + "```" + `
Authorization: Bearer <access token>
` + "```" + `

A token lasts 15 minutes. **Renew the access token** gives a new one, using the cookie the sign-in set.

## Who may use what

Each endpoint says who may use it. **Anyone signed in** means every account, but people still only see and change what they are allowed to. Administrators have every permission. A few things are for the **owner** only, the account made during setup.

## Answers

Every answer is JSON in the same shape:

- It worked: ` + "`" + `{"data": …}` + "`" + `
- It didn't: ` + "`" + `{"error": {"code": "NOT_FOUND", "message": "…"}}` + "`" + `. The code stays the same between versions; the message is written for people.

| Status | Meaning |
| --- | --- |
| 400 | Something in the request is wrong |
| 401 | Not signed in, or the token has run out |
| 403 | Signed in, but not allowed |
| 404 | It doesn't exist, or this account can't see it |
| 409 | It changed since it was read, or something else is in the way |
| 429 | Too many calls; wait and try again |
| 502, 503 | A media server or another service didn't answer |

## Saving changes

Many things have a ` + "`revision`" + `. Send back the one you read when you save. If someone else saved in between, the answer is 409 and nothing is overwritten: read it again and repeat the change.`

// orderedObject is a JSON object whose fields keep their order, so the
// documentation lists endpoints in the order of apiGroups.
type orderedObject []orderedField

type orderedField struct {
	Name  string
	Value any
}

func (o orderedObject) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, field := range o {
		if i > 0 {
			b.WriteByte(',')
		}
		name, err := json.Marshal(field.Name)
		if err != nil {
			return nil, err
		}
		value, err := json.Marshal(field.Value)
		if err != nil {
			return nil, err
		}
		b.Write(name)
		b.WriteByte(':')
		b.Write(value)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// apiAudience says who may use an endpoint.
func apiAudience(e apiEndpoint) string {
	switch e.Access {
	case forAnyone:
		return "Anyone, without an access token. " + publicAPIRoutes[e.Route] + "."
	case forBrowser:
		return "A signed-in browser. " + cookieAPIRoutes[e.Route] + "."
	case forMembers:
		return "Anyone signed in."
	case forOwner:
		return "The owner."
	case forAdministrators:
		return "Administrators."
	}
	return "People with the " + permissionByName(e.Access).Label + " permission."
}

func apiOperation(group string, e apiEndpoint, method, path string) map[string]any {
	operation := map[string]any{
		"operationId": strings.ToLower(method) + strings.NewReplacer("/", "_", "{", "", "}", "", "-", "_", ".", "_").Replace(path),
		"summary":     e.Title,
		"description": e.About + "\n\n**Who may use it:** " + apiAudience(e),
		"tags":        []string{group},
		"responses": map[string]any{
			"default": map[string]any{"description": `JSON envelope: {"data": …} on success, {"error": {"code", "message"}} on failure`},
		},
	}
	parameters := []map[string]any{}
	for segment := range strings.SplitSeq(path, "/") {
		if strings.HasPrefix(segment, "{") && strings.HasSuffix(segment, "}") {
			parameters = append(parameters, map[string]any{"name": strings.Trim(segment, "{}"), "in": "path", "required": true, "schema": map[string]string{"type": "string"}})
		}
	}
	if len(parameters) > 0 {
		operation["parameters"] = parameters
	}
	if d, ok := apiDetails[e.Route]; ok {
		d.describeOperation(operation)
	}
	switch e.Access {
	case forAnyone:
		operation["security"] = []any{}
	case forBrowser:
		operation["security"] = []map[string][]string{{"RefreshCookie": {}}}
	}
	return operation
}

func (a *App) openAPIDocument(w http.ResponseWriter, r *http.Request) {
	paths, tags, sections := orderedObject{}, []map[string]string{}, []map[string]any{}
	for _, group := range apiGroups {
		tags = append(tags, map[string]string{"name": group.Name, "description": group.About})
		if n := len(sections); n > 0 && sections[n-1]["name"] == group.Section {
			sections[n-1]["tags"] = append(sections[n-1]["tags"].([]string), group.Name)
		} else {
			sections = append(sections, map[string]any{"name": group.Section, "tags": []string{group.Name}})
		}
		for _, e := range group.Endpoints {
			method, path, _ := strings.Cut(e.Route, " ")
			if !slices.Contains(a.apiRoutes, apiRoute{method, path}) {
				continue
			}
			operation := orderedField{strings.ToLower(method), apiOperation(group.Name, e, method, path)}
			i := slices.IndexFunc(paths, func(f orderedField) bool { return f.Name == path })
			if i < 0 {
				paths = append(paths, orderedField{path, orderedObject{operation}})
			} else {
				paths[i].Value = append(paths[i].Value.(orderedObject), operation)
			}
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	// An OpenAPI document is served bare, not inside the {"data": …} envelope.
	_ = json.NewEncoder(w).Encode(map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{
			"title":       "MUM API",
			"version":     "current",
			"description": apiIntroduction,
		},
		"servers":     []map[string]string{{"url": "/"}},
		"security":    []map[string][]string{{"BearerAuth": {}}},
		"tags":        tags,
		"x-tagGroups": sections,
		"paths":       paths,
		"components": map[string]any{"securitySchemes": map[string]any{
			"BearerAuth":    map[string]string{"type": "http", "scheme": "bearer", "description": "Access token from sign-in or refresh"},
			"RefreshCookie": map[string]string{"type": "apiKey", "in": "cookie", "name": "mum_refresh", "description": "HttpOnly refresh cookie set by sign-in; scoped to /api/auth"},
		}},
	})
}
