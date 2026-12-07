package main

import (
	"slices"
	"strings"
	"testing"
)

func TestOwnerSuppliesTheirOwnTMDBKey(t *testing.T) {
	a, s, owner, admin, _ := roleReadFixture(t)
	tmdb := newTMDBFixture(t, a)
	a.tmdb.builtIn = ""

	view := responseData(t, apiRequest(a, "GET", "/api/settings/tmdb", owner, nil, nil))
	if view["source"] != "none" || view["built_in"] != false || view["can_edit"] != true || view["revision"] != float64(1) {
		t.Fatal(view)
	}
	if v := responseData(t, apiRequest(a, "GET", "/api/settings/tmdb", admin, nil, nil)); v["can_edit"] != false {
		t.Fatal("administrators only see the setting", v)
	}
	member := discoverMember(t, s, owner)
	if w := apiRequest(a, "GET", "/api/settings/tmdb", member, nil, nil); w.Code != 403 {
		t.Fatal("member", w.Code)
	}
	for _, token := range []string{admin, member} {
		if w := apiRequest(a, "PUT", "/api/settings/tmdb", token, map[string]any{"revision": 1, "api_key": ownTMDBKey}, nil); w.Code != 403 {
			t.Fatal("only the owner saves a key", w.Code)
		}
		if w := apiRequest(a, "DELETE", "/api/settings/tmdb", token, map[string]any{"revision": 1}, nil); w.Code != 403 {
			t.Fatal("only the owner removes a key", w.Code)
		}
	}
	if n := tmdb.hits("/authentication"); n != 0 {
		t.Fatal("a refused caller reached TMDB", n)
	}

	for key, code := range map[string]int{"short": 400, "0123456789ABCDEF0123456789ABCDEF": 400, "ffffffffffffffffffffffffffffffff": 400} {
		if w := apiRequest(a, "PUT", "/api/settings/tmdb", owner, map[string]any{"revision": 1, "api_key": key}, nil); w.Code != code {
			t.Fatal(key, w.Code, w.Body.String())
		}
	}
	if countRows(t, s, "SELECT count(*) FROM tmdb_settings WHERE api_key IS NOT NULL") != 0 || tmdb.hits("/authentication") != 1 {
		t.Fatal("a rejected key was stored, or a malformed one was sent to TMDB")
	}

	w := apiRequest(a, "PUT", "/api/settings/tmdb", owner, map[string]any{"revision": 1, "api_key": " " + ownTMDBToken + " "}, nil)
	if w.Code != 200 || strings.Contains(w.Body.String(), ownTMDBToken) {
		t.Fatal(w.Code, w.Body.String())
	}
	if v := responseData(t, w); v["source"] != "own" || v["revision"] != float64(2) {
		t.Fatal(v)
	}
	if countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='tmdb.key.update' AND details NOT LIKE '%"+ownTMDBToken[:20]+"%'") != 1 {
		t.Fatal("save not audited, or the audit holds the key")
	}
	// Discover uses the owner's key straight away.
	search(t, a, member, "matrix")
	tmdb.mu.Lock()
	used := slices.Contains(tmdb.keys, ownTMDBToken)
	tmdb.mu.Unlock()
	if !used {
		t.Fatal("search did not use the owner's key")
	}
	if w := apiRequest(a, "PUT", "/api/settings/tmdb", owner, map[string]any{"revision": 1, "api_key": ownTMDBKey}, nil); w.Code != 409 {
		t.Fatal("stale revision", w.Code)
	}

	// The saved key survives a restart.
	a.tmdb.setOwn("")
	if err := a.loadTMDBKey(t.Context()); err != nil || a.tmdb.source() != "own" {
		t.Fatal("not reloaded", err)
	}

	// Removing it falls back to the build's key.
	a.tmdb.builtIn = tmdbFixtureKey
	w = apiRequest(a, "DELETE", "/api/settings/tmdb", owner, map[string]any{"revision": 2}, nil)
	if v := responseData(t, w); w.Code != 200 || v["source"] != "built_in" || v["built_in"] != true {
		t.Fatal(w.Code, v)
	}
	if countRows(t, s, "SELECT count(*) FROM tmdb_settings WHERE api_key IS NOT NULL") != 0 || countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='tmdb.key.remove'") != 1 {
		t.Fatal("not removed")
	}
}
