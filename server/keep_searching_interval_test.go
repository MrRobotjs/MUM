package main

import "testing"

func TestKeepSearchingExtendedIntervals(t *testing.T) {
	a, _ := testApp(t)
	token, _ := bootstrapOwner(t, a)
	f := newWantedFixture(t, "Radarr")
	id := keepSearchingServer(t, a, token, f, "radarr")
	path := "/api/arr-servers/" + itoa(id) + "/keep-searching"
	for i, minutes := range []int{1, 10080} {
		w := apiRequest(a, "PUT", path, token, searchSettings(int64(i), map[string]any{"interval_minutes": minutes}), nil)
		if w.Code != 200 {
			t.Fatalf("interval %d: %d %s", minutes, w.Code, w.Body.String())
		}
	}
	for _, minutes := range []int{0, 10081} {
		w := apiRequest(a, "PUT", path, token, searchSettings(2, map[string]any{"interval_minutes": minutes}), nil)
		if w.Code != 400 {
			t.Fatalf("interval %d: %d %s", minutes, w.Code, w.Body.String())
		}
	}
}
