package main

import (
	"errors"
	"slices"
	"testing"
)

// manageSetup has a member with a pending movie request and a manager.
func manageSetup(t *testing.T) (*App, *Store, string, string, string, string) {
	t.Helper()
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies")
	if w := request(a, member, movieRequest); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	manager, managerID := requestMember(t, a, s, owner, "manager", "manage_requests")
	return a, s, owner, member, manager, managerID
}

func TestManagersReviewRequests(t *testing.T) {
	a, _, _, member, manager, _ := manageSetup(t)
	if w := apiRequest(a, "GET", "/api/admin-requests", member, nil, nil); w.Code != 403 {
		t.Fatal("a member read the review list", w.Code)
	}
	pending := reviewList(t, a, manager, "pending")
	if len(pending) != 1 {
		t.Fatal(pending)
	}
	item := pending[0].(map[string]any)
	if item["requested_by"].(map[string]any)["avatar_url"] != nil {
		t.Fatal("a manager got the administrator-only avatar link", item)
	}
	if w := apiRequest(a, "GET", "/api/admin-requests/summary", manager, nil, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := decide(a, manager, item["id"], "decline", map[string]any{"revision": item["revision"]}); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestManagersCantUseTheBlocklist(t *testing.T) {
	a, _, _, _, manager, _ := manageSetup(t)
	if w := apiRequest(a, "GET", "/api/admin-requests/blocklist", manager, nil, nil); w.Code != 403 {
		t.Fatal("a manager read the blocklist", w.Code)
	}
}

func TestManagersNeedAMUMPassword(t *testing.T) {
	a, s, _, _, manager, managerID := manageSetup(t)
	activityExec(t, s, "UPDATE user_accounts SET password_hash=NULL WHERE uuid=?", managerID)
	if w := apiRequest(a, "GET", "/api/admin-requests", manager, nil, nil); w.Code != 403 {
		t.Fatal("a manager without a MUM password read the review list", w.Code)
	}
	if slices.Contains(sessionPermissions(t, a, manager), any("manage_requests")) {
		t.Fatal("the session lists a permission that does nothing yet")
	}
}

func TestManageRequestsIncludesItsChildren(t *testing.T) {
	a, s, owner, _, _, _ := manageSetup(t)
	manager, _ := requestMember(t, a, s, owner, "requesting", "manage_requests", "request_series")
	perms := sessionPermissions(t, a, manager)
	// 4K isn't offered without a 4K server, so its auto-approve isn't listed.
	for _, name := range []string{"manage_requests", "review_requests", "delete_requests", "remove_requested_media", "advanced_requests", "auto_approve_movies", "auto_approve_series"} {
		if !slices.Contains(perms, any(name)) {
			t.Fatal("the session doesn't list", name, perms)
		}
	}
	if w := request(a, manager, map[string]any{"media_type": "tv", "tmdb_id": 1399, "seasons": []int{1}}); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM media_requests WHERE media_type='tv' AND status='approved'") != 1 {
		t.Fatal("a manager's own request wasn't approved automatically")
	}
}

func TestReviewAuthorityIsRecheckedInTheWrite(t *testing.T) {
	_, s, _, _, manager, managerID := manageSetup(t)
	tx, err := s.writer.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := requestReviewAuthority(t.Context(), tx, managerID, manager); err != nil {
		t.Fatal("a manager failed the in-write check", err)
	}
	if _, err := tx.Exec("DELETE FROM admin_privileges WHERE user_uuid=?", managerID); err != nil {
		t.Fatal(err)
	}
	if err := requestReviewAuthority(t.Context(), tx, managerID, manager); err == nil {
		t.Fatal("a former manager passed the in-write check")
	}
}

func TestManagersSeeRequestNoticesOnly(t *testing.T) {
	a, s, _, _, manager, _ := manageSetup(t)
	server := seedServer(t, s)
	noticeFixture(t, s, server, "")
	inbox := inboxSnapshot(t, a, manager)
	types := []any{}
	for _, n := range inbox["notifications"].([]any) {
		types = append(types, n.(map[string]any)["notification_type"])
	}
	if !slices.Contains(types, any(noticeRequestPending)) {
		t.Fatal("a manager doesn't see the new request", types)
	}
	if slices.Contains(types, any("SERVER_NOT_SYNCED")) {
		t.Fatal("a manager sees administrators' server notices", types)
	}
}

func TestReviewListForOneTitle(t *testing.T) {
	a, s, owner, _, manager, _ := manageSetup(t)
	viewer, _ := requestMember(t, a, s, owner, "viewer", "request_series")
	if w := request(a, viewer, map[string]any{"media_type": "tv", "tmdb_id": 1399, "all_seasons": true}); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	w := apiRequest(a, "GET", "/api/admin-requests?status=all&media_type=movie&tmdb_id=603", manager, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	list := responseData(t, w)["requests"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["tmdb_id"] != float64(603) {
		t.Fatal(list)
	}
	if w := apiRequest(a, "GET", "/api/admin-requests?status=all&media_type=movie&tmdb_id=x", manager, nil, nil); w.Code != 400 {
		t.Fatal(w.Code)
	}
}

func TestManagersListServersForAnyRequest(t *testing.T) {
	a, _, _, _, manager, _ := manageSetup(t)
	// The manager can't request movies themselves, but approves movie requests.
	if w := apiRequest(a, "GET", "/api/requests/advanced?media_type=movie&is_4k=0", manager, nil, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}

// Request managers sign in like administrators: with the administrators'
// switch off they use their MUM password, not a media server login.
func TestManagersFollowTheAdministratorsSignInSwitch(t *testing.T) {
	a, s, owner, _, _, manager := manageSetup(t)
	_, member := requestMember(t, a, s, owner, "plain", "request_movies")
	activityExec(t, s, `INSERT INTO settings(key,value) VALUES('SERVICE_SIGN_IN','true'),('SERVICE_SIGN_IN_ADMINS','false') ON CONFLICT(key) DO UPDATE SET value=excluded.value`)
	if err := serviceSignInPermittedFor(t.Context(), a.store.reader, manager); !errors.Is(err, errServiceAdminPassword) {
		t.Fatal("a request manager used a media server login", err)
	}
	if err := serviceSignInPermittedFor(t.Context(), a.store.reader, member); err != nil {
		t.Fatal("a member was held to the administrators' switch", err)
	}
	p, err := loadPrincipal(t.Context(), a.store.reader, manager)
	if err != nil || !signsInAsStaff(p) {
		t.Fatal("Discord sign-in would treat a request manager as a member", err)
	}
}

// Approving an older 4K request with options still lists the 4K servers when
// new 4K requests can't be made.
func TestManagersListFourKServersWithoutADefault(t *testing.T) {
	a, _, _, _, manager, _ := manageSetup(t)
	if w := apiRequest(a, "GET", "/api/requests/advanced?media_type=movie&is_4k=1", manager, nil, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}

// View Requests holders read every request, without a MUM password, but
// can't decide or retry them.
func TestViewersReadRequestsOnly(t *testing.T) {
	a, s, owner, _, _, _ := manageSetup(t)
	viewer, _ := requestMember(t, a, s, owner, "viewer", "view_requests")
	pending := reviewList(t, a, viewer, "pending")
	if len(pending) != 1 {
		t.Fatal(pending)
	}
	if w := apiRequest(a, "GET", "/api/admin-requests/summary", viewer, nil, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	item := pending[0].(map[string]any)
	for _, decision := range []string{"approve", "decline", "retry"} {
		if w := decide(a, viewer, item["id"], decision, map[string]any{"revision": item["revision"]}); w.Code != 403 {
			t.Fatal("a viewer could", decision, w.Code)
		}
	}
	if w := apiRequest(a, "GET", "/api/admin-requests/blocklist", viewer, nil, nil); w.Code != 403 {
		t.Fatal("a viewer read the blocklist", w.Code)
	}
}

// Manage Requests includes View Requests.
func TestManageRequestsIncludesViewRequests(t *testing.T) {
	if !slices.Contains(permissionByName("manage_requests").Includes, "view_requests") {
		t.Fatal(permissionByName("manage_requests").Includes)
	}
}
