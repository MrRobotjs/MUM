package main

import (
	"fmt"
	"maps"
	"net/url"
	"testing"
)

// badgeFixture has a Plex server with its own colour, a Jellyfin server
// without one, an account on each and a local account linked to the Plex one.
func badgeFixture(t *testing.T) (*App, *Store, string, string, string) {
	t.Helper()
	a, s, owner, admin, _ := roleReadFixture(t)
	activityExec(t, s, `INSERT INTO media_servers(id,server_nickname,service_type,url,color) VALUES(51,'Home Plex','plex','http://fixture.invalid','#112233'),(52,'Jelly','jellyfin','http://fixture.invalid','')`)
	activityExec(t, s, `INSERT INTO identities(uuid,kind) VALUES('badge-plex','service'),('badge-jelly','service')`)
	activityExec(t, s, `INSERT INTO service_accounts(uuid,server_id,external_user_id,external_username,created_at,updated_at) VALUES('badge-plex',51,'7','PlexFriend','2026','2026'),('badge-jelly',52,'j7','JellyFriend','2026','2026')`)
	activityExec(t, s, `INSERT INTO service_account_badges(service_uuid,badge) VALUES('badge-plex','downloads'),('badge-plex','home_user'),('badge-jelly','downloads')`)
	p, _ := s.Authenticate(t.Context(), owner)
	local, err := s.CreateAccount(t.Context(), p.UUID, "badge-local", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.LinkServiceAccounts(t.Context(), p.UUID, local, []string{"badge-plex"}); err != nil {
		t.Fatal(err)
	}
	return a, s, owner, admin, local
}

func badgeChangeBody(catalog map[string]any, values map[string]any) map[string]any {
	body := map[string]any{"expected_revision": catalog["revision"], "name": "Downloads", "description": nil, "color": nil, "icon": "fa-solid fa-download", "badge_style": "default"}
	maps.Copy(body, values)
	return body
}

// The Badges page lists only services that have servers, with every badge
// that service has.
func TestBadgeCatalogListsServicesWithServers(t *testing.T) {
	a, _, owner, admin, _ := badgeFixture(t)
	catalog := responseData(t, apiRequest(a, "GET", "/api/badges", owner, nil, nil))
	if catalog["can_edit"] != true {
		t.Fatal(catalog)
	}
	services := catalog["services"].([]any)
	var got []string
	for _, value := range services {
		service := value.(map[string]any)
		for _, badge := range service["badges"].([]any) {
			got = append(got, fmt.Sprint(service["service_type"], ".", badge.(map[string]any)["badge"]))
		}
	}
	if fmt.Sprint(got) != "[plex.server_owner plex.home_user plex.shares_back plex.downloads jellyfin.downloads]" {
		t.Fatal(got)
	}
	if read := responseData(t, apiRequest(a, "GET", "/api/badges", admin, nil, nil)); read["can_edit"] != false {
		t.Fatal("administrator offered badge edits", read)
	}
}

// Only the owner changes how a badge looks.
func TestBadgeLookOwnerOnly(t *testing.T) {
	a, s, owner, admin, _ := badgeFixture(t)
	catalog := responseData(t, apiRequest(a, "GET", "/api/badges", owner, nil, nil))
	body := badgeChangeBody(catalog, map[string]any{"name": "Can Download", "color": "#ff0000", "badge_style": "fill"})
	if w := apiRequest(a, "PUT", "/api/badges/plex/downloads", admin, body, nil); w.Code != 403 {
		t.Fatal("administrator changed a badge", w.Code, w.Body.String())
	}
	w := apiRequest(a, "PUT", "/api/badges/plex/downloads", owner, body, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var name, color, style string
	if err := s.reader.QueryRow(`SELECT name,color,badge_style FROM service_badges WHERE service_type='plex' AND badge='downloads'`).Scan(&name, &color, &style); err != nil || name != "Can Download" || color != "#ff0000" || style != "fill" {
		t.Fatal(name, color, style, err)
	}
	var jelly string
	if err := s.reader.QueryRow(`SELECT name FROM service_badges WHERE service_type='jellyfin' AND badge='downloads'`).Scan(&jelly); err != nil || jelly != "Downloads" {
		t.Fatal("another service's badge changed", jelly, err)
	}
	var audits int
	if err := s.reader.QueryRow(`SELECT count(*) FROM audit_events WHERE action='service_badge.change'`).Scan(&audits); err != nil || audits != 1 {
		t.Fatal(audits, err)
	}
	// Back to following the server colour.
	fresh := responseData(t, w)
	if w := apiRequest(a, "PUT", "/api/badges/plex/downloads", owner, badgeChangeBody(fresh, nil), nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var follows bool
	if err := s.reader.QueryRow(`SELECT color IS NULL FROM service_badges WHERE service_type='plex' AND badge='downloads'`).Scan(&follows); err != nil || !follows {
		t.Fatal("colour not cleared", err)
	}
}

func TestBadgeChangeRejectsStaleAndInvalid(t *testing.T) {
	a, _, owner, _, _ := badgeFixture(t)
	catalog := responseData(t, apiRequest(a, "GET", "/api/badges", owner, nil, nil))
	if w := apiRequest(a, "PUT", "/api/badges/plex/downloads", owner, badgeChangeBody(catalog, map[string]any{"expected_revision": "999"}), nil); w.Code != 409 {
		t.Fatal("stale change accepted", w.Code)
	}
	for _, path := range []string{"/api/badges/jellyfin/home_user", "/api/badges/tofa/downloads", "/api/badges/plex/admin"} {
		if w := apiRequest(a, "PUT", path, owner, badgeChangeBody(catalog, nil), nil); w.Code != 404 {
			t.Fatal(path, w.Code)
		}
	}
	for _, values := range []map[string]any{{"name": ""}, {"color": "red"}, {"badge_style": "glow"}, {"name": " padded "}} {
		if w := apiRequest(a, "PUT", "/api/badges/plex/downloads", owner, badgeChangeBody(catalog, values), nil); w.Code != 400 {
			t.Fatal(values, w.Code)
		}
	}
	renamed := badgeChangeBody(catalog, map[string]any{"name": "Can Download"})
	fresh := responseData(t, apiRequest(a, "PUT", "/api/badges/plex/downloads", owner, renamed, nil))
	renamed["expected_revision"] = fresh["revision"]
	if w := apiRequest(a, "PUT", "/api/badges/plex/downloads", owner, renamed, nil); w.Code != 409 {
		t.Fatal("no-op change accepted", w.Code)
	}
}

func listedBadges(t *testing.T, item map[string]any) string {
	t.Helper()
	var out []string
	for _, value := range item["badges"].([]any) {
		b := value.(map[string]any)
		out = append(out, fmt.Sprint(b["service_type"], ".", b["badge"], "|", b["name"], "|", b["color"]))
	}
	return fmt.Sprint(out)
}

// Server accounts show their own badges; a local account shows the badges of
// the accounts it owns. A badge without its own colour takes its server's.
func TestUserListBadges(t *testing.T) {
	a, _, owner, _, local := badgeFixture(t)
	for uuid, want := range map[string]string{
		"badge-plex":  "[plex.home_user|Home User|#112233 plex.downloads|Downloads|#112233]",
		"badge-jelly": "[jellyfin.downloads|Downloads|<nil>]",
		local:         "[plex.home_user|Home User|#112233 plex.downloads|Downloads|#112233]",
	} {
		profile := responseData(t, apiRequest(a, "GET", "/api/users/"+uuid, owner, nil, nil))
		if got := listedBadges(t, profile); got != want {
			t.Fatalf("%s: %s", uuid, got)
		}
	}
	accounts := responseData(t, apiRequest(a, "GET", "/api/servers/52/accounts", owner, nil, nil))
	items, _ := accounts["items"].([]any)
	if len(items) != 1 || listedBadges(t, items[0].(map[string]any)) != "[jellyfin.downloads|Downloads|<nil>]" {
		t.Fatal(accounts)
	}
}

func TestUserListBadgeFilter(t *testing.T) {
	a, _, owner, _, local := badgeFixture(t)
	list := func(filter string) []string {
		t.Helper()
		var names []string
		for _, item := range responseList(t, apiRequest(a, "GET", "/api/users?badge="+url.QueryEscape(filter), owner, nil, nil)) {
			names = append(names, item["uuid"].(string))
		}
		return names
	}
	if got := fmt.Sprint(list("plex.home_user")); got != fmt.Sprint([]string{local, "badge-plex"}) && got != fmt.Sprint([]string{"badge-plex", local}) {
		t.Fatal(got)
	}
	if got := list("jellyfin.downloads"); len(got) != 1 || got[0] != "badge-jelly" {
		t.Fatal(got)
	}
	if w := apiRequest(a, "GET", "/api/users?badge=plex.admin", owner, nil, nil); w.Code != 400 {
		t.Fatal(w.Code)
	}
}
