package main

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestInviteTraffic(t *testing.T) {
	a, s := testApp(t)
	admin, _ := bootstrapOwner(t, a)
	id, token, _ := prepareInvitation(t, a, admin, newProvisioningFixture(t, ""))
	path := fmt.Sprintf("/api/invitations/%d/traffic", id)
	public := "/api/public/invitations/" + token
	visitor := newUUID()
	view := func(value string, want int) {
		t.Helper()
		w := apiRequest(a, "POST", public+"/view", "", map[string]any{"visitor_id": value}, nil)
		if w.Code != want {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if w := apiRequest(a, "GET", path, "", nil, nil); w.Code != 401 {
		t.Fatal(w.Code)
	}
	for _, query := range []string{"?period=invalid", "?tz=../bad"} {
		if w := apiRequest(a, "GET", path+query, admin, nil, nil); w.Code != 400 {
			t.Fatal(w.Code)
		}
	}
	view("not-a-uuid", 400)
	req := httptest.NewRequest("POST", public+"/view", strings.NewReader(`{"visitor_id":"`+newUUID()+`"}`))
	req.Header.Set("User-Agent", "Discordbot/2.0")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	a.ServeHTTP(rec, req)
	if rec.Code != 200 || responseData(t, rec)["recorded"] != false {
		t.Fatal(rec.Code)
	}
	view(visitor, 200)
	activityExec(t, s, "UPDATE invite_views SET quarter=quarter-7200")
	view(visitor, 200)
	view(visitor, 200)
	view(newUUID(), 200)
	body := redeemBody("Alice", newUUID())
	body["visitor_id"] = visitor
	for _, want := range []int{201, 200} {
		if w := apiRequest(a, "POST", public+"/redeem", "", body, nil); w.Code != want {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	view(visitor, 410)
	w := apiRequest(a, "GET", path+"?period=24h&tz=Asia%2FKathmandu", admin, nil, nil)
	p := responseData(t, w)
	if strings.Contains(w.Body.String(), visitor) || strings.Contains(w.Body.String(), token) || p["unique_visitors"] != float64(2) || p["converted_visitors"] != float64(1) || p["returning_visitors"] != float64(1) {
		t.Fatal("invalid visitor totals")
	}
	points := p["traffic"].([]any)
	if len(points) != 24 {
		t.Fatal(len(points))
	}
	var views, visitors, started, completed float64
	for _, row := range points {
		point := row.(map[string]any)
		views += point["page_views"].(float64)
		visitors += point["unique_visitors"].(float64)
		started += point["sign_ups_started"].(float64)
		completed += point["sign_ups_completed"].(float64)
	}
	if views != 4 || visitors != 3 || started != 1 || completed != 1 {
		t.Fatal(views, visitors, started, completed)
	}
	for _, action := range []string{"archive", "purge"} {
		if w := apiRequest(a, "POST", "/api/invitations/actions", admin, map[string]any{"action": action, "ids": []int64{id}}, nil); w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		if w := apiRequest(a, "GET", path, admin, nil, nil); w.Code != 404 {
			t.Fatal(w.Code)
		}
		if action == "archive" {
			if w := apiRequest(a, "GET", path+"?include_archived=1", admin, nil, nil); w.Code != 200 {
				t.Fatal(w.Code)
			}
		}
	}
	if countRows(t, s, "SELECT count(*) FROM invite_views") != 0 {
		t.Fatal("views survived permanent deletion")
	}
}

func TestInvitePeriods(t *testing.T) {
	zone, err := time.LoadLocation("America/Denver")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 3, 9, 8, 0, 0, 0, zone)
	_, days := invitePeriods("7d", now, now, zone)
	if len(days) != 7 || days[6]-days[5] != 23*3600 {
		t.Fatal(days)
	}
	interval, months := invitePeriods("all", now, now.AddDate(0, -3, 0), zone)
	if interval != "month" || len(months) != 4 {
		t.Fatal(interval, months)
	}
}
