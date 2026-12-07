package main

import (
	"fmt"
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

// The Badges page lists every server with the badges it can report, each in
// the server's colour, and how many of its accounts have each.
func TestBadgesListEachServer(t *testing.T) {
	a, _, owner, admin, _ := badgeFixture(t)
	for _, token := range []string{owner, admin} {
		data := responseData(t, apiRequest(a, "GET", "/api/badges", token, nil, nil))
		var got []string
		for _, value := range data["servers"].([]any) {
			server := value.(map[string]any)
			for _, raw := range server["badges"].([]any) {
				b := raw.(map[string]any)
				got = append(got, fmt.Sprint(server["server_nickname"], "|", server["color"], "|", b["badge"], "|", b["name"], "|", b["count"]))
			}
		}
		want := "[Home Plex|#112233|server_owner|Owner|0 Home Plex|#112233|home_user|Home User|1 Home Plex|#112233|shares_back|Shares Back|0 Home Plex|#112233|downloads|Downloads|1 Jelly|<nil>|downloads|Downloads|1]"
		if fmt.Sprint(got) != want {
			t.Fatal(got)
		}
	}
	// Looks can no longer be changed.
	if w := apiRequest(a, "PUT", "/api/badges/plex/downloads", owner, map[string]any{"name": "Can Download"}, nil); w.Code == 200 {
		t.Fatal("badge look changed", w.Code)
	}
}

// A removed account no longer counts towards its server's badges.
func TestBadgeCountsSkipRemovedAccounts(t *testing.T) {
	a, s, owner, _, _ := badgeFixture(t)
	activityExec(t, s, "UPDATE service_accounts SET removed_at='2026' WHERE uuid='badge-jelly'")
	data := responseData(t, apiRequest(a, "GET", "/api/badges", owner, nil, nil))
	jelly := data["servers"].([]any)[1].(map[string]any)
	if count := jelly["badges"].([]any)[0].(map[string]any)["count"]; count != float64(0) {
		t.Fatal(count)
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
