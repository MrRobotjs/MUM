package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

const (
	tofaReaderID = "c2dd09d7-0000-4000-8000-000000000001"
	tofaGrantID  = "6998ec6f-0000-4000-8000-000000000002"
	tofaLibrary  = "0a0a0a0a-0000-4000-8000-000000000003"
)

// tofaAccessFixture is a Tofa server sharing three libraries with one guest,
// behaving as a real one does: a revoke ends the grant at once but the user
// stays listed until Tofa marks them removed, an invitation can be refused
// while a revoke settles, and accepting brings the same user back.
type tofaAccessFixture struct {
	mu                      sync.Mutex
	granted, invited, admin bool
	refuseNextInvite        bool
	// queueInvites makes Tofa hold new invitations back (state waiting):
	// they show in the onboarding list only, not as sharing invites.
	queueInvites     bool
	queued           bool
	revokes, invites int
	lastInvite       map[string]any
	server           *httptest.Server
}

func newTofaAccessFixture(t *testing.T) *tofaAccessFixture {
	f := &tofaAccessFixture{granted: true}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer fixture-key" {
			w.WriteHeader(401)
			return
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/users":
			fmt.Fprintf(w, `[{"id":"%s","username":"reader","email":"reader@example.invalid","disabled":false,"removed":false,"is_admin":%v,"preferences":{}},
			 {"id":"00000000-0000-4000-8000-0000000000ad","username":"owner","email":"owner@example.invalid","disabled":false,"removed":false,"is_admin":true,"preferences":{}}]`, tofaReaderID, f.admin)
		case "GET /api/v1/sharing":
			grants, invites := "", ""
			if f.granted {
				grants = fmt.Sprintf(`{"id":"%s","email":"reader@example.invalid","status":"active","role":"guest","unrestricted_libraries":false,"library_ids":["%s"]}`, tofaGrantID, tofaLibrary)
			}
			if f.invited {
				invites = `{"id":"7ad0efcb-0000-4000-8000-000000000004","email":"reader@example.invalid","status":"pending"}`
			}
			fmt.Fprintf(w, `{"grants":[%s],"invites":[%s],"total":%d}`, grants, invites, len(strings.Fields(grants+" "+invites)))
		case "GET /api/v1/onboarding/invites":
			if f.queued {
				fmt.Fprint(w, `[{"id":"704b2c2a-0000-4000-8000-000000000006","email":"reader@example.invalid","state":"waiting"}]`)
				return
			}
			fmt.Fprint(w, `[]`)
		case "DELETE /api/v1/sharing/grants/" + tofaGrantID:
			f.revokes++
			f.granted = false
		case "POST /api/v1/onboarding/invites":
			f.invites++
			if f.refuseNextInvite {
				f.refuseNextInvite = false
				w.WriteHeader(409)
				fmt.Fprint(w, `{"code":"conflict"}`)
				return
			}
			json.NewDecoder(r.Body).Decode(&f.lastInvite)
			w.WriteHeader(201)
			if f.queueInvites {
				f.queued = true
				fmt.Fprint(w, `{"id":"704b2c2a-0000-4000-8000-000000000006","email":"reader@example.invalid","state":"waiting"}`)
				return
			}
			f.invited = true
			fmt.Fprint(w, `{"id":"280992c9-0000-4000-8000-000000000005","email":"reader@example.invalid","state":"invited"}`)
		case "GET /api/v1/users/me":
			// The key belongs to an account the fixture does not list.
			w.WriteHeader(404)
		default:
			t.Errorf("unexpected Tofa request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(500)
		}
	}))
	t.Cleanup(f.server.Close)
	return f
}

func tofaAccessSetup(t *testing.T) (*App, *Store, string, string, *tofaAccessFixture) {
	t.Helper()
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	f := newTofaAccessFixture(t)
	r, err := s.writer.Exec(`INSERT INTO media_servers(server_nickname,service_type,url,api_key) VALUES('Tofa','tofa',?,'fixture-key')`, f.server.URL)
	if err != nil {
		t.Fatal(err)
	}
	server, _ := r.LastInsertId()
	activityExec(t, s, "UPDATE provider_settings SET enabled=1 WHERE provider_id='tofa'")
	service := seedExternalService(t, s, server, tofaReaderID)
	activityExec(t, s, `UPDATE service_accounts SET external_username='reader',is_active=1 WHERE uuid=?`, service)
	return a, s, token, service, f
}

// Tofa Disable revokes the grant; Re-enable invites again with the same
// libraries and the account stays disabled, pending, until it is accepted,
// when a sync sees the same user back with a grant.
func TestTofaDisableRevokesTheGrantAndReenableInvites(t *testing.T) {
	a, s, token, service, f := tofaAccessSetup(t)
	result := runAccessEdit(t, a, token, editDisableAccess, service)
	if result.State != "completed" || result.Results[0].Reason != "SHARE_REMOVED" || f.revokes != 1 {
		t.Fatalf("%+v revokes=%d", result, f.revokes)
	}
	if countRows(t, s, "SELECT count(*) FROM service_access_suspensions WHERE service_uuid=? AND effect='share_removed' AND json_extract(before_access,'$.access.library_ids[0]')=?", service, tofaLibrary) != 1 {
		t.Fatal("the grant's libraries were not saved")
	}
	// Tofa still lists the user just after the revoke; without a grant, a
	// sync does not take that as access back.
	server := int64(countRows(t, s, "SELECT server_id FROM service_accounts WHERE uuid=?", service))
	if err := syncTofaUsers(t, a, token, server); err != nil {
		t.Fatal(err)
	}
	if countRows(t, s, "SELECT count(*) FROM service_access_suspensions WHERE service_uuid=?", service) != 1 {
		t.Fatal("a sync right after the revoke ended the disabled state")
	}
	// Tofa refuses an invitation while it settles a revoke: nothing pending
	// is recorded, and trying again works.
	f.mu.Lock()
	f.refuseNextInvite = true
	f.mu.Unlock()
	if result := runAccessEdit(t, a, token, editEnableAccess, service); result.Results[0].Reason != "INVITE_REFUSED_TRY_AGAIN" {
		t.Fatalf("%+v", result)
	}
	result = runAccessEdit(t, a, token, editEnableAccess, service)
	if result.State != "completed" || result.Results[0].Reason != "REINVITED" {
		t.Fatalf("%+v", result)
	}
	if f.lastInvite["email"] != "reader@example.invalid" || f.lastInvite["unrestricted_libraries"] != false || fmt.Sprint(f.lastInvite["library_ids"]) != "["+tofaLibrary+"]" {
		t.Fatal("the invitation does not carry the saved libraries", f.lastInvite)
	}
	if countRows(t, s, "SELECT count(*) FROM service_access_suspensions WHERE service_uuid=? AND state='reenable_pending'", service) != 1 {
		t.Fatal("an invitation was shown as re-enabled")
	}
	// Accepted: the same user is back with a grant.
	f.mu.Lock()
	f.invited, f.granted = false, true
	f.mu.Unlock()
	if err := syncTofaUsers(t, a, token, server); err != nil {
		t.Fatal(err)
	}
	if countRows(t, s, "SELECT count(*) FROM service_access_suspensions") != 0 || countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='service.access.reenabled'") != 1 {
		t.Fatal("acceptance did not end the disabled state")
	}
}

// Tofa administrators are refused before anything is sent.
func TestTofaDisableRefusesAdministrators(t *testing.T) {
	a, _, token, service, f := tofaAccessSetup(t)
	f.mu.Lock()
	f.admin = true
	f.mu.Unlock()
	if r := prepareAccessEdit(t, a, token, editDisableAccess, service); r.Results[0].Reason != "server_admin" || f.revokes != 0 {
		t.Fatal(r.Results)
	}
}

func syncTofaUsers(t *testing.T, a *App, token string, server int64) error {
	t.Helper()
	return syncPlexUsers(t, a, token, server)
}

// Tofa holds back a second invitation to the same address for a while
// (state waiting). That is a pending invitation too: Re-enable records it as
// pending instead of an uncertain result.
func TestTofaReenableCountsAQueuedInvitationAsPending(t *testing.T) {
	a, s, token, service, f := tofaAccessSetup(t)
	runAccessEdit(t, a, token, editDisableAccess, service)
	f.mu.Lock()
	f.queueInvites = true
	f.mu.Unlock()
	result := runAccessEdit(t, a, token, editEnableAccess, service)
	if result.State != "completed" || result.Results[0].Reason != "REINVITED" {
		t.Fatalf("%+v", result)
	}
	if countRows(t, s, "SELECT count(*) FROM service_access_suspensions WHERE service_uuid=? AND state='reenable_pending'", service) != 1 {
		t.Fatal("a queued invitation was not recorded as pending")
	}
}
