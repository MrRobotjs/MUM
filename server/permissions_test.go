package main

import (
	"slices"
	"testing"
)

// permissionPeople has the owner, an administrator, a request manager and a
// member with no role of their own; @everyone starts with nothing.
func permissionPeople(t *testing.T) (*Store, map[string]string) {
	t.Helper()
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	ownerP, _ := s.Authenticate(t.Context(), owner)
	people := map[string]string{"owner": ownerP.UUID}
	for name, perms := range map[string][]string{"admin": {"admin"}, "manager": {"manage_requests"}, "member": nil} {
		_, id := requestMember(t, a, s, owner, name, perms...)
		people[name] = id
	}
	activityExec(t, s, "DELETE FROM everyone_permissions")
	return s, people
}

func holds(t *testing.T, s *Store, user, permission string) bool {
	t.Helper()
	ok, err := hasPermission(t.Context(), s.reader, user, permission)
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

func TestPermissionsFollowOneRule(t *testing.T) {
	s, p := permissionPeople(t)
	for _, c := range []struct {
		who, permission string
		want            bool
	}{
		{"owner", "administrator", true}, {"owner", "manage_requests", true}, {"owner", "request_movies", true},
		{"admin", "administrator", true}, {"admin", "manage_requests", true}, {"admin", "view_issues", true},
		{"manager", "manage_requests", true}, {"manager", "view_requests", true}, {"manager", "auto_approve_4k_series", true},
		{"manager", "request_movies", false}, {"manager", "administrator", false},
		{"member", "view_requests", false}, {"member", "report_issues", false},
	} {
		if got := holds(t, s, p[c.who], c.permission); got != c.want {
			t.Errorf("%s %s: got %v, want %v", c.who, c.permission, got, c.want)
		}
	}
}

func TestEveryoneGrantsCountForEveryCheck(t *testing.T) {
	s, p := permissionPeople(t)
	activityExec(t, s, "INSERT INTO everyone_permissions(permission_id) VALUES('view_issues')")
	activityExec(t, s, "UPDATE user_accounts SET password_hash=NULL WHERE uuid=?", p["member"])
	if !holds(t, s, p["member"], "view_issues") {
		t.Fatal("an @everyone permission did not count")
	}
	if holds(t, s, p["member"], "report_issues") {
		t.Fatal("a permission nobody gave counted")
	}
}

func TestManagingPermissionsNeedAMUMPassword(t *testing.T) {
	s, p := permissionPeople(t)
	activityExec(t, s, "UPDATE user_accounts SET password_hash=NULL WHERE uuid IN (?,?)", p["admin"], p["manager"])
	for _, c := range [][2]string{{"admin", "administrator"}, {"admin", "view_requests"}, {"manager", "manage_requests"}, {"manager", "view_requests"}} {
		if holds(t, s, p[c[0]], c[1]) {
			t.Errorf("%s without a MUM password holds %s", c[0], c[1])
		}
	}
}

func TestExpiredOrDeactivatedAccountsHoldNothing(t *testing.T) {
	s, p := permissionPeople(t)
	activityExec(t, s, "UPDATE user_accounts SET access_expires_at='2000-01-01T00:00:00Z' WHERE uuid=?", p["admin"])
	activityExec(t, s, "UPDATE user_accounts SET is_active=0 WHERE uuid=?", p["manager"])
	if holds(t, s, p["admin"], "administrator") || holds(t, s, p["manager"], "view_requests") {
		t.Fatal("an expired or deactivated account kept a permission")
	}
}

func TestHeldPermissionsListEverythingTheRuleGives(t *testing.T) {
	s, p := permissionPeople(t)
	owner, err := heldPermissions(t.Context(), s.reader, p["owner"])
	if err != nil {
		t.Fatal(err)
	}
	if len(owner) != len(permissionCatalogue) {
		t.Fatal("the owner should hold every permission", owner)
	}
	manager, err := heldPermissions(t.Context(), s.reader, p["manager"])
	if err != nil {
		t.Fatal(err)
	}
	want := append([]string{"manage_requests"}, permissionByName("manage_requests").Includes...)
	slices.Sort(want)
	if !slices.Equal(manager, want) {
		t.Fatal(manager, want)
	}
}

func TestPermissionSQLSelectsHolders(t *testing.T) {
	s, p := permissionPeople(t)
	rows, err := s.reader.QueryContext(t.Context(), "SELECT u.uuid FROM user_accounts u WHERE "+holdsPermissionSQL("u.uuid", "manage_requests"))
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		got = append(got, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	want := []string{p["owner"], p["admin"], p["manager"]}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatal(got, want)
	}
}
