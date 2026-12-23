package main

import (
	"net/http"
	"testing"
)

// Radarr and Sonarr apps answer only at /api/arr-apps.
func TestArrAppsRoutes(t *testing.T) {
	a, _ := testApp(t)
	token, _ := bootstrapOwner(t, a)
	for _, path := range []string{"/api/arr-apps", "/api/arr-apps/health", "/api/arr-apps/keep-searching", "/api/arr-apps/keep-searching/summary", "/api/arr-apps/stuck-downloads"} {
		if w := apiRequest(a, "GET", path, token, nil, nil); w.Code != http.StatusOK {
			t.Fatal(path, w.Code, w.Body.String())
		}
	}
	for _, path := range []string{"/api/arr-servers", "/api/arr-servers/keep-searching", "/api/arr-servers/stuck-downloads"} {
		if w := apiRequest(a, "GET", path, token, nil, nil); w.Code != http.StatusNotFound {
			t.Fatal(path, w.Code)
		}
	}
}

// Renaming the tables keeps every row, the links between them and the
// trigger that starts an app's search totals.
func TestArrAppsMigrationKeepsLinks(t *testing.T) {
	s := storeBefore(t, "086", `INSERT INTO arr_servers(id,kind,name,url,api_key,is_default,enabled,quality_profile_id,root_folder,tags,minimum_availability,version,created_at,updated_at)
	 VALUES(5,'radarr','Main','http://radarr','key',1,1,4,'/movies','[]','released','5.14','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z');
	 INSERT INTO arr_search_settings(server_id,enabled,revision,updated_at) VALUES(5,1,3,'2026-01-01T00:00:00Z');
	 INSERT INTO arr_search_state(server_id,list,remote_key,searched_at) VALUES(5,'missing','m1','2026-01-01T00:00:00Z');
	 INSERT INTO arr_search_counts(server_id,hour,searches) VALUES(5,'2026-01-01T00',2);
	 INSERT INTO arr_search_runs(server_id,started_at,finished_at,missing_searched,upgrades_searched,code) VALUES(5,'2026-01-01T00:00:00Z','2026-01-01T00:01:00Z',1,0,'searched');
	 INSERT INTO arr_stuck_settings(server_id,updated_at) VALUES(5,'2026-01-01T00:00:00Z');
	 INSERT INTO arr_stuck_items(server_id,download_key,title,size_left,strikes,first_seen_at,seen_at) VALUES(5,'d1','Release',10,1,'2026-01-01T00:00:00Z','2026-01-01T00:00:00Z');
	 INSERT INTO arr_uptime_hours(server_id,hour,checks,up) VALUES(5,'2026-01-01T00',1,1);`)
	count := func(table string) int {
		var n int
		if err := s.reader.QueryRow("SELECT count(*) FROM " + table + " WHERE app_id=5").Scan(&n); err != nil {
			t.Fatal(table, err)
		}
		return n
	}
	tables := []string{"keep_searching_settings", "keep_searching_state", "keep_searching_runs", "keep_searching_totals", "stuck_downloads_settings", "stuck_downloads_items", "arr_uptime_hours"}
	for _, table := range tables {
		if n := count(table); n != 1 {
			t.Fatal(table, n)
		}
	}
	activityExec(t, s, `INSERT INTO arr_apps(id,kind,name,url,api_key,is_default,enabled,quality_profile_id,root_folder,tags,series_type,season_folders,version,created_at,updated_at)
	 VALUES(6,'sonarr','Shows','http://sonarr','key',1,1,4,'/tv','[]','standard',1,'4.0','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')`)
	var totals int
	if err := s.reader.QueryRow("SELECT count(*) FROM keep_searching_totals WHERE app_id=6").Scan(&totals); err != nil || totals != 1 {
		t.Fatal("a new app starts its totals", totals, err)
	}
	activityExec(t, s, "DELETE FROM arr_apps WHERE id=5")
	for _, table := range tables {
		if n := count(table); n != 0 {
			t.Fatal("deleting the app removes its rows", table, n)
		}
	}
}
