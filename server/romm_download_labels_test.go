package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func rommLabelFixture(t *testing.T) (*App, *Store, string, int64, *rommPermissionFixture) {
	t.Helper()
	f := newRomMPermissionFixture(t, "")
	a, s := testApp(t)
	a.ProviderHTTP = f.server.Client()
	token, _ := bootstrapOwner(t, a)
	id := createManagedServer(t, a, token, "romm", f.server.URL+"/proxy")
	return a, s, token, id, f
}
func syncRomMLabel(t *testing.T, a *App, token string, id int64, want int) {
	t.Helper()
	w := apiRequest(a, "POST", fmt.Sprintf("/api/servers/%d/sync", id), token, nil, nil)
	if w.Code != want {
		t.Fatal(w.Code, w.Body.String())
	}
}

// downloadBadge names the one account a test server has and whether it has
// the Downloads badge.
func downloadBadge(t *testing.T, s *Store, id int64) (string, bool) {
	t.Helper()
	var service string
	var badge bool
	if err := s.reader.QueryRow(`SELECT uuid,EXISTS(SELECT 1 FROM service_account_badges b WHERE b.service_uuid=a.uuid AND b.badge='downloads') FROM service_accounts a WHERE server_id=? ORDER BY external_user_id LIMIT 1`, id).Scan(&service, &badge); err != nil {
		t.Fatal(err)
	}
	return service, badge
}
func rommLabelState(t *testing.T, s *Store, id int64) string {
	t.Helper()
	var value string
	if err := s.reader.QueryRow(`SELECT json_object('server',(SELECT json_array(revision,last_sync_at) FROM media_servers WHERE id=?),
 'accounts',(SELECT json_group_array(json_array(uuid,external_user_id,is_active,allow_downloads,service_settings)) FROM service_accounts WHERE server_id=?),
 'badges',(SELECT json_group_array(json_array(service_uuid,badge)) FROM service_account_badges),
 'members',(SELECT json_group_array(json_array(service_uuid,role_id)) FROM service_account_roles),
 'audit',(SELECT count(*) FROM audit_events))`, id, id).Scan(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

// The Downloads badge follows what the server reports; roles people gave the
// account are left alone.
func TestRomMDownloadBadgeFollowsReportedPermission(t *testing.T) {
	a, s, token, id, f := rommLabelFixture(t)
	if _, err := s.writer.Exec("INSERT INTO admin_roles(id,name) VALUES('manual-label','Friend')"); err != nil {
		t.Fatal(err)
	}
	syncRomMLabel(t, a, token, id, 200)
	service, badge := downloadBadge(t, s, id)
	if !badge {
		t.Fatal("reported permission gave no badge")
	}
	if _, err := s.writer.Exec("INSERT INTO service_account_roles VALUES(?,'manual-label')", service); err != nil {
		t.Fatal(err)
	}
	syncRomMLabel(t, a, token, id, 200)
	var audits int
	s.reader.QueryRow("SELECT count(*) FROM audit_events WHERE action='provider.badges.reconcile'").Scan(&audits)
	if audits != 1 {
		t.Fatal("unchanged sync recorded a badge change", audits)
	}
	f.setVariant("deny")
	syncRomMLabel(t, a, token, id, 200)
	if same, badge := downloadBadge(t, s, id); same != service || badge {
		t.Fatal("reported denial kept the badge")
	}
	f.setVariant("grant")
	syncRomMLabel(t, a, token, id, 200)
	var manual bool
	if err := s.reader.QueryRow("SELECT EXISTS(SELECT 1 FROM service_account_roles WHERE service_uuid=? AND role_id='manual-label')", service).Scan(&manual); err != nil || !manual {
		t.Fatal("badge sync changed roles", err)
	}
	if _, badge := downloadBadge(t, s, id); !badge {
		t.Fatal("grant did not restore the badge")
	}
}

// Failed, unknown and absent reports never change the badge.
func TestSyncLeavesUnreportedBadges(t *testing.T) {
	a, s, token, id, f := rommLabelFixture(t)
	syncRomMLabel(t, a, token, id, 200)
	service, _ := downloadBadge(t, s, id)
	for _, variant := range []string{"identity", "missing-overrides", "catalog", "policy-error", "too-many-users"} {
		t.Run(variant, func(t *testing.T) {
			before := rommLabelState(t, s, id)
			f.setVariant(variant)
			want := 409
			if variant == "policy-error" {
				want = 502
			}
			syncRomMLabel(t, a, token, id, want)
			if rommLabelState(t, s, id) != before {
				t.Fatal("failed snapshot changed badges")
			}
		})
	}
	f.setVariant("")
	for _, account := range []ProviderUser{{ID: "2"}, {ID: "2", Access: &ProviderUserAccess{DownloadsKnown: false}}} {
		before := rommLabelState(t, s, id)
		err := s.write(t.Context(), func(tx *sql.Tx) error {
			changes, err := reconcileServiceBadges(t.Context(), tx, "romm", service, account)
			if len(changes) != 0 {
				t.Fatal("unknown permission changed a badge")
			}
			return err
		})
		if err != nil || rommLabelState(t, s, id) != before {
			t.Fatal("unknown permission modified state", err)
		}
	}
	f.setVariant("disabled")
	syncRomMLabel(t, a, token, id, 200)
	if _, badge := downloadBadge(t, s, id); !badge {
		t.Fatal("inactive flag inferred a denial")
	}
	var empty atomic.Bool
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if empty.Load() && r.URL.Path == "/proxy/api/users" {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, "[]")
			return
		}
		f.server.Config.Handler.ServeHTTP(w, r)
	}))
	defer proxy.Close()
	if _, err := s.writer.Exec("UPDATE media_servers SET url=?,revision=revision+1 WHERE id=?", proxy.URL+"/proxy", id); err != nil {
		t.Fatal(err)
	}
	a.ProviderHTTP = proxy.Client()
	empty.Store(true)
	syncRomMLabel(t, a, token, id, 200)
	var retained bool
	if err := s.reader.QueryRow("SELECT is_active=0 AND EXISTS(SELECT 1 FROM service_account_badges WHERE service_uuid=? AND badge='downloads') FROM service_accounts WHERE uuid=?", service, service).Scan(&retained); err != nil || !retained {
		t.Fatal("absent user lost its last badge", err)
	}
}

func TestManualServerSyncRequiresOriginatingSessionBeforeProviderIO(t *testing.T) {
	a, s, token, id, _ := rommLabelFixture(t)
	owner, _ := s.Authenticate(t.Context(), token)
	server, err := a.loadServer(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.CreateAccount(t.Context(), owner.UUID, "other-origin", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	session, err := s.issueSession(t.Context(), other, false)
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	a.ProviderHTTP = &http.Client{Transport: providerTransport(func(r *http.Request) (*http.Response, error) { calls.Add(1); return http.DefaultTransport.RoundTrip(r) })}
	for _, access := range []string{"", session.Access} {
		if _, err = a.syncServer(t.Context(), owner.UUID, access, server, true, true); err == nil {
			t.Fatal("unbound session authorized sync")
		}
	}
	if _, err = s.writer.Exec("DELETE FROM app_sessions WHERE user_uuid=?", owner.UUID); err != nil {
		t.Fatal(err)
	}
	if _, err = a.syncServer(t.Context(), owner.UUID, token, server, true, true); err == nil {
		t.Fatal("revoked session authorized sync")
	}
	if calls.Load() != 0 {
		t.Fatal("unauthorized preflight dispatched provider requests", calls.Load())
	}
}

// Each server's accounts get their own badges.
func TestRomMDownloadBadgesStayWithTheirServer(t *testing.T) {
	a, s, token, first, f := rommLabelFixture(t)
	syncRomMLabel(t, a, token, first, 200)
	secondFixture := newRomMPermissionFixture(t, "deny")
	w := apiRequest(a, "POST", "/api/servers", token, map[string]any{"server_nickname": "second-romm", "service_type": "romm", "url": secondFixture.server.URL + "/proxy", "api_key": "fixture-secret", "is_active": true}, nil)
	second := int64(responseData(t, w)["id"].(float64))
	a.ProviderHTTP = secondFixture.server.Client()
	syncRomMLabel(t, a, token, second, 200)
	firstService, firstBadge := downloadBadge(t, s, first)
	secondService, secondBadge := downloadBadge(t, s, second)
	if firstService == secondService || !firstBadge || secondBadge {
		t.Fatal("servers' facts mixed up")
	}
	f.setVariant("deny")
	a.ProviderHTTP = f.server.Client()
	syncRomMLabel(t, a, token, first, 200)
	secondFixture.setVariant("grant")
	a.ProviderHTTP = secondFixture.server.Client()
	syncRomMLabel(t, a, token, second, 200)
	var holder string
	if err := s.reader.QueryRow("SELECT service_uuid FROM service_account_badges WHERE badge='downloads'").Scan(&holder); err != nil || holder != secondService {
		t.Fatal("wrong account kept the badge", holder, err)
	}
	response := apiRequest(a, "GET", "/api/providers", token, nil, nil)
	var data struct {
		Data []struct {
			ID           string   `json:"id"`
			Capabilities []string `json:"capabilities"`
		} `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	for _, provider := range data.Data {
		has := false
		for _, capability := range provider.Capabilities {
			has = has || capability == "labels.downloads.sync"
		}
		if has != supportsDownloadLabels(provider.ID) {
			t.Fatal(provider)
		}
	}
}
