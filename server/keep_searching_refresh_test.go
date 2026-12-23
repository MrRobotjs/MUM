package main

import (
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"
)

// waiting lists the titles the overview shows in cooldown, with the app's
// wanted and eligible counts.
func waiting(t *testing.T, a *App, token string, id int64) (titles []string, wanted, eligible any) {
	t.Helper()
	app := overviewAppView(t, overview(t, a, token), id)
	for _, c := range app["cooldown_next"].([]any) {
		titles = append(titles, c.(map[string]any)["title"].(string))
	}
	slices.Sort(titles)
	if int(app["cooldown_total"].(float64)) != len(titles) {
		t.Fatal("total and list differ", app)
	}
	return titles, app["wanted"], app["eligible"]
}

// refresh looks at every app again, as if ten minutes had passed.
func refresh(t *testing.T, a *App) {
	t.Helper()
	checked := map[int64]time.Time{}
	for range 10 {
		ran, err := a.refreshDueKeepSearching(t.Context(), checked)
		if err != nil {
			t.Fatal(err)
		}
		if !ran {
			return
		}
	}
	t.Fatal("an app was looked at again straight away")
}

// A title that arrived is no longer shown as waiting, on every type of app
// and in every search mode; if it goes missing again its cooldown still holds.
func TestArrivedTitlesLeaveTheCooldownList(t *testing.T) {
	for _, c := range []struct {
		name, app, kind string
		settings        map[string]any
		missing, cutoff map[string]any
	}{
		{"radarr", "Radarr", "radarr", nil, movie(1, "Missing", nil), movie(2, "Low", nil)},
		{"sonarr episodes", "Sonarr", "sonarr", map[string]any{"sonarr_search_mode": "episode"}, episode(1, 7, 1, 2, nil), episode(2, 7, 1, 3, nil)},
		{"sonarr seasons", "Sonarr", "sonarr", map[string]any{"sonarr_search_mode": "season_context"}, episode(1, 7, 1, 2, nil), episode(2, 7, 1, 3, nil)},
		{"lidarr albums", "Lidarr", "lidarr", nil, album(1, 1, "Missing", 0, nil), album(2, 1, "Low", 10, nil)},
		{"lidarr artists", "Lidarr", "lidarr", map[string]any{"lidarr_search_mode": "artist_context"}, album(1, 1, "Missing", 0, nil), album(2, 1, "Low", 10, nil)},
	} {
		t.Run(c.name, func(t *testing.T) {
			a, _ := testApp(t)
			token, _ := bootstrapOwner(t, a)
			f := newWantedFixture(t, c.app)
			id := addKeepSearchingApp(t, a, token, f, c.kind)
			settings := map[string]any{"cutoff_enabled": true}
			maps.Copy(settings, c.settings)
			saveSearch(t, a, token, id, settings)
			f.missing, f.cutoff = []map[string]any{c.missing}, []map[string]any{c.cutoff}
			runNow(t, a, token, id)
			refresh(t, a)
			if titles, wanted, eligible := waiting(t, a, token, id); len(titles) != 2 || wanted != 2.0 || eligible != 0.0 {
				t.Fatal("still wanted", titles, wanted, eligible)
			}

			f.missing = nil
			refresh(t, a)
			if titles, wanted, _ := waiting(t, a, token, id); len(titles) != 1 || wanted != 1.0 {
				t.Fatal("the missing title arrived", titles, wanted)
			}
			f.cutoff = nil
			refresh(t, a)
			if titles, wanted, _ := waiting(t, a, token, id); len(titles) != 0 || wanted != 0.0 {
				t.Fatal("nothing is wanted", titles, wanted)
			}

			f.missing = []map[string]any{c.missing}
			refresh(t, a)
			sent := len(f.sent())
			runNow(t, a, token, id)
			if titles, wanted, _ := waiting(t, a, token, id); len(titles) != 1 || wanted != 1.0 || len(f.sent()) != sent {
				t.Fatal("missing again, within its cooldown", titles, wanted, f.sent())
			}
		})
	}
}

// Lists that can't be read, or that change while they are read, say nothing
// about what arrived.
func TestUnreadableListsKeepTheCooldownList(t *testing.T) {
	a, token, f, id := lidarrSearches(t, map[string]any{"cutoff_enabled": true})
	f.missing, f.cutoff = []map[string]any{album(1, 1, "Missing", 0, nil)}, []map[string]any{album(2, 1, "Low", 10, nil)}
	runNow(t, a, token, id)
	f.missing, f.cutoff, f.failCutoff = nil, nil, true
	refresh(t, a)
	if titles, _, _ := waiting(t, a, token, id); !slices.Equal(titles, []string{"Artist 1 - Low"}) {
		t.Fatal(titles)
	}

	f.failCutoff = false
	for range 600 { // the same album over and over, as when a list shifts between pages
		f.cutoff = append(f.cutoff, album(9, 1, "Shifted", 10, nil))
	}
	refresh(t, a)
	if titles, _, _ := waiting(t, a, token, id); !slices.Equal(titles, []string{"Artist 1 - Low"}) {
		t.Fatal(titles)
	}
}

func TestRefreshCountsWholeLists(t *testing.T) {
	a, token, f, id := lidarrSearches(t, nil)
	soon := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	for i := range int64(700) {
		f.missing = append(f.missing, album(i+1, 1, fmt.Sprint("Album ", i), 0, map[string]any{"releaseDate": soon}))
	}
	f.missing[0]["releaseDate"] = "2016-08-20T00:00:00Z"
	refresh(t, a)
	if _, wanted, eligible := waiting(t, a, token, id); wanted != 700.0 || eligible != 1.0 {
		t.Fatal(wanted, eligible)
	}
	// A run reads only a few pages, which doesn't undo the whole count.
	runNow(t, a, token, id)
	if _, wanted, eligible := waiting(t, a, token, id); wanted != 700.0 || eligible.(float64) > 1 {
		t.Fatal(wanted, eligible)
	}
}

func TestRefreshOnlyLooksAtAppsThatSearch(t *testing.T) {
	a, token, f, id := lidarrSearches(t, map[string]any{"enabled": false})
	refresh(t, a)
	if len(f.reads) != 0 {
		t.Fatal("read an app that is off", f.reads)
	}
	saveSearch(t, a, token, id, nil)
	checked := map[int64]time.Time{}
	for range 2 {
		if _, err := a.refreshDueKeepSearching(t.Context(), checked); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.reads) != 1 {
		t.Fatal("one look at the missing list, and no cutoff list as nothing uses it", f.reads)
	}
	checked[id] = time.Now().Add(-keepSearchingRefreshEvery - time.Second)
	if ran, err := a.refreshDueKeepSearching(t.Context(), checked); !ran || err != nil || len(f.reads) != 2 {
		t.Fatal("not looked at again after ten minutes", ran, err, f.reads)
	}
}

// Upgrades are checked against the library when the upgrade search reads it.
func TestTitlesThatLeaveTheUpgradePoolLeaveTheCooldownList(t *testing.T) {
	upgrades := map[string]any{"missing_enabled": false, "upgrade_enabled": true, "upgrade_batch_size": 1, "upgrade_hourly_cap": 5}
	met := map[string]any{"qualityCutoffNotMet": false}

	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	radarr := newWantedFixture(t, "Radarr")
	id := addKeepSearchingApp(t, a, token, radarr, "radarr")
	saveSearch(t, a, token, id, upgrades)
	radarr.library = []map[string]any{movie(1, "Kept", map[string]any{"hasFile": true, "movieFile": met})}
	rememberSearch(t, s, id, "upgrade", "m1", "Kept", time.Hour)
	rememberSearch(t, s, id, "upgrade", "m2", "Removed", time.Hour)
	runNow(t, a, token, id)
	refresh(t, a)
	if titles, _, _ := waiting(t, a, token, id); !slices.Equal(titles, []string{"Kept"}) {
		t.Fatal(titles)
	}

	// Sonarr looks at a few series each run, so only those are judged.
	sonarr := newWantedFixture(t, "Sonarr")
	id = addKeepSearchingApp(t, a, token, sonarr, "sonarr")
	saveSearch(t, a, token, id, upgrades)
	sonarr.series = []map[string]any{{"id": 7, "title": "Show", "monitored": true, "tags": []int64{}}}
	sonarr.episodes = map[int64][]map[string]any{7: {
		{"id": 1, "seriesId": 7, "seasonNumber": 1, "episodeNumber": 1, "monitored": true, "hasFile": true, "episodeFile": met},
		{"id": 2, "seriesId": 7, "seasonNumber": 1, "episodeNumber": 2, "monitored": false, "hasFile": true, "episodeFile": met},
	}}
	rememberSearch(t, s, id, "upgrade", "e1", "Kept", time.Hour)
	rememberSearch(t, s, id, "upgrade", "e2", "Unmonitored", time.Hour)
	rememberSearch(t, s, id, "upgrade", "e50", "Another series", time.Hour)
	activityExec(t, s, "UPDATE keep_searching_settings SET next_run_at=NULL WHERE app_id<>?", id)
	runNow(t, a, token, id)
	if titles, _, _ := waiting(t, a, token, id); !slices.Equal(titles, []string{"Another series", "Kept"}) {
		t.Fatal(titles)
	}
}
