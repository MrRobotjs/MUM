package main

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

const (
	plexHomeFriend     = `<MediaContainer size="1"><User id="42" username="Reader" allowSync="0"><Server id="700" machineIdentifier="machine-A" pending="0" owned="1"/></User></MediaContainer>`
	plexHomeMember     = `<MediaContainer size="1"><User id="42" username="Reader" home="1" allowSync="0"><Server id="700" machineIdentifier="machine-A" pending="0" owned="1"/></User></MediaContainer>`
	plexHomeOnlyOwner  = `<MediaContainer><User id="9001" admin="1"/></MediaContainer>`
	plexHomeWithFriend = `<MediaContainer><User id="9001" admin="1"/><User id="42" admin="0"/></MediaContainer>`
	plexNoInvites      = `<MediaContainer size="0"></MediaContainer>`
	plexHomeInvite     = `<MediaContainer size="1"><Invite id="42" friend="0" home="1" server="0"/></MediaContainer>`
)

// plexHomeFixture serves friend 42 with the given friend list, Home users and
// sent invitations; write handles each POST or DELETE and may change them.
type plexHomeFixture struct {
	responses map[string]string
	sends     []string
	stages    []string
}

func newPlexHomeFixture(t *testing.T, friends, home, invites string, write func(f *plexHomeFixture, r *http.Request) error) (*plexHomeFixture, *serverConnection) {
	t.Helper()
	f := &plexHomeFixture{}
	p, _ := plexShareFixture(t, func(m map[string]string) {
		f.responses = m
		m["https://plex.tv/api/users/"] = friends
		m["https://plex.tv/api/home/users"] = home
		m["https://plex.tv/api/invites/requested"] = invites
	})
	original := p.client.Transport
	p.client.Transport = providerTransport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" {
			f.sends = append(f.sends, r.Method+" "+r.URL.String())
			if err := write(f, r); err != nil {
				return nil, err
			}
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
		}
		return original.RoundTrip(r)
	})
	return f, p
}

func (f *plexHomeFixture) run(t *testing.T, p *serverConnection, on bool) editProviderResult {
	t.Helper()
	req := editProviderRequest{Action: "set_plex_home", ID: "42", Name: "Reader", PlexHome: &on}
	snap, err := p.prepareEditUser(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	res, _ := p.executeEditUser(t.Context(), req, snap, func(stage string) error { f.stages = append(f.stages, stage); return nil })
	return res
}

func TestPlexHomeEditInvitesOnce(t *testing.T) {
	f, p := newPlexHomeFixture(t, plexHomeFriend, plexHomeOnlyOwner, plexNoInvites, func(f *plexHomeFixture, r *http.Request) error {
		f.responses["https://plex.tv/api/invites/requested"] = plexHomeInvite
		return nil
	})
	res := f.run(t, p, true)
	if res.Outcome != "updated" || res.Code != "PLEX_HOME_INVITED" || len(f.sends) != 1 || f.sends[0] != "POST https://plex.tv/api/home/users?invitedEmail=Reader" || len(f.stages) != 1 || f.stages[0] != "plex_home_inviting" {
		t.Fatal(res, f.sends, f.stages)
	}
	// The invitation is now waiting: turning Home on again sends nothing.
	if res := f.run(t, p, true); res.Outcome != "unchanged" || res.Code != "PLEX_HOME_INVITED" || len(f.sends) != 1 {
		t.Fatal(res, f.sends)
	}
}

func TestPlexHomeEditLostResponseIsNotResent(t *testing.T) {
	f, p := newPlexHomeFixture(t, plexHomeFriend, plexHomeOnlyOwner, plexNoInvites, func(f *plexHomeFixture, r *http.Request) error {
		f.responses["https://plex.tv/api/invites/requested"] = plexHomeInvite
		return errors.New("connection reset")
	})
	if res := f.run(t, p, true); res.Outcome != "updated" || res.Code != "PLEX_HOME_INVITED" || len(f.sends) != 1 {
		t.Fatal(res, f.sends)
	}
}

func TestPlexHomeEditUnansweredInviteIsUnknown(t *testing.T) {
	f, p := newPlexHomeFixture(t, plexHomeFriend, plexHomeOnlyOwner, plexNoInvites, func(*plexHomeFixture, *http.Request) error {
		return errors.New("connection reset")
	})
	if res := f.run(t, p, true); res.Outcome == "updated" || res.Outcome == "unchanged" || len(f.sends) != 1 {
		t.Fatal(res, f.sends)
	}
}

func TestPlexHomeEditMemberIsUnchanged(t *testing.T) {
	f, p := newPlexHomeFixture(t, plexHomeMember, plexHomeWithFriend, plexNoInvites, func(*plexHomeFixture, *http.Request) error {
		t.Error("write for a member")
		return nil
	})
	if res := f.run(t, p, true); res.Outcome != "unchanged" || len(f.sends) != 0 {
		t.Fatal(res, f.sends)
	}
}

func TestPlexHomeEditRemovesMemberAndKeepsShare(t *testing.T) {
	f, p := newPlexHomeFixture(t, plexHomeMember, plexHomeWithFriend, plexNoInvites, func(f *plexHomeFixture, r *http.Request) error {
		f.responses["https://plex.tv/api/home/users"] = plexHomeOnlyOwner
		f.responses["https://plex.tv/api/users/"] = plexHomeFriend
		return nil
	})
	res := f.run(t, p, false)
	if res.Outcome != "updated" || res.Code != "PLEX_HOME_REMOVED" || len(f.sends) != 1 || f.sends[0] != "DELETE https://plex.tv/api/home/users/42" || len(f.stages) != 1 || f.stages[0] != "plex_home_removing" {
		t.Fatal(res, f.sends, f.stages)
	}
	if res := f.run(t, p, false); res.Outcome != "unchanged" || len(f.sends) != 1 {
		t.Fatal(res, f.sends)
	}
}

func TestPlexHomeEditReportsLostShare(t *testing.T) {
	f, p := newPlexHomeFixture(t, plexHomeMember, plexHomeWithFriend, plexNoInvites, func(f *plexHomeFixture, r *http.Request) error {
		f.responses["https://plex.tv/api/home/users"] = plexHomeOnlyOwner
		f.responses["https://plex.tv/api/users/"] = `<MediaContainer size="0"></MediaContainer>`
		return nil
	})
	if res := f.run(t, p, false); res.Outcome != "unknown" || res.Code != "PLEX_SHARE_LOST" {
		t.Fatal(res)
	}
}

// Checking a lost share again later must not report the edit as done.
func TestPlexHomeReconcileReportsLostShare(t *testing.T) {
	f, p := newPlexHomeFixture(t, plexHomeMember, plexHomeWithFriend, plexNoInvites, func(f *plexHomeFixture, r *http.Request) error {
		f.responses["https://plex.tv/api/home/users"] = plexHomeOnlyOwner
		f.responses["https://plex.tv/api/users/"] = `<MediaContainer size="0"></MediaContainer>`
		return nil
	})
	f.run(t, p, false)
	off := false
	res, _ := p.reconcileEditUser(t.Context(), editProviderRequest{Action: "set_plex_home", ID: "42", Name: "Reader", PlexHome: &off})
	if res.Outcome != "unknown" || res.Code != "PLEX_SHARE_LOST" {
		t.Fatal(res)
	}
}

func TestPlexHomeEditOnlyOnPlex(t *testing.T) {
	on := true
	p := &serverConnection{config: ProviderConfig{Type: "jellyfin", URL: "http://fixture.invalid", APIKey: "fixture"}}
	if _, err := p.prepareEditUser(t.Context(), editProviderRequest{Action: "set_plex_home", ID: "u", Name: "Reader", PlexHome: &on}); !errors.Is(err, errEditSettingUnsupported) {
		t.Fatal(err)
	}
}
