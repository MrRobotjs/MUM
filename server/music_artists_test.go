package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// photoFixture is a Lidarr that knows a picture of one artist.
func photoFixture(t *testing.T, s *Store) *int {
	t.Helper()
	asked := 0
	f := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/api/v1/artist/lookup" {
			t.Error("Lidarr was asked for", r.Method, r.URL.Path)
		}
		id := strings.TrimPrefix(r.URL.Query().Get("term"), "lidarr:")
		if id != frankOcean {
			json.NewEncoder(w).Encode([]any{})
			return
		}
		asked++
		json.NewEncoder(w).Encode([]map[string]any{{"foreignArtistId": albumNumber(1), "images": []map[string]any{{"coverType": "poster", "remoteUrl": "https://example.com/other.jpg"}}},
			{"foreignArtistId": id, "images": []map[string]any{{"coverType": "logo", "remoteUrl": "https://images.lidarr.audio/cache/https://assets.fanart.tv/fanart/logo.png"},
				{"coverType": "poster", "remoteUrl": "https://images.lidarr.audio/cache/https://assets.fanart.tv/fanart/ocean-5018e7421b050.jpg"}}}})
	}))
	t.Cleanup(f.Close)
	activityExec(t, s, "INSERT INTO arr_apps(kind,name,url,api_key,version,enabled,created_at,updated_at) VALUES('lidarr','Music',?,?,'3.0.0',1,'2026-01-01','2026-01-01')", f.URL, arrFixtureKey)
	return &asked
}

func TestAlbumArtists(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	f := newMusicFixture(t, a)
	member := discoverMember(t, s, owner)
	const path = "/api/discover/music/" + blondeAlbum + "/artists"
	complete := false
	artists := func() []any {
		t.Helper()
		w := apiRequest(a, "GET", path, member, nil, nil)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		data := responseData(t, w)
		complete = data["complete"].(bool)
		return data["artists"].([]any)
	}
	// Without its members the artist is still shown, and they are asked for again.
	f.memberless = true
	if got := artists(); len(got) != 1 || got[0].(map[string]any)["type"] != "Person" || got[0].(map[string]any)["photo_url"] != nil {
		t.Fatal(got)
	}
	if complete {
		t.Fatal("the answer says the members are missing")
	}
	f.memberless = false
	asked := photoFixture(t, s)
	got := artists()
	if len(got) != 3 || !complete {
		t.Fatal("the artist and its two members", got)
	}
	first, singer, drummer := got[0].(map[string]any), got[1].(map[string]any), got[2].(map[string]any)
	if first["name"] != "Frank Ocean" || first["member"] != false || first["type"] != "Group" || !strings.Contains(first["photo_url"].(string), url.QueryEscape("artists/ocean-5018e7421b050.jpg")) {
		t.Fatal(first)
	}
	if singer["name"] != "The Singer" || singer["former"] != false || asJSON(singer["instruments"]) != `["lead vocals","guitar"]` || singer["member"] != true || singer["photo_url"] != nil {
		t.Fatal("someone who came back is listed once, as a member", singer)
	}
	if drummer["name"] != "Old Drummer" || drummer["former"] != true {
		t.Fatal(drummer)
	}
	artists()
	if *asked != 1 || f.hits("/mb/artist/"+frankOcean) < 2 {
		t.Fatal("answers are remembered", *asked)
	}
}

func TestMoreAlbumsByTheArtist(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newMusicFixture(t, a)
	member := discoverMember(t, s, owner)
	catalogueAlbumItem(t, s, "orange", "release-group/"+albumNumber(50))
	data := responseData(t, apiRequest(a, "GET", "/api/discover/music/"+blondeAlbum+"/more", member, nil, nil))
	results := data["results"].([]any)
	if data["artist"] != "Frank Ocean" || len(results) != 2 {
		t.Fatal("the album itself, singles and others' albums are left out", data)
	}
	if first := results[0].(map[string]any); first["title"] != "Channel Orange" || len(first["availability"].([]any)) != 1 || first["cover_url"] == nil {
		t.Fatal(first)
	}
}

func TestAlbumSectionsOfAnAlbumNobodyMaySee(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newMusicFixture(t, a)
	member := discoverMember(t, s, owner)
	activityExec(t, s, "INSERT INTO request_titles(media_type,album_id,title,created_at,updated_at) VALUES('album',?,'Blonde','2026-01-01','2026-01-01')", blondeAlbum)
	activityExec(t, s, "INSERT INTO request_blocklist(title_id,created_at,updated_at) SELECT id,'2026-01-01','2026-01-01' FROM request_titles")
	for _, section := range []string{"/artists", "/more"} {
		for album, want := range map[string]int{blondeAlbum: 404, "nope": 404, albumNumber(999): 404} {
			if w := apiRequest(a, "GET", "/api/discover/music/"+album+section, member, nil, nil); w.Code != want {
				t.Fatal(section, album, w.Code)
			}
		}
		if w := apiRequest(a, "GET", "/api/discover/music/"+blondeAlbum+section, owner, nil, nil); w.Code != 200 {
			t.Fatal("an administrator sees a blocked album", section, w.Code)
		}
		if w := apiRequest(a, "GET", "/api/discover/music/"+blondeAlbum+section, "", nil, nil); w.Code != 401 {
			t.Fatal(section, w.Code)
		}
	}
}

func TestVariousArtistsIsNoArtist(t *testing.T) {
	var d albumDetails
	d.addArtist(variousArtists, "Various Artists", "Other")
	d.addArtist(frankOcean, "Frank Ocean", "Person")
	d.addArtist(frankOcean, "Frank Ocean", "Person")
	if len(d.Artists) != 1 || d.Artists[0].ID != frankOcean {
		t.Fatal(d.Artists)
	}
}
