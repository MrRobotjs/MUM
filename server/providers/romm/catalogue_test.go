package romm

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"app/server/providers/provider"
)

// A platform's ROMs are read page by page with their stored cover paths; a
// page that doesn't add up rejects the whole snapshot.
func TestCatalogueItems(t *testing.T) {
	page := `{"items":[
		{"id":1,"platform_id":3,"name":"Budokai Tenkaichi","fs_name":"bt.iso","name_sort_key":"budokai tenkaichi","summary":"Fighting.","created_at":"2025-09-07T19:58:23+00:00","path_cover_small":"/assets/romm/resources/roms/3/1/cover/small.png?ts=2025-09-07 20:00:23","metadatum":{"first_release_date":1191456000000,"average_rating":73.92}},
		{"id":2,"platform_id":3,"name":"","fs_name":"homebrew.iso","path_cover_small":"/elsewhere/x.png","metadatum":{}}
	],"total":2}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/roms" || r.URL.Query().Get("platform_ids") != "3" || r.Header.Get("Authorization") != "Bearer key" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, page)
	}))
	defer server.Close()
	s := New(provider.Config{URL: server.URL, APIKey: "key", Transport: provider.Transport{Client: server.Client()}})
	items, err := s.CatalogueItems(t.Context(), "3", "rom", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("items %+v", items)
	}
	game, homebrew := items[0], items[1]
	if game.Type != "game" || game.ImageTag != "roms/3/1/cover/small.png" || game.Year == nil || *game.Year != 2007 || game.Rating == nil || *game.Rating != 7.4 || game.AddedAt == "" {
		t.Fatalf("game %+v", game)
	}
	if homebrew.Title != "homebrew.iso" || homebrew.ImageTag != "" {
		t.Fatalf("ROM without a name or a usable cover %+v", homebrew)
	}
	for _, bad := range []string{
		`{"items":[{"id":1,"platform_id":3,"name":"A","metadatum":{}}],"total":2}`,
		`{"items":[{"id":1,"platform_id":4,"name":"A","metadatum":{}}],"total":1}`,
		`{"items":[{"id":1,"platform_id":3,"name":"A","metadatum":{}},{"id":1,"platform_id":3,"name":"A","metadatum":{}}],"total":2}`,
	} {
		page = bad
		if _, err := s.CatalogueItems(t.Context(), "3", "rom", nil); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	for _, tag := range []string{"../config.yml", "roms/../../x", "roms//x", "roms/x y.png", ""} {
		if validCover(tag) {
			t.Errorf("accepted cover path %q", tag)
		}
	}
}
