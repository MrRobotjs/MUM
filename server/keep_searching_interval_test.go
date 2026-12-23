package main

import "testing"

func TestKeepSearchingExtendedIntervals(t *testing.T) {
	a, _ := testApp(t)
	token, _ := bootstrapOwner(t, a)
	f := newWantedFixture(t, "Radarr")
	id := addKeepSearchingApp(t, a, token, f, "radarr")
	path := "/api/arr-apps/" + itoa(id) + "/keep-searching"
	for i, minutes := range []int{1, 525600} {
		w := apiRequest(a, "PUT", path, token, searchSettings(int64(i), map[string]any{"sleep_interval_mins": minutes}), nil)
		if w.Code != 200 {
			t.Fatalf("interval %d: %d %s", minutes, w.Code, w.Body.String())
		}
	}
	for _, minutes := range []int{0, 525601} {
		w := apiRequest(a, "PUT", path, token, searchSettings(2, map[string]any{"sleep_interval_mins": minutes}), nil)
		if w.Code != 400 {
			t.Fatalf("interval %d: %d %s", minutes, w.Code, w.Body.String())
		}
	}
}
