package main

import (
	"testing"

	"app/server/arrapps/arrapp"
)

func arrPage(a *App, user string, id float64) (int, string) {
	w := apiRequest(a, "GET", "/api/admin-requests/"+itoa(int64(id))+"/arr-page", user, nil, nil)
	return w.Code, w.Body.String()
}

func TestRequestArrPage(t *testing.T) {
	for kind, want := range map[string]struct{ slug, path string }{
		"radarr": {"603", "/movie/603"}, "sonarr": {"game of/thrones", "/series/game%20of%2Fthrones"},
	} {
		t.Run(kind, func(t *testing.T) {
			a, s, owner, f, id := handoffSetup(t, kind)
			if code, body := arrPage(a, owner, id); code != 404 {
				t.Fatal("a request that wasn't sent has a page", code, body)
			}
			if !runHandoff(t, a) {
				t.Fatal("handoff")
			}
			f.set(func(f *arrLibraryFixture) { f.titles[101]["titleSlug"] = want.slug })
			page := func() map[string]any {
				t.Helper()
				w := apiRequest(a, "GET", "/api/admin-requests/"+itoa(int64(id))+"/arr-page", owner, nil, nil)
				if w.Code != 200 {
					t.Fatal(w.Code, w.Body.String())
				}
				return responseData(t, w)
			}
			if p := page(); p["url"] != f.URL+want.path || p["kind"] != kind || p["app_name"] != "Main" {
				t.Fatal(p)
			}
			if _, err := s.writer.ExecContext(t.Context(), "UPDATE arr_apps SET link_url='https://arr.example.com/app'"); err != nil {
				t.Fatal(err)
			}
			if p := page(); p["url"] != "https://arr.example.com/app"+want.path {
				t.Fatal("the address people open is not used", p)
			}
			reviewer, _ := requestMember(t, a, s, owner, "reviewer", "review_requests", "view_requests", "delete_requests")
			if code, _ := arrPage(a, reviewer, id); code != 403 {
				t.Fatal("a reviewer learned the app's address", code)
			}
			f.set(func(f *arrLibraryFixture) { delete(f.titles, 101) })
			if p := page(); p["url"] != nil {
				t.Fatal("a removed title has a page", p)
			}
			if code, _ := arrPage(a, owner, 9999); code != 404 {
				t.Fatal(code)
			}
			f.Close()
			if code, body := arrPage(a, owner, id); code != 502 {
				t.Fatal(code, body)
			}
			if _, err := s.writer.ExecContext(t.Context(), "UPDATE arr_apps SET enabled=0"); err != nil {
				t.Fatal(err)
			}
			if code, _ := arrPage(a, owner, id); code != 404 {
				t.Fatal("an app that is turned off is asked", code)
			}
		})
	}
}

func TestArrTitlePages(t *testing.T) {
	const album = "0da340a0-6ad7-4fc2-a272-05e1a7e5a4c0"
	title := arrapp.Record{"titleSlug": "603", "foreignAlbumId": album}
	for kind, want := range map[string][2]string{"radarr": {"movie", "603"}, "sonarr": {"series", "603"}, "lidarr": {"album", album}} {
		app, err := newArrRequests(kind, "http://localhost", arrFixtureKey, nil)
		if err != nil {
			t.Fatal(err)
		}
		if section, name := app.Page(title); [2]string{section, name} != want {
			t.Fatal(kind, section, name)
		}
		if _, name := app.Page(arrapp.Record{"titleSlug": 5.0}); name != "" {
			t.Fatal(kind, "named a title without a page", name)
		}
	}
}
