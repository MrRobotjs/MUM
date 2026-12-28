package main

import (
	"database/sql"
	"net/http"
	"testing"
)

func topicViews(t *testing.T, a *App, token string) map[string]map[string]any {
	t.Helper()
	w := apiRequest(a, "GET", "/api/account/notification-settings", token, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	out := map[string]map[string]any{}
	for _, raw := range responseData(t, w)["topics"].([]any) {
		topic := raw.(map[string]any)
		out[topic["id"].(string)] = topic
	}
	return out
}

func choose(a *App, token, topic string, inMUM, onDevices bool) int {
	return apiRequest(a, "PUT", "/api/account/notification-settings", token, map[string]any{"topics": []any{map[string]any{"id": topic, "in_mum": inMUM, "on_devices": onDevices}}}, nil).Code
}

func TestNotificationTopicsFollowTheRole(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies")
	reviewer, _ := requestMember(t, a, s, owner, "reviewer", "review_requests")
	administrator, _ := requestMember(t, a, s, owner, "helper", "admin")

	mine := topicViews(t, a, member)
	if len(mine) != 5 || mine["sign_in_security"]["always_in_mum"] != true || mine["request_available"] == nil || mine["request_pending"] != nil || mine["server_status"] != nil {
		t.Fatal(mine)
	}
	reviews := topicViews(t, a, reviewer)
	if reviews["request_pending"] == nil || reviews["request_failed"] == nil || reviews["issue_opened"] != nil || reviews["invitation_used"] != nil {
		t.Fatal(reviews)
	}
	// Expired accounts are only announced to the owner.
	if own, helper := topicViews(t, a, owner), topicViews(t, a, administrator); own["expired_accounts"] == nil || helper["expired_accounts"] != nil || helper["server_status"] == nil || helper["plans"] != nil {
		t.Fatal(own, helper)
	}
	activityExec(t, s, "UPDATE subscription_settings SET enabled=1")
	if plan := topicViews(t, a, member)["your_plan"]; plan["always_in_mum"] != true || plan["in_mum"] != true {
		t.Fatal(plan)
	}
	for name, code := range map[string]int{
		"another role's topic": choose(a, member, "server_status", true, true),
		"unknown topic":        choose(a, member, "nothing", true, true),
		"always in MUM":        choose(a, member, "your_plan", false, true),
		"nothing to change":    apiRequest(a, "PUT", "/api/account/notification-settings", member, map[string]any{}, nil).Code,
	} {
		if code != 400 {
			t.Error(name, code)
		}
	}
	if countRows(t, s, "SELECT count(*) FROM notification_choices") != 0 {
		t.Fatal("a refused change was saved")
	}
	if code := choose(a, member, "your_plan", true, false); code != 200 || topicViews(t, a, member)["your_plan"]["on_devices"] != false {
		t.Fatal(code)
	}
}

func TestNotificationChoicesApplyToTheBell(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	server := seedServer(t, s)
	down := func(online bool) {
		if err := s.write(t.Context(), func(tx *sql.Tx) error { return queueServerNotice(t.Context(), tx, server, online) }); err != nil {
			t.Fatal(err)
		}
	}
	down(false)
	if got := notices(t, a, owner, noticeServerDown); len(got) != 0 {
		t.Fatal("server notices are listed without being asked for", got)
	}
	before := inboxSnapshot(t, a, owner)["inbox_revision"]
	if code := choose(a, owner, "server_status", true, true); code != 200 {
		t.Fatal(code)
	}
	if inboxSnapshot(t, a, owner)["inbox_revision"] == before {
		t.Fatal("open pages aren't told that the list changed")
	}
	got := notices(t, a, owner, noticeServerDown)
	if len(got) != 1 || got[0]["title"] != "Server down" || got[0]["link"] != "/admin/servers" || got[0]["read"] != false {
		t.Fatal(got)
	}
	down(true)
	if got := notices(t, a, owner, noticeServerDown); got[0]["resolved"] != true {
		t.Fatal("a server that is back is still down", got)
	}
	if got := notices(t, a, owner, noticeServerUp); len(got) != 1 || got[0]["title"] != "Server back up" {
		t.Fatal(got)
	}
	down(false)
	if got := notices(t, a, owner, noticeServerDown); len(got) != 1 || got[0]["resolved"] != false {
		t.Fatal(got)
	}
}

func TestRequestSwitchBecomesTopicChoices(t *testing.T) {
	s := storeBefore(t, "122", `
INSERT INTO identities(uuid,kind) VALUES('owner-1','owner'),('member-1','local');
INSERT INTO user_accounts(uuid,kind,local_username,password_hash,created_at,updated_at,request_notifications) VALUES('owner-1','owner','owner','h','2026','2026',1),('member-1','local','member','h','2026','2026',0);
INSERT INTO media_servers(id,server_nickname,service_type,url) VALUES(1,'Plex','plex','http://fixture.invalid');
INSERT INTO admin_notifications(id,notification_type,audience,server_id) VALUES(5,'SERVER_NOT_SYNCED','administrators',1);
INSERT INTO admin_notification_receipts(user_uuid,notification_id,is_read) VALUES('owner-1',5,1);`)
	if countRows(t, s, "SELECT count(*) FROM notification_choices WHERE user_uuid='member-1' AND in_mum=0 AND on_devices=0") != 8 || countRows(t, s, "SELECT count(*) FROM notification_choices") != 8 {
		t.Fatal("the switch wasn't carried over")
	}
	known := map[string]bool{}
	for _, topic := range notificationTopics {
		known[topic.ID] = true
	}
	rows, err := s.reader.Query("SELECT topic FROM notification_choices")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var topic string
		if rows.Scan(&topic) != nil || !known[topic] {
			t.Error("unknown topic", topic)
		}
	}
	if countRows(t, s, "SELECT count(*) FROM admin_notification_receipts WHERE user_uuid='owner-1' AND notification_id=5 AND is_read=1") != 1 {
		t.Fatal("receipts were lost")
	}
}

func deviceBody(t *testing.T, name string) (map[string]any, *testDevice) {
	t.Helper()
	d := newTestDevice(t)
	return map[string]any{"endpoint": "https://web.push.apple.com/" + name, "p256dh": d.public, "auth": d.auth}, d
}

func addDevice(t *testing.T, a *App, token, name string) *testDevice {
	t.Helper()
	body, d := deviceBody(t, name)
	if w := apiRequest(a, "POST", "/api/account/notification-devices", token, body, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	return d
}

func TestNotificationDevicesBelongToASignIn(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	member, _ := requestMember(t, a, s, owner, "member")
	bad, _ := deviceBody(t, "x")
	bad["endpoint"] = "https://127.0.0.1/steal"
	if w := apiRequest(a, "POST", "/api/account/notification-devices", member, bad, nil); w.Code != 400 {
		t.Fatal("an address outside the push services was accepted", w.Code)
	}
	addDevice(t, a, owner, "shared")
	addDevice(t, a, owner, "shared") // still in use, not another device
	// Someone else signing in on the browser takes it over.
	addDevice(t, a, member, "shared")
	if countRows(t, s, "SELECT count(*) FROM notification_devices d JOIN user_accounts u ON u.uuid=d.user_uuid WHERE u.local_username='member'") != 1 || countRows(t, s, "SELECT count(*) FROM notification_devices") != 1 {
		t.Fatal("a browser belongs to two people")
	}
	view := responseData(t, apiRequest(a, "GET", "/api/account/notification-settings", member, nil, nil))
	device := view["devices"].([]any)[0].(map[string]any)
	if device["this_device"] != true || view["device_key"] == "" || device["endpoint"] != nil {
		t.Fatal(view)
	}
	id := itoa(int64(device["id"].(float64)))
	if w := apiRequest(a, "DELETE", "/api/account/notification-devices/"+id, owner, nil, nil); w.Code != 404 {
		t.Fatal("someone removed another person's device", w.Code)
	}
	if w := apiRequest(a, "DELETE", "/api/account/notification-devices/"+id, member, nil, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}

	// The open page there doesn't bring a removed device back; turning it on does.
	again, _ := deviceBody(t, "shared")
	again["renew"] = true
	if w := apiRequest(a, "POST", "/api/account/notification-devices", member, again, nil); w.Code != 409 {
		t.Fatal("a removed device came back", w.Code)
	}
	delete(again, "renew")
	if w := apiRequest(a, "POST", "/api/account/notification-devices", member, again, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}

	// A sign-in that ran out keeps the device; signing out ends it.
	addDevice(t, a, member, "phone")
	activityExec(t, s, "UPDATE app_sessions SET refresh_expires_at='2020-01-01T00:00:00Z' WHERE id=(SELECT session_id FROM notification_devices)")
	activityExec(t, s, "DELETE FROM app_sessions WHERE refresh_expires_at<'2021'")
	if countRows(t, s, "SELECT count(*) FROM notification_devices") != 1 {
		t.Fatal("a sign-in that ran out turned notifications off")
	}
	target := ""
	if err := s.reader.QueryRow("SELECT user_uuid FROM notification_devices").Scan(&target); err != nil {
		t.Fatal(err)
	}
	if w := apiRequest(a, "POST", "/api/users/"+target+"/sessions/sign-out", owner, nil, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM notification_devices") != 0 {
		t.Fatal("signing someone out everywhere left a device on")
	}
	addDevice(t, a, owner, "laptop")
	if w := apiRequest(a, "POST", "/api/auth/logout", owner, nil, nil); w.Code >= 300 {
		t.Fatal(w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM notification_devices") != 0 {
		t.Fatal("signing out left the device on")
	}
}

func TestAnAccountKeepsItsNewestDevices(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	addDevice(t, a, owner, "first")
	activityExec(t, s, `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<25)
	 INSERT INTO notification_devices(user_uuid,session_id,endpoint,public_key,auth_secret,created_at,last_used_at) SELECT d.user_uuid,'old-'||i,'https://web.push.apple.com/old-'||i,d.public_key,d.auth_secret,'2026-01-01','2026-01-'||printf('%02d',i) FROM n,notification_devices d`)
	addDevice(t, a, owner, "second")
	if countRows(t, s, "SELECT count(*) FROM notification_devices") != notificationDeviceLimit || countRows(t, s, "SELECT count(*) FROM notification_devices WHERE endpoint LIKE '%/second' OR endpoint LIKE '%/old-25'") != 2 {
		t.Fatal("the wrong devices were kept")
	}
}

func TestDeviceTestMessage(t *testing.T) {
	a, s := testApp(t)
	a.newDeviceWait = 0
	owner, _ := bootstrapOwner(t, a)
	push := newTestPush(a)
	try := func() int {
		return apiRequest(a, "POST", "/api/account/notification-devices/test", owner, nil, nil).Code
	}
	if code := try(); code != 409 {
		t.Fatal("a test without a device", code)
	}
	d := addDevice(t, a, owner, "phone")
	if code := try(); code != 200 {
		t.Fatal(code)
	}
	if got := d.open(t, push.take()[0]); got.Body != "Notifications work on this device." || got.URL != notificationSettingsLink {
		t.Fatal(got)
	}
	push.answer = http.StatusForbidden
	if code := try(); code != 502 {
		t.Fatal("a refused message", code)
	}
	// Its push service doesn't know the new address yet.
	push.answer = http.StatusGone
	push.take()
	if code := try(); code != 502 || len(push.take()) != 1+newDeviceTestRetries {
		t.Fatal("a new device wasn't tried again", code)
	}
	activityExec(t, s, "UPDATE notification_devices SET created_at='2026-01-01T00:00:00Z'")
	if code := try(); code != 409 {
		t.Fatal("a device that is gone", code)
	}
	// Its browser may still hold the address that no longer works.
	body, _ := deviceBody(t, "phone")
	body["renew"] = true
	if w := apiRequest(a, "POST", "/api/account/notification-devices", owner, body, nil); w.Code != 410 {
		t.Fatal("an address that no longer works came back", w.Code)
	}
	if countRows(t, s, "SELECT count(*) FROM notification_devices") != 0 {
		t.Fatal("a device that is gone is kept")
	}
	if code := try(); code != 429 {
		t.Fatal("tests aren't limited", code)
	}
}
