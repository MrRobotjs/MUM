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
