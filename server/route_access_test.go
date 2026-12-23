package main

import (
	"strings"
	"testing"
)

// routeForMembers marks a route every signed-in account may call; the
// handler itself keeps it to what that account may see or change (its own
// account, requests, issues and activity, and Discover).
const routeForMembers = ""

// routeAccess lists every API route a signed-in account that isn't an
// administrator may reach, with the permission that opens it (or
// routeForMembers). Everything else is for administrators only. A new route
// for non-administrators, or a newly delegated permission, is added here.
var routeAccess = map[string]string{
	"DELETE /api/account/discord":                           routeForMembers,
	"DELETE /api/account/service-links/{service}":           routeForMembers,
	"DELETE /api/account/sessions/{session}":                routeForMembers,
	"DELETE /api/issues/{issue}/follow":                     routeForMembers,
	"GET /api/issues/summary":                               "manage_issues",
	"POST /api/issues/bulk-status":                          "manage_issues",
	"DELETE /api/issues/{issue}":                            "manage_issues",
	"PUT /api/issues/{issue}/progress":                      "manage_issues",
	"PUT /api/issues/{issue}/conversation-lock":             "manage_issues",
	"DELETE /api/requests/{request}":                        routeForMembers,
	"GET /api/account/discord":                              routeForMembers,
	"GET /api/account/display":                              routeForMembers,
	"GET /api/account/preferences":                          routeForMembers,
	"GET /api/account/profile":                              routeForMembers,
	"GET /api/account/request-notifications":                routeForMembers,
	"GET /api/account/service-links":                        routeForMembers,
	"GET /api/account/sessions":                             routeForMembers,
	"GET /api/account/username":                             routeForMembers,
	"GET /api/activity/current":                             routeForMembers,
	"GET /api/activity/history":                             routeForMembers,
	"GET /api/activity/identities/{identity}/current":       routeForMembers,
	"GET /api/activity/identities/{identity}/history":       routeForMembers,
	"GET /api/activity/identities/{identity}/plays":         routeForMembers,
	"GET /api/activity/identities/{identity}/summary":       routeForMembers,
	"GET /api/activity/identities/{identity}/timeline":      routeForMembers,
	"GET /api/activity/summary":                             routeForMembers,
	"GET /api/auth/session":                                 routeForMembers,
	"GET /api/chat":                                         routeForMembers,
	"GET /api/discover/browse/{kind}":                       routeForMembers,
	"GET /api/discover/certifications/{kind}":               routeForMembers,
	"GET /api/discover/collection/{collection}":             routeForMembers,
	"GET /api/discover/companies":                           routeForMembers,
	"GET /api/discover/genres/{kind}":                       routeForMembers,
	"GET /api/discover/keyword/{keyword}":                   routeForMembers,
	"GET /api/discover/music":                               routeForMembers,
	"GET /api/discover/music/{album}":                       routeForMembers,
	"GET /api/discover/keywords":                            routeForMembers,
	"GET /api/discover/languages":                           routeForMembers,
	"GET /api/discover/lists/{list}":                        routeForMembers,
	"GET /api/discover/movie/{tmdb}":                        routeForMembers,
	"GET /api/discover/person/{person}":                     routeForMembers,
	"GET /api/discover/providers/{kind}":                    routeForMembers,
	"GET /api/discover/regions":                             routeForMembers,
	"GET /api/discover/search":                              routeForMembers,
	"GET /api/discover/tv/{tmdb}":                           routeForMembers,
	"GET /api/discover/tv/{tmdb}/season/{season}":           routeForMembers,
	"GET /api/issues":                                       routeForMembers,
	"GET /api/issues/counts":                                routeForMembers,
	"GET /api/issues/servers":                               routeForMembers,
	"GET /api/issues/similar":                               routeForMembers,
	"GET /api/issues/{issue}":                               routeForMembers,
	"GET /api/notifications":                                routeForMembers,
	"GET /api/requests":                                     routeForMembers,
	"GET /api/requests/allowance":                           routeForMembers,
	"GET /api/requests/options":                             routeForMembers,
	"GET /api/requests/requesters":                          routeForMembers,
	"PATCH /api/account/email":                              routeForMembers,
	"PATCH /api/account/username":                           routeForMembers,
	"POST /api/account/discord":                             routeForMembers,
	"POST /api/account/initial-credentials":                 routeForMembers,
	"POST /api/account/password":                            routeForMembers,
	"POST /api/account/service-links":                       routeForMembers,
	"POST /api/account/sessions/sign-out-all":               routeForMembers,
	"POST /api/account/sessions/sign-out-others":            routeForMembers,
	"POST /api/chat":                                        routeForMembers,
	"POST /api/issues":                                      routeForMembers,
	"POST /api/issues/{issue}/follow":                       routeForMembers,
	"POST /api/issues/{issue}/posts":                        routeForMembers,
	"PATCH /api/issues/{issue}/posts/{post}":                routeForMembers,
	"PATCH /api/issues/{issue}":                             routeForMembers,
	"GET /api/issues/{issue}/edits":                         routeForMembers,
	"GET /api/issues/{issue}/posts/{post}/edits":            routeForMembers,
	"GET /api/issues/{issue}/posts/{post}/edits/{revision}": routeForMembers,
	"POST /api/plex/authorizations":                         routeForMembers,
	"POST /api/requests":                                    routeForMembers,
	"POST /api/requests/follow":                             routeForMembers,
	"POST /api/requests/unfollow":                           routeForMembers,
	"PUT /api/account/display":                              routeForMembers,
	"PUT /api/account/preferences":                          routeForMembers,
	"PUT /api/account/request-notifications":                routeForMembers,
	"PUT /api/issues/{issue}/status":                        routeForMembers,
	"PUT /api/issues/{issue}/visibility":                    routeForMembers,
	"GET /api/admin-requests":                               "view_requests",
	"GET /api/admin-requests/summary":                       "view_requests",
	"POST /api/admin-requests/{request}/approve":            "manage_requests",
	"POST /api/admin-requests/{request}/decline":            "manage_requests",
	"POST /api/admin-requests/{request}/retry":              "manage_requests",
}

// The placeholders tried for path parameters: a number and an account UUID,
// so a handler that checks its input first still reaches its permission check
// with one of them.
var routePlaceholders = []string{"1", "00000000-0000-4000-8000-000000000001"}

// refused reports whether the route answered 401 or 403 for some placeholder,
// each call on a fresh session so a route that signs out can't hide the rest.
func refused(t *testing.T, a *App, s *Store, user, method, route string) bool {
	t.Helper()
	for _, placeholder := range routePlaceholders {
		path := pathParameter.ReplaceAllStringFunc(route, func(p string) string {
			if p == "{action}" {
				return "cancel"
			}
			return placeholder
		})
		session, err := s.issueSession(t.Context(), user, false)
		if err != nil {
			t.Fatal(err)
		}
		if code := apiRequest(a, method, path, session.Access, map[string]any{}, nil).Code; code == 401 || code == 403 {
			return true
		}
	}
	return false
}

// Someone holding every permission except Administrator, with a MUM password,
// is refused on every route routeAccess doesn't list. Each permission in it
// opens its routes and nobody without it gets in.
func TestRoutesNeedAdministratorUnlessListed(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	everything := []string{}
	for _, p := range permissionCatalogue {
		if p.ID != "admin" {
			everything = append(everything, p.ID)
		}
	}
	_, full := requestMember(t, a, s, owner, "everything", everything...)
	_, bare := requestMember(t, a, s, owner, "nothing")
	holders := map[string]string{}
	registered := map[string]bool{}
	leaks, ungated := []string{}, []string{}
	for _, r := range a.apiRoutes {
		name := r.Method + " " + r.Path
		registered[name] = true
		if _, public := publicAPIRoutes[name]; public {
			continue
		}
		permission, listed := routeAccess[name]
		switch {
		case !listed:
			if !refused(t, a, s, full, r.Method, r.Path) {
				leaks = append(leaks, name)
			}
		case permission != routeForMembers:
			if _, ok := holders[permission]; !ok {
				_, holders[permission] = requestMember(t, a, s, owner, "holder-"+permission, permission)
			}
			if !refused(t, a, s, bare, r.Method, r.Path) || refused(t, a, s, holders[permission], r.Method, r.Path) {
				ungated = append(ungated, name+" ("+permission+")")
			}
		}
	}
	for name := range routeAccess {
		if !registered[name] {
			t.Error("routeAccess lists an unregistered route:", name)
		}
	}
	if len(leaks) > 0 {
		t.Errorf("non-administrators reach routes routeAccess doesn't list:\n%s", strings.Join(leaks, "\n"))
	}
	if len(ungated) > 0 {
		t.Errorf("listed permissions don't gate their routes:\n%s", strings.Join(ungated, "\n"))
	}
}
