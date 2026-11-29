package main

import (
	"testing"
)

func TestStartLibrariesRefreshRunsNowWithRequestedEpisodes(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	server := seedServer(t, s)
	// The startup run already happened: the next one is an hour away.
	activityExec(t, s, `UPDATE server_refresh_schedules SET next_run_at=strftime('%Y-%m-%dT%H:%M:%fZ','now','+1 hour') WHERE server_id=?`, server)
	activityExec(t, s, `UPDATE server_refresh_settings SET include_episodes_and_tracks=0 WHERE server_id=?`, server)
	path := "/api/servers/" + itoa(server) + "/refresh-libraries"

	if w := apiRequest(a, "POST", path, token, map[string]any{}, nil); w.Code != 400 {
		t.Fatalf("request without the choice: %d %s", w.Code, w.Body.String())
	}
	if w := apiRequest(a, "POST", path, token, map[string]any{"include_episodes_and_tracks": true}, nil); w.Code != 202 {
		t.Fatalf("request: %d %s", w.Code, w.Body.String())
	}
	claim, err := a.claimServerRefreshJobScope(t.Context(), "libraries")
	if err != nil || claim == nil || claim.Server != server || !claim.IncludeEpisodesAndTracks {
		t.Fatalf("claim after request: %+v, %v", claim, err)
	}
	if countRows(t, s, `SELECT count(*) FROM server_refresh_schedules WHERE server_id=? AND scope='libraries' AND requested_episodes_and_tracks IS NULL AND julianday(next_run_at)>julianday('now','+50 minutes')`, server) != 1 {
		t.Fatal("the request was not cleared, or the next run not moved an interval on")
	}
	if w := apiRequest(a, "POST", path, token, map[string]any{"include_episodes_and_tracks": false}, nil); w.Code != 409 {
		t.Fatalf("request while running: %d %s", w.Code, w.Body.String())
	}
	if countRows(t, s, `SELECT count(*) FROM audit_events WHERE action='server.refresh.request'`) != 1 {
		t.Fatal("the request was not audited")
	}
}

func TestStartLibrariesRefreshKeepsServerSettingForOneRun(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	server := seedServer(t, s)
	activityExec(t, s, `UPDATE server_refresh_schedules SET next_run_at=strftime('%Y-%m-%dT%H:%M:%fZ','now','+1 hour') WHERE server_id=?`, server)
	activityExec(t, s, `UPDATE server_refresh_settings SET include_episodes_and_tracks=1 WHERE server_id=?`, server)
	if w := apiRequest(a, "POST", "/api/servers/"+itoa(server)+"/refresh-libraries", token, map[string]any{"include_episodes_and_tracks": false}, nil); w.Code != 202 {
		t.Fatalf("request: %d %s", w.Code, w.Body.String())
	}
	claim, err := a.claimServerRefreshJobScope(t.Context(), "libraries")
	if err != nil || claim == nil || claim.IncludeEpisodesAndTracks {
		t.Fatalf("claim: %+v, %v", claim, err)
	}
	if countRows(t, s, `SELECT count(*) FROM server_refresh_settings WHERE server_id=? AND include_episodes_and_tracks=1`, server) != 1 {
		t.Fatal("the server's setting changed")
	}
}
