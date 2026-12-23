package main

import (
	"strings"
	"testing"
)

func lidarrBody(name, address, key string, revision int64) map[string]any {
	body := map[string]any{"kind": "lidarr", "name": name, "url": address, "api_key": key, "is_default": false, "enabled": true,
		"quality_profile_id": 0, "root_folder": "", "tags": []int64{}, "search_on_add": true}
	if revision > 0 {
		body["revision"] = revision
	}
	return body
}

// Lidarr answers at /api/v1 and can be saved without the settings requests
// use; it takes none until they are chosen.
func TestLidarrConnects(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	lidarr := newArrFixture(t, "Lidarr", "3.1.0.4875")

	w := apiRequest(a, "POST", "/api/arr-apps/test", token, map[string]any{"kind": "lidarr", "url": lidarr.URL, "api_key": arrFixtureKey}, nil)
	if w.Code != 200 || responseData(t, w)["version"] != "3.1.0.4875" {
		t.Fatal(w.Code, w.Body.String())
	}
	w = apiRequest(a, "POST", "/api/arr-apps", token, lidarrBody("Lidarr", lidarr.URL, arrFixtureKey, 0), nil)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	app := arrAppFromResponse(t, w)
	if app["kind"] != "lidarr" || app["is_default"] != false || app["quality_profile_id"] != 0.0 || app["root_folder"] != "" || app["minimum_availability"] != nil || app["series_type"] != nil {
		t.Fatal(app)
	}
	path := "/api/arr-apps/" + itoa(int64(app["id"].(float64)))
	w = apiRequest(a, "PUT", path, token, lidarrBody("Music", lidarr.URL, "", 1), nil)
	if w.Code != 200 || arrAppFromResponse(t, w)["name"] != "Music" {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := apiRequest(a, "PUT", path+"/requests", token, map[string]any{"revision": 2, "takes_requests": true}, nil); w.Code != 409 {
		t.Fatal("Lidarr took requests", w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM arr_apps WHERE is_default=1") != 0 {
		t.Fatal("Lidarr takes requests")
	}

	if err := a.sweepIntegrationHealth(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	if countRows(t, s, "SELECT count(*) FROM arr_uptime_hours WHERE up=1") != 1 {
		t.Fatal("the health check didn't reach Lidarr")
	}
}

func TestLidarrRefusesOtherAppsAndSettings(t *testing.T) {
	a, _ := testApp(t)
	token, _ := bootstrapOwner(t, a)
	for name, c := range map[string]struct{ app, version, want string }{
		"radarr at a lidarr address": {"Radarr", "5.14.0.9383", "No Lidarr API"},
		"old lidarr":                 {"Lidarr", "2.9.6.4552", "update to Lidarr 3 or newer"},
	} {
		f := newArrFixture(t, c.app, c.version)
		w := apiRequest(a, "POST", "/api/arr-apps/test", token, map[string]any{"kind": "lidarr", "url": f.URL, "api_key": arrFixtureKey}, nil)
		if w.Code != 502 || !strings.Contains(w.Body.String(), c.want) {
			t.Fatal(name, w.Code, w.Body.String())
		}
	}
	lidarr := newArrFixture(t, "Lidarr", "3.1.0.4875")
	for field, value := range map[string]any{"is_default": true, "is_4k": true, "tag_requests": true, "quality_profile_id": 4, "metadata_profile_id": 4, "root_folder": "/media/movies",
		"tags": []int64{2}, "minimum_availability": "released", "series_type": "standard", "season_folders": true} {
		body := lidarrBody("Lidarr", lidarr.URL, arrFixtureKey, 0)
		body[field] = value
		if w := apiRequest(a, "POST", "/api/arr-apps", token, body, nil); w.Code != 400 {
			t.Fatal(field, w.Code, w.Body.String())
		}
	}
	if lidarr.hits.Load() != 0 {
		t.Fatal("a refused save contacted Lidarr")
	}
}

// Adding Lidarr rebuilds the apps table: every app and everything that
// points at it stays.
func TestLidarrMigrationKeepsApps(t *testing.T) {
	s := storeBefore(t, "095", `INSERT INTO arr_apps(id,kind,name,url,api_key,is_default,enabled,quality_profile_id,root_folder,tags,minimum_availability,is_4k,tag_requests,link_url,version,revision,created_at,updated_at)
	 VALUES(5,'radarr','Main','http://radarr','key',1,1,4,'/movies','[2]','released',1,1,'http://link','5.14',7,'2026-01-01T00:00:00Z','2026-01-02T00:00:00Z');
	 INSERT INTO keep_searching_settings(app_id,enabled,revision,updated_at) VALUES(5,1,3,'2026-01-01T00:00:00Z');
	 INSERT INTO keep_searching_state(app_id,list,remote_key,searched_at) VALUES(5,'missing','m1','2026-01-01T00:00:00Z');
	 UPDATE keep_searching_totals SET missing_total=9 WHERE app_id=5;
	 INSERT INTO stuck_downloads_settings(app_id,updated_at) VALUES(5,'2026-01-01T00:00:00Z');
	 INSERT INTO arr_uptime_hours(app_id,hour,checks,up) VALUES(5,'2026-01-01T00',1,1);`)
	var kept string
	if err := s.reader.QueryRow(`SELECT kind||name||url||api_key||is_default||enabled||quality_profile_id||root_folder||tags||minimum_availability||is_4k||tag_requests||link_url||version||revision||created_at||updated_at FROM arr_apps WHERE id=5`).Scan(&kept); err != nil ||
		kept != "radarrMainhttp://radarrkey114/movies[2]released11http://link5.1472026-01-01T00:00:00Z2026-01-02T00:00:00Z" {
		t.Fatal(kept, err)
	}
	tables := []string{"keep_searching_settings", "keep_searching_state", "keep_searching_totals", "stuck_downloads_settings", "arr_uptime_hours"}
	for _, table := range tables {
		if n := countRows(t, s, "SELECT count(*) FROM "+table+" WHERE app_id=5"); n != 1 {
			t.Fatal(table, n)
		}
	}
	if countRows(t, s, "SELECT count(*) FROM keep_searching_totals WHERE app_id=5 AND missing_total=9") != 1 {
		t.Fatal("the totals started over")
	}
	activityExec(t, s, `INSERT INTO arr_apps(id,kind,name,url,api_key,version,created_at,updated_at) VALUES(6,'lidarr','Music','http://lidarr','key','3.1','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')`)
	if countRows(t, s, "SELECT count(*) FROM keep_searching_totals WHERE app_id=6") != 1 {
		t.Fatal("a new app starts its totals")
	}
	for _, statement := range []string{
		`INSERT INTO arr_apps(kind,name,url,api_key,minimum_availability,version,created_at,updated_at) VALUES('radarr','No profile','http://r','key','released','5','x','x')`,
		`INSERT INTO arr_apps(kind,name,url,api_key,is_default,is_4k,quality_profile_id,root_folder,minimum_availability,version,created_at,updated_at) VALUES('radarr','Second default','http://r','key',1,1,4,'/m','released','5','x','x')`,
	} {
		if _, err := s.writer.Exec(statement); err == nil {
			t.Fatal("saved", statement)
		}
	}
	if err := s.CheckIntegrity(t.Context()); err != nil {
		t.Fatal(err)
	}
	activityExec(t, s, "DELETE FROM arr_apps WHERE id=5")
	for _, table := range tables {
		if n := countRows(t, s, "SELECT count(*) FROM "+table+" WHERE app_id=5"); n != 0 {
			t.Fatal("deleting the app removes its rows", table, n)
		}
	}
}
