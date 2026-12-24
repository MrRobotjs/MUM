package main

import (
	"database/sql"
	"strings"
	"testing"
	"time"
)

// notices returns the inbox entries of one kind.
func notices(t *testing.T, a *App, token, kind string) []map[string]any {
	t.Helper()
	out := []map[string]any{}
	for _, raw := range inboxSnapshot(t, a, token)["notifications"].([]any) {
		if n := raw.(map[string]any); n["notification_type"] == kind {
			out = append(out, n)
		}
	}
	return out
}

func TestRequestNoticesFollowTheRequest(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies")
	follower, _ := requestMember(t, a, s, owner, "follower", "request_movies")

	if w := request(a, member, movieRequest); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	pending := notices(t, a, owner, noticeRequestPending)
	if len(pending) != 1 || pending[0]["read"] != false || pending[0]["link"] != "/requests" ||
		!strings.Contains(pending[0]["message"].(string), `member asked for "The Matrix" (1999)`) {
		t.Fatal(pending)
	}
	// Members read their own inbox, which never holds administrators' notices.
	if own := inboxSnapshot(t, a, member); own["total"] != float64(0) {
		t.Fatal("a member sees administrators' notices", own)
	}
	if w := apiRequest(a, "POST", "/api/notifications/state", member, inboxBody(inboxSnapshot(t, a, member), "read", int64(pending[0]["id"].(float64))), nil); w.Code != 403 {
		t.Fatal("a member changed an administrators' notice", w.Code)
	}
	// Following an open request doesn't notify again.
	if w := follow(a, follower, movieRequest); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM admin_notifications WHERE notification_type='REQUEST_PENDING'") != 1 {
		t.Fatal("following notified administrators again")
	}

	view := reviewList(t, a, owner, "pending")[0].(map[string]any)
	if w := decide(a, owner, view["id"], "approve", map[string]any{"revision": view["revision"]}); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if pending := notices(t, a, owner, noticeRequestPending); pending[0]["read"] != true || pending[0]["resolved"] != true {
		t.Fatal("the pending notice stayed open after the decision", pending)
	}
	for _, token := range []string{member, follower} {
		approved := notices(t, a, token, noticeRequestApproved)
		if len(approved) != 1 || approved[0]["read"] != false || approved[0]["link"] != "/discover/movie/603" || approved[0]["title"] != "Request approved" {
			t.Fatal(approved)
		}
	}
	// A member marks their own notice read.
	snapshot := inboxSnapshot(t, a, member)
	approved := notices(t, a, member, noticeRequestApproved)[0]
	if w := apiRequest(a, "POST", "/api/notifications/state", member, inboxBody(snapshot, "read", int64(approved["id"].(float64))), nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if inboxSnapshot(t, a, member)["unread_count"] != float64(0) || inboxSnapshot(t, a, follower)["unread_count"] != float64(1) {
		t.Fatal("receipts are not per account")
	}

	// The hand-off fails: administrators hear about it.
	failHandoffNow(t, a, int64(view["id"].(float64)))
	failed := notices(t, a, owner, noticeRequestFailed)
	if len(failed) != 1 || failed[0]["read"] != false || failed[0]["link"] != "/requests" {
		t.Fatal(failed)
	}
	id := int64(view["id"].(float64))
	ownerSnapshot := inboxSnapshot(t, a, owner)
	apiRequest(a, "POST", "/api/notifications/state", owner, inboxBody(ownerSnapshot, "read", int64(failed[0]["id"].(float64))), nil)
	failedView := reviewList(t, a, owner, "failed")[0].(map[string]any)
	if w := apiRequest(a, "POST", "/api/admin-requests/"+itoa(id)+"/retry", owner, map[string]any{"revision": failedView["revision"]}, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	// Failing again brings back one unread notice.
	failHandoffNow(t, a, id)
	if failed := notices(t, a, owner, noticeRequestFailed); len(failed) != 1 || failed[0]["read"] != false {
		t.Fatal("a second failure is not unread", failed)
	}

	// The follower turns request notices off; the movie arrives anyway.
	if w := apiRequest(a, "PUT", "/api/account/request-notifications", follower, map[string]any{"enabled": false}, nil); w.Code != 200 || responseData(t, w)["enabled"] != false {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := apiRequest(a, "GET", "/api/account/request-notifications", follower, nil, nil); responseData(t, w)["enabled"] != false {
		t.Fatal("setting not kept")
	}
	if inboxSnapshot(t, a, follower)["total"] != float64(0) {
		t.Fatal("request notices shown with them turned off")
	}
	catalogueTitle(t, s, "movie", 603, nil)
	checkRequests(t, a)
	available := notices(t, a, member, noticeRequestAvailable)
	if len(available) != 1 || available[0]["message"] != `"The Matrix" (1999) is ready to watch.` {
		t.Fatal(available)
	}
	if countRows(t, s, "SELECT count(*) FROM admin_notifications WHERE notification_type='REQUEST_AVAILABLE'") != 1 {
		t.Fatal("an account that turned notices off was notified")
	}
	if failed := notices(t, a, owner, noticeRequestFailed); failed[0]["resolved"] != true {
		t.Fatal("the failure notice stayed open after the movie arrived", failed)
	}
}

func TestDeclinedAndCancelledRequestNotices(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies")

	// A cancelled request takes its pending notice with it.
	created := responseData(t, request(a, member, movieRequest))["requests"].([]any)[0].(map[string]any)
	if w := apiRequest(a, "DELETE", "/api/requests/"+itoa(int64(created["id"].(float64))), member, nil, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if n := countRows(t, s, "SELECT count(*) FROM admin_notifications"); n != 0 {
		t.Fatal("a cancelled request left notices", n)
	}

	request(a, member, movieRequest)
	view := reviewList(t, a, owner, "pending")[0].(map[string]any)
	if w := decide(a, owner, view["id"], "decline", map[string]any{"revision": view["revision"], "reason": "Not this month"}); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	declined := notices(t, a, member, noticeRequestDeclined)
	if len(declined) != 1 || declined[0]["message"] != `"The Matrix" (1999) was declined: Not this month` {
		t.Fatal(declined)
	}
	if w := apiRequest(a, "PUT", "/api/account/request-notifications", member, map[string]any{"enabled": "no"}, nil); w.Code != 400 {
		t.Fatal("invalid setting accepted", w.Code)
	}
}

func TestEveryAccountMayWatchOnlyItsOwnInbox(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	member, memberUUID := requestMember(t, a, s, owner, "member")
	p, _ := s.Authenticate(t.Context(), member)
	ownerP, _ := s.Authenticate(t.Context(), owner)
	if !a.hub.canSubscribe(t.Context(), p, "notifications."+memberUUID) || a.hub.canSubscribe(t.Context(), p, "notifications."+ownerP.UUID) {
		t.Fatal("inbox channel scope")
	}
	// Shared notices change no counter a member watches.
	before, _ := readNotificationSignal(t.Context(), s.reader, memberUUID, false)
	noticeFixture(t, s, seedServer(t, s), "")
	if after, _ := readNotificationSignal(t.Context(), s.reader, memberUUID, false); after != before {
		t.Fatal("a member is told about administrators' notices")
	}
}

func TestNotificationMigrationKeepsReceiptsAndTriggers(t *testing.T) {
	s := storeBefore(t, "033", `
INSERT INTO identities(uuid,kind) VALUES('owner-1','owner');
INSERT INTO user_accounts(uuid,kind,local_username,password_hash,created_at,updated_at) VALUES('owner-1','owner','owner','h','2026','2026');
INSERT INTO media_servers(id,server_nickname,service_type,url) VALUES(1,'Plex','plex','http://fixture.invalid');
INSERT INTO admin_notifications(id,notification_type,audience,server_id) VALUES(5,'SERVER_NOT_SYNCED','administrators',1);
INSERT INTO admin_notification_receipts(user_uuid,notification_id,is_read) VALUES('owner-1',5,1);`)
	if countRows(t, s, "SELECT count(*) FROM admin_notification_receipts WHERE user_uuid='owner-1' AND notification_id=5 AND is_read=1") != 1 {
		t.Fatal("receipts were lost")
	}
	if countRows(t, s, "SELECT count(*) FROM sqlite_master WHERE type='trigger' AND name IN ('admin_access_started_password','service_account_roles_move','admin_notice_signal_insert')") != 3 {
		t.Fatal("triggers missing")
	}
	if countRows(t, s, "SELECT count(*) FROM user_accounts WHERE request_notifications=1") != 1 {
		t.Fatal("request notices are not on by default")
	}
}

// failHandoffNow fails a request's hand-off where it stands, as a remote
// error would.
func failHandoffNow(t *testing.T, a *App, request int64) {
	t.Helper()
	err := a.store.write(t.Context(), func(tx *sql.Tx) error {
		var stage string
		if err := tx.QueryRow("SELECT stage FROM request_handoffs WHERE request_id=?", request).Scan(&stage); err != nil {
			return err
		}
		return failHandoff(t.Context(), tx, request, stage, handoffNoApp, time.Now())
	})
	if err != nil {
		t.Fatal(err)
	}
}
