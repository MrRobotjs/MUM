package main

import (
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
	for _, name := range []string{"manage_requests", "request_advanced", "auto_approve_movies", "auto_approve_series"} {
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
	a, _, _, member, manager, _ := manageSetup(t)
	if w := request(a, member, map[string]any{"media_type": "tv", "tmdb_id": 1399, "all_seasons": true}); w.Code != 403 && w.Code != 201 {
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
	if w := apiRequest(a, "GET", "/api/requests/options?media_type=movie&is_4k=0", manager, nil, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}
