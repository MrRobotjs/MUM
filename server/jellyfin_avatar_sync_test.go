package main

import (
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// A users sync keeps a Jellyfin user's picture tag, updates it when the
// picture changes and clears it when the picture is removed, so a picture
// link is only made for users who have one.
func TestJellyfinSyncKeepsPictureTag(t *testing.T) {
	var tag atomic.Value
	tag.Store("tag1")
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || mediaBrowserKey(r) != "fixture-secret" {
			http.Error(w, "refused", 401)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/System/Info":
			fmt.Fprint(w, `{"ServerName":"Fixture","Version":"1"}`)
		case "/Library/VirtualFolders":
			fmt.Fprint(w, `[{"ItemId":"movies","Name":"Movies"}]`)
		case "/Users":
			image := ""
			if value := tag.Load().(string); value != "" {
				image = fmt.Sprintf(`,"PrimaryImageTag":%q`, value)
			}
			fmt.Fprintf(w, `[{"Id":"a1b2c3d4e5f6","Name":"Reader"%s,"Policy":{"IsDisabled":false,"EnableAllFolders":true}}]`, image)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(upstream.Close)
	a, s := testApp(t)
	a.ProviderHTTP = upstream.Client()
	token, _ := bootstrapOwner(t, a)
	id := createManagedServer(t, a, token, "jellyfin", upstream.URL)
	stored := func() sql.NullString {
		t.Helper()
		if w := apiRequest(a, "POST", fmt.Sprintf("/api/servers/%d/sync", id), token, nil, nil); w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		var avatar sql.NullString
		if err := s.reader.QueryRow("SELECT external_avatar_url FROM service_accounts WHERE server_id=? AND external_user_id='a1b2c3d4e5f6'", id).Scan(&avatar); err != nil {
			t.Fatal(err)
		}
		return avatar
	}
	if got := stored(); got.String != "tag1" {
		t.Fatal("picture tag not kept", got)
	}
	tag.Store("tag2")
	if got := stored(); got.String != "tag2" {
		t.Fatal("changed picture not updated", got)
	}
	tag.Store("not/a/tag")
	if got := stored(); got.Valid {
		t.Fatal("invalid picture tag kept", got)
	}
	tag.Store("tag3")
	stored()
	tag.Store("")
	if got := stored(); got.Valid {
		t.Fatal("removed picture still stored", got)
	}
}
