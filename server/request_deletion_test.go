package main

import (
	"testing"
	"time"
)

func deletionPreview(t *testing.T, a *App, user string, id float64) map[string]any {
	t.Helper()
	w := apiRequest(a, "GET", "/api/admin-requests/"+itoa(int64(id))+"/deletion", user, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	return responseData(t, w)
}

func confirmDeletion(a *App, user string, id float64, p map[string]any, remove bool) int {
	return decide(a, user, id, "delete", map[string]any{"revision": p["revision"], "token": p["token"], "remove_media": remove}).Code
}

func TestDeleteRequestPermissionsAndRevision(t *testing.T) {
	a, s, owner, member, _, _ := manageSetup(t)
	id := reviewList(t, a, owner, "pending")[0].(map[string]any)["id"].(float64)
	reviewer, _ := requestMember(t, a, s, owner, "reviewer", "review_requests")
	deleter, _ := requestMember(t, a, s, owner, "deleter", "delete_requests")
	p := deletionPreview(t, a, deleter, id)
	for _, user := range []string{member, reviewer} {
		if code := confirmDeletion(a, user, id, p, false); code != 403 {
			t.Fatal(code)
		}
	}
	if code := confirmDeletion(a, deleter, id, p, true); code != 409 {
		t.Fatal(code)
	}
	if w := decide(a, owner, id, "decline", map[string]any{"revision": p["revision"]}); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if code := confirmDeletion(a, deleter, id, p, false); code != 409 {
		t.Fatal("stale confirmation", code)
	}
	if code := confirmDeletion(a, deleter, id, deletionPreview(t, a, deleter, id), false); code != 200 {
		t.Fatal(code)
	}
	if countRows(t, s, "SELECT count(*) FROM media_requests") != 0 {
		t.Fatal("request remains")
	}
	if w := request(a, member, movieRequest); w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	next := reviewList(t, a, owner, "pending")[0].(map[string]any)["id"].(float64)
	if next <= id {
		t.Fatal("reused deleted request ID", next)
	}
}

func TestDeleteRequestArrPolicy(t *testing.T) {
	for _, mode := range []string{"mum", "ask", "both"} {
		t.Run(mode, func(t *testing.T) {
			a, s, owner, f, id := handoffSetup(t, "radarr")
			if !runHandoff(t, a) {
				t.Fatal("handoff")
			}
			f.set(func(f *arrLibraryFixture) { f.titles[101]["hasFile"] = false })
			before := deletionPreview(t, a, owner, id)
			if before["mode"] != "mum" {
				t.Fatal(before)
			}
			if _, err := s.writer.ExecContext(t.Context(), "UPDATE arr_apps SET request_deletion=?,revision=revision+1", mode); err != nil {
				t.Fatal(err)
			}
			if code := confirmDeletion(a, owner, id, before, false); code != 409 {
				t.Fatal("stale app revision", code)
			}
			deleter, _ := requestMember(t, a, s, owner, "deleter", "delete_requests")
			limited := deletionPreview(t, a, deleter, id)
			if limited["can_remove"] != false || limited["blocked"] != (mode == "both") {
				t.Fatal(limited)
			}
			if code := confirmDeletion(a, deleter, id, limited, true); code != 409 {
				t.Fatal(code)
			}
			p := deletionPreview(t, a, owner, id)
			if p["mode"] != mode || p["can_remove"] != (mode != "mum") {
				t.Fatal(p)
			}
			if mode == "both" && confirmDeletion(a, owner, id, p, false) != 409 {
				t.Fatal("skipped required removal")
			}
			if code := confirmDeletion(a, owner, id, p, mode != "mum"); code != 200 {
				t.Fatal(code, p)
			}
			if code := confirmDeletion(a, owner, id, p, mode != "mum"); code != 404 {
				t.Fatal("duplicate", code)
			}
			writes, _ := f.sent()
			if mode == "mum" && len(writes) != 1 || mode != "mum" && (len(writes) != 2 || writes[1] != "DELETE /api/v3/movie/101") {
				t.Fatal(writes)
			}
			for _, table := range []string{"media_requests", "request_handoffs", "request_removals"} {
				if countRows(t, s, "SELECT count(*) FROM "+table) != 0 {
					t.Fatal(table)
				}
			}
		})
	}
}

func TestDeleteRequestProtectsUnverifiedMedia(t *testing.T) {
	a, s, owner, f, id := handoffSetup(t, "radarr")
	f.set(func(f *arrLibraryFixture) { f.addReply = "lost" })
	if _, err := s.writer.ExecContext(t.Context(), "UPDATE arr_apps SET request_deletion='both'"); err != nil {
		t.Fatal(err)
	}
	if !runHandoff(t, a) {
		t.Fatal("handoff")
	}
	p := deletionPreview(t, a, owner, id)
	if p["can_remove"] != false || p["mode"] != "mum" {
		t.Fatal(p)
	}
	if code := confirmDeletion(a, owner, id, p, true); code != 409 {
		t.Fatal(code)
	}
	if code := confirmDeletion(a, owner, id, p, false); code != 200 {
		t.Fatal(code)
	}
}

func TestDeleteRequestProtectsHandoff(t *testing.T) {
	a, s, owner, _, id := handoffSetup(t, "radarr")
	stale := deletionPreview(t, a, owner, id)
	job, _, err := a.claimHandoff(t.Context(), time.Now())
	if err != nil || job == nil {
		t.Fatal(err)
	}
	if code := confirmDeletion(a, owner, id, stale, false); code != 409 {
		t.Fatal(code)
	}
	if p := deletionPreview(t, a, owner, id); p["blocked"] != true {
		t.Fatal(p)
	}
	if countRows(t, s, "SELECT count(*) FROM request_handoffs") != 1 {
		t.Fatal("lost handoff")
	}
}

func TestDeleteRequestUncertainRemoval(t *testing.T) {
	a, s, owner, f, id := handoffSetup(t, "radarr")
	if !runHandoff(t, a) {
		t.Fatal("handoff")
	}
	if _, err := s.writer.ExecContext(t.Context(), "UPDATE arr_apps SET request_deletion='both'"); err != nil {
		t.Fatal(err)
	}
	f.set(func(f *arrLibraryFixture) { f.titles[101]["hasFile"] = false; f.removalFails = true })
	p := deletionPreview(t, a, owner, id)
	if code := confirmDeletion(a, owner, id, p, true); code != 502 {
		t.Fatal(code)
	}
	if code := confirmDeletion(a, owner, id, p, true); code != 409 {
		t.Fatal(code)
	}
	if countRows(t, s, "SELECT count(*) FROM request_removals WHERE state='uncertain'") != 1 {
		t.Fatal("missing checkpoint")
	}
	next := deletionPreview(t, a, owner, id)
	if next["mode"] != "mum" || next["reason"] == "" || confirmDeletion(a, owner, id, next, false) != 200 {
		t.Fatal(next)
	}
	if writes, _ := f.sent(); len(writes) != 2 {
		t.Fatal(writes)
	}
}

func TestDeleteRequestRechecksRemovalAfterReadingArr(t *testing.T) {
	a, s, owner, f, id := handoffSetup(t, "radarr")
	if !runHandoff(t, a) {
		t.Fatal("handoff")
	}
	activityExec(t, s, "UPDATE arr_apps SET request_deletion='ask'")
	user, uuid := requestMember(t, a, s, owner, "remover", "delete_requests", "remove_requested_media")
	p := deletionPreview(t, a, user, id)
	if p["can_remove"] != true {
		t.Fatal(p)
	}
	f.set(func(f *arrLibraryFixture) {
		f.titles[101]["hasFile"] = false
		f.beforeRead = func() {
			if _, err := s.writer.ExecContext(t.Context(), "DELETE FROM admin_privileges WHERE user_uuid=?", uuid); err != nil {
				t.Error(err)
			}
		}
	})
	if code := confirmDeletion(a, user, id, p, true); code != 403 {
		t.Fatal(code)
	}
	if writes, _ := f.sent(); len(writes) != 1 {
		t.Fatal(writes)
	}
	if countRows(t, s, "SELECT count(*) FROM request_removals") != 0 {
		t.Fatal("unsent removal retained")
	}
	if status, _ := requestStatus(t, s, id); status != "processing" {
		t.Fatal(status)
	}
}

func TestRequestDeletionSettingsStayWithEachApp(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	fixture := newArrFixture(t, "Radarr", "5.14.0.9383")
	for _, name := range []string{"Movies", "Movies 4K"} {
		body := radarrBody(name, fixture.URL, arrFixtureKey, 0, true)
		body["is_4k"] = name == "Movies 4K"
		w := apiRequest(a, "POST", "/api/arr-apps", owner, body, nil)
		if w.Code != 201 {
			t.Fatal(w.Code, w.Body.String())
		}
		app := arrAppFromResponse(t, w)
		if app["request_deletion"] != "mum" {
			t.Fatal(app)
		}
		if name == "Movies" {
			continue
		}
		body["revision"] = app["revision"]
		body["api_key"] = ""
		path := "/api/arr-apps/" + itoa(int64(app["id"].(float64)))
		body["request_deletion"] = "invalid"
		if w := apiRequest(a, "PUT", path, owner, body, nil); w.Code != 400 {
			t.Fatal(w.Code)
		}
		body["request_deletion"] = "ask"
		w = apiRequest(a, "PUT", path, owner, body, nil)
		if w.Code != 200 || arrAppFromResponse(t, w)["request_deletion"] != "ask" {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if countRows(t, s, "SELECT count(*) FROM arr_apps WHERE is_4k=0 AND request_deletion='mum'") != 1 {
		t.Fatal("changed standard app")
	}
	w := apiRequest(a, "GET", "/api/admin-permissions", owner, nil, nil)
	if responseData(t, w)["request_media_removal_available"] != true {
		t.Fatal("removal availability missing")
	}
}

func TestDeleteRequestKeepsSharedAndCompletedMedia(t *testing.T) {
	for _, reason := range []string{"shared", "completed", "preexisting"} {
		t.Run(reason, func(t *testing.T) {
			a, s, owner, f, id := handoffSetup(t, "radarr")
			if reason == "preexisting" {
				f.set(func(f *arrLibraryFixture) {
					f.titles[7] = map[string]any{"id": float64(7), "tmdbId": float64(603), "monitored": true, "hasFile": false}
				})
			}
			if !runHandoff(t, a) {
				t.Fatal("handoff")
			}
			activityExec(t, s, "UPDATE arr_apps SET request_deletion='both'")
			switch reason {
			case "shared":
				activityExec(t, s, `INSERT INTO media_requests(title_id,media_type,requested_by,status,created_at,updated_at) SELECT title_id,media_type,requested_by,'failed',created_at,updated_at FROM media_requests WHERE id=?`, id)
			case "completed":
				activityExec(t, s, "UPDATE media_requests SET status='completed' WHERE id=?", id)
			}
			_, follower := requestMember(t, a, s, owner, "follower", "request_movies")
			activityExec(t, s, "INSERT INTO media_request_followers VALUES(?,?,?)", id, follower, utcTimestamp(time.Now()))
			previous, _ := f.sent()
			p := deletionPreview(t, a, owner, id)
			if p["can_remove"] != false || p["mode"] != "mum" || p["reason"] == "" {
				t.Fatal(p)
			}
			if code := confirmDeletion(a, owner, id, p, false); code != 200 {
				t.Fatal(code)
			}
			if writes, _ := f.sent(); len(writes) != len(previous) {
				t.Fatal(writes)
			}
			if countRows(t, s, "SELECT count(*) FROM media_request_followers WHERE request_id=?", id) != 0 || countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='request.delete'") != 1 {
				t.Fatal("follower or audit mismatch")
			}
			if reason == "shared" && countRows(t, s, "SELECT count(*) FROM media_requests WHERE status='failed'") != 1 {
				t.Fatal("other request deleted")
			}
		})
	}
}
