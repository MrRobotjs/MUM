package main

import (
	"strconv"
	"strings"
	"testing"
)

func TestIssueNoticesFollowTheThread(t *testing.T) {
	a, s, owner, member, id := issueSetup(t)
	thread := "/issues/" + strconv.FormatInt(id, 10)

	opened := notices(t, a, owner, noticeIssueOpened)
	if len(opened) != 1 || opened[0]["link"] != thread || opened[0]["read"] != false ||
		!strings.Contains(opened[0]["message"].(string), `member reported a problem with "The Matrix" (1999): Audio.`) {
		t.Fatal(opened)
	}
	if own := inboxSnapshot(t, a, member); own["total"] != float64(0) {
		t.Fatal("the reporter got the administrators' notice", own)
	}

	// An administrator's reply settles the new-issue notice and tells the reporter.
	reply(a, owner, id, "Looking at it")
	if opened := notices(t, a, owner, noticeIssueOpened); len(opened) != 1 || opened[0]["read"] != true {
		t.Fatal("the new-issue notice is still waiting after a reply", opened)
	}
	updated := notices(t, a, member, noticeIssueUpdated)
	if len(updated) != 1 || updated[0]["link"] != thread || !strings.Contains(updated[0]["message"].(string), `An administrator replied about your report on "The Matrix" (1999).`) {
		t.Fatal(updated)
	}

	// The reporter's reply reaches administrators.
	reply(a, member, id, "Thanks")
	if replies := notices(t, a, owner, noticeIssueReply); len(replies) != 1 || replies[0]["read"] != false || !strings.Contains(replies[0]["message"].(string), `member replied about "The Matrix" (1999).`) {
		t.Fatal(replies)
	}

	// Marking it fixed settles that and tells the reporter again, with one notice
	// that is unread again rather than a second one.
	activityExec(t, s, `INSERT INTO admin_notification_receipts(user_uuid,notification_id,is_read) SELECT recipient_uuid,id,1 FROM admin_notifications WHERE audience='recipient'`)
	if notices(t, a, member, noticeIssueUpdated)[0]["read"] != true {
		t.Fatal("the notice wasn't read")
	}
	setIssueStatus(a, owner, id, "fixed", issueThread(t, a, owner, id)["issue"].(map[string]any)["revision"])
	if replies := notices(t, a, owner, noticeIssueReply); replies[0]["read"] != true {
		t.Fatal("the reply notice is still waiting after the issue was closed", replies)
	}
	updated = notices(t, a, member, noticeIssueUpdated)
	if len(updated) != 1 || updated[0]["read"] != false || !strings.Contains(updated[0]["message"].(string), `Your report on "The Matrix" (1999) was closed as completed.`) {
		t.Fatal(updated)
	}

	// A reply on a closed issue gets its own notice.
	reply(a, member, id, "Still broken")
	if replies := notices(t, a, owner, noticeIssueReply); len(replies) != 1 || replies[0]["read"] != false {
		t.Fatal("closed issue reply did not notify administrators", replies)
	}

	// Someone who turned request notices off gets no issue notices either.
	activityExec(t, s, "UPDATE user_accounts SET request_notifications=0 WHERE local_username='member'")
	activityExec(t, s, "DELETE FROM admin_notifications WHERE audience='recipient'")
	reply(a, owner, id, "Try now")
	if n := countRows(t, s, "SELECT count(*) FROM admin_notifications WHERE notification_type=?", noticeIssueUpdated); n != 0 {
		t.Fatal("a notice went to someone who turned them off", n)
	}
}

func TestIssueReportsReachChannels(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	newWebhookFixture(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies")
	catalogueTitle(t, s, "movie", 603, nil)
	destination := createDestination(t, a, owner, map[string]any{"triggers": []map[string]any{{"trigger": noticeIssueOpened}}})
	if code, out := reportIssue(a, member, audioIssue); code != 201 {
		t.Fatal(code, out)
	}
	var body string
	if err := s.reader.QueryRow("SELECT body FROM notification_deliveries WHERE destination_id=? AND trigger=?", destination, noticeIssueOpened).Scan(&body); err != nil {
		t.Fatal("the report wasn't queued for the channel", err)
	}
	if !strings.Contains(body, "member") || !strings.Contains(body, "The Matrix") || !strings.Contains(body, "Audio") || !strings.Contains(body, "No sound") {
		t.Fatal(body)
	}

	// Channels may be seen by members, so an anonymous reporter stays unnamed;
	// an issue without a title is named by its subject.
	anonymous := map[string]any{"subject": "Buffering every evening", "kind": "playback", "message": "Stops every few minutes", "anonymous": true}
	id := newIssue(t, a, member, anonymous)
	if err := s.reader.QueryRow("SELECT body FROM notification_deliveries WHERE destination_id=? AND trigger=? ORDER BY id DESC LIMIT 1", destination, noticeIssueOpened).Scan(&body); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(body, "member") || !strings.Contains(body, "Anonymous") || !strings.Contains(body, "Buffering every evening") || !strings.Contains(body, "Playback") {
		t.Fatal(body)
	}
	// Administrators still see who it is in their inbox.
	opened := notices(t, a, owner, noticeIssueOpened)
	if opened[0]["link"] != "/issues/"+strconv.FormatInt(id, 10) || opened[0]["message"] != `member reported "Buffering every evening": Playback.` {
		t.Fatal(opened)
	}
}

func TestIssueNoticeMigrationKeepsNotices(t *testing.T) {
	s := storeBefore(t, "047", `
INSERT INTO identities(uuid,kind) VALUES('owner-1','owner');
INSERT INTO user_accounts(uuid,kind,local_username,password_hash,created_at,updated_at) VALUES('owner-1','owner','owner','h','2026','2026');
INSERT INTO request_titles(id,media_type,tmdb_id,title,created_at,updated_at) VALUES(1,'movie',603,'The Matrix','2026','2026');
INSERT INTO media_requests(id,title_id,media_type,requested_by,created_at,updated_at) VALUES(7,1,'movie','owner-1','2026','2026');
INSERT INTO admin_notifications(id,notification_type,audience,request_id) VALUES(5,'REQUEST_PENDING','administrators',7);
INSERT INTO admin_notification_receipts(user_uuid,notification_id,is_read) VALUES('owner-1',5,1);`)
	if countRows(t, s, "SELECT count(*) FROM admin_notifications WHERE id=5 AND request_id=7") != 1 {
		t.Fatal("a request notice lost its request")
	}
	if countRows(t, s, "SELECT count(*) FROM admin_notification_receipts WHERE user_uuid='owner-1' AND notification_id=5 AND is_read=1") != 1 {
		t.Fatal("receipts were lost")
	}
	if countRows(t, s, "SELECT count(*) FROM sqlite_master WHERE type='trigger' AND name IN ('admin_access_started_password','service_account_roles_move','admin_notice_signal_insert','admin_notice_insert')") != 4 {
		t.Fatal("triggers missing")
	}
}
