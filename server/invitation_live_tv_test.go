package main

import (
	"encoding/json"
	"testing"

	"app/server/providers/mediabrowser"
	"app/server/providers/provider"
)

// An invitation keeps each grant's Live TV choice, only for servers with
// Live TV.
func TestInvitationStoresLiveTV(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	jellyfin := createManagedServer(t, a, token, "jellyfin", "http://127.0.0.1:1")
	kavita := createManagedServer(t, a, token, "kavita", "http://127.0.0.1:2")
	activityExec(t, s, `INSERT INTO media_libraries(server_id,external_id,name,is_available) VALUES(?,'movies','Movies',1),(?,'2','Books',1)`, jellyfin, kavita)
	refused := map[string]any{"grants": []map[string]any{{"server_id": kavita, "all_libraries": true, "library_ids": []string{}, "allow_live_tv": true}}}
	if w := apiRequest(a, "POST", "/api/invitations", token, refused, nil); w.Code == 201 {
		t.Fatal("Live TV accepted for Kavita", w.Body.String())
	}
	invite := map[string]any{"grants": []map[string]any{{"server_id": jellyfin, "all_libraries": true, "library_ids": []string{}, "allow_live_tv": true}}}
	w := apiRequest(a, "POST", "/api/invitations", token, invite, nil)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	var stored bool
	if err := s.reader.QueryRow("SELECT allow_live_tv FROM invitation_grants WHERE server_id=?", jellyfin).Scan(&stored); err != nil || !stored {
		t.Fatal(stored, err)
	}
	var id int64
	if err := s.reader.QueryRow("SELECT invite_id FROM invitation_grants WHERE server_id=?", jellyfin).Scan(&id); err != nil {
		t.Fatal(err)
	}
	grants, err := loadInvitationGrants(t.Context(), s.reader, id)
	if err != nil || len(grants) != 1 || !grants[0].AllowsLiveTV() {
		t.Fatal(grants, err)
	}
}

func TestJellyfinGrantAppliesLiveTV(t *testing.T) {
	on := true
	for _, grant := range []provider.Grant{{AllLibraries: true, LibraryIDs: []string{}}, {AllLibraries: true, LibraryIDs: []string{}, AllowLiveTV: &on}} {
		policy := map[string]any{}
		mediabrowser.ApplyGrant(policy, grant)
		if policy["EnableLiveTvAccess"] != grant.AllowsLiveTV() || policy["EnableLiveTvManagement"] != false {
			t.Fatal(grant.AllowsLiveTV(), policy)
		}
		// GrantMatches reads a policy as the server returns it, JSON-decoded.
		encoded, _ := json.Marshal(policy)
		policy = map[string]any{}
		if err := json.Unmarshal(encoded, &policy); err != nil {
			t.Fatal(err)
		}
		if !mediabrowser.GrantMatches(policy, grant, true) {
			t.Fatal("applied grant does not match", grant.AllowsLiveTV())
		}
		policy["EnableLiveTvAccess"] = !grant.AllowsLiveTV()
		if mediabrowser.GrantMatches(policy, grant, true) {
			t.Fatal("other Live TV matched", grant.AllowsLiveTV())
		}
	}
}

func TestPlexInvitationSettingsCarryLiveTV(t *testing.T) {
	on := true
	if s := plexInviteSettings(provider.Grant{AllowDownloads: true, AllowLiveTV: &on}); s.AllowSync != "1" || s.AllowTuners != "1" || s.AllowChannels != "0" {
		t.Fatal(s)
	}
	if s := plexInviteSettings(provider.Grant{}); s.AllowSync != "0" || s.AllowTuners != "0" {
		t.Fatal(s)
	}
}
