package main

import (
	"database/sql"
	"strings"
	"testing"
	"time"
)

// ageNotices moves the notices the condition names into the past.
func ageNotices(t *testing.T, s *Store, days int, where string, args ...any) {
	t.Helper()
	at := utcTimestamp(time.Now().AddDate(0, 0, -days))
	if _, err := s.writer.Exec("UPDATE admin_notifications SET occurred_at=? WHERE "+where, append([]any{at}, args...)...); err != nil {
		t.Fatal(err)
	}
}

func TestNotificationsAreListedForThirtyDaysAndThenDeleted(t *testing.T) {
	a, s, _, delegate, user := roleReadFixture(t)
	server := seedServer(t, s)
	recent, old := noticeFixture(t, s, server, user), noticeFixture(t, s, server, user)
	ageNotices(t, s, 29, "id=?", recent)
	ageNotices(t, s, 31, "id=?", old)
	inbox := inboxSnapshot(t, a, delegate)
	if inbox["total"] != float64(1) || inbox["unread_count"] != float64(1) || inbox["notifications"].([]any)[0].(map[string]any)["id"] != float64(recent) {
		t.Fatal(inbox)
	}
	if w := apiRequest(a, "POST", "/api/notifications/state", delegate, inboxBody(inbox, "read", old), nil); w.Code != 404 {
		t.Fatal("a notice past its time could still be changed", w.Code)
	}
	if err := a.pruneNotifications(t.Context()); err != nil {
		t.Fatal(err)
	}
	if countRows(t, s, "SELECT count(*) FROM admin_notifications WHERE id=?", old) != 0 || countRows(t, s, "SELECT count(*) FROM admin_notifications WHERE id=?", recent) != 1 {
		t.Fatal("the cleanup kept the old notice or deleted the recent one")
	}
}

// An expired account is announced once, however long it stays expired.
func TestCleanupNeverRepeatsAnExpiryNotice(t *testing.T) {
	a, s, owner, _, user := roleReadFixture(t)
	if _, err := s.writer.Exec("UPDATE user_accounts SET access_expires_at='2020-01-01T00:00:00Z' WHERE uuid=?", user); err != nil {
		t.Fatal(err)
	}
	if err := a.reconcileLocalExpiry(t.Context()); err != nil {
		t.Fatal(err)
	}
	const expired = "SELECT count(*) FROM admin_notifications WHERE notification_type='ACCOUNT_EXPIRED'"
	if countRows(t, s, expired) != 1 || inboxSnapshot(t, a, owner)["total"] != float64(1) {
		t.Fatal("the expiry wasn't announced")
	}
	ageNotices(t, s, 40, "notification_type='ACCOUNT_EXPIRED'")
	for range 2 {
		if err := a.pruneNotifications(t.Context()); err != nil {
			t.Fatal(err)
		}
		if err := a.reconcileLocalExpiry(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if countRows(t, s, expired) != 1 || inboxSnapshot(t, a, owner)["total"] != float64(0) {
		t.Fatal("an old expiry was announced again")
	}
	// Once it is handled, nothing needs it any more.
	if _, err := s.writer.Exec("UPDATE admin_notifications SET resolved=1"); err != nil {
		t.Fatal(err)
	}
	if err := a.pruneNotifications(t.Context()); err != nil {
		t.Fatal(err)
	}
	if countRows(t, s, expired) != 0 {
		t.Fatal("a handled expiry notice was kept")
	}
}

// Held plan endings wait for an administrator, so their notice doesn't age out.
func TestHeldPlanEndingsStayListedUntilChecked(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	if _, err := s.writer.Exec("INSERT INTO admin_notifications(notification_type,audience) VALUES('SUBSCRIPTION_ENDINGS_HELD','administrators')"); err != nil {
		t.Fatal(err)
	}
	ageNotices(t, s, 40, "1=1")
	if err := a.pruneNotifications(t.Context()); err != nil {
		t.Fatal(err)
	}
	if inboxSnapshot(t, a, owner)["unread_count"] != float64(1) {
		t.Fatal("waiting plan endings left the list")
	}
	if _, err := s.writer.Exec("UPDATE admin_notifications SET resolved=1"); err != nil {
		t.Fatal(err)
	}
	if inboxSnapshot(t, a, owner)["total"] != float64(0) {
		t.Fatal("a handled notice stayed past its time")
	}
}

func TestDismissAllAndRestore(t *testing.T) {
	a, s, owner, delegate, user := roleReadFixture(t)
	server := seedServer(t, s)
	shared := noticeFixture(t, s, server, "")
	private := noticeFixture(t, s, server, user)
	if w := apiRequest(a, "POST", "/api/notifications/state", delegate, inboxBody(inboxSnapshot(t, a, delegate), "read", shared), nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	before := inboxSnapshot(t, a, delegate)
	if w := apiRequest(a, "POST", "/api/notifications/state", delegate, inboxBody(before, "dismiss_all", shared), nil); w.Code != 400 {
		t.Fatal("dismiss_all took IDs", w.Code)
	}
	w := apiRequest(a, "POST", "/api/notifications/state", delegate, inboxBody(before, "dismiss_all"), nil)
	if w.Code != 200 || len(responseData(t, w)["notification_ids"].([]any)) != 2 {
		t.Fatal(w.Code, w.Body.String())
	}
	cleared := inboxSnapshot(t, a, delegate)
	if cleared["total"] != float64(0) || inboxSnapshot(t, a, owner)["total"] != float64(1) {
		t.Fatal("clearing missed a notice or reached another inbox", cleared)
	}
	if w := apiRequest(a, "POST", "/api/notifications/state", delegate, inboxBody(cleared, "dismiss_all"), nil); w.Code != 409 {
		t.Fatal("an empty inbox was cleared", w.Code)
	}
	// Only the caller's own dismissed notices come back, and stay as read as they were.
	other := inboxSnapshot(t, a, owner)
	for _, id := range []int64{shared, private} {
		if w := apiRequest(a, "POST", "/api/notifications/state", owner, inboxBody(other, "restore", id), nil); w.Code != 404 {
			t.Fatal("restored a notice that wasn't dismissed or isn't theirs", w.Code)
		}
	}
	if w := apiRequest(a, "POST", "/api/notifications/state", delegate, inboxBody(cleared, "restore", shared, private), nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if after := inboxSnapshot(t, a, delegate); after["total"] != float64(2) || after["unread_count"] != before["unread_count"] {
		t.Fatal(after)
	}
}

func TestNoticesAboutATitleHaveItsPoster(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies")
	if w := request(a, member, movieRequest); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, step := range []struct {
		poster sql.NullString
		want   bool
	}{{sql.NullString{String: "tmdb/w342/matrix.jpg", Valid: true}, true}, {sql.NullString{}, false}, {sql.NullString{String: "https://elsewhere.example/a.jpg", Valid: true}, false}} {
		if _, err := s.writer.Exec("UPDATE request_titles SET poster=?", step.poster); err != nil {
			t.Fatal(err)
		}
		pending := notices(t, a, owner, noticeRequestPending)
		if len(pending) != 1 || pending[0]["media_type"] != "movie" {
			t.Fatal(pending)
		}
		link, _ := pending[0]["poster_url"].(string)
		if strings.HasPrefix(link, "/api/discover/images?") != step.want || !step.want && link != "" {
			t.Fatal(step.poster, link)
		}
	}
}
