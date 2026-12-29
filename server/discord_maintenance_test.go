package main

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

func maintenanceBody(body map[string]any, servers []int64, reason string, ends any) map[string]any {
	body["maintenance"] = map[string]any{"enabled": true, "servers": servers, "reason": reason, "ends_at": ends}
	return body
}

func TestMaintenanceIsCheckedAndEndsByItself(t *testing.T) {
	f := newBotFixture(t)
	f.setToken(t)
	soon := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	for _, bad := range []struct {
		servers []int64
		reason  string
		ends    any
	}{
		{nil, "", nil},
		{[]int64{f.server}, strings.Repeat("ä", 201), nil},
		{[]int64{f.server}, "", "tomorrow"},
		{[]int64{f.server}, "", time.Now().Add(-time.Minute).Format(time.RFC3339)},
		{[]int64{f.server}, "", time.Now().AddDate(2, 0, 0).Format(time.RFC3339)},
	} {
		if e := f.call(t, "PUT", "", maintenanceBody(f.body(t, false, nil, nil), bad.servers, bad.reason, bad.ends), 400); e["code"] != "INVALID_DISCORD_MAINTENANCE" {
			t.Fatal(bad, e)
		}
	}
	f.call(t, "PUT", "", maintenanceBody(f.body(t, false, nil, nil), []int64{9999}, "", nil), 409)
	view := f.call(t, "PUT", "", maintenanceBody(f.body(t, false, nil, nil), []int64{f.server}, "  New \n disk ", soon.Format(time.RFC3339)), 200)["maintenance"].(map[string]any)
	ends, err := time.Parse(time.RFC3339, view["ends_at"].(string))
	if view["enabled"] != true || view["reason"] != "New disk" || err != nil || !ends.Equal(soon) || len(view["servers"].([]any)) != 1 {
		t.Fatal(view, err)
	}

	past := time.Now().Add(-time.Minute).Truncate(time.Second)
	activityExec(t, f.store, "UPDATE discord_bot_settings SET maintenance_ends_at=?", past.Unix())
	over := func(answer map[string]any) {
		t.Helper()
		if view := answer["maintenance"].(map[string]any); view["enabled"] != false || view["ends_at"] != nil || view["reason"] != "New disk" || len(view["servers"].([]any)) != 1 {
			t.Fatal(view)
		}
	}
	over(f.call(t, "GET", "", nil, 200))
	// A page opened before the end can still save its other choices.
	over(f.call(t, "PUT", "", maintenanceBody(f.body(t, true, nil, nil), []int64{f.server}, "New disk", past.UTC().Format(time.RFC3339)), 200))
}

func TestMaintenanceIsShownInsteadOfOffline(t *testing.T) {
	f := newChannelFixture(t)
	ends := time.Now().Add(time.Hour)
	at := strconv.FormatInt(ends.Unix(), 10)
	body := maintenanceBody(f.body(t, false, []int64{f.server, 901}, nil, "status"), []int64{901, 902}, "New *disk* @everyone", ends.Format(time.RFC3339))
	body["statistics_channels"] = f.channelBody(t, "one_category", []int64{f.server, 901}, nil, "status")["statistics_channels"]
	f.call(t, "PUT", "", body, 200)
	message := f.message(t)
	has(t, message, "🛠️ Attic, under maintenance", "🟢 Home", "**Attic**", `New \\*disk\\* @`+"\u200b"+"everyone", at+":R", at+":f")
	// A server that isn't shown in Discord stays unnamed.
	if strings.Contains(message, "Secret") || strings.Contains(message, "offline") {
		t.Fatal(message)
	}
	now := time.Now()
	if err := f.round(t, now); err != nil {
		t.Fatal(err)
	}
	f.shows(t, "📊 Media servers", " 🛠️ Attic: Maintenance", " 🟢 Home: Online")

	// After its end, what is still away is offline.
	activityExec(t, f.store, "UPDATE discord_bot_settings SET maintenance_ends_at=?", now.Add(-time.Second).Unix())
	message = f.message(t)
	has(t, message, "🔴 Attic, offline")
	if strings.Contains(strings.ToLower(message), "maintenance") {
		t.Fatal(message)
	}
	if err := f.round(t, now.Add(11*time.Minute)); err != nil {
		t.Fatal(err)
	}
	f.shows(t, "📊 Media servers", " 🔴 Attic: Offline", " 🟢 Home: Online")
}
