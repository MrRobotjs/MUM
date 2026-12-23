package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func blockTitle(a *App, token string, body map[string]any) (int, map[string]any) {
	w := apiRequest(a, "PUT", "/api/admin-requests/blocklist", token, body, nil)
	var out struct {
		Data map[string]any `json:"data"`
	}
	json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out.Data
}

func blockedTitles(t *testing.T, a *App, token string) []any {
	t.Helper()
	w := apiRequest(a, "GET", "/api/admin-requests/blocklist", token, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	return responseData(t, w)["titles"].([]any)
}

func titleNames(results []any) string {
	var names []string
	for _, r := range results {
		names = append(names, r.(map[string]any)["title"].(string))
	}
	return strings.Join(names, "|")
}

func TestBlockedTitlesCantBeRequested(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies", "request_series")
	other, _ := requestMember(t, a, s, owner, "other", "request_movies", "request_series")
	if w := request(a, member, movieRequest); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	// An approved request for the same title is left alone.
	if w := request(a, other, map[string]any{"media_type": "tv", "tmdb_id": 1399, "seasons": []int{1}}); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	activityExec(t, s, "UPDATE media_requests SET status='approved' WHERE media_type='tv'")

	if code, _ := blockTitle(a, member, map[string]any{"media_type": "movie", "tmdb_id": 603}); code != 403 {
		t.Fatal("a member blocked a title", code)
	}
	for _, bad := range []map[string]any{{"media_type": "book", "tmdb_id": 603}, {"media_type": "movie", "tmdb_id": 0}, {"media_type": "movie", "tmdb_id": 603, "reason": strings.Repeat("x", 201)}} {
		if code, _ := blockTitle(a, owner, bad); code != 400 {
			t.Fatal("blocked", bad, code)
		}
	}
	code, out := blockTitle(a, owner, map[string]any{"media_type": "movie", "tmdb_id": 603, "reason": " Not on this server "})
	if code != 200 || out["declined"] != float64(1) {
		t.Fatal(code, out)
	}
	// The pending request was declined and its requester told.
	mine := myRequests(t, a, member)[0].(map[string]any)
	if mine["status"] != "declined" || mine["decline_reason"] != "Blocked: Not on this server" {
		t.Fatal(mine)
	}
	if n := countRows(t, s, "SELECT count(*) FROM admin_notifications WHERE notification_type='REQUEST_DECLINED'"); n != 1 {
		t.Fatal("the requester wasn't told", n)
	}
	if n := countRows(t, s, "SELECT count(*) FROM media_requests WHERE media_type='tv' AND status='approved'"); n != 1 {
		t.Fatal("an approved request changed")
	}
	if n := countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='request.block'"); n != 1 {
		t.Fatal("blocking isn't audited", n)
	}

	listed := blockedTitles(t, a, owner)
	if len(listed) != 1 {
		t.Fatal(listed)
	}
	if entry := listed[0].(map[string]any); entry["title"] != "The Matrix" || entry["reason"] != "Not on this server" || entry["blocked_by"] == nil || entry["media_type"] != "movie" {
		t.Fatal(entry)
	}
	if w := apiRequest(a, "GET", "/api/admin-requests/blocklist", member, nil, nil); w.Code != 403 {
		t.Fatal("a member read the blocklist", w.Code)
	}

	// Nobody can request it, administrators included.
	for _, token := range []string{member, owner} {
		if w := request(a, token, movieRequest); w.Code != 409 || !strings.Contains(w.Body.String(), "TITLE_BLOCKED") {
			t.Fatal(w.Code, w.Body.String())
		}
	}

	// Blocking again changes the reason only.
	if code, out := blockTitle(a, owner, map[string]any{"media_type": "movie", "tmdb_id": 603}); code != 200 || out["declined"] != float64(0) {
		t.Fatal(code, out)
	}
	if entry := blockedTitles(t, a, owner)[0].(map[string]any); entry["reason"] != nil {
		t.Fatal(entry)
	}

	if w := apiRequest(a, "DELETE", "/api/admin-requests/blocklist/movie/603", member, nil, nil); w.Code != 403 {
		t.Fatal("a member unblocked a title", w.Code)
	}
	if w := apiRequest(a, "DELETE", "/api/admin-requests/blocklist/movie/603", owner, nil, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if len(blockedTitles(t, a, owner)) != 0 {
		t.Fatal("the title is still blocked")
	}
	if n := countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='request.unblock'"); n != 1 {
		t.Fatal("unblocking isn't audited", n)
	}
	if w := request(a, member, movieRequest); w.Code != 201 {
		t.Fatal("an unblocked title can't be requested", w.Code, w.Body.String())
	}
}

func TestBlockedTitlesAreHiddenFromMembers(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	member, _ := requestMember(t, a, s, owner, "member", "request_movies", "request_series")
	if code, _ := blockTitle(a, owner, map[string]any{"media_type": "movie", "tmdb_id": 603, "reason": "No"}); code != 200 {
		t.Fatal(code)
	}

	if got := titleNames(search(t, a, member, "matrix")["results"].([]any)); got != "Thrones" {
		t.Fatal("a member found a blocked title", got)
	}
	trending := responseData(t, apiRequest(a, "GET", "/api/discover/lists/trending", member, nil, nil))["results"].([]any)
	if got := titleNames(trending); got != "Thrones" {
		t.Fatal(got)
	}
	if w := apiRequest(a, "GET", "/api/discover/movie/603", member, nil, nil); w.Code != 404 {
		t.Fatal("a member opened a blocked title", w.Code)
	}

	// Administrators still see it, marked.
	results := search(t, a, owner, "matrix")["results"].([]any)
	if titleNames(results) != "The Matrix|Thrones" || results[0].(map[string]any)["blocked"] != true || results[1].(map[string]any)["blocked"] != false {
		t.Fatal(results)
	}
	w := apiRequest(a, "GET", "/api/discover/movie/603", owner, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	if details := responseData(t, w)["title"].(map[string]any); details["blocked"] != true || details["blocked_reason"] != "No" {
		t.Fatal(details["blocked"], details["blocked_reason"])
	}
}

func TestBlockedAlbums(t *testing.T) {
	a, s, owner, member, _ := albumSetup(t)
	if w := request(a, member, albumRequest); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	for name, bad := range map[string]map[string]any{
		"no ID":          {"media_type": "album"},
		"a bad ID":       {"media_type": "album", "album_id": "../evil"},
		"a TMDB ID":      {"media_type": "album", "album_id": blondeAlbum, "tmdb_id": 603},
		"a TVDB ID":      {"media_type": "album", "album_id": blondeAlbum, "tvdb_id": 5},
		"movie by album": {"media_type": "movie", "album_id": blondeAlbum},
	} {
		if code, _ := blockTitle(a, owner, bad); code != 400 {
			t.Fatal("blocked with", name, code)
		}
	}
	if code, _ := blockTitle(a, owner, map[string]any{"media_type": "album", "album_id": albumNumber(999)}); code != 404 {
		t.Fatal("an unknown album was blocked", code)
	}
	code, out := blockTitle(a, owner, map[string]any{"media_type": "album", "album_id": blondeAlbum, "reason": "No"})
	if code != 200 || out["declined"] != float64(1) || out["album_id"] != blondeAlbum {
		t.Fatal(code, out)
	}
	if mine := myRequests(t, a, member)[0].(map[string]any); mine["status"] != "declined" || mine["decline_reason"] != "Blocked: No" {
		t.Fatal(mine)
	}
	if entry := blockedTitles(t, a, owner)[0].(map[string]any); entry["media_type"] != "album" || entry["album_id"] != blondeAlbum || entry["tmdb_id"] != nil ||
		entry["title"] != "Blonde" || entry["artist"] != "Frank Ocean" || entry["reason"] != "No" {
		t.Fatal(entry)
	}
	if n := countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='request.block' AND details LIKE '%"+blondeAlbum+"%'"); n != 1 {
		t.Fatal("the audit entry doesn't name the album", n)
	}
	for _, token := range []string{member, owner} {
		if w := request(a, token, albumRequest); w.Code != 409 || !strings.Contains(w.Body.String(), "TITLE_BLOCKED") {
			t.Fatal(w.Code, w.Body.String())
		}
	}

	// Members neither find nor open it; administrators see it marked.
	const page = "/api/discover/music/" + blondeAlbum
	if w := apiRequest(a, "GET", page, member, nil, nil); w.Code != 404 {
		t.Fatal("a member opened a blocked album", w.Code)
	}
	if found, _ := musicPage(t, a, member, "query=blonde"); slices.ContainsFunc(found, func(v map[string]any) bool { return v["id"] == blondeAlbum }) {
		t.Fatal("a member found a blocked album", found)
	}
	found, _ := musicPage(t, a, owner, "query=blonde")
	if i := slices.IndexFunc(found, func(v map[string]any) bool { return v["id"] == blondeAlbum }); i < 0 || found[i]["blocked"] != true {
		t.Fatal(found)
	}
	if album := responseData(t, apiRequest(a, "GET", page, owner, nil, nil))["album"].(map[string]any); album["blocked"] != true || album["blocked_reason"] != "No" {
		t.Fatal(album["blocked"], album["blocked_reason"])
	}

	const entry = "/api/admin-requests/blocklist/album/"
	if w := apiRequest(a, "DELETE", entry+"603", owner, nil, nil); w.Code != 400 {
		t.Fatal(w.Code)
	}
	if w := apiRequest(a, "DELETE", entry+albumNumber(999), owner, nil, nil); w.Code != 404 {
		t.Fatal(w.Code)
	}
	if w := apiRequest(a, "DELETE", entry+blondeAlbum, owner, nil, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request(a, member, albumRequest); w.Code != 201 {
		t.Fatal("an unblocked album can't be requested", w.Code, w.Body.String())
	}
}

// A title blocked after a request was checked, but before it was saved, is
// still refused.
func TestBlockingWinsOverARequestBeingMade(t *testing.T) {
	a, s, owner, member, _ := albumSetup(t)
	if code, _ := blockTitle(a, owner, map[string]any{"media_type": "album", "album_id": blondeAlbum}); code != 200 {
		t.Fatal(code)
	}
	var block struct {
		title       int64
		by, created string
	}
	if err := s.reader.QueryRow("SELECT title_id,blocked_by,created_at FROM request_blocklist").Scan(&block.title, &block.by, &block.created); err != nil {
		t.Fatal(err)
	}
	activityExec(t, s, "DELETE FROM request_blocklist")
	answer := make(chan int, 1)
	err := s.write(t.Context(), func(tx *sql.Tx) error {
		waiting := s.writer.Stats().WaitCount
		go func() { answer <- request(a, member, albumRequest).Code }()
		for deadline := time.Now().Add(10 * time.Second); s.writer.Stats().WaitCount == waiting; time.Sleep(time.Millisecond) {
			if time.Now().After(deadline) {
				return errors.New("the request never reached its write")
			}
		}
		_, err := tx.Exec("INSERT INTO request_blocklist(title_id,blocked_by,created_at,updated_at) VALUES(?,?,?,?)", block.title, block.by, block.created, block.created)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if code := <-answer; code != 409 {
		t.Fatal("a title was requested while it was being blocked", code)
	}
	if n := countRows(t, s, "SELECT count(*) FROM media_requests"); n != 0 {
		t.Fatal(n)
	}
}
