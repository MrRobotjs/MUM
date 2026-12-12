package main

import (
	"testing"
	"time"
)

func TestKeepSearchingScheduledValues(t *testing.T) {
	rules := []arrSearchScheduleRule{
		{Minute: 480, Action: "enable"},
		{Minute: 1200, Action: "disable"},
		{Minute: 600, Action: "limit", Limit: 12},
		{Minute: 1320, Action: "limit", Limit: 4},
	}
	for _, tc := range []struct {
		hour    int
		enabled bool
		limit   int
	}{
		{7, false, 4}, {8, true, 4}, {12, true, 12}, {21, false, 12}, {23, false, 4},
	} {
		enabled, limit := scheduledArrValues(rules, time.Date(2026, 1, 1, tc.hour, 0, 0, 0, time.UTC), true, 20)
		if enabled != tc.enabled || limit != tc.limit {
			t.Fatalf("hour %d: got %v, %d", tc.hour, enabled, limit)
		}
	}
}

func TestKeepSearchingSchedulePersistsAndControlsClaims(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	f := newWantedFixture(t, "Radarr")
	id := keepSearchingServer(t, a, token, f, "radarr")
	path := "/api/arr-servers/" + itoa(id) + "/keep-searching"
	rules := []map[string]any{{"minute": 0, "action": "disable", "limit": 0}, {"minute": 480, "action": "enable", "limit": 0}, {"minute": 0, "action": "limit", "limit": 3}}
	w := apiRequest(a, "PUT", path, token, searchSettings(0, map[string]any{"schedule": rules}), nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	w = apiRequest(a, "GET", "/api/arr-servers/keep-searching", token, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	row := responseData(t, w)["servers"].([]any)[0].(map[string]any)
	if len(row["schedule"].([]any)) != 3 {
		t.Fatal(row)
	}
	invalid := []map[string]any{{"minute": 0, "action": "limit", "limit": 0}}
	if w := apiRequest(a, "PUT", path, token, searchSettings(1, map[string]any{"schedule": invalid}), nil); w.Code != 400 {
		t.Fatal("invalid schedule accepted", w.Code, w.Body.String())
	}
	if w := apiRequest(a, "PUT", path, "", searchSettings(1, map[string]any{"schedule": rules}), nil); w.Code != 401 {
		t.Fatal("anonymous schedule accepted", w.Code)
	}
	start := time.Date(2030, 1, 1, 7, 0, 0, 0, time.Local)
	activityExec(t, s, "UPDATE arr_search_settings SET next_run_at=? WHERE server_id=?", utcTimestamp(start), id)
	job, err := a.claimArrSearch(t.Context(), start)
	if err != nil || job != nil {
		t.Fatal("disabled schedule claimed", job, err)
	}
	job, err = a.claimArrSearch(t.Context(), start.Add(time.Hour))
	if err != nil || job == nil || job.Budget != 3 {
		t.Fatal("scheduled claim", job, err)
	}
	if err := a.finishArrSearch(t.Context(), job, arrSearchOutcome{Code: "nothing_to_search"}, start.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	activityExec(t, s, "UPDATE arr_search_settings SET run_state='running',runner_id='old-process' WHERE server_id=?", id)
	if err := a.recoverArrSearch(t.Context()); err != nil {
		t.Fatal(err)
	}
	job, err = a.claimArrSearch(t.Context(), start.Add(24*time.Hour))
	if err != nil || job != nil {
		t.Fatal("recovered run ignored disabled schedule", job, err)
	}
}

func TestKeepSearchingScheduleMigrationPreservesSettings(t *testing.T) {
	s := storeBefore(t, "058", `INSERT INTO arr_servers(id,kind,name,url,api_key,is_default,enabled,quality_profile_id,root_folder,tags,minimum_availability,version,created_at,updated_at)
	 VALUES(17,'radarr','Main','http://radarr','key',1,1,4,'/movies','[]','released','5.14','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z');
	 INSERT INTO arr_search_settings(server_id,enabled,interval_minutes,hourly_cap,revision,updated_at) VALUES(17,1,30,12,7,'2026-01-01T00:00:00Z');`)
	var enabled, interval, cap, revision int
	var schedule string
	if err := s.reader.QueryRow("SELECT enabled,interval_minutes,hourly_cap,revision,schedule FROM arr_search_settings WHERE server_id=17").Scan(&enabled, &interval, &cap, &revision, &schedule); err != nil || enabled != 1 || interval != 30 || cap != 12 || revision != 7 || schedule != "[]" {
		t.Fatal(enabled, interval, cap, revision, schedule, err)
	}
}
