package main

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"app/server/providers/audiobookshelf"
	"app/server/providers/emby"
	"app/server/providers/jellyfin"
	"app/server/providers/kavita"
	"app/server/providers/komga"
	"app/server/providers/plex"
	"app/server/providers/provider"
	"app/server/providers/romm"
	"app/server/providers/tofa"
)

// providerHTTPError is the transport's HTTP status error, so existing
// errors.As checks match module and core requests alike.
type providerHTTPError = provider.HTTPError

// mediaModule is one compiled media service module (server/providers/<id>).
// Adding a service means adding its package and one entry here, plus its
// icon and colours in frontend/src/config/mediaServiceMetadata.tsx.
type mediaModule struct {
	Definition provider.Definition
	New        func(provider.Config) any
}

var mediaModules = []mediaModule{
	{jellyfin.Definition, func(c provider.Config) any { return jellyfin.New(c) }},
	{emby.Definition, func(c provider.Config) any { return emby.New(c) }},
	{kavita.Definition, func(c provider.Config) any { return kavita.New(c) }},
	{plex.Definition, func(c provider.Config) any { return plex.New(c) }},
	{audiobookshelf.Definition, func(c provider.Config) any { return audiobookshelf.New(c) }},
	{komga.Definition, func(c provider.Config) any { return komga.New(c) }},
	{romm.Definition, func(c provider.Config) any { return romm.New(c) }},
	{tofa.Definition, func(c provider.Config) any { return tofa.New(c) }},
}

func findMediaModule(kind string) (mediaModule, bool) {
	for _, m := range mediaModules {
		if m.Definition.ID == kind {
			return m, true
		}
	}
	return mediaModule{}, false
}

// moduleRules returns a module instance without a server, for the account
// rules and capabilities that do not contact a server. nil means the service
// is not (yet) a module.
func moduleRules(kind string) any {
	m, ok := findMediaModule(kind)
	if !ok {
		return nil
	}
	return m.New(provider.Config{})
}

// module returns this server's module, wired to MUM's transport: redirects
// are refused and the current operation's authority is rechecked around
// every request. nil means the service is still served by serverConnection.
func (p *serverConnection) module() any {
	m, ok := findMediaModule(p.config.Type)
	if !ok {
		return nil
	}
	return m.New(provider.Config{URL: p.config.URL, APIKey: p.config.APIKey, Transport: p.transport(), ClientID: p.plexClientID, Locations: p.locations})
}

func (p *serverConnection) transport() provider.Transport {
	return provider.Transport{Client: p.client, Guard: p.guard}
}

// guard rechecks the authority attached to this provider for the current
// operation: provisioning review, owner remote access or an Edit operation.
func (p *serverConnection) guard(ctx context.Context) error {
	if err := p.reviewAuthority.check(ctx); err != nil {
		return err
	}
	if err := p.serviceAuthority.check(ctx); err != nil {
		return err
	}
	if p.editAuthority != nil {
		return p.editAuthority(ctx)
	}
	return nil
}

// Features a module may implement. The core checks for them with a type
// assertion instead of comparing service names, and derives the capabilities
// it advertises from them, so an unimplemented feature is never offered.
type (
	connectionTester interface {
		Test(context.Context) (provider.Info, error)
	}
	healthChecker interface {
		Health(context.Context) (provider.Info, error)
	}
	libraryReader interface {
		Libraries(context.Context) ([]provider.Library, error)
	}
	// libraryCounter fills in library counts the list does not carry; it
	// runs only when libraries are synced.
	libraryCounter interface {
		CountLibraries(context.Context, []provider.Library) error
	}
	userReader interface {
		Users(context.Context) ([]provider.User, error)
	}
	// libraryAwareUserReader resolves users against libraries the caller has
	// just read, avoiding a second library read during synchronization.
	libraryAwareUserReader interface {
		UsersWithLibraries(context.Context, []provider.Library) ([]provider.User, error)
	}
	accountInspector interface {
		InspectAccount(ctx context.Context, id, name string) (provider.Account, error)
	}
	accountProvisioner interface {
		ProvisionAccount(ctx context.Context, name, password string, grant provider.Grant, checkpoint func(stage, remoteID string) error) error
	}
	accountResumer interface {
		ResumeAccount(ctx context.Context, target provider.Resume, checkpoint func(stage string) error) error
	}
	accountDisabler interface {
		DisableAccount(context.Context, provider.Account) error
	}
	accountEnabler interface {
		EnableAccount(context.Context, provider.Account) error
	}
	accountDeleter interface {
		DeleteAccount(context.Context, provider.Account) error
	}
	libraryAccessEditor interface {
		LibraryAccess(provider.Account) (all bool, ids []string, ok bool)
		WriteLibraryAccess(ctx context.Context, user provider.Account, all bool, ids []string) error
		StateWithoutLibraryAccess(provider.Account) any
	}
	// accessSettingsEditor changes an account's Downloads and Live TV settings
	// (the Features edit). WriteFeatures writes the non-nil settings and keeps
	// everything else, libraries included, as observed; StateWithoutSettings
	// is the observed state minus the settings being changed, so MUM can check
	// that nothing else changed.
	accessSettingsEditor interface {
		AccessSettings(provider.Account) provider.AccessSettings
		SupportsDownloads() bool
		SupportsLiveTV() bool
		WriteFeatures(ctx context.Context, user provider.Account, downloads, liveTV *bool) error
		StateWithoutSettings(user provider.Account, downloads, liveTV bool) any
	}
	// accessSuspender takes away an account's access to the server's content
	// while its login keeps working, and gives it back. A module without it is
	// disabled through libraryAccessEditor (libraries only). The snapshot is
	// the access SuspendAccess removes, as JSON; it never holds credentials.
	// AccessSnapshot returns a *provider.AccessRefusal when the account cannot
	// be disabled safely.
	accessSuspender interface {
		AccessSnapshot(provider.Account) ([]byte, error)
		SuspendAccess(ctx context.Context, user provider.Account) error
		AccessSuspended(ctx context.Context, user provider.Account) bool
		RestoreAccess(ctx context.Context, user provider.Account, snapshot []byte) error
		AccessRestored(ctx context.Context, user provider.Account, snapshot []byte) bool
		StateWithoutAccess(provider.Account) any
	}
	// libraryGrantMatcher compares library access itself, for services whose
	// grants are explicit lists where "all" means every current library.
	libraryGrantMatcher interface {
		LibraryGrantMatches(ctx context.Context, user provider.Account, all bool, ids []string) bool
	}
	// nameDeleter deletes by username. The core uses it only in an Edit delete,
	// right after re-inspecting the recorded ID as present, disabled and named.
	nameDeleter interface {
		DeleteVerifiedByName(context.Context, provider.Account) error
	}
	// Library catalogues.
	catalogueReader interface {
		CatalogueItems(ctx context.Context, library, kind string, progress func(fetched, total int)) ([]provider.CatalogueItem, error)
	}
	episodeReader interface {
		CatalogueEpisodes(ctx context.Context, show string) ([]provider.CatalogueItem, error)
	}
	// hostMetricsReader reads a server's own record of its host: CPU,
	// memory and network samples, disks and hardware transcoding.
	hostMetricsReader interface {
		HostMetrics(ctx context.Context, from, to time.Time) (provider.HostMetrics, error)
	}
	// statisticsReader reads a server's own dashboard statistics.
	statisticsReader interface {
		Bandwidth(ctx context.Context, timespan string, since time.Time) (provider.BandwidthStatistics, error)
		Resources(ctx context.Context) ([]provider.ResourceSample, error)
	}
	// bookReader reads a comic or book series' books.
	bookReader interface {
		CatalogueBooks(ctx context.Context, series string) ([]provider.CatalogueItem, error)
	}
	// trackReader reads an album's tracks, with any music videos of them.
	trackReader interface {
		CatalogueTracks(ctx context.Context, album string) ([]provider.CatalogueItem, error)
	}
	collectionReader interface {
		CatalogueCollections(ctx context.Context, library, kind string) ([]provider.CatalogueCollection, error)
	}
	catalogueImageReader interface {
		CatalogueImage(ctx context.Context, item, tag string) (string, []byte, error)
	}
	// backdropImageReader reads an item's wide picture. A server without one
	// for the item answers 404.
	backdropImageReader interface {
		BackdropImage(ctx context.Context, item string) (string, []byte, error)
	}
	collectionImageReader interface {
		CollectionImage(ctx context.Context, collection, poster string) (string, []byte, error)
	}
	// Live sessions.
	liveConnector interface {
		LiveConnection(device string) (provider.LiveConnection, error)
		// LiveEvent classifies one frame: hint is an allowlisted change type
		// ("" to ignore the frame) and reply, when set, is written back
		// instead of recording a hint.
		LiveEvent(frame []byte) (hint string, reply []byte, err error)
	}
	liveAuthenticator interface {
		LiveAuthAccepted(frame []byte) error
	}
	// playbackEventReader reads the playback state changes in a live frame
	// (Plex), for exact pause, resume and stop times.
	playbackEventReader interface {
		LivePlayback(frame []byte) ([]provider.PlaybackEvent, error)
	}
	// libraryChangeReader reads library items a live notification reports as
	// added, changed or removed.
	libraryChangeReader interface {
		LiveLibraryChanges(frame []byte) ([]provider.LibraryChange, error)
	}
	// serverVersionReader reads the release a server runs, for services whose
	// connection test does not report it.
	serverVersionReader interface {
		ServerVersion(ctx context.Context) (string, error)
	}
	// catalogueParentReader finds the show or album an episode, season or
	// track belongs to.
	catalogueParentReader interface {
		CatalogueParent(ctx context.Context, item string) (string, error)
	}
	activityReader interface {
		ActivitySnapshot(ctx context.Context) (provider.ActivitySnapshot, error)
	}
	// Avatar downloads (Plex playback and profile avatars).
	activityAvatarReader interface {
		ActivityAvatarImage(ctx context.Context, path string) (string, []byte, error)
	}
	userAvatarReader interface {
		UserAvatarImage(ctx context.Context, path string) (string, []byte, error)
	}
	// catalogueLibraryRule limits which libraries a module catalogues; without
	// it every library of a catalogue module is supported.
	catalogueLibraryRule interface {
		CatalogueLibrarySupported(kind, library string) bool
	}
	// Account rules applied before and during provisioning.
	remoteNameRule interface {
		ValidRemoteName(string) bool
	}
	recordedIDRule interface {
		ValidRecordedID(string) bool
	}
	grantRule interface {
		ValidGrant(provider.Grant) bool
	}
	passwordASCIIRule interface {
		PasswordASCIIOnly() bool
	}
	passwordLimit interface {
		PasswordMaxBytes() int
	}
	cleanupScoper interface {
		CleanupScope() string
	}
	credentialChecker interface {
		CheckCredentials(name, password string) error
	}
	// accountIDCanonicalizer gives the form user IDs are matched in, for
	// services that write the same ID in several forms.
	accountIDCanonicalizer interface {
		CanonicalAccountID(id string) string
	}
	// liveBarrierReporter: the live connection's playback events are trusted
	// only between barriers MUM records when it starts, misreads and ends.
	liveBarrierReporter interface {
		LiveBarriers() bool
	}
	// terminateMessageRule says whether a stopped stream can show a message.
	terminateMessageRule interface {
		TerminateMessages() bool
	}
	// incompleteEmailReporter: the user list may leave an email out, so MUM
	// keeps the one it has.
	incompleteEmailReporter interface {
		EmailsIncomplete() bool
	}
	// syncedAvatarReader gives the avatar MUM keeps for a synced account.
	syncedAvatarReader interface {
		SyncedAvatar(value string) string
	}
	// syncedIdentityReader gives a synced account's other IDs.
	syncedIdentityReader interface {
		SyncedIdentity(u provider.User) (alt, cloud string)
	}
	// posterReferenceRule accepts a poster reference (item and image path)
	// MUM may fetch for live or recorded plays.
	posterReferenceRule interface {
		ValidPosterReference(item, path string) bool
	}
	// retainedItemRule accepts an item ID without an image path, which may
	// only look up an already-cached poster.
	retainedItemRule interface {
		ValidRetainedItem(id string) bool
	}
	activityAvatarRule interface {
		ValidActivityAvatar(tag string) bool
	}
	// avatarSourceRule gives the path an account's picture is fetched from,
	// from its external ID and stored avatar.
	avatarSourceRule interface {
		AvatarSource(external, avatar string) (string, bool)
	}
	terminateHintRule interface {
		TerminateRefusedHint() string
	}
	// sessionAddressRule: sessions give an IP address but no location.
	sessionAddressRule interface {
		SessionAddressesOnly() bool
	}
	// observedLibrariesRule: an account first seen playing has unknown
	// library access until a users sync.
	observedLibrariesRule interface {
		ObservedLibrariesUnknown() bool
	}
)

// moduleDefinition is a service's definition, empty for an unknown one.
func moduleDefinition(kind string) provider.Definition {
	m, ok := findMediaModule(kind)
	if !ok {
		return provider.Definition{}
	}
	return m.Definition
}

// sharesServer reports that people get access by the server being shared
// with their own cloud account (Plex), through MUM's sharing workflow.
func sharesServer(kind string) bool { return moduleDefinition(kind).Access == provider.AccessShare }

// emailsInvitations reports that the service emails people an invitation to
// join with their own cloud account (Tofa).
func emailsInvitations(kind string) bool {
	return moduleDefinition(kind).Access == provider.AccessEmailInvitation
}

// ownCloudAccounts reports that people use their own cloud account on the
// service, so MUM never creates or asks for a server login.
func ownCloudAccounts(kind string) bool {
	_, known := findMediaModule(kind)
	return known && moduleDefinition(kind).Access != provider.AccessAccounts
}

// liveActivity reports that MUM reads the service's live streams.
func liveActivity(kind string) bool {
	_, ok := moduleRules(kind).(activityReader)
	return ok
}

// canonicalAccountID is the form the service's user IDs are matched in, and
// whether the service needs one.
func canonicalAccountID(kind, id string) (string, bool) {
	c, ok := moduleRules(kind).(accountIDCanonicalizer)
	if !ok {
		return id, false
	}
	return c.CanonicalAccountID(id), true
}

// liveBarriers reports that the service's live playback needs barriers.
func liveBarriers(kind string) bool {
	b, ok := moduleRules(kind).(liveBarrierReporter)
	return ok && b.LiveBarriers()
}

// terminateMessages reports that a stopped stream can show a message.
func terminateMessages(kind string) bool {
	t, ok := moduleRules(kind).(terminateMessageRule)
	return !ok || t.TerminateMessages()
}

// moduleIdentityValid applies a module's recorded-ID and remote-name rules,
// defaulting to a URL-safe ID and a non-empty name.
func moduleIdentityValid(m any, id, name string) bool {
	idOK := validProvisionedID(id)
	if rule, ok := m.(recordedIDRule); ok {
		idOK = rule.ValidRecordedID(id)
	}
	nameOK := name != ""
	if rule, ok := m.(remoteNameRule); ok {
		nameOK = rule.ValidRemoteName(name)
	}
	return idOK && nameOK
}

// moduleRecovers reports whether a module can provision, inspect, resume and
// revoke recorded accounts: what recorded-account recovery needs.
func moduleRecovers(m any) bool {
	_, provisions := m.(accountProvisioner)
	_, inspects := m.(accountInspector)
	_, resumes := m.(accountResumer)
	_, disables := m.(accountDisabler)
	return provisions && inspects && resumes && disables
}

// hasLiveTV reports whether a service has Live TV MUM can give.
func hasLiveTV(kind string) bool {
	m, ok := findMediaModule(kind)
	return ok && slices.Contains(moduleCapabilities(m), "users.live_tv.update")
}

// changesLibraries reports whether MUM can change which libraries an account
// that already exists on a service can see.
func changesLibraries(kind string) bool {
	m, ok := findMediaModule(kind)
	return ok && slices.Contains(moduleCapabilities(m), "users.libraries.update")
}

// changesDownloads reports whether MUM can let an account on a service
// download.
func changesDownloads(kind string) bool {
	m, ok := findMediaModule(kind)
	return ok && slices.Contains(moduleCapabilities(m), "users.downloads.update")
}

// moduleCapabilities derives the advertised capabilities from what a module
// implements.
func moduleCapabilities(m mediaModule) []string {
	instance := m.New(provider.Config{})
	capabilities := []string{"auth.api_key", "server.test"}
	if _, ok := instance.(libraryReader); ok {
		capabilities = append(capabilities, "libraries.read", "libraries.sync")
	}
	if _, ok := instance.(userReader); ok {
		capabilities = append(capabilities, "users.read", "users.sync")
	}
	// Plex sharing (Edit share changes, provisioning by sharing) is
	// still implemented by the core's sharing workflow.
	plexSharing := m.Definition.Access == provider.AccessShare
	if _, ok := instance.(libraryAccessEditor); ok || plexSharing {
		capabilities = append(capabilities, "users.libraries.update")
	}
	if plexSharing {
		// Plex Downloads and Live TV are friend settings the core changes.
		capabilities = append(capabilities, "users.downloads.update", "users.live_tv.update", "users.plex_home.update")
	} else if editor, ok := instance.(accessSettingsEditor); ok {
		if editor.SupportsDownloads() {
			capabilities = append(capabilities, "users.downloads.update")
		}
		if editor.SupportsLiveTV() {
			capabilities = append(capabilities, "users.live_tv.update")
		}
	}
	if _, ok := instance.(catalogueReader); ok {
		capabilities = append(capabilities, "libraries.items.sync")
	}
	if moduleRecovers(instance) || m.Definition.Access != provider.AccessAccounts {
		capabilities = append(capabilities, "users.provision", "invitations.redeem")
	}
	if m.Definition.DownloadLabels {
		capabilities = append(capabilities, "labels.downloads.sync")
	}
	return capabilities
}

func definitionFromModule(d provider.Definition) ProviderDefinition {
	return ProviderDefinition{ID: d.ID, Name: d.Name, Description: d.Description, TestedVersion: d.TestedVersion}
}

// credentialsFailure writes a module's credentials error with its stable API
// code and reports whether err was one.
func credentialsFailure(w http.ResponseWriter, err error) bool {
	var credentials *provider.CredentialsError
	if !errors.As(err, &credentials) {
		return false
	}
	fail(w, 400, credentials.Code, credentials.Message)
	return true
}

// moduleHides reports that disabling an account hides the server's content
// from it (RomM platforms) rather than removing libraries or a share.
func moduleHides(kind string) bool {
	_, ok := moduleRules(kind).(platformHider)
	return ok
}

// moduleKinds are the services whose module matches, in registry order.
func moduleKinds(matches func(any) bool) []string {
	var kinds []string
	for _, m := range mediaModules {
		if matches(m.New(provider.Config{})) {
			kinds = append(kinds, m.Definition.ID)
		}
	}
	return kinds
}

// validPosterReference applies the service's poster reference rule.
func validPosterReference(kind, item, path string) bool {
	r, ok := moduleRules(kind).(posterReferenceRule)
	return ok && r.ValidPosterReference(item, path)
}

// validActivityAvatar applies the service's playback avatar rule.
func validActivityAvatar(kind, tag string) bool {
	r, ok := moduleRules(kind).(activityAvatarRule)
	return ok && r.ValidActivityAvatar(tag)
}

// avatarSource is the path a service account's picture is fetched from, and
// whether MUM can read one.
func avatarSource(kind, external, avatar string) (string, bool) {
	r, ok := moduleRules(kind).(avatarSourceRule)
	if !ok {
		return "", false
	}
	return r.AvatarSource(external, avatar)
}

// avatarKinds are the services MUM reads account pictures from.
func avatarKinds() []string {
	return moduleKinds(func(m any) bool { _, ok := m.(avatarSourceRule); return ok })
}
