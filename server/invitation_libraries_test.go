package main

import (
	"fmt"
	"testing"
)

func TestInvitationLibraryCounts(t *testing.T) {
	a, s, _, _, path, _ := invitedPlanSetup(t, nil)
	activityExec(t, s, `INSERT INTO media_libraries(internal_id,server_id,external_id,name,library_type,item_count,is_available)
 SELECT ?,server_id,'private',name,'movie',98765,1 FROM media_libraries WHERE external_id='movies'`, newUUID())
	check := func(want any) {
		t.Helper()
		public := responseData(t, apiRequest(a, "GET", path, "", nil, nil))
		server := public["servers"].([]any)[0].(map[string]any)
		offer := public["plans"].([]any)[0].(map[string]any)
		for _, rows := range [][]any{server["libraries"].([]any), offer["included_libraries"].([]any)} {
			if len(rows) != 1 {
				t.Fatalf("unexpected libraries: %v", rows)
			}
			row := rows[0].(map[string]any)
			if n, ok := row["item_count"]; !ok || n != want || row["library_type"] != "movie" {
				t.Fatalf("expected movie count %v, got %v", want, row)
			}
		}
	}
	activityExec(t, s, "UPDATE media_libraries SET library_type='movie',item_count=NULL,catalogue_item_count=8,catalogue_synced_at=NULL WHERE external_id='movies'")
	check(nil)
	activityExec(t, s, "UPDATE media_libraries SET catalogue_synced_at='2026-12-01T00:00:00Z' WHERE external_id='movies'")
	check(float64(8))
	activityExec(t, s, "UPDATE media_libraries SET item_count=0 WHERE external_id='movies'")
	check(float64(0))
	activityExec(t, s, "UPDATE media_libraries SET is_available=0 WHERE external_id='movies'")
	if w := apiRequest(a, "GET", path, "", nil, nil); w.Code != 409 {
		t.Fatalf("unavailable library: %d", w.Code)
	}
}

func TestInvitationPlansKeepLibraryCountsSeparate(t *testing.T) {
	a, s, owner, limited, _, _ := invitedPlanSetup(t, nil)
	server := int64(limited["servers"].([]any)[0].(map[string]any)["server_id"].(float64))
	activityExec(t, s, "UPDATE media_libraries SET item_count=14 WHERE external_id='movies'")
	activityExec(t, s, `INSERT INTO media_libraries(internal_id,server_id,external_id,name,library_type,item_count,is_available)
 VALUES (?,?,'extras','Extras','movie',75,1)`, newUUID(), server)
	given := map[string]any{"server_id": server, "all_libraries": true, "library_ids": []string{}, "allow_downloads": false, "allow_4k_transcode": true, "allow_live_tv": false}
	all := createPlan(t, a, owner, planBody(server, map[string]any{"name": "Everything", "servers": []map[string]any{given}}))
	created := responseData(t, apiRequest(a, "POST", "/api/invitations", owner, map[string]any{"plan_ids": []any{limited["id"], all["id"]}, "grants": []any{}}, nil))
	path := "/api/public/invitations/" + created["token"].(string)
	read := func(query string) map[string]any {
		return responseData(t, apiRequest(a, "GET", path+query, "", nil, nil))
	}
	picked := read("?plan=" + fmt.Sprint(limited["id"]))
	plans := picked["plans"].([]any)
	if len(plans[0].(map[string]any)["included_libraries"].([]any)) != 1 || len(plans[1].(map[string]any)["included_libraries"].([]any)) < 2 || len(picked["servers"].([]any)[0].(map[string]any)["libraries"].([]any)) != 1 {
		t.Fatal("plan cards and selected server must each use their own grant")
	}
	activityExec(t, s, "UPDATE plans SET archived_at='2026-01-01T00:00:00Z' WHERE id=?", all["id"])
	visible := read("")
	if len(visible["servers"].([]any)[0].(map[string]any)["libraries"].([]any)) != 1 {
		t.Fatal("archived plan exposed additional libraries")
	}
}
