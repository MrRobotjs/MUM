package plex

import (
	"context"
	"encoding/xml"
	"errors"
	"slices"
	"strconv"
	"strings"

	"app/server/providers/provider"
)

// Reading a person's share of this server from plex.tv, as the server owner.
// MUM decides what to do with the answer; nothing here changes anything.

// ErrShare is every failure to establish the sharing state.
var ErrShare = errors.New("Plex sharing state could not be verified")

// ShareError is a sharing failure with the HTTP status plex.tv answered, or
// the read-only check that rejected its data. It matches ErrShare.
type ShareError struct {
	Status int
	Reason string
}

func (e *ShareError) Error() string        { return ErrShare.Error() }
func (e *ShareError) Is(target error) bool { return target == ErrShare }

// ShareInvalid reports which read-only check rejected plex.tv's data.
func ShareInvalid(reason string) error { return &ShareError{Reason: reason} }

// ShareFailure classifies a failed sharing request by its HTTP status.
func ShareFailure(err error) error {
	if status, ok := errors.AsType[*provider.HTTPError](err); ok {
		return &ShareError{Status: status.StatusCode}
	}
	return &ShareError{}
}

// ShareSection pairs a server library key with its plex.tv section ID. The
// two are different numbers; the mapping is never inferred from a title, a
// matching number or a supplied cloud ID.
type ShareSection struct {
	Key     string
	CloudID string
}

// ShareState is one account's share of this server.
type ShareState struct {
	Machine        string
	Account        string
	ShareID        string
	State          string // unobserved, pending or accepted; unobserved is not verified absence.
	Sections       []ShareSection
	LibraryIDs     []string
	AllLibraries   bool
	DownloadsKnown bool
	AllowDownloads bool
	// Friend reports that the account is in the owner's plex.tv user list
	// (a friend), whether or not it currently shares this server.
	Friend bool
	// Home reports that the friend is already a member of the owner's Plex Home.
	Home bool
}

// CompleteList reports whether a plex.tv list response holds every entry.
func CompleteList(size, offset, total string, count int) bool {
	n, err := strconv.Atoi(size)
	return err == nil && n == count && n <= 10000 && (offset == "" || offset == "0") && (total == "" || total == size)
}

// ShareState reads the account's share of this server and maps the grant's
// libraries to plex.tv section IDs. A server/user reference and the detailed
// share must agree before accepted access is reported. Sent invitations not
// represented here remain unobserved, not absent.
func (s *Server) ShareState(ctx context.Context, account string, grant provider.Grant) (ShareState, error) {
	result := ShareState{Account: account, State: "unobserved", Sections: []ShareSection{}, LibraryIDs: []string{}}
	if !NumericID(account) || grant.AllLibraries == (len(grant.LibraryIDs) > 0) || len(grant.LibraryIDs) > 10000 {
		return result, ShareInvalid("INPUT")
	}
	identity, err := s.Identity(ctx)
	if err != nil || !provider.ValidID(identity.Machine) {
		return result, ShareInvalid("SERVER_IDENTITY")
	}
	result.Machine = identity.Machine
	local, err := s.Libraries(ctx)
	if err != nil {
		return result, ShareInvalid("LOCAL_LIBRARIES")
	}
	localKeys := map[string]bool{}
	for _, library := range local {
		if !NumericID(library.ID) || localKeys[library.ID] {
			return result, ShareInvalid("LOCAL_LIBRARY_ID")
		}
		localKeys[library.ID] = true
	}
	cloud, cloudErr := s.CloudServer(ctx, identity.Machine)
	if cloudErr != nil || len(cloud.Servers) != 1 || cloud.Servers[0].Machine != identity.Machine {
		return result, ShareInvalid("CLOUD_SERVER")
	}
	mapping := map[string]string{}
	cloudIDs := map[string]bool{}
	for _, section := range cloud.Servers[0].Sections {
		if !NumericID(section.ID) || !NumericID(section.Key) || mapping[section.Key] != "" || cloudIDs[section.ID] {
			return result, ShareInvalid("CLOUD_SECTIONS")
		}
		mapping[section.Key] = section.ID
		cloudIDs[section.ID] = true
	}
	keys := slices.Clone(grant.LibraryIDs)
	if grant.AllLibraries {
		for key := range localKeys {
			keys = append(keys, key)
		}
		// Every library on the server must be shareable (checked below). plex.tv
		// may also list stale libraries the server no longer has; those are
		// never shared, so they are ignored rather than failing the invitation.
	}
	slices.Sort(keys)
	for i, key := range keys {
		if !localKeys[key] || mapping[key] == "" || i > 0 && keys[i-1] == key {
			return result, ShareInvalid("LIBRARY_NOT_ON_PLEX_TV")
		}
		result.Sections = append(result.Sections, ShareSection{key, mapping[key]})
	}
	if len(result.Sections) == 0 {
		return result, ShareInvalid("NO_SECTIONS")
	}
	users, usersErr := s.Friends(ctx)
	if usersErr != nil {
		return result, ShareInvalid("USERS_READ")
	}
	foundUser, foundReference := false, false
	referenceID := ""
	for _, user := range users.Users {
		if user.Attr("id") != account {
			continue
		}
		if foundUser {
			return result, ShareInvalid("USER_DUPLICATE")
		}
		foundUser = true
		result.Friend = true
		result.Home, _ = ExplicitBool(user.Attr("home"))
		result.AllowDownloads, result.DownloadsKnown = ExplicitBool(user.Attr("allowSync"))
		for _, server := range user.Servers {
			if server.Machine != identity.Machine {
				continue
			}
			if foundReference {
				return result, ShareInvalid("USER_SERVER_ENTRY")
			}
			foundReference = true
			pending, known := ExplicitBool(server.Pending)
			// "owned" says whether the requesting account (the server owner) owns
			// this server, as real plex.tv data shows: it is 1 for the owner's own
			// server, so an entry for this server must be owned.
			owned, ownedKnown := ExplicitBool(server.Owned)
			if !known || !ownedKnown || !owned || !NumericID(server.ID) {
				return result, ShareInvalid("USER_SERVER_FLAGS")
			}
			referenceID = server.ID
			if pending {
				result.State = "pending"
			} else {
				result.State = "accepted"
			}
		}
	}
	shares, sharesErr := s.SharedServers(ctx, identity.Machine)
	if sharesErr != nil {
		return result, ShareInvalid("SHARES_READ")
	}
	for _, share := range shares.Shares {
		if share.UserID != account {
			continue
		}
		if result.ShareID != "" || !NumericID(share.ID) || !foundReference || referenceID != share.ID {
			return result, ShareInvalid("SHARE_REFERENCE")
		}
		result.ShareID = share.ID
		all, known := ExplicitBool(share.All)
		if !known {
			return result, ShareInvalid("SHARE_ALL_FLAG")
		}
		result.AllLibraries = all
		seen := map[string]bool{}
		for _, section := range share.Sections {
			shared, known := ExplicitBool(section.Shared)
			if !known || !localKeys[section.Key] || mapping[section.Key] == "" || seen[section.Key] {
				return result, ShareInvalid("SHARE_SECTION")
			}
			seen[section.Key] = true
			if shared {
				result.LibraryIDs = append(result.LibraryIDs, section.Key)
			}
		}
		slices.Sort(result.LibraryIDs)
	}
	if result.State == "accepted" && (result.ShareID == "" || !result.DownloadsKnown) {
		return result, ShareInvalid("ACCEPTED_INCOMPLETE")
	}
	return result, nil
}

// ShareMatches reports whether an observed share is exactly the requested
// grant: accepted, with the same downloads and libraries. Extra libraries and
// unknown downloads fail.
func ShareMatches(result ShareState, grant provider.Grant) bool {
	if result.State != "accepted" || result.ShareID == "" || !result.DownloadsKnown || result.AllowDownloads != grant.AllowDownloads || result.AllLibraries != grant.AllLibraries {
		return false
	}
	if grant.AllLibraries {
		return len(result.Sections) > 0
	}
	keys := slices.Clone(grant.LibraryIDs)
	slices.Sort(keys)
	return len(keys) > 0 && slices.Equal(keys, result.LibraryIDs) && !strings.Contains(result.ShareID, "/")
}

// FriendState is one account as the owner's plex.tv friend list shows it.
type FriendState struct {
	// Owner is the server owner's plex.tv account ID.
	Owner string
	// Friend reports that the account is in the owner's friend list.
	Friend bool
	// Username is the friend's plex.tv username.
	Username string
	// Attributes are the friend's attributes other than those checked, for
	// detecting any change between two reads.
	Attributes []xml.Attr
}

// FriendState reads the owner and the account's entry in the complete friend
// list. The account must be an ordinary friend named name: not the owner, not
// a restricted (managed) user and not a Plex Home member.
func (s *Server) FriendState(ctx context.Context, account, name string) (FriendState, error) {
	if !NumericID(account) || account == OwnerAccountID {
		return FriendState{}, provider.ErrConflict
	}
	owner, err := s.Account(ctx)
	if err != nil {
		return FriendState{}, err
	}
	if !NumericID(owner.ID) || owner.ID == account {
		return FriendState{}, provider.ErrConflict
	}
	users, err := s.Friends(ctx)
	if err != nil {
		return FriendState{}, err
	}
	if !CompleteList(users.Size, users.Offset, users.Total, len(users.Users)) {
		return FriendState{}, provider.ErrConflict
	}
	state := FriendState{Owner: owner.ID}
	seen := map[string]bool{}
	for _, u := range users.Users {
		if !NumericID(u.Attr("id")) || seen[u.Attr("id")] {
			return FriendState{}, provider.ErrConflict
		}
		seen[u.Attr("id")] = true
		if u.Attr("id") != account {
			continue
		}
		if u.Attr("username") != name && u.Attr("title") != name {
			return FriendState{}, provider.ErrConflict
		}
		if restricted := u.Attr("restricted"); restricted != "" && restricted != "0" && restricted != "false" {
			return FriendState{}, provider.ErrConflict
		}
		if home := u.Attr("home"); home != "" && home != "0" && home != "false" {
			return FriendState{}, provider.ErrConflict
		}
		state.Friend = true
		state.Username = u.Attr("username")
		state.Attributes = u.AttrsExcept("id", "username", "title", "restricted", "home")
	}
	return state, nil
}

// ShareAbsent proves the account has no share of the server (machine) and no
// pending invitation to it, from complete owner-side lists: nil when proven,
// provider.ErrConflict when a share or invitation is still there, ErrShare
// when a list cannot be trusted. A missing user reference, empty body, 404 or
// absent share ID alone is never evidence.
func (s *Server) ShareAbsent(ctx context.Context, machine, account, share string) error {
	if !provider.ValidID(machine) || !NumericID(account) || !NumericID(share) {
		return provider.ErrConflict
	}
	identity, err := s.Identity(ctx)
	if err != nil || identity.Machine != machine {
		return ErrShare
	}
	users, err := s.Friends(ctx)
	if err != nil || !CompleteList(users.Size, users.Offset, users.Total, len(users.Users)) {
		return ErrShare
	}
	seen := map[string]bool{}
	for _, user := range users.Users {
		if !NumericID(user.Attr("id")) || seen[user.Attr("id")] {
			return ErrShare
		}
		seen[user.Attr("id")] = true
		machines := map[string]bool{}
		for _, server := range user.Servers {
			if !provider.ValidID(server.Machine) || machines[server.Machine] {
				return ErrShare
			}
			machines[server.Machine] = true
			if user.Attr("id") == account && server.Machine == machine {
				return provider.ErrConflict
			}
		}
	}
	shares, err := s.SharedServers(ctx, machine)
	if err != nil || !CompleteList(shares.Size, shares.Offset, shares.Total, len(shares.Shares)) {
		return ErrShare
	}
	ids := map[string]bool{}
	accounts := map[string]bool{}
	for _, item := range shares.Shares {
		if !NumericID(item.ID) || !NumericID(item.UserID) || ids[item.ID] || accounts[item.UserID] {
			return ErrShare
		}
		ids[item.ID] = true
		accounts[item.UserID] = true
		if item.ID == share || item.UserID == account {
			return provider.ErrConflict
		}
	}
	invites, err := s.SentInvitationsForShare(ctx, account)
	if err != nil {
		return err
	}
	for _, invite := range invites {
		if invite.Account == account && slices.Contains(invite.Machines, machine) {
			return provider.ErrConflict
		}
	}
	return nil
}

// ReceivedInvite is the owner's pending invitation as the invitee sees it.
type ReceivedInvite struct {
	// Friend and Home are what accepting it joins, besides the server.
	Friend, Home bool
	// SharesServer reports that it shares the server (machine).
	SharesServer bool
	// UnidentifiedServer is the name of the one server it shares when Plex
	// left out that server's identifier. A name alone never proves which
	// server it is.
	UnidentifiedServer string
}

// InvitationFrom finds the owner's single pending invitation in the
// invitee's received list. found is false when there is none; an error means
// two invitations, or one whose parts are not stated plainly.
func InvitationFrom(received Invitations, owner, machine string) (invite ReceivedInvite, found bool, err error) {
	if !CompleteList(received.Size, received.Offset, received.Total, len(received.Invites)) || !NumericID(owner) || !provider.ValidID(machine) {
		return ReceivedInvite{}, false, provider.ErrConflict
	}
	var match *Invite
	for n := range received.Invites {
		if received.Invites[n].ID == owner {
			if match != nil {
				return ReceivedInvite{}, false, provider.ErrConflict
			}
			match = &received.Invites[n]
		}
	}
	if match == nil {
		return ReceivedInvite{}, false, nil
	}
	friend, fok := ExplicitBool(match.Friend)
	server, sok := ExplicitBool(match.Server)
	home, hok := ExplicitBool(match.Home)
	if !fok || !sok || !hok {
		return ReceivedInvite{}, true, provider.ErrConflict
	}
	// Plex accepts the whole invitation from this owner in one request.
	invite = ReceivedInvite{Friend: friend, Home: home}
	if server && len(match.Servers) == 1 {
		invite.SharesServer = match.Servers[0].Machine == machine
		if match.Servers[0].Machine == "" {
			invite.UnidentifiedServer = strings.TrimSpace(match.Servers[0].Name)
		}
	}
	return invite, true, nil
}
