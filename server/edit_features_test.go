package main

import (
	"app/server/providers/kavita"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// featuresFixture is a Jellyfin server with one account "u" whose policy is
// policy. onWrite, when set, changes what the server keeps after a write.
type featuresFixture struct {
	policy  map[string]any
	writes  int
	posted  map[string]any
	onWrite func(map[string]any)
}

func newFeaturesFixture(t *testing.T, policy map[string]any) (*featuresFixture, *serverConnection) {
	f := &featuresFixture{policy: policy}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/System/Info":
			json.NewEncoder(w).Encode(map[string]any{"ServerName": "fixture"})
		case "/Users/u":
			json.NewEncoder(w).Encode(map[string]any{"Id": "u", "Name": "Reader", "Policy": f.policy})
		case "/Users/u/Policy":
			f.writes++
			posted := map[string]any{}
			json.NewDecoder(r.Body).Decode(&posted)
			f.posted = maps.Clone(posted)
			if f.onWrite != nil {
				f.onWrite(posted)
			}
			f.policy = posted
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(500)
		}
	}))
	t.Cleanup(s.Close)
	return f, &serverConnection{config: ProviderConfig{Type: "jellyfin", URL: s.URL, APIKey: "fixture"}, client: s.Client()}
}

func featuresPolicy() map[string]any {
	return map[string]any{"IsAdministrator": false, "IsDisabled": false, "AuthenticationProviderId": "auth", "PasswordResetProviderId": "reset", "EnableAllFolders": false, "EnabledFolders": []string{"books"}, "EnableContentDownloading": false, "EnableLiveTvAccess": true, "BlockedTags": []string{"adult"}}
}

func runFeaturesEdit(t *testing.T, p *serverConnection, req editProviderRequest) editProviderResult {
	t.Helper()
	snap, err := p.prepareEditUser(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	res, _ := p.executeEditUser(context.Background(), req, snap, func(string) error { return nil })
	return res
}

func TestFeaturesEditNilLeavesSettingAlone(t *testing.T) {
	on := true
	f, p := newFeaturesFixture(t, featuresPolicy())
	res := runFeaturesEdit(t, p, editProviderRequest{Action: "update_features", ID: "u", Name: "Reader", AllowDownloads: &on})
	if res.Outcome != "updated" || f.writes != 1 {
		t.Fatalf("%+v writes=%d", res, f.writes)
	}
	if f.posted["EnableContentDownloading"] != true || f.posted["EnableLiveTvAccess"] != true || f.posted["EnableAllFolders"] != false {
		t.Fatal("posted policy", f.posted)
	}
	if folders, _ := f.posted["EnabledFolders"].([]any); len(folders) != 1 || folders[0] != "books" {
		t.Fatal("libraries not kept as read", f.posted["EnabledFolders"])
	}
	if tags, _ := f.posted["BlockedTags"].([]any); len(tags) != 1 {
		t.Fatal("unrelated policy changed", f.posted["BlockedTags"])
	}
}

func TestFeaturesEditUnchangedWhenSettingsMatch(t *testing.T) {
	off, on := false, true
	f, p := newFeaturesFixture(t, featuresPolicy())
	res := runFeaturesEdit(t, p, editProviderRequest{Action: "update_features", ID: "u", Name: "Reader", AllowDownloads: &off, AllowLiveTV: &on})
	if res.Outcome != "unchanged" || f.writes != 0 {
		t.Fatalf("%+v writes=%d", res, f.writes)
	}
}

func TestFeaturesEditVerifiesSettingsOnReadback(t *testing.T) {
	off := false
	f, p := newFeaturesFixture(t, featuresPolicy())
	// The server accepts the write but keeps Live TV on.
	f.onWrite = func(kept map[string]any) { kept["EnableLiveTvAccess"] = true }
	res := runFeaturesEdit(t, p, editProviderRequest{Action: "update_features", ID: "u", Name: "Reader", AllowLiveTV: &off})
	if res.Outcome == "updated" || res.Outcome == "unchanged" {
		t.Fatalf("unapplied write reported as %+v", res)
	}
}

func TestFeaturesEditKeepsOtherPolicy(t *testing.T) {
	on := true
	f, p := newFeaturesFixture(t, featuresPolicy())
	f.onWrite = func(kept map[string]any) { kept["BlockedTags"] = []string{} }
	res := runFeaturesEdit(t, p, editProviderRequest{Action: "update_features", ID: "u", Name: "Reader", AllowDownloads: &on})
	if res.Outcome != "unknown" || res.Code != "REMOTE_POLICY_CHANGED" {
		t.Fatalf("%+v", res)
	}
}

func TestFeaturesEditRefusesUnsupportedSetting(t *testing.T) {
	on := true
	// Komga cannot change these settings at all.
	p := &serverConnection{config: ProviderConfig{Type: "komga", URL: "http://fixture.invalid", APIKey: "fixture"}}
	if _, err := p.prepareEditUser(context.Background(), editProviderRequest{Action: "update_features", ID: "u", Name: "Reader", AllowDownloads: &on}); !errors.Is(err, errEditSettingUnsupported) || editAccessRefusal(err) != "setting_unsupported" {
		t.Fatal(err)
	}
}

func TestFeaturesEditRefusesUnknownCurrentValue(t *testing.T) {
	on := true
	policy := featuresPolicy()
	delete(policy, "EnableContentDownloading")
	f, p := newFeaturesFixture(t, policy)
	_, err := p.prepareEditUser(context.Background(), editProviderRequest{Action: "update_features", ID: "u", Name: "Reader", AllowDownloads: &on})
	if !errors.Is(err, errEditSettingUnknown) || editAccessRefusal(err) != "setting_unknown" || f.writes != 0 {
		t.Fatal(err, f.writes)
	}
}

func TestFeaturesCapabilitiesFollowModules(t *testing.T) {
	want := map[string][2]bool{"plex": {true, true}, "jellyfin": {true, true}, "emby": {true, true}, "kavita": {true, false}, "audiobookshelf": {true, false}, "komga": {false, false}, "romm": {false, false}}
	for _, m := range mediaModules {
		expect, listed := want[m.Definition.ID]
		if !listed {
			continue
		}
		caps := moduleCapabilities(m)
		downloads, liveTV := false, false
		for _, c := range caps {
			downloads = downloads || c == "users.downloads.update"
			liveTV = liveTV || c == "users.live_tv.update"
		}
		if downloads != expect[0] || liveTV != expect[1] {
			t.Fatal(m.Definition.ID, caps)
		}
	}
}

// A Features edit goes through review like a library edit: MUM accounts are
// skipped, the server account is written once and MUM keeps the new value.
func TestEditFeaturesThroughReview(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	owner, _ := s.Authenticate(t.Context(), token)
	f, p := newFeaturesFixture(t, featuresPolicy())
	a.ProviderHTTP = p.client
	server := seedServer(t, s)
	activityExec(t, s, "UPDATE media_servers SET url=?,api_key='fixture-secret' WHERE id=?", p.config.URL, server)
	reader := seedService(t, s, server)
	activityExec(t, s, "UPDATE service_accounts SET external_user_id='u',external_username='Reader' WHERE uuid=?", reader)
	local, err := s.CreateAccount(t.Context(), owner.UUID, "local-viewer", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	w := apiRequest(a, "POST", "/api/users/edit/prepare", token, map[string]any{"request_id": newUUID(), "user_uuids": []string{reader, local}, "operation": map[string]any{"action": "update_features", "allow_downloads": true}}, nil)
	var prepared struct{ Data editReceipt }
	if err := json.Unmarshal(w.Body.Bytes(), &prepared); err != nil || w.Code != 201 {
		t.Fatalf("prepare %d %s", w.Code, w.Body.String())
	}
	reasons := map[string]string{}
	for _, result := range prepared.Data.Results {
		reasons[result.UUID] = result.Outcome + "/" + result.Reason
	}
	if reasons[reader] != "pending/" || reasons[local] != "skipped/service_only" || len(prepared.Data.Effects) == 0 {
		t.Fatal(reasons, prepared.Data.Effects)
	}
	if w := apiRequest(a, "POST", "/api/edit-operations/"+prepared.Data.ID+"/execute", token, map[string]any{"revision": prepared.Data.Revision, "acknowledge_effects": true}, nil); w.Code != 202 {
		t.Fatalf("execute %d %s", w.Code, w.Body.String())
	}
	if receipt := waitEdit(t, a, token, prepared.Data.ID); receipt.Summary["updated"] != 1 || f.writes != 1 {
		t.Fatal(receipt, f.writes)
	}
	var downloads, known bool
	var liveTV any
	if err := s.reader.QueryRow("SELECT allow_downloads,coalesce(json_extract(service_settings,'$.download_policy_known'),0),json_extract(service_settings,'$.allow_live_tv') FROM service_accounts WHERE uuid=?", reader).Scan(&downloads, &known, &liveTV); err != nil || !downloads || !known || liveTV != nil {
		t.Fatal(downloads, known, liveTV, err)
	}
}

func TestFeaturesEditKavitaDownloads(t *testing.T) {
	off, on := false, true
	f := newKavitaProvisionFixture(t, "")
	f.confirmed = true
	f.name = "Reader"
	f.roles = []string{"Pleb", "Login", "Download", "Bookmark"}
	f.libraries = []int64{2}
	f.age = kavita.AgeRestriction{AgeRating: 12, IncludeUnknowns: false}
	p := &serverConnection{config: ProviderConfig{Type: "kavita", URL: f.server.URL, APIKey: "fixture-secret"}, client: f.server.Client()}
	if _, err := p.prepareEditUser(t.Context(), editProviderRequest{Action: "update_features", ID: "17", Name: "Reader", AllowLiveTV: &on}); !errors.Is(err, errEditSettingUnsupported) {
		t.Fatal("Live TV accepted on Kavita", err)
	}
	res := runFeaturesEdit(t, p, editProviderRequest{Action: "update_features", ID: "17", Name: "Reader", AllowDownloads: &off})
	if res.Outcome != "updated" || slices.Contains(f.roles, "Download") || !slices.Contains(f.roles, "Bookmark") || !slices.Equal(f.libraries, []int64{2}) || f.age.AgeRating != 12 {
		t.Fatal(res, f.roles, f.libraries, f.age)
	}
	res = runFeaturesEdit(t, p, editProviderRequest{Action: "update_features", ID: "17", Name: "Reader", AllowDownloads: &on})
	if res.Outcome != "updated" || !slices.Contains(f.roles, "Download") {
		t.Fatal(res, f.roles)
	}
}

func TestFeaturesEditAudiobookshelfDownloads(t *testing.T) {
	off, on := false, true
	f := newABSProvisionFixture(t, "")
	f.created = true
	f.active = true
	f.name = "Reader"
	f.permissions = map[string]bool{"download": true, "update": true, "delete": false, "upload": false, "createEreader": false, "accessAllLibraries": false, "accessAllTags": false, "accessExplicitContent": true, "selectedTagsNotAccessible": true}
	f.libraries = []string{"abs-books"}
	f.tags = []string{"restricted"}
	p := &serverConnection{config: ProviderConfig{Type: "audiobookshelf", URL: f.server.URL + "/proxy", APIKey: "fixture-secret"}, client: f.server.Client()}
	if _, err := p.prepareEditUser(t.Context(), editProviderRequest{Action: "update_features", ID: "abs-user", Name: "Reader", AllowLiveTV: &on}); !errors.Is(err, errEditSettingUnsupported) {
		t.Fatal("Live TV accepted on Audiobookshelf", err)
	}
	res := runFeaturesEdit(t, p, editProviderRequest{Action: "update_features", ID: "abs-user", Name: "Reader", AllowDownloads: &off})
	if res.Outcome != "updated" || f.permissions["download"] || !f.permissions["update"] || len(f.tags) != 1 || !slices.Equal(f.libraries, []string{"abs-books"}) {
		t.Fatal(res, f.permissions, f.libraries, f.tags)
	}
}

// plexFeaturesFixture is a Plex friend 42 sharing this server; write is told
// about each settings PUT and returns the friend XML Plex keeps afterwards.
func plexFeaturesFixture(t *testing.T, friend string, write func(*http.Request) string) (*serverConnection, *int) {
	t.Helper()
	var responses map[string]string
	p, _ := plexShareFixture(t, func(m map[string]string) {
		responses = m
		m["https://plex.tv/api/users/"] = friend
	})
	writes := 0
	original := p.client.Transport
	p.client.Transport = providerTransport(func(r *http.Request) (*http.Response, error) {
		if r.Method == "POST" || r.Method == "PUT" {
			writes++
			responses["https://plex.tv/api/users/"] = write(r)
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
		}
		return original.RoundTrip(r)
	})
	return p, &writes
}

const plexFriend = `<MediaContainer size="1"><User id="42" username="Reader" title="Reader" allowSync="0" allowTuners="0" allowChannels="1" allowCameraUpload="0" allowSubtitleAdmin="1" filterAll="" filterMovies="label=kids" filterMusic="" filterPhotos="" filterTelevision="contentRating=TV-PG"><Server id="700" machineIdentifier="machine-A" pending="0" owned="1"/></User></MediaContainer>`

// plexSettingsSent decodes a sharing settings request, which must name the
// friend by username and resend every setting.
func plexSettingsSent(t *testing.T, r *http.Request) map[string]any {
	t.Helper()
	if r.Method != "POST" || r.URL.String() != "https://clients.plex.tv/api/v2/sharing_settings" {
		t.Error("settings request", r.Method, r.URL)
	}
	var body struct {
		Settings map[string]any `json:"settings"`
		Invited  string         `json:"invitedEmail"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Invited != "Reader" || len(body.Settings) != 10 {
		t.Error("settings body", err, body)
	}
	return body.Settings
}

func TestFeaturesEditPlexWritesFriendSettings(t *testing.T) {
	on := true
	p, writes := plexFeaturesFixture(t, plexFriend, func(r *http.Request) string {
		sent := plexSettingsSent(t, r)
		want := map[string]any{"allowSync": true, "allowTuners": float64(0), "allowChannels": true, "allowCameraUpload": false, "allowSubtitleAdmin": true, "filterAll": nil, "filterMovies": "label=kids", "filterMusic": "", "filterPhotos": "", "filterTelevision": "contentRating=TV-PG"}
		if !maps.Equal(sent, want) {
			t.Error("other settings not kept", sent)
		}
		return strings.Replace(plexFriend, `allowSync="0"`, `allowSync="1"`, 1)
	})
	res := runFeaturesEdit(t, p, editProviderRequest{Action: "update_features", ID: "42", Name: "Reader", AllowDownloads: &on})
	if res.Outcome != "updated" || *writes != 1 {
		t.Fatal(res, *writes)
	}
	// Running it again finds nothing to change.
	if res := runFeaturesEdit(t, p, editProviderRequest{Action: "update_features", ID: "42", Name: "Reader", AllowDownloads: &on}); res.Outcome != "unchanged" || *writes != 1 {
		t.Fatal(res, *writes)
	}
}

func TestFeaturesEditPlexLiveTV(t *testing.T) {
	on := true
	p, writes := plexFeaturesFixture(t, plexFriend, func(r *http.Request) string {
		if sent := plexSettingsSent(t, r); sent["allowTuners"] != float64(1) || sent["allowSync"] != false {
			t.Error("live tv request", sent)
		}
		return strings.Replace(plexFriend, `allowTuners="0"`, `allowTuners="1"`, 1)
	})
	if res := runFeaturesEdit(t, p, editProviderRequest{Action: "update_features", ID: "42", Name: "Reader", AllowLiveTV: &on}); res.Outcome != "updated" || *writes != 1 {
		t.Fatal(res, *writes)
	}
}

func TestFeaturesEditPlexReportsOtherChanges(t *testing.T) {
	on := true
	p, _ := plexFeaturesFixture(t, plexFriend, func(*http.Request) string {
		changed := strings.Replace(plexFriend, `allowSync="0"`, `allowSync="1"`, 1)
		return strings.Replace(changed, `filterMovies="label=kids"`, `filterMovies=""`, 1)
	})
	if res := runFeaturesEdit(t, p, editProviderRequest{Action: "update_features", ID: "42", Name: "Reader", AllowDownloads: &on}); res.Outcome != "unknown" || res.Code != "REMOTE_POLICY_CHANGED" {
		t.Fatal(res)
	}
}

func TestFeaturesEditPlexRefusesUnreportedSetting(t *testing.T) {
	on := true
	friend := strings.Replace(plexFriend, ` allowTuners="0"`, ``, 1)
	p, writes := plexFeaturesFixture(t, friend, func(*http.Request) string { return friend })
	if _, err := p.prepareEditUser(t.Context(), editProviderRequest{Action: "update_features", ID: "42", Name: "Reader", AllowLiveTV: &on}); !errors.Is(err, errEditSettingUnknown) || *writes != 0 {
		t.Fatal(err, *writes)
	}
	// Every setting is sent back, so one the friend list leaves out would be
	// reset: Downloads cannot change either.
	friend = strings.Replace(plexFriend, ` allowSubtitleAdmin="1"`, ``, 1)
	p, writes = plexFeaturesFixture(t, friend, func(*http.Request) string { return friend })
	if _, err := p.prepareEditUser(t.Context(), editProviderRequest{Action: "update_features", ID: "42", Name: "Reader", AllowDownloads: &on}); !errors.Is(err, errEditSettingUnknown) || *writes != 0 {
		t.Fatal(err, *writes)
	}
}

// The user details carry Downloads, Live TV and Plex Home when the server
// reported them, and null otherwise.
func TestUserDetailsReportFeatures(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	owner, _ := s.Authenticate(t.Context(), token)
	server := seedServer(t, s)
	known, unknown := seedService(t, s, server), seedService(t, s, server)
	activityExec(t, s, `UPDATE service_accounts SET allow_downloads=1,service_settings='{"download_policy_known":true,"live_tv_known":true,"allow_live_tv":false,"plex_home":true}' WHERE uuid=?`, known)
	activityExec(t, s, `UPDATE service_accounts SET allow_downloads=0,service_settings='{"download_policy_known":false}' WHERE uuid=?`, unknown)
	local, err := s.CreateAccount(t.Context(), owner.UUID, "local-viewer", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string][3]any{known: {true, false, true}, unknown: {nil, nil, nil}, local: {nil, nil, nil}} {
		data := responseData(t, apiRequest(a, "GET", "/api/users/"+id, token, nil, nil))
		if data["allow_downloads"] != want[0] || data["allow_live_tv"] != want[1] || data["plex_home"] != want[2] {
			t.Fatal(id, data["allow_downloads"], data["allow_live_tv"], data["plex_home"])
		}
	}
}

// Settings are safe to send again, so a check that finds the old values ends
// the edit as not applied and the admin can try again.
func TestFeaturesReconcileReportsNotApplied(t *testing.T) {
	on := true
	p, _ := plexFeaturesFixture(t, plexFriend, func(*http.Request) string { return plexFriend })
	req := editProviderRequest{Action: "update_features", ID: "42", Name: "Reader", AllowDownloads: &on}
	if res, _ := p.reconcileEditUser(context.Background(), req); res.Outcome != "failed" || res.Code != "REMOTE_NOT_APPLIED" {
		t.Fatal("plex", res)
	}
	_, j := newFeaturesFixture(t, featuresPolicy())
	off := false
	if res, _ := j.reconcileEditUser(context.Background(), editProviderRequest{Action: "update_features", ID: "u", Name: "Reader", AllowLiveTV: &off}); res.Outcome != "failed" || res.Code != "REMOTE_NOT_APPLIED" {
		t.Fatal("jellyfin", res)
	}
}
