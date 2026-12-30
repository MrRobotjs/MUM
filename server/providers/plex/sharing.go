package plex

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"app/server/providers/provider"
)

// plex.tv sharing API: the server owner's friends, the server's shares,
// pending invitations and the share writes. Endpoints are fixed here, never
// configurable or taken from upstream redirects. MUM's core decides what to
// share and records every step before a write; this file only reads and
// sends.

const cloudAPI = "https://plex.tv/api"

// Friend is one entry of the owner's friend list. Every attribute is kept,
// read with Attr, so callers that compare a friend's complete record before
// and after a change see every attribute.
type Friend struct {
	Attrs   []xml.Attr     `xml:",any,attr"`
	Servers []FriendServer `xml:"Server"`
}

// Attr returns the named attribute, or "" when it is absent.
func (f Friend) Attr(name string) string {
	for _, a := range f.Attrs {
		if a.Name.Space == "" && a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// restricted reports whether the friend is kept from titles in the libraries
// shared with them, by a rating or label filter or as a managed user, and
// whether plex.tv said so: a friend without the filters is not known.
func (f Friend) restricted() (restricted, known bool) {
	filters := 0
	for _, a := range f.Attrs {
		if a.Name.Space != "" {
			continue
		}
		switch a.Name.Local {
		case "filterAll", "filterMovies", "filterMusic", "filterPhotos", "filterTelevision":
			filters++
			restricted = restricted || a.Value != ""
		case "restricted":
			value, ok := ExplicitBool(a.Value)
			restricted = restricted || value || !ok
		}
	}
	return restricted, filters == 5
}

// AttrsExcept returns every attribute except the named ones.
func (f Friend) AttrsExcept(names ...string) []xml.Attr {
	result := []xml.Attr{}
	for _, a := range f.Attrs {
		if a.Name.Space != "" || !slices.Contains(names, a.Name.Local) {
			result = append(result, a)
		}
	}
	return result
}

// FriendServer is a server a friend or invitation refers to.
type FriendServer struct {
	Name    string `xml:"name,attr"`
	ID      string `xml:"id,attr"`
	Machine string `xml:"machineIdentifier,attr"`
	Pending string `xml:"pending,attr"`
	Owned   string `xml:"owned,attr"`
}

// Friends is the owner's friend list with its paging attributes.
type Friends struct {
	XMLName xml.Name `xml:"MediaContainer"`
	Size    string   `xml:"size,attr"`
	Offset  string   `xml:"offset,attr"`
	Total   string   `xml:"totalSize,attr"`
	Users   []Friend `xml:"User"`
}

// SharedServer is one share of this server with a plex.tv account.
type SharedServer struct {
	ID       string          `xml:"id,attr"`
	UserID   string          `xml:"userID,attr"`
	All      string          `xml:"allLibraries,attr"`
	Accepted string          `xml:"acceptedAt,attr"`
	Sections []SharedSection `xml:"Section"`
}

type SharedSection struct {
	Key    string `xml:"key,attr"`
	Shared string `xml:"shared,attr"`
}

// SharedServers is a server's share list with its paging attributes.
type SharedServers struct {
	XMLName xml.Name       `xml:"MediaContainer"`
	Size    string         `xml:"size,attr"`
	Offset  string         `xml:"offset,attr"`
	Total   string         `xml:"totalSize,attr"`
	Shares  []SharedServer `xml:"SharedServer"`
}

// Account is the plex.tv account that owns the token.
type Account struct {
	XMLName  xml.Name `xml:"user"`
	ID       string   `xml:"id,attr"`
	UUID     string   `xml:"uuid,attr"`
	Username string   `xml:"username,attr"`
	Title    string   `xml:"title,attr"`
	Email    string   `xml:"email,attr"`
	Thumb    string   `xml:"thumb,attr"`
	Home     string   `xml:"home,attr"`
}

// CloudServers is plex.tv's record of a server, with the cloud IDs of its
// library sections.
type CloudServers struct {
	XMLName xml.Name      `xml:"MediaContainer"`
	Servers []CloudServer `xml:"Server"`
}

type CloudServer struct {
	Machine  string         `xml:"machineIdentifier,attr"`
	Sections []CloudSection `xml:"Section"`
}

type CloudSection struct {
	ID  string `xml:"id,attr"`
	Key string `xml:"key,attr"`
}

// Invitations are pending plex.tv invitations: sent by the owner, or received
// by an invited account. Each Invite names the other account by its ID.
type Invitations struct {
	XMLName xml.Name `xml:"MediaContainer"`
	Size    string   `xml:"size,attr"`
	Offset  string   `xml:"offset,attr"`
	Total   string   `xml:"totalSize,attr"`
	Invites []Invite `xml:"Invite"`
}

type Invite struct {
	ID      string         `xml:"id,attr"`
	Friend  string         `xml:"friend,attr"`
	Home    string         `xml:"home,attr"`
	Server  string         `xml:"server,attr"`
	Servers []FriendServer `xml:"Server"`
}

func (s *Server) Friends(ctx context.Context) (Friends, error) {
	var result Friends
	return result, s.XML(ctx, cloudAPI+"/users/", &result)
}

func (s *Server) SharedServers(ctx context.Context, machine string) (SharedServers, error) {
	var result SharedServers
	return result, s.XML(ctx, cloudAPI+"/servers/"+url.PathEscape(machine)+"/shared_servers", &result)
}

func (s *Server) Account(ctx context.Context) (Account, error) {
	var result Account
	return result, s.XML(ctx, "https://plex.tv/users/account", &result)
}

func (s *Server) CloudServer(ctx context.Context, machine string) (CloudServers, error) {
	var result CloudServers
	return result, s.XML(ctx, cloudAPI+"/servers/"+url.PathEscape(machine), &result)
}

func (s *Server) SentInvitations(ctx context.Context) (Invitations, error) {
	var result Invitations
	return result, s.XML(ctx, cloudAPI+"/invites/requested", &result)
}

// ReceivedInvitations are this account's pending incoming invitations. Each
// is identified by the inviting account's ID and lists the servers it shares.
// Called with the invited person's own token.
func (s *Server) ReceivedInvitations(ctx context.Context) (Invitations, error) {
	var result Invitations
	return result, s.XML(ctx, cloudAPI+"/invites/requests", &result)
}

// AcceptInvitation accepts, as the invited account, the pending invitation
// from inviter, for the parts it was sent with: friendship, servers, Plex
// Home. Called with the invited person's own token.
func (s *Server) AcceptInvitation(ctx context.Context, inviter string, friend, server, home bool) error {
	flag := func(on bool) string {
		if on {
			return "1"
		}
		return "0"
	}
	query := url.Values{"friend": {flag(friend)}, "server": {flag(server)}, "home": {flag(home)}}
	return s.write(ctx, http.MethodPut, cloudAPI+"/invites/requests/"+url.PathEscape(inviter)+"?"+query.Encode(), nil)
}

// write sends one JSON body to plex.tv. The reply is not used: MUM verifies
// every write by reading the result back, and never resends a write whose
// outcome is uncertain.
func (s *Server) write(ctx context.Context, method, target string, body any) error {
	var encoded []byte
	if body != nil {
		var err error
		if encoded, err = json.Marshal(body); err != nil {
			return errors.New("invalid provider request body")
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(encoded))
	if err != nil {
		return errors.New("invalid provider request")
	}
	req.Header.Set("Accept", "application/xml")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	s.Authorize(req.Header)
	_, err = s.transport.Send(req)
	return err
}

// CreateShare shares the server: with a friend by account ID, or as an
// invitation to a new person. body is the plex.tv shared_server request.
func (s *Server) CreateShare(ctx context.Context, machine string, body any) error {
	return s.write(ctx, http.MethodPost, cloudAPI+"/servers/"+url.PathEscape(machine)+"/shared_servers", body)
}

// UpdateShare replaces the libraries of an existing share.
func (s *Server) UpdateShare(ctx context.Context, machine, share string, body any) error {
	return s.write(ctx, http.MethodPut, cloudAPI+"/servers/"+url.PathEscape(machine)+"/shared_servers/"+url.PathEscape(share), body)
}

// SharingSettings are a friend's sharing settings in the form plex.tv's
// sharing settings request takes. plex.tv replaces all of them at once, so
// each is sent with the value read from the friend list except those being
// changed.
type SharingSettings struct {
	AllowChannels      bool    `json:"allowChannels"`
	FilterMovies       string  `json:"filterMovies"`
	FilterMusic        string  `json:"filterMusic"`
	FilterPhotos       string  `json:"filterPhotos"`
	FilterTelevision   string  `json:"filterTelevision"`
	FilterAll          *string `json:"filterAll"`
	AllowSync          bool    `json:"allowSync"`
	AllowCameraUpload  bool    `json:"allowCameraUpload"`
	AllowSubtitleAdmin bool    `json:"allowSubtitleAdmin"`
	AllowTuners        int     `json:"allowTuners"`
}

// ReadSharingSettings reads a friend's sharing settings from their friend list
// attributes. It reports false when any setting is missing or unreadable, so
// a write never resets one MUM could not read.
func ReadSharingSettings(attrs []xml.Attr) (SharingSettings, bool) {
	values := map[string]string{}
	for _, a := range attrs {
		values[a.Name.Local] = a.Value
	}
	var out SharingSettings
	flags := map[string]*bool{"allowChannels": &out.AllowChannels, "allowSync": &out.AllowSync, "allowCameraUpload": &out.AllowCameraUpload, "allowSubtitleAdmin": &out.AllowSubtitleAdmin}
	for name, target := range flags {
		value, ok := values[name]
		if !ok {
			return SharingSettings{}, false
		}
		if *target, ok = ExplicitBool(value); !ok {
			return SharingSettings{}, false
		}
	}
	filters := map[string]*string{"filterMovies": &out.FilterMovies, "filterMusic": &out.FilterMusic, "filterPhotos": &out.FilterPhotos, "filterTelevision": &out.FilterTelevision}
	for name, target := range filters {
		value, ok := values[name]
		if !ok {
			return SharingSettings{}, false
		}
		*target = value
	}
	all, ok := values["filterAll"]
	if !ok {
		return SharingSettings{}, false
	}
	if all != "" {
		out.FilterAll = &all
	}
	tuners, err := strconv.Atoi(values["allowTuners"])
	if err != nil || tuners < 0 {
		return SharingSettings{}, false
	}
	out.AllowTuners = tuners
	return out, true
}

// UpdateSharingSettings replaces a friend's sharing settings, such as
// allowSync (downloads) and allowTuners (Live TV). plex.tv keeps them for the
// friend, named by their plex.tv username.
func (s *Server) UpdateSharingSettings(ctx context.Context, username string, settings SharingSettings) error {
	if username == "" {
		return provider.ErrConflict
	}
	return s.write(ctx, http.MethodPost, "https://clients.plex.tv/api/v2/sharing_settings", map[string]any{"settings": settings, "invitedEmail": username})
}

// DeleteShare removes a share of this server.
func (s *Server) DeleteShare(ctx context.Context, machine, share string, body any) error {
	return s.write(ctx, http.MethodDelete, cloudAPI+"/servers/"+url.PathEscape(machine)+"/shared_servers/"+url.PathEscape(share), body)
}

// RemoveFriend removes the friendship with an account, ending every share
// with it.
func (s *Server) RemoveFriend(ctx context.Context, account string) error {
	return s.write(ctx, http.MethodDelete, cloudAPI+"/v2/sharings/"+url.PathEscape(account), nil)
}
