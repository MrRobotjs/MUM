package main

import "testing"

func TestSessionSettingsSaveValidatesAuditsAndPersists(t *testing.T) {
	a, s, owner, member, user := roleReadFixture(t)
	path := "/api/settings/sessions"
	body := map[string]any{"session_idle_days": 5, "session_max_days": 21}
	if w := apiRequest(a, "PUT", path, owner, body, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	saved := func() bool {
		got := responseData(t, apiRequest(a, "GET", path, owner, nil, nil))
		return got["session_idle_days"] == float64(5) && got["session_max_days"] == float64(21)
	}
	if !saved() {
		t.Fatal("not saved")
	}
	for name, bad := range map[string]map[string]any{
		"one missing":   {"session_idle_days": 7},
		"idle over max": {"session_idle_days": 31, "session_max_days": 30},
		"idle zero":     {"session_idle_days": 0, "session_max_days": 30},
		"max too long":  {"session_idle_days": 7, "session_max_days": 366},
		"another field": {"session_idle_days": 7, "session_max_days": 30, "app_name": "MUM"},
	} {
		if w := apiRequest(a, "PUT", path, owner, bad, nil); w.Code != 400 {
			t.Fatal(name, "admitted", w.Code)
		}
	}
	// Saving the name leaves them alone.
	if w := apiRequest(a, "PATCH", "/api/settings/general", owner, map[string]any{"app_name": "Family Media"}, nil); w.Code != 200 || !saved() {
		t.Fatal("changed by another save", w.Code)
	}
	if n := countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='settings.sessions.save'"); n != 1 {
		t.Fatal("audits", n)
	}
	activityExec(t, s, "DELETE FROM admin_privileges WHERE user_uuid=?", user)
	for method, sent := range map[string]any{"GET": nil, "PUT": body} {
		if w := apiRequest(a, method, path, member, sent, nil); w.Code != 403 {
			t.Fatal("ordinary account", method, w.Code)
		}
		if w := apiRequest(a, method, path, "", sent, nil); w.Code != 401 {
			t.Fatal("anonymous", method, w.Code)
		}
	}
}
