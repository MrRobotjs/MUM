package main

import (
	"slices"
	"strings"
	"testing"
)

func TestArrAppsKeepOneRequestAppPerQuality(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	radarr := newArrFixture(t, "Radarr", "5.14.0.9383")

	w := apiRequest(a, "POST", "/api/arr-apps", token, radarrBody("Movies", radarr.URL, arrFixtureKey, 0, true), nil)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	standard := arrAppFromResponse(t, w)
	if standard["is_4k"] != false || standard["tag_requests"] != false || standard["link_url"] != "" {
		t.Fatal("new fields default off", standard)
	}

	// A 4K app taking requests leaves the standard one taking them.
	body := radarrBody("Movies 4K", radarr.URL, arrFixtureKey, 0, true)
	body["is_4k"], body["tag_requests"], body["link_url"] = true, true, "https://radarr.example.com/"
	w = apiRequest(a, "POST", "/api/arr-apps", token, body, nil)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	fourK := arrAppFromResponse(t, w)
	if fourK["is_4k"] != true || fourK["is_default"] != true || fourK["tag_requests"] != true || fourK["link_url"] != "https://radarr.example.com" {
		t.Fatal(fourK)
	}
	if countRows(t, s, "SELECT count(*) FROM arr_apps WHERE is_default=1 AND is_4k=0") != 1 || countRows(t, s, "SELECT count(*) FROM arr_apps WHERE is_default=1 AND is_4k=1") != 1 {
		t.Fatal("each quality keeps its own default")
	}

	// An app added without taking requests stays that way.
	spare := radarrBody("Movies spare", radarr.URL, arrFixtureKey, 0, false)
	spare["is_4k"] = true
	w = apiRequest(a, "POST", "/api/arr-apps", token, spare, nil)
	if w.Code != 201 || arrAppFromResponse(t, w)["is_default"] != false {
		t.Fatal(w.Code, w.Body.String())
	}

	// Turning the 4K app back into a standard one that doesn't take requests
	// leaves the standard one where it was.
	body = radarrBody("Movies 4K", radarr.URL, "", int64(fourK["revision"].(float64)), false)
	w = apiRequest(a, "PUT", "/api/arr-apps/"+itoa(int64(fourK["id"].(float64))), token, body, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var defaultName string
	if err := s.reader.QueryRow("SELECT name FROM arr_apps WHERE is_default=1").Scan(&defaultName); err != nil || defaultName != "Movies" || countRows(t, s, "SELECT count(*) FROM arr_apps WHERE is_default=1") != 1 {
		t.Fatal(defaultName, err)
	}

	for _, link := range []string{"ftp://radarr", "https://user:pass@radarr", "radarr.local", "https://radarr/?q=1", strings.Repeat("a", 600)} {
		body := radarrBody("Bad link", radarr.URL, arrFixtureKey, 0, false)
		body["link_url"] = link
		if w := apiRequest(a, "POST", "/api/arr-apps", token, body, nil); w.Code != 400 {
			t.Fatal(link, w.Code)
		}
	}
}

func TestStandardRequestsSkipThe4KServer(t *testing.T) {
	a, _, owner, f, _ := handoffSetup(t, "radarr")
	uhd := newArrLibraryFixture(t, "Radarr")
	body := radarrBody("UHD", uhd.URL, arrFixtureKey, 0, true)
	body["root_folder"], body["is_4k"] = "/media", true
	if w := apiRequest(a, "POST", "/api/arr-apps", owner, body, nil); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	runHandoff(t, a)
	if writes, _ := uhd.sent(); len(writes) != 0 {
		t.Fatal("a standard request went to the 4K server", writes)
	}
	if writes, _ := f.sent(); len(writes) != 1 || writes[0] != "POST /api/v3/movie" {
		t.Fatal(writes)
	}
}

func TestTaggedRequestsCarryTheRequestersName(t *testing.T) {
	a, s, owner, f, id := handoffSetup(t, "radarr")
	var serverID, revision int64
	if err := s.reader.QueryRow("SELECT id,revision FROM arr_apps").Scan(&serverID, &revision); err != nil {
		t.Fatal(err)
	}
	body := radarrBody("Main", f.URL, "", revision, true)
	body["root_folder"], body["tag_requests"] = "/media", true
	if w := apiRequest(a, "PUT", "/api/arr-apps/"+itoa(serverID), owner, body, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	runHandoff(t, a)
	writes, bodies := f.sent()
	if len(writes) != 2 || writes[0] != "POST /api/v3/tag" || writes[1] != "POST /api/v3/movie" {
		t.Fatal(writes)
	}
	label, _ := bodies[0]["label"].(string)
	if !strings.HasPrefix(label, "member-") || strings.Trim(label, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {
		t.Fatal("the tag names the requester in characters Radarr accepts", label)
	}
	tags := []float64{}
	for _, tag := range bodies[1]["tags"].([]any) {
		tags = append(tags, tag.(float64))
	}
	if !slices.Contains(tags, 2) || len(tags) != 2 {
		t.Fatal("the requester's tag is added to the server's own tags", tags)
	}
	if status, _ := requestStatus(t, s, id); status != "processing" {
		t.Fatal(status)
	}
}

func TestRequesterTagsAreReusedWhenTheyExist(t *testing.T) {
	f := newArrLibraryFixture(t, "Radarr")
	f.set(func(f *arrLibraryFixture) {
		f.tags = append(f.tags, map[string]any{"id": float64(9), "label": "member-abc123"})
	})
	client, err := newArrClient("radarr", f.URL, arrFixtureKey, f.Client())
	if err != nil {
		t.Fatal(err)
	}
	id, err := client.requesterTag(t.Context(), "member-abc123")
	if err != nil || id != 9 {
		t.Fatal(id, err)
	}
	if writes, _ := f.sent(); len(writes) != 0 {
		t.Fatal("an existing tag was created again", writes)
	}
}

func TestRequesterTagLabels(t *testing.T) {
	for _, c := range []struct{ name, uuid, want string }{
		{"Member", "abc12345-0000", "member-abc123"},
		{"José O'Neil", "ffffffff", "jos-o-neil-ffffff"},
		{"!!!", "12345678", "user-123456"},
	} {
		if got := requesterTagLabel(c.name, c.uuid); got != c.want {
			t.Fatal(c.name, got, c.want)
		}
	}
}

func TestArrAppsMigrateWithQualityDefaults(t *testing.T) {
	s := storeBefore(t, "041", `INSERT INTO arr_servers(kind,name,url,api_key,is_default,enabled,quality_profile_id,root_folder,tags,minimum_availability,version,created_at,updated_at)
	 VALUES('radarr','Main','http://radarr','key',1,1,4,'/movies','[]','released','5.14','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')`)
	var fourK, tag int
	var link string
	if err := s.reader.QueryRow("SELECT is_4k,tag_requests,link_url FROM arr_apps WHERE name='Main'").Scan(&fourK, &tag, &link); err != nil || fourK != 0 || tag != 0 || link != "" {
		t.Fatal(fourK, tag, link, err)
	}
	if _, err := s.writer.Exec(`INSERT INTO arr_apps(kind,name,url,api_key,is_default,enabled,quality_profile_id,root_folder,tags,minimum_availability,version,created_at,updated_at,is_4k)
	 VALUES('radarr','UHD','http://uhd','key',1,1,4,'/movies','[]','released','5.14','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z',1)`); err != nil {
		t.Fatal("a 4K default sits beside the standard default", err)
	}
	if _, err := s.writer.Exec(`INSERT INTO arr_apps(kind,name,url,api_key,is_default,enabled,quality_profile_id,root_folder,tags,minimum_availability,version,created_at,updated_at,is_4k)
	 VALUES('radarr','UHD 2','http://uhd2','key',1,1,4,'/movies','[]','released','5.14','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z',1)`); err == nil {
		t.Fatal("two 4K defaults")
	}
}
