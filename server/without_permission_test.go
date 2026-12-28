package main

import (
	"slices"
	"strings"
	"testing"
)

// routesSharedBy lists the routes other permissions open too, with those
// permissions. What such a route shows or changes follows the one held.
var routesSharedBy = map[string][]string{
	"POST /api/invitations/actions":              {"edit_invites"},
	"GET /api/invitations/options":               {"edit_invites"},
	"GET /api/shareable-servers":                 {"view_subscriptions"},
	"GET /api/servers":                           {"view_streams", "view_history", "view_libraries"},
	"GET /api/servers/{server}":                  {"view_streams", "view_history", "view_libraries"},
	"GET /api/providers/{provider}/servers":      {"view_streams", "view_history", "view_libraries"},
	"GET /api/servers/{server}/accounts/lookup":  {"view_users"},
	"GET /api/sync/status":                       {"sync_libraries"},
	"GET /api/badges":                            {"general_settings"},
	"GET /api/settings/debug-logging":            {"system_settings"},
	"GET /api/settings/scheduled-tasks":          {"sync_libraries", "system_settings"},
	"GET /api/servers/{server}/refresh-settings": {"system_settings"},
	"PUT /api/servers/{server}/refresh-settings": {"system_settings"},
	"GET /api/servers/{server}/refresh-runs":     {"system_settings"},
	"POST /api/arr-apps/test":                    {"keep_searching"},
}

// Someone holding every permission except Administrator and the one a route is
// documented for is refused there: no other permission opens it by the side.
func TestRoutesOpenOnlyWithTheirOwnPermission(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	newMusicFixture(t, a)
	access := documentedAccess()
	without, holders := map[string]string{}, map[string]string{}
	for route, permission := range access {
		switch permission {
		case forAnyone, forBrowser, forMembers, forAdministrators, forOwner:
			continue
		}
		opens := append([]string{permission}, routesSharedBy[route]...)
		for _, id := range opens {
			if permissionByName(id).ID != id {
				t.Fatal("no such permission", id)
			}
		}
		others := []string{}
		for _, p := range permissionCatalogue {
			if p.ID != "admin" && !slices.ContainsFunc(opens, func(id string) bool { return id == p.ID || includesPermission(p.ID, id) }) {
				others = append(others, p.ID)
			}
		}
		key := strings.Join(opens, "+")
		if _, ok := holders[key]; !ok {
			_, holders[key] = requestMember(t, a, s, owner, "without-"+key, others...)
		}
		without[route] = holders[key]
	}
	for _, r := range a.apiRoutes {
		user, ok := without[r.Method+" "+r.Path]
		if !ok {
			continue
		}
		t.Run(r.Method+" "+r.Path, func(t *testing.T) {
			t.Parallel()
			if !refused(t, a, s, user, r.Method, r.Path) {
				t.Errorf("reached without the %s permission", access[r.Method+" "+r.Path])
			}
		})
	}
}

// includesPermission reports whether holding a permission means holding other.
func includesPermission(id, other string) bool {
	return slices.ContainsFunc(permissionByName(id).Includes, func(part string) bool { return part == other || includesPermission(part, other) })
}
