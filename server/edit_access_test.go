package main

import (
	"app/server/providers/romm"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// jellyfinAccessFixture is a Jellyfin server with one account whose policy
// the test controls.
type jellyfinAccessFixture struct {
	mu       sync.Mutex
	policy   map[string]any
	writes   int
	dropNext bool // the next policy write is applied but its response is lost
	failRead bool
	// sideEffect changes another setting along with the next policy write.
	sideEffect bool
	server     *httptest.Server
}

func newJellyfinAccessFixture(t *testing.T, id string) *jellyfinAccessFixture {
	f := &jellyfinAccessFixture{policy: map[string]any{
		"IsAdministrator": false, "IsDisabled": false, "AuthenticationProviderId": "auth", "PasswordResetProviderId": "reset",
		"EnableAllFolders": false, "EnabledFolders": []any{"movies", "shows"}, "EnableLiveTvAccess": true, "EnableAllChannels": true, "EnabledChannels": []any{},
		"BlockedTags": []any{"adult"}, "EnableContentDownloading": true,
	}}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		switch {
		case r.URL.Path == "/System/Info":
			w.Write([]byte(`{"ServerName":"fixture"}`))
		case r.URL.Path == "/Library/VirtualFolders":
			w.Write([]byte(`[{"ItemId":"movies","Name":"Movies"},{"ItemId":"shows","Name":"Shows"}]`))
		case r.URL.Path == "/Users" && r.Method == "GET":
			json.NewEncoder(w).Encode([]any{map[string]any{"Id": id, "Name": "Reader", "Policy": f.policy}})
		case r.URL.Path == "/Users/"+id && r.Method == "GET":
			if f.failRead {
				w.WriteHeader(503)
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"Id": id, "Name": "Reader", "Policy": f.policy})
		case r.URL.Path == "/Users/"+id+"/Policy" && r.Method == "POST":
			f.writes++
			var next map[string]any
			json.NewDecoder(r.Body).Decode(&next)
			f.policy = next
			if f.sideEffect {
				f.sideEffect = false
				f.policy["BlockedTags"] = []any{}
			}
			if f.dropNext {
				f.dropNext, f.failRead = false, true
				c, _, _ := w.(http.Hijacker).Hijack()
				c.Close()
				return
			}
			w.WriteHeader(204)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(500)
		}
	}))
	t.Cleanup(f.server.Close)
	return f
}

func (f *jellyfinAccessFixture) read(key string) any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.policy[key]
}

// jellyfinAccessSetup is an owner, a Jellyfin server at the fixture and one
// server account on it.
func jellyfinAccessSetup(t *testing.T) (*App, *Store, string, string, *jellyfinAccessFixture) {
	t.Helper()
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	server := seedServer(t, s)
	service := seedService(t, s, server)
	f := newJellyfinAccessFixture(t, service)
	activityExec(t, s, "UPDATE media_servers SET url=?,api_key='fixture' WHERE id=?", f.server.URL, server)
	activityExec(t, s, `UPDATE service_accounts SET external_username='Reader',allowed_library_ids='["movies","shows"]' WHERE uuid=?`, service)
	return a, s, token, service, f
}

func prepareAccessEdit(t *testing.T, a *App, token, action string, ids ...string) editReceipt {
	t.Helper()
	body := map[string]any{"request_id": newUUID(), "user_uuids": ids, "operation": map[string]any{"action": action}}
	w := apiRequest(a, "POST", "/api/users/edit/prepare", token, body, nil)
	var out struct{ Data editReceipt }
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	if w.Code != 201 {
		t.Fatalf("prepare %d %s", w.Code, w.Body.String())
	}
	return out.Data
}

func runAccessEdit(t *testing.T, a *App, token, action string, ids ...string) editReceipt {
	t.Helper()
	prepared := prepareAccessEdit(t, a, token, action, ids...)
	if prepared.Summary["pending"] == 0 {
		return prepared
	}
	w := apiRequest(a, "POST", "/api/edit-operations/"+prepared.ID+"/execute", token, map[string]any{"revision": prepared.Revision, "acknowledge_effects": true}, nil)
	if w.Code != 202 {
		t.Fatalf("execute %d %s", w.Code, w.Body.String())
	}
	return waitEdit(t, a, token, prepared.ID)
}

func strings1(v any) []string {
	out := []string{}
	switch rows := v.(type) {
	case []any:
		for _, r := range rows {
			out = append(out, r.(string))
		}
	case []string:
		out = append(out, rows...)
	}
	slices.Sort(out)
	return out
}

// Disable takes away every library, Live TV and every channel and leaves the
// login and every other setting alone; Re-enable gives exactly that back.
func TestDisableAndReenableJellyfinAccess(t *testing.T) {
	a, s, token, service, f := jellyfinAccessSetup(t)
	result := runAccessEdit(t, a, token, editDisableAccess, service)
	if result.State != "completed" || result.Summary["updated"] != 1 {
		t.Fatalf("disable %+v", result)
	}
	if f.read("EnableAllFolders") != false || len(strings1(f.read("EnabledFolders"))) != 0 || f.read("EnableLiveTvAccess") != false || f.read("EnableAllChannels") != false || len(strings1(f.read("EnabledChannels"))) != 0 {
		t.Fatal("access left after Disable")
	}
	if f.read("IsDisabled") != false || !slices.Equal(strings1(f.read("BlockedTags")), []string{"adult"}) || f.read("EnableContentDownloading") != true {
		t.Fatal("Disable changed the login or another setting")
	}
	if countRows(t, s, `SELECT count(*) FROM service_access_suspensions WHERE service_uuid=? AND state='disabled' AND effect='libraries_removed' AND json_extract(before_access,'$.access.live_tv')=1`, service) != 1 {
		t.Fatal("the disabled state or the access to restore was not recorded")
	}
	if countRows(t, s, `SELECT count(*) FROM service_accounts WHERE uuid=? AND allowed_library_ids='[]' AND removed_at IS NULL`, service) != 1 {
		t.Fatal("MUM still shows the old libraries")
	}
	if again := prepareAccessEdit(t, a, token, editDisableAccess, service); again.Results[0].Reason != "already_disabled" {
		t.Fatal("disabled twice", again.Results)
	}
	result = runAccessEdit(t, a, token, editEnableAccess, service)
	if result.State != "completed" || result.Summary["updated"] != 1 {
		t.Fatalf("re-enable %+v", result)
	}
	if !slices.Equal(strings1(f.read("EnabledFolders")), []string{"movies", "shows"}) || f.read("EnableLiveTvAccess") != true || f.read("EnableAllChannels") != true {
		t.Fatal("Re-enable did not give the same access back")
	}
	if countRows(t, s, "SELECT count(*) FROM service_access_suspensions") != 0 || countRows(t, s, `SELECT count(*) FROM service_accounts WHERE uuid=? AND allowed_library_ids='["movies","shows"]'`, service) != 1 {
		t.Fatal("the disabled state was not ended")
	}
	if again := prepareAccessEdit(t, a, token, editEnableAccess, service); again.Results[0].Reason != "not_disabled" {
		t.Fatal("re-enabled an account that is not disabled", again.Results)
	}
}

// Accounts Disable cannot safely take access from are refused before
// anything is sent: the older blocked-folders setting (the server would
// ignore the libraries), no access at all, MUM accounts and protected ones.
func TestDisableRefusals(t *testing.T) {
	t.Run("blocked folders", func(t *testing.T) {
		a, _, token, service, f := jellyfinAccessSetup(t)
		f.mu.Lock()
		f.policy["BlockedMediaFolders"] = []any{"movies"}
		f.mu.Unlock()
		if r := prepareAccessEdit(t, a, token, editDisableAccess, service); r.Results[0].Reason != "legacy_blocked_folders" {
			t.Fatal(r.Results)
		}
	})
	t.Run("no access", func(t *testing.T) {
		a, _, token, service, f := jellyfinAccessSetup(t)
		f.mu.Lock()
		f.policy["EnabledFolders"], f.policy["EnableLiveTvAccess"], f.policy["EnableAllChannels"] = []any{}, false, false
		f.mu.Unlock()
		if r := prepareAccessEdit(t, a, token, editDisableAccess, service); r.Results[0].Reason != "no_access" {
			t.Fatal(r.Results)
		}
	})
	t.Run("a MUM account", func(t *testing.T) {
		a, s, token, _, _ := jellyfinAccessSetup(t)
		owner, _ := s.Authenticate(t.Context(), token)
		local, err := s.CreateAccount(t.Context(), owner.UUID, "local-person", "fixture-hash", false)
		if err != nil {
			t.Fatal(err)
		}
		if r := prepareAccessEdit(t, a, token, editDisableAccess, local); r.Results[0].Reason != "service_only" {
			t.Fatal(r.Results)
		}
	})
	t.Run("the owner's account", func(t *testing.T) {
		a, s, token, service, f := jellyfinAccessSetup(t)
		owner, _ := s.Authenticate(t.Context(), token)
		activityExec(t, s, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'owner',?)", owner.UUID, service, utcTimestamp(time.Now()))
		if r := prepareAccessEdit(t, a, token, editDisableAccess, service); r.Results[0].Reason != "protected_account" {
			t.Fatal(r.Results)
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.writes != 0 {
			t.Fatal("a refused account was changed")
		}
	})
}

// Access given back on the server while disabled is never overwritten:
// Re-enable fails for that account and asks for review.
func TestReenableNeverOverwritesAccessChangedOnTheServer(t *testing.T) {
	a, s, token, service, f := jellyfinAccessSetup(t)
	runAccessEdit(t, a, token, editDisableAccess, service)
	f.mu.Lock()
	f.policy["EnabledFolders"] = []any{"movies"}
	writes := f.writes
	f.mu.Unlock()
	result := runAccessEdit(t, a, token, editEnableAccess, service)
	if result.State != "needs_review" || result.Results[0].Reason != "ACCESS_CHANGED_ON_SERVER" {
		t.Fatalf("%+v", result)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.writes != writes || !slices.Equal(strings1(f.policy["EnabledFolders"]), []string{"movies"}) {
		t.Fatal("Re-enable overwrote access changed on the server")
	}
	if countRows(t, s, "SELECT count(*) FROM service_access_suspensions WHERE service_uuid=?", service) != 1 {
		t.Fatal("the disabled state was dropped")
	}
}

// A Disable whose response is lost is uncertain, not failed; reviewing it
// reads the account and records the Disable without sending it again.
func TestUncertainDisableIsReconciledWithoutResending(t *testing.T) {
	a, s, token, service, f := jellyfinAccessSetup(t)
	f.mu.Lock()
	f.dropNext = true
	f.mu.Unlock()
	result := runAccessEdit(t, a, token, editDisableAccess, service)
	if result.State != "needs_review" || result.Summary["unknown"] != 1 {
		t.Fatalf("%+v", result)
	}
	if countRows(t, s, "SELECT count(*) FROM service_access_suspensions") != 0 {
		t.Fatal("an unverified Disable was recorded")
	}
	f.mu.Lock()
	f.failRead = false
	writes := f.writes
	f.mu.Unlock()
	w := apiRequest(a, "POST", "/api/edit-operations/"+result.ID+"/reconcile", token, map[string]any{"revision": result.Revision}, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	f.mu.Lock()
	resent := f.writes != writes
	f.mu.Unlock()
	if resent {
		t.Fatal("reviewing sent the Disable again")
	}
	if countRows(t, s, "SELECT count(*) FROM service_access_suspensions WHERE service_uuid=? AND json_extract(before_access,'$.access.library_ids[1]')='shows'", service) != 1 {
		t.Fatal("the reviewed Disable was not recorded with the access to restore")
	}
}

// Kavita has no all-libraries setting: MUM keeps an account on every library
// itself. Disabled, that stops (new libraries are not added); re-enabled, it
// resumes.
func TestDisableSuspendsKeepingAllKavitaLibraries(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	f := newKavitaProvisionFixture(t, "")
	f.confirmed = true
	f.name = "Reader"
	f.roles = []string{"Pleb", "Login"}
	f.libraries = []int64{2}
	r, err := s.writer.Exec(`INSERT INTO media_servers(server_nickname,service_type,url,api_key) VALUES('Kavita','kavita',?,'fixture-secret')`, f.server.URL)
	if err != nil {
		t.Fatal(err)
	}
	server, _ := r.LastInsertId()
	activityExec(t, s, "UPDATE provider_settings SET enabled=1 WHERE provider_id='kavita'")
	service := seedExternalService(t, s, server, "17")
	activityExec(t, s, `UPDATE service_accounts SET external_username='Reader',keeps_all_libraries=1,allowed_library_ids='["2"]' WHERE uuid=?`, service)
	if result := runAccessEdit(t, a, token, editDisableAccess, service); result.Summary["updated"] != 1 {
		t.Fatalf("%+v", result)
	}
	if len(f.libraries) != 0 || !slices.Contains(f.roles, "Login") {
		t.Fatal("Kavita access left, or the login removed", f.libraries, f.roles)
	}
	if countRows(t, s, "SELECT count(*) FROM service_accounts WHERE uuid=? AND keeps_all_libraries=0", service) != 1 {
		t.Fatal("a disabled account would still be given new libraries")
	}
	if result := runAccessEdit(t, a, token, editEnableAccess, service); result.Summary["updated"] != 1 {
		t.Fatalf("%+v", result)
	}
	if !slices.Equal(f.libraries, []int64{2}) || countRows(t, s, "SELECT count(*) FROM service_accounts WHERE uuid=? AND keeps_all_libraries=1", service) != 1 {
		t.Fatal("Re-enable did not restore the libraries and the all-libraries setting", f.libraries)
	}
	if strings.Contains(strings.Join(f.roles, ","), "Admin") {
		t.Fatal("roles changed")
	}
}

// A Disable that also changed another setting on the server is not counted
// as done: MUM records nothing and asks for review.
func TestDisableThatChangedAnotherSettingNeedsReview(t *testing.T) {
	a, s, token, service, f := jellyfinAccessSetup(t)
	f.mu.Lock()
	f.sideEffect = true
	f.mu.Unlock()
	result := runAccessEdit(t, a, token, editDisableAccess, service)
	if result.State != "needs_review" || result.Results[0].Reason != "REMOTE_POLICY_CHANGED" {
		t.Fatalf("%+v", result)
	}
	if countRows(t, s, "SELECT count(*) FROM service_access_suspensions") != 0 {
		t.Fatal("a Disable with an unexpected side effect was recorded")
	}
}

// RomM Disable hides every platform and keeps the login; platforms added
// later are hidden too; Re-enable shows again only what MUM hid.
func TestRomMDisableHidesEveryPlatform(t *testing.T) {
	f := newRomMProvisionFixture(t, "")
	f.created, f.enabled = true, true
	before := int64(9)
	f.platforms = []int64{7, 9}
	f.hidden = []romm.Hidden{{Entity: "platforms", ID: &before}}
	p := &serverConnection{config: ProviderConfig{Type: "romm", URL: f.server.URL + "/proxy", APIKey: "fixture-secret"}, client: f.server.Client()}
	run := func(action string, snapshot json.RawMessage) (editProviderResult, json.RawMessage) {
		t.Helper()
		req := editProviderRequest{Action: action, ID: "2", Name: "reader", Access: snapshot}
		snap, err := p.prepareEditUser(t.Context(), req)
		if err != nil {
			t.Fatal(err)
		}
		if action == editDisableAccess {
			req.Access = snap.Access
		}
		res, err := p.executeEditUser(t.Context(), req, snap, func(string) error { return nil })
		if err != nil {
			t.Fatal(err)
		}
		return res, req.Access
	}
	res, saved := run(editDisableAccess, nil)
	if res.Outcome != "updated" || len(f.hidden) != 2 || !f.enabled {
		t.Fatal("not every platform hidden, or the login changed", res, f.hidden)
	}
	f.platforms = append(f.platforms, 11)
	user, err := p.inspectProvisionedUser(t.Context(), "2", "reader")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.module().(platformHider).HideNewPlatforms(t.Context(), user); err != nil || len(f.hidden) != 3 {
		t.Fatal("a new platform stayed visible", err, f.hidden)
	}
	res, _ = run(editEnableAccess, saved)
	if res.Outcome != "updated" || len(f.hidden) != 1 || *f.hidden[0].ID != 9 {
		t.Fatal("Re-enable did not keep the platform hidden before, or left others hidden", res, f.hidden)
	}
}
