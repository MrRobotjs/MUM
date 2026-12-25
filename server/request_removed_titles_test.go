package main

import (
	"strings"
	"testing"
)

// A sent request whose title is no longer in its Arr app fails, so somebody
// can retry or decline it instead of waiting for nothing.
func TestRequestsFailWhenTheirTitleIsRemovedFromTheApp(t *testing.T) {
	for _, kind := range []string{"radarr", "sonarr"} {
		t.Run(kind, func(t *testing.T) {
			a, s, owner, f, id := handoffSetup(t, kind)
			runHandoff(t, a)
			checkRequests(t, a)
			if status, _ := requestStatus(t, s, id); status != "processing" {
				t.Fatal(status)
			}
			f.set(func(f *arrLibraryFixture) { delete(f.titles, 101) })
			checkRequests(t, a)
			checkRequests(t, a)
			if status, code := requestStatus(t, s, id); status != "failed" || code != handoffRemoved {
				t.Fatal(status, code)
			}
			view := reviewList(t, a, owner, "failed")[0].(map[string]any)
			if text, _ := view["failure"].(string); !strings.Contains(text, "removed from the app") {
				t.Fatal(view["failure"])
			}
			if told := notices(t, a, owner, noticeRequestFailed); len(told) != 1 {
				t.Fatal("administrators are told once", told)
			}
			// Retrying adds it again.
			if code, body := retry(a, owner, view); code != 200 {
				t.Fatal(code, body)
			}
			if !runHandoff(t, a) {
				t.Fatal("the retry was not picked up")
			}
			if status, _ := requestStatus(t, s, id); status != "processing" || countRows(t, s, "SELECT count(*) FROM request_handoffs WHERE remote_id=102 AND added_by_request=1") != 1 {
				t.Fatal("the title was not added again", status)
			}
		})
	}
	t.Run("lidarr", func(t *testing.T) {
		a, s, _, f, id := approvedAlbum(t)
		runHandoff(t, a)
		f.set(func() { delete(f.albums, 41) })
		checkRequests(t, a)
		if status, code := requestStatus(t, s, id); status != "failed" || code != handoffRemoved {
			t.Fatal(status, code)
		}
	})
}

func TestTitlesAddedAgainInTheAppAreFollowed(t *testing.T) {
	a, s, _, f, id := handoffSetup(t, "radarr")
	runHandoff(t, a)
	f.set(func(f *arrLibraryFixture) {
		movie := f.titles[101]
		delete(f.titles, 101)
		movie["id"] = 205.0
		f.titles[205] = movie
	})
	checkRequests(t, a)
	if status, _ := requestStatus(t, s, id); status != "processing" {
		t.Fatal(status)
	}
	// Somebody else added this one, so deleting the request leaves it there.
	if countRows(t, s, "SELECT count(*) FROM request_handoffs WHERE stage='done' AND remote_id=205 AND added_by_request=0") != 1 {
		t.Fatal("the request doesn't follow the title it has now")
	}
	f.set(func(f *arrLibraryFixture) { f.titles[205]["hasFile"] = true })
	checkRequests(t, a)
	if status, _ := requestStatus(t, s, id); status != "completed" {
		t.Fatal(status)
	}
}

func TestRemovedTitlesDoNotFailWhatElseDecides(t *testing.T) {
	for name, prepare := range map[string]struct {
		change func(t *testing.T, s *Store, f *arrLibraryFixture)
		want   string
	}{
		"in a library already": {func(t *testing.T, s *Store, _ *arrLibraryFixture) { catalogueTitle(t, s, "movie", 603, nil) }, "completed"},
		"being removed by its deletion": {func(t *testing.T, s *Store, _ *arrLibraryFixture) {
			activityExec(t, s, "INSERT INTO request_removals(request_id,operation,state,started_at) SELECT id,'op','sending',1 FROM media_requests")
		}, "processing"},
		"the app is turned off": {func(t *testing.T, s *Store, _ *arrLibraryFixture) {
			activityExec(t, s, "UPDATE arr_apps SET enabled=0")
		}, "processing"},
		"nothing at the address": {func(t *testing.T, s *Store, f *arrLibraryFixture) {
			activityExec(t, s, "UPDATE arr_apps SET url=?", f.URL+"/moved")
		}, "processing"},
	} {
		t.Run(name, func(t *testing.T) {
			a, s, owner, f, id := handoffSetup(t, "radarr")
			runHandoff(t, a)
			f.set(func(f *arrLibraryFixture) { delete(f.titles, 101) })
			prepare.change(t, s, f)
			checkRequests(t, a)
			if status, code := requestStatus(t, s, id); status != prepare.want || code != "" {
				t.Fatal(status, code)
			}
			if told := notices(t, a, owner, noticeRequestFailed); len(told) != 0 {
				t.Fatal(told)
			}
		})
	}
}
