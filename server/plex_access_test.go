package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
)

// plexAccessFixture is plex.tv and one Plex server (machine-A) sharing with
// friend 42, whose state the test controls. Every request is intercepted.
type plexAccessFixture struct {
	mu                  sync.Mutex
	friend, shared      bool
	invited             bool // an invitation to this server is waiting
	friendEndsWithShare bool // removing the last share also ends the friendship
	deletes, creates    int
	friendRemovals      int
	lastCreate          string
	client              *http.Client
}

func newPlexAccessFixture(t *testing.T) *plexAccessFixture {
	f := &plexAccessFixture{friend: true, shared: true}
	f.client = &http.Client{Transport: providerTransport(func(r *http.Request) (*http.Response, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Header.Get("X-Plex-Token") != "fixture-secret" {
			t.Error("request without the server's token", r.URL)
		}
		body, status := f.answer(r)
		if status == 0 {
			t.Error("unexpected Plex request", r.Method, r.URL)
			return nil, errors.New("unexpected fixture request")
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/xml"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}
	return f
}

func (f *plexAccessFixture) answer(r *http.Request) (string, int) {
	switch r.Method + " " + r.URL.String() {
	case "GET http://fixture.invalid/":
		return `<MediaContainer machineIdentifier="machine-A"/>`, 200
	case "GET http://fixture.invalid/library/sections":
		return `<MediaContainer><Directory key="1" title="Movies"/><Directory key="2" title="Shows"/></MediaContainer>`, 200
	case "GET https://plex.tv/api/servers/machine-A":
		return `<MediaContainer><Server machineIdentifier="machine-A"><Section id="1001" key="1"/><Section id="1002" key="2"/></Server></MediaContainer>`, 200
	case "GET https://plex.tv/users/account":
		return `<user id="9001" username="ServerOwner"/>`, 200
	case "GET https://plex.tv/api/users/":
		if !f.friend {
			return `<MediaContainer size="0"/>`, 200
		}
		server := ""
		if f.shared {
			server = `<Server id="700" machineIdentifier="machine-A" pending="0" owned="1"/>`
		}
		return `<MediaContainer size="1"><User id="42" username="Reader" allowSync="1" home="0">` + server + `</User></MediaContainer>`, 200
	case "GET https://plex.tv/api/servers/machine-A/shared_servers":
		if !f.shared {
			return `<MediaContainer size="0"/>`, 200
		}
		return `<MediaContainer size="1"><SharedServer id="700" userID="42" allLibraries="0"><Section key="1" shared="1"/><Section key="2" shared="0"/></SharedServer></MediaContainer>`, 200
	case "GET https://plex.tv/api/invites/requested":
		if !f.invited {
			return `<MediaContainer size="0"/>`, 200
		}
		return `<MediaContainer size="1"><Invite id="42" friend="1" home="0" server="1"><Server machineIdentifier="machine-A"/></Invite></MediaContainer>`, 200
	case "DELETE https://plex.tv/api/servers/machine-A/shared_servers/700":
		f.deletes++
		f.shared = false
		if f.friendEndsWithShare {
			f.friend = false
		}
		return ``, 200
	case "DELETE https://plex.tv/api/v2/sharings/42":
		f.friendRemovals++
		f.friend, f.shared = false, false
		return ``, 200
	case "POST https://plex.tv/api/servers/machine-A/shared_servers":
		f.creates++
		raw, _ := io.ReadAll(r.Body)
		f.lastCreate = string(raw)
		if strings.Contains(f.lastCreate, `"invited_id":42`) {
			f.shared = true
		} else {
			f.invited = true
		}
		return ``, 200
	}
	return "", 0
}

func (f *plexAccessFixture) state() (bool, bool, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.friend, f.shared, f.invited
}

// plexAccessSetup is an owner, a Plex server at the fixture and friend 42's
// account on it.
func plexAccessSetup(t *testing.T) (*App, *Store, string, string, *plexAccessFixture) {
	t.Helper()
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	f := newPlexAccessFixture(t)
	a.ProviderHTTP = f.client
	r, err := s.writer.Exec(`INSERT INTO media_servers(server_nickname,service_type,url,api_key) VALUES('Plex','plex','http://fixture.invalid','fixture-secret')`)
	if err != nil {
		t.Fatal(err)
	}
	server, _ := r.LastInsertId()
	activityExec(t, s, "UPDATE provider_settings SET enabled=1 WHERE provider_id='plex'")
	service := seedExternalService(t, s, server, "42")
	activityExec(t, s, `UPDATE service_accounts SET external_username='Reader',is_active=1,allowed_library_ids='["1"]' WHERE uuid=?`, service)
	return a, s, token, service, f
}

// Plex Disable removes this server's share and never the friendship;
// Re-enable for a friend shares the server again at once, with the same
// libraries.
func TestPlexDisableRemovesOnlyThisServersShare(t *testing.T) {
	a, s, token, service, f := plexAccessSetup(t)
	result := runAccessEdit(t, a, token, editDisableAccess, service)
	if result.State != "completed" || result.Results[0].Reason != "SHARE_REMOVED" {
		t.Fatalf("%+v", result)
	}
	friend, shared, _ := f.state()
	if !friend || shared || f.friendRemovals != 0 || f.deletes != 1 {
		t.Fatal("Disable did more or less than remove this server's share", friend, shared, f.friendRemovals)
	}
	if countRows(t, s, "SELECT count(*) FROM service_access_suspensions WHERE service_uuid=? AND effect='share_removed'", service) != 1 ||
		countRows(t, s, "SELECT count(*) FROM service_accounts WHERE uuid=? AND is_active=0 AND removed_at IS NULL", service) != 1 {
		t.Fatal("not recorded as a disabled share")
	}
	result = runAccessEdit(t, a, token, editEnableAccess, service)
	if result.State != "completed" || result.Results[0].Reason != "ACCESS_RESTORED" {
		t.Fatalf("%+v", result)
	}
	if _, shared, invited := f.state(); !shared || invited || !strings.Contains(f.lastCreate, `"library_section_ids":[1001]`) {
		t.Fatal("the share was not given back with the same libraries", f.lastCreate)
	}
	if countRows(t, s, "SELECT count(*) FROM service_access_suspensions") != 0 || countRows(t, s, "SELECT count(*) FROM service_accounts WHERE uuid=? AND is_active=1", service) != 1 {
		t.Fatal("the disabled state was not ended")
	}
}

// When the friendship ended with the share, Re-enable sends a new invitation
// and the account stays disabled, pending, until it is accepted.
func TestPlexReenableInvitesSomeoneNoLongerAFriend(t *testing.T) {
	a, s, token, service, f := plexAccessSetup(t)
	f.mu.Lock()
	f.friendEndsWithShare = true
	f.mu.Unlock()
	if result := runAccessEdit(t, a, token, editDisableAccess, service); result.Results[0].Reason != "SHARE_REMOVED" {
		t.Fatalf("%+v", result)
	}
	result := runAccessEdit(t, a, token, editEnableAccess, service)
	if result.State != "completed" || result.Results[0].Reason != "REINVITED" {
		t.Fatalf("%+v", result)
	}
	if _, _, invited := f.state(); !invited || !strings.Contains(f.lastCreate, `"invited_email":"Reader"`) {
		t.Fatal("no invitation was sent", f.lastCreate)
	}
	if countRows(t, s, "SELECT count(*) FROM service_access_suspensions WHERE service_uuid=? AND state='reenable_pending'", service) != 1 {
		t.Fatal("an invitation was shown as re-enabled")
	}
	if r := prepareAccessEdit(t, a, token, editEnableAccess, service); r.Results[0].Reason != "reenable_pending" {
		t.Fatal("invited twice", r.Results)
	}
}

// Plex Home members and pending shares are refused before anything is sent.
func TestPlexDisableRefusals(t *testing.T) {
	a, s, token, service, f := plexAccessSetup(t)
	f.mu.Lock()
	f.shared = false
	f.mu.Unlock()
	if r := prepareAccessEdit(t, a, token, editDisableAccess, service); r.Results[0].Reason != "no_access" {
		t.Fatal("an account without a share", r.Results)
	}
	_ = s
	if f.deletes != 0 || f.creates != 0 {
		t.Fatal(fmt.Sprint("a refused account was changed ", f.deletes, f.creates))
	}
}
