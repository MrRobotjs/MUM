package main

import (
	"slices"
	"testing"
)

// The Request permissions are ordinary role permissions: listed and
// implemented, given by any administrator within rank, and stored in one
// canonical order whatever order the editor sends.
func TestRequestPermissionsAreAssignableRolePermissions(t *testing.T) {
	a, s, ownerToken, delegateToken, delegate := roleReadFixture(t)
	owner, _ := s.Authenticate(t.Context(), ownerToken)

	catalog := responseData(t, apiRequest(a, "GET", "/api/admin-permissions", ownerToken, nil, nil))
	implemented := map[string]bool{}
	for _, item := range catalog["permissions"].([]any) {
		p := item.(map[string]any)
		implemented[p["id"].(string)] = p["implemented"].(bool)
	}
	for _, id := range []string{"admin", "request_movies", "request_series"} {
		if !implemented[id] {
			t.Fatal("permission missing or not implemented", id, catalog)
		}
	}

	// A delegated administrator creates a request role below their rank.
	w := apiRequest(a, "POST", "/api/admin-roles", delegateToken, roleChangeBody(delegate, roleRevision(t, s), roleChangeValues("Requesters", 40, "request_series", "request_movies")), nil)
	if w.Code != 201 {
		t.Fatal("delegate could not create a request role", w.Code, w.Body.String())
	}
	id := responseData(t, w)["role_id"].(string)
	stored := []string{}
	rows, err := s.reader.Query("SELECT permission_id FROM admin_role_permissions WHERE role_id=? ORDER BY permission_id", id)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var p string
		rows.Scan(&p)
		stored = append(stored, p)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()
	if !slices.Equal(stored, []string{"request_movies", "request_series"}) {
		t.Fatal(stored)
	}
	role := responseData(t, apiRequest(a, "GET", "/api/admin-roles/"+id, delegateToken, nil, nil))["role"].(map[string]any)
	if role["member_assignment_available"] != true || role["can_update"] != true {
		t.Fatal("request role is not assignable", role)
	}

	// The same permissions in another order are no change.
	if w := apiRequest(a, "PUT", "/api/admin-roles/"+id, delegateToken, roleChangeBody(delegate, roleRevision(t, s), roleChangeValues("Requesters", 40, "request_movies", "request_series")), nil); w.Code != 409 {
		t.Fatal("reordered permissions counted as a change", w.Code, w.Body.String())
	}
	// Dropping one is a change.
	if w := apiRequest(a, "PUT", "/api/admin-roles/"+id, delegateToken, roleChangeBody(delegate, roleRevision(t, s), roleChangeValues("Requesters", 40, "request_movies")), nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	// Administrator stays owner-only, also next to request permissions.
	if w := apiRequest(a, "PUT", "/api/admin-roles/"+id, delegateToken, roleChangeBody(delegate, roleRevision(t, s), roleChangeValues("Requesters", 40, "admin", "request_movies")), nil); w.Code != 403 {
		t.Fatal("delegate granted Administrator", w.Code)
	}

	for name, permissions := range map[string][]string{
		"unknown":  {"request_movies", "future"},
		"repeated": {"request_movies", "request_movies"},
		"too many": {"admin", "request_movies", "request_series", "request_series"},
		"empty id": {""},
	} {
		if w := apiRequest(a, "POST", "/api/admin-roles", ownerToken, roleChangeBody(owner.UUID, roleRevision(t, s), roleChangeValues("Invalid "+name, 20, permissions...)), nil); w.Code != 400 {
			t.Fatal(name, w.Code, w.Body.String())
		}
	}

	// Add User accepts the request role from a delegated administrator.
	snapshot := roleRevision(t, s)
	w = apiRequest(a, "POST", "/api/users", delegateToken, map[string]any{"username": "requester", "password": invitationPassword, "role_ids": []string{id}, "snapshot_revision": snapshot}, nil)
	if w.Code != 201 {
		t.Fatal("request role refused on Add User", w.Code, w.Body.String())
	}
}

func TestRequestPermissionMigration(t *testing.T) {
	for name, grant := range map[string]string{
		"role": `INSERT INTO admin_roles(id,name,position) VALUES('review','Review',10);
            INSERT INTO admin_role_permissions VALUES('review','manage_requests'),('review','auto_approve_movies');
            INSERT INTO admin_privileges VALUES('member','review');`,
		"everyone": `INSERT INTO everyone_permissions(permission_id) VALUES('manage_requests'),('auto_approve_movies');`,
	} {
		t.Run(name, func(t *testing.T) {
			s := storeBefore(t, "102", `DELETE FROM everyone_permissions;
                INSERT INTO identities(uuid,kind) VALUES('member','local');
                INSERT INTO user_accounts(uuid,kind,local_username,password_hash,created_at,updated_at)
                  VALUES('member','local','member',NULL,'now','now');`+grant)
			check := func(want ...string) {
				t.Helper()
				held, err := heldPermissions(t.Context(), s.reader, "member")
				if err != nil || !slices.Equal(held, want) {
					t.Fatal(held, err)
				}
			}
			// Only the pre-existing explicit permission applies without a password.
			check("auto_approve_movies")
			activityExec(t, s, "UPDATE user_accounts SET password_hash='fixture' WHERE uuid='member'")
			check("advanced_requests", "auto_approve_4k_movies", "auto_approve_4k_series", "auto_approve_movies", "auto_approve_music", "auto_approve_series", "review_requests", "view_requests")
			activityExec(t, s, "UPDATE user_accounts SET password_hash=NULL WHERE uuid='member'")
			check("auto_approve_movies")
		})
	}
}

func TestReviewRequestsWithoutManagement(t *testing.T) {
	a, s, owner, _, _, _ := manageSetup(t)
	reviewer, id := requestMember(t, a, s, owner, "reviewer", "review_requests", "request_series")
	for _, perm := range []string{"advanced_requests", "delete_requests", "remove_requested_media", "manage_requests", "auto_approve_series"} {
		if holds(t, s, id, perm) {
			t.Fatal("reviewer unexpectedly has", perm)
		}
	}
	if w := apiRequest(a, "GET", "/api/requests/advanced?media_type=movie", reviewer, nil, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	pending := reviewList(t, a, reviewer, "pending")[0].(map[string]any)
	if len(inboxSnapshot(t, a, reviewer)["notifications"].([]any)) == 0 {
		t.Fatal("missing request notice")
	}
	if w := decide(a, reviewer, pending["id"], "decline", map[string]any{"revision": pending["revision"]}); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request(a, reviewer, map[string]any{"media_type": "tv", "tmdb_id": 1399, "seasons": []int{1}}); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM media_requests WHERE media_type='tv' AND status='pending'") != 1 {
		t.Fatal("reviewer bypassed review")
	}
	activityExec(t, s, "UPDATE user_accounts SET password_hash=NULL WHERE uuid=?", id)
	if holds(t, s, id, "review_requests") || holds(t, s, id, "view_requests") {
		t.Fatal("passwordless review")
	}
}

func TestRequestRemovalRequiresDeletion(t *testing.T) {
	a, s, owner, _, _, _ := manageSetup(t)
	token, id := requestMember(t, a, s, owner, "deletion", "delete_requests")
	item := reviewList(t, a, token, "pending")[0].(map[string]any)
	if holds(t, s, id, "remove_requested_media") || holds(t, s, id, "review_requests") {
		t.Fatal("delete granted extra access")
	}
	if w := decide(a, token, item["id"], "approve", map[string]any{"revision": item["revision"]}); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if len(inboxSnapshot(t, a, token)["notifications"].([]any)) != 0 {
		t.Fatal("delete granted reviewer notices")
	}
	activityExec(t, s, "INSERT INTO everyone_permissions(permission_id) VALUES('remove_requested_media')")
	if !holds(t, s, id, "remove_requested_media") {
		t.Fatal("missing combined grants")
	}
	activityExec(t, s, "UPDATE user_accounts SET password_hash=NULL WHERE uuid=?", id)
	if holds(t, s, id, "delete_requests") || holds(t, s, id, "remove_requested_media") {
		t.Fatal("passwordless deletion")
	}
	activityExec(t, s, "UPDATE user_accounts SET password_hash='fixture' WHERE uuid=?", id)
	activityExec(t, s, "DELETE FROM admin_privileges WHERE user_uuid=?", id)
	if holds(t, s, id, "remove_requested_media") || slices.Contains(sessionPermissions(t, a, token), any("remove_requested_media")) {
		t.Fatal("removal without deletion")
	}
}

func TestReviewNoticeRevocationWhileModeratingIssues(t *testing.T) {
	a, s, owner, _, _, _ := manageSetup(t)
	token, id := requestMember(t, a, s, owner, "moderator", "manage_issues", "review_requests")
	c := &liveClient{owner: id, token: token, channels: map[string]bool{"notifications." + id: true}, send: make(chan any, 4), notificationGeneration: 1}
	var last notificationSignal
	var generation uint64
	if !a.hub.notificationUpdate(t.Context(), c, &last, &generation) || len(c.send) != 1 {
		t.Fatal("missing initial hint")
	}
	<-c.send
	activityExec(t, s, `DELETE FROM admin_role_permissions WHERE permission_id='review_requests' AND role_id IN (SELECT role_id FROM admin_privileges WHERE user_uuid=?)`, id)
	if !a.hub.notificationUpdate(t.Context(), c, &last, &generation) || len(c.send) != 1 {
		t.Fatal("review revocation failed to invalidate notifications")
	}
	if len(inboxSnapshot(t, a, token)["notifications"].([]any)) != 0 {
		t.Fatal("former reviewer kept shared request notifications")
	}
}

func TestEveryoneCanSaveRemovalBeforeDeletion(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	owner, err := s.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	member, id := requestMember(t, a, s, token, "member", "request_movies")
	const path = "/api/admin-roles/everyone"
	w := apiRequest(a, "PUT", path, token, map[string]any{
		"expected_actor_uuid": owner.UUID, "snapshot_revision": roleRevision(t, s),
		"permission_ids": []string{"remove_requested_media"},
	}, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	w = apiRequest(a, "GET", path, token, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	saved := responseData(t, w)["permission_ids"].([]any)
	if len(saved) != 1 || saved[0] != "remove_requested_media" {
		t.Fatal(saved)
	}
	for _, perm := range []string{"manage_requests", "delete_requests", "remove_requested_media"} {
		if holds(t, s, id, perm) || slices.Contains(sessionPermissions(t, a, member), any(perm)) {
			t.Fatal("unexpected effective permission", perm)
		}
	}
	if w := apiRequest(a, "GET", "/api/admin-requests/1/deletion", member, nil, nil); w.Code != 403 {
		t.Fatal(w.Code, w.Body.String())
	}
}
