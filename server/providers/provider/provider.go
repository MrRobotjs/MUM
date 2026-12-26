// Package provider holds what every media service module shares: the data a
// module reports to MUM, the errors it returns and the HTTP transport it must
// use. Modules live in sibling packages (one per service) and never touch the
// database; MUM's core owns storage, jobs, checkpoints and permissions.
package provider

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Definition names a compiled media service.
type Definition struct {
	ID          string
	Name        string
	Description string
	// DownloadLabels reports that Users fills UserAccess.DownloadsKnown, so
	// MUM can keep download labels for this service's accounts.
	DownloadLabels bool
	// TestedVersion is the server release MUM was last checked against, or
	// "" when it has not been checked against a real server. Other releases
	// may work but are unverified.
	TestedVersion string
	// Access is how people get access to a server of this service.
	Access Access
	// ListOnlyLibraries reports that library access is only ever a list, so
	// MUM keeps "all libraries" itself and adds new libraries to it.
	ListOnlyLibraries bool
	// OwnerAccountID is the account ID the server gives its owner on its own
	// lists, "" when it has none. It never identifies a person by itself.
	OwnerAccountID string
	// MemberLimit reports that the service limits how many people a server
	// can be shared with, so MUM counts them.
	MemberLimit bool
	// Overseerr reports that an Overseerr instance can be attached to a
	// server of this service.
	Overseerr bool
	// TranscodePolicy reports that MUM can enforce a 4K transcode policy: the
	// server reports transcode decisions and MUM can stop those streams.
	TranscodePolicy bool
}

// Access is how people get access to a server.
type Access string

const (
	// AccessAccounts: MUM creates an account on the server, with a login.
	AccessAccounts Access = ""
	// AccessShare: the server is shared with the person's own account on the
	// service's cloud (Plex), through MUM's sharing workflow.
	AccessShare Access = "share"
	// AccessEmailInvitation: the service emails the person an invitation to
	// join with their own cloud account (Tofa).
	AccessEmailInvitation Access = "email_invitation"
)

// Config is what MUM gives a module for one configured server. Transport
// already carries MUM's redirect refusal and authority guard.
type Config struct {
	URL       string
	APIKey    string
	Transport Transport
	// ClientID identifies MUM to services that require it (Plex). Empty means
	// the module's default.
	ClientID string
	// Locations is the application's address-lookup cache, shared by every
	// read of every server. Nil means lookups are not remembered.
	Locations *LocationCache
}

type Info struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
}

type Library struct {
	ID        string
	Name      string
	Type      string
	ItemCount *int64
	// ChildCount is what the items hold, where the server counts it: the
	// books in a comic library's series. Nil when it does not say.
	ChildCount *int64
	// ScannedAt is when the server last scanned the library, if it says.
	ScannedAt *time.Time
	// Reads is how many reads the server has counted in the library across
	// all its users, and LastReadOn the day (YYYY-MM-DD) of the latest one.
	// Nil and empty when the server does not report reading.
	Reads      *int64
	LastReadOn string
}

type UserAccess struct {
	LibrariesKnown bool
	DownloadsKnown bool
	AllowDownloads bool
	// RestrictionsKnown reports that the server said whether the account is
	// kept from titles in its libraries: ContentRestricted for age ratings,
	// tags and the like, ExplicitHidden for only those marked explicit.
	RestrictionsKnown bool
	ContentRestricted bool
	ExplicitHidden    bool
	// LiveTVKnown reports that the server said whether the account may watch
	// Live TV (AllowLiveTV).
	LiveTVKnown bool
	AllowLiveTV bool
}

// AccessSettings are an account's Downloads and Live TV settings as its
// server reports them; a Known flag is false when the server did not say.
type AccessSettings struct {
	DownloadsKnown, AllowDownloads bool
	LiveTVKnown, AllowLiveTV       bool
}

type User struct {
	ID string
	// AltID is a second stable ID of the same account: for Plex, the plex.tv
	// account UUID. Empty means unknown, never a removal.
	AltID string
	// AccountID is the account's ID on the provider's own service when the
	// media server uses another (Plex: the owner's plex.tv account ID, while
	// the server calls the owner 1). Empty means the same as ID, or unknown.
	AccountID    string
	Name         string
	Email        string
	Active       bool
	AllLibraries bool
	LibraryIDs   []string
	Access       *UserAccess
	Profile      *UserProfile
	Relationship *UserRelationship
	// Standing is how the account stands on its server: StandingOwner,
	// StandingKeyHolder, StandingAdministrator, or empty for none or unknown.
	Standing string
}

// How an account stands on its server, strongest first. The owner owns the
// server (Plex's owner, Audiobookshelf's root). The key holder is the account
// whose key MUM connects with. An administrator can manage the server.
const (
	StandingOwner         = "owner"
	StandingKeyHolder     = "key"
	StandingAdministrator = "admin"
)

// MarkKeyHolder marks the user with ID id as holding MUM's key, unless it
// owns the server. An empty id (unknown) marks no one.
func MarkKeyHolder(users []User, id string) {
	for i := range users {
		if id != "" && users[i].ID == id && users[i].Standing != StandingOwner {
			users[i].Standing = StandingKeyHolder
		}
	}
}

// UserRelationship is how a user relates to the server owner, for services
// that report it (Plex). nil means not reported: the sync then leaves the
// matching automatic roles as they are.
type UserRelationship struct {
	Home       bool // a member of the owner's Plex Home
	SharesBack bool // shares their own server with the owner
}

// UserProfile holds optional observations, independent of access policy.
// Empty values mean unavailable, not deletion.
type UserProfile struct {
	AvatarURL string
	JoinDate  string
	// AvatarKnown reports that the service reports every user's picture, so
	// an empty AvatarURL means the user has none.
	AvatarKnown bool
}

// Grant is the library access an invitation or Edit operation gives one server.
type Grant struct {
	ServerID       int64    `json:"server_id"`
	AllLibraries   bool     `json:"all_libraries"`
	LibraryIDs     []string `json:"library_ids"`
	AllowDownloads bool     `json:"allow_downloads"`
	// Allow4KTranscode is MUM policy, not sent to the server: false has MUM
	// stop the account's streams that transcode a 4K source. Unset (older
	// grants and Edit) means allowed, and is left out of the encoding.
	Allow4KTranscode *bool `json:"allow_4k_transcode,omitempty"`
	// PurgeProtected is MUM policy, not sent to the server: true keeps the
	// created account out of purges. Unset means not protected.
	PurgeProtected *bool `json:"purge_protected,omitempty"`
	// InviteToHome also invites a Plex invitee into the owner's Plex Home.
	// Unset means not invited, and is left out of the encoding.
	InviteToHome *bool `json:"invite_to_plex_home,omitempty"`
	// AllowLiveTV gives Live TV on servers that have it (Plex, Jellyfin and
	// Emby). Unset means no Live TV, and is left out of the encoding.
	AllowLiveTV *bool `json:"allow_live_tv,omitempty"`
}

// AllowsLiveTV reports whether the grant gives Live TV.
func (g Grant) AllowsLiveTV() bool { return g.AllowLiveTV != nil && *g.AllowLiveTV }

// InvitesToHome reports whether the grant invites into Plex Home.
func (g Grant) InvitesToHome() bool { return g.InviteToHome != nil && *g.InviteToHome }

// Allows4KTranscode reports the grant's 4K transcoding policy.
func (g Grant) Allows4KTranscode() bool { return g.Allow4KTranscode == nil || *g.Allow4KTranscode }

// Protected reports whether the grant protects its account from purges.
func (g Grant) Protected() bool { return g.PurgeProtected != nil && *g.PurgeProtected }

// Account is one remote account as a module observed it by its recorded ID.
// Detail is the module's own observed state, opaque to MUM: the core hands it
// back unchanged so the module can verify that nothing else was altered.
type Account struct {
	ID, Name         string
	Absent, Disabled bool
	Detail           any
}

// Resume is a recorded account whose interrupted setup MUM asks a module to
// finish: the remote ID and name recorded at creation, the frozen grant and
// the password the invitee chose.
type Resume struct {
	RemoteID, RemoteName string
	Grant                Grant
	Password             string
}

// ErrConflict means the remote state is not exactly what was expected. MUM
// treats it as "do not proceed and do not assume success".
var ErrConflict = errors.New("resource conflict")

// HTTPError is a non-2xx response from a media server.
type HTTPError struct{ StatusCode int }

func (e *HTTPError) Error() string {
	return fmt.Sprintf("provider returned HTTP %d", e.StatusCode)
}

// CredentialsError rejects a username or password the service cannot accept.
// Code is the stable API error code shown to clients.
type CredentialsError struct{ Code, Message string }

func (e *CredentialsError) Error() string { return e.Message }

// AccessRefusal says why an account's access cannot be taken away safely,
// with a stable lower-case reason MUM shows as the account's result.
type AccessRefusal struct{ Reason string }

func (e *AccessRefusal) Error() string { return "access cannot be disabled: " + e.Reason }

// ValidID reports whether a remote ID is safe to record and to place in a URL
// path: 1–255 ASCII letters, digits, '-' or '_'.
func ValidID(id string) bool {
	if id == "" || len(id) > 255 {
		return false
	}
	for _, c := range []byte(id) {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

// RandomToken returns 32 random bytes, URL-safe base64 encoded.
func RandomToken() string {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(bytes)
}

// SetJSONHeaders marks a request as sending and accepting JSON.
func SetJSONHeaders(header http.Header, hasBody bool) {
	header.Set("Accept", "application/json")
	if hasBody {
		header.Set("Content-Type", "application/json")
	}
}

// CheckLibraries rejects a library list MUM cannot store: too many entries, a
// missing ID or name, a duplicate ID or a negative item count.
func CheckLibraries(rows []Library) error {
	if len(rows) > 10000 {
		return errors.New("too many libraries in one synchronization")
	}
	seen := map[string]bool{}
	for _, r := range rows {
		if r.ID == "" || strings.TrimSpace(r.Name) == "" || seen[r.ID] || r.ItemCount != nil && *r.ItemCount < 0 {
			return errors.New("provider returned invalid or duplicate libraries")
		}
		seen[r.ID] = true
	}
	return nil
}

// ValidText reports whether value is non-empty, trimmed, valid UTF-8 without
// control characters and at most maximum bytes: the shape MUM accepts for
// names and labels a media server reports.
func ValidText(value string, maximum int) bool {
	if value == "" || value != strings.TrimSpace(value) || len(value) > maximum || !utf8.ValidString(value) {
		return false
	}
	for _, c := range value {
		if unicode.IsControl(c) {
			return false
		}
	}
	return true
}

// Catalogue limits: MUM refuses a snapshot larger than these rather than
// storing part of it.
const (
	CatalogueMaxItems    = 50000
	CatalogueMaxEpisodes = 10000
	CataloguePageSize    = 200
	CatalogueImageMax    = 8 << 20
)

// ErrCatalogueUnsupported refuses a catalogue request a module cannot serve.
var ErrCatalogueUnsupported = errors.New("item catalogue is not implemented for this provider")

// CatalogueItem is one library item or episode a module reports.
type CatalogueItem struct {
	ID, Title, SortTitle, Type, Summary, AddedAt, ImageTag string
	Year                                                   *int64
	Rating                                                 *float64
	DurationMS                                             *int64
	// Season and Episode are set only for episodes.
	Season, Episode *int64
	// Media is the file's technical detail when the server reports it.
	Media *CatalogueMedia
	// IDs are the title's TMDB, TVDB and IMDb IDs when the server knows them.
	IDs ExternalIDs
	// Explicit is whether the server marks the title as explicit, or nil when
	// it doesn't say.
	Explicit *bool
}

// BandwidthSample is one bin of a server's bandwidth statistics: the bytes
// sent at At to one account's device, locally or remotely.
type BandwidthSample struct {
	At              time.Time
	Bytes           int64
	LAN             bool
	Account, Device string
}

// Named is an account or device a statistics answer names.
type Named struct{ ID, Name string }

// BandwidthStatistics is a server's bandwidth samples with the accounts and
// devices they name.
type BandwidthStatistics struct {
	Samples           []BandwidthSample
	Accounts, Devices []Named
}

// ResourceSample is one reading of the server machine's and the media
// server's CPU and memory use, in percent; nil when not reported.
type ResourceSample struct {
	At                                             time.Time
	HostCPU, ProcessCPU, HostMemory, ProcessMemory *float64
}

// CatalogueCollection is one library collection a module reports.
type CatalogueCollection struct {
	ID, Title, SortTitle, ImageTag, AddedAt string
	ChildCount                              *int64
	Smart                                   bool
}

// TruncateRunes trims value and cuts it to at most max characters.
func TruncateRunes(value string, max int) string {
	value = strings.TrimSpace(value)
	if utf8.RuneCountInString(value) <= max {
		return value
	}
	return string([]rune(value)[:max])
}

// Timestamp formats t the way MUM stores times.
func Timestamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000000000Z") }

// CleanVersion returns a version string a server reported when it looks like
// one (at most 64 letters, digits, dots, hyphens, plus signs and underscores,
// starting with a digit), or "" otherwise.
func CleanVersion(v string) string {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if v == "" || len(v) > 64 || v[0] < '0' || v[0] > '9' {
		return ""
	}
	for _, r := range v {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || strings.ContainsRune(".-+_", r)) {
			return ""
		}
	}
	return v
}
